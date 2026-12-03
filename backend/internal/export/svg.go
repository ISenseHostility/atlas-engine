package export

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"

	"planet/internal/geo"
	"planet/internal/vector"
	"planet/internal/world"
)

// The SVG is an equirectangular map, unitsPerDegree units to a degree.
const (
	unitsPerDegree = 10.0
	svgWidth       = 360 * unitsPerDegree
	svgHeight      = 180 * unitsPerDegree
)

// tints are the app's country colours, by the colour index of the table.
var tints = []string{"#d98c8c", "#8fb4dc", "#e3c779", "#96c79a", "#c3a0d8", "#e8a878", "#84c9c4", "#d6d98a", "#c9a58a", "#a7a9de"}

func tint(index int) string {
	if index >= 0 && index < len(tints) {
		return tints[index]
	}
	// Past the fixed tints: evenly spread hues, as the app does.
	h := math.Mod(math.Abs(float64(index))*0.61803398875, 1)
	const s, l = 0.5, 0.66
	a := s * math.Min(l, 1-l)
	ch := func(n float64) int {
		k := math.Mod(n+h*12, 12)
		return int(math.Round(255 * (l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1)))))
	}
	return fmt.Sprintf("#%02x%02x%02x", ch(0), ch(8), ch(4))
}

type svgWriter struct {
	bytes.Buffer
	digits int // decimals written; 0 means 1
}

func (w *svgWriter) num(v float64) {
	digits := max(w.digits, 1)
	b := strconv.AppendFloat(w.AvailableBuffer(), v, 'f', digits, 64)
	// 12.0 → 12, 12.50 → 12.5
	if bytes.IndexByte(b, '.') >= 0 {
		for b[len(b)-1] == '0' {
			b = b[:len(b)-1]
		}
		if b[len(b)-1] == '.' {
			b = b[:len(b)-1]
		}
	}
	w.Write(b)
}

// xy writes a point given in degrees.
func (w *svgWriter) xy(lon, lat float64) {
	w.num((lon + 180) * unitsPerDegree)
	w.WriteByte(' ')
	w.num((90 - lat) * unitsPerDegree)
}

// line writes open path data for parts in degrees.
func (w *svgWriter) line(parts [][][2]float64) {
	for _, part := range parts {
		if len(part) < 2 {
			continue
		}
		for k, p := range part {
			if k == 0 {
				w.WriteByte('M')
			} else {
				w.WriteByte('L')
			}
			w.xy(p[0], p[1])
		}
	}
}

// fill writes path data that fills the area bounded by rings under the
// even-odd rule. southInside says whether the south pole lies in that area.
//
// A ring is unrolled so its longitudes run on without a jump. One that comes
// back to where it began is an ordinary closed curve, drawn again a full turn
// to either side if it hangs over the map's edge. One that ends a full turn
// away runs right round the planet: it is closed along the bottom edge of the
// map. Even-odd then paints the right side of every ring as long as the south
// pole comes out right, and if it does not, one rectangle over the whole map
// flips everything.
func (w *svgWriter) fill(rings [][]geo.Vec3, southInside bool) {
	around := 0
	for _, ring := range rings {
		ll := vector.LonLat(ring)
		if len(ll) < 4 {
			continue
		}
		lo, hi := ll[0][0], ll[0][0]
		for k := 1; k < len(ll); k++ {
			d := ll[k][0] - ll[k-1][0]
			d -= 360 * math.Round(d/360)
			ll[k][0] = ll[k-1][0] + d
			lo, hi = math.Min(lo, ll[k][0]), math.Max(hi, ll[k][0])
		}
		turn := math.Round((ll[len(ll)-1][0] - ll[0][0]) / 360)
		if turn != 0 {
			around++
			first, last := ll[0], ll[len(ll)-1]
			ll = append(ll, [2]float64{last[0], -90}, [2]float64{first[0], -90})
		}
		for shift := -360.0; shift <= 360; shift += 360 {
			if hi+shift < -180 || lo+shift > 180 {
				continue
			}
			for k, p := range ll {
				if k == 0 {
					w.WriteByte('M')
				} else {
					w.WriteByte('L')
				}
				w.xy(p[0]+shift, p[1])
			}
			w.WriteByte('Z')
		}
	}
	if (around%2 == 1) != southInside {
		fmt.Fprintf(w, "M0 0H%gV%gH0Z", svgWidth, svgHeight)
	}
}

