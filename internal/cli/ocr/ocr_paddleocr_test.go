package ocr

import (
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

var paddleTestPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
	0xDE, 0x00, 0x00, 0x00, 0x0C, 0x49, 0x44, 0x41,
	0x54, 0x08, 0xD7, 0x63, 0xF8, 0xCF, 0xC0, 0x00,
	0x00, 0x00, 0x03, 0x00, 0x01, 0x26, 0xE0, 0xFE,
	0x69, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E,
	0x44, 0xAE, 0x42, 0x60, 0x82,
}

func TestScanWithPaddleOCR_WritesMarkdownAndImages(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/ocr/jobs":
			io.WriteString(w, `{"code":0,"data":{"jobId":"job-1","state":"pending"}}`)
		case "/api/v2/ocr/jobs/job-1":
			io.WriteString(w, `{"code":0,"data":{"state":"done",
				"extractProgress":{"totalPages":1,"extractedPages":1},
				"resultUrl":{"jsonUrl":"`+srv.URL+`/result.jsonl"}}}`)
		case "/result.jsonl":
			io.WriteString(w, `{"result":{"layoutParsingResults":[{"markdown":{"text":"# Title\n\n![fig](imgs/fig.png)","images":{"imgs/fig.png":"`+srv.URL+`/img/fig.png"}}}]}}`+"\n")
		case "/img/fig.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(paddleTestPNG)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	withShared(t, options.SharedConfig{})
	input := writeTestDocument(t, "doc.pdf")
	p := &provider.EffectiveProvider{
		Name:    "paddleocr",
		Type:    types.ProviderPaddleOCR,
		APIKey:  "sk-test",
		BaseURL: srv.URL + "/api/v2/ocr/jobs",
	}
	if err := scanWithPaddleOCR(nil, p, input); err != nil {
		t.Fatalf("scanWithPaddleOCR: %v", err)
	}

	md, err := os.ReadFile(filepath.Join(filepath.Dir(input), "doc.md"))
	if err != nil {
		t.Fatalf("read markdown output: %v", err)
	}
	if !strings.Contains(string(md), "# Title") {
		t.Errorf("markdown output = %q", md)
	}
	if !strings.Contains(string(md), "doc.assets/imgs/fig.png") {
		t.Errorf("image link was not localized: %q", md)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(input), "doc.assets", "imgs", "fig.png")); err != nil {
		t.Errorf("localized image missing: %v", err)
	}
}

func TestScanWithPaddleOCR_StdoutKeepsRemoteImages(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/ocr/jobs":
			io.WriteString(w, `{"code":0,"data":{"jobId":"job-1"}}`)
		case "/api/v2/ocr/jobs/job-1":
			io.WriteString(w, `{"code":0,"data":{"state":"done","resultUrl":{"jsonUrl":"`+srv.URL+`/result.jsonl"}}}`)
		case "/result.jsonl":
			io.WriteString(w, `{"result":{"layoutParsingResults":[{"markdown":{"text":"![fig](imgs/fig.png)","images":{"imgs/fig.png":"`+srv.URL+`/img/fig.png"}}}]}}`+"\n")
		}
	}))
	defer srv.Close()

	withShared(t, options.SharedConfig{OutputDir: "-"})
	input := writeTestDocument(t, "doc.pdf")
	p := &provider.EffectiveProvider{
		Name:    "paddleocr",
		Type:    types.ProviderPaddleOCR,
		APIKey:  "sk-test",
		BaseURL: srv.URL + "/api/v2/ocr/jobs",
	}
	if err := scanWithPaddleOCR(nil, p, input); err != nil {
		t.Fatalf("scanWithPaddleOCR: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(input), "doc.md")); !os.IsNotExist(err) {
		t.Errorf("-o - must not write a markdown file (stat err = %v)", err)
	}
}

func TestPaddleOutputBase(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/tmp/report.pdf", "/tmp/report"},
		{"report.pdf", "report"},
		{"https://example.com/docs/report.pdf?token=x", "report"},
		{"https://example.com/", "ocr_result"},
	}
	for _, tc := range tests {
		if got := paddleOutputBase(tc.in); got != tc.want {
			t.Errorf("paddleOutputBase(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSafeAssetPath(t *testing.T) {
	tests := []struct{ in, want string }{
		{"imgs/fig.png", "imgs/fig.png"},
		{"/etc/passwd", "etc/passwd"},
		{"../../evil.png", "evil.png"},
		{"", "image"},
	}
	for _, tc := range tests {
		if got := safeAssetPath(tc.in); got != tc.want {
			t.Errorf("safeAssetPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
