package wildlife

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

// What each kind is as a living thing: how it is built and coloured, what
// it eats, how it lives, how it breeds, how long it lasts and what its
// country has made of it. All of it is read off what the bestiary already
// says of the kind: its form, its look, its ground and how warm that is.

// The guilds: what a kind eats, in the food web's words.
const (
	GuildPlant      = "plant" // makes its own food
	GuildGrazer     = "grazer"
	GuildBrowser    = "browser"
	GuildFruit      = "fruit-eater"
	GuildSeed       = "seed-eater"
	GuildNectar     = "nectar-feeder"
	GuildInsect     = "insect-eater"
	GuildFisher     = "fish-eater"
	GuildPredator   = "predator"
	GuildOmnivore   = "omnivore"
	GuildScavenger  = "scavenger"
	GuildFilter     = "filter-feeder"
	GuildParasite   = "parasite"
	GuildDecomposer = "decomposer"
)

// Biology is a kind as a living thing.
type Biology struct {
	// Body is how it is built, MassKg what a grown one weighs.
	Body   string  `json:"body"`
	MassKg float64 `json:"massKg"`
	Colour string  `json:"colour"`
	Senses string  `json:"senses"`
	// Guild is what it eats, in a word, and Diet in a sentence.
	Guild     string `json:"guild"`
	Diet      string `json:"diet"`
	Behaviour string `json:"behaviour"`
	Breeding  string `json:"breeding"`
	// LifespanYears is how long one lives that is not killed.
	LifespanYears float64  `json:"lifespanYears"`
	Adaptations   []string `json:"adaptations"`
	// Social says it lives in herds, packs, flocks, shoals or colonies, and
	// Nocturnal that it is abroad by night.
	Social    bool `json:"social,omitempty"`
	Nocturnal bool `json:"nocturnal,omitempty"`
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Split(words, ",") {
		m[strings.TrimSpace(w)] = true
	}
	return m
}

var (
	predators  = set("wolf,great cat,lynx,hyena,wild dog,hunting cat,wildcat,mongoose,weasel,sable,fox,jackal,wolverine,orca,sea leopard,eagle,falcon,kite,owl,terror bird,crocodile,snake,adder,python,cobra,monitor lizard,dragon lizard,sea snake,shark,pike,barracuda,swordfish,moray,tunny,octopus,squid,spider,scorpion,hornet,centipede,dragonfly,thunder fish,piranha,stonefish")
	scavengers = set("vulture,raven,crow,crab,lobster,gull,eel,catfish,kite")
	omnivores  = set("bear,boar,monkey,ape,baboon,rat,badger,skunk,hedgehog,fowl,jay,pheasant,peafowl,duck,carp,armadillo,lemur,water hog,ground squirrel,swine")
	fishers    = set("otter,seal,sea lion,walrus,dolphin,narwhal,heron,stork,kingfisher,cormorant,pelican,albatross,petrel,diving bird,ibis,crane,salmon,cod,trout,sturgeon,duckbill,ice fish")
	insectors  = set("bat,anteater,pangolin,swallow,woodpecker,cuckoo,lark,songbird,lizard,chameleon,gecko,toad,frog,salamander,weaver bird,mudfish,sloth")
	browsers   = set("deer,elephant,mammoth,giraffe,elk,camel,mountain goat,rhinoceros,tapir,ground sloth,musk deer,porcupine,beaver,pack camels,goats,llamas,herd deer")
	fruiters   = set("parrot,fruit bat,hornbill,plume bird,squirrel,kangaroo,dove")
	seeders    = set("finch,grouse,partridge,bustard,hare,marmot,lemming,jerboa,running bird,goose,swan,geese,locust,ant,termite")
	nectarers  = set("bee,sunbird,butterfly,silk moth,hive bees,firefly")
	filterers  = set("whale,herring,sardine,flamingo,mussel,pearl oyster,sponge,jellyfish,prawn,flying fish,conch,murex,sea cow")
	parasites  = set("marsh fly,cattle fly,leech,lamprey")
	rotters    = set("beetle,snail,sea urchin,dye bug,cicada")
	packs      = set("wolf,wild dog,hyena,orca,dolphin,jackal,piranha,hornet")
	nightly    = set("bat,fruit bat,owl,hyena,badger,hedgehog,jerboa,pangolin,anteater,gecko,scorpion,firefly,silk moth,wildcat,lemur,moray,eel,catfish,toad")
	colonies   = set("ant,termite,bee,hive bees,hornet")
	swarms     = set("locust,marsh fly,cattle fly,firefly,cicada,butterfly,dragonfly")
)

