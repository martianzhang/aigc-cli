package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// FindFiles finds files by name/pattern under a directory (safe, pure Go).
func FindFiles(argsJSON string) string {
	var params struct {
		Pattern   string `json:"pattern"`
		Path      string `json:"path"`
		MaxResult int    `json:"max_results"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &params); err != nil {
		return fmt.Sprintf("Error: invalid arguments: %v", err)
	}
	if params.Pattern == "" {
		return "Error: pattern is required"
	}
	root := params.Path
	if root == "" {
		root = "."
	}
	maxResults := params.MaxResult
	if maxResults <= 0 {
		maxResults = 30
	} else if maxResults > 100 {
		maxResults = 100
	}

	var results []string
	if err := filepath.Walk(root, func(fpath string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			// Skip hidden directories
			if info.Name() != "." && strings.HasPrefix(info.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if len(results) >= maxResults {
			return filepath.SkipAll
		}
		matched, _ := filepath.Match(params.Pattern, info.Name())
		if !matched {
			matched = strings.Contains(strings.ToLower(info.Name()), strings.ToLower(params.Pattern))
		}
		if matched {
			size := info.Size()
			sizeStr := fmt.Sprintf("%d B", size)
			if size > 1024*1024 {
				sizeStr = fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
			} else if size > 1024 {
				sizeStr = fmt.Sprintf("%.1f KB", float64(size)/1024)
			}
			results = append(results, fmt.Sprintf("%s  (%s, %s)", fpath, sizeStr, info.ModTime().Format("2006-01-02")))
		}
		return nil
	}); err != nil {
		return fmt.Sprintf("Error: %v", err)
	}

	if len(results) == 0 {
		return fmt.Sprintf("No files found matching %q under %s", params.Pattern, root)
	}
	header := fmt.Sprintf("Found %d file(s) matching %q under %s:\n", len(results), params.Pattern, root)
	return header + strings.Join(results, "\n")
}

// ReadFile reads a local file with no additional access policy (all files allowed).
func ReadFile(argsJSON string) string {
	return ReadFileWithPolicy(argsJSON, nil)
}

// ReadFileRaw reads path as raw bytes after applying the read denylist
// (defaults.chat.read_deny). Unlike ReadFileWithPolicy it returns the bytes
// directly and surfaces an error, so callers that inline file content (e.g.
// chat @-mentions) can distinguish a policy block from a missing file.
func ReadFileRaw(path string, deny []string) ([]byte, error) {
	if deniedByReadPolicy(path, deny) {
		return nil, fmt.Errorf("reading %q is blocked by defaults.chat.read_deny", path)
	}
	return os.ReadFile(path)
}

// ReadFileRawCapped reads at most maxBytes from path. It never reads the whole
// file when maxBytes is smaller than the file, so an @-mention or tool argument
// cannot exhaust memory. The bool reports whether the file was longer than
// maxBytes.
func ReadFileRawCapped(path string, deny []string, maxBytes int) ([]byte, bool, error) {
	if deniedByReadPolicy(path, deny) {
		return nil, false, fmt.Errorf("reading %q is blocked by defaults.chat.read_deny", path)
	}
	if maxBytes < 0 {
		data, err := os.ReadFile(path)
		return data, false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > maxBytes {
		return data[:maxBytes], true, nil
	}
	return data, false, nil
}

// LooksBinary reports whether data is likely binary — a NUL byte, or more than
// ~1% invalid UTF-8 sequences in the first 8 KiB — and so should not be inlined
// into the model's context as text.
func LooksBinary(data []byte) bool { return looksBinary(data) }

const (
	defaultReadBytes  = 10000
	maxReadBytes      = 100000
	defaultReadLines  = 2000
	maxReadLines      = 5000
	readBinarySample  = 8000
	readBudgetReserve = 96
)

// ReadFileWithPolicy reads a local file, rejecting any path that matches one of
// the deny regular expressions (matched against both the full path and the base
// name). An empty deny list allows every file.
func ReadFileWithPolicy(argsJSON string, deny []string) string {
	return ReadFileWithPolicyBudget(argsJSON, deny, -1)
}

// ReadFileWithPolicyBudget is ReadFileWithPolicy with a token budget for the
// model's remaining context. A negative budget keeps the legacy byte limits; 0
// means the context is already exhausted. The file is read in a streaming
// fashion, so a huge file is never loaded into memory just to return a slice.
func ReadFileWithPolicyBudget(argsJSON string, deny []string, maxTokens int) string {
	var args struct {
		Filepath string `json:"filepath"`
		Offset   int    `json:"offset"`
		Limit    int    `json:"limit"`
		MaxLines int    `json:"max_lines"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error: invalid arguments: %v", err)
	}
	if args.Filepath == "" {
		return "Error: filepath is required"
	}
	if args.Offset < 0 {
		return "Error: offset must be non-negative"
	}
	if args.Limit <= 0 {
		args.Limit = defaultReadBytes
	}
	if args.Limit > maxReadBytes {
		args.Limit = maxReadBytes
	}
	if args.MaxLines <= 0 {
		args.MaxLines = defaultReadLines
	}
	if args.MaxLines > maxReadLines {
		args.MaxLines = maxReadLines
	}

	fpath := strings.TrimPrefix(args.Filepath, "@")
	if deniedByReadPolicy(fpath, deny) {
		return fmt.Sprintf("Error: reading %q is blocked by defaults.chat.read_deny", fpath)
	}
	if maxTokens == 0 {
		return fmt.Sprintf("File: %s\n\n[not read: context budget exhausted; compact the conversation or use a narrower request]", fpath)
	}

	f, err := os.Open(fpath)
	if err != nil {
		return fmt.Sprintf("Error: cannot read %s: %v", fpath, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fmt.Sprintf("Error: cannot read %s: %v", fpath, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Sprintf("Error: cannot read %s: not a regular file", fpath)
	}
	totalSize := int(info.Size())
	if totalSize == 0 {
		return fmt.Sprintf("File: %s\nSize: 0 bytes\n\n(empty file)", fpath)
	}

	sample := make([]byte, readBinarySample)
	n, _ := f.ReadAt(sample, 0)
	if looksBinary(sample[:n]) {
		return fmt.Sprintf("File: %s\nSize: %d bytes\n\n[binary file — not displayed as text]", fpath, totalSize)
	}
	if args.Offset >= totalSize {
		return fmt.Sprintf("File %s has %d bytes, but offset %d is past the end. Use offset=0 to read from the beginning.", fpath, totalSize, args.Offset)
	}

	contentBudget := maxTokens
	if contentBudget > 0 {
		contentBudget -= readBudgetReserve
		if contentBudget < 1 {
			contentBudget = 1
		}
	}
	effectiveLimit := args.Limit
	budgetLimited := false
	if contentBudget > 0 && contentBudget*4 < effectiveLimit {
		// Four bytes per token is an upper bound for the tokenizer's ASCII
		// ratio; the exact estimate below shrinks the chunk further if needed.
		effectiveLimit = contentBudget * 4
		budgetLimited = true
	}
	if effectiveLimit < 1 {
		effectiveLimit = 1
	}
	if args.Offset+effectiveLimit > totalSize {
		effectiveLimit = totalSize - args.Offset
	}

	if _, err := f.Seek(int64(args.Offset), io.SeekStart); err != nil {
		return fmt.Sprintf("Error: cannot read %s: %v", fpath, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(effectiveLimit)))
	if err != nil {
		return fmt.Sprintf("Error: cannot read %s: %v", fpath, err)
	}

	tokenLimited := false
	if contentBudget > 0 {
		prefix, _, truncated := truncateToTokens(string(data), contentBudget)
		if truncated {
			data = []byte(prefix)
			tokenLimited = true
		}
	}
	lineLimited := false
	if args.MaxLines > 0 {
		data, lineLimited = truncateToLines(data, args.MaxLines)
	}
	if len(data) == 0 && (budgetLimited || tokenLimited) {
		return fmt.Sprintf("File: %s\nSize: %d bytes\n\n[not read: context budget too small; compact the conversation or use a narrower request]", fpath, totalSize)
	}

	end := args.Offset + len(data)
	remaining := totalSize - end
	lineCount := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lineCount++
	}

	var b strings.Builder
	fmt.Fprintf(&b, "File: %s\n", fpath)
	fmt.Fprintf(&b, "Size: %d bytes\n", totalSize)
	fmt.Fprintf(&b, "Showing bytes %d-%d", args.Offset, end)
	if lineCount > 0 {
		fmt.Fprintf(&b, ", %d line(s)", lineCount)
	}
	if remaining > 0 {
		fmt.Fprintf(&b, " (%d bytes remaining)\n\n", remaining)
	} else {
		b.WriteString("\n\n")
	}
	b.WriteString("```\n")
	b.WriteString(string(data))
	b.WriteString("\n```")

	if remaining > 0 {
		reason := ""
		if tokenLimited || budgetLimited {
			reason = " (context budget)"
		} else if lineLimited {
			reason = " (max_lines)"
		}
		fmt.Fprintf(&b, "\n\nFile has more content%s. Use read(filepath=%q, offset=%d) to read the next %d bytes.", reason, fpath, end, args.Limit)
	}

	return b.String()
}

// truncateToLines cuts data after the maxLines-th newline, so the returned
// chunk contains at most maxLines complete lines. It reports whether content
// was dropped.
func truncateToLines(data []byte, maxLines int) ([]byte, bool) {
	if maxLines <= 0 {
		return data, false
	}
	lines := 0
	for i, b := range data {
		if b != '\n' {
			continue
		}
		lines++
		if lines == maxLines {
			if i+1 < len(data) {
				return data[:i+1], true
			}
			return data, false
		}
	}
	return data, false
}

// deniedByReadPolicy reports whether path matches any of the deny regular
// expressions (checked against both the full path and the base name).
func deniedByReadPolicy(path string, deny []string) bool {
	if len(deny) == 0 {
		return false
	}
	base := filepath.Base(path)
	for _, pattern := range deny {
		re, err := regexp.Compile(pattern)
		if err != nil {
			continue
		}
		if re.MatchString(path) || re.MatchString(base) {
			return true
		}
	}
	return false
}

// looksBinary reports whether data is likely a binary file (so it should not be
// dumped into the model's context as text). It samples the first 8 KiB: a NUL
// byte, or more than ~1% invalid UTF-8 sequences, marks the file as binary.
func looksBinary(data []byte) bool {
	const sampleMax = 8000
	sample := data
	if len(sample) > sampleMax {
		sample = sample[:sampleMax]
	}
	n := len(sample)
	if n == 0 {
		return false
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}

	invalid := 0
	for len(sample) > 0 {
		r, size := utf8.DecodeRune(sample)
		if r == utf8.RuneError && size == 1 {
			invalid++
		}
		sample = sample[size:]
	}
	return invalid*100 > n // >1% invalid runes
}
