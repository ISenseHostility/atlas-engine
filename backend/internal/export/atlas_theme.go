package export

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/vector"
	"planet/internal/world"
)

// Thematic pages: the map's coast, rivers, borders, towns and names as on
// the other pages, with the land coloured by something the world knows of
// it rather than drawn in mountains and trees.
const (
	StyleDiplomacy = "diplomacy" // the blocs of allies and the land they quarrel over
	StyleLanguages = "languages" // who speaks what, the dialects as shades
	StyleSwing     = "swing"     // how far a day's temperature runs
)

// ErrNoTheme is what Atlas answers for a thematic style asked of a world
// that does not come with the theme.
var ErrNoTheme = errors.New("this world does not have what that style draws")

// thematic says whether a style colours the land by a theme.
func thematic(style string) bool {
	return style == StyleDiplomacy || style == StyleLanguages || style == StyleSwing
}

// ThemeClass is one colour of a thematic page.
type ThemeClass struct {
	ID    int32
	Color string
	// Label is its line in the key; "" for a class the key leaves out, as a
	// dialect is left out beside its language.
	Label string
}

// AtlasTheme is what a thematic page colours the land by.
type AtlasTheme struct {
	// Title leads the page's subtitle: "Diplomacy: the blocs of allies".
	Title string
	// Class is each cell's class, 0 for land left plain. The sea is never
	// coloured, whatever it holds.
	Class []int32
	// Classes are the colours, in the order of the key.
	Classes []ThemeClass
}

// plainStyle is the paper of a thematic page: quiet, so the colours carry it.
var plainStyle = palette{
	paper: "#fbfaf6", sea: "#dde7ec", land: "#efece3", ink: "#2b2b2b", water: "#4a7896", border: "#2b2b2b", road: "#6b5a48",
	shade: "#999999", shadeOpacity: 0.3, tree: "#efece3", pine: "#efece3", jungle: "#efece3",
}

// hslHex is a colour from its hue, saturation and lightness, each 0…1.
func hslHex(h, s, l float64) string {
	a := s * math.Min(l, 1-l)
	ch := func(n float64) int {
		k := math.Mod(n+h*12, 12)
		return int(math.Round(255 * (l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1)))))
	}
	return fmt.Sprintf("#%02x%02x%02x", ch(0), ch(8), ch(4))
}

// The colours of the peoples, as the app draws them.
var cultureTints = [][3]float64{
	{78, 121, 167}, {242, 142, 43}, {225, 87, 89}, {118, 183, 178}, {89, 161, 79}, {237, 201, 72},
	{176, 122, 161}, {255, 157, 167}, {156, 117, 95}, {31, 158, 137}, {140, 86, 200}, {200, 82, 150},
}

// cultureRGB is the colour of a people, by its id.
func cultureRGB(id int) [3]float64 {
	k := id - 1
	if k >= 0 && k < len(cultureTints) {
		return cultureTints[k]
	}
	l := 0.66
	if k%2 != 0 {
		l = 0.42
	}
	var r, g, b int
	fmt.Sscanf(hslHex(math.Mod(float64(k)*0.61803398875+0.03, 1), 0.6, l), "#%02x%02x%02x", &r, &g, &b)
	return [3]float64{float64(r), float64(g), float64(b)}
}

func rgbHex(c [3]float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(c[0])), int(math.Round(c[1])), int(math.Round(c[2])))
}

// DiplomacyTheme colours each country by the bloc of allies it stands in,
// the countries of no bloc grey, and the land two countries quarrel over
// yellow, as the Diplomacy layer does with no country picked.
func DiplomacyTheme(co *world.Countries, ch *world.Chronicle) *AtlasTheme {
	if co == nil || ch == nil || len(ch.Country) == 0 || len(ch.Diplomacy.Countries) == 0 {
		return nil
	}
	const none, disputed = 1, 2 // a bloc's class is its id + 2
	name := func(id int) string {
		if id >= 1 && id <= len(co.Table) {
			return co.Table[id-1].Name
		}
		return ""
	}
	th := &AtlasTheme{Title: "Diplomacy: the blocs of allies and the land they quarrel over"}
	ids := ch.DiplomacyIDs()
	th.Class = make([]int32, len(ids))
	quarrels := 0
	for i, id := range ids {
		switch {
		case id == world.CountryWater || id == world.CountryUnclaimed:
		case int(id) <= len(ch.Diplomacy.Countries):
			th.Class[i] = int32(ch.Diplomacy.Countries[id-1].Bloc) + 2
			if ch.Diplomacy.Countries[id-1].Bloc == 0 {
				th.Class[i] = none
			}
		default:
			th.Class[i] = disputed
			quarrels++
		}
	}
	for _, b := range ch.Diplomacy.Blocs {
		var members []string
		for _, m := range b.Members[:min(len(b.Members), 3)] {
			members = append(members, name(m))
		}
		label := "The " + b.Name + ": " + strings.Join(members, ", ")
		if more := len(b.Members) - len(members); more > 0 {
			label += fmt.Sprintf(" and %d more", more)
		}
		th.Classes = append(th.Classes, ThemeClass{ID: int32(b.ID) + 2, Color: hslHex(math.Mod(float64(b.ID)*0.61803398875+0.33, 1), 0.55, 0.5), Label: label})
	}
	th.Classes = append(th.Classes, ThemeClass{ID: none, Color: "#b0aca0", Label: "In no bloc"})
	if quarrels > 0 {
		th.Classes = append(th.Classes, ThemeClass{ID: disputed, Color: "#f0d63c", Label: "Disputed land"})
	}
	return th
}

