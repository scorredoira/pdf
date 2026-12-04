package pdf

import (
	"golang.org/x/text/unicode/bidi"
)

// visualOrder returns one line's characters in the order they are drawn, left to right,
// following the Unicode bidirectional algorithm (UAX #9) for the implicit levels: each
// character's class from Unicode, the weak and neutral rules, the levels, and the reversal
// of every right-to-left run. rtl is the paragraph's direction. Explicit embeddings and
// isolates (U+202A–U+202E, U+2066–U+2069) are read as neutrals: data in a printed document
// does not carry them.
//
// golang.org/x/text/unicode/bidi gives each character's class but not its level, and the
// level is what tells a number inside a Hebrew phrase from the Latin text after it.
func visualOrder(line string, rtl bool) string {
	runes := []rune(line)
	n := len(runes)
	if n == 0 {
		return line
	}

	base := 0
	baseClass := bidi.L
	if rtl {
		base = 1
		baseClass = bidi.R
	}

	types := make([]bidi.Class, n)
	original := make([]bidi.Class, n)
	anyRTL := rtl
	for i, r := range runes {
		props, _ := bidi.LookupRune(r)
		class := props.Class()
		switch class {
		case bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF, bidi.LRI, bidi.RLI, bidi.FSI,
			bidi.PDI, bidi.BN, bidi.Control:
			class = bidi.ON
		case bidi.R, bidi.AL, bidi.AN:
			anyRTL = true
		}
		types[i] = class
		original[i] = class
	}

	if !anyRTL {
		return line
	}

	// W1: a non-spacing mark takes the class of the character before it.
	for i := range types {
		if types[i] == bidi.NSM {
			if i == 0 {
				types[i] = baseClass
			} else {
				types[i] = types[i-1]
			}
		}
	}

	// W2: a European number after Arabic letters is an Arabic number. W3: AL is R.
	lastStrong := baseClass
	for i, class := range types {
		switch class {
		case bidi.L, bidi.R, bidi.AL:
			lastStrong = class
		case bidi.EN:
			if lastStrong == bidi.AL {
				types[i] = bidi.AN
			}
		}
	}
	for i, class := range types {
		if class == bidi.AL {
			types[i] = bidi.R
		}
	}

	// W4: one separator between two numbers of the same kind joins them.
	for i := 1; i < n-1; i++ {
		prev := types[i-1]
		next := types[i+1]
		switch types[i] {
		case bidi.ES:
			if prev == bidi.EN && next == bidi.EN {
				types[i] = bidi.EN
			}
		case bidi.CS:
			if prev == bidi.EN && next == bidi.EN {
				types[i] = bidi.EN
			} else if prev == bidi.AN && next == bidi.AN {
				types[i] = bidi.AN
			}
		}
	}

	// W5: terminators (a currency sign, a percent) next to a European number are part of it.
	for i := 0; i < n; i++ {
		if types[i] != bidi.ET {
			continue
		}
		end := i
		for end < n && types[end] == bidi.ET {
			end++
		}
		touches := (i > 0 && types[i-1] == bidi.EN) || (end < n && types[end] == bidi.EN)
		if touches {
			for j := i; j < end; j++ {
				types[j] = bidi.EN
			}
		}
		i = end - 1
	}

	// W6: separators and terminators left over are neutrals.
	for i, class := range types {
		switch class {
		case bidi.ES, bidi.ET, bidi.CS:
			types[i] = bidi.ON
		}
	}

	// W7: a European number after left-to-right letters is left to right.
	lastStrong = baseClass
	for i, class := range types {
		switch class {
		case bidi.L, bidi.R:
			lastStrong = class
		case bidi.EN:
			if lastStrong == bidi.L {
				types[i] = bidi.L
			}
		}
	}

	// N1, N2: neutrals between two characters of the same direction take it (numbers count as
	// right to left); any other neutral takes the paragraph's direction.
	for i := 0; i < n; i++ {
		if !isNeutral(types[i]) {
			continue
		}
		end := i
		for end < n && isNeutral(types[end]) {
			end++
		}

		before := baseClass
		if i > 0 {
			before = strongDirection(types[i-1])
		}
		after := baseClass
		if end < n {
			after = strongDirection(types[end])
		}

		resolved := baseClass
		if before == after {
			resolved = before
		}
		for j := i; j < end; j++ {
			types[j] = resolved
		}
		i = end - 1
	}

	// I1, I2: the levels.
	levels := make([]int, n)
	for i, class := range types {
		level := base
		if base%2 == 0 {
			switch class {
			case bidi.R:
				level++
			case bidi.AN, bidi.EN:
				level += 2
			}
		} else if class == bidi.L || class == bidi.EN || class == bidi.AN {
			level++
		}
		levels[i] = level
	}

	// L1: whitespace at the end of the line, and segment separators with the whitespace
	// before them, go back to the paragraph's level.
	trailing := true
	for i := n - 1; i >= 0; i-- {
		class := original[i]
		if class == bidi.S {
			levels[i] = base
			trailing = true
			continue
		}
		if trailing && (class == bidi.WS || class == bidi.ON && isFormatting(runes[i])) {
			levels[i] = base
			continue
		}
		trailing = false
	}

	// L2: from the highest level down to the lowest odd one, reverse every run at that level
	// or above.
	highest := 0
	lowestOdd := 1 << 30
	for _, level := range levels {
		if level > highest {
			highest = level
		}
		if level%2 == 1 && level < lowestOdd {
			lowestOdd = level
		}
	}

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	for level := highest; level >= lowestOdd; level-- {
		for i := 0; i < n; i++ {
			if levels[order[i]] < level {
				continue
			}
			end := i
			for end < n && levels[order[end]] >= level {
				end++
			}
			for a, b := i, end-1; a < b; a, b = a+1, b-1 {
				order[a], order[b] = order[b], order[a]
			}
			i = end
		}
	}

	// L4: a mirrored character in a right-to-left run is drawn as its mirror image.
	out := make([]rune, n)
	for i, index := range order {
		r := runes[index]
		if levels[index]%2 == 1 {
			r = mirrorRune(r)
		}
		out[i] = r
	}
	return string(out)
}

