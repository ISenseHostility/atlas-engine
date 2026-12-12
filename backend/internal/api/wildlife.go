package api

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"planet/internal/export"
	"planet/internal/folk"
	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/pipeline"
	"planet/internal/render"
	"planet/internal/wildlife"
	"planet/internal/world"
)

// The beasts and plants of a world. Like the weather they are no stage:
// the bestiary is read off the biomes, the terrain, the climate and the
// map of countries when it is first asked for, and the last few are kept.

// bestiaries keeps the last few worlds' beasts and plants, by the key of
// their countries stage and whether they have monsters.
type bestiaries struct {
	mu    sync.Mutex
	byKey map[string]*wildlife.Bestiary
	order []string
}

// bestiariesKept is how many worlds' bestiaries are kept at once.
const bestiariesKept = 6

func (b *bestiaries) get(key string) *wildlife.Bestiary {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.byKey[key]
}

func (b *bestiaries) put(key string, v *wildlife.Bestiary) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.byKey == nil {
		b.byKey = map[string]*wildlife.Bestiary{}
	}
	if _, ok := b.byKey[key]; !ok {
		b.order = append(b.order, key)
		for len(b.order) > bestiariesKept {
			delete(b.byKey, b.order[0])
			b.order = b.order[1:]
		}
	}
	b.byKey[key] = v
}

// wildlifeFrom reads a world's bestiary from its outputs; nil when one of
// the four it is read from is missing.
func wildlifeFrom(p pipeline.Params, need func(stage string) pipeline.Output) *wildlife.Bestiary {
	co, _ := need("countries").(*world.Countries)
	bi, _ := need("biomes").(*world.Biomes)
	er, _ := need("erosion").(*world.Erosion)
	cl, _ := need("climate").(*world.Climate)
	if co == nil || bi == nil || er == nil || cl == nil {
		return nil
	}
	// The lairs of the monsters are told with the history, where it is written.
	hi, _ := need("history").(*world.History)
	return wildlife.Build(wildlife.Input{Seed: p.MasterSeed(), Biomes: bi, Erosion: er, Climate: cl, Countries: co, History: hi, Monsters: p.Monsters != 0, Richness: p.SpeciesRichness, Strange: p.StrangeLife})
}

// peoplesFrom says what race each culture of a world is, given its
// bestiary: every one human in a world without fantasy races.
func peoplesFrom(p pipeline.Params, co *world.Countries, b *wildlife.Bestiary) []folk.Folk {
	if p.FantasyRaces == 0 || b == nil {
		return folk.Humans(co)
	}
	return folk.Assign(folk.Input{Seed: p.MasterSeed(), Countries: co, Habitat: b.Habitat})
}

// wildlifeOf is the bestiary of a world, from what the cache holds of it;
// false while the world has no countries yet.
func (s *Server) wildlifeOf(p pipeline.Params) (*wildlife.Bestiary, string, bool) {
	keys := s.runner.Pipeline().Keys(p)
	key := keys["countries"]
	kept := key
	if p.Monsters != 0 {
		kept += "/monsters"
	}
	kept += "/x" + strconv.FormatFloat(p.SpeciesRichness, 'g', -1, 64)
	if p.StrangeLife > 0 {
		kept += "/s" + strconv.FormatFloat(p.StrangeLife, 'g', -1, 64)
	}
	// A world whose history is written since has lairs in its lost towns.
	if _, written := s.runner.Cache().Get(keys["history"]); written {
		kept += "/h" + keys["history"]
	}
	if b := s.beasts.get(kept); b != nil {
		return b, key, true
	}
	v, _, _ := s.render.Do("wildlife/"+kept, func() (any, error) {
		b := wildlifeFrom(p, func(stage string) pipeline.Output {
			if e, found := s.runner.Cache().Get(keys[stage]); found {
				return e.Out
			}
			return nil
		})
		if b != nil {
			s.beasts.put(kept, b)
		}
		return b, nil
	})
	b, _ := v.(*wildlife.Bestiary)
	return b, key, b != nil
}

