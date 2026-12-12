package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"planet/internal/pipeline"
	"planet/internal/region"
	"planet/internal/wildlife"
)

// regions keeps the last few regions built, by id. An id is a hash of the
// world's stage keys and the request, so a region is the same whoever asks.
type regions struct {
	mu   sync.Mutex
	byID map[string]*region.Region
	// of is the world each region was cut from, by the region's id.
	of    map[string]pipeline.Params
	order []string // least recently used first
	limit int
	build singleflight.Group
	// Regions are built one at a time, with a short line behind it.
	slot    chan struct{}
	waiting int
}

const (
	regionsKept    = 4
	regionsWaiting = 4
	regionTimeout  = 2 * time.Minute
)

func newRegions() *regions {
	return &regions{byID: map[string]*region.Region{}, of: map[string]pipeline.Params{}, limit: regionsKept, slot: make(chan struct{}, 1)}
}

func (c *regions) get(id string) (*region.Region, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.byID[id]
	if ok {
		c.order = append(slices.DeleteFunc(c.order, func(k string) bool { return k == id }), id)
	}
	return r, ok
}

func (c *regions) put(id string, r *region.Region, p pipeline.Params) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.byID[id]; !ok {
		c.order = append(c.order, id)
	}
	c.byID[id], c.of[id] = r, p
	for len(c.order) > c.limit {
		delete(c.byID, c.order[0])
		delete(c.of, c.order[0])
		c.order = c.order[1:]
	}
}

// world is the recipe of the world a kept region was cut from.
func (c *regions) world(id string) (pipeline.Params, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.of[id]
	return p, ok
}

// errRegionsBusy says the line for building regions is full.
var errRegionsBusy = fmt.Errorf("the server is busy working out other regions; try again in a moment")

// regionBody is what a client sends to ask for a region: any stage key of
// the finished world, and the square.
type regionBody struct {
	Key string `json:"key"`
	region.Request
}

func (s *Server) startRegion(w http.ResponseWriter, r *http.Request) {
	var body regionBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "the request body is not valid JSON: "+err.Error())
		return
	}
	e, ok := s.runner.Cache().Get(body.Key)
	if !ok {
		writeErr(w, http.StatusNotFound, "this world is not in the cache any more; generate it again, then zoom in")
		return
	}
	// The races of the world's peoples shape its towns and its fields, so
	// a region is cut for the world with them or without.
	p := withFantasy(e.Params, r)
	req := body.Request.Normalize(p.RadiusKm())
	keys := s.runner.Pipeline().Keys(p)
	h := sha256.New()
	for _, stage := range region.Stages {
		fmt.Fprintf(h, "%s\x00", keys[stage])
	}
	fmt.Fprintf(h, "races\x00%d\x00", p.FantasyRaces)
	canon, _ := json.Marshal(req)
	h.Write(canon)
	id := hex.EncodeToString(h.Sum(nil)[:16])
	if reg, ok := s.regions.get(id); ok {
		writeJSON(w, summary(id, reg))
		return
	}
	v, err, _ := s.regions.build.Do(id, func() (any, error) {
		// Not the request's context: a region others wait on is finished
		// even if the first to ask goes away. It has its own time limit.
		ctx, cancel := context.WithTimeout(context.Background(), regionTimeout)
		defer cancel()
		c := s.regions
		c.mu.Lock()
		if c.waiting >= regionsWaiting {
			c.mu.Unlock()
			return nil, errRegionsBusy
		}
		c.waiting++
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			c.waiting--
			c.mu.Unlock()
		}()
		select {
		case c.slot <- struct{}{}:
			defer func() { <-c.slot }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		wd, err := region.Assemble(p, func(stage string) pipeline.Output {
			out, err := s.runner.Compute(ctx, p, stage)
			if err != nil {
				return nil
			}
			return out
		})
		if err != nil {
			return nil, err
		}
		t0 := time.Now()
		reg, err := region.Build(ctx, wd, req, nil)
		if err != nil {
			return nil, err
		}
		s.log.Printf("region %s of %q at %.3f,%.3f, %g km on %d px: %s", id[:12], p.Seed, req.Lon, req.Lat, req.SizeKm, req.Size,
			time.Since(t0).Round(time.Millisecond))
		c.put(id, reg, p)
		return reg, nil
	})
	switch {
	case err == errRegionsBusy:
		writeErr(w, http.StatusServiceUnavailable, err.Error())
	case err == context.DeadlineExceeded:
		writeErr(w, http.StatusServiceUnavailable, "this region took too long to work out; try a smaller one")
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	default:
		writeJSON(w, summary(id, v.(*region.Region)))
	}
}

// summary is everything about a region but its pictures.
func summary(id string, r *region.Region) map[string]any {
	m := map[string]any{
		"id": id, "lon": r.Lon, "lat": r.Lat, "sizeKm": r.SizeKm, "size": r.Size, "kmPerPixel": r.KmPerPixel,
		"radiusKm": r.RadiusKm, "worldKm": r.WorldKm, "corners": r.Corners(), "layers": region.Layers,
		"biomes": r.BiomeTable, "stats": r.Stats, "countries": r.Country != nil,
		"rivers": r.Rivers, "towns": r.Towns, "roads": r.Roads, "lanes": r.Lanes, "sights": r.Sights, "labels": r.Labels,
		"villages": r.Villages, "tracks": r.Tracks, "bridges": r.Bridges, "ruins": r.Ruins,
		// history says the region was cut from a world whose history is written.
		"history": r.HasHistory(),
	}
	if r.Ruins == nil {
		m["ruins"] = []region.Ruin{}
	}
	if r.Villages == nil {
		m["villages"] = []region.Village{}
	}
	if r.Tracks == nil {
		m["tracks"] = []region.Line{}
	}
	if r.Bridges == nil {
		m["bridges"] = []region.Bridge{}
	}
	// Lists go out as [], never null.
	if r.Rivers == nil {
		m["rivers"] = []region.River{}
	}
	if r.Towns == nil {
		m["towns"] = []region.Town{}
	}
	if r.Roads == nil {
		m["roads"] = []region.Line{}
	}
	if r.Lanes == nil {
		m["lanes"] = []region.Line{}
	}
	if r.Sights == nil {
		m["sights"] = []region.Sight{}
	}
	if r.Labels == nil {
		m["labels"] = []region.Label{}
	}
	return m
}

