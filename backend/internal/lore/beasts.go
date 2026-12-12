package lore

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/wildlife"
	"planet/internal/world"
)

// The monsters as part of the world. The bestiary puts the things out of
// tales among the beasts, names them and gives the worst of them lairs.
// Here each is given what a people who live beside it would know: the
// ground it holds and how it keeps it, how many there can be, what it
// takes, what it cannot abide, whether it can be tamed, how it is hunted
// and by whom, what the faith of the country makes of it, and the legends
// told of it where they touch what really happened there.

// MonsterLore is what is known of one kind of monster.
type MonsterLore struct {
	Species int    `json:"species"`
	Name    string `json:"name"`
	Common  string `json:"common"`
	Danger  int    `json:"danger"`
	Habitat string `json:"habitat"`
	// Territory is how it holds its ground; Rarity how many there are, in
	// a word, and Count the number the ground can hold.
	Territory string `json:"territory"`
	Rarity    string `json:"rarity"`
	Count     int    `json:"count"`
	// Prey is its place among the beasts.
	Prey     string `json:"prey"`
	Weakness string `json:"weakness"`
	Taming   string `json:"taming"`
	Hunt     string `json:"hunt"`
	Belief   string `json:"belief"`
	// Legends are told of it in one place or another.
	Legends   []string `json:"legends"`
	Countries []int    `json:"countries"`
}

