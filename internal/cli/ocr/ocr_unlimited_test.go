package ocr

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/types"
)

func unlimitedOCR2Server(t *testing.T, finishReason string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/chat/completions" {
			t.Errorf("path = %q, want /v2/chat/completions", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		content := `<PAGE><BLOCK>title<LEVEL1>[0, 0, 500, 100]<FORK>Report` +
			`<BLOCK>header[0, 0, 100, 10]<FORK>Header` +
			`<BLOCK>text[0, 100, 500, 200]<FORK>Body text` +
			`<BLOCK>table[0, 200, 500, 300]<FORK><table><tr><td>A</td><td>B</td></tr></table>`
		payload, _ := jsonMarshal(map[string]any{
			"id": "as-test", "model": "unlimited-ocr-2",
			"choices": []any{map[string]any{
				"delta": map[string]any{"content": content}, "finish_reason": finishReason,
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 20, "total_tokens": 30},
		})
		io.WriteString(w, "data: "+string(payload)+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
}

func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

func TestScanWithUnlimitedOCR2_WritesMarkdown(t *testing.T) {
	srv := unlimitedOCR2Server(t, "stop")
	defer srv.Close()
	withShared(t, options.SharedConfig{})

	input := writeTestDocument(t, "doc.pdf")
	p := &provider.EffectiveProvider{Name: "baidu", Type: types.ProviderOpenAI, APIKey: "sk-test", BaseURL: srv.URL + "/v2"}
	if err := scanWithUnlimitedOCR2(nil, p, input); err != nil {
		t.Fatalf("scanWithUnlimitedOCR2: %v", err)
	}

	md, err := os.ReadFile(filepath.Join(filepath.Dir(input), "doc.md"))
	if err != nil {
		t.Fatalf("read markdown output: %v", err)
	}
	got := string(md)
	for _, want := range []string{"# Report", "Body text", "<table><tr><td>A</td><td>B</td></tr></table>"} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Header") {
		t.Errorf("default output should omit header/footer/page numbers:\n%s", got)
	}
}

func TestScanWithUnlimitedOCR2_StdoutNoFile(t *testing.T) {
	srv := unlimitedOCR2Server(t, "stop")
	defer srv.Close()
	withShared(t, options.SharedConfig{OutputDir: "-"})

	input := writeTestDocument(t, "doc.pdf")
	p := &provider.EffectiveProvider{Name: "baidu", APIKey: "sk-test", BaseURL: srv.URL + "/v2"}
	if err := scanWithUnlimitedOCR2(nil, p, input); err != nil {
		t.Fatalf("scanWithUnlimitedOCR2: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(input), "doc.md")); !os.IsNotExist(err) {
		t.Errorf("-o - must not write a markdown file (stat err = %v)", err)
	}
}

func TestScanWithUnlimitedOCR2_IncompleteWarning(t *testing.T) {
	srv := unlimitedOCR2Server(t, "length")
	defer srv.Close()
	withShared(t, options.SharedConfig{})

	input := writeTestDocument(t, "doc.pdf")
	p := &provider.EffectiveProvider{Name: "baidu", APIKey: "sk-test", BaseURL: srv.URL + "/v2"}
	if err := scanWithUnlimitedOCR2(nil, p, input); err != nil {
		t.Fatalf("scanWithUnlimitedOCR2: %v", err)
	}
	md, err := os.ReadFile(filepath.Join(filepath.Dir(input), "doc.md"))
	if err != nil {
		t.Fatalf("read markdown output: %v", err)
	}
	if !strings.Contains(string(md), "Incomplete model response") {
		t.Errorf("incomplete response warning missing:\n%s", md)
	}
}

func TestSelectedOCRModel(t *testing.T) {
	oldScan, oldShared := ocrScanModel, *options.Shared
	t.Cleanup(func() {
		ocrScanModel = oldScan
		*options.Shared = oldShared
	})
	p := &provider.EffectiveProvider{Model: "provider-model"}
	if got := selectedOCRModel(p); got != "provider-model" {
		t.Errorf("provider fallback = %q", got)
	}
	*options.Shared = options.SharedConfig{Model: "global-model"}
	if got := selectedOCRModel(p); got != "global-model" {
		t.Errorf("global model = %q", got)
	}
	ocrScanModel = "flag-model"
	if got := selectedOCRModel(p); got != "flag-model" {
		t.Errorf("flag model = %q", got)
	}
	if got := provider.IsUnlimitedOCR2Model(selectedOCRModel(p)); got {
		t.Error("flag-model should not match unlimited-ocr-2")
	}
}
