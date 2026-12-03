// Package provider detects which AI provider the user has configured
// based on the API base URL. Centralizes provider detection so that
// adding a new provider only requires changes here and in strategy tables.
package provider

import (
	"net/url"
	"strings"
)

// Type represents the identified API provider.
type Type int

const (
	Unknown Type = iota
	APIMart
	OpenAI
	OpenRouter
	OpenLux
	ModelScope
	Agnes
	Gemini
	Bailian
	Zeekai
	Pollinations
	MiMo
	ElevenLabs
	Stability
	Somark
	PaddleOCR
	DeepSeek
	Tencent
)

var names = map[Type]string{
	Unknown:      "unknown",
	APIMart:      "APIMart",
	OpenAI:       "OpenAI",
	OpenRouter:   "OpenRouter",
	OpenLux:      "OpenLux",
	ModelScope:   "ModelScope",
	Agnes:        "Agnes",
	Gemini:       "Gemini",
	Bailian:      "阿里云百炼",
	Zeekai:       "ZeekAI",
	Pollinations: "Pollinations",
	MiMo:         "MiMo",
	ElevenLabs:   "ElevenLabs",
	Stability:    "Stability AI",
	Somark:       "SoMark",
	PaddleOCR:    "PaddleOCR-VL",
	DeepSeek:     "DeepSeek",
	Tencent:      "Tencent TokenHub",
}

func (t Type) String() string {
	if s, ok := names[t]; ok {
		return s
	}
	return "unknown"
}

// IsAsync returns true if this provider uses an async task-based model
// (submit → poll → download) for generation.
func (t Type) IsAsync() bool {
	return t == APIMart || t == ModelScope
}

// apimartDomains lists known APIMart-provided API domains.
var apimartDomains = []string{
	"apimart.ai",
	"apib.ai",
	"aiuxu.com",
	"aishuch.com",
}

// openrouterDomains lists domains where OpenRouter APIs are served.
var openrouterDomains = []string{
	"openrouter.ai",
}

// openluxDomains lists domains where OpenLux APIs are served.
var openluxDomains = []string{
	"openlux.ai",
}

// modelscopeDomains lists domains where ModelScope API-Inference is served.
var modelscopeDomains = []string{
	"api-inference.modelscope.cn",
	"api-inference.modelscope.ai",
}

// agnesDomains lists domains where Agnes AI APIs are served.
var agnesDomains = []string{
	"agnes-ai.com",
	"agnes-ai.cn",
}

// geminiDomains lists domains where Google Gemini APIs are served.
var geminiDomains = []string{
	"generativelanguage.googleapis.com",
}

// bailianDomains lists domains where Alibaba Cloud Bailian (DashScope) APIs are
// served. Covers the workspace-scoped native hosts used by DashScope-native
// models such as fun-music (e.g. {WorkspaceId}.cn-beijing.maas.aliyuncs.com) as
// well as the legacy and international DashScope endpoints.
var bailianDomains = []string{
	"maas.aliyuncs.com",
	"dashscope.aliyuncs.com",
	"dashscope-intl.aliyuncs.com",
}

// zeekaiDomains lists domains where ZeekAI relay APIs are served. ZeekAI
// rejects top-level image_urls on /images/generations and only accepts
// POST /images/edits with images[].image_url for image-to-image.
var zeekaiDomains = []string{
	"zeekai.cc",
}

// mimoDomains lists domains where Xiaomi MiMo APIs are served. MiMo follows
// the OpenAI Chat Completions protocol but adds server-side web search whose
// usage is reported under usage.web_search_usage.
var mimoDomains = []string{
	"xiaomimimo.com",
	"mimo.mi.com",
}

// elevenLabsDomains lists hosts where the ElevenLabs API is served. The
// sound-effects endpoint is not OpenAI-compatible, so it has its own type.
var elevenLabsDomains = []string{
	"elevenlabs.io",
}

// stabilityDomains lists hosts where the Stability AI API is served.
var stabilityDomains = []string{
	"stability.ai",
}

// somarkDomains lists hosts where SoMark's document-parse API is served.
// They speak the /parse/sync multipart protocol, not OpenAI chat completions,
// so they must never fall through to the OpenAI-compatible vision path.
// free-oxr.somark.ai is the free OXR endpoint (no API key required).
var somarkDomains = []string{
	"somark.ai",
	"somark.cn",
	"somark.tech",
}

// paddleocrDomains lists the hosted PaddleOCR-VL endpoint. It speaks an async
// job protocol (submit → poll → JSONL), not OpenAI chat completions, so it must
// never fall through to the vision path.
var paddleocrDomains = []string{
	"paddleocr.aistudio-app.com",
}

