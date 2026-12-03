package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/martianzhang/aigc-cli/internal/httpx"
	"github.com/martianzhang/aigc-cli/internal/jsonmerge"
	"github.com/martianzhang/aigc-cli/internal/types"
)

const (
	// PaddleOCRBaseURL is the canonical hosted PaddleOCR-VL job endpoint.
	// A provider's base_url may also be the full /jobs URL, as shown in the
	// official example.
	PaddleOCRBaseURL = "https://paddleocr.aistudio-app.com/api/v2/ocr/jobs"

	// PaddleOCRDefaultModel is the first PaddleOCR-VL model exposed by the
	// hosted API. Callers can override it with --model or providers.*.model.
	PaddleOCRDefaultModel = "PaddleOCR-VL-1.8"

	// paddleDefaultOptionalPayload mirrors the official example: deterministic
	// OCR without orientation correction, unwarping or chart recognition.
	paddleDefaultOptionalPayload = `{"useDocOrientationClassify":false,"useDocUnwarping":false,"useChartRecognition":false}`

	// PaddleOCR runs asynchronously, so submission, polling and result download
	// have separate timeouts; the overall deadline is configurable via --timeout.
	paddleSubmitTimeout  = 5 * time.Minute
	paddleStatusTimeout  = 60 * time.Second
	paddleResultTimeout  = 5 * time.Minute
	paddleOverallTimeout = 30 * time.Minute
	paddleMaxResultBytes = 256 << 20
	paddleMaxErrorBytes  = 1 << 20
)

// paddlePollInterval is a variable so tests do not have to wait five seconds.
var paddlePollInterval = 5 * time.Second

// PaddleOCRProgress is one polling observation for an async OCR job.
type PaddleOCRProgress struct {
	JobID          string
	State          string
	TotalPages     int
	ExtractedPages int
}

// PaddleOCRPage is one page (or layout result) returned in the JSONL result.
type PaddleOCRPage struct {
	Markdown string
	// Images maps the path used inside Markdown to its remote URL.
	Images map[string]string
	// OutputImages maps server-rendered layout images (tables, figures, …) to
	// their remote URL. They are informational and usually not referenced by
	// the Markdown.
	OutputImages map[string]string
}

// PaddleOCRResult is a completed PaddleOCR-VL job.
type PaddleOCRResult struct {
	JobID string
	Pages []PaddleOCRPage
}

// Markdown joins the per-page Markdown in page order.
func (r *PaddleOCRResult) Markdown() string {
	if r == nil {
		return ""
	}
	parts := make([]string, 0, len(r.Pages))
	for _, page := range r.Pages {
		if text := strings.TrimSpace(page.Markdown); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// IsPaddleOCRProvider reports whether p speaks the PaddleOCR-VL async job API
// rather than OpenAI chat completions. The detected type is honoured so a
// provider with no explicit type still routes correctly by base URL.
func IsPaddleOCRProvider(p *EffectiveProvider) bool {
	if p == nil {
		return false
	}
	return p.Type == types.ProviderPaddleOCR || p.ProviderType == PaddleOCR
}

// PaddleOCRJobEndpoint resolves the job endpoint from a configured base URL.
// It accepts the canonical URL, a bare host, or a custom prefix.
func PaddleOCRJobEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return PaddleOCRBaseURL
	}
	if strings.HasSuffix(base, "/jobs") {
		return base
	}
	if strings.HasSuffix(base, "/ocr") {
		return base + "/jobs"
	}
	if strings.HasSuffix(base, "/api/v2") {
		return base + "/ocr/jobs"
	}
	if u, err := url.Parse(base); err == nil &&
		u.Host == "paddleocr.aistudio-app.com" && (u.Path == "" || u.Path == "/") {
		return PaddleOCRBaseURL
	}
	return base + "/api/v2/ocr/jobs"
}

// PaddleOCRScan submits one local file or HTTP URL to the PaddleOCR-VL job API
// and waits for the Markdown result. payload/inject are the shared --json /
// --inject-json values and map to the API's optionalPayload object; nil uses
// the documented defaults.
func PaddleOCRScan(p *EffectiveProvider, filePath, model string, payload, inject json.RawMessage,
	progress func(PaddleOCRProgress)) (*PaddleOCRResult, error) {
	if p == nil {
		return nil, fmt.Errorf("nil provider")
	}
	if p.APIKey == "" {
		return nil, fmt.Errorf("paddleocr API key is required: set providers.%s.api_key or pass --api-key", p.Name)
	}
	if strings.TrimSpace(filePath) == "" {
		return nil, fmt.Errorf("input file or URL is required")
	}
	if strings.TrimSpace(model) == "" {
		model = PaddleOCRDefaultModel
	}

	optional, err := paddleOptionalPayload(payload, inject)
	if err != nil {
		return nil, err
	}

	jobURL := PaddleOCRJobEndpoint(p.BaseURL)
	jobID, err := paddleSubmit(p, jobURL, filePath, model, optional)
	if err != nil {
		return nil, err
	}
	if progress != nil {
		progress(PaddleOCRProgress{JobID: jobID, State: "pending"})
	}

	jsonURL, err := paddleWait(p, jobURL, jobID, progress)
	if err != nil {
		return nil, err
	}
	pages, err := paddleFetchResult(p, jsonURL)
	if err != nil {
		return nil, err
	}
	return &PaddleOCRResult{JobID: jobID, Pages: pages}, nil
}

