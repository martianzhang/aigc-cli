package chat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveFileRefsBudget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", 100)), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	args, _ := json.Marshal(map[string]string{"x": "@" + path})

	got := resolveFileRefsBudget(string(args), 1000)
	if !strings.Contains(got, "aaaa") {
		t.Errorf("resolveFileRefsBudget(enough) = %q, want inlined content", got)
	}

	got = resolveFileRefsBudget(string(args), 5)
	if !strings.Contains(got, "context budget") {
		t.Errorf("resolveFileRefsBudget(tight) = %q, want a budget warning", got)
	}
}
