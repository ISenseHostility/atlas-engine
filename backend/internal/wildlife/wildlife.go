// Package wildlife peoples a finished world with beasts and plants. The
// land is parted into realms, a landmass each and a great one in several,
// and every realm has its own kinds for each habitat it holds: its own
// antelope on its steppe, its own pine in its mountains. A kind is named in
// the language of the people who live among it. Nothing here is a stage of
// the pipeline: the bestiary is read off the biomes, the terrain, the
// climate and the map of countries, and the same world always has the same.
package wildlife

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/stages/countries"
	"planet/internal/world"
)

// Input is what a bestiary is read from. The climate may be nil: the seas
// are then told apart by latitude alone. Monsters asks for the things out
// of tales as well: they are drawn after the beasts and the plants, which
// are the same with them and without.
type Input struct {
	Seed      uint64
	Biomes    *world.Biomes
	Erosion   *world.Erosion
	Climate   *world.Climate
	Countries *world.Countries
	Monsters  bool
	// History is the history the lairs of the monsters are told with: a
	// lair may be a town it lost. nil reads the history the map was made
	// of, where there is one.
	History *world.History
	// Richness is how many kinds a sort of country has in a realm: at 1
	// two to four beasts, a plant or two and one to three monsters, at 2
	// twice that. 0 is 1.
	Richness float64
	// Strange asks for kinds no list foresaw, put together part by part:
	// at 1 about two to each sort of country in each realm, at 0 none. They
	// are drawn last of all, so the rest are the same with them and without.
	Strange float64
}

// Realm is a stretch of the world with beasts and plants of its own.
type Realm struct {
	ID      int     `json:"id"` // the value in Bestiary.Realm
	Name    string  `json:"name"`
	Sea     bool    `json:"sea,omitempty"`
	AreaKm2 float64 `json:"areaKm2"`
	Lon     float64 `json:"lon"` // its middle, degrees
	Lat     float64 `json:"lat"`
	// Countries are the countries with land in it, the largest share first,
	// six at most. Species counts its kinds.
	Countries []int `json:"countries"`
	Species   int   `json:"species"`
	// anchor is a cell that stands for the realm in the streams its kinds
	// are drawn from.
	anchor int32
}

// Species is one kind of beast or plant.
type Species struct {
	ID int `json:"id"`
	// Name is what the people who live among it call it, in lower case, and
	// Meaning what that says in their language ("" for a mere sound).
	// Culture is that people's id, 0 for none, and People their name.
	Name    string `json:"name"`
	Meaning string `json:"meaning,omitempty"`
	Culture int    `json:"culture"`
	People  string `json:"people,omitempty"`
	// Common is what it is, in plain words: "grey antelope". Form is the
	// shape it is a kind of, "antelope", and Strange marks a shape no list
	// foresaw, made for this world.
	Common  string `json:"common"`
	Form    string `json:"form,omitempty"`
	Strange bool   `json:"strange,omitempty"`
	Kind    string `json:"kind"`
	Plant   bool   `json:"plant,omitempty"`
	// Monster marks a thing out of a tale: a dragon, a troll, a kraken.
	Monster bool `json:"monster,omitempty"`
	// Danger runs from 0, harmless, to 3, deadly.
	Danger int `json:"danger"`
	// Use is what people have of it.
	Use string `json:"use"`
	// Habitat is the key of where it lives, and Realms the realms it lives
	// in: one, or several for a kind that ranges widely.
	Habitat string  `json:"habitat"`
	Realms  []int   `json:"realms"`
	AreaKm2 float64 `json:"areaKm2"`
	// Countries are the countries it lives in, the largest range first,
	// five at most.
	Countries []int `json:"countries"`
	// Hunted marks a kind people hunt out of the country they live in, and
	// HuntedPct the share of its range it is gone from. GoneFrom are the
	// countries it lived in and is hunted out of, four at most.
	Hunted    bool  `json:"hunted,omitempty"`
	HuntedPct int   `json:"huntedPct,omitempty"`
	GoneFrom  []int `json:"goneFrom,omitempty"`
	// Domestic marks a herd people keep or a crop they sow; Culture is then
	// the people who tamed it, and Kept the cultures that keep it, in the
	// order it came to them.
	Domestic bool  `json:"domestic,omitempty"`
	Kept     []int `json:"kept,omitempty"`

	hab        uint8
	meet, told string
	// lives is the ground a herd or a crop can be kept on.
	lives []uint8
}

