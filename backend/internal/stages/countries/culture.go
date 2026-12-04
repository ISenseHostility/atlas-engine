package countries

import (
	"math"

	"planet/internal/geo"
	"planet/internal/world"
)

// How a culture spreads. The ground costs are those of a country's growth
// with fixed weights, so tuning where borders settle does not move the
// peoples; and a people crosses far more water than a state can hold.
var cultureGround = settings{mountain: 1.5, river: 0.5, wasteland: 1, riverTravel: 0.5, seaReachKm: 800}

// Two hearths are never closer than this share of their even spacing.
const minHearthShare = 0.3

// growCultures splits the inhabited land among s.cultures peoples and stores
// the result in l.culture. Each people starts from a hearth, picked like a
// capital: the best land not yet crowded by an earlier hearth, spread evenly.
// All spread at once and at the same pace, so they meet where the going gets
// hard: on ranges, at seas, in deserts. Scored land no people reached over
// land or a short sea joins the nearest hearth. It returns the hearths, in
// culture order; none when there is no land to live on.
func growCultures(l *land, s settings) []int32 {
	g := l.g
	l.culture = nil // growth below must not see an earlier answer
	culture := make([]uint8, g.N)
	for i := range culture {
		if !l.water[i] {
			culture[i] = world.CultureNone
		}
	}
	defer func() { l.culture = culture }()
	cand, area := claimable(l, s)
	k := min(s.cultures, world.MaxCultures)
	if len(cand) == 0 || k <= 0 {
		return nil
	}
	spacing := math.Sqrt(area / float64(k))
	floor := math.Max(minCapitalCells*g.SpacingKm(l.km), minHearthShare*spacing)
	hearths := pickSites(l, cand, nil, k, floor, spacing, nil)
	caps := make([]capital, len(hearths))
	for i, c := range hearths {
		caps[i] = capital{cell: c, strength: 1}
	}
	if l.basin == nil {
		l.findBasins()
	}
	owner := grow(l, cultureGround, caps, spacing)
	for i := 0; i < g.N; i++ {
		if l.water[i] || !l.scored[i] {
			continue
		}
		o := int(owner[i])
		if o < 0 {
			// Too far over the sea for the sweep: the nearest hearth as the crow flies.
			o = 0
			for h := range hearths {
				if geo.Dist(g.Pos[i], g.Pos[hearths[h]]) < geo.Dist(g.Pos[i], g.Pos[hearths[o]]) {
					o = h
				}
			}
		}
		culture[i] = uint8(o + 1)
	}
	return hearths
}

// describeCultures fills in the culture table, but for the names and the
// speakers, and notes which culture each country belongs to: the one its
// capital was generated in.
func describeCultures(l *land, hearths []int32, out *world.Countries) {
	if l.culture == nil {
		return
	}
	g := l.g
	const deg = 180 / math.Pi
	out.Culture = l.culture
	out.Cultures = make([]world.CultureInfo, len(hearths))
	for k, c := range hearths {
		lon, lat := geo.LonLat(g.Pos[c])
		out.Cultures[k] = world.CultureInfo{ID: k + 1, Key: cultureKey(c), Hearth: c, Lon: lon * deg, Lat: lat * deg}
	}
	for i, c := range l.culture {
		if c >= 1 && int(c) <= len(hearths) {
			out.Cultures[c-1].AreaKm2 += l.cellKm2(i)
		}
	}
	for k := range out.Cultures {
		out.Cultures[k].AreaKm2 = math.Round(out.Cultures[k].AreaKm2)
	}
	// A capital moved by hand keeps the tongue of where it was generated, and
	// with it the country's name.
	for k := range out.Table {
		if c := l.culture[out.Table[k].Origin]; c >= 1 && int(c) <= len(hearths) {
			out.Table[k].Culture = int(c)
		}
	}
	out.Stats.Cultures = len(hearths)
	out.Families = groupCultures(out.Cultures, func(a, b int32) float64 { return geo.Dist(g.Pos[a], g.Pos[b]) * l.km })
}
