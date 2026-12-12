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

// What people have done to the beasts and plants of a world. The great and
// the dangerous beasts are hunted out of crowded country and from around
// the towns; every people keeps herds and sows crops, tamed in the homeland
// of its language family and carried along as its cultures branched; and
// the worst of the monsters have lairs, with a tale to each.

const (
	// Land as crowded as this share of the peopled land is cleared of the
	// beasts people will not live beside.
	tameQuantile = 0.8
	// A town of huntFrom people clears its own ground, and huntKm further
	// for every doubling, to huntMaxKm at most.
	huntFrom, huntKm, huntMaxKm = 20000.0, 45.0, 260.0
	// A kind is gone from a country that has this share of its range or
	// less left to it.
	goneShare = 0.05
	// A people keeps herds and sows crops that suit this share of its land.
	keepShare = 0.1
	// The homeland of a family tames this many herds and crops, and a
	// culture that branched from it keeps at least this many: what it
	// could not bring along it finds on its new ground.
	homeHerds, homeCrops     = 3, 4
	branchHerds, branchCrops = 2, 3
	// maxLairs is the most lairs a world has, and lairGapKm the least
	// distance between two.
	maxLairs  = 48
	lairGapKm = 250.0
	// A lair looks for a lost town within this distance of its country to
	// settle in, and tells of the nearest town of today within townTaleKm.
	townTaleKm = 600.0
)

// Lair is where a monster that is a danger to people keeps itself.
type Lair struct {
	ID int `json:"id"`
	// Name is the place, "Kelmar Crag", and Title the monster with it:
	// "the red dragon of Kelmar Crag".
	Name  string `json:"name"`
	Title string `json:"title"`
	// Species is the id of its kind, Monster the kind in plain words and
	// Called the name the people who live near give the kind.
	Species int     `json:"species"`
	Monster string  `json:"monster"`
	Called  string  `json:"called"`
	Danger  int     `json:"danger"`
	Cell    int32   `json:"-"`
	Lon     float64 `json:"lon"` // degrees
	Lat     float64 `json:"lat"`
	// Country is the country it lies in, 0 for the wild, and Realm its realm.
	Country int `json:"country"`
	Realm   int `json:"realm"`
	// Ruin is the lost town it lairs in, "" for none, and YearsAgo when the
	// town was left.
	Ruin     string `json:"ruin,omitempty"`
	YearsAgo int    `json:"yearsAgo,omitempty"`
	// Town is the nearest town of today the tale is told in, "" for none.
	Town string `json:"town,omitempty"`
	// Tale is what is told of it.
	Tale string `json:"tale"`
}

// naming is how a bestiary names things: the language of a people, the
// people's name, and the names taken already.
type naming struct {
	tongueOf func(culture uint8) (countries.Tongue, int, bool)
	people   func(k int) string
	used     map[string]bool
}

// huntable says people hunt a kind out of the country they live in: the
// beasts, birds and crawling things of the land that are a nuisance to
// them or worse.
func huntable(sp *Species) bool {
	if sp.Monster || sp.Plant || sp.Danger < 1 || Habitats[sp.hab].Sea {
		return false
	}
	return sp.Kind == KindBeast || sp.Kind == KindBird || sp.Kind == KindReptile
}

// tameCells marks the land the great and the dangerous beasts are hunted
// out of: the most crowded country, and the ground around every town, the
// further the larger the town. nil where the people are not counted.
func tameCells(co *world.Countries, g *grid.Grid, radius float64) []bool {
	n := g.N
	if len(co.Density) != n {
		return nil
	}
	peopled := func(c int) bool {
		id := co.Country[c]
		return id != world.CountryWater && id != world.CountryUnclaimed && co.Density[c] > 0
	}
	var dens []float64
	for c := 0; c < n; c++ {
		if peopled(c) {
			dens = append(dens, float64(co.Density[c]))
		}
	}
	if len(dens) == 0 {
		return nil
	}
	sort.Float64s(dens)
	crowded := dens[int(float64(len(dens)-1)*tameQuantile)]
	tame := make([]bool, n)
	for c := 0; c < n; c++ {
		tame[c] = peopled(c) && float64(co.Density[c]) >= crowded
	}
	seen := make([]int32, n)
	mark := int32(0)
	clear := func(cell int32, people float64) {
		if cell < 0 || int(cell) >= n || people < huntFrom {
			return
		}
		reach := math.Min(huntMaxKm, huntKm*math.Log2(people/huntFrom)) / radius
		mark++
		tame[cell], seen[cell] = true, mark
		queue := []int32{cell}
		for k := 0; k < len(queue); k++ {
			for _, nb := range g.Neighbors(int(queue[k])) {
				if seen[nb] == mark || co.Country[nb] == world.CountryWater || geo.Dist(g.Pos[cell], g.Pos[nb]) > reach {
					continue
				}
				seen[nb], tame[nb] = mark, true
				queue = append(queue, nb)
			}
		}
	}
	for _, c := range co.Table {
		clear(c.Capital, c.CapitalPopulation)
	}
	for _, c := range co.Cities {
		clear(c.Cell, c.Population)
	}
	return tame
}

