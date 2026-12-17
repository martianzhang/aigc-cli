package image

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/martianzhang/aigc-cli/internal/fsutil"
	"github.com/martianzhang/aigc-cli/internal/options"
	"github.com/martianzhang/aigc-cli/internal/provider"
	"github.com/martianzhang/aigc-cli/internal/reqbuild"
	"github.com/martianzhang/aigc-cli/internal/service"
	"github.com/martianzhang/aigc-cli/internal/ui"
)

// svgProviderName deliberately is not in options.CmdProviderMap: --svg mode
// does not inherit defaults.image provider/model; the user selects a suitable
// image-to-SVG backend with -P/-m (e.g. -P baidu -m unlimited-svg).
const svgProviderName = "svg"

func runImageSVG(cmd *cobra.Command) error {
	if err := validateImageSVGFlags(cmd); err != nil {
		return err
	}
	if math.IsNaN(genTemperature) || math.IsInf(genTemperature, 0) || genTemperature < 0 || genTemperature > 1 {
		return fmt.Errorf("invalid --temperature %v: must be between 0 and 1", genTemperature)
	}
	if genMaxOutput < 1 || genMaxOutput > provider.UnlimitedSVGMaxTokens {
		return fmt.Errorf("invalid --max-output %d: must be between 1 and %d", genMaxOutput, provider.UnlimitedSVGMaxTokens)
	}

	p := options.Shared.ResolveProvider(svgProviderName)
	opts := provider.UnlimitedSVGOptions{Temperature: genTemperature, MaxTokens: genMaxOutput}
	endpoint, body, err := provider.PrepareUnlimitedSVGRequest(p, genImageURLs, opts)
	if err != nil {
		return err
	}

	if genDryRun {
		plan := &reqbuild.Plan{
			Method: http.MethodPost,
			URL:    endpoint,
			Body:   body,
			Stream: true,
		}
		curl, err := plan.RenderCurlsErr(p.APIKey)
		if err != nil {
			return err
		}
		ui.Println(curl)
		return nil
	}

	result, err := provider.UnlimitedSVGScan(p, genImageURLs, opts)
	if err != nil {
		return fmt.Errorf("SVG conversion failed: %w", err)
	}
	if !result.Complete {
		if result.FinishReason != "" {
			ui.Eprintf("⚠ response finished with %s; SVG may be incomplete\n", result.FinishReason)
		} else {
			ui.Eprintf("⚠ response did not end with finish_reason=stop; SVG may be incomplete\n")
		}
	}

	svg, err := provider.ExtractUnlimitedSVG(result.Content)
	if err != nil {
		if !result.Complete {
			return fmt.Errorf("Unlimited-SVG response was truncated: %w", err)
		}
		return fmt.Errorf("Unlimited-SVG returned invalid output: %w", err)
	}

	if options.Shared.Verbose {
		ui.Eprintf("Generated SVG with %s (id %s)\n", result.Model, result.ID)
		if result.Usage != nil && result.Usage.TotalTokens > 0 {
			ui.Eprintf("Tokens: %d in / %d out\n",
				result.Usage.PromptTokens, result.Usage.CompletionTokens)
		}
	}

	outDir := options.Shared.OutputDir
	if outDir == "" {
		outDir = "."
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	outPath := svgOutputPath(genImageURLs, outDir)
	if err := fsutil.WriteFileAtomic(outPath, []byte(svg+"\n"), 0644); err != nil {
		return fmt.Errorf("save SVG: %w", err)
	}
	ui.Printf("Saved: %s\n", outPath)

	if genPreview {
		if err := service.OpenWithSystemDefault(outPath); err != nil {
			ui.Eprintf("Warning: preview failed: %v\n", err)
		}
	}
	return nil
}

func validateImageSVGFlags(cmd *cobra.Command) error {
	if len(genImageURLs) == 0 {
		return fmt.Errorf("--image-url is required in --svg mode")
	}
	if genCompress != "" {
		return fmt.Errorf("--compress cannot be used with --svg")
	}
	if genPrompt != "" {
		return fmt.Errorf("--prompt cannot be used with --svg (SVG mode uses a fixed prompt)")
	}
	if cmd == nil {
		return nil
	}
	for _, item := range []struct {
		flag  string
		label string
	}{
		{"edit", "--edit"},
		{"decode", "--decode"},
		{"prompt", "--prompt"},
		{"mask-url", "--mask-url"},
		{"json", "--json"},
		{"inject-json", "--inject-json"},
		{"output-format", "--output-format"},
	} {
		if f := cmd.Flags().Lookup(item.flag); f != nil && f.Changed {
			return fmt.Errorf("%s cannot be used with --svg", item.label)
		}
	}
	if cmd.Flags().Changed("number") && genN > 1 {
		return fmt.Errorf("--number cannot be greater than 1 with --svg")
	}
	return nil
}

// svgOutputPath derives <stem>.svg from the first input in the output
// directory. Local paths, HTTP(S) URLs and data URIs are handled; URLs without
// a usable path segment fall back to output.svg.
func svgOutputPath(inputs []string, outDir string) string {
	stem := svgOutputStem(inputs)
	if outDir == "" {
		outDir = "."
	}
	return filepath.Join(outDir, stem+".svg")
}

func svgOutputStem(inputs []string) string {
	if len(inputs) == 0 {
		return "output"
	}
	input := strings.TrimSpace(inputs[0])
	if input == "" {
		return "output"
	}
	lower := strings.ToLower(input)
	var base string
	switch {
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		if u, err := url.Parse(input); err == nil {
			candidate := path.Base(u.Path)
			if candidate != "." && candidate != "/" && candidate != "" {
				if decoded, err := url.PathUnescape(candidate); err == nil {
					candidate = decoded
				}
				base = candidate
			}
		}
	case strings.HasPrefix(lower, "data:"):
		base = ""
	default:
		base = filepath.Base(input)
	}
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "output"
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return sanitizeSVGStem(stem)
}

var svgWindowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func sanitizeSVGStem(stem string) string {
	mapped := strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '|', '?', '*', '/', '\\':
			return '_'
		}
		if r < 32 {
			return '_'
		}
		return r
	}, stem)
	mapped = strings.TrimRight(mapped, " .")
	if mapped == "" || mapped == "." || mapped == ".." {
		return "output"
	}
	base := mapped
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	if svgWindowsReserved[strings.ToUpper(base)] {
		mapped = "_" + mapped
	}
	return mapped
}
