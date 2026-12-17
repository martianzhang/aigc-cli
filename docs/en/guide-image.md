# Image Generation

Use `aigc-cli image` (alias `img`) to generate images.

## Basic Usage

```bash
# Simple prompt
aigc-cli image --prompt "a cat under the stars"

# With model and size
aigc-cli image --model "dall-e-3" --size "1024x1024" --prompt "a cat"
```

## 360° Panoramas (equirectangular)

A panorama model returns one **2:1 equirectangular** image per request: the left and right edges wrap seamlessly, the poles meet at the top and bottom centre, and the result works directly as a skybox, a VR backdrop, or the first stage of a 3D world pipeline.

| Provider | Model | Notes |
|---|---|---|
| OpenRouter | `tencent/hy-world-2.1-panorama` | Tencent HY-World 2.1, ~$0.77 per panorama; prompts are capped at 600 characters, one image per request |
| Tencent Cloud TokenHub | `hy-world2-panorama` | Native synchronous API; also supports image-to-panorama via `--image-url` and returns the super-resolution PNG URL |

```bash
# OpenRouter (zero config: the CLI drops size/quality/output_format the model does not declare)
aigc-cli img -P openrouter -m tencent/hy-world-2.1-panorama \
  -p "equirectangular 360 panorama, a quiet lakeside at sunrise, snow-capped mountains, morning mist" \
  -o ./pano

# Tencent Cloud TokenHub (needs a TokenHub API key)
aigc-cli img -P tencent -m hy-world2-panorama \
  -p "equirectangular 360 panorama, a modern art museum interior, soft natural light" \
  -o ./pano

# Image-to-panorama: TokenHub accepts public URLs only (local files / data URIs are rejected)
aigc-cli img -P tencent -m hy-world2-panorama \
  -p "extend this photo into a full 360 panorama" \
  -i https://example.com/room.jpg -o ./pano
```

> 💡 **OpenRouter parameter filtering**: each model declares a different `supported_parameters` set. Before sending, the CLI reads `GET /v1/images/models` and drops any `size` / `aspect_ratio` / `resolution` / `quality` / `output_format` / `background` field the model does not declare (`-v` prints what was dropped). HY-World declares only `n`, so a configured default `size` no longer breaks the request. A verbatim `--json` body is still forwarded untouched and is never filtered.

> ⚠️ **Response size**: panoramas are usually 4K/8K, so the base64 payload easily exceeds the 32 MiB text-API cap. Image generation reads up to **256 MiB**; raise it with `AIGC_CLI_IMAGE_MAX_BODY_MB=512`. If the cap is still hit, the error says the image may already have been generated and billed — raise the limit and retry instead of resubmitting blindly.

> `providers` entry for Tencent TokenHub:
>
> ```yaml
> providers:
>   tencent:
>     type: tencent
>     api_key: "your-tokenhub-key"
>     # base_url is optional: type: tencent defaults to https://tokenhub-intl.tencentcloudmaas.com
> ```

Other panorama models (HY-Pano 2.0, DiT360, Qwen 360 Diffusion, Skybox AI, …) are self-hosted or use private protocols, so the CLI does not integrate them. Run their own inference code / ComfyUI, or reach a compatible relay with `--json`.

## Parameters

| Parameter | Description | Default |
|---|---|---|
| `--prompt` / `-p` | Image description prompt | required |
| `--model` / `-m` | Model name | `gpt-image-2-official` (APIMart) |
| `--size` | Image size: aspect ratio (`16:9`), pixels (`1024x1024`), tier (`2K`), or compound (`2K@16:9`) | varies by model |
| `--output-format` / `-f` | Output format: `png`, `jpeg`, `webp` (plus `gif` on GPT Image 2.6+) | `png` |
| `--number` / `-n` | Number of images to generate (1-4); the legacy `--n` spelling still works | 1 |
| `--preview` | Show the result inline in the terminal (iTerm2/Kitty/Sixel and a real terminal on stdout), otherwise open it with the system viewer. The payload is downscaled and capped at 512 KB; `--no-inline-preview` or `AIGC_CLI_NO_INLINE_PREVIEW=1` always uses the system viewer (see [Preview](guide-preview.md)) | off |
| `--svg` | Image-to-SVG mode: send `--image-url` input(s) to an image-to-SVG model (e.g. Unlimited-SVG); writes `<input stem>.svg` | off |
| `--temperature` | SVG mode: sampling temperature 0-1 (0-0.3 for CAD/diagrams, 0.5-0.8 for photos) | 0.5 |
| `--max-output` | SVG mode: maximum output tokens | 30000 (max 32768) |