// paddleOptionalPayload resolves the optionalPayload object: --json replaces
// the defaults wholesale, --inject-json merges on top of them.
func paddleOptionalPayload(payload, inject json.RawMessage) (json.RawMessage, error) {
	body := payload
	if len(bytes.TrimSpace(body)) == 0 {
		body = json.RawMessage(paddleDefaultOptionalPayload)
	}
	if len(bytes.TrimSpace(inject)) > 0 {
		merged, err := jsonmerge.Inject(body, inject)
		if err != nil {
			return nil, fmt.Errorf("merge inject-json: %w", err)
		}
		body = merged
	}
	var object map[string]any
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, fmt.Errorf("optional payload must be a JSON object: %w", err)
	}
	return body, nil
}

// paddleSubmit posts the file (multipart) or URL (JSON) and returns the job id.
func paddleSubmit(p *EffectiveProvider, jobURL, filePath, model string, optional json.RawMessage) (string, error) {
	body, contentType, err := paddleSubmitBody(filePath, model, optional)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(Context(), http.MethodPost, jobURL, body)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	SetAttribution(req, p.BaseURL)

	resp, err := httpClient(p, requestTimeout(p, paddleSubmitTimeout)).Do(req)
	if err != nil {
		return "", fmt.Errorf("API call failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := httpx.ReadAllLimited(resp.Body, paddleMaxErrorBytes)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("API returned status %d: %s", resp.StatusCode, truncateError(string(data)))
	}

	var envelope paddleEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if message := envelope.errorMessage(); message != "" {
		return "", fmt.Errorf("submit job failed: %s", message)
	}
	var submitted struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(envelope.Data, &submitted); err != nil {
		return "", fmt.Errorf("decode job id: %w", err)
	}
	if strings.TrimSpace(submitted.JobID) == "" {
		return "", fmt.Errorf("API returned an empty job id")
	}
	return submitted.JobID, nil
}

// paddleSubmitBody builds the multipart upload for a local file or the JSON
// body for an HTTP URL. The official API accepts both modes.
func paddleSubmitBody(filePath, model string, optional json.RawMessage) (io.Reader, string, error) {
	if isRemoteFile(filePath) {
		var optionalObject any
		if err := json.Unmarshal(optional, &optionalObject); err != nil {
			return nil, "", fmt.Errorf("decode optional payload: %w", err)
		}
		payload := map[string]any{
			"fileUrl":         filePath,
			"model":           model,
			"optionalPayload": optionalObject,
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, "", fmt.Errorf("encode request: %w", err)
		}
		return bytes.NewReader(data), "application/json", nil
	}

	file, err := os.Open(filePath)
	if err != nil {
		return nil, "", fmt.Errorf("open document: %w", err)
	}
	defer file.Close()

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	if err := writer.WriteField("model", model); err != nil {
		return nil, "", fmt.Errorf("build multipart form: %w", err)
	}
	if err := writer.WriteField("optionalPayload", string(optional)); err != nil {
		return nil, "", fmt.Errorf("build multipart form: %w", err)
	}
	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return nil, "", fmt.Errorf("build multipart form: %w", err)
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, "", fmt.Errorf("read document: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("build multipart form: %w", err)
	}
	return &form, writer.FormDataContentType(), nil
}

// paddleWait polls the job until it completes and returns the JSONL result URL.
func paddleWait(p *EffectiveProvider, jobURL, jobID string, progress func(PaddleOCRProgress)) (string, error) {
	timeout := paddleOverallTimeout
	if p.Timeout > 0 {
		timeout = p.Timeout
	}
	ctx, cancel := context.WithTimeout(Context(), timeout)
	defer cancel()

	statusURL := strings.TrimRight(jobURL, "/") + "/" + url.PathEscape(jobID)
	for {
		state, jsonURL, err := paddleJobState(ctx, p, statusURL, jobID, progress)
		if err != nil {
			return "", err
		}
		switch state {
		case "done":
			if strings.TrimSpace(jsonURL) == "" {
				return "", fmt.Errorf("job %s completed without a result URL", jobID)
			}
			return jsonURL, nil
		case "failed":
			return "", fmt.Errorf("job %s failed", jobID)
		case "pending", "running", "":
			// Keep polling.
		default:
			// Treat unknown states as still running so a future server state
			// does not abort a job that is actually making progress.
		}

		select {
		case <-ctx.Done():
			return "", fmt.Errorf("waiting for job %s: %w", jobID, ctx.Err())
		case <-time.After(paddlePollInterval):
		}
	}
}

// paddleJobState fetches one status snapshot.
func paddleJobState(ctx context.Context, p *EffectiveProvider, statusURL, jobID string,
	progress func(PaddleOCRProgress)) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, statusURL, nil)
	if err != nil {
		return "", "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	SetAttribution(req, p.BaseURL)

	resp, err := httpClient(p, requestTimeout(p, paddleStatusTimeout)).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("API call failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := httpx.ReadAllLimited(resp.Body, paddleMaxErrorBytes)
	if err != nil {
		return "", "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("API returned status %d: %s", resp.StatusCode, truncateError(string(data)))
	}

	var envelope paddleEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return "", "", fmt.Errorf("decode response: %w", err)
	}
	if message := envelope.errorMessage(); message != "" {
		return "", "", fmt.Errorf("job %s failed: %s", jobID, message)
	}
	var status paddleJobStatus
	if err := json.Unmarshal(envelope.Data, &status); err != nil {
		return "", "", fmt.Errorf("decode job status: %w", err)
	}
	if status.ErrorMsg != "" {
		return "failed", "", fmt.Errorf("job %s failed: %s", jobID, status.ErrorMsg)
	}
	if progress != nil {
		progress(PaddleOCRProgress{
			JobID:          jobID,
			State:          status.State,
			TotalPages:     status.ExtractProgress.TotalPages,
			ExtractedPages: status.ExtractProgress.ExtractedPages,
		})
	}
	return status.State, status.ResultURL.JSONURL, nil
}

