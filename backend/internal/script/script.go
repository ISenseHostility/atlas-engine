// Package script gives every family of languages of a finished world a
// writing system of its own: a set of signs, one to a letter of the names
// on the map, drawn in the family's manner, runes cut in straight strokes,
// a rounded hand, a seal script of right angles, notches on a stem, or
// signs hung from a line. Nothing here is a stage of the pipeline: a script
// is read off the world's seed and its language families, and the same
// world always writes the same.
package script

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"

	"planet/internal/world"
)

// The manners a script is drawn in.
const (
	StyleRunes   = "runes"   // straight strokes, as cut in wood or stone
	StyleRound   = "round"   // curves, as written with a brush or a reed
	StyleSeal    = "seal"    // right angles only, as pressed or carved in a square
	StyleNotch   = "notch"   // strokes across a stem that runs through the word
	StyleHanging = "hanging" // signs hung from a line over the word
)

// Em is the height of a sign in the units its path is drawn in.
const Em = 100.0

// Glyph is the sign for one letter.
type Glyph struct {
	Latin string `json:"latin"`
	// Path is the sign as the d of an SVG path: strokes, not an outline, in
	// a box Advance wide and Em high with y down.
	Path string `json:"path"`
}

// Script is the writing of one family of languages.
type Script struct {
	ID int `json:"id"` // the family's id
	// Name is what it is called, "Yesaimian runes", and Family the family
	// of languages it writes.
	Name   string `json:"name"`
	Family string `json:"family"`
	Style  string `json:"style"`
	// Direction is "ltr" or "rtl".
	Direction string `json:"direction"`
	// Advance is how far a sign moves the pen, and Stroke how thick the pen
	// is, both in the units of Em.
	Advance float64 `json:"advance"`
	Stroke  float64 `json:"stroke"`
	// Cultures are the cultures that write in it.
	Cultures []int `json:"cultures"`
	// Glyphs are its signs, a to z.
	Glyphs []Glyph `json:"glyphs"`
	// Note says in a sentence how it is written.
	Note string `json:"note"`
}

// Set is the scripts of a world.
type Set struct {
	Scripts   []Script
	byCulture map[int]int
}

// Of is the script a culture writes in, nil for none.
func (s *Set) Of(culture int) *Script {
	if s == nil {
		return nil
	}
	if k, ok := s.byCulture[culture]; ok {
		return &s.Scripts[k]
	}
	return nil
}

var styles = []string{StyleRunes, StyleRound, StyleSeal, StyleNotch, StyleHanging}

var styleNoun = map[string]string{StyleRunes: "runes", StyleRound: "hand", StyleSeal: "seal script", StyleNotch: "notch script", StyleHanging: "line script"}

var styleNote = map[string]string{
	StyleRunes:   "signs of a few straight strokes, made to be cut across the grain of wood or into stone",
	StyleRound:   "rounded signs, made to be written fast with a brush or a reed",
	StyleSeal:    "signs of right angles only, each filling its own square, made to be pressed into clay or cut on a seal",
	StyleNotch:   "strokes set across a stem that runs through the whole word, made to be notched along the edge of a staff or a stone",
	StyleHanging: "signs hung from a line drawn over the whole word",
}

// Build gives each language family of a world its script. A world without
// families has one script for all its cultures.
func Build(seed uint64, co *world.Countries) *Set {
	set := &Set{byCulture: map[int]int{}}
	if co == nil {
		return set
	}
	type family struct {
		id       int
		name     string
		cultures []int
	}
	var fams []family
	for _, f := range co.Families {
		fams = append(fams, family{f.ID, f.Name, append([]int(nil), f.Cultures...)})
	}
	if len(fams) == 0 && len(co.Cultures) > 0 {
		all := family{id: 1, name: co.Cultures[0].Name}
		for _, c := range co.Cultures {
			all.cultures = append(all.cultures, c.ID)
		}
		fams = append(fams, all)
	}
	// Neighbouring families seldom write alike: the styles are dealt round.
	deal := rand.New(rand.NewPCG(seed, 0x736372697074)).Perm(len(styles))
	for k, f := range fams {
		r := rand.New(rand.NewPCG(seed, 0x736372697074<<8|uint64(f.id)))
		sc := Script{ID: f.id, Family: f.name, Style: styles[deal[k%len(styles)]], Direction: "ltr", Cultures: f.cultures}
		if r.Float64() < 0.25 {
			sc.Direction = "rtl"
		}
		sc.Name = f.name + " " + styleNoun[sc.Style]
		sc.Stroke = 7 + 3*r.Float64()
		sc.Glyphs, sc.Advance = draw(sc.Style, r)
		way := "left to right"
		if sc.Direction == "rtl" {
			way = "right to left"
		}
		sc.Note = fmt.Sprintf("Written %s in %s.", way, styleNote[sc.Style])
		sort.Ints(sc.Cultures)
		for _, c := range sc.Cultures {
			set.byCulture[c] = len(set.Scripts)
		}
		set.Scripts = append(set.Scripts, sc)
	}
	return set
}

