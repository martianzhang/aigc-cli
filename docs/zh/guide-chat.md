# AI 对话

支持流式输出（默认），完全兼容 OpenAI 格式，支持 OpenRouter、OpenAI、以及任意第三方中转。
可使用 GPT、Claude、Gemini、DeepSeek 等模型。**不硬编码默认模型**，由 API 服务端决定。

支持两种模式：
- **交互式多轮**（默认）：不带 `--message` / `--prompt` 时自动进入交互式 REPL，多轮连续对话
- **非交互式单轮**：带 `--message` / `--prompt` 或通过管道传入内容，一次请求即结束

> `--prompt` / `-p` 是 `--message` 的别名，两者完全等价、可重复，也可混用（按命令行顺序拼接）。下文的 `--message` 均可替换为 `--prompt`。
>
> 若参数值是一个**已存在的文件路径**，则读取文件内容作为消息（与 `image` / `video` / `audio` 的 `--prompt` 行为一致）。`-` 仍按字面量发送；管道 stdin 仍作为额外消息追加。

## 省略 chat（根命令默认）

不带子命令时，`aigc-cli` 默认执行 chat，所以下面这些写法都等价：

```bash
# 交互式聊天
aigc-cli
aigc-cli --save                     # 交互式 + 保存 session
aigc-cli --session <id|file>        # 恢复 session

# 单轮聊天：位置参数会作为一条 user 消息
aigc-cli "Hello, who are you?"
aigc-cli -p "Hello, who are you?"
aigc-cli -p "en to zh" "hello"      # 先发指令，再发位置参数

# 管道 + 指令
echo "hello" | aigc-cli -p "en to zh"
```

消息顺序固定为：`--message` / `--prompt` → 位置参数 → 管道 stdin。

> `--interactive` 不能和位置参数同时使用；需要交互模式时请用 `aigc-cli --interactive` 或不传消息。
> 非 TTY 下不会进入 TUI：空 stdin 且没有 `-p/--message` 会直接报 `no input`，不会发起请求。

## 交互式多轮（默认）

不传 `--message` / `--prompt` 时自动进入交互模式：

```bash
# 直接进入交互式对话
aigc-cli chat

# 设置系统提示词后进入交互式
aigc-cli chat --system "你是一位诗人"

# 指定模型进入交互式
aigc-cli chat --model claude-sonnet-4-20250514

# 交互式 + 显示 token 消耗和耗时
aigc-cli chat -v
```

> 交互模式现在使用 **Bubble Tea TUI**（全屏终端界面），替代了旧版的原始终端模式。
> 提供更好的视觉体验、实时状态反馈和工具调用可视化。

### TUI 界面布局

进入交互模式后，终端会切换到全屏 TUI，包含以下区域：

```
💬 <会话名 / Session <id> / Chat with AI>  ·  ~/work/app   ← 顶部栏（会话名 + 当前目录）
                                                     （以下为可滚动的消息区）
    ___       ____      ______     _____
   /   |     /  _/    / _____/    / ___/            ← 欢迎 logo（常驻滚动区）
  / /| |     / /     / /  ___    / /
 / ___ |   _/ /     / /___/ /   / /___
/_/  |_|  /___/     \_____/     \____/
  ──────────────────────────────────────
  💬  Type a message to start chatting

┃ You:                                               ← 蓝色左边条覆盖整块消息
┃ 1+1等于几？
┃ Assistant:                                         ← 绿色左边条覆盖整块消息
┃ 2
🛠️  generate_image a cat under stars                  ← 工具调用（参数 + 结果）
  ✓ Successfully generated 1 image(s)

────────────────────────────────────────────────      ← 分隔线（对话区与输入框）
┃ Enter: send · Alt/Shift+Enter: newline             ← 输入框（随内容 1–5 行）
● Ready | Provider: apimart | Model: deepseek-v4     ← 状态栏
```

> 欢迎页的 AIGC logo 会一直保留在可滚动消息区的最上方，不会因为发出第一条消息而消失。

> 顶部栏显示**会话名 + 当前工作目录**（`$HOME` 显示为 `~`），模型只在底部状态栏显示一次，不重复。

> 助手回复按 Markdown 渲染。**表格按内容宽度排版**，不会被撑满整行（两栏表不会出现大段空白）；只有表格内容超过消息区宽度时才折行。

### 命令与快捷键

| 操作 | 说明 |
|---|---|
| `/exit` `/quit` `/q` | 退出 |
| `Ctrl+C` | 处理中：中断当前轮（请求与工具执行真正停止）；空闲：退出 |
| `Ctrl+D` | 退出（输入框有草稿时忽略，避免误触丢内容） |
| `Esc` | 中断当前轮；已生成的回复会保留并标记 `[interrupted]` |
| `F1` `/help` `/`?` | 显示帮助 |
| `/clear` `/reset` `/new` | 清除对话历史 |
| `/model [provider] [名称]` | 查看当前 provider 的可用模型；`/model <名称>` 切换模型；`/model <provider> <名称>` 同时切换 provider 和模型；`/model default` 交给 API/provider 选择。输入后按 Tab 可补全 provider/模型 |
| `/provider [名称]` | 查看或切换 provider（来自 `providers.<name>`）；新 provider 配了 `model` 就用它，否则保留当前模型；`/provider default` 恢复 CLI/配置默认 provider；输入后按 Tab 可补全 provider 名 |
| `/context` | 查看上下文占用、压缩阈值、分类明细和上次压缩收益 |
| `/compact [关注点]` | 手动压缩；可选参数指定摘要重点，屏幕历史保留 |
| `/tools` | 列出可用工具（每个工具一行摘要） |
| `/tools <名称>` | 查看某个工具的完整说明（含用法示例；工具描述可长达 20+ 行） |
| `/skills` | 列出当前加载的技能（名称、来源、用途） |
| `/<tool> <json>` | 直接调用工具 |
| `/preview <file>` | 预览图片/视频 |
| `/skill:<name> [args]` | 显式加载技能（等价于 Pi 的 `/skill:name`）；技能来自 `.agents/skills` |
| `@path` | 引用本地文件：文本内联、图片作为附件（`Tab` 补全路径；受 `defaults.chat.read_deny` 限制） |
| `PgUp` `PgDn` / 鼠标滚轮 | 上下滚动对话输出 |
| 鼠标左键拖拽 | 选中消息区的若干行，松手后**自动复制**（去掉 `┃` 左边条与行尾空白；显示时的自动换行会还原成一行，不会引入多余换行） |
| `Shift` / `⌥` + 拖拽 | 终端原生选择（想要终端自己的复制行为时用；iTerm2 是 `⌥ Option`） |
| `/copy` | 复制最后一条助手回复（原文，未经渲染） |
| `/name` | 显示当前 session；未命名时从首条用户消息自动生成名字（本地生成，不额外调 API） |
| `/name <text>` | 设置或重命名当前 session；名字显示在顶部栏 |
| `/save [名称]` | 把当前未保存对话保存为会话；可选命名。已保存会话只重命名或显示路径 |
| `/session` `/sessions` `/resume` | 列出最近 20 个保存的会话（当前会话带 `*`），显示名称、时间、消息数、模型和首条用户消息 |
| `/session <序号\|id\|路径>` | 切换到指定会话；序号对应 `/session` 列表，路径必须已存在 |
| `Ctrl+O` | 展开 / 收起最后一条可折叠卡片（工具输出或 Thinking；Thinking 默认折叠为一行预览） |
| 鼠标单击工具卡片 | 展开 / 收起被点中的那张工具卡片（长 `bash` 命令或长输出默认缩略，单击即可看全文；拖动仍是选中复制） |
| 确认提示 | `y` 本次允许 / `a` 本进程总是允许 / `n` 拒绝并停止本轮 / `s` 拒绝并给模型一句改进建议 / `Esc` 拒绝并中断 |
| `!<command>` | 执行 Shell 命令（输出区会带 `$ 命令` 前缀，便于看清执行了什么） |
| `Shift+Enter` `Alt+Enter` `Ctrl+J` | 输入框内换行（`Enter` 提交消息） |
| `↑` `↓` | 多行草稿里上下移动光标；已在首行 / 末行时改为翻阅命令历史 |
| `Option/Alt+←` `Option/Alt+B` | 光标按词左移；左边只剩空白（已在草稿开头）时跳到草稿开头 |

> **多行输入：** 按 `Shift+Enter`、`Alt+Enter` 或 `Ctrl+J` 换行，`Enter` 提交消息。
> 回复生成过程中输入框仍可正常编辑（草稿不会丢），此时 `Enter` 只换行、不会打断当前回复；等回复结束后再按 `Enter` 发送。
> 输入框初始 1 行，最多显示 5 行，超出后在框内滚动（右侧状态不受影响）。
>
> `Shift+Enter` 依赖终端「上报修饰键」的能力：启动 TUI 时会发送 `CSI > 4 ; 2 m`（xterm `modifyOtherKeys`），
> 支持该协议的终端（xterm、iTerm2、kitty、WezTerm、Ghostty 等）即可识别；
> macOS 自带 Terminal.app 不支持，请改用 `Alt+Enter` / `Ctrl+J`，或在终端设置里把 Option 键设为 Meta。

### 交互示例

```bash
# 直接进入交互式 TUI 对话
$ aigc-cli chat
```

在 TUI 中输入消息后，AI 回复将流式逐 token 实时显示。思考型模型（如 Ollama 的
`reasoning`、DeepSeek/OpenRouter 的 `reasoning_content`）的推理过程会实时显示在上方一个
灰色的 `Thinking:` 区块中，不会混入回复，也不会写入对话历史。工具调用时，状态栏会显示
spinner 和进度信息。

Thinking 默认折叠成一行预览（显示首行和行数），按 `Ctrl+O` 或**点击 Thinking 块**展开/收起；展开后空行会被归一化，避免占满屏幕。

非交互模式（`--message` / 管道 / `--no-tui`）下，推理过程输出到 **stderr** 并带
`[thinking]` 前缀；stdout 只保留最终回复，方便管道和脚本直接消费。

`-v` 模式下每轮结束后额外显示耗时、token 和费用（输出到 stderr，不影响对话内容）：

```
$ aigc-cli chat -v
>>> 你好
你好！有什么可以帮助你的？
---  Model: deepseek-v4-flash  |  Tokens: 15↑ + 8↓ = 23  |  Cost: $0.000001  |  Time: 1.234s
>>>
```

## 会话保存与恢复（--save / --session）

聊天默认**不保存**。`--save` 开始一次新会话并写入 JSONL；`--session <id|file>` 恢复指定会话并继续写入。

```bash
# 新会话：自动生成 session id
aigc-cli chat --save

