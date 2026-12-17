package ocr

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/martianzhang/aigc-cli/internal/fsutil"
	"github.com/martianzhang/aigc-cli/internal/imgcodec"
)

// CropUnlimitedImages crops image/chart blocks from their source page images
// using the model's normalized 0-1000 bboxes and sets each block's ImagePath to
// a Markdown link relative to the output file (linkPrefix + filename).
//
// Page images are aligned by output segment index. Missing/unreadable pages or
// invalid bboxes are reported as warnings and leave the block's placeholder
// text intact, so OCR still succeeds when cropping is unavailable.
func CropUnlimitedImages(doc *UnlimitedDocument, pageImages []string, assetsDir, linkPrefix string) (saved []string, warnings []string) {
	if doc == nil || !doc.HasImageBlocks() {
		return nil, nil
	}
	if len(pageImages) != doc.PageCount() {
		warnings = append(warnings, fmt.Sprintf(
			"Source has %d page(s) but OCR returned %d page segment(s); image crops may not align",
			len(pageImages), doc.PageCount()))
	}

	for pageIndex := range doc.Pages {
		page := &doc.Pages[pageIndex]
		hasCrop := false
		for _, block := range page.Blocks {
			if block.Type == "image" || block.Type == "chart" {
				hasCrop = true
				break
			}
		}
		if !hasCrop {
			continue
		}
		if pageIndex >= len(pageImages) || pageImages[pageIndex] == "" {
			warnings = append(warnings, fmt.Sprintf(
				"Image crop skipped in segment %d: no source page image", pageIndex))
			continue
		}
		src, err := decodeUnlimitedPageImage(pageImages[pageIndex])
		if err != nil {
			warnings = append(warnings, fmt.Sprintf(
				"Image crop skipped in segment %d: decode source page: %v", pageIndex, err))
			continue
		}

		for blockIndex := range page.Blocks {
			block := &page.Blocks[blockIndex]
			if block.Type != "image" && block.Type != "chart" {
				continue
			}
			if len(block.BBox) != 4 {
				warnings = append(warnings, fmt.Sprintf(
					"Image crop skipped in segment %d (layout %d): no valid bbox", pageIndex, blockIndex))
				continue
			}
			left, top, right, bottom := unlimitedCropBounds(block.BBox, src.Bounds())
			if left >= right || top >= bottom {
				warnings = append(warnings, fmt.Sprintf(
					"Image crop skipped in segment %d (layout %d): empty bbox", pageIndex, blockIndex))
				continue
			}

			name := fmt.Sprintf("page-%d-layout-%d.png", pageIndex, blockIndex)
			dstPath := filepath.Join(assetsDir, name)
			if err := saveUnlimitedCrop(src, left, top, right, bottom, dstPath); err != nil {
				warnings = append(warnings, fmt.Sprintf(
					"Image crop skipped in segment %d (layout %d): %v", pageIndex, blockIndex, err))
				continue
			}
			saved = append(saved, name)
			if linkPrefix != "" {
				block.ImagePath = filepath.ToSlash(filepath.Join(linkPrefix, name))
			} else {
				block.ImagePath = name
			}
		}
	}
	return saved, warnings
}

func decodeUnlimitedPageImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := imgcodec.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// unlimitedCropBounds converts a normalized 0-1000 bbox to pixel bounds inside
// bounds, matching the official converter's floor(left/top) / ceil(right/bottom).
func unlimitedCropBounds(bbox []int, bounds image.Rectangle) (left, top, right, bottom int) {
	width, height := bounds.Dx(), bounds.Dy()
	left = int(math.Floor(float64(bbox[0]) * float64(width) / 1000))
	top = int(math.Floor(float64(bbox[1]) * float64(height) / 1000))
	right = int(math.Ceil(float64(bbox[2]) * float64(width) / 1000))
	bottom = int(math.Ceil(float64(bbox[3]) * float64(height) / 1000))
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	if right > width {
		right = width
	}
	if bottom > height {
		bottom = height
	}
	return left, top, right, bottom
}

func saveUnlimitedCrop(src image.Image, left, top, right, bottom int, dstPath string) error {
	bounds := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, right-left, bottom-top))
	sourcePoint := image.Pt(bounds.Min.X+left, bounds.Min.Y+top)
	draw.Draw(dst, dst.Bounds(), src, sourcePoint, draw.Src)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return fmt.Errorf("encode crop: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return fmt.Errorf("create assets dir: %w", err)
	}
	if err := fsutil.WriteFileAtomic(dstPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("write crop: %w", err)
	}
	return nil
}