// In is the kinds that live at a cell on ground of a habitat: the kinds
// its realm has for that habitat, so that a mountain too small for the
// world's grid still has the mountain's beasts. Where the realm has none
// for it, the kinds of the cell's own habitat. What is hunted out there is
// left out.
func (b *Bestiary) In(cell int32, hab uint8) []*Species {
	if b == nil || cell < 0 || int(cell) >= len(b.Realm) || hab >= habCount {
		return nil
	}
	ids := b.place[b.Realm[cell]][hab]
	if len(ids) == 0 {
		ids = b.place[b.Realm[cell]][b.Habitat[cell]]
	}
	tame := b.Tame != nil && b.Tame[cell]
	out := make([]*Species, 0, len(ids))
	for _, id := range ids {
		if sp := &b.Species[id]; !tame || !sp.Hunted {
			out = append(out, sp)
		}
	}
	return out
}

// Gone is the kinds that lived at a cell before people hunted them out.
func (b *Bestiary) Gone(cell int32) []*Species {
	if b == nil || cell < 0 || int(cell) >= len(b.Realm) || b.Tame == nil || !b.Tame[cell] {
		return nil
	}
	var out []*Species
	for _, id := range b.place[b.Realm[cell]][b.Habitat[cell]] {
		if sp := &b.Species[id]; sp.Hunted {
			out = append(out, sp)
		}
	}
	return out
}

// HabitatFor is the habitat of ground by the name of its biome, as a
// bestiary reads it: water says it is sea, and meanC how warm its year is.
func HabitatFor(biome string, water bool, meanC float64) uint8 { return habitatOf(biome, water, meanC) }

// HabitatKey is a habitat's key by id, "" for none.
func HabitatKey(hab uint8) string {
	if hab >= habCount {
		return ""
	}
	return Habitats[hab].Key
}

// Keeps is the herds and crops a culture keeps, the herds first.
func (b *Bestiary) Keeps(culture int) []*Species {
	if b == nil || culture < 1 || culture >= len(b.keeps) {
		return nil
	}
	out := make([]*Species, len(b.keeps[culture]))
	for i, id := range b.keeps[culture] {
		out[i] = &b.Stock[id]
	}
	return out
}

// StockOf is the herds and crops of a country: those its people keep.
func (b *Bestiary) StockOf(country int) []*Species {
	if b == nil || b.co == nil || country < 1 || country > len(b.co.Table) {
		return nil
	}
	return b.Keeps(b.co.Table[country-1].Culture)
}

// StockAt is the herds and crops kept at a cell on ground of a habitat:
// those of the people who live there that the ground suits. None where no
// one lives.
func (b *Bestiary) StockAt(cell int32, hab uint8) []*Species {
	if b == nil || b.co == nil || cell < 0 || int(cell) >= len(b.Realm) || len(b.co.Culture) != len(b.Realm) {
		return nil
	}
	if id := b.co.Country[cell]; id == world.CountryWater || id == world.CountryUnclaimed {
		return nil
	}
	var out []*Species
	for _, sp := range b.Keeps(int(b.co.Culture[cell])) {
		for _, h := range sp.lives {
			if h == hab {
				out = append(out, sp)
				break
			}
		}
	}
	return out
}

