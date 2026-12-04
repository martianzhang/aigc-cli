package agent

import (
	"fmt"
	"sync"
	"unicode/utf8"
)

// MaxToolOutputBytes caps how much of a single tool result reaches the model
// and the in-memory conversation history. The session file has its own, much
// smaller cap (DefaultToolOutputMaxBytes); this one protects process memory and
// the next API request. One MiB is far larger than a useful model context while
// still preventing a fast producer from OOMing the CLI.
const MaxToolOutputBytes = 1 << 20

// shellOutputMarkerReserve leaves room for the truncation marker so the shell
// writer stops just short of MaxToolOutputBytes. The dispatch-level cap then
// sees an already-bounded string and does not truncate the marker itself.
const shellOutputMarkerReserve = 512

// CapToolOutput truncates an oversized tool result at a rune boundary and
// appends a marker explaining how much was omitted.
func CapToolOutput(s string) string {
	if len(s) <= MaxToolOutputBytes {
		return s
	}
	cut := MaxToolOutputBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + fmt.Sprintf(
		"\n\n[output truncated: showing %d of %d bytes; redirect to a file or use read/grep for the rest]",
		cut, len(s))
}

// toolBudgetMarkerReserve leaves room for the truncation marker when a result
// is capped by the model's remaining context budget.
const toolBudgetMarkerReserve = 64

// truncateToTokens returns the longest prefix of s whose estimated token count
// does not exceed maxTokens, the token count of that prefix, and whether any
// content was dropped.
func truncateToTokens(s string, maxTokens int) (string, int, bool) {
	if maxTokens < 0 {
		return s, EstimateTokens(s), false
	}
	if maxTokens == 0 {
		return "", 0, s != ""
	}
	ascii, wide := 0, 0
	cut := 0
	shown := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if size <= 0 {
			size = 1
		}
		if r < 0x80 {
			ascii++
		} else {
			wide++
		}
		tokens := (ascii+3)/4 + wide
		if tokens > maxTokens {
			break
		}
		cut = i + size
		shown = tokens
		i += size
	}
	return s[:cut], shown, cut < len(s)
}

// CapToolOutputToBudget truncates a tool result to the model's remaining
// context budget (estimated tokens). A negative maxTokens means the window is
// unknown: the old 1 MiB byte cap still applies. Zero means the budget is
// exhausted. The bool reports whether content was dropped.
func CapToolOutputToBudget(s string, maxTokens int) (string, bool) {
	if maxTokens < 0 {
		return CapToolOutput(s), len(s) > MaxToolOutputBytes
	}
	if maxTokens == 0 {
		return "[tool output omitted: context budget exhausted; compact the conversation or use a narrower request]", true
	}
	if EstimateTokens(s) <= maxTokens {
		return s, false
	}
	contentBudget := maxTokens - toolBudgetMarkerReserve
	if contentBudget < 0 {
		contentBudget = 0
	}
	prefix, shown, truncated := truncateToTokens(s, contentBudget)
	if !truncated {
		return s, false
	}
	return prefix + fmt.Sprintf(
		"\n\n[truncated: ~%d of ~%d tokens shown; context budget %d. Use a narrower request or read with offset.]",
		shown, EstimateTokens(s), maxTokens), true
}

// cappedOutput is an io.Writer that keeps at most limit bytes while counting
// everything written. It lets a shell command stream into a fixed-size buffer
// instead of accumulating its full stdout/stderr in memory.
type cappedOutput struct {
	mu    sync.Mutex
	buf   []byte
	limit int
	total int64
}

func newCappedOutput(limit int) *cappedOutput {
	if limit <= 0 {
		limit = MaxToolOutputBytes
	}
	return &cappedOutput{limit: limit}
}

// Write never returns a short write: os/exec treats n < len(p) as
// io.ErrShortWrite and would abort the child's copy loop.
func (c *cappedOutput) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total += int64(len(p))
	if room := c.limit - len(c.buf); room > 0 {
		if len(p) <= room {
			c.buf = append(c.buf, p...)
		} else {
			c.buf = append(c.buf, p[:room]...)
		}
	}
	return len(p), nil
}

func (c *cappedOutput) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := string(c.buf)
	if c.total > int64(len(c.buf)) {
		s += fmt.Sprintf(
			"\n\n[output truncated: showing %d of %d bytes; redirect to a file or use read/grep for the rest]",
			len(c.buf), c.total)
	}
	return s
}