// Wildlife is the whole bestiary of a world as the API hands it out.
type Wildlife struct {
	Realms   []wildlife.Realm   `json:"realms"`
	Habitats []wildlife.Habitat `json:"habitats"`
	Species  []wildlife.Species `json:"species"`
	// Stock is the herds people keep and the crops they sow, and Lairs where
	// the worst of the monsters keep themselves; none without monsters.
	Stock []wildlife.Species `json:"stock"`
	Lairs []wildlife.Lair    `json:"lairs"`
}

// WildlifeAt is the beasts and plants of one place, or of one country.
type WildlifeAt struct {
	Lon     *float64 `json:"lon,omitempty"` // degrees, of the cell read
	Lat     *float64 `json:"lat,omitempty"`
	Country int      `json:"country,omitempty"`
	// Realm is the realm the place lies in and Habitat the key of its
	// habitat; both empty for a country.
	Realm   string             `json:"realm,omitempty"`
	Habitat string             `json:"habitat,omitempty"`
	Species []wildlife.Species `json:"species"`
	// Stock is the herds and crops kept there, Gone the kinds people have
	// hunted out of the place, and Lairs the lairs of the country, or those
	// within a few days of the place, the nearest first.
	Stock []wildlife.Species `json:"stock"`
	Gone  []wildlife.Species `json:"gone"`
	Lairs []wildlife.Lair    `json:"lairs"`
}

// lairReachKm is how far from a place its lairs are looked for.
const lairReachKm = 400.0

const noWildlife = "the beasts and plants are read off the biomes, the climate and the countries; generate the world as far as its countries first"

// wildlife answers the beasts and plants of a world: GET
// /api/stages/{key}/wildlife for all of them, with ?lon=&lat= for those of
// one place and with ?country= for those of one country, the widest
// ranging first. ?monsters=0 leaves the monsters out.
func (s *Server) wildlife(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	b, _, ok := s.wildlifeOf(withFantasy(e.Params, r))
	if !ok {
		writeErr(w, http.StatusNotFound, noWildlife)
		return
	}
	q := r.URL.Query()
	list := func(from []*wildlife.Species) []wildlife.Species {
		out := make([]wildlife.Species, len(from))
		for i, sp := range from {
			out[i] = *sp
		}
		return out
	}
	lairs := func(from []*wildlife.Lair) []wildlife.Lair {
		out := make([]wildlife.Lair, len(from))
		for i, l := range from {
			out[i] = *l
		}
		return out
	}
	w.Header().Set("Cache-Control", immutable)
	switch {
	case q.Get("country") != "":
		id, err := strconv.Atoi(q.Get("country"))
		if err != nil || id < 1 || id > 254 {
			w.Header().Del("Cache-Control")
			writeErr(w, http.StatusBadRequest, "country must be a country's id")
			return
		}
		gone := []wildlife.Species{}
		for i := range b.Species {
			for _, from := range b.Species[i].GoneFrom {
				if from == id {
					gone = append(gone, b.Species[i])
				}
			}
		}
		writeJSON(w, WildlifeAt{Country: id, Species: list(b.Of(id)), Stock: list(b.StockOf(id)), Gone: gone, Lairs: lairs(b.LairsOf(id))})
	case q.Get("lon") != "" || q.Get("lat") != "":
		lon, errLon := strconv.ParseFloat(q.Get("lon"), 64)
		lat, errLat := strconv.ParseFloat(q.Get("lat"), 64)
		if errLon != nil || errLat != nil || math.IsNaN(lon) || math.IsNaN(lat) || math.Abs(lat) > 90 || math.Abs(lon) > 360 {
			w.Header().Del("Cache-Control")
			writeErr(w, http.StatusBadRequest, "lon and lat must be degrees")
			return
		}
		g := grid.Get(b.Level)
		cell := g.Nearest(geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180))
		clon, clat := geo.LonLat(g.Pos[cell])
		clon, clat = math.Round(clon*180/math.Pi*1000)/1000, math.Round(clat*180/math.Pi*1000)/1000
		writeJSON(w, WildlifeAt{Lon: &clon, Lat: &clat, Realm: b.RealmName(int(b.Realm[cell])), Habitat: wildlife.Habitats[b.Habitat[cell]].Key, Species: list(b.At(cell)),
			Stock: list(b.StockAt(cell, b.Habitat[cell])), Gone: list(b.Gone(cell)), Lairs: lairs(b.LairsNear(g.Pos[cell], lairReachKm/e.Params.RadiusKm()))})
	default:
		writeJSON(w, Wildlife{Realms: b.Realms, Habitats: wildlife.Habitats[1:], Species: b.Species, Stock: b.Stock, Lairs: b.Lairs})
	}
}