### Provider-specific parameters

Flags marked with a provider below only take effect on that provider. Anything else a
vendor accepts (for example `style_preset` or `seed`) belongs in `--inject-json`; it is
merged into the request body instead of becoming another CLI flag.

| Flag | Providers |
|---|---|
| `--style` | OpenAI |
| `--resolution`, `--moderation`, `--output-compression`, `--mask-url` | APIMart |
| `--background` | OpenAI / OpenRouter / APIMart |
| `--response-format` | OpenAI / OpenRouter / Agnes |
| `--ratio` | Agnes 2.1+ / OpenRouter |
| `--complexity`, `--frame-count`, `--frame-duration-ms` | OpenAI family (GPT Image 2.6+) |

The `--size` flag accepts four forms: `<ratio>` (e.g. `16:9`), `<pixels>` (e.g. `1024x1024`), `<tier>` (e.g. `2K`), and the new compound `<tier>@<ratio>` (e.g. `2K@16:9`). The part before `@` is the resolution tier and the part after is the aspect ratio. The CLI splits it into `size` + `ratio`; anything without `@` is unchanged.

| Provider | Accepted `--size` values | Notes |
|---|---|---|
| OpenAI / generic OpenAI-compatible | `16:9`, `1024x1024` | single value: ratio or pixels |
| OpenRouter | `16:9`, `1024x1024`, `2K`, `2K@16:9` | compound maps to `size` + `aspect_ratio`; the CLI automatically drops fields the model does not declare in `supported_parameters`. Example: Recraft V4.1 only declares `aspect_ratio` (1:1/4:3/3:4/16:9/9:16/auto), so `--size 2K` is dropped — use `--size 16:9` (ratio only) when you want an aspect ratio |
| Tencent TokenHub | ignored | the native panorama API accepts only `model` / `prompt` / `images` and always returns a 2:1 panorama, so `--size` and friends are never sent |
| Agnes image 2.0 | `1024x768` (pixels) | 2.0 needs pixel dimensions; see the [Agnes Image docs](https://agnes-ai.com/zh-Hans/docs/agnes-image-20-flash) |
| Agnes image 2.1 Flash | `2K@16:9` (or `--size 2K --ratio 16:9`) | 2.1 supports tiered sizing: tier + ratio |
| ModelScope | `1024x768` (pixels) | pixels only |
| APIMart | `16:9`, `1024x1024` (+ `--resolution 1k/2k/4k`) | the tier goes through `--resolution` |
| Gemini | `1024x1024` (pixels), `16:9` (ratio), `2K` (tier), `2K@16:9` (compound) | maps to `aspect_ratio` + `image_size`; supported ratios are `1:1`, `1:4`, `1:8`, `2:3`, `3:2`, `3:4`, `4:1`, `4:3`, `4:5`, `5:4`, `8:1`, `9:16`, `16:9`, `21:9` |

`--ratio` is an alternative to the `@` suffix and is honored by OpenRouter (mapped to `aspect_ratio`; a ratio overrides a conflicting pixel `size`) and Agnes (mapped to `extra_body.ratio`).

> 💡 **When `--size` is combined with `--json`, the compound form is split automatically.** A `size` value containing `@` inside a `--json` body is also split. Everything else in a verbatim `--json` body stays byte-for-byte untouched.

```bash
# OpenRouter: tier + aspect ratio
aigc-cli img -P openrouter -m recraft/recraft-v4.1-flash -p prompts/4.txt --size 16:9
aigc-cli img -P openrouter -m <model> -p "a cat" --size 2K@16:9

# Agnes image 2.0: pixel dimensions
aigc-cli image --provider agnes --model agnes-image-2.0-flash \
  --size "1024x768" --prompt "a cat"
```

### Automatic `--size` guidance on failure

Accepted size syntax differs per vendor and per model, and a wrong value usually returns HTTP 400. When a failure looks size-related, the CLI **appends a provider-specific `--size` hint automatically**, so you do not have to look it up first:

```text
Error: OpenRouter image generation failed: API returned status 400: {"error":{"message":"Recraft cannot send resolution \"2K\""}}

  --size hint (OpenRouter):
    aspect ratio (--ratio): 1:1 | 4:3 | 3:4 | 16:9 | 9:16 | auto
    this model declares no resolution tier — pass the ratio alone, e.g. --size 16:9.
    inspect: aigc-cli models --api-base https://openrouter.ai/api/v1 --type image
```

- **OpenRouter**: reads `supported_parameters` from `GET /v1/images/models` and, before sending, **drops** every `size` / `aspect_ratio` / `resolution` / `quality` / `output_format` / `background` field the model does not declare (`-v` prints what was dropped). On failure it lists only the declared size parameters — `aspect_ratio` (`--ratio`) and/or `resolution` (`--size` / `--resolution`) — and suggests `--size <tier>@<ratio>` only when both exist. A verbatim `--json` body is never filtered.
- **Other providers**: prints that provider's documented `--size` cheat sheet (e.g. APIMart's `--resolution 1k/2k/4k`, Agnes 2.1's `2K@16:9`, ModelScope's pixels-only).
- Capability lookup is best-effort (5s timeout). A successful result is cached in-process for 24 hours and a miss for 5 minutes; an unavailable discovery endpoint never blocks the request and simply falls back to sending the body unchanged.
- The hint is **suppressed for clearly non-size failures** (e.g. a content-safety / moderation rejection). Only errors whose message actually looks size-related trigger it, so a `content safety policy` error never suggests changing `--size`.

