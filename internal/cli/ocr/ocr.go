package ocr

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/modelstore"
	"github.com/martianzhang/aigc-cli/internal/ocr"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

// ocrCmd represents the `aigc-cli ocr` command group.
var ocrCmd = &cobra.Command{
	Use:          "ocr",
	Short:        "OCR text recognition (offline ONNX or online document parser)",
	SilenceUsage: true,
	Long: `OCR text recognition.

Local (default): DBNet detection + CRNN/SVTR recognition on ONNX Runtime,
fully offline. Run 'aigc-cli ocr init' once to download the models.

Online: any OpenAI-compatible or Ollama vision model via
defaults.ocr.provider, DeepSeek's POST /v1/tools/ocr (server-side OCR for
PDF, Word, PowerPoint and images), Baidu Qianfan's Unlimited-OCR-2
(OpenAI-compatible chat model for images, PDFs and HTTP URLs that returns
layout-aware Markdown), PaddleOCR-VL's async job API (submit → poll
→ layout-aware Markdown; local files or HTTP URLs, model PaddleOCR-VL-1.8 by
default), or a document-parse provider — a config entry with type: somark
(hosted SoMark, free OXR, or self-hosted OXR) that turns a whole PDF into
layout-aware Markdown with tables, formulas and reading order. Its API
parameters (output_formats, element_formats, feature_config, extra) are passed
through --json / --inject-json like every other provider request.

Scan-specific flags (--engine, --pages, --purpose, --json, …) live on the
subcommand: run 'aigc-cli ocr scan --help' for the full list.`,
	Example: `  aigc-cli ocr init                             # download OCR models first
  aigc-cli ocr scan invoice.png
  aigc-cli ocr scan report.pdf --pages "1-3"    # PDF pages, --engine auto|pdf|ocr
  aigc-cli ocr scan report.pdf --provider baidu --model unlimited-ocr-2
  aigc-cli ocr scan report.pdf --provider paddleocr
  aigc-cli ocr scan https://example.com/report.pdf --provider paddleocr
  aigc-cli ocr scan paper.pdf --provider somark # type: somark provider from config
  aigc-cli ocr scan paper.pdf --provider somark \
    --inject-json '{"feature_config":{"enable_title_level_recognition":true}}'
  aigc-cli ocr scan report.pdf --provider deepseek --purpose rich_layout_recognition`,
}

// ocrInitCmd represents `aigc-cli ocr init`.
var ocrInitCmd = &cobra.Command{
	Use:          "init",
	Short:        "Download OCR models",
	SilenceUsage: true,
	Example: `  aigc-cli ocr init                    # download the default model pack
  aigc-cli ocr init --list             # list available model packs
  aigc-cli ocr init --list-installed   # list installed packs`,
	RunE: runOCRInit,
}

// ocrScanCmd represents `aigc-cli ocr scan`.
var ocrScanCmd = &cobra.Command{
	Use:          "scan [image]",
	Short:        "Recognize text in an image",
	SilenceUsage: true,
	Args:         cobra.MaximumNArgs(1),
	RunE:         runOCRScan,
	Example: `  aigc-cli ocr scan invoice.png
  aigc-cli ocr scan invoice.png --preview
  aigc-cli ocr scan invoice.png -o -                # print to stdout, write no file
  aigc-cli ocr scan report.pdf --pages "1-3"
  aigc-cli ocr scan report.pdf --provider baidu --model unlimited-ocr-2
  aigc-cli ocr scan report.pdf --provider deepseek --purpose rich_layout_recognition`,
}

var ocrScanPreview bool

var ocrScanLang string

var ocrScanPages string

var ocrScanSpellcheck bool

var ocrScanModel string // --model for online OCR override

var ocrScanPrompt string // --prompt for custom OCR prompt

var ocrScanEngine string // --engine: auto, pdf, ocr

var ocrScanPurpose string // --purpose for DeepSeek OCR

