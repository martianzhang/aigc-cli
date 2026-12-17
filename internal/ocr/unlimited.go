package ocr

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// UnlimitedDocument is the parsed form of Unlimited-OCR-2's layout markup
// (<PAGE><BLOCK>type[x1,y1,x2,y2]<FORK>text...). The model returns Markdown
// fragments per block rather than a ready-to-use Markdown document.
type UnlimitedDocument struct {
	Pages    []UnlimitedPage
	Warnings []string
}

// UnlimitedPage is one output page segment.
type UnlimitedPage struct {
	PageNum int
	Blocks  []UnlimitedBlock
}

// UnlimitedBlock is one parsed layout block.
type UnlimitedBlock struct {
	Type      string // normalized type (cross_text→text, append_text→text, append_table→table)
	RawType   string // type as emitted by the model
	Level     int    // heading level for titles; 0 when not present
	Text      string
	TableHTML string // populated for table blocks containing <table>
	BBox      []int  // normalized [x1, y1, x2, y2] in 0-1000; nil when absent/invalid
	ImagePath string // relative cropped image path for image/chart blocks; empty keeps placeholder
}

// UnlimitedMarkdownOptions controls Markdown rendering.
type UnlimitedMarkdownOptions struct {
	IncludeDecor bool // keep headers, footers and page numbers
	Incomplete   bool // response did not end with finish_reason=stop
}

var (
	unlimitedBlockRe = regexp.MustCompile(`(?s)^([A-Za-z_]+)((?:<[A-Z]+\d*>)*)\s*` +
		`\[\s*(-?\d+),\s*(-?\d+),\s*(-?\d+),\s*(-?\d+)\s*\]<FORK>(.*)$`)
	unlimitedLevelRe       = regexp.MustCompile(`<LEVEL(\d+)>`)
	unlimitedTableRe       = regexp.MustCompile(`(?i)<table\b`)
	unlimitedTableTagRe    = regexp.MustCompile(`(?is)<table\b[^>]*>.*?</table\s*>`)
	unlimitedTableCloseRe  = regexp.MustCompile(`(?i)</table\s*>$`)
	unlimitedRowRe         = regexp.MustCompile(`(?is)<tr\b[^>]*>.*?</tr\s*>`)
	unlimitedCellRe        = regexp.MustCompile(`(?is)<(?:td|th)\b[^>]*>.*?</(?:td|th)\s*>`)
	unlimitedColspanRe     = regexp.MustCompile(`(?i)\bcolspan\s*=\s*["']?(\d+)`)
	unlimitedTagRe         = regexp.MustCompile(`<[^>]+>`)
	unlimitedWhitespaceRe  = regexp.MustCompile(`\s+`)
	unlimitedEqNumberRe    = regexp.MustCompile(`^\(\d+[a-z]?\)$`)
	unlimitedBacktickRunRe = regexp.MustCompile("`+")
	unlimitedLeftWordRe    = regexp.MustCompile(`[A-Za-z0-9,.;:)\]]$`)
	unlimitedRightWordRe   = regexp.MustCompile(`^[A-Za-z0-9(\[]`)

	unlimitedBlockTypeMap = map[string]string{
		"cross_text":   "text",
		"append_text":  "text",
		"append_table": "table",
	}
	unlimitedMarkdownDecor = map[string]bool{
		"header":      true,
		"footer":      true,
		"page_number": true,
	}
	unlimitedMergeDecor = map[string]bool{
		"header":      true,
		"footer":      true,
		"page_number": true,
		"seal":        true,
	}
	unlimitedAppendFallbackTypes = map[string]map[string]bool{
		"append_text": {
			"text": true, "cross_text": true, "aside_text": true, "ref_text": true,
			"other": true, "algorithm": true,
		},
		"append_table": {"table": true},
	}
)

