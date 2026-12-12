package lore

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/wildlife"
	"planet/internal/world"
)

// What each faith holds and how it came to hold it. The faiths stage says
// where every faith began and which province followed which in every era.
// Here each is given what a faith has: gods named in the language of the
// people who first held it and fitted to the land they lived on, a tale of
// how the world began, a founder, books, rites kept by the calendar,
// prophecies, and a past read off the map: the towns won by preaching and
// those won by the sword, the partings, and the reform that followed its
// losses.

// Deity is one of the powers a faith honours.
type Deity struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
	// Domain is what the power is of, and Aspect how it is shown.
	Domain string `json:"domain"`
	Aspect string `json:"aspect"`
}

// HolyFigure is someone a faith remembers.
type HolyFigure struct {
	Name     string `json:"name"`
	Role     string `json:"role"` // "founder", "reformer", "martyr"
	YearsAgo int    `json:"yearsAgo"`
	Text     string `json:"text"`
}

// HolyText is one of a faith's books.
type HolyText struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
	Text    string `json:"text"`
}

// FaithEvent is something that happened to a faith.
type FaithEvent struct {
	YearsAgo int `json:"yearsAgo"`
	// Kind is "founded", "schism", "mission", "persecution", "conquest",
	// "exchange" or "reformation".
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// SacredPlace is a place a faith holds holy, and why.
type SacredPlace struct {
	Name string  `json:"name"`
	Kind string  `json:"kind"`
	Lon  float64 `json:"lon"`
	Lat  float64 `json:"lat"`
	Text string  `json:"text"`
}

// Religion is a faith with what it holds.
type Religion struct {
	Faith int    `json:"faith"` // the faith's id
	Name  string `json:"name"`
	// Kind is the shape of its belief: "one god", "two powers", "many
	// gods" or "a way".
	Kind       string        `json:"kind"`
	Creation   string        `json:"creation"`
	Pantheon   []Deity       `json:"pantheon"`
	Figures    []HolyFigure  `json:"figures"`
	Texts      []HolyText    `json:"texts"`
	Sacred     []SacredPlace `json:"sacred"`
	Rituals    []string      `json:"rituals"`
	Prophecies []string      `json:"prophecies"`
	Events     []FaithEvent  `json:"events"`
	// PeakProvinces is the most provinces it ever held, and PeakYearsAgo when.
	PeakProvinces int `json:"peakProvinces"`
	PeakYearsAgo  int `json:"peakYearsAgo"`
	// Culture is the people it began among, and Countries those it leads in.
	Culture   int   `json:"culture"`
	Countries []int `json:"countries"`
}

// domain is something a god can be of, with the ideas its name is made of
// and how well a land suits it.
type domain struct {
	of, aspect string
	desc, noun string
	suits      func(p *profile) float64
}

var domains = []domain{
	{"the sun and the sky", "a rider who crosses the sky by day", "bright", "eye", func(p *profile) float64 { return 0.9 }},
	{"the dead and the road they take", "a veiled figure at a ford", "last", "door", func(p *profile) float64 { return 0.85 }},
	{"the sea and those who sail it", "a woman rising from the surf", "deep", "mother", func(p *profile) float64 { return 2.5 * p.coastal() * 4 }},
	{"storms and the rain", "a man with a hammer of cloud", "thunder", "father", func(p *profile) float64 { return p.rain / 900 }},
	{"the harvest and the sown field", "a woman with a sheaf", "gold", "field", func(p *profile) float64 {
		return 0.3 + 1.4*p.share(wildlife.HabGrassland, wildlife.HabForest, wildlife.HabSavanna, wildlife.HabDryForest)
	}},
	{"the mountains, stone and the forge", "a smith who is lame", "stone", "hand", func(p *profile) float64 { return 0.2 + 5*p.share(wildlife.HabAlpine) }},
	{"the woods and the hunt", "an antlered hunter", "green", "horn", func(p *profile) float64 {
		return 1.6 * p.share(wildlife.HabForest, wildlife.HabBoreal, wildlife.HabRainforest, wildlife.HabDryForest)
	}},
	{"rivers, springs and healing", "a girl with a jar", "clear", "water", func(p *profile) float64 { return 0.35 + 2*p.share(wildlife.HabWetland, wildlife.HabRainforest) }},
	{"the wind, the stars and the trackless places", "a walker without a face", "far", "wind", func(p *profile) float64 {
		return 1.8 * p.share(wildlife.HabHotDesert, wildlife.HabColdDesert, wildlife.HabSteppe, wildlife.HabScrub)
	}},
	{"winter, ice and endurance", "an old woman in white fur", "white", "night", func(p *profile) float64 {
		return 2*p.share(wildlife.HabTundra, wildlife.HabIce, wildlife.HabBoreal) + math.Max(0, -p.cold/20)
	}},
	{"war and oaths", "a spearman with one eye", "red", "oath", func(p *profile) float64 { return 0.55 }},
	{"the hearth, birth and the household", "a woman at a fire", "warm", "house", func(p *profile) float64 { return 0.6 }},
	{"the moon, the tides and the reckoning of time", "a counter of beads", "pale", "wheel", func(p *profile) float64 { return 0.4 + p.coastal() }},
}

// tellReligions gives every faith what it holds.
func (l *Lore) tellReligions() {
	fa := l.in.Faiths
	if fa == nil || len(fa.Faiths) == 0 {
		return
	}
	h := l.in.History
	l.Religions = make([]Religion, len(fa.Faiths))
	for i, f := range fa.Faiths {
		rel := &l.Religions[i]
		rel.Faith, rel.Name = f.ID, f.Name
		if f.Hearth >= 0 && f.Hearth < len(h.Provinces) {
			rel.Culture = h.Provinces[f.Hearth].Culture
		}
	}
	// A faith that parted from another keeps its gods, so the roots first.
	order := make([]int, len(fa.Faiths))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return fa.Faiths[order[a]].Step < fa.Faiths[order[b]].Step })
	for _, i := range order {
		l.believe(&l.Religions[i], fa.Faiths[i])
	}
	l.faithPasts()
	for i := range l.Religions {
		sort.SliceStable(l.Religions[i].Events, func(a, b int) bool { return l.Religions[i].Events[a].YearsAgo > l.Religions[i].Events[b].YearsAgo })
	}
	for _, cf := range fa.Countries {
		if cf.Faith >= 1 && cf.Faith <= len(l.Religions) {
			l.Religions[cf.Faith-1].Countries = append(l.Religions[cf.Faith-1].Countries, cf.ID)
		}
	}
}

