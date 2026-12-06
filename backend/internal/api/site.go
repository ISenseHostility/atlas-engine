package api

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image/color"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"planet/internal/export"
	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/heraldry"
	"planet/internal/pipeline"
	"planet/internal/render"
	"planet/internal/world"
)

// exportSite downloads the world as a site: a ZIP of linked pages, one for
// every country, faith, language and era, with their maps.
// GET /api/export/site?key=…&maps=0 leaves out the pages of the atlas cut to
// each country, which are most of the download.
func (s *Server) exportSite(w http.ResponseWriter, r *http.Request) {
	maps := r.URL.Query().Get("maps")
	if maps != "" && maps != "0" && maps != "1" {
		writeErr(w, http.StatusBadRequest, "maps must be 1, for a page of the atlas with every country, or 0")
		return
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	files, ok := siteOf(r.Context(), p, need, maps != "0")
	if r.Context().Err() != nil {
		return
	}
	if !ok {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	now := time.Now()
	for _, f := range files {
		// Pictures are packed already; pages and drawings shrink to a fifth.
		method := zip.Deflate
		if strings.HasSuffix(f.Path, ".png") {
			method = zip.Store
		}
		out, err := zw.CreateHeader(&zip.FileHeader{Name: f.Path, Method: method, Modified: now})
		if err == nil {
			_, err = out.Write(f.Data)
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := zw.Close(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	attach(w, "application/zip", fileStem(p.Seed)+"-site.zip", buf.Bytes())
}

// Colours of the plain maps of the site.
var (
	siteSea  = color.NRGBA{0xcf, 0xe0, 0xea, 0xff}
	siteLand = color.NRGBA{0xec, 0xe5, 0xd2, 0xff}
	siteLit  = color.NRGBA{0xb3, 0x26, 0x1e, 0xff}
)

// siteMapWidth is how wide the plain maps of the site are, in pixels.
const siteMapWidth = 960

// hexNRGBA reads "#rrggbb".
func hexNRGBA(s string) color.NRGBA {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 {
		return siteLand
	}
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
}

// countryBoxes is, for each country of the table, the part of the world its
// land lies in, with some room about it: west, south, east, north in
// degrees, as an atlas page takes it. West is past east for a country that
// lies across the antimeridian. Nil for a country without land.
func countryBoxes(co *world.Countries) []*[4]float64 {
	g := grid.Get(co.Level)
	n := len(co.Table)
	type span struct {
		south, north float64
		lon          [360]bool
		any          bool
	}
	spans := make([]span, n)
	for i, id := range co.Country {
		if id == world.CountryWater || id == world.CountryUnclaimed || int(id) > n {
			continue
		}
		lon, lat := geo.LonLat(g.Pos[i])
		lon, lat = lon*180/math.Pi, lat*180/math.Pi
		sp := &spans[id-1]
		if !sp.any {
			sp.south, sp.north, sp.any = lat, lat, true
		}
		sp.south, sp.north = math.Min(sp.south, lat), math.Max(sp.north, lat)
		sp.lon[int(math.Floor(lon+180)+360)%360] = true
	}
	out := make([]*[4]float64, n)
	for k := range spans {
		sp := &spans[k]
		if !sp.any {
			continue
		}
		// The widest run of degrees without its land is what lies outside it.
		bestAt, bestLen := 0, 0
		for start := 0; start < 360; start++ {
			if sp.lon[start] || !sp.lon[(start+359)%360] {
				continue // not the first empty degree after its land
			}
			run := 0
			for run < 360 && !sp.lon[(start+run)%360] {
				run++
			}
			if run > bestLen {
				bestAt, bestLen = start, run
			}
		}
		west, wide := float64(bestAt+bestLen)-180, float64(360-bestLen)
		if bestLen == 0 {
			west, wide = -180, 360
		}
		tall := sp.north - sp.south
		// Room about it: an eighth of its size, and never under a degree and a half.
		padLon, padLat := math.Max(1.5, wide/8), math.Max(1.5, tall/8)
		box := [4]float64{west - padLon, math.Max(-89, sp.south-padLat), west + wide + padLon, math.Min(89, sp.north+padLat)}
		if wide+2*padLon >= 359 {
			box[0], box[2] = -180, 180
		} else {
			wrap := func(v float64) float64 { return math.Mod(v+540, 360) - 180 }
			box[0], box[2] = wrap(box[0]), wrap(box[2])
		}
		out[k] = &box
	}
	return out
}

// countryOrder is the rows of the country table in the order the books list
// them: the most people first.
func countryOrder(co *world.Countries) []int {
	order := make([]int, len(co.Table))
	for k := range order {
		order[k] = k
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if co.Table[a].Population > co.Table[b].Population {
			return -1
		}
		if co.Table[a].Population < co.Table[b].Population {
			return 1
		}
		return 0
	})
	return order
}

// siteOf writes the whole site of a world: its pages, and the pictures they
// show. need hands it a stage's output, or nil for one the world does not
// have; false when the countries, the biomes or the terrain are among those,
// or the request was given up.
func siteOf(ctx context.Context, p pipeline.Params, need func(stage string) pipeline.Output, atlasPages bool) ([]export.SiteFile, bool) {
	co, _ := need("countries").(*world.Countries)
	bi, _ := need("biomes").(*world.Biomes)
	er, _ := need("erosion").(*world.Erosion)
	hy, _ := need("hydrology").(*world.Hydrology)
	g, ok := gazetteerOf(p, need)
	if !ok || co == nil || bi == nil || er == nil || hy == nil {
		return nil, false
	}
	fa, _ := need("faiths").(*world.Faiths)
	ch, _ := need("chronicle").(*world.Chronicle)
	hi, _ := need("history").(*world.History)
	past := 0 // the eras before the present, which is the history's last
	if hi != nil && len(hi.Province) == len(co.Country) {
		past = max(0, len(hi.Eras)-1)
	} else {
		hi = nil
	}

	site := export.Site{Title: g.Title, Seed: g.Seed, Summary: g.Summary}
	for _, c := range g.Sections {
		if c.Title != "Languages" { // every language has a page of its own
			site.Chapters = append(site.Chapters, c)
		}
	}
	var pictures []export.SiteFile
	add := func(path string, data []byte, err error) string {
		if err != nil || len(data) == 0 {
			return ""
		}
		pictures = append(pictures, export.SiteFile{Path: path, Data: data})
		return path
	}
	// A plain map of the world with some of its cells lit.
	lit := func(path string, is func(cell int) bool) string {
		class := make([]uint8, len(co.Country))
		for i, id := range co.Country {
			switch {
			case id == world.CountryWater:
			case is(i):
				class[i] = 2
			default:
				class[i] = 1
			}
		}
		png, err := render.Classes(co.Level, class, color.Palette{siteSea, siteLand, siteLit}, siteMapWidth)
		return add(path, png, err)
	}

	master := p.MasterSeed()
	lands := heraldry.CountryLands(co, bi)
	aw := export.NewAtlasWorld(p.Seed, er, hy, bi, co)
	aw.Flags = make([]string, len(co.Table))
	for k := range co.Table {
		aw.Flags[k] = heraldry.Decide(heraldry.ForCountry(master, co, lands, k)).Inner()
	}
	world0, err := export.Atlas(aw, export.AtlasOptions{Paper: "a3", Flags: true})
	site.WorldMap = add("maps/world.svg", world0, err)

	countryName := func(id int) string {
		if id < 1 || id > len(co.Table) {
			return ""
		}
		return co.Table[id-1].Name
	}
	faithName := func(id int) string {
		if fa == nil || id < 1 || id > len(fa.Faiths) {
			return ""
		}
		return fa.Faiths[id-1].Name
	}
	cultureName := func(id int) string {
		if id < 1 || id > len(co.Cultures) {
			return ""
		}
		return co.Cultures[id-1].Name
	}

	// The countries, in the order of the gazetteer, whose entries they carry.
	boxes := countryBoxes(co)
	order := countryOrder(co)
	if len(order) != len(g.Countries) {
		return nil, false
	}
	for i, k := range order {
		if ctx.Err() != nil {
			return nil, false
		}
		c := co.Table[k]
		sc := export.SiteCountry{GazCountry: g.Countries[i], Lon: c.LabelLon, Lat: c.LabelLat, LanguageName: cultureName(c.Culture), Since: -1}
		id := uint8(c.ID)
		sc.Locator = lit(fmt.Sprintf("maps/country-%03d-where.png", c.ID), func(cell int) bool { return co.Country[cell] == id })
		if atlasPages && boxes[k] != nil {
			page, err := export.Atlas(aw, export.AtlasOptions{Paper: "a4", BBox: boxes[k], Title: c.Name, Flags: true})
			sc.Map = add(fmt.Sprintf("maps/country-%03d.svg", c.ID), page, err)
		}
		if fa != nil && k < len(fa.Countries) {
			sc.FaithName = faithName(fa.Countries[k].Faith)
		}
		sc.Towns = append(sc.Towns, export.SiteTown{Name: c.CapitalName, Meaning: c.CapitalMeaning, People: c.CapitalPopulation, Port: c.CapitalPort, Capital: true})
		var towns []export.SiteTown
		for _, t := range co.Cities {
			if t.Country == c.ID {
				towns = append(towns, export.SiteTown{Name: t.Name, Meaning: t.Meaning, People: t.Population, Port: t.Port})
			}
		}
		slices.SortStableFunc(towns, func(a, b export.SiteTown) int {
			switch {
			case a.People > b.People:
				return -1
			case a.People < b.People:
				return 1
			}
			return 0
		})
		sc.Towns = append(sc.Towns, towns[:min(len(towns), 40)]...)
		if hi != nil {
			for _, st := range hi.Polities {
				if st.Country == c.ID && st.From < past {
					sc.Since = st.From
					break
				}
			}
		}
		site.Countries = append(site.Countries, sc)
	}

	// The faiths, the one most hold first.
	if fa != nil && len(fa.Steps) > 0 && len(fa.Province) == len(co.Country) {
		today := fa.StepIDs(len(fa.Steps) - 1)
		for _, f := range fa.Faiths {
			sf := export.SiteFaith{Name: f.Name, From: faithName(f.Parent), YearsAgo: f.YearsAgo, People: f.People, Lon: f.Lon, Lat: f.Lat}
			if hi != nil && f.Hearth >= 0 && f.Hearth < len(hi.Provinces) {
				pr := hi.Provinces[f.Hearth]
				sf.Hearth = pr.Name
				if n := countryName(pr.Country); n != "" {
					sf.Hearth += ", in " + n + " today"
				}
			}
			id := uint8(f.ID)
			sf.Locator = lit(fmt.Sprintf("maps/faith-%03d.png", f.ID), func(cell int) bool { return today[cell] == id })
			for k, cf := range fa.Countries {
				if k >= len(co.Table) {
					break
				}
				if cf.Faith == f.ID {
					sf.Held = append(sf.Held, export.SiteShare{Name: co.Table[k].Name, Pct: cf.Pct})
				} else if slices.Contains(cf.Others, f.ID) {
					sf.Also = append(sf.Also, co.Table[k].Name)
				}
			}
			slices.SortStableFunc(sf.Held, func(a, b export.SiteShare) int { return strings.Compare(a.Name, b.Name) })
			for _, st := range fa.Steps {
				for _, ev := range st.Events {
					if strings.Contains(ev.Text, f.Name) {
						when := "In the present era"
						if st.YearsAgo > 0 {
							when = export.Whole(float64(st.YearsAgo)) + " years ago"
						}
						sf.Events = append(sf.Events, when+": "+ev.Text)
					}
				}
			}
			site.Faiths = append(site.Faiths, sf)
		}
		slices.SortStableFunc(site.Faiths, func(a, b export.SiteFaith) int {
			switch {
			case a.People > b.People:
				return -1
			case a.People < b.People:
				return 1
			}
			return 0
		})
	}

	// The languages, family by family, each from its homeland outward.
	if len(co.Culture) == len(co.Country) {
		language := func(cu world.CultureInfo, family string) {
			sl := export.SiteLanguage{Name: cu.Name, Family: family, Parent: cultureName(cu.Parent), SplitYearsAgo: cu.SplitYearsAgo,
				Speakers: cu.Speakers, AreaKm2: cu.AreaKm2, Lon: cu.Lon, Lat: cu.Lat}
			id := uint8(cu.ID)
			sl.Locator = lit(fmt.Sprintf("maps/language-%03d.png", cu.ID), func(cell int) bool { return co.Culture[cell] == id })
			if cu.ID-1 < len(co.Languages) {
				for _, wd := range co.Languages[cu.ID-1].Words {
					sl.Words = append(sl.Words, [2]string{wd.Root, wd.Means})
				}
			}
			for _, c := range co.Table {
				if c.Culture == cu.ID {
					sl.Countries = append(sl.Countries, c.Name)
				}
			}
			if ch != nil {
				for _, m := range ch.Months {
					if m.Culture == cu.ID {
						for _, n := range m.Names {
							sl.Months = append(sl.Months, [2]string{n.Name, n.Meaning})
						}
					}
				}
				for _, d := range ch.Tongues.Dialects {
					if d.Culture == cu.ID && !d.Standard && d.Note != "" {
						sl.Dialects = append(sl.Dialects, d.Name+": "+d.Note)
					}
				}
				for _, m := range ch.Tongues.Minorities {
					if m.Culture == cu.ID && m.Note != "" {
						sl.Dialects = append(sl.Dialects, m.Name+": "+m.Note)
					}
				}
			}
			site.Languages = append(site.Languages, sl)
		}
		inFamily := map[int]bool{}
		for _, f := range co.Families {
			for _, id := range f.Cultures {
				if id >= 1 && id <= len(co.Cultures) && !inFamily[id] {
					inFamily[id] = true
					language(co.Cultures[id-1], f.Name)
				}
			}
		}
		for _, cu := range co.Cultures {
			if !inFamily[cu.ID] {
				language(cu, "")
			}
		}
	}

	// The eras before the present, each with a map of its states, and the
	// flag of every state there ever was.
	if hi != nil {
		flagOf := map[int]string{}
		flag := func(polity int) string {
			if polity < 1 || polity > len(hi.Polities) {
				return ""
			}
			if path, ok := flagOf[polity]; ok {
				return path
			}
			svg := heraldry.SVG(heraldry.ForPolity(master, hi, co, lands, polity-1), 120)
			flagOf[polity] = add(fmt.Sprintf("flags/state-%03d.svg", polity), []byte(svg), nil)
			return flagOf[polity]
		}
		for e := 0; e < past; e++ {
			if ctx.Err() != nil {
				return nil, false
			}
			era := hi.Eras[e]
			se := export.SiteEra{YearsAgo: era.YearsAgo, People: era.Total}
			for _, ev := range era.Events {
				se.Events = append(se.Events, ev.Text)
			}
			then, polities, err := export.EraCountries(co, hi, e)
			if err != nil {
				return nil, false
			}
			// The map: water, no one's land, and each state in its colour.
			palette := color.Palette{siteSea, siteLand}
			for _, c := range then.Table {
				palette = append(palette, hexNRGBA(export.Tint(c.Color)))
			}
			class := make([]uint8, len(then.Country))
			for i, id := range then.Country {
				switch id {
				case world.CountryWater:
				case world.CountryUnclaimed:
					class[i] = 1
				default:
					class[i] = id + 1
				}
			}
			png, err := render.Classes(co.Level, class, palette, siteMapWidth)
			se.Map = add(fmt.Sprintf("maps/era-%02d.png", e), png, err)
			ruler := map[int]string{}
			for _, st := range era.States {
				ruler[st.Polity] = st.Ruler
			}
			for row, c := range then.Table {
				pol := hi.Polities[polities[row]-1]
				se.States = append(se.States, export.SiteState{
					Name: c.Name, Seat: c.CapitalName, Ruler: ruler[pol.ID], Flag: flag(pol.ID), Country: countryName(pol.Country),
					AreaKm2: c.AreaKm2, People: c.Population, Empire: pol.Empire,
				})
			}
			// The names of the largest stand on the map.
			byArea := append([]world.CountryInfo(nil), then.Table...)
			slices.SortStableFunc(byArea, func(a, b world.CountryInfo) int {
				switch {
				case a.AreaKm2 > b.AreaKm2:
					return -1
				case a.AreaKm2 < b.AreaKm2:
					return 1
				}
				return 0
			})
			for _, c := range byArea[:min(len(byArea), 14)] {
				se.Labels = append(se.Labels, export.SiteLabel{Text: c.Name, Lon: c.LabelLon, Lat: c.LabelLat})
			}
			slices.SortStableFunc(se.States, func(a, b export.SiteState) int {
				switch {
				case a.People > b.People:
					return -1
				case a.People < b.People:
					return 1
				}
				return 0
			})
			for _, t := range hi.Lost {
				if e >= t.From && e <= t.To {
					se.Lost = append(se.Lost, t.Name)
				}
			}
			site.Eras = append(site.Eras, se)
		}
	}
	return append(export.SiteFiles(site), pictures...), true
}