// ParseUnlimitedOCR parses Unlimited-OCR-2's raw markup into pages and blocks,
// then merges cross-page append_text / append_table fragments. The behavior
// follows Baidu's official to_json.py / to_markdown.py converters.
func ParseUnlimitedOCR(text string) *UnlimitedDocument {
	doc := &UnlimitedDocument{}
	if text == "" {
		return doc
	}

	segments := strings.Split(text, "<PAGE>")
	if len(segments) > 1 {
		if strings.TrimSpace(segments[0]) == "" {
			segments = segments[1:]
		} else {
			doc.Warnings = append(doc.Warnings, "Text before first <PAGE> retained as an extra segment")
		}
	}

	for pageIndex, segment := range segments {
		page := UnlimitedPage{PageNum: pageIndex}
		for _, raw := range strings.Split(segment, "<BLOCK>") {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			block := parseUnlimitedBlock(raw, pageIndex, doc)
			page.Blocks = append(page.Blocks, block)
		}
		doc.Pages = append(doc.Pages, page)
	}

	mergeUnlimitedCrossPageBlocks(doc.Pages)
	return doc
}

func parseUnlimitedBlock(raw string, pageIndex int, doc *UnlimitedDocument) UnlimitedBlock {
	raw = strings.TrimSpace(raw)
	match := unlimitedBlockRe.FindStringSubmatch(raw)
	if match == nil {
		doc.Warnings = append(doc.Warnings, fmt.Sprintf("Unrecognized block in segment %d; raw text retained", pageIndex))
		return UnlimitedBlock{Type: "unknown", RawType: "unknown", Text: raw}
	}

	rawType := match[1]
	tags := match[2]
	content := strings.TrimSpace(match[7])
	block := UnlimitedBlock{
		Type:    rawType,
		RawType: rawType,
		Text:    content,
	}
	if mapped, ok := unlimitedBlockTypeMap[rawType]; ok {
		block.Type = mapped
	}
	if m := unlimitedLevelRe.FindStringSubmatch(tags); m != nil {
		block.Level, _ = strconv.Atoi(m[1])
	}

	x1, _ := strconv.Atoi(match[3])
	y1, _ := strconv.Atoi(match[4])
	x2, _ := strconv.Atoi(match[5])
	y2, _ := strconv.Atoi(match[6])
	if x1 < 0 || x1 > x2 || x2 > 1000 || y1 < 0 || y1 > y2 || y2 > 1000 {
		doc.Warnings = append(doc.Warnings, fmt.Sprintf("Invalid bbox in segment %d; geometry omitted", pageIndex))
	} else {
		block.BBox = []int{x1, y1, x2, y2}
	}

	if block.Type == "table" && unlimitedTableRe.MatchString(content) {
		block.TableHTML = content
	}
	return block
}

type unlimitedBlockRef struct {
	page  int
	block int
	ok    bool
}

func mergeUnlimitedCrossPageBlocks(pages []UnlimitedPage) {
	tails := map[string]unlimitedBlockRef{
		"append_text":  {},
		"append_table": {},
	}
	for pageIndex := range pages {
		for _, appendType := range []string{"append_text", "append_table"} {
			headType := "cross_text"
			if appendType == "append_table" {
				headType = "table"
			}
			tail := tails[appendType]
			if !tail.ok {
				continue
			}
			index := -1
			for i := range pages[pageIndex].Blocks {
				if pages[pageIndex].Blocks[i].RawType == appendType {
					index = i
					break
				}
			}
			if index < 0 {
				continue
			}
			target := &pages[tail.page].Blocks[tail.block]
			block := pages[pageIndex].Blocks[index]
			if headType == "table" {
				previous := target.TableHTML
				if previous == "" {
					previous = target.Text
				}
				current := block.TableHTML
				if current == "" {
					current = block.Text
				}
				merged := mergeUnlimitedTableHTML(previous, current)
				if unlimitedTableRe.MatchString(merged) {
					target.TableHTML = merged
				}
				target.Text = merged
			} else {
				target.Text = joinUnlimitedCrossText(target.Text, block.Text)
			}
			blocks := pages[pageIndex].Blocks
			blocks = append(blocks[:index], blocks[index+1:]...)
			pages[pageIndex].Blocks = blocks
		}

		for _, appendType := range []string{"append_text", "append_table"} {
			headType := "cross_text"
			if appendType == "append_table" {
				headType = "table"
			}
			blocks := pages[pageIndex].Blocks
			explicit := -1
			for i := len(blocks) - 1; i >= 0; i-- {
				if blocks[i].RawType == headType {
					explicit = i
					break
				}
			}
			fallback := -1
			allowed := unlimitedAppendFallbackTypes[appendType]
			for i := len(blocks) - 1; i >= 0; i-- {
				if allowed[blocks[i].Type] && !unlimitedMergeDecor[blocks[i].Type] {
					fallback = i
					break
				}
			}
			index := explicit
			if index < 0 {
				index = fallback
			}
			if index >= 0 {
				tails[appendType] = unlimitedBlockRef{page: pageIndex, block: index, ok: true}
			} else {
				tails[appendType] = unlimitedBlockRef{}
			}
		}
	}
}

