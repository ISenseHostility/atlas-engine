package wildlife

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

// Kinds no list foresaw. The beasts of forms.go are shapes a reader knows:
// an antelope, an owl. A world may also be asked for life of its own: kinds
// put together part by part from a way of moving, a covering, a mark that
// sets them apart and a way of making a living, so that each world's are
// different and none is a beast of ours under another name.

// plan is how a made kind is put together.
type plan struct {
	noun string
	// limbs is how it gets about, covering what it is clad in, mark what
	// sets it apart and role how it makes its living.
	limbs, covering, mark, role string
	// guild is what it eats, in the food web's words, and massKg how heavy
	// a grown one is.
	guild  string
	massKg float64
	sea    bool
	// eggs says it lays them; litter is how many young at a time.
	eggs   bool
	litter int
}

type strangeRole struct {
	noun, guild string
	// does is what it does for a living, in a clause.
	does string
	// habs is the ground it can live on, sea whether that is water.
	habs   []uint8
	sea    bool
	danger int
	// lo and hi bound its weight, kg.
	lo, hi float64
	meet   string
}

var strangeRoles = []strangeRole{
	{"grazer", GuildGrazer, "crops the ground cover in herds", habs(HabSteppe, HabGrassland, HabSavanna, HabTundra, HabScrub), false, 0, 60, 900, "A herd of %s moving across the open ground, all turning at once"},
	{"browser", GuildBrowser, "strips leaves from the high branches", habs(HabForest, HabDryForest, HabRainforest, HabSavanna, HabBoreal), false, 1, 150, 2500, "A %s pulling down a branch, and the tree shaking"},
	{"stalker", GuildPredator, "lies in wait and kills with one rush", habs(HabForest, HabRainforest, HabSavanna, HabScrub, HabSteppe, HabBoreal, HabAlpine), false, 2, 30, 350, "The tracks of a %s over the travellers' own from the morning"},
	{"runner", GuildPredator, "runs its prey down in the open, in relays", habs(HabSteppe, HabGrassland, HabSavanna, HabHotDesert, HabColdDesert, HabTundra), false, 2, 15, 90, "A line of %s on a ridge, keeping pace and waiting"},
	{"digger", GuildOmnivore, "tunnels for roots and grubs, and seldom comes up by day", habs(HabSteppe, HabGrassland, HabHotDesert, HabColdDesert, HabScrub, HabTundra), false, 0, 2, 60, "Ground so mined by %s that a horse cannot be trusted on it"},
	{"climber", GuildFruit, "lives in the canopy on fruit and shoots", habs(HabRainforest, HabForest, HabDryForest), false, 0, 3, 45, "A troop of %s overhead, dropping husks"},
	{"glider", GuildInsect, "launches at dusk and takes insects on the wing", habs(HabRainforest, HabForest, HabDryForest, HabBoreal, HabAlpine, HabWetland), false, 0, 0.1, 6, "%s crossing the gap between the trees at dusk, one after another"},
	{"wader", GuildFisher, "stands in the shallows and spears what swims past", habs(HabWetland, HabLake, HabWarmCoast, HabCoolCoast), false, 1, 4, 120, "A %s standing in the shallows, so still it is taken for a stump"},
	{"scavenger", GuildScavenger, "follows the hunters and cracks what they leave", habs(HabSavanna, HabSteppe, HabHotDesert, HabColdDesert, HabTundra, HabScrub), false, 1, 8, 80, "%s waiting at a distance for something to finish dying"},
	{"creeper", GuildDecomposer, "works through the litter and turns it to soil", habs(HabRainforest, HabForest, HabWetland, HabBoreal, HabDryForest), false, 0, 0.01, 4, "The forest floor moving: %s, by the thousand"},
	{"swimmer", GuildPredator, "hunts the shoals by speed", habs(HabDeep, HabWarmCoast, HabCoolCoast, HabPolarSea), true, 2, 40, 3000, "The fins of %s cutting through a shoal, and the birds over them"},
	{"drifter", GuildFilter, "hangs in the current and sieves it", habs(HabDeep, HabWarmCoast, HabCoolCoast, HabPolarSea), true, 0, 0.5, 400, "The sea thick with %s for a mile, and the boat pushing through them"},
	{"reefer", GuildGrazer, "scrapes weed from the rocks", habs(HabWarmCoast, HabCoolCoast), true, 0, 1, 200, "%s grazing the weed at low water, their backs awash"},
	{"leaper", GuildSeed, "feeds on seed heads and clears a fence at a bound", habs(HabGrassland, HabSteppe, HabScrub, HabSavanna, HabHotDesert), false, 0, 0.5, 40, "%s going off through the grass in bounds higher than a man"},
}

type strangeMark struct {
	noun, says, part string
	// worth is what people have of it, a clause.
	worth string
}

