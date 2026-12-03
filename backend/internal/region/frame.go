// Package region is the regional zoom: it takes a square of the finished
// planet and works it out again on a raster far finer than the world's grid.
//
// The world's surface grid is about 28 km between cells on an Earth-size
// planet, which is what keeps small islands, lakes, falls and summits off
// its map. A region of a few hundred km on a raster of 768 pixels gets close
// to 1 km a pixel. Its terrain is the world's, interpolated, with the
// detail under the world's grid added as noise and then worn by rivers; its
// climate is the world's, corrected for the finer heights; its biomes come
// from the same table. It is drawn from the world and never fed back.
package region

import (
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
)

// Limits of a request.
const (
	MinSizeKm = 100.0
	MaxSizeKm = 3000.0
	// A region is at most this share of the planet's radius across, so the
	// gnomonic frame never stretches more than about 6 % toward its corners.
	maxSizeOfRadius = 0.5
	DefaultSize     = 768
	DefaultSizeKm   = 600.0
)

// Sizes are the rasters a region comes in, pixels a side.
var Sizes = []int{512, 768, 1024}

// Request asks for one region: its centre in degrees, its width in km and
// its raster in pixels a side.
type Request struct {
	Lon    float64 `json:"lon"`
	Lat    float64 `json:"lat"`
	SizeKm float64 `json:"sizeKm"`
	Size   int     `json:"size"`
}

// Normalize clamps a request to what a planet of the given radius allows.
func (r Request) Normalize(radiusKm float64) Request {
	if math.IsNaN(r.Lon) || math.IsInf(r.Lon, 0) {
		r.Lon = 0
	}
	if math.IsNaN(r.Lat) || math.IsInf(r.Lat, 0) {
		r.Lat = 0
	}
	r.Lon = math.Mod(math.Mod(r.Lon+180, 360)+360, 360) - 180
	r.Lat = math.Max(-90, math.Min(90, r.Lat))
	if r.SizeKm <= 0 || math.IsNaN(r.SizeKm) {
		r.SizeKm = DefaultSizeKm
	}
	r.SizeKm = math.Max(MinSizeKm, math.Min(MaxLimitKm(radiusKm), r.SizeKm))
	r.SizeKm = math.Round(r.SizeKm)
	// Rounded to a thousandth of a degree, about 100 m: two clicks a hair
	// apart are the same region.
	r.Lon = math.Round(r.Lon*1000) / 1000
	r.Lat = math.Round(r.Lat*1000) / 1000
	ok := false
	for _, s := range Sizes {
		ok = ok || s == r.Size
	}
	if !ok {
		r.Size = DefaultSize
	}
	return r
}

// MaxLimitKm is the widest region a planet of the given radius allows.
func MaxLimitKm(radiusKm float64) float64 {
	return math.Max(MinSizeKm, math.Min(MaxSizeKm, math.Floor(maxSizeOfRadius*radiusKm)))
}

// Frame places a region's raster on the planet: a gnomonic projection about
// the centre, x running east and y south, pixel centres at whole numbers + ½.
type Frame struct {
	Lon        float64 `json:"lon"` // the centre, degrees
	Lat        float64 `json:"lat"`
	SizeKm     float64 `json:"sizeKm"`
	Size       int     `json:"size"`       // pixels a side
	KmPerPixel float64 `json:"kmPerPixel"` // at the centre
	RadiusKm   float64 `json:"radiusKm"`

	center, east, north geo.Vec3
	half                float64 // tan of half the angle across
}

// NewFrame sets up the projection of a normalized request.
func NewFrame(r Request, radiusKm float64) *Frame {
	f := &Frame{Lon: r.Lon, Lat: r.Lat, SizeKm: r.SizeKm, Size: r.Size, RadiusKm: radiusKm}
	f.center = geo.FromLonLat(r.Lon*math.Pi/180, r.Lat*math.Pi/180)
	f.east = geo.East(f.center)
	f.north = f.center.Cross(f.east).Norm()
	f.half = math.Tan(r.SizeKm / 2 / radiusKm)
	f.KmPerPixel = r.SizeKm / float64(r.Size)
	return f
}

// Dir is the point on the unit sphere under raster position (x, y); the
// centre of pixel (i, j) is (i + ½, j + ½).
func (f *Frame) Dir(x, y float64) geo.Vec3 {
	n := float64(f.Size)
	u := (x/n*2 - 1) * f.half
	v := (1 - y/n*2) * f.half
	return f.center.Add(f.east.Scale(u)).Add(f.north.Scale(v)).Norm()
}

