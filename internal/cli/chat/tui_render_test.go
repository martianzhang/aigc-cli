package chat

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/martianzhang/aigc-cli/internal/mdrender"
	"github.com/martianzhang/aigc-cli/internal/types"
)

var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string { return ansiEscape.ReplaceAllString(s, "") }

// widestLine returns the display width of the widest line of s, which must
// already be ANSI-free (callers pass stripANSI output).
func widestLine(s string) int {
	widest := 0
	for _, line := range strings.Split(s, "\n") {
		widest = max(widest, lipgloss.Width(line))
	}
	return widest
}

// TestRenderMessageBlockFullHeightBar guards that the coloured left bar runs
// down every line of a message, not just the role label, and that multi-line
// bodies keep the same indent.
func TestRenderMessageBlockFullHeightBar(t *testing.T) {
	m := newTestModel(t)
	cases := []struct{ name, role, label string }{
		{"user", "user", "You:"},
		{"assistant", "assistant", "Assistant:"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered, _ := m.renderOneMessage(message{
				role:    tc.role,
				content: "第一行\n第二行",
			})
			lines := strings.Split(stripANSI(rendered), "\n")

			want := []string{"┃ " + tc.label, "┃ 第一行", "┃ 第二行"}
			if len(lines) != len(want) {
				t.Fatalf("got %d lines, want %d: %q", len(lines), len(want), lines)
			}
			for i := range want {
				if strings.TrimRight(lines[i], " ") != want[i] {
					t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
				}
			}
		})
	}
}

// TestRenderOneMessageTrimsBlankLines guards that newlines streamed at the
// start or end of a reply do not show up as empty rows.
func TestRenderOneMessageTrimsBlankLines(t *testing.T) {
	m := newTestModel(t)
	cases := []struct {
		name, role, content, want string
	}{
		{"assistant leading and trailing", "assistant", "\n\n答案是 42。\n\n", "┃ Assistant:\n┃ 答案是 42。"},
		{"assistant trailing newline", "assistant", "答案是 42。\n", "┃ Assistant:\n┃ 答案是 42。"},
		{"user trailing newline", "user", "问题？\n", "┃ You:\n┃ 问题？"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered, _ := m.renderOneMessage(message{role: tc.role, content: tc.content})
			got := stripANSI(rendered)
			lines := strings.Split(got, "\n")
			for i := range lines {
				lines[i] = strings.TrimRight(lines[i], " ")
			}
			if joined := strings.Join(lines, "\n"); joined != tc.want {
				t.Errorf("rendered = %q, want %q", joined, tc.want)
			}
		})
	}
}

// TestAgentDoneTrimsStreamedWhitespace guards the flush path: blank lines at
// the edges of the accumulated stream must not reach the stored message.
func TestAgentDoneTrimsStreamedWhitespace(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 3

	updated, _ := m.Update(streamChunk{turn: 3, text: "\n\n答案是 42。\n\n"})
	m = updated.(*chatModel)
	updated, _ = m.Update(agentDone{turn: 3, history: []types.ChatMessage{{Role: "assistant", Content: "答案是 42。"}}})
	m = updated.(*chatModel)

	last := m.messages[len(m.messages)-1]
	if last.role != "assistant" {
		t.Fatalf("last message role = %q, want assistant", last.role)
	}
	if last.content != "答案是 42。" {
		t.Errorf("assistant content = %q, want %q", last.content, "答案是 42。")
	}
	if strings.Contains(m.msgCache, "\n\n\n") {
		t.Errorf("rendered transcript has extra blank lines:\n%s", m.msgCache)
	}
}

// TestStreamPreviewUsesMessageBlock guards that the live preview has the same
// label and left bar as the finished message, so nothing jumps when the turn
// ends.
func TestStreamPreviewUsesMessageBlock(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 1

	updated, _ := m.Update(streamChunk{turn: 1, text: "\n\n正在生成"})
	m = updated.(*chatModel)

	lines := strings.Split(stripANSI(m.renderMessagesWithStream()), "\n")
	tail := lines[len(lines)-2:]
	want := []string{"┃ Assistant:", "┃ 正在生成"}
	for i := range want {
		if strings.TrimRight(tail[i], " ") != want[i] {
			t.Errorf("preview line %d = %q, want %q", i, tail[i], want[i])
		}
	}
}

