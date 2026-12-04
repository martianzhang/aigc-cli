package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/martianzhang/aigc-cli/internal/client"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// Provider /models probing is a fallback for models that are not in the
// built-in table. It is bounded to two seconds and cached so a chat startup
// never waits on a slow model catalogue twice.
const (
	modelContextWindowProbeTimeout = 2 * time.Second
	modelContextWindowCacheTTL     = time.Hour
	modelContextWindowNegativeTTL  = 5 * time.Minute
)

type modelContextCacheEntry struct {
	window  int
	expires time.Time
}

type modelListCacheEntry struct {
	models  []types.OpenAIModel
	err     error
	expires time.Time
}

var (
	modelContextCacheMu sync.Mutex
	modelContextCache   = map[string]modelContextCacheEntry{}
	modelListCache      = map[string]modelListCacheEntry{}
)

// autoDetectContextWindow reports whether unknown models may be probed via
// GET /models. Defaults to true; set defaults.chat.auto_detect_context_window:
// false to disable all probing.
func autoDetectContextWindow(cfg *types.ChatDefaults) bool {
	if cfg != nil && cfg.AutoDetectContextWindow != nil {
		return *cfg.AutoDetectContextWindow
	}
	return true
}

// detectModelContextWindowFn is a test seam for the resolution-chain tests.
var detectModelContextWindowFn = detectModelContextWindow

// detectModelContextWindow probes providerName for model's context_length. It
// returns 0 on any failure; callers fall back to "unknown".
func detectModelContextWindow(providerName, model string) int {
	if strings.TrimSpace(model) == "" {
		return 0
	}
	p := providerForName(providerName)
	if p == nil {
		return 0
	}
	// Ollama exposes the runtime context on its native API, not /v1/models.
	if p.Type == types.ProviderOllama {
		return probeOllamaContextWindow(p.BaseURL, model, modelContextWindowProbeTimeout)
	}
	// /models with a context_length is an OpenAI-compatible convention.
	// Skip native Anthropic/Gemini/local providers instead of waiting for a
	// predictable 401/404.
	switch p.Type {
	case types.ProviderOpenAI, types.ProviderOpenAIChatCompletions, types.ProviderOpenAIResponses, "":
	default:
		return 0
	}
	return probeModelContextWindow(client.NewFromProvider(p), model, modelContextWindowProbeTimeout)
}

