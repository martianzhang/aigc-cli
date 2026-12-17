package image

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/cli/hint"
	"github.com/martianzhang/aigc-cli/internal/client"
	"github.com/martianzhang/aigc-cli/internal/clientfactory"
	"github.com/martianzhang/aigc-cli/internal/config"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/service"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

// imageCmd represents the `aigc-cli image` command.
var imageCmd = &cobra.Command{
	Use:          "image",
	Aliases:      []string{"img"},
	Short:        "Generate images (also: img)",
	SilenceUsage: true,
	Long: `Generate images via any OpenAI-compatible API.

Supports text-to-image, image-to-image, inpainting, and Grok image editing.
Works with OpenAI, OpenRouter (sync), and APIMart (async task-based).

You can specify parameters via flags, or pass a complete JSON request
via the --json flag (file path, JSON string, or "-" for stdin).

Provider-private fields are not flags: pass them with --inject-json, which
merges into the request body. Flags marked with a provider name in --help
only take effect on that provider.

Edit mode (--edit):
  Forces the provider's image-edit protocol using --image-url as the source.
  Requires --edit + --image-url + --prompt.
    - APIMart: Grok Imagine 1.5 Edit (async); model defaults to
      grok-imagine-1.5-edit-apimart.
    - OpenAI-family (native OpenAI / Azure / OfoxAI): multipart
      POST /images/edits. This is also auto-detected from the base URL, so
      --edit is only needed to force it on a custom relay.
    - ZeekAI: JSON POST /images/edits.
  With --edit, a --json object's keys become multipart form fields (files
  still come from -i); a standalone --json is verbatim passthrough.

SVG mode (--svg):
  Converts --image-url input(s) to an SVG file with an image-to-SVG chat model
  such as Baidu Qianfan's unlimited-svg. Uses the model's chat-completions
  protocol (not the image generation API), streams internally and writes
  <name>.svg next to the output directory (-o). Select the provider and model
  explicitly (e.g. -P baidu -m unlimited-svg); --temperature and --max-output
  tune sampling and output length. --preview opens the SVG with the system
  default application.

Decode mode (--decode):
  --image-url also accepts base64 text files (data URI or raw base64) and
  inline data: URIs; --decode converts them to real images before upload.
  Without --prompt, --decode runs purely locally: decode/convert files and
  save them to the output dir (no API call). Combine with --output-format
  to convert image format (e.g. jpg → png).

Examples:
  aigc-cli image --prompt "A cat under starry sky"
  aigc-cli image --prompt prompt.txt --size "16:9"
  echo "..." | aigc-cli image --prompt -
  aigc-cli image --json request.json
  aigc-cli image --json '{"prompt":"a red fox","n":4}'
  aigc-cli image --edit --prompt "Change background to starry sky" --image-url photo.jpg
  aigc-cli image --edit --model "grok-imagine-1.5-edit-apimart" --prompt "Cyberpunk style" --image-url img.png -n 2
  aigc-cli image --decode --image-url image.txt
  aigc-cli image --decode --output-format png --image-url image.txt
  aigc-cli image --edit --decode --image-url image.txt --prompt "Make it cinematic"
  aigc-cli image --svg --image-url image.png -P baidu -m unlimited-svg
  aigc-cli image --svg --image-url image.png -P baidu -m unlimited-svg --temperature 0 --preview`,
	RunE: runImageGenerate,
}