// townAt is where the town at a site stands, in degrees.
func townAt(co *world.Countries, site int) (lon, lat float64) {
	n := len(co.Table)
	switch {
	case site >= 0 && site < n:
		return co.Table[site].CapitalLon, co.Table[site].CapitalLat
	case site >= n && site < n+len(co.Cities):
		return co.Cities[site-n].Lon, co.Cities[site-n].Lat
	}
	return 0, 0
}

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// text writes one label centred on (or, with anchor "start", beginning at) a point.
func (w *svgWriter) text(lon, lat, dx, dy float64, s string) {
	w.WriteString(`<text x="`)
	w.num((lon+180)*unitsPerDegree + dx)
	w.WriteString(`" y="`)
	w.num((90-lat)*unitsPerDegree + dy)
	w.WriteString(`">`)
	w.WriteString(esc(s))
	w.WriteString("</text>\n")
}

// textOnPath writes one label along the path defined under id, centred on it.
func (w *svgWriter) textOnPath(id, s string) {
	fmt.Fprintf(w, `<text><textPath xlink:href="#%s" startOffset="50%%" text-anchor="middle">%s</textPath></text>`+"\n", id, esc(s))
}

// depositMark is the glyph that stands for a kind of deposit.
func depositMark(kind string) string {
	switch kind {
	case "ore":
		return "⚒"
	case "coal":
		return "■"
	}
	return "◇"
}

// namePath is the line a river's or a range's name runs along, in degrees,
// turned to run left to right so the name stands upright; false when there
// is none, or when it crosses the antimeridian.
func namePath(f world.Feature) ([][2]float64, bool) {
	if len(f.Path) < 2 || (f.Kind != world.PlaceRiver && f.Kind != world.PlaceRange) {
		return nil, false
	}
	parts := vector.SplitAntimeridian(f.Path)
	if len(parts) != 1 || len(parts[0]) < 2 {
		return nil, false
	}
	line := append([][2]float64(nil), parts[0]...)
	if line[0][0] > line[len(line)-1][0] {
		for i, j := 0, len(line)-1; i < j; i, j = i+1, j-1 {
			line[i], line[j] = line[j], line[i]
		}
	}
	return line, true
}

// sightMark is the glyph that stands for a kind of sight.
func sightMark(kind string) string {
	switch kind {
	case world.SightPeak, world.SightVolcano:
		return "▲"
	case world.SightTrench:
		return "▼"
	case world.SightPass:
		return "◆"
	}
	return "●"
}

// How each kind of place name is lettered: size, colour, and whether spaced out.
var lettering = map[string]struct {
	size   float64
	fill   string
	spaced bool
}{
	world.PlaceContinent: {30, "#6b5f4c", true},
	world.PlaceOcean:     {20, "#3c6ea3", true},
	world.PlaceSea:       {11, "#3c6ea3", false},
	world.PlaceLake:      {7, "#3c6ea3", false},
	world.PlaceRiver:     {6.5, "#3c6ea3", false},
	world.PlaceRange:     {9, "#6e5a43", false},
	world.PlaceDesert:    {9, "#8a6a2f", false},
	world.PlaceIsland:    {6.5, "#4d4538", false},
}

