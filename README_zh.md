![aigc-cli](logo.svg)

[![CI](https://github.com/martianzhang/aigc-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/martianzhang/aigc-cli/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/martianzhang/aigc-cli)](https://go.dev/)
[![License](https://img.shields.io/github/license/martianzhang/aigc-cli)](LICENSE)
[![Release](https://img.shields.io/github/v/release/martianzhang/aigc-cli)](https://github.com/martianzhang/aigc-cli/releases)

**终端原生 AIGC 工具包：多厂商图片/视频/音频生成、Midjourney、AI 对话、AIGC 取证、知识库、MCP 集成。**

> [English Docs](README.md)

在终端中生成、检测和管理 AI 内容。支持 OpenAI、OpenRouter、Anthropic、Ollama 及任意兼容中转——同时内置离线本地模型：AIGC 检测、OCR、背景去除、知识库、PII 脱敏。

---

## 为什么选 aigc-cli？

| | | |
|---|---|---|
| 🤖 | **MCP Server** | 内置 MCP Server，对接 Claude Desktop、Cursor、Windsurf：40 个工具、4 个工作流 Prompt、4 个只读 Resource，全部工具带 MCP annotations。AI 代理可直接在对话中生成图片/视频/音乐、运行 Midjourney、OCR、搜索知识库、检测 AIGC、查询定价。工具的 `provider` 参数仅接受 `config.yaml` 白名单中的名称，永远无法远程传入 `base_url`/`api_key`。 |
| 🔬 | **AIGC 取证** | 离线多信号融合：C2PA、TC260（国标 GB 45438-2025）、SynthID、ONNX 分类器、FFT 频谱、SRM 噪声、JPEG 量化。全部本地，无需 API Key。 |
| 🔒 | **脱敏** | 文本/Word/PDF/图片离线脱敏：身份证、手机、银行卡、邮箱、统一社会信用代码、案号；映射可逆、残留可查，可选 Ollama 或本地 ONNX 模型补机构名/别名/地址。 |
| 🔌 | **多协议支持** | 不止 OpenAI——同时支持 Anthropic Messages API、Ollama、本地 ONNX 模型和任意 OpenAI 兼容端点。 |
| 🧠 | **Provider 自动适配** | 每个厂商自动走正确的 API 路由（OpenRouter 专用图片/视频 API、APIMart 异步任务等） |
| 🎨 | **Midjourney 完整管线** | 17 子命令：imagine → blend → describe → upscale → zoom → inpaint → video → remix，无需 Discord。 |
| 💬 | **Agentic Chat** | 交互式 REPL，内嵌 `generate_image`、`generate_video`、`midjourney_*`、`ideas`、`kb_*`、`detect_image`、`recognize_text` 等工具。 |
| 🔍 | **提示词灵感** | 离线 BM25 搜索引擎（CJK 感知 + n-gram + RRF）+ 4 个免 Key 在线提示词库，RRF 融合，万级提示词数据集。 |
| 🔊 | **本地 TTS / ASR** | sherpa-onnx 离线语音合成（kokoro 53 种音色，中英日韩法）和语音识别（SenseVoice 中文最佳），无需联网。 |
| 🔄 | **视频任务持久化** | OpenRouter 提交→轮询→下载全流程，`--job-id` 超时后一键恢复。 |
| 🧪 | **Dry-Run & Curl** | `--dry-run` 输出等价 curl 命令，零成本学习和调试。 |
| ⚡ | **Go 单二进制** | `go install` 一键安装，无 runtime 依赖，跨平台。 |
| 📚 | **本地知识库** | FTS5 + 可插拔语义搜索（ONNX / Ollama / OpenAI 兼容 embedding），age 加密保险箱，web search 自动入库，MCP/Chat 工具集成。 |
| 👁️ | **OCR & 视觉** | 离线 DBNet+CRNN 文字识别。图片描述支持本地 EXIF 或在线视觉 LLM。 |
| 🖼️ | **背景去除** | RMBG 2.0 语义分割，纯离线 ONNX，无需 API Key。 |
| 📏 | **深度图** | `depth`：本地 Depth Anything V2 ONNX 转灰度深度图（图片/视频），用于深度引导图生视频。 |
| 🔎 | **图像放大** | `upscale`：本地 Real-ESRGAN / Real-CUGAN / Swin2SR ONNX 超分放大（2x/4x），离线、分块推理。 |


---

## 快速开始

### 安装

从 [Releases 页面](https://github.com/martianzhang/aigc-cli/releases) 下载对应平台的二进制文件。

### 使用 OpenAI

```bash
export OPENAI_API_KEY="sk-xxx"

aigc-cli image --prompt "一只猫在星空下"
aigc-cli chat --message "你是谁？"
aigc-cli chat --save                          # 保存为 JSONL 会话
aigc-cli chat --session <id|file>             # 恢复已有会话
```

### 使用 OpenRouter（改环境变量，命令不用动）

```bash
export OPENAI_API_KEY="sk-or-xxx"
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"

aigc-cli image --model "openai/gpt-image-2" --prompt "a cat"
aigc-cli video --model "google/veo-3.1" --prompt "a dog running"     # 自动走专用视频 API
aigc-cli models --type image                                           # 免认证模型发现
```

### 使用任意 OpenAI 兼容中转

```bash
export OPENAI_API_KEY="sk-xxx"
export OPENAI_BASE_URL="https://your-relay.com/v1"

aigc-cli chat --message "Hello"
```

### MCP 集成（推荐）

在 Claude Desktop / Cursor / Windsurf 的 MCP 配置中添加：

```json
{
  "mcpServers": {
    "aigc-cli": {
      "command": "aigc-cli",
      "args": ["mcp"]
    }
  }
}
```

AI 代理可以在对话中直接生成图片/视频/音乐、运行 Midjourney、OCR、搜索灵感库与知识库、查询模型定价、检测 AIGC——共 40 个工具、4 个工作流 Prompt、4 个只读 Resource（全部工具带 MCP annotations）。工具的 `provider` 参数仅接受 `config.providers` 白名单中的名称，任何工具都不接受 `base_url` 或 `api_key`。详见 [docs/zh/guide-mcp.md](docs/zh/guide-mcp.md)。

---

## 功能一览

| | 能力 | 说明 |
|---|---|---|
| 🤖 | **MCP Server** | 内置 MCP 协议支持，含 40 个工具、4 个工作流 Prompt、4 个只读 Resource 与 MCP annotations；Claude Desktop / Cursor / Windsurf / VS Code 开箱即用 |
| 🔬 | **AIGC 检测引擎** | C2PA / TC260 / SynthID / ONNX / FFT / SRM 噪声 / JPEG 量化，离线运行，emoji 输出 |
| 🔌 | **多 Provider 统一入口** | 改一个 `base_url` 切换 Provider，命令不变 |
| 🧠 | **Provider 自动适配** | OpenRouter 自动走专用图片/视频 API，零配置 |
| 🎨 | **Midjourney 完整管线** | 17 子命令覆盖 imagine → blend → describe → upscale → zoom → inpaint → video → remix，无需 Discord |
| 🎵 | **AI 音乐生成** | 自然语言生成音乐：APIMart（suno / flowmusic，异步提交→轮询→下载）、OpenRouter（Lyria-3，同步流式）、阿里云百炼（Fun-Music，同步） |
| 💬 | **Agentic Chat** | 交互式 REPL 内嵌 `generate_image` / `generate_video` / `midjourney_*` / `ideas` / `kb_*` 等工具 |
| 🔍 | **提示词灵感库** | 离线 BM25 搜索引擎（CJK 感知 + n-gram + RRF），万级提示词数据集；`--source` 可叠加 aipromptslibrary / prompts.chat / openart / civitai 在线源 |
| 🔊 | **本地 TTS / ASR** | sherpa-onnx 离线语音合成（kokoro 53 种音色，中英日韩法）和语音识别（SenseVoice 中文最佳），无需联网 |
| 📏 | **深度图** | `depth`：本地 Depth Anything V2 ONNX 转灰度深度图（图片/视频），用于深度引导图生视频 |
| 🔎 | **图像放大** | `upscale`：本地 Real-ESRGAN / Real-CUGAN / Swin2SR ONNX 超分放大（2x/4x），离线、分块羽化 |
| 🔄 | **视频任务持久化** | OpenRouter 提交→轮询→下载全流程，超时后 `--job-id` 一键恢复 |
| 🧪 | **Dry-Run & Curl** | `--dry-run` 输出等价 curl 命令，学习和调试 API 零门槛 |
| ⚡ | **Go 单二进制** | `go install` 一键安装，无 runtime 依赖，跨平台 |
| 📚 | **本地知识库** | FTS5 + 可插拔语义搜索（ONNX / Ollama / OpenAI 兼容 embedding），age 加密保险箱，web search 自动入库，MCP/Chat 工具集成 |
| 🧮 | **强类型决策** | 本地 Ollama（tev1/nimble）或在线 OpenRouter Jev 跑强类型决策（选择 / 是非 / 评分），支持题库、概率校准与多模态图片/音频/视频决策（Clef / Clef-Flash / Clef-Omni），离线零成本 |

---

## Provider 自动适配

同样的 `image` / `video` / `audio` / `music` / `models` 命令，背后走的 API 路径根据 Provider 自动切换：

| Provider | Image | Video | Audio | Music | Models |
|---|---|---|---|---|---|
| **OpenAI** | 文生图 `POST /v1/images/generations`（同步）；图生图 `POST /v1/images/edits`（multipart 上传，按域名自动识别；含 Azure OpenAI / OfoxAI） | — | `POST /v1/audio/speech` + `POST /v1/audio/transcriptions` | — | `GET /v1/models` |
| **OpenRouter** | `POST /api/v1/images`（专用图片 API） | `POST /api/v1/videos` 异步→轮询→下载 + `--job-id` 恢复 | `POST /api/v1/audio/speech` + `POST /api/v1/audio/transcriptions`（10+ TTS 模型聚合） | `POST /api/v1/chat/completions`（`modalities: text+audio`）同步流式 — Lyria-3 | `GET /api/v1/images/models` / `GET /api/v1/videos/models`（免认证） |
| **APIMart** | 异步 Task 提交→轮询→下载 | 异步 Task + VEO3 Remix（延长视频） | `POST /v1/audio/speech` + `POST /v1/audio/transcriptions` | `POST /v1/music/generations` 异步→轮询（`GET /v1/music/tasks/{id}`）— suno / flowmusic | 市场 API + 模型定价查询 |
| **阿里云百炼** | — | — | — | `POST /api/v1/services/audio/music/generation` 同步（DashScope 原生）— fun-music-v1 / fun-music-preview | — |
| **Agnes AI** | `POST /v1/images/generations`（同步，像素尺寸） | `POST /v1/videos` 异步→轮询→下载（text/keyframe/reference，720P） | ❌ 暂未发现 | — | `GET /v1/models` |
| **ZeekAI** | 文生图 `POST /v1/images/generations`，图生图 `POST /v1/images/edits`（自动识别） | — | — | — | `GET /v1/models` |
| **OpenLux** | `POST /v1/images/generations`（sync） | `POST /v1/video/create` + `GET /v1/video/query` | ❌ 暂未发现 | — | `GET /v1/models` |
| **腾讯云 TokenHub** | `POST /v1/wand/hunyuan-image/world2-panorama`（原生 360° 全景：文/图 → 等距圆柱图） | — | — | — | — |
| **Pollinations** | `POST /v1/images/generations`（同步；需指定 `--quality`） | `GET /video/{prompt}`（根路径，同步返回 MP4） | `POST /v1/audio/speech` + `POST /v1/audio/transcriptions`（按模型计价；`paidOnly` 需付费 pollen） | — | `GET /v1/models`（免认证） |
| **Ollama / 本地模型** | `POST /v1/images/generations`（experimental，无需 API Key） | ❌ | 可通过 LocalAI/openedai-speech 等第三方服务 | — | `GET /v1/models` |
| **Anthropic** | — | — | `POST /v1/messages`（通过 Anthropic 兼容中转） | — | — |
| **通用中转** | `POST /v1/images/generations`（同步） | — | `POST /v1/audio/speech`（透传） | — | `GET /v1/models` |

> 阿里云百炼目前只为 `music` 提供专门路由 —— Fun-Music 走 DashScope **原生** services 端点，与 chat 使用的 `compatible-mode` 路径不同。image / video / audio 仍走通用 OpenAI 兼容路径。

> 本地模型 / 服务无需 API Key，aigc-cli 会自动豁免 API Key 检查并跳过 Authorization 头。详见 [docs/zh/installation.md](docs/zh/installation.md)。

检测逻辑：根据 `base_url` 自动识别，也可用 `--mode sync` / `--mode async` 手动指定。
各命令可通过 `providers` 配置独立厂商，见 [docs/zh/examples/config.yaml](docs/zh/examples/config.yaml)。

---

## 命令

```
aigc-cli
├── image / img   图片生成（同步/异步/OpenRouter 专用 API / Grok Edit）    →  docs/zh/guide-image.md
├── video / vid   视频生成（Agnes / OpenRouter / OpenLux + VEO3 Remix）                   →  docs/zh/guide-video.md
├── depth         图片/视频 → 灰度深度图（离线 ONNX，支持 V2 模型）                 →  docs/zh/guide-depth.md
├── upscale / sr  图像超分放大 2x/4x（离线 ONNX：Real-ESRGAN/Real-CUGAN/Swin2SR）  →  docs/zh/guide-upscale.md
├── audio / voice 音频：文字转语音（TTS）和语音转文字（STT）              →  docs/zh/guide-audio.md
│   ├── tts / speak  文字→语音（云端 API 或本地 sherpa-onnx 离线合成）
│   ├── asr / stt    语音→文字（云端 API 或本地 sherpa-onnx 离线识别）
│   └── init         下载本地模型（kokoro / sense-voice 等 12 种）
├── music          音乐生成（APIMart suno/flowmusic 异步，OpenRouter Lyria 同步流式，百炼 Fun-Music）  →  docs/zh/guide-music.md
│   ├── generate / gen  提交音乐生成任务
│   └── query           查询音乐任务状态并下载
├── ocr            文字识别（本地 ONNX / DeepSeek / Unlimited-OCR-2 / PaddleOCR-VL 异步 OCR / SoMark 文档解析） →  docs/zh/guide-ocr.md
│   ├── init        下载 OCR 模型
│   └── scan        识别图片中的文字、解析 PDF
│                   --engine auto|pdf|ocr  PDF 处理模式（默认: auto）
│                   --preview              预览识别结果
│                   --provider <name>      Unlimited-OCR-2、PaddleOCR-VL（异步任务、支持 URL）或 SoMark（版面/表格/公式）
├── background / bg  AI 背景去除（基于 RMBG 2.0 语义分割，纯离线 ONNX 推理）  →  docs/zh/guide-background.md
├── midjourney / mj                                                       →  docs/zh/guide-midjourney.md
│   └── mj     别名，同上
├── chat       AI 对话 / 交互式 REPL / Agent Loop（工具调用）              →  docs/zh/guide-chat.md
├── ideas / idea 提示词灵感搜索（本地数据集 + 在线提示词库）              →  docs/zh/guide-ideas.md
├── knowledgebase / kb  本地知识库（FTS5 + 语义搜索，embedding 可插拔）    →  docs/zh/guide-knowledgebase.md
├── models / model                                                          →  docs/zh/guide-commands.md
│   └── --price    查看模型定价
├── task       查询异步任务状态（兼容 APIMart 异步任务）
├── balance    查询余额（APIMart / OpenRouter / DeepSeek / Moonshot）
├── config     读写 config.yaml（get/set/list，密钥脱敏且自动加密）              →  docs/zh/guide-commands.md
├── preview / pr 看图 / Markdown、文本与文档预览（PDF 文本层/EPUB/DOCX/HTML、长文分页）/ 元数据 / 写说明 →  docs/zh/guide-preview.md
├── detect     检测 AIGC、元数据和篡改痕迹（多信号融合 + emoji）             →  docs/zh/guide-detect.md
├── redact     文本/Word/PDF/图片脱敏（规则 + 校验位；可选模型）              →  docs/zh/guide-redact.md
│   ├── scan    只识别（JSON 输出字符偏移）
│   ├── apply   识别 + 替换（--spans 可选复核）
│   ├── restore 按映射文件还原占位符
│   ├── check   回扫残留原文（有残留退出码 2）
│   └── rules   查看/导出当前生效规则
├── decision / decide  强类型决策模型（System One / Jev）：状态 + 题库 + 图片/音频/视频 → 答案   →  docs/zh/guide-decision.md
├── completion 生成 shell 补全脚本（bash/zsh/fish/powershell）
├── mcp        启动 MCP Server（AI 代理集成）                              →  docs/zh/guide-mcp.md
│
│   # 全局标志
│   --dry-run      打印请求参数和等价 curl，不调用 API
│   --print-config 打印当前生效的配置（含来源标注，密钥已脱敏）
│   -v/--verbose   显示详细输出：完整 JSON、Token 用量、耗时、费用
│   --json         以 JSON 格式传入请求（文件、字符串或 stdin）
│   --inject-json  在生成的请求 body 上叠加一段 JSON
│   --preview      生成完成后自动打开系统预览
│   --save-prompt  将提示词保存为 .md 文件（image / video）
│   --http-proxy   指定 HTTP 代理
│   --zdr          请求零数据保留（ZDR，仅 OpenRouter chat/music 支持）
```

### 启用 Tab 补全

安装后，在 shell rc 文件中加入以下一行即可启用命令和参数补全：

```bash
# Bash
echo 'source <(aigc-cli completion bash)' >> ~/.bashrc

# Zsh
echo 'source <(aigc-cli completion zsh)' >> ~/.zshrc

# Fish
aigc-cli completion fish > ~/.config/fish/completions/aigc-cli.fish
```

重新加载 shell 后，输入 `aigc-cli im+Tab` 会自动补全为 `aigc-cli image`。

---

### Midjourney 子命令一览

```
aigc-cli midjourney (或 mj)
├── imagine       文生图 / 图生图（默认入口）
├── blend         多图融合（2-4 张）
├── describe      图转文（反向提示词）
├── edits         图片编辑（重写整图）
├── upscale       放大单张（U1-U4）
├── variation     微变体（V1-V4）
├── high-variation 强变体
├── low-variation  弱变体
├── reroll        重新生成网格
├── zoom          拉远 / 外绘
├── pan           平移（左/右/上/下）
├── inpaint       局部重绘入口（→ modal）
├── modal         提交蒙版 + 提示词完成重绘
├── video         图生视频
├── remix-strong  强重塑（v8/v8.1）
├── remix-subtle  弱重塑（v8/v8.1）
└── query         查询任务状态
```

---

## 文档

| 文档 | 内容 |
|---|---|
| [安装与配置](docs/zh/installation.md) | 安装、API Key、配置文件、代理 |
| [主密钥与多机迁移](docs/zh/guide-master-key.md) | 加密主密钥的导出/导入（macOS/Linux/Windows）、多机共用、轮换 |
| [图片生成](docs/zh/guide-image.md) | 全部参数、同步/异步模式、图生图、Inpainting |
| [视频生成](docs/zh/guide-video.md) | 全部参数、首尾帧、参考视频（APIMart） |
| [音乐生成](docs/zh/guide-music.md) | 自然语言生成音乐：APIMart 异步（suno/flowmusic）、OpenRouter Lyria 同步流式、阿里云百炼 Fun-Music 同步 |
| [深度转换](docs/zh/guide-depth.md) | 图片/视频 → 深度图，Depth Anything V2 模型，参数说明 |
| [图像放大](docs/zh/guide-upscale.md) | 本地 2x/4x 超分辨率放大，Real-ESRGAN/Real-CUGAN/Swin2SR 模型与参数 |
| [Midjourney 生成](docs/zh/guide-midjourney.md) | 17 个子命令完整说明：imagine、blend、upscale 等 |
| [AI 对话](docs/zh/guide-chat.md) | 交互式多轮 REPL、流式输出、JSONL 会话保存/恢复、verbose 统计 |
| [AIGC 检测](docs/zh/guide-detect.md) | 多信号融合、ONNX 模型、FFT 频谱、emoji 输出 |
| [提示词灵感](docs/zh/guide-ideas.md) | 本地 BM25 搜索 + 在线提示词库（aipromptslibrary、prompts.chat、openart、civitai） |
| [知识库](docs/zh/guide-knowledgebase.md) | 本地知识库：FTS5 + 语义搜索、保险箱、web search |
| [其他命令](docs/zh/guide-commands.md) | models、task、balance、config、dry-run、API 参考 |
| [API 参考来源](docs/zh/api-reference.md) | 各 Provider 接口规范来源、检测机制、策略路由 |
| [常见问题](docs/zh/faq.md) | 安装、使用、MCP、费用等常见问题解答 |
| [MCP 集成](docs/zh/guide-mcp.md) | AI 代理（Claude/Cursor）集成指南 |
| [配置示例](docs/zh/examples/config.yaml) | 完整配置文件参考 |

---

## 优先级规则

**CLI 参数 > JSON 输入 > YAML 配置 > 代码默认值**

`--json` 与 CLI 参数同时出现时，只有**显式指定**的参数会覆盖 JSON body 中对应的键；其余键（包括 CLI 未建模的厂商私有键）原样保留。只传 `--json`、不带任何参数时，body 逐字节原样发送。

`--inject-json` 会在生成的 body 上叠加一段 JSON（对象递归合并、数组拼接、标量覆盖），是传入厂商私有关键字段（如厂商原生联网搜索）的逃生口，优先级高于 `--json`。

`--json` 支持 JSONC（注释与尾随逗号会被剥离；严格 JSON 原样不变）。

```bash
# JSON 放稳定参数（model、loras、seed、steps、size），提示词每次单独传
aigc-cli image --provider modelscope --json downloads/prompt.json --prompt "低角度丝袜广告"
```

代理优先级：
**`--http-proxy` 参数 > `HTTP_PROXY` / `HTTPS_PROXY` 标准环境变量**

---

## 贡献

欢迎贡献！详见 [CONTRIBUTING.md](CONTRIBUTING.md)。

---

## 法律声明

用户应自行确保使用行为符合适用法律法规。软件作者不对用户的任何使用行为承担法律责任。

## License

[MIT](LICENSE)

<div align="center">

<img src="wechat.jpg" width="400" alt="没有那多" />

**欢迎关注微信公众号"没有那多"，分享更多好用、好玩的工具**

</div>
