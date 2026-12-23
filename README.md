# pdf

Turns an XML document into a PDF: parse (`parser.go`, XML → AST) → layout
(`layout.go`: box model, row/column flow, text wrapping, table pagination) → render
(`render.go`, over gopdf).

```go
renderer, err := pdf.NewRendererFromXML(source)
if err != nil {
	return err
}
err = renderer.Write(w)
```

`pdf.Parse(source)` gives the tree of widgets alone. Scripts of the dune VM reach it through
its `PDF` binding (`github.com/scorredoira/dune/lib`).

```xml
<document fontFamily="roboto" fontSize="12">
  <page>
    <header><div align="center">Page {page} of {pages}</div></header>
    <div fontSize="24" bold="true" align="center" marginBottom="20">Invoice #12345</div>
    <table cellPadding="5" cellBorder="1">
      <columns>
        <column width="200">Description</column>
        <column width="100" align="right">Quantity</column>
        <column width="100" align="right" carry="true">Total</column>
      </columns>
      <carryHeader><div align="right">Carried forward: {carry}</div></carryHeader>
      <carryFooter><div align="right">To carry: {carry}</div></carryFooter>
      <row><cell>Premium Service</cell><cell align="right">2</cell><cell align="right">100.00</cell></row>
    </table>
  </page>
</document>
```

A root that is not `<document>` is wrapped in one (a bare `<page>` or a bare widget
both parse).

## Elements

- **`document`** — `fontFamily` (`roboto` / `robotoBold`; `bold="true"` switches to
  the bold one; any other name is an error), `fontSize` (14), `lineHeight`,
  `lineSpace`, `width`/`height` (A4), `color` (`#222`), `dir` (`ltr` / `rtl`).
  - **Fonts** (`fonts.go`, files in `assets/fonts`): each family is Roboto plus Noto
    Sans Hebrew (SIL OFL, `NotoSansHebrew-OFL.txt`). Each character is drawn by the
    first face that has its glyph, on Roboto's baseline.
  - **`dir="rtl"`** mirrors the page: a row's first child, a table's first column and
    a text with no `align` go on the right, and `align="right"` goes on the left.
    Every line is reordered with the Unicode bidirectional algorithm (`bidi.go`), with
    the paragraph's direction from `dir`, so a Hebrew run is drawn right to left and a
    number or Latin word inside it keeps its own order. A `ltr` document reorders
    only the lines that contain right-to-left text.
- **`page`** — `resetPageNumbers`, and optional `<header>`/`<footer>` children (a div
  drawn on every page; `{page}` and `{pages}` are substituted in their text). A direct
  child of `<footer>` with `page="last"` is drawn only on the document's last page, whose
  content leaves room for it: a table's last rows go to a page more when they would end
  under it. On any other element `page` is an error.
- **`div`** — the generic container; text is its content, children flow by
  `direction` (`row` / `column`).
- **`table`** — `cellPadding`, `cellBorder`, `border`, `alternateColor`,
  `breakMargin` (minimum space left before a page break). Padding on the table
  itself is an error: use `cellPadding`. Its header row is `<columns>`: one `<column>`
  per column with its `width`/`align`/text, repeated on every page. A column marked
  `carry="true"` is summed across page breaks and the running total replaces
  `{carry}` in `<carryHeader>`/`<carryFooter>`. Data rows are `<row>` of `<cell>`; every
  row has as many cells as the first (the `<columns>` when present), or it is an error.
- **`image`** — `data` (PNG, JPEG, GIF or WebP; base64, raw standard encoding), `imgWidth`/`imgHeight`,
  `imgMaxWidth`/`imgMaxHeight` (keeps the aspect ratio).
- **`qr`** — `code`, `level` (`low`/`medium`/`high`/`highest`), `version`, `size`.

## Attributes every widget takes

`id`, `x`/`y`/`right`/`bottom` (absolute position), `width`/`height`, `direction`,
`gap`, `lineHeight`, `wrap`, `hidden`, `align` (one or two words: `left|center|right`
and `top|middle|bottom`), `bold`, `fontSize`, `fontFamily`, `color`,
`backgroundColor`, `strokeColor`, `padding`/`paddingTop…Left`, `margin`/
`marginTop…Left`, `border`/`borderTop…Left` (`"<style> <width> <color>"`, e.g. `"solid 1 #000"`; `1`/`0` read as solid/none) and `borderRadius`.

On a page's own blocks: `keepWithPrevious` (never starts a page alone after a table: the
table's last rows go with it, a document's totals) and `keepWithNext` (never ends a page
alone: when the next block does not start under it, it goes to the next page with it, a
table's title) and `pageBreakBefore` (always starts a new page, a document's breakdown). A table never starts a page with its header alone: where its first row does
not fit under the header, the whole table starts the next page.

Colors are hex only — `#rgb` or `#rrggbb`; anything else is ignored. Sizes are
points.
