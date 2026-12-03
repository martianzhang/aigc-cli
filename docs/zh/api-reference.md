# API 接口参考来源

> 本文档记录本项目中各 API 中转站的接口规范来源，方便后续修改代码时快速查找参考文档。

---

## 概览

| Provider | 官方文档 | 实现位置 |
|---|---|---|
| **APIMart**（apimart.ai） | [docs.apimart.ai](https://docs.apimart.ai/en) | `internal/client/client.go` |
| **OpenAI** | [platform.openai.com/docs/api-reference](https://platform.openai.com/docs/api-reference) | `internal/client/client.go` |
| **OpenRouter** | [openrouter.ai/docs](https://openrouter.ai/docs) | `internal/client/openrouter.go` |
| **OpenLux**（api.openlux.ai） | [doc.openlux.ai](https://doc.openlux.ai/en/tutorials/00-intro) | `internal/client/client.go` |
| 其他 OpenAI 兼容中转 | 各自服务商的文档 | `internal/client/client.go` |

---

## 1. APIMart（apimart.ai）

**官方文档**：[https://docs.apimart.ai/en](https://docs.apimart.ai/en)

APIMart 是一个 AI API 中转服务平台，兼容 OpenAI 格式并扩展了异步任务机制。
本项目中的 APIMart 接口参考自其公开文档中的以下章节：

| 端点 | 用途 | 参考章节 |
|---|---|---|
| `POST /v1/images/generations` | 文生图（异步 task + 同步 OpenAI 兼容） | [Images](https://docs.apimart.ai/en) |
| `POST /v1/videos/generations` | 文生视频（异步 task） | [Videos](https://docs.apimart.ai/en) |
| `POST /v1/videos/{task_id}/remix` | VEO3 视频续拍 | [Videos](https://docs.apimart.ai/en) |
| `POST /v1/audio/speech` | 文字转语音（TTS） | [TTS](https://docs.apimart.ai/en/api-reference/audios/tts) |
| `POST /v1/audio/transcriptions` | 语音转文字（STT） | [Whisper](https://docs.apimart.ai/en/api-reference/audios/whisper-1) |
| `POST /v1/midjourney/generations/{action}` | Midjourney 生成（imagine/blend/upscale 等） | [Midjourney](https://docs.apimart.ai/en) |
| `GET /v1/midjourney/{task_id}` | 查询 MJ 任务状态 | [Midjourney](https://docs.apimart.ai/en) |
| `POST /v1/music/generations` | 音乐生成（异步 task，`model` 选 suno / flowmusic） | [Suno](https://docs.apimart.ai/en/api-reference/audios/suno/generation) / [Flow Music](https://docs.apimart.ai/en/api-reference/audios/flow-music/music) |
| `GET /v1/music/tasks/{task_id}` | 查询音乐任务状态 | [Suno Overview](https://docs.apimart.ai/en/api-reference/audios/suno/overview) |
| `POST /v1/uploads/images` | 上传图片 | [Uploads](https://docs.apimart.ai/en) |
| `GET /v1/tasks/{task_id}` | 查询异步任务状态 | [Tasks](https://docs.apimart.ai/en) |
| `GET /v1/balance` | Token 余额查询 | [Balance](https://docs.apimart.ai/en) |
| `GET /v1/user/balance` | 用户余额查询 | [Balance](https://docs.apimart.ai/en) |
| `GET /api/marketplace/models` | 模型市场列表（免认证） | [Marketplace](https://docs.apimart.ai/en) |
| `GET /api/pricing/model` | 模型定价详情（免认证） | [Pricing](https://docs.apimart.ai/en) |

> 注意：APIMart 的 `/v1/images/generations` 支持异步 task 返回值格式，与标准 OpenAI 同步格式不同。
> 代码中通过 `provider.IsAPIMart()` 检测到 APIMart 域名时自动走异步路径。

---

## 2. OpenAI

**官方文档**：[https://platform.openai.com/docs/api-reference](https://platform.openai.com/docs/api-reference)

本项目实现了 OpenAI 的标准 API 接口，参考以下官方章节：

| 端点 | 用途 | 参考链接 |
|---|---|---|
| `POST /v1/images/generations` | 文生图（同步） | [Create image](https://platform.openai.com/docs/api-reference/images/create) |
| `POST /v1/chat/completions` | AI 对话（流式 + 非流式） | [Create chat completion](https://platform.openai.com/docs/api-reference/chat/create) |
| `POST /v1/audio/speech` | 文字转语音（TTS） | [Create speech](https://platform.openai.com/docs/api-reference/audio/createSpeech) |
| `POST /v1/audio/transcriptions` | 语音转文字（STT） | [Create transcription](https://platform.openai.com/docs/api-reference/audio/createTranscription) |
| `GET /v1/models` | 模型列表 | [List models](https://platform.openai.com/docs/api-reference/models/list) |
| `GET /v1/models/{model}` | 单个模型详情 | [Retrieve model](https://platform.openai.com/docs/api-reference/models/retrieve) |

> OpenAI 标准是所有兼容 API 的基线。本项目中的 OpenAI 实现也是其他中转服务（APIMart 同步模式、第三方中转）的后备默认路径。

### OpenAI Responses API（chat 专用）

Provider 配置 `type: openai_responses` 时，`chat` 命令改走 OpenAI Responses 协议：

| 端点 | 用途 |
|---|---|
| `POST {base_url}/responses` | AI 对话（支持 reasoning + function tools） |

用于部分推理模型（如 GPT-6 系列）在 `/v1/chat/completions` 上因 `reasoning_effort` 与函数工具冲突而返回 HTTP 400 的场景。仅影响 `chat` 命令。

---

## 3. OpenRouter（openrouter.ai）

**官方文档**：[https://openrouter.ai/docs](https://openrouter.ai/docs)

OpenRouter 提供统一的 API 网关，支持多种模型的图片和视频生成。
本项目实现中 OpenRouter 的特殊接口参考以下文档：

### 3.1 图片生成

OpenRouter 有两种图片生成路径：

| 端点 | 用途 | 参考链接 |
|---|---|---|
| `POST /v1/images` | **专用 Image API** — 用于 DALL-E、GPT-Image 等专用图片模型 | [Image Generation Guide](https://openrouter.ai/docs/guides/overview/multimodal/image-generation) |
| `POST /v1/responses` | **Responses API** — 用于 Gemini、Claude 等支持图片输出的多模态模型 | [Responses API](https://openrouter.ai/docs/guides/overview/multimodal/image-generation) |

路由策略（`internal/cli/image/image_dispatch.go` 中的 `imageStrategies`）：
1. 非 DALL-E/GPT-Image 模型 → Responses API（`POST /v1/responses`）
2. DALL-E/GPT-Image 模型 → 专用 Image API（`POST /v1/images`）

### 3.2 视频生成

| 端点 | 用途 | 参考链接 |
|---|---|---|
| `POST /v1/videos` | 提交视频生成任务（异步） | [Video Generation Guide](https://openrouter.ai/docs/guides/overview/multimodal/video-generation) |
| `GET /v1/videos/{job_id}` | 查询视频任务状态 | [Poll video status](https://openrouter.ai/docs/api/api-reference/video-generation/get-videos) |
| `GET {polling_url}` | 轮询视频任务进度 | [Video Generation Guide](https://openrouter.ai/docs/guides/overview/multimodal/video-generation) |

### 3.3 模型发现（免认证）

| 端点 | 用途 | 参考链接 |
|---|---|---|
| `GET /v1/images/models` | 图片模型列表（含参数/能力描述） | [List image models](https://openrouter.ai/docs/api/api-reference/images/list-image-models) |
| `GET /v1/videos/models` | 视频模型列表 | [List video models](https://openrouter.ai/docs/api/api-reference/video-generation/list-videos-models) |
| `GET /v1/models` | 通用模型列表（默认仅 text 输出） | [List models](https://openrouter.ai/docs/api/api-reference/models/get-models) |
| `GET /v1/models?output_modalities=<类型>` | 按输出模态发现模型：text / image / video / audio / speech / transcription / embeddings / rerank / decisions / all | [Model Discovery](https://openrouter.ai/docs/guides/overview/models) |

### 3.5 音频

| 端点 | 用途 | 参考链接 |
|---|---|---|
| `POST /api/v1/audio/speech` | 文字转语音（TTS）— OpenAI 兼容 | [TTS Guide](https://openrouter.ai/docs/guides/overview/multimodal/tts) |
| `POST /api/v1/audio/transcriptions` | 语音转文字（STT）— OpenAI 兼容 | [STT Guide](https://openrouter.ai/docs/guides/overview/multimodal/stt) |
| `GET /v1/models?output_modalities=speech` | 发现 TTS 模型 | [Model Discovery](https://openrouter.ai/docs/guides/overview/multimodal/tts#model-discovery) |
| `GET /v1/models?output_modalities=transcription` | 发现 STT 模型 | [STT Model Discovery](https://openrouter.ai/docs/guides/overview/multimodal/stt#model-discovery) |

### 3.6 音乐生成（Lyria-3）

音乐模型走标准 chat completions 端点，通过 `modalities` 开启音频输出，且**必须流式**（`stream: true`）；音频以 base64 分片返回在 `choices[].delta.audio.data`。

| 端点 | 用途 | 参考链接 |
|---|---|---|
| `POST /v1/chat/completions` | Google Lyria-3 音乐生成（`modalities: ["text","audio"]`，`stream: true`） | [Lyria 3 Clip](https://openrouter.ai/google/lyria-3-clip-preview) / [Lyria 3 Pro](https://openrouter.ai/google/lyria-3-pro-preview) |

> 模型：`google/lyria-3-clip-preview`（约 30 秒 mp3）、`google/lyria-3-pro-preview`（数分钟 mp3/wav）。该模型可能受地区限制（403），必要时经代理访问。

### 3.4 OpenRouter 特有 Header

| Header | 用途 | 参考 |
|---|---|---|
| `HTTP-Referer` | 标识请求来源（`OPENAI_REFERER` 环境变量） | [OpenRouter docs](https://openrouter.ai/docs) |
| `X-OpenRouter-Title` | 应用名称（`OPENAI_APP_TITLE` 环境变量） | [OpenRouter docs](https://openrouter.ai/docs) |

---

## 4. OpenLux（api.openlux.ai）

**官方文档**：[https://doc.openlux.ai/en/tutorials/00-intro](https://doc.openlux.ai/en/tutorials/00-intro)

| 端点 | 用途 | 参考 |
|---|---|---|
| `POST /v1/video/create` | 提交视频生成任务 | OpenLux 官方文档 |
| `GET /v1/video/query?id={id}` | 查询视频任务状态 | OpenLux 官方文档 |

> OpenLux 由 `internal/provider/detect.go` 中的 `openluxDomains` 列表检测。

---

## 5. 通用 OpenAI 兼容模式

当 `base_url` 不属于上述任何已知 Provider 时，默认走 **OpenAI 兼容同步模式**：

| 端点 | 用途 |
|---|---|
| `POST /v1/images/generations` | 文生图（同步） |
| `POST /v1/chat/completions` | AI 对话 |
| `POST /v1/audio/speech` | 文字转语音（TTS） |
| `POST /v1/audio/transcriptions` | 语音转文字（STT） |
| `GET /v1/models` | 模型列表 |
| `GET /v1/models/{model}` | 单个模型详情 |

适用于任意第三方 OpenAI 兼容中转服务（如 `api.302.ai`、`api.gptgod.ai` 等）。

---

## 5.5 SoMark / OXR（文档解析）

SoMark 与开源 OXR 共用一套**文档解析协议**，不是 chat completions：`ocr scan` 把整份 PDF/图片上传，服务端做版面分析后返回 Markdown + 结构化 JSON。

| 端点 | 用途 |
|---|---|
| `POST /parse/sync` | 同步解析（CLI 使用） |
| `POST /parse/async` + `/parse/async_check` | 异步解析（CLI 未使用） |
| `POST /convert/sync`、`POST /convert/async(_check)` | PDF 转 Word/PPT（CLI 未使用，OXR 不支持） |
| `POST /usage` | 剩余额度（`aigc-cli balance` 使用；OXR 不支持） |

鉴权用**表单字段** `api_key=sk-***`，不是 `Authorization: Bearer`。

| 入口 | Base URL | 鉴权 | 限制 |
|---|---|---|---|
| SoMark 正式版 | `https://somark.ai/api/v1` | `api_key` 必填 | 200MB / 300 页 / QPS 4 |
| 免费 OXR | `https://free-oxr.somark.ai/api/v1` | 不校验（填 `dummy`） | 10MB / 20 页，排队 |
| 自部署 OXR | `http://<host>:8000/v1` | 不校验 | 不限 |

主要请求字段：

| 字段 | 说明 |
|---|---|
| `file` | 必填，PDF / 常见图片（OXR 不收 Office 文件、gif/heic） |
| `file_url` | 与 `file` 二选一，公开下载链接（**OXR 不支持**） |
| `output_formats` | `markdown` / `json`，可多选，默认两者 |
| `element_formats` | JSON：`{"image":"url|base64|none","formula":"latex","table":"markdown|html"}` |
| `feature_config` | JSON：`keep_header_footer` 通用；`enable_title_level_recognition` / `enable_text_cross_page` / `enable_table_cross_page` / `enable_inline_image` / `enable_image_ocr` 仅正式版 |
| `extra` | OXR 独有采样参数：`temperature` / `top_p` / `repetition_penalty` |

> 错误同样返回 HTTP 200：`{"code":1107,"message":"Invalid API key.","data":""}`，`code != 0` 即失败。OXR 对不支持的 `enable_*` 不报错，而是在响应 `warnings` 中列出。
>
> 代码实现：`internal/provider/somark.go`（`ParseDocument` / `SomarkParseURL`）；路由判定 `provider.IsDocumentProvider`（显式 `type: somark` 或 somark 域名）。

图片资源：解析结果里的图片 URL **30 天后失效**。CLI 默认把图片下载到 `<name>.assets/` 并改写 Markdown 链接
（`internal/service/mdimages.go` 的 `LocalizeMarkdownImages`）；也可以在请求里要 ZIP（`output_formats` 含
`zip` 且 `element_formats.image=file`，zip 只能单独或与 json 组合）。

配置示例：

```yaml
providers:
  somark:
    type: somark        # 可省略：somark.ai 域名会自动识别
    api_key: "sk-xxx"
```

命令行层：`ocr scan` 通过 `--provider <名字>` 或 `defaults.ocr.provider` 引用上面的条目；接口参数用统一的 `--json` / `--inject-json` 传入，见 [OCR 指南](guide-ocr.md)。

---

## 5.6 DeepSeek 应用 API（OCR / ASR / TTS）

DeepSeek 的 chat 仍走 OpenAI 兼容的 `/chat/completions`，但 OCR / ASR / TTS 是独立 tools 端点，**不是** OpenAI 兼容协议。`type: deepseek` 或 `api.deepseek.com` 域名会被识别为 DeepSeek，CLI 自动改走对应端点。

| 端点 | 用途 | 请求 | 响应 |
|---|---|---|---|
| `POST /v1/tools/ocr` | PDF / Word / PPT / 图片文字识别 | multipart：`file` + `purpose` | 逐页 `pages[].text` |
| `POST /v1/tools/asr` | 语音转文字 | multipart：`file` | `{text, duration_ms}` |
| `POST /v1/tools/tts` | 文字转语音 | JSON：`text` / `voice_id` / `format` / `filter_markdown` | 原始音频流 |

鉴权为 `Authorization: Bearer`。限制：OCR 100 MiB / 1,000 页 / 180 秒；ASR 仅 16 位 PCM WAV 或 Ogg Opus，8 MiB / 120 秒；TTS 单次 10,000 计费字符 / 64 KiB，最多 30 分钟音频。

```yaml
providers:
  deepseek:
    type: deepseek      # 省略 base_url 时默认 https://api.deepseek.com
    api_key: "sk-xxx"

defaults:
  ocr: { provider: deepseek }
  audio:
    speak: { provider: deepseek }
    transcribe: { provider: deepseek }
```

也可以不写配置：`--provider deepseek` + `DEEPSEEK_API_KEY`。

> 代码实现：`internal/provider/deepseek_tools.go`（`DeepSeekOCR` / `DeepSeekTranscribe` / `DeepSeekTTS`）；路由判定 `provider.IsDeepSeekProvider`。

---

## 5.7 PaddleOCR-VL（异步 OCR）

PaddleOCR-VL 走**异步任务**协议：提交文件 → 轮询任务 → 下载 JSONL。它不是 OpenAI 兼容接口；`type: paddleocr` 或 `paddleocr.aistudio-app.com` 域名会被识别并自动路由。

| 端点 | 用途 | 请求 | 响应 |
|---|---|---|---|
| `POST /api/v2/ocr/jobs` | 提交 OCR 任务 | 本地文件 multipart：`file` + `model` + `optionalPayload`（JSON 字符串）；URL 模式 JSON：`fileUrl` + `model` + `optionalPayload`（对象） | `data.jobId` |
| `GET /api/v2/ocr/jobs/{jobId}` | 轮询状态 | — | `data.state`（pending/running/done/failed）、`extractProgress`、`resultUrl.jsonUrl`、`errorMsg` |
| `GET {jsonUrl}` | 下载结果 | — | JSONL，每行 `result.layoutParsingResults[]`，含 `markdown.text` / `markdown.images` |

- 鉴权：`Authorization: Bearer <token>`。
- 默认模型 `PaddleOCR-VL-1.8`；可用 `--model` / `providers.*.model` 覆盖。
- `optionalPayload` 默认：`{"useDocOrientationClassify":false,"useDocUnwarping":false,"useChartRecognition":false}`。命令行通过统一的 `--json`（整体替换）和 `--inject-json`（增量合并）传入。
- 提交后每 5 秒轮询一次，默认最多等待 30 分钟；`--timeout` 可改总等待时间。

```yaml
providers:
  paddleocr:
    type: paddleocr        # 可省略：paddleocr.aistudio-app.com 会自动识别
    api_key: "your-aistudio-token"
    base_url: "https://paddleocr.aistudio-app.com/api/v2/ocr/jobs"

defaults:
  ocr: { provider: paddleocr }
```

> 代码实现：`internal/provider/paddleocr.go`（`PaddleOCRScan` / `PaddleOCRJobEndpoint`）；路由判定 `provider.IsPaddleOCRProvider`；图片本地化在 `internal/cli/ocr/ocr_paddleocr.go`。

---

## 5.8 腾讯云 TokenHub（Hy-World 全景）

Tencent Cloud TokenHub 的 Hy-World 模型走**原生同步接口**，不是 OpenAI 兼容协议。`*.tencentcloudmaas.com` 域名或 `type: tencent` 会被识别为 Tencent TokenHub。

| 端点 | 用途 | 请求 | 响应 |
|---|---|---|---|
| `POST /v1/wand/hunyuan-image/world2-panorama` | 文生 / 图生 360° 全景 | JSON：`model`（`hy-world2-panorama`）/ `prompt`（≤600 字符）/ `images`（公网 URL 数组，可选） | `status` + `data[].super_resolution_image_url`（主输出）/ `cover_image_url` + `tokenhub_usage.total_tokens` |

- 一次调用返回一张 2:1 等距圆柱全景，**无需轮询**。
- `images` 只接受**公网可访问的 URL**；本地文件 / data URI 会在发送前报错。
- CLI 将 `super_resolution_image_url` 映射为统一的图片下载流程，自动保存到 `-o` 目录。
- **不发送** `size` / `quality` / `output_format` 等 OpenAI 字段（接口会拒绝未声明的参数）。

```yaml
providers:
  tencent:
    type: tencent      # 省略 base_url 时默认 https://tokenhub-intl.tencentcloudmaas.com
    api_key: "your-tokenhub-key"
```

```bash
aigc-cli img -P tencent -m hy-world2-panorama -p "a 360 panorama of a museum interior"
aigc-cli img -P tencent -m hy-world2-panorama -p "extend this photo" -i https://example.com/room.jpg
```

> 代码实现：`internal/client/tencent.go`（`TencentPanoramaBody` / `TencentPanoramaGenerate`）；路由 `internal/cli/image/image_runners_tencent.go`。

---

## 6. Provider 检测机制

`internal/provider/detect.go` 负责根据 `base_url` 自动识别 Provider：

```go
APIMart:    域名包含 apimart.ai / apib.ai / aiuxu.com / aishuch.com
OpenRouter: 域名包含 openrouter.ai
OpenLux:    域名包含 openlux.ai
Somark:     域名包含 somark.ai / somark.cn / somark.tech（走 POST /parse/sync 文档解析，不是 chat）
PaddleOCR:  域名包含 paddleocr.aistudio-app.com（异步 job：提交 → 轮询 → JSONL，不是 chat）
DeepSeek:   域名包含 api.deepseek.com（chat 走 OpenAI 兼容；OCR/ASR/TTS 走 /v1/tools/*）
Tencent:    域名包含 tencentcloudmaas.com（TokenHub 原生 Hy-World 全景接口，不走 /images/generations）
MiMo:       域名包含 xiaomimimo.com / mimo.mi.com（chat 用量报告 web_search_usage）
Zeekai:     域名包含 zeekai.cc（图生图自动改走 POST /images/edits）
OpenAI 家族: openai.com / openai.azure.com / ofox.ai / ofox.run / ofox.io
            （带参考图时自动改走 POST /images/edits 的 multipart/form-data 上传）
默认:       OpenAI 兼容（任何未匹配的 URL）
```

新增 Provider 时只需：
1. 在 `internal/provider/detect.go` 的 `Type` 枚举中添加新类型
2. 添加对应的域名列表
3. 在 `internal/client/` 中实现对应的客户端方法
4. 在 `internal/cli/<cmd>/` 的策略表（`imageStrategies` / `videoStrategies`）中添加路由规则

---

## 7. 各命令策略路由

以下命令使用 match-run 策略表进行 Provider 分发：

### `image` 策略表（`internal/cli/image/image_dispatch.go`）

| 优先级 | 匹配条件 | 路由目标 | 使用的端点 |
|---|---|---|---|
| 1 | OpenRouter + 非 edit | 专用 Image API | `POST /v1/images` |
| 2 | Tencent TokenHub | Hy-World 全景同步接口 | `POST /v1/wand/hunyuan-image/world2-panorama` |
| 3 | Agnes | 专用同步 API（`extra_body`） | `POST /v1/images/generations` |
| 4 | Gemini | 原生 interactions | `POST /v1/interactions` |
| 5 | ModelScope | 异步任务 | `POST /v1/images/generations` (async) |
| 6 | APIMart | 异步任务 | `POST /v1/images/generations` (async) |
| 7 | Ollama / 本地 | 原生 generate | `POST /api/generate` |
| 8 | ZeekAI + 参考图 | edits JSON | `POST /v1/images/edits` |
| 9 | OpenAI 家族 + 参考图 | multipart edits | `POST /v1/images/edits` (multipart) |
| 10 | 默认（兜底） | OpenAI 兼容同步 | `POST /v1/images/generations` (sync) |

### `video` 策略表（`internal/cli/video/video_dispatch.go`）

| 优先级 | 匹配条件 | 路由目标 | 使用的端点 |
|---|---|---|---|
| 1 | OpenRouter | OpenRouter 视频 API | `POST /v1/videos` |
| 2 | OpenLux | OpenLux 统一视频 API | `POST /v1/video/create` |
| 3 | 默认（兜底） | APIMart 异步任务 | `POST /v1/videos/generations` |

### `music` 策略表（`internal/cli/music/`）

按 Provider 类型分派（非 match-run 表）：

| 条件 | 路由目标 | 使用的端点 |
|---|---|---|
| OpenRouter 域名 | 同步流式（Google Lyria-3），一次调用返回音频 | `POST /v1/chat/completions`（`modalities: ["text","audio"]`, `stream: true`） |
| 默认（兜底，含 APIMart） | APIMart 异步任务 → 轮询 → 下载 | `POST /v1/music/generations` → `GET /v1/music/tasks/{task_id}` |

`suno` / `flowmusic` 由请求体的 `model` 字段区分（名称含 `flowmusic` 走 flowmusic）。

### `models` 策略表（`internal/cli/models/`）

| 条件 | 路由目标 | 端点 |
|---|---|---|
| OpenRouter + `--type` / `--price` | OpenRouter 模型发现 | `GET /v1/models`、`GET /v1/images\|videos/models`、`GET /v1/model/{author}/{slug}` |
| APIMart 域名 + `--type` / `--price` | APIMart 市场与定价 | `GET /api/marketplace/models`、`GET /api/pricing/model` |
| 其他 Provider + `--type` / `--price` | 报错（没有模型目录接口） | — |
| 任意 Provider（无 `--type`） | OpenAI 兼容模型列表 | `GET /v1/models` |

> CLI 不内置默认 API 地址；未配置 provider / `base_url` / `--api-base` 时命令直接报错。

---

## 更新记录

| 日期 | 变更 | 说明 |
|---|---|---|
| 2026-06-29 | 初始创建 | 记录各 Provider 的 API 参考来源 |
| 2026-09-12 | 新增 music | APIMart suno/flowmusic 异步、OpenRouter Lyria-3 同步流式 |
