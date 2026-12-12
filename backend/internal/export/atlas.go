package export

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/vector"
	"planet/internal/world"
)

// Atlas styles.
const (
	StyleParchment = "parchment" // a hand-drawn map on old paper, in colour
	StyleInk       = "ink"       // the same drawing in black ink on white
	StyleHex       = "hex"       // a hex grid for tabletop games
)

// Papers are the sheets an atlas page is laid out on, landscape, in mm.
var Papers = map[string][2]float64{
	"a4": {297, 210}, "a3": {420, 297}, "a2": {594, 420}, "a1": {841, 594}, "a0": {1189, 841},
	"letter": {279.4, 215.9}, "tabloid": {431.8, 279.4}, "poster": {914.4, 609.6},
}

// AtlasOptions says how an atlas page is drawn.
type AtlasOptions struct {
	Style  string // StyleParchment, StyleInk, StyleHex or a thematic style; "" for parchment
	Paper  string // a key of Papers; "" for a3
	Orient string // "auto", "landscape" or "portrait"; "" for auto
	// BBox is the part of the world to draw: west, south, east, north in
	// degrees; nil for all of it. West past east crosses the antimeridian.
	BBox  *[4]float64
	Hexes int    // hex columns across the map; 0 for 40
	Title string // "" for the seed
	// Flags sets each country's flag over its name, where the world comes
	// with flags (AtlasWorld.Flags).
	Flags bool
}

// AtlasWorld is what an atlas page is drawn from.
type AtlasWorld struct {
	Map
	Elevation []float32 // m
	SeaLevel  float32
	Biome     []uint8
	Biomes    []world.BiomeDef
	RadiusKm  float64
	// Flags holds each country's flag, by its row in the country table, as
	// the shapes of a 60 × 40 picture (heraldry's Design.Inner); nil for none.
	Flags []string
	// Theme is what a thematic page colours the land by; nil for none.
	Theme *AtlasTheme
	// Ruins and MinorityAt are for the key to the hexes: the ruins of the
	// world, and the name of the people of a cell where they are not the
	// people of its country ("" where they are). Nil for a world without them.
	Ruins      []HexNote
	MinorityAt func(cell int32) string
	// When says the page shows the world of another time, in the words the
	// line under its title ends with: "1,200 years ago". "" for today.
	When string
	// Letters is the script each country and town writes its name in, by
	// that name: the page letters those names in it. Nil, and a name that
	// is not in it, are lettered as the rest of the page is.
	Letters map[string]Letterer
}

// Letterer writes a name in a script of the world: how wide it comes out
// with signs of a height, and the name as a group of stroked paths with its
// left end at x and the foot of its signs at y.
type Letterer interface {
	Width(text string, size float64) float64
	Write(text string, x, y, size float64) string
}

// ErrNoWorld is what Atlas answers for options that are fine but no world
// to draw: a way to check the options alone.
var ErrNoWorld = errors.New("there is no world to draw")

// NewAtlasWorld gathers what an atlas page needs from the finished stages.
func NewAtlasWorld(seed string, er *world.Erosion, hy *world.Hydrology, bi *world.Biomes, co *world.Countries) *AtlasWorld {
	return &AtlasWorld{
		Map:       Map{Seed: seed, Level: er.Level, Ocean: er.Ocean, Lake: hy.Lake, Rivers: hy.Rivers, Countries: co},
		Elevation: er.Elevation, SeaLevel: er.SeaLevel, Biome: bi.Biome, Biomes: bi.Table, RadiusKm: er.RadiusKm,
		MinorityAt: MinorityAt(co),
	}
}

// MinorityAt reads the people of a cell off the countries: the name of
// their culture where it is not the culture of the cell's country, "" for
// the country's own, for water and for land no country holds. Nil for
// countries that come without their cultures.
func MinorityAt(co *world.Countries) func(cell int32) string {
	if co == nil || len(co.Culture) == 0 || len(co.Cultures) == 0 {
		return nil
	}
	return func(cell int32) string {
		if cell < 0 || int(cell) >= len(co.Culture) || int(cell) >= len(co.Country) {
			return ""
		}
		id, u := int(co.Country[cell]), int(co.Culture[cell])
		if id < 1 || id > len(co.Table) || u < 1 || u > len(co.Cultures) {
			return ""
		}
		if own := co.Table[id-1].Culture; own == 0 || own == u {
			return ""
		}
		return co.Cultures[u-1].Name
	}
}

// ParseBBox reads "west,south,east,north" in degrees.
func ParseBBox(s string) (*[4]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return nil, errors.New("bbox must be west,south,east,north in degrees")
	}
	var b [4]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errors.New("bbox must be west,south,east,north in degrees")
		}
		b[i] = v
	}
	return &b, nil
}

// lonSpan is how many degrees east it is from west to east; a full turn when
// they meet.
func lonSpan(west, east float64) float64 {
	d := math.Mod(east-west+720, 360)
	if d < 1e-9 {
		return 360
	}
	return d
}

func (o *AtlasOptions) normalise() error {
	if o.Style == "" {
		o.Style = StyleParchment
	}
	if o.Style != StyleParchment && o.Style != StyleInk && o.Style != StyleHex && !thematic(o.Style) {
		return errors.New("style must be parchment, ink, hex, diplomacy, languages or swing")
	}
	o.Paper = strings.ToLower(o.Paper)
	if o.Paper == "" {
		o.Paper = "a3"
	}
	if _, ok := Papers[o.Paper]; !ok {
		return errors.New("paper must be a4, a3, a2, a1, a0, letter, tabloid or poster")
	}
	if o.Orient == "" {
		o.Orient = "auto"
	}
	if o.Orient != "auto" && o.Orient != "landscape" && o.Orient != "portrait" {
		return errors.New("orient must be auto, landscape or portrait")
	}
	if o.Hexes == 0 {
		o.Hexes = 40
	}
	if o.Hexes < 8 || o.Hexes > 200 {
		return errors.New("hexes must be from 8 to 200")
	}
	o.Title = strings.TrimSpace(o.Title)
	if utf8.RuneCountInString(o.Title) > 60 {
		return errors.New("the title is limited to 60 characters")
	}
	if b := o.BBox; b != nil {
		if b[0] < -180 || b[0] > 180 || b[2] < -180 || b[2] > 180 || b[1] < -90 || b[3] > 90 || b[1] >= b[3] {
			return errors.New("bbox must be west,south,east,north, longitudes from -180 to 180, south below north")
		}
		if b[3]-b[1] < 2 || lonSpan(b[0], b[2]) < 2 {
			return errors.New("bbox must be at least 2° each way")
		}
	}
	return nil
}

// atlasPage is a sheet of paper with the map frame laid out on it. All
// lengths are mm, y down.
type atlasPage struct {
	W, H float64
	// u is the unit type and marks are sized in: 1 on A4, growing with the
	// square root of the sheet. z is how much larger the map is drawn than the
	// whole world would be on the same sheet.
	u, z                    float64
	titleH, footH, band     float64
	fx, fy, fw, fh          float64 // the map frame
	west, north             float64 // its top-left corner, degrees
	spanLon, spanLat, k     float64 // its size in degrees, and mm per degree
	textScale, glyphScale   float64
	titleTop, footTop       float64
	marginX, footLabelSpace float64
}

func newPage(W, H, west, north, spanLon, spanLat float64, graduated bool) *atlasPage {
	short := math.Min(W, H)
	p := &atlasPage{W: W, H: H, west: west, north: north, spanLon: spanLon, spanLat: spanLat}
	p.u = math.Sqrt(short / 210)
	margin := math.Max(7, 0.045*short)
	p.titleH = 0.085 * short
	p.footH = 0.1 * short
	if graduated {
		p.band = 0.013 * short
		p.footLabelSpace = 4.2 * p.u
	}
	availW := W - 2*margin - 2*p.band
	availH := H - 2*margin - p.titleH - p.footH - 2*p.band
	p.k = math.Min(availW/spanLon, availH/spanLat)
	p.z = p.k / math.Min(availW/360, availH/180)
	p.textScale = math.Max(1, math.Min(1.8, math.Pow(p.z, 0.2)))
	p.glyphScale = math.Max(1, math.Min(2.5, math.Pow(p.z, 0.3)))
	p.fw, p.fh = spanLon*p.k, spanLat*p.k
	p.fx = (W - p.fw) / 2
	block := p.titleH + 2*p.band + p.fh + p.footH
	p.titleTop = (H - block) / 2
	p.fy = p.titleTop + p.titleH + p.band
	p.footTop = p.fy + p.fh + p.band
	p.marginX = margin
	return p
}

// lonLat is the place under a point of the page, in degrees.
func (p *atlasPage) lonLat(x, y float64) (lon, lat float64) {
	lon = p.west + (x-p.fx)/p.k
	lon = math.Mod(lon+540, 360) - 180
	return lon, p.north - (y-p.fy)/p.k
}

