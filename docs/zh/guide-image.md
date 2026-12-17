# 图片生成

支持**同步模式**（OpenAI / OpenRouter 兼容，直接返回图片）和**异步任务模式**（APIMart，提交后轮询结果），自动根据 API 地址检测。

支持文生图、图生图、Inpainting 三种模式。

## 基本用法（文生图）

```bash
# 直接传提示词（APIMart 自动异步模式）
aigc-cli image --prompt "一只猫在星空下"

# OpenAI / OpenRouter 自动同步模式
aigc-cli image --base-url "https://openrouter.ai/api/v1" \
  --prompt "a cat"

# 从文件读取（自动识别文件路径）
aigc-cli image --prompt prompt.txt

# 从 stdin 读取
echo "赛博朋克城市夜景" | aigc-cli image
aigc-cli image < prompt.txt
```

## 360° 全景图（equirectangular）

全景模型一次输出一张 **2:1 等距圆柱投影** 图：左右边缘可无缝衔接，上下极点为球面极点，可直接用作 skybox、VR 场景底图或 3D 世界生成的起点。

| Provider | 模型 | 说明 |
|---|---|---|
| OpenRouter | `tencent/hy-world-2.1-panorama` | 腾讯 HY-World 2.1，约 $0.77/张；prompt ≤600 字符，每次 1 张 |
| 腾讯云 TokenHub | `hy-world2-panorama` | 官方同步接口；除文生全景外还支持 `--image-url` 图生全景，返回超分后的原图 URL |

```bash
# OpenRouter（零配置：CLI 会自动丢弃该模型不支持的 size/quality/output_format）
aigc-cli img -P openrouter -m tencent/hy-world-2.1-panorama \
  -p "equirectangular 360 panorama, a quiet lakeside at sunrise, snow-capped mountains, morning mist" \
  -o ./pano

# 腾讯云 TokenHub（需要 TokenHub API Key）
aigc-cli img -P tencent -m hy-world2-panorama \
  -p "equirectangular 360 panorama, a modern art museum interior, soft natural light" \
  -o ./pano

# 图生全景：TokenHub 只接受公网 URL（本地文件 / data URI 会直接报错）
aigc-cli img -P tencent -m hy-world2-panorama \
  -p "extend this photo into a full 360 panorama" \
  -i https://example.com/room.jpg -o ./pano
```

> 💡 **OpenRouter 参数自动裁剪**：不同模型声明的 `supported_parameters` 不同。CLI 在发送前读取 `GET /v1/images/models`，自动丢弃该模型未声明的 `size` / `aspect_ratio` / `resolution` / `quality` / `output_format` / `background` 等字段（`-v` 会打印被丢弃的字段）。HY-World 只声明 `n`，因此即使配置里有默认 `size` 也能直接跑；`--json` 仍然逐字透传，不做裁剪。

> ⚠️ **响应体大小**：全景图常见 4K/8K，base64 后很容易超过默认 32 MiB。图片生成路径的读取上限是 **256 MiB**，可用 `AIGC_CLI_IMAGE_MAX_BODY_MB=512` 调整。若仍超限，错误会提示“生成可能已计费”——调高上限后重试即可，不要盲目重复提交。

> Tencent TokenHub 的 `providers` 配置示例：
>
> ```yaml
> providers:
>   tencent:
>     type: tencent
>     api_key: "your-tokenhub-key"
>     # base_url 可省略：type: tencent 默认使用 https://tokenhub-intl.tencentcloudmaas.com
> ```

其他全景模型（HY-Pano 2.0、DiT360、Qwen 360 Diffusion、Skybox AI 等）属于自部署或私有协议，CLI 未内置接入；需要时请使用各自的推理代码 / ComfyUI，或通过 `--json` 调用兼容的中转。

## 参数

| 参数 | 短参 | 说明 | 适用 |
|---|---|---|---|---|
| `--prompt` | `-p` | 文本描述（自动识别文件/stdin） | 通用 |
| `--model` | `-m` | 模型名（可通过 `defaults.image.model` 或 `providers.{name}.model` 设默认值） | 通用 |
| `--provider` | `-P` | 命名 Provider 名称（覆盖 `defaults.image.provider`，见 `docs/zh/examples/config.yaml`） | 通用 |
| `--size` | `-s` | 图片尺寸：宽高比（`16:9`）、像素（`1024x1024`）、档位（`2K`）或组合形式（`2K@16:9`） | 通用 |
| `--quality` | `-q` | 质量：`auto`、`low`、`medium`、`high` | 通用（取值因厂而异） |
| `--ratio` | | 档位尺寸的宽高比（配合 `--size 2K` 等） | Agnes 2.1+ / OpenRouter |
| `--output-format` | `-f` | 输出格式：`png`、`jpeg`、`webp`（`gif` 需 GPT Image 2.6+）；`--decode` 另支持 `avif`、`jxl` | 通用 |
| `--complexity` | | 规划投入：`low`、`medium`、`high`（规划程度，与画质无关） | OpenAI 家族（GPT Image 2.6+） |
| `--frame-count` | | GIF 帧数 2-64（需 `--output-format gif`） | OpenAI 家族（GPT Image 2.6+） |
| `--frame-duration-ms` | | GIF 每帧时长 20-2000ms，API 按 10ms 取整（需 `--output-format gif`） | OpenAI 家族（GPT Image 2.6+） |
| `--compress` | `-z` | 压缩目标：`800KB`/`2MB`（目标大小）或 `85%`（固定 quality） | 通用 |
| `--number` | `-n` | 生成数量 1-4（旧写法 `--n` 仍兼容） | 通用 |
| `--style` | | 风格：`vivid`、`natural`（OpenAI 专用） | OpenAI |
| `--response-format` | | 响应格式：`url`、`b64_json` | OpenAI/OpenRouter/Agnes |
| `--resolution` | `-r` | 分辨率档：`1k`、`2k`、`4k` | APIMart |
| `--background` | | 背景模式：`auto`、`opaque`、`transparent`（透明背景需配合 `--output-format png/webp`） | OpenAI/OpenRouter/APIMart |
| `--moderation` | | 审核强度：`auto`、`low` | APIMart |
| `--output-compression` | | 压缩率 0-100（jpeg/webp） | APIMart |
| `--image-url` | `-i` | 图片输入：URL 或本地文件路径（可重复） | 通用 |
| `--svg` | | 图像转 SVG 模式：把 `--image-url` 输入交给 image-to-SVG 模型（如 Unlimited-SVG）；输出 `<原文件名>.svg` | 通用 |
| `--temperature` | | `--svg` 模式的采样温度 0–1（图纸/CAD 建议 0–0.3，照片/插画 0.5–0.8） | `--svg` |
| `--max-output` | | `--svg` 模式的最大输出 token 数（默认 30000，上限 32768） | `--svg` |
| `--decode` | `-d` | 把 `--image-url` 中的 base64 文本文件（data URI / 裸 base64）解码为真实图片；配合 `--output-format` 可转换格式 | 通用 |
| `--mask-url` | | 蒙版图片 URL（inpainting） | APIMart |
| `--json` | | JSON 输入（文件、字符串或 `-` 表示 stdin） | 通用 |
| `--inject-json` | | 在最终 body 上追加合并一段 JSON（对象递归合并、数组拼接、标量覆盖）；用于厂商私有参数，优先级高于 `--json`（详见 chat 指南） | 通用 |
| `--output` | | 下载目录（默认当前目录，支持相对/绝对路径；不存在时自动创建） | 通用 |
| `--save-prompt` | | 保存 prompt 到 `image_{task_id}.md`（所有 provider 均生效） | 通用 |
| `--verbose` | `-v` | 显示请求 JSON 和完整响应（全局 flag） | 通用 |
| `--mode` | | 强制指定模式：`auto`、`sync`、`async` | 通用 |
| `--dry-run` | | 打印等价 curl（上传型 provider 会先打印每个本地参考图的上传 curl），不调用 API | 通用 |
| `--preview` | | 生成后在终端内联显示（需 iTerm2/Kitty/Sixel，且 `stdout` 是终端），不支持时用系统默认程序打开；`--no-inline-preview` 或 `AIGC_CLI_NO_INLINE_PREVIEW=1` 强制只用系统看图器 | 通用 |