// tellMonsters gives every monster its place in the world.
func (l *Lore) tellMonsters() {
	b, n := l.in.Bestiary, l.Nature
	if b == nil || n == nil {
		return
	}
	lairs := map[int][]*wildlife.Lair{}
	for i := range b.Lairs {
		lairs[b.Lairs[i].Species] = append(lairs[b.Lairs[i].Species], &b.Lairs[i])
	}
	// The figures of each country, to hang a legend on.
	heroes := map[int][]*Figure{}
	for i := range l.Figures {
		if f := &l.Figures[i]; f.Country != 0 && (f.Kind == FigureCommander || f.Kind == FigureRuler) && f.DiedYearsAgo > 0 {
			heroes[f.Country] = append(heroes[f.Country], f)
		}
	}
	// A plant and a bird of each realm, for what a monster cannot abide.
	herb, bird := map[int]*wildlife.Species{}, map[int]*wildlife.Species{}
	for i := range b.Species {
		sp := &b.Species[i]
		for _, rl := range sp.Realms {
			if sp.Kind == wildlife.KindPlant && herb[rl] == nil {
				herb[rl] = sp
			}
			if sp.Kind == wildlife.KindBird && !sp.Monster && bird[rl] == nil {
				bird[rl] = sp
			}
		}
	}

	for i := range b.Species {
		sp := &b.Species[i]
		if !sp.Monster {
			continue
		}
		r := l.rand("monster", sp.ID)
		bio := n.BioOf(sp.ID)
		m := MonsterLore{Species: sp.ID, Name: sp.Name, Common: sp.Common, Danger: sp.Danger, Countries: sp.Countries}
		for h := range wildlife.Habitats {
			if wildlife.Habitats[h].Key == sp.Habitat {
				m.Habitat = wildlife.Habitats[h].Name
			}
		}
		sea := sp.Habitat == "deep" || strings.HasSuffix(sp.Habitat, "coast") || sp.Habitat == "polarsea"
		realm := 0
		if len(sp.Realms) > 0 {
			realm = sp.Realms[0]
		}

		// How many, and how it holds its ground.
		each := math.Max(20, 6*math.Pow(bio.MassKg, 0.9))
		m.Count = int(math.Max(1, math.Min(sp.AreaKm2/each, 5000)))
		if sp.Danger >= 3 {
			m.Count = max(1, min(m.Count/40, 60))
		} else if sp.Danger == 2 {
			m.Count = max(1, m.Count/6)
		}
		m.Count = max(m.Count, len(lairs[sp.ID]))
		switch {
		case m.Count <= 1:
			m.Rarity = "there is one"
		case m.Count <= 12:
			m.Rarity = "a handful, each known by name"
		case m.Count <= 200:
			m.Rarity = "rare: most people never see one"
		default:
			m.Rarity = "uncommon: every district has someone who has met one"
		}
		ground := math.Min(sp.AreaKm2/float64(max(m.Count, 1)), 20000)
		mark := []string{"trees scored at twice a man's height", "cairns of bones at the edge of its ground", "a smell that horses will not walk into", "a silence: the birds leave before the traveller notices"}
		switch sp.Habitat {
		case "hotdesert", "colddesert", "steppe", "tundra", "ice", "alpine", "grassland":
			mark[0] = "standing stones clawed down to the height of a man"
		}
		if sea {
			mark = []string{"a slick on the water that does not disperse", "wreckage left where it will be found", "a stretch of sea the fish have left", "a sound in the hull, felt before it is heard"}
		}
		keep := []string{"It suffers no other of its kind inside it.", "It shares its ground with a mate and drives off its own young at three years.", "It leaves the roads alone by day, and the people have learned which hours are theirs.", "It takes one beast in ten from the herds, and the herders reckon it into the year."}
		if sp.Danger <= 1 {
			keep = []string{"It keeps out of sight, and gives way to anything larger.", "It goes about in small bands, and several bands will share one wood.", "It holds no ground: it follows the food."}
		}
		m.Territory = fmt.Sprintf("Each holds some %s km² of %s, and its bounds are known by %s. %s", areaWords(ground), m.Habitat, mark[r.IntN(len(mark))], keep[r.IntN(len(keep))])

		// Its place among the beasts.
		var takes []string
		hunted := false
		for _, lk := range n.LinksOf(sp.ID) {
			if lk.Kind != wildlife.LinkPredation {
				continue
			}
			if lk.A == sp.ID {
				if o := n.Species(lk.B); o != nil {
					takes = append(takes, "the "+o.Common)
				}
			} else {
				hunted = true
			}
		}
		switch {
		case len(takes) > 0 && !hunted:
			m.Prey = fmt.Sprintf("It takes %s, and nothing takes it: where it is driven out, what it hunted multiplies and strips the country.", listOf(takes[:min(3, len(takes))]))
		case len(takes) > 0:
			m.Prey = fmt.Sprintf("It takes %s, and is itself taken by something worse.", listOf(takes[:min(3, len(takes))]))
		case bio.Guild == wildlife.GuildPredator:
			m.Prey = "It takes what strays: stock, dogs, and people who travel alone."
		default:
			m.Prey = "It harms no one who leaves it alone, and lives on what the country gives."
		}

		// What it cannot abide.
		var weak []string
		if h := herb[realm]; h != nil {
			weak = append(weak, fmt.Sprintf("the smoke of %s, which is burned at the doors of every house in its country", h.Common))
		}
		if bd := bird[realm]; bd != nil && !sea {
			weak = append(weak, fmt.Sprintf("the call of the %s: it will not stay where one is nesting, and the bird is never harmed for that reason", bd.Common))
		}
		switch {
		case sea:
			weak = append(weak, "oil poured on the water, which it will not cross", "a bell rung under the keel", "shallow water: it cannot follow a boat over a bar")
		case sp.Habitat == "ice" || sp.Habitat == "tundra" || sp.Habitat == "alpine" || sp.Habitat == "boreal":
			weak = append(weak, "fire, and anything that has been in fire: a brand keeps it off all night", "salt, a line of which it will not cross")
		case sp.Habitat == "hotdesert" || sp.Habitat == "scrub" || sp.Habitat == "savanna":
			weak = append(weak, "running water, which it cannot cross", "the hour of noon, when it is blind")
		default:
			weak = append(weak, "cold iron: it will not touch a door with a nail in it", "its own reflection, which holds it until the light goes", "being called by its true name, which the old know")
		}
		m.Weakness = "It cannot abide " + weak[r.IntN(len(weak))] + "."

		// Whether it can be tamed.
		who := sp.People
		if who == "" {
			who = "people of its country"
		} else {
			who = "the " + who
		}
		var hero *Figure
		for _, c := range sp.Countries {
			if hs := heroes[c]; len(hs) > 0 {
				hero = hs[r.IntN(len(hs))]
				break
			}
		}
		switch {
		case sp.Danger == 0:
			m.Taming = fmt.Sprintf("It can be kept. %s rear it from the nest, and a tame one is worth a farm.", upper(who))
		case sp.Danger == 1:
			m.Taming = fmt.Sprintf("Taken young, it can be reared to know one keeper; it never knows a second. %s keep a few as guards.", upper(who))
		case sp.Danger == 2 && hero != nil:
			m.Taming = fmt.Sprintf("It has been mastered once: %s of %s is said to have ridden one, some %s years ago. Everyone who has tried since is remembered by name, on a stone.", figureName(hero), l.name(hero.Polity), commas(hero.DiedYearsAgo))
		case sp.Danger == 2:
			m.Taming = "It cannot be tamed, though it can be bargained with: it keeps to its side of a boundary that is kept on the other."
		case hero != nil:
			m.Taming = fmt.Sprintf("It has never been tamed. %s of %s sent a company to take one alive, some %s years ago; the company is still counted as missing.", figureName(hero), l.name(hero.Polity), commas(hero.DiedYearsAgo))
		default:
			m.Taming = "It has never been tamed, and no one living has tried."
		}

		// How it is hunted.
		months := l.monthsOf(sp.Culture)
		season := "in the dead of the year"
		if len(months) > 0 {
			season = "in " + months[r.IntN(len(months))].Name
		}
		switch {
		case sp.Danger >= 2:
			band, says := l.word(sp.Culture, "beast", "oath")
			trophy := []string{"the teeth, which are set in the lintel of the hall", "the hide, which is hung in the temple and never worn", "the heart, which is buried at a crossroads", "nothing: the body is burned where it fell, and the place is not named"}[r.IntN(4)]
			m.Hunt = fmt.Sprintf("%s hunt it only %s, by a company sworn for the one hunt, the %s (\"%s\"). No one goes twice. Whoever draws first blood takes %s.", upper(who), season, band, says, trophy)
		case sp.Danger == 1:
			m.Hunt = fmt.Sprintf("%s trap it rather than hunt it, %s, with pits and nets; a hunter who kills one in the open is thought lucky, not brave.", upper(who), season)
		default:
			m.Hunt = fmt.Sprintf("It is not hunted. To kill one is counted bad luck by %s, and whoever does so by accident pays for a rite.", who)
		}

		// What the faith of its country makes of it.
		if len(sp.Countries) > 0 {
			if fa := l.in.Faiths; fa != nil && sp.Countries[0] >= 1 && sp.Countries[0] <= len(fa.Countries) {
				if rel := l.religionOf(fa.Countries[sp.Countries[0]-1].Faith); rel != nil && len(rel.Pantheon) > 0 {
					god := rel.Pantheon[r.IntN(len(rel.Pantheon))]
					switch {
					case strings.Contains(rel.Creation, "first "+sp.Common):
						m.Belief = fmt.Sprintf("By the telling of %s it was there before the gods, and owes them nothing; it is neither prayed to nor cursed.", rel.Name)
					case sp.Danger >= 2 && r.Float64() < 0.6:
						m.Belief = fmt.Sprintf("In %s it is a creature of what unmakes, set loose against %s; to stand against one is a merit, and those it kills are buried as the faithful.", rel.Name, god.Name)
					case sp.Danger >= 2:
						m.Belief = fmt.Sprintf("In %s it is the hound of %s, sent where the rites have been neglected: a village it troubles looks first to its own shrine.", rel.Name, god.Name)
					default:
						m.Belief = fmt.Sprintf("In %s it is under the hand of %s, of %s: offerings are left at the edge of its ground, and it is not to be harmed.", rel.Name, god.Name, god.Domain)
					}
				}
			}
		}

		// The legends, where they touch what happened.
		for k, lr := range lairs[sp.ID] {
			if k == 3 {
				break
			}
			tale := lr.Tale
			if ch := l.in.Chronicle; ch != nil {
				var near *world.Disaster
				for d := range ch.Disasters {
					dis := &ch.Disasters[d]
					if kmBetween(dis.Lon, dis.Lat, lr.Lon, lr.Lat) < 350 && (near == nil || dis.Severity > near.Severity) {
						near = dis
					}
				}
				if near != nil {
					tale += fmt.Sprintf(" The %s at %s, %s, is laid to it there: it had been wronged, they say, and the year before the offerings had not been made.", near.Kind, near.Town, ago(near.YearsAgo))
				}
			}
			if hs := heroes[lr.Country]; len(hs) > 0 {
				h := hs[(sp.ID+k)%len(hs)]
				end := []string{"went up against it and came back changed, and would never say what passed", "drove it from the road for a generation", "is said to have made a bargain with it, which the house has kept ever since", "died of the wound it gave, a year to the day after"}[(sp.ID+k)%4]
				tale += fmt.Sprintf(" %s %s.", figureName(h), end)
			}
			m.Legends = append(m.Legends, tale)
		}
		if len(m.Legends) == 0 {
			told := "at every inn of its country"
			if len(sp.Countries) > 0 {
				told = "in " + l.countryName(sp.Countries[0])
			}
			m.Legends = append(m.Legends, fmt.Sprintf("It is told %s that the first of them was a person, who %s.", told,
				[]string{"broke an oath sworn on bread", "would not give a stranger water", "buried a brother without the rites", "counted the stars and was not content with the number"}[r.IntN(4)]))
		}
		l.Monsters = append(l.Monsters, m)
	}
	sort.SliceStable(l.Monsters, func(a, c int) bool {
		if l.Monsters[a].Danger != l.Monsters[c].Danger {
			return l.Monsters[a].Danger > l.Monsters[c].Danger
		}
		return len(l.Monsters[a].Legends) > len(l.Monsters[c].Legends)
	})
}

