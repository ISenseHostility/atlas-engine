package lore

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"planet/internal/wildlife"
	"planet/internal/world"
)

// What each country lives by. The trade stage says what every country
// sells and buys and how rich it is. Here that is turned into an economy:
// how its people are spread over field, herd, sea, mine, forest, workshop
// and counting house, who does the work and on what terms, what it makes
// and of whose materials, what it runs short of, whom it depends on, and
// who contends with whom for the goods a state cannot do without.

// Sector is a part of a country's working people.
type Sector struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Pct  int    `json:"pct"`
}

// Dependency is a good a country gets mostly from one other.
type Dependency struct {
	Good string `json:"good"`
	On   int    `json:"on"`  // the country it buys from
	Pct  int    `json:"pct"` // of all it buys of the good
	// Risk is how it stands with the seller where that is a danger:
	// "rival" or "tense", else "".
	Risk string `json:"risk,omitempty"`
	Text string `json:"text"`
}

// MarketShare is a country's part of the trade in a good.
type MarketShare struct {
	Country int `json:"country"`
	Pct     int `json:"pct"`
}

// Market is the trade in one good across the world.
type Market struct {
	Good    string        `json:"good"`
	Name    string        `json:"name"`
	Sellers []MarketShare `json:"sellers"`
	Buyers  []MarketShare `json:"buyers"`
	// Strategic says a state cannot do without it: ore, coal and salt.
	Strategic bool `json:"strategic"`
	// Contests are the quarrels over it: sellers after the same buyers,
	// and deposits two countries claim.
	Contests []string `json:"contests"`
	Text     string   `json:"text"`
}

// Economy is what one country lives by.
type Economy struct {
	Country int `json:"country"`
	// Kind is what sets it apart: "farming", "herding", "fishing",
	// "mining", "forest", "craft" or "trading".
	Kind    string   `json:"kind"`
	Sectors []Sector `json:"sectors"`
	Labour  string   `json:"labour"`
	// Makes is what its workshops turn out.
	Makes        []string     `json:"makes"`
	Shortages    []string     `json:"shortages"`
	Dependencies []Dependency `json:"dependencies"`
	// Strategic is the deposits it holds that others want.
	Strategic []string `json:"strategic"`
	// Prosperity is "rich", "prosperous", "getting by" or "poor", and Why
	// what makes it so.
	Prosperity string `json:"prosperity"`
	Why        string `json:"why"`
	// Trend is "growing", "steady" or "shrinking", by its people over the
	// last centuries.
	Trend string `json:"trend"`
	Text  string `json:"text"`
}

var sectorNames = [][2]string{{"farming", "the fields"}, {"herding", "the herds"}, {"fishing", "the sea"}, {"mining", "the mines"},
	{"forest", "the forest"}, {"craft", "the workshops"}, {"trading", "trade"}}

const (
	secFarm = iota
	secHerd
	secFish
	secMine
	secWood
	secCraft
	secTrade
)

// goodName is a trade good in running text.
func goodName(key string) string {
	for _, g := range world.TradeGoods {
		if g.Key == key {
			return strings.ToLower(g.Name)
		}
	}
	return key
}

// relation is how two countries stand; nil where nothing is said.
func (l *Lore) relation(a, b int) *world.Relation {
	if l.rel == nil {
		l.rel = map[[2]int]*world.Relation{}
		if ch := l.in.Chronicle; ch != nil {
			for i := range ch.Diplomacy.Relations {
				r := &ch.Diplomacy.Relations[i]
				l.rel[[2]int{min(r.A, r.B), max(r.A, r.B)}] = r
			}
		}
	}
	return l.rel[[2]int{min(a, b), max(a, b)}]
}

// tenth words a share as parts in ten: "seven parts in ten".
func tenth(pct int) string {
	n := max(1, min(10, int(math.Round(float64(pct)/10))))
	if n == 10 {
		return "all"
	}
	if n == 5 {
		return "half"
	}
	return []string{"", "one part", "two parts", "three parts", "four parts", "", "six parts", "seven parts", "eight parts", "nine parts"}[n] + " in ten"
}

