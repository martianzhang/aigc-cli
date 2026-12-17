package provider

import (
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/martianzhang/aigc-cli/internal/types"
)

const (
	// UnlimitedSVGModel is the model id documented by Baidu Qianfan.
	UnlimitedSVGModel = "unlimited-svg"
	// UnlimitedSVGDefaultTemperature is the API/document default.
	UnlimitedSVGDefaultTemperature = 0.5
	// UnlimitedSVGDefaultMaxTokens is the API/document default.
	UnlimitedSVGDefaultMaxTokens = 30000
	// UnlimitedSVGMaxTokens is the API/document upper bound.
	UnlimitedSVGMaxTokens = 32768
	// UnlimitedSVGPrompt is the fixed prompt expected by the model.
	UnlimitedSVGPrompt = "<image> SVG:"

	unlimitedSVGTimeout = 5001 * time.Second
)

// UnlimitedSVGOptions controls one image-to-SVG request.
type UnlimitedSVGOptions struct {
	Temperature float64
	MaxTokens   int
}

// UnlimitedSVGResult is the response from one Unlimited-SVG call.
type UnlimitedSVGResult struct {
	ID           string
	Model        string
	Content      string
	FinishReason string
	Usage        *types.ChatUsage
	Complete     bool
}

var (
	unlimitedSVGClosedRe    = regexp.MustCompile(`(?s)<svg\b.*?</svg\s*>`)
	unlimitedSVGSelfCloseRe = regexp.MustCompile(`(?s)<svg\b[^>]*/>`)
	unlimitedSVGOpenTagRe   = regexp.MustCompile(`(?s)^<svg\b([^>]*)>`)
	unlimitedSVGXMLNSPrefix = regexp.MustCompile(`(?i)\bxmlns\s*=`)
)

// PrepareUnlimitedSVGRequest builds the exact chat-completions request used by
// Unlimited-SVG. Images (in input order) precede the fixed <image> SVG: prompt.
// Each input may be a local image path, an HTTP(S) URL or an image data URI.
func PrepareUnlimitedSVGRequest(p *EffectiveProvider, inputs []string, opts UnlimitedSVGOptions) (string, []byte, error) {
	if p == nil {
		return "", nil, fmt.Errorf("nil provider")
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		return "", nil, fmt.Errorf("API base URL is required for --svg")
	}
	model := strings.TrimSpace(p.Model)
	if model == "" {
		return "", nil, fmt.Errorf("model is required for --svg: pass --model/-m (e.g. -m unlimited-svg) or set providers.<name>.model")
	}
	if len(inputs) == 0 {
		return "", nil, fmt.Errorf("--image-url is required for --svg mode")
	}
	if math.IsNaN(opts.Temperature) || math.IsInf(opts.Temperature, 0) || opts.Temperature < 0 || opts.Temperature > 1 {
		return "", nil, fmt.Errorf("invalid temperature %v: must be between 0 and 1", opts.Temperature)
	}
	if opts.MaxTokens == 0 {
		opts.MaxTokens = UnlimitedSVGDefaultMaxTokens
	}
	if opts.MaxTokens < 1 || opts.MaxTokens > UnlimitedSVGMaxTokens {
		return "", nil, fmt.Errorf("invalid max tokens %d: must be between 1 and %d", opts.MaxTokens, UnlimitedSVGMaxTokens)
	}

	content := make([]any, 0, len(inputs)+1)
	for _, input := range inputs {
		input = strings.TrimSpace(input)
		if input == "" {
			return "", nil, fmt.Errorf("image input must not be empty")
		}
		imageURL, err := unlimitedSVGInputURL(input)
		if err != nil {
			return "", nil, err
		}
		content = append(content, map[string]any{
			"type":      "image_url",
			"image_url": map[string]any{"url": imageURL},
		})
	}
	content = append(content, map[string]any{
		"type": "text",
		"text": UnlimitedSVGPrompt,
	})

	payload := map[string]any{
		"model": model,
		"messages": []any{
			map[string]any{
				"role":    "user",
				"content": content,
			},
		},
		"temperature": opts.Temperature,
		"max_tokens":  opts.MaxTokens,
		"stream":      true,
	}
	body, err := marshalUnlimitedChatPayload(payload)
	if err != nil {
		return "", nil, err
	}
	return unlimitedChatEndpoint(p.BaseURL), body, nil
}

