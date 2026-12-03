package export

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"planet/internal/geo"
	"planet/internal/grid"
)

// mm writes a length on the page, to a hundredth of a millimetre.
func mm(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.IndexByte(s, '.') >= 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

// pt writes "x,y".
func pt(x, y float64) string { return mm(x) + "," + mm(y) }

// hash2 is a fixed pseudo-random number in [0, 1) for a lattice point, so
// the hand-drawn marks land the same way every time.
func hash2(i, j int, salt uint64) float64 {
	h := uint64(int64(i))*0x9E3779B97F4A7C15 ^ uint64(int64(j))*0xC2B2AE3D27D4EB4F ^ salt*0x165667B19E3779F9
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) / (1 << 53)
}

// The marks below are written at a point on the page, in mm, with (x, y) the
// middle of their foot. Their look comes from the page's CSS classes:
//
//	gm  a mountain's body: filled to hide what stands behind it, inked flanks
//	gs  the shaded flank of a mountain
//	gh  a hill
//	gt  a broadleaf tree    gc  a pine    gj  a jungle tree
//	gk  plain ink strokes: marsh, grass, dunes, tundra, the ridge of a mountain

// mountain draws a peak w wide and tall high, its summit leant by lean
// (a fraction of w) off the middle.
func mountain(b *strings.Builder, x, y, w, tall, lean float64) {
	lx, rx := x-w/2, x+w/2
	px, py := x+lean*w, y-tall
	b.WriteString(`<path class="gm" d="M` + pt(lx, y) + "L" + pt(px, py) + "L" + pt(rx, y) + `"/>`)
	// The far flank in shade, and a ridge running down from the summit.
	b.WriteString(`<path class="gs" d="M` + pt(px, py) + "L" + pt(rx, y) + "L" + pt(px+0.14*w, y) + `Z"/>`)
	b.WriteString(`<path class="gk" d="M` + pt(px, py) + "L" + pt(px+0.1*w, y-0.45*tall) + "L" + pt(px+0.05*w, y-0.12*tall) + `"/>`)
}

// hill draws a low rounded rise w wide.
func hill(b *strings.Builder, x, y, w float64) {
	b.WriteString(`<path class="gh" d="M` + pt(x-w/2, y) + "Q" + pt(x, y-0.62*w) + " " + pt(x+w/2, y) + `"/>`)
	b.WriteString(`<path class="gk" d="M` + pt(x+0.08*w, y-0.2*w) + "l" + pt(0.14*w, 0.1*w) + "M" + pt(x+0.2*w, y-0.12*w) + "l" + pt(0.1*w, 0.07*w) + `"/>`)
}

// broadleaf draws a round-crowned tree s tall; class picks its colour.
func broadleaf(b *strings.Builder, class string, x, y, s float64) {
	r := 0.27 * s
	cy := y - 0.58*s
	b.WriteString(`<path class="` + class + `" d="M` + pt(x, y) + "V" + mm(cy+r) +
		"M" + pt(x-r, cy) + "a" + mm(r) + "," + mm(r) + " 0 1,0 " + mm(2*r) + ",0a" + mm(r) + "," + mm(r) + " 0 1,0 " + mm(-2*r) + `,0Z"/>`)
}

// pine draws a narrow conifer s tall.
func pine(b *strings.Builder, x, y, s float64) {
	b.WriteString(`<path class="gc" d="M` + pt(x, y) + "V" + mm(y-0.22*s) +
		"M" + pt(x, y-s) + "L" + pt(x+0.24*s, y-0.22*s) + "H" + mm(x-0.24*s) + `Z"/>`)
}

// marsh draws a tuft of reeds over a line of water, s wide.
func marsh(b *strings.Builder, x, y, s float64) {
	b.WriteString(`<path class="gk" d="M` + pt(x-0.3*s, y) + "h" + mm(0.6*s) + "M" + pt(x, y-0.06*s) + "v" + mm(-0.36*s) +
		"M" + pt(x-0.08*s, y-0.06*s) + "l" + pt(-0.14*s, -0.26*s) + "M" + pt(x+0.08*s, y-0.06*s) + "l" + pt(0.14*s, -0.26*s) +
		"M" + pt(x-0.42*s, y+0.16*s) + "h" + mm(0.3*s) + `"/>`)
}

// dune draws a crescent of sand with a few grains beside it, s wide.
func dune(b *strings.Builder, x, y, s float64) {
	b.WriteString(`<path class="gk" d="M` + pt(x-0.4*s, y) + "Q" + pt(x-0.05*s, y-0.32*s) + " " + pt(x+0.4*s, y) +
		"M" + pt(x-0.25*s, y+0.2*s) + "h.01M" + pt(x+0.18*s, y+0.24*s) + "h.01M" + pt(x+0.5*s, y-0.12*s) + `h.01"/>`)
}

