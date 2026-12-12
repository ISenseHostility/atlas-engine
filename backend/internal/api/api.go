// Package api is the HTTP and WebSocket surface. It is stateless apart from
// the cache: every URL that returns data is addressed by a stage key, so
// responses can be cached forever.
package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/sync/singleflight"

	"planet/internal/export"
	"planet/internal/grid"
	"planet/internal/heraldry"
	"planet/internal/koppen"
	"planet/internal/pipeline"
	"planet/internal/planetfile"
	"planet/internal/render"
	"planet/internal/script"
	"planet/internal/stages"
	"planet/internal/stages/biomes"
	"planet/internal/stages/climate"
	"planet/internal/stages/countries"
	"planet/internal/stages/habitability"
	"planet/internal/stages/sealevel"
	"planet/internal/travel"
	"planet/internal/world"
)

const immutable = "public, max-age=31536000, immutable"

// layerSizes are the texture widths a client may ask for. Each distinct size
// costs a pixel-lookup table, so the set is fixed.
var layerSizes = map[int]bool{256: true, 512: true, 1024: true, 2048: true, 4096: true, 8192: true}

type Server struct {
	runner *pipeline.Runner
	static fs.FS
	log    *log.Logger
	render singleflight.Group

	importing chan struct{}
	// A .world file is written one at a time too.
	worlds chan struct{}
	// Link pictures are drawn one world at a time, with a short line behind it.
	picturing chan struct{}
	pictures  atomic.Int32
	// The seed explorer looks at one world at a time.
	exploring chan struct{}
	// The regional zoom's last few regions.
	regions *regions
	// The beasts and plants of the last few worlds, and their lore.
	beasts bestiaries
	told   lores

	// MaxUpload caps the size of an imported file in bytes.
	MaxUpload int64
	// PublicURL is where the site is reached from outside, such as
	// "https://planet.example.org". A link's picture needs an absolute
	// address; when this is empty it is taken from each request.
	PublicURL string
	// PictureTimeout is the longest a world may take to generate for a
	// link's picture. What it finishes in that time stays cached.
	PictureTimeout time.Duration
	// OriginPatterns lists extra origins allowed to open the WebSocket
	// (same-origin is always allowed).
	OriginPatterns []string
}

// New builds the server. static may be nil (API only).
func New(runner *pipeline.Runner, static fs.FS, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &Server{runner: runner, static: static, log: logger, MaxUpload: 100 << 20, importing: make(chan struct{}, 1), worlds: make(chan struct{}, 1),
		picturing: make(chan struct{}, 1), exploring: make(chan struct{}, 1), PictureTimeout: time.Minute, regions: newRegions()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/schema", s.schema)
	mux.HandleFunc("GET /api/biomes/default", s.biomeTable)
	mux.HandleFunc("GET /api/habitability/default", s.habitabilityConfig)
	mux.HandleFunc("POST /api/plan", s.plan)
	mux.HandleFunc("POST /api/jobs", s.startJob)
	mux.HandleFunc("GET /api/jobs/{id}/events", s.events)
	mux.HandleFunc("DELETE /api/jobs/{id}", s.cancelJob)
	mux.HandleFunc("GET /api/stages/{key}/manifest", s.manifest)
	mux.HandleFunc("GET /api/stages/{key}/layers/{layer}", s.layer)
	mux.HandleFunc("GET /api/stages/{key}/frames/{n}", s.frame)
	mux.HandleFunc("GET /api/stages/{key}/rivers", s.rivers)
	mux.HandleFunc("GET /api/stages/{key}/roads", s.roads)
	mux.HandleFunc("GET /api/stages/{key}/route", s.route)
	mux.HandleFunc("GET /api/stages/{key}/profile", s.profile)
	mux.HandleFunc("GET /api/stages/{key}/climate", s.climate)
	mux.HandleFunc("GET /api/stages/{key}/weather", s.weather)
	mux.HandleFunc("GET /api/stages/{key}/weather/layer", s.weatherLayer)
	mux.HandleFunc("GET /api/stages/{key}/wildlife", s.wildlife)
	mux.HandleFunc("GET /api/stages/{key}/wildlife/layer", s.wildlifeLayer)
	mux.HandleFunc("GET /api/stages/{key}/peoples", s.peoples)
	mux.HandleFunc("GET /api/stages/{key}/scripts", s.scripts)
	mux.HandleFunc("GET /api/stages/{key}/sky", s.sky)
	mux.HandleFunc("GET /api/stages/{key}/lore", s.loreIndex)
	mux.HandleFunc("GET /api/stages/{key}/lore/{chapter}", s.loreChapter)
	mux.HandleFunc("GET /api/stages/{key}/journey", s.journey)
	mux.HandleFunc("GET /api/stages/{key}/flags/{id}", s.flag)
	mux.HandleFunc("GET /api/stages/{key}/reigns", s.reigns)
	mux.HandleFunc("GET /api/preview.png", s.preview)
	mux.HandleFunc("POST /api/explore", s.explore)
	mux.HandleFunc("GET /api/export", s.export)
	mux.HandleFunc("GET /api/export/heightmap", s.exportHeightmap)
	mux.HandleFunc("GET /api/export/picture", s.exportPicture)
	mux.HandleFunc("GET /api/export/vector", s.exportVector)
	mux.HandleFunc("GET /api/export/atlas", s.exportAtlas)
	mux.HandleFunc("GET /api/export/gazetteer", s.exportGazetteer)
	mux.HandleFunc("GET /api/export/site", s.exportSite)
	mux.HandleFunc("GET /api/export/tiles", s.exportTiles)
	mux.HandleFunc("POST /api/import", s.importFile)
	mux.HandleFunc("POST /api/regions", s.startRegion)
	mux.HandleFunc("GET /api/regions/{id}", s.regionSummary)
	mux.HandleFunc("GET /api/regions/{id}/layers/{layer}", s.regionLayer)
	mux.HandleFunc("GET /api/regions/{id}/probe", s.regionProbe)
	mux.HandleFunc("GET /api/regions/{id}/heightmap", s.regionHeightmap)
	mux.HandleFunc("GET /api/regions/{id}/surface", s.regionSurface)
	mux.HandleFunc("GET /api/regions/{id}/atlas", s.regionAtlas)
	mux.HandleFunc("GET /api/regions/{id}/towns/{n}/plan", s.regionTownPlan)
	mux.HandleFunc("GET /api/regions/{id}/hexkey", s.regionHexKey)
	mux.HandleFunc("GET /api/regions/{id}/lairs", s.regionLairs)
	mux.HandleFunc("GET /api/export/hexkey", s.exportHexKey)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "no such endpoint") })
	if s.static != nil {
		files := http.FileServerFS(s.static)
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			// The page itself is filled in with what a link to it should show.
			if r.URL.Path == "/" || r.URL.Path == "/index.html" {
				s.index(w, r)
				return
			}
			files.ServeHTTP(w, r)
		})
	}
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// readParams decodes a recipe from a request body over the defaults, clamps
// it, and checks a custom biome table up front.
func readParams(w http.ResponseWriter, r *http.Request) (pipeline.Params, string, bool) {
	body := struct {
		pipeline.Params
		Through string `json:"through"`
	}{Params: pipeline.Defaults()}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "the request body is not valid JSON: "+err.Error())
		return pipeline.Params{}, "", false
	}
	p := pipeline.Normalize(body.Params)
	if len(p.BiomeTable) > 0 {
		if _, err := biomes.ParseTable(p.BiomeTable); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return pipeline.Params{}, "", false
		}
	}
	return p, body.Through, true
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"params":   pipeline.Schema(),
		"defaults": pipeline.Defaults(),
		"presets":  pipeline.Presets(),
		"stages":   s.runner.Pipeline().Order(),
		"final":    stages.Final,
		"engine":   planetfile.EngineVersion,
		"arch":     runtime.GOARCH,
	})
}

