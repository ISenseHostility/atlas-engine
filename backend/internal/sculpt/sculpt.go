// Package sculpt reads the shapes a person draws onto a world: a sketch of
// where the land should be, and brush strokes that raise ground, lower it or
// pile up mountains. Both live in the recipe as text, so a world drawn by
// hand is still one link that anyone can open.
//
// A sketch is a 180 × 90 grid of 2° cells, land or sea, west to east from
// 180° W and north to south from 90° N, written as "s1:" and the lengths of
// its runs (sea first) in base 36, joined by dots. Brush strokes are JSON.
package sculpt

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"planet/internal/geo"
)

// The sketch grid.
const (
	W, H    = 180, 90
	cellDeg = 2.0
	prefix  = "s1:"
)

// Sketch is a drawn land mask.
type Sketch struct {
	Land [W * H]bool
	soft []float32 // the mask blurred, 0 sea … 1 land; built on first use
	once sync.Once
}

// ParseSketch reads a sketch; "" is no sketch (nil, nil).
func ParseSketch(text string) (*Sketch, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	if !strings.HasPrefix(text, prefix) {
		return nil, fmt.Errorf("a sketch starts with %q", prefix)
	}
	s := &Sketch{}
	at, land := 0, false
	for _, part := range strings.Split(text[len(prefix):], ".") {
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 36, 32)
		if err != nil || n < 0 || at+int(n) > W*H {
			return nil, fmt.Errorf("a sketch run %q does not fit", part)
		}
		for k := 0; k < int(n); k++ {
			s.Land[at+k] = land
		}
		at += int(n)
		land = !land
	}
	return s, nil
}

// Text writes a sketch in its canonical form; "" for nil or all sea.
func (s *Sketch) Text() string {
	if s == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(prefix)
	run, land, any := 0, false, false
	for _, v := range s.Land {
		any = any || v
		if v != land {
			b.WriteString(strconv.FormatInt(int64(run), 36) + ".")
			run, land = 0, v
		}
		run++
	}
	if !any {
		return ""
	}
	b.WriteString(strconv.FormatInt(int64(run), 36))
	return b.String()
}

// Canonical puts sketch text in its canonical form; text that does not read
// as a sketch is dropped.
func Canonical(text string) string {
	s, err := ParseSketch(text)
	if err != nil {
		return ""
	}
	return s.Text()
}

// LandFrac is the share of the globe's area the sketch makes land.
func (s *Sketch) LandFrac() float64 {
	land, all := 0.0, 0.0
	for r := 0; r < H; r++ {
		lat := (90 - cellDeg*(float64(r)+0.5)) * math.Pi / 180
		w := math.Cos(lat)
		for c := 0; c < W; c++ {
			all += w
			if s.Land[r*W+c] {
				land += w
			}
		}
	}
	return land / all
}

// blur builds the soft mask: the land share of a 5 × 5 cell neighbourhood,
// twice over, so a coast eases over about 6°.
func (s *Sketch) blur() {
	f := make([]float32, W*H)
	for i, v := range s.Land {
		if v {
			f[i] = 1
		}
	}
	for pass := 0; pass < 2; pass++ {
		next := make([]float32, W*H)
		for r := 0; r < H; r++ {
			for c := 0; c < W; c++ {
				sum, n := float32(0), float32(0)
				for dr := -2; dr <= 2; dr++ {
					rr := r + dr
					if rr < 0 || rr >= H {
						continue
					}
					for dc := -2; dc <= 2; dc++ {
						cc := (c + dc + W) % W
						sum += f[rr*W+cc]
						n++
					}
				}
				next[r*W+c] = sum / n
			}
		}
		f = next
	}
	s.soft = f
}

// At is how much a point is land on the sketch, 0 to 1, eased across coasts.
// lon and lat are in radians.
func (s *Sketch) At(lon, lat float64) float64 {
	s.once.Do(s.blur)
	x := (lon*180/math.Pi + 180) / cellDeg
	y := (90 - lat*180/math.Pi) / cellDeg
	x, y = x-0.5, y-0.5
	c0, r0 := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-float64(c0), y-float64(r0)
	get := func(r, c int) float64 {
		r = max(0, min(H-1, r))
		c = ((c % W) + W) % W
		return float64(s.soft[r*W+c])
	}
	top := get(r0, c0)*(1-fx) + get(r0, c0+1)*fx
	bottom := get(r0+1, c0)*(1-fx) + get(r0+1, c0+1)*fx
	return top*(1-fy) + bottom*fy
}

