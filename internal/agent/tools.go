package agent

import (
	"encoding/json"

	"github.com/martianzhang/aigc-cli/internal/types"
)

// ToolDefs is the built-in primitive tool surface exposed to the chat agent.
//
// Domain capabilities (image/video/music generation, OCR, watermark, KB, …) are
// deliberately NOT defined here: they are provided by MCP servers configured in
// `mcp.servers` (see docs/guide-chat.md). This keeps a single source of truth
// for domain tools.
//
// Read-only primitives (read/grep/find/ls) are enabled by default; privileged
// primitives (write/edit/bash/search/fetch/web_search/web_fetch) require an
// explicit `tools_enable` entry. See IsReadOnlyPrimitive / IsPrivilegedPrimitive.
var ToolDefs = []types.ToolDefinition{
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "read",
			Description: "Read the contents of a local text file (e.g. .txt, .md, .yaml, .json, .go). Use when the user asks about or references a local file. Supports pagination via offset/limit for large files. The result is capped by the model's remaining context budget; use offset to continue.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"filepath": {"type": "string", "description": "Path to the local file to read (relative to current directory or absolute)"},
					"offset": {"type": "integer", "description": "Byte offset to start reading from (default 0). Use this to read the next chunk — the response tells you the file size and what offset to use next."},
					"limit": {"type": "integer", "description": "Max bytes to return (default 10000, max 100000); the context budget may reduce it further"},
					"max_lines": {"type": "integer", "description": "Max lines to return (default 2000, max 5000)"}
				},
				"required": ["filepath"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "write",
			Description: "Write content to a local file, creating parent directories and overwriting the file if it exists. Use only for new files or full rewrites; for surgical changes prefer edit. Requires `tools_enable` to list \"write\".",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"filepath": {"type": "string", "description": "Path to the file to write (relative to current directory or absolute)"},
					"content": {"type": "string", "description": "Full content to write to the file"}
				},
				"required": ["filepath", "content"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "edit",
			Description: "Edit a local file by replacing exact text. old_string must match exactly (including whitespace) and occur exactly once. Use for precise, surgical edits. Requires `tools_enable` to list \"edit\".",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"filepath": {"type": "string", "description": "Path to the file to edit"},
					"old_string": {"type": "string", "description": "Exact text to find (must match exactly and be unique)"},
					"new_string": {"type": "string", "description": "Replacement text"}
				},
				"required": ["filepath", "old_string", "new_string"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "bash",
			Description: bashToolDescription(),
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"command": {"type": "string", "description": "Shell command to execute"},
					"timeout": {"type": "number", "minimum": 1, "maximum": 86400, "description": "Timeout in seconds. Omit to use the configured default (300s unless defaults.chat.bash.timeout is set). Raise it for builds and test suites."}
				},
				"required": ["command"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "grep",
			Description: "Search files for a pattern (regex). Returns matching lines with file paths and line numbers. Searches the current directory by default. Use this when the user asks to find text in files, search code, or locate something in the project.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"pattern": {"type": "string", "description": "Regex pattern to search for (Go regexp syntax)"},
					"path": {"type": "string", "description": "Directory or file to search in (default: current directory)"},
					"include": {"type": "string", "description": "Glob pattern to filter files (e.g. '*.go', '**/*.md'). Only search files matching this pattern."},
					"ignore_case": {"type": "boolean", "description": "Case insensitive search (default: false)"},
					"context": {"type": "integer", "description": "Number of context lines before/after each match (default: 0)"},
					"max_matches": {"type": "integer", "description": "Max matches to return (default: 20, max: 100)"}
				},
				"required": ["pattern"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "find",
			Description: "Recursively find files by name/pattern under a directory (like fd/find). Supports glob patterns. Use this when the user asks to find files, list images in a folder, search for documents, or explore the project structure.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"pattern": {"type": "string", "description": "Glob or substring to match filenames against, e.g. \"*.png\", \"test*.go\", \"README\""},
					"path": {"type": "string", "description": "Root directory to search (default: current directory \".\")"},
					"max_results": {"type": "integer", "description": "Maximum results to return (default: 30, max: 100)"}
				},
				"required": ["pattern"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "ls",
			Description: "List the entries of a directory (non-recursive). Directories are shown with a trailing slash. Use this to explore a folder before deciding what to read.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"path": {"type": "string", "description": "Directory to list (default: current directory \".\")"}
				}
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "search",
			Description: "Search the web with the built-in free engine (DuckDuckGo) and return a ranked list of result titles and URLs. Free and needs no API key. Read a result in full with `fetch`. Use `web_search` instead when a third-party search API is configured. Requires `tools_enable` to list \"search\".",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "Search query"},
					"limit": {"type": "integer", "description": "Max results to return (default 5, max 10)"}
				},
				"required": ["query"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "fetch",
			Description: "Fetch a URL with the built-in free fetcher (direct HTTP; HTML is converted to markdown, main content only) and return its content. Non-HTML content (JSON, plain text) is returned as-is. Free and needs no API key. Large results are paginated by character offset. Use `web_fetch` to go through a configured third-party fetch API instead. Requires `tools_enable` to list \"fetch\".",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"url": {"type": "string", "description": "URL to fetch (http:// or https://)"},
					"max_length": {"type": "integer", "description": "Max characters to return (default 5000, max 50000)"},
					"offset": {"type": "integer", "description": "Character offset to start reading from (default 0). Use this to paginate through large results — the response tells you how many characters remain and what offset to use next."}
				},
				"required": ["url"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "web_search",
			Description: "Search the web through the configured third-party search provider (defaults.search.provider) and return a ranked list of result titles and URLs. The provider may bill per request. Requires a configured third-party provider under web_search.* and `tools_enable` to list \"web_search\".",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "Search query"},
					"limit": {"type": "integer", "description": "Max results to return (default 5, max 10)"}
				},
				"required": ["query"]
			}`),
		},
	},
	{
		Type: "function",
		Function: types.ToolFunction{
			Name:        "web_fetch",
			Description: "Fetch a URL through the configured third-party fetch API (the same provider web_search uses) and return its content as provider-formatted Markdown. The provider may bill per request. Requires a fetch-capable provider under web_search.* and `tools_enable` to list \"web_fetch\". For free fetching use `fetch`.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"url": {"type": "string", "description": "URL to fetch (http:// or https://)"},
					"max_length": {"type": "integer", "description": "Max characters to return (default 5000, max 50000)"},
					"offset": {"type": "integer", "description": "Character offset to start reading from (default 0). Use this to paginate through large results — the response tells you how many characters remain and what offset to use next."}
				},
				"required": ["url"]
			}`),
		},
	},
}

// readOnlyPrimitives are enabled by default (safe, no side effects).
var readOnlyPrimitives = map[string]bool{
	"read": true,
	"grep": true,
	"find": true,
	"ls":   true,
}

// privilegedPrimitives require an explicit `tools_enable` entry.
var privilegedPrimitives = map[string]bool{
	"write":      true,
	"edit":       true,
	"bash":       true,
	"search":     true,
	"fetch":      true,
	"web_search": true,
	"web_fetch":  true,
}

// IsPrimitive reports whether name is one of the built-in primitives.
func IsPrimitive(name string) bool {
	return readOnlyPrimitives[name] || privilegedPrimitives[name]
}

// IsReadOnlyPrimitive reports whether name is a default-on, side-effect-free primitive.
func IsReadOnlyPrimitive(name string) bool { return readOnlyPrimitives[name] }

// IsPrivilegedPrimitive reports whether name requires explicit opt-in.
func IsPrivilegedPrimitive(name string) bool { return privilegedPrimitives[name] }
