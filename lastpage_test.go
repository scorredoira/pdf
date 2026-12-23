package pdf

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

// lastPageDoc is a 200 pt high page whose footer has a block for the last page only.
func lastPageDoc(attrs, content string) string {
	return `<document height="200" width="300"><page padding="10 10 24 10" ` + attrs + `>` + content + `
<footer padding="4 10 0 10">
<div height="60" page="last">CARDS</div>
<div height="10">PAGE {page}/{pages}</div>
</footer></page></document>`
}

func tableRows(n int) string {
	rows := ""
	for i := 1; i <= n; i++ {
		rows += fmt.Sprintf(`<row><cell height="30">R%d</cell></row>`, i)
	}
	return rows
}

func layoutPages(t *testing.T, source string) []*Page {
	t.Helper()
	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Write(io.Discard); err != nil {
		t.Fatal(err)
	}
	return renderer.GetDocument().Pages
}

func texts(w *Widget) string {
	parts := []string{}
	if len(w.ValueLines) > 0 {
		parts = append(parts, strings.Join(w.ValueLines, " "))
	}
	for _, child := range w.Children {
		text := texts(child)
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, ",")
}

// checkPages asserts what each page holds, that the block is on the last one alone, and that
// nothing of the last page is under its footer.
func checkPages(t *testing.T, pages []*Page, expected ...string) {
	t.Helper()
	got := []string{}
	for _, page := range pages {
		got = append(got, texts(&page.Widget))
	}
	if strings.Join(got, "|") != strings.Join(expected, "|") {
		t.Fatalf("the pages hold %q, expected %q", got, expected)
	}

	for i, page := range pages {
		footer := fmt.Sprintf("PAGE %d/%d", i+1, len(pages))
		if i == len(pages)-1 {
			footer = "CARDS," + footer
		}
		if texts(page.Footer) != footer {
			t.Errorf("the footer of page %d is %q, expected %q", i+1, texts(page.Footer), footer)
		}
	}

	last := pages[len(pages)-1]
	for _, w := range last.Children {
		bottom := w.Calculated.OuterY + w.Calculated.OuterHeight
		if bottom > last.Footer.Calculated.OuterY {
			t.Errorf("a block of the last page ends at %v, under the footer that starts at %v",
				bottom, last.Footer.Calculated.OuterY)
		}
	}
}

func TestALastPageBlockTakesItsRoomFromTheTable(t *testing.T) {
	header := `<columns><column height="30">H</column></columns>`
	cases := map[string]struct {
		content  string
		expected []string
	}{
		"fits":           {`<table>` + tableRows(3) + `</table>`, []string{"R1,R2,R3"}},
		"rows move":      {`<table>` + tableRows(5) + `</table>`, []string{"R1,R2,R3", "R4,R5"}},
		"several pages":  {`<table>` + tableRows(10) + `</table>`, []string{"R1,R2,R3,R4,R5", "R6,R7,R8", "R9,R10"}},
		"a block":        {`<div height="60">A</div><div height="60">B</div>`, []string{"A", "B"}},
		"too tall":       {`<div height="150">A</div>`, []string{"A", ""}},
		"kept with rows": {`<table>` + tableRows(4) + `</table><div height="30" keepWithPrevious="1">T</div>`, []string{"R1,R2", "R3,R4,T"}},
		"header":         {`<table>` + header + tableRows(4) + `</table>`, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pages := layoutPages(t, lastPageDoc("", c.content))
			if c.expected != nil {
				checkPages(t, pages, c.expected...)
				return
			}
			// with a header no page has it alone
			for i, page := range pages {
				if len(page.Children) > 0 && len(page.Children[0].Children) < 2 {
					t.Errorf("page %d has the header alone", i+1)
				}
			}
			if len(pages) < 2 {
				t.Errorf("the table did not leave the footer its room")
			}
		})
	}
}

// A block the page's padding already holds takes nothing from the content, and is drawn.
func TestALastPageBlockInsideThePaddingIsDrawn(t *testing.T) {
	pages := layoutPages(t, `<document height="200" width="300"><page padding="10 10 90 10"><div height="90">A</div>
<footer><div height="60" page="last">CARDS</div><div height="10">PAGE {page}/{pages}</div></footer></page></document>`)
	checkPages(t, pages, "A")
}

// With several <page>, the block is on the document's last page, never on the end of each.
func TestALastPageBlockIsOfTheDocumentsLastPage(t *testing.T) {
	page := `<page padding="10 10 24 10"><div>A</div><footer><div page="last">CARDS</div><div>PAGE {page}/{pages}</div></footer></page>`
	pages := layoutPages(t, `<document height="200" width="300">`+page+page+`</document>`)
	checkPages(t, pages, "A", "A")
}

func TestThePageAttributeIsRefusedWhereItDoesNothing(t *testing.T) {
	cases := map[string]string{
		"block":       `<div page="last">x</div>`,
		"header":      `<header><div page="last">x</div></header>`,
		"grandchild":  `<footer><div><div page="last">x</div></div></footer>`,
		"cell":        `<table><row><cell page="last">x</cell></row></table>`,
		"other value": `<footer><div page="first">x</div></footer>`,
	}
	for name, content := range cases {
		_, err := Parse(`<document><page>` + content + `</page></document>`)
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