// LanguagesTheme colours the land by the language spoken on it, each
// dialect a shade of its language's colour, as the Languages layer does.
// The key names the languages, the most spoken first.
func LanguagesTheme(co *world.Countries, ch *world.Chronicle) *AtlasTheme {
	if co == nil || ch == nil || len(ch.Dialect) == 0 || len(ch.Tongues.Dialects) == 0 {
		return nil
	}
	th := &AtlasTheme{Title: "Languages: who speaks what, the dialects as shades"}
	th.Class = make([]int32, len(ch.Dialect))
	for i, id := range ch.Dialect {
		if id != 0 && id != 255 && int(id) <= len(ch.Tongues.Dialects) {
			th.Class[i] = int32(id)
		}
	}
	all := ch.Tongues.Dialects
	speakers := map[int]float64{}
	dialects := map[int]int{}
	for _, d := range all {
		speakers[d.Culture] += d.Speakers
		dialects[d.Culture]++
	}
	// A dialect's shade: lighter, darker, lighter still… by its place among its language's.
	shade := func(d world.Dialect) string {
		base := cultureRGB(d.Culture)
		if d.Standard {
			return rgbHex(base)
		}
		k := 0
		for _, x := range all {
			if x.Culture == d.Culture && !x.Standard && x.ID < d.ID {
				k++
			}
		}
		step := float64(k/2+1) * 0.16
		if k%2 != 0 {
			step = -step
		}
		for c := range base {
			if step > 0 {
				base[c] += (255 - base[c]) * math.Min(step, 0.6)
			} else {
				base[c] *= 1 + math.Max(step, -0.5)
			}
		}
		return rgbHex(base)
	}
	order := make([]int, len(all))
	for k := range order {
		order[k] = k
	}
	// The languages by their speakers; within one, its standard speech first: that one carries the key's line.
	sort.SliceStable(order, func(a, b int) bool {
		da, db := all[order[a]], all[order[b]]
		if da.Culture != db.Culture {
			if speakers[da.Culture] != speakers[db.Culture] {
				return speakers[da.Culture] > speakers[db.Culture]
			}
			return da.Culture < db.Culture
		}
		return da.Standard && !db.Standard
	})
	named := map[int]bool{}
	for _, k := range order {
		d := all[k]
		c := ThemeClass{ID: int32(d.ID), Color: shade(d)}
		if !named[d.Culture] && d.Culture >= 1 && d.Culture <= len(co.Cultures) {
			named[d.Culture] = true
			// The key shows the language's own colour, whichever dialect comes first.
			c.Label = fmt.Sprintf("%s (%s)", co.Cultures[d.Culture-1].Name, People(speakers[d.Culture]))
			if n := dialects[d.Culture]; n > 1 {
				c.Label = fmt.Sprintf("%s (%s, %d dialects)", co.Cultures[d.Culture-1].Name, People(speakers[d.Culture]), n)
			}
		}
		th.Classes = append(th.Classes, c)
	}
	return th
}

// swingSteps are the bounds between the classes of the daily swing, °C.
var swingSteps = []float64{4, 7, 10, 13, 16, 20}

var swingTints = []string{"#fff6d2", "#fde49b", "#fbcb68", "#f5a646", "#e97d31", "#d05423", "#9c2f1b"}

// SwingTheme colours the land by its daily swing: how much warmer the
// afternoon is than the hour before dawn, on the year's average.
func SwingTheme(cl *world.Climate) *AtlasTheme {
	if cl == nil || len(cl.Swing) == 0 {
		return nil
	}
	th := &AtlasTheme{Title: "The daily swing: how much warmer the afternoon is than the night"}
	th.Class = make([]int32, len(cl.Swing))
	for i, v := range cl.Swing {
		k := sort.SearchFloat64s(swingSteps, float64(v))
		if k < len(swingSteps) && float64(v) == swingSteps[k] {
			k++
		}
		th.Class[i] = int32(k) + 1
	}
	for k, tint := range swingTints {
		label := ""
		switch {
		case k == 0:
			label = fmt.Sprintf("under %g °C", swingSteps[0])
		case k == len(swingSteps):
			label = fmt.Sprintf("over %g °C", swingSteps[k-1])
		default:
			label = fmt.Sprintf("%g to %g °C", swingSteps[k-1], swingSteps[k])
		}
		th.Classes = append(th.Classes, ThemeClass{ID: int32(k) + 1, Color: tint, Label: label})
	}
	return th
}