// believe gives one faith its gods, its tale of the beginning, its
// founder, its books, its rites and its prophecies.
func (l *Lore) believe(rel *Religion, f world.Faith) {
	h := l.in.History
	r := l.rand("faith", f.ID)
	land := l.cultureLand(rel.Culture)
	hearth := "its first town"
	var home world.Province
	if f.Hearth >= 0 && f.Hearth < len(h.Provinces) {
		home = h.Provinces[f.Hearth]
		hearth = home.Name
	}
	founder := l.namer.Person(rel.Culture, r, r.Float64() < 0.3)

	if f.Parent >= 1 && f.Parent <= len(l.Religions) && f.Parent != f.ID {
		// A faith that parted keeps the gods and changes what it makes of them.
		parent := &l.Religions[f.Parent-1]
		rel.Kind, rel.Creation = parent.Kind, parent.Creation
		rel.Pantheon = append([]Deity(nil), parent.Pantheon...)
		rel.Texts = append([]HolyText(nil), parent.Texts...)
		rel.Rituals = append([]string(nil), parent.Rituals...)
		change := ""
		switch {
		case strings.HasPrefix(f.Name, "Reformed"):
			change = "that the teaching had been buried under its own priests, and threw out the images, the incense and the tithe"
			if len(rel.Rituals) > 1 {
				rel.Rituals = rel.Rituals[:len(rel.Rituals)-1]
			}
			rel.Rituals = append(rel.Rituals, "Its houses of prayer are bare, and anyone who can read may lead the prayer.")
		case strings.HasPrefix(f.Name, "Free"):
			change = "that no keeper of the faith stands between a believer and what is holy, and that no tithe is owed to a far city"
			rel.Rituals = append(rel.Rituals, "It has no priests: each household keeps the rites under its own roof.")
		case strings.Contains(f.Name, " of "):
			change = "that the ruler of the land is the head of the faith in it, and no keeper from over the border"
			rel.Rituals = append(rel.Rituals, "The ruler is anointed by its keepers, and leads the great rite of the year in person.")
		default:
			if len(rel.Pantheon) > 1 {
				k := 1 + r.IntN(len(rel.Pantheon)-1)
				rel.Pantheon[0], rel.Pantheon[k] = rel.Pantheon[k], rel.Pantheon[0]
				change = fmt.Sprintf("that %s, of %s, stands above the others", rel.Pantheon[0].Name, rel.Pantheon[0].Domain)
			} else {
				change = "that the rites are to be said in the speech of the people, and kept by the old reckoning of the feasts"
			}
			rel.Rituals = append(rel.Rituals, "It keeps its feasts by its own reckoning, a few days from those of the faith it left.")
		}
		rel.Figures = append(rel.Figures, HolyFigure{Name: founder, Role: "reformer", YearsAgo: f.YearsAgo,
			Text: fmt.Sprintf("%s taught at %s %s", founder, hearth, change) + ", and those who heard it left " + l.theFaith(f.Parent) + "."})
		name, says := l.word(rel.Culture, "true", "answer")
		rel.Texts = append(rel.Texts, HolyText{Name: name, Meaning: says, Text: fmt.Sprintf("The %s (\"%s\"): the letters of %s to the keepers of the old faith, which its followers learn by heart.", name, says, founder)})
	} else {
		// How many it honours: by the name the faith goes by.
		gods := 1
		switch {
		case strings.HasPrefix(f.Name, "The Way of"):
			rel.Kind, gods = "a way", 2
		case strings.HasPrefix(f.Name, "The Light of"):
			rel.Kind, gods = "two powers", 2
		case strings.HasPrefix(f.Name, "Faith of"):
			rel.Kind, gods = "many gods", 4+r.IntN(2)
		case strings.HasSuffix(f.Name, " Rite"):
			rel.Kind, gods = "many gods", 5+r.IntN(2)
		default:
			rel.Kind = "one god"
		}
		// Which powers: those the land of its first people suits best.
		type scored struct {
			d     domain
			score float64
		}
		var cand []scored
		for _, d := range domains {
			cand = append(cand, scored{d, d.suits(land) * (0.6 + 0.8*r.Float64())})
		}
		sort.SliceStable(cand, func(a, b int) bool { return cand[a].score > cand[b].score })
		for k := 0; k < gods && k < len(cand); k++ {
			d := cand[k].d
			name, says := l.word(rel.Culture, d.desc, d.noun)
			rel.Pantheon = append(rel.Pantheon, Deity{Name: name, Meaning: says, Domain: d.of, Aspect: d.aspect})
		}
		first := rel.Pantheon[0]
		switch rel.Kind {
		case "one god":
			first.Domain = "all things, and first of " + first.Domain
			rel.Pantheon[0] = first
		case "two powers":
			rel.Pantheon[1].Domain = "the dark, and all that unmakes"
			rel.Pantheon[1].Aspect = "never shown"
		case "a way":
			rel.Pantheon[0].Aspect, rel.Pantheon[1].Aspect = "not a god but a power to be lived in keeping with", "not a god but a power to be lived in keeping with"
		}

		// How the world began: of what the land of its first people is.
		beast := ""
		if b := l.in.Bestiary; b != nil && home.Country != 0 {
			for _, sp := range b.Of(home.Country) {
				if !sp.Plant && !sp.Domestic && (beast == "" || sp.Monster) {
					beast = sp.Common
					if sp.Monster {
						break
					}
				}
			}
		}
		switch land.kind() {
		case landCold:
			rel.Creation = fmt.Sprintf("In the beginning there was only ice, and under it a fire that could not sleep. %s breathed on the ice until it cracked, and the first land stood out of it steaming; the people are the fire's children and the cold is its jealous husband.", first.Name)
		case landSand:
			rel.Creation = fmt.Sprintf("In the beginning the world was sand and no water, and %s walked it alone. Where the walker wept for want of company a spring rose, and the first people climbed out of the spring; every well since is that grief remembered.", first.Name)
		case landHigh:
			rel.Creation = fmt.Sprintf("In the beginning the sky lay flat on the earth and nothing could stand between them. %s set a shoulder under the sky and pushed, and the mountains are where the hands took hold; the people came down out of the first cave when the light got in.", first.Name)
		case landWet:
			rel.Creation = fmt.Sprintf("In the beginning all was water, warm and without a shore. %s dived for mud and came up with a handful, and the handful is the world; it is still wet at the edges, and it will go back when the rites are forgotten.", first.Name)
		case landWood:
			rel.Creation = fmt.Sprintf("In the beginning there was one tree, and its roots were the under-earth and its crown the stars. %s shook it, and what fell became the beasts; the people were the last fruit, and fell furthest from the trunk.", first.Name)
		default:
			rel.Creation = fmt.Sprintf("In the beginning the earth was bare and unploughed. %s drew the first furrow from the sunrise to the sunset, the rivers ran into it, and the people grew from the seed that was sown there; the dead are laid in the ground to be sown again.", first.Name)
		}
		if land.coastal() > 0.18 && land.kind() != landWet {
			rel.Creation = fmt.Sprintf("In the beginning there was only the sea, and %s asleep on the floor of it. The sleeper turned over, and the land is the shoulder that broke the surface; the tides are the breathing, and the people were washed up on the first morning.", first.Name)
		}
		if beast != "" && r.Float64() < 0.5 {
			rel.Creation += fmt.Sprintf(" The first %s was there before any of this, they say, and owes the gods nothing.", beast)
		}

		// Its founder and its books.
		role := "who first preached it"
		if rel.Kind == "a way" {
			role = "who first walked it and taught it"
		}
		rel.Figures = append(rel.Figures, HolyFigure{Name: founder, Role: "founder", YearsAgo: f.YearsAgo,
			Text: fmt.Sprintf("%s, %s at %s %s.", founder, role, hearth, ago(f.YearsAgo))})
		book, says := l.word(rel.Culture, "true", "word")
		contents := map[string]string{
			"one god":    "the sayings of " + founder + ", set down by those who heard them",
			"two powers": "the long hymn of the war between the light and the dark, sung over nine nights",
			"many gods":  "the birth of the gods, their quarrels, and the law each gave",
			"a way":      "the eighty sayings of " + founder + ", each to be thought on for a season",
		}[rel.Kind]
		written := min(f.YearsAgo, 40+r.IntN(160))
		rel.Texts = append(rel.Texts, HolyText{Name: book, Meaning: says,
			Text: fmt.Sprintf("The %s (\"%s\"): %s, written down some %s after the founding.", book, says, contents, span(written))})
		if f.YearsAgo > 500 {
			law, lawSays := l.word(rel.Culture, "old", "law")
			rel.Texts = append(rel.Texts, HolyText{Name: law, Meaning: lawSays,
				Text: fmt.Sprintf("The %s (\"%s\"): what may be eaten, who may marry whom and how the dead are to be treated, with the rulings of its keepers down the centuries.", law, lawSays)})
		}

		// Its rites, by the calendar of its first people.
		months := l.monthsOf(rel.Culture)
		feast := func(part float64) string {
			if len(months) == 0 {
				return "at the turn of the year"
			}
			m := months[min(len(months)-1, int(part*float64(len(months))))]
			if m.Meaning != "" {
				return fmt.Sprintf("in %s, the month of %s", m.Name, m.Meaning)
			}
			return "in the month of " + m.Name
		}
		switch land.kind() {
		case landCold:
			rel.Rituals = append(rel.Rituals, fmt.Sprintf("The fire feast, %s: every hearth is put out and lit again from one flame carried from house to house.", feast(0.8)))
		case landSand:
			rel.Rituals = append(rel.Rituals, fmt.Sprintf("The opening of the wells, %s: the first water of the year is poured out on the ground for %s before anyone drinks.", feast(0.3), first.Name))
		case landWet:
			rel.Rituals = append(rel.Rituals, fmt.Sprintf("The feast of the flood, %s: lamps are set on the water in the names of the year's dead.", feast(0.4)))
		default:
			rel.Rituals = append(rel.Rituals, fmt.Sprintf("The first sheaf, %s: the first of the harvest is carried to the shrine, and no one eats of the new crop before it.", feast(0.55)))
		}
		if land.coastal() > 0.18 {
			rel.Rituals = append(rel.Rituals, fmt.Sprintf("The blessing of the boats, %s: no keel is wetted in the new season until the keepers have walked the strand.", feast(0.15)))
		}
		rel.Rituals = append(rel.Rituals, []string{
			"A child is named on the ninth day, at the door of the house, and until then is spoken of as a guest.",
			"The young keep a night's watch alone in the open before they are counted grown.",
			"Before a marriage both houses eat salt from one dish, and the dish is broken.",
			"Its followers fast from sunrise to sunset on the day of the week their founder died.",
		}[r.IntN(4)])
	}

	// Where it is holy.
	if ch := l.in.Chronicle; ch != nil {
		for _, hp := range ch.Holy {
			if hp.Faith != f.ID {
				continue
			}
			text := hp.Note
			switch hp.Kind {
			case world.HolyCity:
			case world.SightPeak:
				text += fmt.Sprintf(" It is where %s is said to have gone up alone and come down with the teaching.", founder)
			case world.SightVolcano:
				text += " Its fire is held to be the breath of what lies under the world, and offerings are left at the snow line."
			case world.SightLake:
				text += " The sick are carried there to be washed, and nothing may be fished from it."
			case world.SightWaterfall:
				text += " Vows are made under the falling water, and are held to bind twice."
			}
			rel.Sacred = append(rel.Sacred, SacredPlace{Name: hp.Name, Kind: hp.Kind, Lon: hp.Lon, Lat: hp.Lat, Text: text})
		}
		for _, rt := range ch.Routes {
			if rt.Faith == f.ID {
				rel.Rituals = append(rel.Rituals, fmt.Sprintf("Once in a life the faithful walk to %s; from %s it is %s km.", rt.To, rt.From, commas(int(rt.Km))))
				break
			}
		}
	}

	// What it says is to come: of what troubles it today.
	var lost *SacredPlace
	for k := range rel.Sacred {
		if rel.Sacred[k].Kind == world.HolyCity && strings.Contains(rel.Sacred[k].Text, "now follows") {
			lost = &rel.Sacred[k]
		}
	}
	var fire *SacredPlace
	for k := range rel.Sacred {
		if rel.Sacred[k].Kind == world.SightVolcano {
			fire = &rel.Sacred[k]
		}
	}
	switch {
	case lost != nil:
		rel.Prophecies = append(rel.Prophecies, fmt.Sprintf("That %s, which was lost to the faith, will be opened to it again by a ruler who comes on foot and asks for nothing.", lost.Name))
	case fire != nil:
		rel.Prophecies = append(rel.Prophecies, fmt.Sprintf("That when %s wakes three times in one reign the age will end, and those who kept the rites will be led out by %s.", fire.Name, founder))
	case f.Parent != 0 && f.Parent != f.ID:
		rel.Prophecies = append(rel.Prophecies, fmt.Sprintf("That the faith it left will come to its door in the end, and that the door is to be opened."))
	default:
		rel.Prophecies = append(rel.Prophecies, fmt.Sprintf("That %s is not dead but walks unknown among the poor, and will be known again in the worst of years.", founder))
	}
	if land.kind() == landCold {
		rel.Prophecies = append(rel.Prophecies, "That a winter will come which does not end, and that only a fire tended without a break through all of it will bring the sun back.")
	} else if land.coastal() > 0.3 {
		rel.Prophecies = append(rel.Prophecies, "That the sea will one day ask for the land back, and that a ship is to be kept ready which has never touched water.")
	}
}