// at is where a place lands on the page, and whether it lies in the frame.
func (p *atlasPage) at(lon, lat float64) (x, y float64, in bool) {
	d := math.Mod(lon-p.west+720, 360)
	if d > p.spanLon+1e-9 && 360-d < 1e-6 {
		d -= 360
	}
	x = p.fx + d*p.k
	y = p.fy + (p.north-lat)*p.k
	in = d >= -1e-9 && d <= p.spanLon+1e-9 && lat <= p.north+1e-9 && lat >= p.north-p.spanLat-1e-9
	return x, y, in
}

// kmPerDeg is the length of a degree of latitude on the planet.
func kmPerDeg(radiusKm float64) float64 { return math.Pi * radiusKm / 180 }

// palette is the colours and touches of one style.
type palette struct {
	paper, sea, land, ink, water, border, road string
	shade                                      string // the shaded flank: a colour, or url(#hatch)
	shadeOpacity                               float64
	tree, pine, jungle                         string
	washes                                     map[terrain]string // nil: no colour washes
	grain                                      bool               // old paper: grain, stains and a darker rim
	ribbons                                    bool               // a band of colour inside each border
}

var parchment = palette{
	paper: "#efe2c2", sea: "#dcdcc1", land: "#f4ead0", ink: "#3b2b1d", water: "#3d5d70", border: "#8c3a2b", road: "#7a5232",
	shade: "#9c7d55", shadeOpacity: 0.42, tree: "#aab784", pine: "#8ea178", jungle: "#7f9a66",
	washes: map[terrain]string{
		terIce: "#fbf9f2", terMountain: "#cdb48c", terForest: "#b8c28e", terConifer: "#a6b38b", terJungle: "#9cb07c",
		terSwamp: "#bcc596", terDesert: "#ecd29c", terGrass: "#e6dfae", terTundra: "#d9d6c2", terHills: "#e0cfa2",
	},
	grain: true, ribbons: true,
}

var inkStyle = palette{
	paper: "#ffffff", sea: "#ffffff", land: "#ffffff", ink: "#1b1b1b", water: "#1b1b1b", border: "#1b1b1b", road: "#1b1b1b",
	shade: "url(#hatch)", shadeOpacity: 1, tree: "#ffffff", pine: "#ffffff", jungle: "#ffffff",
}

// The type faces names are set in: an old-style serif where there is one.
const atlasSerif = `'IM Fell English','Palatino Linotype',Palatino,'Book Antiqua',Georgia,'Times New Roman',serif`

// atlasDraw holds one page while it is being written.
type atlasDraw struct {
	w    *svgWriter
	pg   *atlasPage
	aw   *AtlasWorld
	o    AtlasOptions
	s    *shapes
	pal  palette
	g    *grid.Grid
	cls  []terrain // per cell, relief first
	base []terrain // per cell, from the biome alone
	sc   float64   // mm per world unit
	// rot is how many degrees the world is turned west before its outlines
	// and lines are drawn, so that a window across the antimeridian does not
	// cross the cut where lines are split; 0 for any other window.
	rot   float64
	title string
	place placer
}

// Atlas draws a page of an atlas: the world, or part of it, laid out on a
// sheet of paper with a frame, a title, a scale and a key, as an SVG whose
// size is the paper's in mm.
func Atlas(aw *AtlasWorld, o AtlasOptions) ([]byte, error) {
	d, err := newAtlasDraw(aw, &o)
	if err != nil {
		return nil, err
	}
	switch {
	case thematic(o.Style):
		if aw.Theme == nil || len(aw.Theme.Class) == 0 {
			return nil, ErrNoTheme
		}
		d.pal = plainStyle
		d.thematicPage()
		return d.w.Bytes(), nil
	}
	switch o.Style {
	case StyleHex:
		d.pal = parchment
		d.hexPage()
	case StyleInk:
		d.pal = inkStyle
		d.handDrawnPage()
	default:
		d.pal = parchment
		d.handDrawnPage()
	}
	return d.w.Bytes(), nil
}

// newAtlasDraw checks the options and lays out the page of an atlas.
func newAtlasDraw(aw *AtlasWorld, opt *AtlasOptions) (*atlasDraw, error) {
	o := *opt
	if err := o.normalise(); err != nil {
		return nil, err
	}
	if aw == nil || aw.Countries == nil {
		return nil, ErrNoWorld
	}
	west, south, spanLon, spanLat := -180.0, -90.0, 360.0, 180.0
	if b := o.BBox; b != nil {
		west, south, spanLon, spanLat = b[0], b[1], lonSpan(b[0], b[2]), b[3]-b[1]
	}
	west = math.Mod(west+540, 360) - 180
	north := south + spanLat
	graduated := o.Style != StyleHex
	size := Papers[o.Paper]
	pg := newPage(size[0], size[1], west, north, spanLon, spanLat, graduated)
	if port := newPage(size[1], size[0], west, north, spanLon, spanLat, graduated); o.Orient == "portrait" || (o.Orient == "auto" && port.k > pg.k*1.001) {
		pg = port
	}
	d := &atlasDraw{w: &svgWriter{}, pg: pg, aw: aw, o: o, g: grid.Get(aw.Level)}
	d.sc = pg.k / unitsPerDegree
	if d.sc > 0.5 {
		d.w.digits = 2
	}
	d.s = outline(&aw.Map)
	if west+spanLon > 180+1e-9 {
		d.rot = math.Mod(west+spanLon/2+540, 360) - 180
		s := d.s
		s.land, s.lakes, s.borders = d.turn(s.land), d.turn(s.lakes), d.turn(s.borders)
		for id, rings := range s.country {
			s.country[id] = d.turn(rings)
		}
	}
	d.cls, d.base = terrains(aw)
	d.title = o.Title
	if d.title == "" {
		d.title = capitalise(aw.Seed)
	}
	d.place = placer{frame: box{pg.fx, pg.fy, pg.fx + pg.fw, pg.fy + pg.fh}}
	*opt = o
	return d, nil
}