// themeGround draws the coast and the land, and over the land each class of
// the theme in its colour.
func (d *atlasDraw) themeGround() {
	w, u, p := d.w, d.pg.u, d.pal
	th := d.aw.Theme
	fmt.Fprintf(w, `<path id="land" fill="%s" fill-rule="evenodd" d="`, p.land)
	w.fill(d.s.land, d.s.southLand)
	w.WriteString("\"/>\n")
	class := make([]int32, d.g.N)
	for i := range class {
		if i < len(th.Class) && d.aw.Ocean[i] == 0 && (i >= len(d.aw.Lake) || d.aw.Lake[i] == 0) {
			class[i] = th.Class[i]
		}
	}
	colour := map[int32]string{}
	for _, c := range th.Classes {
		colour[c.ID] = c.Color
	}
	south := class[d.g.Nearest(geo.Vec3{Z: -1})]
	rings := vector.Outlines(d.g, class)
	ids := make([]int32, 0, len(rings))
	for id := range rings {
		if colour[id] != "" {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	w.WriteString(`<g id="theme" opacity=".88" fill-rule="evenodd">` + "\n")
	for _, id := range ids {
		fmt.Fprintf(w, `<path fill="%s" d="`, colour[id])
		w.fill(d.turn(tidy(d.g, rings[id])), south == id)
		w.WriteString("\"/>\n")
	}
	w.WriteString("</g>\n")
	fmt.Fprintf(w, `<use xlink:href="#coast" fill="none" stroke="%s" stroke-width="%s" stroke-linejoin="round"/>`+"\n", p.water, d.wu(0.14*u))
	if len(d.s.lakes) > 0 {
		fmt.Fprintf(w, `<path id="lakes" fill="%s" stroke="%s" stroke-width="%s" fill-rule="evenodd" d="`, p.sea, p.water, d.wu(0.12*u))
		w.fill(d.s.lakes, d.s.southLake)
		w.WriteString("\"/>\n")
	}
}

// themeKey is the key of a thematic page: a swatch for every class that has a line.
func (d *atlasDraw) themeKey() []keyItem {
	u, p := d.pg.u, d.pal
	var items []keyItem
	for _, c := range d.aw.Theme.Classes {
		if c.Label == "" {
			continue
		}
		fill := c.Color
		items = append(items, keyItem{c.Label, func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s" stroke="%s" stroke-width="%s"/>`,
				mm(x-0.4*s), mm(y-0.9*u), mm(0.8*s), mm(1.8*u), fill, p.ink, mm(0.1*u))
		}})
	}
	return items
}

// thematicPage writes a page whose land is coloured by the world's theme.
func (d *atlasDraw) thematicPage() {
	w, pg, p := d.w, d.pg, d.pal
	place := d.subtitle()
	sub := d.aw.Theme.Title + " · " + strings.ToLower(place[:1]) + place[1:]
	d.header(sub)
	w.WriteString(d.css())
	d.defs()
	fmt.Fprintf(w, `<rect id="paper" width="%s" height="%s" fill="%s"/>`+"\n", mm(pg.W), mm(pg.H), p.paper)
	fmt.Fprintf(w, `<rect id="sea" x="%s" y="%s" width="%s" height="%s" fill="%s"/>`+"\n", mm(pg.fx), mm(pg.fy), mm(pg.fw), mm(pg.fh), p.sea)
	step := gridStep(math.Max(pg.spanLon, pg.spanLat*1.5))
	w.WriteString(`<g id="map" clip-path="url(#frame-clip)">` + "\n")
	d.worldGroup("ground", d.themeGround)
	d.graticule(step)
	d.worldGroup("lines", d.lines)
	towns := d.towns()
	capR, cityR := d.marks(towns)
	d.names(towns, capR, cityR)
	w.WriteString("</g>\n")
	d.frame(step)
	d.titleBlock(sub)
	footY := pg.footTop + pg.footLabelSpace + 1.5*pg.u
	barW := d.scaleBar(pg.fx, footY)
	creditW := d.credit(pg.fx+pg.fw, footY)
	d.key(d.themeKey(), pg.fx+barW+3*pg.u, pg.fx+pg.fw-creditW-3*pg.u, footY+0.5*pg.u)
	w.WriteString("</svg>\n")
}
