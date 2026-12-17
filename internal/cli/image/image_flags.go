package image

import (
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/spf13/cobra"
)

// Image-specific flag variables
var (
	genPrompt       string
	genSize         string
	genRatio        string
	genResolution   string
	genQuality      string
	genBackground   string
	genModeration   string
	genOutputFormat string
	genCompression  int
	genComplexity   string
	genFrameCount   int
	genFrameDurMs   int
	genCompress     string // compress target: "800KB", "2MB", "85%"
	genN            int
	genImageURLs    []string
	genMaskURL      string
	genStyle        string
	genResponseFmt  string
	genDryRun       bool
	genEdit         bool // Grok Imagine 1.5 edit mode
	genPreview      bool
	genDecode       bool // decode base64 text files / convert image format for --image-url
	genSVG          bool // image-to-SVG mode (--svg)
	genTemperature  float64
	genMaxOutput    int
)

// registerImageGenerateFlags adds the image generation flags to a command.
func registerImageGenerateFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVarP(&genPrompt, "prompt", "p", "", "Text description (auto-reads from file if path exists, or \"-\" for stdin)")
	f.StringVarP(&genSize, "size", "s", "", `Aspect ratio (e.g. "16:9", "1:1"), pixel dims (e.g. "1024x1024"), tier (e.g. "1K", "2K" for Agnes 2.1), or "<tier>@<ratio>" (e.g. "2K@16:9", sets --ratio)`)
	f.StringVar(&genRatio, "ratio", "", `Aspect ratio for tiered sizing (Agnes 2.1+): "1:1", "16:9", "3:4", "4:3", "9:16", "2:3", "3:2", "21:9"; OpenRouter also honors it (aspect_ratio)`)
	f.StringVarP(&genResolution, "resolution", "r", "", "Resolution tier: 1k, 2k, 4k (APIMart only)")
	f.StringVarP(&genQuality, "quality", "q", "", "Quality: auto, low, medium, high (accepted values are provider-specific)")
	f.StringVar(&genBackground, "background", "", "Background mode: auto, opaque, transparent (OpenAI/OpenRouter/APIMart)")
	f.StringVar(&genModeration, "moderation", "", "Moderation strength: auto, low (APIMart only)")
	f.StringVarP(&genOutputFormat, "output-format", "f", "", `Output format: png, jpeg, webp, gif (GPT Image 2.6+); with --decode also avif, jxl, base64 (pure base64 text), datauri (data:<mime>;base64,...)`)
	f.StringVar(&genComplexity, "complexity", "", "Planning effort for GPT Image 2.6+: low, medium, high (provider-specific)")
	f.IntVar(&genFrameCount, "frame-count", 0, "GIF frames, 2-64 (requires --output-format gif, GPT Image 2.6+)")
	f.IntVar(&genFrameDurMs, "frame-duration-ms", 0, "GIF frame delay in ms, 20-2000 (requires --output-format gif)")
	f.StringVarP(&genCompress, "compress", "z", "", `Compress output: target size ("800KB", "2MB") or fixed quality ("85%")`)
	f.IntVar(&genCompression, "output-compression", 0, "Output compression level 0-100 (jpeg/webp only) (APIMart only)")
	f.IntVarP(&genN, "number", "n", 0, "Number of images to generate (1-4)")
	// Legacy long spelling (`--n`) kept working; prefer --number/-n.
	f.IntVar(&genN, "n", 0, "Alias for --number")
	_ = f.MarkHidden("n")
	f.StringArrayVarP(&genImageURLs, "image-url", "i", nil, "Image input: URL or local file path (repeatable)")
	f.BoolVarP(&genDecode, "decode", "d", false, "Decode base64 text files (data URI / raw base64) in --image-url to real images; combine with --output-format to convert format")
	f.StringVar(&genMaskURL, "mask-url", "", "Mask image URL for inpainting (APIMart only)")
	f.StringVar(&genStyle, "style", "", "Image style: vivid, natural (OpenAI only)")
	f.StringVar(&genResponseFmt, "response-format", "", "Response format: url, b64_json (OpenAI/OpenRouter/Agnes)")
	f.BoolVar(&genDryRun, "dry-run", false, "Print request parameters without calling API")
	f.BoolVar(&genEdit, "edit", false, "Edit mode: force the provider's image-edit protocol (APIMart Grok / OpenAI-family multipart /images/edits / ZeekAI); requires --image-url")
	f.BoolVar(&genSVG, "svg", false, "SVG mode: convert --image-url input(s) to SVG with an image-to-SVG model (e.g. -P baidu -m unlimited-svg -i image.png)")
	f.Float64Var(&genTemperature, "temperature", 0.5, "SVG mode: sampling temperature 0-1 (0-0.3 for CAD/diagrams, 0.5-0.8 for photos)")
	f.IntVar(&genMaxOutput, "max-output", 30000, "SVG mode: maximum output tokens (default 30000, max 32768)")
	f.BoolVar(&genPreview, "preview", false, "Open generated image inline in the terminal when supported, else with the system viewer (opt out: --no-inline-preview or AIGC_CLI_NO_INLINE_PREVIEW)")
	f.StringVar(&options.Shared.JSONInput, "json", "", "JSON file path, JSON string, or \"-\" for stdin")
	f.StringVar(&options.Shared.InjectJSON, "inject-json", "", "JSON object merged additively into the request body (arrays append, scalars overwrite); use it for vendor-private fields; JSON string or file path")
	f.StringVar(&options.Shared.Mode, "mode", "", "Generation mode: auto (detect), sync, async (default: auto)")
	f.BoolVar(&options.Shared.SavePrompt, "save-prompt", false, "save prompt to .md file alongside results")
}
