package ocr

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/service"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

// scanWithPaddleOCR submits one document (local file or HTTP URL) to
// PaddleOCR-VL's async job API and writes the layout-aware Markdown result.
//
// The server handles layout analysis, reading order, tables and formulas, so no
// local text extraction or engine selection happens here. --model selects the
// OCR model; --json / --inject-json map to the API's optionalPayload object.
func scanWithPaddleOCR(cmd *cobra.Command, p *provider.EffectiveProvider, inputPath string) error {
	warnPaddleOCRIgnoredFlags(cmd)

	payload, inject, err := readOCRRequestBody()
	if err != nil {
		return err
	}
	model := paddleOCRModel(p)

	announced := false
	started := time.Now()
	lastState := ""
	lastExtracted := -1
	progress := func(ev provider.PaddleOCRProgress) {
		if !announced && ev.JobID != "" {
			ui.Eprintf("PaddleOCR job %s submitted; waiting for results...\n", ev.JobID)
			announced = true
		}
		elapsed := time.Since(started).Round(time.Second)
		switch ev.State {
		case "running":
			// Only print when the state or page count changes; no periodic
			// "still running" lines.
			if ev.State != lastState || ev.ExtractedPages != lastExtracted {
				if ev.TotalPages > 0 {
					ui.Eprintf("PaddleOCR: running, %d/%d page(s) extracted (%s elapsed)\n",
						ev.ExtractedPages, ev.TotalPages, elapsed)
				} else {
					ui.Eprintf("PaddleOCR: running (%s elapsed)\n", elapsed)
				}
			}
		case "done":
			if lastState != "done" {
				ui.Eprintf("PaddleOCR: job %s finished in %s\n", ev.JobID, elapsed)
			}
		}
		lastState = ev.State
		lastExtracted = ev.ExtractedPages
	}

	result, err := provider.PaddleOCRScan(p, inputPath, model, payload, inject, progress)
	if err != nil {
		return fmt.Errorf("PaddleOCR failed: %w", err)
	}
	if options.Shared.Verbose {
		ui.Eprintf("Recognized %d page(s) with %s (job %s)\n", len(result.Pages), model, result.JobID)
	}

	text := result.Markdown()
	if strings.TrimSpace(text) == "" {
		text = "(no text detected)"
	}

	if writesToStdout(options.Shared.OutputDir) {
		if hasPaddleImages(result) {
			ui.Eprintln("⚠ -o - keeps remote image URLs; images are not downloaded")
		}
		printText(text)
		return nil
	}

	base := paddleOutputBase(inputPath)
	assetDir := base + ".assets"
	text, saved, failed := localizePaddleImages(text, result, assetDir, filepath.Base(assetDir))
	for _, failure := range failed {
		ui.Eprintf("⚠ image not saved (link kept remote): %s\n", failure)
	}
	if len(saved) > 0 {
		ui.Eprintf("Saved: %d image(s) in %s\n", len(saved), filepath.Base(assetDir))
	}

	outPath := base + ".md"
	if err := os.WriteFile(outPath, []byte(text+"\n"), 0644); err != nil {
		return fmt.Errorf("save output: %w", err)
	}
	ui.Eprintf("Saved: %s\n", outPath)

	if ocrScanPreview {
		printText(text)
	}
	return nil
}

// paddleOCRModel resolves the model: --model > provider model > built-in default.
func paddleOCRModel(p *provider.EffectiveProvider) string {
	if ocrScanModel != "" {
		return ocrScanModel
	}
	if options.Shared.Model != "" {
		return options.Shared.Model
	}
	if p != nil && p.Model != "" {
		return p.Model
	}
	return provider.PaddleOCRDefaultModel
}

// paddleOutputBase returns the output path stem. Local files keep their
// directory; URL input writes next to the current directory.
func paddleOutputBase(inputPath string) string {
	if !isRemoteInput(inputPath) {
		return strings.TrimSuffix(inputPath, filepath.Ext(inputPath))
	}
	u, err := url.Parse(inputPath)
	if err == nil {
		name := path.Base(u.Path)
		if name == "" || name == "." || name == "/" {
			name = "ocr_result"
		}
		return strings.TrimSuffix(name, path.Ext(name))
	}
	return "ocr_result"
}

// localizePaddleImages downloads the images listed in the result's
// markdown.images maps and rewrites their Markdown references to local paths.
// A failed download falls back to the remote URL so the link still works.
func localizePaddleImages(markdown string, result *provider.PaddleOCRResult, assetDir, linkPrefix string) (
	string, []string, []string) {
	var saved []string
	var failed []string
	cache := map[string]string{}

	if result == nil {
		return markdown, saved, failed
	}
	for _, page := range result.Pages {
		for ref, remote := range page.Images {
			if strings.TrimSpace(ref) == "" || strings.TrimSpace(remote) == "" {
				continue
			}
			cacheKey := ref + "\x00" + remote
			if link, ok := cache[cacheKey]; ok {
				markdown = strings.ReplaceAll(markdown, ref, link)
				continue
			}

			rel := safeAssetPath(ref)
			dest := filepath.Join(assetDir, filepath.FromSlash(rel))
			if err := service.SaveResource(remote, dest); err != nil {
				failed = append(failed, fmt.Sprintf("%s: %v", remote, err))
				cache[cacheKey] = remote
				markdown = strings.ReplaceAll(markdown, ref, remote)
				continue
			}
			link := filepath.ToSlash(filepath.Join(linkPrefix, rel))
			cache[cacheKey] = link
			saved = append(saved, rel)
			markdown = strings.ReplaceAll(markdown, ref, link)
		}
	}
	return markdown, saved, failed
}

// safeAssetPath keeps an API-provided image path inside the asset directory.
func safeAssetPath(ref string) string {
	cleaned := path.Clean(strings.ReplaceAll(ref, "\\", "/"))
	if cleaned == "." || cleaned == "/" || strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		cleaned = path.Base(cleaned)
	}
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." {
		cleaned = "image"
	}
	return cleaned
}

// hasPaddleImages reports whether any page references an image.
func hasPaddleImages(result *provider.PaddleOCRResult) bool {
	if result == nil {
		return false
	}
	for _, page := range result.Pages {
		if len(page.Images) > 0 {
			return true
		}
	}
	return false
}

// flagsIgnoredByPaddleOCR lists ocr scan flags this async job API cannot honor.
var flagsIgnoredByPaddleOCR = []string{"prompt", "ask", "pages", "engine", "lang", "spellcheck", "purpose"}

func warnPaddleOCRIgnoredFlags(cmd *cobra.Command) {
	if cmd == nil {
		return
	}
	for _, name := range flagsIgnoredByPaddleOCR {
		flag := cmd.Flags().Lookup(name)
		if flag != nil && flag.Changed {
			ui.Eprintf("⚠ --%s has no effect on PaddleOCR\n", name)
		}
	}
}