// TestReasoningChunkRendersThinkingBlock guards that a thinking model's trace
// is visible while it streams, sits above the answer, and is flushed into the
// transcript without entering history.
func TestReasoningChunkRendersThinkingBlock(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 5

	updated, _ := m.Update(reasoningChunk{turn: 5, text: "第一步"})
	m = updated.(*chatModel)

	rendered := stripANSI(m.renderMessagesWithStream())
	if !strings.Contains(rendered, "┃ Thinking:") || !strings.Contains(rendered, "第一步") {
		t.Fatalf("reasoning preview missing thinking block:\n%s", rendered)
	}
	if strings.Contains(rendered, "Assistant:") {
		t.Fatalf("reasoning-only preview should not show an answer block:\n%s", rendered)
	}

	updated, _ = m.Update(reasoningDone{turn: 5})
	m = updated.(*chatModel)
	if m.reasoningBuf.Len() != 0 {
		t.Errorf("reasoning buffer = %q, want empty after reasoningDone", m.reasoningBuf.String())
	}
	if last := m.messages[len(m.messages)-1]; last.role != "thinking" {
		t.Fatalf("reasoningDone did not move the trace into the transcript: %+v", last)
	}

	updated, _ = m.Update(streamChunk{turn: 5, text: "答案"})
	m = updated.(*chatModel)
	rendered = stripANSI(m.renderMessagesWithStream())
	thinkAt := strings.Index(rendered, "Thinking:")
	asstAt := strings.Index(rendered, "Assistant:")
	if thinkAt < 0 || asstAt < 0 || thinkAt > asstAt {
		t.Fatalf("thinking block must precede the answer:\n%s", rendered)
	}

	updated, _ = m.Update(agentDone{turn: 5, history: []types.ChatMessage{{Role: "assistant", Content: "答案"}}})
	m = updated.(*chatModel)
	if m.reasoningBuf.Len() != 0 {
		t.Errorf("reasoning buffer = %q, want empty after the turn", m.reasoningBuf.String())
	}
	n := len(m.messages)
	if n < 2 || m.messages[n-2].role != "thinking" || m.messages[n-2].content != "第一步" {
		t.Fatalf("transcript did not keep the thinking block: %+v", m.messages)
	}
	if m.messages[n-1].role != "assistant" || m.messages[n-1].content != "答案" {
		t.Errorf("last message = %+v, want the assistant answer", m.messages[n-1])
	}
}

func TestThinkingBlockCollapsedByDefault(t *testing.T) {
	m := newTestModel(t)
	msg := message{role: "thinking", content: "first line\nsecond line\nthird line"}

	collapsed, _ := m.renderOneMessage(msg)
	collapsed = stripANSI(collapsed)
	if !strings.Contains(collapsed, "first line") || !strings.Contains(collapsed, "3 lines") {
		t.Errorf("collapsed thinking = %q, want first line and line count", collapsed)
	}
	if strings.Contains(collapsed, "second line") {
		t.Errorf("collapsed thinking leaked the full trace: %q", collapsed)
	}

	msg.expanded = true
	expanded, _ := m.renderOneMessage(msg)
	if !strings.Contains(stripANSI(expanded), "second line") {
		t.Errorf("expanded thinking missing the full trace: %q", stripANSI(expanded))
	}
}

func TestClickConfirmBoxExpandsToolCard(t *testing.T) {
	m := newTestModel(t)
	m.messages = append(m.messages, message{
		role:    "tool",
		tool:    "bash",
		content: strings.Repeat("line\n", 30),
	})
	m.pending = &pendingConfirm{
		name:    "bash",
		summary: "bash x",
		detail:  "cat <<EOF\nline1\nline2",
		reply:   make(chan confirmReply, 1),
	}
	m.syncLayout()
	m.refreshViewport()

	// First command row inside the confirm box.
	y := 1 + m.viewport.Height + 2
	updated, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, Y: y})
	m = updated.(*chatModel)
	if last := m.messages[len(m.messages)-1]; !last.expanded {
		t.Error("click on the confirm-box command preview did not expand the tool card")
	}
}

