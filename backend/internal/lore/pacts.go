package lore

import (
	"fmt"
	"sort"
	"strings"

	"planet/internal/world"
)

// How the countries stand with each other, as things they have signed.
// The chronicle scores every pair of neighbours and says why. Here the
// scores become what states make of them: alliances sealed and strained,
// pacts against a common foe, agreements of trade, small states that have
// put themselves under a great one, truces after the last war, and
// leagues with something that holds them together. Each is dated after
// the last war between the two, and each says what would break it.

// The kinds of treaty.
const (
	TreatyAlliance = "alliance"
	TreatyDefence  = "defensive pact"
	TreatyTrade    = "trade agreement"
	TreatyVassal   = "vassalage"
	TreatyTruce    = "truce"
)

// Treaty is something two countries have signed.
type Treaty struct {
	ID   int    `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// A and B are the two countries; in a vassalage A is the overlord.
	A int `json:"a"`
	B int `json:"b"`
	// Against is the country a defensive pact is made against, 0 for none.
	Against  int    `json:"against,omitempty"`
	YearsAgo int    `json:"yearsAgo"`
	Terms    string `json:"terms"`
	Why      string `json:"why"`
	// Strain is what may break it, "" for one that is sound.
	Strain string `json:"strain,omitempty"`
}

// Rivalry is two countries set against each other, and over what.
type Rivalry struct {
	A     int `json:"a"`
	B     int `json:"b"`
	Score int `json:"score"`
	// Wars is how often they have fought, and LastWarYearsAgo when last.
	Wars            int      `json:"wars"`
	LastWarYearsAgo int      `json:"lastWarYearsAgo,omitempty"`
	Causes          []string `json:"causes"`
	Text            string   `json:"text"`
}

// League is a bloc with what holds it together.
type League struct {
	Bloc    int    `json:"bloc"`
	Name    string `json:"name"`
	Leader  int    `json:"leader"`
	Members []int  `json:"members"`
	// Binds is what holds it together: "faith", "kin", "fear" or "trade".
	Binds string `json:"binds"`
	// Against is the country it fears, 0 for none.
	Against int    `json:"against,omitempty"`
	Text    string `json:"text"`
}

// Stance is where one country stands.
type Stance struct {
	Country  int   `json:"country"`
	Overlord int   `json:"overlord,omitempty"`
	Vassals  []int `json:"vassals,omitempty"`
	Treaties []int `json:"treaties"` // ids of its treaties
	// Posture is "a great power", "a vassal", "aligned", "alone" or
	// "surrounded".
	Posture string `json:"posture"`
	Text    string `json:"text"`
}

// Diplomacy is the treaties, rivalries and leagues of the world.
type Diplomacy struct {
	Treaties  []Treaty  `json:"treaties"`
	Rivalries []Rivalry `json:"rivalries"`
	Leagues   []League  `json:"leagues"`
	Countries []Stance  `json:"countries"` // by country id - 1
}

// tellDiplomacy works out what the countries have signed.
func (l *Lore) tellDiplomacy() {
	co, ch, tr := l.in.Countries, l.in.Chronicle, l.in.Trade
	n := len(co.Table)
	d := &Diplomacy{Countries: make([]Stance, n)}
	l.Diplomacy = d
	for i := range d.Countries {
		d.Countries[i].Country = i + 1
		d.Countries[i].Treaties = []int{}
	}
	if ch == nil || n == 0 {
		return
	}
	pair := func(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }

	// The wars today's countries have fought with each other.
	type fought struct {
		wars, last int
		text       string
	}
	wars := map[[2]int]*fought{}
	for i := range l.Moments {
		m := &l.Moments[i]
		if (m.Kind != world.EventWar && m.Kind != world.EventConquest) || len(m.Polities) < 2 {
			continue
		}
		pa, pb := l.polity(m.Polities[0]), l.polity(m.Polities[1])
		if pa == nil || pb == nil || pa.Country == 0 || pb.Country == 0 || pa.Country == pb.Country {
			continue
		}
		k := pair(pa.Country, pb.Country)
		if wars[k] == nil {
			wars[k] = &fought{last: m.YearsAgo}
		}
		wars[k].wars++
		if m.YearsAgo <= wars[k].last {
			wars[k].last, wars[k].text = m.YearsAgo, m.Text
		}
	}
	founded := func(c int) int {
		if c >= 1 && c <= len(ch.Lineage) {
			return ch.Lineage[c-1].FoundedYearsAgo
		}
		return 0
	}
	// signed dates a treaty: after both were founded and after their last war.
	signed := func(what string, a, b int) int {
		most := min(founded(a), founded(b), 240)
		if w := wars[pair(a, b)]; w != nil {
			most = min(most, w.last-10)
		}
		if most <= 8 {
			return max(1, most)
		}
		return 5 + l.rand(what, a*1000+b).IntN(most-5)
	}
	faith := func(c int) int {
		if fa := l.in.Faiths; fa != nil && c >= 1 && c <= len(fa.Countries) {
			return fa.Countries[c-1].Faith
		}
		return 0
	}
	disputes := map[[2]int]*world.Dispute{}
	for i := range ch.Diplomacy.Disputes {
		q := &ch.Diplomacy.Disputes[i]
		disputes[pair(q.Holder, q.Claimant)] = q
	}
	rivals := make([][]int, n+1)
	for _, r := range ch.Diplomacy.Relations {
		if r.Kind == world.RelationRival && r.A >= 1 && r.A <= n && r.B >= 1 && r.B <= n {
			rivals[r.A], rivals[r.B] = append(rivals[r.A], r.B), append(rivals[r.B], r.A)
		}
	}
	// What each sells the other.
	sells := map[[2]int]world.GoodAmount{} // seller, buyer → its largest good
	if tr != nil {
		for _, f := range tr.Flows {
			k := [2]int{f.From, f.To}
			if f.Amount > sells[k].Amount {
				sells[k] = world.GoodAmount{Good: f.Good, Amount: f.Amount}
			}
		}
	}
	taken := map[string]bool{}
	title := func(form string, places ...string) string {
		for _, p := range places {
			if name := fmt.Sprintf(form, p); p != "" && !taken[name] {
				taken[name] = true
				return name
			}
		}
		name := fmt.Sprintf(form, places[0])
		for k := 2; ; k++ {
			if try := fmt.Sprintf("%s %s", ordinalTitle(k), name[4:]); !taken[try] {
				taken[try] = true
				return try
			}
		}
	}
	add := func(t Treaty) {
		t.ID = len(d.Treaties) + 1
		d.Treaties = append(d.Treaties, t)
		d.Countries[t.A-1].Treaties = append(d.Countries[t.A-1].Treaties, t.ID)
		d.Countries[t.B-1].Treaties = append(d.Countries[t.B-1].Treaties, t.ID)
	}
	why := func(r world.Relation) string {
		if len(r.Why) == 0 {
			return ""
		}
		return upper(strings.Join(r.Why[:min(2, len(r.Why))], ", and ")) + "."
	}
	big := func(a, b int) (int, int) { // the more populous first
		if l.country(b).Population > l.country(a).Population {
			return b, a
		}
		return a, b
	}

	// Vassals first: a small state that has put itself under a great
	// neighbour it came out of, depends on or shares a people with.
	relations := append([]world.Relation(nil), ch.Diplomacy.Relations...)
	sort.SliceStable(relations, func(a, b int) bool { return relations[a].Score > relations[b].Score })
	vassalOf := make([]int, n+1)
	for _, r := range relations {
		if r.A < 1 || r.B < 1 || r.A > n || r.B > n || (r.Kind != world.RelationAlly && r.Kind != world.RelationFriend) {
			continue
		}
		lord, small := big(r.A, r.B)
		cl, cs := l.country(lord), l.country(small)
		if cs.Population > 0.3*cl.Population || vassalOf[small] != 0 || vassalOf[lord] != 0 || !contains(cl.Neighbours, small) {
			continue
		}
		reason := ""
		switch {
		case small <= len(ch.Lineage) && ch.Lineage[small-1].Parent != 0 && ch.Lineage[small-1].Parent == l.polityOf(lord):
			reason = fmt.Sprintf("%s came out of %s, and never went far from it", cs.Name, cl.Name)
		case l.dependsOn(small, lord) != "":
			reason = fmt.Sprintf("%s cannot do without the %s it buys from %s", cs.Name, goodName(l.dependsOn(small, lord)), cl.Name)
		case cs.Culture == cl.Culture && len(rivals[small]) > 0:
			reason = fmt.Sprintf("%s is of one people with %s, and has %s at its door", cs.Name, cl.Name, l.countryName(rivals[small][0]))
		}
		if reason == "" {
			continue
		}
		vassalOf[small] = lord
		tribute := "silver"
		if tr != nil && small <= len(tr.Countries) && len(tr.Countries[small-1].Exports) > 0 {
			tribute = goodName(tr.Countries[small-1].Exports[0].Good)
		}
		t := Treaty{Kind: TreatyVassal, A: lord, B: small, YearsAgo: signed("vassal", lord, small),
			Name:  title("The Homage of %s", cs.CapitalName, cl.CapitalName),
			Terms: fmt.Sprintf("%s keeps its own ruler and laws, pays a yearly tribute in %s, and makes neither war nor treaty without leave; %s defends it as its own.", cs.Name, tribute, cl.Name),
			Why:   upper(reason) + "."}
		if g := l.government(small); g != nil && g.Stability != "" && strings.Contains(g.Stability, "edge") {
			t.Strain = fmt.Sprintf("%s is unsteady at home, and a new ruler may not feel bound by the oath of the old.", cs.Name)
		}
		add(t)
		d.Countries[lord-1].Vassals = append(d.Countries[lord-1].Vassals, small)
		d.Countries[small-1].Overlord = lord
	}

	// Alliances, and pacts against a common foe.
	for _, r := range relations {
		if r.A < 1 || r.B < 1 || r.A > n || r.B > n || vassalOf[r.A] == r.B || vassalOf[r.B] == r.A {
			continue
		}
		a, b := big(r.A, r.B)
		ca, cb := l.country(a), l.country(b)
		foe := 0
		for _, f := range rivals[a] {
			if contains(rivals[b], f) && (foe == 0 || l.country(f).Population > l.country(foe).Population) {
				foe = f
			}
		}
		switch {
		case r.Kind == world.RelationAlly:
			t := Treaty{Kind: TreatyAlliance, A: a, B: b, YearsAgo: signed("alliance", a, b), Why: why(r),
				Name: title("The Compact of %s", cb.CapitalName, ca.CapitalName)}
			t.Terms = "Each is to come to the other's aid with its whole strength, and neither is to make a separate peace."
			if foe != 0 {
				t.Against = foe
				t.Terms = fmt.Sprintf("Each is to come to the other's aid with its whole strength, and neither is to make a separate peace: %s is not named in it, and is meant.", l.countryName(foe))
			}
			ga, gb := l.government(a), l.government(b)
			if ga != nil && gb != nil && len(ga.Dynasties) > 0 && len(gb.Dynasties) > 0 && !ga.Chosen && !gb.Chosen {
				ha, hb := ga.Dynasties[len(ga.Dynasties)-1].House, gb.Dynasties[len(gb.Dynasties)-1].House
				if ha != "" && hb != "" && ha != hb {
					t.Terms += fmt.Sprintf(" It was sealed by a marriage between the houses of %s and %s.", ha, hb)
				}
			}
			if w := wars[pair(a, b)]; w != nil {
				t.Why += fmt.Sprintf(" They have fought each other %s, the last %s: the alliance is younger than the grudge.", times(w.wars), ago(w.last))
			}
			switch q := disputes[pair(a, b)]; {
			case q != nil:
				t.Strain = fmt.Sprintf("%s still claims %s from %s, and the alliance is silent on it.", l.countryName(q.Claimant), q.Name, l.countryName(q.Holder))
			case faith(a) != faith(b) && faith(a) != 0 && faith(b) != 0:
				t.Strain = fmt.Sprintf("They are of different faiths, %s and %s, and the keepers of both preach against it.", l.faithName(faith(a)), l.faithName(faith(b)))
			case l.contend(a, b) != "":
				t.Strain = fmt.Sprintf("They sell %s in the same markets, and their merchants are not allies.", l.contend(a, b))
			}
			add(t)
		case r.Kind == world.RelationFriend && foe != 0:
			t := Treaty{Kind: TreatyDefence, A: a, B: b, Against: foe, YearsAgo: signed("pact", a, b), Why: why(r),
				Name:  title("The Oath of %s", cb.CapitalName, ca.CapitalName),
				Terms: fmt.Sprintf("If %s attacks either, the other is to take the field within the season; it binds neither to a war of the other's choosing.", l.countryName(foe))}
			if q := disputes[pair(a, b)]; q != nil {
				t.Strain = fmt.Sprintf("It will last as long as the fear of %s does: %s still claims %s.", l.countryName(foe), l.countryName(q.Claimant), q.Name)
			}
			add(t)
		}
	}

	// Agreements of trade: each other's best customer, and not at odds.
	if tr != nil && len(tr.Countries) == n {
		done := map[[2]int]bool{}
		for i := range tr.Countries {
			a := i + 1
			if len(tr.Countries[i].Partners) == 0 {
				continue
			}
			b := tr.Countries[i].Partners[0]
			if b < 1 || b > n || done[pair(a, b)] {
				continue
			}
			// Each must matter to the other: among its three best customers.
			if back := tr.Countries[b-1].Partners; !contains(back[:min(3, len(back))], a) {
				continue
			}
			rel := l.relation(a, b)
			if rel != nil && (rel.Kind == world.RelationRival || rel.Kind == world.RelationTense) {
				continue
			}
			ab, ba := sells[[2]int{a, b}], sells[[2]int{b, a}]
			if ab.Amount+ba.Amount <= 0 {
				continue
			}
			done[pair(a, b)] = true
			ca, cb := l.country(a), l.country(b)
			t := Treaty{Kind: TreatyTrade, A: a, B: b, YearsAgo: signed("trade", a, b)}
			switch {
			case ab.Amount > 0 && ba.Amount > 0:
				t.Name = title("The %s Accord", upper(goodName(ab.Good))+" and "+upper(goodName(ba.Good)), ca.CapitalName, cb.CapitalName)
				t.Terms = fmt.Sprintf("The %s of %s goes to %s and the %s of %s comes back, both free of toll; each keeps a factor and a warehouse in the other's capital.", goodName(ab.Good), ca.Name, cb.Name, goodName(ba.Good), cb.Name)
				t.Why = "Each has what the other lacks."
			case ab.Amount > 0:
				t.Name = title("The %s Accord", upper(goodName(ab.Good))+" of "+ca.CapitalName, cb.CapitalName)
				t.Terms = fmt.Sprintf("%s buys the %s of %s at a fixed price, and the merchants of %s have the freedom of its markets.", cb.Name, goodName(ab.Good), ca.Name, ca.Name)
				t.Why = fmt.Sprintf("%s is the best customer %s has.", cb.Name, ca.Name)
			default:
				t.Name = title("The %s Accord", upper(goodName(ba.Good))+" of "+cb.CapitalName, ca.CapitalName)
				t.Terms = fmt.Sprintf("%s buys the %s of %s at a fixed price, and the merchants of %s have the freedom of its markets.", ca.Name, goodName(ba.Good), cb.Name, cb.Name)
				t.Why = fmt.Sprintf("%s is the best customer %s has.", ca.Name, cb.Name)
			}
			if good := l.dependsOn(a, b); good != "" {
				t.Strain = fmt.Sprintf("%s cannot do without the %s, and %s knows it: the price is raised at every renewal.", ca.Name, goodName(good), cb.Name)
			} else if good := l.dependsOn(b, a); good != "" {
				t.Strain = fmt.Sprintf("%s cannot do without the %s, and %s knows it: the price is raised at every renewal.", cb.Name, goodName(good), ca.Name)
			}
			add(t)
		}
	}

	// Rivalries, and the truces between those who fought of late.
	for _, r := range relations {
		if r.A < 1 || r.B < 1 || r.A > n || r.B > n {
			continue
		}
		w := wars[pair(r.A, r.B)]
		if r.Kind != world.RelationRival && !(r.Kind == world.RelationTense && w != nil && w.wars >= 2) {
			continue
		}
		rv := Rivalry{A: r.A, B: r.B, Score: r.Score}
		na, nb := l.countryName(r.A), l.countryName(r.B)
		if q := disputes[pair(r.A, r.B)]; q != nil {
			over := q.Name
			if q.Deposit != "" {
				over = q.Deposit
			}
			rv.Causes = append(rv.Causes, fmt.Sprintf("%s claims %s, which %s holds", l.countryName(q.Claimant), over, l.countryName(q.Holder)))
		}
		if w != nil {
			rv.Wars, rv.LastWarYearsAgo = w.wars, w.last
			rv.Causes = append(rv.Causes, fmt.Sprintf("they have fought %s, the last %s", times(w.wars), ago(w.last)))
		}
		for _, reason := range r.Why {
			if len(rv.Causes) >= 4 {
				break
			}
			// The wars and the claim are told already.
			dup := (w != nil && strings.Contains(reason, " took ")) || (disputes[pair(r.A, r.B)] != nil && (strings.Contains(reason, "claim") || strings.Contains(reason, " want")))
			// What draws them together is no cause of a rivalry.
			for _, kind := range []string{"both speak", "are kin", "they trade", "share a faith", "both were under", "a foe of both"} {
				dup = dup || strings.Contains(reason, kind)
			}
			if !dup {
				rv.Causes = append(rv.Causes, reason)
			}
		}
		if good := l.contend(r.A, r.B); good != "" && len(rv.Causes) < 5 {
			rv.Causes = append(rv.Causes, "both sell "+good+" to the same buyers")
		}
		rv.Text = fmt.Sprintf("%s and %s: %s.", na, nb, strings.Join(rv.Causes, "; "))
		d.Rivalries = append(d.Rivalries, rv)
		if w != nil && w.last <= 150 && r.Kind == world.RelationRival {
			term := 10 + 5*l.rand("truce", r.A*1000+r.B).IntN(5)
			place := l.country(r.A).CapitalName
			if q := disputes[pair(r.A, r.B)]; q != nil {
				place = q.Name
			}
			add(Treaty{Kind: TreatyTruce, A: r.A, B: r.B, YearsAgo: max(1, w.last-1-l.rand("truce at", r.A*1000+r.B).IntN(3)),
				Name:   title("The Truce of %s", place, l.country(r.B).CapitalName, l.country(r.A).CapitalName),
				Terms:  fmt.Sprintf("Each keeps what it held when the fighting stopped, prisoners are exchanged head for head, and the border is closed to armed men for %d years at a time.", term),
				Why:    fmt.Sprintf("It ended the last war between them, %s.", ago(w.last)),
				Strain: "Neither side has given up what it claims, and both are rearming."})
		}
	}
	sort.SliceStable(d.Rivalries, func(a, b int) bool { return d.Rivalries[a].Score < d.Rivalries[b].Score })

	// The leagues: what holds each bloc together.
	for _, b := range ch.Diplomacy.Blocs {
		if len(b.Members) < 2 {
			continue
		}
		lg := League{Bloc: b.ID, Name: b.Name, Members: b.Members, Leader: b.Members[0]}
		faiths, families, feared := map[int]int{}, map[int]int{}, map[int]int{}
		for _, m := range b.Members {
			faiths[faith(m)]++
			if c := l.country(m); c != nil && c.Culture >= 1 && c.Culture <= len(co.Cultures) {
				families[co.Cultures[c.Culture-1].Family]++
			}
			for _, f := range rivals[m] {
				if !contains(b.Members, f) {
					feared[f]++
				}
			}
		}
		most := func(of map[int]int) (int, int) {
			best, count := 0, 0
			for k, v := range of {
				if k != 0 && (v > count || (v == count && k < best)) {
					best, count = k, v
				}
			}
			return best, count
		}
		foe, fearing := most(feared)
		creed, believing := most(faiths)
		_, kin := most(families)
		size := len(b.Members)
		leader := l.countryName(lg.Leader)
		switch {
		case fearing*2 >= size && foe != 0:
			lg.Binds, lg.Against = "fear", foe
			lg.Text = fmt.Sprintf("%s is %s held together by fear of %s, which %s of them %s a rival. %s leads it, and it would not outlast the danger by a year.", b.Name, countOf(size, "country", "countries"), l.countryName(foe), countWord(fearing), map[bool]string{true: "counts", false: "count"}[fearing == 1], leader)
		case believing == size && creed != 0:
			lg.Binds = "faith"
			lg.Text = fmt.Sprintf("%s is %s of one faith, %s. Its councils meet under the keepers of the faith, and %s, the largest, speaks first.", b.Name, countOf(size, "country", "countries"), l.faithName(creed), leader)
		case kin == size:
			lg.Binds = "kin"
			lg.Text = fmt.Sprintf("%s is %s whose peoples are kin by speech. They quarrel like kin and close ranks like kin, and %s is the eldest.", b.Name, countOf(size, "country", "countries"), leader)
		default:
			lg.Binds = "trade"
			lg.Text = fmt.Sprintf("%s is %s bound by the roads and sea lanes between them more than by any oath. %s is its market, and has the most to lose from a quarrel.", b.Name, countOf(size, "country", "countries"), leader)
		}
		d.Leagues = append(d.Leagues, lg)
	}

	// Where each stands.
	bound := map[int]bool{}
	for _, t := range d.Treaties {
		if t.Kind == TreatyAlliance || t.Kind == TreatyDefence {
			bound[t.A], bound[t.B] = true, true
		}
	}
	for i := range d.Countries {
		st := &d.Countries[i]
		c := co.Table[i]
		var cd world.CountryDiplomacy
		if i < len(ch.Diplomacy.Countries) {
			cd = ch.Diplomacy.Countries[i]
		}
		foes, friends := 0, 0
		for _, nb := range c.Neighbours {
			if rel := l.relation(c.ID, nb); rel != nil {
				switch rel.Kind {
				case world.RelationRival, world.RelationTense:
					foes++
				case world.RelationAlly, world.RelationFriend:
					friends++
				}
			}
		}
		switch {
		case st.Overlord != 0:
			st.Posture = "a vassal"
			st.Text = fmt.Sprintf("%s is a vassal of %s.", c.Name, l.countryName(st.Overlord))
		case len(st.Vassals) > 0:
			st.Posture = "a great power"
			var names []string
			for _, v := range st.Vassals {
				names = append(names, l.countryName(v))
			}
			st.Text = fmt.Sprintf("%s is a great power, with %s under its protection.", c.Name, listOf(names))
		case len(c.Neighbours) >= 2 && foes == len(c.Neighbours):
			st.Posture = "surrounded"
			st.Text = fmt.Sprintf("%s has no friend on any border.", c.Name)
		case len(cd.Allies) > 0 || cd.Bloc != 0 || bound[c.ID]:
			st.Posture = "aligned"
			st.Text = fmt.Sprintf("%s has chosen its side, and is bound to fight for it.", c.Name)
		case foes == 0 && friends > 0:
			st.Posture = "at peace"
			st.Text = fmt.Sprintf("%s is on good terms with its neighbours and bound to none of them.", c.Name)
		case foes > friends:
			st.Posture = "wary"
			st.Text = fmt.Sprintf("%s has more neighbours it watches than neighbours it trusts, and has signed nothing that binds it to a war.", c.Name)
		default:
			st.Posture = "alone"
			st.Text = fmt.Sprintf("%s has signed nothing that binds it to a war.", c.Name)
		}
	}
}

// dependsOn names the good a country depends on another for, "" for none.
func (l *Lore) dependsOn(buyer, seller int) string {
	if e := l.economy(buyer); e != nil {
		for _, d := range e.Dependencies {
			if d.On == seller {
				return d.Good
			}
		}
	}
	return ""
}

// contend names the strategic good two countries are both among the three
// largest sellers of, "" for none.
func (l *Lore) contend(a, b int) string {
	for _, m := range l.Markets {
		if !m.Strategic {
			continue
		}
		ina, inb := false, false
		for k, s := range m.Sellers {
			if k == 3 {
				break
			}
			ina, inb = ina || s.Country == a, inb || s.Country == b
		}
		if ina && inb {
			return m.Name
		}
	}
	return ""
}

// times words a count of times: "once", "twice", "four times".
func times(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return countWord(n) + " times"
}

// countWord writes a small count as a word.
func countWord(n int) string {
	if n >= 0 && n <= 12 {
		return []string{"none", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}[n]
	}
	return fmt.Sprint(n)
}

// ordinalTitle is the ordinal that sets a second treaty of a name apart:
// "The Second".
func ordinalTitle(n int) string {
	if n >= 2 && n <= 6 {
		return "The " + []string{"Second", "Third", "Fourth", "Fifth", "Sixth"}[n-2]
	}
	return fmt.Sprintf("The %dth", n)
}

// treaty is a treaty by its id; nil for none.
func (l *Lore) treaty(id int) *Treaty {
	if l.Diplomacy == nil || id < 1 || id > len(l.Diplomacy.Treaties) {
		return nil
	}
	return &l.Diplomacy.Treaties[id-1]
}

// treatyLine tells a treaty in a line or two.
func (l *Lore) treatyLine(t *Treaty) string {
	who := fmt.Sprintf("%s and %s", l.countryName(t.A), l.countryName(t.B))
	if t.Kind == TreatyVassal {
		who = fmt.Sprintf("%s under %s", l.countryName(t.B), l.countryName(t.A))
	}
	s := fmt.Sprintf("%s (%s, %s, %s). %s", t.Name, t.Kind, who, ago(t.YearsAgo), t.Terms)
	if t.Strain != "" {
		s += " " + t.Strain
	}
	return s
}

// pactsChapter is the diplomacy of the world as a chapter: the leagues,
// then the treaties by kind, then the rivalries, the bitterest first.
func (l *Lore) pactsChapter() Chapter {
	c := Chapter{Key: "diplomacy", Title: "Diplomacy",
		Intro: "What the countries have signed and what sets them against each other: leagues and what holds them together, vassals and their overlords, alliances, pacts against a common foe, agreements of trade, truces, and the rivalries with their causes. Each treaty says what may break it."}
	d := l.Diplomacy
	if d == nil {
		return c
	}
	for _, lg := range d.Leagues {
		var names []string
		for _, m := range lg.Members {
			names = append(names, l.countryName(m))
		}
		e := Entry{Title: lg.Name, Sub: fmt.Sprintf("a league of %d · bound by %s", len(lg.Members), lg.Binds), Country: lg.Leader}
		e.Facts = append(e.Facts, [2]string{"Members", listOf(names)})
		e.Lines = append(e.Lines, lg.Text)
		if info := l.country(lg.Leader); info != nil {
			e.Lon, e.Lat = at(info.CapitalLon, info.CapitalLat)
		}
		c.Entries = append(c.Entries, e)
	}
	for _, kind := range []string{TreatyVassal, TreatyAlliance, TreatyDefence, TreatyTrade, TreatyTruce} {
		for i := range d.Treaties {
			t := &d.Treaties[i]
			if t.Kind != kind {
				continue
			}
			e := Entry{Title: t.Name, Sub: fmt.Sprintf("%s · %s and %s · signed %s", t.Kind, l.countryName(t.A), l.countryName(t.B), ago(t.YearsAgo)), Country: t.A}
			e.Facts = append(e.Facts, [2]string{"Terms", t.Terms})
			if t.Why != "" {
				e.Facts = append(e.Facts, [2]string{"Why", t.Why})
			}
			if t.Strain != "" {
				e.Facts = append(e.Facts, [2]string{"What may break it", t.Strain})
			}
			if info := l.country(t.B); info != nil {
				e.Lon, e.Lat = at(info.CapitalLon, info.CapitalLat)
			}
			c.Entries = append(c.Entries, e)
		}
	}
	for _, rv := range d.Rivalries {
		e := Entry{Title: fmt.Sprintf("%s against %s", l.countryName(rv.A), l.countryName(rv.B)), Country: rv.A}
		e.Sub = "a rivalry"
		if rv.Wars > 0 {
			e.Sub = fmt.Sprintf("a rivalry · %s · last fought %s", countOf(rv.Wars, "war", "wars"), ago(rv.LastWarYearsAgo))
		}
		for _, cause := range rv.Causes {
			e.Lines = append(e.Lines, upper(cause)+".")
		}
		if info := l.country(rv.B); info != nil {
			e.Lon, e.Lat = at(info.CapitalLon, info.CapitalLat)
		}
		c.Entries = append(c.Entries, e)
	}
	return c
}

// pactsSection is where a country stands.
func (l *Lore) pactsSection(country int) Section {
	s := Section{Key: "diplomacy", Title: "Where it stands"}
	d := l.Diplomacy
	if d == nil || country < 1 || country > len(d.Countries) {
		return s
	}
	st := d.Countries[country-1]
	if len(st.Treaties) == 0 && st.Posture == "" {
		return s
	}
	s.Lines = append(s.Lines, st.Text)
	for _, lg := range d.Leagues {
		if contains(lg.Members, country) {
			s.Facts = append(s.Facts, [2]string{"League", fmt.Sprintf("%s, bound by %s", lg.Name, lg.Binds)})
		}
	}
	for k, id := range st.Treaties {
		if k == 4 {
			s.Lines = append(s.Lines, fmt.Sprintf("And %s.", countOf(len(st.Treaties)-k, "more treaty", "more treaties")))
			break
		}
		if t := l.treaty(id); t != nil {
			s.Lines = append(s.Lines, l.treatyLine(t))
		}
	}
	for _, rv := range d.Rivalries {
		if rv.A == country || rv.B == country {
			s.Lines = append(s.Lines, "Against "+rv.Text)
			break
		}
	}
	return s
}
