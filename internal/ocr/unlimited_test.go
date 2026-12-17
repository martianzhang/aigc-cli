package ocr

import (
	"strings"
	"testing"
)

const unlimitedSampleMarkup = `<PAGE><BLOCK>title<LEVEL2>[10, 10, 500, 40]<FORK>First
Title
<BLOCK>text[10, 50, 500, 100]<FORK>Hello world
<BLOCK>header[0, 0, 100, 10]<FORK>Page header
<BLOCK>table[10, 100, 500, 300]<FORK><table><tr><td>A</td><td>B</td></tr></table>
<BLOCK>equation[10, 310, 500, 350]<FORK>\[a^2+b^2=c^2\]
<BLOCK>equation[10, 360, 500, 380]<FORK>(1)
<BLOCK>algorithm[10, 390, 500, 450]<FORK>if x:
    return ` + "`y`" + `
<BLOCK>image[10, 460, 500, 500]<FORK>Caption
<BLOCK>chart[10, 510, 500, 550]<FORK>
<BLOCK>image[10, 560, 500, 580]<FORK>
<BLOCK>cross_text[10, 600, 500, 640]<FORK>continued
<PAGE><BLOCK>append_text[10, 10, 500, 30]<FORK> line
<BLOCK>append_table[10, 40, 500, 80]<FORK><table><tr><td>A</td><td>B</td></tr><tr><td>C</td><td>D</td></tr></table>
<BLOCK>text[10, 90, 500, 130]<FORK>New page text`

const unlimitedSampleMarkdown = `## First Title

Hello world

<table><tr><td>A</td><td>B</td></tr><tr><td>C</td><td>D</td></tr></table>

$$
a^2+b^2=c^2
$$

(1)

` + "```" + `
if x:
    return ` + "`y`" + `
` + "```" + `

Caption

[Image region: crop not exported; original page image required.]

[Image region: crop not exported; original page image required.]

[Image region: crop not exported; original page image required.]

continued line

New page text`

func TestParseUnlimitedOCRMarkdownMatchesOfficialConverter(t *testing.T) {
	doc := ParseUnlimitedOCR(unlimitedSampleMarkup)
	if doc.PageCount() != 2 {
		t.Fatalf("PageCount() = %d, want 2", doc.PageCount())
	}
	if len(doc.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", doc.Warnings)
	}
	got := doc.Markdown(UnlimitedMarkdownOptions{})
	if got != unlimitedSampleMarkdown {
		t.Errorf("Markdown mismatch:\ngot:\n%s\nwant:\n%s", got, unlimitedSampleMarkdown)
	}
}

func TestUnlimitedMarkdownIncompleteAndDecor(t *testing.T) {
	doc := ParseUnlimitedOCR(`<PAGE><BLOCK>header[0, 0, 100, 10]<FORK>Header
<BLOCK>title[10, 10, 500, 40]<FORK>Plain title
<BLOCK>footer[0, 900, 100, 999]<FORK>Footer`)
	got := doc.Markdown(UnlimitedMarkdownOptions{IncludeDecor: true, Incomplete: true})
	want := "> WARNING: Incomplete model response; content may be truncated.\n\n" +
		"Header\n\n# Plain title\n\nFooter"
	if got != want {
		t.Errorf("Markdown = %q, want %q", got, want)
	}

	got = doc.Markdown(UnlimitedMarkdownOptions{})
	if strings.Contains(got, "Header") || strings.Contains(got, "Footer") {
		t.Errorf("decor should be omitted by default: %q", got)
	}
}

func TestParseUnlimitedOCREdgeCases(t *testing.T) {
	if got := ParseUnlimitedOCR("").Markdown(UnlimitedMarkdownOptions{}); got != "" {
		t.Errorf("empty input Markdown = %q, want empty", got)
	}

	doc := ParseUnlimitedOCR("preamble\n<PAGE><BLOCK>unknown raw text")
	if len(doc.Warnings) == 0 {
		t.Error("expected warnings for text before <PAGE> and unrecognized block")
	}
	got := doc.Markdown(UnlimitedMarkdownOptions{})
	if !strings.Contains(got, "preamble") || !strings.Contains(got, "unknown raw text") {
		t.Errorf("raw text should be retained, got %q", got)
	}

	doc = ParseUnlimitedOCR(`<PAGE><BLOCK>text[2000, 0, 100, 10]<FORK>bad bbox`)
	if len(doc.Warnings) == 0 {
		t.Error("expected invalid bbox warning")
	}
	if got := doc.Markdown(UnlimitedMarkdownOptions{}); !strings.Contains(got, "bad bbox") {
		t.Errorf("invalid bbox block text lost: %q", got)
	}
}

func TestJoinUnlimitedCrossText(t *testing.T) {
	tests := []struct {
		left, right, want string
	}{
		{"hello", "world", "hello world"},
		{"中文", "继续", "中文继续"},
		{"hello ", " world", "hello world"},
		{"end.", "Next", "end. Next"},
	}
	for _, tc := range tests {
		if got := joinUnlimitedCrossText(tc.left, tc.right); got != tc.want {
			t.Errorf("joinUnlimitedCrossText(%q, %q) = %q, want %q", tc.left, tc.right, got, tc.want)
		}
	}
}
