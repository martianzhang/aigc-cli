package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/martianzhang/aigc-cli/internal/types"
)

func TestPaddleEnvelopeErrorMessage(t *testing.T) {
	if got := (paddleEnvelope{Code: 0}).errorMessage(); got != "" {
		t.Errorf("success code message = %q", got)
	}
	if got := (paddleEnvelope{Code: 1001, Msg: "bad token"}).errorMessage(); !strings.Contains(got, "bad token") || !strings.Contains(got, "1001") {
		t.Errorf("error message = %q", got)
	}
	if got := (paddleEnvelope{Code: 1001}).errorMessage(); !strings.Contains(got, "request failed") {
		t.Errorf("fallback message = %q", got)
	}
}

func TestPaddleOptionalPayload(t *testing.T) {
	body, err := paddleOptionalPayload(nil, json.RawMessage(`{"useChartRecognition":true}`))
	if err != nil {
		t.Fatalf("paddleOptionalPayload: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if got["useChartRecognition"] != true {
		t.Errorf("useChartRecognition = %v", got["useChartRecognition"])
	}
	if got["useDocOrientationClassify"] != false || got["useDocUnwarping"] != false {
		t.Errorf("defaults were not preserved: %+v", got)
	}

	if _, err := paddleOptionalPayload(json.RawMessage(`["not","an","object"]`), nil); err == nil {
		t.Error("non-object optionalPayload must fail")
	}
}

func TestPaddleOCRJobEndpoint(t *testing.T) {
	tests := []struct{ base, want string }{
		{"", PaddleOCRBaseURL},
		{PaddleOCRBaseURL, PaddleOCRBaseURL},
		{"https://paddleocr.aistudio-app.com/api/v2/ocr/jobs/", PaddleOCRBaseURL},
		{"https://paddleocr.aistudio-app.com", PaddleOCRBaseURL},
		{"https://paddleocr.aistudio-app.com/api/v2/ocr", "https://paddleocr.aistudio-app.com/api/v2/ocr/jobs"},
		{"https://paddleocr.aistudio-app.com/api/v2", "https://paddleocr.aistudio-app.com/api/v2/ocr/jobs"},
		{"https://relay.example.com/paddle", "https://relay.example.com/paddle/api/v2/ocr/jobs"},
	}
	for _, tc := range tests {
		if got := PaddleOCRJobEndpoint(tc.base); got != tc.want {
			t.Errorf("PaddleOCRJobEndpoint(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
}

func TestDetectPaddleOCR(t *testing.T) {
	for _, base := range []string{
		PaddleOCRBaseURL,
		"https://paddleocr.aistudio-app.com/api/v2/ocr/jobs",
	} {
		if got := Detect(base); got != PaddleOCR {
			t.Errorf("Detect(%q) = %v, want PaddleOCR", base, got)
		}
	}
	if Detect("https://api.apimart.ai") == PaddleOCR {
		t.Error("APIMart must not be detected as PaddleOCR")
	}
}

func TestIsPaddleOCRProvider(t *testing.T) {
	tests := []struct {
		name string
		p    *EffectiveProvider
		want bool
	}{
		{"nil", nil, false},
		{"explicit type", &EffectiveProvider{Type: types.ProviderPaddleOCR}, true},
		{"detected base", &EffectiveProvider{ProviderType: PaddleOCR}, true},
		{"openai", &EffectiveProvider{Type: types.ProviderOpenAI, ProviderType: OpenAI}, false},
	}
	for _, tc := range tests {
		if got := IsPaddleOCRProvider(tc.p); got != tc.want {
			t.Errorf("%s: IsPaddleOCRProvider = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// paddleTestServer emulates submit → poll → JSONL. It returns the server and a
// pointer to the last submitted body fields (nil for URL mode tests).
func paddleTestServer(t *testing.T, urlMode bool) (*httptest.Server, *http.Header, *map[string]string) {
	t.Helper()
	var srv *httptest.Server
	var header http.Header
	fields := map[string]string{}
	polls := 0
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/ocr/jobs":
			header = r.Header.Clone()
			if urlMode {
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatalf("decode JSON body: %v", err)
				}
				fields["fileUrl"], _ = payload["fileUrl"].(string)
				fields["model"], _ = payload["model"].(string)
				optional, _ := payload["optionalPayload"].(map[string]any)
				data, _ := json.Marshal(optional)
				fields["optionalPayload"] = string(data)
			} else {
				if err := r.ParseMultipartForm(4 << 20); err != nil {
					t.Fatalf("parse multipart: %v", err)
				}
				fields["model"] = r.FormValue("model")
				fields["optionalPayload"] = r.FormValue("optionalPayload")
				f, _, err := r.FormFile("file")
				if err != nil {
					t.Fatalf("form file: %v", err)
				}
				defer f.Close()
				data, _ := io.ReadAll(f)
				fields["file"] = string(data)
			}
			io.WriteString(w, `{"code":0,"data":{"jobId":"job-1","state":"pending"}}`)
		case "/api/v2/ocr/jobs/job-1":
			polls++
			if polls < 2 {
				io.WriteString(w, `{"code":0,"data":{"state":"running",
					"extractProgress":{"totalPages":2,"extractedPages":1}}}`)
				return
			}
			io.WriteString(w, `{"code":0,"data":{"state":"done",
				"extractProgress":{"totalPages":2,"extractedPages":2},
				"resultUrl":{"jsonUrl":"`+srv.URL+`/result.jsonl"}}}`)
		case "/result.jsonl":
			io.WriteString(w, `{"result":{"layoutParsingResults":[{"markdown":{"text":"# Page 1","images":{"imgs/a.png":"`+srv.URL+`/a.png"}}}]}}
{"result":{"layoutParsingResults":[{"markdown":{"text":"# Page 2"},"outputImages":{"layout.jpg":"`+srv.URL+`/layout.jpg"}}]}}
`)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	return srv, &header, &fields
}

func TestPaddleOCRScanLocalFile(t *testing.T) {
	old := paddlePollInterval
	paddlePollInterval = time.Millisecond
	t.Cleanup(func() { paddlePollInterval = old })

	srv, header, fields := paddleTestServer(t, false)
	defer srv.Close()

	input := writeTempDocument(t)
	p := &EffectiveProvider{
		Name:    "paddleocr",
		Type:    types.ProviderPaddleOCR,
		APIKey:  "sk-test",
		BaseURL: srv.URL + "/api/v2/ocr/jobs",
	}
	var states []string
	result, err := PaddleOCRScan(p, input, "", nil,
		json.RawMessage(`{"useChartRecognition":true}`), func(ev PaddleOCRProgress) {
			states = append(states, ev.State)
		})
	if err != nil {
		t.Fatalf("PaddleOCRScan: %v", err)
	}
	if got := header.Get("Authorization"); got != "Bearer sk-test" {
		t.Errorf("Authorization = %q", got)
	}
	if (*fields)["model"] != PaddleOCRDefaultModel {
		t.Errorf("model = %q, want %q", (*fields)["model"], PaddleOCRDefaultModel)
	}
	if !strings.Contains((*fields)["optionalPayload"], `"useChartRecognition":true`) {
		t.Errorf("optionalPayload = %q", (*fields)["optionalPayload"])
	}
	if !strings.Contains((*fields)["file"], "PNG") {
		t.Errorf("uploaded file missing PNG header: %q", (*fields)["file"])
	}
	if result.JobID != "job-1" {
		t.Errorf("JobID = %q", result.JobID)
	}
	if len(result.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(result.Pages))
	}
	if got := result.Markdown(); got != "# Page 1\n\n# Page 2" {
		t.Errorf("Markdown = %q", got)
	}
	if result.Pages[0].Images["imgs/a.png"] != srv.URL+"/a.png" {
		t.Errorf("image map = %+v", result.Pages[0].Images)
	}
	if len(states) < 3 || states[0] != "pending" {
		t.Errorf("progress states = %v", states)
	}
}

func TestPaddleOCRScanURLMode(t *testing.T) {
	old := paddlePollInterval
	paddlePollInterval = time.Millisecond
	t.Cleanup(func() { paddlePollInterval = old })

	srv, _, fields := paddleTestServer(t, true)
	defer srv.Close()

	p := &EffectiveProvider{
		Name:    "paddleocr",
		Type:    types.ProviderPaddleOCR,
		APIKey:  "sk-test",
		BaseURL: srv.URL + "/api/v2/ocr/jobs",
	}
	_, err := PaddleOCRScan(p, "https://example.com/doc.pdf", "PaddleOCR-VL-custom",
		json.RawMessage(`{"useChartRecognition":true}`), nil, nil)
	if err != nil {
		t.Fatalf("PaddleOCRScan: %v", err)
	}
	if (*fields)["fileUrl"] != "https://example.com/doc.pdf" {
		t.Errorf("fileUrl = %q", (*fields)["fileUrl"])
	}
	if (*fields)["model"] != "PaddleOCR-VL-custom" {
		t.Errorf("model = %q", (*fields)["model"])
	}
	if !strings.Contains((*fields)["optionalPayload"], `"useChartRecognition":true`) {
		t.Errorf("optionalPayload = %q", (*fields)["optionalPayload"])
	}
}

func TestPaddleOCRScanFailedJob(t *testing.T) {
	old := paddlePollInterval
	paddlePollInterval = time.Millisecond
	t.Cleanup(func() { paddlePollInterval = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/jobs") {
			io.WriteString(w, `{"code":0,"data":{"jobId":"job-2"}}`)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"state":"failed","errorMsg":"document is broken"}}`)
	}))
	defer srv.Close()

	p := &EffectiveProvider{Name: "paddleocr", Type: types.ProviderPaddleOCR, APIKey: "sk-test", BaseURL: srv.URL + "/api/v2/ocr/jobs"}
	_, err := PaddleOCRScan(p, writeTempDocument(t), "", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "document is broken") {
		t.Fatalf("error = %v, want failure message", err)
	}
}

func TestPaddleOCRScanRequiresAPIKey(t *testing.T) {
	p := &EffectiveProvider{Name: "paddleocr", Type: types.ProviderPaddleOCR}
	if _, err := PaddleOCRScan(p, "x.png", "", nil, nil, nil); err == nil {
		t.Fatal("missing API key must fail")
	}
}