> **Note:** Agnes has no image upload endpoint; local `--image-url` files are automatically converted to base64 Data URIs and embedded directly — no public URL needed.

```bash
# Agnes image-to-image: local file auto-converted to a data URI
aigc-cli image --provider agnes --model agnes-image-2.5-flash \
  --size "1024x768" --image-url photo.png --prompt "a cat wearing a hat"
```

> **Note:** ModelScope has three gotchas:
>
> 1. **No image upload endpoint.** Local `--image-url` files are converted to base64 Data URIs and sent in the `image_url` field (a string for one input, an array for several).
> 2. **LoRAs must go in the `loras` field — never pass a LoRA repo ID as `--model`.** Doing so makes ModelScope **silently fall back to the base checkpoint**: no error, but the output has nothing to do with that LoRA.
> 3. **The free queue can be slow.** Image task polling gives up after **10 minutes** by default; the job keeps running server-side but the CLI stops waiting. Raise `defaults.image.timeout` (e.g. `1800`) or pass `--timeout 1800`. ModelScope tasks cannot be re-queried with `aigc-cli task` (that command only supports APIMart-family vendors), so a timeout means re-running.

### `--json` is forwarded verbatim

**What you write is what gets sent** — as long as no flags accompany `--json`. The CLI does not rename, translate, or normalize anything, so vendor parameters reach the API exactly as documented. This applies to every provider — write the provider's own shape:

When you do combine `--json` with CLI flags, only the flags you explicitly set override the matching JSON key; every key you did not touch (including vendor-only fields such as `loras`, `seed`, `steps`, or any custom key) is preserved exactly. With `--json` and no flags, the body is sent byte-for-byte unchanged.

> 💡 **JSONC is accepted.** `//` line comments, `/* */` block comments, trailing commas, and a leading UTF-8 BOM are stripped before parsing. The stripping is string-literal aware, so a `//` inside a value such as `"https://host/path"` is preserved, and a comment-free strict JSON body is unchanged byte-for-byte.

```jsonc
{
  // structural params can be commented
  "model": "krea/Krea-2-Turbo",
  "prompt": "a low-angle legwear ad",
  "loras": { "yan303145427/krea2-Cc-FY-portrait": 1.0 },
  "size": "1080x1920", // trailing comma is fine
}
```

Each provider's wire shape differs, so a verbatim `--json` body must match that provider's native shape (the CLI will not translate it). The body is sent to that provider's real endpoint:

