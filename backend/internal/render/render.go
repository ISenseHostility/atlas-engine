// Package render rasterises grid fields into equirectangular PNG layers.
// Values are interpolated barycentrically; category layers use the nearest
// cell. The browser only ever sees these textures.
package render

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/koppen"
	"planet/internal/par"
	"planet/internal/pipeline"
	"planet/internal/world"
)

// NormalExaggeration is the vertical exaggeration baked into normal maps;
// real relief is far too gentle to survive 8-bit normals.
const NormalExaggeration = 14.0

// FrameWidth is the width drift frames are rendered at.
const FrameWidth = 1024

const (
	ElevMin, ElevMax = -12000.0, 12000.0
	TempMin, TempMax = -80.0, 80.0
	PrecipMax        = 8000.0
	PrecipMonthMax   = 2000.0
	WindScale        = 20.0 // m/s that maps to ±1
	AgeMax           = 200.0
	IceMax           = 4000.0
	DischargeLogMax  = 6.0 // log10(1 + m³/s)
	DensityLogMax    = 4.0 // log10(1 + people per km²)
)

// LayerInfo tells the client how to decode a layer.
type LayerInfo struct {
	Name        string  `json:"name"`
	Format      string  `json:"format"` // gray16, gray8, rgb8
	Min         float64 `json:"min"`    // value at 0
	Max         float64 `json:"max"`    // value at full scale
	Unit        string  `json:"unit,omitempty"`
	Categorical bool    `json:"categorical,omitempty"`
	Log         bool    `json:"log,omitempty"` // value = 10^x - 1
	Level       int     `json:"level"`
}

type kind int

const (
	kScalar kind = iota
	kCategory
	kVector
	kNormal
)

type source struct {
	info  LayerInfo
	kind  kind
	f     []float32 // scalar (or the elevation normals derive from)
	g     []float32 // optional second term: value = (f + g) * mul
	mul   float32
	u8    []uint8
	lazy  func() []uint8 // a category worked out only when the layer is drawn
	u16   []uint16
	vec   [2][]float32
	scale float32
	// radiusKm is the planet's radius, which normals need: the same heights
	// are steeper on a smaller planet.
	radiusKm float64
}

func scalar(name string, level int, f []float32, lo, hi float64, unit string) source {
	return source{kind: kScalar, f: f, mul: 1,
		info: LayerInfo{Name: name, Format: "gray16", Min: lo, Max: hi, Unit: unit, Level: level}}
}

func category(name string, level int, u []uint8) source {
	return source{kind: kCategory, u8: u,
		info: LayerInfo{Name: name, Format: "gray8", Min: 0, Max: 255, Categorical: true, Level: level}}
}

// derived is a category layer that is computed from the stage's fields when it
// is asked for, so listing a stage's layers costs nothing.
func derived(name string, level int, compute func() []uint8) source {
	s := category(name, level, nil)
	s.lazy = compute
	return s
}

// ids returns a category source's cell ids, computing them if need be.
func (s source) ids() []uint8 {
	if s.u8 == nil && s.lazy != nil {
		return s.lazy()
	}
	return s.u8
}

func elevation(level int, f []float32) []source {
	return []source{
		scalar("elevation", level, f, ElevMin, ElevMax, "m"),
		{kind: kNormal, f: f, info: LayerInfo{Name: "normals", Format: "rgb8", Min: -1, Max: 1, Level: level}},
	}
}

func vector(name string, level int, v [2][]float32, scale float32, unit string) source {
	return source{kind: kVector, vec: v, scale: scale,
		info: LayerInfo{Name: name, Format: "rgb8", Min: -float64(scale), Max: float64(scale), Unit: unit, Level: level}}
}

func mask(level int, ocean, lake []uint8) source {
	m := make([]uint8, len(ocean))
	for i := range m {
		switch {
		case ocean[i] != 0:
			m[i] = 1
		case lake != nil && lake[i] != 0:
			m[i] = 2
		}
	}
	return category("mask", level, m)
}

func tectonic(level int, elev []float32, plate []uint16, crust, boundary, orogeny []uint8, age []float32) []source {
	s := elevation(level, elev)
	pl := source{kind: kCategory, u16: plate,
		info: LayerInfo{Name: "plate", Format: "gray8", Min: 0, Max: 255, Categorical: true, Level: level}}
	s = append(s, pl, category("crust", level, crust), category("boundary", level, boundary),
		category("orogeny", level, orogeny), scalar("age", level, age, 0, AgeMax, "Myr"))
	return s
}