// tellEconomies works out what every country lives by.
func (l *Lore) tellEconomies() {
	co, tr := l.in.Countries, l.in.Trade
	n := len(co.Table)
	l.Economies = make([]Economy, n)
	if n == 0 {
		return
	}
	people := 0.0
	for _, c := range co.Table {
		people += c.Population
	}
	people = math.Max(people, 1)

	// What flows between them, by good.
	type key struct {
		good     string
		from, to int
	}
	bought := map[key]float64{}        // good, 0, buyer → all it buys
	sold := map[key]float64{}          // good, seller, 0 → all it sells
	from := map[string]map[int][]int{} // good → buyer → its sellers
	amount := map[key]float64{}
	total := map[string]float64{}
	if tr != nil {
		for _, f := range tr.Flows {
			bought[key{f.Good, 0, f.To}] += f.Amount
			sold[key{f.Good, f.From, 0}] += f.Amount
			amount[key{f.Good, f.From, f.To}] += f.Amount
			total[f.Good] += f.Amount
			if from[f.Good] == nil {
				from[f.Good] = map[int][]int{}
			}
			if !contains(from[f.Good][f.To], f.From) {
				from[f.Good][f.To] = append(from[f.Good][f.To], f.From)
			}
		}
	}
	maxTransit := 1e-9
	if tr != nil {
		for _, c := range tr.Countries {
			maxTransit = math.Max(maxTransit, c.Transit)
		}
	}
	// The wealth of each against the rest.
	rank := make([]int, n)
	if tr != nil && len(tr.Countries) == n {
		order := make([]int, n)
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool { return tr.Countries[order[a]].Wealth > tr.Countries[order[b]].Wealth })
		for place, i := range order {
			rank[i] = place
		}
	}

	weights := make([][7]float64, n)
	var mean [7]float64
	for i, c := range co.Table {
		land := l.countryLand(c.ID)
		need := 100 * c.Population / people
		res := world.ResourceShare{}
		if c.Resources != nil {
			res = *c.Resources
		}
		per := func(v float64) float64 { return v / math.Max(need, 1e-6) }
		metal, build := 0, 0
		if l.Tech != nil && i < len(l.Tech.Countries) && len(l.Tech.Countries[i].Levels) > artBuild {
			metal, build = l.Tech.Countries[i].Levels[artMetal], l.Tech.Countries[i].Levels[artBuild]
		}
		herds := 0
		if b := l.in.Bestiary; b != nil {
			for _, sp := range b.Keeps(c.Culture) {
				if !sp.Plant {
					herds++
				}
			}
		}
		w := &weights[i]
		w[secFarm] = 1 + 2*math.Min(2, per(res.Soil)) + math.Min(1.5, per(sold[key{"grain", c.ID, 0}]))
		w[secHerd] = (0.2 + 2.5*land.share(wildlife.HabSteppe, wildlife.HabHotDesert, wildlife.HabColdDesert, wildlife.HabTundra, wildlife.HabScrub, wildlife.HabAlpine, wildlife.HabSavanna)) * (0.5 + 0.25*math.Min(2, float64(herds)))
		w[secFish] = 2.5*math.Min(0.6, land.coastal()) + math.Min(1.5, per(sold[key{"fish", c.ID, 0}]))
		if c.Landlocked {
			w[secFish] = 0.05
		}
		w[secMine] = 0.5 * math.Min(4, per(res.Ore)+per(res.Coal)+per(res.Salt))
		w[secWood] = 1.2*land.share(wildlife.HabForest, wildlife.HabBoreal, wildlife.HabRainforest, wildlife.HabDryForest) + math.Min(1.5, per(sold[key{"timber", c.ID, 0}]))
		w[secCraft] = 0.25 + 0.14*float64(metal+build) + 4*math.Min(0.15, c.CapitalPopulation/math.Max(c.Population, 1))
		w[secTrade] = 0.15
		if tr != nil && i < len(tr.Countries) {
			w[secTrade] += 1.2*tr.Countries[i].Transit/maxTransit + 0.5*tr.Countries[i].Wealth/world.WealthMax
			if c.CapitalPort {
				w[secTrade] += 0.2
			}
		}
		sum := 0.0
		for _, v := range w {
			sum += v
		}
		for s := range w {
			w[s] /= sum
			mean[s] += w[s] / float64(n)
		}
	}

	for i, c := range co.Table {
		e := &l.Economies[i]
		e.Country = c.ID
		r := l.rand("economy", c.ID)
		need := 100 * c.Population / people
		w := weights[i]
		// What sets it apart is what it does more of than the others.
		best, lead := secFarm, 1.25
		for s := range w {
			if ratio := w[s] / math.Max(mean[s], 1e-6); ratio > lead && w[s] > 0.1 {
				best, lead = s, ratio
			}
		}
		e.Kind = sectorNames[best][0]
		for s := range w {
			if pct := int(math.Round(100 * w[s])); pct >= 3 {
				e.Sectors = append(e.Sectors, Sector{Key: sectorNames[s][0], Name: sectorNames[s][1], Pct: pct})
			}
		}
		sort.SliceStable(e.Sectors, func(a, b int) bool { return e.Sectors[a].Pct > e.Sectors[b].Pct })

		// Who does the work.
		g := l.government(c.ID)
		kind := GovMonarchy
		if g != nil {
			kind = g.Kind
		}
		e.Labour = map[string]string{
			GovMonarchy:  "The land is worked by tenants of the great houses, who owe a third of the crop and so many days on the lord's own fields.",
			GovEmpire:    "The heartland lives on the tribute of the provinces, paid in grain and in levies of men for the roads and the walls.",
			GovRepublic:  "The land is worked by smallholders who own it, with hired hands at harvest; the towns live by wages.",
			GovMerchant:  "The towns are run by the guilds, which fix prices and who may open a shop; the country round them is farmed on shares for town landlords.",
			GovTheocracy: "The best land belongs to the temples and is worked by tenants who owe a tithe; what is left is held by villages in common.",
			GovTribal:    "Each kindred holds its herds and fields in common, and what is owed to the chief is paid in beasts and in fighting men.",
		}[kind]
		if e.Labour == "" {
			e.Labour = "The land is worked by those who live on it, for a share."
		}
		if len(e.Sectors) > 0 {
			if first := map[string]string{
				"herding": "The herds belong to the great houses and are kept by herdsmen, who take every tenth beast born as their own.",
				"fishing": "The boats are owned in shares by their crews, and the catch is divided by the old count: a share for the boat, one for the nets and one for each hand.",
				"forest":  "The woods are the ruler's, and are felled by gangs who winter in the forest and float the logs down at the thaw.",
				"trading": "Its carriers and factors are in every port, and a younger son is sent abroad with a cargo before he is given a share in the house.",
			}[e.Sectors[0].Key]; first != "" {
				e.Labour = first + " " + e.Labour
			}
		}
		if w[secMine] > 0.12 {
			e.Labour += []string{" The mines are worked by free miners with courts of their own, whom no lord may tax without their leave.", " The mines are worked by convicts and prisoners of war, and few of either see the end of a sentence."}[r.IntN(2)]
		}

		// What it makes, and of whose materials.
		buys := func(good string) (int, bool) {
			top, most := 0, 0.0
			for _, s := range from[good][c.ID] {
				if a := amount[key{good, s, c.ID}]; a > most {
					top, most = s, a
				}
			}
			return top, bought[key{good, 0, c.ID}] > 0.15*need
		}
		res := world.ResourceShare{}
		if c.Resources != nil {
			res = *c.Resources
		}
		metal, sail := 0, 0
		if l.Tech != nil && i < len(l.Tech.Countries) && len(l.Tech.Countries[i].Levels) > artBuild {
			metal, sail = l.Tech.Countries[i].Levels[artMetal], l.Tech.Countries[i].Levels[artSail]
		}
		land := l.countryLand(c.ID)
		if metal >= 2 {
			src, imported := buys("ore")
			switch {
			case res.Ore >= 0.6*need:
				e.Makes = append(e.Makes, "ironwork and arms, of its own ore")
			case imported && src != 0:
				e.Makes = append(e.Makes, fmt.Sprintf("ironwork and arms, of ore bought from %s", l.countryName(src)))
			}
			if metal >= 4 && (res.Coal >= 0.6*need || bought[key{"coal", 0, c.ID}] > 0.15*need) && len(e.Makes) > 0 {
				e.Makes[len(e.Makes)-1] = strings.Replace(e.Makes[len(e.Makes)-1], "ironwork and arms", "steel", 1)
			}
		}
		if sail >= 2 && !c.Landlocked {
			src, imported := buys("timber")
			switch {
			case land.share(wildlife.HabForest, wildlife.HabBoreal, wildlife.HabRainforest, wildlife.HabDryForest) > 0.2:
				e.Makes = append(e.Makes, "ships, of its own timber")
			case imported && src != 0:
				e.Makes = append(e.Makes, fmt.Sprintf("ships, of timber bought from %s", l.countryName(src)))
			}
		}
		if b := l.in.Bestiary; b != nil {
			var k kept
			for _, sp := range b.Keeps(c.Culture) {
				if sp.Plant {
					k.crops = append(k.crops, sp)
				} else {
					k.herds = append(k.herds, sp)
				}
			}
			switch {
			case k.has("sheep", "llamas") != nil:
				e.Makes = append(e.Makes, "woollen cloth")
			case k.has("flax") != nil:
				e.Makes = append(e.Makes, "linen")
			case k.has("cotton") != nil:
				e.Makes = append(e.Makes, "cotton cloth")
			}
			if k.has("vines") != nil {
				e.Makes = append(e.Makes, "wine")
			}
		}
		if res.Salt >= 0.6*need && !c.Landlocked {
			e.Makes = append(e.Makes, "salt fish, which keeps a year and feeds armies")
		}
		if len(e.Makes) == 0 {
			e.Makes = append(e.Makes, "little beyond what its villages need: pots, rope and leather")
		}

		// What it runs short of: what its own land does not give and
		// trade does not make up.
		own := map[string]float64{"grain": res.Soil, "ore": res.Ore, "coal": res.Coal, "salt": res.Salt}
		for _, good := range []string{"grain", "salt", "ore", "coal"} {
			short := need - own[good]
			if short <= 0.25*need {
				continue
			}
			got := bought[key{good, 0, c.ID}]
			if unmet := short - got; unmet > 0.3*need {
				has := int(math.Round(100 * (need - unmet) / need))
				what := map[string]string{
					"grain": "bread is dear in most years, and a bad harvest is a famine",
					"salt":  "meat and fish cannot be kept through the winter",
					"ore":   "a plough is shod with iron once and mended for three generations",
					"coal":  "its forges burn charcoal, and the woods near the towns are gone",
				}[good]
				e.Shortages = append(e.Shortages, fmt.Sprintf("It has %s of the %s it needs: %s.", tenth(has), goodName(good), what))
			}
		}
		if c.Landlocked && bought[key{"fish", 0, c.ID}] < 0.1*need {
			e.Shortages = append(e.Shortages, "Sea fish does not reach it at all, and salt comes over the border at the seller's price.")
		}

		// Whom it depends on.
		for _, good := range world.TradeGoods {
			all := bought[key{good.Key, 0, c.ID}]
			if all < 0.2*need {
				continue
			}
			top, most := 0, 0.0
			for _, s := range from[good.Key][c.ID] {
				if a := amount[key{good.Key, s, c.ID}]; a > most {
					top, most = s, a
				}
			}
			pct := int(math.Round(100 * most / all))
			if top == 0 || pct < 50 {
				continue
			}
			d := Dependency{Good: good.Key, On: top, Pct: pct}
			d.Text = fmt.Sprintf("It buys %s of its %s from %s", tenth(pct), goodName(good.Key), l.countryName(top))
			if rel := l.relation(c.ID, top); rel != nil && (rel.Kind == world.RelationRival || rel.Kind == world.RelationTense) {
				d.Risk = rel.Kind
				d.Text += map[string]string{world.RelationRival: ", its rival: a war would close the supply in a season", world.RelationTense: ", with which it is on poor terms"}[rel.Kind]
			}
			d.Text += "."
			e.Dependencies = append(e.Dependencies, d)
		}
		sort.SliceStable(e.Dependencies, func(a, b int) bool { return (e.Dependencies[a].Risk != "") && (e.Dependencies[b].Risk == "") })

		// What it holds that others want.
		type holding struct {
			text string
			rich float64
		}
		var holds []holding
		for _, d := range co.Deposits {
			if d.Country != c.ID || d.Richness < 0.45 {
				continue
			}
			text := fmt.Sprintf("%s (%s)", d.Name, d.What)
			if len(d.Contested) > 0 {
				var who []string
				for _, o := range d.Contested {
					if o != c.ID {
						who = append(who, l.countryName(o))
					}
				}
				if len(who) > 0 {
					text += ", which " + listOf(who) + " " + map[bool]string{true: "claims", false: "claim"}[len(who) == 1]
				}
			}
			holds = append(holds, holding{text, d.Richness})
		}
		sort.SliceStable(holds, func(a, b int) bool { return holds[a].rich > holds[b].rich })
		for k, h := range holds {
			if k == 3 {
				break
			}
			e.Strategic = append(e.Strategic, h.text)
		}

		// How it fares, and why.
		var ct world.CountryTrade
		if tr != nil && i < len(tr.Countries) {
			ct = tr.Countries[i]
		}
		switch place := float64(rank[i]) / float64(n); {
		case place < 0.2:
			e.Prosperity = "rich"
		case place < 0.5:
			e.Prosperity = "prosperous"
		case place < 0.8:
			e.Prosperity = "getting by"
		default:
			e.Prosperity = "poor"
		}
		// What helps it and what holds it back: a rich country is told by
		// the one, a poor one by the other.
		var good, bad []string
		if ct.Transit > 0.5*maxTransit {
			good = append(good, "the trade of others passes through it and pays toll")
		}
		if len(ct.Exports) > 0 && ct.Balance > 0.3*need {
			good = append(good, "it sells more "+goodName(ct.Exports[0].Good)+" than it can use")
		}
		if c.CapitalPort {
			good = append(good, "its capital is a port")
		}
		if ct.Balance < -0.5*need {
			bad = append(bad, "it buys far more than it sells")
		}
		if len(e.Shortages) > 0 {
			bad = append(bad, "it goes short of what it cannot grow or dig")
		}
		if len(ct.Shunned)+len(ct.Closed) > 0 {
			bad = append(bad, fmt.Sprintf("%s will not trade with it", countOf(len(ct.Shunned)+len(ct.Closed), "neighbour", "neighbours")))
		}
		if c.Landlocked {
			bad = append(bad, "it has no port of its own")
		}
		why := good
		if e.Prosperity == "poor" || e.Prosperity == "getting by" {
			why = bad
		}
		if len(why) > 2 {
			why = why[:2]
		}
		e.Why = strings.Join(why, ", and ")

		// Whether it grows: its people over the last three centuries.
		e.Trend = "steady"
		if p := l.polityOf(c.ID); p != 0 {
			last := len(l.in.History.Eras) - 1
			back := max(0, last-int(math.Ceil(300/float64(max(l.in.History.StepYears, 1)))))
			now, then := l.an.of(last, p), l.an.of(back, p)
			if now != nil && then != nil && then.people > 0 && back < last {
				switch grown := now.people / then.people; {
				case grown > 1.3:
					e.Trend = "growing"
				case grown < 0.9:
					e.Trend = "shrinking"
				}
			}
		}

		// In a line.
		var parts []string
		for k, s := range e.Sectors {
			if k == 3 {
				break
			}
			parts = append(parts, fmt.Sprintf("%s (%d in a hundred)", s.Name, s.Pct))
		}
		e.Text = fmt.Sprintf("%s lives by %s. It is %s", l.countryName(c.ID), listOf(parts), e.Prosperity)
		if e.Why != "" {
			e.Text += ": " + e.Why
		}
		e.Text += map[string]string{"growing": ". Its people have grown by a third or more in three centuries.", "shrinking": ". It has fewer people than it had three centuries ago.", "steady": "."}[e.Trend]
	}

	// The trade in each good across the world, and who contends for it.
	if tr == nil {
		return
	}
	for _, good := range world.TradeGoods {
		if total[good.Key] <= 0 {
			continue
		}
		m := Market{Good: good.Key, Name: goodName(good.Key), Strategic: good.Key == "ore" || good.Key == "coal" || good.Key == "salt"}
		for _, c := range co.Table {
			if s := sold[key{good.Key, c.ID, 0}]; s > 0 {
				m.Sellers = append(m.Sellers, MarketShare{c.ID, int(math.Round(100 * s / total[good.Key]))})
			}
			if b := bought[key{good.Key, 0, c.ID}]; b > 0 {
				m.Buyers = append(m.Buyers, MarketShare{c.ID, int(math.Round(100 * b / total[good.Key]))})
			}
		}
		sort.SliceStable(m.Sellers, func(a, b int) bool { return m.Sellers[a].Pct > m.Sellers[b].Pct })
		sort.SliceStable(m.Buyers, func(a, b int) bool { return m.Buyers[a].Pct > m.Buyers[b].Pct })
		if len(m.Sellers) == 0 {
			continue
		}
		top := m.Sellers[0]
		switch {
		case top.Pct >= 50:
			m.Text = fmt.Sprintf("%s sells %s of all the %s that crosses a border, and sets its price.", l.countryName(top.Country), tenth(top.Pct), m.Name)
		case len(m.Sellers) > 1 && top.Pct+m.Sellers[1].Pct >= 50:
			m.Text = fmt.Sprintf("%s and %s between them sell %s of all the %s that crosses a border.", l.countryName(top.Country), l.countryName(m.Sellers[1].Country), tenth(top.Pct+m.Sellers[1].Pct), m.Name)
		default:
			m.Text = fmt.Sprintf("The %s trade has many sellers and no master; %s sells the most, %d parts in a hundred.", m.Name, l.countryName(top.Country), top.Pct)
		}
		// Sellers after the same buyer.
		seen := map[[2]int]bool{}
		for _, b := range m.Buyers {
			sellers := append([]int(nil), from[good.Key][b.Country]...)
			sort.SliceStable(sellers, func(x, y int) bool {
				return amount[key{good.Key, sellers[x], b.Country}] > amount[key{good.Key, sellers[y], b.Country}]
			})
			if len(sellers) < 2 || len(m.Contests) >= 4 {
				continue
			}
			a, c := sellers[0], sellers[1]
			second := amount[key{good.Key, c, b.Country}]
			if second < 0.5*amount[key{good.Key, a, b.Country}] || seen[[2]int{min(a, c), max(a, c)}] {
				continue
			}
			seen[[2]int{min(a, c), max(a, c)}] = true
			line := fmt.Sprintf("%s and %s undersell each other in the markets of %s", l.countryName(a), l.countryName(c), l.countryName(b.Country))
			if rel := l.relation(a, c); rel != nil && rel.Kind == world.RelationRival {
				line += ", and are rivals in more than trade"
			}
			m.Contests = append(m.Contests, line+".")
		}
		// Deposits two countries claim.
		for _, d := range co.Deposits {
			if d.Kind != good.Key || len(d.Contested) < 2 || len(m.Contests) >= 7 {
				continue
			}
			var who []string
			for _, o := range d.Contested {
				who = append(who, l.countryName(o))
			}
			m.Contests = append(m.Contests, fmt.Sprintf("%s (%s) is claimed by %s.", d.Name, d.What, listOf(who)))
		}
		l.Markets = append(l.Markets, m)
	}
}

