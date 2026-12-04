package pdf

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Hebrew is drawn: a font with Hebrew glyphs is embedded, the letters reach the page, and a
// Hebrew run inside a left-to-right line is drawn right to left beside the Latin around it.
func TestHebrewIsDrawnInALeftToRightDocument(t *testing.T) {
	lines := renderLines(t, `<document><page>
<div>Club שלום Jerusalem</div>
<div>Club שלום 17</div>
</page></document>`)

	if len(lines) != 2 {
		t.Fatalf("expected two drawn lines, got %+v", lines)
	}

	// Drawn left to right: the Latin word, then the Hebrew word with its letters reversed
	// (the first letter, ש, rightmost), then the Latin word after it.
	if lines[0].text != "Club םולש Jerusalem" {
		t.Fatalf("drawn %q, want %q", lines[0].text, "Club םולש Jerusalem")
	}

	// A number after a Hebrew word belongs to its run: it is drawn to the word's left.
	if lines[1].text != "Club 17 םולש" {
		t.Fatalf("drawn %q, want %q", lines[1].text, "Club 17 םולש")
	}

	// Left-aligned: the line starts at the page's left edge.
	if lines[0].x != 0 {
		t.Fatalf("a left-to-right line starts at x=%.1f", lines[0].x)
	}
}

// A right-to-left document draws every line right to left: the line starts at the right
// margin, a Hebrew word comes before (to the right of) the number that follows it, and the
// number keeps its own digit order.
func TestARightToLeftDocumentReadsRightToLeft(t *testing.T) {
	lines := renderLines(t, `<document dir="rtl"><page padding="40">
<div>סה״כ 134.24</div>
<div>T/2026/00741</div>
<div>מועדון Padel Club ₪745.76</div>
</page></document>`)

	if len(lines) != 3 {
		t.Fatalf("expected three drawn lines, got %+v", lines)
	}

	if lines[0].text != "134.24 כ״הס" {
		t.Fatalf("drawn %q, want %q", lines[0].text, "134.24 כ״הס")
	}
	if lines[1].text != "T/2026/00741" {
		t.Fatalf("a Latin line in a right-to-left document drawn %q", lines[1].text)
	}

	// Latin words and an amount inside a Hebrew line keep their own order, to the Hebrew's left.
	if lines[2].text != "Padel Club ₪745.76 ןודעומ" {
		t.Fatalf("drawn %q, want %q", lines[2].text, "Padel Club ₪745.76 ןודעומ")
	}

	// Aligned to the right margin (595 - 40), not the left one.
	for _, line := range lines {
		if line.x < 300 {
			t.Fatalf("%q starts at x=%.1f: it is not aligned to the right margin", line.text, line.x)
		}
	}
}

// A right-to-left document mirrors the layout: the first child of a row is the rightmost, an
// explicit right alignment ends at the left, and a table's first column is on the right.
func TestARightToLeftDocumentMirrorsTheLayout(t *testing.T) {
	source := `<document dir="rtl"><page padding="40">
<div direction="row"><div id="first" width="100">א</div><div id="second" width="100">ב</div></div>
<div id="end" align="right">ג</div>
<table><columns><column id="description" width="300">תיאור</column><column width="100">סה״כ</column></columns>
<row><cell>ד</cell><cell>10.00</cell></row></table>
</page></document>`

	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}

	first := renderer.GetById("first")
	second := renderer.GetById("second")
	if first.Calculated.X <= second.Calculated.X {
		t.Fatalf("the row's first child is at x=%.1f, left of the second at x=%.1f",
			first.Calculated.X, second.Calculated.X)
	}
	if first.Calculated.X+first.Calculated.InnerWidth != 555 {
		t.Fatalf("the row's first child ends at x=%.1f, not at the right margin (555)",
			first.Calculated.X+first.Calculated.InnerWidth)
	}

	table := renderer.GetByType("table")
	header := table.Children[0]
	if header.Children[0].Calculated.X <= header.Children[1].Calculated.X {
		t.Fatal("the table's first column is not the rightmost")
	}

	lines := renderLines(t, source)
	for _, line := range lines {
		if line.text == "ג" && line.x > 100 {
			t.Fatalf("a right-aligned text in a right-to-left document starts at x=%.1f", line.x)
		}
	}
}

// A left-to-right document keeps its layout: the same row is not mirrored.
func TestALeftToRightDocumentIsNotMirrored(t *testing.T) {
	renderer, err := NewRendererFromXML(`<document><page padding="40">
<div direction="row"><div id="first" width="100">a</div><div id="second" width="100">b</div></div>
</page></document>`)
	if err != nil {
		t.Fatal(err)
	}

	first := renderer.GetById("first")
	if first.Calculated.X != 40 {
		t.Fatalf("the row's first child is at x=%.1f, not at the left margin", first.Calculated.X)
	}
}

// Brackets mirror inside a right-to-left run: "(א)" reads as a bracketed letter either way.
func TestBracketsMirrorInARightToLeftRun(t *testing.T) {
	lines := renderLines(t, `<document dir="rtl"><page><div>(שלום)</div></page></document>`)

	if len(lines) != 1 || lines[0].text != "(םולש)" {
		t.Fatalf("drawn %+v, want %q", lines, "(םולש)")
	}
}

