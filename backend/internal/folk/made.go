package folk

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"

	"planet/internal/wildlife"
)

// The peoples of the tales are the same in every world: an elf is an elf.
// A world can instead have peoples of its own. Each is made for one kind of
// country, the ground it arose on, and put together part by part: a stock
// (furred, scaled, feathered, damp-skinned, plated or thick-hided), a size
// and a build, its limbs, what marks its head, the senses it leans on, what
// it eats, how it breeds and how long it lives. What its country asked of
// it is written into the body, so no two worlds have the same peoples, and
// the people of the high mountains of one are not those of another.
//
// A made race is found by its key like any other: the key carries the
// world's seed and the race's number, and the race is made again from them.

// cradle is a kind of country a people can have arisen in.
type cradle struct {
	name  string // "the high mountains"
	likes map[uint8]float64
	// colours are what the country has made of their skin, fur or scales.
	colours []string
	// fits are what the country asked of the body; homes what they live in.
	fits  []string
	homes []string
	// crafts are what the others know them for.
	crafts []string
	// builds is the fantasy race whose towns theirs are laid out like, with
	// what their keep and their temples are called.
	builds, keep, temple string
	// woods says they leave their woods standing, hold how hard their land
	// is to take, and wet that the damp-skinned can live there.
	woods bool
	hold  float64
	wet   bool
	cold  bool
}

