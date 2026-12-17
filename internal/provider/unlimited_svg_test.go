package provider

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrepareUnlimitedSVGRequest(t *testing.T) {
	png := writeTempFile(t, "image.png", "\x89PNG\r\n\x1a\n")
	p := &EffectiveProvider{
		Name:    "baidu",
		BaseURL: "https://qianfan.baidubce.com/v2",
		APIKey:  "sk-test",
		Model:   UnlimitedSVGModel,
	}
	endpoint, body, err := PrepareUnlimitedSVGRequest(p, []string{png, "https://example.com/a.jpg"}, UnlimitedSVGOptions{
		Temperature: 0.2,
		MaxTokens:   1234,
	})
	if err != nil {
		t.Fatalf("PrepareUnlimitedSVGRequest: %v", err)
	}
	if endpoint != "https://qianfan.baidubce.com/v2/chat/completions" {
		t.Errorf("endpoint = %q", endpoint)
	}
	if !strings.Contains(string(body), `"text":"<image> SVG:"`) {
		t.Errorf("body should contain unescaped fixed prompt: %s", body)
	}

	var req struct {
		Model       string  `json:"model"`
		Temperature float64 `json:"temperature"`
		MaxTokens   int     `json:"max_tokens"`
		Stream      bool    `json:"stream"`
		Messages    []struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("parse body: %v\n%s", err, body)
	}
	if req.Model != UnlimitedSVGModel || req.Temperature != 0.2 || req.MaxTokens != 1234 || !req.Stream {
		t.Errorf("unexpected request fields: %+v", req)
	}
	if len(req.Messages) != 1 || req.Messages[0].Role != "user" || len(req.Messages[0].Content) != 3 {
		t.Fatalf("unexpected messages: %+v", req.Messages)
	}
	parts := req.Messages[0].Content
	if parts[0].Type != "image_url" || !strings.HasPrefix(parts[0].ImageURL.URL, "data:image/png;base64,") {
		t.Errorf("part[0] = %+v", parts[0])
	}
	if parts[1].Type != "image_url" || parts[1].ImageURL.URL != "https://example.com/a.jpg" {
		t.Errorf("part[1] = %+v", parts[1])
	}
	if parts[2].Type != "text" || parts[2].Text != UnlimitedSVGPrompt {
		t.Errorf("part[2] = %+v, want fixed prompt last", parts[2])
	}
}