func joinUnlimitedCrossText(left, right string) string {
	left = strings.TrimRightFunc(left, unicode.IsSpace)
	right = strings.TrimLeftFunc(right, unicode.IsSpace)
	if left != "" && right != "" &&
		unlimitedLeftWordRe.MatchString(left) && unlimitedRightWordRe.MatchString(right) {
		return left + " " + right
	}
	return left + right
}

func mergeUnlimitedTableHTML(previous, current string) string {
	if !unlimitedTableRe.MatchString(previous) || !unlimitedTableRe.MatchString(current) {
		return previous + "\n" + current
	}
	first := unlimitedTableTagRe.FindStringIndex(previous)
	second := unlimitedTableTagRe.FindStringIndex(current)
	if first == nil || second == nil {
		return previous + "\n" + current
	}
	rowsA := unlimitedRowRe.FindAllString(previous[first[0]:first[1]], -1)
	rowsB := unlimitedRowRe.FindAllString(current[second[0]:second[1]], -1)
	if len(rowsA) == 0 || len(rowsB) == 0 {
		return previous + "\n" + current
	}

	duplicate := 0
	limit := len(rowsA)
	if len(rowsB) < limit {
		limit = len(rowsB)
	}
	if limit > 5 {
		limit = 5
	}
	for i := 0; i < limit; i++ {
		cellsA := unlimitedCellRe.FindAllString(rowsA[i], -1)
		cellsB := unlimitedCellRe.FindAllString(rowsB[i], -1)
		if len(cellsA) == 0 || len(cellsA) != len(cellsB) {
			break
		}
		same := true
		for j := range cellsA {
			sigA := unlimitedCellSignature(cellsA[j])
			sigB := unlimitedCellSignature(cellsB[j])
			if sigA != sigB {
				same = false
				break
			}
		}
		if !same {
			break
		}
		duplicate++
	}
	var appendRows strings.Builder
	for _, row := range rowsB[duplicate:] {
		appendRows.WriteString(row)
	}
	if appendRows.Len() == 0 {
		return previous
	}
	table := previous[first[0]:first[1]]
	closeLoc := unlimitedTableCloseRe.FindStringIndex(table)
	if closeLoc == nil {
		return previous + "\n" + current
	}
	merged := table[:closeLoc[0]] + appendRows.String() + table[closeLoc[0]:]
	return previous[:first[0]] + merged + previous[first[1]:]
}

func unlimitedCellSignature(cell string) string {
	colspan := "1"
	if m := unlimitedColspanRe.FindStringSubmatch(cell); m != nil {
		colspan = m[1]
	}
	return unlimitedHTMLText(cell) + "\x00" + colspan
}

func unlimitedHTMLText(value string) string {
	stripped := unlimitedTagRe.ReplaceAllString(value, "")
	unescaped := html.UnescapeString(stripped)
	return unlimitedWhitespaceRe.ReplaceAllString(unescaped, "")
}

