package chat

import (
	"errors"
	"fmt"
	"io"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// switchToolsOnDemand reacts to an auto-compaction failure that means there is
// nothing to summarize: the system prompt and tool schemas alone already exceed
// the window. Compaction cannot remove either, so switch MCP tools to on-demand
// loading and return the refreshed definitions. The bool is false when the
// caller should report the original failure (a different error, or on-demand is
// already active).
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
