# AI Chat

Use `aigc-cli chat` for interactive multi-turn AI conversations with tool-calling support.

## Basic Usage

```bash
# Single message
aigc-cli chat --message "Hello, who are you?"
aigc-cli chat --prompt "Hello, who are you?"    # alias (also -p)
aigc-cli chat -p "Hello, who are you?"

# Interactive REPL mode
aigc-cli chat

# Piped stdin becomes one user message (non-interactive)
echo "Explain Go context in one line" | aigc-cli chat
aigc-cli chat < prompt.txt
```

`--prompt` / `-p` is an alias for `--message`: both are repeatable and may be mixed (values are combined in command-line order).

If a `--message` / `--prompt` value names an **existing file**, its contents are used as the message (matching `--prompt` on `image` / `video` / `audio`). `-` stays literal, and piped stdin is still appended as an extra message.

Piped stdin is sent as one additional user message with leading/trailing whitespace trimmed. When `--message` / `--prompt` flags are also present, both are combined: every flag value comes first and the piped text is appended as the final user message. `--json` (including `--json -`) owns stdin instead, and in an interactive terminal stdin belongs to the TUI.

## Omitting `chat` (root default)

When no subcommand is given, `aigc-cli` defaults to chat, so these are equivalent:

```bash
# Interactive chat
aigc-cli
aigc-cli --save                     # interactive + persist the session
aigc-cli --session <id|file>        # resume a session

# One-shot chat: positional args become one user message
aigc-cli "Hello, who are you?"
aigc-cli -p "Hello, who are you?"
aigc-cli -p "en to zh" "hello"      # instruction first, then the positional text

# Pipe + instruction
echo "hello" | aigc-cli -p "en to zh"
```

Message order is fixed: `--message` / `--prompt` → positional args → piped stdin.

> `--interactive` cannot be combined with positional args; use `aigc-cli --interactive` without a message.
> Without a TTY the TUI never opens: empty stdin plus no `-p/--message` fails with `no input` and sends no request.

## Interactive REPL

Start the interactive chat:

```bash
aigc-cli chat
> Hello
> generate an image of a cat
```

The REPL supports:
- Multi-turn conversation
- Tool calling (built-in primitives + tools from configured MCP servers)
- Streaming output
- Thinking-model traces: while a model streams reasoning (Ollama's `reasoning`, DeepSeek/OpenRouter's `reasoning_content`), it appears live in a dim `Thinking:` block above the answer. The block is collapsed to a one-line preview by default; `Ctrl+O` or a click on the block expands or collapses it. The trace is shown but never added to the conversation history. Non-interactive runs write it to stderr with a `[thinking]` prefix, so stdout stays clean for pipes
- Command history
- Scroll the conversation with PgUp/PgDn or the mouse wheel
- **Drag with the left mouse button to select transcript rows and copy them**: on release the selected text is written to the clipboard with the `┃` frame and trailing padding stripped, and display-only line wrapping is rejoined, so multi-line copies paste cleanly. Hold `Shift` (or `Option`/`⌥` on iTerm2) to use the terminal's own selection instead; `/copy` copies the last assistant response verbatim
- Tool calls render as cards: `bash` shows the first line of the command, abbreviated to 100 columns (multi-line scripts end with `…`); **click the card or press `Ctrl+O`** to see the full command. `write`/`edit` show a `+/-` diff preview, and results longer than 20 lines are folded (click or `Ctrl+O` expands or collapses the card). Thinking traces are collapsed to a one-line preview by default; `Ctrl+O` expands the latest thinking or tool card
- Slash commands, `/name [text]` to show or set the session name (no argument auto-names an unnamed session from its first user message), `/save [name]` to save the current chat as a session, `/session [n|id|path]` to list or switch saved sessions, `/skills` to list loaded skills, `/skill:<name> [args]` to load one explicitly, and `!<shell_cmd>` to run a shell command in the background (default 300s timeout, see `defaults.chat.bash.timeout`; Esc / Ctrl+C interrupts it; the message area echoes `$ <cmd>` followed by its output)
- `@path` file references: text files are inlined, images are attached (Tab completes paths; governed by `defaults.chat.read_deny`)

Layout:
- The top bar shows the session label followed by the working directory (`$HOME` is shortened to `~`). The model is shown once, in the status bar below the input box, instead of being repeated in both places.
- The startup banner (logo + shortcut hints) stays at the top of the scrollable transcript for the whole session; it is not dropped when you send the first message.
- Messages are rendered as blocks with a coloured left bar (`┃`) that spans every line — blue for `You:`, green for `Assistant:`. Long lines, including CJK text and URLs, are wrapped to the terminal width instead of being cut off.
- Markdown tables in replies take their natural, content-based width instead of being stretched across the terminal, so a two-column table stays compact; only a table wider than the message area is clamped to it and wraps its cells.
- The input box starts at one row and grows with the draft up to five rows, then scrolls internally. A thin rule separates it from the transcript above, so the input stays anchored when the messages fill the screen.

Multi-line input: `Shift+Enter`, `Alt+Enter` and `Ctrl+J` all insert a line break; plain `Enter` sends the message. The draft stays editable while a reply is streaming: `Enter` only adds a line break then, and sending waits until the turn finishes. On startup the TUI enables xterm's `modifyOtherKeys` protocol (`CSI > 4 ; 2 m`) so modified Enter keys can be told apart from a plain one. This works on xterm, iTerm2, kitty, WezTerm and Ghostty; Apple's Terminal.app does not report those keys — use `Alt+Enter` / `Ctrl+J` there (or enable "Use Option as Meta key").

`↑` / `↓` move the cursor inside a multi-line draft; on the first/last line they step through the command history instead.

`Option/Alt+←` (or `Option/Alt+B`) moves the cursor back one word; when only whitespace is left of the cursor it jumps to the start of the draft.

Interrupting and exiting:
- `Esc` or `Ctrl+C` while a turn is running interrupts it for real: the HTTP request and any running `bash`/MCP tool stop, and partial output is kept with an `[interrupted]` marker.
- `Ctrl+C` while idle exits. `Ctrl+D` also exits, but is ignored while the input box has a draft so typed text is not lost.