| Provider | Actual `--json` endpoint | Native shape notes |
|---|---|---|
| ModelScope | `POST {base}/images/generations` (async task) | `loras` / `image_url` |
| APIMart | async task submit | unchanged |
| OpenRouter | `POST {base}/images` | reference images use `input_references` |
| Gemini | `POST {base}/interactions` | uses `input` / `response_format` |
| Ollama | `POST {ollama-native-base}/api/generate` | `/api/generate` body |
| ZeekAI (image-to-image) | `POST {base}/images/edits` | images use `images[].image_url` |
| Generic OpenAI-compatible (OpenLux / SiliconFlow / AIBaseCamp / Pollinations) and Agnes | `POST {base}/images/generations` | OpenAI images shape |
| Native OpenAI / Azure / OfoxAI | `POST {base}/images/generations` (`--json` verbatim passthrough does not switch to multipart) | Pass images with `-i`; write the target shape yourself under `--json` |

> 💡 The flag path (`--model` / `--prompt` / `--image-url` …) is unchanged — the CLI still maps and adapts fields per provider. Verbatim passthrough applies to `--json` only.

> 💡 `--dry-run` and `--verbose` print the **real endpoint and real request body**, so you can use them to confirm whether a new vendor parameter is actually wired through. For upload-based providers (such as APIMart), the preview prints one multipart upload curl per local reference image, then the generation curl with `<UPLOAD_URL_n>` placeholders.

```bash
# single LoRA (ModelScope's documented string form) + fixed seed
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
# multiple LoRAs (ModelScope's documented id->weight map form)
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
# image-to-image + LoRA + seed (local image paths become data URIs)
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

> 💡 **Weights are not normalized.** `{"a": 1.0, "b": 1.0}` is sent as 1.0/1.0 — ModelScope accepts weights that do not sum to 1, so both run at full strength. For a 7:3 blend, write `{"a": 0.7, "b": 0.3}`.

> ⚠️ A LoRA's trigger word belongs in `prompt`; without it the style or subject will not activate.

> 💡 **To check whether a parameter really reached the API:** run the same `--json` twice — the output hashes must match. If they differ, the parameter was dropped upstream.

> 💡 When a ModelScope task fails (e.g. blocked by content moderation), the error is read from the API's `errors.message`, so you see the specific reason instead of a generic `unknown error`.

### Overriding `--json` Keys with Flags

Flags and `--json` compose: each flag you explicitly set wins over the matching key, everything else in the body stays untouched. This is handy when the JSON file holds the stable structural params (LoRAs, seed, steps, size) and the prompt varies per run.

```bash
# JSON holds the structural params; the prompt comes from a separate flag
aigc-cli image --provider modelscope --json downloads/prompt.json --prompt "a low-angle legwear ad"
```

In this example the JSON's `prompt` is replaced by the flag value, while `loras`, `seed`, `steps`, and `size` from the JSON are preserved exactly. Flag-to-key mapping follows the normal flag path (`--output-format` → `output_format`, `--image-url` → `image_urls`). Behavioral flags such as `--dry-run`, `--preview`, `--provider`, `--api-key`, `--api-base`, `--http-proxy`, `--output`, `--verbose`, and `--timeout` never enter the body.

## How Reference Images Are Sent: Upload vs Inline Data URI

How a local reference image (`--image-url`, `--mask-url`, or an image field pointing at a local file inside `--json`) is sent depends on the provider: either it is uploaded to an upload endpoint first and the returned URL is referenced by the generation request, or it is encoded inline as a `data:image/<mime>;base64,...` value in the body. Remote `https://` URLs and data URIs always pass through unchanged, never re-encoded or re-uploaded.

| Handling | Provider | Image value in the preview |
|---|---|---|
| Upload (send file, then reference its URL) | APIMart | `<UPLOAD_URL_0>`, `<UPLOAD_URL_1>`, … |
| Inline data URI (no upload endpoint) | OpenRouter, Gemini, ModelScope, Zeekai (image-to-image), Agnes | `data:image/png;base64,...` |
| Inline data URI (default OpenAI-compatible) | OpenLux / SiliconFlow and other generic relays | `data:image/png;base64,...` inside the `image_urls` array |
| Multipart file upload (`/images/edits`) | Native OpenAI / Azure OpenAI / OfoxAI (`ofox.ai`, `ofox.run`, `ofox.io`) | `-F "image=@<local file>"` (no image value appears in a JSON body) |

### Upload-based (APIMart): `--dry-run` prints upload curls + the generation curl