func TestCtrlOExpandsToolCardWhileConfirming(t *testing.T) {
	m := newTestModel(t)
	m.messages = append(m.messages, message{
		role:    "tool",
		tool:    "bash",
		content: strings.Repeat("line\n", 30),
	})
	m.pending = &pendingConfirm{name: "bash", summary: "bash x", reply: make(chan confirmReply, 1)}
	m.syncLayout()
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = updated.(*chatModel)
	if last := m.messages[len(m.messages)-1]; !last.expanded {
		t.Error("Ctrl+O did not expand the tool card while confirming")
	}
}

func TestClickExpandsToolCardWhileConfirming(t *testing.T) {
	m := newTestModel(t)
	m.messages = append(m.messages, message{
		role:    "tool",
		tool:    "bash",
		content: strings.Repeat("line\n", 30),
	})
	m.pending = &pendingConfirm{name: "bash", summary: "bash x", reply: make(chan confirmReply, 1)}
	m.syncLayout()
	m.refreshViewport()
	m.viewport.GotoTop()

	var line int
	for _, r := range m.msgRanges {
		if r.role == "tool" {
			line = r.start
			break
		}
	}
	y := line + 1 // transcriptLineAt subtracts the one-row header
	if y >= m.viewport.Height {
		t.Skipf("tool card at row %d is outside the %d-row test viewport", y, m.viewport.Height)
	}

	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, Y: y})
	updated, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, Y: y})
	m = updated.(*chatModel)
	if last := m.messages[len(m.messages)-1]; !last.expanded {
		t.Error("click did not expand the tool card while confirming")
	}
}

func TestClickExpandsLiveThinkingThroughMouse(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 1
	m.reasoningBuf.WriteString("first line\nsecond line\nthird line")
	m.renderMessagesWithStream()
	y := m.liveThinkStart + 1 // transcriptLineAt subtracts the one-row header
	if y >= m.viewport.Height {
		t.Skipf("live preview at row %d is outside the %d-row test viewport", y, m.viewport.Height)
	}

	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, Y: y})
	updated, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, Y: y})
	m = updated.(*chatModel)
	if !m.thinkingExpanded {
		t.Error("mouse click did not expand the live thinking preview")
	}
}

func TestClickExpandsLiveThinking(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 1
	m.reasoningBuf.WriteString("first line\nsecond line\nthird line")
	m.renderMessagesWithStream() // populate the live preview line range
	if m.liveThinkEnd < m.liveThinkStart {
		t.Fatalf("live thinking range = %d..%d, want a valid range", m.liveThinkStart, m.liveThinkEnd)
	}
	if !m.toggleToolAtLine(m.liveThinkStart) {
		t.Fatal("click on the live thinking preview did not toggle")
	}
	if !m.thinkingExpanded {
		t.Error("click did not expand the live thinking preview")
	}
}

func TestToggleExpandsLiveThinking(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 1
	m.reasoningBuf.WriteString("first line\nsecond line\nthird line")

	m.toggleLastToolExpanded()
	if !m.thinkingExpanded {
		t.Fatal("toggle did not expand the live thinking preview")
	}
	if !strings.Contains(stripANSI(m.renderMessagesWithStream()), "second line") {
		t.Error("expanded live preview is missing the full trace")
	}
}

func TestToggleExpandsThinking(t *testing.T) {
	m := newTestModel(t)
	m.messages = []message{{role: "thinking", content: "a\nb"}}
	m.toggleLastToolExpanded()
	if !m.messages[0].expanded {
		t.Error("toggle did not expand the thinking block")
	}
	m.toggleLastToolExpanded()
	if m.messages[0].expanded {
		t.Error("toggle did not collapse the thinking block")
	}
}

// TestRenderMessageBlockEmptyBody guards that an empty reply (or one that was
// only whitespace) renders just the label, without a stray blank row.
func TestRenderMessageBlockEmptyBody(t *testing.T) {
	m := newTestModel(t)
	rendered, _ := m.renderOneMessage(message{role: "assistant", content: "  \n"})
	got := stripANSI(rendered)
	if got != "┃ Assistant:" {
		t.Errorf("rendered = %q, want %q", got, "┃ Assistant:")
	}
}