func runImageGenerate(cmd *cobra.Command, args []string) error {
	// ----- Image-to-SVG mode (must be before buildImageRequest) -----
	// Uses the chat-completions protocol of image-to-SVG models (e.g. Unlimited-SVG)
	// instead of the image generation API.
	if genSVG {
		return runImageSVG(cmd)
	}
	if cmd != nil && (cmd.Flags().Changed("temperature") || cmd.Flags().Changed("max-output")) {
		return fmt.Errorf("--temperature and --max-output require --svg")
	}

	// ----- Pure local compression mode (must be before buildImageRequest) -----
	// When --compress is set and no --prompt, skip API and compress local files directly.
	if genCompress != "" && genPrompt == "" {
		return runLocalCompress(genCompress, genImageURLs, genOutputFormat)
	}

	// ----- Pure local decode mode (must be before buildImageRequest) -----
	// When --decode is set and no --prompt, skip API and decode/convert local files.
	if genDecode && genPrompt == "" {
		return runLocalDecode(genImageURLs, genOutputFormat)
	}

	// ----- Step 1: Build the request -----
	req, err := buildImageRequest(cmd)
	if err != nil {
		return fmt.Errorf("failed to build request: %w", err)
	}

	// ----- Step 2: Merge config defaults -----
	if cfg, err := config.Load(options.Shared.CfgFile); err == nil && cfg != nil && cfg.Defaults != nil {
		cfg.Defaults.Image.MergeIntoImage(req)
	}

	// ----- Resolve provider (named provider > global > builtin) -----
	// Resolved before defaults so edit-mode defaults can depend on the provider.
	p := options.Shared.ResolveProvider(options.ProviderNameImage)
	if err := options.RequireBaseURL("image", p); err != nil {
		return err
	}
	isAPIMart := options.IsAPIMartProvider(p)
	isZeekai := p.ProviderType == provider.Zeekai
	isMultipart := useMultipartImageEdits(p, req)

	// ----- Step 3: Apply defaults for remaining empty fields -----
	if req.Model == "" {
		if genEdit && isAPIMart {
			req.Model = "grok-imagine-1.5-edit-apimart"
		} else {
			return hint.MissingModel("image", p)
		}
	}
	if req.Size == "" && !genEdit {
		// GIF frames are sized with auto or WxH (multiples of 16); the aspect
		// ratio default used by still images is not a valid GIF size.
		if strings.EqualFold(req.OutputFormat, "gif") {
			req.Size = "auto"
		} else {
			req.Size = "1:1"
		}
	}
	if req.Quality == "" && !genEdit {
		req.Quality = "auto"
	}
	if req.OutputFormat == "" && !genEdit {
		req.OutputFormat = "png"
	}
	if err := req.ValidateBackground(); err != nil {
		return err
	}

	// Strip APIMart-only fields for non-APIMart providers (e.g., OpenLux, OpenAI, Generic Relay).
	// `resolution` is an APIMart proprietary field not part of the OpenAI image API;
	// sending it to OpenAI-compatible providers can cause errors.
	// `output_format`, `background`, `moderation` are standard OpenAI parameters — kept as-is.
	if !isAPIMart {
		req.Resolution = ""
	}

	// ----- Step 4.5: --decode input preprocessing (provider-agnostic) -----
	// Convert base64 text files / data URIs in --image-url into inline data
	// URIs accepted by OpenAI-compatible APIs. Real image files and remote
	// URLs pass through to the existing upload path unchanged.
	// Runs before dry-run so the printed curl reflects the real request.
	if genDecode {
		decoded, err := service.DecodeImageURLsInline(req.ImageURLs, genOutputFormat)
		if err != nil {
			return fmt.Errorf("failed to decode image-urls: %w", err)
		}
		req.ImageURLs = decoded
		if req.MaskURL != "" {
			decodedMask, err := service.DecodeImageURLsInline([]string{req.MaskURL}, genOutputFormat)
			if err != nil {
				return fmt.Errorf("failed to decode mask-url: %w", err)
			}
			req.MaskURL = decodedMask[0]
		}
	}

	// ----- Edit mode checks -----
	if genEdit {
		if len(req.ImageURLs) == 0 {
			return fmt.Errorf("--image-url is required in edit mode")
		}
		if !isAPIMart && !isMultipart && !isZeekai {
			return fmt.Errorf("edit mode is not supported by this provider (%s): use APIMart (Grok edit), an OpenAI-family endpoint (multipart /images/edits), or ZeekAI", p.ProviderType)
		}
	}

	// ----- Step 4: Build the single request plan used by preview and execution -----
	// The plan is pure (no network), so --dry-run returns before any client exists.
	plan, err := buildImagePlan(req, p)
	if err != nil {
		return fmt.Errorf("failed to build request plan: %w", err)
	}

	if genDryRun {
		curl, err := plan.RenderCurlsErr(p.APIKey)
		if err != nil {
			return err
		}
		ui.Println(curl)
		return nil
	}

	// ----- Step 5: Resolve local image files (upload if needed) -----
	c := client.NewFromProvider(p)
	clientfactory.ApplyTimeout(c, "image", client.ImageTimeout)

	if err := plan.applyUploads(c, req); err != nil {
		return err
	}

	// ----- Step 6: Print the request payload (verbose only) -----
	// Printed after image resolution so the dump matches what is actually sent
	// (uploaded URLs for APIMart, data URIs elsewhere) rather than raw local paths.
	if options.Shared.Verbose {
		if plan.Multipart {
			ui.Printf("Request (multipart/form-data):\n")
			for _, f := range plan.FormFields {
				ui.Printf("  %s=%s\n", f.Name, f.Value)
			}
			for _, f := range plan.FormFiles {
				ui.Printf("  %s=@%s\n", f.Field, f.Path)
			}
			ui.Println()
		} else {
			prettyReq, _ := json.MarshalIndent(plan.Body, "", "  ")
			ui.Printf("Request:\n%s\n\n", string(prettyReq))
		}
	}

	// Strategy table: first match wins, last entry is the default.
	ictx := newImageDispatchCtx(p, req, genEdit)
	for _, s := range imageStrategies {
		if s.match(req, ictx) {
			saved, err := s.run(c, req, ictx)
			if err != nil {
				if hint := imageFailureHint(p, req, err); hint != "" {
					return fmt.Errorf("%w%s", err, hint)
				}
				return err
			}
			if genPreview {
				for _, f := range saved {
					if e := service.PreviewFile(f); e != nil {
						ui.Eprintf("Warning: preview failed: %v\n", e)
					}
				}
			}
			return nil
		}
	}
	return nil
}

func init() {
	registerImageGenerateFlags(imageCmd)
}

// Cmd returns the image command tree.
func Cmd() *cobra.Command { return imageCmd }