## Sessions (`--save` / `--session`)

Chat is **not saved by default**. `--save` starts a new JSONL session; `--session <id|file>` resumes one and keeps appending.

```bash
# New session with an automatic id
aigc-cli chat --save

# Resume by id (looked up in the session directory)
aigc-cli chat --session 20261028T101500Z-ab12cd

# Resume by path; a missing file is created at that path
aigc-cli chat --session ./logs/review.jsonl

# Custom session directory
aigc-cli chat --save --session-dir ./sessions

# Name a session; --name also renames on resume
aigc-cli chat --save --name "review auth"
aigc-cli chat --session 20261028T101500Z-ab12cd --name "review auth v2"

# List saved sessions (read-only, no API key, no TUI)
aigc-cli chat --list-sessions
aigc-cli --list-sessions --session-dir ./sessions
aigc-cli chat --list-sessions --session-limit 0     # every session
```

- Default directory: `~/.config/aigc-cli/sessions/`; files are `0600`, the directory is `0700`.
- `--list-sessions` prints saved sessions newest first (name, id, last-write time, message count, model and first user message) and exits. `aigc-cli --list-sessions` is equivalent. It shows the newest 20 by default and prints the total; `--session-limit 0` lists all, `--session-limit N` sets a custom page size. It needs no API key and cannot be combined with `--save`, `--session`, `--name`, `--json`, `--dry-run`, `--interactive`, or a message.
- A `--session` id is resolved only in the session directory. A missing id is an error, so a typo never silently starts a new session. A path that does not exist is created (including parent directories).
- `--save` and `--session` are mutually exclusive. `--json` cannot be combined with either. `--dry-run --session` builds the request from the stored history without writing.
- Resume restores **conversation history**. The system prompt (including AGENTS.md) is stored with the session and reused, so a resumed session keeps the prompt it actually ran with. `--system` is allowed for a new session; an existing session that already has a system prompt rejects it.
- Model/provider come from the current flags or config; `--model` can switch models while continuing the same session.
- Inside the TUI, `/model` (Tab completes provider/model names) lists the current provider's `/models` catalogue (with context windows), `/model <name>` switches the model within the current provider, and `/model <provider> <model>` switches both in one step. `/provider <name>` switches to a provider configured under `providers.<name>`. A provider switch uses that provider's configured model when present, otherwise it keeps the current model. A provider switch rebuilds the client immediately; both switches re-resolve the context window and preserve conversation history.
- A switch appends a `model` record to the session. On a resumed interactive session, if neither `--provider`/`--model` nor `defaults.chat.provider`/`defaults.chat.model` selects one, the session's last provider/model is reused; explicit CLI or config still wins.
- Image attachments store metadata only (name, MIME type, byte count), never base64. Resumed history keeps the `[attached image: path]` text.
- Tool output is capped at 32 KiB per result by default; longer output is truncated with `[truncated: showing N of M bytes]`. Configure with `defaults.chat.session_tool_output_max_bytes`.
- The bash tool has a hard 1 MiB limit on combined stdout+stderr. Excess output is streamed away while the command runs and marked `[output truncated: ...]`; all tool results also pass through the same limit before entering history. A huge result therefore cannot exhaust memory or blow up the next request. For complete output, redirect the command to a file and page through it with `read` / `grep`.
- The session file is a complete log: `/compact` and auto-compaction never delete messages, they append a `compaction` record. On resume the model receives the latest summary plus the recent messages kept verbatim after the compaction point, so a large file does not mean a large context.
- Compaction keeps roughly `keep_recent_tokens` of recent messages. The `compaction` record advances `up_to_seq` only to the last summarized message and stores `first_kept_seq` for the retained tail.
- If `--context-size` is not set explicitly, resume re-resolves the window: CLI/config > the session's explicit value (only when provider + model are unchanged) > model/provider override > built-in table > provider `/models` (unknown models) > `fallback_context_window` (default 128000). Switching models no longer inherits the old window blindly.
- Compaction records also store the reason (`threshold` / `manual` / `overflow` / `emergency`), summary model, summary usage, and read/modified file lists.
- `--name <text>` sets the session name; inside the TUI, `/name <text>` renames it. `/name` without an argument auto-names an unnamed session from its first user message (local, no extra API call). The header shows the name, falls back to `Session <id>` for an unnamed session, and keeps `Chat with AI` when no session is active.
- The TUI status bar shows `rec: <filename>`; a newly created session prints its path and a ready-to-run resume command (`aigc-cli chat --session <id>`, plus `--session-dir` when a custom directory is used) **to stderr**, so stdout carries only the model reply and stays safe to pipe.
- Inside the TUI, `/session` (aliases `/sessions` and `/resume`) lists the 20 most recent saved sessions, newest first, with the current one marked `*`; `/session <number|id|path>` switches to one. A number refers to the list, an id is resolved in the session directory, and a path must already exist. When more exist, the list prints the total and points at `/session find <text>`, which searches every session by name, id, first message, model, cwd or path. Use `/save [name]` to save an unsaved chat; on an existing session it renames it or reports its path.
- If the current chat was not started with `--save`, run `/save` first or answer the switch prompt: `[s]ave / [d]iscard / [c]ancel`. Saving auto-names the session and leaves it open, so a failed switch still keeps the conversation persisted. Switching restores the target's history, system prompt, provider/model and context window; explicit `--provider`/`--model` still win. It also clears session-scoped "always allow" tool approvals and is refused while a turn or compaction is running. Switching restores the conversation and model selection only; it does not change the working directory, tools, or skills.
- Session listing scans at most the first 8 MiB of each transcript; a larger file may fall back to its id as the display name, but switching by id or path still works.
- Do not open the same session file in two TUIs at once; there is no cross-process file lock.

The first JSONL line is a `header` (schema, id, cwd, provider, model, context_size, context_size_source). Subsequent records are `system` / `message` / `compaction` / `clear` / `session_info` / `model` / `end`. `context_size_source` is `explicit` or `auto`, so resume can decide whether to re-resolve the window for the current model. `model` records the latest interactive provider/model switch and its window source. `session_info` stores the session name; the latest record wins. The file can be analyzed with `jq` or `grep`, or copied as an export.

