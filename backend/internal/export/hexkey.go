package export

import (
	"fmt"
	"math"
	"sort"
)

// The key to the world's hex map: one row for every numbered hex, saying
// what a referee wants to know of it at the table. It lays out the same
// page as the hex atlas does, so a number on the map is the same hex here.

// HexRow is one hex of the key.
type HexRow struct {
	// Hex is the number printed in the hex: column, then row.
	Hex string  `json:"hex"`
	Col int     `json:"col"`
	Row int     `json:"row"`
	Lon float64 `json:"lon"` // of its middle, degrees
	Lat float64 `json:"lat"`
	// Terrain is the hex's ground, as the map's key names it.
	Terrain string `json:"terrain"`
	Country string `json:"country"`
	// River is the Strahler order of the largest river through the hex that
	// the map draws; 0 for none.
	River int  `json:"river"`
	Road  bool `json:"road"`
	// Settlement is the largest town in the hex, Kind what it is ("capital"
	// or "city") and People how many live there.
	Settlement string   `json:"settlement"`
	Kind       string   `json:"kind"`
	People     float64  `json:"people"`
	Sights     []string `json:"sights"`
	// Ruin is the ruin in the hex, the one that held the most people in its
	// day, with how many more the hex holds; "" for none, and for a world
	// that comes without its ruins.
	Ruin string `json:"ruin"`
	// Minority is the people of the hex where they are not the people of
	// its country; "" where they are, and for a world without its tongues.
	Minority string `json:"minority"`
}

// HexNote is something that stands at one spot of the world, for the key
// to the hexes: a ruin, with the most people it held.
type HexNote struct {
	Name     string
	Lon, Lat float64
	People   float64
}

