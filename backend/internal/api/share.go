package api

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"planet/internal/pipeline"
	"planet/internal/render"
	"planet/internal/world"
)

// A link to a world carries its recipe in the query string, so the server can
// tell a chat app what to show for it: a title, a line of text and a picture
// of the planet. The picture is drawn from the real recipe, which means
// generating the world through its biomes; that work stays cached, so whoever
// follows the link finds most of the planet already made.

// maxPictureQueue is how many link pictures may wait behind the one being
// drawn. Past that a request is turned away at once instead of piling up.
const maxPictureQueue = 8

var errBusy = errors.New("too many planets are being drawn for links right now; try again in a moment")

// postcard returns the picture of a recipe's planet, generating the world
// through its biomes if it is not cached. Callers asking for the same planet
// share one run. The run does not stop when the caller goes away: a crawler
// that gives up early still leaves the picture ready for its next visit.
func (s *Server) postcard(ctx context.Context, p pipeline.Params) ([]byte, error) {
	key := s.runner.Pipeline().Keys(p)["biomes"]
	const name = "postcard"
	if png, ok := s.runner.Cache().Layer(key, name); ok {
		return png, nil
	}
	done := s.render.DoChan(key+"/"+name, func() (any, error) {
		if png, ok := s.runner.Cache().Layer(key, name); ok {
			return png, nil
		}
		if s.pictures.Add(1) > maxPictureQueue+1 {
			s.pictures.Add(-1)
			return nil, errBusy
		}
		defer s.pictures.Add(-1)
		s.picturing <- struct{}{}
		defer func() { <-s.picturing }()

		run, cancel := context.WithTimeout(context.Background(), s.PictureTimeout)
		defer cancel()
		get := func(stage string) pipeline.Output {
			out, err := s.runner.Compute(run, p, stage)
			if err != nil {
				return nil
			}
			return out
		}
		bi, _ := get("biomes").(*world.Biomes)
		er, _ := get("erosion").(*world.Erosion)
		hy, _ := get("hydrology").(*world.Hydrology)
		if bi == nil || er == nil || hy == nil {
			if run.Err() != nil {
				return nil, fmt.Errorf("this planet takes longer than %s to generate, too long for a link picture", s.PictureTimeout)
			}
			return nil, errors.New("could not generate this planet for its link picture")
		}
		png := render.Postcard(er.Level, p.RadiusKm(), er.Elevation, er.SeaLevel, er.Ocean, bi.Biome, bi.Table, hy.Lake)
		s.runner.Cache().PutLayer(key, name, png)
		s.log.Printf("link picture drawn for %q", p.Seed)
		return png, nil
	})
	select {
	case res := <-done:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.([]byte), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// preview serves the picture for a link: the planet of the recipe in the
// query string, 1200 × 630. With key=… it is the planet a cached stage
// belongs to instead, which a recipe in a query cannot always say: an opened
// file and a biome table of one's own do not travel in one.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	p, _ := pipeline.FromQuery(r.URL.Query())
	if key := r.URL.Query().Get("key"); key != "" {
		e, ok := s.runner.Cache().Get(key)
		if !ok {
			writeErr(w, http.StatusNotFound, "this world is not in the cache any more; generate it again, then ask for its picture")
			return
		}
		p = e.Params
	}
	png, err := s.postcard(r.Context(), p)
	if err != nil {
		if r.Context().Err() != nil {
			return // the caller left
		}
		code := http.StatusInternalServerError
		if errors.Is(err, errBusy) {
			code = http.StatusServiceUnavailable
			w.Header().Set("Retry-After", "20")
		}
		writeErr(w, code, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	// The same recipe gives the same planet until the engine changes.
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	w.Write(png)
}

// baseURL is the site's address as the outside world sees it.
func (s *Server) baseURL(r *http.Request) string {
	if s.PublicURL != "" {
		return strings.TrimRight(s.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	// Behind a proxy that ends TLS, the proxy says which it was.
	if f := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); f == "https" || f == "http" {
		scheme = f
	}
	return scheme + "://" + r.Host
}

// trim shortens a text to n characters.
func trim(text string, n int) string {
	if runes := []rune(text); len(runes) > n {
		return string(runes[:n-1]) + "…"
	}
	return text
}

// linkTags are the lines a chat app or a social site reads to show a link:
// what the planet is called, a sentence about it, and its picture.
func linkTags(base string, p pipeline.Params) string {
	query := p.Query()
	page, picture := base+"/", base+"/api/preview.png"
	if query != "" {
		page += "?" + query
		picture += "?" + query
	}
	seed := trim(p.Seed, 60)
	if seed == "" {
		seed = "unnamed"
	}
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	about := fmt.Sprintf("A planet grown from the seed “%s”: %s%% land, %d countries and %s million people. Turn the globe, read its climate and rivers, and look up its countries and towns.",
		seed, number(p.LandPct), p.CountryCount, number(p.WorldPopulation))
	tag := func(attr, name, content string) string {
		return fmt.Sprintf("    <meta %s=\"%s\" content=\"%s\">\n", attr, name, html.EscapeString(content))
	}
	return tag("name", "description", about) +
		tag("property", "og:type", "website") +
		tag("property", "og:site_name", "Atlas Engine") +
		tag("property", "og:title", seed+" · Atlas Engine") +
		tag("property", "og:description", about) +
		tag("property", "og:url", page) +
		tag("property", "og:image", picture) +
		tag("property", "og:image:type", "image/png") +
		tag("property", "og:image:width", strconv.Itoa(render.PostcardWidth)) +
		tag("property", "og:image:height", strconv.Itoa(render.PostcardHeight)) +
		tag("property", "og:image:alt", "The planet "+seed+" seen from space") +
		tag("name", "twitter:card", "summary_large_image")
}

// index serves the page with the link tags for the recipe in its query
// string, and starts on that planet's picture: whoever reads the tags asks
// for the picture next.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(s.static, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, _ := pipeline.FromQuery(r.URL.Query())
	text := string(page)
	if at := strings.Index(text, "</head>"); at >= 0 {
		text = strings.TrimRight(text[:at], " \t") + linkTags(s.baseURL(r), p) + "  " + text[at:]
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The tags depend on the query, and the page names its scripts by hash.
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodHead {
		return
	}
	if r.Method == http.MethodGet {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), s.PictureTimeout+time.Minute)
			defer cancel()
			_, _ = s.postcard(ctx, p)
		}()
	}
	w.Write([]byte(text))
}