var cradles = []cradle{
	{name: "the high mountains", likes: map[uint8]float64{wildlife.HabAlpine: 1, wildlife.HabTundra: 0.4, wildlife.HabBoreal: 0.4, wildlife.HabColdDesert: 0.4},
		colours: []string{"slate grey", "the grey-brown of scree", "white in winter and dun in summer"},
		fits:    []string{"a chest half as deep again as a lowlander's, for the thin air", "blood so thick with red that their lips are nearly black", "feet that grip rock like hands", "they neither sicken nor tire at heights where others faint"},
		homes:   []string{"terraced towns cut into the mountainside, each roof the next street", "halls driven into the rock, with the herds wintered inside", "towers on the passes, a day's climb apart and in sight of each other"},
		crafts:  []string{"masons", "miners", "guides over the passes", "smiths"},
		builds:  "dwarf", keep: "The High Hold", temple: "Hall of the Peaks", hold: 2, cold: true},
	{name: "the old forests", likes: map[uint8]float64{wildlife.HabForest: 1, wildlife.HabBoreal: 0.7, wildlife.HabDryForest: 0.6, wildlife.HabRainforest: 0.4},
		colours: []string{"dappled green and brown", "the grey of beech bark", "russet, darker along the back"},
		fits:    []string{"long fingers and a grip that holds their whole weight from one hand", "they move through undergrowth without a sound", "eyes that make use of the green half-light under the leaves", "they can tell a tree's kind and age by the feel of its bark"},
		homes:   []string{"towns built up in the crowns, joined by walkways no stranger finds from the ground", "halls roofed with living boughs, trained over generations", "clearings no wider than a tree's fall, each with a few houses"},
		crafts:  []string{"foresters", "bowyers", "carvers", "herbalists"},
		builds:  "elf", keep: "The Elder Bough", temple: "Glade", woods: true, hold: 1.5},
	{name: "the open steppe", likes: map[uint8]float64{wildlife.HabSteppe: 1, wildlife.HabGrassland: 0.7, wildlife.HabColdDesert: 0.5, wildlife.HabSavanna: 0.4},
		colours: []string{"the dun of dry grass", "tawny, with a dark stripe down the spine", "pale gold"},
		fits:    []string{"legs that carry them at a run from dawn to dusk", "eyes that pick out a rider at a day's distance", "they sleep in snatches, a quarter of an hour at a time", "they sweat almost nothing, and drink once a day"},
		homes:   []string{"camps of felt tents that follow the herds, with one fixed town for the winter", "wagon-towns that are never twice in one place", "rings of low houses around a well, left empty half the year"},
		crafts:  []string{"herders", "riders", "trackers", "leatherworkers"},
		builds:  "orc", keep: "The Great Ring", temple: "Wind Cairn", hold: 0.8},
	{name: "the hot deserts", likes: map[uint8]float64{wildlife.HabHotDesert: 1, wildlife.HabScrub: 0.5, wildlife.HabSavanna: 0.5, wildlife.HabColdDesert: 0.3},
		colours: []string{"the colour of sand", "ochre, paler on the belly", "dark bronze"},
		fits:    []string{"they go ten days without water, and then drink a tenth of their weight", "large thin ears that shed the day's heat", "a clear inner eyelid against blown sand", "they are awake at dusk and dawn, and sleep through noon and midnight"},
		homes:   []string{"towns dug down around a well, cool at noon, with only the wind-towers above ground", "walled gardens strung along a dry river", "cliff houses facing away from the sun"},
		crafts:  []string{"caravan masters", "well-diggers", "star-readers", "glassmakers"},
		builds:  "lizardfolk", keep: "The Deep Well", temple: "Sun Terrace", hold: 1.3},
	{name: "the marshes and river mouths", likes: map[uint8]float64{wildlife.HabWetland: 1, wildlife.HabRainforest: 0.5, wildlife.HabGrassland: 0.3, wildlife.HabForest: 0.3},
		colours: []string{"mottled olive", "the brown of peat water", "green-black, pale beneath"},
		fits:    []string{"webbed hands and feet", "they hold a breath for a quarter of an hour", "nostrils that close under water", "skin that takes no harm from a month of wet"},
		homes:   []string{"stilt towns over the water, reached by boat or not at all", "floating villages of reed, poled to new moorings with the seasons", "mounds raised above the flood, each with one great house"},
		crafts:  []string{"boatmen", "fishers", "reed-weavers", "eel-catchers"},
		builds:  "lizardfolk", keep: "The Long House", temple: "Still Pool", hold: 1.6, wet: true},
	{name: "the rainforest", likes: map[uint8]float64{wildlife.HabRainforest: 1, wildlife.HabDryForest: 0.6, wildlife.HabWetland: 0.4, wildlife.HabSavanna: 0.3},
		colours: []string{"deep green with yellow markings", "black with bands of bright colour", "the red-brown of wet bark"},
		fits:    []string{"a tail or toes that grip a branch as well as a hand", "they shed the heat through bare patches at the throat and wrists", "a voice that carries a league through the trees", "they take no harm from fruits and frogs that would kill another people"},
		homes:   []string{"platform towns in the canopy, with gardens on the forest floor below", "long houses on the river bank, a clan to each", "towns of raised earth and timber, hidden a mile back from every river"},
		crafts:  []string{"poisoners", "gardeners", "dyers", "drummers"},
		builds:  "elf", keep: "The Canopy Hall", temple: "Rain Court", woods: true, hold: 1.5, wet: true},
	{name: "the cold north", likes: map[uint8]float64{wildlife.HabTundra: 1, wildlife.HabBoreal: 0.7, wildlife.HabAlpine: 0.4, wildlife.HabColdDesert: 0.3},
		colours: []string{"white, grey along the back", "cream in winter and brown in summer", "silver-grey"},
		fits:    []string{"a finger's depth of fat under the skin", "they sleep through the darkest month, a household together", "broad feet that carry them over snow", "they are at ease in cold that kills a human in an hour"},
		homes:   []string{"sunken houses roofed with turf and bone, entered from above", "winter halls where a whole clan sleeps around one fire", "camps on the ice in winter and on the shore in summer"},
		crafts:  []string{"hunters", "trappers", "ice-fishers", "bone-carvers"},
		builds:  "giant", keep: "The Winter Hall", temple: "Sky Stone", hold: 1.7, cold: true},
	{name: "the dry hills", likes: map[uint8]float64{wildlife.HabScrub: 1, wildlife.HabDryForest: 0.6, wildlife.HabSavanna: 0.4, wildlife.HabGrassland: 0.3},
		colours: []string{"terracotta", "olive-brown", "the grey-green of sage"},
		fits:    []string{"they climb a cliff as others walk a road", "a stomach that makes a meal of thorn and bitter leaf", "they smell rain a day before it falls", "hard pads on hand and foot"},
		homes:   []string{"hill towns of stone, each house built against the next for shade", "terraced villages among olive and vine", "walled farmsteads, a family and its kin to each"},
		crafts:  []string{"vintners", "potters", "goatherds", "masons"},
		builds:  "minotaur", keep: "The Hill Court", temple: "High Altar", hold: 1.3},
	{name: "the savanna", likes: map[uint8]float64{wildlife.HabSavanna: 1, wildlife.HabGrassland: 0.6, wildlife.HabDryForest: 0.5, wildlife.HabHotDesert: 0.3},
		colours: []string{"tawny with darker rosettes", "red-brown, striped across the flanks", "the gold of dry grass"},
		fits:    []string{"they stand a head above the grass and see over it", "they run down anything on two or four legs, given a day", "they stand the noon sun bareheaded", "they hear the herds through the ground"},
		homes:   []string{"kraals of thorn and clay, moved when the grazing is done", "towns under the great trees, one tree to a clan", "walled cattle-towns, the herds inside at night"},
		crafts:  []string{"cattle-keepers", "hunters", "runners", "storytellers"},
		builds:  "centaur", keep: "The Herd Ring", temple: "Rain Tree", hold: 0.9},
	{name: "the green lowlands", likes: map[uint8]float64{wildlife.HabGrassland: 1, wildlife.HabForest: 0.6, wildlife.HabWetland: 0.3, wildlife.HabSteppe: 0.3},
		colours: []string{"brown, lighter at the throat", "fawn", "grey, with a pale blaze on the face"},
		fits:    []string{"they thrive on grain and greens alone", "they put on fat in autumn and live on it till spring", "hands fine enough to thread a needle in the dark", "they take few of the fevers that crowded places breed"},
		homes:   []string{"low houses in gardens and orchards, with more hedges than walls", "villages around a green, with the barns larger than the houses", "market towns at the fords, a day's walk apart"},
		crafts:  []string{"farmers", "brewers", "weavers", "millers"},
		builds:  "halfling", keep: "The Moot Hall", temple: "Harvest Hall", hold: 1.2},
}