## File References (@)

Reference local files in a message with `@path` — no need to paste their contents.

```bash
# Interactive: type @ and press Tab to complete a path
aigc-cli chat
> review @internal/cli/chat/chat.go

# Works non-interactively too
aigc-cli chat --message "explain @main.go"
```

| File type | Behaviour |
|---|---|
| Text file | Inlined in place as `<file name="path">content</file>` |
| Image (png / jpeg / gif / webp) | Sent as an image attachment (base64); the text keeps an `[attached image: path]` marker. Requires a vision-capable model |
| Binary file | Not inlined; the `@path` token is left as-is with a warning |
| Text > 1 MiB / image > 20 MiB | Refused with a warning |
| Unresolvable token | Left as-is (`@user` and `@scope/pkg` are never mistaken for paths) |

**Tab completion:** type `@` then press `Tab` to cycle matching project files. Inside a git repository this uses `git ls-files` (honouring `.gitignore`); otherwise it falls back to a walk that skips hidden entries.

**Safety:**

- `@` reads share the exact policy of the `read` tool: patterns in `defaults.chat.read_deny` block them the same way. A blocked file is never read — only a warning is shown.
- Binary files are never inlined as text, so garbled bytes cannot be pushed into the context.
- Applies to **user messages only**; `@` inside tool-call arguments is expanded by separate logic (see the `read` primitive below).
- **`--json` does not support `@` attachments**: a `--json` body is sent verbatim, so an image attachment has nowhere to go. Combining the two fails fast with a hint to use `--message` instead; a hand-written multimodal `content` array in the body is likewise unsupported — pass it with `--inject-json`.

## Tool Calling