# 按 id 恢复（在会话目录中查找）
aigc-cli chat --session 20261028T101500Z-ab12cd

# 按文件恢复；文件不存在时在该路径新建
aigc-cli chat --session ./logs/review.jsonl

# 自定义会话目录
aigc-cli chat --save --session-dir ./sessions

# 命名会话；恢复时也可以改名
aigc-cli chat --save --name "review auth"
aigc-cli chat --session 20261028T101500Z-ab12cd --name "review auth v2"

# 列出保存的会话（只读，不需要 API Key，也不会进入 TUI）
aigc-cli chat --list-sessions
aigc-cli --list-sessions --session-dir ./sessions
aigc-cli chat --list-sessions --session-limit 0     # 显示全部
```

- 默认目录 `~/.config/aigc-cli/sessions/`，文件权限 `0600`，目录 `0700`。
- `--list-sessions` 按最后写入时间倒序打印保存的会话（名称、id、时间、消息数、模型和首条用户消息）后退出；`aigc-cli --list-sessions` 等价。默认只显示最新 20 个，末尾会提示总数；`--session-limit 0` 显示全部，`--session-limit N` 自定义数量。它不需要 API Key，也不能和 `--save` / `--session` / `--name` / `--json` / `--dry-run` / `--interactive` 或消息一起使用。
- `--session` 传 id 时只在会话目录查找；id 不存在直接报错，避免打错字静默新建。传路径时文件不存在会在该路径新建（含父目录）。
- `--save` 与 `--session` 互斥；`--json` 不能与它们组合；`--dry-run` 可以配合 `--session` 做只读预览，不会写文件。
- 恢复的是**对话历史**。system prompt（含 AGENTS.md）随会话保存，恢复时使用当时保存的版本；新建会话可以用 `--system`，已有 system 的会话不能再传 `--system`。
- 模型 / provider 使用当前命令行或配置；恢复后也可以用 `--model` 切换模型继续同一会话。
- TUI 内可用 `/model <名称>` 切换当前 provider 下的模型，用 `/model <provider> <名称>` 一步切换 provider 和模型，用 `/provider <名称>` 只切换 `providers.<name>` 中配置的 provider。切换 provider 会立即重建客户端；两者都会重新解析上下文窗口并保留历史对话。
- 切换会向会话追加一条 `model` 记录。TUI 恢复时若没有 `--provider` / `--model`，且 `defaults.chat.provider` / `defaults.chat.model` 也未指定，会沿用会话最后一次切换的 provider/model；显式 CLI 或配置优先。
- 图片附件只保存元数据（文件名、MIME、字节数），不保存 base64。恢复后的历史保留 `[attached image: path]` 文本。
- 工具输出默认单条上限 32 KiB；超出部分截断并标记 `[truncated: showing N of M bytes]`。用 `defaults.chat.session_tool_output_max_bytes` 调整。
- bash 工具的执行输出另有 1 MiB 硬上限（stdout+stderr 合计），在命令执行阶段就以流式方式丢弃超出部分并标记 `[output truncated: ...]`；所有工具结果进入对话历史前也会走同一上限。这样超大输出不会占满内存或撑爆下一轮请求。需要完整内容时请把命令输出重定向到文件，再用 `read` / `grep` 分段查看。
- 会话文件是完整日志：`/compact` 或自动压缩不会删除旧消息，只追加 `compaction` 记录。恢复时模型看到「最新摘要 + 压缩点之后保留的近期消息」，因此文件再大也不会把完整历史塞进上下文。
- 压缩会保留最近 `keep_recent_tokens` 的原文消息；摘要之前的消息被替换，之后的尾部逐字保留。`compaction` 记录里的 `up_to_seq` 只推进到最后一条被摘要的消息，`first_kept_seq` 标记尾部起点。
- 未显式指定 `--context-size` 时，恢复会按以下顺序重新解析窗口：命令行/配置 > 会话创建时的显式值（仅当 provider + model 未变）> 模型/Provider 覆盖 > 内置模型表 > provider `/models`（未知模型）> `fallback_context_window`（默认 128000）。换模型后会按新模型重算，不再盲目沿用旧窗口。
- `compaction` 记录还会保存摘要原因（`threshold` / `manual` / `overflow` / `emergency`）、摘要模型、摘要调用 usage，以及 read/modified 文件清单。
- `--name <text>` 设置会话名；TUI 里可以用 `/name <text>` 改名，`/name` 不带参数时若会话未命名，会从首条用户消息本地生成一个名字（不额外调 API）。名字显示在顶部栏，未命名时显示 `Session <id>`，没有 session 时仍是 `Chat with AI`。
- TUI 状态栏显示 `rec: <文件名>`；新建会话退出时会**向 stderr** 打印文件路径和可直接执行的恢复命令（`aigc-cli chat --session <id>`，自定义目录会带上 `--session-dir`）。stdout 只保留模型回复，便于管道和脚本直接消费。

### TUI 内切换会话（/session）

交互模式下不必退出重开：

```text
/session                列出最近 20 个会话，当前会话前带 *
/session find <关键字>   在全部会话中搜索名称、id、首条消息、模型、目录或路径
/session 3              按列表序号切换（仅限最近 20 个）
/session 20261028T...   按 id 切换（在会话目录中查找）
/session ./logs/a.jsonl 按路径切换（必须已存在）
/save [名称]            把当前对话保存为会话（已保存时改名或显示路径）
```

- 列表按会话文件最后写入时间倒序，显示名称（未命名回退 id）、相对时间、消息数、模型和首条用户消息；超过 20 个时末尾会提示总数，并建议用 `/session find <关键字>` 搜索更老的会话。
- 序号只覆盖当前列出的最近 20 个；更老的会话请用 `/session find`、id 或路径切换。
- 搜索会扫描全部会话（每个文件最多读取前 8 MiB），结果按 id/路径展示，不参与默认列表的编号。
- 路径必须已存在，避免像 `--session` 那样在打错字时静默新建空会话。
- 当前对话不是用 `--save` 启动的，可以先用 `/save [名称]` 保存，或在切换提示里选 `s`：`s` 保存并切换 / `d` 丢弃并切换 / `c` 取消。保存会自动生成名字；即使随后切换失败，对话也已经落盘。
- 切换会恢复目标会话的历史、system prompt、provider/model 和上下文窗口。若命令行或配置显式指定了 `--provider` / `--model`，仍以显式值为准。
- 切换会清空上一个会话的「本进程总是允许」工具授权；正在生成或压缩时不能切换。
- 切换只恢复对话和模型配置，不会改变当前工作目录；工具和技能仍来自当前进程。
- 列表只扫描每个会话文件的前 8 MiB；更大的文件名称可能回退为 id，但不影响按 id/路径切换。
- 同一个会话文件不要被两个 TUI 同时写入；当前没有跨进程文件锁。

JSONL 首行是 `header`（schema、id、cwd、provider、model、context_size、context_size_source），后续记录类型为 `system` / `message` / `compaction` / `clear` / `session_info` / `model` / `end`。`context_size_source` 为 `explicit` 或 `auto`，用于恢复时判断是否应按当前模型重新解析窗口。`session_info` 保存会话名，`model` 保存交互式切换后的 provider/model 和窗口来源，最新一条生效。可以直接用 `jq`、`grep` 等工具分析，也可以复制文件作为导出。

## 文件引用（@）

在消息里用 `@path` 引用本地文件，不必手动把内容贴进对话。

```bash
# 交互式：输入 @ 后按 Tab 补全路径
aigc-cli chat
>>> 帮我 review @internal/cli/chat/chat.go

