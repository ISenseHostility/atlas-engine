package render

import (
	"fmt"
	"image"
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/world"
)

type rgb [3]float64

type stop struct {
	at float64
	c  rgb
}

func ramp(stops []stop, v float64) rgb {
	if v <= stops[0].at {
		return stops[0].c
	}
	for i := 1; i < len(stops); i++ {
		if v <= stops[i].at {
			t := (v - stops[i-1].at) / (stops[i].at - stops[i-1].at)
			a, b := stops[i-1].c, stops[i].c
			return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
		}
	}
	return stops[len(stops)-1].c
}

var (
	landRamp = []stop{{0, rgb{0.33, 0.50, 0.27}}, {300, rgb{0.50, 0.60, 0.32}}, {900, rgb{0.74, 0.70, 0.44}},
		{1800, rgb{0.63, 0.51, 0.37}}, {3200, rgb{0.52, 0.44, 0.40}}, {4800, rgb{0.86, 0.86, 0.86}}, {6500, rgb{1, 1, 1}}}
	seaRamp = []stop{{0, rgb{0.47, 0.72, 0.86}}, {200, rgb{0.27, 0.54, 0.79}}, {2000, rgb{0.13, 0.33, 0.63}},
		{4500, rgb{0.07, 0.20, 0.46}}, {8000, rgb{0.02, 0.06, 0.22}}}
	tempRamp = []stop{{-40, rgb{0.25, 0.1, 0.5}}, {-20, rgb{0.2, 0.35, 0.8}}, {0, rgb{0.75, 0.9, 0.95}},
		{12, rgb{0.55, 0.8, 0.45}}, {22, rgb{0.98, 0.9, 0.4}}, {30, rgb{0.9, 0.4, 0.15}}, {40, rgb{0.5, 0.05, 0.05}}}
	rainRamp = []stop{{0, rgb{0.85, 0.72, 0.5}}, {250, rgb{0.9, 0.86, 0.6}}, {600, rgb{0.6, 0.8, 0.45}},
		{1200, rgb{0.2, 0.6, 0.45}}, {2200, rgb{0.1, 0.4, 0.7}}, {4000, rgb{0.2, 0.1, 0.5}}}
)

func hexColor(s string) rgb {
	var r, g, b int
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return rgb{1, 0, 1}
	}
	return rgb{float64(r) / 255, float64(g) / 255, float64(b) / 255}
}

func put(img *image.NRGBA, px int, c rgb) {
	img.Pix[4*px] = uint8(clamp01(c[0])*255 + 0.5)
	img.Pix[4*px+1] = uint8(clamp01(c[1])*255 + 0.5)
	img.Pix[4*px+2] = uint8(clamp01(c[2])*255 + 0.5)
	img.Pix[4*px+3] = 255
}

// shade is a north-west hillshade factor per cell.
func shade(g *grid.Grid, radiusKm float64, elev []float32) []float32 {
	out := make([]float32, g.N)
	metresPerRadian := radiusKm * 1000
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			gr := g.Gradient(elev, i).Scale(NormalExaggeration / metresPerRadian)
			p := g.Pos[i]
			s := 1 + 0.9*(gr.Dot(geo.East(p))*0.7-gr.Dot(geo.North(p))*0.7)
			out[i] = float32(math.Max(0.45, math.Min(1.45, s)))
		}
	})
	return out
}

// Preview renders a coloured thumbnail: hypsometric tints, or biome colours
// when a biome layer is given. Ocean, lake and biome slices may be nil; with
// no ocean mask all ground below sea level is sea. radiusKm is the planet's
// radius, for the hillshade.
func Preview(width, level int, radiusKm float64, elev []float32, sea float32, ocean, biome []uint8, table []world.BiomeDef, lake []uint8) []byte {
	img, _ := paint(width, level, radiusKm, elev, sea, ocean, biome, table, lake)
	b, _ := encode(img)
	return b
}