func (s *Server) biomeTable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(biomes.DefaultTable())
}

func (s *Server) habitabilityConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(habitability.DefaultConfig())
}

func (s *Server) plan(w http.ResponseWriter, r *http.Request) {
	p, _, ok := readParams(w, r)
	if !ok {
		return
	}
	writeJSON(w, s.runner.Plan(p))
}

func (s *Server) startJob(w http.ResponseWriter, r *http.Request) {
	p, through, ok := readParams(w, r)
	if !ok {
		return
	}
	if through == "" {
		through = stages.Final
	}
	job, err := s.runner.Start(p, through)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"jobId": job.ID, "keys": job.Keys, "params": p, "through": through})
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	if !s.runner.Cancel(r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "no such job")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// events streams a job's progress: everything so far, then live.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	job, ok := s.runner.Job(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "no such job")
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.OriginPatterns})
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := c.CloseRead(r.Context())
	history, ch, cancel := job.Subscribe()
	defer cancel()
	send := func(e pipeline.Event) bool {
		data, _ := json.Marshal(e)
		wctx, done := context.WithTimeout(ctx, 20*time.Second)
		defer done()
		return c.Write(wctx, websocket.MessageText, data) == nil
	}
	for _, e := range history {
		if !send(e) {
			return
		}
	}
	for {
		select {
		case e, open := <-ch:
			if !open {
				c.Close(websocket.StatusNormalClosure, "job ended")
				return
			}
			if !send(e) {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (s *Server) entry(w http.ResponseWriter, r *http.Request) (*pipeline.Entry, bool) {
	e, ok := s.runner.Cache().Get(r.PathValue("key"))
	if !ok {
		writeErr(w, http.StatusNotFound, "this stage is not in the cache; generate it first")
	}
	return e, ok
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	m := map[string]any{"stage": e.Stage, "key": e.Key, "layers": render.Layers(e.Out),
		"normalExaggeration": render.NormalExaggeration, "radiusKm": e.Params.RadiusKm()}
	frames := func(level int, fr []*world.Frame) map[string]any {
		myr, sea := make([]float64, len(fr)), make([]float32, len(fr))
		for i, f := range fr {
			myr[i], sea[i] = f.Myr, f.SeaLevel
		}
		return map[string]any{"count": len(fr), "width": render.FrameWidth, "myr": myr, "seaLevel": sea,
			"layers": []string{"elevation", "plate", "crust"}}
	}
	switch o := e.Out.(type) {
	case *world.Supercontinent:
		m["level"], m["stats"] = o.Level, map[string]any{"continentalPct": 100 * o.Fraction}
	case *world.Plates:
		m["level"], m["plates"] = o.Level, o.Table
	case *world.Drift:
		m["level"], m["plates"], m["stats"], m["seaLevel"] = o.Level, o.Table, o.Stats, o.SeaLevel
		m["frames"] = frames(o.Level, o.Frames)
	case *world.Surface:
		m["level"] = o.Level
		if o.Shape != nil {
			m["stats"] = o.Shape
		}
	case *world.SeaLevel:
		m["level"], m["seaLevel"], m["stats"] = o.Level, o.SeaLevel, map[string]any{"landPct": 100 * o.LandFrac}
	case *world.Climate:
		m["level"], m["stats"], m["koppen"] = o.Level, o.Stats, koppen.Classes
		// 12 on the final pass, whose layers then include every month; 0 before erosion.
		m["months"] = len(o.TempMonth)
	case *world.Erosion:
		m["level"], m["seaLevel"], m["stats"] = o.Level, o.SeaLevel, map[string]any{"landPct": 100 * o.LandFrac, "iceSeaDropM": o.IceDropM}
	case *world.Hydrology:
		m["level"], m["stats"] = o.Level, o.Stats
	case *world.Biomes:
		share := map[string]float64{}
		for _, b := range o.Table {
			if o.Share[b.ID] > 0 {
				share[b.Name] = math.Round(o.Share[b.ID]*10000) / 100
			}
		}
		m["level"], m["biomes"], m["stats"] = o.Level, o.Table, map[string]any{"sharePct": share}
	case *world.Habitability:
		m["level"], m["stats"] = o.Level, o.Stats
	case *world.Resources:
		m["level"], m["stats"], m["resources"] = o.Level, o.Stats, world.ResourceTable
	case *world.Faiths:
		m["level"], m["stats"] = o.Level, o.Stats
		m["faiths"] = map[string]any{"faiths": o.Faiths, "steps": o.Steps, "countries": o.Countries}
	case *world.Chronicle:
		m["level"], m["stats"] = o.Level, o.Stats
		m["chronicle"] = map[string]any{"lineage": o.Lineage, "towns": o.Towns, "disasters": o.Disasters, "ruins": o.Ruins,
			"holy": o.Holy, "routes": o.Routes, "months": o.Months, "tides": o.Tides, "diplomacy": o.Diplomacy, "tongues": o.Tongues}
	case *world.Trade:
		m["level"], m["stats"], m["trade"], m["goods"] = o.Level, o.Stats, o, world.TradeGoods
	case *world.Nature:
		m["level"], m["stats"], m["hazards"], m["ecosystems"] = o.Level, o.Stats, world.HazardTable, world.EcoTable
		m["calendar"] = o.Calendar
	case *world.Countries:
		m["level"], m["countries"], m["stats"] = o.Level, o.Table, o.Stats
		m["cities"] = o.Cities
		m["features"] = o.Features
		if o.Features == nil {
			m["features"] = []world.Feature{}
		}
		m["cultures"], m["sights"] = o.Cultures, o.Sights
		if o.Cultures == nil {
			m["cultures"] = []world.CultureInfo{}
		}
		if o.Sights == nil {
			m["sights"] = []world.Sight{}
		}
		// The language families, and each culture's words by culture id - 1.
		m["families"] = o.Families
		if o.Families == nil {
			m["families"] = []world.FamilyInfo{}
		}
		glossaries := make([][]world.Word, len(o.Cultures))
		for k := range glossaries {
			glossaries[k] = []world.Word{}
			if k < len(o.Languages) && o.Languages[k].Words != nil {
				glossaries[k] = o.Languages[k].Words
			}
		}
		m["glossaries"] = glossaries
		m["ports"], m["deposits"] = o.Ports, o.Deposits
		if o.Ports == nil {
			m["ports"] = []world.Port{}
		}
		if o.Deposits == nil {
			m["deposits"] = []world.Deposit{}
		}
	case *world.History:
		m["level"], m["stats"] = o.Level, o.Stats
		lost := o.Lost
		if lost == nil {
			lost = []world.LostTown{}
		}
		marches := o.Marches
		if marches == nil {
			marches = []world.March{}
		}
		m["history"] = map[string]any{"stepYears": o.StepYears, "provinces": o.Provinces, "polities": o.Polities, "eras": o.Eras, "lost": lost, "marches": marches}
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, m)
}

func writePNG(w http.ResponseWriter, png []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", immutable)
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	w.Write(png)
}

func (s *Server) layer(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	layer := r.PathValue("layer")
	known := false
	for _, l := range render.Layers(e.Out) {
		known = known || l.Name == layer
	}
	if !known {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("stage %s has no layer %q", e.Stage, layer))
		return
	}
	size := 2048
	if q := r.URL.Query().Get("size"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !layerSizes[n] {
			writeErr(w, http.StatusBadRequest, "size must be 256, 512, 1024, 2048, 4096 or 8192")
			return
		}
		size = n
	}
	// picture=1 asks for the layer in colours, to be looked at as it is; the
	// layer itself is data the page shades, and looks like nothing on its own.
	picture := r.URL.Query().Get("picture") == "1"
	name := fmt.Sprintf("%s@%d", layer, size)
	if picture {
		name = "picture:" + name
	}
	if png, ok := s.runner.Cache().Layer(e.Key, name); ok {
		writePNG(w, png)
		return
	}
	v, err, _ := s.render.Do(e.Key+"/"+name, func() (any, error) {
		var png []byte
		var err error
		if picture {
			png, err = render.DebugPNG(e.Out, e.Params.RadiusKm(), layer, size, s.seaAt(e))
		} else {
			png, err = render.Render(e.Out, e.Params.RadiusKm(), layer, size)
		}
		if err == nil {
			s.runner.Cache().PutLayer(e.Key, name, png)
		}
		return png, err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writePNG(w, v.([]byte))
}

// seaAt is the sea level a stage's ground is drawn against: that of the last
// stage up to it, in run order, that fitted one and is still cached; 0 before
// any did.
func (s *Server) seaAt(e *pipeline.Entry) float32 {
	keys := s.runner.Pipeline().Keys(e.Params)
	sea := float32(0)
	for _, stage := range s.runner.Pipeline().Order() {
		if c, ok := s.runner.Cache().Get(keys[stage]); ok {
			switch o := c.Out.(type) {
			case *world.Drift:
				sea = o.SeaLevel
			case *world.SeaLevel:
				sea = o.SeaLevel
			case *world.Erosion:
				sea = o.SeaLevel
			}
		}
		if stage == e.Stage {
			break
		}
	}
	return sea
}

func levelOf(cells int) int {
	for l := 0; l <= grid.MaxLevel; l++ {
		if grid.CellCount(l) == cells {
			return l
		}
	}
	return -1
}

// frame serves one drift snapshot. While the drift is still running the
// frames come from the runner's live store; afterwards from the cache.
func (s *Server) frame(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 {
		writeErr(w, http.StatusBadRequest, "frame index must be a non-negative integer")
		return
	}
	layer := r.URL.Query().Get("layer")
	if layer == "" {
		layer = "elevation"
	}
	var fr *world.Frame
	cached := false
	if e, ok := s.runner.Cache().Get(key); ok {
		if d, ok := e.Out.(*world.Drift); ok && n < len(d.Frames) {
			fr, cached = d.Frames[n], true
		}
	} else if f, ok := s.runner.LiveFrame(key, n); ok {
		fr, _ = f.(*world.Frame)
	}
	if fr == nil {
		writeErr(w, http.StatusNotFound, "no such frame")
		return
	}
	name := fmt.Sprintf("frame/%d/%s", n, layer)
	if cached {
		if png, ok := s.runner.Cache().Layer(key, name); ok {
			writePNG(w, png)
			return
		}
	}
	png, err := render.RenderFrame(fr, levelOf(len(fr.Elevation)), layer, render.FrameWidth)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if cached {
		s.runner.Cache().PutLayer(key, name, png)
	}
	writePNG(w, png)
}

func (s *Server) rivers(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	h, ok := e.Out.(*world.Hydrology)
	if !ok {
		writeErr(w, http.StatusNotFound, "rivers come from the hydrology stage")
		return
	}
	rivers := h.Rivers
	if rivers == nil {
		rivers = []world.River{}
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, map[string]any{"rivers": rivers})
}

// roads serves the road network and the sea lanes of a finished world.
func (s *Server) roads(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	c, ok := e.Out.(*world.Countries)
	if !ok {
		writeErr(w, http.StatusNotFound, "roads come from the countries stage")
		return
	}
	roads, lanes := c.Roads, c.Lanes
	if roads == nil {
		roads = []world.Road{}
	}
	if lanes == nil {
		lanes = []world.Road{}
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, map[string]any{"roads": roads, "lanes": lanes})
}

// route finds the way by road and sea between two towns of a finished world.
// Towns are numbered as the manifest lists them: the capitals, then the cities.
func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	c, ok := e.Out.(*world.Countries)
	if !ok {
		writeErr(w, http.StatusNotFound, "routes come from the countries stage")
		return
	}
	from, errFrom := strconv.Atoi(r.URL.Query().Get("from"))
	to, errTo := strconv.Atoi(r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil {
		writeErr(w, http.StatusBadRequest, "from and to must be town numbers")
		return
	}
	avoid, ok := avoidList(w, r)
	if !ok {
		return
	}
	found, err := countries.FindRouteAvoiding(c, from, to, avoid)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, found)
}

// avoidList reads the countries a way is to keep out of: avoid=3,17, by id.
// Nothing for no such argument.
func avoidList(w http.ResponseWriter, r *http.Request) ([]int, bool) {
	text := r.URL.Query().Get("avoid")
	if text == "" {
		return nil, true
	}
	var ids []int
	for _, part := range strings.Split(text, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || id < 1 || id > world.MaxCountries || len(ids) >= world.MaxCountries {
			writeErr(w, http.StatusBadRequest, "avoid must be country ids with commas between them")
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// profile answers a journey between two towns: the heights along the way,
// what it passes, and how many days it takes in each month. The key is the
// countries stage's; the terrain, the climate and the rest of what the
// journey is read from belong to the same world.
func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	e, ok := s.entry(w, r)
	if !ok {
		return
	}
	tw, from, to, ok := s.travelWorld(w, r, e)
	if !ok {
		return
	}
	found, err := travel.Between(tw, from, to)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, found)
}

// travelWorld gathers what a journey is read from, and the two towns of
// the request; it has answered the request itself when ok is false.
func (s *Server) travelWorld(w http.ResponseWriter, r *http.Request, e *pipeline.Entry) (tw travel.World, from, to int, ok bool) {
	c, isCountries := e.Out.(*world.Countries)
	if !isCountries {
		writeErr(w, http.StatusNotFound, "journeys come from the countries stage")
		return tw, 0, 0, false
	}
	from, errFrom := strconv.Atoi(r.URL.Query().Get("from"))
	to, errTo := strconv.Atoi(r.URL.Query().Get("to"))
	if errFrom != nil || errTo != nil {
		writeErr(w, http.StatusBadRequest, "from and to must be town numbers")
		return tw, 0, 0, false
	}
	// What the countries were drawn on is in the cache with them; the hazards may not be.
	keys := s.runner.Pipeline().Keys(e.Params)
	get := func(stage string) pipeline.Output {
		if hit, ok := s.runner.Cache().Get(keys[stage]); ok {
			return hit.Out
		}
		return nil
	}
	avoid, ok := avoidList(w, r)
	if !ok {
		return tw, 0, 0, false
	}
	tw = travel.World{Countries: c, RiverM3s: e.Params.RiverThreshold, Avoid: avoid}
	// How the countries stand to each other, where the chronicle is written.
	tw.Chronicle, _ = get("chronicle").(*world.Chronicle)
	tw.Erosion, _ = get("erosion").(*world.Erosion)
	tw.Climate, _ = get("climate").(*world.Climate)
	tw.Biomes, _ = get("biomes").(*world.Biomes)
	tw.Hydrology, _ = get("hydrology").(*world.Hydrology)
	tw.Nature, _ = get("nature").(*world.Nature)
	if tw.Erosion == nil {
		writeErr(w, http.StatusNotFound, "the terrain of this world is not in the cache any more; generate it again")
		return tw, 0, 0, false
	}
	return tw, from, to, true
}

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func fileStem(seed string) string {
	stem := strings.Trim(unsafeName.ReplaceAllString(seed, "-"), "-")
	if stem == "" {
		stem = "world"
	}
	if len(stem) > 40 {
		stem = stem[:40]
	}
	return stem
}

// export downloads the world a stage key belongs to: the full .planet save,
// the JSON recipe, or the .world file of everything generated.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	e, ok := s.runner.Cache().Get(q.Get("key"))
	if !ok {
		writeErr(w, http.StatusNotFound, "this world is not in the cache any more; generate it again, then export")
		return
	}
	p := withFantasy(withNotes(e.Params, r), r)
	stem := fileStem(p.Seed)
	// A file never carries an import id: opening it again gives it a new one.
	plain := p
	plain.ImportID = ""
	if q.Get("kind") == "recipe" {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="`+stem+`.planet.json"`)
		w.Write(planetfile.WriteRecipe(plain))
		return
	}
	if q.Get("kind") == "world" {
		s.exportWorld(w, r, e.Stage, p)
		return
	}
	keys := s.runner.Pipeline().Keys(p)
	get := func(stage string) pipeline.Output {
		if e, ok := s.runner.Cache().Get(keys[stage]); ok {
			return e.Out
		}
		return nil
	}
	// Stages are evicted one by one, so part of this world may be gone
	// from the cache. Compute brings back whatever is missing.
	need := func(stage string) pipeline.Output {
		out, err := s.runner.Compute(r.Context(), p, stage)
		if err != nil {
			return nil
		}
		return out
	}
	drift, _ := need("drift").(*world.Drift)
	surface, _ := need("surface").(*world.Surface)
	erosion, _ := need("erosion").(*world.Erosion)
	if drift == nil || surface == nil || erosion == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	wd := &planetfile.World{Params: plain, Drift: drift, Surface: surface, Eroded: erosion.Elevation, SeaLevel: erosion.SeaLevel}
	var biome, lake []uint8
	var table []world.BiomeDef
	if b, ok := get("biomes").(*world.Biomes); ok {
		biome, table = b.Biome, b.Table
	}
	if h, ok := get("hydrology").(*world.Hydrology); ok {
		lake = h.Lake
	}
	wd.Preview = render.Preview(512, erosion.Level, p.RadiusKm(), erosion.Elevation, erosion.SeaLevel, erosion.Ocean, biome, table, lake)
	var buf bytes.Buffer
	if err := planetfile.Write(&buf, wd, s.runner.Pipeline().Keys(plain), q.Get("frames") == "1"); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+stem+`.planet"`)
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.Write(buf.Bytes())
}

// exported finds the world an export asks for by any of its stage keys, and
// returns its recipe with a function that fetches a stage's output. Stages
// are evicted one by one, so part of the world may be gone from the cache:
// the function computes whatever is missing, and returns nil if it cannot.
func (s *Server) exported(w http.ResponseWriter, r *http.Request) (pipeline.Params, func(stage string) pipeline.Output, bool) {
	e, ok := s.runner.Cache().Get(r.URL.Query().Get("key"))
	if !ok {
		writeErr(w, http.StatusNotFound, "this world is not in the cache any more; generate it again, then export")
		return pipeline.Params{}, nil, false
	}
	p := withFantasy(withNotes(e.Params, r), r)
	return p, func(stage string) pipeline.Output {
		out, err := s.runner.Compute(r.Context(), p, stage)
		if err != nil {
			return nil
		}
		return out
	}, true
}

// withNotes gives a world the notes an export was asked with. No stage reads
// the notes, so the cache holds the world as it was first drawn, with the
// notes it had then; the app sends the ones on screen.
func withNotes(p pipeline.Params, r *http.Request) pipeline.Params {
	if q := r.URL.Query(); q.Has("notes") {
		p.Notes = pipeline.CanonicalNotes(q.Get("notes"))
	}
	return p
}

// withFantasy gives a world the monsters, the fantasy races and the number
// of kinds to a place a request was asked with: ?monsters= and ?races=, 1
// or 0 (races also 2, for peoples of the world's own), and ?kinds=, 0.5 to 4. No stage reads any of them, so the cache
// holds the world as it was first drawn; the app sends them as they stand.
func withFantasy(p pipeline.Params, r *http.Request) pipeline.Params {
	q := r.URL.Query()
	set := func(name string, to *int) {
		switch q.Get(name) {
		case "0", "false":
			*to = 0
		case "1", "true":
			*to = 1
		}
	}
	set("monsters", &p.Monsters)
	// Where the history made the map the races had a hand in it: the world
	// keeps those it was made with. 2 asks for peoples made for the world in
	// place of those of the tales.
	if !p.HistoryMakesMap() {
		switch q.Get("races") {
		case "0", "false":
			p.FantasyRaces = 0
		case "1", "true":
			p.FantasyRaces, p.MadeRaces = 1, 0
		case "2":
			p.FantasyRaces, p.MadeRaces = 1, 1
		}
	}
	if v, err := strconv.ParseFloat(q.Get("kinds"), 64); err == nil && v == v {
		p.SpeciesRichness = min(max(v, 0.5), 4)
	}
	if v, err := strconv.ParseFloat(q.Get("strange"), 64); err == nil && v == v {
		p.StrangeLife = min(max(v, 0), 1)
	}
	return p
}

func attach(w http.ResponseWriter, contentType, name string, data []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data)
}

// heightmapSizes are the widths a heightmap comes in.
var heightmapSizes = map[int]bool{2048: true, 4096: true, 8192: true}

// exportHeightmap downloads the eroded terrain as a 16-bit greyscale PNG for
// use in other software.
func (s *Server) exportHeightmap(w http.ResponseWriter, r *http.Request) {
	size := 4096
	if q := r.URL.Query().Get("size"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !heightmapSizes[n] {
			writeErr(w, http.StatusBadRequest, "size must be 2048, 4096 or 8192")
			return
		}
		size = n
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	er, _ := need("erosion").(*world.Erosion)
	if er == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	png, err := s.heightmap(p, er, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	attach(w, "image/png", fmt.Sprintf("%s-heightmap-%d.png", fileStem(p.Seed), size), png)
}

// heightmap is a world's terrain as a 16-bit PNG of the given width, kept
// with the erosion it was drawn from.
func (s *Server) heightmap(p pipeline.Params, er *world.Erosion, size int) ([]byte, error) {
	key := s.runner.Pipeline().Keys(p)["erosion"]
	name := fmt.Sprintf("heightmap@%d", size)
	if png, cached := s.runner.Cache().Layer(key, name); cached {
		return png, nil
	}
	v, err, _ := s.render.Do(key+"/"+name, func() (any, error) {
		png, err := render.Heightmap(er.Level, er.Elevation, er.SeaLevel, size)
		if err == nil {
			s.runner.Cache().PutLayer(key, name, png)
		}
		return png, err
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}

// exportPicture downloads the world drawn flat, as a .planet file's own
// picture shows it: biome colours over shaded relief, with the lakes.
// GET /api/export/picture?key=…&size=2048.
func (s *Server) exportPicture(w http.ResponseWriter, r *http.Request) {
	size := 2048
	if q := r.URL.Query().Get("size"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !layerSizes[n] {
			writeErr(w, http.StatusBadRequest, "size must be 256, 512, 1024, 2048, 4096 or 8192")
			return
		}
		size = n
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	er, _ := need("erosion").(*world.Erosion)
	hy, _ := need("hydrology").(*world.Hydrology)
	bi, _ := need("biomes").(*world.Biomes)
	if er == nil || hy == nil || bi == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	key := s.runner.Pipeline().Keys(p)["biomes"]
	name := fmt.Sprintf("flat@%d", size)
	png, cached := s.runner.Cache().Layer(key, name)
	if !cached {
		v, _, _ := s.render.Do(key+"/"+name, func() (any, error) {
			png := render.Preview(size, er.Level, p.RadiusKm(), er.Elevation, er.SeaLevel, er.Ocean, bi.Biome, bi.Table, hy.Lake)
			s.runner.Cache().PutLayer(key, name, png)
			return png, nil
		})
		png = v.([]byte)
	}
	attach(w, "image/png", fmt.Sprintf("%s-map-%d.png", fileStem(p.Seed), size), png)
}

// exportVector downloads the finished map as lines and points: GeoJSON for
// map software, SVG for a drawing program.
func (s *Server) exportVector(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "geojson" && format != "svg" {
		writeErr(w, http.StatusBadRequest, "format must be geojson or svg")
		return
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	er, _ := need("erosion").(*world.Erosion)
	hy, _ := need("hydrology").(*world.Hydrology)
	co, _ := need("countries").(*world.Countries)
	if er == nil || hy == nil || co == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	m := &export.Map{Seed: p.Seed, Level: er.Level, Ocean: er.Ocean, Lake: hy.Lake, Rivers: hy.Rivers, Countries: co}
	stem := fileStem(p.Seed)
	if format == "svg" {
		attach(w, "image/svg+xml", stem+"-map.svg", export.SVG(m))
		return
	}
	data, err := export.GeoJSON(m)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	attach(w, "application/geo+json", stem+"-map.geojson", data)
}

// exportAtlas downloads a printable page of the finished map: a parchment
// or ink drawing, or a hex map for tabletop games, laid out on a sheet of
// paper as an SVG sized in mm.
func (s *Server) exportAtlas(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	o := export.AtlasOptions{Style: q.Get("style"), Paper: q.Get("paper"), Orient: q.Get("orient"), Title: q.Get("title"), Flags: q.Get("flags") == "1"}
	if v := q.Get("hexes"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "hexes must be a whole number from 8 to 200")
			return
		}
		o.Hexes = n
	}
	if v := q.Get("bbox"); v != "" {
		b, err := export.ParseBBox(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		o.BBox = b
	}
	// Check the options before any work is done on the world.
	if _, err := export.Atlas(nil, o); err != nil && !errors.Is(err, export.ErrNoWorld) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// A page of the past: era=N for one era of the history, the oldest
	// being 0, or era=all for a page of every era and one of today.
	era, everyEra := -1, false
	if v := q.Get("era"); v != "" {
		if v == "all" {
			everyEra = true
		} else if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			era = n
		} else {
			writeErr(w, http.StatusBadRequest, "era must be the number of an era of the history, the oldest being 0, or all")
			return
		}
		switch o.Style {
		case export.StyleDiplomacy, export.StyleLanguages, export.StyleSwing:
			writeErr(w, http.StatusBadRequest, "a page of the past is drawn as parchment, ink or hex")
			return
		}
	}
	p, need, ok := s.exported(w, r)
	if !ok {
		return
	}
	er, _ := need("erosion").(*world.Erosion)
	hy, _ := need("hydrology").(*world.Hydrology)
	bi, _ := need("biomes").(*world.Biomes)
	co, _ := need("countries").(*world.Countries)
	if er == nil || hy == nil || bi == nil || co == nil {
		writeErr(w, http.StatusInternalServerError, "could not rebuild this world for export; generate it again, then download")
		return
	}
	aw := export.NewAtlasWorld(p.Seed, er, hy, bi, co)
	var hi *world.History
	past := 0 // the eras before the present, which is the history's last
	if era >= 0 || everyEra {
		if hi, _ = need("history").(*world.History); hi == nil || len(hi.Eras) < 2 {
			writeErr(w, http.StatusConflict, "this page is drawn from the history, which this world does not have: generate it through its history, then print")
			return
		}
		if past = len(hi.Eras) - 1; era >= past {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("era must be a whole number from 0 to %d, the oldest being 0", past-1))
			return
		}
	}
	// A thematic page is coloured by the chronicle or the climate of the same world.
	switch o.Style {
	case export.StyleDiplomacy, export.StyleLanguages:
		ch, _ := need("chronicle").(*world.Chronicle)
		if o.Style == export.StyleDiplomacy {
			aw.Theme = export.DiplomacyTheme(co, ch)
		} else {
			aw.Theme = export.LanguagesTheme(co, ch)
		}
		if aw.Theme == nil {
			writeErr(w, http.StatusConflict, "this page is drawn from the chronicle, which this world does not have: generate it through to the end, then print")
			return
		}
	case export.StyleSwing:
		cl, _ := need("climate").(*world.Climate)
		if aw.Theme = export.SwingTheme(cl); aw.Theme == nil {
			writeErr(w, http.StatusConflict, "this climate does not know the daily swing")
			return
		}
	}
	var written *script.Set
	if q.Get("script") == "1" {
		written = script.Build(p.MasterSeed(), co)
		aw.Letters = lettersOf(written, co)
	}
	var lands []heraldry.Land
	if o.Flags {
		lands = heraldry.CountryLands(co, bi)
		aw.Flags = make([]string, len(co.Table))
		for k, c := range co.Table {
			// On a page in the world's scripts each flag bears its country's name.
			aw.Flags[k] = heraldry.Decide(heraldry.ForCountry(p.MasterSeed(), co, lands, k)).Inner() + flagBand(written.Of(c.Culture), c.Name)
		}
	}
	// pastPage draws the world as it stood in era e: the states of then for
	// countries, each under the flag it flew.
	pastPage := func(e int) ([]byte, error) {
		then, polities, err := export.EraCountries(co, hi, e)
		if err != nil {
			return nil, err
		}
		pw := *aw
		pw.Countries, pw.When, pw.Flags, pw.Ruins, pw.MinorityAt = then, export.EraWhen(hi, e), nil, nil, nil
		if o.Flags {
			pw.Flags = make([]string, len(polities))
			for k, id := range polities {
				pw.Flags[k] = heraldry.Decide(heraldry.ForPolity(p.MasterSeed(), hi, co, lands, id-1)).Inner()
			}
		}
		return export.Atlas(&pw, o)
	}
	style, paper := q.Get("style"), strings.ToLower(q.Get("paper"))
	if style == "" {
		style = export.StyleParchment
	}
	if paper == "" {
		paper = "a3"
	}
	stem := fmt.Sprintf("%s-%s-%s", fileStem(p.Seed), style, paper)
	if everyEra {
		// A historical atlas: a page an era, the oldest first, and the map of today last.
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		put := func(name string, page []byte) error {
			f, err := zw.Create(name)
			if err == nil {
				_, err = f.Write(page)
			}
			return err
		}
		for e := 0; e < past; e++ {
			if r.Context().Err() != nil {
				return
			}
			page, err := pastPage(e)
			if err == nil {
				err = put(fmt.Sprintf("%02d-%d-years-ago.svg", e+1, hi.Eras[e].YearsAgo), page)
			}
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		today, err := export.Atlas(aw, o)
		if err == nil {
			err = put(fmt.Sprintf("%02d-today.svg", past+1), today)
		}
		if err == nil {
			err = zw.Close()
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		attach(w, "application/zip", stem+"-eras.zip", buf.Bytes())
		return
	}
	var svg []byte
	var err error
	if era >= 0 {
		svg, err = pastPage(era)
		stem += fmt.Sprintf("-era%d", era)
	} else {
		svg, err = export.Atlas(aw, o)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	attach(w, "image/svg+xml", stem+".svg", svg)
}

// importFile accepts a .planet save, a .world file or a .planet.json recipe.
// A full save puts the stored drift, surface and erosion outputs straight
// into the cache under keys recomputed from the stored params; the cheap
// stages then rerun. A .world file opens as the .planet inside it.
func (s *Server) importFile(w http.ResponseWriter, r *http.Request) {
	// An import holds the whole file and its arrays in memory, so only one
	// runs at a time; the rest wait their turn.
	select {
	case s.importing <- struct{}{}:
		defer func() { <-s.importing }()
	case <-r.Context().Done():
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxUpload)
	tooBig := func(err error) bool {
		var mbe *http.MaxBytesError
		return errors.As(err, &mbe)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		if tooBig(err) {
			writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("uploads are limited to %d MB", s.MaxUpload>>20))
			return
		}
		writeErr(w, http.StatusBadRequest, "expected a multipart upload with a `file` field")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		if tooBig(err) {
			writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("uploads are limited to %d MB", s.MaxUpload>>20))
			return
		}
		writeErr(w, http.StatusBadRequest, "could not read the upload")
		return
	}

	if !bytes.HasPrefix(data, []byte("PK")) {
		p, warn, err := planetfile.ReadRecipe(data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		p = pipeline.Normalize(p)
		writeJSON(w, map[string]any{"kind": "recipe", "params": p, "plan": s.runner.Plan(p), "warning": warn})
		return
	}

	wd, man, err := planetfile.Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	p := wd.Params
	if len(p.BiomeTable) > 0 {
		if _, err := biomes.ParseTable(p.BiomeTable); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if p.TectonicLevel != man.TectonicLevel || max(p.SurfaceLevel, p.TectonicLevel) != man.SurfaceLevel {
		writeErr(w, http.StatusBadRequest, "the file's params do not match its grid levels")
		return
	}
	// Keys come from the stored params plus a hash of the upload, never
	// from the file's own claims: imported terrain is only ever served to
	// someone who holds this exact file, not to everyone using its recipe.
	sum := sha256.Sum256(data)
	p.ImportID = hex.EncodeToString(sum[:16])
	keys := s.runner.Pipeline().Keys(p)
	cache := s.runner.Cache()
	g := grid.Get(man.SurfaceLevel)
	er := &world.Erosion{Level: man.SurfaceLevel, Elevation: wd.Eroded, SeaLevel: wd.SeaLevel, RadiusKm: p.RadiusKm()}
	er.Ocean, er.LandFrac = sealevel.Mask(g, wd.Eroded, wd.SeaLevel)
	er.Basis = climate.BuildBasis(man.SurfaceLevel, er.Ocean)
	cache.Put(keys["drift"], "drift", p, wd.Drift)
	cache.Put(keys["surface"], "surface", p, wd.Surface)
	cache.Put(keys["erosion"], "erosion", p, er)
	s.log.Printf("imported %q: drift, surface and erosion restored", p.Seed)

	warn := ""
	if man.Engine != planetfile.EngineVersion || man.Arch != runtime.GOARCH {
		warn = fmt.Sprintf("This file was made by engine %s on %s. The stored terrain is exact; climate, rivers and biomes are recomputed and may differ slightly.", man.Engine, man.Arch)
	}
	writeJSON(w, map[string]any{"kind": "full", "params": p, "plan": s.runner.Plan(p), "warning": warn})
}
