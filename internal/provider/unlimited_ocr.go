package provider

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	body, err := marshalUnlimitedChatPayload(payload)
	if err != nil {
		return nil, err
	}

	endpoint := unlimitedOCR2Endpoint(p.BaseURL)
	res, err := postUnlimitedChat(p, endpoint, body, unlimitedOCR2Timeout, UnlimitedOCR2Model)
	if err != nil {
		return nil, err
	}
	return &UnlimitedOCR2Result{
		ID:           res.ID,
		Model:        res.Model,
		Content:      res.Content,
		FinishReason: res.FinishReason,
		Usage:        res.Usage,
		Complete:     res.Complete,
	}, nil
}

func unlimitedOCR2Endpoint(baseURL string) string {
	endpoint := unlimitedChatEndpoint(baseURL)
	if endpoint == "" {
		return "https://qianfan.baidubce.com/v2/chat/completions"
	}
	return endpoint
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
