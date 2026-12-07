package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/types"
)

func (m *chatModel) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		textarea.Blink,
	)
}

// ---------------------------------------------------------------------------
// Update — the "brain" of the MVU pattern
// ---------------------------------------------------------------------------

func (m *chatModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// The input box follows the draft (newlines, paste, history) and the
	// viewport takes the remaining rows, so re-sync the layout after every
	// message.
	defer m.syncLayout()

	switch msg := msg.(type) {
	// ---- window / terminal events ----------------------------------------
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.styles.header = m.styles.header.Width(msg.Width - 2)
		m.input.SetWidth(msg.Width - 6)
		vpHeight := m.viewportHeight()
		if !m.ready {
			m.viewport = viewport.New(msg.Width-2, vpHeight)
			m.viewport.YPosition = 1
			m.viewport.Style = m.styles.messages
			m.viewport.SetContent(m.renderMessages())
			m.ready = true
		} else {
			m.viewport.Width = msg.Width - 2
			m.viewport.Height = vpHeight
		}
		m.viewport.GotoBottom()
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyMsg(msg)

	// ---- mouse: drag-select copies clean text, wheel scrolls --------------
	case tea.MouseMsg:
		switch {
		case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
			// Clickable choices in the confirmation prompt take precedence over
			// transcript selection; the prompt sits below the viewport.
			if cmd, ok := m.clickConfirmOption(msg); ok {
				return m, cmd
			}
			if m.clickConfirmExpand(msg) {
				return m, nil
			}
			m.startSelection(msg)
			return m, nil
		case m.selActive && msg.Action == tea.MouseActionMotion:
			m.dragSelection(msg)
			return m, nil
		case m.selActive && msg.Action == tea.MouseActionRelease:
			// A click without a drag toggles the tool card under the cursor;
			// anything dragged is still a text selection.
			if !m.selMoved && m.toggleToolAtLine(m.selAnchor) {
				m.selActive = false
				m.selMoved = false
				m.refreshViewport()
				return m, nil
			}
			m.finishSelection()
			return m, nil
		}
		// Without this the wheel falls through to the terminal, which scrolls the
		// main-screen scrollback and reveals the shell history behind the alt
		// screen. Forwarding to the viewport keeps scrolling inside the chat.
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd

	// ---- streaming -------------------------------------------------------
	case streamChunk:
		if msg.turn != m.turnID {
			return m, nil // late chunk from an interrupted turn
		}
		m.streamBuf.WriteString(strings.ReplaceAll(msg.text, "\r", ""))
		rendered := m.renderMessagesWithStream()
		// Only stick to the bottom when the user is already there, so scrolling
		// up to read during streaming is not immediately yanked back down.
		atBottom := m.viewport.AtBottom()
		m.viewport.SetContent(rendered)
		if atBottom {
			m.viewport.GotoBottom()
		}
		return m, nil

	// ---- streaming reasoning (thinking models) ---------------------------
	case reasoningChunk:
		if msg.turn != m.turnID {
			return m, nil // late chunk from an interrupted turn
		}
		m.reasoningBuf.WriteString(strings.ReplaceAll(msg.text, "\r", ""))
		rendered := m.renderMessagesWithStream()
		atBottom := m.viewport.AtBottom()
		m.viewport.SetContent(rendered)
		if atBottom {
			m.viewport.GotoBottom()
		}
		return m, nil

	case reasoningDone:
		if msg.turn != m.turnID {
			return m, nil
		}
		m.flushReasoning()
		m.refreshViewport()
		return m, nil

	// ---- log messages (stderr redirect from tool execution) --------------
	case logMsg:
		if msg.turn != m.turnID {
			return m, nil
		}
		text := normalizeLogText(msg.text)
		if text != "" {
			m.messages = append(m.messages, message{role: "system", content: text})
			m.refreshViewport()
		}
		return m, nil

	// ---- tool confirmation -------------------------------------------------
	case confirmRequest:
		if msg.turn != m.turnID {
			// The turn was already interrupted; answer so the goroutine can
			// unblock instead of waiting until its context is observed.
			select {
			case msg.reply <- confirmReply{decision: confirmDeny}:
			default:
			}
			return m, nil
		}
		m.pending = &pendingConfirm{name: msg.name, summary: msg.summary, detail: msg.detail, reply: msg.reply}
		m.state = tuiConfirming
		m.input.Blur()
		return m, nil

	// ---- tool calls ------------------------------------------------------
	case toolStart:
		if msg.turn != m.turnID {
			return m, nil
		}
		// Narration streamed before this tool call belongs above the tool card.
		// Flushing here also stops later iterations from being merged into one
		// assistant message at the end of the turn.
		m.flushStream()
		m.state = tuiToolCall
		m.toolMsg = fmt.Sprintf("🛠️  Running %s …", msg.name)
		m.messages = append(m.messages, message{
			role:        "tool",
			content:     fmt.Sprintf("Running %s …", msg.name),
			tool:        msg.name,
			toolSummary: msg.summary,
			toolDetail:  msg.detail,
			toolDiff:    msg.diff,
		})
		m.refreshViewport()
		return m, m.spinner.Tick

	case toolDone:
		if msg.turn != m.turnID {
			return m, nil
		}
		m.state = tuiProcessing
		mark := "✓"
		if msg.summary == deniedSummary {
			mark = "✗"
		}
		m.toolMsg = fmt.Sprintf("%s %s: %s", mark, msg.name, msg.summary)
		found := false
		for i, tm := range slices.Backward(m.messages) {
			if tm.role == "tool" && tm.tool == msg.name {
				content := msg.content
				if content == "" {
					content = fmt.Sprintf("✓ %s", msg.summary)
				}
				m.messages[i].content = content
				found = true
				break
			}
		}
		// Status-only notifications (e.g. max iterations) have no tool card.
		if !found && msg.summary != "" {
			m.messages = append(m.messages, message{role: "system", content: msg.summary})
		}
		m.refreshViewport()
		return m, nil

	// ---- user !command finished ------------------------------------------
	case shellDone:
		if msg.turn != m.turnID {
			return m, nil // result of an interrupted command
		}
		// Store in history as user message (not system) so it doesn't dilute
		// the system prompt. The model sees it as contextual information
		// provided by the user, not as an instruction-level directive.
		m.history = append(m.history, types.ChatMessage{
			Role:    "user",
			Content: fmt.Sprintf("(I ran the shell command %#q and got:\n%s)", msg.cmdLine, msg.result),
		})
		for i, tm := range slices.Backward(m.messages) {
			if tm.role == "tool" && tm.tool == "shell" {
				m.messages[i].content = formatShellOutput(msg.cmdLine, msg.result)
				break
			}
		}
		m.state = tuiIdle
		if m.cancel != nil {
			m.cancel()
		}
		m.ctx, m.cancel = nil, nil
		m.input.Focus()
		m.refreshViewport()
		return m, nil

	// ---- agent loop finished ---------------------------------------------
	case agentDone:
		if msg.turn != m.turnID {
			return m, nil // result of an interrupted turn
		}
		m.state = tuiIdle
		m.busy = false
		// Replace history with the goroutine's accumulated snapshot.
		// This is the ONLY path by which history is updated: the goroutine
		// never writes m.history directly (it works on a local copy).
		if msg.history != nil {
			m.history = msg.history
		} else if msg.assistantMsg != nil {
			// Fallback for direct calls that may not carry full history
			m.history = append(m.history, *msg.assistantMsg)
		}
		if msg.contextTokens > 0 {
			m.contextTokens = msg.contextTokens
		}
		// The agent loop may have switched MCP tools to on-demand to fit a small
		// window; refresh the breakdown used by /context.
		if m.rt != nil {
			m.toolsTokens = agent.EstimateToolDefinitions(m.rt.RequestTools()) + agent.EstimateRequestExtras(chatInjectRaw)
		}
		if msg.lastCompaction != nil {
			m.lastCompaction = msg.lastCompaction
		}
		m.mu.Lock()
		m.usageAnchor = msg.usageAnchor
		m.mu.Unlock()
		m.compactCooldown = msg.compactCooldown
		// Flush the final streamed reply. Earlier narration was already flushed at
		// each tool boundary, so this only holds the last assistant message.
		m.flushStream()
		m.input.Focus()
		// Keep whatever the user drafted while the reply was streaming.

		if msg.err != nil {
			if msg.err == context.Canceled {
				m.err = nil
			} else {
				m.err = msg.err
				m.messages = append(m.messages, message{
					role:    "system",
					content: fmt.Sprintf("Error: %v", msg.err),
				})
			}
		} else if msg.result != nil {
			// Provider-side web search citations. These were previously only
			// printed on the non-TUI path, so the TUI silently lost them.
			if sources := collectSources(msg.result); len(sources) > 0 {
				m.messages = append(m.messages, message{
					role:    "sources",
					content: formatSources(sources, m.verbose),
				})
			}
			if m.verbose {
				// Verbose stats
				parts := []string{}
				if msg.result.Model != "" {
					parts = append(parts, fmt.Sprintf("Model: %s", msg.result.Model))
				}
				if msg.result.Usage != nil {
					parts = append(parts, fmt.Sprintf("Tokens: %d↑ + %d↓ = %d",
						msg.result.Usage.PromptTokens, msg.result.Usage.CompletionTokens, msg.result.Usage.TotalTokens))
					if msg.result.Usage.Cost > 0 {
						parts = append(parts, fmt.Sprintf("Cost: $%.6f", msg.result.Usage.Cost))
					}
				}
				parts = append(parts, fmt.Sprintf("Time: %v", msg.elapsed.Round(time.Millisecond)))
				if len(parts) > 0 {
					m.messages = append(m.messages, message{
						role:    "system",
						content: "──  " + strings.Join(parts, "  │  "),
					})
				}
			}
		}
		m.refreshViewport()
		return m, nil

	// ---- compact conversation -------------------------------------------
	case compactDone:
		if msg.turn != m.turnID {
			return m, nil
		}
		m.state = tuiIdle
		m.compacting = false
		m.busy = false
		m.input.Focus()
		// Keep whatever the user drafted while compaction was running.

		if msg.err != nil {
			m.err = msg.err
			m.messages = append(m.messages, message{
				role:    "system",
				content: fmt.Sprintf("Compact failed: %v", msg.err),
			})
			m.refreshViewport()
			return m, nil
		}

		// Keep the transcript visible for scrollback; only add a divider and
		// the new checkpoint. Older messages are no longer sent to the model.
		divider := fmt.Sprintf("── Compacted %d messages; kept the last %d verbatim ──", msg.count, msg.kept)
		m.messages = append(m.messages,
			message{role: "system", content: divider},
			message{role: "system", content: msg.summary},
		)
		// Replace history with the goroutine's compacted version.
		if msg.newHistory != nil {
			m.history = msg.newHistory
		}
		if msg.lastCompaction != nil {
			m.lastCompaction = msg.lastCompaction
		}
		if msg.contextTokens > 0 {
			m.contextTokens = msg.contextTokens
		}
		m.usageAnchor = nil
		m.compactCooldown = 0
		m.refreshViewport()
		return m, nil

	// ---- clear chat ------------------------------------------------------
	case clearChat:
		m.messages = []message{{role: "system", content: buildWelcomeBanner()}}
		m.history = nil
		if m.system != "" {
			m.history = append(m.history, types.ChatMessage{Role: "system", Content: m.system})
		}
		if m.sess != nil {
			if err := m.sess.AppendClear(); err != nil {
				m.messages = append(m.messages, message{role: "system", content: fmt.Sprintf("Session clear failed: %v", err)})
			}
		}
		m.streamBuf.Reset()
		m.reasoningBuf.Reset()
		m.thinkingExpanded = false
		m.err = nil
		m.pending = nil
		m.usageAnchor = nil
		m.contextTokens = 0
		m.lastCompaction = nil
		m.compactCooldown = 0
		m.input.Reset()
		m.input.Focus()
		// Re-render so msgCache no longer holds the cleared transcript;
		// otherwise the next streamed chunk resurrects the old conversation.
		m.refreshViewport()
		m.viewport.GotoBottom()
		return m, nil

		// ---- spinner tick ----------------------------------------------------
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	// ---- textinput updates (delegated) -----------------------------------
	default:
		if !m.ready {
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
}

// flushStream appends the streamed assistant text to the transcript as its own
// message and clears the buffer. Called at every tool boundary, it keeps the
// narration that preceded a tool call above that tool's card instead of merging
// all iterations' text into one message at the end of the turn.
func (m *chatModel) flushStream() {
	m.flushReasoning()
	content := strings.TrimSpace(strings.ReplaceAll(m.streamBuf.String(), "\r", ""))
	if content != "" {
		m.messages = append(m.messages, message{role: "assistant", content: content})
	}
	m.streamBuf.Reset()
}

// flushReasoning moves the current thinking trace into the transcript. It runs
// before flushStream so reasoning always appears above the answer or tool card
// that follows it, and the trace never enters the conversation history.
func (m *chatModel) flushReasoning() {
	trace := normalizeThinkingText(m.reasoningBuf.String())
	if trace != "" {
		m.messages = append(m.messages, message{
			role:     "thinking",
			content:  trace,
			expanded: m.thinkingExpanded,
		})
	}
	m.reasoningBuf.Reset()
	m.thinkingExpanded = false
}

// normalizeLogText cleans up stderr captured from tool execution before it is
// shown in the message area. Carriage returns are used for progress bars; for
// each line we keep only the text after the last \r (the final state), and
// trailing newlines are dropped.
func normalizeLogText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if idx := strings.LastIndex(line, "\r"); idx >= 0 {
			lines[i] = line[idx+1:]
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