// HexKey lists the numbered hexes of the hex atlas drawn with the same
// options, column by column. The style of o is not read: the key is the
// hex map's.
func HexKey(aw *AtlasWorld, o AtlasOptions) ([]HexRow, error) {
	o.Style = StyleHex
	d, err := newAtlasDraw(aw, &o)
	if err != nil {
		return nil, err
	}
	pg := d.pg
	h := d.newHexGrid(&sampler{pg: pg, g: d.g, cls: d.cls, aw: aw})
	digits := 2
	if h.cols > 99 || h.rows > 99 {
		digits = 3
	}
	co := aw.Countries
	names := map[int]string{}
	for _, c := range co.Table {
		names[c.ID] = c.Name
	}
	index := map[*hexCell]int{}
	var rows []HexRow
	smp := &sampler{pg: pg, g: d.g, cls: d.cls, aw: aw}
	// The people of a hex are a minority where they are at its middle or at
	// three of the six points about it: the same points its terrain is read at.
	minority := func(c *hexCell) string {
		if aw.MinorityAt == nil {
			return ""
		}
		count := map[string]int{}
		best := ""
		for k := -1; k < 6; k++ {
			x, y := c.cx, c.cy
			if k >= 0 {
				s, co := math.Sincos(float64(k)*math.Pi/3 + math.Pi/6)
				x, y = x+0.62*h.r*co, y+0.62*h.r*s
			}
			i := smp.cell(x, y)
			if i < 0 {
				continue
			}
			name := aw.MinorityAt(i)
			if name == "" {
				continue
			}
			if k < 0 {
				return name
			}
			count[name]++
			if count[name] > count[best] || (count[name] == count[best] && name < best) {
				best = name
			}
		}
		if count[best] >= 3 {
			return best
		}
		return ""
	}
	for col := 0; col < h.cols; col++ {
		for row := 0; row < h.rows; row++ {
			c := h.at(col, row)
			if c.cy-0.55*h.r > pg.fy+pg.fh {
				continue // below the frame: the map gives it no number
			}
			lon, lat := pg.lonLat(c.cx, c.cy)
			lon = math.Mod(math.Mod(lon+180, 360)+360, 360) - 180
			r := HexRow{Hex: fmt.Sprintf("%0*d%0*d", digits, col+1, digits, row+1), Col: col + 1, Row: row + 1,
				Lon: math.Round(lon*100) / 100, Lat: math.Round(math.Max(-90, math.Min(90, lat))*100) / 100,
				Terrain: terrainNames[c.t], Sights: []string{}}
			if c.t.isLand() {
				r.Country = names[c.country]
				r.Minority = minority(c)
			}
			index[c] = len(rows)
			rows = append(rows, r)
		}
	}
	at := func(lon, lat float64) (*HexRow, float64, float64) {
		x, y, in := pg.at(lon, lat)
		if !in {
			return nil, x, y
		}
		if k, ok := index[h.locate(pg, x, y)]; ok {
			return &rows[k], x, y
		}
		return nil, x, y
	}
	// Along a line of the world, often enough to miss no hex it crosses.
	walk := func(points [][2]float64, visit func(r *HexRow)) {
		for k := 1; k < len(points); k++ {
			_, ax, ay := at(points[k-1][0], points[k-1][1])
			_, bx, by := at(points[k][0], points[k][1])
			if math.Abs(bx-ax) > pg.fw/2 {
				continue // round the back of the world
			}
			n := max(1, int(math.Ceil(math.Hypot(bx-ax, by-ay)/(h.r/3))))
			for q := 0; q <= n; q++ {
				t := float64(q) / float64(n)
				x, y := ax+(bx-ax)*t, ay+(by-ay)*t
				if x < pg.fx || y < pg.fy || x > pg.fx+pg.fw || y > pg.fy+pg.fh {
					continue
				}
				if i, ok := index[h.locate(pg, x, y)]; ok {
					visit(&rows[i])
				}
			}
		}
	}
	// The rivers the map draws at this size of hex.
	top := 0
	for _, r := range aw.Rivers {
		top = max(top, r.Order)
	}
	minOrder := d.minRiverOrder()
	switch km := d.hexKm(h); {
	case km > 400:
		minOrder = max(minOrder, top-1)
	case km > 120:
		minOrder = max(minOrder, top-2)
	}
	line := func(points3 [][3]float32, points2 [][2]float32) [][2]float64 {
		var out [][2]float64
		for _, p := range points3 {
			out = append(out, [2]float64{float64(p[0]), float64(p[1])})
		}
		for _, p := range points2 {
			out = append(out, [2]float64{float64(p[0]), float64(p[1])})
		}
		return out
	}
	for _, r := range aw.Rivers {
		if r.Order < minOrder {
			continue
		}
		order := r.Order
		walk(line(r.Points, nil), func(row *HexRow) { row.River = max(row.River, order) })
	}
	for _, r := range co.Roads {
		walk(line(nil, r.Points), func(row *HexRow) { row.Road = true })
	}
	settle := func(name, kind string, people, lon, lat float64) {
		r, _, _ := at(lon, lat)
		if r == nil {
			return
		}
		if (kind == "capital" && r.Kind != "capital") || (kind == r.Kind && people > r.People) || r.Kind == "" {
			r.Settlement, r.Kind, r.People = name, kind, people
		}
	}
	for _, c := range co.Table {
		settle(c.CapitalName, "capital", c.CapitalPopulation, c.CapitalLon, c.CapitalLat)
	}
	for _, c := range co.Cities {
		settle(c.Name, "city", c.Population, c.Lon, c.Lat)
	}
	for _, s := range co.Sights {
		if r, _, _ := at(s.Lon, s.Lat); r != nil {
			r.Sights = append(r.Sights, s.Name)
		}
	}
	// The largest ruin of a hex names it; the order of the list breaks a tie.
	type heap struct {
		people float64
		n      int
	}
	ruins := map[*HexRow]*heap{}
	for _, ru := range aw.Ruins {
		r, _, _ := at(ru.Lon, ru.Lat)
		if r == nil {
			continue
		}
		hp := ruins[r]
		if hp == nil {
			hp = &heap{people: -1}
			ruins[r] = hp
		}
		hp.n++
		if ru.People > hp.people {
			r.Ruin, hp.people = ru.Name, ru.People
		}
	}
	for k := range rows {
		sort.Strings(rows[k].Sights)
		if hp := ruins[&rows[k]]; hp != nil && hp.n > 1 {
			rows[k].Ruin += fmt.Sprintf(" and %d more", hp.n-1)
		}
	}
	return rows, nil
}