# 非交互式同样支持
aigc-cli chat --message "解释 @main.go"
```

| 文件类型 | 行为 |
|---|---|
| 文本文件 | 原样内联进消息：`<file name="路径">内容</file>` |
| 图片（png / jpeg / gif / webp） | 作为图片附件发送（base64），正文保留 `[attached image: 路径]` 标记；需使用支持视觉的模型 |
| 二进制文件 | 不内联，原样保留 `@路径` 并给出警告 |
| 超过 1 MiB 的文本 / 超过 20 MiB 的图片 | 拒绝内联或附加，给出警告 |
| 解析不到的 token | 原样保留（`@用户名`、`@scope/pkg` 不会被误当成路径） |

**Tab 补全：** 输入 `@` 后按 `Tab` 循环匹配项目文件。git 仓库内走 `git ls-files`（遵循 `.gitignore`），否则回退为跳过隐藏条目的文件遍历。

**安全边界：**

- `@` 读取与 `read` 工具共用同一套策略：`defaults.chat.read_deny` 中的正则一样会拦截，被拦截时**不会**读取文件，只给出警告。
- 二进制文件不会作为文本内联，避免把乱码灌进上下文。
- 仅对**用户消息**生效；工具调用参数里的 `@` 由另一套逻辑展开（见下文 `read` 原语）。
- **`--json` 不支持 `@` 附件**：`--json` 的请求体是原样发送的，图片附件无处安放。与 `--json` 混用时会直接报错并提示改用 `--message`；正文里手写的多模态 `content` 数组同样不支持，请改用 `--inject-json` 传入。

## Agentic Chat — 聊天中生成图片和视频

Chat 默认启用 Agent Loop，LLM 可以调用 `generate_image` 和 `generate_video` 工具来生成图片和视频。交互式和非交互式模式均支持。

```bash
# 交互式：直接让 LLM 生成图片
aigc-cli chat
>>> 画一只猫在星空下
# LLM 调用 generate_image → 图片保存到本地 → LLM 告知用户保存位置

# 非交互式单轮：一条消息搞定
aigc-cli chat --message "画一只猫，然后写首诗描述它"
# LLM 调 generate_image → 生成图片 → 继续 → 输出诗 → 结束

# 生成视频
aigc-cli chat --message "生成一段日落海滩的视频"
```

### 工作原理

```
用户输入 → LLM 回复（文本或 tool_call）
  ├─ tool_call(generate_image, {prompt:"..."})
  │   → 调厂商 API 生成图片
  │   → 结果回填给 LLM
  │   → LLM 继续对话
  └─ 文本回复 → 输出给用户