// ofoxDomains lists hosts where the OfoxAI aggregator serves its API.
var ofoxDomains = []string{
	"ofox.ai",
	"ofox.run",
	"ofox.io",
}

// openAIMultipartEditsDomains lists OpenAI-family hosts whose reference-image
// editing lives only on POST /images/edits with a multipart/form-data body.
// Their /images/generations endpoint defines no reference-image field, so
// sending a top-level image_urls array there yields a text-to-image result with
// the input image silently dropped. Covers native OpenAI and Azure OpenAI;
// OfoxAI is handled via ofoxDomains.
var openAIMultipartEditsDomains = []string{
	"openai.com",
	"openai.azure.com",
}

// IsOfox reports whether baseURL is an OfoxAI aggregator host.
func IsOfox(baseURL string) bool {
	for _, d := range ofoxDomains {
		if matchDomain(baseURL, d) {
			return true
		}
	}
	return false
}

// NeedsMultipartImageEdits reports whether baseURL is an OpenAI-family endpoint
// whose reference images must be uploaded as multipart/form-data to
// POST /images/edits rather than passed as image_urls on /images/generations.
func NeedsMultipartImageEdits(baseURL string) bool {
	if IsOfox(baseURL) {
		return true
	}
	for _, d := range openAIMultipartEditsDomains {
		if matchDomain(baseURL, d) {
			return true
		}
	}
	return false
}

// ImageEditsProviderPinHeader is the header OfoxAI uses to pin a multipart
// /images/edits request to one upstream provider. OfoxAI serves gpt-image
// models from both azure_foundry (stricter moderation) and openai (more
// permissive); without pinning, the weighted split may land on azure_foundry
// and reject a valid prompt with a content-safety error. /images/edits is
// multipart, so extra_body cannot be nested and only the header works.
const ImageEditsProviderPinHeader = "X-OfoxAI-Provider-Type"

// ImageEditsHeaders returns provider-specific HTTP headers for the multipart
// /images/edits request. OfoxAI only needs a pin for GPT Image models, which it
// serves from both azure_foundry and openai; pinning openai avoids the stricter
// azure_foundry moderation. Every other OfoxAI image model is single-provider,
// and pinning any provider there returns provider_type_unavailable — so they
// must be left unpinned for the gateway to route.
func ImageEditsHeaders(baseURL, model string) map[string]string {
	if IsOfox(baseURL) && isOfoxGPTImage(model) {
		return map[string]string{ImageEditsProviderPinHeader: "openai"}
	}
	return nil
}

// isOfoxGPTImage reports whether model belongs to OfoxAI's multi-provider
// GPT Image family (gpt-image-2, gpt-image-2.5-flare, ...).
func isOfoxGPTImage(model string) bool {
	return strings.Contains(strings.ToLower(model), "gpt-image")
}

// pollinationsDomains lists domains where pollinations.ai APIs are served.
// Its media generation endpoints (/image/{prompt}, /video/{prompt}) live at
// the API root rather than under the /v1 version prefix used by its
// OpenAI-compatible routes.
var pollinationsDomains = []string{
	"pollinations.ai",
}

// tencentDomains lists hosts where Tencent Cloud TokenHub serves its native
// model APIs. Hy-World panorama/3D endpoints live under
// /v1/wand/{hunyuan-image,hunyuan-video}/..., not the OpenAI-compatible
// /v1/images/generations path, so they need a dedicated strategy.
var tencentDomains = []string{
	"tencentcloudmaas.com",
}

// matchDomain checks that host is the domain d or a subdomain of d.
// Uses url.Parse + u.Host to compare domains accurately and avoid
// false positives like "x.evil.com" matching "evil.com".
func matchDomain(baseURL, d string) bool {
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Host)
	return host == d || strings.HasSuffix(host, "."+d)
}

