package export

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"planet/internal/world"
)

// The hex map's colours, flat and light enough to write on.
var hexColours = [terrainCount]string{
	terWater: "#8fbcd6", terShelf: "#b4d4e4", terLake: "#a3cde0", terIce: "#f1f4f6", terMountain: "#ab9a86",
	terHills: "#d2c08e", terForest: "#97c082", terConifer: "#7aa47d", terJungle: "#63a466", terSwamp: "#9db392",
	terDesert: "#f0dda4", terGrass: "#d3e29b", terTundra: "#ced4c1",
}

var hexStyle = palette{
	paper: "#fbf8ef", sea: "#8fbcd6", land: "#fbf8ef", ink: "#3b3029", water: "#2d5f82", border: "#a3392b", road: "#6f4a2c",
	shade: "#6d5a46", shadeOpacity: 0.35, tree: "#86b672", pine: "#5f8d64", jungle: "#4b8c50",
}

// hexCell is one hex of the grid.
type hexCell struct {
	cx, cy  float64
	t       terrain
	country int // 0 for water, world.CountryUnclaimed for no one's land
}

// hexGrid is a grid of flat-topped hexes over the map frame, in columns from
// the left, the odd columns half a hex lower, as hex wargames number them.
type hexGrid struct {
	r, hh      float64 // corner radius and height (side to side), mm
	cols, rows int
	cells      []hexCell // column by column
}

func (h *hexGrid) at(c, row int) *hexCell {
	if c < 0 || c >= h.cols || row < 0 || row >= h.rows {
		return nil
	}
	return &h.cells[c*h.rows+row]
}

// corner is the k-th corner of a hex, clockwise from the right one.
func (h *hexGrid) corner(c *hexCell, k int) (float64, float64) {
	s, co := math.Sincos(float64(k) * math.Pi / 3)
	return c.cx + h.r*co, c.cy + h.r*s
}

// locate is the hex a point of the page falls in.
func (h *hexGrid) locate(pg *atlasPage, x, y float64) *hexCell {
	c0 := int(math.Round((x - pg.fx - h.r) / (1.5 * h.r)))
	var best *hexCell
	bd := math.Inf(1)
	for c := c0 - 1; c <= c0+1; c++ {
		if c < 0 || c >= h.cols {
			continue
		}
		top := pg.fy + h.hh/2 + float64(c%2)*h.hh/2
		row := int(math.Round((y - top) / h.hh))
		if cell := h.at(c, row); cell != nil {
			if dd := math.Hypot(x-cell.cx, y-cell.cy); dd < bd {
				best, bd = cell, dd
			}
		}
	}
	return best
}

// newHexGrid lays out the hexes and reads each one's terrain and country
// from seven points: its middle and six around it. Water wins on four of
// them, as does a lake; mountains on two, hills on three; otherwise the
// commonest land.
func (d *atlasDraw) newHexGrid(smp *sampler) *hexGrid {
	pg := d.pg
	n := d.o.Hexes
	h := &hexGrid{cols: n}
	h.r = pg.fw / (1.5*float64(n) + 0.5)
	h.hh = math.Sqrt(3) * h.r
	h.rows = int(math.Ceil(pg.fh/h.hh)) + 1
	h.cells = make([]hexCell, h.cols*h.rows)
	ids := d.aw.Countries.Country
	for c := 0; c < h.cols; c++ {
		for row := 0; row < h.rows; row++ {
			cell := h.at(c, row)
			cell.cx = pg.fx + h.r + float64(c)*1.5*h.r
			cell.cy = pg.fy + h.hh/2 + float64(row)*h.hh + float64(c%2)*h.hh/2
			var count, base [terrainCount]int
			owners := map[int]int{}
			for k := -1; k < 6; k++ {
				x, y := cell.cx, cell.cy
				if k >= 0 {
					s, co := math.Sincos(float64(k)*math.Pi/3 + math.Pi/6)
					x, y = x+0.62*h.r*co, y+0.62*h.r*s
				}
				i := smp.cell(x, y)
				if i < 0 {
					count[terWater]++
					continue
				}
				t := d.cls[i]
				count[t]++
				if t.isLand() {
					b := d.base[i]
					if !b.isLand() {
						b = terGrass
					}
					base[b]++
					if ids != nil {
						owners[int(ids[i])]++
					}
				}
			}
			switch {
			case count[terWater]+count[terShelf] >= 4:
				cell.t = terWater
				if count[terShelf] > count[terWater] {
					cell.t = terShelf
				}
			case count[terLake] >= 4:
				cell.t = terLake
			case count[terMountain] >= 2:
				cell.t = terMountain
			case count[terHills]+count[terMountain] >= 3:
				cell.t = terHills
			default:
				cell.t = terGrass
				best := 0
				for t := terIce; t < terrainCount; t++ {
					if base[t] > best {
						cell.t, best = t, base[t]
					}
				}
			}
			if cell.t.isLand() {
				owner, most := int(world.CountryUnclaimed), 0
				for id, k := range owners {
					if k > most || (k == most && id < owner) {
						owner, most = id, k
					}
				}
				cell.country = owner
			}
		}
	}
	return h
}