> 标注了厂商名的参数只在对应 provider 生效；其它厂商私有字段（如 `style_preset`、`seed`）直接放进 `--inject-json`，不会再新增 CLI 参数。

> 💡 **`--preview` 与 base64**：`--preview` 在 iTerm2 / Kitty / Sixel 终端里是通过往 `stdout` 写图片转义序列实现的。CLI 只在 **`stdout` 是真实终端** 时才内联渲染——输出被管道、重定向、日志或 IDE/TUI 捕获时一律不写，否则那串 base64 会当作普通文本打在屏幕上。内联 payload 永远是预览尺寸的副本（照片转 JPEG、带透明度转 PNG），上限 512KB，超过上限（例如超大 GIF）直接用系统看图器打开；`--no-inline-preview` 或 `AIGC_CLI_NO_INLINE_PREVIEW=1` 可完全关闭内联渲染。

> ⚠️ **--size 格式因厂商而异**：`--size` 支持四种写法：`<ratio>`（如 `16:9`）、`<pixels>`（如 `1024x1024`）、`<tier>`（如 `2K`），以及新的组合形式 `<tier>@<ratio>`（如 `2K@16:9`）。`@` 前为分辨率档位，`@` 后为宽高比；CLI 会自动拆成 `size` + `ratio`，不含 `@` 的值行为不变。

| Provider | 接受的 `--size` 值 | 说明 |
|---|---|---|
| OpenAI / 通用 OpenAI 兼容 | `16:9`、`1024x1024` | 单值：宽高比或像素 |
| OpenRouter | `16:9`、`1024x1024`、`2K`、`2K@16:9` | 组合形式映射为 `size` + `aspect_ratio`；CLI 会按该模型的 `supported_parameters` 自动裁剪其未声明的字段。例如 Recraft V4.1 只声明 `aspect_ratio`（1:1/4:3/3:4/16:9/9:16/auto），`--size 2K` 会被自动丢弃；需要档位时改用 `--size 16:9`（仅宽高比） |
| Tencent TokenHub | 忽略 | 原生全景接口只接受 `model` / `prompt` / `images`，固定输出 2:1 全景；`--size` 等字段不会发送 |
| Agnes image 2.0 | `1024x768`（像素） | 2.0 需要像素尺寸 |
| Agnes image 2.1 Flash | `2K@16:9`（或 `--size 2K --ratio 16:9`） | 2.1 支持档位化尺寸：档位 + 宽高比 |
| ModelScope | `1024x768`（像素） | 仅像素 |
| APIMart | `16:9`、`1024x1024`（另加 `--resolution 1k/2k/4k`） | 档位通过 `--resolution` 传递 |
| Gemini | `1024x1024`（像素）、`16:9`（比例）、`2K`（档位）、`2K@16:9`（组合） | 映射为 `aspect_ratio` + `image_size`；支持的比例为 `1:1`、`1:4`、`1:8`、`2:3`、`3:2`、`3:4`、`4:1`、`4:3`、`4:5`、`5:4`、`8:1`、`9:16`、`16:9`、`21:9` |

`--ratio` 是 `@` 后缀的替代写法，OpenRouter（映射为 `aspect_ratio`；与像素 `size` 冲突时以 `ratio` 为准）和 Agnes（映射为 `extra_body.ratio`）均支持。

> 💡 **`--json` 中的 `@` 也会自动拆分**：当 `--size` 与 `--json` 同时使用时，含 `@` 的组合值会被自动拆分；`--json` 正文中包含 `@` 的 `size` 值同样会被拆分。除此之外，`--json` 的其余内容逐字节原样保留。

```bash
# OpenRouter：档位 + 宽高比
aigc-cli img -P openrouter -m recraft/recraft-v4.1-flash -p prompts/4.txt --size 16:9
aigc-cli img -P openrouter -m <model> -p "a cat" --size 2K@16:9

# Agnes image 2.0：像素尺寸
aigc-cli image --provider agnes --model agnes-image-2.0-flash \
  --size "1024x768" --prompt "一只猫"
```

### `--size` 报错时自动给出建议

