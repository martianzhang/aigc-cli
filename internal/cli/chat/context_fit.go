package chat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/client"
	"github.com/martianzhang/aigc-cli/internal/session"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// compactForBudget frees room for the next tool result without ending the turn.
// It first runs a forced summary with a small recent tail so the large recent
// tool result is included in the summary, then falls back to a local emergency
// trim. The bool reports whether the history changed.
func compactForBudget(ctx context.Context, c *client.Client, history []types.ChatMessage, settings agent.Settings, toolsTokens int, model string, sess *session.Session, logw io.Writer) ([]types.ChatMessage, *agent.CompactResult, bool) {
	opts := agent.CompactOptions{
		Model:              model,
		Settings:           settings,
		ToolsTokens:        toolsTokens,
		Reason:             "budget",
		Force:              true,
		ForceIncludeRecent: true,
		Stderr:             logw,
	}
	// Keep only a small recent tail so the large read/tool result that filled
	// the context is summarized instead of being carried verbatim.
	opts.Settings.KeepRecentTokens = min(opts.Settings.KeepRecentTokens, 512)

	res, err := agent.Compact(ctx, c, history, opts)
	if err == nil && res != nil {
		return res.History, res, true
	}
	if er, trimmed, ok := emergencyCompact(history, settings, toolsTokens, model, "budget"); ok {
		return trimmed, er, true
	}
	return history, nil, false
}

// shrinkSystemContext drops optional project context (AGENTS.md and the skills
// catalog) from the system prompt when the fixed overhead leaves no room for a
// tool result. The platform prompt and any custom --system text are kept. The
// change is in-memory only; a new session or /clear restores the full prompt.
func shrinkSystemContext(history []types.ChatMessage) ([]types.ChatMessage, bool) {
	for i, m := range history {
		if m.Role != "system" || m.Content == "" {
			continue
		}
		cut := strings.Index(m.Content, "# Project context (AGENTS.md)")
		if cut < 0 {
			cut = strings.Index(m.Content, "<available_skills>")
		}
		if cut < 0 {
			continue
		}
		trimmed := strings.TrimSpace(m.Content[:cut])
		if trimmed == "" {
			trimmed = agent.PlatformPrompt()
		}
		if trimmed == "" {
			trimmed = "You are a helpful assistant."
		}
		out := append([]types.ChatMessage(nil), history...)
		out[i].Content = trimmed + "\n\n[project context omitted to fit the context window]"
		return out, true
	}
	return history, false
}

// switchToolsOnDemand reacts to an auto-compaction failure that means there is
// nothing to summarize: the system prompt and tool schemas alone already exceed
// the window. Compaction cannot remove either, so switch MCP tools to on-demand
// loading and return the refreshed definitions. The bool is false when the
// caller should report the original failure (a different error, or on-demand is
// already active).
// emergencyCompact builds a checkpoint from a local emergency trim. It is used
// when summarisation cannot reduce the context (ErrNoReduction) so a turn can
// still make progress instead of looping on omitted tool output.
func emergencyCompact(history []types.ChatMessage, settings agent.Settings, toolsTokens int, model, reason string) (*agent.CompactResult, []types.ChatMessage, bool) {
	trimmed, keepLast, _, changed := agent.EmergencyTrim(history, settings, toolsTokens)
	if !changed {
		return nil, history, false
	}
	before := agent.EstimateContext(history, nil, toolsTokens)
	after := agent.EstimateContext(trimmed, nil, toolsTokens)
	summary := agent.PreviousSummary(trimmed)
	if summary == "" {
		summary = "Context was trimmed locally after compaction failed."
	}
	return &agent.CompactResult{
		History:      trimmed,
		KeepLast:     keepLast,
		TokensBefore: before,
		Tokens:       after,
		TokenSaved:   before - after,
		Reason:       reason,
		SummaryModel: model,
		Summary:      summary,
	}, trimmed, true
}

func switchToolsOnDemand(rt *toolRuntime, err error, beforeTokens int, logw io.Writer) ([]types.ToolDefinition, int, bool) {
	if !errors.Is(err, agent.ErrNothingToCompact) || rt == nil || rt.onDemand {
		return nil, 0, false
	}
	wasOnDemand := rt.onDemand
	rt.EnableOnDemand()
	tools := rt.RequestTools()
	tokens := agent.EstimateToolDefinitions(tools) + agent.EstimateRequestExtras(chatInjectRaw)
	if tokens >= beforeTokens {
		// No MCP schemas to remove (or they were already tiny); switching does
		// not help and would only change tool behavior.
		rt.onDemand = wasOnDemand
		return nil, 0, false
	}
	fmt.Fprintf(logw, "[context] nothing to compact; switching MCP tools to on-demand to fit the window\r\n")
	return tools, tokens, true
}
