package client

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/types"
)

// TestChatCompletionStreamReasoning covers Ollama's OpenAI-compatible stream:
// thinking tokens arrive in delta.reasoning while content stays empty. They must
// be accumulated on the message and forwarded to the reasoning writer, not
// mixed into the answer.
func TestChatCompletionStreamReasoning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		write := func(s string) {
			_, _ = io.WriteString(w, s)
			if flusher != nil {
				flusher.Flush()
			}
		}
		write("data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"reasoning\":\"Let me \"}}]}\n\n")
		write("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"\",\"reasoning\":\"think.\"}}]}\n\n")
		write("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Hi\"}}]}\n\n")
		write("data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		write("data: [DONE]\n\n")
	}))
	defer srv.Close()

	var out, reasoning bytes.Buffer
	c := NewWithProvider("sk-test", srv.URL, "", types.ProviderOllama)
	res, err := c.ChatCompletion(&types.ChatRequest{
		Model:           "minicpm",
		Messages:        []types.ChatMessage{{Role: "user", Content: "hi"}},
		Stream:          true,
		OutputWriter:    &out,
		ReasoningWriter: &reasoning,
	})
	if err != nil {
		t.Fatalf("ChatCompletion() error = %v", err)
	}
	if got := out.String(); got != "Hi\n" {
		t.Errorf("answer output = %q, want %q", got, "Hi\n")
	}
	if got := reasoning.String(); got != "Let me think.\n" {
		t.Errorf("reasoning output = %q, want %q", got, "Let me think.\n")
	}
	msg := res.Choices[0].Message
	if msg.Reasoning != "Let me think." {
		t.Errorf("Message.Reasoning = %q, want %q", msg.Reasoning, "Let me think.")
	}
	if msg.Content != "Hi" {
		t.Errorf("Message.Content = %q, want %q", msg.Content, "Hi")
	}
}

// TestChatCompletionStreamReasoningContentAlias guards the DeepSeek/OpenRouter
// spelling (delta.reasoning_content), which some OpenAI-compatible providers use
// instead of Ollama's delta.reasoning.
func TestChatCompletionStreamReasoningContentAlias(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		write := func(s string) {
			_, _ = io.WriteString(w, s)
			if flusher != nil {
				flusher.Flush()
			}
		}
		write("data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"step\"}}]}\n\n")
		write("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"}}]}\n\n")
		write("data: [DONE]\n\n")
	}))
	defer srv.Close()

	var out, reasoning bytes.Buffer
	c := NewWithProvider("sk-test", srv.URL, "", types.ProviderOpenAI)
	res, err := c.ChatCompletion(&types.ChatRequest{
		Model:           "m",
		Messages:        []types.ChatMessage{{Role: "user", Content: "hi"}},
		Stream:          true,
		OutputWriter:    &out,
		ReasoningWriter: &reasoning,
	})
	if err != nil {
		t.Fatalf("ChatCompletion() error = %v", err)
	}
	if got := reasoning.String(); got != "step\n" {
		t.Errorf("reasoning output = %q, want %q", got, "step\n")
	}
	if got := res.Choices[0].Message.Reasoning; got != "step" {
		t.Errorf("Message.Reasoning = %q, want %q", got, "step")
	}
	if got := out.String(); got != "ok\n" {
		t.Errorf("answer output = %q, want %q", got, "ok\n")
	}
}

// TestChatCompletionNonStreamReasoning ensures the non-streaming response shape
// (message.reasoning) reaches the caller.
func TestChatCompletionNonStreamReasoning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"c1","model":"minicpm","choices":[{"index":0,"message":{"role":"assistant","content":"Hi","reasoning":"why"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	c := NewWithProvider("sk-test", srv.URL, "", types.ProviderOllama)
	res, err := c.ChatCompletion(&types.ChatRequest{
		Model:    "minicpm",
		Messages: []types.ChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("ChatCompletion() error = %v", err)
	}
	if got := res.Choices[0].Message.Reasoning; got != "why" {
		t.Errorf("Message.Reasoning = %q, want %q", got, "why")
	}
	if got := res.Choices[0].Message.Content; got != "Hi" {
		t.Errorf("Message.Content = %q, want %q", got, "Hi")
	}
}
