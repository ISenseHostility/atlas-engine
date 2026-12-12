package wildlife

import "strings"

// The habitats a beast or a plant lives in. A biome is one of them by its
// name, so a table of the user's own keeps working; the seas are told
// apart by how warm they are.
const (
	HabNone uint8 = iota
	HabDeep
	HabWarmCoast
	HabCoolCoast
	HabPolarSea
	HabLake
	HabIce
	HabAlpine
	HabTundra
	HabHotDesert
	HabColdDesert
	HabSteppe
	HabWetland
	HabRainforest
	HabDryForest
	HabSavanna
	HabBoreal
	HabScrub
	HabForest
	HabGrassland
	habCount
)

// Habitat says what a habitat is called, and where its creatures are met.
type Habitat struct {
	ID   int    `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"` // "the steppe"
	Sea  bool   `json:"sea,omitempty"`
	// noun is a word of the map's languages for ground like it.
	noun string
}

// Habitats are the habitats by id; the first stands for none.
var Habitats = [habCount]Habitat{
	{0, "", "", false, ""},
	{1, "deep", "the open sea", true, "sea"},
	{2, "warmcoast", "the warm shallows", true, "sea"},
	{3, "coolcoast", "the cool coastal seas", true, "sea"},
	{4, "polarsea", "the ice-bound seas", true, "sea"},
	{5, "lake", "the lakes and rivers", false, "lake"},
	{6, "ice", "the ice", false, "land"},
	{7, "alpine", "the high mountains", false, "mountain"},
	{8, "tundra", "the tundra", false, "land"},
	{9, "hotdesert", "the hot deserts", false, "sand"},
	{10, "colddesert", "the cold deserts", false, "sand"},
	{11, "steppe", "the steppe", false, "field"},
	{12, "wetland", "the marshes", false, "water"},
	{13, "rainforest", "the rainforest", false, "wood"},
	{14, "dryforest", "the monsoon forest", false, "wood"},
	{15, "savanna", "the savanna", false, "field"},
	{16, "boreal", "the northern forest", false, "wood"},
	{17, "scrub", "the dry scrubland", false, "hill"},
	{18, "forest", "the temperate woods", false, "wood"},
	{19, "grassland", "the grasslands", false, "field"},
}

// warmSea is the mean temperature from which a shelf sea is a warm one, °C.
const warmSea = 20.0

// habitatOf reads a habitat from a biome's name. ocean says the cell is
// sea, and meanC how warm its year is.
func habitatOf(name string, ocean bool, meanC float64) uint8 {
	n := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("lake"):
		return HabLake
	case has("sea ice", "pack ice"):
		return HabPolarSea
	case ocean && has("shelf", "coast", "reef", "shallow"):
		if meanC >= warmSea {
			return HabWarmCoast
		}
		return HabCoolCoast
	case ocean:
		return HabDeep
	case has("ice", "glacier"):
		return HabIce
	case has("alpine", "mountain", "peak"):
		return HabAlpine
	case has("tundra"):
		return HabTundra
	case has("desert", "dune", "barren"):
		if has("cold") || (!has("hot") && meanC < 12) {
			return HabColdDesert
		}
		return HabHotDesert
	case has("steppe"):
		return HabSteppe
	case has("wetland", "swamp", "marsh", "bog", "mangrove", "fen"):
		return HabWetland
	case has("savanna"):
		return HabSavanna
	case has("boreal", "taiga"):
		return HabBoreal
	case has("mediterranean", "shrub", "scrub", "chaparral"):
		return HabScrub
	case has("temperate") && has("forest", "wood"):
		return HabForest
	case has("seasonal", "monsoon", "dry forest"):
		return HabDryForest
	case has("rainforest", "jungle", "tropical"):
		return HabRainforest
	case has("forest", "wood"):
		if meanC >= 20 {
			return HabDryForest
		}
		return HabForest
	case has("grass", "prairie", "meadow"):
		return HabGrassland
	}
	// A biome of the user's own with a name that says nothing: open ground.
	if meanC < -2 {
		return HabTundra
	}
	return HabGrassland
}

// The kinds of living thing.
const (
	KindBeast   = "beast"
	KindBird    = "bird"
	KindFish    = "fish"
	KindReptile = "reptile"
	KindInsect  = "insect"
	KindTree    = "tree"
	KindPlant   = "plant"
)

// How warm a form needs its year: any, a warm one or a cool one.
const (
	anyClime  = 0
	warmClime = 1
	coolClime = -1
	// warmFrom and coolTo are the mean temperatures that count as warm and
	// as cool, °C.
	warmFrom = 17.0
	coolTo   = 13.0
)

// A form is one shape of beast or plant, as it turns up in land after land:
// an antelope, a pine. A species is a form with a look of its own.
type form struct {
	noun   string
	kind   string
	danger int // 0 harmless, 1 a nuisance, 2 dangerous, 3 deadly
	clime  int
	habs   []uint8
	// looks are the ways the species of a form differ: each an idea the
	// map's languages have a word for, and after "=" how it reads in
	// English where that is not the idea's own word.
	looks string
	// part is what a name calls it after: its horn, its wing.
	part string
	// use is what people have of it, a clause to follow its name.
	use string
	// meet is how travellers come on it, and told what is said of it at an
	// inn; %s is its name. Either may be empty.
	meet, told string
}

// say is how an idea reads in English before a creature's name where the
// form does not say otherwise.
var say = map[string]string{
	"great": "giant", "little": "dwarf", "old": "elder", "high": "mountain", "deep": "deep-water", "cold": "snow",
	"warm": "sun", "dry": "sand", "stone": "rock", "still": "silent", "far": "wandering", "holy": "sacred",
	"misty": "mist", "long": "long-tailed", "twin": "twin-tailed", "iron": "iron-backed",
}

// looksOf parts a form's looks into ideas and how each reads.
func (f form) looksOf() (ideas, words []string) {
	for _, look := range strings.Fields(f.looks) {
		idea, word, found := strings.Cut(look, "=")
		if !found {
			word = idea
			if w, ok := say[idea]; ok {
				word = w
			}
		}
		ideas = append(ideas, idea)
		words = append(words, word)
	}
	return ideas, words
}

func habs(h ...uint8) []uint8 { return h }