// weights is what a grown one of a form weighs, kg, where the kind's
// common weight would be far out.
var weights = map[string]float64{
	"elephant": 4500, "mammoth": 6000, "whale": 40000, "rhinoceros": 2000, "river horse": 1800, "giraffe": 1000, "wild ox": 800, "buffalo": 700, "yak": 500, "musk ox": 300,
	"camel": 500, "wild horse": 350, "zebra": 300, "elk": 450, "bear": 300, "great cat": 180, "walrus": 1000, "orca": 4000, "sea cow": 600, "narwhal": 1200, "sea lion": 250,
	"seal": 120, "dolphin": 150, "sea leopard": 400, "ground sloth": 2500, "tapir": 250, "ape": 120, "kangaroo": 60, "wolf": 45, "hyena": 55, "boar": 90, "deer": 110,
	"reindeer": 120, "antelope": 70, "gazelle": 30, "wild ass": 220, "wild sheep": 70, "mountain goat": 80, "llama": 130, "hare": 3, "fox": 6, "marmot": 5, "beaver": 20,
	"otter": 9, "rat": 0.3, "lemming": 0.06, "squirrel": 0.4, "hedgehog": 0.8, "bat": 0.03, "fruit bat": 0.6, "weasel": 0.2, "sable": 1.2, "jerboa": 0.06, "monkey": 8,
	"baboon": 25, "lynx": 22, "hunting cat": 50, "wildcat": 5, "wild dog": 25, "jackal": 10, "wolverine": 15, "badger": 11, "porcupine": 12, "armadillo": 5, "pangolin": 8,
	"anteater": 35, "sloth": 6, "terror bird": 130, "running bird": 100, "eagle": 5, "vulture": 9, "albatross": 8, "swan": 10, "goose": 4, "crane": 5, "stork": 3.5,
	"pelican": 7, "owl": 1.5, "falcon": 0.9, "raven": 1.2, "songbird": 0.02, "finch": 0.02, "sunbird": 0.01, "swallow": 0.02, "crocodile": 450, "python": 60,
	"monitor lizard": 40, "dragon lizard": 70, "tortoise": 90, "sea turtle": 180, "snake": 2, "cobra": 4, "adder": 0.2, "shark": 600, "tunny": 250, "swordfish": 300,
	"sturgeon": 200, "ray": 80, "catfish": 40, "cod": 12, "salmon": 8, "herring": 0.2, "sardine": 0.05, "octopus": 10, "squid": 2, "crab": 1, "lobster": 3,
	"cattle": 600, "horses": 400, "sheep": 60, "goats": 45, "swine": 120, "pack camels": 500, "herd deer": 120, "hill oxen": 500, "llamas": 130, "water oxen": 700, "asses": 200,
	"fowl": 2, "geese": 4, "hive bees": 0.0001, "mongoose": 1.5, "skunk": 3, "ground squirrel": 0.5, "duckbill": 1.5, "lemur": 3, "musk deer": 12, "water hog": 50,
	"sea otter": 30,
}

// guildOf is what a form eats.
func guildOf(noun, kind string, plant bool) string {
	switch {
	case plant:
		return GuildPlant
	case predators[noun]:
		return GuildPredator
	case scavengers[noun]:
		return GuildScavenger
	case omnivores[noun]:
		return GuildOmnivore
	case fishers[noun]:
		return GuildFisher
	case insectors[noun]:
		return GuildInsect
	case browsers[noun]:
		return GuildBrowser
	case fruiters[noun]:
		return GuildFruit
	case seeders[noun]:
		return GuildSeed
	case nectarers[noun]:
		return GuildNectar
	case filterers[noun]:
		return GuildFilter
	case parasites[noun]:
		return GuildParasite
	case rotters[noun]:
		return GuildDecomposer
	}
	switch kind {
	case KindBeast:
		return GuildGrazer
	case KindBird:
		return GuildSeed
	case KindFish:
		return GuildFilter
	case KindReptile:
		return GuildInsect
	case KindInsect:
		return GuildDecomposer
	case KindMonster:
		return GuildPredator
	}
	return GuildGrazer
}

// FormOf is the form a kind is of: "antelope" for the "grey antelope".
func (s *Species) FormOf() string {
	if s.Form != "" {
		return s.Form
	}
	if i := strings.Index(s.Common, " "); i > 0 {
		return s.Common[i+1:]
	}
	return s.Common
}

