package provider

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/martianzhang/aigc-cli/internal/httpx"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// UnlimitedOCR2Model is the fixed model id for Baidu Qianfan's Unlimited-OCR-2.
const UnlimitedOCR2Model = "unlimited-ocr-2"

// unlimitedOCR2Timeout mirrors the API's documented 5001-second request budget.
// --timeout / config timeout still override it.
const unlimitedOCR2Timeout = 5001 * time.Second

// UnlimitedOCR2Result is the complete response from one Unlimited-OCR-2 call.
type UnlimitedOCR2Result struct {
	ID           string
	Model        string
	Content      string
	FinishReason string
	Usage        *types.ChatUsage
	Complete     bool
}

// IsUnlimitedOCR2Model reports whether model selects Unlimited-OCR-2.
func IsUnlimitedOCR2Model(model string) bool {
	return strings.EqualFold(strings.TrimSpace(model), UnlimitedOCR2Model)
}

// UnlimitedOCR2Scan sends one image, PDF or HTTP(S) URL to Qianfan's
// OpenAI-compatible chat endpoint and returns the accumulated layout markup.
// Streaming is always enabled internally; the caller receives the full text.
func UnlimitedOCR2Scan(p *EffectiveProvider, input string) (*UnlimitedOCR2Result, error) {
	if p == nil {
		return nil, fmt.Errorf("nil provider")
	}
	if p.APIKey == "" {
		return nil, fmt.Errorf("unlimited-ocr-2 API key is required: set providers.%s.api_key or pass --api-key", p.Name)
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, fmt.Errorf("input file or URL is required")
	}

	imageURL, err := unlimitedOCR2InputURL(input)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"model": UnlimitedOCR2Model,
		"messages": []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{
						"type":      "image_url",
						"image_url": map[string]any{"url": imageURL},
					},
				},
			},
		},
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := unlimitedOCR2Endpoint(p.BaseURL)
	req, err := http.NewRequestWithContext(Context(), http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	SetAttribution(req, p.BaseURL)

	resp, err := httpClient(p, requestTimeout(p, unlimitedOCR2Timeout)).Do(req)
	if err != nil {
		return nil, fmt.Errorf("API call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := httpx.ReadAllLimited(resp.Body, 1<<20)
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, truncateError(string(data)))
	}

	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return parseUnlimitedOCR2JSON(resp)
	}
	return parseUnlimitedOCR2SSE(resp)
}

func unlimitedOCR2Endpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return "https://qianfan.baidubce.com/v2/chat/completions"
	}
	if !hasVersionSuffix(base) {
		base += "/v2"
	}
	return base + "/chat/completions"
}

func unlimitedOCR2InputURL(input string) (string, error) {
	lower := strings.ToLower(input)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return input, nil
	}
	data, err := os.ReadFile(input)
	if err != nil {
		return "", fmt.Errorf("read input: %w", err)
	}
	mimeType, err := unlimitedOCR2MIME(input, data)
	if err != nil {
		return "", err
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func unlimitedOCR2MIME(path string, data []byte) (string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return "application/pdf", nil
	case ".jpg", ".jpeg":
		return "image/jpeg", nil
	case ".png":
		return "image/png", nil
	case ".webp":
		return "image/webp", nil
	case ".gif":
		return "image/gif", nil
	case ".bmp":
		return "image/bmp", nil
	case ".tif", ".tiff":
		return "image/tiff", nil
	case ".avif":
		return "image/avif", nil
	case ".heic", ".heif":
		return "image/heic", nil
	}
	detected := http.DetectContentType(data)
	if strings.HasPrefix(detected, "image/") || detected == "application/pdf" {
		return detected, nil
	}
	return "", fmt.Errorf("unsupported input %q: Unlimited-OCR-2 accepts images or PDF", path)
}

func parseUnlimitedOCR2JSON(resp *http.Response) (*UnlimitedOCR2Result, error) {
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
		model = UnlimitedOCR2Model
	}
	return &UnlimitedOCR2Result{
		ID:           chat.ID,
		Model:        model,
		Content:      choice.Message.Content,
		FinishReason: choice.FinishReason,
		Usage:        chat.Usage,
		Complete:     strings.EqualFold(choice.FinishReason, "stop"),
	}, nil
}

func parseUnlimitedOCR2SSE(resp *http.Response) (*UnlimitedOCR2Result, error) {
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	result := &UnlimitedOCR2Result{}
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
			return nil, fmt.Errorf("API error: %s", unlimitedOCR2ErrorMessage(chunk.Error))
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
		result.Model = UnlimitedOCR2Model
	}
	result.Content = content.String()
	result.Complete = strings.EqualFold(result.FinishReason, "stop")
	return result, nil
}

func unlimitedOCR2ErrorMessage(raw json.RawMessage) string {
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
