// Package heraldry designs a flag for a state: a layout of fields, the
// tinctures they are painted in, and a charge laid over them. A flag is a
// pure function of the world's seed, the state's key, its culture and its
// land, so it never changes when the state is renamed or a neighbour moves.
//
// States of one culture share a family: a few layouts and tinctures they
// favour and a kind of charge, so the flags of one people look related. The
// land picks the charge where it is telling: a mountain for a high country,
// waves for an island, a sun for a desert, a tree for a forest, a crown for
// an empire. The rule of tincture is kept: a metal (gold or silver) never
// lies on a metal, nor a colour on a colour, where it can be helped.
package heraldry

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

// Land is what a state's ground says about it.
type Land struct {
	Coastal   bool // it has a sea coast
	Island    bool // it shares no land border
	Mountains bool // its highest point stands well over 2,500 m
	Desert    bool // much of it is desert
	Forest    bool // much of it is forest
	Cold      bool // it lies far toward a pole
	Tropical  bool // it lies near the equator
	River     bool // a great river runs through it
	Empire    bool // it rose by bringing others under it
}

// Spec is everything a flag is drawn from.
type Spec struct {
	Seed    uint64 // the world's master seed
	Key     string // the state's own key: it names the state however it changes
	Culture int    // its culture's id, 0 for none
	Land    Land
}

// Tinctures by name, and which of them are metals.
var Tinctures = map[string]string{
	"gules": "#c0262d", "azure": "#1f4e9c", "vert": "#227a43", "sable": "#1d1d1f", "purpure": "#5c2d82",
	"tenne": "#d8712a", "celeste": "#4b93d6", "sanguine": "#7c1e2c", "or": "#efbd2f", "argent": "#f4f1e8",
}

var colours = []string{"gules", "azure", "vert", "sable", "purpure", "tenne", "celeste", "sanguine"}
var metals = []string{"or", "argent"}

// IsMetal says whether a tincture is gold or silver.
func IsMetal(t string) bool { return t == "or" || t == "argent" }

// Layouts, each a way of dividing the field.
var Layouts = []string{"fess2", "pale2", "fess3", "pale3", "cross", "saltire", "canton", "hoist", "bend", "quarters", "bordure", "plain"}

// Charges that can be laid on a flag.
var Charges = []string{"star", "sun", "crescent", "disc", "mountain", "waves", "tree", "crown", "tower", "anchor", "cross", "diamond", "stars3"}

// Design is a flag decided, before it is drawn.
type Design struct {
	Layout string
	// Fields are the tinctures of the layout's parts, in the order the
	// layout paints them (see fields()).
	Fields []string
	Charge string // "" for none
	// ChargeTincture is the charge's own tincture.
	ChargeTincture string
	// At is where the charge sits: "centre", "canton" or "hoist".
	At string
}

func stream(parts ...string) *rand.Rand {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	return rand.New(rand.NewPCG(binary.LittleEndian.Uint64(sum), binary.LittleEndian.Uint64(sum[8:])))
}

// family is what the flags of one culture share.
type family struct {
	layouts  []string
	palette  []string // two or three colours…
	metal    string   // …and the metal they favour
	charges  []string // the kind of charge it favours when the land says nothing
	noCharge float64  // how often its flags go without one
}

func newFamily(seed uint64, culture int, key string) family {
	label := "culture-" + strconv.Itoa(culture)
	if culture <= 0 {
		// A state of no culture is a family of its own.
		label = "state-" + key
	}
	r := stream("heraldry", strconv.FormatUint(seed, 16), label)
	f := family{}
	order := r.Perm(len(Layouts))
	for _, i := range order[:3] {
		f.layouts = append(f.layouts, Layouts[i])
	}
	cs := r.Perm(len(colours))
	for _, i := range cs[:2+r.IntN(2)] {
		f.palette = append(f.palette, colours[i])
	}
	f.metal = metals[r.IntN(2)]
	styles := [][]string{
		{"star", "stars3", "crescent"}, // the sky at night
		{"sun", "disc"},                // the sun
		{"cross", "diamond"},           // geometric
		{"tower", "crown"},             // the realm
	}
	f.charges = styles[r.IntN(len(styles))]
	f.noCharge = 0.15 + 0.35*r.Float64()
	return f
}

// pick returns one of the list.
func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

