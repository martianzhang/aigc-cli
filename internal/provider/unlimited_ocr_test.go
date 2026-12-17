package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsUnlimitedOCR2Model(t *testing.T) {
	tests := []struct {
		model string
		want  bool
	}{
		{"unlimited-ocr-2", true},
		{"  Unlimited-OCR-2 ", true},
		{"unlimited-svg", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := IsUnlimitedOCR2Model(tt.model); got != tt.want {
			t.Errorf("IsUnlimitedOCR2Model(%q) = %v, want %v", tt.model, got, tt.want)
		}
	}
}

func TestUnlimitedOCR2Endpoint(t *testing.T) {
	tests := []struct{ base, want string }{
		{"https://qianfan.baidubce.com/v2", "https://qianfan.baidubce.com/v2/chat/completions"},
		{"https://qianfan.baidubce.com/v2/", "https://qianfan.baidubce.com/v2/chat/completions"},
		{"https://qianfan.baidubce.com", "https://qianfan.baidubce.com/v2/chat/completions"},
		{"", "https://qianfan.baidubce.com/v2/chat/completions"},
	}
	for _, tt := range tests {
		if got := unlimitedOCR2Endpoint(tt.base); got != tt.want {
			t.Errorf("unlimitedOCR2Endpoint(%q) = %q, want %q", tt.base, got, tt.want)
		}
	}
}

func TestUnlimitedOCR2Scan_SSE(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	file := writeTempFile(t, "page.png", string(png))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/chat/completions" {
			t.Errorf("path = %q, want /v2/chat/completions", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content []struct {
					Type     string `json:"type"`
					Text     string `json:"text"`
					ImageURL struct {
						URL string `json:"url"`
					} `json:"image_url"`
				} `json:"content"`
			} `json:"messages"`
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("parse request: %v\n%s", err, body)
		}
		if req.Model != UnlimitedOCR2Model || !req.Stream || !req.StreamOptions.IncludeUsage {
			t.Errorf("unexpected request flags: %+v", req)
		}
		if len(req.Messages) != 1 || req.Messages[0].Role != "user" || len(req.Messages[0].Content) != 1 {
			t.Fatalf("unexpected messages: %+v", req.Messages)
		}
		part := req.Messages[0].Content[0]
		if part.Type != "image_url" || part.Text != "" {
			t.Errorf("content part = %+v, want image_url without text", part)
		}
		if !strings.HasPrefix(part.ImageURL.URL, "data:image/png;base64,") {
			t.Errorf("image url = %q, want png data URL", part.ImageURL.URL)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"as-1","model":"unlimited-ocr-2","choices":[{"delta":{"content":"<PAGE><BLOCK>"},"finish_reason":""}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"as-1","choices":[{"delta":{"content":"text[0, 0, 1, 1]<FORK>hi"},"finish_reason":""}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"as-1","choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	p := &EffectiveProvider{Name: "baidu", BaseURL: srv.URL + "/v2", APIKey: "sk-test"}
	result, err := UnlimitedOCR2Scan(p, file)
	if err != nil {
		t.Fatalf("UnlimitedOCR2Scan: %v", err)
	}
	if result.Content != "<PAGE><BLOCK>text[0, 0, 1, 1]<FORK>hi" {
		t.Errorf("Content = %q", result.Content)
	}
	if !result.Complete || result.FinishReason != "stop" {
		t.Errorf("complete=%v finish=%q", result.Complete, result.FinishReason)
	}
	if result.ID != "as-1" || result.Model != "unlimited-ocr-2" {
		t.Errorf("id=%q model=%q", result.ID, result.Model)
	}
	if result.Usage == nil || result.Usage.TotalTokens != 7 {
		t.Errorf("usage = %+v", result.Usage)
	}
}

func TestUnlimitedOCR2Scan_PDFAndURL(t *testing.T) {
	pdf := writeTempFile(t, "doc.pdf", "%PDF-1.4 test")
	var gotURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct {
				Content []struct {
					ImageURL struct {
						URL string `json:"url"`
					} `json:"image_url"`
				} `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(body, &req)
		if len(req.Messages) > 0 && len(req.Messages[0].Content) > 0 {
			gotURL = req.Messages[0].Content[0].ImageURL.URL
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"as-json","model":"unlimited-ocr-2","choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"total_tokens":3}}`)
	}))
	defer srv.Close()

	p := &EffectiveProvider{Name: "baidu", BaseURL: srv.URL, APIKey: "sk-test"}
	if _, err := UnlimitedOCR2Scan(p, pdf); err != nil {
		t.Fatalf("PDF scan: %v", err)
	}
	if !strings.HasPrefix(gotURL, "data:application/pdf;base64,") {
		t.Errorf("PDF data URL = %q", gotURL)
	}

	result, err := UnlimitedOCR2Scan(p, "https://example.com/doc.pdf")
	if err != nil {
		t.Fatalf("URL scan: %v", err)
	}
	if gotURL != "https://example.com/doc.pdf" {
		t.Errorf("URL input = %q", gotURL)
	}
	if !result.Complete || result.Content != "ok" {
		t.Errorf("result = %+v", result)
	}
}

