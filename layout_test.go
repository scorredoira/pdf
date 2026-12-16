package pdf

import "testing"

// A block inside a table cell takes the column's width: a description over its note wraps at
// the width of the description column, never at the row's even split of the table.
func TestABlockInACellWrapsAtTheColumnWidth(t *testing.T) {
	renderer, err := NewRendererFromXML(`<document><page>
<table>
<columns><column width="300">Description</column><column width="70">Price</column><column width="60">Units</column><column width="85">Total</column></columns>
<row><cell><div direction="column"><div>Monthly fee — Court Llana</div><div>01-01-2026 – 31-10-2026</div></div></cell><cell>20,00</cell><cell>10</cell><cell>200,00</cell></row>
</table>
</page></document>`)
	if err != nil {
		t.Fatal(err)
	}

	text := findValue(&renderer.GetDocument().Widget, "Monthly fee — Court Llana")
	if text == nil {
		t.Fatal("the description is not in the layout")
	}
	if len(text.ValueLines) != 1 {
		t.Fatalf("the description wrapped into %d lines in a 300 pt column: %q",
			len(text.ValueLines), text.ValueLines)
	}
}

func findValue(w *Widget, value string) *Widget {
	if w.Value == value {
		return w
	}
	for _, child := range w.Children {
		found := findValue(child, value)
		if found != nil {
			return found
		}
	}
	return nil
}

// A block that keeps with the table above it never starts a page alone: when the table fits
// its page but the block does not fit under it, the table's last rows move to the next page
// and the block follows them there.
func TestABlockThatKeepsWithTheTableNeverStartsAPageAlone(t *testing.T) {
	rows := ""
	for i := 0; i < 50; i++ {
		rows += `<row><cell>Monthly fee</cell><cell>20,00</cell></row>`
	}
	source := `<document><page height="842" padding="40" gap="10">
<table><columns><column width="300">Description</column><column width="100">Total</column></columns>` + rows + `</table>
<div keepWithPrevious="1" height="120">Totals</div>
</page></document>`

	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}

	pages := renderer.GetDocument().Pages
	if len(pages) != 2 {
		t.Fatalf("expected two pages, got %d", len(pages))
	}

	second := pages[1].Children
	if len(second) < 2 || second[0].Type != "table" || findValue(second[len(second)-1], "Totals") == nil {
		t.Fatal("the totals did not follow the table's last rows onto the second page")
	}

	// The header and the last two rows.
	if len(second[0].Children) != 3 {
		t.Fatalf("expected the header and two rows above the totals, got %d rows", len(second[0].Children))
	}
}

// A table never starts at the foot of a page with only its header there: where its first row
// does not fit under the header, the whole table starts the next page; and a block that keeps
// with the next one (its title) goes there with it.
func TestATableNeverStartsAPageWithItsHeaderAlone(t *testing.T) {
	source := `<document><page height="842" padding="40" gap="10">
<div height="725">Days</div>
<div keepWithNext="1">Changes</div>
<table><columns><column width="300">Time</column><column width="100">Why</column></columns>
<row><cell>16/10/2026 09:00</cell><cell>Forgot</cell></row>
<row><cell>16/10/2026 14:00</cell><cell>Left late</cell></row>
</table>
</page></document>`

	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}

	pages := renderer.GetDocument().Pages
	if len(pages) != 2 {
		t.Fatalf("expected two pages, got %d", len(pages))
	}
	if len(pages[0].Children) != 1 {
		t.Fatalf("the first page keeps only the days, got %d blocks", len(pages[0].Children))
	}
	second := pages[1].Children
	if len(second) != 2 || findValue(second[0], "Changes") == nil || second[1].Type != "table" {
		t.Fatal("the title and the whole table did not start the second page")
	}
	if len(second[1].Children) != 3 {
		t.Fatalf("expected the header and both rows, got %d rows", len(second[1].Children))
	}
}

// A block that breaks before starts a new page even when it fits under what precedes it, and
// the blocks after it follow it there. As a page's first block it starts that page: no empty
// page before it.
func TestABlockThatBreaksBeforeStartsANewPage(t *testing.T) {
	source := `<document><page height="842" padding="40" gap="10">
<div pageBreakBefore="1">Summary</div>
<div>Totals</div>
<div pageBreakBefore="1" keepWithNext="1">Detail</div>
<table><columns><column width="300">Line</column></columns>
<row><cell>January</cell></row>
</table>
</page></document>`

	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}

	pages := renderer.GetDocument().Pages
	if len(pages) != 2 {
		t.Fatalf("expected two pages, got %d", len(pages))
	}
	first := pages[0].Children
	if len(first) != 2 || findValue(first[0], "Summary") == nil || findValue(first[1], "Totals") == nil {
		t.Fatal("the first page does not hold the summary and the totals")
	}
	second := pages[1].Children
	if len(second) != 2 || findValue(second[0], "Detail") == nil || second[1].Type != "table" {
		t.Fatal("the detail and its table did not start the second page")
	}
	if second[0].Calculated.OuterY != first[0].Calculated.OuterY {
		t.Fatalf("the detail starts at %v, not at the top of its page (%v)",
			second[0].Calculated.OuterY, first[0].Calculated.OuterY)
	}
}

// A row taller than a page goes on a page of its own with the header, and the table ends: the
// rows after it follow. It never moves on from page to page, each with the header alone.
func TestARowTallerThanAPageEnds(t *testing.T) {
	long := ""
	for i := 0; i < 400; i++ {
		long += "08:00 in · 14:00 out · "
	}
	source := `<document><page height="842" padding="40" gap="10">
<table><columns><column width="100">Day</column><column width="300">Records</column></columns>
<row><cell>01/10/2026</cell><cell>08:00 in</cell></row>
<row><cell>02/10/2026</cell><cell>` + long + `</cell></row>
<row><cell>03/10/2026</cell><cell>08:00 in</cell></row>
</table>
</page></document>`

	renderer, err := NewRendererFromXML(source)
	if err != nil {
		t.Fatal(err)
	}

	pages := renderer.GetDocument().Pages
	if len(pages) > 3 {
		t.Fatalf("the table took %d pages for three rows", len(pages))
	}
	if findValue(&renderer.GetDocument().Widget, "03/10/2026") == nil {
		t.Fatal("the row after the tall one is not in the layout")
	}
}

// A row that keeps with the one before it (a totals row) never starts a page alone: where the
// table breaks just above it, the row before it goes to the next page with it.
func TestARowThatKeepsWithThePreviousNeverStartsAPageAlone(t *testing.T) {
	// as many rows as fill the first page exactly, found by trying
	for fill := 30; fill < 60; fill++ {
		body := ""
		for i := 0; i < fill; i++ {
			body += `<row><cell>Day</cell><cell>8:00</cell></row>`
		}
		source := `<document><page height="842" padding="40" gap="10">
<table><columns><column width="300">Day</column><column width="100">Worked</column></columns>` + body +
			`<row keepWithPrevious="1"><cell>Total</cell><cell>240:00</cell></row></table>
</page></document>`
		renderer, err := NewRendererFromXML(source)
		if err != nil {
			t.Fatal(err)
		}
		pages := renderer.GetDocument().Pages
		if len(pages) < 2 {
			continue
		}
		second := pages[1].Children[0]
		// the header, then at least one day before the total
		if len(second.Children) < 3 {
			t.Fatalf("with %d days the total starts the second page with %d rows", fill,
				len(second.Children)-1)
		}
		return
	}
	t.Fatal("the table never reached a second page")
}