// hexIcon draws a terrain's mark in a hex.
func hexIcon(b *strings.Builder, t terrain, x, y, r float64) {
	y += 0.12 * r
	switch t {
	case terMountain:
		mountain(b, x-0.22*r, y+0.18*r, 0.7*r, 0.55*r, 0.03)
		mountain(b, x+0.18*r, y+0.32*r, 0.8*r, 0.66*r, -0.04)
	case terHills:
		hill(b, x-0.24*r, y+0.15*r, 0.62*r)
		hill(b, x+0.22*r, y+0.3*r, 0.66*r)
	case terForest, terJungle:
		class := "gt"
		if t == terJungle {
			class = "gj"
		}
		broadleaf(b, class, x-0.3*r, y+0.12*r, 0.55*r)
		broadleaf(b, class, x+0.3*r, y+0.12*r, 0.55*r)
		broadleaf(b, class, x, y+0.36*r, 0.6*r)
	case terConifer:
		pine(b, x-0.3*r, y+0.12*r, 0.62*r)
		pine(b, x+0.3*r, y+0.12*r, 0.62*r)
		pine(b, x, y+0.38*r, 0.68*r)
	case terSwamp:
		marsh(b, x, y+0.2*r, 0.8*r)
	case terDesert:
		dune(b, x-0.1*r, y+0.05*r, 0.7*r)
		dune(b, x+0.2*r, y+0.35*r, 0.55*r)
	case terGrass:
		grass(b, x-0.25*r, y+0.2*r, 0.5*r)
		grass(b, x+0.22*r, y+0.32*r, 0.5*r)
	case terTundra:
		tundraMark(b, x-0.15*r, y+0.15*r, 0.6*r)
		tundraMark(b, x+0.2*r, y+0.35*r, 0.6*r)
	}
}

// star is a five-pointed star of outer radius r.
func star(x, y, r float64) string {
	var b strings.Builder
	for k := 0; k < 10; k++ {
		rr := r
		if k%2 == 1 {
			rr = 0.42 * r
		}
		s, c := math.Sincos(float64(k) * math.Pi / 5)
		if k == 0 {
			b.WriteByte('M')
		} else {
			b.WriteByte('L')
		}
		b.WriteString(pt(x+rr*s, y-rr*c))
	}
	b.WriteByte('Z')
	return b.String()
}

// hexKm is how far it is across a hex from side to side, north to south:
// the same everywhere on this map.
func (d *atlasDraw) hexKm(h *hexGrid) float64 { return h.hh / d.pg.k * kmPerDeg(d.aw.RadiusKm) }

