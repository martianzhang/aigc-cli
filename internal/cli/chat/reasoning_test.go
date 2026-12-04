package chat

import (
	"bytes"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/types"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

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
