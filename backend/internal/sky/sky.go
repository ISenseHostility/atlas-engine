// Package sky is the night sky of a finished world: its stars, the same for
// everyone, and the figures each people sees in them and what it calls
// them. Peoples of one family of languages see the same figures and name
// them with words that are still alike; another family joins the same stars
// up otherwise. Nothing here is a stage of the pipeline: the sky is read
// off the world's seed and its cultures, and the same world always has the
// same.
package sky

import (
	"math"
	"math/rand/v2"
	"sort"

	"planet/internal/rng"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

// Star is one star of the sky.
type Star struct {
	ID int `json:"id"` // its place in Sky.Stars
	// RA is how far east it stands along the sky's equator from where the
	// world's own star stands at the northern spring equinox, 0 to 360°,
	// and Dec how far north of that equator, both in degrees.
	RA  float64 `json:"ra"`
	Dec float64 `json:"dec"`
	// Mag is how bright it is as astronomers count: lower is brighter, the
	// brightest about -1 and the faintest seen about 4.6.
	Mag float64 `json:"mag"`
	Hue string  `json:"hue"` // "#rrggbb"
}

// Named is a star a people has a name for.
type Named struct {
	Star    int    `json:"star"`
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
}

// Figure is a constellation: stars a people joins up and names.
type Figure struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"` // "the broken crown"
	// Stars are the ids of its stars and Lines the pairs of them joined.
	Stars []int    `json:"stars"`
	Lines [][2]int `json:"lines"`
	// RA and Dec are its middle, in degrees.
	RA  float64 `json:"ra"`
	Dec float64 `json:"dec"`
	// Road says the world's star passes through it in the course of a
	// year, and RoadLon where on that road its middle lies: degrees from
	// the spring equinox, the way the star goes.
	Road    bool    `json:"road"`
	RoadLon float64 `json:"roadLon"`
}

// Lore is the sky as one culture knows it.
type Lore struct {
	Culture int    `json:"culture"`
	People  string `json:"people"`
	Family  int    `json:"family"`
	// Figures are its constellations, those on the star's road first, in
	// the order the star passes through them.
	Figures []Figure `json:"figures"`
	// Pole is the star it steers by, the one that does not move; nil where
	// no bright star stands near the pole its people can see.
	Pole *Named `json:"pole"`
	// Bright are the brightest stars it has names for.
	Bright []Named `json:"bright"`
	// Band is what it calls the pale band of faint stars across the sky.
	Band        string `json:"band"`
	BandMeaning string `json:"bandMeaning"`
}

// Sky is the stars of a world and what its peoples make of them.
type Sky struct {
	Stars []Star `json:"stars"`
	// TiltDeg is how far the road of the world's star is tilted against
	// the sky's equator: the axial tilt.
	TiltDeg float64 `json:"tiltDeg"`
	// BandRA and BandDec are the pole of the band of faint stars.
	BandRA  float64 `json:"bandRa"`
	BandDec float64 `json:"bandDec"`
	Lore    []Lore  `json:"lore"`
}

// Of is the sky as a culture knows it, nil for a culture the world has not.
func (s *Sky) Of(culture int) *Lore {
	for i := range s.Lore {
		if s.Lore[i].Culture == culture {
			return &s.Lore[i]
		}
	}
	return nil
}

const (
	starCount  = 720
	faintest   = 4.6
	figureMag  = 4.0  // the faintest star a figure is drawn through
	figureSpan = 17.0 // degrees a figure reaches from the star it grew from
	roadSide   = 11.0 // degrees from the star's road a figure on it may lie
	poleSide   = 14.0 // degrees from the pole the star steered by may stand
	poleMag    = 3.6
	rad        = math.Pi / 180
)

type vec [3]float64

func unit(raDeg, decDeg float64) vec {
	ra, dec := raDeg*rad, decDeg*rad
	return vec{math.Cos(dec) * math.Cos(ra), math.Cos(dec) * math.Sin(ra), math.Sin(dec)}
}