// stock is the manner of creature a people is.
type stock struct {
	name string
	// cover is what they are covered in, to follow a colour: "fur".
	cover string
	// eggs says they lay; warm that they suit the cold; wet that they must
	// live by water.
	eggs, warm, wet bool
	heads           []string
	years           float64
}

var stocks = []stock{
	{name: "furred", cover: "short fur", warm: true, years: 1,
		heads: []string{"a short muzzle and ears that turn to a sound", "long whiskers and large dark eyes", "small curved horns", "tusks that show when they speak", "a mane from brow to shoulder"}},
	{name: "scaled", cover: "fine scales", eggs: true, years: 1.4,
		heads: []string{"a bony crest that flushes with their temper", "a frill they raise in anger", "slit nostrils and no outer ears", "eyes that move each by itself", "a ridge of spines from brow to nape"}},
	{name: "feathered", cover: "close feathers", eggs: true, warm: true, years: 0.8,
		heads: []string{"a crest of long plumes", "a hard beak in place of lips", "eyes set wide, that see nearly behind them", "a bare, bright-coloured throat", "ear tufts that tell their mood"}},
	{name: "damp-skinned", cover: "smooth damp skin", eggs: true, wet: true, years: 0.9,
		heads: []string{"wide mouths and eyes set high on the head", "a throat sac that swells when they call", "feathery gills behind the jaw that they keep through life", "no outer ears, and a drum of skin where one would be", "barbels at the corners of the mouth"}},
	{name: "plated", cover: "jointed plates of horn", eggs: true, years: 1.2,
		heads: []string{"a brow plate like a helm", "feelers that taste the air", "a face no stranger can read", "mouth-parts that click when they speak", "eyes of many facets"}},
	{name: "thick-hided", cover: "a thick hairless hide", warm: true, years: 1.6,
		heads: []string{"a heavy brow and a wide flat nose", "a short trunk they use as a third hand", "a horn on the nose", "ears like fans", "small eyes and a keen nose"}},
}