func capitalise(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return "Untitled"
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// header opens the document.
func (d *atlasDraw) header(subtitle string) {
	pg := d.pg
	fmt.Fprintf(d.w, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%smm" height="%smm" viewBox="0 0 %s %s">
<title>%s</title>
<desc>%s. Drawn by Atlas Engine from the seed %s; this map is in the public domain.</desc>
`, mm(pg.W), mm(pg.H), mm(pg.W), mm(pg.H), esc(d.title), esc(subtitle), esc(d.aw.Seed))
}

// turn turns lines on the sphere west by d.rot degrees, about the poles.
func (d *atlasDraw) turn(lines [][]geo.Vec3) [][]geo.Vec3 {
	if d.rot == 0 {
		return lines
	}
	by := d.rot * math.Pi / 180
	out := make([][]geo.Vec3, len(lines))
	for i, l := range lines {
		o := make([]geo.Vec3, len(l))
		for k, p := range l {
			lon, lat := geo.LonLat(p)
			o[k] = geo.FromLonLat(lon-by, lat)
		}
		out[i] = o
	}
	return out
}

// flat gives a stored line in degrees as parts in the turned world, cut
// where they cross the antimeridian.
func (d *atlasDraw) flat(line [][2]float64) [][][2]float64 {
	if d.rot != 0 {
		for i := range line {
			line[i][0] = math.Mod(line[i][0]-d.rot+540, 360) - 180
		}
	}
	return vector.SplitAntimeridian(line)
}

func (d *atlasDraw) riverParts(r world.River) [][][2]float64 {
	line := make([][2]float64, len(r.Points))
	for i, p := range r.Points {
		line[i] = [2]float64{float64(p[0]), float64(p[1])}
	}
	return d.flat(line)
}

func (d *atlasDraw) roadParts(r world.Road) [][][2]float64 {
	line := make([][2]float64, len(r.Points))
	for i, p := range r.Points {
		line[i] = [2]float64{float64(p[0]), float64(p[1])}
	}
	return d.flat(line)
}

// westTurned is the window's west edge in the turned world.
func (d *atlasDraw) westTurned() float64 { return math.Mod(d.pg.west-d.rot+540, 360) - 180 }

// worldGroup writes content drawn in world units (the vector map's 10 to a
// degree, in the turned world) moved and scaled onto the frame.
func (d *atlasDraw) worldGroup(id string, body func()) {
	pg := d.pg
	tx := pg.fx - (180+d.westTurned())*pg.k
	ty := pg.fy - (90-pg.north)*pg.k
	fmt.Fprintf(d.w, `<g id="%s" transform="matrix(%s 0 0 %s %s %s)">`+"\n", id, strconv.FormatFloat(d.sc, 'g', 8, 64), strconv.FormatFloat(d.sc, 'g', 8, 64), mm(tx), mm(ty))
	body()
	d.w.WriteString("</g>\n")
}

// wu turns mm on the page into world units.
func (d *atlasDraw) wu(v float64) string { return strconv.FormatFloat(v/d.sc, 'g', 4, 64) }

// worldRegion is the rectangle, in world units, a filter in the world group
// works over: the window and a little more.
func (d *atlasDraw) worldRegion() string {
	pg := d.pg
	m := 4.0
	x0, wdt := (d.westTurned()+180)*unitsPerDegree-m, pg.spanLon*unitsPerDegree+2*m
	return fmt.Sprintf(`filterUnits="userSpaceOnUse" x="%g" y="%g" width="%g" height="%g"`, x0, (90-pg.north)*unitsPerDegree-m, wdt, pg.spanLat*unitsPerDegree+2*m)
}

// gridStep is the spacing of the graticule for a window of so many degrees.
func gridStep(span float64) float64 {
	for _, s := range []float64{1, 2, 5, 10, 15, 30} {
		if span/s <= 12 {
			return s
		}
	}
	return 30
}

// subStep is the spacing of the black and white marks in the frame's border.
func subStep(step float64) float64 {
	switch step {
	case 1:
		return 0.5
	case 2, 5:
		return 1
	case 10, 15:
		return 5
	}
	return 10
}

func lonLabel(lon float64) string {
	lon = math.Mod(lon+540, 360) - 180
	a := strconv.FormatFloat(math.Abs(lon), 'f', -1, 64)
	switch {
	case math.Abs(lon) < 1e-9:
		return "0°"
	case math.Abs(math.Abs(lon)-180) < 1e-9:
		return "180°"
	case lon < 0:
		return a + "°W"
	}
	return a + "°E"
}

func latLabel(lat float64) string {
	a := strconv.FormatFloat(math.Abs(lat), 'f', -1, 64)
	switch {
	case math.Abs(lat) < 1e-9:
		return "0°"
	case lat < 0:
		return a + "°S"
	}
	return a + "°N"
}

// thousands writes a whole number with commas between the thousands.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// niceBelow is the largest 1, 2, 2.5 or 5 times a power of ten not above v.
func niceBelow(v float64) float64 {
	if v <= 0 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	best := p
	for _, m := range []float64{1, 2, 2.5, 5} {
		if m*p <= v {
			best = m * p
		}
	}
	return best
}

// subtitle says what the page shows.
func (d *atlasDraw) subtitle() string {
	s := d.whereShown()
	if d.aw.When != "" {
		s += ", " + d.aw.When
	}
	return s
}

// whereShown says which part of the world the page shows.
func (d *atlasDraw) whereShown() string {
	pg := d.pg
	if pg.spanLon >= 360 && pg.spanLat >= 180 {
		return "A map of the whole world"
	}
	best, area := "", 0.0
	for _, c := range d.aw.Countries.Table {
		if _, _, in := pg.at(c.LabelLon, c.LabelLat); in && c.AreaKm2 > area {
			best, area = c.Name, c.AreaKm2
		}
	}
	if best != "" {
		return "A map of the lands about " + best
	}
	return fmt.Sprintf("A map of the lands from %s to %s", latLabel(math.Round(pg.north-pg.spanLat)), latLabel(math.Round(pg.north)))
}

// midLat is the latitude the scale is given for: the middle of the window.
func (d *atlasDraw) midLat() float64 { return d.pg.north - d.pg.spanLat/2 }

// mmPerKm is the scale east to west at the middle latitude.
func (d *atlasDraw) mmPerKm() float64 {
	c := math.Max(0.1, math.Cos(d.midLat()*math.Pi/180))
	return d.pg.k / (kmPerDeg(d.aw.RadiusKm) * c)
}

// ---- labels -----------------------------------------------------------------

type box [4]float64 // x0, y0, x1, y1

func (a box) overlaps(b box) bool { return a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3] }

// placer keeps the room names and marks have taken, so no two overlap.
type placer struct {
	frame box
	taken []box
}

func (p *placer) fits(bs ...box) bool {
	for _, b := range bs {
		if b[0] < p.frame[0] || b[1] < p.frame[1] || b[2] > p.frame[2] || b[3] > p.frame[3] {
			return false
		}
		for _, t := range p.taken {
			if b.overlaps(t) {
				return false
			}
		}
	}
	return true
}

func (p *placer) take(bs ...box) { p.taken = append(p.taken, bs...) }

// textWidth guesses how wide a name is set, in mm.
func textWidth(s string, size, spacingEm float64, caps bool) float64 {
	n := float64(utf8.RuneCountInString(s))
	per := 0.5
	if caps {
		per = 0.68
	}
	return n * size * (per + spacingEm)
}

// textStyle is how one kind of name is set.
type textStyle struct {
	class     string
	size      float64 // in units of the page's u
	spacingEm float64
	caps      bool
}

var (
	styleOcean     = textStyle{"n-ocean", 4.6, 0.35, true}
	styleCountry   = textStyle{"n-country", 3.1, 0.16, true}
	styleCapital   = textStyle{"n-capital", 2.45, 0, false}
	styleCity      = textStyle{"n-city", 1.95, 0, false}
	styleSea       = textStyle{"n-sea", 2.6, 0.1, false}
	styleRange     = textStyle{"n-range", 2.0, 0.22, true}
	styleDesert    = textStyle{"n-desert", 2.2, 0.12, false}
	styleLake      = textStyle{"n-lake", 1.8, 0, false}
	styleIsland    = textStyle{"n-island", 1.8, 0, false}
	styleRiver     = textStyle{"n-river", 1.75, 0.04, false}
	styleContinent = textStyle{"n-continent", 6.2, 0.45, true}
)

func (d *atlasDraw) sizeOf(st textStyle) float64 { return st.size * d.pg.u * d.pg.textScale }

// textBox is the room a name set at (x, y) takes; anchor is start, middle or end.
func textBox(x, y, wdt, size float64, anchor string) box {
	switch anchor {
	case "middle":
		x -= wdt / 2
	case "end":
		x -= wdt
	}
	return box{x, y - 0.78*size, x + wdt, y + 0.26*size}
}

// pointLabel writes a name at a point if it fits, and reports whether it did.
func (d *atlasDraw) pointLabel(b *strings.Builder, st textStyle, name string, x, y, size float64, anchor string) bool {
	if l := d.letters(st, name); l != nil {
		wdt := l.Width(name, size)
		// Under the signs the name again, small and in the page's own
		// letters, so that the page can still be read.
		gloss := glossShare * size
		under := textWidth(name, gloss, 0, false)
		signsBox := textBox(x, y, wdt, size, anchor)
		bx := textBox(x, y, math.Max(wdt, under), size, anchor)
		bx[3] += 1.15 * gloss
		pad := 0.25 * size
		if !d.place.fits(box{bx[0] - pad, bx[1] - pad, bx[2] + pad, bx[3] + pad}) {
			return false
		}
		d.place.take(bx)
		// Twice: a halo of the land's colour under the ink.
		signs := l.Write(name, signsBox[0], y+0.12*size, 0.92*size)
		fmt.Fprintf(b, `<g class="nh">%s</g><g class="ns">%s</g>`+"\n", signs, signs)
		fmt.Fprintf(b, `<text class="%s ng" x="%s" y="%s" font-size="%s" stroke-width="%s"`, st.class, mm(x), mm(y+0.3*size+0.85*gloss), mm(gloss), mm(0.2*gloss))
		if anchor != "start" {
			fmt.Fprintf(b, ` text-anchor="%s"`, anchor)
		}
		fmt.Fprintf(b, ">%s</text>\n", esc(name))
		return true
	}
	if st.caps {
		name = strings.ToUpper(name)
	}
	wdt := textWidth(name, size, st.spacingEm, st.caps)
	bx := textBox(x, y, wdt, size, anchor)
	// A little air around each name.
	pad := 0.25 * size
	if !d.place.fits(box{bx[0] - pad, bx[1] - pad, bx[2] + pad, bx[3] + pad}) {
		return false
	}
	d.place.take(bx)
	if st.spacingEm > 0 && anchor == "middle" {
		// Letter spacing also follows the last letter; move the name back by half of it.
		x += st.spacingEm * size / 2
	}
	fmt.Fprintf(b, `<text class="%s" x="%s" y="%s" font-size="%s" stroke-width="%s"`, st.class, mm(x), mm(y), mm(size), mm(0.2*size))
	if anchor != "start" {
		fmt.Fprintf(b, ` text-anchor="%s"`, anchor)
	}
	fmt.Fprintf(b, ">%s</text>\n", esc(name))
	return true
}

// glossShare is how large a name in plain letters is under the same name in
// its script, as a share of the script's size.
const glossShare = 0.42

// letters is the script a name is lettered in on this page, nil for the
// page's own letters: the names of countries and towns, where the world
// comes with their scripts.
func (d *atlasDraw) letters(st textStyle, name string) Letterer {
	if d.aw.Letters == nil || (st.class != styleCountry.class && st.class != styleCapital.class && st.class != styleCity.class) {
		return nil
	}
	return d.aw.Letters[name]
}

// pathLabel writes a name along a line of the page if it fits. The line's
// path goes into defs.
func (d *atlasDraw) pathLabel(b, defs *strings.Builder, id string, st textStyle, name string, line [][2]float64, size float64) bool {
	if st.caps {
		name = strings.ToUpper(name)
	}
	wdt := textWidth(name, size, st.spacingEm, st.caps)
	cum := make([]float64, len(line))
	for i := 1; i < len(line); i++ {
		cum[i] = cum[i-1] + math.Hypot(line[i][0]-line[i-1][0], line[i][1]-line[i-1][1])
	}
	total := cum[len(cum)-1]
	if wdt > 0.92*total {
		return false
	}
	// The room the letters take: squares along the middle stretch.
	var bs []box
	for s := (total - wdt) / 2; s <= (total+wdt)/2; s += size * 0.8 {
		k := sort.SearchFloat64s(cum, s)
		k = max(1, min(k, len(line)-1))
		t := 0.0
		if seg := cum[k] - cum[k-1]; seg > 0 {
			t = (s - cum[k-1]) / seg
		}
		x := line[k-1][0] + t*(line[k][0]-line[k-1][0])
		y := line[k-1][1] + t*(line[k][1]-line[k-1][1])
		bs = append(bs, box{x - 0.55*size, y - 0.7*size, x + 0.55*size, y + 0.35*size})
	}
	if !d.place.fits(bs...) {
		return false
	}
	d.place.take(bs...)
	fmt.Fprintf(defs, `<path id="%s" d="`, id)
	for i, p := range line {
		if i == 0 {
			defs.WriteByte('M')
		} else {
			defs.WriteByte('L')
		}
		defs.WriteString(pt(p[0], p[1]))
	}
	defs.WriteString("\"/>\n")
	fmt.Fprintf(b, `<text class="%s" font-size="%s" stroke-width="%s"><textPath xlink:href="#%s" startOffset="50%%" text-anchor="middle">%s</textPath></text>`+"\n",
		st.class, mm(size), mm(0.2*size), id, esc(name))
	return true
}

// pageLine is a name's line on the page, or false when part of it falls off
// the frame or it jumps across a wrapped edge.
func (d *atlasDraw) pageLine(path [][2]float64) ([][2]float64, bool) {
	out := make([][2]float64, 0, len(path))
	for i, p := range path {
		x, y, in := d.pg.at(p[0], p[1])
		if !in {
			return nil, false
		}
		if i > 0 && math.Abs(x-out[i-1][0]) > d.pg.fw/2 {
			return nil, false
		}
		out = append(out, [2]float64{x, y})
	}
	if len(out) < 2 {
		return nil, false
	}
	if out[0][0] > out[len(out)-1][0] {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, true
}

// town is a capital or a city as the page marks it.
type town struct {
	name    string
	x, y    float64
	capital bool
	people  float64
}

// towns lists the towns inside the frame, capitals first and then by size.
func (d *atlasDraw) towns() []town {
	co := d.aw.Countries
	var out []town
	for _, c := range co.Table {
		if x, y, in := d.pg.at(c.CapitalLon, c.CapitalLat); in {
			out = append(out, town{c.CapitalName, x, y, true, c.Population})
		}
	}
	for _, c := range co.Cities {
		if x, y, in := d.pg.at(c.Lon, c.Lat); in {
			out = append(out, town{c.Name, x, y, false, c.Population})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].capital != out[b].capital {
			return out[a].capital
		}
		return out[a].people > out[b].people
	})
	return out
}

// townLabel puts a town's name beside its mark: right, left, above or below,
// whichever fits first.
func (d *atlasDraw) townLabel(b *strings.Builder, t town, r float64) {
	st := styleCity
	if t.capital {
		st = styleCapital
	}
	size := d.sizeOf(st)
	gap := r + 0.35*size
	tries := []struct {
		x, y   float64
		anchor string
	}{
		{t.x + gap, t.y + 0.33*size, "start"},
		{t.x - gap, t.y + 0.33*size, "end"},
		{t.x, t.y - gap, "middle"},
		{t.x, t.y + gap + 0.75*size, "middle"},
	}
	for _, p := range tries {
		if d.pointLabel(b, st, t.name, p.x, p.y, size, p.anchor) {
			return
		}
	}
}

// features lists the named places of a kind inside the frame, largest first.
func (d *atlasDraw) features(kind string) []world.Feature {
	var out []world.Feature
	for _, f := range d.aw.Countries.Features {
		if f.Kind != kind {
			continue
		}
		if _, _, in := d.pg.at(f.Lon, f.Lat); in {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Size > out[b].Size })
	return out
}

// areaLabels names the places of a kind that are large enough on the page
// to carry their name.
func (d *atlasDraw) areaLabels(b *strings.Builder, kind string, st textStyle, roomFactor float64) {
	size := d.sizeOf(st)
	perKm := d.pg.k / kmPerDeg(d.aw.RadiusKm)
	for _, f := range d.features(kind) {
		name := f.Name
		if st.caps {
			name = strings.ToUpper(name)
		}
		room := math.Sqrt(math.Max(f.Size, 0)) * perKm
		if room*roomFactor < textWidth(name, size, st.spacingEm, st.caps) {
			continue
		}
		x, y, _ := d.pg.at(f.Lon, f.Lat)
		d.pointLabel(b, st, f.Name, x, y+0.3*size, size, "middle")
	}
}

// lineLabels names rivers or ranges along their line.
func (d *atlasDraw) lineLabels(b, defs *strings.Builder, kind string, st textStyle) {
	size := d.sizeOf(st)
	for k, f := range d.features(kind) {
		line, ok := namePath(f)
		if !ok {
			continue
		}
		pl, ok := d.pageLine(line)
		if !ok {
			continue
		}
		d.pathLabel(b, defs, fmt.Sprintf("np-%s-%d", kind, k), st, f.Name, pl, size)
	}
}

// countryLabels names the countries, smaller where a country is small and
// not at all where even that does not fit.
func (d *atlasDraw) countryLabels(b *strings.Builder) {
	co := d.aw.Countries
	order := make([]int, len(co.Table))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return co.Table[order[a]].AreaKm2 > co.Table[order[b]].AreaKm2 })
	full := d.sizeOf(styleCountry)
	perKm := d.pg.k / kmPerDeg(d.aw.RadiusKm)
	for _, i := range order {
		c := co.Table[i]
		x, y, in := d.pg.at(c.LabelLon, c.LabelLat)
		if !in {
			continue
		}
		cos := math.Max(0.15, math.Cos(c.LabelLat*math.Pi/180))
		room := math.Sqrt(c.AreaKm2) * perKm / math.Sqrt(cos) * 1.8
		size := full
		wdt := textWidth(strings.ToUpper(c.Name), size, styleCountry.spacingEm, true)
		if l := d.letters(styleCountry, c.Name); l != nil {
			wdt = l.Width(c.Name, size)
		}
		if wdt > room {
			size *= room / wdt
		}
		// Smaller, or a little above or below, when a town is in the way.
	tries:
		for _, f := range []float64{1, 0.82, 0.66} {
			s := size * f
			if s < 0.5*full {
				break
			}
			for _, dy := range []float64{0, -0.9, 0.9, -1.8, 1.8} {
				if d.pointLabel(b, styleCountry, c.Name, x, y+(0.35+dy)*s, s, "middle") {
					d.flagOver(b, i, x, y+(0.35+dy)*s, s)
					break tries
				}
			}
		}
	}
}