func sources(out pipeline.Output) []source {
	switch o := out.(type) {
	case *world.Supercontinent:
		return append(elevation(o.Level, o.Elevation), category("crust", o.Level, o.Crust),
			scalar("craton", o.Level, o.Craton, 0, 1, ""))
	case *world.Plates:
		return tectonic(o.Level, o.Elevation, o.Plate, o.Crust, o.Boundary, o.Orogeny, o.Age)
	case *world.Drift:
		return tectonic(o.Level, o.Elevation, o.Plate, o.Crust, o.Boundary, o.Orogeny, o.Age)
	case *world.Surface:
		return elevation(o.Level, o.Elevation)
	case *world.SeaLevel:
		return []source{mask(o.Level, o.Ocean, nil)}
	case *world.Erosion:
		return append(elevation(o.Level, o.Elevation), mask(o.Level, o.Ocean, nil))
	case *world.Climate:
		mean := scalar("temperatureMean", o.Level, o.TempA, TempMin, TempMax, "°C")
		mean.g, mean.mul = o.TempB, 0.5
		annual := scalar("precipitationAnnual", o.Level, o.PrecipA, 0, PrecipMax, "mm/yr")
		annual.g = o.PrecipB
		s := []source{
			scalar("temperatureA", o.Level, o.TempA, TempMin, TempMax, "°C"),
			scalar("temperatureB", o.Level, o.TempB, TempMin, TempMax, "°C"),
			scalar("temperatureWarmest", o.Level, o.TempWarm, TempMin, TempMax, "°C"),
			scalar("temperatureColdest", o.Level, o.TempCold, TempMin, TempMax, "°C"),
			mean,
			scalar("precipitationA", o.Level, o.PrecipA, 0, PrecipMax, "mm/half-yr"),
			scalar("precipitationB", o.Level, o.PrecipB, 0, PrecipMax, "mm/half-yr"),
			annual,
			vector("windA", o.Level, o.WindA, WindScale, "m/s"),
			vector("windB", o.Level, o.WindB, WindScale, "m/s"),
			vector("current", o.Level, o.Current, 1, ""),
			scalar("ice", o.Level, o.Ice, 0, IceMax, "m"),
			derived("koppen", o.Level, func() []uint8 { return koppen.Layer(o) }),
		}
		// How far a day's temperature swings, where the climate knows it.
		if len(o.Swing) == len(o.TempA) {
			s = append(s, scalar("temperatureSwing", o.Level, o.Swing, 0, world.SwingMax, "°C"))
		}
		// The months, where the climate has them. Month 01 starts at the
		// northern spring equinox.
		for m, f := range o.TempMonth {
			s = append(s, scalar(fmt.Sprintf("temperature%02d", m+1), o.Level, f, TempMin, TempMax, "°C"))
		}
		for m, f := range o.PrecipMonth {
			s = append(s, scalar(fmt.Sprintf("precipitation%02d", m+1), o.Level, f, 0, PrecipMonthMax, "mm/month"))
		}
		return s
	case *world.Hydrology:
		q := scalar("discharge", o.Level, o.Discharge, 0, DischargeLogMax, "m³/s")
		q.info.Log = true
		return []source{mask(o.Level, o.Ocean, o.Lake), q}
	case *world.Biomes:
		return []source{category("biome", o.Level, o.Biome)}
	case *world.Habitability:
		// "limit" doubles as the no-data mask: id 0 is water, id 5 unscored land.
		return []source{scalar("habitability", o.Level, o.Filled, 0, 1, ""), category("limit", o.Level, o.Limit)}
	case *world.Resources:
		// "resource" is the one drawn per cell: 0 none, then ore, coal, salt, soil.
		return []source{category("resource", o.Level, o.Kind),
			scalar("ore", o.Level, o.Ore, 0, 1, ""), scalar("coal", o.Level, o.Coal, 0, 1, ""),
			scalar("salt", o.Level, o.Salt, 0, 1, ""), scalar("soil", o.Level, o.Soil, 0, 1, "")}
	case *world.Trade:
		// The wealth index: a country's on its land, more near its rich
		// towns; 0 on water and on land no country holds.
		if len(o.Wealth) == 0 {
			return nil
		}
		return []source{scalar("wealth", o.Level, o.Wealth, 0, world.WealthMax, "")}
	case *world.Nature:
		// "hazard" is the greatest hazard drawn per cell and "ecosystem" the
		// living shore or frozen ground; 0 is none in both.
		return []source{category("hazard", o.Level, o.Hazard), category("ecosystem", o.Level, o.Eco),
			scalar("volcano", o.Level, o.Volcano, 0, 1, ""), scalar("earthquake", o.Level, o.Earthquake, 0, 1, ""),
			scalar("cyclone", o.Level, o.Cyclone, 0, 1, ""), scalar("flood", o.Level, o.Flood, 0, 1, ""),
			scalar("tide", o.Level, o.Tide, 0, world.TideMax, "m")}
	case *world.Countries:
		// Id 0 is water and 255 unclaimed land; everything between is a country.
		s := []source{category("country", o.Level, o.Country)}
		if len(o.Density) == len(o.Country) {
			people := scalar("population", o.Level, o.Density, 0, DensityLogMax, "people/km²")
			people.info.Log = true
			s = append(s, people)
		}
		// Id 0 is water and 255 land without a culture; everything between is a culture.
		if len(o.Culture) == len(o.Country) {
			s = append(s, category("culture", o.Level, o.Culture))
		}
		return s
	case *world.Faiths:
		// One layer per step, as the eras: 0 water, 255 land no faith holds,
		// and between them the faith's id.
		s := make([]source, len(o.Steps))
		for e := range o.Steps {
			s[e] = derived(FaithLayer(e), o.Level, func() []uint8 { return o.StepIDs(e) })
		}
		return s
	case *world.Chronicle:
		// As the country layer, but land two countries quarrel over has the
		// id of its dispute: those follow the country ids.
		// "dialect" is who speaks what: 0 water, 255 land without a
		// language, and between them the id of the dialect.
		var s []source
		if len(o.Country) > 0 {
			s = append(s, derived("diplomacy", o.Level, o.DiplomacyIDs))
		}
		if len(o.Dialect) > 0 {
			s = append(s, category("dialect", o.Level, o.Dialect))
		}
		return s
	case *world.History:
		// One layer per era, as the country layer: 0 water, 255 land no state
		// holds, and between them each state's id in that era.
		s := make([]source, len(o.Eras))
		for e := range o.Eras {
			s[e] = derived(EraLayer(e), o.Level, func() []uint8 { return o.EraIDs(e) })
		}
		return s
	}
	return nil
}