// paddleFetchResult downloads and parses the JSONL result.
func paddleFetchResult(p *EffectiveProvider, resultURL string) ([]PaddleOCRPage, error) {
	req, err := http.NewRequestWithContext(Context(), http.MethodGet, resultURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create result request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	SetAttribution(req, p.BaseURL)

	resp, err := httpClient(p, requestTimeout(p, paddleResultTimeout)).Do(req)
	if err != nil {
		return nil, fmt.Errorf("download result: %w", err)
	}
	defer resp.Body.Close()

	data, err := httpx.ReadAllLimited(resp.Body, paddleMaxResultBytes)
	if err != nil {
		return nil, fmt.Errorf("read result: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("result download returned status %d: %s", resp.StatusCode, truncateError(string(data)))
	}
	return parsePaddleJSONL(data)
}

// parsePaddleJSONL turns the JSONL result into pages. Each line may contain one
// or more layoutParsingResults entries.
func parsePaddleJSONL(data []byte) ([]PaddleOCRPage, error) {
	var pages []PaddleOCRPage
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 64*1024), 64<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var record paddleResultLine
		if err := json.Unmarshal(line, &record); err != nil {
			return nil, fmt.Errorf("decode result line: %w", err)
		}
		for _, layout := range record.Result.LayoutParsingResults {
			pages = append(pages, PaddleOCRPage{
				Markdown:     layout.Markdown.Text,
				Images:       layout.Markdown.Images,
				OutputImages: layout.OutputImages,
			})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read result: %w", err)
	}
	return pages, nil
}

// paddleEnvelope is the common {code,msg,data} wrapper.
type paddleEnvelope struct {
	Code    int             `json:"code"`
	Msg     string          `json:"msg"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (e paddleEnvelope) errorMessage() string {
	if e.Code == 0 {
		return ""
	}
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = strings.TrimSpace(e.Msg)
	}
	if message == "" {
		message = "request failed"
	}
	return fmt.Sprintf("%s (code %d)", message, e.Code)
}

type paddleJobStatus struct {
	State           string `json:"state"`
	ErrorMsg        string `json:"errorMsg"`
	ExtractProgress struct {
		TotalPages     int    `json:"totalPages"`
		ExtractedPages int    `json:"extractedPages"`
		StartTime      string `json:"startTime"`
		EndTime        string `json:"endTime"`
	} `json:"extractProgress"`
	ResultURL struct {
		JSONURL string `json:"jsonUrl"`
	} `json:"resultUrl"`
}

type paddleResultLine struct {
	Result struct {
		LayoutParsingResults []struct {
			Markdown struct {
				Text   string            `json:"text"`
				Images map[string]string `json:"images"`
			} `json:"markdown"`
			OutputImages map[string]string `json:"outputImages"`
		} `json:"layoutParsingResults"`
	} `json:"result"`
}

// isRemoteFile reports whether path is an HTTP(S) URL rather than a local file.
func isRemoteFile(path string) bool {
	lower := strings.ToLower(strings.TrimSpace(path))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