```

- 回复采用**流式输出**，文字逐 token 实时显示；思考型模型的推理过程单独显示，不混入正文
- 每次用户消息，LLM 最多连续调 100 次工具，可通过 `defaults.chat.max_iterations` 配置；达到上限时会提示 “Reached maximum iterations”，发新消息即可继续
- 工具执行时读取 `defaults.image` / `defaults.video` 作为 LLM 没指定参数时的兜底
- 每个工具执行后显示耗时和结果摘要（如 `[tool] done in 3.2s: Successfully generated 1 image(s)`）
- 工具调用以卡片展示参数与结果：`bash` 命令默认只显示首行并截断到 100 列（多行脚本会以 `…` 提示），**单击卡片或按 `Ctrl+O`** 可展开完整命令；`write` / `edit` 显示 `+/-` diff 预览；结果超过 20 行时自动折叠，同样用单击或 `Ctrl+O` 展开或收起
- 长耗时操作（图片/视频/MJ 生成）支持 `Ctrl+C` 中断，立即返回 prompt

### 可用工具（原语）

Chat 只内置少量**原语**（命名对齐 pi coding agent）；生成 / 检测 / 知识库等**领域能力改由 MCP 服务器提供**（见下文「连接外部 MCP 服务器」）。

| 原语 | 默认 | 说明 |
|---|---|---|
| `read` | ✅ | 读取本地文本文件（`offset`/`limit` 字节分页 + `max_lines` 行数上限；结果还会按上下文剩余预算截断） |
| `grep` | ✅ | 按正则搜索文件内容 |
| `find` | ✅ | 按文件名 / glob 递归查找 |
| `ls` | ✅ | 列出目录条目（非递归） |
| `write` | ⛔ | 写入 / 覆盖文件，自动建父目录 |
| `edit` | ⛔ | 精确文本替换（`old_string` 必须唯一匹配） |
| `bash` | ⛔ | 在当前目录执行 shell 命令（自动选择平台 shell，见下）；默认 300s 超时，可用 `timeout` 参数按次调整 |
| `search` | ⛔ | 内置联网搜索（DuckDuckGo，免费免 Key），返回标题 + URL 列表 |
| `fetch` | ⛔ | 内置抓取 URL：HTML 转 Markdown（正文提取，省 token），非 HTML 原样返回；免费、带 SSRF 防护 |
| `web_search` | ⛔ | 经**第三方 API** 搜索（厂商由 `defaults.search.provider` 选择，可能计费），返回标题 + URL 列表 |
| `web_fetch` | ⛔ | 经**第三方 API** 抓取（同一厂商，返回已格式化 Markdown，可能计费） |

> **读取大文件**：`read` 默认返回 10KB / 2000 行，最大 100KB / 5000 行，并会按当前上下文**剩余预算**再次截断。被截断时结果会提示用 `offset` 续读；预算不足时不会硬塞。`@path` 内联和工具参数里的 `@file` 也受同一预算限制，超限文件不会被静默读入。
>
> **编辑大文件**：`edit` 需要完整读取文件做精确替换，单文件上限 16 MiB；超过时直接报错。

**只读原语**（`read`/`grep`/`find`/`ls`）默认开启；**特权原语**（`write`/`edit`/`bash`/`search`/`fetch`/`web_search`/`web_fetch`）默认关闭，需在 `tools_enable` 中**显式列出**才启用——这是把写文件 / 执行命令 / 联网交给模型的安全闸门。

> **跨平台 shell**：`bash` 会按平台自动选择执行器。macOS / Linux 依次使用 `zsh` / `bash` / `sh`；Windows **优先寻找 Git Bash / MSYS2 / Cygwin / busybox**，找到时 `/dev/null`、`ls`、`grep`、`find` 等 Unix 写法可直接使用；找不到 POSIX shell 才退回 PowerShell 7 / Windows PowerShell 5.1 / `cmd.exe`。退回 PowerShell 或 cmd 时，会自动翻译常见惯用法（`/dev/null` → `$null` / `NUL`、`ls -la`、`find -name` / `-type`、`grep -rn`、`head` / `tail`、`export`、`which`、`rm -rf`、`mkdir -p`、`cp -r`、`touch`、`curl` 等；带管道、重定向或复杂选项的写法保持原样，由系统提示和失败提示引导模型改用内置工具），并把当前 shell 写进系统提示和工具描述，让模型输出匹配的语法。**文件读取 / 搜索 / 查找仍建议优先用 `read` / `grep` / `find` / `ls`**——它们是纯 Go 实现，不依赖系统命令，跨平台最稳。`bash` 子进程同样继承生效的代理设置（`--http-proxy` / 配置 `http_proxy` / 环境变量），并会在子进程环境中写入 `HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY`；`--no-proxy` 则会移除这些变量（详见安装文档的「代理配置」）。
>
> **WSL**：在 WSL 里运行的是 Linux 构建（`GOOS=linux`），按 Linux 处理，`/dev/null` 与 Unix 命令原生可用，不会进入 Windows 兼容分支。反之，Windows 原生 `aigc-cli.exe` 如果只找到 WSL 的 `C:\Windows\System32\bash.exe`，会主动跳过它（WSL 的 `/mnt/c` 命名空间和 Windows 进程的 cwd 对不上），回退到 Git Bash / busybox / PowerShell。
>
> **超时**：`bash` 默认 **300s**，超时会终止整个进程树（不只是 shell），并提示模型可用更大的 `timeout` 重试；极少数逃逸进程占住输出管道时，最多再等 5s 返回。模型可在调用时传 `timeout`（秒，最大 86400）；`!<shell_cmd>` 没有模型参数，使用同一个配置默认值（后台执行，Esc / Ctrl+C 可中断）。改默认值：
>
> ```yaml
> defaults:
>   chat:
>     bash:
>       timeout: 600   # 秒；不填 = 300
> ```

领域工具（`generate_image`、`generate_video`、`recognize_text`、`kb_find` 等）不再定义在 Chat 内，而由 MCP 服务器提供：想用 aigc-cli 自己的能力，配置 `mcp.servers` 指向 `aigc-cli mcp` 即可（见下）。

> `read` 默认可以读取**任意文件**。如需禁止读取敏感文件，用 `defaults.chat.read_deny` 配置**文件名/路径正则黑名单**（Go regexp，匹配路径或文件名即拒绝），例如 `read_deny: ["\\.pem$", "^id_rsa$", "\\.env$"]`；留空则全部放行。
>
> **二进制防护**：`read` 会嗅探内容，含 NUL 字节或大量非法 UTF-8 的文件（图片、可执行文件等）不会作为文本返回，而是提示 `[binary file — not displayed as text]`，避免把乱码灌进上下文。
>
> **`fetch` 的正文提取**：内置 `fetch` 抓到的 HTML 会先用 readability 提取正文、再转成 Markdown（丢弃导航/页脚等样板，显著省 token）；提取不到正文时回退为整页转 Markdown。非 HTML（JSON、纯文本等）原样返回。结果按**字符**（非字节）分页：`max_length` 默认 5000、最大 50000，超大结果用返回里给出的 `offset` 继续读。
>
> 内置 `fetch` 免费，并带 **SSRF 防护**：请求前拒绝回环 / 私网 / 链路本地 / 元数据地址（`169.254.169.254` 等），重定向逐跳校验。第三方 `web_fetch` 的请求发往厂商服务器，安全性由厂商策略负责。

### 联网：内置 vs 第三方

Chat 有两套联网原语，命名规则是——**不带 `web_` = 内置免费实现；带 `web_` = 走第三方 API（可能计费）**：

| 能力 | 内置（免费） | 第三方 API（按厂商计费） |
|---|---|---|
| 搜索 | `search`（DuckDuckGo 抓取） | `web_search`（厂商由 `defaults.search.provider` 选择） |
| 抓取 | `fetch`（本地 HTTP + readability） | `web_fetch`（同一厂商的抓取接口） |

> 命令行等价物：`aigc-cli search "query"` 是不入库的联网搜索，默认使用已配置厂商并带 DuckDuckGo 免费兜底；`aigc-cli fetch <url>` 抓取单个 URL 并输出 Markdown；`aigc-cli kb search` 则额外抓取正文并入知识库。
>
> 这些联网原语（以及 `aigc-cli search` / `kb fetch`）都遵循顶层 `timeout`（或 `--timeout`），未配置时单次请求 **30s** 超时。注意 `--timeout` 不会传给 MCP 子进程：MCP 提供的 `web_search`/`web_fetch`/`fetch` 要改配置文件里的 `timeout` 才会生效。

四个都是**特权原语**，需在 `tools_enable` 中显式开启：

```yaml
tools_enable:
  - "search"
  - "fetch"
  - "web_search"
  - "web_fetch"
```

内置的 `search`/`fetch` **无需任何配置、不产生费用**。第三方的 `web_search`/`web_fetch` 由顶层 `web_search.*` 中声明的厂商提供，用 `defaults.search.provider` 选择**共享默认厂商**。厂商一般同时提供 Search 与 Fetch，所以两者**共用同一个厂商选择**，没有单独的 fetch 配置：

```yaml
web_search:
  deepseek:
    type: deepseek             # 自研搜索引擎，同时提供 Search 与 Fetch
    api_key: "sk-xxx"          # 0.5 分/次成功请求（Search、Fetch 同价）
  doubao:
    type: doubao
    api_key: "your-doubao-api-key"
  firecrawl:
    type: firecrawl
    api_key: "fc-xxx"
  exa:
    type: exa                  # 神经搜索，同时提供 Search 与 Contents（Fetch）
    api_key: "exa-xxx"
  tencent:
    type: wsa                  # 腾讯云元宝搜索（仅 Search，不提供 Fetch）
    api_key: "sk-xxx"

defaults:
  search:
    provider: deepseek          # CLI search / kb search / chat / MCP 共用
```

- `provider` 取值：厂商名，例如 `deepseek` / `exa` / `brave`；不做自动选择。
- 也可用 `--search-provider` 命令行参数临时覆盖配置（优先级：`--search-provider` > `defaults.search.provider`）。
- `defaults.search.provider` 是**共享默认**：`aigc-cli search`、`kb search`、chat 与 MCP 的 `web_search`/`web_fetch`、MCP `kb_search` 都使用它。
- `web_search` **只使用第三方厂商**：内置 DuckDuckGo 不参与。未配置 `defaults.search.provider` 或未声明对应厂商时，`web_search`/`web_fetch` 会**报错并提示改用内置 `search`/`fetch`**（不会静默花钱，也不会静默降级）。
- `web_fetch` 需要**具备抓取能力的厂商**（如 `deepseek`/`exa`）；只有搜索能力的厂商（`duckduckgo`/`brave`）不提供 `web_fetch`。
- 单次调用默认返回 5 条、最多 10 条。
- 与 `kb search` 不同，chat 的联网原语**只搜索/抓取、不入库**；`kb search` 仍使用同一套 `web_search.*` 厂商配置（含免费 DuckDuckGo 兜底）。

### 项目上下文（AGENTS.md）

启动时 Chat 会自动加载 `AGENTS.md` 作为**项目上下文**，追加到 system prompt：

- 全局：`~/.config/aigc-cli/AGENTS.md`（对所有会话生效）；
- 项目：从当前目录**逐级向上**查找 `AGENTS.md`，直到仓库根（首个含 `.git` 的目录）；多个文件按「最外层 → 最内层」拼接，越靠内越具体。

没有则跳过。适合放项目约定、构建/测试命令、代码风格等。

### Agent Skills（技能）

Chat 支持 [Agent Skills](https://agentskills.io/specification) 规范，并沿用跨客户端约定的
`.agents/skills` 目录，**不新增 aigc-cli 专属技能目录**。启动时只把每个技能的 `name` +
`description` 放进 system prompt；任务匹配时，模型再用 `read` 工具加载完整 `SKILL.md`
（渐进式披露，未激活的技能不占正文 token）。

技能位置：

- 用户级：`~/.agents/skills/<name>/SKILL.md`（所有项目可用）；
- 项目级：从当前目录**逐级向上**查找 `.agents/skills/<name>/SKILL.md`，直到仓库根（首个含 `.git` 的目录）。

最小示例：

```markdown
---
name: pdf-tools
description: Extract text and tables from PDF files. Use when reading or converting PDFs.
---