// Decide designs the flag of a state.
func Decide(s Spec) Design {
	f := newFamily(s.Seed, s.Culture, s.Key)
	r := stream("heraldry", strconv.FormatUint(s.Seed, 16), "flag", s.Key)
	d := Design{Layout: pick(r, f.layouts)}
	if r.Float64() < 0.12 {
		d.Layout = pick(r, Layouts)
	}
	// Tinctures: the family's colours first, its metal between them.
	pal := append([]string(nil), f.palette...)
	r.Shuffle(len(pal), func(i, j int) { pal[i], pal[j] = pal[j], pal[i] })
	if r.Float64() < 0.3 {
		pal = append(pal, pick(r, colours))
	}
	metal := f.metal
	if r.Float64() < 0.25 {
		metal = pick(r, metals)
	}
	other := "argent"
	if metal == "argent" {
		other = "or"
	}
	c := func(k int) string { return pal[k%len(pal)] }
	switch d.Layout {
	case "fess2", "pale2", "bend":
		d.Fields = []string{c(0), metal}
		if r.Float64() < 0.4 {
			d.Fields = []string{metal, c(0)}
		}
	case "fess3", "pale3":
		if r.Float64() < 0.5 {
			d.Fields = []string{c(0), metal, c(1)}
		} else {
			d.Fields = []string{metal, c(0), other}
		}
	case "cross", "saltire":
		d.Fields = []string{c(0), metal} // field, then the cross
		if r.Float64() < 0.3 {
			d.Fields = []string{metal, c(0)}
		}
	case "canton":
		d.Fields = []string{c(0), metal} // field, then the canton
		if r.Float64() < 0.5 {
			d.Fields = []string{metal, c(0)}
		}
	case "hoist":
		d.Fields = []string{c(0), metal, c(1)} // two bands, then the triangle
	case "quarters":
		d.Fields = []string{c(0), metal, metal, c(0)}
		if r.Float64() < 0.4 {
			d.Fields = []string{c(0), metal, other, c(1)}
		}
	case "bordure":
		d.Fields = []string{metal, c(0)} // border, then the field inside it
	default: // plain
		d.Fields = []string{c(0)}
	}
	// The charge: the land first, then the family's taste.
	var said []string
	l := s.Land
	if l.Empire {
		said = append(said, "crown")
	}
	if l.Mountains {
		said = append(said, "mountain")
	}
	if l.Island {
		said = append(said, "waves", "anchor")
	} else if l.Coastal && r.Float64() < 0.4 {
		said = append(said, "anchor")
	}
	if l.River && r.Float64() < 0.5 {
		said = append(said, "waves")
	}
	if l.Desert {
		said = append(said, "sun")
	}
	if l.Forest {
		said = append(said, "tree")
	}
	if l.Cold {
		said = append(said, "star")
	}
	if l.Tropical && r.Float64() < 0.4 {
		said = append(said, "sun")
	}
	switch {
	case d.Layout == "plain" || d.Layout == "bordure" || d.Layout == "canton" || d.Layout == "hoist":
		// These layouts are made for a charge: they always carry one.
	case r.Float64() < f.noCharge:
		return d
	}
	if len(said) > 0 && r.Float64() < 0.7 {
		d.Charge = pick(r, said)
	} else {
		d.Charge = pick(r, f.charges)
	}
	d.At = "centre"
	switch d.Layout {
	case "canton":
		d.At = "canton"
	case "hoist":
		d.At = "hoist"
	case "cross", "quarters":
		// The middle is taken by the cross or the meeting of the quarters.
		d.At = "canton"
	}
	behind := d.behind()
	if IsMetal(behind) {
		d.ChargeTincture = c(1)
		if d.ChargeTincture == behind {
			d.ChargeTincture = c(0)
		}
	} else {
		d.ChargeTincture = metal
		if metal == behind {
			d.ChargeTincture = other
		}
	}
	return d
}

// behind is the tincture the charge lies on.
func (d Design) behind() string {
	switch d.At {
	case "canton":
		if d.Layout == "canton" {
			return d.Fields[1]
		}
		return d.Fields[0]
	case "hoist":
		return d.Fields[2]
	}
	switch d.Layout {
	case "fess3", "pale3":
		return d.Fields[1]
	case "bordure":
		return d.Fields[1]
	case "saltire":
		return d.Fields[1]
	}
	return d.Fields[0]
}

// Width and height of the flag in its own units.
const (
	W = 60.0
	H = 40.0
)