// domesticate gives every culture its herds and crops. The homeland of a
// language family tames what suits its land; a culture that branched from
// another keeps what its parent kept and its own land suits, under the old
// name, and tames what it lacks from the ground it came to.
func (b *Bestiary) domesticate(in Input, g *grid.Grid, km2 func(int) float64, temp []float32, nm naming) {
	co := in.Countries
	n := g.N
	b.Stock = []Species{}
	if len(co.Culture) != n || len(co.Cultures) == 0 {
		return
	}
	type ground struct {
		area        [habCount]float64
		total, heat float64
	}
	grounds := make([]ground, len(co.Cultures)+1)
	for c := 0; c < n; c++ {
		k := int(co.Culture[c])
		if k < 1 || k > len(co.Cultures) {
			continue
		}
		a := km2(c)
		grounds[k].area[b.Habitat[c]] += a
		grounds[k].total += a
		grounds[k].heat += a * float64(temp[c])
	}
	// suits says how much of a people's land a form can be kept on.
	suits := func(f form, k int) float64 {
		gr := &grounds[k]
		if gr.total <= 0 {
			return 0
		}
		mean := gr.heat / gr.total
		if (f.clime == warmClime && mean < warmFrom-3) || (f.clime == coolClime && mean > coolTo+3) {
			return 0
		}
		sum := 0.0
		for _, h := range f.habs {
			sum += gr.area[h]
		}
		return sum / gr.total
	}
	b.keeps = make([][]int32, len(co.Cultures)+1)
	forms := map[int32]form{}
	byCommon := map[string]bool{}
	tameOne := func(f form, k int, r *rand.Rand) {
		ideas, words := f.looksOf()
		look := r.IntN(len(ideas))
		common := words[look] + " " + f.noun
		for try := 0; try < len(ideas) && byCommon[common]; try++ {
			look = (look + 1) % len(ideas)
			common = words[look] + " " + f.noun
		}
		if byCommon[common] {
			common = f.noun
		}
		// The ground of its people's land it does best on.
		best, most := f.habs[0], -1.0
		for _, h := range f.habs {
			if a := grounds[k].area[h]; a > most {
				best, most = h, a
			}
		}
		sp := Species{ID: len(b.Species) + len(b.Stock) + 1, Common: common, Form: f.noun, Kind: f.kind, Plant: f.kind == KindCrop, Domestic: true, Use: f.use,
			Habitat: Habitats[best].Key, Realms: []int{}, Countries: []int{}, Kept: []int{k}, hab: best, meet: f.meet, lives: f.habs}
		if t, people, ok := nm.tongueOf(uint8(k)); ok {
			sp.Culture, sp.People = people, nm.people(people)
			fits := func(name string) bool { return len(name) >= 3 && len(name) <= 11 && !nm.used[name] }
			name, meaning := t.Call(ideas[look], f.part)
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
		nm.used[sp.Name] = true
		byCommon[common] = true
		id := int32(len(b.Stock))
		forms[id] = f
		b.keeps[k] = append(b.keeps[k], id)
		b.Stock = append(b.Stock, sp)
	}
	settle := func(k int) {
		c := co.Cultures[k-1]
		r := rand.New(rand.NewPCG(in.Seed, 0x73746f636b<<16|uint64(k)))
		herdsHad, cropsHad := 0, 0
		has := map[string]bool{}
		if p := c.Parent; p >= 1 && p < len(b.keeps) && p != k {
			for _, id := range b.keeps[p] {
				if suits(forms[id], k) < keepShare {
					continue
				}
				b.keeps[k] = append(b.keeps[k], id)
				b.Stock[id].Kept = append(b.Stock[id].Kept, k)
				has[forms[id].noun] = true
				if forms[id].kind == KindHerd {
					herdsHad++
				} else {
					cropsHad++
				}
			}
		}
		wantHerds, wantCrops := homeHerds, homeCrops
		if c.Parent != 0 {
			wantHerds, wantCrops = branchHerds, branchCrops
		}
		find := func(pool []form, had, want int) {
			var fit []form
			for _, f := range pool {
				if !has[f.noun] && suits(f, k) >= keepShare {
					fit = append(fit, f)
				}
			}
			r.Shuffle(len(fit), func(i, j int) { fit[i], fit[j] = fit[j], fit[i] })
			// What suits most of the land first, among the first few drawn.
			sort.SliceStable(fit, func(i, j int) bool { return math.Round(4*suits(fit[i], k)) > math.Round(4*suits(fit[j], k)) })
			for _, f := range fit {
				if had >= want {
					break
				}
				tameOne(f, k, r)
				had++
			}
		}
		find(herds, herdsHad, wantHerds)
		find(crops, cropsHad, wantCrops)
		// The herds before the crops, each as they came to the people.
		sort.SliceStable(b.keeps[k], func(i, j int) bool {
			return !b.Stock[b.keeps[k][i]].Plant && b.Stock[b.keeps[k][j]].Plant
		})
	}
	done := make([]bool, len(co.Cultures)+1)
	var visit func(k int)
	visit = func(k int) {
		if k < 1 || k > len(co.Cultures) || done[k] {
			return
		}
		done[k] = true
		if p := co.Cultures[k-1].Parent; p != k {
			visit(p)
		}
		settle(k)
	}
	for _, f := range co.Families {
		for _, k := range f.Cultures {
			visit(k)
		}
	}
	for k := 1; k <= len(co.Cultures); k++ {
		visit(k)
	}
	// Where each is kept: the land of its peoples that suits it, and the
	// countries of those peoples, the most peopled first.
	for id := range b.Stock {
		sp := &b.Stock[id]
		for _, k := range sp.Kept {
			for _, h := range sp.lives {
				sp.AreaKm2 += grounds[k].area[h]
			}
		}
		sp.AreaKm2 = math.Round(sp.AreaKm2)
		keeps := map[int]bool{}
		for _, k := range sp.Kept {
			keeps[k] = true
		}
		rows := []world.CountryInfo{}
		for _, c := range co.Table {
			if keeps[c.Culture] {
				rows = append(rows, c)
			}
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Population > rows[j].Population })
		for _, c := range rows[:min(5, len(rows))] {
			sp.Countries = append(sp.Countries, c.ID)
		}
	}
}