func isNeutral(class bidi.Class) bool {
	switch class {
	case bidi.B, bidi.S, bidi.WS, bidi.ON:
		return true
	}
	return false
}

// strongDirection is the direction a resolved class counts as for the neutral rules.
func strongDirection(class bidi.Class) bidi.Class {
	if class == bidi.L {
		return bidi.L
	}
	return bidi.R
}

// isFormatting is whether a character is an explicit embedding or isolate control.
func isFormatting(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

var mirrors = map[rune]rune{
	'<': '>', '>': '<',
	'«': '»', '»': '«',
	'‹': '›', '›': '‹',
	'≤': '≥', '≥': '≤',
}

// mirrorRune is a character's mirror image: a bracket's counterpart, and the few other
// paired signs a printed document carries.
func mirrorRune(r rune) rune {
	if m, ok := mirrors[r]; ok {
		return m
	}

	props, _ := bidi.LookupRune(r)
	if props.IsBracket() {
		reversed := []rune(bidi.ReverseString(string(r)))
		return reversed[0]
	}
	return r
}

// firstStrongRTL is the direction a text reads in by its first letter that has one (UAX #9,
// P2 and P3): right to left for a Hebrew or Arabic one, left to right for a Latin one, and
// fallback when it has none (only digits and signs).
func firstStrongRTL(text string, fallback bool) bool {
	for _, r := range text {
		props, _ := bidi.LookupRune(r)
		switch props.Class() {
		case bidi.L:
			return false
		case bidi.R, bidi.AL:
			return true
		}
	}
	return fallback
}