// fauna are the beasts, birds, fish and crawling things.
var fauna = []form{
	{"antelope", KindBeast, 0, anyClime, habs(HabSteppe, HabSavanna, HabGrassland, HabHotDesert), "red grey golden long=long-horned twin=twin-horned little spotted striped", "horn",
		"hunted for its meat and hide", "A herd of %s on the move, and something trailing it", ""},
	{"wild ox", KindBeast, 1, anyClime, habs(HabGrassland, HabSteppe, HabSavanna, HabForest), "black great long=long-horned red cold=woolly", "horn",
		"hunted for its meat, and its horn is carved into cups", "A herd of %s across the way: wait, or go round at a walk", ""},
	{"wild horse", KindBeast, 0, anyClime, habs(HabSteppe, HabGrassland, HabColdDesert), "grey golden little far storm", "runner",
		"caught young and broken to the saddle", "A band of %s on the skyline, and horse-catchers riding after them", ""},
	{"deer", KindBeast, 0, anyClime, habs(HabForest, HabBoreal, HabDryForest, HabScrub), "red white great little misty silver spotted", "horn",
		"hunted for venison, which the lords keep for themselves", "A %s breaks cover ahead, and a hunting party hard behind it", ""},
	{"boar", KindBeast, 1, anyClime, habs(HabForest, HabDryForest, HabScrub, HabWetland, HabRainforest), "black red great iron wild", "tooth",
		"hunted with spears, and dangerous to hunt", "A %s with young, in a temper", ""},
	{"wolf", KindBeast, 2, coolClime, habs(HabBoreal, HabTundra, HabSteppe, HabForest, HabColdDesert, HabAlpine), "grey white black great=dire red silver", "tooth",
		"its pelt is worn by hunters, and shepherds pay for every head", "A pack of %s shadowing the travellers, waiting for one to fall behind",
		"The %s have grown bold this season: they took a child from the edge of a village"},
	{"bear", KindBeast, 2, coolClime, habs(HabBoreal, HabForest, HabAlpine, HabTundra, HabPolarSea, HabIce), "black white great=cave red golden=honey cold", "claw",
		"its fat and fur are prized, and few hunt it twice", "A %s at a kill, unwilling to share", ""},
	{"great cat", KindBeast, 2, anyClime, habs(HabRainforest, HabDryForest, HabSavanna, HabAlpine, HabScrub, HabHotDesert), "golden black cold great=sabre-toothed red misty still spotted striped", "claw",
		"its skin is a chief's cloak", "A %s following at a distance, hungry", "A %s has taken to hunting people on this road, and there is a price on it"},
	{"elephant", KindBeast, 1, warmClime, habs(HabSavanna, HabRainforest, HabDryForest), "great little grey red long=long-tusked", "tooth",
		"tamed for war and haulage, and its ivory is worth a caravan", "A herd of %s at a waterhole, the old cow watching", ""},
	{"mammoth", KindBeast, 1, coolClime, habs(HabTundra, HabBoreal, HabColdDesert), "great little red cold", "tooth",
		"its wool and ivory keep whole tribes", "A line of %s crossing the snow, and hunters trailing them", ""},
	{"camel", KindBeast, 0, anyClime, habs(HabHotDesert, HabColdDesert, HabSteppe), "golden white twin=two-humped great wild", "back",
		"it carries the caravans, and its milk and wool keep the nomads", "Wild %s at a dry well, digging", ""},
	{"mountain goat", KindBeast, 0, anyClime, habs(HabAlpine, HabScrub, HabColdDesert), "grey white long=long-horned golden stone little", "horn",
		"its wool is the finest there is, and its horn is a trophy", "A band of %s on a ledge no one could reach, watching", ""},
	{"monkey", KindBeast, 0, warmClime, habs(HabRainforest, HabDryForest), "red golden black little white=white-faced blue long", "tail",
		"kept as a pet, and a thief of orchards", "A troop of %s in the branches, throwing fruit and screaming", ""},
	{"ape", KindBeast, 1, warmClime, habs(HabRainforest), "black silver great red", "walker",
		"left alone: the forest people call it kin", "A %s on the path, upright, in no hurry to move", ""},
	{"hare", KindBeast, 0, anyClime, habs(HabTundra, HabSteppe, HabGrassland, HabColdDesert, HabScrub), "cold grey red long=long-eared little", "runner",
		"snared for the pot and for its fur", "A scatter of %s bolting from underfoot: something else flushed them", ""},
	{"fox", KindBeast, 0, anyClime, habs(HabTundra, HabBoreal, HabHotDesert, HabColdDesert, HabForest, HabScrub, HabIce), "red cold silver black dry little", "tail",
		"trapped for its fur", "A %s watching from a rise, quite unafraid", ""},
	{"marmot", KindBeast, 0, coolClime, habs(HabAlpine, HabSteppe), "golden grey great", "singer",
		"its fat is rubbed on aching joints", "The %s are whistling from the rocks: something is coming", ""},
	{"beaver", KindBeast, 0, coolClime, habs(HabBoreal, HabForest, HabWetland, HabLake), "black great red", "tail",
		"trapped for its fur, and its dams drown roads", "A dam of the %s has flooded the low road", ""},
	{"otter", KindBeast, 0, anyClime, habs(HabLake, HabWetland, HabCoolCoast), "silver black great little", "swimmer",
		"its pelt is the costliest fur there is", "A family of %s playing in the shallows, and a trapper setting lines", ""},
	{"seal", KindBeast, 0, coolClime, habs(HabCoolCoast, HabPolarSea), "grey white black great silver long=long-tusked spotted", "swimmer",
		"hunted for oil, meat and skin", "A beach of %s, loud and stinking, and the hunters' boats drawn up nearby", ""},
	{"whale", KindBeast, 0, anyClime, habs(HabDeep, HabPolarSea, HabCoolCoast), "great blue white black grey long=long-toothed", "back",
		"one carcass keeps a village in oil for a year", "A pod of %s, blowing; the sailors count it luck", ""},
	{"dolphin", KindBeast, 0, anyClime, habs(HabWarmCoast, HabDeep), "white grey golden little", "swimmer",
		"sailors will not harm it", "A school of %s riding the bow wave, which the crew call a good sign", ""},
	{"reindeer", KindBeast, 0, coolClime, habs(HabTundra, HabBoreal), "white grey great little", "horn",
		"herded for meat, milk and hide", "A herd of %s on the move, and wolves trailing it", ""},
	{"rhinoceros", KindBeast, 2, anyClime, habs(HabSavanna, HabTundra, HabGrassland), "great white black cold=woolly twin=two-horned", "horn",
		"its horn is ground for medicine", "A %s in the scrub, short-sighted and short-tempered", ""},
	{"river horse", KindBeast, 2, warmClime, habs(HabWetland, HabLake), "great red black", "tooth",
		"it kills more boatmen than the river does", "A %s in the channel: the boatmen will not cross until it moves", ""},
	{"running bird", KindBird, 1, anyClime, habs(HabSavanna, HabGrassland, HabSteppe, HabHotDesert, HabScrub), "great red black golden long=long-legged", "runner",
		"its eggs feed a family, and its plumes are worn by the rich", "A flock of %s running beside the road, faster than a horse", ""},
	{"jackal", KindBeast, 1, warmClime, habs(HabSavanna, HabHotDesert, HabSteppe, HabScrub), "golden black red little", "singer",
		"it digs up graves, and is hated for it", "The %s are laughing in the dark around the camp", ""},
	{"bat", KindBeast, 0, warmClime, habs(HabRainforest, HabDryForest, HabScrub), "black great red little", "wing",
		"its dung is dug from caves for the fields", "A cloud of %s leaving a cave at dusk", ""},
	{"eagle", KindBird, 0, anyClime, habs(HabAlpine, HabSteppe, HabColdDesert, HabBoreal, HabForest), "golden white black great storm high crested", "wing",
		"flown by falconers of rank", "A %s stooping on something in the grass", ""},
	{"vulture", KindBird, 0, anyClime, habs(HabHotDesert, HabSavanna, HabAlpine, HabSteppe), "black white great red", "wing",
		"it shows where the dead lie", "A wheel of %s overhead: something has died, not long ago", ""},
	{"owl", KindBird, 0, anyClime, habs(HabBoreal, HabForest, HabTundra), "cold grey great still horned little", "wing",
		"an omen, good or bad by who is asked", "A %s calling by day, which the guides do not like", ""},
	{"raven", KindBird, 0, coolClime, habs(HabBoreal, HabTundra, HabForest, HabAlpine, HabColdDesert), "black white great storm", "wing",
		"it follows armies", "A pair of %s that have followed the travellers since morning", ""},
	{"parrot", KindBird, 0, warmClime, habs(HabRainforest, HabDryForest, HabSavanna), "red blue green golden great little", "wing",
		"taken young and sold to the towns, where it learns to talk", "A flock of %s, deafening, stripping a fruit tree", ""},
	{"goose", KindBird, 0, anyClime, habs(HabWetland, HabLake, HabTundra, HabGrassland), "white grey black red far cold", "wing",
		"netted by the thousand when it passes", "A flight of %s by the thousand, rising all at once", ""},
	{"crane", KindBird, 0, anyClime, habs(HabWetland, HabLake, HabGrassland), "white grey red=red-crowned great holy", "walker",
		"it may not be killed, for it carries the souls of the dead", "A dance of %s on a sandbar", ""},
	{"albatross", KindBird, 0, anyClime, habs(HabDeep, HabCoolCoast, HabPolarSea), "white grey black great storm far", "wing",
		"to kill one is the worst luck at sea", "A %s following the ship for days without a wingbeat", ""},
	{"diving bird", KindBird, 0, coolClime, habs(HabPolarSea, HabCoolCoast), "black white great little", "swimmer",
		"its eggs and oil are gathered in season", "A colony of %s, thousands strong, on a bare shore", ""},
	{"fowl", KindBird, 0, anyClime, habs(HabForest, HabDryForest, HabRainforest, HabScrub, HabBoreal), "golden red black silver green wild", "tail",
		"good eating, and the forebear of the barnyard bird", "A covey of %s exploding out of the brush, and a snare line nearby", ""},
	{"songbird", KindBird, 0, anyClime, habs(HabForest, HabRainforest, HabDryForest, HabScrub, HabGrassland), "golden red blue little bright", "singer",
		"caged for its song", "A bird-catcher with a pole of limed twigs and a cage of %s", ""},
	{"crocodile", KindReptile, 3, warmClime, habs(HabWetland, HabLake, HabRainforest), "great black long=long-snouted holy", "tooth",
		"its hide makes armour", "A %s on the bank, still as a log, and a second in the water", "A %s as long as a boat lives in the pool below the ford"},
	{"snake", KindReptile, 2, warmClime, habs(HabHotDesert, HabRainforest, HabDryForest, HabSavanna, HabScrub, HabWetland, HabSteppe), "black golden red green great dry still striped=banded horned", "tooth",
		"its venom tips arrows, and its skin is sold for belts", "A %s on the warm stones of the road, slow to move", ""},
	{"monitor lizard", KindReptile, 1, warmClime, habs(HabHotDesert, HabSavanna, HabScrub, HabRainforest, HabDryForest), "great golden black red stone dry", "tail",
		"eaten in lean years", "A %s as long as a man, basking, and not afraid", ""},
	{"tortoise", KindReptile, 0, warmClime, habs(HabHotDesert, HabScrub, HabSavanna, HabSteppe), "great golden black stone old", "back",
		"kept alive aboard ship as fresh meat", "A %s older than anyone living, with marks cut in its shell", ""},
	{"sea turtle", KindReptile, 0, warmClime, habs(HabWarmCoast), "green great golden black", "back",
		"its eggs are dug on the beaches in season", "A fleet of %s making for a beach to lay", ""},
	{"toad", KindReptile, 1, warmClime, habs(HabRainforest, HabWetland), "golden red blue black great bright bitter=poison", "singer",
		"its skin poisons darts", "The %s are so loud after rain that no one can talk", ""},
	{"locust", KindInsect, 1, anyClime, habs(HabSteppe, HabSavanna, HabGrassland, HabHotDesert), "red golden black storm", "wing",
		"a plague when it swarms and, fried, a meal", "A swarm of %s: the sky darkens, and the fields are bare when it lifts",
		"The %s are hatching in the dry hills, and the granaries are under guard"},
	{"bee", KindInsect, 0, anyClime, habs(HabForest, HabScrub, HabGrassland, HabRainforest, HabDryForest), "golden black wild red stone little", "singer",
		"its honey and wax are a village's whole trade", "Honey hunters smoking a nest of %s out of a cliff", ""},
	{"marsh fly", KindInsect, 1, anyClime, habs(HabWetland, HabRainforest, HabTundra, HabBoreal), "black grey bitter storm little", "wing",
		"it carries the fever", "Clouds of %s: no one sleeps well tonight", "The fever the %s carry is in the low villages again"},
	{"scorpion", KindInsect, 2, warmClime, habs(HabHotDesert, HabScrub, HabSavanna), "black golden red great", "tail",
		"its sting kills a child, and healers milk it", "A %s in a boot, found the hard way", ""},
	{"silk moth", KindInsect, 0, anyClime, habs(HabForest, HabDryForest), "white golden silver wild", "wing",
		"its cocoon is spun into silk", "Gatherers beating the trees for the cocoons of the %s", "Whoever learns to rear the %s indoors will be rich, and several are trying"},
	{"shark", KindFish, 3, anyClime, habs(HabWarmCoast, HabDeep, HabCoolCoast), "white blue grey great black still spotted", "tooth",
		"its skin smooths wood, and its teeth edge clubs", "A %s under the keel, keeping pace", ""},
	{"tunny", KindFish, 0, anyClime, habs(HabDeep, HabWarmCoast), "blue silver golden great long=long-finned far", "swimmer",
		"the great catch of the year when it runs", "A run of %s, and every boat on the coast out after them", ""},
	{"herring", KindFish, 0, coolClime, habs(HabCoolCoast, HabDeep, HabPolarSea), "silver grey little cold", "swimmer",
		"salted by the barrel, it feeds the coast all winter", "A shoal of %s turning the sea silver, and the birds on it", ""},
	{"salmon", KindFish, 0, coolClime, habs(HabLake, HabCoolCoast), "red silver great golden", "swimmer",
		"netted at the falls when it runs", "The %s are running upstream so thick the water seems to boil", ""},
	{"catfish", KindFish, 0, anyClime, habs(HabLake, HabWetland), "black great golden long=long-whiskered", "swimmer",
		"a big one feeds a wedding", "A fisher fighting a %s bigger than the boat", ""},
	{"eel", KindFish, 0, anyClime, habs(HabLake, HabWetland), "black silver great long golden", "swimmer",
		"smoked and sold by the string", "An eel trapper with a basket of %s to sell", ""},
	{"coral fish", KindFish, 0, warmClime, habs(HabWarmCoast), "golden blue red bright little", "swimmer",
		"speared in the shallows", "Children spearing %s from a reef at low water", ""},
	{"squid", KindFish, 2, anyClime, habs(HabDeep, HabCoolCoast), "great red black deep still", "hand",
		"its ink is sold to scribes", "Something vast and pale under the boat: the crew say a %s", "A %s took a boat off this coast, and only the oars came ashore"},
	{"crab", KindFish, 0, anyClime, habs(HabWarmCoast, HabCoolCoast, HabWetland), "red blue great stone black", "walker",
		"trapped in pots along the shore", "Pots set for %s, and their owner watching them from the rocks", ""},
	{"pearl oyster", KindFish, 0, warmClime, habs(HabWarmCoast), "black white golden great", "stone",
		"one shell in a thousand holds a pearl", "Divers working a bed of %s, and a guard boat watching them", "A diver brought up a pearl the size of an eye from the beds of %s, and has not been seen since"},
	{"walrus", KindBeast, 1, coolClime, habs(HabPolarSea), "great white grey long=long-tusked", "tooth",
		"hunted for ivory and hide", "A herd of %s hauled out on the ice, the bulls fighting", ""},
	// More beasts.
	{"gazelle", KindBeast, 0, anyClime, habs(HabHotDesert, HabSavanna, HabSteppe, HabScrub), "golden white little dry far red", "foot",
		"coursed with hounds and hawks by those who can afford both", "A drift of %s across the flats, gone at the first movement", ""},
	{"wild ass", KindBeast, 0, anyClime, habs(HabHotDesert, HabColdDesert, HabSteppe, HabScrub), "grey golden striped dry=desert red", "ear",
		"caught as foals and crossed with mares for mules", "A string of %s at full stretch, raising dust a mile long", ""},
	{"zebra", KindBeast, 0, warmClime, habs(HabSavanna, HabGrassland, HabScrub), "great little golden high black=dark", "mane",
		"it will not be broken to the saddle, though many have tried", "A herd of %s at a river crossing, and the crocodiles waiting", ""},
	{"giraffe", KindBeast, 0, warmClime, habs(HabSavanna, HabDryForest), "great red golden pale black=dark", "neck",
		"its tail hair is braided into bracelets, and its hide makes shields", "A tower of %s browsing the crowns of the thorn trees", ""},
	{"buffalo", KindBeast, 2, warmClime, habs(HabSavanna, HabWetland, HabDryForest, HabRainforest), "black red great little wild", "brow",
		"yoked to the plough where it is tame, and a killer of hunters where it is not", "A lone bull of the %s in the reeds, and in a mood",
		"A bull of the %s has killed two hunters this season, and a third is sharpening his spear"},
	{"musk ox", KindBeast, 1, coolClime, habs(HabTundra, HabColdDesert, HabIce), "black red great little", "coat",
		"its underwool is the warmest there is", "A ring of %s, horns outward, around their calves", ""},
	{"elk", KindBeast, 1, coolClime, habs(HabBoreal, HabWetland, HabForest, HabTundra), "great black red misty long=long-legged", "crown",
		"one feeds a camp for a month, and its hide makes the best leather", "A bull of the %s shoulder-deep in a pool, in no mood to give way", ""},
	{"wild sheep", KindBeast, 0, anyClime, habs(HabAlpine, HabSteppe, HabColdDesert, HabScrub), "great white red long=long-horned stone high", "wool",
		"the forebear of the flocks, hunted for its horns", "Rams of the %s fighting on a ledge, the crack of it carrying down the valley", ""},
	{"yak", KindBeast, 1, coolClime, habs(HabAlpine, HabColdDesert, HabTundra), "black white great wild golden", "tail",
		"herded for milk, wool and haulage over the high passes", "A train of %s under load, and drovers who know the pass", ""},
	{"llama", KindBeast, 0, anyClime, habs(HabAlpine, HabColdDesert, HabScrub, HabGrassland), "white golden black little wild", "neck",
		"it carries loads over the passes, and its wool is woven fine", "A pack string of %s, belled and tasselled, coming down the trail", ""},
	{"tapir", KindBeast, 0, warmClime, habs(HabRainforest, HabWetland, HabDryForest), "black white=white-backed great little red", "nose",
		"hunted for its meat, which keeps", "A %s crashing away through the undergrowth towards water", ""},
	{"sloth", KindBeast, 0, warmClime, habs(HabRainforest), "great little golden green grey", "hand",
		"left alone: its fur grows green, and the forest people say it carries patience", "A %s crossing the path, which takes it most of the morning", ""},
	{"anteater", KindBeast, 0, warmClime, habs(HabSavanna, HabRainforest, HabDryForest, HabScrub), "great little golden black silver", "tongue",
		"its claws are worn as charms", "A %s tearing open a mound, careless of who watches", ""},
	{"armadillo", KindBeast, 0, warmClime, habs(HabScrub, HabSavanna, HabHotDesert, HabGrassland), "great little golden iron red", "shell",
		"roasted in its own shell, which then makes a bowl", "A %s rolled up in the road like a dropped helmet", ""},
	{"pangolin", KindBeast, 0, warmClime, habs(HabRainforest, HabSavanna, HabDryForest), "great little golden black", "scale",
		"its scales are sold to healers at a wicked price", "A trapper with a %s in a sack, who will not say where it is going", ""},
	{"porcupine", KindBeast, 1, anyClime, habs(HabForest, HabScrub, HabSavanna, HabDryForest, HabBoreal), "black white great little crested long=long-quilled", "quill",
		"its quills are worked into belts and boxes", "A dog with a face full of the quills of a %s, and its owner asking for help", ""},
	{"badger", KindBeast, 1, anyClime, habs(HabForest, HabSteppe, HabGrassland, HabScrub, HabBoreal), "black grey golden=honey great little", "digger",
		"its bristles make brushes, and it fears nothing", "A %s that has dug under the camp stores in the night", ""},
	{"wolverine", KindBeast, 2, coolClime, habs(HabBoreal, HabTundra, HabAlpine), "black great red golden", "jaw",
		"its fur does not frost, and trims every hood in the cold lands", "A %s robbing a trap line, and the trapper swearing vengeance", ""},
	{"lynx", KindBeast, 1, anyClime, habs(HabBoreal, HabForest, HabAlpine, HabScrub), "grey red golden cold little", "ear",
		"its pelt is a lord's collar", "A %s on a branch over the trail, only its eyes moving", ""},
	{"hyena", KindBeast, 2, warmClime, habs(HabSavanna, HabHotDesert, HabScrub, HabSteppe), "spotted striped black great=cave red", "jaw",
		"its bones are a sorcerer's stock in trade", "A clan of %s cracking bones at a carcass, and looking up",
		"The %s have been digging at the burial ground, and the village wants them killed"},
	{"wild dog", KindBeast, 2, anyClime, habs(HabSavanna, HabGrassland, HabScrub, HabDryForest), "red golden black spotted=painted little", "pack",
		"herders poison it, and it is learning", "A pack of %s running something down in relays", ""},
	{"hunting cat", KindBeast, 1, warmClime, habs(HabSavanna, HabGrassland, HabHotDesert), "golden pale little red spotted", "runner",
		"taken as a cub and trained by princes to course game", "A %s on an anthill, watching a herd", ""},
	{"wildcat", KindBeast, 0, anyClime, habs(HabForest, HabScrub, HabSteppe, HabHotDesert, HabDryForest, HabWetland), "grey golden black dry little striped misty=marsh", "eye",
		"it keeps the granaries clear, and will not be owned", "A %s with a kill, spitting at the travellers from a rock", ""},
	{"mongoose", KindBeast, 0, warmClime, habs(HabSavanna, HabScrub, HabDryForest, HabHotDesert), "grey golden red little striped=banded", "dancer",
		"kept in houses to kill snakes", "A %s and a snake fighting in the road, and bets being laid", ""},
	{"weasel", KindBeast, 0, anyClime, habs(HabBoreal, HabTundra, HabForest, HabGrassland, HabSteppe), "cold red little black long", "throat",
		"its white winter coat trims the robes of kings", "A %s dancing in front of a rabbit that cannot look away", ""},
	{"sable", KindBeast, 0, coolClime, habs(HabBoreal, HabForest), "black golden silver red stone", "fur",
		"its pelts are paid as tax in the northern lands, counted one by one", "A fur buyer with a bale of %s and four guards",
		"A trapper came in with forty pelts of %s and was dead by morning"},
	{"squirrel", KindBeast, 0, anyClime, habs(HabForest, HabBoreal, HabDryForest, HabRainforest), "red grey black great little wing=flying", "tail",
		"trapped by the hundred for the lining of cloaks", "A %s scolding from overhead, giving the party away", ""},
	{"rat", KindBeast, 1, anyClime, habs(HabWetland, HabRainforest, HabScrub, HabGrassland, HabSavanna), "black great red long water", "thief",
		"it eats a tenth of every harvest", "A granary overrun with %s, and the owner hiring anyone with a dog",
		"The %s left the lower town all in one night, and nobody likes what that means"},
	{"lemming", KindBeast, 0, coolClime, habs(HabTundra, HabAlpine), "golden grey black little", "runner",
		"in its good years every fox and owl grows fat", "The ground alive with %s, all moving one way", ""},
	{"hedgehog", KindBeast, 0, anyClime, habs(HabForest, HabScrub, HabGrassland, HabSteppe), "little great long=long-eared dry=desert grey", "thorn",
		"baked in clay by travelling folk", "A %s rolled tight in the path, waiting for the travellers to leave", ""},
	{"kangaroo", KindBeast, 0, anyClime, habs(HabSavanna, HabScrub, HabGrassland, HabHotDesert), "red grey great little black stone", "leaper",
		"hunted with throwing sticks, and its tail makes the soup", "A mob of %s bounding off through the scrub, clearing bushes like fences", ""},
	{"lemur", KindBeast, 0, warmClime, habs(HabDryForest, HabRainforest), "black white red golden little grey long=ring-tailed", "eye",
		"feared as a spirit of the dead, and so left alone", "A troop of %s sunning themselves, arms spread, facing the dawn", ""},
	{"baboon", KindBeast, 1, warmClime, habs(HabSavanna, HabScrub, HabAlpine, HabDryForest), "golden red great black holy", "face",
		"it raids fields in armies, and posts sentries", "A troop of %s crossing the road, the big males last and watching", ""},
	{"sea cow", KindBeast, 0, anyClime, habs(HabWarmCoast, HabCoolCoast), "great grey white little", "grazer",
		"so easily killed that it is gone from most coasts", "A herd of %s grazing the weed beds, slow as cattle",
		"Sailors swear the %s sing, and that a man who hears it follows them down"},
	{"narwhal", KindBeast, 0, coolClime, habs(HabPolarSea), "white grey black great", "horn",
		"its tusk is sold in the south as a unicorn's horn", "A pod of %s in a lead between the floes, tusks crossing", ""},
	{"sea lion", KindBeast, 1, anyClime, habs(HabCoolCoast, HabWarmCoast), "golden black great little", "mane",
		"it robs the nets, and the fishers kill it when they can", "A rock crowded with %s, roaring at the boat", ""},
	{"orca", KindBeast, 2, anyClime, habs(HabDeep, HabPolarSea, HabCoolCoast), "black great white=pale grey", "wolf",
		"whalers call it partner, and leave it the tongue of every kill", "A pack of %s driving a whale into the shallows",
		"The %s of this coast herd whales to the boats for a share, by a bargain older than the town"},
	{"sea leopard", KindBeast, 2, coolClime, habs(HabPolarSea), "grey black great spotted", "hunter",
		"its skin is the mark of a hunter who came back", "A %s at the ice edge, watching the men on the floe as it watches seals",
		"A %s took a man off the ice edge last winter, in front of his brothers"},
	{"musk deer", KindBeast, 0, coolClime, habs(HabAlpine, HabBoreal, HabForest), "little black golden high", "scent",
		"its musk is worth more than gold by weight", "A hunter with a single pod of the %s, travelling armed and by night", ""},
	{"ground sloth", KindBeast, 1, anyClime, habs(HabSavanna, HabGrassland, HabScrub, HabDryForest), "great red golden black", "claw",
		"its hide turns arrows, and its burrows shelter whole families", "A %s pulling down a tree to get at the leaves", ""},
	{"skunk", KindBeast, 1, anyClime, habs(HabForest, HabGrassland, HabScrub, HabSteppe), "black striped spotted little white=hooded", "stink",
		"its fur is sold under another name", "A %s in the path, tail up, and nobody willing to go first", ""},
	{"ground squirrel", KindBeast, 0, anyClime, habs(HabSteppe, HabGrassland, HabColdDesert, HabHotDesert), "golden grey striped little red", "digger",
		"its burrows break horses' legs", "A town of %s, every one upright and whistling", ""},
	{"jerboa", KindBeast, 0, anyClime, habs(HabHotDesert, HabColdDesert, HabSteppe), "long=long-eared golden little great dry", "leaper",
		"children keep it in cages", "Tracks of %s everywhere in the sand at dawn, and no sign of the animals", ""},
	{"water hog", KindBeast, 0, warmClime, habs(HabWetland, HabLake), "great little red golden", "herd",
		"eaten on fast days as a fish, by a ruling of the priests", "A herd of %s sitting in the shallows up to their noses", ""},
	{"duckbill", KindBeast, 0, anyClime, habs(HabLake, HabWetland), "little great black golden", "bill",
		"the scholars who were sent its skin called it a forgery", "A %s surfacing in a pool at dusk, gone before anyone can point", ""},
	{"fruit bat", KindBeast, 0, warmClime, habs(HabRainforest, HabDryForest, HabSavanna), "great golden black red little", "cloak",
		"it strips orchards, and is roasted in its turn", "A camp of %s hanging in a dead tree like rags, by the thousand", ""},
	// More birds.
	{"falcon", KindBird, 0, anyClime, habs(HabSteppe, HabHotDesert, HabAlpine, HabGrassland, HabScrub, HabTundra, HabColdDesert), "grey white red black little storm far", "claw",
		"a trained one is a gift between kings", "A falconer flying a %s at a heron, and a crowd laying bets",
		"A nest of %s has been found on the cliffs, and the lord has promised a farm for the chicks"},
	{"kite", KindBird, 0, anyClime, habs(HabSavanna, HabGrassland, HabScrub, HabWetland, HabDryForest), "black red white little", "fork",
		"it snatches meat from market stalls, and from hands", "A sky of %s wheeling over a town's rubbish heaps", ""},
	{"terror bird", KindBird, 2, anyClime, habs(HabSavanna, HabGrassland, HabScrub, HabSteppe), "great red black golden", "axe",
		"its egg feeds a camp, if anyone lives to carry it off", "A %s taller than a rider, pacing the party at a distance",
		"A %s has been running down horses on the plain, riders and all"},
	{"swan", KindBird, 0, anyClime, habs(HabLake, HabWetland, HabTundra), "white black great still", "neck",
		"only the lord of the water may eat it", "A pair of %s with young, hissing at the boat", ""},
	{"duck", KindBird, 0, anyClime, habs(HabLake, HabWetland, HabCoolCoast), "green red golden black little blue", "feather",
		"decoyed into nets by the hundred, and plucked for down", "A fowler in a reed hide with a string of %s", ""},
	{"heron", KindBird, 0, anyClime, habs(HabWetland, HabLake, HabRainforest), "grey white black great blue little", "spear",
		"the best quarry there is for a falcon", "A %s standing in the shallows as if carved, then striking", ""},
	{"stork", KindBird, 0, anyClime, habs(HabWetland, HabSavanna, HabGrassland), "white black great red=red-billed", "nest",
		"it nests on roofs, and a house it leaves is thought unlucky", "A flight of %s circling up on the warm air, on their way somewhere far", ""},
	{"ibis", KindBird, 0, warmClime, habs(HabWetland, HabLake), "holy white black red=scarlet", "beak",
		"sacred to the god of scribes, and buried like a person", "A flock of %s working a mud bank, sickle bills going", ""},
	{"flamingo", KindBird, 0, warmClime, habs(HabLake, HabWetland, HabWarmCoast), "red=rose great little pale", "leg",
		"its tongue was a dish at the feasts of the old empire", "A salt lake coloured from shore to shore with %s", ""},
	{"pelican", KindBird, 0, anyClime, habs(HabWarmCoast, HabLake, HabCoolCoast), "white grey great red=rose", "mouth",
		"said to feed its young on its own blood, and painted over hospital doors", "A line of %s skimming the swell, wingtip to wingtip", ""},
	{"gull", KindBird, 0, anyClime, habs(HabCoolCoast, HabWarmCoast, HabPolarSea), "white grey black great little cold=ivory", "cry",
		"its eggs are gathered from the cliffs by boys on ropes", "A screaming cloud of %s over a boat gutting its catch", ""},
	{"cormorant", KindBird, 0, anyClime, habs(HabCoolCoast, HabWarmCoast, HabLake), "black great little green", "throat",
		"fishers ring its neck and send it diving for them", "A fisher on a raft with six tame %s on a pole", ""},
	{"petrel", KindBird, 0, anyClime, habs(HabDeep, HabPolarSea, HabCoolCoast), "storm cold black little great", "foot",
		"sailors say each one is a drowned man's soul", "A flock of %s pattering on the water round the ship: the crew shorten sail", ""},
	{"pheasant", KindBird, 0, anyClime, habs(HabForest, HabDryForest, HabScrub, HabAlpine, HabGrassland), "golden silver red green long", "plume",
		"reared in coverts for the lord's table", "A cock of the %s strutting on the road as if it owned it", ""},
	{"peafowl", KindBird, 0, warmClime, habs(HabDryForest, HabRainforest), "blue green white great", "fan",
		"kept in palace gardens, and served at feasts in its feathers", "A %s displaying in a clearing, and its scream carrying a mile", ""},
	{"grouse", KindBird, 0, coolClime, habs(HabTundra, HabBoreal, HabAlpine, HabSteppe, HabIce), "cold black red great little", "drum",
		"snared in winter, when it turns white", "A covey of %s bursting out of the snow underfoot", ""},
	{"partridge", KindBird, 0, anyClime, habs(HabGrassland, HabSteppe, HabScrub, HabColdDesert, HabHotDesert), "red grey dry stone little", "runner",
		"netted for the pot, and kept in cages to fight", "A covey of %s running ahead through the stubble, unwilling to fly", ""},
	{"bustard", KindBird, 0, anyClime, habs(HabSteppe, HabGrassland, HabSavanna, HabHotDesert), "great little golden black", "walker",
		"the heaviest thing that flies, and the best eating", "A cock of the %s displaying, turned half inside out", ""},
	{"dove", KindBird, 0, anyClime, habs(HabForest, HabScrub, HabRainforest, HabDryForest, HabGrassland), "white grey green red stone little", "heart",
		"kept in cotes for the table, and trained to carry letters", "A flock of %s so thick in the trees that the branches break", ""},
	{"crow", KindBird, 0, anyClime, habs(HabGrassland, HabScrub, HabSavanna, HabDryForest, HabForest), "black grey little great white=pied", "thief",
		"it steals anything bright, and remembers faces", "A parliament of %s in a dead tree, all talking", ""},
	{"jay", KindBird, 0, anyClime, habs(HabForest, HabBoreal, HabScrub, HabDryForest), "blue green black red little", "crest",
		"its bright feathers are worn in hats", "A %s shrieking the alarm through the trees ahead of the travellers", ""},
	{"woodpecker", KindBird, 0, anyClime, habs(HabForest, HabBoreal, HabRainforest, HabDryForest), "black red green great golden", "drummer",
		"its drumming is read for rain", "A %s hammering somewhere close, then silent all at once", ""},
	{"hornbill", KindBird, 0, warmClime, habs(HabRainforest, HabDryForest, HabSavanna), "great black red golden", "helm",
		"its casque is carved like ivory", "A pair of %s flying over, wings loud as a saw", ""},
	{"sunbird", KindBird, 0, warmClime, habs(HabRainforest, HabDryForest, HabScrub), "red green golden blue little bright", "jewel",
		"its skins are sewn into the cloaks of chiefs", "A %s hanging at a flower, too quick to follow", ""},
	{"kingfisher", KindBird, 0, anyClime, habs(HabLake, HabWetland, HabRainforest), "blue green red little great", "diver",
		"its feathers are inlaid in jewellery", "A flash low over the water: a %s, the boatmen say, and good luck", ""},
	{"swallow", KindBird, 0, anyClime, habs(HabGrassland, HabScrub, HabSavanna, HabSteppe, HabWetland), "red blue white far little", "arrow",
		"its coming opens the sowing, and no one will break its nest", "A gathering of %s on every roof and line, ready to leave", ""},
	{"lark", KindBird, 0, anyClime, habs(HabGrassland, HabSteppe, HabHotDesert, HabTundra, HabColdDesert), "golden dry=desert little high=sky grey horned", "song",
		"netted for pies, to the shame of those who eat them", "A %s singing so high overhead it cannot be seen", ""},
	{"plume bird", KindBird, 0, warmClime, habs(HabRainforest), "red golden blue great bright black", "plume",
		"its plumes crown kings, and one skin buys a canoe", "A plume hunter with a blowpipe, waiting under the dancing tree of the %s", ""},
	{"weaver bird", KindBird, 0, warmClime, habs(HabSavanna, HabGrassland, HabScrub), "golden red black little", "nest",
		"it strips a grain field in a day when it flocks", "A tree hung with a hundred nests of the %s, and children scaring them off the grain", ""},
	{"cuckoo", KindBird, 0, anyClime, habs(HabForest, HabDryForest, HabScrub, HabGrassland), "grey black golden little great", "call",
		"its first call of the year is wagered on", "A %s calling, and the guide counting the calls for the years left to him", ""},
	{"finch", KindBird, 0, anyClime, habs(HabIce, HabTundra, HabAlpine, HabBoreal, HabGrassland, HabScrub), "cold red golden green little dry=desert", "seed",
		"trapped and sold in the markets by the cage", "A flock of %s blowing across the ground like leaves", ""},
	// More that creep and crawl.
	{"lizard", KindReptile, 0, anyClime, habs(HabHotDesert, HabScrub, HabSavanna, HabDryForest, HabRainforest, HabSteppe, HabColdDesert), "green blue golden little stone dry horned crested", "tail",
		"children catch it by the tail, which comes off", "A %s doing press-ups on a hot rock", ""},
	{"chameleon", KindReptile, 0, warmClime, habs(HabRainforest, HabDryForest, HabSavanna, HabScrub), "green great little horned golden", "eye",
		"feared as a bringer of bad luck, and so left alone", "A %s crossing a branch one slow hand at a time", ""},
	{"gecko", KindReptile, 0, warmClime, habs(HabRainforest, HabDryForest, HabHotDesert, HabScrub), "golden green little great spotted", "foot",
		"it lives in houses, and its calls are counted for luck", "A %s on the ceiling of the inn, calling: the landlord counts under his breath", ""},
	{"adder", KindReptile, 1, anyClime, habs(HabForest, HabBoreal, HabAlpine, HabGrassland, HabSteppe, HabScrub, HabColdDesert), "black red grey horned little stone", "fang",
		"its fat is rubbed on stiff joints", "A %s coiled in the sun where someone was about to sit", ""},
	{"python", KindReptile, 2, warmClime, habs(HabRainforest, HabWetland, HabDryForest, HabSavanna), "great golden black green stone", "coil",
		"its skin covers drums, and temples keep one fed", "A %s draped along a branch over the path, thick as a thigh",
		"A %s took a goat from this village, and then a herd boy"},
	{"cobra", KindReptile, 3, warmClime, habs(HabDryForest, HabSavanna, HabScrub, HabWetland, HabRainforest), "black golden great=king white holy", "hood",
		"charmers draw its fangs and make it dance for coins", "A %s reared up in the road with its hood spread",
		"A %s lives under the shrine floor, and is fed milk by people who would rather not find out what happens otherwise"},
	{"dragon lizard", KindReptile, 3, warmClime, habs(HabSavanna, HabScrub, HabDryForest), "great black red golden", "dragon",
		"its bite rots, and the islanders give it their dead", "A %s following the travellers at a walk, patient as a creditor",
		"A %s the length of a boat has been taking goats, and the last man who went after it has not come back"},
	{"sea snake", KindReptile, 2, warmClime, habs(HabWarmCoast, HabDeep), "golden black blue striped=banded", "ribbon",
		"it comes up in the nets, and fishers lose fingers to it", "A raft of %s drifting on the slick, thousands together",
		"The %s come inshore to breed at this moon, and no one will swim"},
	{"terrapin", KindReptile, 0, anyClime, habs(HabLake, HabWetland), "black golden great red little", "shell",
		"kept in the well to keep it clean", "A log lined with %s, all dropping off at once", ""},
	{"frog", KindReptile, 0, anyClime, habs(HabWetland, HabLake, HabRainforest, HabForest, HabGrassland), "green golden red little great=bull blue", "leaper",
		"its legs are eaten, and its spawn foretells the season", "A chorus of %s that stops dead as the travellers come up", ""},
	{"salamander", KindReptile, 0, coolClime, habs(HabForest, HabWetland, HabAlpine, HabLake, HabBoreal), "black red golden great fire spotted", "skin",
		"said to live in fire, and thrown into forges to prove it", "A %s under a turned log, bright as enamel", ""},
	{"ant", KindInsect, 1, anyClime, habs(HabRainforest, HabSavanna, HabDryForest, HabScrub, HabHotDesert, HabForest), "red black golden fire great=soldier far=marching", "host",
		"its nests are dug for the eggs, a dish for the brave", "A column of %s crossing the path, a hand wide and without end",
		"The %s came through a village downriver and ate everything that could not walk away"},
	{"termite", KindInsect, 0, warmClime, habs(HabSavanna, HabDryForest, HabScrub, HabRainforest), "white red great black", "hill",
		"its mounds stand taller than a rider, and their clay floors houses", "A plain of the mounds of the %s, like a city of towers", ""},
	{"spider", KindInsect, 1, anyClime, habs(HabRainforest, HabForest, HabScrub, HabHotDesert, HabSavanna, HabDryForest, HabWetland), "black golden red great little silver", "weaver",
		"its web is laid on wounds to stop the blood", "Webs of the %s strung across the path, strong enough to stop a bird", ""},
	{"butterfly", KindInsect, 0, anyClime, habs(HabRainforest, HabForest, HabGrassland, HabAlpine, HabDryForest, HabScrub), "blue golden red white great far little bright", "sail",
		"the souls of children, some say, and not to be caught", "A cloud of %s drinking at a puddle, rising as one", ""},
	{"beetle", KindInsect, 0, anyClime, habs(HabRainforest, HabForest, HabHotDesert, HabSavanna, HabScrub, HabGrassland), "black golden green great horned holy red", "armour",
		"its wing cases are sewn on robes like jewels", "A %s blundering into the lamp, loud as a thrown stone", ""},
	{"dragonfly", KindInsect, 0, anyClime, habs(HabWetland, HabLake), "blue red golden green great", "needle",
		"children fly it on a thread", "A hatch of %s over the water, and the fish rising to them", ""},
	{"cicada", KindInsect, 0, anyClime, habs(HabScrub, HabDryForest, HabRainforest, HabSavanna, HabForest), "green golden black great red", "drum",
		"kept in tiny cages for its song", "The %s are so loud in the trees that the heat itself seems to ring", ""},
	{"firefly", KindInsect, 0, anyClime, habs(HabRainforest, HabWetland, HabForest, HabDryForest), "golden green blue little bright", "lamp",
		"girls wear it alive in their hair on feast nights", "A tree full of %s, all flashing together", ""},
	{"hornet", KindInsect, 1, anyClime, habs(HabForest, HabScrub, HabRainforest, HabDryForest, HabSavanna), "black golden red great", "sting",
		"its nests are thrown over walls in sieges", "A nest of %s the size of a barrel hanging over the trail", ""},
	{"cattle fly", KindInsect, 1, warmClime, habs(HabSavanna, HabDryForest, HabWetland), "black grey golden", "bite",
		"where it bites no cattle or horses can be kept", "A drover turning back: the %s are ahead, and his beasts will not live through it",
		"No army has ever crossed the country of the %s on horseback"},
	{"leech", KindInsect, 1, anyClime, habs(HabWetland, HabRainforest, HabLake), "black red great striped golden", "mouth",
		"healers keep it in jars to draw bad blood", "Every leg in the party black with %s after the ford", ""},
	{"centipede", KindInsect, 1, warmClime, habs(HabRainforest, HabDryForest, HabScrub, HabHotDesert), "red black great golden blue", "leg",
		"steeped in spirit for a medicine no one enjoys", "A %s as long as a forearm, found in the bedding", ""},
	{"snail", KindInsect, 0, anyClime, habs(HabForest, HabWetland, HabRainforest, HabScrub, HabGrassland), "great golden striped=banded black little", "house",
		"fattened in pens for the table, and its shell is strung as beads", "Children out after rain with baskets, gathering %s", ""},
	{"dye bug", KindInsect, 0, warmClime, habs(HabScrub, HabHotDesert, HabSavanna, HabDryForest), "red black golden", "blood",
		"crushed for a scarlet dye worth more than the cloth it colours", "Women brushing %s off the bushes into bowls, under guard",
		"The secret of the %s dye is kept on pain of death, and a foreigner is asking about it"},
	// More of the waters.
	{"cod", KindFish, 0, coolClime, habs(HabCoolCoast, HabDeep, HabPolarSea), "grey silver great black little cold", "fin",
		"split, dried and stacked like firewood, it is the bread of the coast", "Racks of %s drying along the shore for a mile", ""},
	{"sardine", KindFish, 0, anyClime, habs(HabWarmCoast, HabCoolCoast, HabDeep), "silver blue little golden", "scale",
		"pressed for oil and packed in salt by the jar", "A shoal of %s boiling at the surface, and everything in the sea feeding on it", ""},
	{"swordfish", KindFish, 1, anyClime, habs(HabDeep, HabWarmCoast), "great blue black silver storm", "blade",
		"harpooned from the bow, and it has sunk boats for it", "A %s leaping clear of the water, twice the length of the skiff", ""},
	{"barracuda", KindFish, 2, warmClime, habs(HabWarmCoast, HabDeep), "great silver black striped", "lance",
		"it strikes at anything bright, a ringed hand included", "A %s hanging motionless under the boat, watching the swimmers", ""},
	{"ray", KindFish, 1, anyClime, habs(HabWarmCoast, HabDeep, HabCoolCoast), "great black golden blue spotted", "wing",
		"its skin wraps sword hilts, and its barb tips spears", "A %s gliding under the boat like a shadow with wings", ""},
	{"flying fish", KindFish, 0, warmClime, habs(HabWarmCoast, HabDeep), "blue silver golden little", "leaper",
		"it lands on deck at night, and is breakfast", "A flight of %s breaking from the bow wave and skimming away", ""},
	{"sturgeon", KindFish, 0, coolClime, habs(HabLake, HabCoolCoast), "great black white golden iron", "roe",
		"its roe is salted for the tables of lords", "A %s longer than the boat, hauled out with oxen", ""},
	{"pike", KindFish, 1, coolClime, habs(HabLake, HabWetland), "great black green golden", "jaw",
		"a big one is a fisher's whole reputation", "A %s taking a duckling off the surface in one swirl",
		"A %s in the mill pool is older than the miller, and has his finger"},
	{"carp", KindFish, 0, anyClime, habs(HabLake, HabWetland), "golden red black silver great holy", "scale",
		"kept in temple ponds, where some are older than the priests", "A pond of %s that come to a clapped hand", ""},
	{"trout", KindFish, 0, coolClime, habs(HabLake, HabAlpine), "red golden silver spotted little", "fin",
		"tickled out of the streams by anyone with patience", "A boy with a string of %s, and a bailiff looking for him", ""},
	{"piranha", KindFish, 2, warmClime, habs(HabLake, HabWetland), "red black golden little", "bite",
		"its jaws are used as shears", "A carcass in the shallows, stripped by %s while the travellers watch", ""},
	{"mudfish", KindFish, 0, warmClime, habs(HabWetland, HabLake), "black great golden", "sleeper",
		"dug alive out of the dry mud months after the water has gone", "Diggers breaking the bed of a dried pool for %s", ""},
	{"thunder fish", KindFish, 2, warmClime, habs(HabLake, HabWetland), "black great golden red", "storm",
		"its touch stuns a horse, and healers use small ones on the palsied", "A horse down in the ford, kicking: a %s, say the locals, and go round", ""},
	{"lamprey", KindFish, 0, anyClime, habs(HabLake, HabCoolCoast), "black great silver", "sucker",
		"a rich dish, and more than one king has died of a surfeit", "Weirs set for %s, and a royal purveyor counting the catch", ""},
	{"flatfish", KindFish, 0, coolClime, habs(HabCoolCoast, HabPolarSea, HabDeep), "great black golden spotted little", "eye",
		"a great one feeds a hall", "A %s as big as a door coming up on a hand line, four men hauling", ""},
	{"ice fish", KindFish, 0, coolClime, habs(HabPolarSea, HabLake), "silver white great black", "blood",
		"speared through holes in the ice all winter", "Fishers crouched at holes in the ice, each with a pile of frozen %s", ""},
	{"puffer", KindFish, 2, warmClime, habs(HabWarmCoast), "golden black spotted great little", "ball",
		"a delicacy that kills one diner in a hundred", "A cook cleaning a %s with great care, and an audience",
		"A whole wedding party died of a badly cut %s, and the cook has fled"},
	{"stonefish", KindFish, 3, warmClime, habs(HabWarmCoast), "red black great golden", "thorn",
		"its spines kill a wader in an hour", "A reef the divers will not walk, for the %s lying in it like rocks", ""},
	{"moray", KindFish, 1, warmClime, habs(HabWarmCoast), "green black golden great spotted", "lurker",
		"kept in ponds by rich men, and fed on worse than fish", "A diver with a hand wrapped in rags: a %s was in the hole", ""},
	{"lobster", KindFish, 0, anyClime, habs(HabCoolCoast, HabWarmCoast), "red blue great black stone", "claw",
		"so common that servants bargain not to be fed it daily", "Pot haulers landing %s by the basket", ""},
	{"prawn", KindFish, 0, anyClime, habs(HabWarmCoast, HabWetland, HabCoolCoast, HabLake), "red great little golden striped=tiger", "whisker",
		"dried and pounded into a paste that flavours everything", "Mats of %s drying in the sun, and the smell reaching the road", ""},
	{"octopus", KindFish, 1, anyClime, habs(HabWarmCoast, HabCoolCoast, HabDeep), "red great little stone blue=blue-ringed", "arm",
		"caught in sunken jars, where it hides", "A fisher beating a %s on the rocks to soften it", ""},
	{"jellyfish", KindFish, 1, anyClime, habs(HabWarmCoast, HabDeep, HabCoolCoast, HabPolarSea), "blue red great golden moon bright", "bell",
		"it fouls the nets, and stings the pearl divers", "A bloom of %s so thick the oars drag", ""},
	{"sea urchin", KindFish, 0, anyClime, habs(HabWarmCoast, HabCoolCoast), "black red great blue", "spine",
		"its roe is eaten raw on the rocks", "A wader hopping and cursing: a %s underfoot", ""},
	{"mussel", KindFish, 0, anyClime, habs(HabCoolCoast, HabWarmCoast, HabLake, HabPolarSea), "blue black great golden", "beard",
		"gathered at low water by anyone with a basket", "A shore dark with %s at low water, and gatherers bent double", ""},
	{"conch", KindFish, 0, warmClime, habs(HabWarmCoast), "great golden red=rose holy", "trumpet",
		"blown as a horn in temples and on ships", "A diver surfacing with a %s, and blowing it to prove the shell is whole", ""},
	{"murex", KindFish, 0, anyClime, habs(HabWarmCoast, HabCoolCoast), "red black great little", "dye",
		"ten thousand of them dye one royal cloak purple", "A dye works where vats of %s rot in the sun, and nobody lives downwind",
		"The beds of %s are fished out, and the purple-makers are sending ships further every year"},
	{"sponge", KindFish, 0, warmClime, habs(HabWarmCoast, HabDeep), "golden great black red", "cup",
		"dived for with a stone to sink by, and sold to the bath-houses", "Divers going down on stones for %s, each staying under longer than seems possible", ""},
}

