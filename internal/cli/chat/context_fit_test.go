package chat

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/agent"
	"github.com/martianzhang/aigc-cli/internal/types"
)

func toolTokens(rt *toolRuntime) int {
	return agent.EstimateToolDefinitions(rt.RequestTools()) + agent.EstimateRequestExtras(chatInjectRaw)
}

func TestSwitchToolsOnDemand(t *testing.T) {
	rt := newToolRuntime(nil, nil)
	rt.onDemand = false
	rt.mcpTools = []types.ToolDefinition{{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "generate_image",
			Description: "Generate images via AI. " + strings.Repeat("Long schema text. ", 500),
		},
	}}
	before := toolTokens(rt)

	var log bytes.Buffer
	tools, tokens, ok := switchToolsOnDemand(rt, agent.ErrNothingToCompact, before, &log)
	if !ok {
		t.Fatal("switchToolsOnDemand() = false, want true for nothing-to-compact")
	}
	if !rt.onDemand {
		t.Error("runtime was not switched to on-demand")
	}
	if tokens >= before {
		t.Errorf("tokens = %d, want less than the %d before the switch", tokens, before)
	}
	names := toolNames(tools)
	if names["generate_image"] {
		t.Error("MCP tool should be hidden after switching to on-demand")
	}
	if !names[searchToolsName] || !names[loadToolsName] {
		t.Error("on-demand meta-tools should be present")
	}
	if !strings.Contains(log.String(), "switching MCP tools to on-demand") {
		t.Errorf("log = %q, want a switch notice", log.String())
	}

	// Already on-demand: the caller should report the original error.
	if _, _, ok := switchToolsOnDemand(rt, agent.ErrNothingToCompact, before, &log); ok {
		t.Error("switchToolsOnDemand() = true on an already on-demand runtime")
	}
}

func TestSwitchToolsOnDemandNoBenefit(t *testing.T) {
	// No MCP tools: switching adds nothing and must not flip the mode.
	rt := newToolRuntime(nil, nil)
	rt.onDemand = false
	before := toolTokens(rt)
	var log bytes.Buffer
	if _, _, ok := switchToolsOnDemand(rt, agent.ErrNothingToCompact, before, &log); ok {
		t.Error("switchToolsOnDemand() = true without MCP tools")
	}
	if rt.onDemand {
		t.Error("runtime switched to on-demand even though it saved nothing")
	}
}

func TestShrinkSystemContext(t *testing.T) {
	history := []types.ChatMessage{
		{Role: "system", Content: "platform notes\n\n# Project context (AGENTS.md)\n\nlong project rules"},
		{Role: "user", Content: "hi"},
	}
	out, ok := shrinkSystemContext(history)
	if !ok {
		t.Fatal("shrinkSystemContext() = false, want a change")
	}
	if strings.Contains(out[0].Content, "long project rules") {
		t.Error("project context was not removed")
	}
	if !strings.Contains(out[0].Content, "platform notes") {
		t.Error("platform prompt was not preserved")
	}
	if !strings.Contains(out[0].Content, "omitted") {
		t.Error("omission notice missing")
	}

	if _, ok := shrinkSystemContext([]types.ChatMessage{{Role: "system", Content: "plain"}}); ok {
		t.Error("shrinkSystemContext() changed a prompt without optional context")
	}
}

func TestEmergencyCompact(t *testing.T) {
	settings := agent.Settings{Window: 1000, ReserveTokens: 256, MaxOutputTokens: 128}
	history := []types.ChatMessage{
		{Role: "system", Content: "system"},
		{Role: "user", Content: strings.Repeat("a", 8000)},
	}

	res, trimmed, ok := emergencyCompact(history, settings, 0, "test-model", "test")
	if !ok {
		t.Fatal("emergencyCompact() = false, want a local trim")
	}
	if res.Tokens >= res.TokensBefore {
		t.Errorf("emergencyCompact() tokens = %d -> %d, want a reduction", res.TokensBefore, res.Tokens)
	}
	if len(trimmed) == 0 {
		t.Error("emergencyCompact() returned an empty history")
	}
}

func TestSwitchToolsOnDemandIgnoresOtherErrors(t *testing.T) {
	rt := newToolRuntime(nil, nil)
	rt.onDemand = false
	var log bytes.Buffer
	if _, _, ok := switchToolsOnDemand(rt, errors.New("boom"), toolTokens(rt), &log); ok {
		t.Error("switchToolsOnDemand() = true for a non-compaction error")
	}
	if rt.onDemand {
		t.Error("runtime should not switch on a non-compaction error")
	}
}
