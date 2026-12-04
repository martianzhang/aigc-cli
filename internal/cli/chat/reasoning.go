package chat

import (
	"fmt"
	"io"
	"strings"

	"github.com/martianzhang/aigc-cli/internal/cliutil"
	"github.com/martianzhang/aigc-cli/internal/types"
)

const reasoningPrefix = "[thinking] "

// reasoningWriter streams a thinking model's reasoning trace to stderr with a
// one-time prefix. The final answer still goes to stdout, so piped output stays
// clean while an interactive terminal shows progress during a long thinking
// phase.
type reasoningWriter struct {
	w           io.Writer
	open        bool
	lastNewline bool
}

func newReasoningWriter() *reasoningWriter {
	return &reasoningWriter{w: cliutil.Stderr()}
}

func (r *reasoningWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if !r.open {
		r.open = true
		r.lastNewline = false
		if _, err := io.WriteString(r.w, reasoningPrefix); err != nil {
			return 0, err
		}
	}
	n, err := r.w.Write(p)
	if n > 0 {
		r.lastNewline = p[n-1] == '\n'
	}
	return n, err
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