// paint draws the world flat, as Preview shows it, and also says which
// pixels are open water or lake.
func paint(width, level int, radiusKm float64, elev []float32, sea float32, ocean, biome []uint8, table []world.BiomeDef, lake []uint8) (*image.NRGBA, []bool) {
	g := grid.Get(level)
	h := width / 2
	lk := g.PixelLookup(width, h)
	sh := shade(g, radiusKm, elev)
	colors := map[int]rgb{}
	for _, b := range table {
		colors[b.ID] = hexColor(b.Color)
	}
	palette := make([]rgb, 256)
	for i := range palette {
		if c, ok := colors[i]; ok {
			palette[i] = c
		} else {
			palette[i] = rgb{1, 0, 1}
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, h))
	water := make([]bool, width*h)
	par.Do(h, func(y int) {
		for x := 0; x < width; x++ {
			px := y*width + x
			v, wt := lk.Vert[px], lk.Wt[px]
			e := float64(elev[v[0]]*wt[0]+elev[v[1]]*wt[1]+elev[v[2]]*wt[2]) - float64(sea)
			s := float64(sh[v[0]]*wt[0] + sh[v[1]]*wt[1] + sh[v[2]]*wt[2])
			c := lk.Vert[px][nearest(wt)]
			var col rgb
			// Ground below sea level is sea next to the ocean; a basin the
			// ocean does not reach is land.
			if e < 0 && ocean != nil && ocean[v[0]] == 0 && ocean[v[1]] == 0 && ocean[v[2]] == 0 {
				e = 0
			}
			switch {
			case e < 0:
				col = ramp(seaRamp, -e)
				s = 1 + (s-1)*0.35
				water[px] = true
				if biome != nil && (biome[c] == 2 || biome[c] == 3) { // sea ice
					col = palette[biome[c]]
					water[px] = false
				}
			case lake != nil && lake[c] != 0:
				col = rgb{0.27, 0.54, 0.79}
				s = 1
				water[px] = true
			case biome != nil:
				col = palette[biome[c]]
			default:
				col = ramp(landRamp, e)
			}
			put(img, px, rgb{col[0] * s, col[1] * s, col[2] * s})
		}
	})
	return img, water
}

// DebugPNG renders any layer of a stage output with a fixed colour ramp, for
// the command-line tool and for eyeballing a stage without the frontend.
func DebugPNG(out pipeline.Output, radiusKm float64, layer string, width int, sea float32) ([]byte, error) {
	if err := checkSize(width); err != nil {
		return nil, err
	}
	var src *source
	for _, s := range sources(out) {
		if s.info.Name == layer {
			s := s
			src = &s
		}
	}
	if src == nil {
		return nil, fmt.Errorf("layer %q is not available from this stage", layer)
	}
	if layer == "elevation" {
		return Preview(width, src.info.Level, radiusKm, src.f, sea, nil, nil, nil, nil), nil
	}
	g := grid.Get(src.info.Level)
	h := width / 2
	lk := g.PixelLookup(width, h)
	img := image.NewNRGBA(image.Rect(0, 0, width, h))
	u8 := src.ids()
	par.Do(h, func(y int) {
		for x := 0; x < width; x++ {
			px := y*width + x
			v, wt := lk.Vert[px], lk.Wt[px]
			switch src.kind {
			case kScalar:
				val := src.f[v[0]]*wt[0] + src.f[v[1]]*wt[1] + src.f[v[2]]*wt[2]
				if src.g != nil {
					val += src.g[v[0]]*wt[0] + src.g[v[1]]*wt[1] + src.g[v[2]]*wt[2]
				}
				fv := float64(val * src.mul)
				switch {
				case src.info.Unit == "°C":
					put(img, px, ramp(tempRamp, fv))
				case src.info.Unit == "mm/yr":
					put(img, px, ramp(rainRamp, fv))
				case src.info.Unit == "mm/half-yr":
					put(img, px, ramp(rainRamp, 2*fv))
				case src.info.Log:
					t := clamp01(math.Log10(1+math.Max(0, fv)) / 5)
					put(img, px, rgb{0.95 - 0.9*t, 0.95 - 0.6*t, 0.95 - 0.2*t})
				default:
					t := clamp01((fv - src.info.Min) / (src.info.Max - src.info.Min))
					put(img, px, rgb{t, t, t})
				}
			case kCategory:
				c := v[nearest(wt)]
				id := 0
				if src.u16 != nil {
					id = int(src.u16[c])
				} else {
					id = int(u8[c])
				}
				if id == 0 {
					put(img, px, rgb{0.1, 0.1, 0.12})
				} else {
					hue := float64(id) * 0.61803398875
					put(img, px, rgb{0.5 + 0.45*math.Sin(6.283*hue), 0.5 + 0.45*math.Sin(6.283*(hue+0.33)), 0.5 + 0.45*math.Sin(6.283*(hue+0.66))})
				}
			case kVector:
				e := float64(src.vec[0][v[0]]*wt[0]+src.vec[0][v[1]]*wt[1]+src.vec[0][v[2]]*wt[2]) / float64(src.scale)
				n := float64(src.vec[1][v[0]]*wt[0]+src.vec[1][v[1]]*wt[1]+src.vec[1][v[2]]*wt[2]) / float64(src.scale)
				// Hue = direction, brightness = speed.
				a := math.Atan2(n, e)
				sp := clamp01(math.Hypot(e, n) * 2.5)
				put(img, px, rgb{sp * (0.5 + 0.5*math.Cos(a)), sp * (0.5 + 0.5*math.Cos(a-2.094)), sp * (0.5 + 0.5*math.Cos(a+2.094))})
			default:
				put(img, px, rgb{0.5, 0.5, 0.5})
			}
		}
	})
	return encode(img)
}