// Detect identifies the provider from an API base URL.
// Returns Unknown if the URL doesn't match any known provider.
func Detect(baseURL string) Type {
	if baseURL == "" {
		return Unknown
	}
	for _, d := range apimartDomains {
		if matchDomain(baseURL, d) {
			return APIMart
		}
	}
	for _, d := range openrouterDomains {
		if matchDomain(baseURL, d) {
			return OpenRouter
		}
	}
	for _, d := range openluxDomains {
		if matchDomain(baseURL, d) {
			return OpenLux
		}
	}
	for _, d := range modelscopeDomains {
		if matchDomain(baseURL, d) {
			return ModelScope
		}
	}
	for _, d := range agnesDomains {
		if matchDomain(baseURL, d) {
			return Agnes
		}
	}
	for _, d := range geminiDomains {
		if matchDomain(baseURL, d) {
			if strings.HasSuffix(baseURL, "/openai") || strings.HasSuffix(baseURL, "/openai/") {
				return OpenAI
			}
			return Gemini
		}
	}
	for _, d := range bailianDomains {
		if matchDomain(baseURL, d) {
			return Bailian
		}
	}
	for _, d := range zeekaiDomains {
		if matchDomain(baseURL, d) {
			return Zeekai
		}
	}
	for _, d := range pollinationsDomains {
		if matchDomain(baseURL, d) {
			return Pollinations
		}
	}
	for _, d := range mimoDomains {
		if matchDomain(baseURL, d) {
			return MiMo
		}
	}
	for _, d := range elevenLabsDomains {
		if matchDomain(baseURL, d) {
			return ElevenLabs
		}
	}
	for _, d := range stabilityDomains {
		if matchDomain(baseURL, d) {
			return Stability
		}
	}
	for _, d := range somarkDomains {
		if matchDomain(baseURL, d) {
			return Somark
		}
	}
	for _, d := range paddleocrDomains {
		if matchDomain(baseURL, d) {
			return PaddleOCR
		}
	}
	for _, d := range tencentDomains {
		if matchDomain(baseURL, d) {
			return Tencent
		}
	}
	// DeepSeek is OpenAI-compatible for chat while exposing its own tool
	// endpoints (/v1/tools/ocr|asr|tts), so commands route by ProviderType.
	if IsDeepSeek(baseURL) {
		return DeepSeek
	}
	// Default to OpenAI-compatible for everything else
	return OpenAI
}

// IsAPIMart is a convenience wrapper around Detect.
func IsAPIMart(baseURL string) bool { return Detect(baseURL) == APIMart }

// IsOpenRouter is a convenience wrapper around Detect.
func IsOpenRouter(baseURL string) bool { return Detect(baseURL) == OpenRouter }

// IsOpenLux is a convenience wrapper around Detect.
func IsOpenLux(baseURL string) bool { return Detect(baseURL) == OpenLux }

// IsModelScope is a convenience wrapper around Detect.
func IsModelScope(baseURL string) bool { return Detect(baseURL) == ModelScope }

// IsAgnes is a convenience wrapper around Detect.
func IsAgnes(baseURL string) bool { return Detect(baseURL) == Agnes }

// IsGemini is a convenience wrapper around Detect.
func IsGemini(baseURL string) bool { return Detect(baseURL) == Gemini }

// IsBailian is a convenience wrapper around Detect.
func IsBailian(baseURL string) bool { return Detect(baseURL) == Bailian }

// IsMiMo is a convenience wrapper around Detect.
func IsMiMo(baseURL string) bool { return Detect(baseURL) == MiMo }

// IsZeekai is a convenience wrapper around Detect.
func IsZeekai(baseURL string) bool { return Detect(baseURL) == Zeekai }

// IsPollinations is a convenience wrapper around Detect.
func IsPollinations(baseURL string) bool { return Detect(baseURL) == Pollinations }

// IsTencent reports whether baseURL is Tencent Cloud TokenHub, whose Hy-World
// panorama/3D APIs use native paths rather than OpenAI-compatible routes.
func IsTencent(baseURL string) bool { return Detect(baseURL) == Tencent }

// IsSomark reports whether baseURL is a SoMark / OXR document-parse endpoint.
// Those endpoints expose /parse/sync and reject OpenAI chat-completions calls.
func IsSomark(baseURL string) bool { return Detect(baseURL) == Somark }

// IsPaddleOCR reports whether baseURL is the hosted PaddleOCR-VL job API.
func IsPaddleOCR(baseURL string) bool { return Detect(baseURL) == PaddleOCR }

// IsGeminiDomain returns true if baseURL points to Google Gemini API,
// including the OpenAI-compatible /openai endpoint variant.
// Unlike IsGemini, this catches URLs like
// generativelanguage.googleapis.com/v1beta/openai which Detect reports as OpenAI.
func IsGeminiDomain(baseURL string) bool {
	for _, d := range geminiDomains {
		if matchDomain(baseURL, d) {
			return true
		}
	}
	return false
}

// localHostnames lists hostnames that are considered local/loopback addresses.
var localHostnames = map[string]bool{
	"localhost": true,
	"127.0.0.1": true,
	"::1":       true,
}

// IsLocalEndpoint returns true if the base URL points to a local/loopback address.
// Local model servers (Ollama, LM Studio, vLLM, etc.) are typically OpenAI-compatible
// but don't require API keys.
func IsLocalEndpoint(baseURL string) bool {
	if baseURL == "" {
		return false
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	return localHostnames[strings.ToLower(u.Hostname())]
}