func (a vec) dot(b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// apart is the angle between two directions, in degrees.
func apart(a, b vec) float64 { return math.Acos(math.Max(-1, math.Min(1, a.dot(b)))) / rad }

func raDec(v vec) (ra, dec float64) {
	ra = math.Atan2(v[1], v[0]) / rad
	if ra < 0 {
		ra += 360
	}
	return ra, math.Asin(math.Max(-1, math.Min(1, v[2]))) / rad
}

// road is where a direction lies beside the road of the world's star:
// along it from the spring equinox and off it to the north, in degrees.
func road(v vec, tiltDeg float64) (lon, off float64) {
	e := tiltDeg * rad
	y := v[1]*math.Cos(e) + v[2]*math.Sin(e)
	z := -v[1]*math.Sin(e) + v[2]*math.Cos(e)
	lon = math.Atan2(y, v[0]) / rad
	if lon < 0 {
		lon += 360
	}
	return lon, math.Asin(math.Max(-1, math.Min(1, z))) / rad
}

// onRoad is the direction of a point of the star's road, lon degrees along it.
func onRoad(lon, tiltDeg float64) vec {
	l, e := lon*rad, tiltDeg*rad
	return vec{math.Cos(l), math.Sin(l) * math.Cos(e), math.Sin(l) * math.Sin(e)}
}

var hues = []struct {
	hue    string
	weight float64
	descs  []string
}{
	{"#cfdcff", 0.16, []string{"blue", "cold", "bright"}},
	{"#ffffff", 0.3, []string{"white", "silver", "bright"}},
	{"#fff3d6", 0.26, []string{"golden", "warm", "great"}},
	{"#ffd6a0", 0.18, []string{"golden", "red", "old"}},
	{"#ffb088", 0.1, []string{"red", "warm", "old"}},
}

func round(v float64, digits int) float64 {
	k := math.Pow(10, float64(digits))
	return math.Round(v*k) / k
}

// stars scatters the stars: most evenly, a share of the faint ones along a
// band, as a galaxy seen from inside lies across the sky.
func stars(r *rand.Rand) (out []Star, bandPole vec) {
	anywhere := func() vec {
		z := 2*r.Float64() - 1
		a := 2 * math.Pi * r.Float64()
		s := math.Sqrt(1 - z*z)
		return vec{s * math.Cos(a), s * math.Sin(a), z}
	}
	bandPole = anywhere()
	// Two directions across the band's pole, to walk round the band by.
	u := vec{-bandPole[1], bandPole[0], 0}
	if n := math.Hypot(u[0], u[1]); n > 1e-6 {
		u = vec{u[0] / n, u[1] / n, 0}
	} else {
		u = vec{1, 0, 0}
	}
	w := vec{bandPole[1]*u[2] - bandPole[2]*u[1], bandPole[2]*u[0] - bandPole[0]*u[2], bandPole[0]*u[1] - bandPole[1]*u[0]}
	for i := 0; i < starCount; i++ {
		// Ten times as many stars for every two steps fainter.
		mag := math.Max(-1.2, faintest+2*math.Log10(1-r.Float64()))
		v := anywhere()
		if mag > 3 && r.Float64() < 0.4 {
			a := 2 * math.Pi * r.Float64()
			off := 7 * rad * r.NormFloat64()
			v = vec{}
			for k := range v {
				v[k] = math.Cos(off)*(math.Cos(a)*u[k]+math.Sin(a)*w[k]) + math.Sin(off)*bandPole[k]
			}
		}
		ra, dec := raDec(v)
		pick, hue := r.Float64(), hues[len(hues)-1].hue
		for _, h := range hues {
			if pick -= h.weight; pick < 0 {
				hue = h.hue
				break
			}
		}
		out = append(out, Star{RA: round(ra, 2), Dec: round(dec, 2), Mag: round(mag, 2), Hue: hue})
	}
	// The brightest first, so a reader may stop early.
	sort.SliceStable(out, func(a, b int) bool { return out[a].Mag < out[b].Mag })
	for i := range out {
		out[i].ID = i
	}
	return out, bandPole
}

// What a figure in the sky may be, in the words every language has, and
// what it may be like.
var (
	figureNouns = []string{"crown", "gate", "bridge", "fire", "river", "mountain", "island", "ford", "home", "fort",
		"wood", "spring", "falls", "rock", "hill", "lake", "field", "haven", "pass", "mouth", "town", "market", "sea"}
	figureDescs = []string{"black", "white", "red", "green", "blue", "golden", "grey", "silver", "great", "little",
		"old", "new", "high", "deep", "long", "cold", "warm", "dry", "bitter", "stone", "iron", "storm", "still", "far",
		"holy", "broken", "twin", "misty", "wild", "bright"}
	bandNouns = []string{"river", "bridge", "pass", "ford", "falls", "sea"}
	bandDescs = []string{"silver", "white", "misty", "long", "great", "holy", "pale"}
	poleNouns = []string{"rock", "home", "gate", "crown", "fort", "haven"}
	poleDescs = []string{"still", "holy", "far", "high", "old", "cold"}
	starNouns = []string{"fire", "spring", "rock", "home", "crown"}
)

// shape is a figure before a people has named it.
type shape struct {
	stars      []int
	lines      [][2]int
	desc, noun string
	mid        vec
	onRoad     bool
	roadLon    float64
}

// figures joins the stars a family's homeland can see into figures, and
// says in the words every language has what each is taken for.
func figures(st []Star, dirs []vec, latDeg, tiltDeg float64, r *rand.Rand) []shape {
	var seen []int
	for i, s := range st {
		// It climbs at least a hand's breadth over the horizon there.
		if s.Mag <= figureMag && 90-math.Abs(latDeg-s.Dec) >= 12 {
			seen = append(seen, i)
		}
	}
	// The bright ones first, give or take; those on the star's road before the rest.
	weight := make(map[int]float64, len(seen))
	for _, i := range seen {
		weight[i] = st[i].Mag + 0.7*r.NormFloat64()
		if _, off := road(dirs[i], tiltDeg); math.Abs(off) < 7 {
			weight[i] -= 2.5
		}
	}
	order := append([]int(nil), seen...)
	sort.SliceStable(order, func(a, b int) bool { return weight[order[a]] < weight[order[b]] })
	used := map[int]bool{}
	taken := map[string]bool{}
	want := 11 + r.IntN(6)
	var out []shape
	for _, seed := range order {
		if len(out) >= want {
			break
		}
		if used[seed] {
			continue
		}
		type near struct {
			star int
			deg  float64
		}
		var around []near
		for _, i := range seen {
			if i != seed && !used[i] {
				if d := apart(dirs[seed], dirs[i]); d <= figureSpan {
					around = append(around, near{i, d})
				}
			}
		}
		if len(around) < 2 {
			continue
		}
		sort.Slice(around, func(a, b int) bool { return around[a].deg < around[b].deg })
		n := min(len(around), 2+r.IntN(5))
		sh := shape{stars: []int{seed}}
		for _, a := range around[:n] {
			sh.stars = append(sh.stars, a.star)
		}
		for _, i := range sh.stars {
			used[i] = true
		}
		// Joined the shortest way: each star to the nearest already joined.
		in := map[int]bool{sh.stars[0]: true}
		for len(in) < len(sh.stars) {
			best, from, to := math.Inf(1), -1, -1
			for a := range in {
				for _, b := range sh.stars {
					if !in[b] {
						if d := apart(dirs[a], dirs[b]); d < best || (d == best && (a < from || (a == from && b < to))) {
							best, from, to = d, a, b
						}
					}
				}
			}
			in[to] = true
			sh.lines = append(sh.lines, [2]int{from, to})
		}
		if len(sh.stars) >= 5 && r.Float64() < 0.35 {
			// A closed figure: its two ends joined as well.
			a, b := sh.stars[len(sh.stars)-1], sh.stars[1]
			joined := false
			for _, l := range sh.lines {
				if (l[0] == a && l[1] == b) || (l[0] == b && l[1] == a) {
					joined = true
				}
			}
			if !joined {
				sh.lines = append(sh.lines, [2]int{a, b})
			}
		}
		for _, i := range sh.stars {
			for k := range sh.mid {
				sh.mid[k] += dirs[i][k]
			}
		}
		if n := math.Sqrt(sh.mid.dot(sh.mid)); n > 0 {
			sh.mid = vec{sh.mid[0] / n, sh.mid[1] / n, sh.mid[2] / n}
		}
		lon, off := road(sh.mid, tiltDeg)
		sh.onRoad, sh.roadLon = math.Abs(off) <= roadSide, lon
		for try := 0; try < 40; try++ {
			sh.desc, sh.noun = figureDescs[r.IntN(len(figureDescs))], figureNouns[r.IntN(len(figureNouns))]
			if !taken[sh.desc+" "+sh.noun] {
				break
			}
		}
		taken[sh.desc+" "+sh.noun] = true
		out = append(out, sh)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].onRoad != out[b].onRoad {
			return out[a].onRoad
		}
		if out[a].onRoad {
			return out[a].roadLon < out[b].roadLon
		}
		return false
	})
	return out
}