func TestPrepareUnlimitedSVGRequest_DefaultsAndErrors(t *testing.T) {
	png := writeTempFile(t, "image.png", "\x89PNG\r\n\x1a\n")
	p := &EffectiveProvider{Name: "baidu", BaseURL: "https://qianfan.baidubce.com", APIKey: "k", Model: UnlimitedSVGModel}
	endpoint, body, err := PrepareUnlimitedSVGRequest(p, []string{png}, UnlimitedSVGOptions{Temperature: 0, MaxTokens: 0})
	if err != nil {
		t.Fatalf("PrepareUnlimitedSVGRequest: %v", err)
	}
	if endpoint != "https://qianfan.baidubce.com/v2/chat/completions" {
		t.Errorf("qianfan bare host endpoint = %q", endpoint)
	}
	if !strings.Contains(string(body), `"max_tokens":30000`) {
		t.Errorf("default max_tokens missing: %s", body)
	}

	tests := []struct {
		name   string
		p      *EffectiveProvider
		inputs []string
		opts   UnlimitedSVGOptions
		want   string
	}{
		{"nil provider", nil, []string{png}, UnlimitedSVGOptions{}, "nil provider"},
		{"missing base", &EffectiveProvider{Model: UnlimitedSVGModel}, []string{png}, UnlimitedSVGOptions{}, "base URL"},
		{"missing model", &EffectiveProvider{BaseURL: "https://x.test/v1"}, []string{png}, UnlimitedSVGOptions{}, "model is required"},
		{"no inputs", p, nil, UnlimitedSVGOptions{}, "--image-url is required"},
		{"empty input", p, []string{" "}, UnlimitedSVGOptions{}, "must not be empty"},
		{"missing file", p, []string{"/no/such/image.png"}, UnlimitedSVGOptions{}, "read image"},
		{"unsupported file", p, []string{writeTempFile(t, "note.txt", "hello")}, UnlimitedSVGOptions{}, "raster image"},
		{"temperature low", p, []string{png}, UnlimitedSVGOptions{Temperature: -0.1}, "invalid temperature"},
		{"temperature high", p, []string{png}, UnlimitedSVGOptions{Temperature: 1.1}, "invalid temperature"},
		{"temperature nan", p, []string{png}, UnlimitedSVGOptions{Temperature: math.NaN()}, "invalid temperature"},
		{"max tokens zero", p, []string{png}, UnlimitedSVGOptions{MaxTokens: -1}, "invalid max tokens"},
		{"max tokens high", p, []string{png}, UnlimitedSVGOptions{MaxTokens: UnlimitedSVGMaxTokens + 1}, "invalid max tokens"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := PrepareUnlimitedSVGRequest(tc.p, tc.inputs, tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestUnlimitedSVGScan_SSE(t *testing.T) {
	file := writeTempFile(t, "image.png", "\x89PNG\r\n\x1a\n")
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"as-svg","model":"unlimited-svg","choices":[{"delta":{"content":"<svg xmlns=\"http://www.w3.org/2000/svg\">"},"finish_reason":""}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"<rect/>"},"finish_reason":""}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"</svg>"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	p := &EffectiveProvider{Name: "baidu", BaseURL: srv.URL + "/v2", APIKey: "sk-test", Model: UnlimitedSVGModel}
	result, err := UnlimitedSVGScan(p, []string{file}, UnlimitedSVGOptions{Temperature: 0.5, MaxTokens: 100})
	if err != nil {
		t.Fatalf("UnlimitedSVGScan: %v", err)
	}
	if result.Content != `<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>` {
		t.Errorf("Content = %q", result.Content)
	}
	if !result.Complete || result.FinishReason != "stop" || result.ID != "as-svg" {
		t.Errorf("result = %+v", result)
	}
	if result.Usage == nil || result.Usage.TotalTokens != 7 {
		t.Errorf("usage = %+v", result.Usage)
	}
	if !strings.Contains(string(gotBody), `"messages"`) {
		t.Errorf("sent body = %s", gotBody)
	}
}

func TestUnlimitedSVGScan_Errors(t *testing.T) {
	file := writeTempFile(t, "image.png", "\x89PNG\r\n\x1a\n")
	if _, err := UnlimitedSVGScan(nil, []string{file}, UnlimitedSVGOptions{}); err == nil {
		t.Error("nil provider should fail")
	}
	p := &EffectiveProvider{Name: "baidu", BaseURL: "http://example.invalid/v2", Model: UnlimitedSVGModel}
	if _, err := UnlimitedSVGScan(p, []string{file}, UnlimitedSVGOptions{}); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Errorf("missing key error = %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"message":"bad request"}}`)
	}))
	defer srv.Close()
	p.APIKey = "k"
	p.BaseURL = srv.URL + "/v2"
	if _, err := UnlimitedSVGScan(p, []string{file}, UnlimitedSVGOptions{Temperature: 0.5}); err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Errorf("status error = %v", err)
	}
}

func TestExtractUnlimitedSVG(t *testing.T) {
	t.Run("strips surrounding text and adds namespace", func(t *testing.T) {
		raw := "Here is the result:\n```svg\n<svg viewBox=\"0 0 10 10\"><rect width=\"10\" height=\"10\"/></svg>\n```\nDone."
		got, err := ExtractUnlimitedSVG(raw)
		if err != nil {
			t.Fatalf("ExtractUnlimitedSVG: %v", err)
		}
		want := `<svg viewBox="0 0 10 10" xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10"/></svg>`
		if got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	})

	t.Run("keeps existing namespace", func(t *testing.T) {
		raw := `<svg xmlns="http://www.w3.org/2000/svg"><g/></svg>`
		got, err := ExtractUnlimitedSVG(raw)
		if err != nil {
			t.Fatalf("ExtractUnlimitedSVG: %v", err)
		}
		if got != raw {
			t.Errorf("got %q, want unchanged %q", got, raw)
		}
	})

	t.Run("self closing root", func(t *testing.T) {
		got, err := ExtractUnlimitedSVG(`<svg/>`)
		if err != nil {
			t.Fatalf("ExtractUnlimitedSVG: %v", err)
		}
		if got != `<svg xmlns="http://www.w3.org/2000/svg" />` {
			t.Errorf("got %q", got)
		}
	})

	t.Run("uppercase tag is rejected", func(t *testing.T) {
		if _, err := ExtractUnlimitedSVG(`<SVG><G/></SVG>`); err == nil || !strings.Contains(err.Error(), "does not contain an <svg>") {
			t.Errorf("error = %v", err)
		}
	})

	for _, tc := range []struct {
		name, raw, want string
	}{
		{"no svg", "no markup here", "does not contain an <svg>"},
		{"truncated", `<svg><g>`, "complete <svg>"},
		{"malformed", `<svg><g></svg>`, "well-formed XML"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ExtractUnlimitedSVG(tc.raw); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want contains %q", err, tc.want)
			}
		})
	}
}