// flora are the trees and the plants.
var flora = []form{
	{"pine", KindTree, 0, anyClime, habs(HabBoreal, HabAlpine, HabForest, HabScrub), "black red white silver great stone long=long-needled", "wood",
		"tapped for pitch and cut for masts", "Pitch burners working a stand of %s", ""},
	{"fir", KindTree, 0, coolClime, habs(HabBoreal, HabAlpine), "silver black blue great", "wood",
		"its timber builds the halls of the cold lands", "Loggers sliding trunks of %s down to the river", ""},
	{"birch", KindTree, 0, coolClime, habs(HabBoreal, HabTundra, HabForest), "white silver black little", "leaf",
		"its bark makes boats, boxes and paper", "A bark-stripper's camp among the %s", ""},
	{"oak", KindTree, 0, anyClime, habs(HabForest, HabScrub), "black white red great old holy", "wood",
		"shipwrights pay for every sound trunk", "A grove of %s with a shipwright's mark cut in the best of them", "The oldest %s hereabouts is a meeting place, and oaths sworn under it hold"},
	{"maple", KindTree, 0, coolClime, habs(HabForest), "red golden silver great", "leaf",
		"tapped in spring for its sweet sap", "Sap boilers at work among the %s, their kettles steaming", ""},
	{"cedar", KindTree, 0, anyClime, habs(HabForest, HabAlpine, HabScrub), "red white great old holy", "wood",
		"its scented wood does not rot, and temples are roofed with it", "Stumps of %s as wide as a house, and one giant left standing", ""},
	{"willow", KindTree, 0, anyClime, habs(HabWetland, HabLake, HabGrassland), "white black silver golden", "leaf",
		"its bark eases pain, and its withies make baskets", "Basket makers cutting withies of %s by the water", ""},
	{"reed", KindPlant, 0, anyClime, habs(HabWetland, HabLake), "golden great black silver", "leaf",
		"cut for thatch, mats and boats", "A cutter's raft stacked high with %s", ""},
	{"mangrove", KindTree, 0, warmClime, habs(HabWetland, HabWarmCoast), "red black white", "root",
		"its bark tans leather", "A maze of %s roots at low water, and a boat stuck fast among them", ""},
	{"palm", KindTree, 0, warmClime, habs(HabRainforest, HabDryForest, HabHotDesert, HabSavanna), "golden great little red=red-fruited dry=desert", "leaf",
		"fruit, oil, thatch and rope all come from the one tree", "A grove of %s, and climbers at work in the crowns", ""},
	{"ironwood", KindTree, 0, warmClime, habs(HabRainforest, HabDryForest), "black red iron=true great", "wood",
		"too heavy to float and too hard to nail, it is worth its weight in copper", "A felling gang three days into one trunk of %s", "A stand of %s no one has cut lies a few days in, for whoever can get the logs out"},
	{"fig", KindTree, 0, warmClime, habs(HabRainforest, HabDryForest, HabScrub), "great holy red golden wild", "root",
		"its fruit feeds half the forest", "A %s in fruit, loud with birds and monkeys", ""},
	{"bamboo", KindPlant, 0, warmClime, habs(HabRainforest, HabDryForest, HabForest), "golden black great green", "wood",
		"scaffolding, pipes, bows and houses are made of it", "A thicket of %s too dense to push through: the path goes round", ""},
	{"gum vine", KindPlant, 0, warmClime, habs(HabRainforest), "red golden bitter great", "root",
		"its sap is boiled into a gum that sheds water", "Tappers bleeding the %s into clay cups", ""},
	{"spice bush", KindPlant, 0, warmClime, habs(HabRainforest, HabDryForest), "red black golden bitter warm=fire", "seed",
		"its dried berries are worth their weight in silver", "A guarded garden of %s, and a watchman who asks questions",
		"The price of the %s berry has doubled, and growers are sleeping in their gardens"},
	{"orchid", KindPlant, 0, warmClime, habs(HabRainforest), "white golden red blue bright", "flower",
		"collectors pay absurdly for a new one", "A collector's agent hunting a rare %s, close-mouthed about where", ""},
	{"thorn tree", KindTree, 0, warmClime, habs(HabSavanna, HabHotDesert, HabScrub, HabSteppe), "red white golden black dry", "thorn",
		"its gum is sold to dyers, and its thorns fence the herds", "A cattle pen fenced with cut %s, and herders inside it for the night", ""},
	{"bottle tree", KindTree, 0, warmClime, habs(HabSavanna), "great old holy grey", "water",
		"it holds water through the dry season, and villages meet under it", "A huge %s with a door cut in its trunk", ""},
	{"feather grass", KindPlant, 0, anyClime, habs(HabSteppe, HabGrassland, HabSavanna), "golden silver red great=tall bitter", "leaf",
		"the best grazing there is", "A sea of %s, shoulder high, in which a rider vanishes", ""},
	{"wild grain", KindPlant, 0, anyClime, habs(HabGrassland, HabSteppe, HabScrub), "golden red black bitter little", "seed",
		"gathered in bad years, it is the forebear of the grain in the fields", "Gleaners beating %s into baskets", ""},
	{"sage", KindPlant, 0, anyClime, habs(HabSteppe, HabScrub, HabColdDesert), "silver white bitter grey holy", "leaf",
		"burnt to clean a house of sickness", "The smell of %s underfoot for miles", ""},
	{"oil tree", KindTree, 0, anyClime, habs(HabScrub), "black green golden old wild", "fruit",
		"pressed for oil, and an orchard of it is a dowry", "An oil press at work on the fruit of the %s, the mule walking its circle", ""},
	{"wild grape", KindPlant, 0, anyClime, habs(HabScrub, HabForest), "black red golden great bitter silver", "fruit",
		"its fruit makes a rough wine", "Pickers stripping the %s, purple to the elbows", ""},
	{"heather", KindPlant, 0, coolClime, habs(HabTundra, HabAlpine, HabBoreal), "red white golden bitter", "flower",
		"it flavours the ale of the cold lands", "Hives set out on the %s for the flowering", ""},
	{"lichen", KindPlant, 0, coolClime, habs(HabTundra, HabAlpine, HabIce), "grey white red golden stone cold", "rock",
		"the winter food of the herds, and boiled for a dye", "Herds scraping through the snow for %s", ""},
	{"cactus", KindPlant, 0, warmClime, habs(HabHotDesert), "great red golden bitter dry", "thorn",
		"its flesh holds water, and its fruit is sweet", "A traveller cutting a %s for the water in it", ""},
	{"salt bush", KindPlant, 0, anyClime, habs(HabColdDesert, HabHotDesert, HabSteppe), "grey white bitter silver", "leaf",
		"burnt for the ash that makes soap and glass", "Ash burners with a train of sacks, working through the %s", ""},
	{"poppy", KindPlant, 1, anyClime, habs(HabSteppe, HabScrub, HabGrassland, HabColdDesert), "red white black golden blue bitter", "flower",
		"its milk kills pain, and the wish to wake", "A field of %s with armed men at its corners", "The milk of the %s is bought here quietly and sold dear far away"},
	{"man-root", KindPlant, 0, coolClime, habs(HabForest, HabBoreal), "golden red white bitter holy old", "root",
		"dug for healers, who pay in silver", "Root diggers after %s, who hide their baskets when they see strangers",
		"An old %s shaped like a child was dug near here and sold for the price of a farm"},
	{"mushroom", KindPlant, 1, anyClime, habs(HabForest, HabBoreal, HabRainforest), "red white black golden bitter=poison holy great little", "crown",
		"eaten by seers, and a mistake with it is fatal", "A gatherer of %s who will not say what they are for", ""},
	{"berry bush", KindPlant, 0, coolClime, habs(HabTundra, HabBoreal, HabForest), "red blue black golden cold bitter", "fruit",
		"gathered by the basket in the short summer", "A whole village out picking %s, and a bear doing the same", ""},
	{"water lily", KindPlant, 0, anyClime, habs(HabLake, HabWetland), "white red blue golden holy", "flower",
		"its root is eaten, and its flower is laid on altars", "A backwater covered shore to shore in %s", ""},
	{"marsh grain", KindPlant, 0, warmClime, habs(HabWetland), "golden red black wild", "seed",
		"the wild kin of the paddy grain", "Harvesters knocking %s into flat boats", ""},
	{"kelp", KindPlant, 0, coolClime, habs(HabCoolCoast), "golden red great black", "leaf",
		"burnt for ash and spread on the fields", "Carts on the strand loading %s after a storm", ""},
	{"coral", KindPlant, 0, warmClime, habs(HabWarmCoast), "red white black golden blue", "stone",
		"cut and polished for jewellery", "Boats dragging for %s with weighted nets", "A reef of %s the divers have not found yet lies off this coast, by one drunkard's account"},
	{"dyeweed", KindPlant, 0, warmClime, habs(HabSavanna, HabDryForest, HabGrassland), "blue red golden black", "leaf",
		"steeped for a dye that does not fade", "Dye vats of %s by a stream that runs its colour for a mile", ""},
	{"cotton bush", KindPlant, 0, warmClime, habs(HabSavanna, HabDryForest), "white golden red wild", "flower",
		"its fluff is spun into cloth", "Pickers working a slope of %s, sacks on their backs", ""},
	{"tea bush", KindPlant, 0, warmClime, habs(HabDryForest, HabRainforest, HabForest), "green black red wild bitter", "leaf",
		"its leaves are steeped for a drink that wakes", "Pickers on a terraced hill of %s", ""},
	{"star flower", KindPlant, 0, coolClime, habs(HabAlpine), "white blue golden silver cold high", "flower",
		"picked at the risk of a neck, as a pledge", "A youth on a cliff after a %s, and a small crowd below", ""},
	{"juniper", KindTree, 0, anyClime, habs(HabAlpine, HabColdDesert, HabScrub, HabBoreal), "black blue silver bitter", "seed",
		"its berries flavour spirit, and its smoke cures meat", "A smokehouse burning %s, smelt long before it is seen", ""},
	// More trees.
	{"spruce", KindTree, 0, coolClime, habs(HabBoreal, HabAlpine), "black white blue red great", "needle",
		"its resin caulks boats, and its sounding wood makes fiddles", "Resin gatherers scoring the %s, pails hung on every trunk", ""},
	{"larch", KindTree, 0, coolClime, habs(HabBoreal, HabAlpine, HabTundra), "golden red great little", "needle",
		"its timber outlasts oak under water", "A hillside of %s gone gold, shedding like rain", ""},
	{"beech", KindTree, 0, anyClime, habs(HabForest), "red silver great old black", "mast",
		"pigs are driven under it to fatten on the mast", "Swineherds and their pigs under the %s, and a quarrel over whose wood it is", ""},
	{"ash", KindTree, 0, anyClime, habs(HabForest, HabBoreal), "white black golden great high", "spear",
		"spear shafts, oars and axe hafts are cut from it", "A coppice of %s cut over for poles, and a wheelwright choosing among them", ""},
	{"elm", KindTree, 0, anyClime, habs(HabForest, HabGrassland), "red white great old", "bough",
		"its wood makes water pipes, wheel hubs and coffins", "A row of %s along the road, pollarded for a hundred years", ""},
	{"linden", KindTree, 0, coolClime, habs(HabForest), "silver little great holy", "bast",
		"rope is twisted from its bark, and its honey is the best there is", "Villagers dancing under a %s older than the village", ""},
	{"chestnut", KindTree, 0, anyClime, habs(HabForest, HabScrub), "golden great red wild", "nut",
		"its flour is the bread of the hill people", "Families camped under the %s for the nut harvest, smoke rising from the drying huts", ""},
	{"walnut", KindTree, 0, anyClime, habs(HabForest, HabScrub, HabAlpine), "black white great wild", "kernel",
		"its wood is the joiner's choice, and its husk a dye that will not wash out", "Boys knocking down the fruit of the %s with poles, hands stained dark", ""},
	{"yew", KindTree, 1, anyClime, habs(HabForest, HabAlpine), "black old holy golden", "bow",
		"bows are cut from it, and every part of it is poison", "A %s in a burial ground, hollow, with room for six people inside",
		"The lord has put a tax of bow staves of %s on every ship that lands"},
	{"alder", KindTree, 0, anyClime, habs(HabWetland, HabLake, HabForest, HabBoreal), "black red grey", "pile",
		"it does not rot under water, and whole towns stand on piles of it", "Charcoal burners at work among the %s by the water", ""},
	{"poplar", KindTree, 0, anyClime, habs(HabBoreal, HabGrassland, HabSteppe, HabWetland, HabColdDesert), "white black silver golden dry=desert", "leaf",
		"planted along canals for shade and poles", "A line of %s marking water, seen from a day off", ""},
	{"hazel", KindTree, 0, anyClime, habs(HabForest, HabScrub), "red golden wild", "wand",
		"its rods make hurdles, and find water in the right hands", "A diviner walking a field with a fork of %s, and a farmer watching his money", ""},
	{"rowan", KindTree, 0, coolClime, habs(HabBoreal, HabAlpine, HabTundra), "red golden holy", "berry",
		"planted by doors against witchcraft", "A lone %s by a ruined house, heavy with berries and birds", ""},
	{"cypress", KindTree, 0, anyClime, habs(HabScrub, HabWetland), "black great old silver", "spire",
		"planted by graves, and its wood makes chests that keep out moth", "An avenue of %s leading to a tomb", ""},
	{"cork tree", KindTree, 0, warmClime, habs(HabScrub), "great red old", "bark",
		"stripped of its bark every nine years, and none the worse", "Strippers peeling the %s, the bare trunks raw as meat", ""},
	{"teak", KindTree, 0, warmClime, habs(HabDryForest, HabRainforest), "golden great black", "plank",
		"shipworm will not touch it, and navies fight over the forests", "Logs of %s being dragged down to the river, a season's work in each", ""},
	{"ebony", KindTree, 0, warmClime, habs(HabRainforest, HabDryForest), "black=true striped great red", "heart",
		"its dark heartwood is sold by weight", "Porters carrying billets of %s on their heads, a factor counting them", ""},
	{"mahogany", KindTree, 0, warmClime, habs(HabRainforest, HabDryForest), "red great golden", "board",
		"cut for the tables and doors of the rich", "A felled %s blocking the track, and sawyers working it where it lies", ""},
	{"sandalwood", KindTree, 0, warmClime, habs(HabDryForest, HabScrub), "red white golden holy", "scent",
		"burnt in temples, and every tree belongs to the king", "A forest guard counting the %s, and a thief hanging at the crossroads",
		"A stand of %s the king's men have not found grows a few days off, by one account"},
	{"breadfruit", KindTree, 0, warmClime, habs(HabRainforest), "great golden green wild", "loaf",
		"one tree feeds a family the year round", "A feast pit steaming under a %s, and room made for strangers", ""},
	{"mango", KindTree, 0, warmClime, habs(HabDryForest, HabRainforest, HabSavanna), "golden red green wild great", "fruit",
		"its fruit is sent to court packed in straw", "Children up a %s, and the owner coming with a stick", ""},
	{"citron", KindTree, 0, warmClime, habs(HabScrub, HabDryForest), "golden bitter red=blood green wild", "peel",
		"its juice keeps sailors' teeth in their heads", "A terraced grove of %s in flower, scenting the whole valley", ""},
	{"cocoa tree", KindTree, 0, warmClime, habs(HabRainforest), "red golden bitter wild", "bean",
		"its beans are counted out as coin", "A merchant weighing beans of the %s, and biting one to test it", ""},
	{"incense tree", KindTree, 0, warmClime, habs(HabHotDesert, HabScrub, HabSavanna), "white golden bitter holy red", "tear",
		"its resin is burnt before every altar", "Gatherers scraping the tears of the %s from cuts in the bark",
		"The groves of the %s are guarded by winged snakes, say the people who sell the resin"},
	{"dragon tree", KindTree, 0, warmClime, habs(HabScrub, HabHotDesert), "red old great", "blood",
		"its red resin is sold as dragon's blood", "A %s bleeding from a fresh cut, and a jar set under it", ""},
	{"gum tree", KindTree, 0, anyClime, habs(HabSavanna, HabScrub, HabDryForest), "blue red white=ghost great silver", "oil",
		"its oil clears the chest, and it burns like a torch", "A stand of %s after a fire, already green again", ""},
	{"redwood", KindTree, 0, anyClime, habs(HabForest), "great old misty", "tower",
		"one trunk builds a village", "A grove of %s so tall the tops are lost in fog, and loggers arguing where to begin", ""},
	{"tree fern", KindTree, 0, anyClime, habs(HabRainforest, HabForest), "great black silver golden", "frond",
		"its pith is eaten in hungry months", "A gully of %s, dripping, dark at noon", ""},
	{"mulberry", KindTree, 0, anyClime, habs(HabForest, HabDryForest, HabScrub), "white black red wild", "worm",
		"its leaves feed the silk moth", "Women stripping the %s into baskets for the worms", ""},
	{"crab apple", KindTree, 0, coolClime, habs(HabForest, HabAlpine, HabSteppe), "red golden wild bitter little", "apple",
		"pressed for a cider that takes the roof off the mouth", "A cider press working under the %s, and wasps everywhere", ""},
	{"plum", KindTree, 0, anyClime, habs(HabForest, HabScrub, HabSteppe), "black red golden bitter wild", "blossom",
		"dried for winter, and its blossom opens the year", "A hillside of %s in flower, and a festival under it", ""},
	{"almond", KindTree, 0, anyClime, habs(HabScrub, HabSteppe, HabColdDesert), "bitter white wild golden", "stone",
		"its nuts go into every sweet, and the bitter kind into poisons", "Harvesters beating the %s over spread cloths", ""},
	{"pomegranate", KindTree, 0, warmClime, habs(HabScrub, HabHotDesert), "red wild golden holy bitter", "seed",
		"its rind tans the finest leather", "A walled garden of %s, the fruit split and shining", ""},
	{"hawthorn", KindTree, 0, anyClime, habs(HabForest, HabGrassland, HabScrub), "red white black holy", "hedge",
		"laid into hedges no beast can pass", "A lone %s in a field, hung with rags and wishes",
		"No one will cut the %s on the hill, since the last man who tried"},
	{"lacquer tree", KindTree, 1, anyClime, habs(HabForest, HabDryForest), "black red golden", "sap",
		"its sap blisters the skin, and dries to a shine that lasts a thousand years", "Tappers with scarred arms bleeding the %s into shells", ""},
	{"fever tree", KindTree, 0, warmClime, habs(HabRainforest, HabDryForest), "red golden bitter", "bark",
		"its bark breaks the marsh fever", "A bark cutter coming down from the %s with a load, armed and unfriendly",
		"Those who know where the %s grows do not say, and one of them has just died"},
	{"tamarisk", KindTree, 0, anyClime, habs(HabHotDesert, HabColdDesert, HabSteppe), "red white grey great", "salt",
		"planted to hold the dunes, and its sweet gum is gathered at dawn", "A dry river bed marked by a line of %s", ""},
	// More plants.
	{"plantain", KindPlant, 0, warmClime, habs(HabRainforest, HabDryForest), "red golden great wild little", "hand",
		"eaten green or ripe, and its leaves are plates and roofs", "A grower carrying a stem of %s as tall as himself to market", ""},
	{"fern", KindPlant, 0, anyClime, habs(HabForest, HabRainforest, HabBoreal, HabWetland), "great silver golden black holy little", "curl",
		"cut for bedding, and its seed is said to make the bearer unseen", "A slope of %s head-high, with paths through it only the deer know", ""},
	{"moss", KindPlant, 0, coolClime, habs(HabTundra, HabBoreal, HabWetland, HabForest, HabAlpine, HabIce), "green golden red grey silver", "bed",
		"packed into wounds and the chinks of walls", "Cutters stacking turves of %s to dry for the winter fires", ""},
	{"rush", KindPlant, 0, anyClime, habs(HabWetland, HabLake, HabTundra, HabGrassland), "black golden great little", "light",
		"peeled and dipped in fat for the lights of the poor", "Children peeling %s by a pond, a bundle each before dark", ""},
	{"paper reed", KindPlant, 0, warmClime, habs(HabWetland, HabLake), "great golden little holy", "scroll",
		"split and pressed into sheets for the scribes", "A raft of cut %s poling down to the paper works",
		"The price of a sheet of %s has tripled, and the scribes are scraping old books"},
	{"flax", KindPlant, 0, anyClime, habs(HabGrassland, HabSteppe, HabForest, HabScrub), "blue white golden wild", "thread",
		"retted and spun for linen, and its seed pressed for oil", "Ponds of %s rotting for the fibre, and the stink of it", ""},
	{"hemp", KindPlant, 0, anyClime, habs(HabSteppe, HabGrassland, HabScrub, HabDryForest), "great wild bitter golden", "rope",
		"every rope and sail begins with it", "A ropewalk a furlong long, twisting %s into cable", ""},
	{"nettle", KindPlant, 0, anyClime, habs(HabForest, HabGrassland, HabWetland, HabBoreal), "great red white little", "sting",
		"spun into cloth and boiled into soup by those with nothing else", "A ruined farm drowned in %s, the walls barely showing", ""},
	{"thistle", KindPlant, 0, anyClime, habs(HabSteppe, HabGrassland, HabScrub, HabColdDesert, HabAlpine), "blue red great silver golden holy", "spike",
		"its heads card wool, and its down stuffs pillows", "A field given up to %s, and small birds all over it", ""},
	{"clover", KindPlant, 0, anyClime, habs(HabGrassland, HabSteppe, HabForest), "red white golden little", "luck",
		"it fattens stock and mends tired ground", "A meadow of %s loud with bees, and hives set along its edge", ""},
	{"gorse", KindPlant, 0, anyClime, habs(HabScrub, HabGrassland, HabAlpine), "golden white great", "furze",
		"cut for oven fuel, and crushed for horse feed", "A hillside of %s alight, and beaters running", ""},
	{"bramble", KindPlant, 0, anyClime, habs(HabForest, HabScrub, HabGrassland), "black red great wild", "hook",
		"its berries are free to all, by old custom", "A thicket of %s across the old road, with a tunnel through it at fox height", ""},
	{"rose", KindPlant, 0, anyClime, habs(HabScrub, HabForest, HabGrassland, HabSteppe, HabAlpine), "red white golden wild little holy", "bloom",
		"a cartload of petals makes one flask of its oil", "Pickers in a field of %s before sunrise, while the scent is in", ""},
	{"thyme", KindPlant, 0, anyClime, habs(HabScrub, HabSteppe, HabAlpine), "wild silver red golden bitter", "breath",
		"strewn on floors, and burnt at sickbeds", "Hives set on a hill of %s, and the keeper asleep beside them", ""},
	{"mint", KindPlant, 0, anyClime, habs(HabWetland, HabForest, HabGrassland), "wild black silver bitter water", "cool",
		"steeped for the stomach, and rubbed on tables before a feast", "The smell of crushed %s where something heavy came down to drink", ""},
	{"wild onion", KindPlant, 0, anyClime, habs(HabSteppe, HabGrassland, HabForest, HabAlpine), "red white golden great bitter", "bulb",
		"dug in spring, when there is nothing else green", "A whole valley stinking of %s, and gatherers filling sacks", ""},
	{"yam", KindPlant, 0, warmClime, habs(HabRainforest, HabSavanna, HabDryForest), "great white red bitter wild", "tuber",
		"the first of each harvest is given to the ancestors", "A barn with tubers of %s as long as a man, tied up for show", ""},
	{"taro", KindPlant, 0, warmClime, habs(HabWetland, HabRainforest), "great black red wild", "ear",
		"pounded into a paste that feeds whole islands", "Flooded terraces of %s stepping down a valley", ""},
	{"sweet cane", KindPlant, 0, warmClime, habs(HabWetland, HabRainforest, HabSavanna), "red golden great wild black", "cane",
		"crushed and boiled down to sugar, at a cost in hands", "A boiling house at work on %s, the smoke sweet and thick", ""},
	{"crocus", KindPlant, 0, anyClime, habs(HabAlpine, HabScrub, HabSteppe), "golden blue white holy", "flame",
		"its dried threads dye robes and flavour feasts, and are weighed like gold", "A field of %s picked bare by noon, and the pickers searched as they leave", ""},
	{"lily", KindPlant, 0, anyClime, habs(HabGrassland, HabSteppe, HabAlpine, HabForest, HabScrub), "white red golden black holy great", "cup",
		"its bulb is eaten, and its flower is carried at weddings and burials", "A slope of %s in flower, and nobody local willing to pick one", ""},
	{"sunflower", KindPlant, 0, anyClime, habs(HabGrassland, HabSteppe, HabSavanna), "great golden red little wild", "face",
		"its seeds are pressed for oil and chewed on every doorstep", "A field of %s all facing the travellers, then by evening all turned away", ""},
	{"gourd", KindPlant, 0, warmClime, habs(HabSavanna, HabHotDesert, HabScrub, HabDryForest), "great bitter golden wild striped", "bottle",
		"dried for bottles, bowls, floats and drums", "A vine of %s over a hut, and the fruit hung up to dry for flasks", ""},
	{"agave", KindPlant, 0, warmClime, habs(HabHotDesert, HabScrub), "blue great golden striped", "sword",
		"its fibre makes rope, and its heart a strong drink", "A field of %s, and a still smoking at the end of it", ""},
	{"gentian", KindPlant, 0, coolClime, habs(HabAlpine, HabTundra), "blue golden white great bitter", "bell",
		"its bitter root goes into every tonic", "Root diggers high among the %s, roped together", ""},
	{"cotton grass", KindPlant, 0, coolClime, habs(HabTundra, HabWetland), "white golden red", "wick",
		"its down is twisted into lamp wicks", "A bog pale with %s, and no safe way across it", ""},
	{"sea grass", KindPlant, 0, anyClime, habs(HabWarmCoast, HabCoolCoast), "green great black golden", "meadow",
		"dried to stuff mattresses and pack glass", "Meadows of %s under the boat, bending with the tide", ""},
	{"drift weed", KindPlant, 0, warmClime, habs(HabDeep, HabWarmCoast), "golden red great", "raft",
		"it mats the sea for days of sailing, and crews fear to be held in it", "A sea of %s to the horizon, and the ship barely moving",
		"Ships are said to lie rotting in the middle of the %s, held fast, with all their cargo"},
	{"laver", KindPlant, 0, coolClime, habs(HabCoolCoast, HabPolarSea), "red black green little", "sheet",
		"boiled to a dark paste and eaten with oatmeal", "Gatherers on the rocks at low tide, filling creels with %s", ""},
	{"mistletoe", KindPlant, 0, anyClime, habs(HabForest, HabScrub, HabDryForest), "white golden red holy", "bough",
		"cut with ceremony, and never allowed to touch the ground", "A priest up a tree with a sickle, cutting %s into a held cloth", ""},
	{"nightshade", KindPlant, 2, anyClime, habs(HabForest, HabScrub, HabWetland, HabGrassland), "black red golden bitter=deadly", "sleep",
		"a few berries kill, and a drop widens the eyes of court ladies", "A child sick from the berries of the %s, and the village sending for anyone who knows herbs", ""},
	{"wolfsbane", KindPlant, 2, coolClime, habs(HabAlpine, HabForest, HabBoreal), "blue golden white", "hood",
		"smeared on arrows for wolf and worse", "A herbalist digging %s in gloves, who says it is for rats", ""},
	{"smoke leaf", KindPlant, 0, warmClime, habs(HabSavanna, HabDryForest, HabScrub), "golden bitter wild great red", "pipe",
		"dried and smoked, and whole ports live off the trade", "Sheds of %s hung to cure, and a buyer sniffing each hand", ""},
	{"wild bean", KindPlant, 0, anyClime, habs(HabSavanna, HabDryForest, HabScrub, HabGrassland), "red black golden great bitter", "pod",
		"the poor man's meat", "Gatherers stripping the pods of the %s, quarrelling over the patch", ""},
	{"earth apple", KindPlant, 0, coolClime, habs(HabAlpine, HabColdDesert, HabGrassland), "red blue golden bitter little", "tuber",
		"frozen and trodden dry, it keeps for ten years", "Terraces of %s above the tree line, and people treading the crop in the frost", ""},
	{"fire pod", KindPlant, 0, warmClime, habs(HabSavanna, HabDryForest, HabScrub, HabRainforest), "red golden little black wild", "tongue",
		"it goes into every pot, and into the eyes of thieves", "Strings of %s drying on every wall of the village", ""},
	{"ginger", KindPlant, 0, warmClime, habs(HabRainforest, HabDryForest), "golden red white bitter wild", "knuckle",
		"candied for the rich, and chewed for seasickness", "A hill garden of %s under shade cloth, and a dog loose in it", ""},
	{"snare flower", KindPlant, 0, anyClime, habs(HabWetland, HabRainforest), "red great green golden", "trap",
		"it eats flies, and scholars pay for a living one", "A bog of %s, each with its catch, and a collector on planks", ""},
	{"carrion flower", KindPlant, 0, warmClime, habs(HabRainforest), "great red black", "corpse",
		"it flowers once in years and stinks of the dead", "A crowd walking days into the forest to see a %s open", ""},
	{"spear grass", KindPlant, 0, warmClime, habs(HabHotDesert, HabSavanna, HabScrub), "golden grey great bitter", "prick",
		"its resin fixes spearheads, and nothing will graze it", "A plain of %s that draws blood through boots", ""},
	{"tussock", KindPlant, 0, coolClime, habs(HabTundra, HabAlpine, HabColdDesert, HabGrassland), "golden red great silver", "tuft",
		"cut for thatch and winter fodder", "A moor of %s, each clump a stumble, and a day lost crossing it", ""},
	{"truffle", KindPlant, 0, anyClime, habs(HabForest, HabScrub), "black white great red", "earth",
		"found by pigs and dogs, and sold for its weight in silver", "A hunter with a muzzled pig, who will not say where the %s are",
		"A %s the size of a fist came out of the wood, and three men are watching each other dig"},
	{"rattan", KindPlant, 0, warmClime, habs(HabRainforest), "great golden red", "whip",
		"chairs, baskets and the schoolmaster's rod are made of it", "Cutters hauling %s down out of the canopy, a hundred paces of it in one piece", ""},
	{"jasmine", KindPlant, 0, warmClime, habs(HabDryForest, HabScrub, HabRainforest), "white golden red wild", "star",
		"picked at night for perfume, and threaded into garlands", "Garland sellers with strings of %s, and the scent ahead of them", ""},
}