// A text marked dir="auto" reads in the direction of its first letter that has one, as a
// browser reads it: a Latin description on a Hebrew receipt keeps its own order, its place on
// the page still the document's (aligned to the right). Unmarked, the same line takes the
// document's direction.
func TestATextOfItsOwnDirectionKeepsItsOrder(t *testing.T) {
	lines := renderLines(t, `<document dir="rtl"><page padding="40">
<div dir="auto">90 min - Pay your part (1HH2OE43)</div>
<div dir="auto">מגרש 1 (A)</div>
<div>90 min - Pay your part (1HH2OE43)</div>
</page></document>`)

	if len(lines) != 3 {
		t.Fatalf("expected three drawn lines, got %+v", lines)
	}
	if lines[0].text != "90 min - Pay your part (1HH2OE43)" {
		t.Fatalf("drawn %q, want it in its own order", lines[0].text)
	}
	if lines[1].text != "(A) 1 שרגמ" {
		t.Fatalf("a Hebrew text of its own direction drawn %q", lines[1].text)
	}
	if lines[2].text == "90 min - Pay your part (1HH2OE43)" {
		t.Fatalf("an unmarked line took a direction of its own")
	}
	if lines[0].x < 300 {
		t.Fatalf("%q starts at x=%.1f: it is not aligned to the right margin", lines[0].text, lines[0].x)
	}
}

// An element's direction the engine does not know is refused.
func TestAnUnknownTextDirectionIsRefused(t *testing.T) {
	_, err := NewRendererFromXML(`<document><page><div dir="rtl">x</div></page></document>`)
	if err == nil {
		t.Fatal("a div's dir=\"rtl\" was accepted")
	}
}

// A direction the engine does not know is refused, never read as left to right.
func TestAnUnknownDirectionIsRefused(t *testing.T) {
	_, err := NewRendererFromXML(`<document dir="sideways"><page><div>x</div></page></document>`)
	if err == nil {
		t.Fatal("dir=\"sideways\" was accepted")
	}
}

// A font family the engine does not ship is refused, never drawn in another one silently.
func TestAnUnknownFontFamilyIsRefused(t *testing.T) {
	_, err := NewRendererFromXML(`<document fontFamily="comic"><page><div>x</div></page></document>`)
	if err == nil {
		t.Fatal("fontFamily=\"comic\" was accepted")
	}
}

type drawnLine struct {
	text string
	x    float64
	y    float64
}

// renderLines renders a layout to an uncompressed PDF and reads back what it draws: each
// line's characters in the order they sit on the page, left to right, decoded through the
// fonts' own ToUnicode maps.
func renderLines(t *testing.T, source string) []drawnLine {
	t.Helper()

	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}
	renderer.pdf.SetNoCompression()

	var out bytes.Buffer
	if err := renderer.Write(&out); err != nil {
		t.Fatal(err)
	}

	return readDrawnLines(t, out.String())
}

var (
	objectPattern   = regexp.MustCompile(`(?s)(\d+) 0 obj(.*?)endobj`)
	resourcePattern = regexp.MustCompile(`/(F\d+) (\d+) 0 R`)
	toUnicodeRef    = regexp.MustCompile(`/ToUnicode (\d+) 0 R`)
	rangePattern    = regexp.MustCompile(`<([0-9A-F]{4})><([0-9A-F]{4})><([0-9A-F]{4,})>`)
	operatorPattern = regexp.MustCompile(`([\d.-]+) ([\d.-]+) TD|/(F\d+) [\d.]+ Tf|\[(.*?)\] TJ`)
	kerningPattern  = regexp.MustCompile(`>-?\d+<`)
)

func readDrawnLines(t *testing.T, pdf string) []drawnLine {
	t.Helper()

	objects := map[string]string{}
	for _, match := range objectPattern.FindAllStringSubmatch(pdf, -1) {
		objects[match[1]] = match[2]
	}

	glyphs := map[string]map[string]rune{}
	for _, match := range resourcePattern.FindAllStringSubmatch(pdf, -1) {
		ref := toUnicodeRef.FindStringSubmatch(objects[match[2]])
		if ref == nil {
			continue
		}
		cmap := map[string]rune{}
		for _, r := range rangePattern.FindAllStringSubmatch(objects[ref[1]], -1) {
			code, err := strconv.ParseUint(r[3], 16, 32)
			if err != nil {
				t.Fatal(err)
			}
			cmap[r[1]] = rune(code)
		}
		glyphs[match[1]] = cmap
	}

	var pieces []drawnLine
	var x, y float64
	font := ""
	for _, op := range operatorPattern.FindAllStringSubmatch(pdf, -1) {
		switch {
		case op[1] != "":
			x = parseTestFloat(t, op[1])
			y = parseTestFloat(t, op[2])
		case op[3] != "":
			font = op[3]
		default:
			hex := kerningPattern.ReplaceAllString(op[4], "")
			hex = strings.Trim(hex, "<>")
			var text strings.Builder
			for i := 0; i+4 <= len(hex); i += 4 {
				r, ok := glyphs[font][hex[i:i+4]]
				if !ok {
					t.Fatalf("glyph %s of font %s has no character", hex[i:i+4], font)
				}
				text.WriteRune(r)
			}
			pieces = append(pieces, drawnLine{text: text.String(), x: x, y: y})
		}
	}

	sort.SliceStable(pieces, func(i, j int) bool {
		if pieces[i].y != pieces[j].y {
			return pieces[i].y > pieces[j].y
		}
		return pieces[i].x < pieces[j].x
	})

	var lines []drawnLine
	for _, p := range pieces {
		last := len(lines) - 1
		if last >= 0 && lines[last].y == p.y {
			lines[last].text += p.text
			continue
		}
		lines = append(lines, p)
	}
	return lines
}

func parseTestFloat(t *testing.T, s string) float64 {
	t.Helper()

	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