// size is how large a people is.
type size struct {
	tall   string
	years  float64
	weight float64 // against a human
}

var sizes = []size{
	{tall: "knee-high to a human", years: 0.6, weight: 0.15},
	{tall: "a head shorter than a human", years: 0.85, weight: 0.6},
	{tall: "of a human's height", years: 1, weight: 1},
	{tall: "a head taller than a human", years: 1.25, weight: 1.6},
	{tall: "half as tall again as a human", years: 1.8, weight: 3},
}

var (
	builds = []string{"slight", "wiry", "stocky", "broad", "long-limbed"}
	limbs  = []string{"", "", "", "", "four arms, the lower pair small and deft", "a long tail that balances them at a run", "legs that bend backward like a bird's", "a tail that grips like a hand", "arms that reach to the knee", "a second thumb on each hand"}
	senses = []string{"They see by starlight as others see by day.", "They know one another, and every stranger, by scent.", "They hear a whisper across a field.", "They feel a footfall through the ground.", "They see the warmth of a living body in the dark.", "They taste the air, and know what passed an hour ago.", "They feel a storm coming a day ahead."}
	diets  = []struct {
		eats string
		war  float64
	}{
		{"They eat no flesh at all.", -0.3}, {"They eat no flesh at all.", -0.3},
		{"They eat anything, as humans do.", 0}, {"They eat anything, as humans do.", 0}, {"They eat anything, as humans do.", 0},
		{"They eat little but meat and fish.", 0.3}, {"They eat little but meat and fish.", 0.3},
		{"They eat once in three days, and then until they cannot move.", 0.1},
	}
	quirks = []string{"never sit with their backs to a door", "count in twelves and reckon faster than anyone", "will not be hurried", "give their true names to no one outside the household", "remember every debt for three generations", "sing as they work and fall silent when they are angry", "cannot abide a lie, and tell none", "bargain for the pleasure of it", "hold that the dead are still of the household", "laugh at what frightens them"}
	raids  = []string{"overran", "swept over", "fell upon", "stormed"}
)

// made is the peoples of the worlds last asked for, by seed. Making them is
// cheap, so it holds few: a server that draws world after world must not
// keep the peoples of every one, and when it is full it starts again.
var made = struct {
	sync.Mutex
	of map[uint64][]Race
}{of: map[uint64][]Race{}}

// madeKept is how many worlds' peoples are kept.
const madeKept = 64

// madePrefix begins the key of a made race.
const madePrefix = "kin"

