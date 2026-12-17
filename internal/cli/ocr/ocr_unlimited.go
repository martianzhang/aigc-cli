package ocr

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/fsutil"
	"github.com/martianzhang/aigc-cli/internal/imgcodec"
	"github.com/martianzhang/aigc-cli/internal/ocr"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/pdf"
	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/service"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

// scanWithUnlimitedOCR2 sends one image/PDF/URL to Baidu Qianfan's
// Unlimited-OCR-2 chat endpoint, converts its layout markup to Markdown and
// writes the result with the same output conventions as other online OCR paths.
func scanWithUnlimitedOCR2(cmd *cobra.Command, p *provider.EffectiveProvider, inputPath string) error {
	warnUnlimitedOCR2IgnoredFlags(cmd)

	result, err := provider.UnlimitedOCR2Scan(p, inputPath)
	if err != nil {
		return fmt.Errorf("Unlimited-OCR-2 failed: %w", err)
	}

	document := ocr.ParseUnlimitedOCR(result.Content)
	for _, warning := range document.Warnings {
		ui.Eprintf("⚠ %s\n", warning)
	}
	if !writesToStdout(options.Shared.OutputDir) && document.HasImageBlocks() {
		cropUnlimitedOCR2Images(inputPath, document)
	}
	markdown := document.Markdown(ocr.UnlimitedMarkdownOptions{Incomplete: !result.Complete})
	if !result.Complete {
		if result.FinishReason != "" {
			ui.Eprintf("⚠ response finished with %s; output may be truncated\n", result.FinishReason)
		} else {
			ui.Eprintf("⚠ response did not end with finish_reason=stop; output may be truncated\n")
		}
	}
	if options.Shared.Verbose {
		ui.Eprintf("Recognized %d page(s) with %s (id %s)\n",
			document.PageCount(), provider.UnlimitedOCR2Model, result.ID)
		if result.Usage != nil && result.Usage.TotalTokens > 0 {
			ui.Eprintf("Tokens: %d in / %d out\n",
				result.Usage.PromptTokens, result.Usage.CompletionTokens)
		}
	}

	if strings.TrimSpace(markdown) == "" {
		markdown = "(no text detected)"
	}

	if writesToStdout(options.Shared.OutputDir) {
		printText(markdown)
		return nil
	}

	outPath := paddleOutputBase(inputPath) + ".md"
	if err := os.WriteFile(outPath, []byte(markdown+"\n"), 0644); err != nil {
		return fmt.Errorf("save output: %w", err)
	}
	ui.Eprintf("Saved: %s\n", outPath)

	if ocrScanPreview {
		printText(markdown)
	}
	return nil
}

// cropUnlimitedOCR2Images loads the source page image(s) and crops image/chart
// blocks into <name>.assets/ next to the Markdown output, rewriting links in
// the parsed document. Failures are warnings; OCR output is still written.
func cropUnlimitedOCR2Images(inputPath string, document *ocr.UnlimitedDocument) {
	base := paddleOutputBase(inputPath)
	assetDir := base + ".assets"
	pageImages, cleanup, loadWarnings := unlimitedOCR2PageImages(inputPath)
	if cleanup != nil {
		defer cleanup()
	}
	for _, warning := range loadWarnings {
		ui.Eprintf("⚠ %s\n", warning)
	}
	if len(pageImages) == 0 {
		return
	}
	saved, warnings := ocr.CropUnlimitedImages(document, pageImages, assetDir, filepath.Base(assetDir))
	for _, warning := range warnings {
		ui.Eprintf("⚠ %s\n", warning)
	}
	if len(saved) > 0 {
		ui.Eprintf("Saved: %d image(s) in %s\n", len(saved), filepath.Base(assetDir))
	}
}

// unlimitedOCR2PageImages returns the source page images used for cropping.
// Local images are used directly; PDFs are rendered to PNG pages with mutool;
// HTTP(S) inputs are downloaded first. The returned cleanup may be nil.
func unlimitedOCR2PageImages(inputPath string) ([]string, func(), []string) {
	trimmed := strings.TrimSpace(inputPath)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		data, err := service.FetchBytes(trimmed)
		if err != nil {
			return nil, nil, []string{fmt.Sprintf("download source for image crops: %v", err)}
		}
		tmpDir, err := os.MkdirTemp("", "aigc-cli-ocr2-src-*")
		if err != nil {
			return nil, nil, []string{fmt.Sprintf("create temp dir for image crops: %v", err)}
		}
		cleanup := func() { _ = os.RemoveAll(tmpDir) }
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			srcPath := filepath.Join(tmpDir, "source.pdf")
			if err := fsutil.WriteFileAtomic(srcPath, data, 0644); err != nil {
				cleanup()
				return nil, nil, []string{fmt.Sprintf("save source PDF: %v", err)}
			}
			images, err := pdf.RenderToImages(srcPath, tmpDir, 300)
			if err != nil {
				cleanup()
				return nil, nil, []string{fmt.Sprintf("render PDF pages for image crops: %v", err)}
			}
			return images, cleanup, nil
		}
		ext := imgcodec.SniffImageExt(data)
		if ext == "" {
			ext = ".img"
		}
		srcPath := filepath.Join(tmpDir, "source"+ext)
		if err := fsutil.WriteFileAtomic(srcPath, data, 0644); err != nil {
			cleanup()
			return nil, nil, []string{fmt.Sprintf("save source image for image crops: %v", err)}
		}
		return []string{srcPath}, cleanup, nil
	}

	if isUnlimitedPDFPath(trimmed) {
		tmpDir, err := os.MkdirTemp("", "aigc-cli-ocr2-pdf-*")
		if err != nil {
			return nil, nil, []string{fmt.Sprintf("create temp dir for image crops: %v", err)}
		}
		cleanup := func() { _ = os.RemoveAll(tmpDir) }
		images, err := pdf.RenderToImages(trimmed, tmpDir, 300)
		if err != nil {
			cleanup()
			return nil, nil, []string{fmt.Sprintf("render PDF pages for image crops: %v", err)}
		}
		return images, cleanup, nil
	}

	return []string{trimmed}, nil, nil
}

func isUnlimitedPDFPath(path string) bool {
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 5)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF {
		return false
	}
	return string(buf[:n]) == "%PDF-"
}

// flagsIgnoredByUnlimitedOCR2 lists flags that Unlimited-OCR-2 does not use.
var flagsIgnoredByUnlimitedOCR2 = []string{
	"prompt", "ask", "lang", "pages", "engine", "spellcheck", "json", "inject-json", "purpose",
}

func warnUnlimitedOCR2IgnoredFlags(cmd *cobra.Command) {
	if cmd == nil {
		return
	}
	for _, name := range flagsIgnoredByUnlimitedOCR2 {
		flag := cmd.Flags().Lookup(name)
		if flag != nil && flag.Changed {
			ui.Eprintf("⚠ --%s has no effect on Unlimited-OCR-2\n", name)
		}
	}
}