// What a lair is called after, by the country it lies in.
var lairNouns = [habCount]string{
	HabIce: "Ice", HabAlpine: "Crag", HabTundra: "Barrens", HabHotDesert: "Waste", HabColdDesert: "Waste", HabSteppe: "Barrow",
	HabWetland: "Mere", HabRainforest: "Deep", HabDryForest: "Thicket", HabSavanna: "Kopje", HabBoreal: "Deep", HabScrub: "Hollow",
	HabForest: "Hollow", HabGrassland: "Barrow", HabLake: "Water",
}

// findLairs gives the worst of the monsters their lairs: a wild place in
// the country of the kind, or a lost town of the history, each with what
// is told of it.
func (b *Bestiary) findLairs(in Input, g *grid.Grid, nm naming) {
	co := in.Countries
	n := g.N
	b.Lairs = []Lair{}
	radius := co.RadiusKm
	if radius <= 0 {
		radius = in.Erosion.RadiusKm
	}
	hist := in.History
	if hist == nil {
		hist = co.Told
	}
	// The ground of every monster that is a danger to people.
	var kinds []int32
	slot := map[int32]int{}
	for id := range b.Species {
		if sp := &b.Species[id]; sp.Monster && sp.Danger >= 2 && !Habitats[sp.hab].Sea {
			slot[int32(id)] = len(kinds)
			kinds = append(kinds, int32(id))
		}
	}
	if len(kinds) == 0 {
		return
	}
	ground := make([][]int32, len(kinds))
	for c := 0; c < n; c++ {
		if co.Country[c] == world.CountryWater {
			continue
		}
		for _, id := range b.place[b.Realm[c]][b.Habitat[c]] {
			if k, ok := slot[id]; ok {
				ground[k] = append(ground[k], int32(c))
			}
		}
	}
	// The deadliest first.
	sort.SliceStable(kinds, func(i, j int) bool { return b.Species[kinds[i]].Danger > b.Species[kinds[j]].Danger })
	type town struct {
		name   string
		cell   int32
		people float64
	}
	var towns []town
	for _, c := range co.Table {
		towns = append(towns, town{c.CapitalName, c.Capital, c.CapitalPopulation})
	}
	for _, c := range co.Cities {
		towns = append(towns, town{c.Name, c.Cell, c.Population})
	}
	taken := map[int]bool{} // lost towns with a lair
	wild := func(c int32) float64 {
		s := 0.0
		if len(co.Density) == n {
			s -= float64(co.Density[c])
		}
		if co.Country[c] == world.CountryUnclaimed {
			s += 1
		}
		if b.Tame != nil && b.Tame[c] {
			s -= 1000
		}
		return s
	}
	apart := func(c int32) bool {
		for _, l := range b.Lairs {
			if geo.Dist(g.Pos[c], g.Pos[l.Cell])*radius < lairGapKm {
				return false
			}
		}
		return true
	}
	deg := 180 / math.Pi
	for _, id := range kinds {
		if len(b.Lairs) >= maxLairs {
			break
		}
		sp := &b.Species[id]
		cells := ground[slot[id]]
		r := rand.New(rand.NewPCG(in.Seed, 0x6c616972<<24|uint64(sp.ID)))
		keep, pick := r.Float64(), r.Float64()
		if len(cells) == 0 || (sp.Danger >= 3 && keep > 0.75) || (sp.Danger < 3 && keep > 0.4) {
			continue
		}
		lair := Lair{ID: len(b.Lairs) + 1, Species: sp.ID, Monster: sp.Common, Called: sp.Name, Danger: sp.Danger, Cell: -1}
		// A lost town in the kind's country, most of the time where there is one.
		if hist != nil && pick < 0.65 {
			order := r.Perm(len(hist.Lost))
			// A town its people drifted away from before any other.
			sort.SliceStable(order, func(i, j int) bool {
				return hist.Lost[order[i]].Cause == world.LostDwindled && hist.Lost[order[j]].Cause != world.LostDwindled
			})
			for _, k := range order {
				t := hist.Lost[k]
				if taken[k] || t.Cell < 0 || int(t.Cell) >= n || co.Country[t.Cell] == world.CountryWater || !apart(t.Cell) {
					continue
				}
				lives := false
				for _, here := range b.place[b.Realm[t.Cell]][b.Habitat[t.Cell]] {
					lives = lives || here == id
				}
				if !lives || (b.Tame != nil && b.Tame[t.Cell]) {
					continue
				}
				taken[k] = true
				lair.Cell, lair.Ruin = t.Cell, t.Name
				lair.YearsAgo = (len(hist.Eras) - 1 - t.To) * hist.StepYears
				lair.Name = t.Name
				ago := years(lair.YearsAgo)
				switch t.Cause {
				case world.LostDwindled:
					lair.Tale = fmt.Sprintf("The %s emptied %s: %s its people left the town rather than go on feeding it, and it lairs in the ruins still.", sp.Common, t.Name, ago)
				case world.LostWar:
					lair.Tale = fmt.Sprintf("The %s came to %s after the town was sacked, %s, and nobody has dared to build there since.", sp.Common, t.Name, ago)
				case world.LostDisaster:
					lair.Tale = fmt.Sprintf("The %s came to %s after the calamity that ended the town, %s, and has kept the ruins since.", sp.Common, t.Name, ago)
				case world.LostMine:
					lair.Tale = fmt.Sprintf("When the mine at %s gave out, %s, the %s moved into the workings, and what the miners left is said to lie there still.", t.Name, ago, sp.Common)
				default:
					lair.Tale = fmt.Sprintf("The %s took the empty outpost of %s for its own, %s, and the road there has grown over.", sp.Common, t.Name, ago)
				}
				break
			}
		}
		if lair.Cell < 0 {
			best, at := math.Inf(-1), int32(-1)
			for try := 0; try < 24; try++ {
				c := cells[r.IntN(len(cells))]
				if s := wild(c) + 0.2*r.Float64(); s > best && apart(c) {
					best, at = s, c
				}
			}
			if at < 0 {
				continue
			}
			lair.Cell = at
			word := ""
			if t, _, ok := nm.tongueOf(cultureAt(co, at)); ok {
				for try := 0; try < 12; try++ {
					word = t.Word(r, 2+try/6)
					if len(word) >= 3 && !nm.used[word] {
						break
					}
				}
			}
			if word == "" {
				word = fmt.Sprintf("lair %d", lair.ID)
			}
			nm.used[word] = true
			lair.Name = strings.ToUpper(word[:1]) + word[1:]
			if noun := lairNouns[b.Habitat[at]]; noun != "" {
				lair.Name += " " + noun
			}
			// The nearest town of today tells the tale.
			near, off := -1, math.Inf(1)
			for k, t := range towns {
				if d := geo.Dist(g.Pos[at], g.Pos[t.cell]) * radius; d < off {
					near, off = k, d
				}
			}
			switch {
			case near >= 0 && off <= townTaleKm && sp.Danger >= 3 && pick > 0.82:
				lair.Town = towns[near].name
				lair.Tale = fmt.Sprintf("%s, %s away, drives cattle out to the %s every spring and enters them in its books as a tax.", towns[near].name, distance(off), sp.Common)
			case near >= 0 && off <= townTaleKm:
				lair.Town = towns[near].name
				lair.Tale = fmt.Sprintf("The %s takes stock and travellers on the roads out of %s, %s away, and the bounty the town has put on it has never been claimed.", sp.Common, towns[near].name, distance(off))
			default:
				lair.Tale = fmt.Sprintf("No road goes near the %s, and the few maps that show the place mark it with a warning.", sp.Common)
			}
		}
		lair.Title = "the " + sp.Common + " of " + lair.Name
		lon, lat := geo.LonLat(g.Pos[lair.Cell])
		lair.Lon, lair.Lat = round3(lon*deg), round3(lat*deg)
		if id := co.Country[lair.Cell]; id != world.CountryUnclaimed && id != world.CountryWater {
			lair.Country = int(id)
		}
		lair.Realm = int(b.Realm[lair.Cell])
		b.Lairs = append(b.Lairs, lair)
	}
}