// flagOver sets the flag of the country in row i over its name, written at
// (x, y) in the given size, if the page asks for flags and there is room.
func (d *atlasDraw) flagOver(b *strings.Builder, i int, x, y, size float64) {
	if !d.o.Flags || i >= len(d.aw.Flags) || d.aw.Flags[i] == "" {
		return
	}
	fw := math.Max(1.6*size, 3.2*d.pg.u)
	fh := fw * 2 / 3
	fx, fy := x-fw/2, y-0.78*size-0.35*size-fh
	bx := box{fx, fy, fx + fw, fy + fh}
	if !d.place.fits(bx) {
		return
	}
	d.place.take(bx)
	fmt.Fprintf(b, `<g class="flag" transform="translate(%s %s) scale(%s)">%s</g>`+"\n", mm(fx), mm(fy), strconv.FormatFloat(fw/60, 'g', 5, 64), d.aw.Flags[i])
}

// ---- the hand-drawn page ------------------------------------------------------

// css is the page's style sheet: the marks' classes and the names'.
func (d *atlasDraw) css() string {
	p, u := d.pal, d.pg.u
	sw := mm(0.16 * u * math.Min(d.pg.glyphScale, 1.6))
	thin := mm(0.12 * u * math.Min(d.pg.glyphScale, 1.6))
	return fmt.Sprintf(`<style>
.gm{fill:%[1]s;stroke:%[2]s;stroke-width:%[3]s;stroke-linejoin:round;stroke-linecap:round}
.gs{fill:%[4]s;fill-opacity:%[5]g}
.gh{fill:%[1]s;stroke:%[2]s;stroke-width:%[3]s;stroke-linecap:round}
.gt{fill:%[6]s;stroke:%[2]s;stroke-width:%[11]s}
.gc{fill:%[7]s;stroke:%[2]s;stroke-width:%[11]s;stroke-linejoin:round}
.gj{fill:%[8]s;stroke:%[2]s;stroke-width:%[11]s}
.gk{fill:none;stroke:%[2]s;stroke-width:%[11]s;stroke-linecap:round;stroke-linejoin:round}
text{font-family:%[9]s;fill:%[2]s;stroke:%[1]s;stroke-opacity:.85;stroke-linejoin:round;paint-order:stroke}
.n-ocean,.n-sea,.n-lake,.n-river{fill:%[10]s;font-style:italic}
.n-ocean{letter-spacing:.35em}
.n-sea{letter-spacing:.1em}
.n-river{letter-spacing:.04em}
.n-country{letter-spacing:.16em;font-weight:bold}
.n-capital{font-weight:bold}
.n-range{letter-spacing:.22em}
.n-desert{font-style:italic;letter-spacing:.12em}
.n-island{font-style:italic}
.n-continent{letter-spacing:.45em;fill-opacity:.4;stroke:none}
.title{letter-spacing:.12em;stroke:none}
.sub,.credit{font-style:italic;stroke:none}
.key,.deg{stroke:none}
.ns{stroke:%[2]s}
.nh{stroke:%[1]s;stroke-opacity:.85}
.nh g{stroke-width:24}
.ng{letter-spacing:0;font-style:normal}
</style>
`, p.land, p.ink, sw, p.shade, p.shadeOpacity, p.tree, p.pine, p.jungle, atlasSerif, p.water, thin)
}