不同厂商/模型接受的尺寸写法不同，写错时大多数 API 会返回 400。CLI 检测到「尺寸相关」的失败后，会**自动补一段该 Provider 的 `--size` 建议**，无需先查文档：

```text
Error: OpenRouter image generation failed: API returned status 400: {"error":{"message":"Recraft cannot send resolution \"2K\""}}

  --size hint (OpenRouter):
    aspect ratio (--ratio): 1:1 | 4:3 | 3:4 | 16:9 | 9:16 | auto
    this model declares no resolution tier — pass the ratio alone, e.g. --size 16:9.
    inspect: aigc-cli models --api-base https://openrouter.ai/api/v1 --type image
```

- **OpenRouter**：读取 `GET /v1/images/models` 的 `supported_parameters`，在真实请求前**自动丢弃**该模型未声明的 `size` / `aspect_ratio` / `resolution` / `quality` / `output_format` / `background` 等字段（`-v` 会打印被丢弃的字段）；失败时只列出该模型实际声明的尺寸参数——`aspect_ratio`（`--ratio`）和/或 `resolution`（`--size` / `--resolution`），两者都存在时才建议 `--size <tier>@<ratio>` 组合。`--json` 正文逐字透传，不参与裁剪。
- **其他 Provider**：给出该 Provider 文档化的 `--size` 写法速查（如 APIMart 的 `--resolution 1k/2k/4k`、Agnes 2.1 的 `2K@16:9`、ModelScope 的纯像素）。
- 能力查询是 best-effort（5s 超时），成功结果进程内缓存 24 小时、未找到缓存 5 分钟；查询失败不会阻断请求，只会退回“原样发送 + API 报错”的旧行为。
- **明确非尺寸类的报错不会触发提示**（如内容安全 / 审核拒绝）：只有消息本身看起来与尺寸相关的错误才提示，因此 `content safety policy` 这类报错不会再误导你改 `--size`。

> ⚠️ **Agnes 没有图片上传端点**：本地 `--image-url` 文件（如 `-i photo.png`）会自动转为 base64 Data URI 内嵌，无需公网 URL。

```bash
# Agnes 图生图：本地图片自动转 data URI
aigc-cli image --provider agnes --model agnes-image-2.5-flash \
  --size "1024x768" --image-url photo.png --prompt "一只戴帽子的猫"
```

> ⚠️ **ModelScope 有三个必须注意的点**：
>
> 1. **没有图片上传端点**：本地 `--image-url` 会自动转 base64 Data URI，以 `image_url` 字段提交（单张为字符串，多张为数组）。
> 2. **LoRA 必须走 `loras` 字段，不能把 LoRA 仓库 ID 当 `--model`**。否则 ModelScope 会**静默回退到底模**——不报错，但出图和这个 LoRA 毫无关系。
> 3. **免费队列可能排队很久**：图片异步任务的轮询上限默认 **10 分钟**，超时后任务仍在服务端运行，但 CLI 不再等待。要等更久就调高 `defaults.image.timeout`（例如 `1800`）或临时用 `--timeout 1800`；ModelScope 的任务无法用 `aigc-cli task` 回查（该命令只支持 APIMart 系厂商），超时只能重跑。

### `--json`：原样转发 + 显式参数覆盖

**不带任何参数时，你写什么就发什么。** CLI 不改名、不翻译、不归一化，厂商参数逐字节原样到达 API，因此直接照抄厂商文档的形状即可（对所有 provider 生效）。

当 `--json` 与 CLI 参数同时出现时，只有你**显式指定**的参数会覆盖 body 中对应的键，其余键**原样保留**——包括 CLI 未建模的厂商私有键（如 `loras`、`seed`、`steps` 或任意自定义键）。这样就能把结构化参数放进 JSON 文件，临时只改一个提示词：

```bash
# downloads/prompt.json 里的 prompt 被参数值替换，loras / seed / steps / size 等键全部保留
aigc-cli image --provider modelscope --json downloads/prompt.json --prompt "低角度丝袜广告"
```

> 💡 参数到 JSON 键的映射沿用常规的 flag→字段映射（如 `--output-format` → `output_format`、`--image-url` → `image_urls`）。body 必须是 JSON **对象**；`--json` 支持内联字符串、文件路径或 `-`（stdin），路径文件不存在时明确报 `file not found: <路径>`。

`--json` 也接受 **JSONC**：解析前会剥离 `//` 行注释、`/* */` 块注释和 `}` / `]` 前的尾随逗号，并忽略开头的 UTF-8 BOM。该处理是字符串感知的，字符串里的 `//` 或 `/*`（例如 `"https://host/path"`）原样保留；不含注释的严格 JSON 逐字节不变，因此上面的原样转发保证不受影响。真正发往 API 的 body 是去掉注释后的 JSON。

```jsonc
{
  // 结构化参数可以写注释
  "model": "krea/Krea-2-Turbo",
  "prompt": "低角度丝袜广告",
  "loras": { "yan303145427/krea2-Cc-FY-portrait": 1.0 }, // 尾随逗号也可以
  "size": "1080x1920",
}
```

> 💡 行为类参数永远不写进 body：`--dry-run`、`--preview`、`--provider`、`--api-key`、`--api-base`、`--http-proxy`、`--output`、`--verbose`、`--timeout`、`--config`、`--print-config`，以及 image 专有的 `--edit`、`--mode`、`--decode`、`--save-prompt`、`--compress`。

各 provider 的线上形状不同，`--json` 的原文会发往该 provider 的**真实端点**；你要写对应的原生形状（CLI 不会替你转换）：

| Provider | `--json` 实际请求端点 | 原生字段差异 |
|---|---|---|
| ModelScope | `POST {base}/images/generations`（异步任务） | `loras` / `image_url` |
| APIMart | 异步任务提交 | 不变 |
| OpenRouter | `POST {base}/images` | 参考图用 `input_references` |
| Gemini | `POST {base}/interactions` | 用 `input` / `response_format` |
| Ollama | `POST {ollama 原生 base}/api/generate` | `/api/generate` 形状 |
| ZeekAI（图生图） | `POST {base}/images/edits` | 图片用 `images[].image_url` |
| 通用 OpenAI 兼容（OpenLux / SiliconFlow / AIBaseCamp / Pollinations）与 Agnes | `POST {base}/images/generations` | OpenAI 图像接口形状 |
| OpenAI 原生 / Azure / OfoxAI | `POST {base}/images/generations`（`--json` 逐字转发时不做 multipart 切换） | 传图请用 `-i` flag；`--json` 需自行书写目标形状 |