func TestUnlimitedOCR2Scan_Errors(t *testing.T) {
	if _, err := UnlimitedOCR2Scan(nil, "x.png"); err == nil {
		t.Error("nil provider should fail")
	}
	p := &EffectiveProvider{Name: "baidu", BaseURL: "http://example.invalid/v2"}
	if _, err := UnlimitedOCR2Scan(p, "x.png"); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Errorf("missing key error = %v", err)
	}

	file := writeTempFile(t, "data.unknown", "not an image")
	p.APIKey = "k"
	if _, err := UnlimitedOCR2Scan(p, file); err == nil || !strings.Contains(err.Error(), "unsupported input") {
		t.Errorf("unsupported input error = %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"message":"bad request"}}`)
	}))
	defer srv.Close()
	p.BaseURL = srv.URL + "/v2"
	png := writeTempFile(t, "page.png", "\x89PNG\r\n\x1a\n")
	if _, err := UnlimitedOCR2Scan(p, png); err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Errorf("status error = %v", err)
	}

	sseErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"error":{"code":"invalid_argument","message":"bad metadata"}}`+"\n\n")
	}))
	defer sseErr.Close()
	p.BaseURL = sseErr.URL + "/v2"
	if _, err := UnlimitedOCR2Scan(p, png); err == nil || !strings.Contains(err.Error(), "bad metadata") {
		t.Errorf("SSE error = %v", err)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer empty.Close()
	p.BaseURL = empty.URL + "/v2"
	if _, err := UnlimitedOCR2Scan(p, png); err == nil {
		t.Error("empty response should fail")
	}
}

func TestUnlimitedOCR2MIME(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"a.pdf", "%PDF-1.4", "application/pdf"},
		{"a.jpg", "x", "image/jpeg"},
		{"a.jpeg", "x", "image/jpeg"},
		{"a.png", "x", "image/png"},
		{"a.webp", "x", "image/webp"},
		{"a.gif", "x", "image/gif"},
		{"a.bmp", "x", "image/bmp"},
		{"a.tiff", "x", "image/tiff"},
		{"a.avif", "x", "image/avif"},
		{"a.heic", "x", "image/heic"},
		{"noext", "\x89PNG\r\n\x1a\n", "image/png"},
	}
	for _, tt := range tests {
		got, err := unlimitedOCR2MIME(tt.name, []byte(tt.data))
		if err != nil {
			t.Errorf("unlimitedOCR2MIME(%q) error = %v", tt.name, err)
			continue
		}
		if got != tt.want {
			t.Errorf("unlimitedOCR2MIME(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
	if _, err := unlimitedOCR2MIME("note.txt", []byte("hello")); err == nil {
		t.Error("textarea input should be rejected")
	}
	if got, err := unlimitedOCR2MIME("data.txt", []byte("%PDF-1.4")); err != nil || got != "application/pdf" {
		t.Errorf("sniffed pdf = %q, %v", got, err)
	}
}