// SVG writes the map as an equirectangular drawing, 3600 by 1800 units, with
// one group per kind of thing so a drawing program can restyle or hide each:
// sea, land, countries, lakes, rivers, lakeshores, coast, sea-routes, roads,
// borders, towns, ports, sights, deposits, names. River and range names run
// along their line, on a path kept under defs; one whose line crosses the
// antimeridian stands at a point instead.
func SVG(m *Map) []byte {
	s := outline(m)
	co := m.Countries
	w := &svgWriter{}
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %g %g" width="%g" height="%g">
<title>%s</title>
<rect id="sea" width="%g" height="%g" fill="#cfe2f1"/>
`, svgWidth, svgHeight, svgWidth, svgHeight, esc(m.Seed), svgWidth, svgHeight)

	w.WriteString(`<path id="land" fill="#f2eee1" fill-rule="evenodd" d="`)
	w.fill(s.land, s.southLand)
	w.WriteString("\"/>\n")

	w.WriteString(`<g id="countries" fill-rule="evenodd" fill-opacity="0.6">` + "\n")
	for _, c := range co.Table {
		fmt.Fprintf(w, `<path id="country-%d" fill="%s" d="`, c.ID, tint(c.Color))
		w.fill(s.country[int32(c.ID)], s.southCountry == int32(c.ID))
		fmt.Fprintf(w, "\"><title>%s</title></path>\n", esc(c.Name))
	}
	w.WriteString("</g>\n")

	w.WriteString(`<path id="lakes" fill="#cfe2f1" fill-rule="evenodd" d="`)
	if len(s.lakes) > 0 {
		w.fill(s.lakes, s.southLake)
	}
	w.WriteString("\"/>\n")

	// Rivers thicken with their Strahler order, as in the app.
	w.WriteString(`<g id="rivers" fill="none" stroke="#4d86c4" stroke-linecap="round" stroke-linejoin="round">` + "\n")
	byOrder := map[int][]world.River{}
	top := 0
	for _, r := range m.Rivers {
		byOrder[r.Order] = append(byOrder[r.Order], r)
		top = max(top, r.Order)
	}
	for order := 1; order <= top; order++ {
		if len(byOrder[order]) == 0 {
			continue
		}
		fmt.Fprintf(w, `<path stroke-width="%.2f" d="`, 0.25+0.3*float64(order))
		for _, r := range byOrder[order] {
			w.line(riverLine(r))
		}
		w.WriteString("\"/>\n")
	}
	w.WriteString("</g>\n")

	group := func(id, style string, lines [][][][2]float64) {
		fmt.Fprintf(w, `<path id="%s" fill="none" %s d="`, id, style)
		for _, l := range lines {
			w.line(l)
		}
		w.WriteString("\"/>\n")
	}
	var coast, shores, borders, roads, lanes [][][][2]float64
	for _, l := range s.land {
		coast = append(coast, degrees(l))
	}
	for _, l := range s.lakes {
		shores = append(shores, degrees(l))
	}
	for _, l := range s.borders {
		borders = append(borders, degrees(l))
	}
	for _, r := range co.Roads {
		roads = append(roads, roadLine(r))
	}
	for _, r := range co.Lanes {
		lanes = append(lanes, roadLine(r))
	}
	group("lakeshores", `stroke="#4d7fae" stroke-width="0.5" stroke-linejoin="round"`, shores)
	group("coast", `stroke="#3d5f80" stroke-width="0.8" stroke-linejoin="round"`, coast)
	group("sea-routes", `stroke="#8fbde3" stroke-width="0.7" stroke-linejoin="round" stroke-dasharray="3 2"`, lanes)
	group("roads", `stroke="#8c5a2e" stroke-width="0.6" stroke-linejoin="round" stroke-dasharray="2.4 1.2"`, roads)
	group("borders", `stroke="#4a3f36" stroke-width="1" stroke-linejoin="round"`, borders)

	w.WriteString(`<g id="towns" stroke="#2a2420" stroke-width="0.6">` + "\n")
	for _, c := range co.Table {
		w.WriteString(`<rect fill="#fff6dd" width="5" height="5" x="`)
		w.num((c.CapitalLon+180)*unitsPerDegree - 2.5)
		w.WriteString(`" y="`)
		w.num((90-c.CapitalLat)*unitsPerDegree - 2.5)
		w.WriteString("\"/>\n")
	}
	for _, c := range co.Cities {
		w.WriteString(`<circle fill="#fff6dd" r="1.6" cx="`)
		w.num((c.Lon + 180) * unitsPerDegree)
		w.WriteString(`" cy="`)
		w.num((90 - c.Lat) * unitsPerDegree)
		w.WriteString("\"/>\n")
	}
	w.WriteString("</g>\n")

	// Ports: an anchor just left of the town.
	w.WriteString(`<g id="ports" font-size="5" text-anchor="end" fill="#2f5f8c">` + "\n")
	for _, p := range co.Ports {
		lon, lat := townAt(co, p.Site)
		w.text(lon, lat, -2.8, 1.7, "⚓")
	}
	w.WriteString("</g>\n")

	// Sights: a small mark by kind, with the name beside it.
	w.WriteString(`<g id="sights" font-family="Georgia, 'Times New Roman', serif" font-size="5.5" font-style="italic" fill="#5b3a1e">` + "\n")
	for _, v := range co.Sights {
		w.text(v.Lon, v.Lat, -2.2, 1.9, sightMark(v.Kind)+" "+v.Name)
	}
	w.WriteString("</g>\n")

	// Deposits: the same, a mark by kind and the name.
	w.WriteString(`<g id="deposits" font-family="Georgia, 'Times New Roman', serif" font-size="5" fill="#4a3b30">` + "\n")
	for _, d := range co.Deposits {
		w.text(d.Lon, d.Lat, -2.2, 1.9, depositMark(d.Kind)+" "+d.Name)
	}
	w.WriteString("</g>\n")

	// The lines river and range names run along.
	paths := map[int]string{}
	w.WriteString(`<defs id="name-paths">` + "\n")
	for k, f := range co.Features {
		line, ok := namePath(f)
		if !ok {
			continue
		}
		paths[k] = fmt.Sprintf("name-path-%d", len(paths)+1)
		fmt.Fprintf(w, `<path id="%s" d="`, paths[k])
		w.line([][][2]float64{line})
		w.WriteString("\"/>\n")
	}
	w.WriteString("</defs>\n")

	w.WriteString(`<g id="names" font-family="Georgia, 'Times New Roman', serif">` + "\n")
	w.WriteString(`<g id="place-names" font-style="italic" text-anchor="middle">` + "\n")
	for _, kind := range []string{world.PlaceContinent, world.PlaceOcean, world.PlaceSea, world.PlaceRange, world.PlaceDesert,
		world.PlaceLake, world.PlaceIsland, world.PlaceRiver} {
		style := lettering[kind]
		spacing, opacity := "", ""
		if style.spaced {
			spacing = ` letter-spacing="0.3em"`
		}
		if kind == world.PlaceContinent {
			opacity = ` fill-opacity="0.45" font-style="normal"`
		}
		fmt.Fprintf(w, `<g id="%s-names" font-size="%g" fill="%s"%s%s>`+"\n", kind, style.size, style.fill, spacing, opacity)
		for k, f := range co.Features {
			if f.Kind != kind {
				continue
			}
			name := f.Name
			if style.spaced {
				name = strings.ToUpper(name)
			}
			if id, ok := paths[k]; ok {
				w.textOnPath(id, name)
			} else {
				w.text(f.Lon, f.Lat, 0, style.size/3, name)
			}
		}
		w.WriteString("</g>\n")
	}
	w.WriteString("</g>\n")
	w.WriteString(`<g id="city-names" font-size="6" fill="#2a2420">` + "\n")
	for _, c := range co.Cities {
		w.text(c.Lon, c.Lat, 3.2, 2, c.Name)
	}
	w.WriteString("</g>\n" + `<g id="capital-names" font-size="8" font-weight="bold" fill="#2a2420">` + "\n")
	for _, c := range co.Table {
		w.text(c.CapitalLon, c.CapitalLat, 4.5, 2.8, c.CapitalName)
	}
	w.WriteString("</g>\n" + `<g id="country-names" font-size="13" font-weight="bold" letter-spacing="0.18em" text-anchor="middle" fill="#3a2f27">` + "\n")
	for _, c := range co.Table {
		w.text(c.LabelLon, c.LabelLat, 0, 4.5, strings.ToUpper(c.Name))
	}
	w.WriteString("</g>\n</g>\n</svg>\n")
	return w.Bytes()
}