> 💡 用 `--flag`（`--model` / `--prompt` / `--image-url` 等）时行为不变，CLI 仍按各 provider 做字段映射与适配；JSON 原样保留只针对 `--json` 未涉及的那些键。

> 💡 `--dry-run` 与 `--verbose` 打印的是**真实端点与真实请求体**，可直接用来确认厂商新参数是否已经接通。上传型 provider（如 APIMart）会先打印每个本地参考图的 multipart 上传 curl，再打印生成 curl，图片值用 `<UPLOAD_URL_n>` 占位。

```bash
# 单个 LoRA（ModelScope 文档的字符串形式）+ 固定 seed
aigc-cli image --provider modelscope --json '{
  "model": "krea/Krea-2-Turbo",
  "prompt": "a young woman standing by a bright window, low-angle portrait",
  "loras": "yan303145427/krea2-Cc-FY-portrait",
  "seed": 12345,
  "steps": 30,
  "size": "1104x1472"
}'
```

```bash
# 多个 LoRA（ModelScope 文档的 id→权重 map 形式）
aigc-cli image --provider modelscope --json '{
  "model": "krea/Krea-2-Turbo",
  "prompt": "a young woman standing by a bright window, low-angle portrait",
  "loras": {
    "yan303145427/krea2-Cc-FY-portrait": 1.0,
    "yan303145427/krea2-Cc-Ins-portrait": 1.0
  },
  "seed": 12345,
  "steps": 30,
  "size": "1104x1472"
}'
```

```bash
# 图生图 + LoRA + seed（本地图片路径会自动转 data URI）
aigc-cli image --provider modelscope --json '{
  "model": "krea/Krea-2-Turbo",
  "prompt": "baimo, 3d clay white model, untextured",
  "loras": "LZFlzf10203810/3dbaimo",
  "image_urls": ["photo.jpg"],
  "seed": 12345,
  "steps": 30,
  "size": "1024x768"
}'
```

> 💡 **权重不会被归一化**：写 `{"a": 1.0, "b": 1.0}` 就按 1.0/1.0 发送（ModelScope 接受总和不为 1 的权重，两者都是满强度）。想按 7:3 混合就直接写 `{"a": 0.7, "b": 0.3}`。

> ⚠️ LoRA 的触发词要写进 `prompt`，否则风格/主体不会激活。

> 💡 **验证参数是否真的传到位**：同一条 `--json` 跑两次，两次输出哈希必须一致。若不一致，说明参数被上游忽略了。

> 💡 ModelScope 任务失败时（如内容审核拦截），错误信息取 API 返回的 `errors.message`，会显示具体原因而非笼统的 `unknown error`。

## 参考图怎么发：上传 vs 内嵌 data URI

本地参考图（`--image-url`、`--mask-url`，或 `--json` 里指向本地文件的图片字段）的发送方式取决于 provider：要么先上传到上传端点、再在生成请求里引用返回的 URL，要么直接编码成 `data:image/<mime>;base64,...` 内嵌进请求体。远程 `https://` URL 和数据 URI 一律原样透传，不会被再次编码或上传。

| 处理方式 | Provider | 预览里的图片值 |
|---|---|---|
| 上传（先传文件，再引用 URL） | APIMart | `<UPLOAD_URL_0>`、`<UPLOAD_URL_1>` … |
| 内嵌 data URI（无上传端点） | OpenRouter、Gemini、ModelScope、Zeekai（图生图）、Agnes | `data:image/png;base64,...` |
| 内嵌 data URI（默认 OpenAI 兼容） | OpenLux / SiliconFlow 等通用兼容端点 | `image_urls` 数组里的 `data:image/png;base64,...` |
| multipart 文件上传（`/images/edits`） | OpenAI 原生 / Azure OpenAI / OfoxAI（`ofox.ai`、`ofox.run`、`ofox.io`） | `-F "image=@<本地文件>"`（正文里不出现图片值） |

### 上传型（APIMart）：`--dry-run` 打印上传 curl + 生成 curl

APIMart 不能把本地文件直接塞进生成请求体：CLI 先对**每个本地参考图**发一次 multipart 上传，拿到公网 URL 后再发生成请求。`--dry-run` 如实打印这一串调用：N 个本地图片对应 N 条上传 curl，最后一条是生成 curl，生成 curl 里的图片值就是占位符 `<UPLOAD_URL_n>`。

```bash
aigc-cli image --base-url "https://api.apimart.ai" \
  --prompt "把这张照片改成吉卜力风格" \
  --image-url ./photo.png --dry-run
```

```bash
# 输出（API Key 已脱敏）
curl -X POST https://api.apimart.ai/v1/uploads/images \
  -H "Authorization: Bearer ...xxxx" \
  -F "file=@./photo.png"
curl -X POST https://api.apimart.ai/v1/images/generations \
  -H "Authorization: Bearer ...xxxx" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-image-2-official","prompt":"把这张照片改成吉卜力风格","image_urls":["<UPLOAD_URL_0>"]}'
```

`--dry-run` 只做预览：**不发网络请求，也不会上传**。真实执行时占位符会被上传返回的 URL 替换。远程 URL 不触发上传，直接留在请求体里。`--mode async` 同样会选择这条上传型计划。

> 💡 **`--json` 也会先上传**：`--json` 原文中指向本地文件的图片字段会被替换为占位符，真实执行时再写回上传后的 URL。`--dry-run` 打印的正文保持 `--json` 的原有形状，只是图片值变成了占位符。

### 内嵌型（无上传端点）

这些 provider 直接把本地文件编码成 data URI 内联进请求体，`--dry-run` / `--verbose` 打印的就是每家的真实正文形状：