func kmText(v float64) string {
	if v >= 100 {
		return thousands(int64(math.Round(v)))
	}
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

// hexPage writes the hex map.
func (d *atlasDraw) hexPage() {
	d.pal = hexStyle
	w, pg, u, p := d.w, d.pg, d.pg.u, d.pal
	smp := &sampler{pg: pg, g: d.g, cls: d.cls, aw: d.aw}
	h := d.newHexGrid(smp)
	sub := fmt.Sprintf("A hex map, %d hexes across · one hex is %s km from side to side, north to south", h.cols, kmText(d.hexKm(h)))
	if d.aw.When != "" {
		sub += " · the world " + d.aw.When
	}
	d.header(sub)
	w.WriteString(d.css())
	w.WriteString("<defs>\n")
	fmt.Fprintf(w, `<clipPath id="frame-clip"><rect x="%s" y="%s" width="%s" height="%s"/></clipPath>`+"\n", mm(pg.fx), mm(pg.fy), mm(pg.fw), mm(pg.fh))
	w.WriteString("</defs>\n")
	fmt.Fprintf(w, `<rect id="paper" width="%s" height="%s" fill="%s"/>`+"\n", mm(pg.W), mm(pg.H), p.paper)
	w.WriteString(`<g id="map" clip-path="url(#frame-clip)">` + "\n")

	// The hexes, one path per terrain, then the grid over them.
	var fills [terrainCount]strings.Builder
	var outline strings.Builder
	for i := range h.cells {
		c := &h.cells[i]
		var hx strings.Builder
		for k := 0; k < 6; k++ {
			x, y := h.corner(c, k)
			if k == 0 {
				hx.WriteByte('M')
			} else {
				hx.WriteByte('L')
			}
			hx.WriteString(pt(x, y))
		}
		hx.WriteByte('Z')
		fills[c.t].WriteString(hx.String())
		outline.WriteString(hx.String())
	}
	w.WriteString(`<g id="hexes">` + "\n")
	for t := terrain(0); t < terrainCount; t++ {
		if fills[t].Len() > 0 {
			fmt.Fprintf(w, `<path class="hex-%s" fill="%s" d="%s"/>`+"\n", strings.ReplaceAll(strings.ToLower(terrainNames[t]), " ", "-"), hexColours[t], fills[t].String())
		}
	}
	w.WriteString("</g>\n")
	fmt.Fprintf(w, `<path id="grid" fill="none" stroke="%s" stroke-opacity=".45" stroke-width="%s" stroke-linejoin="round" d="%s"/>`+"\n",
		p.ink, mm(math.Min(0.14*u, 0.05*h.r)), outline.String())

	// Towns stand in the middle of their hex; the largest one claims it.
	type hexTown struct {
		town
		cell *hexCell
	}
	claimed := map[*hexCell]bool{}
	var towns []hexTown
	for _, t := range d.towns() {
		cell := h.locate(pg, t.x, t.y)
		if cell == nil || claimed[cell] {
			continue
		}
		claimed[cell] = true
		t.x, t.y = cell.cx, cell.cy
		towns = append(towns, hexTown{t, cell})
	}

	// Icons and numbers, where the hexes are large enough to hold them.
	if h.r >= 2.2 {
		w.WriteString(`<g id="icons">` + "\n")
		var b strings.Builder
		for i := range h.cells {
			c := &h.cells[i]
			if !claimed[c] {
				hexIcon(&b, c.t, c.cx, c.cy, h.r)
			}
		}
		w.WriteString(b.String() + "</g>\n")
		digits := 2
		if h.cols > 99 || h.rows > 99 {
			digits = 3
		}
		size := 0.25 * h.r
		fmt.Fprintf(w, `<g id="numbers" font-family="%s" font-size="%s" fill="%s" fill-opacity=".75" text-anchor="middle">`+"\n", atlasSerif, mm(size), p.ink)
		var nb strings.Builder
		for col := 0; col < h.cols; col++ {
			for row := 0; row < h.rows; row++ {
				c := h.at(col, row)
				if c.cy-0.55*h.r > pg.fy+pg.fh {
					continue
				}
				fmt.Fprintf(&nb, `<text x="%s" y="%s">%0*d%0*d</text>`+"\n", mm(c.cx), mm(c.cy-0.58*h.r+size), digits, col+1, digits, row+1)
			}
		}
		w.WriteString(nb.String() + "</g>\n")
	}

	// Rivers and roads as they run.
	d.worldGroup("lines", func() {
		top := 0
		for _, r := range d.aw.Rivers {
			top = max(top, r.Order)
		}
		// Only the great rivers on large hexes: a stream that fits inside one
		// hex says nothing at that scale.
		minOrder := d.minRiverOrder()
		switch km := d.hexKm(h); {
		case km > 400:
			minOrder = max(minOrder, top-1)
		case km > 120:
			minOrder = max(minOrder, top-2)
		}
		fmt.Fprintf(w, `<g id="rivers" fill="none" stroke="%s" stroke-linecap="round" stroke-linejoin="round">`+"\n", p.water)
		for order := minOrder; order <= top; order++ {
			var rb []world.River
			for _, r := range d.aw.Rivers {
				if r.Order == order {
					rb = append(rb, r)
				}
			}
			if len(rb) == 0 {
				continue
			}
			fmt.Fprintf(w, `<path stroke-width="%s" d="`, d.wu((0.12+0.1*float64(order-minOrder+1))*u))
			for _, r := range rb {
				w.line(d.riverParts(r))
			}
			w.WriteString("\"/>\n")
		}
		w.WriteString("</g>\n")
		if roads := d.aw.Countries.Roads; len(roads) > 0 {
			fmt.Fprintf(w, `<path id="roads" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round" stroke-dasharray="%s %s" d="`, p.road, d.wu(0.22*u), d.wu(0.7*u), d.wu(0.45*u))
			for _, r := range roads {
				w.line(d.roadParts(r))
			}
			w.WriteString("\"/>\n")
		}
	})

	// Borders along the sides of the hexes.
	var bd strings.Builder
	for col := 0; col < h.cols; col++ {
		odd := col % 2
		for row := 0; row < h.rows; row++ {
			c := h.at(col, row)
			if c.country == 0 {
				continue
			}
			// Lower right, below, lower left: each side once.
			for k, nb := range []*hexCell{h.at(col+1, row+odd), h.at(col, row+1), h.at(col-1, row+odd)} {
				if nb == nil || nb.country == 0 || nb.country == c.country {
					continue
				}
				x0, y0 := h.corner(c, k)
				x1, y1 := h.corner(c, k+1)
				bd.WriteString("M" + pt(x0, y0) + "L" + pt(x1, y1))
			}
		}
	}
	if bd.Len() > 0 {
		fmt.Fprintf(w, `<path id="borders" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round" d="%s"/>`+"\n", p.border, mm(math.Max(0.3*u, 0.08*h.r)), bd.String())
	}

	// Towns: a star for a capital, a ring for a city.
	tr := math.Max(0.6*u, 0.36*h.r)
	fmt.Fprintf(w, `<g id="towns" stroke="%s" stroke-width="%s" stroke-linejoin="round">`+"\n", p.ink, mm(math.Max(0.12*u, 0.04*h.r)))
	for _, t := range towns {
		if t.capital {
			fmt.Fprintf(w, `<path fill="%s" d="%s"/>`+"\n", p.border, star(t.x, t.y, tr))
		} else {
			fmt.Fprintf(w, `<circle cx="%s" cy="%s" r="%s" fill="%s"/><circle cx="%s" cy="%s" r="%s" fill="%s" stroke="none"/>`+"\n",
				mm(t.x), mm(t.y), mm(0.6*tr), p.land, mm(t.x), mm(t.y), mm(0.25*tr), p.ink)
		}
		d.place.take(box{t.x - tr, t.y - tr, t.x + tr, t.y + tr})
	}
	w.WriteString("</g>\n")
	var nb strings.Builder
	d.areaLabels(&nb, world.PlaceOcean, styleOcean, 0.9)
	d.countryLabels(&nb)
	for _, t := range towns {
		if t.capital {
			d.townLabel(&nb, t.town, tr)
		}
	}
	d.areaLabels(&nb, world.PlaceSea, styleSea, 1.3)
	for _, t := range towns {
		if !t.capital {
			d.townLabel(&nb, t.town, tr)
		}
	}
	w.WriteString(`<g id="names">` + "\n" + nb.String() + "</g>\n")
	w.WriteString("</g>\n")
	fmt.Fprintf(w, `<rect id="neat-line" x="%s" y="%s" width="%s" height="%s" fill="none" stroke="%s" stroke-width="%s"/>`+"\n", mm(pg.fx), mm(pg.fy), mm(pg.fw), mm(pg.fh), p.ink, mm(0.3*u))

	d.titleBlock(sub)
	footY := pg.footTop + 2.5*u
	barW := d.scaleBar(pg.fx, footY)
	creditW := d.credit(pg.fx+pg.fw, footY)
	// The key: the terrains on this map, then the marks.
	var used [terrainCount]bool
	for i := range h.cells {
		used[h.cells[i].t] = true
	}
	var items []keyItem
	for t := terrain(0); t < terrainCount; t++ {
		if !used[t] {
			continue
		}
		t := t
		items = append(items, keyItem{terrainNames[t], func(b *strings.Builder, x, y, s float64) {
			kr := 0.5 * s
			c := &hexCell{cx: x, cy: y}
			kh := &hexGrid{r: kr}
			b.WriteString(`<path fill="` + hexColours[t] + `" stroke="` + p.ink + `" stroke-opacity=".5" stroke-width="` + mm(0.1*u) + `" d="`)
			for k := 0; k < 6; k++ {
				px, py := kh.corner(c, k)
				if k == 0 {
					b.WriteByte('M')
				} else {
					b.WriteByte('L')
				}
				b.WriteString(pt(px, py))
			}
			b.WriteString(`Z"/>`)
		}})
	}
	items = append(items,
		keyItem{"Capital", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path fill="%s" stroke="%s" stroke-width="%s" d="%s"/>`, p.border, p.ink, mm(0.12*u), star(x, y, 0.36*s))
		}},
		keyItem{"Town", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s" stroke="%s" stroke-width="%s"/><circle cx="%s" cy="%s" r="%s" fill="%s"/>`,
				mm(x), mm(y), mm(0.22*s), p.land, p.ink, mm(0.12*u), mm(x), mm(y), mm(0.09*s), p.ink)
		}},
		keyItem{"Border", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path d="M%sh%s" stroke="%s" stroke-width="%s"/>`, pt(x-s/2, y), mm(s), p.border, mm(0.35*u))
		}},
		keyItem{"River", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path d="M%sq%s %s" fill="none" stroke="%s" stroke-width="%s"/>`, pt(x-s/2, y+0.3*u), pt(s/2, -1.2*u), pt(s, 0), p.water, mm(0.3*u))
		}},
		keyItem{"Road", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path d="M%sh%s" stroke="%s" stroke-width="%s" stroke-dasharray="%s %s"/>`, pt(x-s/2, y), mm(s), p.road, mm(0.22*u), mm(0.7*u), mm(0.45*u))
		}},
	)
	// A page of the past has no roads to explain.
	if len(d.aw.Countries.Roads) == 0 {
		items = slices.DeleteFunc(items, func(k keyItem) bool { return k.name == "Road" })
	}
	d.key(items, pg.fx+barW+3*u, pg.fx+pg.fw-creditW-3*u, footY+0.5*u)
	w.WriteString("</svg>\n")
}
