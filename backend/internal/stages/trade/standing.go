package trade

import "planet/internal/world"

// Trade under diplomacy. The second pass of the stage reads how the
// countries stand to each other and lets that bend the trade three ways:
//
//   - Two countries deal with each other less readily the worse they get
//     on: rivals keep a fifth of what they would trade, uneasy neighbours
//     three fifths, and friends and allies a little more than strangers. The
//     gravity model then shares each surplus out again, so what a country
//     does not sell its rival it sells elsewhere.
//   - A seller's goods do not cross the land of its rivals: they go round,
//     by a longer way, or not at all where there is none.
//   - Where one country claims land another holds, the road between their
//     capitals is closed. A sea lane between the two stays open.
//
// The diplomacy itself was read from the first pass, so nothing goes round
// in a circle: who trades with whom when every border is open decides who
// are friends, and who are friends decides what the trade of today is.

const (
	// How readily two countries deal with each other, by how they stand.
	rivalTrade, tenseTrade, friendTrade, allyTrade = 0.2, 0.6, 1.15, 1.3
)

// standing is the diplomacy as the trade reads it, by country index.
type standing struct {
	n      int
	kind   map[[2]int]string // how a pair stands, the lower index first
	rival  [][]bool          // [a][b]: a and b are rivals; nil for a country with none
	closed map[[2]int]string // the pairs whose road is closed, and over what
}

// newStanding reads the diplomacy; nil for every border open.
func newStanding(co *world.Countries, dip *world.Diplomacy) *standing {
	st := &standing{n: len(co.Table), kind: map[[2]int]string{}, closed: map[[2]int]string{}}
	st.rival = make([][]bool, st.n)
	if dip == nil {
		return st
	}
	ok := func(id int) bool { return id >= 1 && id <= st.n }
	for _, r := range dip.Relations {
		if !ok(r.A) || !ok(r.B) || r.A == r.B {
			continue
		}
		a, b := min(r.A, r.B)-1, max(r.A, r.B)-1
		st.kind[[2]int{a, b}] = r.Kind
		if r.Kind == world.RelationRival {
			for _, p := range [2][2]int{{a, b}, {b, a}} {
				if st.rival[p[0]] == nil {
					st.rival[p[0]] = make([]bool, st.n)
				}
				st.rival[p[0]][p[1]] = true
			}
		}
	}
	for _, q := range dip.Disputes {
		if !ok(q.Holder) || !ok(q.Claimant) || q.Holder == q.Claimant {
			continue
		}
		key := [2]int{min(q.Holder, q.Claimant) - 1, max(q.Holder, q.Claimant) - 1}
		if _, known := st.closed[key]; known {
			continue // the first quarrel of the two names the road
		}
		over := q.Name
		if q.Deposit != "" {
			over = q.Deposit
		}
		st.closed[key] = over
	}
	return st
}

// any says whether the diplomacy changes anything at all.
func (st *standing) any() bool { return len(st.kind) > 0 || len(st.closed) > 0 }

// weight is how readily countries i and j deal with each other.
func (st *standing) weight(i, j int) float64 {
	switch st.kind[[2]int{min(i, j), max(i, j)}] {
	case world.RelationRival:
		return rivalTrade
	case world.RelationTense:
		return tenseTrade
	case world.RelationFriend:
		return friendTrade
	case world.RelationAlly:
		return allyTrade
	}
	return 1
}

// rivalsOf marks the rivals of country s; nil when it has none.
func (st *standing) rivalsOf(s int) []bool { return st.rival[s] }

// rivals says whether a and b are rivals.
func (st *standing) rivals(a, b int) bool {
	return a >= 0 && b >= 0 && a < st.n && b < st.n && st.rival[a] != nil && st.rival[a][b]
}

// closedOver says whether the road between a and b is closed, and over what.
func (st *standing) closedOver(a, b int) (string, bool) {
	over, is := st.closed[[2]int{min(a, b), max(a, b)}]
	return over, is
}

// shunned lists the rivals of country c by id, the lowest first.
func (st *standing) shunned(c int) []int {
	var out []int
	for o, is := range st.rival[c] {
		if is {
			out = append(out, o+1)
		}
	}
	return out
}

// rivalries counts the pairs of rivals.
func (st *standing) rivalries() int {
	n := 0
	for _, kind := range st.kind {
		if kind == world.RelationRival {
			n++
		}
	}
	return n
}