// economy is what a country lives by; nil for none.
func (l *Lore) economy(country int) *Economy {
	if country < 1 || country > len(l.Economies) {
		return nil
	}
	return &l.Economies[country-1]
}

// shares lists the first few of a market's shares: "Bruzaly (34%), …".
func (l *Lore) shares(of []MarketShare, most int) string {
	var parts []string
	for k, s := range of {
		if k == most || s.Pct < 1 {
			break
		}
		parts = append(parts, fmt.Sprintf("%s (%d%%)", l.countryName(s.Country), s.Pct))
	}
	return strings.Join(parts, ", ")
}

// economyFacts is a country's economy as the facts of an entry.
func (l *Lore) economyFacts(e *Economy) [][2]string {
	var parts []string
	for _, s := range e.Sectors {
		parts = append(parts, fmt.Sprintf("%s %d%%", s.Name, s.Pct))
	}
	facts := [][2]string{{"Its people work", strings.Join(parts, ", ")}, {"It makes", upper(strings.Join(e.Makes, "; ")) + "."}}
	if tr := l.in.Trade; tr != nil && e.Country <= len(tr.Countries) {
		ct := tr.Countries[e.Country-1]
		list := func(of []world.GoodAmount) string {
			var names []string
			for k, g := range of {
				if k == 3 {
					break
				}
				names = append(names, goodName(g.Good))
			}
			return upper(listOf(names)) + "."
		}
		if len(ct.Exports) > 0 {
			facts = append(facts, [2]string{"It sells", list(ct.Exports)})
		}
		if len(ct.Imports) > 0 {
			facts = append(facts, [2]string{"It buys", list(ct.Imports)})
		}
	}
	if len(e.Strategic) > 0 {
		facts = append(facts, [2]string{"It holds", upper(strings.Join(e.Strategic, "; ")) + "."})
	}
	return facts
}