# PDF tools

Read `references/formats.md` before converting a document.
Run `scripts/extract.sh` relative to this skill directory.
```

配置方式（`~/.config/aigc-cli/config.yaml`）：

```yaml
skills:
  enabled: true          # false = 关闭自动发现（--skill 仍可显式加载）
  paths:                 # 等价于可重复的 --skill，支持文件或目录
    - "~/team-skills"
    - "./my-skills"
```

命令行也可临时追加或关闭：

```bash
aigc-cli chat --skill ~/team-skills --skill ./review.md
aigc-cli chat --no-skills          # 关闭所有技能发现与加载
```

优先级：CLI `--no-skills`（完全关闭，忽略 `--skill` 与 `skills.paths`）> `skills.enabled` > 默认开启；`--skill` 与 `skills.paths` 都会在自动发现之后加载，同名时覆盖自动发现的技能。

规则与行为：

- `name` 必填，最多 64 字符，只允许小写字母、数字和连字符；`description` 必填，最多 1024 字符。不合规只输出告警，不阻止加载；
- 同名技能：项目级覆盖用户级；同一目录内先发现者优先（`-v` 会打印冲突告警）；
- `disable-model-invocation: true` 让技能不出现在自动选择目录中，但仍可用 `/skill:<name>` 显式调用；
- `/skills` 列出当前加载的技能（名称、来源、用途），`/skill:<name> [args]` 显式加载；
- 技能正文里的相对路径以技能所在目录为基准；需要执行 `scripts/` 时使用 `bash`（受 `tools_enable` / `tools_disable` 控制）；
- 只有 `read` 工具可用时才注入技能目录——否则模型无法打开 `SKILL.md`；
- 技能目录在创建会话时写入 system prompt，恢复旧会话会沿用当时的目录（与 AGENTS.md 的行为一致）；
- 单轮模式同样支持：`aigc-cli chat -m "/skill:pdf-tools extract report.pdf"`。

### 交互式快捷键

在交互式 REPL 中支持以下快捷操作：

| 操作 | 说明 |
|---|---|---|
| `/<tool_name> <json>` | 直接调用工具，如 `/generate_image {"prompt":"a cat"}` |
| `!<shell_cmd>` | 执行系统命令，如 `!ls -la`（默认 300s 超时，见 `defaults.chat.bash.timeout`；后台执行，Esc / Ctrl+C 可中断）；结果区会回显 `$ 命令` 再附输出 |
| `/preview <file>` | 用系统默认程序打开图片/视频 |
| `/tools` | 列出所有可用工具（每个工具一行摘要）；`/tools <名称>` 查看完整说明 |
| `/name [text]` | 显示/设置当前 session 名字；不带参数时未命名则从首条用户消息自动生成 |
| `/help` | 显示帮助 |

### 配置工具白名单/黑名单

顶层 `tools_enable` / `tools_disable` 控制**特权原语**的开启，以及 MCP 服务器对外暴露的工具面；`defaults.chat.tools` / `disable_tools` 在「原语 ∪ MCP」并集上再收窄：

```yaml
# 顶层：显式启用特权原语（只读原语 read/grep/find/ls 默认即可用）
tools_enable:
  - "read"
  - "grep"
  - "find"
  - "bash"        # 显式开启 shell
  - "write"       # 显式开启写文件
  - "web_search"  # 第三方搜索 API（按厂商计费）
  - "web_fetch"   # 第三方抓取 API（按厂商计费）
  # - "search"    # 内置联网搜索（DuckDuckGo，免费免 Key）
  # - "fetch"     # 内置抓取（本地 readability，免费）

# 顶层黑名单，永远优先
tools_disable:
  - "remove_watermark"

defaults:
  chat:
    tools: ["*"]                 # 并集上再收窄（glob；空或 ["*"] = 全部）
    # disable_tools: ["grep"]    # 禁用某个原语
```

规则要点：

- **只读原语**（`read`/`grep`/`find`/`ls`）默认可用，`tools_disable` 可关掉。
- **特权原语**（`write`/`edit`/`bash`/`search`/`fetch`/`web_search`/`web_fetch`）只有在 `tools_enable` 里**显式列出**才启用。
- 领域工具（MCP 来源）在有 `tools_enable` 时按白名单过滤，为空时全部允许。
- `tools_disable` 永远优先于 `tools_enable`。

### 连接外部 MCP 服务器（Chat 作为 MCP 客户端）

Chat 可以作为 **MCP 客户端**，连接任意 stdio MCP 服务器，把它们提供的工具并入 Agent 的工具集。**默认没有任何内置服务器**——想用 `aigc-cli` 自己的 AIGC 工具，就把 `aigc-cli mcp` 配成一个普通 server：

```yaml
mcp:
  servers:
    # 用 aigc-cli 自己的 AIGC 工具
    - name: aigc
      command: aigc-cli                    # 不在 $PATH 时用绝对路径
      args: ["mcp"]
      # tools_enable: ["generate_*"]        # 仅暴露匹配工具（glob，空=全部）
      # tools_disable: ["remove_watermark"] # 排除工具（优先于 enable）
      # enabled: true                       # 默认 true
      # env: ["KEY=VALUE"]                  # 追加/覆盖子进程环境变量
    # 第三方示例
    - name: playwright
      command: npx
      args: ["-y", "@playwright/mcp"]
      tools_enable: ["browser_*"]
```

| 字段 | 说明 |
|---|---|
| `name` | server 标识（日志/报错用）；留空回退到 `command` |
| `command` / `args` | 启动命令（目前仅支持 **stdio**） |
| `env` | 追加/覆盖子进程环境变量（`KEY=VALUE`），父进程环境自动继承 |
| `tools_enable` / `tools_disable` | **仅 Chat 端**过滤该 server 暴露给模型的工具（glob；disable 优先） |
| `enabled` | 是否连接（默认 `true`） |

- server 级的 `tools_enable`/`tools_disable` **只影响 Chat 看到哪些工具**，不影响该 MCP 服务器自身对外暴露的工具面（那由顶层 `tools_enable`/`tools_disable` 控制）。
- **内置原语优先于同名 MCP 工具**：若某个 server 也提供 `search`/`fetch`/… 同名工具，Chat 一律使用 **CLI 自己的实现**——同名 MCP 工具既不下发给模型，也不会被执行；`-v` 下会打印被屏蔽的工具名。这同时避免了请求里出现两个同名 function（多数厂商会直接报错）。需要让 MCP 版本生效时，请给该 MCP 工具改名。
  > 注：aigc-cli 自己的 MCP 服务器只暴露领域能力，**不暴露 `read`/`write`/`bash` 这类通用本地原语**；同名冲突只会来自同名的联网工具或第三方服务器。
- 合并后的工具集仍受顶层 `tools_enable`/`tools_disable` 和 `defaults.chat.tools`/`disable_tools` 约束。
- 某个 server 连接失败（命令不存在、初始化超时等）会被**跳过**并在 stderr 提示，不影响其它 server 与正常对话。握手的启动超时默认 **30s**，可用顶层 `timeout` 调整，最多 60s。
- 连接在启动时建立、退出时关闭；`/tools` 会列出所有可用工具（含 MCP 来源的）。列表只显示每个工具的**首行摘要**——MCP 工具的描述往往有十几到二十几行（含 `Examples:`），全量贴进列表会破坏对齐；用 `/tools <名称>` 看完整说明。
- 工具返回的图片/音频以**本地文件路径**呈现给模型（不内联图像）；生成的媒体已落盘，模型据此告知用户文件位置。

### 工具按需加载（默认开启）

MCP 工具默认按需加载：请求里只发送**原语**加两个元工具；模型先用 `search_tools`（按关键词返回工具名 + 一行简介）找到需要的工具，再调用 `load_tools` 加载——被加载工具的完整 schema 才会在**后续轮次**进入上下文。原语始终可用，不受影响。这样小窗口本地模型不会一上来就被大量 MCP 工具 schema 撑爆。

如果希望所有 MCP 工具 schema 常驻（模型可直接调用，但每次请求都占用上下文），显式关闭：

```yaml
defaults:
  chat:
    tools_on_demand: false
