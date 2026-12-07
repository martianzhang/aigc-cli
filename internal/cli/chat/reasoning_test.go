package chat

import (
	"bytes"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/types"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

func TestNormalizeThinkingText(t *testing.T) {
	got := normalizeThinkingText("  a\n\n\n\nb\r\n\r\nc  ")
	if want := "a\nb\nc"; got != want {
		t.Errorf("normalizeThinkingText() = %q, want %q", got, want)
	}

	// Whitespace-only lines (including full-width spaces) are dropped too.
	got = normalizeThinkingText("a\n   \n\t\n\u3000\nb")
	if want := "a\nb"; got != want {
		t.Errorf("normalizeThinkingText(spaces) = %q, want %q", got, want)
	}
}

func TestReasoningWriterCollapsesBlankLines(t *testing.T) {
	var buf bytes.Buffer
	rw := &reasoningWriter{w: &buf}
	if _, err := rw.Write([]byte("a\n\n\n\nb\n   \n\t\nc\n")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	rw.EndReasoning()
	if want := reasoningPrefix + "a\nb\nc\n"; buf.String() != want {
		t.Errorf("output = %q, want %q", buf.String(), want)
	}
}

func TestReasoningWriterChunkedMatchesWhole(t *testing.T) {
	input := "a\n\n\n\nb\n   \n\t\nc\n\n\nd"
	var want bytes.Buffer
	whole := &reasoningWriter{w: &want}
	_, _ = whole.Write([]byte(input))
	whole.EndReasoning()

	for chunk := 1; chunk <= len(input); chunk++ {
		var got bytes.Buffer
		rw := &reasoningWriter{w: &got}
		for i := 0; i < len(input); i += chunk {
			end := min(i+chunk, len(input))
			_, _ = rw.Write([]byte(input[i:end]))
		}
		rw.EndReasoning()
		if got.String() != want.String() {
			t.Fatalf("chunk=%d output = %q, want %q", chunk, got.String(), want.String())
		}
	}
}

func TestReasoningWriterPrefixesOnceAndEndsLine(t *testing.T) {
	var buf bytes.Buffer
	rw := &reasoningWriter{w: &buf}

	if _, err := rw.Write([]byte("step ")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if _, err := rw.Write([]byte("one\nstep two")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	rw.EndReasoning()

	want := reasoningPrefix + "step one\nstep two\n"
	if got := buf.String(); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}

	// A second EndReasoning must not add another blank line.
	rw.EndReasoning()
	if got := buf.String(); got != want {
		t.Errorf("output after second EndReasoning = %q, want %q", got, want)
	}
}

func TestReasoningWriterDoesNotDoubleNewline(t *testing.T) {
	var buf bytes.Buffer
	rw := &reasoningWriter{w: &buf}
	if _, err := rw.Write([]byte("done\n")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	rw.EndReasoning()
	if got := buf.String(); got != reasoningPrefix+"done\n" {
		t.Errorf("output = %q, want no extra blank line", got)
	}
}

func TestPrintReasoning(t *testing.T) {
	var buf bytes.Buffer
	restore := ui.SetErr(&buf)
	defer restore()

	printReasoning(&types.ChatResponse{Choices: []types.ChatChoice{{
		Message: types.ChatMessage{Reasoning: "  why  "},
	}}})
	if got := buf.String(); got != reasoningPrefix+"why\n" {
		t.Errorf("output = %q, want %q", got, reasoningPrefix+"why\n")
	}

	buf.Reset()
	printReasoning(nil)
	printReasoning(&types.ChatResponse{Choices: []types.ChatChoice{{Message: types.ChatMessage{}}}})
	if buf.Len() != 0 {
		t.Errorf("empty reasoning wrote %q, want nothing", buf.String())
	}
}

func TestReasoningWriterEmptyWriteHasNoHeader(t *testing.T) {
	var buf bytes.Buffer
	rw := &reasoningWriter{w: &buf}
	if _, err := rw.Write(nil); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	rw.EndReasoning()
	if got := buf.String(); got != "" {
		t.Errorf("output = %q, want empty", got)
	}
}