// cultureAt is the culture of a cell, 0 for none.
func cultureAt(co *world.Countries, c int32) uint8 {
	if len(co.Culture) != len(co.Country) {
		return 0
	}
	if k := co.Culture[c]; k != world.CultureWater && k != world.CultureNone {
		return k
	}
	return 0
}

// years says how long ago something was: "some 350 years ago".
func years(n int) string {
	if n <= 0 {
		return "within living memory"
	}
	return fmt.Sprintf("some %d years ago", n)
}

// distance says how far off something is, to two figures.
func distance(km float64) string {
	switch {
	case km < 15:
		return "a few km"
	case km < 100:
		return fmt.Sprintf("%d km", int(math.Round(km/5))*5)
	}
	return fmt.Sprintf("%d km", int(math.Round(km/10))*10)
}

// LairsNear is the lairs within reach of a point of the unit sphere, reach
// a distance on it, the nearest first.
func (b *Bestiary) LairsNear(at geo.Vec3, reach float64) []*Lair {
	if b == nil {
		return nil
	}
	g := grid.Get(b.Level)
	var out []*Lair
	for i := range b.Lairs {
		if geo.Dist(at, g.Pos[b.Lairs[i].Cell]) <= reach {
			out = append(out, &b.Lairs[i])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return geo.Dist(at, g.Pos[out[i].Cell]) < geo.Dist(at, g.Pos[out[j].Cell])
	})
	return out
}

