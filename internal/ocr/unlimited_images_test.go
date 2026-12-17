package ocr

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUnlimitedTestImage(t *testing.T, width, height int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	// Paint a blue inner block so the cropped region is distinguishable.
	for y := 50; y < 150; y++ {
		for x := 10; x < 50; x++ {
			img.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "page.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCropUnlimitedImages(t *testing.T) {
	src := writeUnlimitedTestImage(t, 100, 200)
	doc := ParseUnlimitedOCR(`<PAGE><BLOCK>image[100, 250, 500, 750]<FORK>Figure 1` +
		`<BLOCK>chart[0, 0, 1000, 1000]<FORK>`)
	assetsDir := filepath.Join(t.TempDir(), "doc.assets")
	saved, warnings := CropUnlimitedImages(doc, []string{src}, assetsDir, "doc.assets")
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(saved) != 2 {
		t.Fatalf("saved = %v, want 2 crops", saved)
	}
	if doc.Pages[0].Blocks[0].ImagePath != "doc.assets/page-0-layout-0.png" {
		t.Errorf("ImagePath = %q", doc.Pages[0].Blocks[0].ImagePath)
	}

	cropPath := filepath.Join(assetsDir, "page-0-layout-0.png")
	f, err := os.Open(cropPath)
	if err != nil {
		t.Fatalf("open crop: %v", err)
	}
	defer f.Close()
	crop, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode crop: %v", err)
	}
	if got := crop.Bounds().Size(); got.X != 40 || got.Y != 100 {
		t.Errorf("crop size = %v, want 40x100", got)
	}
	r, g, b, _ := crop.At(10, 10).RGBA()
	if r>>8 != 0 || g>>8 != 0 || b>>8 != 255 {
		t.Errorf("crop pixel = %d,%d,%d, want blue", r>>8, g>>8, b>>8)
	}

	md := doc.Markdown(UnlimitedMarkdownOptions{})
	wantParts := []string{
		"![Figure 1](doc.assets/page-0-layout-0.png)",
		"![Image](doc.assets/page-0-layout-1.png)",
	}
	for _, want := range wantParts {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "[Image region: crop not exported") {
		t.Errorf("placeholder should be replaced after cropping:\n%s", md)
	}
}

func TestCropUnlimitedImagesWarnings(t *testing.T) {
	src := writeUnlimitedTestImage(t, 100, 100)

	t.Run("page count mismatch and missing page", func(t *testing.T) {
		doc := ParseUnlimitedOCR(`<PAGE><BLOCK>image[0, 0, 500, 500]<FORK>` +
			`<PAGE><BLOCK>image[0, 0, 500, 500]<FORK>`)
		saved, warnings := CropUnlimitedImages(doc, []string{src}, t.TempDir(), "doc.assets")
		if len(saved) != 1 {
			t.Errorf("saved = %v, want 1", saved)
		}
		joined := strings.Join(warnings, "\n")
		if !strings.Contains(joined, "may not align") || !strings.Contains(joined, "no source page image") {
			t.Errorf("warnings = %v", warnings)
		}
	})

	t.Run("no bbox and empty bbox", func(t *testing.T) {
		doc := ParseUnlimitedOCR(`<PAGE><BLOCK>image[2000, 0, 100, 10]<FORK>bad` +
			`<BLOCK>image[100, 100, 100, 200]<FORK>empty`)
		saved, warnings := CropUnlimitedImages(doc, []string{src}, t.TempDir(), "doc.assets")
		if len(saved) != 0 {
			t.Errorf("saved = %v, want none", saved)
		}
		joined := strings.Join(warnings, "\n")
		if !strings.Contains(joined, "no valid bbox") || !strings.Contains(joined, "empty bbox") {
			t.Errorf("warnings = %v", warnings)
		}
		if !strings.Contains(doc.Markdown(UnlimitedMarkdownOptions{}), "[Image region: crop not exported") {
			t.Error("placeholder should remain when crop is skipped")
		}
	})

	t.Run("missing or unreadable page", func(t *testing.T) {
		doc := ParseUnlimitedOCR(`<PAGE><BLOCK>image[0, 0, 500, 500]<FORK>`)
		if _, warnings := CropUnlimitedImages(doc, []string{filepath.Join(t.TempDir(), "missing.png")}, t.TempDir(), "doc.assets"); len(warnings) == 0 {
			t.Error("expected decode warning")
		}
		if _, warnings := CropUnlimitedImages(doc, nil, t.TempDir(), "doc.assets"); len(warnings) == 0 {
			t.Error("expected missing page warning")
		}
	})
}

func TestUnlimitedMarkdownEscapesImagePathAndAlt(t *testing.T) {
	doc := ParseUnlimitedOCR(`<PAGE><BLOCK>image[0, 0, 500, 500]<FORK>a [b] \ c`)
	doc.Pages[0].Blocks[0].ImagePath = "doc.assets/a b[1].png"
	got := doc.Markdown(UnlimitedMarkdownOptions{})
	want := `![a \[b\] \\ c](doc.assets/a%20b%5B1%5D.png)`
	if got != want {
		t.Errorf("markdown = %q, want %q", got, want)
	}
}

func TestHasImageBlocks(t *testing.T) {
	if ParseUnlimitedOCR(`<PAGE><BLOCK>text[0, 0, 1, 1]<FORK>hi`).HasImageBlocks() {
		t.Error("text-only document should not report image blocks")
	}
	if !ParseUnlimitedOCR(`<PAGE><BLOCK>chart[0, 0, 1, 1]<FORK>`).HasImageBlocks() {
		t.Error("chart block should report image blocks")
	}
}
