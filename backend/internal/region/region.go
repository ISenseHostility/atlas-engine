package region

import (
	"context"
	"fmt"
	"math"
	"sync"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/hydro"
	"planet/internal/noise"
	"planet/internal/par"
	"planet/internal/rng"
	"planet/internal/stages/biomes"
	"planet/internal/world"
)

// World is the finished planet a region is cut from. Countries may be nil
// for a world drawn without them.
type World struct {
	MasterSeed uint64
	RadiusKm   float64
	Erosion    *world.Erosion
	Climate    *world.Climate
	Hydrology  *world.Hydrology
	Biomes     *world.Biomes
	Table      *biomes.Table
	Countries  *world.Countries
	// Trade tells how well off each town is; nil when not worked out.
	Trade *world.Trade
	// History and Chronicle tell what the land has been through: when each
	// town was founded, the towns that are gone, and who speaks what. nil
	// for a world whose history is not written.
	History   *world.History
	Chronicle *world.Chronicle
	// Faiths tells what the people of each town hold to; nil when not
	// worked out.
	Faiths *world.Faiths
	// Races is the key of the race of each culture, by culture id - 1; nil
	// in a world of humans. A people builds and farms after its kind.
	Races []string
}

// Region is one square of the planet worked out on a fine raster. Fields are
// row-major, Size × Size, x east and y south.
type Region struct {
	*Frame
	// WorldKm is the spacing of the world's grid this region refines.
	WorldKm float64

	Height  []float32 // m against sea level: the ground, also under water
	Surface []float32 // m against sea level: the ground, or a lake's water
	Ocean   []uint8   // 1 = sea
	Lake    []uint8   // 1 = lake
	// Climate, corrected for the finer heights. °C and mm per year.
	TempMean, TempWarm, TempCold []float32
	Precip                       []float32
	Ice                          []float32 // m of ice sheet, the world's
	Discharge                    []float32 // m³/s
	Biome                        []uint8
	BiomeTable                   []world.BiomeDef
	// The world's countries, cultures and people, read off its grid; nil
	// without countries. Ids as in the world's country and culture layers.
	Country, Culture []uint8
	Density          []float32

	Rivers []River
	Towns  []Town
	Roads  []Line
	Lanes  []Line
	Sights []Sight
	Labels []Label
	// Ruins are the places the history left empty: lost towns, the courts
	// of fallen states, what a disaster left. Empty without a history.
	Ruins []Ruin
	// What the region is furnished with (furnish.go): villages, the fields
	// around every settlement (1 = farmland), the tracks from the villages
	// to the towns and roads, and the bridges over the rivers. Empty for a
	// world without countries.
	Villages []Village
	Farm     []uint8
	Tracks   []Line
	Bridges  []Bridge
	Stats    Stats

	countries *world.Countries
	history   *world.History
	chronicle *world.Chronicle
	seed      uint64 // the world's master seed: a town's plan is drawn from it
	mu        sync.Mutex
	pictures  map[string][]byte
}

// River is a river of the region: x, y in raster pixels and the discharge
// in m³/s at every vertex.
type River struct {
	Points [][3]float32 `json:"points"`
}

// Line is a road or a sea lane, in raster pixels.
type Line [][2]float32

