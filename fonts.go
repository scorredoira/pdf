package pdf

import (
	_ "embed"
	"fmt"
	"sync"

	"github.com/signintech/gopdf"
	"github.com/signintech/gopdf/fontmaker/core"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

//go:embed assets/fonts/Roboto-Regular.ttf
var RobotoRegular []byte

//go:embed assets/fonts/Roboto-Medium.ttf
var RobotoBold []byte

//go:embed assets/fonts/NotoSansHebrew-Regular.ttf
var notoSansHebrewRegular []byte

//go:embed assets/fonts/NotoSansHebrew-Medium.ttf
var notoSansHebrewBold []byte

// face is one font file the engine embeds, under the name gopdf knows it by.
type face struct {
	name string
	data []byte
}

var faces = []face{
	{name: "roboto", data: RobotoRegular},
	{name: "robotoBold", data: RobotoBold},
	{name: "notoSansHebrew", data: notoSansHebrewRegular},
	{name: "notoSansHebrewBold", data: notoSansHebrewBold},
	{name: "goRegular", data: goregular.TTF},
	{name: "goBold", data: gobold.TTF},
}

// families is what a document names in fontFamily, and the faces that draw it in order: a
// character is drawn by the first face that has a glyph for it. Roboto has no Hebrew, so
// Hebrew letters fall to Noto Sans Hebrew and everything else stays Roboto. Go's own face draws
// the signs neither has (arrows, box lines).
var families = map[string][]string{
	"roboto":     {"roboto", "notoSansHebrew", "goRegular"},
	"robotoBold": {"robotoBold", "notoSansHebrewBold", "goBold"},
}

// AddFonts registers every face the engine embeds in a gopdf document.
func AddFonts(gp *gopdf.GoPdf) error {
	for _, f := range faces {
		if err := gp.AddTTFFontData(f.name, f.data); err != nil {
			return fmt.Errorf("font %s: %w", f.name, err)
		}
	}
	return nil
}

var parsed struct {
	once  sync.Once
	fonts map[string]*core.TTFParser
	err   error
}

// parseFaces reads each face once with gopdf's own parser, to know which face has which
// glyph and where each face puts its baseline.
func parseFaces() (map[string]*core.TTFParser, error) {
	parsed.once.Do(func() {
		fonts := map[string]*core.TTFParser{}
		for _, f := range faces {
			font := &core.TTFParser{}
			if err := font.ParseFontData(f.data); err != nil {
				parsed.err = fmt.Errorf("font %s: %w", f.name, err)
				return
			}
			fonts[f.name] = font
		}
		parsed.fonts = fonts
	})
	return parsed.fonts, parsed.err
}

func hasGlyph(font *core.TTFParser, r rune) bool {
	if r <= 0xFFFF {
		return font.Chars()[int(r)] != 0
	}

	code := uint(r)
	for _, group := range font.GroupingTables() {
		if code >= group.StartCharCode && code <= group.EndCharCode {
			return true
		}
	}
	return false
}

// baselineShift is how far down a run in face must be drawn so its baseline meets the one
// the family's first face gives the line. gopdf places a cell's baseline from the face's
// typographic ascender and descender, which differ from face to face; middle is whether the
// cell is centred vertically.
func baselineShift(family, face string, size float64, middle bool) (float64, error) {
	fonts, err := parseFaces()
	if err != nil {
		return 0, err
	}

	primary := fonts[families[family][0]]
	run := fonts[face]
	toPoints := func(font *core.TTFParser, v int) float64 {
		return float64(v) * size / float64(font.UnitsPerEm())
	}

	primaryAscender := toPoints(primary, primary.TypoAscender())
	runAscender := toPoints(run, run.TypoAscender())
	if !middle {
		return primaryAscender - runAscender, nil
	}

	primaryDescender := toPoints(primary, primary.TypoDescender())
	runDescender := toPoints(run, run.TypoDescender())
	return (primaryAscender + primaryDescender - runAscender - runDescender) / 2, nil
}

// textRun is a piece of a line drawn with one face.
type textRun struct {
	face string
	text string
}

// splitByFace cuts a text into runs, each drawn by the first face of the family that has
// its characters. A character no face has stays with the family's first face.
func splitByFace(family, text string) ([]textRun, error) {
	names, ok := families[family]
	if !ok {
		return nil, fmt.Errorf("unknown font family %q", family)
	}

	fonts, err := parseFaces()
	if err != nil {
		return nil, err
	}

	var runs []textRun
	current := ""
	start := 0
	for i, r := range text {
		name := names[0]
		for _, candidate := range names {
			if hasGlyph(fonts[candidate], r) {
				name = candidate
				break
			}
		}

		if i > 0 && name != current {
			runs = append(runs, textRun{face: current, text: text[start:i]})
			start = i
		}
		current = name
	}

	if start < len(text) {
		runs = append(runs, textRun{face: current, text: text[start:]})
	}
	return runs, nil
}

// measureText is the width of a text in a family at a size, each run measured in its face.
func measureText(gp *gopdf.GoPdf, family string, size float64, text string) (float64, error) {
	runs, err := splitByFace(family, text)
	if err != nil {
		return 0, err
	}

	width := 0.0
	for _, run := range runs {
		if err := gp.SetFont(run.face, "", size); err != nil {
			return 0, err
		}

		w, err := gp.MeasureTextWidth(run.text)
		if err != nil {
			return 0, err
		}
		width += w
	}
	return width, nil
}
