package pdf

import "testing"

// A sign Roboto has not (the arrow of "before → after") is drawn by a face that has it, and
// the letters around it stay Roboto.
func TestASignRobotoHasNotIsDrawnByAnotherFace(t *testing.T) {
	runs, err := splitByFace("roboto", "9:00 → 10:00")
	if err != nil {
		t.Fatal(err)
	}
	fonts, err := parseFaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		for _, r := range run.text {
			if !hasGlyph(fonts[run.face], r) {
				t.Fatalf("%q is drawn with %s, which has no glyph for it", r, run.face)
			}
		}
	}
	if runs[0].face != "roboto" {
		t.Fatalf("the digits are drawn with %s", runs[0].face)
	}
}