Chat ships a small set of **primitives** (names aligned with pi coding agent). Domain capabilities (generation, detection, knowledge base, …) are provided by **MCP servers** instead (see [MCP servers](#mcp-servers-chat-as-an-mcp-client)).

| Primitive | Default | Description |
|---|---|---|
| `read` | ✅ | Read a local text file (`offset`/`limit` byte pagination plus `max_lines`; the result is also capped by the remaining context budget) |
| `grep` | ✅ | Regex search file contents |
| `find` | ✅ | Find files by name/glob (recursive) |
| `ls` | ✅ | List a directory (non-recursive) |
| `write` | ⛔ | Write/overwrite a file, creating parent dirs |
| `edit` | ⛔ | Exact-text replace (`old_string` must be unique) |
| `bash` | ⛔ | Execute a shell command in the current directory (platform shell auto-selected, see below); 300s default timeout, adjustable per call with `timeout` |
| `search` | ⛔ | Built-in web search (DuckDuckGo, free, no key); returns titles + URLs |
| `fetch` | ⛔ | Built-in URL fetch: HTML → Markdown (main content, token-efficient), non-HTML as-is; free, SSRF-guarded |
| `web_search` | ⛔ | Search through a **third-party API** (vendor chosen by `defaults.search.provider`; may be billed); returns titles + URLs |
| `web_fetch` | ⛔ | Fetch through a **third-party API** (same vendor; returns provider-formatted Markdown; may be billed) |

> **Reading large files**: `read` returns at most 10KB / 2000 lines by default, 100KB / 5000 lines at most, and is capped again by the **remaining context budget**. When truncated, the result tells the model which `offset` to use next; an exhausted budget returns a notice instead of content. `@path` mentions and `@file` arguments are capped by the same budget, so oversized files are never silently pulled into the context.
>
> **Editing large files**: `edit` needs the whole file for exact replacement and rejects files above 16 MiB.

**Read-only primitives** (`read`/`grep`/`find`/`ls`) are on by default. **Privileged primitives** (`write`/`edit`/`bash`/`search`/`fetch`/`web_search`/`web_fetch`) are off by default and require an explicit `tools_enable` entry — the safety gate for handing file-writes/command execution/network access to the model.

> **Cross-platform shell**: `bash` selects its executor per platform. macOS/Linux use `zsh`/`bash`/`sh`; Windows **prefers Git Bash / MSYS2 / Cygwin / busybox**, where `/dev/null`, `ls`, `grep`, `find` and other Unix syntax work as written. Only when no POSIX shell is installed does it fall back to PowerShell 7 / Windows PowerShell 5.1 / `cmd.exe`. In the PowerShell/cmd fallback common idioms are translated automatically (`/dev/null` → `$null` / `NUL`, `ls -la`, `find -name`/`-type`, `grep -rn`, `head`/`tail`, `export`, `which`, `rm -rf`, `mkdir -p`, `cp -r`, `touch`, `curl`, …; forms with pipes, redirections or complex options are left untouched and the system/failure hints steer the model to the built-in tools), and the active shell is included in the system prompt and tool description so the model emits matching syntax. **For reading/searching files, still prefer the `read`/`grep`/`find`/`ls` tools** — they are pure-Go and do not depend on system commands, so they are the most portable path. The `bash` child process also inherits the effective proxy (`--http-proxy` / config `http_proxy` / environment), exported as `HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY`; `--no-proxy` removes those variables instead (see "Proxy" in the installation guide).
>
> **WSL**: a binary running inside WSL is a Linux build (`GOOS=linux`), so it takes the normal POSIX path — `/dev/null` and Unix commands work natively and the Windows compatibility branch is never entered. Conversely, a native Windows `aigc-cli.exe` that finds only WSL's `C:\Windows\System32\bash.exe` skips it deliberately (WSL's `/mnt/c` namespace does not match the Windows process's cwd) and falls back to Git Bash / busybox / PowerShell.
>
> **Timeout**: `bash` defaults to **300s**. On timeout the whole process tree is terminated (not just the shell), and the model is told to retry with a larger `timeout`; a descendant that escapes the group and keeps the output pipes open can delay the return by at most 5s. The model may pass `timeout` (seconds, max 86400) per call; `!<shell_cmd>` has no model argument and uses the same configured default (it runs in the background, so Esc / Ctrl+C can interrupt it). To change it:
>
> ```yaml
> defaults:
>   chat:
>     bash:
>       timeout: 600   # seconds; omit for 300
> ```

Domain tools (`generate_image`, `recognize_text`, `kb_find`, …) are no longer defined in chat; they come from MCP servers. To use aigc-cli's own tools, point `mcp.servers` at `aigc-cli mcp` (see below).

> `read` can read **any file** by default. To block sensitive files, set `defaults.chat.read_deny` to a list of **filename/path regexes** (Go regexp, matched against the path or base name); leave it empty to allow everything. Example: `read_deny: ["\\.pem$", "^id_rsa$", "\\.env$"]`.
>
> **Binary protection**: `read` sniffs content — files with NUL bytes or many invalid UTF-8 sequences (images, executables, …) are not returned as text; they report `[binary file — not displayed as text]` so garbled bytes never enter the context.
>
> **`fetch` main-content extraction**: HTML fetched by the built-in `fetch` is first run through readability to extract the main article, then converted to Markdown (nav/footer boilerplate dropped — a big token saving); when no article can be extracted it falls back to converting the whole page. Non-HTML (JSON, plain text, …) is returned as-is. Results are paginated by **character** (not byte): `max_length` defaults to 5000 and caps at 50000; read further with the `offset` given in the response.
>
> The built-in `fetch` is free and **SSRF-guarded**: before the request it rejects loopback / private / link-local / cloud-metadata addresses (e.g. `169.254.169.254`) and re-validates every redirect hop. The third-party `web_fetch` sends the request to the vendor, whose own security policy applies.

### Web access: built-in vs third-party

Chat has two sets of web primitives. The naming rule is — **no `web_` prefix = built-in and free; a `web_` prefix = goes out to a third-party API (may be billed)**:

| Capability | Built-in (free) | Third-party API (billed by the vendor) |
|---|---|---|
| Search | `search` (DuckDuckGo scrape) | `web_search` (vendor chosen by `defaults.search.provider`) |
| Fetch | `fetch` (local HTTP + readability) | `web_fetch` (same vendor's fetch endpoint) |

All four are **privileged primitives** and must be listed in `tools_enable`:

```yaml
tools_enable:
  - "search"
  - "fetch"
  - "web_search"
  - "web_fetch"
```

> CLI equivalents: `aigc-cli search "query"` searches without touching the knowledge base, using configured vendors with a free DuckDuckGo fallback; `aigc-cli fetch <url>` downloads one page as Markdown; `aigc-cli kb search` additionally fetches page bodies and indexes them.
>
> These web primitives (and `aigc-cli search` / `kb fetch`) follow the top-level `timeout` (or `--timeout`), falling back to a **30s** per-request limit when unset. Note that `--timeout` is not forwarded to the MCP child process: for the MCP-provided `web_search`/`web_fetch`/`fetch`, set `timeout` in the config file instead.

The built-in `search`/`fetch` need **no configuration and cost nothing**. The third-party `web_search`/`web_fetch` are served by the vendors declared under the top-level `web_search.*`, with `defaults.search.provider` selecting the **shared default vendor**. Vendors generally offer both search and fetch, so the two primitives **share one vendor selection** — there is no separate fetch setting:

```yaml
web_search:
  deepseek:
    type: deepseek             # in-house engine, provides both Search and Fetch
    api_key: "sk-xxx"          # $0.75/1000 successful requests (Search and Fetch alike)
  doubao:
    type: doubao
    api_key: "your-doubao-api-key"
  firecrawl:
    type: firecrawl
    api_key: "fc-xxx"
  exa:
    type: exa                  # neural search; also provides Contents (fetch)
    api_key: "exa-xxx"
  tencent:
    type: wsa                  # Tencent Yuanbao Search (search only, no fetch)
    api_key: "sk-xxx"

defaults:
  search:
    provider: deepseek          # shared: CLI search / kb search / chat / MCP
```

- `provider`: a vendor name such as `deepseek` / `exa` / `brave`; there is no
  automatic selection.
- The `--search-provider` flag overrides the config for one run (precedence:
  `--search-provider` > `defaults.search.provider`).
- `defaults.search.provider` is the **shared default**: `aigc-cli search`,
  `kb search`, chat/MCP `web_search`/`web_fetch`, and MCP `kb_search` all use it.
- `web_search` uses **third-party vendors only**: the built-in DuckDuckGo is
  excluded. With no `defaults.search.provider` or a missing vendor,
  `web_search`/`web_fetch` **error out and point you at the built-in
  `search`/`fetch`** — no silent spend, no silent downgrade.
- `web_fetch` needs a **fetch-capable vendor** (e.g. `deepseek`/`exa`); search-only vendors (`duckduckgo`/`brave`) do not provide it.
- One call returns 5 results by default, at most 10.
- Unlike `kb search`, chat's web primitives **search/fetch only — they do not save to the knowledge base**; `kb search` still uses the same `web_search.*` vendor config (including the free DuckDuckGo fallback).

### Project context (AGENTS.md)

On startup, Chat loads `AGENTS.md` as **project context** and appends it to the system prompt:

- Global: `~/.config/aigc-cli/AGENTS.md` (applies to every session);
- Project: it searches `AGENTS.md` **upward** from the current directory to the repository root (the first ancestor containing `.git`); multiple files are concatenated outermost → innermost (innermost is most specific).

Nothing is added when no file exists. Put project conventions, build/test commands, and style notes here.

### Agent Skills

Chat implements the [Agent Skills](https://agentskills.io/specification) specification and reads the
cross-client `.agents/skills` convention — there is **no aigc-cli-specific skills directory**. At
startup only each skill's `name` and `description` are added to the system prompt; when a task
matches, the model loads the full `SKILL.md` with the `read` tool (progressive disclosure, so
inactive skills cost no instruction tokens).

Locations:

- User: `~/.agents/skills/<name>/SKILL.md` (available in every project);
- Project: `.agents/skills/<name>/SKILL.md` searched **upward** from the current directory to the repository root (the first ancestor containing `.git`).

Minimal example:

```markdown
---
name: pdf-tools
description: Extract text and tables from PDF files. Use when reading or converting PDFs.
---

# PDF tools

Read `references/formats.md` before converting a document.
Run `scripts/extract.sh` relative to this skill directory.
```

Configuration (`~/.config/aigc-cli/config.yaml`):

```yaml
skills:
  enabled: true          # false = disable automatic discovery (--skill still works)
  paths:                 # equivalent to repeated --skill; files or directories
    - "~/team-skills"
    - "./my-skills"
```

CLI overrides for a single run:

```bash
aigc-cli chat --skill ~/team-skills --skill ./review.md
aigc-cli chat --no-skills          # disable all skill discovery and loading
```

Precedence: CLI `--no-skills` (hard off; ignores `--skill` and `skills.paths`) > `skills.enabled` > enabled by default. `--skill` and `skills.paths` load after automatic discovery and override a discovered skill with the same name.

Rules and behavior:

- `name` is required (max 64 characters; lowercase letters, numbers, and hyphens); `description` is required (max 1024 characters). Invalid fields produce warnings but do not stop loading;
- Duplicate names: project skills override user skills; within one directory the first discovered skill wins (`-v` prints collision warnings);
- `disable-model-invocation: true` hides a skill from automatic selection while keeping `/skill:<name>` available;
- `/skills` lists the loaded skills (name, scope, description); `/skill:<name> [args]` loads one explicitly;
- Relative paths in the instructions resolve against the skill directory; run `scripts/` through `bash` (governed by `tools_enable` / `tools_disable`);
- The catalog is only injected when the `read` tool is available, because the model needs it to open `SKILL.md`;
- The catalog is written into the system prompt when a session is created; resuming an older session keeps that session's catalog (same behavior as `AGENTS.md`);
- One-shot mode works too: `aigc-cli chat -m "/skill:pdf-tools extract report.pdf"`.

Tools can be enabled/disabled via config:

```yaml
# Top-level: opt into privileged primitives (read-only ones are on by default)
tools_enable:
  - "read"
  - "grep"
  - "find"
  - "bash"        # enable shell
  - "write"       # enable file writes
  - "web_search"  # third-party search API (billed by the vendor)
  - "web_fetch"   # third-party fetch API (billed by the vendor)
  # - "search"    # built-in web search (DuckDuckGo; free, no key)
  # - "fetch"     # built-in fetch (local readability; free)

# Top-level blocklist always wins
tools_disable:
  - "remove_watermark"

defaults:
  chat:
    tools: ["*"]              # narrow the (primitives ∪ MCP) union; empty or ["*"] = all
    # disable_tools: ["grep"]
```

### MCP servers (chat as an MCP client)

Chat can act as an **MCP client**: it connects to arbitrary stdio MCP servers and
merges their tools into the agent's toolset. There is **no built-in server** — to
use aigc-cli's own AIGC tools from chat, add an entry pointing at `aigc-cli mcp`:

```yaml
mcp:
  servers:
    # aigc-cli's own AIGC tools
    - name: aigc
      command: aigc-cli                    # use an absolute path if not on $PATH
      args: ["mcp"]
      # tools_enable: ["generate_*"]        # expose only matching tools (glob, empty = all)
      # tools_disable: ["remove_watermark"] # exclude tools (wins over enable)
      # enabled: true                       # default true
      # env: ["KEY=VALUE"]                  # extra env for the child process
    # third-party example
    - name: playwright
      command: npx
      args: ["-y", "@playwright/mcp"]
      tools_enable: ["browser_*"]
```

| Field | Description |
|---|---|
| `name` | Server id (logs/errors); falls back to `command` when empty |
| `command` / `args` | Launch command (currently **stdio** only) |
| `env` | Extra/overriding child env vars (`KEY=VALUE`); parent env is inherited |
| `tools_enable` / `tools_disable` | Filter tools exposed to the model from this server (glob; disable wins) — **chat-side only** |
| `enabled` | Whether to connect (default `true`) |

- Per-server `tools_enable`/`tools_disable` only affect **what chat sees**; they do not change the MCP server's own exposed tool surface (controlled by the top-level `tools_enable`/`tools_disable`).
- **Built-in primitives win over same-named MCP tools**: if a server also exposes `search`/`fetch`/…, chat always uses **the CLI's own implementation** — the colliding MCP tool is neither sent to the model nor executed, and `-v` logs the names that were shadowed. This also avoids emitting two functions with the same name, which most providers reject. Rename the MCP tool if you need its version to take effect.
  > Note: aigc-cli's own MCP server exposes domain capabilities only — **never the generic local primitives `read`/`write`/`bash`**. Name clashes can only come from same-named web tools or from a third-party server.
- The merged toolset is still subject to the top-level `tools_enable`/`tools_disable` and `defaults.chat.tools`/`disable_tools`.
- A server that fails to connect (missing command, init timeout, …) is **skipped** with a stderr notice; other servers and the chat keep working. The startup handshake defaults to **30s**, can be raised with the top-level `timeout`, and is capped at 60s.
- Connections open at startup and close on exit; `/tools` lists every tool, including MCP-provided ones. The list shows only each tool's **first line** — MCP descriptions run 13–24 lines (including an `Examples:` block), and inlining them wholesale broke the alignment. Use `/tools <name>` for the full text.
- Image/audio tool results are surfaced to the model as **local file paths** (no inlined media); generated files are already on disk, so the model reports their locations.

### On-demand tool loading (default)

MCP tools load on demand by default: a request carries only the **primitives** plus two meta-tools. The model calls `search_tools` (keyword → tool names + one-line descriptions) to find what it needs, then `load_tools` to enable them — the full schemas enter context on **subsequent** turns. Primitives are always available and unaffected. This keeps small local windows from being overwhelmed by large MCP schemas up front.

To keep every MCP schema resident (direct calls, but context cost on every request), opt out explicitly:

```yaml
defaults:
  chat:
    tools_on_demand: false
```

Or for one run:

```bash
aigc-cli chat --tools-on-demand=false ...
```

`/tools` still lists every MCP tool (including ones not loaded yet) and notes the on-demand state.

### Tool confirmation (TUI)

In interactive mode, a privileged tool that matches a confirmation rule pauses before execution. The tool card stays visible and the input box is replaced by a prompt:

| Key | Meaning |
|---|---|
| `y` | Allow this call |
| `a` | Always allow this tool for the rest of the process (not persisted) |
| `n` | Deny; the turn stops immediately — the rest of the batch is skipped and the model gets no further round trip |
| `s` | Deny **and** tell the model what to do instead (see below) |
| `Esc` | Deny and interrupt the current turn |

The `[y] allow once   [a] always   [n] deny   [s] suggest   [Esc] stop` legend at the bottom of the prompt is also **clickable**: it performs exactly the same action as the matching key (`[s]` opens the suggestion box, which still needs typed input). While a confirmation is pending, terminals that support OSC 9;4 (iTerm2, Windows Terminal, …) switch the tab progress bar to **paused (yellow)** instead of the green in-progress bar.

#### `s`: reject with guidance

`n` means stop: the tool does not run, any remaining tool calls from the same model reply are skipped, and the model is not asked to continue — the turn ends and control returns to you. If you want the model to fix its approach instead of stopping, use `s`: the tool still does **not** run, but the model receives, within the same response:

```
The user rejected this tool call and asked for a different approach: use read for that file instead of bash
```

and can switch tools or approach immediately.

- `Enter` sends; an empty box counts as `n` (nothing to pass on). `Alt+Enter` / `Shift+Enter` add a newline.
- `Esc` returns to the `y/a/n/s` prompt without answering.
- The suggestion box borrows the input box: your draft is saved on entry and restored on exit, so nothing is lost.
- `s` never adds the tool to "always allow" — the next call is still confirmed.

`bash`, `write` and `edit` are confirmed by default. Customise with `defaults.chat.confirm_tools` (Go regexp, matched against `"<tool> <target>"`):

```yaml
defaults:
  chat:
    confirm_tools:
      - '^bash\b'                   # every shell command
      - '^(write|edit) .*\.env$'    # only .env writes/edits
      - '^generate_image\b'         # image generation (billed per call)
      - '^bash .*rm\s+-rf'          # only dangerous rm -rf
```

- `target` is: the full command for `bash`, the path for file tools, the URL for `url` tools, the query for search tools, and compacted argument JSON otherwise.
- `.` does not cross newlines in multi-line shell commands; prefix the pattern with `(?s)` when you need that, e.g. `(?s)^bash .*rm\s+-rf`.
- **Default** (key absent) is `^bash\b`, `^write\b`, `^edit\b`; an explicit `confirm_tools: []` turns confirmation off.
- An invalid regex fails before the TUI starts or the first request instead of silently disabling the check.
- Without `--yes`: the TUI confirms each call; non-interactive mode (`--message` / piped input / positional text) is **fail-closed**, so a matching tool does not run and the model receives a blocked tool result.
- With `--yes`: both the TUI and non-interactive mode auto-approve every matching tool.
- User-initiated `!shell` and `/<tool>` calls are treated as explicit intent and are not confirmed.

```bash
# Non-interactive: bash is blocked by default
aigc-cli "What is today's date?"

# Explicitly allow tool calls (non-interactive)
aigc-cli --yes "What is today's date?"

# The TUI also skips every confirmation
aigc-cli --yes
aigc-cli --interactive --yes
```

## Parameters

| Parameter | Description | Default |
|---|---|---|
| `--message` | User message (repeatable; non-interactive mode) | — |
| `--prompt`, `-p` | Alias for `--message` (repeatable; mixed use preserves command-line order) | — |
| `--model` | Model name | `deepseek-v4-flash` |
| `--temperature` | Response temperature | `0.7` |
| `--max-output` | Max response tokens | `4096` |
| `--context-size` | Input context window in tokens. `0` auto-detects (explicit config > session record > model/provider override > built-in table). Auto-compacts near the window and keeps a recent tail | `0` (auto) |
| `--reserve-tokens` | Tokens reserved for output and tool schemas; threshold = window − max(reserve, max-output + 1024) | `0` (16384) |
| `--keep-recent-tokens` | Recent tokens kept verbatim after compaction | `0` (20000, capped at half the window) |
| `--no-auto-compact` | Disable automatic compaction; manual `/compact` still works | `false` |
| `--system` | System prompt | — |
| `--json` | Pass messages as JSON; forwarded **verbatim** when no flags are set, so unmodeled fields (e.g. `reasoning_effort`, vendor-private keys) reach the API. Explicitly-set flags override the matching key | — |
| `--inject-json` | Merge a JSON object **on top of** the generated body (objects recurse, arrays append, scalars overwrite). Use it for vendor-only fields (native web search, reasoning, routing); takes precedence over `--json` | — |
| `--dry-run` | Print the equivalent curl (real endpoint + body) without calling the API | — |
| `--yes`, `-y` | Auto-approve confirm-gated tools in both the TUI and non-interactive mode | `false` |
| `--no-tui` | Never open the TUI; require `-p/--message` or piped input (for agents/CI) | `false` |
| `--save` | Start a new JSONL session | off |
| `--session-dir` | Session directory | `~/.config/aigc-cli/sessions` |
| `--session` | Resume a session by id or JSONL path (implies saving) | — |
| `--name` | Set the session name; renames on resume (requires `--save` or `--session`) | — |
| `--skill <path>` | Add a skill file or directory (repeatable; `.md` or directory; overrides a discovered skill with the same name) | — |
| `--no-skills` | Disable all skill discovery and loading (including `--skill` and `skills.paths`) | `false` |
| `--tools-on-demand` | Load MCP tools on demand (`search_tools`/`load_tools`); use `--tools-on-demand=false` to keep every schema resident | `true` |
| `--search-provider` | Vendor name for the `web_search`/`web_fetch` primitives (`duckduckgo`/`firecrawl`/`brave`/`doubao`/`deepseek`/`exa`/`wsa`/`pixabay`/`pexels`); overrides `defaults.search.provider` | — |

### Context Management

Auto-compaction triggers when:

```
context tokens > window − max(reserve_tokens, max_output + 1024)
```

- The window comes from `--context-size` / `defaults.chat.context_size`; otherwise it is resolved from the session's explicit value (same model only), model/provider overrides, the built-in model table, or the provider's `/models` `context_length` (for Ollama: `/api/ps` `context_length` or `/api/show` `num_ctx`). The built-in table only covers mainstream 2026 vendor families with a window of at least 128K; models not matched by the table fall through to `/models`, then to `fallback_context_window` (default 128000). Legacy models that still match a family prefix use that family's default. The `/models` probe only runs when the built-in table does not know the model; it is bounded to 2 seconds and cached in-process (positive results 1 hour, failures 5 minutes). Disable it with `auto_detect_context_window: false` (enabled by default). Override the window with `--context-size` or `defaults.chat.context_size`.
- Only messages before the cut point are summarized; roughly `keep_recent_tokens` of recent messages are kept verbatim.
- Summaries use a fixed structure (Goal / Progress / Key Decisions / Next Steps), update the previous summary incrementally, and append read/modified file lists.
- The summary request serializes the conversation as text, truncates tool results to `compact_tool_result_chars` (default 2000), and replaces images with placeholders instead of resending base64.
- Transient summary errors are retried. Repeated failures enter a cooldown. A provider context-overflow error forces one compact-and-retry; if that also fails, a local emergency trim drops the oldest complete turns.
- `/compact [focus]` compacts manually (optional focus); the TUI keeps the transcript and appends a divider plus the new summary.
- `/model` and `/provider` re-resolve the window for the new selection and reset the usage anchor; an explicit window from the previous model is not carried over blindly. `/model default` lets the API/provider choose a model; `/provider default` restores the CLI/config provider. `/context` shows the active provider, model and threshold.
- `/context` shows token usage, threshold, breakdown, usage anchor, and the last compaction. The status bar also shows `ctx N%` with up to two decimals (for example `ctx 0.86%`); tiny non-zero values render as `<0.01%`.
- Disable auto-compaction with `--no-auto-compact` or `defaults.chat.auto_compact: false`.
- Tool results, `read` output and `@path` inlining are capped at `Threshold() − current estimate − safety margin`. When the budget is exhausted the tool returns a notice instead of overflowing the request. The margin defaults to 10% of the window (clamped to 256–2048 tokens) to absorb local-estimate vs provider-tokenizer error.
- If compaction still cannot free enough, the CLI temporarily drops AGENTS.md and the skills catalog from the in-memory system prompt (keeping platform notes and `--system` text) and logs a notice. `/clear` or a new session restores the full context.
- **Small local windows** (for example Ollama's default `num_ctx=8192`): the CLI reads the actual window from Ollama's `/api/ps` (`context_length`) or `/api/show` (`num_ctx`); use `--context-size` when detection is not possible. MCP tools load on demand by default, so their schemas are not resident; if you explicitly set `tools_on_demand: false`, add `--tools-on-demand` back. Otherwise the system prompt plus MCP tools can exceed the window by themselves, leaving auto-compaction nothing to trim.

```yaml
defaults:
  chat:
    context_size: 0            # 0 = auto-detect the model window
    auto_compact: true
    auto_detect_context_window: true # unknown models: probe provider /models context_length (2s timeout, cached in-process 1h/5m)
    fallback_context_window: 128000   # last-resort window; keeps auto-compaction enabled
    reserve_tokens: 16384
    keep_recent_tokens: 20000
    # compact_model: "gpt-4o-mini"   # same provider only
    # compact_max_tokens: 8192
    # compact_tool_result_chars: 2000
    # model_overrides:
    #   "openrouter/anthropic/claude-sonnet-4":
    #     context_size: 1000000
    #     keep_recent_tokens: 30000
providers:
  openrouter:
    context_window: 128000
    models:
      anthropic/claude-sonnet-4:
        context_window: 200000
```

### Session settings

| Setting | Description | Default |
|---|---|---|
| `defaults.chat.save` | Save every chat as a JSONL session | `false` |
| `defaults.chat.session_dir` | Session directory | `~/.config/aigc-cli/sessions` |
| `defaults.chat.session_tool_output_max_bytes` | Max bytes stored per tool result | `32768` |
| `defaults.chat.bash.timeout` | Default `bash` tool / `!<shell_cmd>` timeout in seconds (max 86400); a per-call `timeout` argument still wins | `300` |

## JSON Mode

```bash
aigc-cli chat --json '{"messages": [{"role": "user", "content": "Hello"}]}'
```

`--json` also accepts **JSONC**: `//` and `/* */` comments, trailing commas, and a leading UTF-8 BOM are stripped before parsing. Stripping is string-literal aware, so a `//` in `"https://host/path"` is kept, and a comment-free strict JSON body is unchanged byte-for-byte.

With `--json` and no flags, the body is sent byte-for-byte unchanged. When you also pass flags, only the flags you explicitly set override the matching JSON key; every key you did not touch (including unmodeled vendor keys) is preserved exactly. Flag-to-key mapping follows the normal flag path (`--max-output` → `max_tokens`, `--no-stream` → `stream`, `--temperature` → `temperature`).

```bash
# JSON supplies the messages; the model and token cap come from flags
aigc-cli chat --json '{"messages": [{"role": "user", "content": "Hello"}]}' --model deepseek-v4-flash --max-output 2048
```

Here `messages` stays as written while `model` and `max_tokens` come from the flags. Behavioral flags (`--dry-run`, `--provider`, `--api-key`, `--api-base`, `--output`, `--verbose`, `--timeout`, `--context-size`, `--interactive`, `--search-provider`) never enter the body.

When using `--json` with an `openai_responses` provider, the JSON body must be in Responses shape (`input` / `instructions`), not chat-completions shape (`messages`).

## Injecting an Extra Body Snippet (`--inject-json`)

`--inject-json` sits at the same level as `--json` but is a second body-input channel: it **merges** a small JSON object on top of the body the CLI generated, so vendor parameters the CLI does not model (native web search, reasoning, routing) reach the API without a code change.

- **Merge semantics**: objects recurse; **arrays append** (the CLI's elements first, then yours); every other value overwrites.
- **Precedence**: typed fields/CLI flags < `--json` < `--inject-json` — the injected snippet always wins.
- Input: a file path or inline JSON (**stdin is not supported** — this avoids competing with other stdin consumers such as `--json` / `--prompt`). The value must be a JSON **object**, or the command errors out.
- **Known limitation**: arrays can only be appended, never cleared or replaced; only objects are accepted.

> 💡 The snippet is **provider-specific** — the CLI does not translate it. `{"enable_search":true}` only works on Bailian's OpenAI-compatible protocol; Anthropic-native uses `{"tools":[{"type":"web_search_20250305","name":"web_search"}]}`; OpenAI Responses needs `{"tools":[{"type":"web_search_preview"}]}`; OpenRouter uses `{"plugins":[{"id":"web"}]}` (or the model-name suffix `:online`); Xiaomi MiMo uses `{"tools":[{"type":"web_search","force_search":true}]}`. Run with `--dry-run` first to see the exact curl.

**Example: OpenRouter web search.** OpenRouter's `web` plugin works for **any model** (non-native models are backed by Exa). It is a chat-completions body field, so the provider must use `type: openai` (`/chat/completions` — **not** `type: anthropic`):

```yaml
providers:
  openrouter:
    type: openai
    api_key: sk-or-xxx
    base_url: https://openrouter.ai/api/v1
```

```bash
aigc-cli chat -P openrouter --model anthropic/claude-sonnet-5.5 \
  --message "New York weather tomorrow" --no-stream \
  --inject-json '{"plugins":[{"id":"web","max_results":5}]}'
```

`plugins` also accepts `engine` (`native`/`exa`/`firecrawl`/…), `include_domains` / `exclude_domains`, and `search_prompt`. To skip the parameters, use the `:online` model suffix instead (equivalent to `plugins:[{"id":"web"}]`): `--model anthropic/claude-sonnet-5.5:online`. Web search is billed per search.

**Example: Xiaomi MiMo web search.** MiMo exposes search as a **native tool**, declared under `tools` with `type: web_search`:

```yaml
providers:
  mimo:
    type: openai
    api_key: sk-xxx
    base_url: https://api.xiaomimimo.com/v1
```

```bash
aigc-cli chat -P mimo --model mimo-v2.6-flash \
  --message "What is the Beijing weather tomorrow?" --no-stream \
  --inject-json '{"tools":[{"type":"web_search","force_search":true}],"thinking":{"type":"disabled"}}'
```

- `force_search` (default `false`): `true` always searches, `false` lets the model decide.
- Also supported: `max_keyword` (max keywords per turn, 1–50, default 5), `limit` (max results per search, 1–50, default 5), and `user_location` (`{"type":"approximate","city":"Beijing",…}`).
- `thinking.type` accepts `enabled`/`disabled` (MiMo defaults to `enabled`).
- **Prerequisite**: enable the web-search plugin in the [MiMo console](https://platform.xiaomimimo.com/#/console/plugin) first, otherwise the API answers `webSearchEnabled is false` (the request body itself is correct).
- Citations are collected into a `Sources:` list: non-interactive mode writes it to stderr, and the **TUI shows it below the reply** (capped at 10; `-v` lists all; URLs are clickable in terminals that support OSC 8). With `-v`, the usage line also reports `Web search: N call(s), M page(s)`.

## Provider Type

`config.providers.<name>.type` selects the wire protocol for `chat`:

| Type | Protocol |
|---|---|
| `openai` | OpenAI-compatible (default), `POST /v1/chat/completions` |
| `openai_chat_completions` | Explicit alias of `openai` — classic chat completions |
| `openai_responses` | OpenAI Responses API, `POST {base_url}/responses` |
| `anthropic` | Anthropic Messages API |
| `ollama` | Ollama local |

Use `type: openai_responses` when a reasoning model rejects function tools on `/v1/chat/completions` with HTTP 400 "Function tools with reasoning_effort are not supported ... use /v1/responses". This makes the agent/tool loop work because the Responses API supports tools together with reasoning.

Example config:

```yaml
providers:
  openlux:
    type: openai_responses
    api_key: sk-xxx
    base_url: https://api.openlux.ai
defaults:
  chat:
    provider: openlux
    model: gpt-6-luna
```

Other commands (image, video, audio, music) are unaffected.

## Zero Data Retention (`--zdr`)

`--zdr` asks the provider to retain nothing. OpenRouter is the only current
provider with a request-level control, and it applies **only to its
chat-completions endpoints** (`chat`, plus OpenRouter `music`):

```bash
export OPENAI_API_KEY="sk-or-xxx"
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"

aigc-cli chat --zdr --message "Hello"
# request body includes: "provider": {"zdr": true, "data_collection": "deny"}
```

- Precedence: `--zdr` flag > `providers.{name}.zdr` > global `zdr` > off. Use the
  per-provider form when only some of your accounts support ZDR:
  ```yaml
  providers:
    openrouter:
      base_url: "https://openrouter.ai/api/v1"
      zdr: true
  ```
- OpenRouter then routes only to ZDR-compliant upstreams. If none is available
  the request **fails** (HTTP 404 "No endpoints found matching your data
  policy") instead of silently falling back to a non-ZDR provider.
- Other `provider` fields in a `--json` body are preserved; `zdr` and
  `data_collection` are forced on.
- OpenRouter's **Images and Videos** APIs do not accept `zdr` (video is
  ineligible for ZDR by design), so `--zdr` is a silent no-op for `image` and
  `video` — it never injects an unsupported field.
- Other providers have no request-level ZDR switch (retention is set on the
  account/console side), so `--zdr` is a no-op there too.

## Verbose Output

```bash
aigc-cli chat --message "Hello" --verbose
```

Shows token usage, timing, and cost information.