// Build is the sky of a world: its stars, and for every culture the
// figures it sees and their names in its language.
func Build(seed uint64, tiltDeg float64, co *world.Countries) *Sky {
	r := rand.New(rand.NewPCG(seed, uint64(rng.Derive(seed, "sky"))))
	st, bandPole := stars(r)
	out := &Sky{Stars: st, TiltDeg: tiltDeg, Lore: []Lore{}}
	out.BandRA, out.BandDec = raDec(bandPole)
	out.BandRA, out.BandDec = round(out.BandRA, 2), round(out.BandDec, 2)
	if co == nil || len(co.Cultures) == 0 {
		return out
	}
	dirs := make([]vec, len(st))
	for i, s := range st {
		dirs[i] = unit(s.RA, s.Dec)
	}
	// What a family sees, and how it speaks of the band, the pole and the
	// bright stars: the same for all its peoples.
	type lore struct {
		shapes             []shape
		bandDesc, bandNoun string
		poleDesc, poleNoun string
		starNoun           string
		brightPick         int
	}
	families := map[int]*lore{}
	familyOf := func(c world.CultureInfo) *lore {
		if f, ok := families[c.Family]; ok {
			return f
		}
		lat := c.Lat
		for _, f := range co.Families {
			if f.ID == c.Family && f.Homeland >= 1 && f.Homeland <= len(co.Cultures) {
				lat = co.Cultures[f.Homeland-1].Lat
			}
		}
		fr := rand.New(rand.NewPCG(seed, uint64(rng.Derive(seed, "sky-family"))+uint64(c.Family)))
		f := &lore{shapes: figures(st, dirs, lat, tiltDeg, fr)}
		f.bandDesc, f.bandNoun = bandDescs[fr.IntN(len(bandDescs))], bandNouns[fr.IntN(len(bandNouns))]
		f.poleDesc, f.poleNoun = poleDescs[fr.IntN(len(poleDescs))], poleNouns[fr.IntN(len(poleNouns))]
		f.starNoun = starNouns[fr.IntN(len(starNouns))]
		f.brightPick = fr.IntN(3)
		families[c.Family] = f
		return f
	}
	for _, c := range co.Cultures {
		f := familyOf(c)
		l := Lore{Culture: c.ID, People: c.Name, Family: c.Family, Figures: []Figure{}, Bright: []Named{}}
		var say *countries.Speaker
		if c.ID >= 1 && c.ID <= len(co.Languages) {
			say = countries.NewSpeaker(co.Languages[c.ID-1])
		}
		name := func(desc, noun string) (string, string) {
			meaning := "the " + desc + " " + noun
			if say != nil {
				if n, ok := say.Compound(desc, noun); ok {
					return n, meaning
				}
			}
			// A people whose words are not known is told of in plain words.
			return "The " + title(desc) + " " + title(noun), meaning
		}
		used := map[string]bool{}
		for _, sh := range f.shapes {
			fig := Figure{Stars: sh.stars, Lines: sh.lines, Road: sh.onRoad}
			fig.Name, fig.Meaning = name(sh.desc, sh.noun)
			if used[fig.Name] {
				continue
			}
			used[fig.Name] = true
			fig.RA, fig.Dec = raDec(sh.mid)
			fig.RA, fig.Dec = round(fig.RA, 2), round(fig.Dec, 2)
			if sh.onRoad {
				fig.RoadLon = round(sh.roadLon, 1)
			}
			l.Figures = append(l.Figures, fig)
		}
		bandDesc := f.bandDesc
		if bandDesc == "pale" {
			bandDesc = "white" // no language has a word of its own for pale
		}
		l.Band, l.BandMeaning = name(bandDesc, f.bandNoun)
		// The star it steers by: the brightest near the pole it can see.
		pole := vec{0, 0, 1}
		if c.Lat < 0 {
			pole = vec{0, 0, -1}
		}
		for i, s := range st {
			if s.Mag <= poleMag && apart(dirs[i], pole) <= poleSide {
				n, m := name(f.poleDesc, f.poleNoun)
				l.Pole = &Named{Star: i, Name: n, Meaning: m}
				used[n] = true
				break
			}
		}
		// And the brightest it sees, each after its colour.
		for i, s := range st {
			if len(l.Bright) >= 6 || s.Mag > 1.6 {
				break
			}
			if 90-math.Abs(c.Lat-s.Dec) < 12 || (l.Pole != nil && l.Pole.Star == i) {
				continue
			}
			for _, h := range hues {
				if h.hue != s.Hue {
					continue
				}
				for k := range h.descs {
					n, m := name(h.descs[(k+f.brightPick)%len(h.descs)], f.starNoun)
					if !used[n] {
						used[n] = true
						l.Bright = append(l.Bright, Named{Star: i, Name: n, Meaning: m})
						break
					}
				}
			}
		}
		out.Lore = append(out.Lore, l)
	}
	return out
}

func title(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}