// defs writes the frame's clip, the filters, the hatching and the coast.
func (d *atlasDraw) defs() {
	w, pg, u := d.w, d.pg, d.pg.u
	w.WriteString("<defs>\n")
	fmt.Fprintf(w, `<clipPath id="frame-clip"><rect x="%s" y="%s" width="%s" height="%s"/></clipPath>`+"\n", mm(pg.fx), mm(pg.fy), mm(pg.fw), mm(pg.fh))
	// A wobble that makes inked lines look drawn by hand: in world units for
	// the outlines, in mm for the marks.
	fmt.Fprintf(w, `<filter id="wobble" %s><feTurbulence type="fractalNoise" baseFrequency="%s" numOctaves="2" seed="3"/><feDisplacementMap in="SourceGraphic" scale="%s" xChannelSelector="R" yChannelSelector="G"/></filter>`+"\n",
		d.worldRegion(), strconv.FormatFloat(d.sc/3.5, 'g', 4, 64), d.wu(0.4*u))
	fmt.Fprintf(w, `<filter id="shake" filterUnits="userSpaceOnUse" x="%s" y="%s" width="%s" height="%s"><feTurbulence type="fractalNoise" baseFrequency=".45" numOctaves="2" seed="5"/><feDisplacementMap in="SourceGraphic" scale="%s" xChannelSelector="R" yChannelSelector="G"/></filter>`+"\n",
		mm(pg.fx-5), mm(pg.fy-5), mm(pg.fw+10), mm(pg.fh+10), mm(0.3*u))
	if d.pal.washes != nil {
		fmt.Fprintf(w, `<filter id="wash" %s><feTurbulence type="fractalNoise" baseFrequency="%s" numOctaves="3" seed="8"/><feDisplacementMap in="SourceGraphic" scale="%s" xChannelSelector="R" yChannelSelector="G"/><feGaussianBlur stdDeviation="%s"/></filter>`+"\n",
			d.worldRegion(), strconv.FormatFloat(d.sc/2.2, 'g', 4, 64), d.wu(1.6*u), d.wu(0.3*u))
	}
	if d.pal.grain {
		fmt.Fprintf(w, `<filter id="grain" filterUnits="userSpaceOnUse" x="0" y="0" width="%s" height="%s"><feTurbulence type="fractalNoise" baseFrequency=".7" numOctaves="3" seed="11" result="fine"/><feColorMatrix in="fine" type="matrix" values="0 0 0 0 .36 0 0 0 0 .25 0 0 0 0 .14 1.2 0 0 0 -.52" result="grain"/><feTurbulence type="fractalNoise" baseFrequency="%s" numOctaves="4" seed="17" result="broad"/><feColorMatrix in="broad" type="matrix" values="0 0 0 0 .45 0 0 0 0 .3 0 0 0 0 .12 1.2 0 0 0 -.52" result="stain"/><feMerge><feMergeNode in="stain"/><feMergeNode in="grain"/></feMerge></filter>`+"\n",
			mm(pg.W), mm(pg.H), strconv.FormatFloat(0.012/u, 'g', 3, 64))
		w.WriteString(`<radialGradient id="rim" cx=".5" cy=".5" r=".72"><stop offset=".62" stop-color="#7a5328" stop-opacity="0"/><stop offset="1" stop-color="#7a5328" stop-opacity=".34"/></radialGradient>` + "\n")
	}
	fmt.Fprintf(w, `<pattern id="hatch" patternUnits="userSpaceOnUse" width="%[1]s" height="%[1]s" patternTransform="rotate(-50)"><path d="M0 0V%[1]s" stroke="%[2]s" stroke-width="%[3]s"/></pattern>`+"\n", mm(0.42*u), d.pal.ink, mm(0.1*u))
	w.WriteString(`<path id="coast" fill="none" d="`)
	for _, l := range d.s.land {
		w.line(degrees(l))
	}
	w.WriteString("\"/>\n")
	if d.pal.ribbons {
		for _, c := range d.aw.Countries.Table {
			fmt.Fprintf(w, `<path id="cf%d" d="`, c.ID)
			w.fill(d.s.country[int32(c.ID)], d.s.southCountry == int32(c.ID))
			fmt.Fprintf(w, `"/><clipPath id="cc%d"><use xlink:href="#cf%d"/></clipPath>`+"\n", c.ID, c.ID)
		}
	}
	w.WriteString("</defs>\n")
}

