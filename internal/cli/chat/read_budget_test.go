package chat

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/martianzhang/aigc-cli/internal/types"
)

func TestExecuteToolCallMCPReadBudget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", 10000)), 0o644); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]any{"filepath": path, "limit": 100000})
	tc := types.ToolCall{Function: types.ToolCallFunction{Name: "read", Arguments: string(args)}}

	got := executeToolCallMCP(context.Background(), nil, nil, tc, 50)
	if !strings.Contains(got, "context budget") {
		t.Errorf("read with a tight budget = %q, want a context-budget notice", got)
	}
	if len(got) > 2000 {
		t.Errorf("read with a tight budget returned %d bytes, want a small result", len(got))
	}

	got = executeToolCallMCP(context.Background(), nil, nil, tc, -1)
	if !strings.Contains(got, strings.Repeat("a", 100)) {
		t.Errorf("read without a dynamic budget should return content: %q", got[:min(len(got), 200)])
	}
}