// wildlifeLayer draws the realms as a layer of categories, the ids those
// of the bestiary's realms: GET /api/stages/{key}/wildlife/layer?size=.
func (s *Server) wildlifeLayer(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	size := 1024
	if q := r.URL.Query().Get("size"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !layerSizes[n] {
			writeErr(w, http.StatusBadRequest, "size must be 256, 512, 1024, 2048, 4096 or 8192")
			return
		}
		size = n
	}
	b, key, ok := s.wildlifeOf(withFantasy(e.Params, r))
	if !ok {
		writeErr(w, http.StatusNotFound, noWildlife)
		return
	}
	name := "wildlife/realm@" + strconv.Itoa(size)
	send := func(png []byte) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", immutable)
		w.Header().Set("Content-Length", strconv.Itoa(len(png)))
		w.Write(png)
	}
	if png, ok := s.runner.Cache().Layer(key, name); ok {
		send(png)
		return
	}
	v, err, _ := s.render.Do(key+"/"+name, func() (any, error) {
		png, err := render.Category(b.Level, b.Realm, size)
		if err == nil {
			s.runner.Cache().PutLayer(key, name, png)
		}
		return png, err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	send(v.([]byte))
}

// Peoples is what manner of people each culture of a world is.
type Peoples struct {
	// Races are the races the world has, the humans first, and Peoples its
	// cultures in their order, each with the key of its race.
	Races   []folk.Race `json:"races"`
	Peoples []folk.Folk `json:"peoples"`
	// Countries is the races of each country's people, a row to a country:
	// the land of a people does not end at a border, so many are mixed.
	Countries []folk.CountryMix `json:"countries"`
}

// peoples answers the races of a world's cultures: GET
// /api/stages/{key}/peoples. ?races=0 answers a world of humans.
func (s *Server) peoples(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	p := withFantasy(e.Params, r)
	b, key, ok := s.wildlifeOf(p)
	if !ok {
		writeErr(w, http.StatusNotFound, noWildlife)
		return
	}
	var co *world.Countries
	if ce, found := s.runner.Cache().Get(key); found {
		co, _ = ce.Out.(*world.Countries)
	}
	if co == nil {
		writeErr(w, http.StatusNotFound, noWildlife)
		return
	}
	w.Header().Set("Cache-Control", immutable)
	kin := peoplesFrom(p, co, b)
	out := peoplesOf(kin)
	out.Countries = folk.Mix(co, kin)
	writeJSON(w, out)
}

// peoplesOf lists the races a world's cultures are of beside the cultures.
func peoplesOf(kin []folk.Folk) Peoples {
	out := Peoples{Races: []folk.Race{}, Peoples: kin, Countries: []folk.CountryMix{}}
	if out.Peoples == nil {
		out.Peoples = []folk.Folk{}
	}
	for _, race := range folk.Races() {
		for _, f := range kin {
			if f.Race == race.Key {
				out.Races = append(out.Races, race)
				break
			}
		}
	}
	return out
}

// addPeoples writes the races into the book: with each country what its
// people are, and a chapter of the races and the cultures of each. A world
// of humans alone is left as it is.
func addPeoples(g *export.Gazetteer, co *world.Countries, kin []folk.Folk) {
	all := peoplesOf(kin)
	if len(all.Races) < 2 {
		return
	}
	raceOf := map[int]folk.Race{}
	for _, f := range kin {
		if race, ok := folk.RaceOf(f.Race); ok {
			raceOf[f.Culture] = race
		}
	}
	byName := map[string]world.CountryInfo{}
	for _, c := range co.Table {
		byName[c.Name] = c
	}
	mix := folk.Mix(co, kin)
	for i := range g.Countries {
		if c, ok := byName[g.Countries[i].Name]; ok {
			if m := mix[c.ID-1]; m.Mixed() {
				// A country of several peoples: each with its share.
				var parts []string
				for _, s := range m.Races {
					if race, ok := folk.RaceOf(s.Race); ok && s.Pct >= 5 {
						parts = append(parts, fmt.Sprintf("%s (%.0f%%)", race.Plural, s.Pct))
					}
				}
				if len(parts) > 1 {
					line := listOf(parts)
					g.Countries[i].More = append(g.Countries[i].More, [2]string{"Race", strings.ToUpper(line[:1]) + line[1:]})
					continue
				}
			}
			if race, ok := raceOf[c.Culture]; ok {
				g.Countries[i].More = append(g.Countries[i].More, [2]string{"Race", race.Title()})
			}
		}
	}
	var names []string
	for _, race := range all.Races {
		names = append(names, race.Plural)
	}
	s := export.GazSection{Title: "Peoples",
		Intro: fmt.Sprintf("%s live in this world: %s. A people keeps to the country that suits it, and a culture that branched from another is often of its kind.",
			strings.ToUpper(countOf(len(all.Races), "race", "races")[:1])+countOf(len(all.Races), "race", "races")[1:], listOf(names))}
	for _, race := range all.Races {
		var of []string
		for _, f := range kin {
			if f.Race == race.Key && f.Culture >= 1 && f.Culture <= len(co.Cultures) {
				of = append(of, fmt.Sprintf("the %s (%s)", f.Name, export.People(co.Cultures[f.Culture-1].Speakers)))
			}
		}
		s.Lines = append(s.Lines, race.Title()+": "+race.Line()+" Of them are "+listOf(of)+".")
	}
	g.Sections = append(g.Sections, s)
}

// addWildlife writes the beasts and plants into the book: with each
// country the kinds that range widest in it, and a chapter of them all,
// realm by realm. The monsters have lines and a chapter of their own.
func addWildlife(g *export.Gazetteer, co *world.Countries, b *wildlife.Bestiary) {
	ids := map[string]int{}
	names := map[int]string{}
	for _, c := range co.Table {
		ids[c.Name] = c.ID
		names[c.ID] = c.Name
	}
	for i := range g.Countries {
		var beasts, plants, monsters []string
		for _, sp := range b.Of(ids[g.Countries[i].Name]) {
			switch {
			case sp.Monster:
				if len(monsters) < 3 {
					monsters = append(monsters, "the "+sp.Called())
				}
			case sp.Plant && len(plants) < 3:
				plants = append(plants, "the "+sp.Called())
			case !sp.Plant && len(beasts) < 4:
				beasts = append(beasts, "the "+sp.Called())
			}
		}
		if len(beasts) > 0 {
			g.Countries[i].More = append(g.Countries[i].More, [2]string{"Beasts", listOf(beasts)})
		}
		if len(plants) > 0 {
			g.Countries[i].More = append(g.Countries[i].More, [2]string{"Plants", listOf(plants)})
		}
		if len(monsters) > 0 {
			g.Countries[i].More = append(g.Countries[i].More, [2]string{"Monsters", listOf(monsters)})
		}
		id := ids[g.Countries[i].Name]
		var kept, gone, lairs []string
		for _, sp := range b.StockOf(id) {
			kept = append(kept, sp.Called())
		}
		for k := range b.Species {
			for _, from := range b.Species[k].GoneFrom {
				if from == id && len(gone) < 4 {
					gone = append(gone, "the "+b.Species[k].Called())
				}
			}
		}
		for _, l := range b.LairsOf(id) {
			lairs = append(lairs, l.Title)
		}
		if len(kept) > 0 {
			g.Countries[i].More = append(g.Countries[i].More, [2]string{"Herds and crops", listOf(kept)})
		}
		if len(gone) > 0 {
			g.Countries[i].More = append(g.Countries[i].More, [2]string{"Hunted out", listOf(gone)})
		}
		if len(lairs) > 0 {
			g.Countries[i].More = append(g.Countries[i].More, [2]string{"Lairs", listOf(lairs)})
		}
	}
	if len(b.Stock) > 0 {
		people := func(id int) string {
			if id >= 1 && id <= len(co.Cultures) {
				return co.Cultures[id-1].Name
			}
			return ""
		}
		s := export.GazSection{Title: "Herds and crops",
			Intro: fmt.Sprintf("%s that people keep and sow. Each was first tamed in the homeland of a family of languages, on the ground that suits it, and went along as the family's peoples branched and moved: a people keeps what its forebears kept, under the old name, wherever its new land allows.",
				strings.ToUpper(countOf(len(b.Stock), "herd and crop", "herds and crops")[:1])+countOf(len(b.Stock), "herd and crop", "herds and crops")[1:])}
		for k := range b.Stock {
			s.Lines = append(s.Lines, b.Stock[k].Title()+": "+b.Stock[k].StockLine(people))
		}
		g.Sections = append(g.Sections, s)
	}
	natural := 0
	for i := range b.Species {
		if !b.Species[i].Monster {
			natural++
		}
	}
	if natural == 0 {
		return
	}
	land := 0
	for _, r := range b.Realms {
		if !r.Sea {
			land++
		}
	}
	s := export.GazSection{Title: "Beasts and plants",
		Intro: fmt.Sprintf("%d kinds of beast and plant. The land is %s, each with kinds of its own for every sort of country it holds, and the seas north and south of the equator are two more. A kind goes by the name the people who live among it give it.",
			natural, countOf(land, "realm", "realms"))}
	realm := 0
	for i := range b.Species {
		sp := &b.Species[i]
		if sp.Monster {
			continue
		}
		if r := sp.Realms[0]; r != realm {
			realm = r
			rl := b.Realms[r-1]
			line := fmt.Sprintf("%s: %s", strings.ToUpper(rl.Name[:1])+rl.Name[1:], countOf(rl.Species, "kind", "kinds"))
			var in []string
			for _, id := range rl.Countries {
				if n := names[id]; n != "" && len(in) < 4 {
					in = append(in, n)
				}
			}
			if len(in) > 0 {
				line += ", in the lands of " + listOf(in)
			}
			s.Lines = append(s.Lines, line)
		}
		s.Lines = append(s.Lines, sp.Title()+": "+sp.Line(b.RealmName))
	}
	g.Sections = append(g.Sections, s)
	if natural == len(b.Species) {
		return
	}
	m := export.GazSection{Title: "Monsters",
		Intro: fmt.Sprintf("%s out of the tales, and beasts grown past all reason. Each keeps to its own kind of country, and goes by the name the people who live in fear of it give it.",
			strings.ToUpper(countOf(len(b.Species)-natural, "thing", "things")[:1])+countOf(len(b.Species)-natural, "thing", "things")[1:])}
	for i := range b.Species {
		if sp := &b.Species[i]; sp.Monster {
			line := sp.Title() + ": " + sp.Line(b.RealmName)
			if told := sp.Told(); told != "" {
				line += " It is said: " + strings.ToLower(told[:1]) + told[1:] + "."
			}
			m.Lines = append(m.Lines, line)
		}
	}
	g.Sections = append(g.Sections, m)
	if len(b.Lairs) > 0 {
		l := export.GazSection{Title: "Lairs",
			Intro: fmt.Sprintf("%s where the worst of the monsters keep themselves, each with what is told of it. Some lie in towns the history left empty.",
				strings.ToUpper(countOf(len(b.Lairs), "lair", "lairs")[:1])+countOf(len(b.Lairs), "lair", "lairs")[1:])}
		for _, lair := range b.Lairs {
			where := "in the wild"
			if n := names[lair.Country]; n != "" {
				where = "in " + n
			}
			at := fmt.Sprintf("%.1f° %s, %.1f° %s", math.Abs(lair.Lat), map[bool]string{true: "S", false: "N"}[lair.Lat < 0], math.Abs(lair.Lon), map[bool]string{true: "W", false: "E"}[lair.Lon < 0])
			l.Lines = append(l.Lines, fmt.Sprintf("%s (%s), %s, %s: %s", strings.ToUpper(lair.Title[:1])+lair.Title[1:], lair.Called, where, at, lair.Tale))
		}
		g.Sections = append(g.Sections, l)
	}
}