| Provider | 本地参考图落在 | 预览正文里的形状 |
|---|---|---|
| OpenRouter | `input_references[]` | `{"type":"image_url","image_url":{"url":"data:image/png;base64,..."}}` |
| Gemini | `input[]` | `{"type":"image","data":"<base64>","mime_type":"image/png"}` |
| ModelScope | `image_url` | 单张为字符串、多张为数组，值为 `data:image/png;base64,...` |
| Zeekai（图生图） | `images[].image_url` | `"images":[{"image_url":"data:image/png;base64,..."}]`，正文末尾附一行 `# note:` |
| Agnes | `extra_body.image` | `"extra_body":{"image":["data:image/png;base64,..."]}` |
| 默认 OpenAI 兼容 | `image_urls[]` | `"image_urls":["data:image/png;base64,..."]` |
| OpenAI 原生 / Azure / OfoxAI | `POST /images/edits`（multipart） | `-F "image=@photo.png"` + `-F "model=..."` + `-F "prompt=..."` 等表单字段 |

> 💡 **Gemini 图生图现已可用**：本地或远程参考图都会作为 `input` 里的 image 项发送（本地文件为 `{"type":"image","data":...,"mime_type":...}`，远程 URL 为 `{"type":"image","uri":...}`），不再被丢弃。

> ⚠️ **OpenAI 原生 `/images/generations` 没有图片字段**：普通兼容中转仍把本地参考图编码进 `image_urls` 发送（自包含的 data URI 严格优于发一个本地路径）。但 OpenAI 原生、Azure OpenAI 与 OfoxAI（`ofox.ai` / `ofox.run` / `ofox.io`）的 generations 端点完全不认参考图，CLI 会**按域名自动改走 `POST /images/edits` 的 multipart/form-data 上传**（`-F "image=@file"`），无需任何开关。注意：`--json` 逐字透传时仍走 `/images/generations` 的 JSON 路径（原样转发优先），此时请自行书写 edits 形状或改用 flag 方式传图。

### 模式自动检测规则

| base_url 包含 | 模式 | 说明 |
|---|---|---|
| `apimart.ai` / `apib.ai` / `aiuxu.com` / `aishuch.com` | async | APIMart 异步任务 |
| `openai.com` / `openrouter.ai` 或其他 | sync | OpenAI 兼容同步 |
| `localhost` / `127.0.0.1` / `::1` | sync | 本地模型（自动豁免 API Key 检查） |

可通过 `aigc-cli image --mode sync|async` 强制指定。

> 💡 带 `--image-url` 且 provider 是 OpenAI 家族域名（`openai.com` / `openai.azure.com` / `ofox.ai` / `ofox.run` / `ofox.io`）时，仍属 sync 模式，但会改走 `POST /images/edits` 的 multipart 上传，见下文。

```bash
# 强制异步（即使连的是 OpenAI 兼容中转）
aigc-cli image --mode async --prompt "..."

# 强制同步（即使连的是 APIMart）
aigc-cli image --mode sync --prompt "..."
```

### 透明背景（OpenAI gpt-image-1）

`--background transparent` 生成带 alpha 通道的透明背景图片，输出格式必须为 `png` 或 `webp`（`jpeg` 不支持透明）：

```bash
# OpenAI gpt-image-1 透明背景
aigc-cli image --model "gpt-image-1" \
  --prompt "a logo for a coffee brand, isolated subject" \
  --background transparent --output-format png
```

> ⚠️ dall-e-2/3 不支持 `--background` 参数。

## 本地生成

aigc-cli 支持连接本地运行的图片生成服务（Ollama / LocalAI 等），无需 API Key。aigc-cli 会自动检测 localhost 地址并跳过 Authorization 头。

### Ollama

Ollama 从 v0.5.0+ 开始实验性地支持 `/v1/images/generations` 端点：

```bash
# 先 pull 图片生成模型
ollama pull x/z-image-turbo           # 6B, Apache 2.0
ollama pull x/flux2-klein:4b          # 4B, 商业友好
ollama pull x/flux2-klein:9b          # 9B, FLUX 非商业许可

# 文生图
aigc-cli image --api-base "http://localhost:11434" \
  --model "x/z-image-turbo" \
  --prompt "A cute robot learning to paint"
```

> ⚠️ Ollama 仅支持 `response_format=b64_json` 格式，不支持 URL 格式。aigc-cli 会自动处理 base64 解码保存。

### LocalAI

LocalAI 也支持图片生成（多后端），与 aigc-cli 无缝对接：

```bash
# Docker 启动
docker run -p 8080:8080 localai/localai:latest

# 文生图
aigc-cli image --api-base "http://localhost:8080/v1" \
  --model "stabilityai/sd-turbo" \
  --prompt "a cat"
```

## 同步模式（OpenAI / OpenRouter）

图片直接返回，无需等待轮询，下载到当前目录：

```bash
aigc-cli image --base-url "https://openrouter.ai/api/v1" \
  --model "openai/dall-e-3" \
  --prompt "A cute cat" \
  -n 2 \
  --style vivid

# 输出示例：
# Created: 1712345678
# Image 1: https://.../image1.png
#   Revised prompt: A cute cat in a vibrant style
# Saved: image_sync_1712345678_0.png
```

## JSON 输入

直接传入完整请求 JSON，绕过 CLI 参数解析。适合底层调试、脚本化调用和 CI/CD，所有参数在一个文件里管理：

```bash
# 使用项目提供的示例文件
aigc-cli image --json docs/zh/examples/image.json

# 自定义 JSON 文件
aigc-cli image --json request.json

# JSON 字符串（适合调试/快速验证）
aigc-cli image --json '{"prompt":"a red fox","n":4}'

# 从 stdin
cat request.json | aigc-cli image --json -
```

`docs/zh/examples/image.json` 提供了完整示例：

```json
{
  "model": "gpt-image-2-official",
  "prompt": "A serene mountain lake at sunrise, photorealistic",
  "size": "3:1",
  "resolution": "1k",
  "quality": "low",
  "output_format": "jpeg",
  "output_compression": 85,
  "n": 1
}
```