// Made are the peoples made for a world, one for each kind of country, in
// an order of the world's own.
func Made(seed uint64) []Race {
	made.Lock()
	got, ok := made.of[seed]
	made.Unlock()
	if ok {
		return append([]Race(nil), got...)
	}
	r := rand.New(rand.NewPCG(seed, 0x6b696e666f6c6b))
	out := make([]Race, 0, len(cradles))
	names := map[string]bool{}
	for _, rc := range races {
		names[rc.Name] = true
	}
	for i, ci := range r.Perm(len(cradles)) {
		c := cradles[ci]
		pick := func(of []string) string { return of[r.IntN(len(of))] }
		// The stock: the damp-skinned only by water, the warm stocks more
		// often in the cold.
		var st stock
		for {
			st = stocks[r.IntN(len(stocks))]
			if st.wet && !c.wet {
				continue
			}
			if c.cold && !st.warm && r.Float64() < 0.8 {
				continue
			}
			break
		}
		sz := sizes[min(max(int(r.NormFloat64()*1.1+2.5), 0), len(sizes)-1)]
		diet := diets[r.IntN(len(diets))]
		rc := Race{Key: madePrefix + strconv.FormatUint(seed, 36) + "-" + strconv.Itoa(i+1), Made: true, Cradle: c.name, likes: c.likes,
			builds: c.builds, keep: c.keep, temple: c.temple, woods: c.woods}
		for {
			rc.Name = madeName(r)
			if !names[rc.Name] {
				names[rc.Name] = true
				break
			}
		}
		rc.Plural = rc.Name
		rc.Adjective = rc.Name + "i"
		if strings.ContainsRune("aeiou", rune(rc.Name[len(rc.Name)-1])) {
			rc.Adjective = rc.Name + "n"
		}
		// The body.
		colour := pick(c.colours)
		rc.Stature = fmt.Sprintf("%s and %s, covered in %s (%s), with %s", sz.tall, pick(builds), st.cover, colour, pick(st.heads))
		if limb := pick(limbs); limb != "" {
			rc.Stature += " and " + limb
		}
		rc.Senses = pick(senses)
		rc.Diet = diet.eats
		// What the country asked of them: two things, in the table's order.
		a := r.IntN(len(c.fits))
		b := (a + 1 + r.IntN(len(c.fits)-1)) % len(c.fits)
		for _, k := range []int{min(a, b), max(a, b)} {
			fit := c.fits[k]
			if !strings.HasPrefix(fit, "they ") {
				fit = "they have " + fit
			}
			rc.Adaptations = append(rc.Adaptations, strings.ToUpper(fit[:1])+fit[1:]+".")
		}
		// How long they live, and how they breed: the large and the scaled
		// live long, and the long-lived bear few and late.
		years := 70 * sz.years * st.years * math.Exp(r.NormFloat64()*0.35)
		rc.Years = int(math.Round(math.Min(math.Max(years, 25), 400)/5) * 5)
		grown := max(int(math.Round(float64(rc.Years)*(0.16+0.08*r.Float64()))), 4)
		switch {
		case st.wet:
			rc.Breeding = fmt.Sprintf("They spawn in still water, some hundreds of eggs to a mother, and the young live in the water for their first %s; few of them come out. One is grown at %d.", []string{"year", "two years", "three years"}[r.IntN(3)], grown)
		case st.eggs && rc.Years < 90:
			rc.Breeding = fmt.Sprintf("They lay a clutch of %s every year or two, brooded by the whole household in turn. One is grown at %d.", []string{"three or four eggs", "four to six eggs", "two eggs"}[r.IntN(3)], grown)
		case st.eggs:
			rc.Breeding = fmt.Sprintf("They lay a single egg, seldom more than %s in a life, and it is never left alone until it hatches. One is grown at %d.", []string{"four", "five", "three"}[r.IntN(3)], grown)
		case rc.Years >= 110:
			rc.Breeding = fmt.Sprintf("They bear one child at a time, %s years apart, after a carrying of %d months. One is grown at %d.", []string{"ten or twelve", "seven or eight", "twenty"}[r.IntN(3)], 9+int(8*sz.weight), grown)
		case sz.weight < 0.5:
			rc.Breeding = fmt.Sprintf("They bear litters of %s after a carrying of four months, and a mother may raise twenty in her life. One is grown at %d.", []string{"three or four", "two or three", "four to six"}[r.IntN(3)], grown)
		default:
			rc.Breeding = fmt.Sprintf("They bear one child at a time, or twins, after a carrying of %d months, and the young are %s. One is grown at %d.", 6+int(4*sz.weight), []string{"carried in a pouch for a year after", "on their feet within the day", "helpless for two years", "raised by the mother's kin, not by the pair"}[r.IntN(4)], grown)
		}
		rc.Homes = pick(c.homes)
		ca := r.IntN(len(c.crafts))
		cb := (ca + 1 + r.IntN(len(c.crafts)-1)) % len(c.crafts)
		rc.Known = fmt.Sprintf("%s and %s of %s, who %s", c.crafts[ca], c.crafts[cb], c.name, pick(quirks))
		// How they bear themselves among the states.
		war := 1 + diet.war + 0.12*(math.Log2(sz.weight)) + 0.2*r.NormFloat64()
		rc.temper = Bearing{War: math.Round(math.Min(math.Max(war, 0.4), 1.7)*10) / 10, Hold: c.hold}
		if rc.temper.War >= 1.3 {
			rc.temper.Raid = pick(raids)
		}
		out = append(out, rc)
	}
	made.Lock()
	if len(made.of) >= madeKept {
		clear(made.of)
	}
	made.of[seed] = out
	made.Unlock()
	return append([]Race(nil), out...)
}