APIMart cannot take a local file directly in the generation body: the CLI uploads **each local reference image** with a multipart request first, then sends the generation request with the returned public URL. `--dry-run` prints exactly that sequence: N local images produce N upload curls, followed by one generation curl whose image value is the placeholder `<UPLOAD_URL_n>`.

```bash
aigc-cli image --base-url "https://api.apimart.ai" \
  --prompt "turn this photo into a Ghibli-style scene" \
  --image-url ./photo.png --dry-run
```

```bash
# Output (API key masked)
curl -X POST https://api.apimart.ai/v1/uploads/images \
  -H "Authorization: Bearer ...xxxx" \
  -F "file=@./photo.png"
curl -X POST https://api.apimart.ai/v1/images/generations \
  -H "Authorization: Bearer ...xxxx" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-image-2-official","prompt":"turn this photo into a Ghibli-style scene","image_urls":["<UPLOAD_URL_0>"]}'
```

`--dry-run` is preview only: **it makes no network calls and does not upload**. On a real run the placeholder is replaced with the URL returned by the upload. Remote URLs do not trigger an upload and stay in the body as-is. `--mode async` also selects this upload plan.

> 💡 **`--json` uploads too:** image fields pointing at local files in a verbatim `--json` body are replaced with placeholders, and the uploaded URLs are written back on a real run. The `--dry-run` body keeps the original `--json` shape, only the image values become placeholders.

### Inline providers (no upload endpoint)

These providers encode local files as data URIs inline in the body; `--dry-run` / `--verbose` show each provider's real body shape:

| Provider | Local reference lands in | Shape in the preview body |
|---|---|---|
| OpenRouter | `input_references[]` | `{"type":"image_url","image_url":{"url":"data:image/png;base64,..."}}` |
| Gemini | `input[]` | `{"type":"image","data":"<base64>","mime_type":"image/png"}` |
| ModelScope | `image_url` | a string for one image, an array for several, each `data:image/png;base64,...` |
| Zeekai (image-to-image) | `images[].image_url` | `"images":[{"image_url":"data:image/png;base64,..."}]`, with a trailing `# note:` line |
| Agnes | `extra_body.image` | `"extra_body":{"image":["data:image/png;base64,..."]}` |
| Default OpenAI-compatible | `image_urls[]` | `"image_urls":["data:image/png;base64,..."]` |
| Native OpenAI / Azure / OfoxAI | `POST /images/edits` (multipart) | `-F "image=@photo.png"` + `-F "model=..."` + `-F "prompt=..."` and other form fields |

> 💡 **Gemini image-to-image now works:** local and remote reference images are both sent as image items in `input` (a local file becomes `{"type":"image","data":...,"mime_type":...}`, a remote URL becomes `{"type":"image","uri":...}`), instead of being dropped.

> ⚠️ **Native OpenAI `/images/generations` has no image field:** generic compatible relays still receive local reference images encoded into `image_urls` (a self-contained data URI is strictly better than sending a local path that never worked). But native OpenAI, Azure OpenAI and OfoxAI (`ofox.ai` / `ofox.run` / `ofox.io`) do not accept a reference image on generations at all, so the CLI **auto-routes to `POST /images/edits` as a multipart/form-data upload** (`-F "image=@file"`) by domain, with no flag or config. Note: a verbatim `--json` body keeps the JSON `/images/generations` path (verbatim passthrough wins), so pass images with the `-i` flag there, or write the edits shape yourself.

## Sync Mode

The default mode for OpenAI-compatible APIs. Returns the image URL directly after generation.

```bash
aigc-cli image --prompt "a cat" --mode sync
```

## Async Mode

Used by APIMart, ModelScope and similar providers. Submits a task and polls until completion.

```bash
aigc-cli image --prompt "a cat" --mode async --timeout 120
```

Polling gives up after **10 minutes** by default. Raise it with `defaults.image.timeout` (e.g. `1800`) or a one-off `--timeout 1800`; the global `timeout` key does not bound polling. APIMart tasks can be re-queried with `aigc-cli task <id>`, ModelScope tasks cannot.

## Transparent Background (OpenAI gpt-image-1)

`--background transparent` generates images with an alpha channel. Requires `--output-format png` or `webp` (`jpeg` does not support transparency):

```bash
aigc-cli image --model "gpt-image-1" \
  --prompt "a logo for a coffee brand, isolated subject" \
  --background transparent --output-format png
```