func (s *Server) regionOf(w http.ResponseWriter, r *http.Request) (*region.Region, bool) {
	reg, ok := s.regions.get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "this region is not kept any more; zoom in on it again")
	}
	return reg, ok
}

// regionLair is a lair of a monster as it lies on a region.
type regionLair struct {
	wildlife.Lair
	X float64 `json:"x"` // raster pixels
	Y float64 `json:"y"`
}

// regionLairs answers the lairs of the monsters that lie in a region, each
// where it is on the raster: GET /api/regions/{id}/lairs. A world asked for
// without monsters has none.
func (s *Server) regionLairs(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	out := []regionLair{}
	if p, ok := s.regions.world(r.PathValue("id")); ok {
		if b, _, ok := s.wildlifeOf(withFantasy(p, r)); ok {
			for _, l := range b.Lairs {
				if x, y, ok := reg.PixelDeg(l.Lon, l.Lat); ok && reg.Inside(x, y) {
					out = append(out, regionLair{Lair: l, X: math.Round(x*10) / 10, Y: math.Round(y*10) / 10})
				}
			}
		}
	}
	writeJSON(w, map[string]any{"lairs": out})
}

func (s *Server) regionSummary(w http.ResponseWriter, r *http.Request) {
	if reg, ok := s.regionOf(w, r); ok {
		writeJSON(w, summary(r.PathValue("id"), reg))
	}
}

func (s *Server) regionLayer(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	layer := r.PathValue("layer")
	if !slices.Contains(region.Layers, layer) {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("a region has no layer %q", layer))
		return
	}
	png, err := reg.Picture(layer)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writePNG(w, png)
}

func (s *Server) regionProbe(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	x, errX := strconv.Atoi(r.URL.Query().Get("x"))
	y, errY := strconv.Atoi(r.URL.Query().Get("y"))
	if errX != nil || errY != nil {
		writeErr(w, http.StatusBadRequest, "x and y must be whole pixel numbers")
		return
	}
	p, ok := reg.At(x, y)
	if !ok {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("x and y must lie between 0 and %d", reg.Size-1))
		return
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, p)
}

// regionTownPlan is the street plan of one town of a region, by its place
// in the region's list of towns: GET /api/regions/{id}/towns/{n}/plan.
func (s *Server) regionTownPlan(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "the town must be a whole number")
		return
	}
	plan, ok := reg.Plan(n)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("this region has no town %d to draw a plan of", n))
		return
	}
	w.Header().Set("Cache-Control", immutable)
	writeJSON(w, plan)
}

// regionAtlas downloads a region as a page for print:
// GET /api/regions/{id}/atlas?style=parchment|ink|hex&title=…&hexKm=….
func (s *Server) regionAtlas(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	o := region.AtlasOptions{Style: q.Get("style"), Title: q.Get("title")}
	if o.Style != "" && !slices.Contains(region.AtlasStyles, o.Style) {
		writeErr(w, http.StatusBadRequest, "style must be parchment, ink or hex")
		return
	}
	if v := q.Get("hexKm"); v != "" {
		km, err := strconv.ParseFloat(v, 64)
		if err != nil || !(km > 0) || math.IsInf(km, 0) {
			writeErr(w, http.StatusBadRequest, "hexKm must be a number of km above 0")
			return
		}
		o.HexKm = km
	}
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	svg, err := reg.Atlas(o)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	style := o.Style
	if style == "" {
		style = region.AtlasParchment
	}
	attach(w, "image/svg+xml", fmt.Sprintf("region-%s-%gkm-%s.svg", regionPlace(reg), reg.SizeKm, style), svg)
}

// regionPlace is where a region lies, for a file name: 12.50N33.25E.
func regionPlace(reg *region.Region) string {
	place := func(v float64, pos, neg string) string {
		d := pos
		if v < 0 {
			d = neg
		}
		return strconv.FormatFloat(math.Abs(v), 'f', 2, 64) + d
	}
	return place(reg.Lat, "N", "S") + place(reg.Lon, "E", "W")
}

// regionSurface is the region as it lies under the sky, for a relief model:
// GET /api/regions/{id}/surface. A 16-bit PNG scaled like the heightmap, with
// the sea flat at 0 m and a lake at the level of its water.
func (s *Server) regionSurface(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	png, err := reg.SurfaceMap()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writePNG(w, png)
}

func (s *Server) regionHeightmap(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.regionOf(w, r)
	if !ok {
		return
	}
	png, err := reg.Heightmap()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	place := func(v float64, pos, neg string) string {
		d := pos
		if v < 0 {
			d = neg
		}
		return strconv.FormatFloat(math.Abs(v), 'f', 2, 64) + d
	}
	name := fmt.Sprintf("region-%s%s-%gkm-heightmap.png", place(reg.Lat, "N", "S"), place(reg.Lon, "E", "W"), reg.SizeKm)
	attach(w, "image/png", name, png)
}
