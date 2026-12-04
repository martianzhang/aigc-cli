package chat

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProbeOllamaContextWindowFromPS(t *testing.T) {
	resetModelContextCache()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = w.Write([]byte(`{"models":[{"name":"minicpm:latest","model":"minicpm:latest","context_length":8192}]}`))
		case "/api/show":
			_, _ = w.Write([]byte(`{"parameters":"num_ctx 4096\n"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if got := probeOllamaContextWindow(srv.URL+"/v1", "minicpm", time.Second); got != 8192 {
		t.Errorf("probeOllamaContextWindow() = %d, want 8192 from /api/ps", got)
	}
}

func TestProbeOllamaContextWindowFromShow(t *testing.T) {
	resetModelContextCache()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			_, _ = w.Write([]byte(`{"models":[]}`))
		case "/api/show":
			_, _ = w.Write([]byte(`{"parameters":"temperature 0.8\nnum_ctx 4096\n"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if got := probeOllamaContextWindow(srv.URL, "other-model", time.Second); got != 4096 {
		t.Errorf("probeOllamaContextWindow() = %d, want 4096 from /api/show", got)
	}
}

func TestProbeOllamaContextWindowUnavailable(t *testing.T) {
	resetModelContextCache()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv.Close()

	if got := probeOllamaContextWindow(srv.URL, "minicpm", time.Second); got != 0 {
		t.Errorf("probeOllamaContextWindow() = %d, want 0 on failure", got)
	}
}

func TestOllamaModelMatches(t *testing.T) {
	if !ollamaModelMatches("minicpm:latest", "minicpm") {
		t.Error("ollamaModelMatches() should ignore the :latest suffix")
	}
	if ollamaModelMatches("other:latest", "minicpm") {
		t.Error("ollamaModelMatches() matched a different model")
	}
}