// PageCount reports the number of parsed output pages.
func (d *UnlimitedDocument) PageCount() int {
	if d == nil {
		return 0
	}
	return len(d.Pages)
}

// HasImageBlocks reports whether any page contains an image or chart block
// that could be cropped from the source page image.
func (d *UnlimitedDocument) HasImageBlocks() bool {
	if d == nil {
		return false
	}
	for _, page := range d.Pages {
		for _, block := range page.Blocks {
			if block.Type == "image" || block.Type == "chart" {
				return true
			}
		}
	}
	return false
}

// Markdown renders the parsed document as Markdown following Baidu's official
// to_markdown.py conventions.
func (d *UnlimitedDocument) Markdown(opts UnlimitedMarkdownOptions) string {
	if d == nil {
		return ""
	}
	parts := make([]string, 0, len(d.Pages))
	if opts.Incomplete {
		parts = append(parts, "> WARNING: Incomplete model response; content may be truncated.")
	}
	for _, page := range d.Pages {
		for _, block := range page.Blocks {
			if !opts.IncludeDecor && unlimitedMarkdownDecor[block.Type] {
				continue
			}
			if content := renderUnlimitedBlock(block); content != "" {
				parts = append(parts, content)
			}
		}
	}
	return strings.TrimRightFunc(strings.Join(parts, "\n\n"), unicode.IsSpace)
}

// quoteUnlimitedImagePath percent-encodes a relative asset path like Python's
// urllib.parse.quote(path, safe="/.-_~").
func quoteUnlimitedImagePath(path string) string {
	const upperHex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		c := path[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '/' || c == '.' || c == '-' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[c>>4])
		b.WriteByte(upperHex[c&0x0f])
	}
	return b.String()
}

func renderUnlimitedBlock(block UnlimitedBlock) string {
	kind := block.Type
	if kind == "" {
		kind = "unknown"
	}
	text := block.Text
	switch kind {
	case "title":
		level := block.Level
		if level == 0 {
			level = 1
		}
		if level < 1 {
			level = 1
		} else if level > 6 {
			level = 6
		}
		lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
		return strings.Repeat("#", level) + " " + strings.Join(lines, " ")
	case "table":
		if block.TableHTML != "" {
			return block.TableHTML
		}
		return text
	case "equation":
		if unlimitedEqNumberRe.MatchString(strings.TrimSpace(text)) {
			return text
		}
		if strings.HasPrefix(text, "$$") && strings.HasSuffix(text, "$$") {
			if len(text) >= 4 {
				text = strings.TrimSpace(text[2 : len(text)-2])
			} else {
				text = ""
			}
		} else if strings.HasPrefix(text, `\[`) && strings.HasSuffix(text, `\]`) {
			if len(text) >= 4 {
				text = strings.TrimSpace(text[2 : len(text)-2])
			} else {
				text = ""
			}
		}
		return "$$\n" + text + "\n$$"
	case "algorithm":
		if strings.HasPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "```") {
			return text
		}
		maxRun := 0
		for _, run := range unlimitedBacktickRunRe.FindAllString(text, -1) {
			if len(run) > maxRun {
				maxRun = len(run)
			}
		}
		fenceLen := 3
		if 1+maxRun > fenceLen {
			fenceLen = 1 + maxRun
		}
		fence := strings.Repeat("`", fenceLen)
		return fence + "\n" + text + "\n" + fence
	case "image", "chart":
		if block.ImagePath != "" {
			alt := strings.Join(strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n"), " ")
			alt = strings.ReplaceAll(alt, "\\", "\\\\")
			alt = strings.ReplaceAll(alt, "[", "\\[")
			alt = strings.ReplaceAll(alt, "]", "\\]")
			if alt == "" {
				alt = "Image"
			}
			return "![" + alt + "](" + quoteUnlimitedImagePath(block.ImagePath) + ")"
		}
		const placeholder = "[Image region: crop not exported; original page image required.]"
		if text != "" {
			return text + "\n\n" + placeholder
		}
		return placeholder
	default:
		return text
	}
}