// EraLayer names the layer of one era of the history: "era00", "era01"…
func EraLayer(e int) string { return fmt.Sprintf("era%02d", e) }

// FaithLayer names the layer of a step of the faiths: "faith00", "faith01"…
func FaithLayer(e int) string { return fmt.Sprintf("faith%02d", e) }

// Layers lists what can be rendered from a stage output.
func Layers(out pipeline.Output) []LayerInfo {
	var infos []LayerInfo
	for _, s := range sources(out) {
		infos = append(infos, s.info)
	}
	return infos
}

func checkSize(w int) error {
	if w < 16 || w > 8192 || w%2 != 0 {
		return fmt.Errorf("size must be an even number between 16 and 8192")
	}
	return nil
}

// Render produces one layer as PNG, `size` pixels wide and size/2 high.
// radiusKm is the planet's radius.
func Render(out pipeline.Output, radiusKm float64, layer string, size int) ([]byte, error) {
	if err := checkSize(size); err != nil {
		return nil, err
	}
	for _, s := range sources(out) {
		if s.info.Name == layer {
			s.radiusKm = radiusKm
			return encode(raster(s, size))
		}
	}
	return nil, fmt.Errorf("layer %q is not available from this stage", layer)
}

// Heightmap renders the terrain for use outside the app: a 16-bit greyscale
// PNG, `size` pixels wide, of the height against sea level. Black is ElevMin,
// white ElevMax, and the shore sits exactly halfway.
func Heightmap(level int, elev []float32, sea float32, size int) ([]byte, error) {
	if err := checkSize(size); err != nil {
		return nil, err
	}
	rel := make([]float32, len(elev))
	for i, e := range elev {
		rel[i] = e - sea
	}
	return encode(raster(scalar("height", level, rel, ElevMin, ElevMax, "m"), size))
}

// RenderFrame renders one drift snapshot: elevation, plate or crust.
func RenderFrame(f *world.Frame, level int, layer string, width int) ([]byte, error) {
	if err := checkSize(width); err != nil {
		return nil, err
	}
	var s source
	switch layer {
	case "elevation":
		e := make([]float32, len(f.Elevation))
		for i, v := range f.Elevation {
			e[i] = float32(v)
		}
		s = scalar("elevation", level, e, ElevMin, ElevMax, "m")
	case "plate":
		s = source{kind: kCategory, u16: f.Plate, info: LayerInfo{Name: "plate", Format: "gray8", Level: level}}
	case "crust":
		s = category("crust", level, f.Crust)
	default:
		return nil, fmt.Errorf("frames carry elevation, plate and crust, not %q", layer)
	}
	return encode(raster(s, width))
}

