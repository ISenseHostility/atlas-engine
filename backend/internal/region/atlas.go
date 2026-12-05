package region

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"

	"planet/internal/world"
)

// An atlas page of a region: the square drawn for print, as one SVG. Three
// styles, as the world's atlas has them: a hand-drawn map on old paper, the
// same in black ink, and a hex map for the table, whose hexes are a whole
// number of km across.

const (
	AtlasParchment = "parchment"
	AtlasInk       = "ink"
	AtlasHex       = "hex"
)

// AtlasStyles are the styles a region's atlas page comes in.
var AtlasStyles = []string{AtlasParchment, AtlasInk, AtlasHex}

// AtlasOptions says how a region's page is drawn.
type AtlasOptions struct {
	Style string // "" for parchment
	Title string // "" for "A region"
	// HexKm is how far a hex of the hex map reaches from side to side, which
	// is also how far its middle lies from its neighbours'; 0 picks a round
	// number that puts about thirty hexes down the page.
	HexKm float64
}

const (
	atlasPageW = 230.0 // mm
	atlasPageH = 266.0
	atlasMap   = 210.0 // the map is a square this wide
	atlasX     = 10.0
	atlasY     = 26.0
	atlasFont  = `'IM Fell English','Palatino Linotype',Palatino,'Book Antiqua',Georgia,'Times New Roman',serif`
)

type atlasInk struct {
	paper, ink, water, border, road, halo string
}

var atlasInks = map[string]atlasInk{
	AtlasParchment: {paper: "#efe2c2", ink: "#3b2b1d", water: "#3d5d70", border: "#8c3a2b", road: "#7a5232", halo: "#f4ead0"},
	AtlasInk:       {paper: "#ffffff", ink: "#1b1b1b", water: "#1b1b1b", border: "#1b1b1b", road: "#1b1b1b", halo: "#ffffff"},
	AtlasHex:       {paper: "#fbf8ef", ink: "#3b3029", water: "#2d5f82", border: "#a3392b", road: "#6f4a2c", halo: "#fbf8ef"},
}

// niceHexKm are the hex sizes the page picks from.
var niceHexKm = []float64{1, 2, 3, 5, 6, 10, 12, 15, 20, 24, 25, 30, 40, 50, 60, 100, 120, 150, 200, 250, 300}

// HexKmFor is the hex size a region of the given width is drawn with: the
// one asked for, held to between 6 and 80 hexes down the page, or the
// smallest round one that puts no more than 32 there.
func HexKmFor(sizeKm, asked float64) float64 {
	if asked > 0 && !math.IsNaN(asked) && !math.IsInf(asked, 0) {
		return math.Max(sizeKm/80, math.Min(sizeKm/6, asked))
	}
	for _, km := range niceHexKm {
		if sizeKm/km <= 32 {
			return km
		}
	}
	return niceHexKm[len(niceHexKm)-1]
}