```

或只在本次运行关闭：

```bash
aigc-cli chat --tools-on-demand=false ...
```

`/tools` 仍会列出全部 MCP 工具（包括尚未加载的），并提示按需加载状态。

### 工具执行确认（TUI）

在交互式 TUI 中，命中确认规则的**特权工具**会先暂停，显示工具卡片并在输入区弹出确认提示：

| 按键 | 含义 |
|---|---|
| `y` | 本次允许 |
| `a` | 本进程内该工具**总是允许**（不写入配置，退出即失效） |
| `n` | 拒绝；**本轮立即结束**——同一批剩余的工具调用一并跳过，模型不再继续下一轮 |
| `s` | 拒绝并给一句改进建议（详见下文） |
| `Esc` | 拒绝并中断当前轮 |

确认框底部的 `[y] allow once   [a] always   [n] deny   [s] suggest   [Esc] stop` 也可以直接用**鼠标点击**，效果与按对应按键完全一致（`[s]` 会进入建议输入框，仍需键盘输入文字）。等待确认期间，支持 OSC 9;4 的终端（iTerm2、Windows Terminal 等）标题栏进度条会切换到 **paused（黄色）**，与运行中的绿色区分。

#### 用 `s` 边拒边纠正

`n` 的含义是"停"：工具不执行，模型同一条回复里排在后面的工具调用也一并跳过（历史中记为 skipped），不会再让模型继续下一轮，控制权直接交还给你。如果你不是想停，而是想让模型换个做法，用 `s`：工具照样不执行，但模型在同一次响应里就会收到：

```
The user rejected this tool call and asked for a different approach: 别用 bash，用 read 读那个文件
```

于是它能在同一 turn 内改用别的工具或换一种思路。

- `Enter` 发送（空输入按 `n` 处理：既然没话说，等同拒绝）；`Alt+Enter` / `Shift+Enter` 可多行输入。
- `Esc` 退回 `y/a/n/s` 提示，不产生任何决定。
- `s` 借用输入框，进入前的草稿会保存下来，退出后原样还给你，不会丢消息。
- `s` 不会把该工具加入"总是允许"；下次仍会询问。

默认确认 `bash` / `write` / `edit`。用 `defaults.chat.confirm_tools` 自定义（Go regexp，匹配 `"<tool> <target>"`）：

```yaml
defaults:
  chat:
    confirm_tools:
      - '^bash\b'                   # 所有 shell
      - '^(write|edit) .*\.env$'    # 只拦截 .env 的写入/编辑
      - '^generate_image\b'         # 生成图片（按次计费）
      - '^bash .*rm\s+-rf'          # 只拦截危险的 rm -rf
```

- `target` 的取值：`bash` = 完整命令行；写文件类工具 = 文件路径；`url` 类工具 = URL；搜索类工具 = query；其他工具 = 压缩后的参数 JSON。
- 多行 shell 命令中的 `.` 默认不跨行；需要跨行匹配时在 pattern 前加 `(?s)`，例如 `(?s)^bash .*rm\s+-rf`。
- **缺省**（未配置）为 `^bash\b`、`^write\b`、`^edit\b`；显式写成 `confirm_tools: []` 表示**关闭确认**。
- 正则写错会在进入 TUI / 发起请求前直接报错，不会静默关闭确认。
- 不加 `--yes` 时：TUI 逐次确认；非交互模式（`--message` / 管道 / 位置参数）采用 **fail-closed**，命中规则的工具不会执行，模型会收到一条 blocked 结果。
- 加 `--yes` 时：TUI 和非交互模式都会自动放行命中规则的工具，不再弹确认。
- 用户自己输入的 `!shell` 和 `/<tool>` 直调不弹确认（视为显式意图）。

```bash
# 非交互模式：bash 默认被拦截
aigc-cli "今天几号？"

# 明确允许工具调用（非交互模式）
aigc-cli --yes "今天几号？"

# TUI 中同样跳过所有确认
aigc-cli --yes
aigc-cli --interactive --yes
```

### 参数

| 参数 | 说明 |
|---|---|
| `defaults.chat.max_iterations` | 每次用户消息，LLM 最多连续调工具次数（默认 100） |
| `defaults.chat.bash.timeout` | `bash` 工具和 `!<shell_cmd>` 的默认超时（秒，默认 300，最大 86400）；模型仍可在调用 `bash` 时用 `timeout` 参数覆盖 |
| `defaults.chat.tools` | 允许的工具白名单（glob 模式），空或 `["*"]` = 全部允许 |
| `defaults.chat.disable_tools` | 禁用的工具黑名单（glob 模式），覆盖 `tools` |
| `defaults.chat.allow_tool_override` | `true`=LLM参数优先，`false`=配置强制覆盖LLM（默认`false`，省钱） |
| `defaults.chat.tools_on_demand` | MCP 工具按需加载（`search_tools`/`load_tools`），降低上下文占用（默认 `true`；`false`=全量 schema 常驻） |
| `defaults.chat.read_deny` | `read` 原语的拒绝正则列表（匹配文件路径或文件名）；空 = 全部放行 |
| `defaults.chat.confirm_tools` | TUI 中执行前需确认的工具正则列表（匹配 `"<tool> <target>"`）；缺省 = `^bash\b` / `^write\b` / `^edit\b`，显式 `[]` = 全部关闭 |
| `defaults.chat.save` | `true` = 每次 chat 自动保存为 JSONL 会话（默认 `false`） |
| `defaults.chat.session_dir` | 会话目录；空 = `~/.config/aigc-cli/sessions` |
| `defaults.chat.session_tool_output_max_bytes` | 单条工具输出落盘上限（字节，默认 `32768`） |
| `defaults.search.provider` | 共享搜索厂商名（`aigc-cli search` / `kb search` / chat / MCP）；`duckduckgo`/`firecrawl`/`brave`/`doubao`/`deepseek`/`exa`/`wsa`/`pixabay`/`pexels`；空 = CLI/kb 用 `duckduckgo`，chat/MCP `web_*` 报错 |

---

## 非交互式单轮

传 `--message` / `--prompt` 或通过管道传入内容时为单次请求模式：

```bash
# 基本对话（流式输出）
aigc-cli chat --message "你好，请介绍一下自己"
aigc-cli chat --prompt "你好，请介绍一下自己"      # 等价写法（也可用 -p）
aigc-cli chat -p "你好，请介绍一下自己"

# 系统提示词
aigc-cli chat --system "你是一位诗人" --message "写一首关于AI的诗"

# 多轮对话（多个 --message / --prompt，可混用）
aigc-cli chat \
  --message "什么是机器学习？" \
  --prompt "能举个例子吗？"

# 非流式输出
echo "Explain Go in 3 words" | aigc-cli chat --no-stream

# 指定模型
aigc-cli chat --model gpt-4o --message "Hello"

# 单轮模式查看 token 消耗和耗时
aigc-cli chat --message "hi" -v
```

管道内容会作为**一条 user 消息**发送（自动去除首尾空白），支持 `echo ... | aigc-cli chat` 和 `aigc-cli chat < prompt.txt`。与 `--message` / `--prompt` 同时使用时**按顺序拼接**：多个 `--message` / `--prompt` 在前，管道内容作为最后一条 user 消息。`--json`（含 `--json -`）自己占用 stdin，不会再读消息；交互式终端下 stdin 归 TUI 所有。

单轮模式下 `-v` 输出示例：

```
$ aigc-cli chat --message "hi" -v
Hello! How can I help you today?
---  Model: deepseek-v4-flash  |  Tokens: 15↑ + 8↓ = 23  |  Cost: $0.000001  |  Time: 1.234s
```

### 使用 OpenRouter

```bash
export OPENAI_API_KEY="sk-or-xxx"
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"

