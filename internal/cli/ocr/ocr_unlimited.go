package ocr

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/ocr"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/provider"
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
	markdown := document.Markdown(ocr.UnlimitedMarkdownOptions{Incomplete: !result.Complete})
	for _, warning := range document.Warnings {
		ui.Eprintf("⚠ %s\n", warning)
	}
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