// TestStreamPreviewWithoutCachedMessages guards the first turn after a clear:
// with an empty transcript the preview must not start with a blank line.
func TestStreamPreviewWithoutCachedMessages(t *testing.T) {
	m := newTestModel(t)
	m.messages = nil
	m.refreshViewport()
	m.streamBuf.WriteString("\n答案")

	got := stripANSI(m.renderMessagesWithStream())
	lines := strings.Split(got, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	if got := strings.Join(lines, "\n"); got != "┃ Assistant:\n┃ 答案" {
		t.Errorf("rendered = %q, want %q", got, "┃ Assistant:\n┃ 答案")
	}
}

// TestWelcomeBannerStaysInTranscript guards that the logo/shortcut banner is
// not thrown away when the first message is sent.
func TestWelcomeBannerStaysInTranscript(t *testing.T) {
	m := newTestModel(t)
	m.appendUserMessage("你好", nil)
	m.refreshViewport()

	if len(m.messages) != 2 || m.messages[0].role != "system" {
		t.Fatalf("messages = %+v, want the banner followed by the user message", m.messages)
	}
	flat := stripANSI(m.msgCache)
	if !strings.Contains(flat, "Type a message to start chatting") {
		t.Errorf("welcome banner missing from transcript:\n%s", flat)
	}
	if !strings.Contains(flat, "┃ You:") || !strings.Contains(flat, "你好") {
		t.Errorf("user message missing from transcript:\n%s", flat)
	}
}

// TestAppendUserMessageKeepsWarnings guards that @mention warnings land in the
// transcript right after the user message.
func TestAppendUserMessageKeepsWarnings(t *testing.T) {
	m := newTestModel(t)
	m.appendUserMessage("见 @missing.bin", []string{"missing.bin: file not found"})

	if len(m.messages) != 3 {
		t.Fatalf("messages = %d, want banner + user + warning", len(m.messages))
	}
	if got := m.messages[2]; got.role != "system" || !strings.Contains(got.content, "file not found") {
		t.Errorf("warning message = %+v", got)
	}
}

// TestBodyWidthUnset guards the pre-resize case: without a terminal width there
// is nothing to wrap against, so wrapping must be a no-op.
func TestBodyWidthUnset(t *testing.T) {
	m := newTestModel(t)
	m.width = 0
	if got := m.bodyWidth(); got != 0 {
		t.Errorf("bodyWidth = %d, want 0", got)
	}
	if got, _ := mdrender.WrapANSI("abc", m.bodyWidth()); got != "abc" {
		t.Errorf("wrapANSI = %q, want it unchanged", got)
	}
}

// TestWrapANSIWrapsCJK guards that long runs without spaces (Chinese text,
// URLs) are broken instead of being truncated by the viewport.
func TestWrapANSIWrapsCJK(t *testing.T) {
	got, _ := mdrender.WrapANSI(strings.Repeat("很长的中文说明", 12), 20)
	lines := strings.Split(got, "\n")
	if len(lines) < 2 {
		t.Fatalf("long CJK text was not wrapped: %q", got)
	}
	for _, line := range lines {
		if w := lipgloss.Width(line); w > 20 {
			t.Errorf("line width = %d, want <= 20: %q", w, line)
		}
	}
}

// TestWrapANSIKeepsColour guards that the active style is re-applied after an
// inserted break, so wrapped text does not turn uncoloured.
func TestWrapANSIKeepsColour(t *testing.T) {
	got, _ := mdrender.WrapANSI("\x1b[31m"+strings.Repeat("红色中文", 10)+"\x1b[0m", 10)
	lines := strings.Split(got, "\n")
	if len(lines) < 2 {
		t.Fatalf("styled text was not wrapped: %q", got)
	}
	for i, line := range lines[1:] {
		if !strings.HasPrefix(line, "\x1b[31m") {
			t.Errorf("line %d lost its colour: %q", i, line)
		}
	}
}

// TestRenderMessageBlockWrapsCJKMarkdown guards the end-to-end width: a long
// Chinese markdown paragraph must fit the message area, including the bar.
func TestRenderMessageBlockWrapsCJKMarkdown(t *testing.T) {
	m := newTestModel(t)
	m.width = 40
	body := "**说明：**" + strings.Repeat("这是一段很长的中文说明。", 6)

	rendered, _ := m.renderOneMessage(message{role: "assistant", content: body})
	flat := stripANSI(rendered)
	for _, line := range strings.Split(flat, "\n") {
		if w := lipgloss.Width(strings.TrimRight(line, " ")); w > m.bodyWidth()+2 {
			t.Errorf("line width = %d, want <= %d: %q", w, m.bodyWidth()+2, line)
		}
	}
}

// TestInputBoxHeightFollowsDraft guards that the visible input box starts at
// one row, grows with the draft, and never exceeds maxInputLines.
func TestInputBoxHeightFollowsDraft(t *testing.T) {
	m := newTestModel(t)
	if got := m.inputRows; got != 1 {
		t.Fatalf("empty input rows = %d, want 1", got)
	}
	if got := m.viewport.Height; got != 24-1-3 {
		t.Errorf("viewport height = %d, want %d", got, 24-1-3)
	}

	m.input.SetValue("one\ntwo\nthree")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := m.inputRows; got != 3 {
		t.Errorf("3-line draft rows = %d, want 3", got)
	}
	if got := m.viewport.Height; got != 24-3-3 {
		t.Errorf("viewport height = %d, want %d", got, 24-3-3)
	}
	if _, rows := m.inputBlock(); rows != 3 {
		t.Errorf("rendered input rows = %d, want 3", rows)
	}

	m.input.SetValue(strings.Repeat("line\n", 9) + "line")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := m.inputRows; got != maxInputLines {
		t.Errorf("long draft rows = %d, want %d", got, maxInputLines)
	}

	m.input.Reset()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := m.inputRows; got != 1 {
		t.Errorf("rows after reset = %d, want 1", got)
	}
}

// TestViewFillsTerminalHeight guards that the chrome (header + input + status)
// and the viewport always add up to the terminal height, with no blank rows.
func TestViewFillsTerminalHeight(t *testing.T) {
	m := newTestModel(t)
	m.messages = append(m.messages, message{role: "user", content: "hi"})
	m.refreshViewport()

	if got := strings.Count(m.View(), "\n") + 1; got != m.height {
		t.Errorf("view has %d lines, want %d", got, m.height)
	}
}

// TestViewFitsWithConfirmBox guards that the taller tool-confirmation box also
// fits: the viewport gives up the rows it needs.
func TestViewFitsWithConfirmBox(t *testing.T) {
	m := newTestModel(t)
	m.pending = &pendingConfirm{name: "bash", detail: "one\ntwo\nthree\nfour"}
	m.syncLayout()

	if got := strings.Count(m.View(), "\n") + 1; got != m.height {
		t.Errorf("view has %d lines, want %d:\n%s", got, m.height, stripANSI(m.View()))
	}
}

// TestSeparatorAboveInputBox guards the visual anchor above the input: a rule
// spanning the terminal width sits directly above the box, then the status bar.
func TestSeparatorAboveInputBox(t *testing.T) {
	m := newTestModel(t)
	m.messages = append(m.messages, message{role: "user", content: "hi"})
	m.refreshViewport()

	lines := strings.Split(stripANSI(m.View()), "\n")
	if len(lines) != m.height {
		t.Fatalf("view has %d lines, want %d", len(lines), m.height)
	}
	sep := lines[len(lines)-3]
	if sep == "" || strings.Trim(sep, "─") != "" {
		t.Errorf("separator line = %q, want only ─ characters", sep)
	}
	if got := lipgloss.Width(sep); got != m.width-2 {
		t.Errorf("separator width = %d, want %d", got, m.width-2)
	}
	if input := lines[len(lines)-2]; !strings.HasPrefix(input, "┃") {
		t.Errorf("line below the separator = %q, want the input box", input)
	}
}

// TestViewFitsNarrowTerminal guards the same invariant on a narrow terminal
// with a draft: a long model name must not wrap the header into two rows.
func TestViewFillsNarrowTerminal(t *testing.T) {
	m := newTestModel(t)
	m.ready = false
	m.model = "a-very-long-model-name-that-does-not-fit"
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	m.input.SetValue("第一行\n第二行")
	m.syncLayout()

	if got := strings.Count(m.View(), "\n") + 1; got != 16 {
		t.Errorf("view has %d lines, want 16:\n%s", got, stripANSI(m.View()))
	}
}

// TestRenderMarkdownWrapsToMessageWidth guards that markdown is wrapped to the
// message area instead of glamour's fixed 80-column default.
func TestRenderMarkdownWrapsToMessageWidth(t *testing.T) {
	m := newTestModel(t)
	m.width = 50
	body := "**Summary:** " + strings.Repeat("this sentence is long enough to need wrapping. ", 5)

	rendered, _ := m.renderOneMessage(message{role: "assistant", content: body})
	for _, line := range strings.Split(stripANSI(rendered), "\n") {
		if w := lipgloss.Width(strings.TrimRight(line, " ")); w > m.bodyWidth()+2 {
			t.Errorf("rendered line width = %d, want <= %d: %q", w, m.bodyWidth()+2, line)
		}
	}
}

// TestRenderMarkdownKeepsNarrowTableNarrow guards that a table sized from its
// content is not spread across the whole message area: two columns would end up
// on opposite sides of the screen with an empty gap between them.
func TestRenderMarkdownKeepsNarrowTableNarrow(t *testing.T) {
	m := newTestModel(t)
	m.width = 100
	body := "对比：\n\n| 名称 | 说明 |\n|---|---|\n| alpha | 第一个 |\n| beta | 第二个 |\n"

	rendered := stripANSI(m.renderMarkdown(body))
	if widest := widestLine(rendered); widest > 20 {
		t.Errorf("narrow table rendered %d columns wide, want <= 20:\n%s", widest, rendered)
	}
	if !strings.Contains(rendered, "对比：") {
		t.Errorf("prose around the table was lost:\n%s", rendered)
	}
}

// TestRenderMarkdownWrapsWideTable guards the other side: a table that does not
// fit the message area is rendered at that width, so its cells wrap instead of
// overflowing the viewport.
func TestRenderMarkdownWrapsWideTable(t *testing.T) {
	m := newTestModel(t)
	m.width = 60
	body := "| a | b |\n|---|---|\n| 1 | " + strings.Repeat("很长的说明 ", 20) + " |\n"

	rendered := stripANSI(m.renderMarkdown(body))
	if widest := widestLine(rendered); widest > max(m.bodyWidth(), 20) {
		t.Errorf("wide table rendered %d columns wide, want <= %d:\n%s", widest, max(m.bodyWidth(), 20), rendered)
	}
	if lines := strings.Split(rendered, "\n"); len(lines) < 3 {
		t.Errorf("wide table lost its rows:\n%s", rendered)
	}
}

// TestRenderMarkdownIgnoresTableInCodeFence guards that a markdown sample
// inside a fenced block is left verbatim instead of being rendered as a table.
func TestRenderMarkdownIgnoresTableInCodeFence(t *testing.T) {
	m := newTestModel(t)
	body := "示例：\n\n```md\n| a | b |\n|---|---|\n| 1 | 2 |\n```\n\n完成\n"

	rendered := stripANSI(m.renderMarkdown(body))
	if !strings.Contains(rendered, "|---|---|") {
		t.Errorf("fenced table was rendered instead of kept verbatim:\n%s", rendered)
	}
}

// TestRenderMarkdownTableDoesNotBreakProse guards that the prose around a table
// is still rendered: splitting the message must not drop or merge blocks.
func TestRenderMarkdownTableKeepsSurroundingBlocks(t *testing.T) {
	m := newTestModel(t)
	body := "前文 **加粗**\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n- 列表项\n"

	rendered := stripANSI(m.renderMarkdown(body))
	for _, want := range []string{"前文 加粗", " a │ b", "• 列表项"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("missing %q in:\n%s", want, rendered)
		}
	}
}