func encode(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CellNormals returns the exaggerated terrain normal per cell, in world
// space, on a planet of the given radius.
func CellNormals(g *grid.Grid, radiusKm float64, elev []float32) []geo.Vec3 {
	n := make([]geo.Vec3, g.N)
	metresPerRadian := radiusKm * 1000
	par.For(g.N, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			slope := g.Gradient(elev, i).Scale(NormalExaggeration / metresPerRadian)
			n[i] = g.Pos[i].Sub(slope).Norm()
		}
	})
	return n
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func nearest(w [3]float32) int {
	k := 0
	if w[1] > w[k] {
		k = 1
	}
	if w[2] > w[k] {
		k = 2
	}
	return k
}

// majority picks the category id for a pixel inside a grid triangle: the id
// that carries the most barycentric weight. Ids cannot be blended, but where
// two corners share one their weights add up, so a border runs straight
// between edge midpoints instead of zigzagging around every cell.
func majority(id [3]int, w [3]float32) int {
	best, most := id[0], float32(-1)
	for i := range id {
		sum := w[i]
		for j := range id {
			if j != i && id[j] == id[i] {
				sum += w[j]
			}
		}
		if sum > most {
			best, most = id[i], sum
		}
	}
	return best
}

func raster(s source, w int) image.Image {
	h := w / 2
	g := grid.Get(s.info.Level)
	rows := g.PixelRows(w, h)
	switch s.kind {
	case kScalar:
		img := image.NewGray16(image.Rect(0, 0, w, h))
		lo, span := s.info.Min, s.info.Max-s.info.Min
		par.Do(h, func(y int) {
			vert, wts, done := rows.Row(y)
			defer done()
			for x := 0; x < w; x++ {
				px := y*w + x
				v, wt := vert[x], wts[x]
				val := s.f[v[0]]*wt[0] + s.f[v[1]]*wt[1] + s.f[v[2]]*wt[2]
				if s.g != nil {
					val += s.g[v[0]]*wt[0] + s.g[v[1]]*wt[1] + s.g[v[2]]*wt[2]
				}
				fv := float64(val * s.mul)
				if s.info.Log {
					fv = math.Log10(1 + math.Max(0, fv))
				}
				q := uint16(clamp01((fv-lo)/span)*65535 + 0.5)
				img.Pix[2*px], img.Pix[2*px+1] = uint8(q>>8), uint8(q)
			}
		})
		return img
	case kCategory:
		img := image.NewGray(image.Rect(0, 0, w, h))
		u8 := s.ids()
		par.Do(h, func(y int) {
			vert, wts, done := rows.Row(y)
			defer done()
			for x := 0; x < w; x++ {
				px := y*w + x
				v := vert[x]
				var id [3]int
				for k := range id {
					if s.u16 != nil {
						id[k] = int(min(s.u16[v[k]], 255))
					} else {
						id[k] = int(u8[v[k]])
					}
				}
				img.Pix[px] = uint8(majority(id, wts[x]))
			}
		})
		return img
	case kVector:
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		par.Do(h, func(y int) {
			vert, wts, done := rows.Row(y)
			defer done()
			for x := 0; x < w; x++ {
				px := y*w + x
				v, wt := vert[x], wts[x]
				e := float64(s.vec[0][v[0]]*wt[0]+s.vec[0][v[1]]*wt[1]+s.vec[0][v[2]]*wt[2]) / float64(s.scale)
				n := float64(s.vec[1][v[0]]*wt[0]+s.vec[1][v[1]]*wt[1]+s.vec[1][v[2]]*wt[2]) / float64(s.scale)
				img.Pix[4*px] = uint8(clamp01(e*0.5+0.5)*255 + 0.5)
				img.Pix[4*px+1] = uint8(clamp01(n*0.5+0.5)*255 + 0.5)
				img.Pix[4*px+2] = uint8(clamp01(math.Hypot(e, n))*255 + 0.5)
				img.Pix[4*px+3] = 255
			}
		})
		return img
	default: // kNormal
		normals := CellNormals(g, s.radiusKm, s.f)
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		par.Do(h, func(y int) {
			vert, wts, done := rows.Row(y)
			defer done()
			for x := 0; x < w; x++ {
				px := y*w + x
				v, wt := vert[x], wts[x]
				n := normals[v[0]].Scale(float64(wt[0])).Add(normals[v[1]].Scale(float64(wt[1]))).
					Add(normals[v[2]].Scale(float64(wt[2]))).Norm()
				img.Pix[4*px] = uint8(clamp01(n.X*0.5+0.5)*255 + 0.5)
				img.Pix[4*px+1] = uint8(clamp01(n.Y*0.5+0.5)*255 + 0.5)
				img.Pix[4*px+2] = uint8(clamp01(n.Z*0.5+0.5)*255 + 0.5)
				img.Pix[4*px+3] = 255
			}
		})
		return img
	}
}