// Shape moves a height (m) to agree with the sketch at a point: land on the
// sketch stands at least a little above sea, sea lies at least a little
// below, and the further from the drawn coast the more so. Where the plates
// already agree, their terrain is kept. sea is the sea level heights are
// read against.
func (s *Sketch) Shape(h, sea, lon, lat float64) float64 {
	v := s.At(lon, lat)
	if v >= 0.5 {
		return math.Max(h, sea+40+900*(v-0.5)*2)
	}
	return math.Min(h, sea-60-3600*(0.5-v)*2)
}

// ---- brushes -------------------------------------------------------------

// Brush kinds.
const (
	Raise    = "raise"
	Lower    = "lower"
	Mountain = "mountains"
)

// Stroke is one brush stroke: a kind, a width and a strength, along a path.
type Stroke struct {
	Kind string `json:"k"`
	// RadiusDeg is how far it reaches from its path, in degrees of arc.
	RadiusDeg float64 `json:"r"`
	// Metres it raises or lowers the ground at its path.
	Strength float64 `json:"s"`
	// Points are lon°, lat° along the path.
	Points [][2]float64 `json:"p"`
}

// Limits keep a recipe small and a stroke sensible.
const (
	MaxStrokes = 200
	MaxPoints  = 400
)

// ParseBrushes reads the strokes; "" is none. Strokes it cannot use are
// dropped, and the numbers are clamped and rounded.
func ParseBrushes(text string) []Stroke {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var in []Stroke
	if json.Unmarshal([]byte(text), &in) != nil {
		return nil
	}
	var out []Stroke
	for _, s := range in {
		if s.Kind != Raise && s.Kind != Lower && s.Kind != Mountain || len(s.Points) == 0 {
			continue
		}
		if len(out) == MaxStrokes {
			break
		}
		s.RadiusDeg = round(math.Max(0.3, math.Min(20, s.RadiusDeg)), 10)
		s.Strength = math.Round(math.Max(0, math.Min(6000, s.Strength)))
		if len(s.Points) > MaxPoints {
			s.Points = s.Points[:MaxPoints]
		}
		pts := make([][2]float64, 0, len(s.Points))
		for _, p := range s.Points {
			if math.IsNaN(p[0]) || math.IsNaN(p[1]) {
				continue
			}
			pts = append(pts, [2]float64{round(math.Mod(p[0]+540, 360)-180, 10), round(math.Max(-90, math.Min(90, p[1])), 10)})
		}
		if len(pts) == 0 {
			continue
		}
		s.Points = pts
		out = append(out, s)
	}
	return out
}

func round(v, per float64) float64 { return math.Round(v*per) / per }

// CanonicalBrushes puts the strokes text in its canonical form.
func CanonicalBrushes(text string) string {
	s := ParseBrushes(text)
	if len(s) == 0 {
		return ""
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// Brushes is the strokes made ready to apply.
type Brushes struct {
	strokes []stroke
}

type stroke struct {
	Stroke
	pts    []geo.Vec3
	radius float64 // radians
}

// PrepareBrushes readies strokes text; nil for none.
func PrepareBrushes(text string) *Brushes {
	in := ParseBrushes(text)
	if len(in) == 0 {
		return nil
	}
	b := &Brushes{}
	for _, s := range in {
		st := stroke{Stroke: s, radius: s.RadiusDeg * math.Pi / 180}
		for _, p := range s.Points {
			st.pts = append(st.pts, geo.FromLonLat(p[0]*math.Pi/180, p[1]*math.Pi/180))
		}
		b.strokes = append(b.strokes, st)
	}
	return b
}

// distance is the angle from p to the nearest point of a path.
func distance(p geo.Vec3, pts []geo.Vec3) float64 {
	best := math.Inf(1)
	for k, a := range pts {
		best = math.Min(best, geo.Dist(p, a))
		if k == 0 {
			continue
		}
		// The nearest point of the chord, put back on the sphere.
		b := pts[k-1]
		ab := b.Sub(a)
		den := ab.Dot(ab)
		if den == 0 {
			continue
		}
		t := math.Max(0, math.Min(1, p.Sub(a).Dot(ab)/den))
		best = math.Min(best, geo.Dist(p, a.Add(ab.Scale(t)).Norm()))
	}
	return best
}

// Offset is how much the strokes move the ground at p, in metres. ridge is a
// ridged noise value 0…1 at p, for the mountains' crests.
func (b *Brushes) Offset(p geo.Vec3, ridge float64) float64 {
	if b == nil {
		return 0
	}
	sum := 0.0
	for _, s := range b.strokes {
		d := distance(p, s.pts)
		if d > 2.5*s.radius {
			continue
		}
		x := d / s.radius
		w := math.Exp(-x * x)
		switch s.Kind {
		case Raise:
			sum += s.Strength * w
		case Lower:
			sum -= s.Strength * w
		case Mountain:
			// A crest along the path, broken into peaks and saddles.
			sum += s.Strength * w * (0.45 + 0.75*ridge)
		}
	}
	return sum
}