// UnlimitedSVGScan sends one image-to-SVG request and returns the raw model
// content. Call ExtractUnlimitedSVG to validate and normalize the SVG.
func UnlimitedSVGScan(p *EffectiveProvider, inputs []string, opts UnlimitedSVGOptions) (*UnlimitedSVGResult, error) {
	if p == nil {
		return nil, fmt.Errorf("nil provider")
	}
	if p.APIKey == "" {
		return nil, fmt.Errorf("unlimited-svg API key is required: set providers.%s.api_key or pass --api-key", p.Name)
	}
	endpoint, body, err := PrepareUnlimitedSVGRequest(p, inputs, opts)
	if err != nil {
		return nil, err
	}
	res, err := postUnlimitedChat(p, endpoint, body, unlimitedSVGTimeout, strings.TrimSpace(p.Model))
	if err != nil {
		return nil, err
	}
	return &UnlimitedSVGResult{
		ID:           res.ID,
		Model:        res.Model,
		Content:      res.Content,
		FinishReason: res.FinishReason,
		Usage:        res.Usage,
		Complete:     res.Complete,
	}, nil
}

func unlimitedSVGInputURL(input string) (string, error) {
	lower := strings.ToLower(input)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "data:image/") {
		return input, nil
	}
	data, err := os.ReadFile(input)
	if err != nil {
		return "", fmt.Errorf("read image: %w", err)
	}
	mimeType, err := unlimitedSVGImageMIME(input, data)
	if err != nil {
		return "", err
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func unlimitedSVGImageMIME(path string, data []byte) (string, error) {
	var mimeType string
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		mimeType = "image/jpeg"
	case ".png":
		mimeType = "image/png"
	case ".webp":
		mimeType = "image/webp"
	case ".gif":
		mimeType = "image/gif"
	case ".bmp":
		mimeType = "image/bmp"
	case ".tif", ".tiff":
		mimeType = "image/tiff"
	case ".avif":
		mimeType = "image/avif"
	case ".heic", ".heif":
		mimeType = "image/heic"
	}
	if mimeType != "" {
		return mimeType, nil
	}
	detected := http.DetectContentType(data)
	if strings.HasPrefix(detected, "image/") && detected != "image/svg+xml" {
		return detected, nil
	}
	return "", fmt.Errorf("unsupported input %q: --svg requires a raster image (PNG, JPEG, WebP, ...)", path)
}

// ExtractUnlimitedSVG extracts the <svg>...</svg> element from model content,
// ensures the SVG XML namespace is present and validates that the document is
// well-formed XML.
func ExtractUnlimitedSVG(content string) (string, error) {
	match := unlimitedSVGClosedRe.FindString(content)
	if match == "" {
		match = unlimitedSVGSelfCloseRe.FindString(content)
	}
	if match == "" {
		if strings.Contains(content, "<svg") {
			return "", fmt.Errorf("model response does not contain a complete <svg>...</svg> element (response may be truncated)")
		}
		return "", fmt.Errorf("model response does not contain an <svg> element")
	}
	svg := ensureUnlimitedSVGNamespace(match)
	if err := validateUnlimitedSVGXML(svg); err != nil {
		return "", fmt.Errorf("generated SVG is not well-formed XML: %w", err)
	}
	return svg, nil
}

func ensureUnlimitedSVGNamespace(svg string) string {
	match := unlimitedSVGOpenTagRe.FindStringSubmatch(svg)
	if match == nil {
		return svg
	}
	if unlimitedSVGXMLNSPrefix.MatchString(match[1]) {
		return svg
	}
	attrs := match[1]
	// Preserve self-closing "/>" syntax when injecting the namespace.
	if strings.HasSuffix(strings.TrimSpace(attrs), "/") {
		trimmed := strings.TrimSpace(attrs)
		trimmed = strings.TrimSuffix(trimmed, "/")
		trimmed = strings.TrimSpace(trimmed)
		open := "<svg"
		if trimmed != "" {
			open += " " + trimmed
		}
		open += ` xmlns="http://www.w3.org/2000/svg" />`
		return open + svg[len(match[0]):]
	}
	open := "<svg"
	if trimmed := strings.TrimSpace(attrs); trimmed != "" {
		open += " " + trimmed
	}
	open += ` xmlns="http://www.w3.org/2000/svg">`
	return open + svg[len(match[0]):]
}

func validateUnlimitedSVGXML(svg string) error {
	dec := xml.NewDecoder(strings.NewReader(svg))
	dec.Strict = true
	depth := 0
	root := ""
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root != "" {
					return fmt.Errorf("multiple root elements")
				}
				root = t.Name.Local
				if root != "svg" {
					return fmt.Errorf("root element is <%s>, want <svg>", root)
				}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if root == "" {
		return fmt.Errorf("missing root element")
	}
	if depth != 0 {
		return fmt.Errorf("unclosed XML elements")
	}
	return nil
}