// Bestiary is the beasts and plants of a world.
type Bestiary struct {
	Level  int
	Realms []Realm
	// Realm is each cell's realm, 0 for none, and Habitat its habitat.
	Realm   []uint8
	Habitat []uint8
	Species []Species
	// Tame marks the cells the great and the dangerous beasts are hunted
	// out of; nil where the people are not counted.
	Tame []bool
	// Stock is the herds people keep and the crops they sow, and Lairs
	// where the worst of the monsters keep themselves.
	Stock []Species
	Lairs []Lair
	co    *world.Countries
	// temp is how warm each cell's year is, °C.
	temp []float32
	// keeps is the stock of each culture, by culture id.
	keeps [][]int32
	// place is the kinds of each habitat of each realm, by realm id.
	place     [][habCount][]int32
	byCountry map[int][]int32
	// plans is how each made kind is put together, by its form, and heat
	// how warm the year is where each kind was first found, by its id.
	plans map[string]plan
	heat  map[int]float64
}

// Title is a kind's name as a heading has it: "Veshkar".
func (s *Species) Title() string {
	if s.Name == "" {
		return ""
	}
	return strings.ToUpper(s.Name[:1]) + s.Name[1:]
}

// Called is a kind as a sentence names it: "veshkar (grey antelope)".
func (s *Species) Called() string { return s.Name + " (" + s.Common + ")" }

// Meet is how travellers come on it: a line for an encounter table.
func (s *Species) Meet() string {
	if s.meet != "" {
		return fmt.Sprintf(s.meet, s.Called())
	}
	return "Fresh sign of " + s.Called() + " across the path"
}

// Told is what is said of it at an inn, "" for nothing.
func (s *Species) Told() string {
	switch {
	case s.told != "":
		return fmt.Sprintf(s.told, s.Called())
	case s.Monster && s.Danger >= 2:
		return "A " + s.Called() + " has been seen near here, and nobody has claimed the reward for it"
	case s.Danger >= 2 && !s.Plant && s.Kind != KindFish && s.Kind != KindInsect:
		return "A " + s.Called() + " has been taking stock near here, and the reward for it is unclaimed"
	}
	return ""
}

// Line tells a kind in a sentence or two, for a book: what it is and where
// it lives, what people have of it, and what its name says. realm names a
// realm by id.
func (s *Species) Line(realm func(id int) string) string {
	sea := Habitats[s.hab].Sea
	var where []string
	for _, id := range s.Realms {
		if n := realm(id); n != "" {
			where = append(where, n)
		}
	}
	of := ""
	switch {
	case sea && len(where) == 1:
		// "the northern seas": the kind keeps to one half of the world.
		of = " in the " + strings.TrimSuffix(strings.TrimPrefix(where[0], "the "), " seas")
		if strings.HasSuffix(of, "ern") {
			of = of[:len(of)-3]
		}
	case !sea && len(where) > 0:
		of = " of " + listOf(where)
	}
	article := "a"
	if strings.ContainsRune("aeiou", rune(s.Common[0])) {
		article = "an"
	}
	line := fmt.Sprintf("%s %s of %s%s. %s.", article, s.Common, Habitats[s.hab].Name, of, strings.ToUpper(s.Use[:1])+s.Use[1:])
	switch {
	case s.Meaning != "" && s.People != "":
		line += fmt.Sprintf(" The name is %s, “%s”.", s.People, s.Meaning)
	case s.People != "":
		line += fmt.Sprintf(" The name is %s.", s.People)
	}
	if s.HuntedPct >= 5 {
		line += fmt.Sprintf(" People have hunted it out of %d%% of its country.", s.HuntedPct)
	}
	return line
}

