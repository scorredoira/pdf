package pdf

import (
	"fmt"
	"io"
	"strings"

	"github.com/signintech/gopdf"
)

// NewRendererFromXML creates a new PDF renderer from XML string
func NewRendererFromXML(str string) (*Renderer, error) {
	return newRenderer(str)
}

// newRenderer creates a new PDF renderer from XML string
func newRenderer(str string) (*Renderer, error) {

	document, err := Parse(str)
	if err != nil {
		return nil, err
	}

	doc, err := SetLayout(document, nil)
	if err != nil {
		return nil, err
	}

	return NewRenderer(doc, str)
}

// NewRenderer creates a new PDF renderer from a parsed document. It
// reuses the gopdf instance already initialised by SetLayout so layout
// and rendering share the exact same font state.
func NewRenderer(doc *Document, source string) (*Renderer, error) {
	if doc.PdLibDoc == nil || doc.PdLibDoc.Pdf() == nil {
		return nil, fmt.Errorf("document has no gopdf instance; SetLayout must be called before NewRenderer")
	}

	return &Renderer{
		pdf:      doc.PdLibDoc.Pdf(),
		doc:      doc,
		rendered: false,
		source:   source,
	}, nil
}

type Renderer struct {
	pdf      *gopdf.GoPdf
	doc      *Document
	rendered bool
	source   string
}

func (r *Renderer) GetDocument() *Document {
	return r.doc
}

func (r *Renderer) GetSource() string {
	return r.source
}

func (r *Renderer) Render() error {
	if r.rendered {
		return nil
	}

	for _, page := range r.doc.Pages {
		if err := r.renderPage(page); err != nil {
			return err
		}
	}

	r.rendered = true
	return nil
}

func (r *Renderer) renderPage(page *Page) error {
	r.pdf.AddPage()

	// Render background color
	r.renderColors(&page.Widget)

	// Render header if exists
	if page.Header != nil {
		if err := r.renderWidget(page.Header); err != nil {
			return err
		}
	}

	// Render all child widgets
	for _, child := range page.Children {
		if err := r.renderWidget(child); err != nil {
			return err
		}
	}

	// Render footer if exists
	if page.Footer != nil {
		if err := r.renderWidget(page.Footer); err != nil {
			return err
		}
	}

	return nil
}

func (r *Renderer) renderWidget(w *Widget) error {
	switch w.Type {
	case "div":
		return r.renderDiv(w)
	case "table":
		return r.renderTable(w)
	case "image", "qr":
		return r.renderImage(w)
	default:
		return fmt.Errorf("unknown widget type: %s", w.Type)
	}
}

func (r *Renderer) renderDiv(w *Widget) error {
	r.renderColors(w)
	if err := r.renderValue(w); err != nil {
		return err
	}

	// Render children
	for _, child := range w.Children {
		if err := r.renderWidget(child); err != nil {
			return err
		}
	}

	r.renderBorder(w)
	return nil
}

func (r *Renderer) renderTable(w *Widget) error {
	r.renderColors(w)

	// Render carryHeader
	if w.CarryLast != nil && w.CarryHeader != nil {
		y := w.Calculated.InnerY - w.Calculated.LineHeight
		if w.CarryHeader.Margin != nil {
			y -= w.CarryHeader.Margin.Bottom
		}
		if err := r.renderTableCarry(w.CarryHeader, w, y); err != nil {
			return err
		}
	}

	// Render table rows
	for _, child := range w.Children {
		if err := r.renderTableRow(child); err != nil {
			return err
		}
	}

	// Render carryFooter
	if w.CarryNext != nil && w.CarryFooter != nil {
		y := w.Calculated.InnerY + w.Calculated.InnerHeight
		if w.CarryFooter.Margin != nil {
			y += w.CarryFooter.Margin.Top
		}
		if err := r.renderTableCarry(w.CarryFooter, w, y); err != nil {
			return err
		}
	}

	return nil
}