// look is the word that sets a kind apart from the others of its form:
// "grey" for the "grey antelope", "" for the one that is the form itself.
func (s *Species) look() string {
	form := s.FormOf()
	if s.Common == form || !strings.HasSuffix(s.Common, " "+form) {
		return ""
	}
	return strings.TrimSuffix(s.Common, " "+form)
}

var colours = map[string]string{
	"red": "rust red, darker along the back", "grey": "ash grey, paler beneath", "golden": "tawny gold", "black": "black, with a sheen in sunlight", "white": "white the year round",
	"blue": "slate blue", "spotted": "spotted, no two alike", "striped": "striped, the stripes breaking its outline at a distance", "green": "leaf green",
}

var habitatColour = [habCount]string{
	HabIce: "white in winter and grey-brown in the short summer", HabTundra: "white in winter and grey-brown in the short summer", HabHotDesert: "the colour of the sand it lies on",
	HabColdDesert: "pale dun, the colour of dry clay", HabSteppe: "the fawn of dry grass", HabGrassland: "brown above and pale below", HabSavanna: "tawny, darker in the rains",
	HabRainforest: "dark, dappled like the forest floor", HabForest: "brown, dappled when young", HabDryForest: "grey-brown, the colour of bare branches", HabBoreal: "dark brown, almost black in shadow",
	HabAlpine: "grey as the rock it lives on", HabScrub: "dusty olive", HabWetland: "mud brown, streaked like reeds", HabDeep: "dark above and silver below, so that it is lost against the deep from above and against the light from below",
	HabWarmCoast: "bright, banded in colours that warn", HabCoolCoast: "mottled like weed and stone", HabPolarSea: "pale, almost without colour", HabLake: "olive, barred with darker green",
}

var habitatFit = [habCount][]string{
	HabIce:        {"a layer of fat laid on in autumn, a third of its weight", "small ears and a short muzzle, which lose little heat"},
	HabTundra:     {"a double coat, shed in rags when the thaw comes", "broad feet that carry it over snow and bog alike"},
	HabAlpine:     {"a heart and lungs half as large again as a lowland beast's of its size", "feet that grip bare rock"},
	HabHotDesert:  {"it never drinks: what water it needs comes from its food", "it lies up by day under the sand, where it is cooler by half"},
	HabColdDesert: {"it can lose a quarter of its weight in a dry season and make it up in a week", "a coat that keeps out both the noon heat and the night frost"},
	HabSteppe:     {"eyes set high and wide, that see the whole horizon without turning the head", "young that can run within the hour"},
	HabGrassland:  {"teeth that grow all its life, against the wear of grass", "young that can run within the hour"},
	HabSavanna:    {"it follows the rains, and can smell them a day off", "it stands heat that would kill a horse, by letting its own body warm through the day"},
	HabWetland:    {"nostrils that close and feet that spread on mud", "it can go an hour without breath"},
	HabRainforest: {"hands and a tail that grip", "a call pitched to carry through leaves"},
	HabDryForest:  {"it fattens in the rains and sleeps out the drought", "it can strip bark when there is nothing else"},
	HabBoreal:     {"broad feet for snow and a winter coat twice as thick as the summer one", "it lays up food in autumn and remembers where"},
	HabScrub:      {"a mouth that strips thorn without harm", "it is abroad at dawn and dusk and hidden through the heat"},
	HabForest:     {"a dappled coat that breaks its outline under trees", "it freezes when alarmed, and is passed at arm's length"},
	HabDeep:       {"it dives beyond the reach of light and stays an hour", "blood that holds more air than a land beast's"},
	HabWarmCoast:  {"it keeps to one reef all its life and knows every hole in it", "a slime that the stinging things of the reef do not answer to"},
	HabCoolCoast:  {"a layer of blubber under the skin", "it can hold to rock in a surf that moves boulders"},
	HabPolarSea:   {"blood that does not freeze in water colder than ice", "it breathes at holes it keeps open through the winter"},
	HabLake:       {"it gulps air at the surface when the water is foul", "it buries itself in mud when the water goes, and waits"},
}