// Pixel is the raster position of a point on the unit sphere. ok is false
// for a point on the far half of the planet, which has none.
func (f *Frame) Pixel(p geo.Vec3) (x, y float64, ok bool) {
	d := p.Dot(f.center)
	if d <= 1e-6 {
		return 0, 0, false
	}
	u := p.Dot(f.east) / d
	v := p.Dot(f.north) / d
	n := float64(f.Size)
	return (u/f.half + 1) / 2 * n, (1 - v/f.half) / 2 * n, true
}

// PixelDeg is Pixel for a longitude and latitude in degrees.
func (f *Frame) PixelDeg(lon, lat float64) (x, y float64, ok bool) {
	return f.Pixel(geo.FromLonLat(lon*math.Pi/180, lat*math.Pi/180))
}

// Inside reports whether a raster position lies on the raster.
func (f *Frame) Inside(x, y float64) bool {
	n := float64(f.Size)
	return x >= 0 && y >= 0 && x < n && y < n
}

// LonLat is the longitude and latitude in degrees under a raster position.
func (f *Frame) LonLat(x, y float64) (float64, float64) {
	lon, lat := geo.LonLat(f.Dir(x, y))
	return lon * 180 / math.Pi, lat * 180 / math.Pi
}

// Corners are the four corners of the raster in degrees, clockwise from the
// north-west.
func (f *Frame) Corners() [4][2]float64 {
	n := float64(f.Size)
	var out [4][2]float64
	for k, c := range [4][2]float64{{0, 0}, {n, 0}, {n, n}, {0, n}} {
		out[k][0], out[k][1] = f.LonLat(c[0], c[1])
	}
	return out
}

// graph builds the raster as a grid: every pixel a cell, linked to its eight
// neighbours, with the true distances between their centres. Flow routing
// and gradients written for the icosphere then run on it as they are.
func (f *Frame) graph() *grid.Grid {
	w := f.Size
	n := w * w
	g := &grid.Grid{Level: -1, N: n, Pos: make([]geo.Vec3, n), NbrOff: make([]int32, n+1), Area: make([]float32, n)}
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			g.Pos[i] = f.Dir(float64(i%w)+0.5, float64(i/w)+0.5)
		}
	})
	// Counter-clockwise seen from outside: east, north-east, north, …
	steps := [8][2]int{{1, 0}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}, {0, 1}, {1, 1}}
	for i := 0; i < n; i++ {
		x, y := i%w, i/w
		d := int32(0)
		for _, s := range steps {
			if xx, yy := x+s[0], y+s[1]; xx >= 0 && yy >= 0 && xx < w && yy < w {
				d++
			}
		}
		g.NbrOff[i+1] = g.NbrOff[i] + d
	}
	total := int(g.NbrOff[n])
	g.Nbr = make([]int32, total)
	g.Dist = make([]float32, total)
	g.EdgeLen = make([]float32, total)
	par.For(n, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			x, y := i%w, i/w
			k := g.NbrOff[i]
			for si, s := range steps {
				xx, yy := x+s[0], y+s[1]
				if xx < 0 || yy < 0 || xx >= w || yy >= w {
					continue
				}
				j := yy*w + xx
				g.Nbr[k] = int32(j)
				g.Dist[k] = float32(geo.Dist(g.Pos[i], g.Pos[j]))
				// The shared edge of a square pixel with its side neighbours;
				// diagonal neighbours only touch at a corner.
				if si%2 == 0 {
					g.EdgeLen[k] = g.Dist[k]
				}
				k++
			}
			// Area: the pixel's width times its height on the sphere.
			wx := geo.Dist(f.Dir(float64(x), float64(y)+0.5), f.Dir(float64(x+1), float64(y)+0.5))
			wy := geo.Dist(f.Dir(float64(x)+0.5, float64(y)), f.Dir(float64(x)+0.5, float64(y+1)))
			g.Area[i] = float32(wx * wy)
		}
	})
	sum, cnt := 0.0, 0
	for k, d := range g.Dist {
		if g.EdgeLen[k] > 0 {
			sum += float64(d)
			cnt++
		}
	}
	g.Spacing = sum / float64(max(cnt, 1))
	return g
}