// renderTableCarry renders table carry headers and footers
func (r *Renderer) renderTableCarry(w *Widget, table *Widget, y float64) error {
	if w.Option == nil {
		w.Option = &CellOption{
			Align: RIGHT,
		}
	}

	if w.Calculated == nil {
		w.Calculated = &CalculatedInfo{}
	}
	w.Calculated.X = table.Calculated.InnerX
	w.Calculated.InnerX = table.Calculated.InnerX
	w.Calculated.Y = y
	w.Calculated.InnerY = w.Calculated.Y
	w.Calculated.InnerWidth = table.Calculated.InnerWidth
	w.Calculated.Width = table.Calculated.Width
	w.Calculated.OuterWidth = table.Calculated.OuterWidth

	if w.Padding != nil {
		w.Calculated.InnerX += w.Padding.Left
		w.Calculated.InnerY += w.Padding.Top
		w.Calculated.InnerWidth -= w.Padding.Left + w.Padding.Right
		w.Calculated.Height += w.Padding.Top + w.Padding.Bottom
	}

	return r.renderDiv(w)
}

func (r *Renderer) renderTableRow(w *Widget) error {
	// A row paints its own background under the cells (one rectangle — a band with no seams
	// between cells) and its own border over them (a rule under a heading, over a total).
	r.renderColors(w)

	for _, child := range w.Children {
		if err := r.renderTableCell(child); err != nil {
			return err
		}
	}

	r.renderBorder(w)
	return nil
}

func (r *Renderer) renderTableCell(w *Widget) error {
	r.renderColors(w)
	if err := r.renderValue(w); err != nil {
		return err
	}

	// Render children
	for _, child := range w.Children {
		if err := r.renderWidget(child); err != nil {
			return err
		}
	}

	r.renderBorder(w)
	return nil
}

func (r *Renderer) renderImage(w *Widget) error {
	r.renderColors(w)

	// Handle image/qr rendering
	var rect *gopdf.Rect
	if w.ImgWidth != 0 || w.ImgHeight != 0 {
		if w.ImgWidth == 0 || w.ImgHeight == 0 {
			return fmt.Errorf("image: if width or height is specified then both are required")
		}
		rect = &gopdf.Rect{
			W: w.ImgWidth,
			H: w.ImgHeight,
		}
	}

	if len(w.Bytes) > 0 {
		// Create image holder from bytes
		data, err := drawableImage(w.Bytes)
		if err != nil {
			return fmt.Errorf("failed to read image: %w", err)
		}

		imgHolder, err := gopdf.ImageHolderByBytes(data)
		if err != nil {
			return fmt.Errorf("failed to create image holder: %v", err)
		}

		// Render the image at the calculated position
		err = r.pdf.ImageByHolder(imgHolder, w.Calculated.X, w.Calculated.Y, rect)
		if err != nil {
			return fmt.Errorf("failed to render image: %v", err)
		}
	}

	r.renderBorder(w)
	return nil
}

func (r *Renderer) renderValue(w *Widget) error {
	if len(w.ValueLines) == 0 {
		return nil
	}

	align := 0
	if w.Option != nil {
		align = w.Option.Align
	}

	// Add middle alignment for single lines
	if len(w.ValueLines) == 1 {
		align |= MIDDLE
	}

	return r.renderWidgetText(w, w.ValueLines, align)
}

// alignment is where a line sits across its box: LEFT, CENTER or RIGHT. A document that
// reads right to left mirrors it, and a text with no alignment starts at the right.
func (r *Renderer) alignment(align int) int {
	switch {
	case align&CENTER != 0:
		return CENTER
	case align&RIGHT != 0:
		if r.doc.RTL {
			return LEFT
		}
		return RIGHT
	case align&LEFT != 0:
		if r.doc.RTL {
			return RIGHT
		}
		return LEFT
	}

	if r.doc.RTL {
		return RIGHT
	}
	return LEFT
}

