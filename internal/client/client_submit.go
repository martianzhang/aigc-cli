package client

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/martianzhang/aigc-cli/internal/httpx"

	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/terminal"
	"github.com/martianzhang/aigc-cli/internal/types"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

// the user-supplied value is respected as-is.
func New(apiKey, baseURL, proxyURL string) *Client {
	return NewWithProvider(apiKey, baseURL, proxyURL, types.ProviderOpenAI)
}

// NewWithProvider creates a new API client with the given provider type.
func NewWithProvider(apiKey, baseURL, proxyURL string, providerType types.ProviderType) *Client {
	// Normalize: if baseURL doesn't already end with a version path segment like
	// /v1, /v2, /v3, append "/v1" as the default API version for backward
	// compatibility (e.g. bare "https://api.openai.com" → "https://api.openai.com/v1").
	// An empty baseURL stays empty: there is no built-in provider default, and
	// request helpers surface a clear configuration error instead of dialing a
	// relative URL.
	baseURL = NormalizeBaseURL(baseURL)

	transport := provider.NewTransport(proxyURL)

	c := &Client{
		baseURL:      baseURL,
		apiKey:       apiKey,
		providerType: providerType,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   DefaultTimeout,
		},
	}

	// Build default headers sent on every request.
	// Env vars (OPENAI_REFERER, OPENAI_APP_TITLE) take precedence — checked
	// per-request in setOpenRouterHeaders/openRouterHeaders, so defaults here
	// are pure built-in fallbacks.
	headers := map[string]string{
		"User-Agent": "aigc-cli/" + Version,
	}
	if provider.IsOpenRouter(baseURL) {
		// Built-in OpenRouter identity: lets the tool appear in OpenRouter
		// rankings and analytics even when the user hasn't set env vars.
		headers[headerReferer] = "https://github.com/martianzhang/aigc-cli"
		headers[headerTitle] = "aigc-cli"
		headers["X-OpenRouter-Categories"] = "cli-agent"
	}
	c.defaultHeaders = headers

	return c
}

// BaseURL returns the resolved base URL (with /v1 suffix appended if applicable).
func (c *Client) BaseURL() string { return c.baseURL }