Note: dall-e-2/3 do not support `--background`.

## Animated GIF Output (GPT Image 2.6+)

Since Images 2.6, `POST /v1/images/generations` accepts `output_format=gif`. The CLI
supports `--output-format gif`, `--frame-count`, and `--frame-duration-ms` natively
(plus the new `--complexity`), so `--inject-json` is no longer needed:

```bash
aigc-cli image -P ofox -m openai/gpt-image-2.6-flare \
  -p "a tiny red ball bouncing on white, seamless loop" \
  --output-format gif --frame-count 9 --frame-duration-ms 200 --size auto
```

- Defaults: `frame_count=9`, `frame_duration_ms=200` (1.8 s total); ranges are 2–64 and 20–2000.
- Without `--size`, GIF output defaults to `auto` (still images default to the `1:1` aspect ratio); explicit `512x512`-style sizes must be multiples of 16.
- GIF is generation-only. `/images/edits` does not support it, so a request that auto-routes
  to edits (for example with `--image-url` on an OpenAI-family endpoint) fails with a clear error.
- GIF does not support `--output-compression`, and `--background transparent` does not apply.
- `--frame-count` / `--frame-duration-ms` require `--output-format gif`.
- Model gate: GPT Image 2.6 and newer only. Older GPT Image models (`gpt-image-2.5`,
  `gpt-image-2`, …) fail with an actionable error. Other model families are passed through
  for the server to decide.
- Saved files get a `.gif` extension from the magic bytes; no extra conversion is needed.

Provider compatibility (tested 2026-11):

| Provider | GIF output | Frame controls |
|---|---|---|
| Native OpenAI / Azure OpenAI | ✅ | ✅ |
| OfoxAI (`ofox.ai` / `ofox.run` / `ofox.io`) | ✅ | ❌ ignored — always returns the default 9 frames × 200 ms |
| OpenRouter | ❌ its Image API only accepts `output_format` `png`/`jpeg`/`webp`/`svg`; the CLI rejects the request before sending | ❌ `frame_count`/`frame_duration_ms` are not declared |
| APIMart / Gemini / ModelScope / Agnes | ❌ (their protocols do not forward GIF fields) | ❌ |

> A verbatim `--json` body is still forwarded as-is, so you can use it to probe OpenRouter
> again if it adds GIF support later.

## Image-to-Image

Generate variations based on an existing image:

```bash
aigc-cli image --prompt "a cat wearing a hat" --image-url /path/to/input.png
```

URLs and data URIs are also supported:

```bash
aigc-cli image --prompt "edit this" --image-url "https://example.com/image.png"
aigc-cli image --prompt "edit this" --image-url "data:image/png;base64,..."
```