// ground writes the sea's ripples, the land and its washes, the colour
// inside each border, and the lakes: all in world units.
func (d *atlasDraw) ground() {
	w, u, p := d.w, d.pg.u, d.pal
	gz := math.Min(d.pg.glyphScale, 1.6)
	line := 0.13 * u * gz
	// Lines along the coast out at sea: the coast stroked wide in ink, then
	// a little narrower in the sea's colour, from the outermost in.
	ripples := []struct{ dist, opacity float64 }{{2.6, 0.2}, {1.6, 0.34}, {0.8, 0.5}}
	w.WriteString(`<g fill="none" stroke-linejoin="round">` + "\n")
	for _, r := range ripples {
		dist := r.dist * u * gz
		fmt.Fprintf(w, `<use xlink:href="#coast" stroke="%s" stroke-opacity="%g" stroke-width="%s"/>`, p.water, r.opacity, d.wu(2*dist+line))
		fmt.Fprintf(w, `<use xlink:href="#coast" stroke="%s" stroke-width="%s"/>`+"\n", p.sea, d.wu(2*dist-line))
	}
	w.WriteString("</g>\n")
	fmt.Fprintf(w, `<path id="land" fill="%s" fill-rule="evenodd" d="`, p.land)
	w.fill(d.s.land, d.s.southLand)
	w.WriteString("\"/>\n")

	if p.washes != nil {
		class := make([]int32, d.g.N)
		for i, t := range d.cls {
			if t == terHills {
				t = d.base[i]
			}
			if _, ok := p.washes[t]; ok && t.isLand() {
				class[i] = int32(t) + 1
			}
		}
		south := class[d.g.Nearest(geo.Vec3{Z: -1})]
		rings := vector.Outlines(d.g, class)
		ids := make([]int32, 0, len(rings))
		for id := range rings {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
		w.WriteString(`<g id="washes" filter="url(#wash)" opacity=".6" fill-rule="evenodd">` + "\n")
		for _, id := range ids {
			fmt.Fprintf(w, `<path fill="%s" d="`, p.washes[terrain(id-1)])
			w.fill(d.turn(tidy(d.g, rings[id])), south == id)
			w.WriteString("\"/>\n")
		}
		w.WriteString("</g>\n")
	}
	if p.ribbons {
		fmt.Fprintf(w, `<g id="ribbons" fill="none" stroke-opacity=".5" stroke-width="%s" stroke-linejoin="round">`+"\n", d.wu(1.7*u))
		for _, c := range d.aw.Countries.Table {
			fmt.Fprintf(w, `<use xlink:href="#cf%d" clip-path="url(#cc%d)" stroke="%s"/>`+"\n", c.ID, c.ID, tint(c.Color))
		}
		w.WriteString("</g>\n")
	}
	if len(d.s.lakes) > 0 {
		fmt.Fprintf(w, `<path id="lakes" fill="%s" stroke="%s" stroke-width="%s" fill-rule="evenodd" d="`, p.sea, p.water, d.wu(0.12*u))
		w.fill(d.s.lakes, d.s.southLake)
		w.WriteString("\"/>\n")
	}
}

// minRiverOrder is the smallest river drawn: fewer on a small sheet of the
// whole world, all of them when zoomed in.
func (d *atlasDraw) minRiverOrder() int {
	top := 0
	for _, r := range d.aw.Rivers {
		top = max(top, r.Order)
	}
	drop := 3 + int(math.Floor(math.Log2(math.Max(1, d.pg.z*d.pg.u))))
	return max(1, top-drop)
}

// lines writes the rivers, roads, sea routes, borders and coast in ink.
func (d *atlasDraw) lines() {
	w, u, p := d.w, d.pg.u, d.pal
	co := d.aw.Countries
	gz := math.Min(d.pg.glyphScale, 1.6)
	minOrder := d.minRiverOrder()
	fmt.Fprintf(w, `<g id="rivers" fill="none" stroke="%s" stroke-linecap="round" stroke-linejoin="round" filter="url(#wobble)">`+"\n", p.water)
	byOrder := map[int][]world.River{}
	top := 0
	for _, r := range d.aw.Rivers {
		if r.Order >= minOrder {
			byOrder[r.Order] = append(byOrder[r.Order], r)
			top = max(top, r.Order)
		}
	}
	for order := minOrder; order <= top; order++ {
		if len(byOrder[order]) == 0 {
			continue
		}
		fmt.Fprintf(w, `<path stroke-width="%s" d="`, d.wu((0.08+0.07*float64(order-minOrder+1))*u*gz))
		for _, r := range byOrder[order] {
			w.line(d.riverParts(r))
		}
		w.WriteString("\"/>\n")
	}
	w.WriteString("</g>\n")
	group := func(id, style string, roads []world.Road) {
		if len(roads) == 0 {
			return
		}
		fmt.Fprintf(w, `<path id="%s" fill="none" %s d="`, id, style)
		for _, r := range roads {
			w.line(d.roadParts(r))
		}
		w.WriteString("\"/>\n")
	}
	group("sea-routes", fmt.Sprintf(`stroke="%s" stroke-opacity=".4" stroke-width="%s" stroke-dasharray="%s %s"`, p.water, d.wu(0.13*u), d.wu(1.1*u), d.wu(0.8*u)), co.Lanes)
	group("roads", fmt.Sprintf(`stroke="%s" stroke-opacity=".85" stroke-width="%s" stroke-linecap="round" stroke-dasharray="%s %s"`, p.road, d.wu(0.17*u), d.wu(0.02*u), d.wu(0.5*u)), co.Roads)
	if len(d.s.borders) > 0 {
		fmt.Fprintf(w, `<path id="borders" fill="none" stroke="%s" stroke-width="%s" stroke-linejoin="round" stroke-dasharray="%s %s %s %s" d="`,
			p.border, d.wu(0.3*u), d.wu(1.4*u), d.wu(0.45*u), d.wu(0.25*u), d.wu(0.45*u))
		for _, l := range d.s.borders {
			w.line(degrees(l))
		}
		w.WriteString("\"/>\n")
	}
	fmt.Fprintf(w, `<use xlink:href="#coast" stroke="%s" stroke-width="%s" stroke-linejoin="round" filter="url(#wobble)"/>`+"\n", p.ink, d.wu(0.2*u*gz))
}

// graticule writes the lines of longitude and latitude over the land.
func (d *atlasDraw) graticule(step float64) {
	pg, u := d.pg, d.pg.u
	var b strings.Builder
	for lon := math.Ceil(pg.west/step) * step; lon < pg.west+pg.spanLon-1e-6; lon += step {
		if x := pg.fx + (lon-pg.west)*pg.k; x > pg.fx+1e-6 {
			b.WriteString("M" + pt(x, pg.fy) + "V" + mm(pg.fy+pg.fh))
		}
	}
	south := pg.north - pg.spanLat
	for lat := math.Ceil(south/step) * step; lat < pg.north-1e-6; lat += step {
		if y := pg.fy + (pg.north-lat)*pg.k; y < pg.fy+pg.fh-1e-6 {
			b.WriteString("M" + pt(pg.fx, y) + "H" + mm(pg.fx+pg.fw))
		}
	}
	fmt.Fprintf(d.w, `<path id="graticule" fill="none" stroke="%s" stroke-opacity=".32" stroke-width="%s" stroke-dasharray="%s %s" d="%s"/>`+"\n",
		d.pal.ink, mm(0.1*u), mm(1.4*u), mm(0.7*u), b.String())
}

// marks writes the capitals and cities and keeps their room from the names.
func (d *atlasDraw) marks(towns []town) (capitalR, cityR float64) {
	u := d.pg.u * math.Min(d.pg.textScale, 1.5)
	capitalR, cityR = 0.62*u, 0.34*u
	w := d.w
	fmt.Fprintf(w, `<g id="towns" stroke="%s" stroke-width="%s">`+"\n", d.pal.ink, mm(0.17*u))
	for _, t := range towns {
		if t.capital {
			fmt.Fprintf(w, `<circle cx="%s" cy="%s" r="%s" fill="%s"/><circle cx="%s" cy="%s" r="%s" fill="%s" stroke="none"/>`+"\n",
				mm(t.x), mm(t.y), mm(capitalR), d.pal.land, mm(t.x), mm(t.y), mm(0.3*u), d.pal.border)
			d.place.take(box{t.x - capitalR, t.y - capitalR, t.x + capitalR, t.y + capitalR})
		} else {
			fmt.Fprintf(w, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`+"\n", mm(t.x), mm(t.y), mm(cityR), d.pal.ink)
			d.place.take(box{t.x - cityR, t.y - cityR, t.x + cityR, t.y + cityR})
		}
	}
	w.WriteString("</g>\n")
	return capitalR, cityR
}

// names places every name that fits, the most important first.
func (d *atlasDraw) names(towns []town, capitalR, cityR float64) {
	var b, defs strings.Builder
	d.areaLabels(&b, world.PlaceOcean, styleOcean, 0.9)
	d.countryLabels(&b)
	for _, t := range towns {
		if t.capital {
			d.townLabel(&b, t, capitalR)
		}
	}
	d.areaLabels(&b, world.PlaceSea, styleSea, 1.3)
	d.lineLabels(&b, &defs, world.PlaceRange, styleRange)
	d.areaLabels(&b, world.PlaceDesert, styleDesert, 1.5)
	for _, t := range towns {
		if !t.capital {
			d.townLabel(&b, t, cityR)
		}
	}
	d.areaLabels(&b, world.PlaceContinent, styleContinent, 0.6)
	d.areaLabels(&b, world.PlaceLake, styleLake, 2.2)
	d.areaLabels(&b, world.PlaceIsland, styleIsland, 2)
	d.lineLabels(&b, &defs, world.PlaceRiver, styleRiver)
	if defs.Len() > 0 {
		d.w.WriteString("<defs>\n" + defs.String() + "</defs>\n")
	}
	d.w.WriteString(`<g id="names">` + "\n" + b.String() + "</g>\n")
}

// compass draws a compass rose in the corner of the frame with the most sea.
func (d *atlasDraw) compass(smp *sampler) {
	pg, u := d.pg, d.pg.u
	R := math.Max(5*u, math.Min(15*u, 0.075*math.Min(pg.fw, pg.fh)))
	inset := 1.5 * R
	corners := [][2]float64{
		{pg.fx + pg.fw - inset, pg.fy + pg.fh - inset}, {pg.fx + inset, pg.fy + pg.fh - inset},
		{pg.fx + pg.fw - inset, pg.fy + inset}, {pg.fx + inset, pg.fy + inset},
	}
	best, bestSea := 0, -1
	for k, c := range corners {
		sea := 0
		for i := -2; i <= 2; i++ {
			for j := -2; j <= 2; j++ {
				if !smp.at(c[0]+float64(i)*R/2, c[1]+float64(j)*R/2).isLand() {
					sea++
				}
			}
		}
		if sea > bestSea {
			best, bestSea = k, sea
		}
	}
	cx, cy := corners[best][0], corners[best][1]
	ink, paper := d.pal.ink, d.pal.land
	var b strings.Builder
	fmt.Fprintf(&b, `<g id="compass" stroke="%s" stroke-width="%s" stroke-linejoin="round">`+"\n", ink, mm(0.14*u))
	fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" fill-opacity=".55"/><circle cx="%s" cy="%s" r="%s" fill="none"/>`+"\n",
		mm(cx), mm(cy), mm(0.66*R), paper, mm(cx), mm(cy), mm(0.58*R))
	point := func(angle, length float64) {
		sin, cos := math.Sincos(angle)
		tx, ty := cx+length*sin, cy-length*cos
		side := 0.17 * R
		s1, c1 := math.Sincos(angle - math.Pi/2)
		s2, c2 := math.Sincos(angle + math.Pi/2)
		ax, ay := cx+side*s1, cy-side*c1
		bx, by := cx+side*s2, cy-side*c2
		fmt.Fprintf(&b, `<path fill="%s" d="M%sL%sL%sZ"/><path fill="%s" d="M%sL%sL%sZ"/>`+"\n",
			paper, pt(cx, cy), pt(tx, ty), pt(ax, ay), ink, pt(cx, cy), pt(tx, ty), pt(bx, by))
	}
	for k := 0; k < 4; k++ {
		point(math.Pi/4+float64(k)*math.Pi/2, 0.62*R)
	}
	for k := 0; k < 4; k++ {
		point(float64(k)*math.Pi/2, R)
	}
	size := 0.3 * R
	fmt.Fprintf(&b, `<text class="key" x="%s" y="%s" font-size="%s" text-anchor="middle" font-weight="bold">N</text>`+"\n", mm(cx), mm(cy-R-0.25*size), mm(size))
	b.WriteString("</g>\n")
	d.w.WriteString(b.String())
}

// frame draws the neat line and the graduated border with its degrees.
func (d *atlasDraw) frame(step float64) {
	w, pg, u, p := d.w, d.pg, d.pg.u, d.pal
	bw := pg.band
	x0, y0, x1, y1 := pg.fx, pg.fy, pg.fx+pg.fw, pg.fy+pg.fh
	var dark strings.Builder
	sub := subStep(step)
	// Black and white marks along each edge, a sub step long.
	edge := func(lo, span float64, segment func(a, b float64)) {
		for v := math.Floor(lo/sub) * sub; v < lo+span-1e-9; v += sub {
			if int(math.Floor(v/sub+0.5))%2 != 0 {
				continue
			}
			segment(math.Max(v, lo)-lo, math.Min(v+sub, lo+span)-lo)
		}
	}
	edge(pg.west, pg.spanLon, func(a, b float64) {
		xa, xb := x0+a*pg.k, x0+b*pg.k
		dark.WriteString("M" + pt(xa, y0-bw) + "H" + mm(xb) + "V" + mm(y0) + "H" + mm(xa) + "Z")
		dark.WriteString("M" + pt(xa, y1) + "H" + mm(xb) + "V" + mm(y1+bw) + "H" + mm(xa) + "Z")
	})
	south := pg.north - pg.spanLat
	edge(south, pg.spanLat, func(a, b float64) {
		ya, yb := y1-a*pg.k, y1-b*pg.k
		dark.WriteString("M" + pt(x0-bw, yb) + "H" + mm(x0) + "V" + mm(ya) + "H" + mm(x0-bw) + "Z")
		dark.WriteString("M" + pt(x1, yb) + "H" + mm(x1+bw) + "V" + mm(ya) + "H" + mm(x1) + "Z")
	})
	// The corners.
	for _, c := range [][2]float64{{x0 - bw, y0 - bw}, {x1, y0 - bw}, {x0 - bw, y1}, {x1, y1}} {
		dark.WriteString("M" + pt(c[0], c[1]) + "h" + mm(bw) + "v" + mm(bw) + "h" + mm(-bw) + "Z")
	}
	fmt.Fprintf(w, `<g id="frame"><path fill="%s" d="%s"/>`, p.ink, dark.String())
	fmt.Fprintf(w, `<rect x="%s" y="%s" width="%s" height="%s" fill="none" stroke="%s" stroke-width="%s"/>`, mm(x0), mm(y0), mm(pg.fw), mm(pg.fh), p.ink, mm(0.22*u))
	fmt.Fprintf(w, `<rect x="%s" y="%s" width="%s" height="%s" fill="none" stroke="%s" stroke-width="%s"/>`, mm(x0-bw), mm(y0-bw), mm(pg.fw+2*bw), mm(pg.fh+2*bw), p.ink, mm(0.4*u))
	fmt.Fprintf(w, `<rect x="%s" y="%s" width="%s" height="%s" fill="none" stroke="%s" stroke-width="%s"/>`+"\n", mm(x0-bw-0.9*u), mm(y0-bw-0.9*u), mm(pg.fw+2*bw+1.8*u), mm(pg.fh+2*bw+1.8*u), p.ink, mm(0.14*u))
	// Degrees, wherever there is room for them.
	size := 1.75 * u
	var b strings.Builder
	lastX := math.Inf(-1)
	for lon := math.Ceil(pg.west/step) * step; lon <= pg.west+pg.spanLon+1e-6; lon += step {
		x := x0 + (lon-pg.west)*pg.k
		s := lonLabel(lon)
		if x-lastX < textWidth(s, size, 0, false)+2*u {
			continue
		}
		lastX = x
		fmt.Fprintf(&b, `<text class="deg" x="%s" y="%s" font-size="%s" text-anchor="middle">%s</text>`, mm(x), mm(y0-bw-1.2*u), mm(size), s)
		fmt.Fprintf(&b, `<text class="deg" x="%s" y="%s" font-size="%s" text-anchor="middle">%s</text>`+"\n", mm(x), mm(y1+bw+1.2*u+0.8*size), mm(size), s)
	}
	lastY := math.Inf(1)
	for lat := math.Ceil(south/step) * step; lat <= pg.north+1e-6; lat += step {
		y := y1 - (lat-south)*pg.k
		if lastY-y < 2*size {
			continue
		}
		lastY = y
		s := latLabel(lat)
		fmt.Fprintf(&b, `<text class="deg" x="%s" y="%s" font-size="%s" text-anchor="end">%s</text>`, mm(x0-bw-1.4*u), mm(y+0.35*size), mm(size), s)
		fmt.Fprintf(&b, `<text class="deg" x="%s" y="%s" font-size="%s">%s</text>`+"\n", mm(x1+bw+1.4*u), mm(y+0.35*size), mm(size), s)
	}
	w.WriteString(b.String() + "</g>\n")
}

// titleBlock writes the title over the map, with a flourish each side.
func (d *atlasDraw) titleBlock(subtitle string) {
	pg, u := d.pg, d.pg.u
	title := strings.ToUpper(d.title)
	size := pg.titleH * 0.42
	if wdt := textWidth(title, size, 0.12, true); wdt > 0.75*pg.fw {
		size *= 0.75 * pg.fw / wdt
	}
	cx := pg.fx + pg.fw/2
	base := pg.titleTop + pg.titleH*0.56
	fmt.Fprintf(d.w, `<g id="title"><text class="title" x="%s" y="%s" font-size="%s" text-anchor="middle">%s</text>`+"\n", mm(cx+0.06*size), mm(base), mm(size), esc(title))
	half := textWidth(title, size, 0.12, true)/2 + 2.5*u
	reach := math.Min(0.18*pg.fw, 30*u)
	y := base - 0.33*size
	dm := 0.7 * u
	var f strings.Builder
	for _, sgn := range []float64{-1, 1} {
		a := cx + sgn*half
		b := cx + sgn*(half+reach)
		f.WriteString("M" + pt(a, y) + "H" + mm(b))
		f.WriteString("M" + pt(a+sgn*reach*0.15, y-0.9*u) + "H" + mm(b-sgn*reach*0.25))
		f.WriteString("M" + pt(a+sgn*reach*0.15, y+0.9*u) + "H" + mm(b-sgn*reach*0.25))
		f.WriteString("M" + pt(b, y-dm) + "L" + pt(b+sgn*dm, y) + "L" + pt(b, y+dm) + "L" + pt(b-sgn*dm, y) + "Z")
	}
	fmt.Fprintf(d.w, `<path fill="%s" stroke="%s" stroke-width="%s" d="%s"/>`+"\n", d.pal.ink, d.pal.ink, mm(0.16*u), f.String())
	fmt.Fprintf(d.w, `<text class="sub" x="%s" y="%s" font-size="%s" text-anchor="middle">%s</text></g>`+"\n", mm(cx), mm(pg.titleTop+pg.titleH*0.86), mm(pg.titleH*0.15), esc(subtitle))
}

// scaleBar draws a bar in km at the middle latitude, with the scale as a
// fraction under it, from (x, y); it returns its width.
func (d *atlasDraw) scaleBar(x, y float64) float64 {
	pg, u, ink := d.pg, d.pg.u, d.pal.ink
	perKm := d.mmPerKm()
	km := niceBelow(math.Min(0.22*pg.fw, 70*u) / perKm)
	if km <= 0 {
		return 0
	}
	length := km * perKm
	h := 1.0 * u
	var b strings.Builder
	fmt.Fprintf(&b, `<g id="scale"><rect x="%s" y="%s" width="%s" height="%s" fill="%s" stroke="%s" stroke-width="%s"/>`, mm(x), mm(y), mm(length), mm(h), d.pal.land, ink, mm(0.14*u))
	for k := 0; k < 4; k += 2 {
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`, mm(x+float64(k)*length/4), mm(y), mm(length/4), mm(h), ink)
	}
	size := 1.7 * u
	for k, v := range []float64{0, km / 2, km} {
		s := strconv.FormatFloat(v, 'f', -1, 64)
		if k == 2 {
			s = thousands(int64(v)) + " km"
			if v != math.Trunc(v) {
				s = strconv.FormatFloat(v, 'f', -1, 64) + " km"
			}
		}
		fmt.Fprintf(&b, `<text class="key" x="%s" y="%s" font-size="%s" text-anchor="middle">%s</text>`, mm(x+float64(k)*length/2), mm(y+h+1.4*size), mm(size), s)
	}
	denom := 1e6 / perKm
	mag := math.Pow(10, math.Floor(math.Log10(denom))-2)
	fmt.Fprintf(&b, `<text class="sub" x="%s" y="%s" font-size="%s">Scale 1 : %s at %s</text></g>`+"\n",
		mm(x), mm(y+h+3*size), mm(size), thousands(int64(math.Round(denom/mag)*mag)), latLabel(math.Round(d.midLat())))
	d.w.WriteString(b.String())
	return math.Max(length+2*u, textWidth("Scale 1 : 00,000,000 at 00°N", size, 0, false))
}

// credit writes the seed and where the map came from, flush right.
func (d *atlasDraw) credit(x, y float64) float64 {
	size := 1.6 * d.pg.u
	l1 := "Seed: " + d.aw.Seed
	l2 := "Drawn by Atlas Engine · public domain"
	fmt.Fprintf(d.w, `<g id="credit"><text class="credit" x="%s" y="%s" font-size="%s" text-anchor="end">%s</text><text class="credit" x="%s" y="%s" font-size="%s" text-anchor="end">%s</text></g>`+"\n",
		mm(x), mm(y+size), mm(size), esc(l1), mm(x), mm(y+2.5*size), mm(size), esc(l2))
	return math.Max(textWidth(l1, size, 0, false), textWidth(l2, size, 0, false))
}

// keyItem is one entry of the key: a mark drawn in a slot, and its name.
type keyItem struct {
	name string
	draw func(b *strings.Builder, x, y, slot float64) // (x, y) the slot's middle
}

// key lays the entries out in up to two rows between left and right, each
// row centred, and leaves out from the end whatever does not fit.
func (d *atlasDraw) key(items []keyItem, left, right, y float64) {
	u := d.pg.u
	size := 1.75 * u
	slot := 4.4 * u
	var rows [][]int
	var rowW []float64
	widths := make([]float64, len(items))
	for i, it := range items {
		widths[i] = slot + 1.0*u + textWidth(it.name, size, 0, false) + 3*u
		if widths[i] > right-left {
			break
		}
		if len(rows) == 0 || rowW[len(rows)-1]+widths[i] > right-left {
			if len(rows) == 2 {
				break
			}
			rows = append(rows, nil)
			rowW = append(rowW, 0)
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], i)
		rowW[len(rows)-1] += widths[i]
	}
	var b strings.Builder
	b.WriteString(`<g id="key">`)
	for r, row := range rows {
		x := left + (right-left-rowW[r])/2
		ry := y + float64(r)*4.6*u
		for _, i := range row {
			items[i].draw(&b, x+slot/2, ry, slot)
			fmt.Fprintf(&b, `<text class="key" x="%s" y="%s" font-size="%s">%s</text>`, mm(x+slot+1.0*u), mm(ry+0.35*size), mm(size), esc(items[i].name))
			x += widths[i]
		}
	}
	b.WriteString("</g>\n")
	d.w.WriteString(b.String())
}

// handDrawnKey is the key of the parchment and ink pages.
func (d *atlasDraw) handDrawnKey() []keyItem {
	u, p := d.pg.u, d.pal
	items := []keyItem{
		{"Capital", func(b *strings.Builder, x, y, _ float64) {
			fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s" stroke="%s" stroke-width="%s"/><circle cx="%s" cy="%s" r="%s" fill="%s"/>`,
				mm(x), mm(y), mm(0.62*u), p.land, p.ink, mm(0.17*u), mm(x), mm(y), mm(0.3*u), p.border)
		}},
		{"Town", func(b *strings.Builder, x, y, _ float64) {
			fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, mm(x), mm(y), mm(0.34*u), p.ink)
		}},
		{"Border", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path d="M%sh%s" stroke="%s" stroke-width="%s" stroke-dasharray="%s %s %s %s"/>`, pt(x-s/2, y), mm(s), p.border, mm(0.3*u), mm(1.4*u), mm(0.45*u), mm(0.25*u), mm(0.45*u))
		}},
		{"Road", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path d="M%sh%s" stroke="%s" stroke-width="%s" stroke-linecap="round" stroke-dasharray="%s %s"/>`, pt(x-s/2, y), mm(s), p.road, mm(0.17*u), mm(0.02*u), mm(0.5*u))
		}},
		{"River", func(b *strings.Builder, x, y, s float64) {
			fmt.Fprintf(b, `<path d="M%sq%s %s" fill="none" stroke="%s" stroke-width="%s"/>`, pt(x-s/2, y+0.3*u), pt(s/2, -1.2*u), pt(s, 0), p.water, mm(0.25*u))
		}},
		{"Mountains", func(b *strings.Builder, x, y, s float64) {
			mountain(b, x, y+0.9*u, 0.8*s, 0.6*s, 0.02)
		}},
		{"Forest", func(b *strings.Builder, x, y, s float64) {
			broadleaf(b, "gt", x-0.22*s, y+0.9*u, 0.5*s)
			broadleaf(b, "gt", x+0.22*s, y+0.9*u, 0.55*s)
		}},
		{"Pine forest", func(b *strings.Builder, x, y, s float64) {
			pine(b, x-0.2*s, y+0.9*u, 0.6*s)
			pine(b, x+0.2*s, y+0.9*u, 0.65*s)
		}},
		{"Marsh", func(b *strings.Builder, x, y, s float64) { marsh(b, x, y+0.5*u, 0.6*s) }},
		{"Desert", func(b *strings.Builder, x, y, s float64) { dune(b, x, y+0.4*u, 0.7*s) }},
	}
	// A page of the past has no roads to explain.
	if len(d.aw.Countries.Roads) == 0 {
		items = slices.DeleteFunc(items, func(k keyItem) bool { return k.name == "Road" })
	}
	return items
}

