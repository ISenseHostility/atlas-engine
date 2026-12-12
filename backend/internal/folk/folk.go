// Package folk says what manner of people each culture of a finished world
// is: human, or one of the peoples of the tales, elves in the old woods,
// dwarves under the mountains, orcs on the steppe. Nothing here is a stage
// of the pipeline: a culture's race is read off the country it lives in,
// and the same world always has the same.
package folk

import (
	"hash/fnv"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"planet/internal/grid"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// Race is one manner of people.
type Race struct {
	Key       string `json:"key"`
	Name      string `json:"name"`      // "dwarf"
	Plural    string `json:"plural"`    // "dwarves"
	Adjective string `json:"adjective"` // "dwarven"
	// Years is a long life among them, and Stature how they are built.
	Years   int    `json:"years"`
	Stature string `json:"stature"`
	// Homes is what they live in, and Known what the others say of them.
	Homes string `json:"homes"`
	Known string `json:"known"`
	// Made says the race was made for its world and is in no other. Such a
	// race has the country it arose in, the senses it leans on, what it
	// eats, how it breeds and what its country has made of its body.
	Made        bool     `json:"made,omitempty"`
	Cradle      string   `json:"cradle,omitempty"`
	Senses      string   `json:"senses,omitempty"`
	Diet        string   `json:"diet,omitempty"`
	Breeding    string   `json:"breeding,omitempty"`
	Adaptations []string `json:"adaptations,omitempty"`
	// likes is how well each habitat suits them, 0 to 1.
	likes map[uint8]float64
	// What only a made race carries with it: how it bears itself, whose
	// towns its own are like, and whether it leaves its woods standing.
	temper               Bearing
	builds, keep, temple string
	woods                bool
}

// Bearing is how a race bears itself among the states of a history: how
// readily it goes to war, how hard its land is to take, and what its
// conquests are called.
type Bearing struct {
	Race      string
	War, Hold float64
	Raid      string
}

// bearings is how each race but the humans bears itself.
var bearings = map[string]Bearing{
	"elf":        {War: 0.7, Hold: 1.5},
	"dwarf":      {War: 0.8, Hold: 2.2},
	"orc":        {War: 1.7, Hold: 0.9, Raid: "overran"},
	"halfling":   {War: 0.4, Hold: 1.3},
	"goblin":     {War: 1.3, Hold: 0.7, Raid: "swarmed over"},
	"gnome":      {War: 0.6, Hold: 1.2},
	"giant":      {War: 0.9, Hold: 1.8, Raid: "broke"},
	"lizardfolk": {War: 0.9, Hold: 1.3},
	"centaur":    {War: 1.4, Hold: 0.8, Raid: "rode down"},
	"catfolk":    {War: 1, Hold: 1},
	"birdfolk":   {War: 0.8, Hold: 1.4},
	"minotaur":   {War: 1.3, Hold: 1.2, Raid: "stormed"},
	"faun":       {War: 0.6, Hold: 0.9},
}

// Bearings is how each culture bears itself, by culture id (0, no culture,
// bears itself as the humans do).
func Bearings(folks []Folk) []Bearing {
	out := make([]Bearing, len(folks)+1)
	for i := range out {
		out[i] = Bearing{Race: Human, War: 1, Hold: 1}
	}
	for _, f := range folks {
		if f.Culture < 1 || f.Culture > len(folks) {
			continue
		}
		b, ok := bearings[f.Race]
		if rc, is := madeOf(f.Race); is {
			b, ok = rc.temper, true
		}
		if !ok {
			b = Bearing{War: 1, Hold: 1}
		}
		b.Race = f.Race
		out[f.Culture] = b
	}
	return out
}

// Human is the key of the race every world has.
const Human = "human"

var races = []Race{
	{Key: Human, Name: "human", Plural: "humans", Adjective: "human", Years: 70, Stature: "of middling height and every build",
		Homes: "towns and farms of every kind", Known: "the most numerous of the peoples, and the least alike among themselves"},
	{Key: "elf", Name: "elf", Plural: "elves", Adjective: "elven", Years: 700, Stature: "tall and slight, with pointed ears",
		Homes: "halls and tree-towns in old woods, built so as to be hard to find", Known: "singers, archers and keepers of long grudges, who count a century as others count a season",
		likes: map[uint8]float64{wildlife.HabForest: 1, wildlife.HabRainforest: 0.8, wildlife.HabBoreal: 0.7, wildlife.HabDryForest: 0.7}},
	{Key: "dwarf", Name: "dwarf", Plural: "dwarves", Adjective: "dwarven", Years: 250, Stature: "short and broad, and bearded",
		Homes: "holds cut into the rock, with the forges deepest", Known: "miners, smiths and masons, who forget neither a debt nor a favour",
		likes: map[uint8]float64{wildlife.HabAlpine: 1, wildlife.HabColdDesert: 0.5, wildlife.HabScrub: 0.35, wildlife.HabTundra: 0.3, wildlife.HabBoreal: 0.25}},
	{Key: "orc", Name: "orc", Plural: "orcs", Adjective: "orcish", Years: 50, Stature: "heavy and tusked, grey or green of skin",
		Homes: "walled camps and hill forts, moved when the grazing fails", Known: "riders and raiders, who hold that land belongs to whoever can keep it",
		likes: map[uint8]float64{wildlife.HabSteppe: 1, wildlife.HabColdDesert: 0.8, wildlife.HabScrub: 0.5, wildlife.HabHotDesert: 0.5, wildlife.HabTundra: 0.4}},
	{Key: "halfling", Name: "halfling", Plural: "halflings", Adjective: "halfling", Years: 100, Stature: "half the height of a human, and barefoot",
		Homes: "low turf-roofed villages among gardens and orchards", Known: "farmers, brewers and cooks, who go to war seldom and are hard to shift when they do",
		likes: map[uint8]float64{wildlife.HabGrassland: 1, wildlife.HabForest: 0.4, wildlife.HabScrub: 0.3, wildlife.HabWetland: 0.2}},
	{Key: "goblin", Name: "goblin", Plural: "goblins", Adjective: "goblin", Years: 40, Stature: "small and wiry, with wide ears and sharp teeth",
		Homes: "warrens under hills and in the roots of marshes, a tunnel for every door", Known: "tinkers, trappers and thieves, who are many and would rather outlast an enemy than beat him",
		likes: map[uint8]float64{wildlife.HabWetland: 1, wildlife.HabScrub: 0.6, wildlife.HabAlpine: 0.5, wildlife.HabDryForest: 0.4, wildlife.HabBoreal: 0.3}},
	{Key: "gnome", Name: "gnome", Plural: "gnomes", Adjective: "gnomish", Years: 350, Stature: "small and neat, with long noses and clever hands",
		Homes: "burrow-towns under wooded hills, every house with a workshop", Known: "clockmakers, gem-cutters and keepers of records, who bargain for the pleasure of it",
		likes: map[uint8]float64{wildlife.HabForest: 0.7, wildlife.HabAlpine: 0.6, wildlife.HabBoreal: 0.6, wildlife.HabGrassland: 0.3}},
	{Key: "giant", Name: "giant", Plural: "giants", Adjective: "giantish", Years: 150, Stature: "twice the height of a human, and slow to anger",
		Homes: "steadings of whole tree-trunks and unhewn stone, a day's walk apart", Known: "herders of great beasts, who trade by the ox-load and speak seldom",
		likes: map[uint8]float64{wildlife.HabTundra: 1, wildlife.HabIce: 1, wildlife.HabAlpine: 0.8, wildlife.HabBoreal: 0.7}},
	{Key: "lizardfolk", Name: "lizardfolk", Plural: "lizardfolk", Adjective: "lizardfolk", Years: 80, Stature: "scaled and long-tailed, and slow in the cold",
		Homes: "stilt towns over the water, and stone terraces laid out to catch the sun", Known: "fishers and star-counters, patient past the understanding of the warm-blooded",
		likes: map[uint8]float64{wildlife.HabRainforest: 1, wildlife.HabWetland: 0.9, wildlife.HabHotDesert: 0.6, wildlife.HabSavanna: 0.4}},
	{Key: "centaur", Name: "centaur", Plural: "centaurs", Adjective: "centaur", Years: 70, Stature: "a horse's body under a human's, taller than a rider",
		Homes: "tent-towns that follow the grass, and fairgrounds where the herds meet", Known: "archers, horse-breeders and tellers of the stars, who think walls are for the dead",
		likes: map[uint8]float64{wildlife.HabSavanna: 1, wildlife.HabSteppe: 0.9, wildlife.HabGrassland: 0.8}},
	{Key: "catfolk", Name: "catfolk", Plural: "catfolk", Adjective: "catfolk", Years: 60, Stature: "lithe and furred, with a cat's eyes and tail",
		Homes: "flat-roofed towns built for the cool of the night", Known: "caravaners, jewellers and duellists, who sleep through the heat and trade by lamplight",
		likes: map[uint8]float64{wildlife.HabHotDesert: 1, wildlife.HabSavanna: 0.9, wildlife.HabScrub: 0.6, wildlife.HabDryForest: 0.5}},
	{Key: "birdfolk", Name: "birdfolk", Plural: "birdfolk", Adjective: "birdfolk", Years: 45, Stature: "light-boned, beaked and feathered, with wings that carry them on a good wind",
		Homes: "cliff towns reached by air or by ladder", Known: "messengers, lookouts and weather-readers, who cannot keep a secret or abide a roof",
		likes: map[uint8]float64{wildlife.HabAlpine: 0.9, wildlife.HabColdDesert: 0.5, wildlife.HabTundra: 0.4, wildlife.HabScrub: 0.4}},
	{Key: "minotaur", Name: "minotaur", Plural: "minotaurs", Adjective: "minotaur", Years: 60, Stature: "bull-headed and horned, a head taller than a human",
		Homes: "walled towns of winding streets, in which no stranger finds the way twice", Known: "builders, wrestlers and keepers of their word, who settle a quarrel head to head",
		likes: map[uint8]float64{wildlife.HabScrub: 1, wildlife.HabAlpine: 0.5, wildlife.HabSavanna: 0.4, wildlife.HabSteppe: 0.4}},
	{Key: "faun", Name: "faun", Plural: "fauns", Adjective: "faun", Years: 90, Stature: "goat-legged and horned, the height of a human",
		Homes: "villages scattered through vineyard and wood, with more shrines than fences", Known: "pipers, vintners and herdsmen, who keep every feast and few appointments",
		likes: map[uint8]float64{wildlife.HabScrub: 0.8, wildlife.HabForest: 0.8, wildlife.HabDryForest: 0.8, wildlife.HabGrassland: 0.4}},
}

// Races are the peoples there are, the humans first.
func Races() []Race { return append([]Race(nil), races...) }

// RaceOf is a race by its key, and false for none of that name.
func RaceOf(key string) (Race, bool) {
	for _, r := range races {
		if r.Key == key {
			return r, true
		}
	}
	return madeOf(key)
}

// Title is a race as a heading has it: "Dwarves".
func (r Race) Title() string { return strings.ToUpper(r.Plural[:1]) + r.Plural[1:] }

// Line tells a race in a few sentences, for a book.
func (r Race) Line() string {
	up := func(s string) string { return strings.ToUpper(s[:1]) + s[1:] }
	line := up(r.Stature) + "; a long life among them is " + strconv.Itoa(r.Years) + " years. They live in " + r.Homes + ". " + up(r.Known) + "."
	if r.Made {
		line += " They arose in " + r.Cradle + ": " + strings.Join(r.Adaptations, " ") + " " + r.Senses + " " + r.Diet + " " + r.Breeding
	}
	return line
}

// Folk is one culture and the race its people are.
type Folk struct {
	Culture int    `json:"culture"`
	Name    string `json:"name"`
	Race    string `json:"race"`
}

// Input is what the peoples are read from. Habitat is each cell's habitat,
// as a bestiary has it.
type Input struct {
	Seed      uint64
	Countries *world.Countries
	Habitat   []uint8
	// Made gives the world peoples of its own in place of those of the
	// tales: see Made.
	Made bool
}

// Humans is a world in which every culture is human.
func Humans(co *world.Countries) []Folk {
	if co == nil {
		return nil
	}
	out := make([]Folk, len(co.Cultures))
	for i, c := range co.Cultures {
		out[i] = Folk{Culture: c.ID, Name: c.Name, Race: Human}
	}
	return out
}

// share is how many of a world's cultures are not human.
const share = 0.5

// Assign says what race each culture is, in the order of the cultures. About
// half stay human. The others go to the peoples their country suits best:
// the culture with the most mountain to the dwarves, the one deepest in the
// woods to the elves. A culture that branched from another is often of its
// race. A world with one culture is human.
func Assign(in Input) []Folk {
	co := in.Countries
	out := Humans(co)
	k := len(out)
	if k < 2 || len(co.Culture) != len(in.Habitat) {
		return out
	}
	g := grid.Get(co.Level)
	if g.N != len(co.Culture) {
		return out
	}
	// How much of each culture's land is each habitat.
	habs := len(wildlife.Habitats)
	land := make([][]float64, k+1)
	for i := range land {
		land[i] = make([]float64, habs)
	}
	area := make([]float64, k+1)
	for c, id := range co.Culture {
		if id == world.CultureWater || id == world.CultureNone || int(id) > k || int(in.Habitat[c]) >= habs {
			continue
		}
		a := float64(g.Area[c])
		land[id][in.Habitat[c]] += a
		area[id] += a
	}
	tag := func(s string) uint64 {
		h := fnv.New64a()
		h.Write([]byte(s))
		return h.Sum64()
	}
	// suits is how well a culture's country suits a race: by how much of it
	// is ground the race likes, and by how it stands among the cultures.
	others := races[1:]
	if in.Made {
		others = Made(in.Seed)
	}
	suits := make([][]float64, len(others))
	for ri, r := range others {
		suits[ri] = make([]float64, k+1)
		most := 0.0
		for id := 1; id <= k; id++ {
			if area[id] <= 0 {
				continue
			}
			for h, like := range r.likes {
				suits[ri][id] += like * land[id][h] / area[id]
			}
			most = math.Max(most, suits[ri][id])
		}
		// Which peoples a world has is a matter of luck as well as of land.
		luck := 0.6 + 0.8*rand.New(rand.NewPCG(in.Seed, tag("race/"+r.Key))).Float64()
		for id := 1; id <= k; id++ {
			if most > 0 {
				here := rand.New(rand.NewPCG(in.Seed, tag("folk/"+r.Key)^uint64(uint32(co.Cultures[id-1].Hearth))<<1))
				suits[ri][id] = (0.5*suits[ri][id] + 0.5*suits[ri][id]/most) * luck * (0.85 + 0.3*here.Float64())
			}
		}
	}
	want := min(max(int(math.Round(share*float64(k))), 1), k-1)
	// A race has one culture, and a second only when the world has more
	// cultures to share out than there are races.
	limit := 1 + (want-1)/len(others)
	used := make([]int, len(others))
	race := make([]int, k+1) // 0 human, else 1 + the index in others
	kin := func(id, ri int) bool {
		c := co.Cultures[id-1]
		if p := c.Parent; p >= 1 && p <= k && race[p] == ri+1 {
			return true
		}
		for _, o := range co.Cultures {
			if o.Parent == id && o.ID >= 1 && o.ID <= k && race[o.ID] == ri+1 {
				return true
			}
		}
		return false
	}
	for n := 0; n < want; n++ {
		best, at, as := 0.0, 0, 0
		for ri := range others {
			for id := 1; id <= k; id++ {
				if race[id] != 0 {
					continue
				}
				v := suits[ri][id]
				// A people that branched from another is often of its kind,
				// and a race may have one culture more for it.
				switch {
				case kin(id, ri) && used[ri] <= limit:
					v *= 1.3
				case used[ri] >= limit:
					continue
				}
				if v > best {
					best, at, as = v, id, ri
				}
			}
		}
		if at == 0 {
			break
		}
		race[at] = as + 1
		used[as]++
	}
	for id := 1; id <= k; id++ {
		if race[id] != 0 {
			out[id-1].Race = others[race[id]-1].Key
		}
	}
	return out
}