type pt struct{ x, y float64 }

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (p pt) String() string { return num(p.x) + " " + num(p.y) }

// draw makes the 26 signs of a script in a style, no two alike, and says
// how far each moves the pen.
func draw(style string, r *rand.Rand) ([]Glyph, float64) {
	advance := 70.0
	cols := []float64{10, 30, 50}
	rows := []float64{10, 37, 63, 90}
	node := func() pt { return pt{cols[r.IntN(3)], rows[r.IntN(4)]} }
	line := func(a, b pt) string { return "M" + a.String() + "L" + b.String() }
	seen := map[string]bool{}
	var one func() string
	switch style {
	case StyleRunes:
		one = func() string {
			var parts []string
			x := cols[r.IntN(3)]
			if r.Float64() < 0.75 {
				// A stem the full height, as most runes have.
				parts = append(parts, line(pt{x, 10}, pt{x, 90}))
			}
			for len(parts) < 2+r.IntN(2) {
				a, b := node(), node()
				if a == b || a.y == b.y || (a.x == b.x && a.x == x) {
					continue // no stroke along the grain, none over the stem
				}
				parts = append(parts, line(a, b))
			}
			return strings.Join(parts, "")
		}
	case StyleRound:
		one = func() string {
			var parts []string
			for n := 1 + r.IntN(2); len(parts) < n; {
				a, b, c := node(), node(), node()
				if a == b || (a.x == b.x && b.x == c.x) || (a.y == b.y && b.y == c.y) {
					continue
				}
				parts = append(parts, "M"+a.String()+"Q"+c.String()+" "+b.String())
			}
			switch r.IntN(4) {
			case 0:
				c := node()
				parts = append(parts, fmt.Sprintf("M%s %sa7 7 0 1 0 14 0a7 7 0 1 0 -14 0", num(c.x-7), num(c.y)))
			case 1:
				a, b := node(), node()
				if a != b {
					parts = append(parts, line(a, b))
				}
			}
			return strings.Join(parts, "")
		}
	case StyleSeal:
		one = func() string {
			// A walk along the grid, turning at right angles.
			x, y := r.IntN(3), r.IntN(4)
			d := "M" + pt{cols[x], rows[y]}.String()
			steps := 0
			for n := 3 + r.IntN(3); steps < n; {
				nx, ny := x, y
				if r.IntN(2) == 0 {
					nx = r.IntN(3)
				} else {
					ny = r.IntN(4)
				}
				if nx == x && ny == y {
					continue
				}
				x, y = nx, ny
				d += "L" + pt{cols[x], rows[y]}.String()
				steps++
			}
			if r.IntN(3) == 0 {
				a := pt{cols[r.IntN(3)], rows[r.IntN(4)]}
				d += line(a, pt{a.x, a.y + 1})
			}
			return d
		}
	case StyleNotch:
		advance = 60
		one = func() string {
			// The stem runs through the word; the strokes cross it or stand on one side.
			d := line(pt{0, 50}, pt{advance, 50})
			n := 1 + r.IntN(5)
			side := r.IntN(4) // above, below, across, slanted across
			gap := (advance - 16) / float64(n)
			for k := 0; k < n; k++ {
				x := 8 + gap*(float64(k)+0.5)
				switch side {
				case 0:
					d += line(pt{x, 50}, pt{x, 14})
				case 1:
					d += line(pt{x, 50}, pt{x, 86})
				case 2:
					d += line(pt{x, 18}, pt{x, 82})
				default:
					d += line(pt{x - 7, 82}, pt{x + 7, 18})
				}
			}
			if r.IntN(5) == 0 {
				d += line(pt{advance / 2, 6}, pt{advance/2 + 1, 6})
			}
			return d
		}
	default:
		one = func() string {
			// The line over the word, and what hangs from it.
			d := line(pt{0, 12}, pt{advance, 12})
			x := cols[r.IntN(3)] + 5
			d += line(pt{x, 12}, pt{x, rows[2+r.IntN(2)]})
			for n := 1 + r.IntN(2); n > 0; n-- {
				a, b, c := node(), node(), node()
				if a == b || a.y <= 12 && b.y <= 12 {
					a, b = pt{x, 63}, pt{cols[r.IntN(3)], 90}
				}
				a.y, b.y = max(a.y, 30), max(b.y, 30)
				if r.IntN(2) == 0 {
					d += "M" + a.String() + "Q" + c.String() + " " + b.String()
				} else {
					d += line(a, b)
				}
			}
			return d
		}
	}
	glyphs := make26(func() string {
		for try := 0; ; try++ {
			d := one()
			if !seen[d] || try > 200 {
				seen[d] = true
				return d
			}
		}
	})
	return glyphs, advance
}

