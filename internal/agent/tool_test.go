package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestHasExecutable(t *testing.T) {
	if !HasExecutable("sh") {
		t.Error("expected sh to be executable")
	}
	if HasExecutable("this-cmd-should-not-exist-xyz") {
		t.Error("expected unknown command to be missing")
	}
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(txt, []byte("hello world"), 0644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	args, _ := json.Marshal(map[string]any{"filepath": txt})
	if got := ReadFile(string(args)); !strings.Contains(got, "hello world") {
		t.Errorf("ReadFile = %q, want it to contain file content", got)
	}

	// Default policy allows any file (e.g. .bin, .mod, extensionless).
	bin := filepath.Join(dir, "a.bin")
	if err := os.WriteFile(bin, []byte("xx"), 0644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	args2, _ := json.Marshal(map[string]any{"filepath": bin})
	if got := ReadFile(string(args2)); !strings.Contains(got, "xx") {
		t.Errorf("ReadFile(.bin) = %q, want content (allow-all default)", got)
	}
}

func TestReadFileWithPolicy(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "id_rsa")
	if err := os.WriteFile(secret, []byte("PRIVATE"), 0644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	args, _ := json.Marshal(map[string]any{"filepath": secret})

	// Deny by base name.
	got := ReadFileWithPolicy(string(args), []string{`^id_rsa$`})
	if !strings.Contains(got, "blocked by defaults.chat.read_deny") {
		t.Errorf("ReadFileWithPolicy(deny) = %q, want blocked", got)
	}

	// Deny by extension; unrelated files still readable.
	tmp := filepath.Join(dir, "note.md")
	_ = os.WriteFile(tmp, []byte("ok"), 0644)
	argsMD, _ := json.Marshal(map[string]any{"filepath": tmp})
	gotMD := ReadFileWithPolicy(string(argsMD), []string{`\.pem$`, `^id_rsa$`})
	if !strings.Contains(gotMD, "ok") {
		t.Errorf("ReadFileWithPolicy(allow) = %q, want content", gotMD)
	}

	// Non-matching pattern allows everything.
	if got := ReadFileWithPolicy(string(args), []string{`\.pem$`}); !strings.Contains(got, "PRIVATE") {
		t.Errorf("ReadFileWithPolicy(non-match) = %q, want content", got)
	}
}

func TestReadFile_binary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "image.png")
	data := []byte{0x89, 'P', 'N', 'G', 0x00, 0x1a, 0x00, 0x00, 0xff, 0xfe}
	if err := os.WriteFile(bin, data, 0o644); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]any{"filepath": bin})
	got := ReadFile(string(args))
	if !strings.Contains(got, "binary file") {
		t.Errorf("ReadFile(binary) = %q, want binary notice", got)
	}
}

func TestReadFileBudgetAndLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.txt")
	var body strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&body, "line %03d\n", i)
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	args, _ := json.Marshal(map[string]any{"filepath": path, "max_lines": 10})
	got := ReadFileWithPolicyBudget(string(args), nil, -1)
	if !strings.Contains(got, "max_lines") {
		t.Errorf("line-limited read missing marker:\n%s", got)
	}
	if strings.Count(got, "line ") != 10 {
		t.Errorf("line-limited read returned %d lines, want 10:\n%s", strings.Count(got, "line "), got)
	}
	if !strings.Contains(got, "offset=") {
		t.Errorf("line-limited read missing continuation:\n%s", got)
	}

	args, _ = json.Marshal(map[string]any{"filepath": path})
	got = ReadFileWithPolicyBudget(string(args), nil, 20)
	if !strings.Contains(got, "context budget") {
		t.Errorf("budget-limited read missing marker:\n%s", got)
	}
	if !strings.Contains(got, "offset=") {
		t.Errorf("budget-limited read missing continuation:\n%s", got)
	}

	got = ReadFileWithPolicyBudget(string(args), nil, 0)
	if !strings.Contains(got, "context budget exhausted") {
		t.Errorf("exhausted read = %q, want budget notice", got)
	}

	args, _ = json.Marshal(map[string]any{"filepath": path, "offset": 20, "limit": 10})
	got = ReadFileWithPolicyBudget(string(args), nil, -1)
	if !strings.Contains(got, "Showing bytes 20-30") {
		t.Errorf("offset read = %q, want bytes 20-30", got)
	}
}