// handDrawnPage writes the parchment or ink page.
func (d *atlasDraw) handDrawnPage() {
	w, pg, p := d.w, d.pg, d.pal
	sub := d.subtitle()
	d.header(sub)
	w.WriteString(d.css())
	d.defs()
	fmt.Fprintf(w, `<rect id="paper" width="%s" height="%s" fill="%s"/>`+"\n", mm(pg.W), mm(pg.H), p.paper)
	fmt.Fprintf(w, `<rect id="sea" x="%s" y="%s" width="%s" height="%s" fill="%s"/>`+"\n", mm(pg.fx), mm(pg.fy), mm(pg.fw), mm(pg.fh), p.sea)
	step := gridStep(math.Max(pg.spanLon, pg.spanLat*1.5))
	smp := &sampler{pg: pg, g: d.g, cls: d.cls, aw: d.aw}
	w.WriteString(`<g id="map" clip-path="url(#frame-clip)">` + "\n")
	d.worldGroup("ground", d.ground)
	d.graticule(step)
	w.WriteString(`<g id="marks" filter="url(#shake)">` + "\n")
	for _, gl := range smp.handDrawn(2.3 * pg.u * pg.glyphScale) {
		w.WriteString(gl.svg)
		w.WriteByte('\n')
	}
	w.WriteString("</g>\n")
	d.worldGroup("lines", d.lines)
	towns := d.towns()
	capR, cityR := d.marks(towns)
	d.names(towns, capR, cityR)
	w.WriteString("</g>\n")
	d.compass(smp)
	d.frame(step)
	d.titleBlock(sub)
	footY := pg.footTop + pg.footLabelSpace + 1.5*pg.u
	barW := d.scaleBar(pg.fx, footY)
	creditW := d.credit(pg.fx+pg.fw, footY)
	d.key(d.handDrawnKey(), pg.fx+barW+3*pg.u, pg.fx+pg.fw-creditW-3*pg.u, footY+0.5*pg.u)
	if p.grain {
		fmt.Fprintf(w, `<rect width="%s" height="%s" filter="url(#grain)" opacity=".38" style="pointer-events:none"/>`+"\n", mm(pg.W), mm(pg.H))
		fmt.Fprintf(w, `<rect width="%s" height="%s" fill="url(#rim)" style="pointer-events:none"/>`+"\n", mm(pg.W), mm(pg.H))
	}
	w.WriteString("</svg>\n")
}