func make26(next func() string) []Glyph {
	out := make([]Glyph, 26)
	for i := range out {
		out[i] = Glyph{Latin: string(rune('a' + i)), Path: next()}
	}
	return out
}

// plain maps the letters with marks that the map's names use to the bare
// letter the script has a sign for.
var plain = map[rune]rune{
	'á': 'a', 'à': 'a', 'â': 'a', 'ä': 'a', 'ã': 'a', 'å': 'a', 'ā': 'a', 'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e', 'ē': 'e',
	'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i', 'ī': 'i', 'ó': 'o', 'ò': 'o', 'ô': 'o', 'ö': 'o', 'õ': 'o', 'ō': 'o', 'ø': 'o',
	'ú': 'u', 'ù': 'u', 'û': 'u', 'ü': 'u', 'ū': 'u', 'ý': 'y', 'ÿ': 'y', 'ñ': 'n', 'ç': 'c', 'š': 's', 'ž': 'z', 'č': 'c',
	'ð': 'd', 'þ': 't', 'ß': 's', 'ł': 'l', 'ğ': 'g', 'ş': 's', 'ı': 'i',
}

// letters reads a text as the signs to write it with: 0 to 25, and -1 for
// a gap between words. Anything the script has no sign for is a gap, and
// two gaps running are one.
func letters(text string) []int {
	var out []int
	for _, c := range strings.ToLower(text) {
		if p, ok := plain[c]; ok {
			c = p
		}
		switch {
		case c >= 'a' && c <= 'z':
			out = append(out, int(c-'a'))
		case len(out) > 0 && out[len(out)-1] >= 0:
			out = append(out, -1)
		}
	}
	for len(out) > 0 && out[len(out)-1] < 0 {
		out = out[:len(out)-1]
	}
	return out
}

// gapShare is the width of the gap between two words, beside a sign's.
const gapShare = 0.6

// Width is how wide a text is when written at a size: the height of a sign.
func (sc *Script) Width(text string, size float64) float64 {
	w := 0.0
	for _, l := range letters(text) {
		if l < 0 {
			w += gapShare * sc.Advance
		} else {
			w += sc.Advance
		}
	}
	return w * size / Em
}

// Write is a text in the script as an SVG group of stroked paths: its left
// end at x, the foot of its signs at y, each sign size high. The group has
// no colour: it takes the stroke of what it is put in. "" for a text with
// no letter in it.
func (sc *Script) Write(text string, x, y, size float64) string {
	ls := letters(text)
	if len(ls) == 0 {
		return ""
	}
	if sc.Direction == "rtl" {
		for i, j := 0, len(ls)-1; i < j; i, j = i+1, j-1 {
			ls[i], ls[j] = ls[j], ls[i]
		}
	}
	k := size / Em
	var b strings.Builder
	fmt.Fprintf(&b, `<g fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="%s" transform="translate(%s %s) scale(%s)">`,
		num(round2(sc.Stroke)), num(round2(x)), num(round2(y-size)), strconv.FormatFloat(k, 'g', 4, 64))
	at := 0.0
	for _, l := range ls {
		if l < 0 {
			at += gapShare * sc.Advance
			continue
		}
		fmt.Fprintf(&b, `<path transform="translate(%s 0)" d="%s"/>`, num(round2(at)), sc.Glyphs[l].Path)
		at += sc.Advance
	}
	b.WriteString("</g>")
	return b.String()
}

func round2(v float64) float64 { return float64(int64(v*100+0.5*sign(v))) / 100 }

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}