// economyChapter is the economies as a chapter: the trade in each good,
// then the countries, the richest first.
func (l *Lore) economyChapter() Chapter {
	c := Chapter{Key: "economy", Title: "Economies",
		Intro: "What each country lives by: how its people are spread over field, herd, sea, mine, forest, workshop and trade, who does the work, what it makes and of whose materials, what it runs short of, whom it depends on, and who contends for the goods no state can do without."}
	for _, m := range l.Markets {
		e := Entry{Title: "The trade in " + m.Name, Sub: map[bool]string{true: "a strategic good", false: "a staple"}[m.Strategic]}
		e.Facts = append(e.Facts, [2]string{"Sellers", l.shares(m.Sellers, 5)}, [2]string{"Buyers", l.shares(m.Buyers, 5)})
		e.Lines = append(e.Lines, m.Text)
		if len(m.Contests) > 0 {
			e.Lines = append(e.Lines, "Contended. "+strings.Join(m.Contests, " "))
		}
		c.Entries = append(c.Entries, e)
	}
	order := make([]int, len(l.Economies))
	for i := range order {
		order[i] = i
	}
	if tr := l.in.Trade; tr != nil && len(tr.Countries) == len(order) {
		sort.SliceStable(order, func(a, b int) bool { return tr.Countries[order[a]].Wealth > tr.Countries[order[b]].Wealth })
	}
	for _, i := range order {
		ec := &l.Economies[i]
		info := l.country(ec.Country)
		if info == nil {
			continue
		}
		e := Entry{Title: info.Name, Sub: fmt.Sprintf("a %s country · %s · %s", ec.Kind, ec.Prosperity, ec.Trend), Country: ec.Country}
		e.Facts = l.economyFacts(ec)
		e.Lines = append(e.Lines, ec.Text, ec.Labour)
		if len(ec.Shortages) > 0 {
			e.Lines = append(e.Lines, strings.Join(ec.Shortages, " "))
		}
		var deps []string
		for _, d := range ec.Dependencies {
			deps = append(deps, d.Text)
		}
		if len(deps) > 0 {
			e.Lines = append(e.Lines, strings.Join(deps, " "))
		}
		e.Lon, e.Lat = at(info.CapitalLon, info.CapitalLat)
		c.Entries = append(c.Entries, e)
	}
	return c
}

// economySection is what a country lives by.
func (l *Lore) economySection(country int) Section {
	s := Section{Key: "economy", Title: "What it lives by"}
	e := l.economy(country)
	if e == nil || len(e.Sectors) == 0 {
		return s
	}
	s.Facts = l.economyFacts(e)
	s.Lines = append(s.Lines, e.Text, e.Labour)
	s.Lines = append(s.Lines, e.Shortages...)
	for k, d := range e.Dependencies {
		if k == 2 {
			break
		}
		s.Lines = append(s.Lines, d.Text)
	}
	return s
}