func num(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

func rect(b *strings.Builder, x, y, w, h float64, t string) {
	fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`, num(x), num(y), num(w), num(h), Tinctures[t])
}

func poly(b *strings.Builder, t string, pts ...float64) {
	b.WriteString(`<path d="M`)
	for i := 0; i+1 < len(pts); i += 2 {
		if i > 0 {
			b.WriteString("L")
		}
		b.WriteString(num(pts[i]) + " " + num(pts[i+1]))
	}
	fmt.Fprintf(b, `Z" fill="%s"/>`, Tinctures[t])
}

// fields paints the layout.
func (d Design) fields(b *strings.Builder) {
	f := d.Fields
	switch d.Layout {
	case "fess2":
		rect(b, 0, 0, W, H/2, f[0])
		rect(b, 0, H/2, W, H/2, f[1])
	case "pale2":
		rect(b, 0, 0, W/2, H, f[0])
		rect(b, W/2, 0, W/2, H, f[1])
	case "fess3":
		for k := 0; k < 3; k++ {
			rect(b, 0, float64(k)*H/3, W, H/3, f[k])
		}
	case "pale3":
		for k := 0; k < 3; k++ {
			rect(b, float64(k)*W/3, 0, W/3, H, f[k])
		}
	case "cross":
		rect(b, 0, 0, W, H, f[0])
		rect(b, 17, 0, 7, H, f[1])
		rect(b, 0, H/2-3.5, W, 7, f[1])
	case "saltire":
		rect(b, 0, 0, W, H, f[0])
		poly(b, f[1], 0, 0, 6, 0, W, H-4, W, H, W-6, H, 0, 4)
		poly(b, f[1], W, 0, W, 4, 6, H, 0, H, 0, H-4, W-6, 0)
	case "canton":
		rect(b, 0, 0, W, H, f[0])
		rect(b, 0, 0, W/2, H/2, f[1])
	case "hoist":
		rect(b, 0, 0, W, H/2, f[0])
		rect(b, 0, H/2, W, H/2, f[1])
		poly(b, f[2], 0, 0, 26, H/2, 0, H)
	case "bend":
		rect(b, 0, 0, W, H, f[0])
		poly(b, f[1], W, 0, W, H, 0, H)
	case "quarters":
		rect(b, 0, 0, W/2, H/2, f[0])
		rect(b, W/2, 0, W/2, H/2, f[1])
		rect(b, 0, H/2, W/2, H/2, f[2])
		rect(b, W/2, H/2, W/2, H/2, f[3])
	case "bordure":
		rect(b, 0, 0, W, H, f[0])
		rect(b, 4, 4, W-8, H-8, f[1])
	default:
		rect(b, 0, 0, W, H, f[0])
	}
}

// chargePlace is where the charge sits and how big it is: centre and radius.
func (d Design) chargePlace() (x, y, r float64) {
	switch d.At {
	case "canton":
		return W / 4, H / 4, 7.5
	case "hoist":
		return 9, H / 2, 6.5
	}
	if d.Layout == "plain" || d.Layout == "bordure" {
		return W / 2, H / 2, 12
	}
	if d.Layout == "fess3" || d.Layout == "pale3" {
		return W / 2, H / 2, 9
	}
	return W / 2, H / 2, 10
}

// star returns the points of a five-pointed star.
func star(cx, cy, r float64) []float64 {
	var pts []float64
	for k := 0; k < 10; k++ {
		a := -math.Pi/2 + float64(k)*math.Pi/5
		rr := r
		if k%2 == 1 {
			rr = r * 0.4
		}
		pts = append(pts, cx+rr*math.Cos(a), cy+rr*math.Sin(a))
	}
	return pts
}

// charge draws the charge in tincture t, centred on (x, y), r across.
func charge(b *strings.Builder, kind string, x, y, r float64, t string) {
	fill := Tinctures[t]
	switch kind {
	case "star":
		poly(b, t, star(x, y, r)...)
	case "stars3":
		for k := -1; k <= 1; k++ {
			poly(b, t, star(x+float64(k)*r*0.72, y+math.Abs(float64(k))*r*0.25, r*0.38)...)
		}
	case "sun":
		fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, num(x), num(y), num(r*0.45), fill)
		for k := 0; k < 12; k++ {
			a := float64(k) * math.Pi / 6
			a1, a2 := a-0.12, a+0.12
			poly(b, t, x+r*0.55*math.Cos(a1), y+r*0.55*math.Sin(a1), x+r*math.Cos(a), y+r*math.Sin(a), x+r*0.55*math.Cos(a2), y+r*0.55*math.Sin(a2))
		}
	case "crescent":
		// Two arcs: the outer edge of a disc, and the edge of a smaller disc
		// set off toward the fly.
		fmt.Fprintf(b, `<path d="M%s %sA%s %s 0 1 0 %s %sA%s %s 0 1 1 %s %sZ" fill="%s"/>`,
			num(x+r*0.3), num(y-r*0.85), num(r*0.9), num(r*0.9), num(x+r*0.3), num(y+r*0.85),
			num(r*0.72), num(r*0.72), num(x+r*0.3), num(y-r*0.85), fill)
	case "disc":
		fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, num(x), num(y), num(r*0.75), fill)
	case "mountain":
		poly(b, t, x-r, y+r*0.7, x-r*0.4, y-r*0.35, x-r*0.12, y+r*0.05, x+r*0.28, y-r*0.75, x+r, y+r*0.7)
	case "waves":
		for k := -1; k <= 1; k++ {
			yy := y + float64(k)*r*0.5
			fmt.Fprintf(b, `<path d="M%s %sq%s %s %s 0t%s 0t%s 0t%s 0" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round"/>`,
				num(x-r), num(yy), num(r*0.25), num(-r*0.3), num(r*0.5), num(r*0.5), num(r*0.5), num(r*0.5), fill, num(r*0.16))
		}
	case "tree":
		rect(b, x-r*0.1, y+r*0.35, r*0.2, r*0.5, t)
		poly(b, t, x, y-r, x+r*0.55, y-r*0.15, x+r*0.3, y-r*0.15, x+r*0.75, y+r*0.45, x-r*0.75, y+r*0.45, x-r*0.3, y-r*0.15, x-r*0.55, y-r*0.15)
	case "crown":
		poly(b, t, x-r*0.8, y+r*0.5, x-r*0.8, y-r*0.5, x-r*0.4, y, x, y-r*0.7, x+r*0.4, y, x+r*0.8, y-r*0.5, x+r*0.8, y+r*0.5)
		rect(b, x-r*0.8, y+r*0.58, r*1.6, r*0.22, t)
	case "tower":
		poly(b, t, x-r*0.55, y+r*0.85, x-r*0.55, y-r*0.6, x-r*0.35, y-r*0.6, x-r*0.35, y-r*0.85, x-r*0.12, y-r*0.85, x-r*0.12, y-r*0.6,
			x+r*0.12, y-r*0.6, x+r*0.12, y-r*0.85, x+r*0.35, y-r*0.85, x+r*0.35, y-r*0.6, x+r*0.55, y-r*0.6, x+r*0.55, y+r*0.85)
	case "anchor":
		sw := num(r * 0.17)
		fmt.Fprintf(b, `<g fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round"><circle cx="%s" cy="%s" r="%s"/><path d="M%s %sV%sM%s %sH%sM%s %sA%s %s 0 0 0 %s %s"/></g>`,
			fill, sw, num(x), num(y-r*0.72), num(r*0.16), num(x), num(y-r*0.56), num(y+r*0.85), num(x-r*0.35), num(y-r*0.3), num(x+r*0.35),
			num(x-r*0.75), num(y+r*0.25), num(r*0.75), num(r*0.75), num(x+r*0.75), num(y+r*0.25))
	case "cross":
		rect(b, x-r*0.22, y-r*0.85, r*0.44, r*1.7, t)
		rect(b, x-r*0.85, y-r*0.22, r*1.7, r*0.44, t)
	case "diamond":
		poly(b, t, x, y-r*0.9, x+r*0.65, y, x, y+r*0.9, x-r*0.65, y)
	}
}

// SVG draws a designed flag as a standalone SVG document, width pixels wide.
func (d Design) SVG(width int) string {
	var b strings.Builder
	h := int(math.Round(float64(width) * H / W))
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%d" height="%d">`, num(W), num(H), width, h)
	b.WriteString(d.Inner())
	b.WriteString(`</svg>`)
	return b.String()
}

// Inner is the flag's shapes without the <svg> around them, in a 60 × 40
// box with a thin dark edge, for drawing it inside another picture.
func (d Design) Inner() string {
	var b strings.Builder
	d.fields(&b)
	if d.Charge != "" {
		x, y, r := d.chargePlace()
		charge(&b, d.Charge, x, y, r, d.ChargeTincture)
	}
	fmt.Fprintf(&b, `<rect x="0.25" y="0.25" width="%s" height="%s" fill="none" stroke="#000" stroke-opacity="0.35" stroke-width="0.5"/>`, num(W-0.5), num(H-0.5))
	return b.String()
}

// SVG designs and draws the flag of a state.
func SVG(s Spec, width int) string { return Decide(s).SVG(width) }
