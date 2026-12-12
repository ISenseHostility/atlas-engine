package api

import (
	"net/http"
	"strconv"
	"strings"
	"sync"

	"planet/internal/export"
	"planet/internal/folk"
	"planet/internal/lore"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// The lore of a world: what its past came of, and what its peoples know,
// believe and build. Like the beasts it is no stage: it is read off the
// history, the faiths, the chronicle and the trade when it is first asked
// for, and the last few are kept.

// lores keeps the last few worlds' lore, by the keys of what it was read
// from.
type lores struct {
	mu    sync.Mutex
	byKey map[string]*lore.Lore
	order []string
}

// loresKept is how many worlds' lore is kept at once.
const loresKept = 4

func (c *lores) get(key string) *lore.Lore {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byKey[key]
}

func (c *lores) put(key string, v *lore.Lore) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byKey == nil {
		c.byKey = map[string]*lore.Lore{}
	}
	if _, ok := c.byKey[key]; !ok {
		c.order = append(c.order, key)
		for len(c.order) > loresKept {
			delete(c.byKey, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.byKey[key] = v
}

// loreStages are the stages the lore is the richer for, after the two it
// cannot do without.
var loreStages = []string{"faiths", "chronicle", "trade", "climate", "biomes"}

// loreFrom reads a world's lore from its outputs; nil when its countries
// or its history are missing.
func loreFrom(p pipeline.Params, need func(stage string) pipeline.Output) *lore.Lore {
	co, _ := need("countries").(*world.Countries)
	hi, _ := need("history").(*world.History)
	if co == nil || hi == nil {
		return nil
	}
	in := lore.Input{Seed: p.MasterSeed(), Countries: co, History: hi}
	in.Faiths, _ = need("faiths").(*world.Faiths)
	in.Chronicle, _ = need("chronicle").(*world.Chronicle)
	in.Trade, _ = need("trade").(*world.Trade)
	in.Climate, _ = need("climate").(*world.Climate)
	in.Biomes, _ = need("biomes").(*world.Biomes)
	if b := wildlifeFrom(p, need); b != nil {
		in.Bestiary = b
		in.Peoples = peoplesFrom(p, co, b)
	} else {
		in.Peoples = folk.Humans(co)
	}
	return lore.Build(in)
}

// toldOf is the lore of a world, from what the cache holds of it; false
// while the world has no history yet.
func (s *Server) toldOf(p pipeline.Params) (*lore.Lore, bool) {
	keys := s.runner.Pipeline().Keys(p)
	kept := keys["history"]
	for _, stage := range loreStages {
		if _, there := s.runner.Cache().Get(keys[stage]); there {
			kept += "/" + keys[stage]
		}
	}
	kept += "/m" + strconv.Itoa(p.Monsters) + "/r" + strconv.Itoa(p.FantasyRaces) + "/x" + strconv.FormatFloat(p.SpeciesRichness, 'g', -1, 64) + "/s" + strconv.FormatFloat(p.StrangeLife, 'g', -1, 64)
	if l := s.told.get(kept); l != nil {
		return l, true
	}
	v, _, _ := s.render.Do("lore/"+kept, func() (any, error) {
		l := loreFrom(p, func(stage string) pipeline.Output {
			if e, found := s.runner.Cache().Get(keys[stage]); found {
				return e.Out
			}
			return nil
		})
		if l != nil {
			s.told.put(kept, l)
		}
		return l, nil
	})
	l, _ := v.(*lore.Lore)
	return l, l != nil
}

// LoreIndex lists the chapters of a world's lore.
type LoreIndex struct {
	Chapters []LoreChapter `json:"chapters"`
	Stats    lore.Stats    `json:"stats"`
}

// LoreChapter is a chapter as the index lists it.
type LoreChapter struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Intro   string `json:"intro"`
	Entries int    `json:"entries"`
}

// LoreOf is what the lore says of one country.
type LoreOf struct {
	Country  int            `json:"country"`
	Name     string         `json:"name"`
	Sections []lore.Section `json:"sections"`
}

const noLore = "the lore is read off the history of a world; generate the world as far as its history first"

// loreIndex answers the lore of a world: GET /api/stages/{key}/lore lists its
// chapters, and with ?country= says what it tells of one country.
func (s *Server) loreIndex(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	l, ok := s.toldOf(withFantasy(e.Params, r))
	if !ok {
		writeErr(w, http.StatusNotFound, noLore)
		return
	}
	if q := r.URL.Query().Get("country"); q != "" {
		id, err := strconv.Atoi(q)
		sections := l.Country(id)
		if err != nil || sections == nil {
			writeErr(w, http.StatusBadRequest, "country must be a country's id")
			return
		}
		w.Header().Set("Cache-Control", immutable)
		writeJSON(w, LoreOf{Country: id, Name: l.CountryName(id), Sections: sections})
		return
	}
	out := LoreIndex{Chapters: []LoreChapter{}, Stats: l.Stats}
	for _, c := range l.Chapters() {
		out.Chapters = append(out.Chapters, LoreChapter{Key: c.Key, Title: c.Title, Intro: c.Intro, Entries: len(c.Entries)})
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, out)
}

// loreChapter answers one chapter of the lore: GET
// /api/stages/{key}/lore/{chapter}. The chapter "data" is the whole lore as
// it is kept, for whoever wants more than the words.
func (s *Server) loreChapter(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	l, ok := s.toldOf(withFantasy(e.Params, r))
	if !ok {
		writeErr(w, http.StatusNotFound, noLore)
		return
	}
	key := r.PathValue("chapter")
	if key == "data" {
		w.Header().Set("Cache-Control", immutable)
		writeJSON(w, l)
		return
	}
	c, ok := l.Chapter(key)
	if !ok {
		var keys []string
		for _, c := range l.Chapters() {
			keys = append(keys, c.Key)
		}
		writeErr(w, http.StatusNotFound, "the lore has no chapter "+strconv.Quote(key)+"; it has "+strings.Join(keys, ", ")+" and data")
		return
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, c)
}

// addLore writes the lore into the book: with each country what the lore
// says of it, and a chapter for each of the lore's own.
func addLore(g *export.Gazetteer, co *world.Countries, l *lore.Lore) {
	if l == nil {
		return
	}
	ids := map[string]int{}
	for _, c := range co.Table {
		ids[c.Name] = c.ID
	}
	for i := range g.Countries {
		for _, s := range l.Country(ids[g.Countries[i].Name]) {
			g.Countries[i].More = append(g.Countries[i].More, s.Facts...)
			if len(s.Lines) > 0 {
				g.Countries[i].More = append(g.Countries[i].More, [2]string{s.Title, strings.Join(s.Lines, " ")})
			}
		}
	}
	for _, c := range l.Chapters() {
		s := export.GazSection{Title: c.Title, Intro: c.Intro}
		for _, e := range c.Entries {
			line := e.Title
			if e.Sub != "" {
				line += " (" + e.Sub + ")"
			}
			var rest []string
			for _, f := range e.Facts {
				rest = append(rest, f[0]+": "+strings.TrimSuffix(f[1], ".")+".")
			}
			rest = append(rest, e.Lines...)
			s.Lines = append(s.Lines, line+": "+strings.Join(rest, " "))
		}
		g.Sections = append(g.Sections, s)
	}
}