func TestReadFileRawCapped(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("0123456789abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}

	data, truncated, err := ReadFileRawCapped(path, nil, 10)
	if err != nil {
		t.Fatalf("ReadFileRawCapped() error: %v", err)
	}
	if !truncated || string(data) != "0123456789" {
		t.Errorf("ReadFileRawCapped() = %q, truncated=%v; want first 10 bytes and truncated", data, truncated)
	}

	if _, _, err := ReadFileRawCapped(dir, nil, 10); err == nil {
		t.Error("ReadFileRawCapped(directory) = nil error, want not-a-regular-file")
	}
}

func TestReadFileRaw(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("body"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	got, err := ReadFileRaw(path, nil)
	if err != nil {
		t.Fatalf("ReadFileRaw(allow) error: %v", err)
	}
	if string(got) != "body" {
		t.Errorf("ReadFileRaw(allow) = %q, want raw body", got)
	}

	if _, err := ReadFileRaw(path, []string{`\.md$`}); err == nil {
		t.Error("ReadFileRaw(deny) = nil error, want blocked")
	}
	if _, err := ReadFileRaw(filepath.Join(dir, "missing.md"), nil); err == nil {
		t.Error("ReadFileRaw(missing) = nil error, want not-found error")
	}
}

func TestLooksBinary(t *testing.T) {
	if LooksBinary([]byte("plain ascii text\n")) {
		t.Error("LooksBinary(text) = true, want false")
	}
	if !LooksBinary([]byte{'a', 0x00, 'b'}) {
		t.Error("LooksBinary(nul byte) = false, want true")
	}
}

func TestFindFiles(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"one.txt": "1", "two.txt": "2", "three.md": "3"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	args, _ := json.Marshal(map[string]any{"pattern": "*.txt", "path": dir})
	got := FindFiles(string(args))
	if !strings.Contains(got, "one.txt") || !strings.Contains(got, "two.txt") {
		t.Errorf("FindFiles = %q, want both .txt files", got)
	}
	if strings.Contains(got, "three.md") {
		t.Errorf("FindFiles = %q, should not match three.md", got)
	}
}

func TestGrep(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("alpha\nneedle here\nbeta\n"), 0644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	args, _ := json.Marshal(map[string]any{"pattern": "needle", "path": dir})
	if got := Grep(string(args)); !strings.Contains(got, "needle") {
		t.Errorf("Grep = %q, want a match", got)
	}
}

func TestShellCommand(t *testing.T) {
	if got := ShellCommand("echo hi"); strings.TrimSpace(got) != "hi" {
		t.Errorf("ShellCommand = %q, want hi", got)
	}
}

// TestShellCommandContextCancelled guards that interrupting a turn kills a
// long-running shell command instead of waiting for the fallback timeout.
func TestShellCommandContextCancelled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is not available on windows")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	ShellCommandContext(ctx, "sleep 5")
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Errorf("ShellCommandContext took %v after cancellation, want < 2s", elapsed)
	}
}

// TestBashContextTimeoutParam guards that a model-supplied timeout wins over
// the configured default and that the error tells the model how to retry.
func TestBashContextTimeoutParam(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is not available on windows")
	}
	start := time.Now()
	got := BashContext(context.Background(), `{"command":"sleep 5; echo done","timeout":0.2}`)
	if !strings.Contains(got, "timed out") {
		t.Fatalf("BashContext = %q, want a timeout message", got)
	}
	if !strings.Contains(got, "defaults.chat.bash.timeout") {
		t.Errorf("BashContext = %q, want the retry hint to mention defaults.chat.bash.timeout", got)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("BashContext took %v, want it to honor the 0.2s timeout", elapsed)
	}
}

func TestBashContextNegativeTimeoutRejected(t *testing.T) {
	got := BashContext(context.Background(), `{"command":"echo hi","timeout":-1}`)
	if !strings.Contains(got, "timeout must be a positive") {
		t.Errorf("BashContext = %q, want a timeout validation error", got)
	}
}

// TestShellCommandUsesConfiguredTimeout guards the config path used by the TUI
// `!command` shortcut, which has no model-supplied timeout.
func TestShellCommandUsesConfiguredTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is not available on windows")
	}
	prev := shellDefaultTimeout()
	t.Cleanup(func() { SetShellTimeout(prev) })
	SetShellTimeout(200 * time.Millisecond)

	start := time.Now()
	got := ShellCommand("sleep 5; echo done")
	if !strings.Contains(got, "timed out") {
		t.Fatalf("ShellCommand = %q, want a timeout message", got)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("ShellCommand took %v, want it to honor the configured 200ms", elapsed)
	}
}