aigc-cli chat --model "openai/gpt-4o" --message "Hello"
```

### 使用任意 OpenAI 兼容中转

```bash
export OPENAI_API_KEY="sk-xxx"
export OPENAI_BASE_URL="https://your-relay.com/v1"

aigc-cli chat --message "Hello"
```

## 参数

| 参数 | 说明 |
|---|---|
| `--message` | 用户消息（可重复，实现多轮对话）。**不传此参数时自动进入交互式多轮模式** |
| `--prompt`, `-p` | `--message` 的等价别名（可重复；与 `--message` 混用时按命令行顺序拼接） |
| `--system`, `-s` | 系统提示词，设定 AI 角色 |
| `--model`, `-m` | 模型名（全局 flag，不传则由各命令使用自己的默认） |
| `--temperature`, `-t` | 采样温度 0-2，默认 1.0 |
| `--max-output` | 最大生成 token 数 |
| `--context-size` | 输入上下文窗口大小（token）。0=自动探测（显式配置 > 会话记录 > 模型/Provider 覆盖 > 内置模型表）。接近窗口时自动压缩，并保留最近一段原文 |
| `--reserve-tokens` | 为输出和工具 schema 预留的 token 数（0=默认 16384）；实际阈值 = 窗口 − max(预留, max-output + 1024) |
| `--keep-recent-tokens` | 压缩后保留的近期原文 token 预算（0=默认 20000，且不超过窗口的一半） |
| `--no-auto-compact` | 关闭自动压缩；手动 `/compact` 仍然可用 |
| `--no-stream` | 关闭流式输出，等待完整响应 |
| `--interactive` | 强制进入交互式多轮模式 |
| `--no-tui` | 不进入 TUI；必须提供 `-p/--message` 或管道输入，适合 agent/CI |
| `--json` | JSON 输入（文件、字符串或 `-` 表示 stdin）；原样转发，显式 CLI 参数覆盖对应键，未建模字段（如 `reasoning_effort`、厂商私有键）原样保留 |
| `--inject-json` | 在 CLI 生成的最终 body 上**追加合并**一段 JSON（对象递归合并、数组拼接、标量覆盖）；用于联网搜索等厂商私有参数，优先级高于 `--json` |
| `--dry-run` | 打印真实端点与请求体的等价 curl，不调用 API |
| `--yes`, `-y` | TUI 和非交互模式都自动放行命中 `confirm_tools` 的工具 |
| `--save` | 新建 JSONL 会话；默认目录 `~/.config/aigc-cli/sessions` |
| `--session-dir` | 会话目录（默认 `~/.config/aigc-cli/sessions`） |
| `--session` | 按 id 或 JSONL 路径恢复会话（隐含保存） |
| `--name` | 设置会话名；恢复时是改名（需配合 `--save` 或 `--session`） |
| `--skill <path>` | 追加技能文件或目录（可重复；支持 `.md` 或目录，同名覆盖自动发现） |
| `--no-skills` | 完全关闭技能发现与加载（包括 `--skill` 与 `skills.paths`） |
| `--tools-on-demand` | MCP 工具按需加载（`search_tools`/`load_tools`）；默认 `true`，用 `--tools-on-demand=false` 关闭并让全量 schema 常驻 | `true` |
| `--search-provider` | `web_search`/`web_fetch` 原语使用的第三方厂商名（`duckduckgo`/`firecrawl`/`brave`/`doubao`/`deepseek`/`exa`/`wsa`/`pixabay`/`pexels`），覆盖 `defaults.search.provider` |
| `--verbose`, `-v` | 显示 token 消耗、费用和耗时统计（全局 flag） |

### `--json` 与参数合并

只传 `--json`（不带任何其他参数）时，原文逐字节原样发送。同时给出 CLI 参数时，只有**显式指定**的参数覆盖 body 中对应的键，其余键原样保留：

```bash
# messages 结构照常来自 JSON，只把 max_tokens / stream 换成参数值
aigc-cli chat --json request.json --max-output 1024 --no-stream
```

> 💡 参数到 JSON 键的映射沿用常规的 flag→字段映射（如 `--max-output` → `max_tokens`、`--no-stream` → `stream`）。body 必须是 JSON **对象**；`--json` 支持内联字符串、文件路径或 `-`（stdin），路径文件不存在时明确报 `file not found: <路径>`。

`--json` 也接受 **JSONC**：解析前会剥离 `//` 行注释、`/* */` 块注释和 `}` / `]` 前的尾随逗号，并忽略开头的 UTF-8 BOM；字符串里的 `//` 或 `/*` 原样保留，不含注释的严格 JSON 逐字节不变。真正发往 API 的 body 是去掉注释后的 JSON。

```jsonc
{
  // 结构化参数可以写注释
  "model": "gpt-4o",
  "messages": [{ "role": "user", "content": "你好" }],
  "stream": false, // 尾随逗号也可以
}
```

> 💡 行为类参数永远不写进 body：`--dry-run`、`--provider`、`--api-key`、`--api-base`、`--http-proxy`、`--output`、`--verbose`、`--timeout`、`--config`、`--print-config`，以及 chat 专有的 `--context-size`、`--interactive`、`--search-provider`。

### `--inject-json`：在最终 body 上叠加一段 JSON

`--inject-json` 与 `--json` 平级，是第二套 body 输入通道：把你给的一小段 JSON **合并进** CLI 生成的最终 body，用来传入 CLI 未建模的厂商参数（联网搜索、推理强度、路由偏好等）。

- **合并语义**：对象递归合并；**数组拼接**（CLI 的在前，你的在后）；标量/其它值覆盖。
- **优先级**：typed 字段/CLI 参数 < `--json` < `--inject-json`——`--inject-json` 永远最后生效。
- 输入：文件路径或内联 JSON（**不支持 stdin**——避免和 `--json` / `--prompt` 抢 stdin）；值必须是 JSON **对象**，否则直接报错。
- **已知限制**：数组只能追加、无法清空或替换；值必须是对象，不接受数组或标量。

> 💡 `--inject-json` 的内容是 **provider 相关**的，CLI 不做转换：`{"enable_search":true}` 只对百炼 OpenAI 兼容协议有效；Anthropic 原生用 `{"tools":[{"type":"web_search_20250305","name":"web_search"}]}`；OpenAI Responses 用 `{"tools":[{"type":"web_search_preview"}]}`；OpenRouter 用 `{"plugins":[{"id":"web"}]}`（或模型名后缀 `:online`）；小米 MiMo 用 `{"tools":[{"type":"web_search","force_search":true}]}`。担心写错时先用 `--dry-run` 看待发 curl。

**例：OpenRouter 联网搜索。** OpenRouter 的 `web` 插件对**任意模型**生效（非原生搜索模型走 Exa），它是 chat-completions 的 body 字段，所以 provider 要用 `openai` 类型（走 `/chat/completions`，**不能**用 `type: anthropic`）：

```yaml
providers:
  openrouter:
    type: openai
    api_key: sk-or-xxx
    base_url: https://openrouter.ai/api/v1
```

```bash
aigc-cli chat -P openrouter --model anthropic/claude-sonnet-5.5 \
  --message "明天纽约天气" --no-stream \
  --inject-json '{"plugins":[{"id":"web","max_results":5}]}'
```

`plugins` 还能写 `engine`（`native`/`exa`/`firecrawl`/…）、`include_domains` / `exclude_domains`、`search_prompt`。不想调参时也可用模型名后缀 `:online`（等价于 `plugins:[{"id":"web"}]`）：`--model anthropic/claude-sonnet-5.5:online`。联网按次计费。

**例：小米 MiMo 联网搜索。** MiMo 的联网能力是**原生工具**，用 `tools` 声明，`type` 固定为 `web_search`：

```yaml
providers:
  mimo:
    type: openai
    api_key: sk-xxx
    base_url: https://api.xiaomimimo.com/v1
```

```bash
aigc-cli chat -P mimo --model mimo-v2.6-flash \
  --message "明天北京天气怎么样？请给出气温范围和是否下雨。" --no-stream \
  --inject-json '{"tools":[{"type":"web_search","force_search":true}],"thinking":{"type":"disabled"}}'
```