func init() {
	ocrInitCmd.Flags().Bool("list", false, "List available model packs")
	ocrInitCmd.Flags().Bool("list-installed", false, "List installed model packs")

	ocrScanCmd.Flags().BoolVar(&ocrScanPreview, "preview", false, "Preview recognized text in terminal")
	ocrScanCmd.Flags().StringVar(&ocrScanLang, "lang", "auto", "Language: auto, zh (Chinese), en (English)")
	ocrScanCmd.Flags().StringVar(&ocrScanPages, "pages", "", "Page range for PDF input (e.g. \"1-3,5\")")
	ocrScanCmd.Flags().BoolVar(&ocrScanSpellcheck, "spellcheck", true, "Auto-correct spelling errors using dictionary")
	ocrScanCmd.Flags().StringVarP(&ocrScanModel, "model", "m", "", "Model name for online OCR (overrides defaults.ocr.model)")
	ocrScanCmd.Flags().StringVarP(&ocrScanPrompt, "prompt", "p", "", `Custom prompt for online OCR. Overrides model default.
Request-driven OCR models need their own wording — pass it explicitly.
Examples:
  --prompt "Text Recognition:"                          (minicpm-ocr, text mode)
  --prompt "Table Recognition:"                         (minicpm-ocr / glm-ocr, table mode)
  --prompt "Formula Recognition:"                       (minicpm-ocr, formula mode)
  --prompt "Figure Recognition:"                        (glm-ocr, figure mode)
  --prompt "Free OCR."                                  (deepseek-ocr)
  --prompt "<|grounding|>Convert the document to markdown." (deepseek-ocr, layout-aware markdown)
  --prompt "请识别图中的文字"                               (general vision models)`)
	ocrScanCmd.Flags().StringVar(&ocrScanPrompt, "ask", "", "Alias for --prompt")
	ocrScanCmd.Flags().StringVar(&ocrScanEngine, "engine", "auto", "Processing engine: auto, pdf (rule-based), ocr")
	ocrScanCmd.Flags().StringVar(&ocrScanPurpose, "purpose", "text_recognition", "DeepSeek OCR purpose: text_recognition or rich_layout_recognition")
	ocrScanCmd.Flags().StringVar(&options.Shared.JSONInput, "json", "", "Document-parser request body (inline JSON string or a file path)")
	ocrScanCmd.Flags().StringVar(&options.Shared.InjectJSON, "inject-json", "", "JSON object merged additively into the document-parser request body (inline JSON string or a file path)")
	ocrCmd.AddCommand(ocrInitCmd)
	ocrCmd.AddCommand(ocrScanCmd)
}

func runOCRInit(cmd *cobra.Command, args []string) error {
	listModels, _ := cmd.Flags().GetBool("list")
	listInstalled, _ := cmd.Flags().GetBool("list-installed")

	if listModels {
		ui.Println("Available OCR model pack:")
		for _, m := range ocr.Models() {
			ui.Printf("  %-20s  %s\n", m.ID, m.Description)
		}
		return nil
	}

	if listInstalled {
		modelsDir := defaultOCRModelsDir()
		ui.Printf("Installed models in %s:\n", modelsDir)
		entries, err := os.ReadDir(modelsDir)
		if err != nil {
			if os.IsNotExist(err) {
				ui.Println("  (none installed)")
				return nil
			}
			return fmt.Errorf("read models dir: %w", err)
		}
		if len(entries) == 0 {
			ui.Println("  (none installed)")
			return nil
		}
		for _, e := range entries {
			info, _ := e.Info()
			size := info.Size() / (1024 * 1024)
			if size == 0 {
				size = 1
			}
			ui.Printf("  %-40s  %d MB\n", e.Name(), size)
		}
		return nil
	}

	modelPack, ok := ocr.FindModelByID("rapidocr")
	if !ok {
		return fmt.Errorf("unknown model pack: rapidocr")
	}

	modelsDir := defaultOCRModelsDir()
	if err := os.MkdirAll(modelsDir, 0755); err != nil {
		return fmt.Errorf("create models dir: %w", err)
	}

	ui.Printf("Downloading %s...\n", modelPack.Name)
	for _, f := range modelPack.Files {
		outPath := filepath.Join(modelsDir, f.OutName)
		if _, err := os.Stat(outPath); err == nil {
			ui.Printf("  ✓ %s (already exists)\n", f.OutName)
			continue
		}
		ui.Printf("  Downloading %s (%d MB)...\n", f.OutName, f.SizeMB)
		if err := modelstore.Install(options.Context(), nil, f.URL, outPath, modelstore.Options{}); err != nil {
			return fmt.Errorf("download %s: %w", f.OutName, err)
		}
		ui.Printf("  ✓ %s\n", f.OutName)
	}

	// Download English dictionary for word splitting & spellcheck.
	if err := downloadDict(modelsDir); err != nil {
		ui.Printf("  ⚠ %v\n", err)
	}

	ui.Println("\nOCR models installed. Run 'aigc-cli ocr scan <image>' to test.")
	return nil
}

// downloadDict downloads the English word list for OCR text post-processing.
// The file should be uploaded to aigc-cli-models release assets as dict_en_words.txt.
// Until it's available, OCR works without word splitting (uses system dict if present).
func downloadDict(modelsDir string) error {
	dictPath := filepath.Join(modelsDir, "dict_en_words.txt")
	if _, err := os.Stat(dictPath); err == nil {
		ui.Println("  ✓ dict_en_words.txt (already exists)")
		return nil
	}
	ui.Println("  Downloading dict_en_words.txt...")
	const dictSHA = "a716712fcf2afc6443b7fa370dd202ac65e3f7452540e17a2a0dc3d6a7bfa74c"
	if err := modelstore.Install(options.Context(), nil, "https://github.com/martianzhang/aigc-cli-models/releases/download/v1/dict_en_words.txt", dictPath, modelstore.Options{SHA256: dictSHA}); err != nil {
		return fmt.Errorf("dict_en_words.txt not available yet (OCR works without it): %w", err)
	}
	ui.Println("  ✓ dict_en_words.txt")
	return nil
}

// Cmd returns the ocr command tree.
func Cmd() *cobra.Command { return ocrCmd }