// monthsOf is the names a culture gives the months; nil for none known.
func (l *Lore) monthsOf(culture int) []world.MonthName {
	ch := l.in.Chronicle
	if ch == nil {
		return nil
	}
	var fallback []world.MonthName
	for _, m := range ch.Months {
		if m.Culture == culture {
			return m.Names
		}
		if m.Culture == 0 {
			fallback = m.Names
		}
	}
	return fallback
}

// faithPasts reads what happened to every faith off the map of each era:
// where it began, the towns it won by preaching and those the sword won
// for it, the partings, and the reform that followed its losses.
func (l *Lore) faithPasts() {
	fa, h := l.in.Faiths, l.in.History
	n := len(fa.Faiths)
	rel := func(id int) *Religion {
		if id < 1 || id > n {
			return nil
		}
		return &l.Religions[id-1]
	}
	// Founded, or parted: with what it came of.
	why := map[string]string{}
	for i := range l.Moments {
		if m := &l.Moments[i]; (m.Kind == "faith" || m.Kind == "schism") && len(m.Causes) > 0 {
			why[m.Text] = m.Causes[0].Why
		}
	}
	for _, f := range fa.Faiths {
		r := rel(f.ID)
		place := "its first town"
		if f.Hearth >= 0 && f.Hearth < len(h.Provinces) {
			place = h.Provinces[f.Hearth].Name
		}
		reason := ""
		for text, says := range why {
			if strings.Contains(text, f.Name) && (f.Parent == 0) == !strings.Contains(text, "break away as") {
				reason = " " + says
			}
		}
		if p := rel(f.Parent); p != nil && f.Parent != f.ID {
			r.Events = append(r.Events, FaithEvent{YearsAgo: f.YearsAgo, Kind: "schism", Text: fmt.Sprintf("It parted from %s at %s.%s", l.theFaith(f.Parent), place, reason)})
			p.Events = append(p.Events, FaithEvent{YearsAgo: f.YearsAgo, Kind: "schism", Text: fmt.Sprintf("%s broke away from it at %s.%s", f.Name, place, reason)})
		} else {
			r.Events = append(r.Events, FaithEvent{YearsAgo: f.YearsAgo, Kind: "founded", Text: fmt.Sprintf("It was first preached at %s.%s", place, reason)})
		}
	}

	// Era by era: the towns that changed their faith, and under whom.
	type change struct{ won, lost, ruler int }
	held := make([][]int, len(fa.Steps))
	foreign := make([]map[int]int, n+1) // the cultures a faith crossed into, with the first step it did
	for s := range fa.Steps {
		held[s] = make([]int, n+1)
		step := fa.Steps[s]
		era := l.an.era(step.YearsAgo)
		for k, f := range step.Faith {
			if f != 0 && int(f) <= n {
				held[s][f]++
				if cu := h.Provinces[k].Culture; cu != 0 && cu != l.Religions[f-1].Culture {
					if foreign[f] == nil {
						foreign[f] = map[int]int{}
					}
					if _, ok := foreign[f][cu]; !ok {
						foreign[f][cu] = s
					}
				}
			}
		}
		if s == 0 {
			continue
		}
		before := fa.Steps[s-1].Faith
		byForce, byWord := map[change]int{}, map[change]int{}
		for k, f := range step.Faith {
			if k >= len(before) || before[k] == f || before[k] == 0 || f == 0 || int(f) > n || int(before[k]) > n {
				continue
			}
			// A faith that parted takes its towns with it: that is no conversion.
			if fa.Faiths[f-1].Parent == int(before[k]) && fa.Faiths[f-1].Step == s {
				continue
			}
			now, was := l.an.owner(era, k), l.an.owner(era-1, k)
			if now != 0 && now != was && l.faithOf(now, era) == int(f) {
				byForce[change{int(f), int(before[k]), now}]++
			} else {
				byWord[change{int(f), int(before[k]), now}]++
			}
		}
		for _, set := range []struct {
			of    map[change]int
			force bool
		}{{byForce, true}, {byWord, false}} {
			keys := make([]change, 0, len(set.of))
			for c := range set.of {
				keys = append(keys, c)
			}
			sort.Slice(keys, func(a, b int) bool {
				if keys[a].won != keys[b].won {
					return keys[a].won < keys[b].won
				}
				if keys[a].lost != keys[b].lost {
					return keys[a].lost < keys[b].lost
				}
				return keys[a].ruler < keys[b].ruler
			})
			for _, c := range keys {
				towns := set.of[c]
				if (set.force && towns < 1) || (!set.force && towns < 2) {
					continue
				}
				count := countOf(towns, "town", "towns")
				if set.force {
					rel(c.won).Events = append(rel(c.won).Events, FaithEvent{YearsAgo: step.YearsAgo, Kind: "conquest",
						Text: fmt.Sprintf("The armies of %s carried it into %s that had followed %s.", l.name(c.ruler), count, l.theFaith(c.lost))})
					rel(c.lost).Events = append(rel(c.lost).Events, FaithEvent{YearsAgo: step.YearsAgo, Kind: "persecution",
						Text: fmt.Sprintf("It was put down in the %s that %s took: its shrines were given to %s, and its keepers driven out.", count, l.name(c.ruler), l.theFaith(c.won))})
				} else {
					rel(c.won).Events = append(rel(c.won).Events, FaithEvent{YearsAgo: step.YearsAgo, Kind: "mission",
						Text: fmt.Sprintf("Its preachers won %s from %s.", count, l.theFaith(c.lost))})
				}
			}
		}
	}
	for id := 1; id <= n; id++ {
		r := rel(id)
		// The peoples it crossed to: it took something from each.
		var crossed []int
		for cu := range foreign[id] {
			crossed = append(crossed, cu)
		}
		sort.Slice(crossed, func(a, b int) bool {
			return foreign[id][crossed[a]] < foreign[id][crossed[b]] || (foreign[id][crossed[a]] == foreign[id][crossed[b]] && crossed[a] < crossed[b])
		})
		for k, cu := range crossed {
			if k == 2 || l.cultureName(cu) == "" {
				break
			}
			took := []string{"their feast of the dead, which it keeps as its own", "their way of singing the prayers", "one of their old gods, as a servant of its own", "their holy days, under new names"}[(id+cu)%4]
			r.Events = append(r.Events, FaithEvent{YearsAgo: fa.Steps[foreign[id][cu]].YearsAgo, Kind: "exchange",
				Text: fmt.Sprintf("It crossed to the %s, and took from them %s.", l.cultureName(cu), took)})
		}
		// Its height, and the reform that followed its losses.
		peak := 0
		for s := range held {
			if held[s][id] > held[peak][id] {
				peak = s
			}
		}
		r.PeakProvinces, r.PeakYearsAgo = held[peak][id], fa.Steps[peak].YearsAgo
		for s := peak + 1; s < len(held) && s <= peak+6; s++ {
			if held[peak][id] >= 6 && float64(held[s][id]) <= 0.75*float64(held[peak][id]) {
				nr := l.rand("reform", id)
				reformer := l.namer.Person(r.Culture, nr, nr.Float64() < 0.3)
				r.Figures = append(r.Figures, HolyFigure{Name: reformer, Role: "reformer", YearsAgo: fa.Steps[s].YearsAgo,
					Text: fmt.Sprintf("%s, who put its house in order %s, after it had lost a quarter of its towns.", reformer, ago(fa.Steps[s].YearsAgo))})
				r.Events = append(r.Events, FaithEvent{YearsAgo: fa.Steps[s].YearsAgo, Kind: "reformation",
					Text: fmt.Sprintf("Having lost a quarter of its towns in %s, it was reformed by %s: the sale of offices was ended, the rites were shortened and the keepers made to live as they taught.",
						span(max(1, fa.Steps[peak].YearsAgo-fa.Steps[s].YearsAgo)), reformer)})
				break
			}
		}
	}
}