// Submit sends a generation request and returns the task submission response.
func (c *Client) Submit(req *types.GenerateRequest) (*types.GenerateResponse, error) {
	var result types.GenerateResponse
	if err := c.doJSON(ImageSubmitPath, req, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ChatCompletion sends a chat request and handles streaming/non-streaming response.
// When req.Stream is true, it prints tokens as they arrive and returns the full response.
// When req.Stream is false, it returns the full response as-is.
func (c *Client) ChatCompletion(req *types.ChatRequest) (*types.ChatResponse, error) {
	if err := c.requireBaseURL(); err != nil {
		return nil, err
	}
	// Anthropic Messages API and OpenAI Responses API use different endpoints and formats.
	switch c.providerType {
	case types.ProviderAnthropic:
		return c.anthropicChatCompletion(req)
	case types.ProviderOpenAIResponses:
		return c.responsesChatCompletion(req)
	}

	body, err := ChatBody(req, c.zdr, c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(c.requestContext(), http.MethodPost, c.baseURL+ChatPath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	c.setOpenRouterHeaders(httpReq)

	resp, err := c.httpClientFor(req.Stream).Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("API request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := httpx.ReadAllLimited(resp.Body, httpx.DefaultMaxBodyBytes)
		resp.Body.Close()
		return nil, newAPIStatusError(resp, body)
	}

	// Streaming (SSE)
	if req.Stream {
		w := req.OutputWriter
		if w == nil {
			w = io.Discard // safe fallback; callers should always set OutputWriter
		}
		return handleSSE(resp, w, req.ReasoningWriter)
	}

	// Non-streaming — but some providers (e.g. APIMart.ai) always return SSE format
	defer resp.Body.Close()
	respBody, err := httpx.ReadAllLimited(resp.Body, httpx.DefaultMaxBodyBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Detect SSE format: response starts with "data: " or ":" (keepalive comment)
	trimmed := bytes.TrimSpace(respBody)
	if bytes.HasPrefix(trimmed, []byte("data: ")) || bytes.HasPrefix(trimmed, []byte(":")) {
		fakeResp := &http.Response{
			Body:       io.NopCloser(bytes.NewReader(respBody)),
			StatusCode: http.StatusOK,
		}
		return handleSSE(fakeResp, io.Discard, nil)
	}

	var result types.ChatResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w\nbody: %s", err, truncate(respBody, 200))
	}
	return &result, nil
}

// appendAnnotationUnique appends a citation unless its URL (or, when the URL is
// missing, its title) is already present. Streaming providers repeat the same
// citation across chunks and may attach slightly different titles to one URL.
func appendAnnotationUnique(dst []types.ChatAnnotation, a types.ChatAnnotation) []types.ChatAnnotation {
	key := a.URL
	other := func(x types.ChatAnnotation) string { return x.URL }
	if key == "" {
		key, other = a.Title, func(x types.ChatAnnotation) string { return x.Title }
	}
	if key == "" {
		return dst
	}
	for _, existing := range dst {
		if other(existing) == key {
			return dst
		}
	}
	return append(dst, a)
}

// truncate returns the first n bytes of b as a string, with "..." if truncated.
func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

// reasoningEnder is implemented by reasoning writers that need to close their
// visual block (for example, print a trailing newline) when the trace ends.
type reasoningEnder interface{ EndReasoning() }

// handleSSE parses SSE stream and writes tokens progressively to w.
// Supports text content, reasoning traces and tool_calls delta accumulation.
// rw, when non-nil, receives the model's reasoning trace as it arrives.
func handleSSE(resp *http.Response, w, rw io.Writer) (*types.ChatResponse, error) {
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	// Increase buffer for long lines
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	full := &types.ChatResponse{
		Choices: []types.ChatChoice{{Message: types.ChatMessage{Role: "assistant"}}},
	}

	// Accumulate tool calls by index across streaming chunks
	// Key: tool call index, Value: accumulated ToolCall
	toolCallAccum := map[int]*types.ToolCall{}

	// Citations (provider-side web search) may be repeated across chunks, so
	// deduplicate by URL+title while accumulating.
	var annotations []types.ChatAnnotation

	// reasoningSeen tracks an open reasoning trace so the writer can close its
	// visual block (newline in the CLI, flush in the TUI) before answer content.
	reasoningSeen := false
	endReasoning := func() {
		if !reasoningSeen {
			return
		}
		reasoningSeen = false
		if rw == nil {
			return
		}
		if e, ok := rw.(reasoningEnder); ok {
			e.EndReasoning()
			return
		}
		fmt.Fprintln(rw)
	}
	defer endReasoning()

	var roleSkipped bool
	for scanner.Scan() {
		line := scanner.Text()

		// SSE data lines start with "data: "
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		// [DONE] signal
		if data == "[DONE]" {
			break
		}

		var chunk types.ChatStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		for _, choice := range chunk.Choices {
			// Skip the first chunk which only contains delta.role="assistant"
			if !roleSkipped && choice.Delta.Role != "" {
				roleSkipped = true
				full.Choices[0].Message.Role = choice.Delta.Role
				// If this chunk has neither content, reasoning nor tool_calls, skip
				if choice.Delta.Content == "" && choice.Delta.Reasoning == "" &&
					choice.Delta.ReasoningContent == "" && len(choice.Delta.ToolCalls) == 0 {
					continue
				}
			}

			// Accumulate tool call deltas
			for _, tc := range choice.Delta.ToolCalls {
				acc, exists := toolCallAccum[tc.Index]
				if !exists {
					acc = &types.ToolCall{
						Type: "function",
					}
					toolCallAccum[tc.Index] = acc
				}
				if tc.ID != "" {
					acc.ID = tc.ID
				}
				if tc.Type != "" {
					acc.Type = tc.Type
				}
				if tc.Function != nil {
					if tc.Function.Name != "" {
						acc.Function.Name += tc.Function.Name
					}
					if tc.Function.Arguments != "" {
						acc.Function.Arguments += tc.Function.Arguments
					}
				}
			}

			for _, a := range choice.Delta.Annotations {
				annotations = appendAnnotationUnique(annotations, a)
			}

			// Reasoning trace (Ollama: reasoning, DeepSeek/OpenRouter:
			// reasoning_content). Shown live but never mixed into content.
			reasoning := choice.Delta.Reasoning
			if reasoning == "" {
				reasoning = choice.Delta.ReasoningContent
			}
			if reasoning != "" {
				full.Choices[0].Message.Reasoning += reasoning
				reasoningSeen = true
				if rw != nil {
					fmt.Fprint(rw, reasoning)
				}
			}

			// Write text content (only if no tool calls in this response)
			content := choice.Delta.Content
			if content != "" {
				endReasoning()
				fmt.Fprint(w, content)
				// Sync the writer if it supports it (e.g., os.Stdout)
				if s, ok := w.(interface{ Sync() error }); ok {
					_ = s.Sync()
				}
				full.Choices[0].Message.Content += content
			}

			if choice.FinishReason != "" {
				full.Choices[0].FinishReason = choice.FinishReason
			}
		}

		if chunk.ID != "" && full.ID == "" {
			full.ID = chunk.ID
		}
		if chunk.Model != "" && full.Model == "" {
			full.Model = chunk.Model
		}
		// Some providers only report usage in the final chunk.
		if chunk.Usage != nil {
			full.Usage = chunk.Usage
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("SSE read error: %w", err)
	}

	// Flush accumulated tool calls into the response message
	if len(toolCallAccum) > 0 {
		tcs := make([]types.ToolCall, 0, len(toolCallAccum))
		for i := 0; i < len(toolCallAccum); i++ {
			if tc, ok := toolCallAccum[i]; ok {
				tcs = append(tcs, *tc)
			}
		}
		full.Choices[0].Message.ToolCalls = tcs
	}
	full.Choices[0].Message.Annotations = annotations
	endReasoning()

	// Terminate the streamed line so the shell prompt starts on a fresh line —
	// but only when the reply does not already end with one, otherwise every
	// answer would be followed by a stray blank line.
	if c := full.Choices[0].Message.Content; c != "" && !strings.HasSuffix(c, "\n") {
		fmt.Fprintln(w)
	}
	return full, nil
}

// PollTask polls a task (image or video) until completion or failure.
func (c *Client) PollTask(taskID string, maxWait time.Duration) (*types.TaskData, error) {
	ui.Printf("Task submitted: %s\n", taskID)
	ui.Printf("Waiting %v before first poll...\n", initialDelay)
	select {
	case <-time.After(initialDelay):
	case <-c.requestContext().Done():
		return nil, c.requestContext().Err()
	}

	isTTY := isTerminal()
	prog := terminal.Default()
	prog.StageIfEmpty("task")
	defer prog.Clear()
	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	si := 0
	start := time.Now()
	wait := pollWait(maxWait, maxPollDuration)

	// Print initial progress line
	if isTTY {
		ui.Print("  Progress: 0% ")
	}

	for {
		// Check for cancellation before each poll cycle
		select {
		case <-c.requestContext().Done():
			if isTTY {
				ui.Println()
			}
			return nil, c.requestContext().Err()
		default:
		}

		if time.Since(start) > wait {
			if isTTY {
				ui.Println()
			}
			return nil, fmt.Errorf("polling timed out after %v\n  The task may still be running. Use: aigc-cli task %s", wait, taskID)
		}

		task, err := c.GetTask(taskID)
		if err != nil {
			if isTTY {
				ui.Println()
			}
			return nil, fmt.Errorf("failed to query task: %w", err)
		}

		prog.Percent(task.Progress)
		if isTTY {
			bar := progressBar(task.Progress, 20)
			ui.Printf("\r  %s %s %d%% ", spinner[si%len(spinner)], bar, task.Progress)
			si++
		} else {
			ui.Printf("  Status: %s, Progress: %d%%\n", task.Status, task.Progress)
		}

		switch task.Status {
		case "completed", "success", "succeeded":
			if isTTY {
				ui.Println()
			}
			return task, nil
		case "failed", "failure":
			if isTTY {
				ui.Println()
			}
			if task.Error != nil && task.Error.Message != "" {
				return nil, fmt.Errorf("task %s failed: %s", taskID, task.Error.Message)
			}
			return nil, fmt.Errorf("task %s failed", taskID)
		default:
			// in_progress / submitted / processing — keep polling
		}

		// Sleep with cancellation support
		select {
		case <-time.After(DefaultPollInterval):
		case <-c.requestContext().Done():
			if isTTY {
				ui.Println()
			}
			return nil, c.requestContext().Err()
		}
	}
}
