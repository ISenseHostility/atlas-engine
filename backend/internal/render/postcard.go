package render

import (
	"image"
	"math"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/par"
	"planet/internal/world"
)

// The size of a postcard: what chat apps and social sites expect of a link's picture.
const (
	PostcardWidth  = 1200
	PostcardHeight = 630
)

// The colour behind the planet; --bg in the frontend's style.css.
var space = rgb{9.0 / 255, 14.0 / 255, 21.0 / 255}

// facing is the point of the planet a postcard looks straight at: the middle
// of the land, kept near the equator so that both poles stay in view.
func facing(g *grid.Grid, elev []float32, sea float32, ocean []uint8) geo.Vec3 {
	var mean geo.Vec3
	for i := 0; i < g.N; i++ {
		if (ocean == nil && elev[i] >= sea) || (ocean != nil && ocean[i] == 0) {
			mean = mean.Add(g.Pos[i].Scale(float64(g.Area[i])))
		}
	}
	lon, lat := 0.0, 0.3
	if mean.Len() > 1e-9 {
		lon, lat = geo.LonLat(mean.Norm())
		lat = math.Max(-0.45, math.Min(0.6, lat))
	}
	return geo.FromLonLat(lon, lat)
}

// grain is a fixed pseudo-random number in 0…1 for a pixel.
func grain(x, y int) float64 {
	n := uint32(x)*374761393 + uint32(y)*668265263
	n = (n ^ (n >> 13)) * 1274126177
	return float64((n^(n>>16))&0xffffff) / 0xffffff
}

// Postcard renders the planet as seen from space, for the picture a shared
// link shows: a globe lit from the upper left on the app's dark background,
// turned so that the land faces the viewer. Biome colours when a biome layer
// is given, else hypsometric tints. Ocean, lake and biome slices may be nil.
func Postcard(level int, radiusKm float64, elev []float32, sea float32, ocean, biome []uint8, table []world.BiomeDef, lake []uint8) []byte {
	const flatW, flatH = 2048, 1024
	flat, water := paint(flatW, level, radiusKm, elev, sea, ocean, biome, table, lake)
	centre := facing(grid.Get(level), elev, sea, ocean)
	right, up := geo.East(centre), geo.North(centre)
	sun := geo.Vec3{X: -0.55, Y: 0.50, Z: 0.67}.Norm() // right, up, toward the viewer

	// The flat picture at a point of the planet, between its four nearest pixels.
	sample := func(p geo.Vec3) (rgb, float64) {
		lon, lat := geo.LonLat(p)
		fx := (lon+math.Pi)/(2*math.Pi)*flatW - 0.5
		fy := math.Max(0, math.Min(flatH-1, (math.Pi/2-lat)/math.Pi*flatH-0.5))
		x0, y0 := int(math.Floor(fx)), min(int(fy), flatH-2)
		tx, ty := fx-float64(x0), fy-float64(y0)
		var col rgb
		wet := 0.0
		for k := 0; k < 4; k++ {
			x, y := ((x0+k&1)%flatW+flatW)%flatW, y0+k>>1
			w := tx
			if k&1 == 0 {
				w = 1 - tx
			}
			if k>>1 == 0 {
				w *= 1 - ty
			} else {
				w *= ty
			}
			px := y*flatW + x
			for c := 0; c < 3; c++ {
				col[c] += w * float64(flat.Pix[4*px+c]) / 255
			}
			if water[px] {
				wet += w
			}
		}
		return col, wet
	}

	const w, h = PostcardWidth, PostcardHeight
	cx, cy, radius := float64(w)/2, float64(h)/2, 0.42*float64(h)
	air := rgb{0.55, 0.72, 0.95}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	par.Do(h, func(y int) {
		for x := 0; x < w; x++ {
			var sum rgb
			// Four samples to a pixel, so the planet's edge comes out smooth.
			for k := 0; k < 4; k++ {
				nx := (float64(x) + 0.25 + 0.5*float64(k&1) - cx) / radius
				ny := (cy - float64(y) - 0.25 - 0.5*float64(k>>1)) / radius
				r2 := nx*nx + ny*ny
				col := space
				if r2 <= 1 {
					nz := math.Sqrt(1 - r2)
					p := right.Scale(nx).Add(up.Scale(ny)).Add(centre.Scale(nz))
					ground, wet := sample(p)
					light := clamp01(1.15*(nx*sun.X+ny*sun.Y+nz*sun.Z) + 0.12)
					for c := 0; c < 3; c++ {
						col[c] = ground[c] * (0.07 + 0.98*light)
					}
					// The sun glints off open water.
					half := geo.Vec3{X: sun.X, Y: sun.Y, Z: sun.Z + 1}.Norm()
					glint := 0.35 * wet * math.Pow(math.Max(0, nx*half.X+ny*half.Y+nz*half.Z), 50)
					// A thin atmosphere toward the limb, on the lit side.
					rim := 0.5 * math.Pow(1-nz, 3) * (0.2 + 0.8*light)
					for c := 0; c < 3; c++ {
						col[c] = col[c] + (air[c]-col[c])*rim + glint
					}
				} else {
					// The glow of the air just outside the limb, brighter toward the sun.
					r := math.Sqrt(r2)
					lit := clamp01(0.3 + 0.9*(nx*sun.X+ny*sun.Y)/r)
					glow := 0.5 * lit * math.Exp(-(r-1)/0.03)
					col = rgb{col[0] + 0.20*glow, col[1] + 0.40*glow, col[2] + 0.85*glow}
				}
				for c := 0; c < 3; c++ {
					sum[c] += col[c] / 4
				}
			}
			// A few faint stars, never on the planet.
			if dx, dy := float64(x)-cx, float64(y)-cy; dx*dx+dy*dy > 1.1*radius*1.1*radius && grain(x, y) < 0.0009 {
				star := 0.25 + 0.5*grain(y, x)
				sum = rgb{sum[0] + star, sum[1] + star, sum[2] + star}
			}
			put(img, y*w+x, sum)
		}
	})
	b, _ := encode(img)
	return b
}
