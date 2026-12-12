package lore

import (
	"sort"

	"planet/internal/grid"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// ground is the lie of the provinces: which border which, which touch the
// sea, and what lies under them.
type ground struct {
	next    [][]int // the provinces each province borders
	coastal []bool
	// ore, coal and salt say whether a province has a deposit of each.
	ore, coal, salt []bool
}

func newGround(h *world.History, co *world.Countries) *ground {
	n := len(h.Provinces)
	gr := &ground{next: make([][]int, n), coastal: make([]bool, n), ore: make([]bool, n), coal: make([]bool, n), salt: make([]bool, n)}
	g := grid.Get(h.Level)
	if len(h.Province) != g.N {
		return gr
	}
	seen := make([]map[int]bool, n)
	for c, p := range h.Province {
		if p < 0 || int(p) >= n {
			continue
		}
		for _, nb := range g.Neighbors(c) {
			q := h.Province[nb]
			switch {
			case q == world.ProvinceWater:
				gr.coastal[p] = true
			case q >= 0 && q != p && int(q) < n:
				if seen[p] == nil {
					seen[p] = map[int]bool{}
				}
				seen[p][int(q)] = true
			}
		}
	}
	for p, set := range seen {
		for q := range set {
			gr.next[p] = append(gr.next[p], q)
		}
		sort.Ints(gr.next[p])
	}
	for _, d := range co.Deposits {
		if d.Cell < 0 || int(d.Cell) >= len(h.Province) {
			continue
		}
		p := h.Province[d.Cell]
		if p < 0 || int(p) >= n {
			continue
		}
		switch d.Kind {
		case "ore":
			gr.ore[p] = true
		case "coal":
			gr.coal[p] = true
		case "salt":
			gr.salt[p] = true
		}
	}
	return gr
}

// lands is what a state held in an era, read off the provinces.
type lands struct {
	provinces []int
	coast     int // how many of them touch the sea
	ore       bool
	coal      bool
	// next are the states it bordered, in the order of their ids.
	next []int
}

// landsOf is what every state held in an era, by polity id.
func (l *Lore) landsOf(era int) map[int]*lands {
	out := map[int]*lands{}
	owner := l.in.History.Eras[era].Owner
	for k, o := range owner {
		if o == 0 || k >= len(l.gr.coastal) {
			continue
		}
		ld := out[o]
		if ld == nil {
			ld = &lands{}
			out[o] = ld
		}
		ld.provinces = append(ld.provinces, k)
		if l.gr.coastal[k] {
			ld.coast++
		}
		ld.ore = ld.ore || l.gr.ore[k]
		ld.coal = ld.coal || l.gr.coal[k]
	}
	for o, ld := range out {
		set := map[int]bool{}
		for _, k := range ld.provinces {
			for _, q := range l.gr.next[k] {
				if other := owner[q]; other != 0 && other != o {
					set[other] = true
				}
			}
		}
		for other := range set {
			ld.next = append(ld.next, other)
		}
		sort.Ints(ld.next)
	}
	return out
}

// seatOf is where a state's court sat in an era: its province, and where
// that lies; false for a state without one.
func (l *Lore) seatOf(era, polity int) (world.Province, bool) {
	st := l.an.of(era, polity)
	if st == nil || st.seat < 0 || st.seat >= len(l.in.History.Provinces) {
		return world.Province{}, false
	}
	return l.in.History.Provinces[st.seat], true
}

// alive is the states that held land in an era, in the order of their ids.
func (l *Lore) alive(era int) []int {
	var out []int
	for p := range l.an.at[era] {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// profile is the lie of a stretch of land: what ground it is, how warm
// and wet, and how much of it meets the sea.
type profile struct {
	cells int
	hab   [32]int
	// temp is the mean of the year, cold that of its coldest month and rain
	// the year's fall in mm.
	temp, cold, rain float64
	coast            int
}

// share is the part of the land that is of some habitats.
func (p *profile) share(habs ...uint8) float64 {
	if p == nil || p.cells == 0 {
		return 0
	}
	n := 0
	for _, h := range habs {
		n += p.hab[h]
	}
	return float64(n) / float64(p.cells)
}

// main is the habitat most of the land is.
func (p *profile) main() uint8 {
	best := uint8(0)
	if p == nil {
		return wildlife.HabGrassland
	}
	for h := range p.hab {
		if p.hab[h] > p.hab[best] {
			best = uint8(h)
		}
	}
	if p.hab[best] == 0 {
		return wildlife.HabGrassland
	}
	return best
}

// coastal is the part of the land that lies on the sea.
func (p *profile) coastal() float64 {
	if p == nil || p.cells == 0 {
		return 0
	}
	return float64(p.coast) / float64(p.cells)
}

// The kinds of ground a people can live on, coarser than the habitats.
const (
	landWood = iota
	landField
	landSand
	landCold
	landHigh
	landWet
)

// kind is what sort of country the land mostly is.
func (p *profile) kind() int {
	switch p.main() {
	case wildlife.HabForest, wildlife.HabBoreal, wildlife.HabDryForest:
		return landWood
	case wildlife.HabRainforest, wildlife.HabWetland:
		return landWet
	case wildlife.HabHotDesert, wildlife.HabColdDesert, wildlife.HabScrub:
		return landSand
	case wildlife.HabTundra, wildlife.HabIce:
		return landCold
	case wildlife.HabAlpine:
		return landHigh
	}
	return landField
}

// profiles reads the lie of every culture's and every country's land.
func (l *Lore) profiles() {
	co := l.in.Countries
	l.ofCulture = make([]profile, len(co.Cultures)+1)
	l.ofCountry = make([]profile, len(co.Table)+1)
	g := grid.Get(co.Level)
	if len(co.Country) != g.N {
		return
	}
	cl := l.in.Climate
	warm := cl != nil && cl.Level == co.Level && len(cl.TempA) == g.N
	var habitat []uint8
	if b := l.in.Bestiary; b != nil && b.Level == co.Level && len(b.Habitat) == g.N {
		habitat = b.Habitat
	}
	bi := l.in.Biomes
	for c := 0; c < g.N; c++ {
		id := int(co.Country[c])
		if co.Country[c] == world.CountryWater {
			continue
		}
		hab := uint8(0)
		mean := 10.0
		if warm {
			mean = float64(cl.TempA[c]+cl.TempB[c]) / 2
		}
		switch {
		case habitat != nil:
			hab = habitat[c]
		case bi != nil && bi.Level == co.Level && len(bi.Biome) == g.N && int(bi.Biome[c]) < len(bi.Table):
			hab = wildlife.HabitatFor(bi.Table[bi.Biome[c]].Name, false, mean)
		}
		coast := false
		for _, nb := range g.Neighbors(c) {
			coast = coast || co.Country[nb] == world.CountryWater
		}
		add := func(p *profile) {
			p.cells++
			p.hab[hab%32]++
			if warm {
				p.temp += mean
				p.cold += float64(cl.TempCold[c])
				p.rain += float64(cl.PrecipA[c] + cl.PrecipB[c])
			}
			if coast {
				p.coast++
			}
		}
		if id >= 1 && id <= len(co.Table) && co.Country[c] != world.CountryUnclaimed {
			add(&l.ofCountry[id])
		}
		if len(co.Culture) == g.N {
			if cu := int(co.Culture[c]); cu >= 1 && cu <= len(co.Cultures) {
				add(&l.ofCulture[cu])
			}
		}
	}
	for _, ps := range [][]profile{l.ofCulture, l.ofCountry} {
		for i := range ps {
			if n := float64(ps[i].cells); n > 0 {
				ps[i].temp, ps[i].cold, ps[i].rain = ps[i].temp/n, ps[i].cold/n, ps[i].rain/n
			} else {
				ps[i].temp, ps[i].cold, ps[i].rain = 10, 0, 700
			}
		}
	}
}

// cultureLand is the lie of a culture's land; that of no land for none.
func (l *Lore) cultureLand(culture int) *profile {
	if culture < 1 || culture >= len(l.ofCulture) {
		return &profile{temp: 10, rain: 700}
	}
	return &l.ofCulture[culture]
}

// countryLand is the lie of a country's land.
func (l *Lore) countryLand(country int) *profile {
	if country < 1 || country >= len(l.ofCountry) {
		return &profile{temp: 10, rain: 700}
	}
	return &l.ofCountry[country]
}

// word is a name made in a culture's language of two ideas run together,
// with what it says: "Velmar" and "true word". Where the language has no
// sounds to make it of, a name of the culture's stands in.
func (l *Lore) word(culture int, desc, noun string) (name, meaning string) {
	if culture >= 1 && culture <= len(l.tongue) && l.spoken[culture-1] {
		w, says := l.tongue[culture-1].Call(desc, noun)
		return upper(w), says
	}
	r := l.rand("word/"+desc+noun, culture)
	return l.namer.Person(culture, r, false), desc + " " + noun
}