> 💡 How each provider sends local files (an upload curl vs an inline data URI) is covered in [How Reference Images Are Sent](#how-reference-images-are-sent-upload-vs-inline-data-uri).

### Image-to-Image on `/images/edits` Relays (ZeekAI auto-detected, no config)

ZeekAI (`zeekai.cc`) rejects `image_urls` on `/images/generations` (400) and instead exposes `POST /images/edits` with a body like `{"model","prompt","size","images":[{"image_url":"..."}]}`. aigc-cli **auto-detects the ZeekAI domain and switches to that protocol — no configuration or flag needed**:

```bash
# Local files are embedded as data:image/png;base64,... in images[].image_url
aigc-cli image --provider zeekai -i photo.png -p "replace the background with a starry sky"
```

This protocol does not support `--mask-url` (it fails with a clear error). When ZeekAI is not detected, behavior is unchanged: top-level `image_urls` to `/images/generations`.

### Image-to-Image on OpenAI-family Endpoints (auto `/images/edits` multipart)

Native OpenAI, Azure OpenAI, and OfoxAI (`api.ofox.ai` / `api.ofox.run` / `api.ofox.io`) have **no reference-image field** on `POST /images/generations` — sending `image_urls` there is silently ignored, so the model returns a text-to-image result unrelated to your input. These endpoints only support `POST /images/edits`, and only as **multipart/form-data** (`-F "image=@file"`, not JSON).

aigc-cli **detects the domain and switches to multipart edits automatically — no configuration or flag needed**:

```bash
# OfoxAI: the local file is uploaded as an "image" file part; model/prompt/size/quality are form fields
aigc-cli image -P ofox -m openai/gpt-image-2.5-sunburst \
  -i photo.png -p "redraw it like a 3-year-old would, in crayon" --dry-run
```

```bash
# Output (API key masked): note /images/edits + -F file upload, not JSON image_urls
curl -X POST https://api.ofox.ai/v1/images/edits \
  -H "Authorization: Bearer ...xxxx" \
  -F "model=openai/gpt-image-2.5-sunburst" \
  -F "prompt=redraw it like a 3-year-old would, in crayon" \
  -F "size=1024x768" \
  -F "quality=auto" \
  -F "output_format=png" \
  -F "image=@photo.png"
```

Remote URLs, data URIs, and raw base64 are downloaded/decoded into file parts before sending, so `-i https://.../a.png` works too. `--mask-url` is supported (as a `mask` file part). Text-only generation (no `--image-url`) still uses the `/images/generations` sync path.

> 💡 **OfoxAI automatically sends `X-OfoxAI-Provider-Type: openai`:** OfoxAI serves `openai/gpt-image-*` from both `azure_foundry` (stricter moderation) and `openai` (more permissive). Without pinning, the weighted split may land on azure_foundry and reject a valid prompt as a "content safety policy" violation. `/images/edits` is multipart, so `extra_body` cannot be used — only the header works. The CLI adds it automatically (visible in `--dry-run`).

> 💡 **`--edit` forces the edit protocol:** when you don't want to rely on domain auto-detection, `--edit -i ... -p ...` forces the edit path — OpenAI-family → multipart `/images/edits`; ZeekAI → JSON edits; APIMart → Grok async. **With `--edit`, a `--json` object's keys are mapped to multipart form fields** (files still come from `-i`), so you can pass vendor-specific fields (e.g. `input_fidelity`). A standalone `--json` (without `--edit`) is still verbatim passthrough to `/images/generations`.

> ⚠️ Detection is domain-based: only the OpenAI-family domains above switch automatically. If you use another relay that also only accepts multipart edits, please file an issue to add its domain; relays that accept top-level `image_urls` are unchanged.

## Image-to-SVG Mode (--svg)

`--svg` sends the `--image-url` input(s) to an image-to-SVG model (such as
Baidu Qianfan's `unlimited-svg`) over the chat-completions protocol and writes
an `.svg` file:

```bash
aigc-cli image --svg --image-url image.png -P baidu -m unlimited-svg
# → image.svg in the global -o directory (default: current directory)

aigc-cli image --svg --image-url image.png -P baidu -m unlimited-svg \
  --temperature 0 --max-output 30000 --preview
```

Provider configuration:

```yaml
providers:
  baidu:
    type: openai
    api_key: "bce-v3/..."            # Qianfan API key (Bearer)
    base_url: "https://qianfan.baidubce.com/v2"
```

- Provider and model must be selected explicitly (`-P baidu -m unlimited-svg`);
  `--svg` does not inherit `defaults.image.provider/model`, so a text-to-image
  model is not used by accident.
- The output name comes from the first input: local `image.png` or URL
  `.../a.png?token=x` becomes `<output-dir>/image.svg` / `a.svg`; when no usable
  filename is available it falls back to `output.svg`.
- Accepts local image paths, HTTP(S) URLs and `data:image/...` data URIs.
  Multiple `--image-url` values are all sent in one request; whether they are
  accepted is up to the model/provider.
- The fixed prompt is `<image> SVG:`. `--temperature` is sent in the request
  (default 0.5) and `--max-output` maps to `max_tokens` (default 30000, max
  32768).
- Streaming is used internally with a 5001-second default timeout; `--timeout`
  overrides it.
- The `<svg>...</svg>` element is extracted and checked for well-formed XML;
  a missing `xmlns` is added automatically. Truncated or invalid output
  (`finish_reason != stop` or no complete SVG) returns a clear error.
- `--preview` opens the generated SVG with the system default application.
- `--edit` / `--decode` / `--compress` / `--prompt` / `--mask-url` / `--json` /
  `--inject-json` / `--output-format` cannot be combined with `--svg` and
  return an error.
- `--dry-run` prints the equivalent Chat Completions curl.

## Decode Mode (--decode)

`--decode` converts base64 text files (data URI or raw base64) into inline
data URIs before sending the request — provider-agnostic, works with any
OpenAI-compatible API (real image files and remote URLs pass through to the
existing upload path unchanged). Without `--prompt`, it runs purely locally —
decode/convert files and save them to the output dir with no API call:

```bash
# Decode a base64 text file to a real image (local, no API call)
aigc-cli image --decode --image-url image.txt

# Also convert the format while decoding
aigc-cli image --decode --output-format png --image-url image.txt

# Convert a real image's format (jpg → png)
aigc-cli image --decode --output-format png --image-url photo.jpg

# Decode before using a reference image (edit mode)
aigc-cli image --edit --decode --image-url image.txt --prompt "Make it cinematic"

# Decode works with any provider (converted to inline data URI):
aigc-cli image --decode --image-url image.txt --prompt "Keep this style"
```

Supported target formats: `png`, `jpg`/`jpeg`, `webp`, `avif`, `jxl` (via
`--output-format`). Text formats are also supported:
- `base64` — pure base64 text (no prefix; `base64 -d` restores the image)
- `datauri` — a data URI (`data:<mime>;base64,...`), ready to paste into
  markdown, HTML, or APIs

```bash
# Convert an image to pure base64 text
aigc-cli image --decode --output-format base64 --image-url photo.jpg

# Convert an image to a data URI (same form as image.txt)
aigc-cli image --decode --output-format datauri --image-url photo.jpg
```

Decode-only mode (no `--output-format`) keeps the detected
format from the data URI MIME type or magic bytes.

## Edit Mode (--edit)

`--edit` forces the provider's image-edit protocol using `--image-url` as the
source. The protocol is chosen by provider:

| Provider | Protocol used by `--edit` |
|---|---|
| APIMart | Grok Imagine 1.5 Edit (async task); model defaults to `grok-imagine-1.5-edit-apimart` |
| OpenAI-family (native OpenAI / Azure / OfoxAI) | multipart `POST /images/edits` (also auto-detected by domain; `--edit` forces it on a custom relay) |
| ZeekAI | JSON `POST /images/edits` |

```bash
# APIMart Grok edit (background replacement)
aigc-cli image --edit --prompt "replace the background with a starry sky" --image-url ./photo.jpg

# Force multipart edits on any OpenAI-compatible relay
aigc-cli image --edit --model openai/gpt-image-2.5-sunburst -i ./photo.jpg -p "make it crayon"
```

| Rule | Notes |
|---|---|
| `--image-url` | **required** (at least one source image) |
| `--model` | APIMart defaults to `grok-imagine-1.5-edit-apimart`; other providers require an explicit model |
| Mode | APIMart: forced async; OpenAI-family: multipart sync |
| `--json` | standalone = verbatim passthrough to generations; with `--edit` its keys become multipart form fields (files from `-i`) |
| `--inject-json` | Merge a JSON object on top of the generated body (objects recurse, arrays append, scalars overwrite); for vendor-only fields, takes precedence over `--json` |

## Inpainting

Replace masked areas of an image:

```bash
aigc-cli image --prompt "a dog" --image-url input.png --mask-url mask.png
```

## OpenRouter Dedicated API

When using OpenRouter, aigc-cli automatically routes to the dedicated image API:

```bash
export OPENAI_BASE_URL="https://openrouter.ai/api/v1"
export OPENAI_API_KEY="sk-or-xxx"
aigc-cli image --model "openai/gpt-image-2" --prompt "a cat"
```

## Dry-Run

Preview the API request without sending:

```bash
aigc-cli image --prompt "a cat" --dry-run
```

For upload-based providers (APIMart), the preview also prints the multipart upload curl for each local reference image, followed by the generation curl. See [How Reference Images Are Sent](#how-reference-images-are-sent-upload-vs-inline-data-uri) for a full example.

## JSON Input

Pass the full request as JSON:

```bash
# The complete example shipped with the project
aigc-cli image --json docs/en/examples/image.json

# A JSON string (handy for debugging)
aigc-cli image --json '{"prompt": "a cat", "model": "dall-e-3", "n": 1}'
```

Or from a file:

```bash
# @-prefixed value is read from disk; a plain path works too
aigc-cli image --json @request.json
```

`docs/en/examples/image.json` holds the complete example:
