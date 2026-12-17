package image

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/types"
)

func saveImageSVGGlobals(t *testing.T) {
	t.Helper()
	oldShared := options.Shared
	oldSVG, oldURLs := genSVG, genImageURLs
	oldTemp, oldMax := genTemperature, genMaxOutput
	oldDry, oldPreview := genDryRun, genPreview
	oldCompress, oldPrompt, oldN := genCompress, genPrompt, genN
	t.Cleanup(func() {
		options.Shared = oldShared
		genSVG, genImageURLs = oldSVG, oldURLs
		genTemperature, genMaxOutput = oldTemp, oldMax
		genDryRun, genPreview = oldDry, oldPreview
		genCompress, genPrompt, genN = oldCompress, oldPrompt, oldN
	})
}

func TestSVGOutputPath(t *testing.T) {
	tests := []struct {
		name   string
		inputs []string
		want   string
	}{
		{"local png", []string{"dir/image.png"}, "image.svg"},
		{"local uppercase ext", []string{"dir/photo.JPEG"}, "photo.svg"},
		{"url with query", []string{"https://example.com/docs/a.png?token=x"}, "a.svg"},
		{"url without path", []string{"https://example.com"}, "output.svg"},
		{"url root", []string{"https://example.com/"}, "output.svg"},
		{"data uri", []string{"data:image/png;base64,AAAA"}, "output.svg"},
		{"rate multiple inputs uses first", []string{"a/b.png", "c/d.png"}, "b.svg"},
		{"empty inputs", nil, "output.svg"},
		{"illegal chars sanitized", []string{"bad:name?.png"}, "bad_name_.svg"},
		{"windows reserved", []string{"CON.png"}, "_CON.svg"},
		{"trailing dots and spaces", []string{"name. .png"}, "name.svg"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := filepath.Base(svgOutputPath(tc.inputs, "out"))
			if got != tc.want {
				t.Errorf("svgOutputPath(%v) = %q, want %q", tc.inputs, got, tc.want)
			}
		})
	}
	if got := svgOutputPath([]string{"dir/image.png"}, "out"); got != filepath.Join("out", "image.svg") {
		t.Errorf("svgOutputPath = %q", got)
	}
	if got := svgOutputPath([]string{"dir/image.png"}, ""); got != "image.svg" {
		t.Errorf("empty outDir path = %q", got)
	}
}

func TestValidateImageSVGFlags(t *testing.T) {
	saveImageSVGGlobals(t)
	cmd := &cobra.Command{Use: "image"}
	registerImageGenerateFlags(cmd)

	genImageURLs = nil
	if err := validateImageSVGFlags(cmd); err == nil || !strings.Contains(err.Error(), "--image-url is required") {
		t.Errorf("missing image-url error = %v", err)
	}

	genImageURLs = []string{"image.png"}
	if err := cmd.Flags().Set("prompt", "custom"); err != nil {
		t.Fatal(err)
	}
	if err := validateImageSVGFlags(cmd); err == nil || !strings.Contains(err.Error(), "--prompt") {
		t.Errorf("prompt conflict error = %v", err)
	}
	genPrompt = ""
	if err := validateImageSVGFlags(cmd); err == nil || !strings.Contains(err.Error(), "--prompt") {
		t.Errorf("changed prompt conflict error = %v", err)
	}
	cmd2 := &cobra.Command{Use: "image"}
	registerImageGenerateFlags(cmd2)
	genImageURLs = []string{"image.png"}
	if err := cmd2.Flags().Set("decode", "true"); err != nil {
		t.Fatal(err)
	}
	if err := validateImageSVGFlags(cmd2); err == nil || !strings.Contains(err.Error(), "--decode") {
		t.Errorf("decode conflict error = %v", err)
	}
}

func TestRunImageGenerate_TemperatureRequiresSVG(t *testing.T) {
	saveImageSVGGlobals(t)
	cmd := &cobra.Command{Use: "image"}
	registerImageGenerateFlags(cmd)
	if err := cmd.Flags().Set("temperature", "0.2"); err != nil {
		t.Fatal(err)
	}
	if err := runImageGenerate(cmd, nil); err == nil || !strings.Contains(err.Error(), "require --svg") {
		t.Errorf("error = %v, want require --svg", err)
	}
}

func TestRunImageSVG_WritesNamedFile(t *testing.T) {
	saveImageSVGGlobals(t)
	cmd := &cobra.Command{Use: "image"}
	registerImageGenerateFlags(cmd)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Model       string  `json:"model"`
			Temperature float64 `json:"temperature"`
			MaxTokens   int     `json:"max_tokens"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("parse request: %v", err)
		}
		if req.Model != "unlimited-svg" || req.Temperature != 0.2 || req.MaxTokens != 1234 {
			t.Errorf("request = %+v", req)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"as-1","model":"unlimited-svg","choices":[{"delta":{"content":"<svg xmlns=\"http://www.w3.org/2000/svg\"><rect/></svg>"},"finish_reason":"stop"}],"usage":{"total_tokens":9}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	outDir := t.TempDir()
	inputDir := t.TempDir()
	input := filepath.Join(inputDir, "photo.png")
	if err := os.WriteFile(input, []byte("\x89PNG\r\n\x1a\n"), 0644); err != nil {
		t.Fatal(err)
	}
	options.Shared = &options.SharedConfig{
		OutputDir:   outDir,
		Cfg:         &types.Config{Providers: map[string]*types.NamedProvider{"baidu": {Type: types.ProviderOpenAI, APIKey: "sk-test", BaseURL: srv.URL + "/v2"}}},
		ProviderSet: true,
		Provider:    "baidu",
		Model:       "unlimited-svg",
	}
	genSVG = true
	genImageURLs = []string{input}
	genTemperature = 0.2
	genMaxOutput = 1234
	genDryRun = false
	genPreview = false

	if err := runImageSVG(cmd); err != nil {
		t.Fatalf("runImageSVG: %v", err)
	}
	outPath := filepath.Join(outDir, "photo.svg")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !strings.Contains(string(data), `xmlns="http://www.w3.org/2000/svg"`) || !strings.Contains(string(data), "<rect/>") {
		t.Errorf("SVG output = %q", data)
	}
}

func TestRunImageSVG_TruncatedResponseErrors(t *testing.T) {
	saveImageSVGGlobals(t)
	cmd := &cobra.Command{Use: "image"}
	registerImageGenerateFlags(cmd)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"<svg><rect>"},"finish_reason":"length"}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	input := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(input, []byte("\x89PNG\r\n\x1a\n"), 0644); err != nil {
		t.Fatal(err)
	}
	options.Shared = &options.SharedConfig{
		OutputDir:   t.TempDir(),
		Cfg:         &types.Config{Providers: map[string]*types.NamedProvider{"baidu": {Type: types.ProviderOpenAI, APIKey: "k", BaseURL: srv.URL + "/v2"}}},
		ProviderSet: true,
		Provider:    "baidu",
		Model:       "unlimited-svg",
	}
	genSVG = true
	genImageURLs = []string{input}
	genTemperature = 0.5
	genMaxOutput = 30000
	genDryRun = false
	genPreview = false

	if err := runImageSVG(cmd); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("error = %v, want truncated error", err)
	}
}