// TestToolBoundaryFlushesAssistantNarration guards that text streamed before a
// tool call stays above that tool's card. Before this, every iteration's text
// was accumulated and flushed as one assistant message after all tool cards, so
// pre-tool narration looked like the final conclusion (and often contradicted
// the tool output).
func TestToolBoundaryFlushesAssistantNarration(t *testing.T) {
	m := newTestModel(t)
	m.turnID = 1

	updated, _ := m.Update(streamChunk{turn: 1, text: "先看一下提示词。"})
	m = updated.(*chatModel)
	updated, _ = m.Update(toolStart{turn: 1, name: "bash", summary: "$ cat prompt.txt"})
	m = updated.(*chatModel)

	// Next iteration: final reply after the tool ran.
	updated, _ = m.Update(streamChunk{turn: 1, text: "图片已生成。"})
	m = updated.(*chatModel)
	updated, _ = m.Update(agentDone{turn: 1, history: []types.ChatMessage{
		{Role: "assistant", Content: "图片已生成。"},
	}})
	m = updated.(*chatModel)

	var order []string
	for _, msg := range m.messages {
		switch msg.role {
		case "assistant":
			order = append(order, "assistant:"+msg.content)
		case "tool":
			order = append(order, "tool:"+msg.tool)
		}
	}
	want := []string{"assistant:先看一下提示词。", "tool:bash", "assistant:图片已生成。"}
	if len(order) != len(want) {
		t.Fatalf("message order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Errorf("message order = %v, want %v", order, want)
			break
		}
	}
}