JSON 输入优先级高于 CLI 参数（参考[优先级规则](installation.md#优先级规则)），适合脚本化调用和 CI/CD 集成。

## 参考图生图（image-to-image，APIMart）

参考已有图片进行融合或编辑，支持本地文件（自动上传）和远程 URL：

```bash
# 本地文件（自动上传到 APIMart）
aigc-cli image \
  --prompt "把这张照片改成吉卜力风格" \
  --image-url ./my-photo.jpg

# 远程 URL
aigc-cli image \
  --prompt "融合两张参考图，保留主要轮廓" \
  --image-url "https://example.com/img1.png" \
  --image-url "https://example.com/img2.png"
```

> 💡 上传细节、`--dry-run` 输出，以及各 provider 内嵌 data URI 的正文形状，见上文《参考图怎么发：上传 vs 内嵌 data URI》。

## 在 /images/edits 型中转上做图生图（ZeekAI 自动识别，无需配置）

ZeekAI（`zeekai.cc`）在 `/images/generations` 上不接受 `image_urls`（会返回 400），而是提供 `POST /images/edits`，请求体形如 `{"model","prompt","size","images":[{"image_url":"..."}]}`。aigc-cli **自动识别 ZeekAI 域名并切换到该协议，无需任何配置或开关**：

```bash
# 本地文件会自动编码为 data:image/png;base64,... 内联进 images[].image_url
aigc-cli image --provider zeekai -i photo.png -p "把背景换成星空"
```

该协议目前不支持 `--mask-url`（会明确报错）。未检测到 ZeekAI 时行为不变，仍走默认的顶层 `image_urls` + `/images/generations`。

## 在 OpenAI 家族端点上做图生图（自动走 `/images/edits` multipart）

OpenAI 原生、Azure OpenAI 以及 OfoxAI（`api.ofox.ai` / `api.ofox.run` / `api.ofox.io`）的 `POST /images/generations` **没有参考图字段**——把 `image_urls` 发过去会被静默忽略，只按 prompt 出图（这正是「输入一张图、输出却完全无关」的原因）。这些端点只支持 `POST /images/edits`，且必须是 **multipart/form-data**（`-F "image=@file"`，不是 JSON）。

aigc-cli **按域名自动识别并切换到 multipart edits，无需任何配置或开关**：

```bash
# OfoxAI：本地文件作为 image 文件部件上传，model/prompt/size/quality 作为表单字段
aigc-cli image -P ofox -m openai/gpt-image-2.5-sunburst \
  -i photo.png -p "像3岁小朋友的思考方式用蜡笔重新绘制" --dry-run
```

```bash
# 输出（API Key 已脱敏）：注意是 /images/edits + -F 文件上传，而非 JSON 的 image_urls
curl -X POST https://api.ofox.ai/v1/images/edits \
  -H "Authorization: Bearer ...xxxx" \
  -F "model=openai/gpt-image-2.5-sunburst" \
  -F "prompt=像3岁小朋友的思考方式用蜡笔重新绘制" \
  -F "size=1024x768" \
  -F "quality=auto" \
  -F "output_format=png" \
  -F "image=@photo.png"
```

远程 URL、data URI 或裸 base64 也会在发送前被下载/解码为文件部件，因此 `-i https://.../a.png` 同样可用。该路径同样支持 `--mask-url`（作为 `mask` 文件部件）。纯文生图（不带 `--image-url`）仍走 `/images/generations` 同步路径。

> 💡 **OfoxAI 会自动附带 `X-OfoxAI-Provider-Type: openai`**：ofox 的 `openai/gpt-image-*` 由 `azure_foundry`（审核更严）与 `openai`（更宽松）两家承载，不 pin 时按权重分流，可能落到 azure_foundry，把正常 prompt 误判成「content safety policy」拒绝。edits 是 multipart、无法用 `extra_body`，只能用请求头 pin，CLI 已自动加上（`--dry-run` 可见）。

> 💡 **`--edit` 强制编辑协议**：不想依赖域名自动识别时，用 `--edit -i ... -p ...` 强制走编辑协议——OpenAI 家族 → multipart `/images/edits`；ZeekAI → JSON edits；APIMart → Grok 异步。**配合 `--edit` 时，`--json` 对象的键值会被映射为 multipart 表单字段**（文件仍用 `-i`），可用来传厂商私有字段（如 `input_fidelity`）；单独的 `--json`（不带 `--edit`）仍是逐字透传、走 `/images/generations`。

> ⚠️ 判定按域名进行：只有上述 OpenAI 家族域名会自动切换。若你用的是其它同样只认 multipart edits 的中转，请提 issue 补充域名；接受顶层 `image_urls` 的兼容中转行为不变。

## 图像转 SVG（--svg）

`--svg` 模式把 `--image-url` 输入交给 image-to-SVG 模型（如百度千帆的 `unlimited-svg`），按 Chat Completions 协议调用并生成 `.svg` 文件：

```bash
aigc-cli image --svg --image-url image.png -P baidu -m unlimited-svg
# → image.svg（输出到全局 -o 目录，默认当前目录）

aigc-cli image --svg --image-url image.png -P baidu -m unlimited-svg \
  --temperature 0 --max-output 30000 --preview
```

配置要求：

```yaml
providers:
  baidu:
    type: openai
    api_key: "bce-v3/..."            # 千帆 API Key（Bearer）
    base_url: "https://qianfan.baidubce.com/v2"
```

- 需要显式指定 provider 和模型（`-P baidu -m unlimited-svg`）；`--svg` 不读取 `defaults.image.provider/model`，避免误用文生图模型。
- 输出文件按第一个输入自动命名：本地 `image.png` / URL `.../a.png?token=x` → `<输出目录>/image.svg`、`a.svg`；无可用文件名时用 `output.svg`。
- 支持本地图片路径、HTTP(S) URL 和 `data:image/...` data URI；可传多个 `--image-url`，CLI 会全部放进同一次请求，由模型/厂商决定是否支持。
- 请求固定使用提示词 `<image> SVG:`；`--temperature` 传给请求（默认 0.5），`--max-output` 对应 `max_tokens`（默认 30000，上限 32768）。
- 内部使用流式返回，默认超时 5001 秒；`--timeout` 可覆盖。
- 响应中的 `<svg>...</svg>` 会被提取并校验 XML 良构；缺少 `xmlns` 时自动补全。`finish_reason != stop` 或 SVG 不完整会给出明确报错。
- `--preview` 使用系统默认程序打开生成的 SVG。
- `--edit` / `--decode` / `--compress` / `--prompt` / `--mask-url` / `--json` / `--inject-json` / `--output-format` 不能与 `--svg` 同时使用；会直接报错。
- `--dry-run` 打印等价的 Chat Completions curl。

## 解码模式（--decode）

`--decode` 把 base64 文本文件（data URI 或裸 base64）解码为内联 data URI 后再发送请求——**provider 无关**，适用于任意 OpenAI 兼容 API（真实图片文件与远程 URL 原样透传，走既有上传路径）。不带 `--prompt` 时**纯本地运行**——解码/转换文件并保存到输出目录，不调用 API：

```bash
# 把 base64 文本文件解码为真实图片（本地，不调 API）
aigc-cli image --decode --image-url image.txt

# 解码的同时转换格式
aigc-cli image --decode --output-format png --image-url image.txt

# 转换真实图片的格式（jpg → png）
aigc-cli image --decode --output-format png --image-url photo.jpg

# 参考图解码（edit 模式）
aigc-cli image --edit --decode --image-url image.txt --prompt "改成电影感"

# 任意 provider 下均可使用（自动转为内联 data URI）
aigc-cli image --decode --image-url image.txt --prompt "保持这个风格"
```

支持的目标格式：`png`、`jpg`/`jpeg`、`webp`、`avif`、`jxl`（通过 `--output-format` 指定）。也支持文本格式：
- `base64` — 纯 base64 文本（无前缀，`base64 -d` 可还原图片）
- `datauri` — data URI（`data:<mime>;base64,...`），可直接贴进 markdown/HTML/API

```bash
# 图片转纯 base64 文本
aigc-cli image --decode --output-format base64 --image-url photo.jpg

# 图片转 data URI（与 image.txt 同形态）
aigc-cli image --decode --output-format datauri --image-url photo.jpg
```

纯解码模式（不带 `--output-format`）保留 data URI MIME 或魔数检测出的原始格式。

## 图片编辑（--edit）

`--edit` 强制使用 provider 的图片编辑协议：基于已有图片 + 文本描述做编辑替换（背景替换、风格迁移等）。协议按 provider 选择：

| Provider | `--edit` 走的协议 |
|---|---|
| APIMart | Grok Imagine 1.5 Edit（异步任务），默认模型 `grok-imagine-1.5-edit-apimart` |
| OpenAI 家族（原生 OpenAI / Azure / OfoxAI） | multipart `POST /images/edits`（同样按域名自动识别，`--edit` 用于在不依赖域名识别时强制） |
| ZeekAI | JSON `POST /images/edits` |

下面以 APIMart 的 Grok Imagine 1.5 Edit 为例：

```bash
# 背景替换
aigc-cli image --edit \
  --prompt "把背景换成星空，保留主体" \
  --image-url ./photo.jpg

# 风格迁移
aigc-cli image --edit \
  --prompt "转换成赛博朋克风格" \
  --image-url ./img.png \
  -n 2

# 指定模型（不写默认 grok-imagine-1.5-edit-apimart）
aigc-cli image --edit \
  --model "grok-imagine-1.5-edit-apimart" \
  --prompt "Change the background to a starry sky" \
  --image-url "https://example.com/img.png"
```

### edit 模式说明

| 规则 | 说明 |
|---|---|
| `--edit` 开关 | 不带则走普通文生图/图生图流程（OpenAI 家族仍会按域名自动走 multipart edits） |
| `--image-url` | **必填**，至少 1 张源图 |
| `--model` | APIMart 下不指定则默认 `grok-imagine-1.5-edit-apimart` |
| `--number` / `-n` | 1-10（普通模式 1-4） |
| 模式 | APIMart：**强制异步**；OpenAI 家族：multipart 同步 |
| size/quality 等 | APIMart 编辑模式下不适用，自动跳过 |
| `--json` | 单独用=逐字透传走 generations；配合 `--edit` 时键值映射为 multipart 表单字段（文件用 `-i`） |

## Inpainting（蒙版替换，APIMart）

提供原图和蒙版，替换指定区域：

```bash
# 本地文件自动上传
aigc-cli image \
  --prompt "把背景换成沙漠日落" \
  --image-url ./photo.png \
  --mask-url ./mask.png

# 远程 URL
aigc-cli image \
  --prompt "Replace background with desert sunset" \
  --image-url "https://example.com/photo.png" \
  --mask-url "https://example.com/mask.png"
```

> `--image-url` 和 `--mask-url` 仅在 APIMart 异步模式下可用。

## 最经济配置（APIMart）

参考 [APIMart 定价](https://apimart.ai/pricing)，`gpt-image-2-official` 最低 **$0.00144/张**：

```bash
aigc-cli image --prompt "..." \
  --size "3:1" \
  --resolution "1k" \
  --quality "low"
```

或写入 `~/.config/aigc-cli/config.yaml` 作为默认值。

## 输出格式建议

| 格式 | 适用场景 |
|---|---|
| PNG | 需要透明背景、后续编辑、对画质要求高 |
| JPEG | 日常使用、社交媒体分享、网页展示 |
| WebP | 网页使用、需要小文件体积、支持透明 |
| GIF | 需要循环动图（GPT Image 2.6+，见下节） |

## GIF 动图输出（GPT Image 2.6+）

Images 2.6 起，`POST /v1/images/generations` 支持 `output_format=gif`。CLI 已原生支持
`--output-format gif`、`--frame-count`、`--frame-duration-ms`（以及新的 `--complexity`），
不再需要用 `--inject-json` 拼参数：

```bash
aigc-cli image -P ofox -m openai/gpt-image-2.6-flare \
  -p "a tiny red ball bouncing on white, seamless loop" \
  --output-format gif --frame-count 9 --frame-duration-ms 200 --size auto
```

- 默认值：`frame_count=9`、`frame_duration_ms=200`（合计 1.8 秒）；范围分别为 2-64 和 20-2000。
- 不指定 `--size` 时 GIF 自动使用 `auto`（静图默认是 `1:1` 宽高比）；也可显式传 `512x512` 等多 16 倍数尺寸。
- GIF 只支持文生图；`/images/edits` 不支持 GIF，带 `--image-url` 自动走 edits 时会直接报错。
- GIF 不支持 `--output-compression`；`--background transparent` 也不适用于 GIF。
- `--frame-count` / `--frame-duration-ms` 必须与 `--output-format gif` 同时使用。
- 模型限制：`gpt-image-2.6` 及以上才支持；`gpt-image-2.5`、`gpt-image-2` 等旧版会给出明确报错。
  非 `gpt-image` 系列模型不做拦截，交由服务端判断。
- 保存时会按 GIF 魔数自动写成 `.gif`（无需额外转换）。

厂商兼容性（2026-11 实测）：

| Provider | GIF 输出 | 帧参数 |
|---|---|---|
| OpenAI 原生 / Azure OpenAI | ✅ | ✅ |
| OfoxAI（`ofox.ai` / `ofox.run` / `ofox.io`） | ✅ | ❌ 会被忽略，始终返回默认 9 帧 × 200ms |
| OpenRouter | ❌ 其 Image API 的 `output_format` 仅接受 `png`/`jpeg`/`webp`/`svg`，CLI 在发送前即报错 | ❌ 未声明 `frame_count`/`frame_duration_ms` |
| APIMart / Gemini / ModelScope / Agnes 等 | ❌（走各自协议，不转发 GIF 参数） | ❌ |

> OpenRouter 的 `--json` 逐字透传仍会原样发送；如果 OpenRouter 后续开放 GIF，可优先用 `--json` 验证。

## 超时处理

图片生成可能因模型响应慢或网络问题超时。处理方式取决于 provider：

**同步模式（OpenAI / OpenRouter / 第三方中转）**
- 默认超时 180 秒
- 超时后无法恢复，需要重新生成
- 可通过 `--timeout` 增加超时时间：
  ```bash
  aigc-cli image --prompt "..." --timeout 300
  ```
- 或在配置文件中设置：`timeout: 300`

**异步模式（APIMart / ModelScope 等）**
- 轮询上限默认 **10 分钟**，可用 `defaults.image.timeout`（如 `1800`）或临时 `--timeout 1800` 调整；全局 `timeout` 不约束轮询
- 超时后任务仍在后端运行，不会丢失
- 使用 `task` 命令查询结果：
  ```bash
  aigc-cli task <task-id>
  ```
- 任务完成时会自动下载结果

**建议**：如果频繁超时，优先考虑增加 `--timeout`；需要可恢复能力则使用 APIMart 异步模式。

## 本地压缩（--compress）

`--compress` 支持两种模式：**生成后自动压缩** 和 **纯本地压缩**（不走 API）。

> **编码器**：JPEG/WebP/AVIF/JXL 编码基于 wasm codec（jpegli / libwebp / libavif / libjxl），
> 相比标准库同质量体积更小；其中 AVIF / JXL 为高压缩率格式，对 AI 生成的
> 干净图像通常可比 JPEG 再小 40-60%。PNG 保持标准库无损编码。

### 路径 1：生成后自动压缩

图片生成完成后自动对结果进行压缩：

```bash
# 生成 JPEG，目标文件大小 500KB
aigc-cli image --prompt "猫" --compress 500KB -f jpg

# 生成 WebP，固定 quality 85
aigc-cli image --prompt "猫" --compress 85% -f webp

# 生成 AVIF（高压缩率），目标文件大小 500KB
aigc-cli image --prompt "猫" --compress 500KB -f avif

# 生成 JPEG-XL，固定 quality 75
aigc-cli image --prompt "猫" --compress 75% -f jxl

# 使用 YAML 配置默认值
# defaults:
#   image:
#     compress: 500KB
#     output_format: jpg
```

压缩结果示例输出：
```
  Compress image_1712345678_0.png: 2.3MB → 489.2KB (79% saved)
```

### 路径 2：纯本地压缩

无 `--prompt`、无 API 调用，直接压缩本地已有图片：

```bash
# 单张压缩，目标 256KB
aigc-cli image --compress 256KB -i photo.png

# 批量压缩多张 + 转 JPEG
aigc-cli image --compress 500KB -f jpg -i a.png -i b.png -i c.webp
```

纯本地模式下 `--image-url` 只接受本地文件路径，URL 会被跳过并给出警告。

### 参数值格式

| 格式 | 示例 | 行为 |
|---|---|---|
| `800KB` / `800kb` | `--compress 800KB` | 目标文件大小 800KB，自动选最高 quality |
| `2MB` / `2mb` | `--compress 2MB` | 目标文件大小 2MB |
| `85%` | `--compress 85%` | 固定 quality=85 编码 |

**自动 quality 推导**（指定目标大小时）：
1. 搜索范围 quality [50, 95]
2. 二分搜索（约 6 轮），每轮用 mid quality 试编码
3. 返回满足 ≤ target 的最高 quality
4. 若 quality=50 仍超 target，降 quality=30 尽力

### 边界情况

| 场景 | 行为 |
|---|---|
| 压缩后反比原图大 | 跳过，提示不处理 |
| 原图已 ≤ target | 跳过，提示已达标 |
| PNG + `-f jpg` | 正常执行（透明度丢失） |
| `--compress 800KB -f png` | PNG 无损，跳过（提示不支持有损压缩） |
| URL 作为 `-i` 输入（纯本地模式） | 跳过 URL，提示只接受本地文件 |
| 用 quality=5 仍超 target | 用 quality=5 输出，警告未达标 |

## 已知问题

### `grok-imagine` 模型 `--output-format base64` 返回异常

APIMart 上的 grok 模型在 `--output-format base64` 时会返回两个 URL：

```
URL[0]: "data:image/png;base64"        ← 空的数据 URI 前缀（无实际数据）
URL[1]: "/9j/4QhoRXhpZgA..."           ← 实际的图片 base64 数据
```

CLI 目前会把这个情况当成两个独立链接处理，可能都下载失败。如果遇到这种情况：

```bash
# 1. 找到目录下生成的 .txt 文件
ls -la *.txt

# 2. 第二个 .txt 就是完整的图片 base64，直接解码
base64 -d image_task_xxx_0_1.txt > output.png
```

推荐使用默认的 `--output-format url` 避免此问题。