// Town is a capital or a city of the world that lies in the region.
type Town struct {
	Name       string  `json:"name"`
	Country    string  `json:"country,omitempty"`
	Capital    bool    `json:"capital,omitempty"`
	Port       bool    `json:"port,omitempty"`
	Population float64 `json:"population"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	// Wealth is the town's wealth index, 100 for the world's mean; 0 when
	// the trade is not worked out.
	Wealth float64 `json:"wealth,omitempty"`
	// Site is the town's number as the route finder counts them: the
	// capitals in table order, then the cities.
	Site int `json:"site"`
	// What the chronicle knows of it: when it was founded, whether it stood
	// when the history begins, the most people it ever held and when, and
	// its past in a few sentences. All zero without a history.
	FoundedYearsAgo int     `json:"foundedYearsAgo,omitempty"`
	Ancient         bool    `json:"ancient,omitempty"`
	PeakPeople      float64 `json:"peakPeople,omitempty"`
	PeakYearsAgo    int     `json:"peakYearsAgo,omitempty"`
	Past            string  `json:"past,omitempty"`

	// The country and the culture of its ground, by id; and its province in
	// the history, -1 for none.
	country, culture, province int
	// firstPeople is how many lived in it in the first era it stood.
	firstPeople float64
	// The ground its plan is laid out on, read off the world's grid; and the
	// people other than its own with the most land around it, with their
	// share of that land, 0 for none.
	ground        setting
	strangers     int
	strangerShare float64
	// folk is the culture of the town's own people, known without a history
	// too, and race the key of their race, "" in a world of humans.
	folk int
	race string
	// good is the good its market deals most in, faith the faith its people
	// hold with the others of its country after it, and ruler who rules the
	// country from it; each "" where the world does not say.
	good, faith, ruler string
	otherFaiths        []string
}

// Ruin is a place people once lived and left, as the chronicle tells it.
type Ruin struct {
	// Kind is "town" for a lost town, "mine" for a mining town whose mine
	// gave out, "seat" for the court of a fallen state, "disaster" for what
	// a calamity left.
	Kind string `json:"kind"`
	Name string `json:"name"`
	Note string `json:"note"`
	// YearsAgo is when it was left, and People the most a lost town held.
	YearsAgo int     `json:"yearsAgo"`
	People   float64 `json:"people,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// Sight is a notable place: one of the world's, or one only this region's
// finer raster finds (Fine).
type Sight struct {
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	Note string  `json:"note"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Fine bool    `json:"fine,omitempty"`
	// Major marks the first of its kind, shown from furthest out.
	Major bool `json:"major,omitempty"`
}

// Label is a name written on the region: a country, a sea, a range.
type Label struct {
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// Stats are the region's figures.
type Stats struct {
	LandPct    float64 `json:"landPct"`
	Highest    float64 `json:"highest"` // m above sea
	HighestX   float64 `json:"highestX"`
	HighestY   float64 `json:"highestY"`
	Deepest    float64 `json:"deepest"` // m below sea, 0 without sea
	Lakes      int     `json:"lakes"`
	Islands    int     `json:"islands"` // wholly inside the region
	RiverKm    float64 `json:"riverKm"`
	FineSights int     `json:"fineSights"`
	// Finer is how many pixels run along one cell of the world's grid.
	Finer float64 `json:"finer"`
	// WorldLandPct is the land share the world's own map gives this square.
	WorldLandPct float64 `json:"worldLandPct"`
	// What the region is furnished with: villages, km² of fields, bridges.
	Villages int     `json:"villages"`
	FarmKm2  float64 `json:"farmKm2"`
	// WoodKeptKm2 is the forest left standing where another people would
	// have cleared fields: elves and fauns do not fell the wood they live in.
	WoodKeptKm2 float64 `json:"woodKeptKm2,omitempty"`
	Bridges     int     `json:"bridges"`
	// Ruins is how many places the history left empty here.
	Ruins int `json:"ruins"`
	// BiomePct is the share of the region each biome covers, by biome id.
	BiomePct map[int]float64 `json:"biomePct"`
}

// HasHistory reports whether the region was cut from a world whose history
// and chronicle are written: its towns then know their past, and its ruins
// are placed.
func (r *Region) HasHistory() bool { return r.chronicle != nil }

// SizeBytes is about what the region holds in memory.
func (r *Region) SizeBytes() int64 {
	n := int64(r.Size * r.Size)
	b := n * (4*9 + 6)
	r.mu.Lock()
	for _, p := range r.pictures {
		b += int64(len(p))
	}
	r.mu.Unlock()
	for _, rv := range r.Rivers {
		b += int64(len(rv.Points)) * 12
	}
	return b
}

const (
	lapse        = 0.0065 // °C per m
	secondsYear  = 31557600.0
	iterations   = 20
	streamK      = 0.03 // implicit stream-power rate per iteration at 1 m³/s
	streamM      = 0.5
	minGrade     = 0.3 // m/km a river keeps falling
	talusDeg     = 38.0
	floodEps     = 1e-3
	flatPx       = 40.0 // pixels across the widest corridors water winds along on a flat
	lakeDepth    = 1.0  // m of standing water that makes a lake
	lakeMinPx    = 4
	tarnDepth    = 6     // m a tarn may lie deeper than the world's basin, where summers are cold
	siltRate     = 0.5   // share of a hollow beyond the world's basin filled each iteration
	shoreSlack   = 3     // m a hollow in the world's basin may lie deeper, so a lake's shore keeps its detail
	iceCover     = 50    // m of ice sheet under which no lake or river shows
	riverShare   = 0.025 // of the land pixels drawn as river, at most
	riverMinFlow = 0.5   // m³/s
)

// Build works a region out. progress may be nil.
func Build(ctx context.Context, w World, req Request, progress func(float64, string)) (*Region, error) {
	if progress == nil {
		progress = func(float64, string) {}
	}
	er, cl, hy, bi := w.Erosion, w.Climate, w.Hydrology, w.Biomes
	if er == nil || cl == nil || hy == nil || bi == nil || w.Table == nil {
		return nil, fmt.Errorf("region: the world is not finished")
	}
	req = req.Normalize(w.RadiusKm)
	f := NewFrame(req, w.RadiusKm)
	g := f.graph()
	wd, n := f.Size, f.Size*f.Size
	gw := grid.Get(er.Level)
	r := &Region{Frame: f, WorldKm: gw.SpacingKm(w.RadiusKm), BiomeTable: bi.Table, countries: w.Countries, history: w.History, chronicle: w.Chronicle, seed: w.MasterSeed, pictures: map[string][]byte{}}
	r.Stats.Finer = r.WorldKm / f.KmPerPixel
	sea := er.SeaLevel
	progress(0.02, "reading the world")

	// ---- the world, read at every pixel ------------------------------------
	s := newSampler(g)
	lin := s.scalar(er.Level, er.Elevation)
	// How much of each pixel the world has as ocean, and as lake: a basin
	// below sea level the ocean does not reach is land on the world's map.
	worldSea, worldLake := s.scalar(er.Level, cover(er.Ocean)), s.scalar(hy.Level, cover(hy.Lake))
	worldLand := 0
	for i := range lin {
		lin[i] -= sea
		if worldSea[i] < 0.5 {
			worldLand++
		}
	}
	r.Stats.WorldLandPct = 100 * float64(worldLand) / float64(n)
	// Half a world cell of blur takes the facets of its triangles away.
	sigma := 0.5 * r.WorldKm / f.KmPerPixel
	coarse := blur(lin, wd, sigma)
	// Near sea level the blur would wash a shallow sea or a low island out
	// of the map, so there the world's own coastline is kept.
	for i, v := range lin {
		k := float32(math.Exp(-math.Abs(float64(v)) / 150))
		coarse[i] += k * (v - coarse[i])
	}
	tA, tB := s.scalar(cl.Level, cl.TempA), s.scalar(cl.Level, cl.TempB)
	tWarm, tCold := s.scalar(cl.Level, cl.TempWarm), s.scalar(cl.Level, cl.TempCold)
	pA, pB := s.scalar(cl.Level, cl.PrecipA), s.scalar(cl.Level, cl.PrecipB)
	if len(cl.Ice) > 0 {
		r.Ice = s.scalar(cl.Level, cl.Ice)
	} else {
		r.Ice = make([]float32, n)
	}
	// The wind of the wetter half-year brings the rain up the slopes.
	windE, windN := s.scalar(cl.Level, cl.WindA[0]), s.scalar(cl.Level, cl.WindA[1])
	windBE, windBN := s.scalar(cl.Level, cl.WindB[0]), s.scalar(cl.Level, cl.WindB[1])
	for i := range windE {
		if pB[i] > pA[i] {
			windE[i], windN[i] = windBE[i], windBN[i]
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.1, "adding the detail")

	// ---- detail under the world's grid -------------------------------------
	h := make([]float64, n)
	detail(g, w, r, coarse, h)
	h0 := append([]float64(nil), h...)

	// ---- the sea -------------------------------------------------------------
	ocean := seaMask(h, lin, worldSea, wd)
	edge := make([]uint8, n)
	for i := 0; i < n; i++ {
		x, y := i%wd, i/wd
		if ocean[i] != 0 || x == 0 || y == 0 || x == wd-1 || y == wd-1 {
			edge[i] = 1
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// ---- rivers wear the detail in -----------------------------------------
	area := make([]float64, n) // m²
	for i := range area {
		area[i] = float64(g.Area[i]) * w.RadiusKm * w.RadiusKm * 1e6
	}
	runoff := make([]float64, n) // m³/s made on each pixel
	for i := range runoff {
		if ocean[i] == 0 {
			runoff[i] = hydro.Runoff(float64(pA[i]+pB[i]), 0.5*float64(tA[i]+tB[i])) / 1000 * area[i] / secondsYear
		}
	}
	inflow := riversIn(f, gw, hy, er.Ocean, ocean, wd)
	// The world's own hollows: how deep each pixel lies under the spill point
	// of the interpolated surface. A hollow the detail digs deeper than that
	// fills up, so lakes stand where the world has a basin.
	cs := make([]float64, n)
	for i, v := range coarse {
		cs[i] = float64(v)
	}
	flats := hydro.FlatSteps(g, rng.Derive(w.MasterSeed, "region-flats"), flatPx)
	cf := hydro.NewFlooder(g, edge, flats).Flood(cs, floodEps)
	basin := make([]float64, n)
	dry := make([]bool, n) // in a basin of the world's that holds no lake
	for i := range basin {
		basin[i] = cf.Filled[i] - cs[i]
		dry[i] = basin[i] > 0.5 && worldLake[i] == 0
		// Some slack: a lake in the world's basin keeps a ragged shore, and
		// ground with cold summers, which the ice scoured, keeps its tarns.
		slack := 0.0
		if basin[i] > 0.5 {
			slack = shoreSlack
		}
		slack = math.Max(slack, tarnDepth*smoothstep(11, 5, float64(tWarm[i])))
		basin[i] += slack
	}
	erode(ctx, g, f, h, h0, ocean, edge, basin, runoff, inflow, sigma, w.RadiusKm, flats, progress)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.75, "finding the lakes and rivers")

	// ---- water ---------------------------------------------------------------
	ocean = seaMask(h, lin, worldSea, wd)
	for i := 0; i < n; i++ {
		x, y := i%wd, i/wd
		edge[i] = 0
		if ocean[i] != 0 || x == 0 || y == 0 || x == wd-1 || y == wd-1 {
			edge[i] = 1
		}
	}
	flooder := hydro.NewFlooder(g, edge, flats)
	// What is left of every hollow past its slack fills in.
	fillHollows(flooder.Flood(h, floodEps), h, basin, edge, 1)
	fl := flooder.Flood(h, floodEps)
	lake := make([]uint8, n)
	wet := make([]bool, n)
	for i := range wet {
		// A dry basin of the world's stays dry: its climate cannot fill it.
		wet[i] = edge[i] == 0 && fl.Filled[i]-h[i] > lakeDepth && r.Ice[i] < iceCover && !dry[i]
	}
	label, sizes := parts(wet, wd)
	for i, l := range label {
		if l == 0 {
			continue
		}
		if sizes[l] < lakeMinPx {
			h[i] = fl.Filled[i] // a puddle: filled in
		} else {
			lake[i] = 1
		}
	}
	// Climate on the finished ground, then the water it makes.
	r.Height, r.Surface = make([]float32, n), make([]float32, n)
	for i := range h {
		r.Height[i] = float32(h[i])
		r.Surface[i] = float32(h[i])
		if lake[i] != 0 {
			r.Surface[i] = float32(fl.Filled[i])
		}
	}
	r.Ocean, r.Lake = ocean, lake
	climate(g, r, coarse, tA, tB, tWarm, tCold, pA, pB, windE, windN)
	for i := range runoff {
		runoff[i] = 0
		if ocean[i] == 0 {
			runoff[i] = hydro.Runoff(float64(r.Precip[i]), float64(r.TempMean[i])) / 1000 * area[i] / secondsYear
		}
	}
	rec := hydro.Receivers(g, fl, edge)
	q := make([]float64, n)
	for i := range q {
		q[i] = runoff[i] + inflow[i]
	}
	for k := len(fl.Order) - 1; k >= 0; k-- {
		i := fl.Order[k]
		if t := rec[i]; t >= 0 {
			q[t] += q[i]
		}
	}
	r.Discharge = make([]float32, n)
	for i, v := range q {
		r.Discharge[i] = float32(v)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress(0.85, "classifying the ground")

	// ---- biomes, at the world's slope scale ----------------------------------
	r.Biome = make([]uint8, n)
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			slope := 0.0
			if ocean[i] == 0 {
				slope = g.Gradient(coarse, i).Len() / w.RadiusKm
			}
			half := 0.5 * float64(r.Precip[i]) / math.Max(float64(pA[i]+pB[i]), 1e-6)
			r.Biome[i] = w.Table.Classify(biomes.Place{
				Ocean: ocean[i] != 0, Lake: lake[i] != 0, Height: h[i],
				TWarm: float64(r.TempWarm[i]), TCold: float64(r.TempCold[i]),
				TSummer: float64(tA[i]) + float64(r.TempMean[i]) - 0.5*float64(tA[i]+tB[i]),
				TWinter: float64(tB[i]) + float64(r.TempMean[i]) - 0.5*float64(tA[i]+tB[i]),
				PSummer: float64(pA[i]) * 2 * half, PWinter: float64(pB[i]) * 2 * half,
				Slope: slope, Discharge: q[i], Ice: float64(r.Ice[i]),
			})
		}
	})

	// ---- the world's people, read off its grid --------------------------------
	if c := w.Countries; c != nil && len(c.Country) > 0 {
		r.Country = s.category(c.Level, c.Country, ocean, lake, world.CountryWater, world.CountryUnclaimed)
		if len(c.Culture) == len(c.Country) {
			r.Culture = s.category(c.Level, c.Culture, ocean, lake, world.CultureWater, world.CultureNone)
		}
		if len(c.Density) == len(c.Country) {
			r.Density = s.scalar(c.Level, c.Density)
			for i := range r.Density {
				if ocean[i] != 0 || lake[i] != 0 {
					r.Density[i] = 0
				}
			}
		}
	}

	progress(0.9, "tracing rivers and finding sights")
	r.Rivers = traceRivers(g, r, rec, q, ocean, lake, edge)
	r.figures(g, q)
	r.findSights(g, w, rec, q)
	r.placeWorld(w)
	progress(0.96, "furnishing the land")
	r.furnish(w, q)
	progress(1, "done")
	return r, ctx.Err()
}

// sampler reads world fields at every pixel: each pixel's enclosing triangle
// and weights, per grid level, worked out once.
type sampler struct {
	g    *grid.Grid
	mu   sync.Mutex
	vert map[int][][3]int32
	wt   map[int][][3]float32
}

func newSampler(g *grid.Grid) *sampler {
	return &sampler{g: g, vert: map[int][][3]int32{}, wt: map[int][][3]float32{}}
}

func (s *sampler) locate(level int) ([][3]int32, [][3]float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.vert[level]; ok {
		return v, s.wt[level]
	}
	gw := grid.Get(level)
	vert := make([][3]int32, s.g.N)
	wt := make([][3]float32, s.g.N)
	par.For(s.g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			t, w := gw.Locate(s.g.Pos[i])
			vert[i] = gw.Tris[t]
			wt[i] = [3]float32{float32(w[0]), float32(w[1]), float32(w[2])}
		}
	})
	s.vert[level], s.wt[level] = vert, wt
	return vert, wt
}

func (s *sampler) scalar(level int, f []float32) []float32 {
	vert, wt := s.locate(level)
	out := make([]float32, s.g.N)
	par.For(s.g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			v, w := vert[i], wt[i]
			out[i] = f[v[0]]*w[0] + f[v[1]]*w[1] + f[v[2]]*w[2]
		}
	})
	return out
}

// category reads an id layer: the id carrying the most weight among the
// triangle's corners. Water on the fine raster is water; land the world
// thought sea takes the heaviest land id around it, or none.
func (s *sampler) category(level int, ids []uint8, ocean, lake []uint8, water, none uint8) []uint8 {
	vert, wt := s.locate(level)
	out := make([]uint8, s.g.N)
	par.For(s.g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if ocean[i] != 0 || lake[i] != 0 {
				out[i] = water
				continue
			}
			v, w := vert[i], wt[i]
			best, most := none, float32(-1)
			for k := 0; k < 3; k++ {
				id := ids[v[k]]
				if id == water {
					continue
				}
				sum := w[k]
				for j := 0; j < 3; j++ {
					if j != k && ids[v[j]] == id {
						sum += w[j]
					}
				}
				if sum > most {
					best, most = id, sum
				}
			}
			out[i] = best
		}
	})
	return out
}

// detail adds the relief under the world's grid to the interpolated heights:
// warped fBm on lowland and coast, ridged noise in the mountains. The noise
// lives on the sphere, so two regions that overlap agree where they do.
func detail(g *grid.Grid, w World, r *Region, coarse []float32, h []float64) {
	seed := rng.Derive(w.MasterSeed, "region-detail")
	fbm, ridge, warp := noise.New(seed), noise.New(seed+1), noise.New(seed+2)
	// From a little over a world cell down to about two pixels.
	top := 1.2 * r.WorldKm
	f0 := w.RadiusKm / top
	oct := int(math.Ceil(math.Log2(top / (2.2 * r.KmPerPixel))))
	oct = max(1, min(oct, 12))
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			c := float64(coarse[i])
			// The relief across one world cell, m.
			relief := g.Gradient(coarse, i).Len() / w.RadiusKm * r.WorldKm
			var amp float64
			if c >= -40 {
				up := math.Max(c, 0)
				amp = 12 + 0.07*up + 0.25*relief + 25*math.Exp(-math.Abs(c)/60)
			} else {
				amp = 10 + 0.03*(-c)
			}
			amp = math.Min(amp, 700)
			mount := smoothstep(600, 2500, c)
			p := warp.Warp(g.Pos[i], 0.5*f0, 0.12/f0)
			d := 2.2 * fbm.FBM(p, f0, oct, 2, 0.5)
			if mount > 0 {
				rd := ridge.Ridged(p, 1.4*f0, oct, 2, 0.52)
				d = (1-mount)*d + mount*2.6*(rd-0.42)
			}
			h[i] = c + amp*d
		}
	})
}

// cover turns a 0/1 mask into weights the sampler can interpolate.
func cover(mask []uint8) []float32 {
	out := make([]float32, len(mask))
	for i, v := range mask {
		if v != 0 {
			out[i] = 1
		}
	}
	return out
}

// seaMask is the sea: ground below sea level joined to water the world's map
// also has as sea. A hollow inland is land, and fills into a lake or stays a
// dry basin, as the world has it. worldSea is how much of each pixel the
// world has as ocean.
func seaMask(h []float64, world, worldSea []float32, w int) []uint8 {
	low := make([]bool, len(h))
	for i := range h {
		low[i] = h[i] < 0
	}
	label, sizes := parts(low, w)
	isSea := make([]bool, len(sizes))
	for i, l := range label {
		if l != 0 && world[i] < 0 && worldSea[i] >= 0.5 {
			isSea[l] = true
		}
	}
	// A low hollow the size of a world cell or more that the world's map
	// does not reach is still sea if it touches the edge near the world's
	// ocean: the sea beyond.
	near := make([]bool, len(sizes))
	for i, l := range label {
		if l != 0 && worldSea[i] > 0 {
			near[l] = true
		}
	}
	for i, l := range label {
		x, y := i%w, i/w
		if l != 0 && near[l] && (x == 0 || y == 0 || x == w-1 || y == w-1) {
			isSea[l] = true
		}
	}
	ocean := make([]uint8, len(h))
	for i, l := range label {
		if l != 0 && isSea[l] {
			ocean[i] = 1
		}
	}
	return ocean
}

// riversIn is the water that flows into the region across its edge: every
// river of the world whose cell lies outside and whose next cell lies inside
// pours its discharge in where that next cell is.
func riversIn(f *Frame, gw *grid.Grid, hy *world.Hydrology, worldOcean []uint8, ocean []uint8, w int) []float64 {
	in := make([]float64, w*w)
	inside := func(p geo.Vec3) (int, bool) {
		x, y, ok := f.Pixel(p)
		if !ok || !f.Inside(x, y) {
			return 0, false
		}
		return int(y)*w + int(x), true
	}
	for i, t := range hy.Receiver {
		if t < 0 || worldOcean[i] != 0 || hy.Discharge[i] <= 0 {
			continue
		}
		if _, ok := inside(gw.Pos[i]); ok {
			continue
		}
		j, ok := inside(gw.Pos[t])
		if !ok {
			continue
		}
		// A step in from the edge, so the edge does not swallow it at once.
		x, y := j%w, j/w
		x, y = max(2, min(w-3, x)), max(2, min(w-3, y))
		j = y*w + x
		if ocean[j] == 0 {
			in[j] += float64(hy.Discharge[i])
		}
	}
	return in
}

// erode lets rivers cut the detailed surface and screes slide, while the
// crust keeps the region's shape at the world's scale: whatever the low-passed
// surface loses in an iteration it gets back, as uplift would.
func erode(ctx context.Context, g *grid.Grid, f *Frame, h, h0 []float64, ocean, edge []uint8, basin, runoff, inflow []float64,
	sigma, radiusKm float64, flats []float64, progress func(float64, string)) {
	n := g.N
	wd := f.Size
	fl := hydro.NewFlooder(g, edge, flats)
	q := make([]float64, n)
	lenKm := make([]float64, n)
	delta := make([]float64, n)
	talus := math.Tan(talusDeg * math.Pi / 180)
	h032 := make([]float32, n)
	for i, v := range h0 {
		h032[i] = float32(v)
	}
	shape := blur(h032, wd, sigma)
	cur := make([]float32, n)
	for it := 0; it < iterations; it++ {
		if ctx.Err() != nil {
			return
		}
		fd := fl.Flood(h, floodEps)
		fillHollows(fd, h, basin, edge, siltRate)
		rec := hydro.Receivers(g, fd, edge)
		for i := range q {
			q[i] = runoff[i] + inflow[i]
			if r := rec[i]; r >= 0 {
				lenKm[i] = geo.Dist(g.Pos[i], g.Pos[r]) * radiusKm
			}
		}
		for k := len(fd.Order) - 1; k >= 0; k-- {
			i := fd.Order[k]
			if r := rec[i]; r >= 0 {
				q[r] += q[i]
			}
		}
		// Implicit stream power from the outlets up: stable for any rate.
		for _, i := range fd.Order {
			r := rec[i]
			if r < 0 {
				continue
			}
			if fd.Filled[i]-h[i] > lakeDepth {
				continue // standing water: a lake does not cut
			}
			hr := h[r]
			if ocean[r] != 0 {
				hr = math.Min(hr, 0)
			}
			hr += minGrade * lenKm[i]
			if h[i] <= hr {
				continue
			}
			k := streamK * math.Pow(q[i], streamM) * f.KmPerPixel / lenKm[i]
			h[i] = (h[i] + k*hr) / (1 + k)
		}
		// Scree: slopes over the talus angle shed a quarter of the excess.
		par.For(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				delta[i] = 0
			}
		})
		for i := 0; i < n; i++ {
			if edge[i] != 0 {
				continue
			}
			o := int(g.NbrOff[i])
			best, bestDrop := int32(-1), 0.0
			for k, j := range g.Neighbors(i) {
				lenM := float64(g.Dist[o+k]) * radiusKm * 1000
				if drop := h[i] - h[j] - talus*lenM; drop > bestDrop {
					best, bestDrop = j, drop
				}
			}
			if best >= 0 {
				move := 0.25 * bestDrop
				delta[i] -= move
				if ocean[best] == 0 {
					delta[best] += move
				}
			}
		}
		for i := range h {
			if edge[i] == 0 {
				h[i] += delta[i]
			}
		}
		// Uplift: the shape at the world's scale comes back.
		for i, v := range h {
			cur[i] = float32(v)
		}
		now := blur(cur, wd, sigma)
		par.For(n, func(lo, hi int) {
			for i := lo; i < hi; i++ {
				if edge[i] == 0 {
					h[i] += float64(shape[i] - now[i])
				}
			}
		})
		progress(0.15+0.6*float64(it+1)/iterations, fmt.Sprintf("eroding %d/%d", it+1, iterations))
	}
}

// fillHollows raises the ground in every hollow deeper than the world's
// basin there (its slack included) toward that depth, by rate of the way.
func fillHollows(fd *hydro.Flood, h, basin []float64, edge []uint8, rate float64) {
	par.For(len(h), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			if edge[i] != 0 {
				continue
			}
			if floor := fd.Filled[i] - basin[i]; h[i] < floor {
				h[i] += rate * (floor - h[i])
			}
		}
	})
}

// climate corrects the world's climate for the finer heights: colder by the
// lapse rate where the ground stands higher than the world's cell, and
// wetter on high ground and on slopes that face the rain-bearing wind, drier
// behind them. The region's total rain on land stays the world's.
func climate(g *grid.Grid, r *Region, coarse, tA, tB, tWarm, tCold, pA, pB, windE, windN []float32) {
	n := g.N
	r.TempMean, r.TempWarm, r.TempCold, r.Precip = make([]float32, n), make([]float32, n), make([]float32, n), make([]float32, n)
	// Rain answers to slopes a few km long, not to every pixel's tilt.
	soft := blur(r.Surface, r.Size, math.Max(1.5, 3/r.KmPerPixel))
	var worldRain, fineRain float64
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			dh := 0.0
			if r.Ocean[i] == 0 {
				dh = math.Max(float64(r.Surface[i]), 0) - math.Max(float64(coarse[i]), 0)
			}
			shift := float32(-lapse * dh)
			r.TempMean[i] = 0.5*(tA[i]+tB[i]) + shift
			r.TempWarm[i] = tWarm[i] + shift
			r.TempCold[i] = tCold[i] + shift
			p := float64(pA[i] + pB[i])
			if r.Ocean[i] == 0 {
				pos := g.Pos[i]
				wind := geo.East(pos).Scale(float64(windE[i])).Add(geo.North(pos).Scale(float64(windN[i])))
				speed := wind.Len()
				up := 0.0
				if speed > 0 {
					up = g.Gradient(soft, i).Dot(wind.Scale(1/speed)) / r.RadiusKm // m/km climbed along the wind
				}
				factor := (1 + 0.0004*dh) * (1 + 0.004*up*math.Min(1, speed/5))
				p *= clamp(factor, 0.35, 2.2)
			}
			r.Precip[i] = float32(p)
		}
	})
	for i := 0; i < n; i++ {
		if r.Ocean[i] == 0 {
			worldRain += float64(pA[i] + pB[i])
			fineRain += float64(r.Precip[i])
		}
	}
	if fineRain > 0 {
		k := float32(worldRain / fineRain)
		for i := 0; i < n; i++ {
			if r.Ocean[i] == 0 {
				r.Precip[i] *= k
			}
		}
	}
}