func (r *Renderer) renderWidgetText(w *Widget, lines []string, align int) error {
	// Handle text color
	var textColor *Color
	if w.Color != nil {
		textColor = w.Color
	} else if w.Calculated != nil && w.Calculated.Color != nil {
		textColor = w.Calculated.Color
	}

	if textColor != nil {
		r.pdf.SetTextColor(uint8(textColor.R), uint8(textColor.G), uint8(textColor.B))
	} else {
		// Set default black color if no color specified
		r.pdf.SetTextColor(0, 0, 0)
	}

	family := w.Calculated.FontFamily
	size := w.Calculated.FontSize
	width := w.Calculated.InnerWidth
	height := w.Calculated.LineHeight
	horizontal := r.alignment(align)

	cellOption := gopdf.CellOption{Align: gopdf.Left}
	if align&MIDDLE != 0 {
		cellOption.Align |= gopdf.Middle
	}

	// the direction its lines run in: the document's, or its text's own (dir="auto")
	rtl := r.doc.RTL
	if w.OwnDirection {
		whole := strings.Join(lines, " ")
		rtl = firstStrongRTL(whole, rtl)
	}

	y := w.Calculated.Y
	for _, line := range lines {
		fitted, err := r.fitLine(family, size, line, width)
		if err != nil {
			return err
		}

		visual := visualOrder(fitted, rtl)
		runs, err := splitByFace(family, visual)
		if err != nil {
			return err
		}

		widths := make([]float64, len(runs))
		lineWidth := 0.0
		for i, run := range runs {
			if err := r.pdf.SetFont(run.face, "", size); err != nil {
				return err
			}

			runWidth, err := r.pdf.MeasureTextWidth(run.text)
			if err != nil {
				return err
			}
			widths[i] = runWidth
			lineWidth += runWidth
		}

		x := w.Calculated.X
		switch horizontal {
		case CENTER:
			x += (width - lineWidth) / 2
		case RIGHT:
			x += width - lineWidth
		}

		for i, run := range runs {
			if err := r.pdf.SetFont(run.face, "", size); err != nil {
				return err
			}

			shift, err := baselineShift(family, run.face, size, align&MIDDLE != 0)
			if err != nil {
				return err
			}

			r.pdf.SetXY(x, y+shift)
			rect := &gopdf.Rect{W: widths[i], H: height}
			if err := r.pdf.CellWithOption(rect, run.text, cellOption); err != nil {
				return err
			}
			x += widths[i]
		}

		y += height
	}

	return nil
}

// fitLine cuts a line, in reading order, to the characters that fit a width.
func (r *Renderer) fitLine(family string, size float64, line string, width float64) (string, error) {
	lineWidth, err := measureText(r.pdf, family, size, line)
	if err != nil {
		return "", err
	}
	if lineWidth <= width {
		return line, nil
	}

	fitted := 0.0
	for i, char := range line {
		charWidth, err := measureText(r.pdf, family, size, string(char))
		if err != nil {
			return "", err
		}

		fitted += charWidth
		if fitted > width {
			if i == 0 {
				return string(char), nil
			}
			return line[:i], nil
		}
	}
	return line, nil
}

func (r *Renderer) renderColors(w *Widget) {
	if w.BackgroundColor != nil {
		r.pdf.SetFillColor(uint8(w.BackgroundColor.R), uint8(w.BackgroundColor.G), uint8(w.BackgroundColor.B))

		borderRadius := float64(0)
		if w.Border != nil {
			borderRadius = w.Border.Radius
		}

		r.pdf.Rectangle(
			w.Calculated.InnerX,
			w.Calculated.InnerY,
			w.Calculated.InnerX+w.Calculated.Width,
			w.Calculated.InnerY+w.Calculated.Height,
			"F",
			borderRadius,
			10,
		)
	}
}

