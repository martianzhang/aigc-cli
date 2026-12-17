package ocr

import (
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	"github.com/martianzhang/aigc-cli/internal/imgcodec"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

func runOCRScan(cmd *cobra.Command, args []string) error {
	// Determine input path
	inputPath := ""
	if len(args) > 0 {
		inputPath = args[0]
	}

	// If no args, try stdin
	if inputPath == "" {
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) != 0 {
			return errors.New("no input file specified and stdin is a terminal\n\nUsage:\n  aigc-cli ocr scan <image>\n  cat image.png | aigc-cli ocr scan")
		}
		// Read image from stdin — for online OCR we need a temp file, for now fall back to local
		img, _, err := imgcodec.Decode(os.Stdin)
		if err != nil {
			return fmt.Errorf("decode stdin image: %w", err)
		}
		return scanImage(cmd, img, "stdin")
	}

	// Check if file exists
	p := options.Shared.ResolveProvider(options.ProviderNameOCR)
	remote := isRemoteInput(inputPath)
	if !remote {
		if _, err := os.Stat(inputPath); err != nil {
			return fmt.Errorf("file not found: %s", inputPath)
		}
	}

	// ── Unlimited-OCR-2 (Baidu Qianfan chat model) ──
	// Accepts images, PDFs and HTTP(S) URLs directly, so it runs before local
	// PDF extraction. It takes no prompt and returns layout markup that the
	// provider layer converts to Markdown.
	if provider.IsUnlimitedOCR2Model(selectedOCRModel(p)) {
		return scanWithUnlimitedOCR2(cmd, p, inputPath)
	}

	// ── Document-parse providers (SoMark / OXR) ──
	// These parse the whole document server-side: no local text extraction,
	// no per-page OCR, and no prompt. Handle images and PDFs identically.
	if provider.IsDocumentProvider(p) {
		if remote {
			return fmt.Errorf("%s accepts local files only; download the document first", p.Name)
		}
		return scanWithSomark(cmd, p, inputPath)
	}

	// ── PaddleOCR-VL async job API ──
	// Accepts images, PDFs and HTTP(S) URLs, so it runs before local PDF
	// extraction and returns layout-aware Markdown per page.
	if provider.IsPaddleOCRProvider(p) {
		return scanWithPaddleOCR(cmd, p, inputPath)
	}

	// ── DeepSeek OCR API ──
	// The server accepts images, PDFs and Office documents directly, so this
	// runs before local PDF extraction and returns per-page text.
	if provider.IsDeepSeekProvider(p) {
		if remote {
			return fmt.Errorf("%s accepts local files only; download the document first", p.Name)
		}
		return scanWithDeepSeek(cmd, p, inputPath)
	}

	if remote {
		return fmt.Errorf("URL input is only supported by PaddleOCR; download the document first")
	}

	// Handle PDF input — skip online OCR, use text extraction or scan
	if strings.EqualFold(filepath.Ext(inputPath), ".pdf") {
		return scanPDF(cmd, inputPath)
	}

	// ── Online OCR via LLM provider ──
	// Only activate when explicitly configured via defaults.ocr.provider
	// or --provider flag (p.Name non-empty), OR when type is ollama.
	// Global fallback (empty p.Name, type=openai) skips online mode.
	if provider.IsOnlineProvider(p) {
		// Model priority: --model flag > p.Model (from provider config)
		if model := selectedOCRModel(p); model != "" {
			p.Model = model
		}
		if p.Model == "" {
			return fmt.Errorf("model is required for online OCR: set via --model flag or providers.%s.model in config.yaml", p.Name)
		}
		text, err := provider.OCRImage(p, inputPath, ocrScanPrompt)
		if err != nil {
			return fmt.Errorf("online OCR failed: %w", err)
		}
		if writesToStdout(options.Shared.OutputDir) {
			printText(text)
			return nil
		}
		outPath := strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + ".md"
		if err := os.WriteFile(outPath, []byte(text+"\n"), 0644); err != nil {
			return fmt.Errorf("save output: %w", err)
		}
		ui.Eprintf("Saved: %s\n", outPath)
		if ocrScanPreview {
			ui.Print(text)
			if !strings.HasSuffix(text, "\n") {
				ui.Println()
			}
		}
		return nil
	}

	// Try to decode as image
	f, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	img, _, err := imgcodec.Decode(f)
	if err != nil {
		return fmt.Errorf("unsupported image format: %w\n\nSupported formats: JPEG, PNG, GIF, BMP, WebP, AVIF, HEIC, JXL", err)
	}

	return scanImage(cmd, img, inputPath)
}

func scanImage(cmd *cobra.Command, img image.Image, inputPath string) error {
	modelsDir := resolveModelsDir(options.ProviderNameOCR)
	engine, err := newOCREngine(modelsDir)
	if err != nil {
		return err
	}
	defer engine.Close()

	result, err := engine.Scan(img)
	if err != nil {
		return fmt.Errorf("OCR scan failed: %w", err)
	}

	// Apply spellcheck to final text and individual lines
	if ocrScanSpellcheck {
		result.Text = engine.SpellcheckText(result.Text)
		for pi := range result.Pages {
			for li := range result.Pages[pi].Lines {
				result.Pages[pi].Lines[li].Text = engine.SpellcheckText(result.Pages[pi].Lines[li].Text)
			}
		}
	}

	return saveOCRResult(cmd, result, inputPath)
}

// selectedOCRModel resolves the online OCR model with the established
// precedence: --model flag > global model flag > provider/default model.
func selectedOCRModel(p *provider.EffectiveProvider) string {
	if ocrScanModel != "" {
		return ocrScanModel
	}
	if options.Shared.Model != "" {
		return options.Shared.Model
	}
	if p != nil {
		return p.Model
	}
	return ""
}

// isRemoteInput reports whether inputPath is an HTTP(S) URL rather than a
// local file. PaddleOCR and Unlimited-OCR-2 accept remote URLs.
func isRemoteInput(inputPath string) bool {
	lower := strings.ToLower(strings.TrimSpace(inputPath))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