// Biology is a kind as a living thing.
func (b *Bestiary) Biology(sp *Species) Biology {
	form := sp.FormOf()
	r := rand.New(rand.NewPCG(uint64(sp.ID)*0x9e3779b97f4a7c15, 0x62696f))
	pl, made := b.plans[form]
	var bio Biology
	bio.Guild = guildOf(form, sp.Kind, sp.Plant)
	look := sp.look()

	// How heavy.
	mass := map[string]float64{KindBeast: 15, KindBird: 0.8, KindFish: 3, KindReptile: 4, KindInsect: 0.002, KindTree: 3000, KindPlant: 0.4}[sp.Kind]
	if w, ok := weights[form]; ok {
		mass = w
	}
	if mass == 0 {
		mass = 0.4
	}
	if sp.Monster {
		mass = []float64{6, 60, 400, 3000}[min(max(sp.Danger, 0), 3)] * (0.6 + 0.8*r.Float64())
	}
	if made {
		mass, bio.Guild = pl.massKg, pl.guild
	}
	// A thing out of tales that harms no one hunts no one.
	if sp.Monster && sp.Danger < 2 {
		bio.Guild = GuildOmnivore
	}
	switch look {
	case "great", "giant":
		mass *= 1.6
	case "little", "dwarf":
		mass *= 0.55
	}
	bio.MassKg = roundTo(mass)

	// How it is built.
	size := "the size of a "
	switch {
	case sp.Plant:
		size = ""
	case mass >= 2500:
		size += "house, near enough"
	case mass >= 500:
		size += "plough ox"
	case mass >= 150:
		size += "pony"
	case mass >= 40:
		size += "man"
	case mass >= 8:
		size += "dog"
	case mass >= 1:
		size += "cat"
	case mass >= 0.05:
		size += "fist"
	default:
		size += "thumbnail, or less"
	}
	switch {
	case made:
		bio.Body = pl.body() + " It is " + size + "."
	case sp.Kind == KindTree:
		bio.Body = pick(r, "A tree of straight trunk and high crown.", "A broad tree, branching low.", "A tree that grows in stands so close that little grows under it.")
	case sp.Plant:
		bio.Body = pick(r, "A low plant, growing in mats.", "A plant with a deep root and little above ground.", "A plant that covers open ground in a season.")
	case sp.Monster:
		bio.Body = "A thing out of tales, " + size + ": those who have seen it do not agree on the rest."
	default:
		bio.Body = fmt.Sprintf("A %s %s.", sp.Kind, size)
	}
	if c, ok := colours[look]; ok {
		bio.Colour = upper(c) + "."
	} else if c := habitatColour[sp.hab]; c != "" {
		bio.Colour = upper(c) + "."
	} else {
		bio.Colour = "Dull, and hard to see."
	}
	if sp.Plant {
		bio.Colour = pick(r, "Dark green above and silver beneath.", "Its flowers are white and open at night.", "It turns red before the cold or the drought.", "Grey-green, with a bloom that rubs off.")
	}

	// What it eats.
	bio.Diet = map[string]string{
		GuildPlant: "It lives on light, water and what its roots find.", GuildGrazer: "It eats grass and low herbs, and is at it most of the day.",
		GuildBrowser: "It eats leaves, twigs and bark.", GuildFruit: "It eats fruit, and plants the trees it feeds on in its droppings.",
		GuildSeed: "It eats seeds, with buds and insects in season.", GuildNectar: "It feeds at flowers, and carries their dust from one to the next.",
		GuildInsect: "It eats insects and whatever else is small enough.", GuildFisher: "It eats fish.",
		GuildPredator: "It kills what it eats.", GuildOmnivore: "It eats anything: roots, fruit, eggs, carrion.",
		GuildScavenger: "It eats what others kill, and finds it first.", GuildFilter: "It sieves the water for what drifts in it.",
		GuildParasite: "It lives on the blood of larger beasts.", GuildDecomposer: "It eats what has fallen and died, and turns it to soil.",
	}[bio.Guild]
	if made {
		bio.Diet = "It " + pl.role + "."
	}

	// How it lives.
	bio.Nocturnal = nightly[form] || (!sp.Plant && (sp.hab == HabHotDesert) && mass < 30) || (made && pl.role == strangeRoles[6].does)
	when := "by day"
	if bio.Nocturnal {
		when = "by night"
	}
	rangeKm2 := math.Max(0.01, 0.4*math.Pow(mass, 0.9))
	switch {
	case sp.Plant:
		bio.Behaviour = pick(r, "It grows where fire or flood has cleared the ground, and gives way to others in time.", "It holds its ground for centuries, and little else grows in its shade.", "It grows thickest where beasts have dunged.")
	case colonies[form]:
		bio.Social, bio.Behaviour = true, "It lives in colonies of thousands, all the children of one mother."
	case swarms[form]:
		bio.Social, bio.Behaviour = true, "Most years it is hardly seen; in a good one it swarms."
	case packs[form] || (made && pl.role == strangeRoles[3].does):
		bio.Social, bio.Behaviour = true, fmt.Sprintf("It hunts %s in packs of %d to %d under one breeding pair, and holds a range of some %s km² against other packs.", when, 4+r.IntN(3), 9+r.IntN(8), roundWords(8*rangeKm2))
	case bio.Guild == GuildPredator || sp.Monster:
		bio.Behaviour = fmt.Sprintf("It lives alone and hunts %s; each holds some %s km², marks the edges and fights for them.", when, roundWords(rangeKm2))
	case bio.Guild == GuildGrazer || bio.Guild == GuildBrowser:
		bio.Social, bio.Behaviour = true, fmt.Sprintf("It lives in herds of %d to %d led by an old female; the grown males keep apart but in the rut.", 8+r.IntN(10), 40+10*r.IntN(30))
	case sp.Kind == KindBird:
		bio.Social, bio.Behaviour = true, pick(r, "It pairs for life and flocks outside the breeding season.", "It nests in colonies of hundreds, each pair a wing's reach from the next.", "It flocks in winter and holds a territory by song in spring.")
	case sp.Kind == KindFish:
		bio.Social, bio.Behaviour = true, "It goes in shoals that turn as one."
	default:
		bio.Behaviour = fmt.Sprintf("It lives alone or in pairs, is abroad %s, and keeps to a few well-worn paths.", when)
	}
	if sp.Domestic && !sp.Plant {
		bio.Behaviour = "It is kept by people, and has been bred to bear handling: the wild kind it came of would not."
	}

	// How it breeds, and how long it lasts.
	switch {
	case made && pl.eggs:
		bio.Breeding = fmt.Sprintf("It lays %d eggs at a time and guards them.", pl.litter)
		bio.LifespanYears = 6 * math.Pow(mass, 0.22)
	case made:
		bio.Breeding = fmt.Sprintf("The young are born alive, %s at a time, after %d months.", litterWord(pl.litter), max(1, int(1.6*math.Pow(mass, 0.28))))
		bio.LifespanYears = 8 * math.Pow(mass, 0.22)
	case sp.Kind == KindTree:
		bio.Breeding = pick(r, "Its seed is winged and goes on the wind; it first bears at thirty years.", "Its seed is carried off and buried by beasts, which forget half of it.", "Its seed floats, and comes up along every water's edge.")
		bio.LifespanYears = float64(80 + r.IntN(900))
	case sp.Plant:
		bio.Breeding = pick(r, "It seeds every year, and the seed can lie twenty years in dry ground.", "It spreads by runners more than by seed.", "It flowers once, all of a stand together, and dies.")
		bio.LifespanYears = float64(1 + r.IntN(25))
	case sp.Kind == KindInsect:
		bio.Breeding = "It goes from egg to grub to grown thing in a season, and the grown thing lives only to breed."
		bio.LifespanYears = 0.2 + 2*r.Float64()
	case sp.Kind == KindFish:
		bio.Breeding = "It spawns in thousands and tends none of them; one in a thousand sees a second year."
		bio.LifespanYears = 4 * math.Pow(mass+0.1, 0.3)
	case sp.Kind == KindBird:
		clutch := max(1, min(9, int(math.Round(5/math.Pow(mass+0.2, 0.35)))))
		bio.Breeding = fmt.Sprintf("It lays %d %s; both birds sit, and the young fly in %d weeks.", clutch, map[bool]string{true: "egg", false: "eggs"}[clutch == 1], 3+int(4*math.Pow(mass, 0.3)))
		bio.LifespanYears = 9 * math.Pow(mass+0.05, 0.2)
	case sp.Kind == KindReptile:
		bio.Breeding = fmt.Sprintf("It buries %d eggs in warm ground and leaves them to the sun.", 4+r.IntN(30))
		bio.LifespanYears = 10 * math.Pow(mass+0.1, 0.25)
	default:
		litter := max(1, min(8, int(math.Round(5/math.Pow(mass+0.5, 0.3)))))
		months := max(1, int(math.Round(1.6*math.Pow(mass, 0.28))))
		bio.Breeding = fmt.Sprintf("The young are born alive after %d months, %s at a time, and are suckled.", months, litterWord(litter))
		bio.LifespanYears = 8 * math.Pow(mass+0.05, 0.22)
	}
	if sp.Monster {
		bio.Breeding = pick(r, "No one has seen its young.", "It is said to breed once in a lifetime.", "Its young, if it has any, are no one's business to look for.")
		bio.LifespanYears = float64(60 + r.IntN(600))
	}
	bio.LifespanYears = roundTo(bio.LifespanYears)

	// How it sees the world.
	switch {
	case sp.Plant:
		bio.Senses = pick(r, "It turns its leaves to follow the sun.", "It closes at a touch.", "It answers grazing with a bitterness that builds through the season.")
	case sp.Kind == KindFish && bio.Guild == GuildPredator:
		// What hunts in the water does not hunt by the senses of the land.
		bio.Senses = pick(r, "A line of pits along its side feels every movement in the water.", "It tastes blood in the water at a league.", "It feels the heartbeat of what hides in the sand.")
	case sp.Kind == KindFish:
		bio.Senses = "A line of pits along its side feels every movement in the water."
	case bio.Nocturnal:
		bio.Senses = pick(r, "It finds its way by ear, in the dark.", "Its eyes gather what light there is and give it back green.", "It feels the air move on its whiskers.")
	case bio.Guild == GuildPredator:
		bio.Senses = pick(r, "Its eyes face forward, and judge a leap to a hand's breadth.", "Its nose follows a trail a day old.", "It hears a mouse under a foot of snow.")
	case sp.Kind == KindBird:
		bio.Senses = "It sees a seed or a mouse from a height at which it is itself a speck."
	case sp.Kind == KindInsect:
		bio.Senses = "It tastes the air with its feelers, and finds its own kind a mile downwind."
	default:
		bio.Senses = pick(r, "Its ears turn one at a time, and one is always on watch.", "It smells water at a day's walk.", "Its eyes are set to see behind it while it feeds.")
	}

	// What its country has made of it.
	if fit := habitatFit[sp.hab]; len(fit) > 0 {
		k := r.IntN(len(fit))
		bio.Adaptations = append(bio.Adaptations, upper(fit[k])+".")
		if sp.Plant {
			bio.Adaptations = []string{upper(plantFit(sp.hab)) + "."}
		}
	}
	if cold := b.heatOf(sp); !sp.Plant && cold < 2 && sp.hab != HabIce && sp.hab != HabTundra && !Habitats[sp.hab].Sea {
		bio.Adaptations = append(bio.Adaptations, "It sleeps through the worst of the winter, on its own fat.")
	} else if !sp.Plant && cold > 24 && !Habitats[sp.hab].Sea && sp.hab != HabHotDesert {
		bio.Adaptations = append(bio.Adaptations, "It sheds heat through large ears and bare skin, and lies in water or shade at noon.")
	}
	if sp.Danger >= 2 && !sp.Monster && bio.Guild != GuildPredator {
		bio.Adaptations = append(bio.Adaptations, "It does not run from what threatens it: it charges.")
	}
	return bio
}