var strangeMarks = []strangeMark{
	{"sailback", "a tall sail of skin on spines down its back, which it turns to the sun to warm and to the wind to cool", "back", "its sail is dried and stretched for drumheads"},
	{"tuskjaw", "the lower teeth grown out into forward-pointing tusks", "tooth", "its tusks are carved as ivory is"},
	{"longneck", "a neck as long as the rest of it", "back", "its sinews make the best bowstrings in the country"},
	{"trunknose", "the nose drawn out into a limb that can pick up a seed", "horn", "taken young, it can be taught to carry and fetch"},
	{"frillneck", "a frill of skin round the neck that it raises and floods with colour when alarmed", "back", "its frill is worn by dancers"},
	{"clubtail", "a tail ending in a knob of bone, swung at whatever comes behind it", "horn", "its tail club is hafted as a mace"},
	{"hornbrow", "a shelf of horn over the eyes", "horn", "its horn is cut into cups, said to sweat when there is poison in them"},
	{"pouchbelly", "a pouch in which the young are carried for their first season", "back", "its soft hide is kept for gloves"},
	{"lanterneye", "eyes that give back any light as two green lamps, and a patch of skin that glows of itself", "singer", "its glowing skin is kept in jars for a night lamp, and lasts a week"},
	{"glasshide", "skin so clear that the heart can be seen working", "back", "it is not eaten: the flesh is bitter"},
	{"threehorn", "three horns in a row down the face", "horn", "its horns are set over doors against lightning"},
	{"whipcrest", "a crest of long bare quills that rattle as it walks", "singer", "its quills are cut for pens and for needles"},
}

var strangeLimbs = [][2]string{
	{"four-legged", "four legs under the body"}, {"six-legged", "six legs, the front pair used as hands"}, {"two-legged", "two legs and a balancing tail"},
	{"many-legged", "a score of short legs along a jointed body"}, {"sprawling", "four legs held out at the sides, belly to the ground"},
}

var strangeSeaLimbs = [][2]string{
	{"four-flippered", "four flippers that row in turn"}, {"ribbon-finned", "one fin running the length of the body, rippling"}, {"jet-driven", "no fins: it draws water in and drives it out behind"},
	{"many-armed", "a ring of arms round the mouth"},
}

var strangeCoverings = []struct{ word, says, kind string }{
	{"furred", "a dense coat of fur", KindBeast}, {"woolly", "a fleece that is shed in mats each spring", KindBeast}, {"feathered", "feathers, though it does not fly", KindBird},
	{"scaled", "overlapping scales", KindReptile}, {"plated", "plates of bone set in the hide", KindReptile}, {"quilled", "stiff quills that it can raise", KindBeast},
	{"bare-skinned", "bare, wrinkled skin that it keeps wet with mud", KindBeast}, {"shelled", "a jointed shell that it sheds as it grows", KindInsect},
}

// strangeForms makes the kinds of one world: count of them, each of its own
// shape, with the plan each was made to.
func strangeForms(seed uint64, count int) ([]form, map[string]plan) {
	r := rand.New(rand.NewPCG(seed, 0x73747261))
	plans := map[string]plan{}
	var out []form
	looks := []string{"red", "grey", "golden", "black", "white", "great", "little", "spotted", "striped"}
	for try := 0; len(out) < count && try < 20*count; try++ {
		role := strangeRoles[r.IntN(len(strangeRoles))]
		mark := strangeMarks[r.IntN(len(strangeMarks))]
		noun := mark.noun + " " + role.noun
		if _, taken := plans[noun]; taken {
			continue
		}
		limbs := strangeLimbs[r.IntN(len(strangeLimbs))]
		cover := strangeCoverings[r.IntN(len(strangeCoverings))]
		if role.sea {
			limbs = strangeSeaLimbs[r.IntN(len(strangeSeaLimbs))]
			cover = strangeCoverings[[]int{3, 4, 6, 7}[r.IntN(4)]]
		}
		kind := cover.kind
		if role.sea {
			kind = KindFish
		}
		mass := role.lo * math.Pow(role.hi/role.lo, r.Float64())
		if kind == KindInsect && !role.sea {
			mass = min(mass, 3)
		}
		p := plan{noun: noun, limbs: limbs[1], covering: cover.says, mark: mark.says, role: role.does, guild: role.guild, massKg: mass, sea: role.sea,
			eggs: kind != KindBeast || r.Float64() < 0.25, litter: 1 + r.IntN(3)}
		if p.eggs {
			p.litter = 2 + r.IntN(12)
		}
		if mark.noun == "pouchbelly" {
			p.eggs, p.litter = false, 1
		}
		// Its ground: two to four of the kinds of country its way of life suits.
		turn := r.Perm(len(role.habs))
		var ground []uint8
		for _, k := range turn[:min(len(turn), 2+r.IntN(3))] {
			ground = append(ground, role.habs[k])
		}
		turn = r.Perm(len(looks))
		f := form{noun: noun, kind: kind, danger: role.danger, clime: anyClime, habs: ground, part: mark.part,
			looks: strings.Join([]string{looks[turn[0]], looks[turn[1]], looks[turn[2]], looks[turn[3]]}, " "),
			use:   mark.worth, meet: role.meet}
		plans[noun] = p
		out = append(out, f)
	}
	return out, plans
}

// body words a made kind's anatomy.
func (p plan) body() string {
	return fmt.Sprintf("It has %s and %s. What marks it is %s.", p.limbs, p.covering, p.mark)
}