func (r *Renderer) renderBorder(w *Widget) {
	if w.Border == nil {
		return
	}

	x := w.Calculated.InnerX
	y := w.Calculated.InnerY
	width := w.Calculated.Width
	height := w.Calculated.Height

	// Check if all borders are present and the same
	if r.hasAllBorders(w.Border) && r.allBordersSame(w.Border) {
		// Draw full rectangle border
		if w.Border.Top.Color != nil {
			r.pdf.SetStrokeColor(uint8(w.Border.Top.Color.R), uint8(w.Border.Top.Color.G), uint8(w.Border.Top.Color.B))
		}

		if w.Border.Top.Width > 0 {
			r.pdf.SetLineWidth(w.Border.Top.Width)
		}

		r.pdf.RectFromUpperLeftWithStyle(x, y, width, height, "D")
		return
	}

	// Draw individual borders
	if w.Border.Left != nil && w.Border.Left.Style != "none" {
		r.drawLine(x, y, x, y+height, w.Border.Left)
	}

	if w.Border.Right != nil && w.Border.Right.Style != "none" {
		r.drawLine(x+width, y, x+width, y+height, w.Border.Right)
	}

	if w.Border.Top != nil && w.Border.Top.Style != "none" {
		r.drawLine(x, y, x+width, y, w.Border.Top)
	}

	if w.Border.Bottom != nil && w.Border.Bottom.Style != "none" {
		r.drawLine(x, y+height, x+width, y+height, w.Border.Bottom)
	}
}

func (r *Renderer) hasAllBorders(border *Border) bool {
	return border.Left != nil && border.Right != nil && border.Top != nil && border.Bottom != nil &&
		border.Left.Style != "none" && border.Right.Style != "none" &&
		border.Top.Style != "none" && border.Bottom.Style != "none"
}

func (r *Renderer) allBordersSame(border *Border) bool {
	if !r.hasAllBorders(border) {
		return false
	}

	return border.Left.Width == border.Right.Width &&
		border.Right.Width == border.Top.Width &&
		border.Top.Width == border.Bottom.Width &&
		r.colorsEqual(border.Left.Color, border.Right.Color) &&
		r.colorsEqual(border.Right.Color, border.Top.Color) &&
		r.colorsEqual(border.Top.Color, border.Bottom.Color)
}

func (r *Renderer) colorsEqual(c1, c2 *Color) bool {
	if c1 == nil && c2 == nil {
		return true
	}
	if c1 == nil || c2 == nil {
		return false
	}
	return c1.R == c2.R && c1.G == c2.G && c1.B == c2.B
}

func (r *Renderer) drawLine(x1, y1, x2, y2 float64, style *LineStyle) {
	if style.Color != nil {
		r.pdf.SetStrokeColor(uint8(style.Color.R), uint8(style.Color.G), uint8(style.Color.B))
	}

	if style.Width > 0 {
		r.pdf.SetLineWidth(style.Width)
	}

	r.pdf.Line(x1, y1, x2, y2)
}

// Convert functions for JSON serialization

func (r *Renderer) WriteFile(path string) error {
	if err := r.Render(); err != nil {
		return err
	}
	return r.pdf.WritePdf(path)
}

func (r *Renderer) Write(w io.Writer) error {
	if err := r.Render(); err != nil {
		return err
	}

	_, err := r.pdf.WriteTo(w)
	return err
}

func (r *Renderer) GetById(id string) *Widget {
	return r.doGetById(id, &r.doc.Widget)
}

func (r *Renderer) GetByType(typ string) *Widget {
	return r.doGetByType(typ, &r.doc.Widget)
}

func (r *Renderer) doGetById(id string, w *Widget) *Widget {
	if w.ID == id {
		return w
	}

	for _, child := range w.Children {
		if result := r.doGetById(id, child); result != nil {
			return result
		}
	}

	return nil
}

func (r *Renderer) doGetByType(typ string, w *Widget) *Widget {
	if w.Type == typ {
		return w
	}

	for _, child := range w.Children {
		if result := r.doGetByType(typ, child); result != nil {
			return result
		}
	}

	return nil
}

// Helper functions for creating built-in functions

// WriteFileFromXML renders XML to PDF file
func WriteFileFromXML(xmlStr string, path string) error {
	renderer, err := newRenderer(xmlStr)
	if err != nil {
		return err
	}

	return renderer.WriteFile(path)
}

// WriteFromXML renders XML to writer
func WriteFromXML(xmlStr string, w io.Writer) error {
	renderer, err := newRenderer(xmlStr)
	if err != nil {
		return err
	}

	return renderer.Write(w)
}