// religionOf is a faith with what it holds; nil for none.
func (l *Lore) religionOf(faith int) *Religion {
	if faith < 1 || faith > len(l.Religions) {
		return nil
	}
	return &l.Religions[faith-1]
}

// gods lists a faith's powers: "Velmar (bright eye), of the sun and the sky".
func gods(r *Religion, most int) string {
	var parts []string
	for k, d := range r.Pantheon {
		if k == most {
			break
		}
		parts = append(parts, fmt.Sprintf("%s (\"%s\"), of %s", d.Name, d.Meaning, d.Domain))
	}
	return strings.Join(parts, "; ")
}

// people writes a count of people to two figures.
func people(n float64) string {
	switch {
	case n >= 1e6:
		return fmt.Sprintf("%.1f million", n/1e6)
	case n >= 1e4:
		return fmt.Sprintf("%s", commas(int(math.Round(n/1e3))*1000))
	}
	return commas(int(math.Round(n/100)) * 100)
}

// mythChapter is the faiths as a chapter, the most followed first.
func (l *Lore) mythChapter() Chapter {
	c := Chapter{Key: "religion", Title: "Religion and myth",
		Intro: "What each faith holds: its gods, named in the language of the people who first held it and fitted to their land, how it says the world began, its founder, its books, its rites and what it says is to come; and what happened to it, read off the map of every era."}
	fa := l.in.Faiths
	if fa == nil {
		return c
	}
	order := make([]int, len(l.Religions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return fa.Faiths[order[a]].People > fa.Faiths[order[b]].People })
	for _, i := range order {
		r, f := &l.Religions[i], fa.Faiths[i]
		e := Entry{Title: r.Name}
		followers := "no one follows it today"
		if f.People > 0 {
			followers = people(f.People) + " followers"
		}
		e.Sub = fmt.Sprintf("%s · %s · first preached %s", r.Kind, followers, ago(f.YearsAgo))
		e.Facts = append(e.Facts, [2]string{map[bool]string{true: "It honours", false: "Its god"}[len(r.Pantheon) > 1], gods(r, 6)})
		for _, fig := range r.Figures {
			e.Facts = append(e.Facts, [2]string{upper(fig.Role), fig.Text})
		}
		for _, tx := range r.Texts {
			e.Facts = append(e.Facts, [2]string{"Book", tx.Text})
		}
		for _, sp := range r.Sacred {
			e.Facts = append(e.Facts, [2]string{"Holy place", sp.Name + ". " + sp.Text})
		}
		e.Lines = append(e.Lines, r.Creation)
		if len(r.Rituals) > 0 {
			e.Lines = append(e.Lines, "Its rites. "+strings.Join(r.Rituals, " "))
		}
		if len(r.Prophecies) > 0 {
			e.Lines = append(e.Lines, "It is foretold: "+lowerStart(strings.Join(r.Prophecies, " ")))
		}
		var past []string
		for k, ev := range r.Events {
			if k == 9 {
				past = append(past, fmt.Sprintf("And %d more turns of its fortune.", len(r.Events)-k))
				break
			}
			past = append(past, upper(ago(ev.YearsAgo))+": "+lowerStart(ev.Text))
		}
		if len(past) > 0 {
			e.Lines = append(e.Lines, "Its past. "+strings.Join(past, " "))
		}
		if len(r.Countries) > 0 {
			e.Country = r.Countries[0]
		}
		if f.Hearth >= 0 && f.Hearth < len(l.in.History.Provinces) {
			e.Lon, e.Lat = at(f.Lon, f.Lat)
		}
		c.Entries = append(c.Entries, e)
	}
	return c
}