- `force_search`（默认 `false`）：`true` 强制搜索，`false` 由模型自行判断是否需要联网。
- 还可写 `max_keyword`（单轮最大关键词数，1–50，默认 5）、`limit`（单次返回的最大结果条数，1–50，默认 5）、`user_location`（`{"type":"approximate","city":"北京",…}`）。
- `thinking.type` 可设为 `enabled`/`disabled` 控制思维链（MiMo 默认 `enabled`）。
- **前置条件**：需先在 [MiMo 控制台](https://platform.xiaomimimo.com/#/console/plugin) 开通「联网服务插件」，否则接口返回 `webSearchEnabled is false`（请求体本身是正确的）。
- 响应中的引用会汇总为 `Sources:` 列表：非交互模式写到 stderr，**TUI 中显示在回复下方**（默认最多 10 条，`-v` 列出全部；URL 在支持的终端里可点击）；`-v` 的用量行还会显示联网调用量 `Web search: N call(s), M page(s)`。

### Provider 协议类型

`config.providers.<name>.type` 决定该 Provider 的 `chat` 命令走哪种协议：

| 类型值 | 说明 |
|---|---|
| `openai` | 默认。OpenAI 兼容协议，`POST /v1/chat/completions` |
| `openai_chat_completions` | `openai` 的显式别名，同样是经典 chat completions |
| `openai_responses` | OpenAI Responses API，`POST {base_url}/responses` |
| `anthropic` | Anthropic Messages API |
| `ollama` | Ollama 本地模型 |

`type: openai_responses` 用于部分推理模型（如通过 OpenLux 等中转的 GPT-6 系列）在 `/v1/chat/completions` 上拒绝函数工具的情况。这些模型返回 HTTP 400：“Function tools with reasoning_effort are not supported ... use /v1/responses or set reasoning_effort to 'none'”。将 Provider 类型设为 `openai_responses` 后，`chat` 会改用 Responses API 发送请求，从而支持工具调用与推理并存。

配置示例：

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

其他命令（image / video / audio / music）不受 `chat` 协议类型影响。

使用 `--json` 时，请求体原样转发。若 Provider 类型为 `openai_responses`，JSON 内容需符合 Responses API 格式（使用 `input` / `instructions` 等字段），而非 chat completions 的 `messages` 格式。

### 零数据保留（ZDR）

`--zdr` 请求服务商不保留任何数据。当前只有 OpenRouter 提供请求级开关，且**仅作用于其 chat-completions 端点**（`chat`，以及走 chat/completions 的 OpenRouter `music`）：

```bash
export OPENAI_API_KEY="sk-or-xxx"
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"

aigc-cli chat --zdr --message "你好"
# 请求体包含："provider": {"zdr": true, "data_collection": "deny"}
```

- 优先级：`--zdr` 参数 > `providers.{name}.zdr` > 全局 `zdr` > 关闭。只有部分账号支持 ZDR 时用 Provider 级别配置：
  ```yaml
  providers:
    openrouter:
      base_url: "https://openrouter.ai/api/v1"
      zdr: true
  ```
- 开启后 OpenRouter 只会路由到符合 ZDR 的上游；若无可用上游，请求会**直接失败**（HTTP 404 “No endpoints found matching your data policy”），而不会静默回退到非 ZDR 服务商。
- `--json` body 中已有的其他 `provider` 字段会保留，仅强制写入 `zdr` 与 `data_collection`。
- OpenRouter 的**图片 / 视频** API 不接受 `zdr`（视频按设计不支持 ZDR），因此 `--zdr` 在 `image` / `video` 上是静默空操作，绝不会注入不受支持的字段。
- 其他 Provider 没有请求级 ZDR 开关（留存策略需在服务商控制台/账户侧配置），`--zdr` 同样为空操作。

### 上下文管理

自动压缩的触发条件是：

```
当前上下文 token > 窗口 − max(reserve_tokens, max_output + 1024)
```

- 窗口优先取 `--context-size` / `defaults.chat.context_size`；未显式设置时按「会话显式值（仅同模型）→ 模型/Provider 覆盖 → 内置模型表 → provider `/models` 的 `context_length`（Ollama 则读 `/api/ps` 的 `context_length` 或 `/api/show` 的 `num_ctx`）」解析。内置表只覆盖 2026 主流大厂家族（窗口 ≥128K）；未命中内置表的模型会继续尝试 `/models`，仍未知时使用 `fallback_context_window`（默认 128000），保持自动压缩开启。老型号若仍命中家族前缀，会按家族默认值处理，可用 `--context-size` 或 `defaults.chat.context_size` 覆盖。`/models` 探测只在内置表不认识该模型时发生，2 秒超时，进程内缓存（正结果 1 小时、失败 5 分钟）；可用 `auto_detect_context_window: false` 关闭（默认开启）。
- 压缩只总结切点之前的消息，**保留最近 `keep_recent_tokens` 的原文**，不会把全部历史丢光。
- 摘要使用固定结构（Goal / Progress / Key Decisions / Next Steps 等）；再次压缩时基于上一版摘要增量更新，并自动追加 read / modified 文件清单。
- 摘要请求会把对话序列化成文本，工具结果截断到 `compact_tool_result_chars`（默认 2000 字符），图片只留占位，不会把 base64 再发一遍。
- 摘要失败会重试瞬时错误；连续失败进入冷却，避免每轮重复烧钱。主请求因上下文溢出失败时，会自动强制压缩并重试一次；压缩也失败时执行本地紧急裁剪（丢弃最旧的完整 turn）。
- `/compact [关注点]` 手动触发压缩，可选参数作为摘要重点；手动压缩会保留屏幕上的历史，只追加分隔线和摘要。
- `/model` 无参数时会列出当前 provider 的 `/models` 目录（带 context window），`/model <provider> <model>` 可以一步切换 provider 和模型；`/provider` 无参数时列出 `providers.<name>` 配置。切换后会按新模型重新解析窗口并重置 usage 锚点；上一个模型的显式窗口不会盲目沿用。`/context` 可随时确认当前 provider、model 和阈值。
- `/context` 查看当前 token 占用、阈值、分类明细、usage 锚点和上次压缩收益；状态栏同时显示 `ctx N%`，百分比最多保留两位小数（如 `ctx 0.86%`），极小的非零值显示为 `<0.01%`。
- 关闭自动压缩用 `--no-auto-compact` 或 `defaults.chat.auto_compact: false`。
- 工具结果、`read` 返回内容、`@path` 内联都按 `Threshold() − 当前估算 − 安全余量` 截断；预算不足时返回提示，而不是把请求撑爆。安全余量默认是窗口的 10%（256～2048 token），抵消本地 token 估算与厂商 tokenizer 的误差。
- 预算仍然不足时，CLI 会先尝试压缩；如果摘要不能减少上下文，会在内存中临时丢弃 system prompt 里的 AGENTS.md / skills 目录（保留平台提示和 `--system` 文本），并在日志里提示。`/clear` 或新会话会恢复完整上下文。
- **小窗口本地模型**（例如 Ollama 默认 `num_ctx=8192`）：CLI 会自动从 Ollama 的 `/api/ps`（`context_length`）或 `/api/show`（`num_ctx`）读取实际窗口；检测不到时再用 `--context-size` 指定。MCP 工具默认按需加载，避免大量 schema 常驻；如果显式设了 `tools_on_demand: false`，可以加回 `--tools-on-demand`。否则「系统提示词 + MCP 工具」本身就可能超过窗口，自动压缩也没有可压缩的历史。

```yaml
defaults:
  chat:
    context_size: 0            # 0=自动探测模型窗口
    auto_compact: true
    auto_detect_context_window: true # 未知模型用 provider /models 的 context_length（2s 超时，进程内缓存 1h/5m）
    fallback_context_window: 128000   # 窗口仍未知时的兜底值，保持自动压缩开启
    reserve_tokens: 16384
    keep_recent_tokens: 20000
    # compact_model: "gpt-4o-mini"   # 可选：独立摘要模型（同一 provider）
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

> **关于模型**：代码不硬编码默认模型名，仅当用户通过 `--model` 或配置文件指定时才传入模型参数；否则由 API 服务端自行决定使用哪个模型。这样即使模型迭代频繁，也无需更新 CLI。内置窗口表只是兜底，可用 `defaults.chat.context_size` 或 Provider/模型配置覆盖。 |