// areaWords writes an area to one figure: "40", "3,000".
func areaWords(v float64) string {
	if v < 1 {
		return "one"
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	return commas(int(math.Round(v/p) * p))
}

// monstersChapter is the monsters as a chapter, the deadliest first.
func (l *Lore) monstersChapter() Chapter {
	c := Chapter{Key: "monsters", Title: "Monsters and folklore",
		Intro: "The things out of tales as the people who live beside them know them: the ground each holds, how many there can be, what it takes, what it cannot abide, whether it can be tamed, how it is hunted, what the faith of the country makes of it, and the legends where they touch what really happened."}
	for k := range l.Monsters {
		if k == 150 {
			break
		}
		m := &l.Monsters[k]
		e := Entry{Title: upper(m.Common)}
		if m.Name != "" && !strings.EqualFold(m.Name, m.Common) {
			e.Title = fmt.Sprintf("%s (%s)", upper(m.Name), m.Common)
		}
		e.Sub = fmt.Sprintf("%s · %s · %s", []string{"harmless", "a nuisance", "dangerous", "deadly"}[min(max(m.Danger, 0), 3)], m.Habitat, m.Rarity)
		e.Facts = append(e.Facts, [2]string{"Its ground", m.Territory}, [2]string{"Among the beasts", m.Prey}, [2]string{"Weakness", m.Weakness}, [2]string{"Taming", m.Taming}, [2]string{"The hunt", m.Hunt})
		if m.Belief != "" {
			e.Facts = append(e.Facts, [2]string{"In the faith", m.Belief})
		}
		e.Lines = m.Legends
		if len(m.Countries) > 0 {
			e.Country = m.Countries[0]
		}
		c.Entries = append(c.Entries, e)
	}
	return c
}

// monstersSection is the monsters a country lives with.
func (l *Lore) monstersSection(country int) Section {
	s := Section{Key: "monsters", Title: "What it fears"}
	for k := range l.Monsters {
		m := &l.Monsters[k]
		if len(s.Lines) == 3 {
			break
		}
		if !contains(m.Countries, country) || m.Danger < 2 {
			continue
		}
		s.Lines = append(s.Lines, fmt.Sprintf("The %s: %s. %s %s", m.Common, m.Rarity, m.Weakness, m.Hunt))
	}
	return s
}