// StockLine tells a herd or a crop in a sentence or two, for a book: what
// it is, who tamed it and who keeps it now. people names a culture by id.
func (s *Species) StockLine(people func(id int) string) string {
	line := fmt.Sprintf("%s, %s.", s.Common, s.Use)
	line = strings.ToUpper(line[:1]) + line[1:]
	first := people(s.Culture)
	switch {
	case first != "" && s.Meaning != "":
		line += fmt.Sprintf(" First kept by the %s, in whose language the name is “%s”.", first, s.Meaning)
	case first != "":
		line += fmt.Sprintf(" First kept by the %s.", first)
	}
	var later []string
	for _, k := range s.Kept {
		if n := people(k); k != s.Culture && n != "" {
			later = append(later, n)
		}
	}
	if len(later) > 0 {
		line += " It went with their kin to the " + listOf(later) + ", who call it the same."
	}
	return line
}

// Ground is the habitat of a piece of ground at a cell that is finer than
// the world's grid: by the name of its biome, as warm as the cell is. water
// says it is sea or lake, and no name leaves it the cell's own habitat.
func (b *Bestiary) Ground(cell int32, biome string, water bool) uint8 {
	if b == nil || cell < 0 || int(cell) >= len(b.Habitat) {
		return HabNone
	}
	own := b.Habitat[cell]
	switch {
	case water && Habitats[own].Sea:
		return own
	case water:
		return HabLake
	case biome == "" || len(b.temp) != len(b.Habitat):
		return own
	}
	return habitatOf(biome, false, float64(b.temp[cell]))
}

// LairsOf is the lairs in a country.
func (b *Bestiary) LairsOf(country int) []*Lair {
	if b == nil {
		return nil
	}
	var out []*Lair
	for i := range b.Lairs {
		if b.Lairs[i].Country == country {
			out = append(out, &b.Lairs[i])
		}
	}
	return out
}