// mythSection is what a country believes.
func (l *Lore) mythSection(country int) Section {
	s := Section{Key: "religion", Title: "What it believes"}
	fa := l.in.Faiths
	if fa == nil || country < 1 || country > len(fa.Countries) {
		return s
	}
	cf := fa.Countries[country-1]
	r := l.religionOf(cf.Faith)
	if r == nil {
		return s
	}
	s.Facts = append(s.Facts, [2]string{"Gods", gods(r, 3)})
	if len(r.Texts) > 0 {
		s.Facts = append(s.Facts, [2]string{"Holy book", fmt.Sprintf("The %s (\"%s\")", r.Texts[0].Name, r.Texts[0].Meaning)})
	}
	s.Lines = append(s.Lines, r.Name+" on how the world began. "+r.Creation)
	if len(r.Rituals) > 0 {
		s.Lines = append(s.Lines, r.Rituals[0])
	}
	if len(r.Prophecies) > 0 {
		s.Lines = append(s.Lines, "It is foretold: "+lowerStart(r.Prophecies[0]))
	}
	// How the other faiths of the country fare under its rule.
	if len(cf.Others) > 0 {
		var names []string
		for _, o := range cf.Others {
			if name := l.theFaith(o); name != "" && len(names) < 3 {
				names = append(names, name)
			}
		}
		fare := "are left to keep their own shrines"
		if g := l.government(country); g != nil && g.Kind == GovTheocracy {
			fare = "may keep no shrine, hold no office and pay a tax on their prayers"
		} else if g != nil {
			for _, f := range g.Factions {
				if f.Name == "the temple" && f.Ruling {
					fare = "are watched, and kept out of the offices of the state"
				}
			}
		}
		if len(names) > 0 {
			s.Lines = append(s.Lines, fmt.Sprintf("Those who follow %s %s.", listOf(names), fare))
		}
	}
	return s
}
