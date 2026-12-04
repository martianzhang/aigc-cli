package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/client"
	"github.com/martianzhang/aigc-cli/internal/cliutil"
	"github.com/martianzhang/aigc-cli/internal/mcpcli"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/types"
)

// resolveFileRefsBudget resolves @file references with a token budget shared across
// every @file in the arguments. maxTokens < 0 keeps the legacy 1 MiB inline cap.
func resolveFileRefsBudget(argsJSON string, maxTokens int) string {
	var raw any
	if err := json.Unmarshal([]byte(argsJSON), &raw); err != nil {
		return argsJSON // not valid JSON, return as-is
	}
	r := &fileRefResolver{remaining: maxTokens}
	resolved := r.resolve(raw)
	data, _ := json.Marshal(resolved)
	return string(data)
}

type fileRefResolver struct {
	remaining int // -1 = legacy 1 MiB cap
}

// resolve recursively walks a parsed JSON value and replaces any string
// starting with "@" by reading the referenced file. Reads are capped so one
// large file cannot exhaust the remaining context.
func (r *fileRefResolver) resolve(v any) any {
	switch val := v.(type) {
	case string:
		if !strings.HasPrefix(val, "@") {
			return val
		}
		path := val[1:] // strip the @ prefix
		if r.remaining == 0 {
			return fmt.Sprintf("[Error: cannot inline %s: context budget exhausted]", path)
		}
		maxBytes := maxInlineBytes
		if r.remaining >= 0 {
			maxBytes = r.remaining * 4
			if maxBytes > maxInlineBytes {
				maxBytes = maxInlineBytes
			}
		}
		data, truncated, err := agent.ReadFileRawCapped(path, readDenyPatterns(), maxBytes)
		if err != nil {
			return fmt.Sprintf("[Error: cannot read %s: %v]", path, err)
		}
		if truncated {
			return fmt.Sprintf("[Error: cannot inline %s: exceeds remaining context budget; use read with offset]", path)
		}
		tokens := agent.EstimateTokens(string(data))
		if r.remaining >= 0 && tokens > r.remaining {
			return fmt.Sprintf("[Error: cannot inline %s: exceeds remaining context budget; use read with offset]", path)
		}
		if r.remaining >= 0 {
			r.remaining -= tokens
			if r.remaining < 0 {
				r.remaining = 0
			}
		}
		return string(data)
	case map[string]any:
		for k, nested := range val {
			val[k] = r.resolve(nested)
		}
		return val
	case []any:
		for i, item := range val {
			val[i] = r.resolve(item)
		}
		return val
	default:
		return val
	}
}

// executeToolCall executes a single built-in primitive tool call.
func executeToolCall(c *client.Client, tc types.ToolCall) string {
	return executeToolCallMCP(context.Background(), c, nil, tc, -1)
}

// executeToolCallMCP executes a tool call, preferring the built-in primitive
// when the name is one, and otherwise a connected MCP server. The result is
// capped before it reaches history or the model, so a chatty tool (or MCP
// server) cannot blow up the next request. maxTokens is the remaining context
// budget (-1 when the model window is unknown).
func executeToolCallMCP(ctx context.Context, c *client.Client, mcp *mcpcli.Manager, tc types.ToolCall, maxTokens int) string {
	raw := executeToolCallMCPRaw(ctx, c, mcp, tc, maxTokens)
	capped, _ := agent.CapToolOutputToBudget(raw, maxTokens)
	return capped
}

// executeToolCallMCPRaw dispatches the call without the result-size cap.
//
// Built-in primitives win deliberately: an MCP server must not be able to
// silently replace `read`/`bash`/`search`/… with its own implementation. This
// pairs with the name-dedup in toolRuntime.RequestTools, so a colliding MCP tool
// is neither sent nor executed. mcp may be nil. ctx cancels long-running
// primitives (bash, MCP calls) when the user interrupts a turn.
func executeToolCallMCPRaw(ctx context.Context, _ *client.Client, mcp *mcpcli.Manager, tc types.ToolCall, maxTokens int) string {
	if !agent.IsPrimitive(tc.Function.Name) && mcp.Has(tc.Function.Name) {
		out, err := mcp.Call(ctx, tc.Function.Name, tc.Function.Arguments)
		if err != nil {
			return fmt.Sprintf("Error: %v", err)
		}
		return out
	}

	// Expand @filename references in arguments before dispatching.
	// Skip read — it handles its own file access.
	args := tc.Function.Arguments
	if tc.Function.Name != "read" && strings.Contains(args, `"@`) {
		resolved := resolveFileRefsBudget(args, maxTokens)
		if resolved != args {
			if options.Shared.Verbose {
				fmt.Fprintf(cliutil.Stderr(), "\r\n[agent] resolved @file refs in %s\r\n", tc.Function.Name)
			}
			args = resolved
		}
	}

	switch tc.Function.Name {
	case "read":
		return agent.ReadFileWithPolicyBudget(args, readDenyPatterns(), maxTokens)
	case "write":
		return agent.WriteFile(args)
	case "edit":
		return agent.EditFile(args)
	case "bash":
		return agent.BashContext(ctx, args)
	case "grep":
		return agent.Grep(args)
	case "find":
		return agent.FindFiles(args)
	case "ls":
		return agent.ListDir(args)
	case "search":
		return executeBuiltinSearch(args)
	case "fetch":
		return executeBuiltinFetch(args)
	case "web_search":
		return executeWebSearch(args)
	case "web_fetch":
		return executeWebFetch(args)
	default:
		return fmt.Sprintf("Error: unknown tool '%s'", tc.Function.Name)
	}
}

// readDenyPatterns returns the configured regex denylist for the read primitive
// (defaults.chat.read_deny). Empty means every file is readable.
func readDenyPatterns() []string {
	if cfg := options.ChatDefaults(); cfg != nil {
		return cfg.ReadDeny
	}
	return nil
}

// summarizeScanMaxBytes bounds the payload inspected for a one-line summary.
// Tool output can be megabytes; the summary only needs its first meaningful
// line, and scanning the whole result would make every render O(output size).
const summarizeScanMaxBytes = 4096

// summarizeToolResult returns a one-line summary of a tool's result for user display.
func summarizeToolResult(_, result string) string {
	firstLine := firstMeaningfulLine(result, summarizeScanMaxBytes)
	// Strip common prefixes for cleaner display
	firstLine = strings.TrimSpace(firstLine)
	if strings.HasPrefix(firstLine, "Successfully generated") {
		return firstLine
	}
	if strings.HasPrefix(firstLine, "Error:") {
		return firstLine
	}
	return clipString(firstLine, 80)
}

// firstMeaningfulLine returns the first non-blank line of s, looking at no more
// than maxBytes. Skipping leading blanks matters: a result that starts with
// "\n" used to bypass the old `idx > 0` check and hand the entire payload to
// clipString. Bounding the input keeps even a pathological megabyte-long line
// from being rescanned on every TUI render.
func firstMeaningfulLine(s string, maxBytes int) string {
	if maxBytes > 0 && len(s) > maxBytes {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	s = strings.TrimLeft(s, " \t\r\n")
	if idx := strings.IndexAny(s, "\n\r"); idx >= 0 {
		s = s[:idx]
	}
	return s
}