func num(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

func hexOf(c rgb) string {
	b := func(v float64) int { return int(clamp(v, 0, 1)*255 + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", b(c[0]), b(c[1]), b(c[2]))
}

// niceLength is the longest round length not over v: 1, 2 or 5 times a power of ten.
func niceLength(v float64) float64 {
	if v <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{5, 2, 1} {
		if m*p <= v {
			return m * p
		}
	}
	return p
}

// Atlas draws the region as a page for print.
func (r *Region) Atlas(o AtlasOptions) ([]byte, error) {
	if o.Style == "" {
		o.Style = AtlasParchment
	}
	pal, ok := atlasInks[o.Style]
	if !ok {
		return nil, fmt.Errorf("style must be one of %s", strings.Join(AtlasStyles, ", "))
	}
	title := strings.TrimSpace(o.Title)
	if r := []rune(title); len(r) > 80 {
		title = string(r[:80])
	}
	if title == "" {
		title = "A region"
	}
	s := atlasMap / float64(r.Size) // mm per pixel
	X := func(x float64) string { return num(atlasX + x*s) }
	Y := func(y float64) string { return num(atlasY + y*s) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%gmm" height="%gmm" viewBox="0 0 %g %g" font-family="%s">`+"\n",
		atlasPageW, atlasPageH, atlasPageW, atlasPageH, atlasFont)
	fmt.Fprintf(&b, "<title>%s</title>\n", html.EscapeString(title))
	fmt.Fprintf(&b, `<rect width="%g" height="%g" fill="%s"/>`+"\n", atlasPageW, atlasPageH, pal.paper)
	fmt.Fprintf(&b, `<defs><clipPath id="map"><rect x="%g" y="%g" width="%g" height="%g"/></clipPath></defs>`+"\n", atlasX, atlasY, atlasMap, atlasMap)

	// ---- the heading ----------------------------------------------------------
	fmt.Fprintf(&b, `<text x="%g" y="13" font-size="8" fill="%s">%s</text>`+"\n", atlasX, pal.ink, html.EscapeString(title))
	place := func(v float64, pos, neg string) string {
		d := pos
		if v < 0 {
			d = neg
		}
		return strconv.FormatFloat(math.Abs(v), 'f', 1, 64) + "° " + d
	}
	hexKm := HexKmFor(r.SizeKm, o.HexKm)
	sub := fmt.Sprintf("%s, %s · %s km across · 1 cm to %s km", place(r.Lat, "N", "S"), place(r.Lon, "E", "W"), num(r.SizeKm), num(r.SizeKm/atlasMap*10))
	if o.Style == AtlasHex {
		sub += fmt.Sprintf(" · 1 hex = %s km", num(hexKm))
	}
	fmt.Fprintf(&b, `<text x="%g" y="20.5" font-size="3.6" font-style="italic" fill="%s">%s</text>`+"\n", atlasX, pal.ink, html.EscapeString(sub))

	// ---- the ground -----------------------------------------------------------
	b.WriteString(`<g clip-path="url(#map)">` + "\n")
	var legend [][2]string // colour, name: the hex map's key
	if o.Style == AtlasHex {
		legend = r.atlasHexes(&b, pal, hexKm)
	} else {
		pic, err := r.atlasGround(o.Style)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, `<image x="%g" y="%g" width="%g" height="%g" preserveAspectRatio="none" xlink:href="data:image/png;base64,%s"/>`+"\n",
			atlasX, atlasY, atlasMap, atlasMap, base64.StdEncoding.EncodeToString(pic))
	}

	// ---- rivers, roads, tracks, bridges ---------------------------------------
	path := func(pts [][2]float64) string {
		var p strings.Builder
		for k, pt := range pts {
			if k == 0 {
				p.WriteString("M")
			} else {
				p.WriteString("L")
			}
			p.WriteString(X(pt[0]) + " " + Y(pt[1]))
		}
		return p.String()
	}
	fmt.Fprintf(&b, `<g fill="none" stroke="%s" stroke-linecap="round" stroke-linejoin="round">`+"\n", pal.water)
	for _, rv := range r.Rivers {
		pts := make([][2]float64, len(rv.Points))
		q := 0.0
		for k, p := range rv.Points {
			pts[k] = [2]float64{float64(p[0]), float64(p[1])}
			q = math.Max(q, float64(p[2]))
		}
		fmt.Fprintf(&b, `<path stroke-width="%s" d="%s"/>`+"\n", num(clamp(0.14+0.1*math.Log10(1+q), 0.14, 0.7)), path(pts))
	}
	b.WriteString("</g>\n")
	lines := func(in []Line, width float64, dash string) {
		fmt.Fprintf(&b, `<g fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round" stroke-linejoin="round"%s>`+"\n", pal.road, num(width), dash)
		for _, l := range in {
			pts := make([][2]float64, len(l))
			for k, p := range l {
				pts[k] = [2]float64{float64(p[0]), float64(p[1])}
			}
			fmt.Fprintf(&b, `<path d="%s"/>`+"\n", path(pts))
		}
		b.WriteString("</g>\n")
	}
	lines(r.Roads, 0.42, ` stroke-dasharray="1.6 0.9"`)
	lines(r.Tracks, 0.26, ` stroke-dasharray="0.3 0.8"`)
	// A bridge: two short strokes either side of the way, like a printed map's.
	fmt.Fprintf(&b, `<g stroke="%s" stroke-width="0.3" fill="%s">`+"\n", pal.ink, pal.halo)
	for _, br := range r.Bridges {
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="1.5" height="0.9" rx="0.2"/>`+"\n", num(atlasX+br.X*s-0.75), num(atlasY+br.Y*s-0.45))
	}
	b.WriteString("</g>\n")

	// ---- names ----------------------------------------------------------------
	var taken [][4]float64
	free := func(x, y, w, h float64) bool {
		bx := [4]float64{x, y - h, x + w, y + 0.25*h}
		if bx[0] < atlasX+0.5 || bx[1] < atlasY+0.5 || bx[2] > atlasX+atlasMap-0.5 || bx[3] > atlasY+atlasMap-0.5 {
			return false
		}
		for _, t := range taken {
			if bx[0] < t[2] && t[0] < bx[2] && bx[1] < t[3] && t[1] < bx[3] {
				return false
			}
		}
		taken = append(taken, bx)
		return true
	}
	text := func(x, y, size float64, name, extra string) {
		fmt.Fprintf(&b, `<text x="%s" y="%s" font-size="%s" stroke="%s" stroke-width="%s" stroke-linejoin="round" paint-order="stroke"%s>%s</text>`+"\n",
			num(x), num(y), num(size), pal.halo, num(size*0.22), extra, html.EscapeString(name))
	}
	width := func(name string, size float64) float64 { return 0.5 * size * float64(len([]rune(name))) }
	// A name goes to the right of its mark, or to the left, above or below where that is taken.
	beside := func(px, py, gap, size float64, name, extra string) {
		w := width(name, size)
		for _, at := range [][3]float64{{gap, size * 0.35, 0}, {-gap - w, size * 0.35, 0}, {-w / 2, -gap, 0}, {-w / 2, gap + size*0.8, 0}} {
			if free(px+at[0], py+at[1], w, size) {
				text(px+at[0], py+at[1], size, name, extra)
				return
			}
		}
	}
	towns := append([]Town(nil), r.Towns...)
	sort.SliceStable(towns, func(a, c int) bool {
		if towns[a].Capital != towns[c].Capital {
			return towns[a].Capital
		}
		return towns[a].Population > towns[c].Population
	})
	for _, t := range towns {
		if !r.Inside(t.X, t.Y) {
			continue
		}
		px, py := atlasX+t.X*s, atlasY+t.Y*s
		rad, size := 0.95, 3.0
		if t.Capital {
			rad, size = 1.35, 3.6
			fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" stroke="%s" stroke-width="0.35"/>`, num(px), num(py), num(rad), pal.halo, pal.ink)
			fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="0.55" fill="%s"/>`+"\n", num(px), num(py), pal.ink)
		} else {
			fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" stroke="%s" stroke-width="0.3"/>`+"\n", num(px), num(py), num(rad), pal.ink, pal.halo)
		}
		taken = append(taken, [4]float64{px - rad, py - rad, px + rad, py + rad})
		beside(px, py, rad+0.7, size, t.Name, fmt.Sprintf(` fill="%s"`, pal.ink))
	}
	for _, l := range r.Labels {
		if l.Kind != "country" {
			continue
		}
		size := 4.2
		name := strings.ToUpper(l.Name)
		w := width(name, size) * 1.5
		x, y := atlasX+l.X*s-w/2, atlasY+l.Y*s
		if free(x, y, w, size) {
			text(x, y, size, name, fmt.Sprintf(` fill="%s" fill-opacity=".75" letter-spacing="%s"`, pal.border, num(size*0.25)))
		}
	}
	for _, v := range r.Villages {
		px, py := atlasX+v.X*s, atlasY+v.Y*s
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="0.5" fill="%s" stroke="%s" stroke-width="0.25"/>`+"\n", num(px), num(py), pal.halo, pal.ink)
		taken = append(taken, [4]float64{px - 0.5, py - 0.5, px + 0.5, py + 0.5})
		beside(px, py, 1, 2.1, v.Name, fmt.Sprintf(` fill="%s" font-style="italic"`, pal.ink))
	}
	// Ruins: a broken ring, the largest lost towns first.
	ruins := append([]Ruin(nil), r.Ruins...)
	sort.SliceStable(ruins, func(a, c int) bool { return ruins[a].People > ruins[c].People })
	for k, ru := range ruins {
		if k >= 14 {
			break
		}
		px, py := atlasX+ru.X*s, atlasY+ru.Y*s
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="0.8" fill="%s" stroke="%s" stroke-width="0.3" stroke-dasharray="0.7 0.5"/>`+"\n", num(px), num(py), pal.halo, pal.ink)
		taken = append(taken, [4]float64{px - 0.9, py - 0.9, px + 0.9, py + 0.9})
		beside(px, py, 1.3, 2.1, ru.Name, fmt.Sprintf(` fill="%s" font-style="italic" fill-opacity=".8"`, pal.ink))
	}
	sights := append([]Sight(nil), r.Sights...)
	sort.SliceStable(sights, func(a, c int) bool { return sights[a].Major && !sights[c].Major })
	for k, st := range sights {
		if k >= 16 || !r.Inside(st.X, st.Y) {
			continue
		}
		px, py := atlasX+st.X*s, atlasY+st.Y*s
		if st.Kind == world.SightPeak || st.Kind == world.SightVolcano {
			fmt.Fprintf(&b, `<path d="M%s %sl0.9 -1.6l0.9 1.6z" fill="%s"/>`+"\n", num(px-0.9), num(py+0.6), pal.ink)
		} else {
			fmt.Fprintf(&b, `<path d="M%s %sl0.7 -0.7l0.7 0.7l-0.7 0.7z" fill="%s"/>`+"\n", num(px-0.7), num(py), pal.ink)
		}
		taken = append(taken, [4]float64{px - 1, py - 1, px + 1, py + 1})
		beside(px, py, 1.4, 2.3, st.Name, fmt.Sprintf(` fill="%s" font-style="italic"`, pal.ink))
	}
	for _, l := range r.Labels {
		if l.Kind == "country" {
			continue
		}
		size := 3.0
		w := width(l.Name, size)
		x, y := atlasX+l.X*s-w/2, atlasY+l.Y*s
		if free(x, y, w, size) {
			text(x, y, size, l.Name, fmt.Sprintf(` fill="%s" font-style="italic" letter-spacing="0.3"`, pal.water))
		}
	}
	b.WriteString("</g>\n")

	// ---- the frame, north, the scale and the key -------------------------------
	fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" fill="none" stroke="%s" stroke-width="0.5"/>`+"\n", atlasX, atlasY, atlasMap, atlasMap, pal.ink)
	fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" fill="none" stroke="%s" stroke-width="0.15"/>`+"\n", atlasX-1.2, atlasY-1.2, atlasMap+2.4, atlasMap+2.4, pal.ink)
	nx, ny := atlasX+atlasMap-8, atlasY+14
	fmt.Fprintf(&b, `<g fill="%s" stroke="%s" stroke-width="0.25"><path d="M%s %sl2.2 8l-2.2 -1.6l-2.2 1.6z"/><text x="%s" y="%s" font-size="3.2" text-anchor="middle" stroke="none">N</text></g>`+"\n",
		pal.ink, pal.halo, num(nx), num(ny-8), num(nx), num(ny+4))
	bar := niceLength(r.SizeKm / 3.5)
	barMM := bar / r.SizeKm * atlasMap
	by := atlasY + atlasMap + 8
	fmt.Fprintf(&b, `<g stroke="%s" stroke-width="0.25" font-size="2.8" fill="%s">`, pal.ink, pal.ink)
	for k := 0; k < 4; k++ {
		fill := pal.ink
		if k%2 == 1 {
			fill = pal.paper
		}
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="1.4" fill="%s"/>`, num(atlasX+float64(k)*barMM/4), num(by), num(barMM/4), fill)
	}
	fmt.Fprintf(&b, `<text x="%g" y="%s" stroke="none">0</text><text x="%s" y="%s" stroke="none" text-anchor="end">%s km</text></g>`+"\n",
		atlasX, num(by+5), num(atlasX+barMM), num(by+5), num(bar))
	kx, ky := atlasX+barMM+12, by+1.2
	key := func(mark, name string) {
		w := 9 + width(name, 2.8)
		if kx+w > atlasX+atlasMap {
			kx, ky = atlasX+barMM+12, ky+5.5
		}
		fmt.Fprintf(&b, `%s<text x="%s" y="%s" font-size="2.8" fill="%s">%s</text>`+"\n", fmt.Sprintf(mark, num(kx), num(ky-0.9)), num(kx+6.5), num(ky), pal.ink, html.EscapeString(name))
		kx += w + 4
	}
	if o.Style == AtlasHex {
		for _, l := range legend {
			key(`<rect x="%s" y="%s" width="5" height="2.4" transform="translate(0 -1.2)" stroke="`+pal.ink+`" stroke-width="0.15" fill="`+l[0]+`"/>`, l[1])
		}
	}
	line := func(colour, width, dash string) string {
		return `<path d="M%s %sh5" stroke="` + colour + `" stroke-width="` + width + `" fill="none"` + dash + `/>`
	}
	key(line(pal.water, "0.5", ""), "River")
	if len(r.Roads) > 0 {
		key(line(pal.road, "0.42", ` stroke-dasharray="1.6 0.9"`), "Road")
	}
	if len(r.Tracks) > 0 {
		key(line(pal.road, "0.26", ` stroke-dasharray="0.3 0.8"`), "Track")
	}
	if len(r.Bridges) > 0 {
		key(`<rect x="%s" y="%s" width="1.5" height="0.9" transform="translate(1.7 -0.45)" rx="0.2" fill="`+pal.halo+`" stroke="`+pal.ink+`" stroke-width="0.3"/>`, "Bridge")
	}
	if len(r.Towns) > 0 {
		key(`<circle cx="%s" cy="%s" r="0.95" transform="translate(2.5 0)" fill="`+pal.ink+`"/>`, "Town")
	}
	if len(r.Villages) > 0 {
		key(`<circle cx="%s" cy="%s" r="0.5" transform="translate(2.5 0)" fill="`+pal.halo+`" stroke="`+pal.ink+`" stroke-width="0.25"/>`, "Village")
	}
	if len(r.Ruins) > 0 {
		key(`<circle cx="%s" cy="%s" r="0.8" transform="translate(2.5 0)" fill="`+pal.halo+`" stroke="`+pal.ink+`" stroke-width="0.3" stroke-dasharray="0.7 0.5"/>`, "Ruin")
	}
	b.WriteString("</svg>\n")
	return []byte(b.String()), nil
}

// atlasGround paints the ground of the parchment and ink pages: land washed
// in its biome's colour or left white, the coast and the borders inked, the
// flanks shaded, the fields marked.
func (r *Region) atlasGround(style string) ([]byte, error) {
	w := r.Size
	img := image.NewNRGBA(image.Rect(0, 0, w, w))
	sh := r.shade()
	inked := style == AtlasInk
	paper, ink, border := hexColor("#f4ead0"), hexColor("#3b2b1d"), hexColor("#8c3a2b")
	sea, deep, lakeC := hexColor("#dcdcc1"), hexColor("#c3cdb9"), hexColor("#cfd8c6")
	if inked {
		paper, ink, border, sea, deep, lakeC = rgb{1, 1, 1}, hexColor("#1b1b1b"), hexColor("#1b1b1b"), rgb{1, 1, 1}, rgb{1, 1, 1}, rgb{1, 1, 1}
	}
	biome := map[uint8]rgb{}
	for _, bd := range r.BiomeTable {
		biome[uint8(bd.ID)] = hexColor(bd.Color)
	}
	water := func(i int) bool { return r.Ocean[i] != 0 || r.Lake[i] != 0 }
	block := max(6, int(math.Round(2.5/r.KmPerPixel)))
	for i := 0; i < w*w; i++ {
		x, y := i%w, i/w
		var c rgb
		switch {
		case r.Ocean[i] != 0:
			c = mix(sea, deep, smoothstep(0, 1500, -float64(r.Height[i])))
		case r.Lake[i] != 0:
			c = lakeC
		case inked:
			c = paper
			// The shaded flank, hatched: closer strokes where it is darker.
			if s := sh[i]; (s < 0.86 && (x+y)%4 == 0) || (s < 0.66 && (x+y)%4 == 2) {
				c = mix(paper, ink, 0.75)
			}
			if r.Farm != nil && r.Farm[i] != 0 && x%4 == 0 && y%4 == 0 {
				c = mix(paper, ink, 0.55)
			}
		default:
			c = mix(paper, biome[r.Biome[i]], 0.4)
			if ice := float64(r.Ice[i]); ice > 0 {
				c = mix(c, rgb{0.98, 0.98, 0.96}, smoothstep(0, 200, ice))
			}
			if r.Farm != nil && r.Farm[i] != 0 {
				c = mix(c, rgb{0.87, 0.78, 0.46}, 0.4)
				if x%block == 0 || y%block == 0 {
					c = mix(c, ink, 0.22)
				}
			}
			s := 1 + 0.55*(sh[i]-1)
			c = rgb{c[0] * s, c[1] * s, c[2] * s}
		}
		// The coast and the lake shores, and the borders between countries.
		for _, j := range [4]int{i - 1, i + 1, i - w, i + w} {
			if (j == i-1 && x == 0) || (j == i+1 && x == w-1) || j < 0 || j >= w*w {
				continue
			}
			if !water(i) && water(j) {
				c = mix(c, ink, 0.85)
				break
			}
			if r.Country != nil && !water(i) && !water(j) && r.Country[j] != r.Country[i] && (!inked || (x+y)%6 < 4) {
				c = mix(c, border, 0.7)
			}
		}
		img.Pix[4*i] = uint8(clamp(c[0], 0, 1)*255 + 0.5)
		img.Pix[4*i+1] = uint8(clamp(c[1], 0, 1)*255 + 0.5)
		img.Pix[4*i+2] = uint8(clamp(c[2], 0, 1)*255 + 0.5)
		img.Pix[4*i+3] = 255
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// The grounds of a hex that are no biome.
const (
	kindSea = -1 - iota
	kindLake
	kindIce
)

// hexCell is one hex of a region's hex map, placed on the atlas page in mm.
type hexCell struct {
	cx, cy   float64
	kind     int // a biome id, or one of the kinds above
	country  uint8
	relief   float64
	farm     bool
	onRaster bool
	// minority is the people at the hex's middle when they are not its country's own.
	minority string
}

// hexSheet is a region's hex map: flat-topped hexes in columns from the
// left, the odd columns half a hex lower. The page (atlasHexes) and the key
// (HexKey) both read it, so they number and name the same hexes.
type hexSheet struct {
	hh, rad    float64 // side to side and corner radius, mm
	cols, rows int
	cells      []hexCell       // column by column
	used       map[int]float64 // how many hexes hold each ground
}

func (s *hexSheet) at(c, row int) *hexCell {
	if c < 0 || row < 0 || c >= s.cols || row >= s.rows {
		return nil
	}
	return &s.cells[c*s.rows+row]
}

// numbered reports whether a hex lies whole on the map, and so has a number.
func (s *hexSheet) numbered(cl *hexCell) bool {
	return cl != nil && cl.onRaster && cl.cy-s.hh/2 >= atlasY-0.1 && cl.cx+s.rad <= atlasX+atlasMap+0.1 && cl.cy+s.hh/2 <= atlasY+atlasMap+0.1
}

// hexNumber is a hex's number, column then row: rows count a column's whole hexes from the top.
func hexNumber(c, row int) string { return fmt.Sprintf("%02d%02d", c+1, row+c%2) }

// locate is the hex a point of the page falls in, with its column and row.
func (s *hexSheet) locate(mx, my float64) (*hexCell, int, int) {
	c0 := int(math.Round((mx - atlasX - s.rad) / (1.5 * s.rad)))
	var best *hexCell
	bc, br, bd := 0, 0, math.Inf(1)
	for c := c0 - 1; c <= c0+1; c++ {
		if c < 0 {
			continue
		}
		row := int(math.Round((my - atlasY - float64(c%2)*s.hh/2) / s.hh))
		if cl := s.at(c, row); cl != nil {
			if d := math.Hypot(mx-cl.cx, my-cl.cy); d < bd {
				best, bc, br, bd = cl, c, row, d
			}
		}
	}
	return best, bc, br
}

// hexSheet lays out the hexes of a region and reads the ground of each.
func (r *Region) hexSheet(hexKm float64) *hexSheet {
	hh := hexKm / r.SizeKm * atlasMap // side to side, mm
	rad := hh / math.Sqrt(3)          // corner radius
	cols := int(math.Ceil((atlasMap-0.5*rad)/(1.5*rad))) + 1
	rows := int(math.Ceil(atlasMap/hh)) + 2
	type cell = hexCell
	pix := func(mx, my float64) (int, bool) {
		x, y := int((mx-atlasX)/atlasMap*float64(r.Size)), int((my-atlasY)/atlasMap*float64(r.Size))
		if x < 0 || y < 0 || x >= r.Size || y >= r.Size {
			return 0, false
		}
		return y*r.Size + x, true
	}
	cells := make([]cell, cols*rows)
	used := map[int]float64{}
	for c := 0; c < cols; c++ {
		for row := 0; row < rows; row++ {
			cl := &cells[c*rows+row]
			cl.cx = atlasX + rad + 1.5*rad*float64(c)
			// The even columns start half a hex above the frame, so the hexes cover the map to its edge.
			cl.cy = atlasY + hh*float64(row) + float64(c%2)*hh/2
			count := map[int]int{}
			lo, hi := math.Inf(1), math.Inf(-1)
			farm, seen := 0, 0
			for k := 0; k < 7; k++ {
				mx, my := cl.cx, cl.cy
				if k > 0 {
					sn, cs := math.Sincos(float64(k)*math.Pi/3 + math.Pi/6)
					mx, my = mx+0.55*rad*cs, my+0.55*rad*sn
				}
				i, ok := pix(mx, my)
				if !ok {
					continue
				}
				seen++
				switch {
				case r.Ocean[i] != 0:
					count[kindSea]++
				case r.Lake[i] != 0:
					count[kindLake]++
				case r.Ice[i] > 0:
					count[kindIce]++
				default:
					count[int(r.Biome[i])]++
					lo, hi = math.Min(lo, float64(r.Height[i])), math.Max(hi, float64(r.Height[i]))
					if r.Farm != nil && r.Farm[i] != 0 {
						farm++
					}
				}
				if k == 0 && r.Country != nil {
					cl.country = r.Country[i]
					cl.minority = r.minorityAt(i)
				}
			}
			if seen == 0 {
				continue
			}
			cl.onRaster = true
			// Water takes a hex it holds more than half of; else the commonest ground.
			cl.kind = kindSea
			if count[kindSea]*2 <= seen {
				best, first := 0, true
				for k, v := range count {
					if k != kindSea && (first || v > best || (v == best && k < cl.kind)) {
						cl.kind, best, first = k, v, false
					}
				}
			}
			if hi > lo {
				cl.relief = hi - lo
			}
			cl.farm = farm*2 > seen && cl.kind >= 0
			used[cl.kind] += 1
		}
	}
	return &hexSheet{hh: hh, rad: rad, cols: cols, rows: rows, cells: cells, used: used}
}

// atlasHexes draws the hex map's ground: flat-topped hexes in columns from
// the left, the odd columns half a hex lower, each in the colour of the
// ground most of it holds and numbered column then row, as hex games do. It
// answers with the colours used, for the key.
func (r *Region) atlasHexes(b *strings.Builder, pal atlasInk, hexKm float64) [][2]string {
	sh := r.hexSheet(hexKm)
	hh, rad, cols, rows, cells, used := sh.hh, sh.rad, sh.cols, sh.rows, sh.cells, sh.used
	type cell = hexCell
	biome := map[uint8]world.BiomeDef{}
	for _, bd := range r.BiomeTable {
		biome[uint8(bd.ID)] = bd
	}
	colour := func(kind int) string {
		switch kind {
		case kindSea:
			return "#8fbcd6"
		case kindLake:
			return "#a3cde0"
		case kindIce:
			return "#f1f4f6"
		}
		return hexOf(mix(rgb{1, 1, 1}, hexColor(biome[uint8(kind)].Color), 0.6))
	}
	corners := func(cl *cell) string {
		var p strings.Builder
		for k := 0; k < 6; k++ {
			sn, cs := math.Sincos(float64(k) * math.Pi / 3)
			if k == 0 {
				p.WriteString("M")
			} else {
				p.WriteString("L")
			}
			p.WriteString(num(cl.cx+rad*cs) + " " + num(cl.cy+rad*sn))
		}
		return p.String() + "Z"
	}
	fmt.Fprintf(b, `<g stroke="%s" stroke-width="%s" stroke-opacity=".45">`+"\n", pal.ink, num(math.Min(0.18, hh/30)))
	for i := range cells {
		if cl := &cells[i]; cl.onRaster {
			fmt.Fprintf(b, `<path fill="%s" d="%s"/>`+"\n", colour(cl.kind), corners(cl))
		}
	}
	b.WriteString("</g>\n")
	// What stands in a hex: peaks on high relief, hills on less, furrows on fields.
	fmt.Fprintf(b, `<g fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round" stroke-linejoin="round" stroke-opacity=".7">`+"\n", pal.ink, num(math.Max(0.12, hh/28)))
	for i := range cells {
		cl := &cells[i]
		if !cl.onRaster || cl.kind < 0 && cl.kind != kindIce {
			continue
		}
		u := hh / 6
		switch {
		case cl.relief >= 900:
			fmt.Fprintf(b, `<path d="M%s %sl%s %sl%s %sM%s %sl%s %sl%s %s"/>`+"\n", num(cl.cx-1.6*u), num(cl.cy+u), num(1.1*u), num(-2*u), num(1.1*u), num(2*u),
				num(cl.cx-0.2*u), num(cl.cy+u), num(0.8*u), num(-1.4*u), num(0.8*u), num(1.4*u))
		case cl.relief >= 350:
			fmt.Fprintf(b, `<path d="M%s %sq%s %s %s 0M%s %sq%s %s %s 0"/>`+"\n", num(cl.cx-1.5*u), num(cl.cy+0.6*u), num(0.8*u), num(-1.3*u), num(1.6*u),
				num(cl.cx), num(cl.cy+0.9*u), num(0.7*u), num(-1.1*u), num(1.4*u))
		case cl.farm:
			fmt.Fprintf(b, `<path d="M%s %sh%sM%s %sh%sM%s %sh%s"/>`+"\n", num(cl.cx-u), num(cl.cy+0.2*u), num(2*u), num(cl.cx-u), num(cl.cy+0.8*u), num(2*u),
				num(cl.cx-u), num(cl.cy+1.4*u), num(2*u))
		}
	}
	b.WriteString("</g>\n")
	// A border runs along the sides between hexes of two countries.
	fmt.Fprintf(b, `<g fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round" stroke-opacity=".85">`+"\n", pal.border, num(math.Max(0.35, hh/9)))
	at := func(c, row int) *cell {
		if c < 0 || row < 0 || c >= cols || row >= rows {
			return nil
		}
		return &cells[c*rows+row]
	}
	claimed := func(cl *cell) bool {
		return cl != nil && cl.onRaster && cl.kind != kindSea && cl.kind != kindLake && cl.country != world.CountryWater
	}
	for c := 0; c < cols; c++ {
		for row := 0; row < rows; row++ {
			cl := at(c, row)
			if !claimed(cl) {
				continue
			}
			// The three neighbours below and to the right; the others see this hex as theirs.
			odd := c % 2
			for _, nb := range [3][3]int{{c, row + 1, 1}, {c + 1, row + odd, 0}, {c + 1, row - 1 + odd, 5}} {
				o := at(nb[0], nb[1])
				if !claimed(o) || o.country == cl.country {
					continue
				}
				s1, c1 := math.Sincos(float64(nb[2]) * math.Pi / 3)
				s2, c2 := math.Sincos(float64(nb[2]+1) * math.Pi / 3)
				fmt.Fprintf(b, `<path d="M%s %sL%s %s"/>`+"\n", num(cl.cx+rad*c1), num(cl.cy+rad*s1), num(cl.cx+rad*c2), num(cl.cy+rad*s2))
			}
		}
	}
	b.WriteString("</g>\n")
	if hh >= 4.5 {
		fmt.Fprintf(b, `<g font-size="%s" fill="%s" fill-opacity=".6" text-anchor="middle" font-family="Helvetica,Arial,sans-serif">`+"\n", num(math.Min(1.9, hh/4.2)), pal.ink)
		for c := 0; c < cols; c++ {
			for row := 0; row < rows; row++ {
				if cl := at(c, row); sh.numbered(cl) {
					fmt.Fprintf(b, `<text x="%s" y="%s">%s</text>`+"\n", num(cl.cx), num(cl.cy-hh/2+math.Min(2.3, hh/3.4)), hexNumber(c, row))
				}
			}
		}
		b.WriteString("</g>\n")
	}
	// The key: the six grounds that cover most hexes.
	kinds := make([]int, 0, len(used))
	for k := range used {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(a, c int) bool {
		if used[kinds[a]] != used[kinds[c]] {
			return used[kinds[a]] > used[kinds[c]]
		}
		return kinds[a] < kinds[c]
	})
	var legend [][2]string
	for _, k := range kinds {
		if len(legend) == 6 {
			break
		}
		name := map[int]string{kindSea: "Sea", kindLake: "Lake", kindIce: "Ice"}[k]
		if k >= 0 {
			name = biome[uint8(k)].Name
		}
		legend = append(legend, [2]string{colour(k), name})
	}
	return legend
}
