package pdf

import (
	"strings"
	"testing"
)

func TestParseRefusesBrokenXML(t *testing.T) {
	cases := map[string]string{
		"unclosed":   `<document><page><div>x</div></page>`,
		"mismatched": `<document><page><div>x</span></page></document>`,
		"bad entity": `<document><page><div>a &nope; b</div></page></document>`,
	}
	for name, source := range cases {
		_, err := Parse(source)
		if err == nil {
			t.Errorf("%s: parsed %q", name, source)
		}
	}
}

func TestParseReadsTextAndAttributes(t *testing.T) {
	renderer, err := NewRendererFromXML(`<!-- a note --><document><page><div id="d" fontSize="9" fontSize="20">Tom &amp; Jerry<!-- x --></div></page></document>`)
	if err != nil {
		t.Fatal(err)
	}
	w := renderer.GetById("d")
	if w == nil {
		t.Fatal("no widget d")
	}
	if strings.Join(w.ValueLines, "|") != "Tom & Jerry" {
		t.Errorf("text %q", w.ValueLines)
	}
	if w.FontSize != 20 {
		t.Errorf("fontSize %v: a repeated attribute keeps its last value", w.FontSize)
	}
}

func TestParseColumnTextStopsAtFirstElement(t *testing.T) {
	doc, err := Parse(`<document><page><table><columns><column width="100">Name<div>x</div>tail</column></columns></table></page></document>`)
	if err != nil {
		t.Fatal(err)
	}
	header := doc.Pages[0].Children[0].Columns[0]
	if header.Value != "Name" {
		t.Errorf("column text %q", header.Value)
	}
}