// heatOf is how warm the year is where a kind lives, °C; 12 where the
// bestiary does not know.
func (b *Bestiary) heatOf(sp *Species) float64 {
	if h, ok := b.heat[sp.ID]; ok {
		return h
	}
	return 12
}

func plantFit(hab uint8) string {
	switch hab {
	case HabHotDesert, HabColdDesert, HabScrub:
		return "it stores water in its stem and has thorns for leaves"
	case HabTundra, HabIce, HabAlpine:
		return "it grows in a cushion a hand high, out of the wind"
	case HabWetland, HabLake:
		return "its roots breathe through hollow stems"
	case HabRainforest:
		return "its leaves end in a point that sheds the rain"
	case HabSavanna, HabDryForest:
		return "its bark is thick enough to come through a grass fire"
	case HabBoreal:
		return "its branches slope to shed snow"
	case HabDeep, HabWarmCoast, HabCoolCoast, HabPolarSea:
		return "it holds to rock against the surf and gives with it"
	}
	return "it drops its leaves in the hard season"
}

func pick(r *rand.Rand, of ...string) string { return of[r.IntN(len(of))] }

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// roundTo rounds to two figures.
func roundTo(v float64) float64 {
	if v <= 0 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(v))-1)
	return math.Round(v/p) * p
}

// roundWords writes an area to one figure: "40", "3,000".
func roundWords(v float64) string {
	if v < 1 {
		return "one"
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	n := int(math.Round(v/p) * p)
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func litterWord(n int) string {
	if n >= 1 && n <= 8 {
		return []string{"", "one", "two", "three", "four", "five", "six", "seven", "eight"}[n]
	}
	return fmt.Sprint(n)
}
