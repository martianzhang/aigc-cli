package chat

import (
	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/session"
	"github.com/martianzhang/aigc-cli/internal/types"
)

const (
	budgetSafetyPercent = 10
	budgetSafetyMin     = 256
	budgetSafetyMax     = 2048
)

// contextBudgetNotice stops a turn when there is no room left for another tool
// result. Letting the model keep calling tools would only produce "omitted"
// outputs and an infinite loop.
const contextBudgetNotice = "Context budget exhausted. Run /compact or start a new session before continuing."

// minToolBudgetTokens is the smallest tool result worth executing. Below this,
// stop the turn: a handful of tokens cannot carry a useful result and only
// invites another tool call.
const minToolBudgetTokens = 128

// contextBudget is how many tokens a tool result or inline file may add before
// the next request reaches the compaction threshold. Known is false when the
// model window is unknown; callers then keep the old byte caps.
type contextBudget struct {
	Tokens int
	Known  bool
}

// maxTokens maps the budget to the convention used by the agent helpers:
// -1 means "no dynamic limit", 0 means "exhausted".
func (b contextBudget) maxTokens() int {
	if !b.Known {
		return -1
	}
	return b.Tokens
}

func budgetSafetyMargin(window int) int {
	if window <= 0 {
		return 0
	}
	margin := window * budgetSafetyPercent / 100
	if margin < budgetSafetyMin {
		margin = budgetSafetyMin
	}
	if margin > budgetSafetyMax {
		margin = budgetSafetyMax
	}
	return margin
}

// remainingContextTokens returns the space left before settings.Threshold(),
// minus a small safety margin for estimator error. It uses the same estimate
// as auto-compaction, including the provider usage anchor when available.
func remainingContextTokens(history []types.ChatMessage, anchor *agent.UsageAnchor, toolsTokens int, settings agent.Settings) contextBudget {
	if settings.Window <= 0 {
		return contextBudget{}
	}
	used := agent.EstimateContext(history, anchor, toolsTokens)
	remaining := settings.Threshold() - used - budgetSafetyMargin(settings.Window)
	if remaining < 0 {
		remaining = 0
	}
	return contextBudget{Tokens: remaining, Known: true}
}

// preRequestInlineBudget estimates the space available for @file inlining before
// the session and MCP tools are fully set up. It uses the stored system prompt
// for a resumed session (or runtimeContext() for a new one), the existing
// history, and the compaction reserve, which also covers tool schemas.
func preRequestInlineBudget(cmd *cobra.Command, cfg *types.ChatDefaults) contextBudget {
	p := options.Shared.ResolveProvider(options.ProviderNameChat)
	providerName := p.Name
	if providerName == "" {
		providerName = p.ProviderType.String()
	}
	model := options.Shared.Model
	if model == "" && cfg != nil {
		model = cfg.Model
	}

	var sess *session.Session
	if chatSession != "" {
		if s, err := loadChatSessionReadOnly(cfg); err == nil {
			sess = s
		}
	}
	// Probe now so @file inlining uses the real window; the later settings
	// resolution hits the in-process cache.
	settings := resolveCompactionSettingsWithDetect(cmd, cfg, sess, providerName, model, true, false)
	if settings.Window <= 0 {
		return contextBudget{}
	}

	system := ""
	var history []types.ChatMessage
	if sess != nil {
		system = sess.System()
		history = sess.History()
	}
	if system == "" {
		system = runtimeContext()
	}
	used := agent.EstimateTokens(system)
	if len(history) > 0 {
		// session.History() already includes a stored system prompt; only add the
		// freshly built one when the session has none.
		used = agent.EstimateHistoryTokens(history)
		if sess == nil || sess.System() == "" {
			used += agent.EstimateTokens(system)
		}
	}
	remaining := settings.Threshold() - used - budgetSafetyMargin(settings.Window)
	if remaining < 0 {
		remaining = 0
	}
	return contextBudget{Tokens: remaining, Known: true}
}
