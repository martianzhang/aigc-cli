package chat

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/martianzhang/aigc-cli/internal/cliutil"
	"github.com/martianzhang/aigc-cli/internal/types"
)

const reasoningPrefix = "[thinking] "

// normalizeThinkingText keeps paragraph breaks but collapses runs of blank
// lines to at most one blank line. It is display-only: the raw reasoning is
// never fed back to the model.
func normalizeThinkingText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		// Drop blank lines entirely; a "blank" line may still contain spaces,
		// tabs or full-width spaces from the model.
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// reasoningWriter streams a thinking model's reasoning trace to stderr with a
// one-time prefix. The final answer still goes to stdout, so piped output stays
// clean while an interactive terminal shows progress during a long thinking
// phase.
type reasoningWriter struct {
	w           io.Writer
	open        bool
	lastNewline bool
	lineHasText bool
	spaces      []byte // buffered trailing whitespace on the current line
}

func newReasoningWriter() *reasoningWriter {
	return &reasoningWriter{w: cliutil.Stderr()}
}

func (r *reasoningWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	var out strings.Builder
	flushSpaces := func() {
		if len(r.spaces) > 0 {
			out.Write(r.spaces)
			r.spaces = r.spaces[:0]
		}
	}
	for _, c := range p {
		switch c {
		case '\r':
			continue
		case '\n':
			if r.lineHasText {
				flushSpaces()
				out.WriteByte('\n')
				r.lineHasText = false
				r.lastNewline = true
			} else {
				// Blank line: discard its whitespace and do not emit it.
				r.spaces = r.spaces[:0]
			}
		case ' ', '\t':
			r.spaces = append(r.spaces, c)
		default:
			if !r.lineHasText {
				flushSpaces()
				r.lineHasText = true
			} else {
				flushSpaces()
			}
			out.WriteByte(c)
			r.lastNewline = false
		}
	}
	if out.Len() == 0 {
		return len(p), nil
	}
	if !r.open {
		r.open = true
		if _, err := io.WriteString(r.w, reasoningPrefix); err != nil {
			return 0, err
		}
	}
	if _, err := io.WriteString(r.w, out.String()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// EndReasoning terminates the thinking line when the final answer starts (or
// the stream ends), so content never lands on the same line as the trace.
func (r *reasoningWriter) EndReasoning() {
	if !r.open {
		return
	}
	r.open = false
	if !r.lastNewline {
		fmt.Fprintln(r.w)
	}
}

// printReasoning prints a complete reasoning trace from a non-streaming
// response to stderr.
func printReasoning(result *types.ChatResponse) {
	if result == nil || len(result.Choices) == 0 {
		return
	}
	trace := strings.TrimSpace(result.Choices[0].Message.Reasoning)
	if trace == "" {
		return
	}
	fmt.Fprintf(cliutil.Stderr(), "%s%s\n", reasoningPrefix, trace)
}