func listOf(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// At is the kinds that live at a cell.
func (b *Bestiary) At(cell int32) []*Species {
	if b == nil || cell < 0 || int(cell) >= len(b.Realm) {
		return nil
	}
	return b.In(cell, b.Habitat[cell])
}

// Of is the kinds that live in a country, the widest ranging in it first:
// those of its land, and of the seas off its shore.
func (b *Bestiary) Of(country int) []*Species {
	if b == nil {
		return nil
	}
	return b.pick(b.byCountry[country])
}

func (b *Bestiary) pick(ids []int32) []*Species {
	out := make([]*Species, len(ids))
	for i, id := range ids {
		out[i] = &b.Species[id]
	}
	return out
}

// RealmName is a realm's name by id, "" for none.
func (b *Bestiary) RealmName(id int) string {
	if b == nil || id < 1 || id > len(b.Realms) {
		return ""
	}
	return b.Realms[id-1].Name
}

const (
	// A landmass is a realm of its own from this share of the world's land,
	// and is parted into one more for every realmShare it holds.
	realmFrom  = 0.03
	realmShare = 0.16
	// maxParts is the most realms one landmass is parted into, and
	// maxRealms the most land realms of a world.
	maxParts  = 5
	maxRealms = 20
	// A habitat has kinds of its own in a realm from this share of the
	// realm, and this many cells.
	habShare = 0.004
	habCells = 8
)

// HabitatMap is the habitat of every cell, as a bestiary has it, without
// the bestiary: nil when the outputs do not belong together. The climate
// may be nil, and the seas are then told apart by latitude alone.
func HabitatMap(bi *world.Biomes, er *world.Erosion, cl *world.Climate) []uint8 {
	if bi == nil || er == nil || bi.Level != er.Level {
		return nil
	}
	g := grid.Get(bi.Level)
	n := g.N
	if len(bi.Biome) != n || len(er.Ocean) != n {
		return nil
	}
	biome := map[uint8]string{}
	for _, d := range bi.Table {
		biome[uint8(d.ID)] = d.Name
	}
	known := cl != nil && cl.Level == bi.Level && len(cl.TempA) == n
	out := make([]uint8, n)
	for c := 0; c < n; c++ {
		var mean float64
		if known {
			mean = float64(cl.TempA[c]+cl.TempB[c]) / 2
		} else {
			_, la := geo.LonLat(g.Pos[c])
			s := math.Sin(la)
			mean = 28 - 50*s*s
		}
		out[c] = habitatOf(biome[bi.Biome[c]], er.Ocean[c] != 0, float64(float32(mean)))
	}
	return out
}

// Build reads the bestiary of a world; nil when the outputs do not belong
// together.
func Build(in Input) *Bestiary {
	bi, er, co := in.Biomes, in.Erosion, in.Countries
	if bi == nil || er == nil || co == nil || bi.Level != er.Level || bi.Level != co.Level {
		return nil
	}
	g := grid.Get(bi.Level)
	n := g.N
	if len(bi.Biome) != n || len(er.Ocean) != n || len(co.Country) != n {
		return nil
	}
	radius := co.RadiusKm
	if radius <= 0 {
		radius = er.RadiusKm
	}
	km2 := func(c int) float64 { return float64(g.Area[c]) * radius * radius }
	lat := func(c int) float64 {
		_, la := geo.LonLat(g.Pos[c])
		return la
	}
	meanC := func(c int) float64 {
		if cl := in.Climate; cl != nil && cl.Level == bi.Level && len(cl.TempA) == n {
			return float64(cl.TempA[c]+cl.TempB[c]) / 2
		}
		s := math.Sin(lat(c))
		return 28 - 50*s*s
	}
	b := &Bestiary{Level: bi.Level, Realm: make([]uint8, n), Habitat: make([]uint8, n), byCountry: map[int][]int32{}, co: co, plans: map[string]plan{}, heat: map[int]float64{}}
	b.Tame = tameCells(co, g, radius)

	// ---- habitats ----------------------------------------------------------
	biome := map[uint8]string{}
	for _, d := range bi.Table {
		biome[uint8(d.ID)] = d.Name
	}
	temp := make([]float32, n)
	b.temp = temp
	for c := 0; c < n; c++ {
		temp[c] = float32(meanC(c))
		b.Habitat[c] = habitatOf(biome[bi.Biome[c]], er.Ocean[c] != 0, float64(temp[c]))
	}

	// ---- realms: the landmasses, the great ones in parts ---------------------
	comp := make([]int32, n)
	for c := range comp {
		comp[c] = -1
	}
	type mass struct {
		cells []int32
		area  float64
	}
	var masses []mass
	land := 0.0
	for c := 0; c < n; c++ {
		if er.Ocean[c] != 0 || comp[c] >= 0 {
			continue
		}
		id := int32(len(masses))
		m := mass{cells: []int32{int32(c)}}
		comp[c] = id
		for k := 0; k < len(m.cells); k++ {
			at := m.cells[k]
			m.area += km2(int(at))
			for _, nb := range g.Neighbors(int(at)) {
				if er.Ocean[nb] == 0 && comp[nb] < 0 {
					comp[nb] = id
					m.cells = append(m.cells, nb)
				}
			}
		}
		masses = append(masses, m)
		land += m.area
	}
	order := make([]int, len(masses))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return masses[order[i]].area > masses[order[j]].area })
	dist := make([]int32, n)
	// spread labels every cell of a landmass with the nearest of the seeds,
	// counted in steps over its land, and gives the cell farthest from all.
	spread := func(m mass, seeds []int32, label func(cell int32, seed int)) (far int32) {
		for _, c := range m.cells {
			dist[c] = -1
		}
		queue := make([]int32, 0, len(m.cells))
		owner := map[int32]int{}
		for k, s := range seeds {
			dist[s] = 0
			owner[s] = k
			queue = append(queue, s)
		}
		own := make([]int32, 0, len(m.cells))
		for _, s := range seeds {
			own = append(own, int32(owner[s]))
		}
		for k := 0; k < len(queue); k++ {
			at := queue[k]
			if label != nil {
				label(at, int(own[k]))
			}
			far = at
			for _, nb := range g.Neighbors(int(at)) {
				if er.Ocean[nb] == 0 && dist[nb] < 0 {
					dist[nb] = dist[at] + 1
					queue = append(queue, nb)
					own = append(own, own[k])
				}
			}
		}
		return far
	}
	type part struct {
		mass, of int // the landmass, and how many parts it is in
	}
	var parts []part
	for _, mi := range order {
		m := masses[mi]
		if len(b.Realms) > 0 && (m.area < realmFrom*land || len(b.Realms) >= maxRealms) {
			break
		}
		k := int(math.Round(m.area / (realmShare * land)))
		k = max(1, min(k, maxParts, maxRealms-len(b.Realms)))
		// The seeds lie as far from each other as the land lets them.
		seeds := []int32{spread(m, []int32{m.cells[0]}, nil)}
		for len(seeds) < k {
			seeds = append(seeds, spread(m, seeds, nil))
		}
		first := len(b.Realms)
		for _, s := range seeds {
			b.Realms = append(b.Realms, Realm{ID: len(b.Realms) + 1, anchor: s})
			parts = append(parts, part{mi, k})
		}
		spread(m, seeds, func(cell int32, seed int) { b.Realm[cell] = uint8(first + seed + 1) })
	}
	landRealms := len(b.Realms)
	// The small islands belong to the realm nearest across the water.
	if landRealms > 0 {
		near := make([]uint8, n)
		queue := make([]int32, 0, n)
		for c := 0; c < n; c++ {
			if near[c] = b.Realm[c]; near[c] != 0 {
				queue = append(queue, int32(c))
			}
		}
		for k := 0; k < len(queue); k++ {
			at := queue[k]
			for _, nb := range g.Neighbors(int(at)) {
				if near[nb] == 0 {
					near[nb] = near[at]
					queue = append(queue, nb)
				}
			}
		}
		for c := 0; c < n; c++ {
			if er.Ocean[c] == 0 {
				b.Realm[c] = near[c]
			}
		}
	}
	// The seas are two realms: those north of the equator and those south.
	north, south := uint8(landRealms+1), uint8(landRealms+2)
	b.Realms = append(b.Realms,
		Realm{ID: int(north), Name: "the northern seas", Sea: true, anchor: math.MaxInt32 - 1},
		Realm{ID: int(south), Name: "the southern seas", Sea: true, anchor: math.MaxInt32 - 2})
	for c := 0; c < n; c++ {
		if er.Ocean[c] != 0 {
			if lat(c) >= 0 {
				b.Realm[c] = north
			} else {
				b.Realm[c] = south
			}
		}
	}

	// ---- what each realm holds ----------------------------------------------
	type stand struct {
		area, heat float64
		cells      int
		cultures   map[uint8]float64
	}
	stands := make([][habCount]stand, len(b.Realms)+1)
	realmArea := make([]float64, len(b.Realms)+1)
	realmCulture := make([]map[uint8]float64, len(b.Realms)+1)
	realmCountry := make([]map[int]float64, len(b.Realms)+1)
	middle := make([]geo.Vec3, len(b.Realms)+1)
	hasCulture := len(co.Culture) == n
	peopled := func(c int) (uint8, bool) {
		if !hasCulture {
			return 0, false
		}
		k := co.Culture[c]
		return k, k != world.CultureWater && k != world.CultureNone
	}
	for c := 0; c < n; c++ {
		r, h := b.Realm[c], b.Habitat[c]
		if r == 0 {
			continue
		}
		a := km2(c)
		st := &stands[r][h]
		st.area += a
		st.heat += a * float64(temp[c])
		st.cells++
		realmArea[r] += a
		middle[r] = middle[r].Add(g.Pos[c].Scale(a))
		credit := func(k uint8, w float64) {
			if st.cultures == nil {
				st.cultures = map[uint8]float64{}
			}
			st.cultures[k] += w
			if realmCulture[r] == nil {
				realmCulture[r] = map[uint8]float64{}
			}
			realmCulture[r][k] += w
		}
		if er.Ocean[c] != 0 {
			// A sea is named by the people of its shores.
			for _, nb := range g.Neighbors(c) {
				if k, ok := peopled(int(nb)); ok {
					credit(k, a)
				}
			}
			continue
		}
		if k, ok := peopled(c); ok {
			credit(k, a)
		}
		if id := co.Country[c]; id != world.CountryWater && id != world.CountryUnclaimed {
			if realmCountry[r] == nil {
				realmCountry[r] = map[int]float64{}
			}
			realmCountry[r][int(id)] += a
		}
	}
	most := func(m map[uint8]float64) uint8 {
		best, at := 0.0, uint8(0)
		for k, v := range m {
			if v > best || (v == best && k < at) {
				best, at = v, k
			}
		}
		return at
	}
	ranked := func(m map[int]float64, n int) []int {
		ids := make([]int, 0, len(m))
		for id := range m {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			if m[ids[i]] != m[ids[j]] {
				return m[ids[i]] > m[ids[j]]
			}
			return ids[i] < ids[j]
		})
		return ids[:min(n, len(ids))]
	}

	// ---- the languages things are named in -----------------------------------
	tongues := make([]countries.Tongue, len(co.Languages))
	spoken := make([]bool, len(co.Languages))
	for i, lang := range co.Languages {
		tongues[i], spoken[i] = countries.TongueOf(lang)
	}
	// The people with the most speakers name what no one lives among.
	widest := uint8(0)
	for i, c := range co.Cultures {
		if i < len(tongues) && spoken[i] && (widest == 0 || c.Speakers > co.Cultures[widest-1].Speakers) {
			widest = uint8(i + 1)
		}
	}
	tongueOf := func(culture uint8) (countries.Tongue, int, bool) {
		if k := int(culture); k >= 1 && k <= len(tongues) && k <= len(co.Cultures) && spoken[k-1] {
			return tongues[k-1], k, true
		}
		if widest != 0 {
			return tongues[widest-1], int(widest), true
		}
		if len(tongues) > 0 && spoken[0] {
			return tongues[0], 0, true
		}
		return countries.Tongue{}, 0, false
	}
	used := map[string]bool{}
	for _, c := range co.Table {
		used[strings.ToLower(c.Name)] = true
		used[strings.ToLower(c.CapitalName)] = true
	}
	for _, c := range co.Cities {
		used[strings.ToLower(c.Name)] = true
	}
	for _, c := range co.Cultures {
		used[strings.ToLower(c.Name)] = true
	}
	for _, f := range co.Features {
		used[strings.ToLower(f.Name)] = true
	}

	// ---- the realms' names -----------------------------------------------------
	// A landmass the map names keeps that name; in parts, each part is the
	// north, the south, the east or the west of it.
	massName := map[int]string{}
	massSize := map[int]float64{}
	for _, f := range co.Features {
		if (f.Kind == world.PlaceContinent || f.Kind == world.PlaceIsland) && f.Cell >= 0 && int(f.Cell) < n && comp[f.Cell] >= 0 {
			if mi := int(comp[f.Cell]); f.Size > massSize[mi] {
				massName[mi], massSize[mi] = f.Name, f.Size
			}
		}
	}
	taken := map[string]bool{}
	for i := 0; i < landRealms; i++ {
		rl := &b.Realms[i]
		p := parts[i]
		mid := middle[rl.ID].Norm()
		lon, la := geo.LonLat(mid)
		rl.Lon, rl.Lat = round3(lon*180/math.Pi), round3(la*180/math.Pi)
		rl.AreaKm2 = math.Round(realmArea[rl.ID])
		rl.Countries = ranked(realmCountry[rl.ID], 6)
		name := massName[p.mass]
		if name == "" {
			if t, _, ok := tongueOf(most(realmCulture[rl.ID])); ok {
				r := rand.New(rand.NewPCG(in.Seed, 0x7265616c6d<<20|uint64(uint32(rl.anchor))))
				for try := 0; try < 12; try++ {
					name = t.Land(r)
					if !used[strings.ToLower(name)] && !taken[name] {
						break
					}
				}
			}
			if name == "" {
				name = fmt.Sprintf("the %s land", ordinal(i+1))
			}
			if p.of > 1 {
				massName[p.mass] = name
			}
		}
		if p.of > 1 {
			// Where the part lies from the middle of its landmass.
			var whole geo.Vec3
			for j := 0; j < landRealms; j++ {
				if parts[j].mass == p.mass {
					whole = whole.Add(middle[j+1])
				}
			}
			wlon, wlat := geo.LonLat(whole.Norm())
			dx := math.Remainder(lon-wlon, 2*math.Pi) * math.Cos(wlat)
			dy := la - wlat
			side := "eastern"
			switch {
			case math.Abs(dy) >= math.Abs(dx) && dy >= 0:
				side = "northern"
			case math.Abs(dy) >= math.Abs(dx):
				side = "southern"
			case dx < 0:
				side = "western"
			}
			full := side + " " + name
			for _, other := range []string{"inner", "outer", "farther", "nearer"} {
				if !taken[full] {
					break
				}
				full = other + " " + name
			}
			name = full
		}
		taken[name] = true
		rl.Name = name
	}
	for i := landRealms; i < len(b.Realms); i++ {
		rl := &b.Realms[i]
		lon, la := geo.LonLat(middle[rl.ID].Norm())
		rl.Lon, rl.Lat = round3(lon*180/math.Pi), round3(la*180/math.Pi)
		rl.AreaKm2 = math.Round(realmArea[rl.ID])
		rl.Countries = []int{}
	}

	// ---- the kinds ---------------------------------------------------------------
	b.place = make([][habCount][]int32, len(b.Realms)+1)
	byCommon := map[string]int32{}
	cultureName := func(k int) string {
		if k >= 1 && k <= len(co.Cultures) {
			return co.Cultures[k-1].Name
		}
		return ""
	}
	// settle gives a realm a kind of the form in the habitat, and says
	// whether it has one more for it.
	settle := func(rl *Realm, h uint8, st stand, f form, plant bool, r *rand.Rand) bool {
		ideas, words := f.looksOf()
		if len(ideas) == 0 {
			return false
		}
		turn := r.Perm(len(ideas))
		common := func(k int) string {
			if words[k] == "true" {
				return f.noun
			}
			return words[k] + " " + f.noun
		}
		look := -1
		for _, k := range turn {
			if _, seen := byCommon[common(k)]; !seen {
				look = k
				break
			}
		}
		if look < 0 {
			// Every look of the form is some realm's already: one of those
			// kinds ranges into this realm too.
			id := byCommon[common(turn[0])]
			sp := &b.Species[id]
			if sp.hab != h {
				for _, k := range turn {
					if other := byCommon[common(k)]; b.Species[other].hab == h {
						id, sp = other, &b.Species[other]
						break
					}
				}
			}
			if sp.hab == h {
				for _, there := range b.place[rl.ID][h] {
					if there == id {
						return false
					}
				}
				sp.Realms = append(sp.Realms, rl.ID)
				b.place[rl.ID][h] = append(b.place[rl.ID][h], id)
				return true
			}
			return false
		}
		sp := Species{ID: len(b.Species) + 1, Common: common(look), Form: f.noun, Kind: f.kind, Plant: plant, Monster: f.kind == KindMonster, Danger: f.danger, Use: f.use,
			Habitat: Habitats[h].Key, Realms: []int{rl.ID}, hab: h, meet: f.meet, told: f.told, Countries: []int{}}
		_, sp.Strange = b.plans[f.noun]
		if st.area > 0 {
			b.heat[sp.ID] = st.heat / st.area
		}
		culture := most(st.cultures)
		if culture == 0 {
			culture = most(realmCulture[rl.ID])
		}
		if t, k, ok := tongueOf(culture); ok {
			sp.Culture, sp.People = k, cultureName(k)
			fits := func(name string) bool { return len(name) >= 3 && len(name) <= 11 && !used[name] }
			name, meaning := t.Call(ideas[look], f.part)
			if !fits(name) && Habitats[h].noun != "" {
				name, meaning = t.Call(ideas[look], Habitats[h].noun)
			}
			if !fits(name) {
				meaning = ""
				for try := 0; try < 16; try++ {
					if name = t.Word(r, 2+try/8); fits(name) {
						break
					}
				}
			}
			if !fits(name) {
				name = fmt.Sprintf("%s%d", name, sp.ID)
			}
			sp.Name, sp.Meaning = name, meaning
		} else {
			sp.Name = sp.Common
		}
		used[sp.Name] = true
		byCommon[sp.Common] = int32(len(b.Species))
		b.place[rl.ID][h] = append(b.place[rl.ID][h], int32(len(b.Species)))
		b.Species = append(b.Species, sp)
		return true
	}
	// A richer world has more kinds to each sort of country.
	rich := in.Richness
	if rich <= 0 {
		rich = 1
	}
	many := func(n int) int { return max(1, int(math.Ceil(float64(n)*rich-1e-9))) }
	for i := range b.Realms {
		rl := &b.Realms[i]
		for h := uint8(1); h < habCount; h++ {
			st := stands[rl.ID][h]
			if st.cells < habCells || st.area < habShare*realmArea[rl.ID] {
				continue
			}
			if Habitats[h].Sea != rl.Sea {
				continue
			}
			heat := st.heat / st.area
			share := st.area / realmArea[rl.ID]
			r := rand.New(rand.NewPCG(in.Seed, 0x6b696e64<<32|uint64(uint32(rl.anchor))<<8^uint64(h)*0x9e3779b97f4a7c15))
			choose := func(pool []form, want int, plant bool) {
				// One dangerous beast to four, while there are others to choose.
				bold := (want + 3) / 4
				var fit []form
				for _, f := range pool {
					lives := false
					for _, fh := range f.habs {
						lives = lives || fh == h
					}
					if !lives || (f.clime == warmClime && heat < warmFrom) || (f.clime == coolClime && heat > coolTo) {
						continue
					}
					fit = append(fit, f)
				}
				r.Shuffle(len(fit), func(a, b int) { fit[a], fit[b] = fit[b], fit[a] })
				fierce, got := 0, 0
				var late []form
				for _, f := range fit {
					if got == want {
						break
					}
					if f.danger >= 2 {
						if fierce++; fierce > bold {
							late = append(late, f)
							continue
						}
					}
					settle(rl, h, st, f, plant, r)
					got++
				}
				for _, f := range late {
					if got == want {
						break
					}
					settle(rl, h, st, f, plant, r)
					got++
				}
			}
			beasts, plants := 4, 2
			switch {
			case share < 0.05:
				beasts, plants = 2, 1
			case share < 0.2:
				beasts = 3
			}
			choose(fauna, many(beasts), false)
			choose(flora, many(plants), true)
		}
	}
	// The monsters come last and from a stream of their own, so that the
	// beasts and the plants are the same whether a world has them or not.
	if in.Monsters {
		for i := range b.Realms {
			rl := &b.Realms[i]
			for h := uint8(1); h < habCount; h++ {
				st := stands[rl.ID][h]
				if st.cells < habCells || st.area < habShare*realmArea[rl.ID] || Habitats[h].Sea != rl.Sea {
					continue
				}
				heat := st.heat / st.area
				var fit []form
				for _, f := range monsters {
					lives := false
					for _, fh := range f.habs {
						lives = lives || fh == h
					}
					if lives && !(f.clime == warmClime && heat < warmFrom) && !(f.clime == coolClime && heat > coolTo) {
						fit = append(fit, f)
					}
				}
				r := rand.New(rand.NewPCG(in.Seed, 0x6d6f6e73<<32|uint64(uint32(rl.anchor))<<8^uint64(h)*0x9e3779b97f4a7c15))
				r.Shuffle(len(fit), func(a, b int) { fit[a], fit[b] = fit[b], fit[a] })
				want := 2
				switch share := st.area / realmArea[rl.ID]; {
				case share < 0.05:
					want = 1
				case share >= 0.2:
					want = 3
				}
				want = many(want)
				for _, f := range fit {
					if want == 0 {
						break
					}
					if settle(rl, h, st, f, false, r) {
						want--
					}
				}
			}
		}
	}

	// The kinds made for this world come after everything else, from a
	// stream of their own.
	if in.Strange > 0 {
		forms, plans := strangeForms(in.Seed, 60)
		b.plans = plans
		for i := range b.Realms {
			rl := &b.Realms[i]
			for h := uint8(1); h < habCount; h++ {
				st := stands[rl.ID][h]
				if st.cells < habCells || st.area < habShare*realmArea[rl.ID] || Habitats[h].Sea != rl.Sea {
					continue
				}
				var fit []form
				for _, f := range forms {
					for _, fh := range f.habs {
						if fh == h {
							fit = append(fit, f)
							break
						}
					}
				}
				r := rand.New(rand.NewPCG(in.Seed, 0x73747267<<32|uint64(uint32(rl.anchor))<<8^uint64(h)*0x9e3779b97f4a7c15))
				r.Shuffle(len(fit), func(a, b int) { fit[a], fit[b] = fit[b], fit[a] })
				want := int(2*math.Min(in.Strange, 1)*rich + r.Float64())
				for _, f := range fit {
					if want <= 0 {
						break
					}
					if settle(rl, h, st, f, false, r) {
						want--
					}
				}
			}
		}
	}

	// ---- what people have done to them ----------------------------------------------
	nm := naming{tongueOf: tongueOf, people: cultureName, used: used}
	for s := range b.Species {
		b.Species[s].Hunted = b.Tame != nil && huntable(&b.Species[s])
	}
	b.domesticate(in, g, km2, temp, nm)
	if in.Monsters {
		b.findLairs(in, g, nm)
	} else {
		b.Lairs = []Lair{}
	}

	// ---- where each kind lives -----------------------------------------------------
	ranges := make([]map[int]float64, len(b.Species))
	// The ground each hunted kind is gone from, in all and by country.
	lost := make([]float64, len(b.Species))
	lostIn := make([]map[int]float64, len(b.Species))
	type held struct {
		id   int32
		area float64
	}
	inCountry := map[int]map[int32]float64{}
	for c := 0; c < n; c++ {
		here := b.place[b.Realm[c]][b.Habitat[c]]
		if len(here) == 0 {
			continue
		}
		a := km2(c)
		id := 0
		if er.Ocean[c] == 0 {
			if k := co.Country[c]; k != world.CountryWater && k != world.CountryUnclaimed {
				id = int(k)
			}
		}
		tame := b.Tame != nil && b.Tame[c]
		for _, s := range here {
			if tame && b.Species[s].Hunted {
				lost[s] += a
				if id != 0 {
					if lostIn[s] == nil {
						lostIn[s] = map[int]float64{}
					}
					lostIn[s][id] += a
				}
				continue
			}
			b.Species[s].AreaKm2 += a
			if id != 0 {
				if ranges[s] == nil {
					ranges[s] = map[int]float64{}
				}
				ranges[s][id] += a
				if inCountry[id] == nil {
					inCountry[id] = map[int32]float64{}
				}
				inCountry[id][s] += a
			}
		}
		// The sea off a country's shore is its own to fish.
		if er.Ocean[c] != 0 {
			for _, nb := range g.Neighbors(c) {
				if k := co.Country[nb]; k != world.CountryWater && k != world.CountryUnclaimed {
					if inCountry[int(k)] == nil {
						inCountry[int(k)] = map[int32]float64{}
					}
					for _, s := range here {
						inCountry[int(k)][s] += a / 4
					}
				}
			}
		}
	}
	for s := range b.Species {
		sp := &b.Species[s]
		if lost[s] > 0 {
			sp.HuntedPct = int(math.Round(100 * lost[s] / (lost[s] + sp.AreaKm2)))
			gone := map[int]float64{}
			for id, a := range lostIn[s] {
				if ranges[s][id] <= goneShare*(a+ranges[s][id]) {
					gone[id] = a
				}
			}
			sp.GoneFrom = ranked(gone, 4)
		}
		sp.AreaKm2 = math.Round(sp.AreaKm2)
		if ranges[s] != nil {
			sp.Countries = ranked(ranges[s], 5)
		}
		for _, id := range sp.Realms {
			b.Realms[id-1].Species++
		}
	}
	for id, m := range inCountry {
		list := make([]held, 0, len(m))
		for s, a := range m {
			list = append(list, held{s, a})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].area != list[j].area {
				return list[i].area > list[j].area
			}
			return list[i].id < list[j].id
		})
		ids := make([]int32, len(list))
		for i, h := range list {
			ids[i] = h.id
		}
		b.byCountry[id] = ids
	}
	return b
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func ordinal(n int) string {
	words := []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"}
	if n >= 1 && n <= len(words) {
		return words[n-1]
	}
	return fmt.Sprintf("%dth", n)
}
