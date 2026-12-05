package region

import (
	"math"
	"sort"
)

// The key to a region's hex map: one row for every numbered hex, saying
// what a referee wants to know of it at the table. It reads the same sheet
// as the page, so a number on the page is the same hex here.

// HexRow is one hex of the key.
type HexRow struct {
	// Hex is the number printed in the hex: column, then row.
	Hex string  `json:"hex"`
	Col int     `json:"col"`
	Row int     `json:"row"`
	Lon float64 `json:"lon"` // of its middle, degrees
	Lat float64 `json:"lat"`
	// Terrain is the ground most of the hex holds: a biome, or Sea, Lake or Ice.
	Terrain string `json:"terrain"`
	// Relief is "peaks" or "hills" where the ground rises, else "".
	Relief  string `json:"relief"`
	Fields  bool   `json:"fields"`
	Country string `json:"country"`
	// River is the flow of the largest river through the hex, m³/s; 0 for none.
	River float64 `json:"river"`
	// Road is "road" for a road of the world, "track" for a village track, else "".
	Road   string `json:"road"`
	Bridge bool   `json:"bridge"`
	// Settlement is the largest place in the hex, Kind what it is ("capital",
	// "town" or "village") and People how many live there.
	Settlement string   `json:"settlement"`
	Kind       string   `json:"kind"`
	People     float64  `json:"people"`
	Sights     []string `json:"sights"`
	// Ruin is the ruin in the hex, the one with the most people in its day
	// when there are several; "" for none or for a world without a history.
	Ruin string `json:"ruin"`
	// Minority is the people of the hex when they are not the people of its
	// country, "" for the country's own.
	Minority string `json:"minority"`
}

// HexKey lists the numbered hexes of the region's hex map, column by
// column. hexKm is the size asked for, 0 for the page's own.
func (r *Region) HexKey(hexKm float64) []HexRow {
	sh := r.hexSheet(HexKmFor(r.SizeKm, hexKm))
	biome := map[int]string{kindSea: "Sea", kindLake: "Lake", kindIce: "Ice"}
	for _, bd := range r.BiomeTable {
		biome[bd.ID] = bd.Name
	}
	country := map[uint8]string{}
	if r.countries != nil {
		for _, row := range r.countries.Table {
			country[uint8(row.ID)] = row.Name
		}
	}
	index := map[*hexCell]int{}
	var rows []HexRow
	for c := 0; c < sh.cols; c++ {
		for row := 0; row < sh.rows; row++ {
			cl := sh.at(c, row)
			if !sh.numbered(cl) {
				continue
			}
			x, y := (cl.cx-atlasX)/atlasMap*float64(r.Size), (cl.cy-atlasY)/atlasMap*float64(r.Size)
			lon, lat := r.LonLat(x, y)
			h := HexRow{Hex: hexNumber(c, row), Col: c + 1, Row: row + c%2, Lon: math.Round(lon*1000) / 1000, Lat: math.Round(lat*1000) / 1000,
				Terrain: biome[cl.kind], Fields: cl.farm, Sights: []string{}}
			if cl.kind >= 0 || cl.kind == kindIce {
				switch {
				case cl.relief >= 900:
					h.Relief = "peaks"
				case cl.relief >= 350:
					h.Relief = "hills"
				}
			}
			if cl.kind != kindSea && cl.kind != kindLake {
				h.Country = country[cl.country]
				h.Minority = cl.minority
			}
			index[cl] = len(rows)
			rows = append(rows, h)
		}
	}
	// The hex a raster spot lies in, nil for none with a number.
	at := func(x, y float64) *HexRow {
		cl, _, _ := sh.locate(atlasX+x/float64(r.Size)*atlasMap, atlasY+y/float64(r.Size)*atlasMap)
		if k, ok := index[cl]; ok {
			return &rows[k]
		}
		return nil
	}
	// Along a line, often enough to miss no hex it crosses.
	step := math.Max(0.5, sh.rad/atlasMap*float64(r.Size)/3)
	walk := func(ax, ay, bx, by float64, visit func(h *HexRow, t float64)) {
		n := max(1, int(math.Ceil(math.Hypot(bx-ax, by-ay)/step)))
		for k := 0; k <= n; k++ {
			t := float64(k) / float64(n)
			if h := at(ax+(bx-ax)*t, ay+(by-ay)*t); h != nil {
				visit(h, t)
			}
		}
	}
	for _, rv := range r.Rivers {
		for k := 1; k < len(rv.Points); k++ {
			a, b := rv.Points[k-1], rv.Points[k]
			walk(float64(a[0]), float64(a[1]), float64(b[0]), float64(b[1]), func(h *HexRow, t float64) {
				h.River = math.Max(h.River, math.Round((float64(a[2])+(float64(b[2])-float64(a[2]))*t)*10)/10)
			})
		}
	}
	lines := func(list []Line, what string) {
		for _, line := range list {
			for k := 1; k < len(line); k++ {
				walk(float64(line[k-1][0]), float64(line[k-1][1]), float64(line[k][0]), float64(line[k][1]), func(h *HexRow, _ float64) {
					if h.Road != "road" {
						h.Road = what
					}
				})
			}
		}
	}
	lines(r.Roads, "road")
	lines(r.Tracks, "track")
	for _, b := range r.Bridges {
		if h := at(b.X, b.Y); h != nil {
			h.Bridge = true
		}
	}
	settle := func(name, kind string, people, x, y float64) {
		h := at(x, y)
		if h == nil {
			return
		}
		rank := map[string]int{"": 0, "village": 1, "town": 2, "capital": 3}
		if rank[kind] > rank[h.Kind] || (rank[kind] == rank[h.Kind] && people > h.People) {
			h.Settlement, h.Kind, h.People = name, kind, people
		}
	}
	for _, t := range r.Towns {
		kind := "town"
		if t.Capital {
			kind = "capital"
		}
		settle(t.Name, kind, t.Population, t.X, t.Y)
	}
	for _, v := range r.Villages {
		settle(v.Name, "village", v.Population, v.X, v.Y)
	}
	for _, s := range r.Sights {
		if h := at(s.X, s.Y); h != nil {
			h.Sights = append(h.Sights, s.Name)
		}
	}
	// The largest ruin of a hex names it; the order of the list breaks a tie.
	ruinPeople := map[*HexRow]float64{}
	for _, ru := range r.Ruins {
		if h := at(ru.X, ru.Y); h != nil && (h.Ruin == "" || ru.People > ruinPeople[h]) {
			h.Ruin, ruinPeople[h] = ru.Name, ru.People
		}
	}
	for k := range rows {
		sort.Strings(rows[k].Sights)
	}
	return rows
}
