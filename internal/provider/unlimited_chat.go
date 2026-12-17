package provider

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/martianzhang/aigc-cli/internal/httpx"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// unlimitedChatResult is the normalized result of an OpenAI-compatible chat
// completion used by the Baidu Unlimited model adapters.
type unlimitedChatResult struct {
	ID           string
	Model        string
	Content      string
	FinishReason string
	Usage        *types.ChatUsage
	Complete     bool
}

// unlimitedChatEndpoint resolves the chat-completions URL from a provider base
// URL. Qianfan hosts without a version path get /v2; other providers are
// expected to include their version segment in base_url (e.g. /v1 or /v2).
func unlimitedChatEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return ""
	}
	if !hasVersionSuffix(base) && strings.Contains(strings.ToLower(base), "qianfan.baidubce.com") {
		base += "/v2"
	}
	return base + "/chat/completions"
}

func marshalUnlimitedChatPayload(payload any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func postUnlimitedChat(p *EffectiveProvider, endpoint string, body []byte, timeout time.Duration, fallbackModel string) (*unlimitedChatResult, error) {
	req, err := http.NewRequestWithContext(Context(), http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	SetAttribution(req, p.BaseURL)

	resp, err := httpClient(p, requestTimeout(p, timeout)).Do(req)
	if err != nil {
		return nil, fmt.Errorf("API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := httpx.ReadAllLimited(resp.Body, 1<<20)
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, truncateError(string(data)))
	}

	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return parseUnlimitedChatJSON(resp, fallbackModel)
	}
	return parseUnlimitedChatSSE(resp, fallbackModel)
}

func parseUnlimitedChatJSON(resp *http.Response, fallbackModel string) (*unlimitedChatResult, error) {
	data, err := httpx.ReadAllLimited(resp.Body, httpx.DefaultMaxBodyBytes)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	var chat types.ChatResponse
	if err := json.Unmarshal(data, &chat); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	if len(chat.Choices) == 0 {
		return nil, fmt.Errorf("no response from model")
	}
	choice := chat.Choices[0]
	model := chat.Model
	if model == "" {
		model = fallbackModel
	}
	return &unlimitedChatResult{
		ID:           chat.ID,
		Model:        model,
		Content:      choice.Message.Content,
		FinishReason: choice.FinishReason,
		Usage:        chat.Usage,
		Complete:     strings.EqualFold(choice.FinishReason, "stop"),
	}, nil
}

func parseUnlimitedChatSSE(resp *http.Response, fallbackModel string) (*unlimitedChatResult, error) {
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	result := &unlimitedChatResult{}
	var content strings.Builder
	sawData := false

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		sawData = true
		var chunk struct {
			ID      string `json:"id"`
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *types.ChatUsage `json:"usage"`
			Error json.RawMessage  `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil, fmt.Errorf("parse streaming response: %w", err)
		}
		if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
			return nil, fmt.Errorf("API error: %s", unlimitedChatErrorMessage(chunk.Error))
		}
		if chunk.ID != "" && result.ID == "" {
			result.ID = chunk.ID
		}
		if chunk.Model != "" && result.Model == "" {
			result.Model = chunk.Model
		}
		for _, choice := range chunk.Choices {
			content.WriteString(choice.Delta.Content)
			if choice.FinishReason != "" {
				result.FinishReason = choice.FinishReason
			}
		}
		if chunk.Usage != nil {
			result.Usage = chunk.Usage
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read streaming response: %w", err)
	}
	if !sawData {
		return nil, fmt.Errorf("no response data from model")
	}
	if result.Model == "" {
		result.Model = fallbackModel
	}
	result.Content = content.String()
	result.Complete = strings.EqualFold(result.FinishReason, "stop")
	return result, nil
}

func unlimitedChatErrorMessage(raw json.RawMessage) string {
	var errObj struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	if json.Unmarshal(raw, &errObj) == nil && errObj.Message != "" {
		if errObj.Code != "" {
			return errObj.Code + ": " + errObj.Message
		}
		return errObj.Message
	}
	return string(raw)
}