// grass draws a small tuft, s tall.
func grass(b *strings.Builder, x, y, s float64) {
	b.WriteString(`<path class="gk" d="M` + pt(x-0.14*s, y) + "l" + pt(0.07*s, -0.24*s) + "M" + pt(x, y) + "v" + mm(-0.3*s) +
		"M" + pt(x+0.14*s, y) + "l" + pt(-0.07*s, -0.24*s) + `"/>`)
}

// tundra draws a short dash and a dot, s wide.
func tundraMark(b *strings.Builder, x, y, s float64) {
	b.WriteString(`<path class="gk" d="M` + pt(x-0.3*s, y) + "h" + mm(0.36*s) + "M" + pt(x+0.26*s, y) + `h.01"/>`)
}

// glyph is one mark ready to write, kept with its foot so the marks can be
// painted from the top of the page down and the nearer ones overlap.
type glyph struct {
	x, y float64
	svg  string
}

// sampler finds what lies under a point of the page.
type sampler struct {
	pg  *atlasPage
	g   *grid.Grid
	cls []terrain
	aw  *AtlasWorld
}

// cell is the surface cell under a point of the page, or -1 off the map.
func (s *sampler) cell(x, y float64) int32 {
	lon, lat := s.pg.lonLat(x, y)
	if lat > 90 || lat < -90 {
		return -1
	}
	return s.g.Nearest(geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180))
}

// at is the class under a point of the page; terWater off the map.
func (s *sampler) at(x, y float64) terrain {
	c := s.cell(x, y)
	if c < 0 {
		return terWater
	}
	return s.cls[c]
}

// handDrawn scatters marks over the map frame: mountains, hills, trees,
// marsh, dunes, grass and tundra, gs mm being the width of a mountain. The
// points lie on a lattice shaken a little, each lattice point its own fixed
// shake, and the marks come back sorted top to bottom.
func (s *sampler) handDrawn(gs float64) []glyph {
	pg := s.pg
	sp := 0.5 * gs // lattice step
	rowStep := 0.8 * sp
	var out []glyph
	var b strings.Builder
	cols := int(pg.fw/sp) + 2
	rows := int(pg.fh/rowStep) + 2
	for j := 0; j <= rows; j++ {
		for i := -1; i <= cols; i++ {
			jx := (hash2(i, j, 1) - 0.5) * 0.6 * sp
			jy := (hash2(i, j, 2) - 0.5) * 0.6 * rowStep
			x := pg.fx + (float64(i)+0.5*float64(j%2))*sp + jx
			y := pg.fy + float64(j)*rowStep + jy
			c := s.cell(x, y)
			if c < 0 {
				continue
			}
			t := s.cls[c]
			r := hash2(i, j, 3)
			b.Reset()
			switch t {
			case terMountain:
				if i%2 != 0 {
					continue
				}
				h := float64(s.aw.Elevation[c] - s.aw.SeaLevel)
				hn := math.Max(0, math.Min(1, (h-mountainLowHeight)/mountainHeightScale))
				w := gs * (0.8 + 0.5*hn) * (0.9 + 0.2*r)
				// Keep the foot on land.
				if !s.at(x-w/2, y).isLand() || !s.at(x+w/2, y).isLand() {
					continue
				}
				mountain(&b, x, y, w, w*(0.55+0.3*hn+0.15*hash2(i, j, 4)), (hash2(i, j, 5)-0.5)*0.24)
			case terHills:
				if i%2 != 0 || j%2 != 0 {
					continue
				}
				w := gs * (0.62 + 0.15*r)
				if !s.at(x-w/2, y).isLand() || !s.at(x+w/2, y).isLand() {
					continue
				}
				hill(&b, x, y, w)
			case terForest:
				broadleaf(&b, "gt", x, y, gs*(0.42+0.12*r))
			case terJungle:
				broadleaf(&b, "gj", x, y, gs*(0.46+0.12*r))
			case terConifer:
				pine(&b, x, y, gs*(0.5+0.14*r))
			case terSwamp:
				if (i+j)%3 != 0 {
					continue
				}
				marsh(&b, x, y, gs*0.5)
			case terDesert:
				if (i+2*j)%3 != 0 {
					continue
				}
				dune(&b, x, y, gs*(0.5+0.15*r))
			case terGrass:
				if r > 0.16 {
					continue
				}
				grass(&b, x, y, gs*0.45)
			case terTundra:
				if r > 0.14 {
					continue
				}
				tundraMark(&b, x, y, gs*0.45)
			default:
				continue
			}
			out = append(out, glyph{x, y, b.String()})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].y != out[b].y {
			return out[a].y < out[b].y
		}
		return out[a].x < out[b].x
	})
	return out
}