// madeName makes the name of a people: two syllables, or three.
func madeName(r *rand.Rand) string {
	onsets := []string{"v", "th", "k", "s", "m", "r", "l", "n", "dr", "sh", "t", "h", "z", "br", "g", "y", "kh", "f", "d", "p"}
	vowels := []string{"a", "e", "i", "o", "u", "a", "e", "ae", "ou", "ai"}
	codas := []string{"n", "r", "l", "th", "sh", "k", "m", "s", "", "", "rn", "l"}
	var b strings.Builder
	n := 2
	if r.Float64() < 0.25 {
		n = 3
	}
	// No sound twice in a name: "thaithaeth" is hard to say.
	used := map[string]bool{}
	fresh := func(of []string) string {
		for {
			s := of[r.IntN(len(of))]
			if s == "" || !used[s] {
				used[s] = true
				return s
			}
		}
	}
	for i := 0; i < n; i++ {
		b.WriteString(fresh(onsets))
		b.WriteString(fresh(vowels))
		if i == n-1 || r.Float64() < 0.25 {
			b.WriteString(fresh(codas))
		}
	}
	return b.String()
}

// madeOf is a made race by its key, and false for a key that is not one.
func madeOf(key string) (Race, bool) {
	if !strings.HasPrefix(key, madePrefix) {
		return Race{}, false
	}
	seedText, number, ok := strings.Cut(key[len(madePrefix):], "-")
	if !ok {
		return Race{}, false
	}
	seed, err := strconv.ParseUint(seedText, 36, 64)
	n, err2 := strconv.Atoi(number)
	if err != nil || err2 != nil || n < 1 || n > len(cradles) {
		return Race{}, false
	}
	return Made(seed)[n-1], true
}

// Among are the races the peoples of a world are of: the humans first, then
// the peoples of the tales in their order, then the world's own.
func Among(kin []Folk) []Race {
	has := map[string]bool{}
	for _, f := range kin {
		has[f.Race] = true
	}
	var out []Race
	for _, rc := range races {
		if has[rc.Key] {
			out = append(out, rc)
			delete(has, rc.Key)
		}
	}
	for _, f := range kin {
		if has[f.Race] {
			if rc, ok := madeOf(f.Race); ok {
				out = append(out, rc)
			}
			delete(has, f.Race)
		}
	}
	return out
}

// Town is how a race lays out its towns: the fantasy race whose manner it
// builds in, and what its keep and its temples are called. A race of the
// tales builds in its own manner, and humans in none.
func (r Race) Town() (like, keep, temple string) {
	if r.Made {
		return r.builds, r.keep, r.temple
	}
	return r.Key, "", ""
}

// KeepsWoods says the people of a race leave their woods standing.
func KeepsWoods(key string) bool {
	if key == "elf" || key == "faun" {
		return true
	}
	rc, ok := madeOf(key)
	return ok && rc.woods
}

// Country is the habitats a race is at home in, as a bestiary numbers
// them, in order.
func (r Race) Country() []uint8 {
	var out []uint8
	for h := range wildlife.Habitats {
		if r.likes[uint8(h)] >= 0.5 {
			out = append(out, uint8(h))
		}
	}
	return out
}