// probeOllamaContextWindow reads the runtime context from Ollama's native API.
// /api/ps reports the loaded model's context_length; /api/show's parameters
// include num_ctx. Both are bounded and cached like the /models probe.
func probeOllamaContextWindow(baseURL, model string, timeout time.Duration) int {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	base = strings.TrimSuffix(base, "/v1")
	base = strings.TrimRight(base, "/")
	if base == "" || strings.TrimSpace(model) == "" {
		return 0
	}
	key := "ollama\x00" + base + "\x00" + model
	if window, ok := loadModelContextCache(key); ok {
		return window
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if window := ollamaRunningContext(ctx, base, model); window > 0 {
		storeModelContextCache(key, window, modelContextWindowCacheTTL)
		return window
	}
	if window := ollamaShowContext(ctx, base, model); window > 0 {
		storeModelContextCache(key, window, modelContextWindowCacheTTL)
		return window
	}
	storeModelContextCache(key, 0, modelContextWindowNegativeTTL)
	return 0
}

func ollamaRunningContext(ctx context.Context, base, model string) int {
	var resp struct {
		Models []struct {
			Name          string `json:"name"`
			Model         string `json:"model"`
			ContextLength int    `json:"context_length"`
		} `json:"models"`
	}
	if err := ollamaRequest(ctx, http.MethodGet, base+"/api/ps", nil, &resp); err != nil {
		return 0
	}
	for _, m := range resp.Models {
		if m.ContextLength > 0 && (ollamaModelMatches(m.Name, model) || ollamaModelMatches(m.Model, model)) {
			return m.ContextLength
		}
	}
	return 0
}

func ollamaShowContext(ctx context.Context, base, model string) int {
	body, err := json.Marshal(map[string]string{"model": model})
	if err != nil {
		return 0
	}
	var resp struct {
		Parameters string `json:"parameters"`
	}
	if err := ollamaRequest(ctx, http.MethodPost, base+"/api/show", body, &resp); err != nil {
		return 0
	}
	for _, line := range strings.Split(resp.Parameters, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "num_ctx" {
			if n, err := strconv.Atoi(fields[1]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

func ollamaRequest(ctx context.Context, method, url string, body []byte, out any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama %s: HTTP %d", url, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

func ollamaModelMatches(a, b string) bool {
	a = strings.TrimSuffix(strings.TrimSpace(a), ":latest")
	b = strings.TrimSuffix(strings.TrimSpace(b), ":latest")
	return a != "" && a == b
}

// fetchModelList returns GET /models for one provider, cached in-process.
// Both successes and failures are cached to keep an unavailable catalogue from
// stalling every /model or /provider switch.
func fetchModelList(c *client.Client, timeout time.Duration) ([]types.OpenAIModel, error) {
	if c == nil || c.BaseURL() == "" {
		return nil, errors.New("provider base URL is empty")
	}
	if timeout <= 0 {
		timeout = modelContextWindowProbeTimeout
	}
	key := strings.TrimRight(c.BaseURL(), "/")
	modelContextCacheMu.Lock()
	if entry, ok := modelListCache[key]; ok {
		if time.Now().Before(entry.expires) {
			modelContextCacheMu.Unlock()
			return entry.models, entry.err
		}
		delete(modelListCache, key)
	}
	modelContextCacheMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	models, err := c.WithContext(ctx).ListModelsOpenAI()
	ttl := modelContextWindowCacheTTL
	if err != nil {
		ttl = modelContextWindowNegativeTTL
		models = nil
	}
	modelContextCacheMu.Lock()
	modelListCache[key] = modelListCacheEntry{models: models, err: err, expires: time.Now().Add(ttl)}
	modelContextCacheMu.Unlock()
	return models, err
}

// modelListForProvider resolves a provider by name/default and returns its
// model catalogue. Used by /model and its Tab completion.
func modelListForProvider(providerName string, timeout time.Duration) ([]types.OpenAIModel, error) {
	p := providerForName(providerName)
	if p == nil {
		return nil, errors.New("provider is not configured")
	}
	switch p.Type {
	case types.ProviderOpenAI, types.ProviderOpenAIChatCompletions, types.ProviderOpenAIResponses, "":
	default:
		return nil, fmt.Errorf("provider type %q does not expose an OpenAI-compatible /models endpoint", p.Type)
	}
	return fetchModelList(client.NewFromProvider(p), timeout)
}

// probeModelContextWindow is the testable core. The cache key includes the
// provider base URL so switching providers cannot return another provider's
// window for the same model id.
func probeModelContextWindow(c *client.Client, model string, timeout time.Duration) int {
	if c == nil || strings.TrimSpace(model) == "" || c.BaseURL() == "" {
		return 0
	}
	if timeout <= 0 {
		timeout = modelContextWindowProbeTimeout
	}
	key := strings.TrimRight(c.BaseURL(), "/") + "\x00" + model
	if window, ok := loadModelContextCache(key); ok {
		return window
	}

	models, err := fetchModelList(c, timeout)
	if err != nil {
		storeModelContextCache(key, 0, modelContextWindowNegativeTTL)
		return 0
	}

	if window := findModelContextWindow(models, model); window > 0 {
		storeModelContextCache(key, window, modelContextWindowCacheTTL)
		return window
	}
	storeModelContextCache(key, 0, modelContextWindowNegativeTTL)
	return 0
}

// findModelContextWindow prefers an exact id match. If none exists, a unique
// suffix match (e.g. requested "gpt-4o" vs listed "openai/gpt-4o") is accepted;
// ambiguous suffix matches are rejected when their windows disagree.
func findModelContextWindow(models []types.OpenAIModel, model string) int {
	for _, m := range models {
		if strings.EqualFold(m.ID, model) {
			return m.ContextWindowTokens()
		}
	}

	requested := lastModelSegment(model)
	matches := make([]int, 0, 1)
	for _, m := range models {
		if strings.EqualFold(lastModelSegment(m.ID), requested) {
			if w := m.ContextWindowTokens(); w > 0 {
				matches = append(matches, w)
			}
		}
	}
	if len(matches) == 0 {
		return 0
	}
	first := matches[0]
	for _, w := range matches[1:] {
		if w != first {
			return 0 // ambiguous: do not guess
		}
	}
	return first
}

func lastModelSegment(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		return id[i+1:]
	}
	return id
}

func loadModelContextCache(key string) (int, bool) {
	modelContextCacheMu.Lock()
	defer modelContextCacheMu.Unlock()
	entry, ok := modelContextCache[key]
	if !ok {
		return 0, false
	}
	if time.Now().After(entry.expires) {
		delete(modelContextCache, key)
		return 0, false
	}
	return entry.window, true
}

func storeModelContextCache(key string, window int, ttl time.Duration) {
	modelContextCacheMu.Lock()
	defer modelContextCacheMu.Unlock()
	modelContextCache[key] = modelContextCacheEntry{window: window, expires: time.Now().Add(ttl)}
}

// resetModelContextCache is used by tests to isolate cases.
func resetModelContextCache() {
	modelContextCacheMu.Lock()
	defer modelContextCacheMu.Unlock()
	modelContextCache = map[string]modelContextCacheEntry{}
	modelListCache = map[string]modelListCacheEntry{}
}