// TestHeaderShowsWorkDirWithoutModel guards the top bar layout: it carries the
// session label and the working directory, while the model appears only once,
// in the status bar.
func TestHeaderShowsWorkDirWithoutModel(t *testing.T) {
	m := newTestModel(t)
	m.model = "deepseek-v4"
	m.provider = "apimart"
	m.workDir = "/tmp/project"

	header := stripANSI(m.headerText())
	if !strings.Contains(header, "Chat with AI") {
		t.Errorf("header = %q, want the session label", header)
	}
	if !strings.Contains(header, "/tmp/project") {
		t.Errorf("header = %q, want the working directory", header)
	}
	if strings.Contains(header, "Model:") {
		t.Errorf("header = %q, must not repeat the model", header)
	}

	view := stripANSI(m.View())
	if got := strings.Count(view, "deepseek-v4"); got != 1 {
		t.Errorf("model appears %d times in the view, want 1:\n%s", got, view)
	}
}

// TestClipPathLeft guards the header path shortening: the tail of the path is
// what identifies the project, so that is what survives a narrow terminal.
func TestClipPathLeft(t *testing.T) {
	cases := []struct {
		path  string
		width int
		want  string
	}{
		{"~/ws/app", 40, "~/ws/app"},
		{"~/ws/github.com/org/project", 16, "…/org/project"},
		{"~/ws/github.com/org/project", 9, "…/project"},
		{"/opt/other", 0, ""},
		{"~/ws/app", 1, "…"},
	}
	for _, c := range cases {
		if got := clipPathLeft(c.path, c.width); got != c.want {
			t.Errorf("clipPathLeft(%q, %d) = %q, want %q", c.path, c.width, got, c.want)
		}
		if w := lipgloss.Width(clipPathLeft(c.path, c.width)); c.width > 0 && w > c.width {
			t.Errorf("clipPathLeft(%q, %d) width = %d, exceeds the budget", c.path, c.width, w)
		}
	}
}

// TestWorkDirDisplayCollapsesHome guards the "~" shortening of the header path.
func TestWorkDirDisplayCollapsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	cases := []struct{ dir, want string }{
		{"", ""},
		{home, "~"},
		{filepath.Join(home, "ws", "app"), filepath.Join("~", "ws", "app")},
		{"/opt/other", "/opt/other"},
	}
	for _, c := range cases {
		m := &chatModel{workDir: c.dir}
		if got := m.workDirDisplay(); got != c.want {
			t.Errorf("workDirDisplay(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
}
