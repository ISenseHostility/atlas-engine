package region

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"

	"planet/internal/par"
	"planet/internal/world"
)

// Layers are the pictures a region is drawn as. "borders" is transparent but
// for the country borders, to lay over any of the others.
var Layers = []string{"terrain", "biome", "temperature", "precipitation", "borders", "farmland"}

type rgb [3]float64

func mix(a, b rgb, t float64) rgb {
	t = clamp(t, 0, 1)
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// ramp5 spreads five colours evenly over 0…1, as the browser's shaders do.
func ramp5(t float64, c ...rgb) rgb {
	t = clamp(t, 0, 1) * 4
	k := min(int(t), 3)
	return mix(c[k], c[k+1], t-float64(k))
}

// The colours below match frontend/src/shaders/shading.glsl, so a region
// looks like the planet it came from.

func landColor(h float64) rgb {
	c := mix(rgb{0.33, 0.50, 0.27}, rgb{0.50, 0.60, 0.32}, smoothstep(0, 300, h))
	c = mix(c, rgb{0.74, 0.70, 0.44}, smoothstep(300, 900, h))
	c = mix(c, rgb{0.63, 0.51, 0.37}, smoothstep(900, 1800, h))
	c = mix(c, rgb{0.52, 0.44, 0.40}, smoothstep(1800, 3200, h))
	c = mix(c, rgb{0.86, 0.86, 0.86}, smoothstep(3200, 4800, h))
	return mix(c, rgb{1, 1, 1}, smoothstep(4800, 6500, h))
}

func seaColor(depth float64) rgb {
	c := mix(rgb{0.47, 0.72, 0.86}, rgb{0.27, 0.54, 0.79}, smoothstep(0, 200, depth))
	c = mix(c, rgb{0.13, 0.33, 0.63}, smoothstep(200, 2000, depth))
	c = mix(c, rgb{0.07, 0.20, 0.46}, smoothstep(2000, 4500, depth))
	return mix(c, rgb{0.02, 0.06, 0.22}, smoothstep(4500, 8000, depth))
}

var lakeColor = rgb{0.36, 0.62, 0.84}

func temperatureColor(t float64) rgb {
	return ramp5((t+40)/80, rgb{0.27, 0.12, 0.52}, rgb{0.24, 0.47, 0.82}, rgb{0.80, 0.92, 0.88}, rgb{0.97, 0.83, 0.36}, rgb{0.72, 0.13, 0.10})
}

func precipitationColor(mm float64) rgb {
	return ramp5(math.Sqrt(math.Max(mm, 0)/4000), rgb{0.87, 0.74, 0.52}, rgb{0.86, 0.84, 0.56}, rgb{0.45, 0.72, 0.45},
		rgb{0.13, 0.48, 0.60}, rgb{0.20, 0.12, 0.50})
}

func hexColor(s string) rgb {
	var r, g, b int
	fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	return rgb{float64(r) / 255, float64(g) / 255, float64(b) / 255}
}

// shadeExaggeration lifts the relief for the hillshade, as shaded relief maps
// do: at true scale a valley a few hundred metres deep barely shows.
const shadeExaggeration = 3.0

// shade is the hillshade of every pixel, about 1 on flat ground: lit from the
// north-west, 45° up.
func (r *Region) shade() []float64 {
	w := r.Size
	out := make([]float64, w*w)
	step := 2 * r.KmPerPixel * 1000 / shadeExaggeration // m between the two pixels differenced
	light := [3]float64{-0.5, 0.5, math.Sqrt(0.5)}
	flat := light[2]
	par.Do(w, func(y int) {
		for x := 0; x < w; x++ {
			at := func(xx, yy int) float64 {
				xx, yy = max(0, min(w-1, xx)), max(0, min(w-1, yy))
				return math.Max(float64(r.Surface[yy*w+xx]), 0)
			}
			dx := (at(x+1, y) - at(x-1, y)) / step
			dy := (at(x, y-1) - at(x, y+1)) / step // north up
			nx, ny, nz := -dx, -dy, 1.0
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			out[y*w+x] = (nx*light[0] + ny*light[1] + nz*light[2]) / l / flat
		}
	})
	return out
}

// Picture draws one of the Layers as a PNG, Size pixels a side. Pictures are
// kept, so a layer is drawn once.
func (r *Region) Picture(layer string) ([]byte, error) {
	r.mu.Lock()
	if p, ok := r.pictures[layer]; ok {
		r.mu.Unlock()
		return p, nil
	}
	r.mu.Unlock()
	img, err := r.paint(layer)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.pictures[layer] = buf.Bytes()
	r.mu.Unlock()
	return buf.Bytes(), nil
}

func (r *Region) paint(layer string) (image.Image, error) {
	w := r.Size
	img := image.NewNRGBA(image.Rect(0, 0, w, w))
	put := func(i int, c rgb, a float64) {
		img.Pix[4*i] = uint8(clamp(c[0], 0, 1)*255 + 0.5)
		img.Pix[4*i+1] = uint8(clamp(c[1], 0, 1)*255 + 0.5)
		img.Pix[4*i+2] = uint8(clamp(c[2], 0, 1)*255 + 0.5)
		img.Pix[4*i+3] = uint8(clamp(a, 0, 1)*255 + 0.5)
	}
	if layer == "borders" {
		if r.Country == nil {
			return img, nil
		}
		ink := rgb{0.12, 0.07, 0.05}
		for i, id := range r.Country {
			if id == world.CountryWater {
				continue
			}
			x, y := i%w, i/w
			for _, j := range [4]int{i - 1, i + 1, i - w, i + w} {
				if (j == i-1 && x == 0) || (j == i+1 && x == w-1) || j < 0 || j >= w*w {
					continue
				}
				if o := r.Country[j]; o != world.CountryWater && o != id {
					put(i, ink, 0.85)
					break
				}
			}
			_ = y
		}
		return img, nil
	}
	if layer == "farmland" {
		if r.Farm == nil {
			return img, nil
		}
		// A patchwork: fields a few pixels across, each ploughed its own way
		// and sown its own crop, clear between the furrows.
		block := max(6, int(math.Round(2.5/r.KmPerPixel)))
		crops := [4]rgb{{0.86, 0.78, 0.42}, {0.66, 0.74, 0.36}, {0.78, 0.66, 0.38}, {0.56, 0.68, 0.34}}
		for i, f := range r.Farm {
			if f == 0 {
				continue
			}
			x, y := i%w, i/w
			bx, by := x/block, y/block
			c := crops[int(speck(bx, by, 0xFA53)*4)%4]
			a := 0.5
			// The hedge between two fields, and the furrows inside one: along the rows in half the fields, down the columns in the rest.
			furrow := y
			if speck(bx, by, 0x51DE) < 0.5 {
				furrow = x
			}
			if x%block == 0 || y%block == 0 {
				c, a = rgb{0.3, 0.36, 0.2}, 0.3
			} else if furrow%3 == 0 {
				a = 0.4
			}
			put(i, c, a)
		}
		return img, nil
	}
	var biome map[uint8]rgb
	switch layer {
	case "terrain", "temperature", "precipitation":
	case "biome":
		biome = map[uint8]rgb{}
		for _, b := range r.BiomeTable {
			biome[uint8(b.ID)] = hexColor(b.Color)
		}
	default:
		return nil, fmt.Errorf("a region has no layer %q", layer)
	}
	sh := r.shade()
	par.For(w*w, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			h := float64(r.Height[i])
			water := r.Ocean[i] != 0 || r.Lake[i] != 0
			s := sh[i]
			var c rgb
			switch layer {
			case "terrain":
				switch {
				case r.Ocean[i] != 0:
					c = seaColor(-h)
				case r.Lake[i] != 0:
					c = mix(lakeColor, seaColor(float64(r.Surface[i])-h), 0.35)
				default:
					c = landColor(h)
					if ice := float64(r.Ice[i]); ice > 0 {
						c = mix(c, rgb{0.93, 0.96, 1}, smoothstep(0, 200, ice))
					}
				}
			case "biome":
				switch {
				case r.Ocean[i] != 0:
					c = seaColor(-h)
				case r.Lake[i] != 0:
					c = lakeColor
				default:
					c = biome[r.Biome[i]]
				}
			case "temperature":
				c = temperatureColor(float64(r.TempMean[i]))
			case "precipitation":
				c = precipitationColor(float64(r.Precip[i]))
			}
			if water {
				s = 1 + 0.15*(s-1)
			} else if layer != "terrain" {
				s = 1 + 0.6*(s-1)
			}
			c = rgb{c[0] * s, c[1] * s, c[2] * s}
			put(i, c, 1)
		}
	})
	return img, nil
}

// Heightmap is the region's ground as a 16-bit greyscale PNG, like the
// world's: −12,000 m black, +12,000 m white, the shore at mid-grey.
func (r *Region) Heightmap() ([]byte, error) {
	w := r.Size
	img := image.NewGray16(image.Rect(0, 0, w, w))
	for i, h := range r.Height {
		v := uint16(clamp((float64(h)+12000)/24000, 0, 1)*65535 + 0.5)
		img.Pix[2*i], img.Pix[2*i+1] = uint8(v>>8), uint8(v)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SurfaceMap is what the region looks like from above, as a 16-bit greyscale
// PNG scaled like the Heightmap: the ground on land, the water's level on a
// lake, and the sea flat at 0 m. It is what a relief model is shaped from.
func (r *Region) SurfaceMap() ([]byte, error) {
	r.mu.Lock()
	if p, ok := r.pictures["surface"]; ok {
		r.mu.Unlock()
		return p, nil
	}
	r.mu.Unlock()
	w := r.Size
	img := image.NewGray16(image.Rect(0, 0, w, w))
	for i, h := range r.Surface {
		if r.Ocean[i] != 0 {
			h = 0
		}
		v := uint16(clamp((float64(h)+12000)/24000, 0, 1)*65535 + 0.5)
		img.Pix[2*i], img.Pix[2*i+1] = uint8(v>>8), uint8(v)
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.pictures["surface"] = buf.Bytes()
	r.mu.Unlock()
	return buf.Bytes(), nil
}

// Probe is what the region holds at one pixel.
type Probe struct {
	X, Y      int     `json:"-"`
	Lon       float64 `json:"lon"`
	Lat       float64 `json:"lat"`
	Height    float64 `json:"height"` // m against sea level: the ground
	Water     string  `json:"water,omitempty"`
	Depth     float64 `json:"depth,omitempty"` // m of water over the ground
	TempMean  float64 `json:"tempMean"`
	TempWarm  float64 `json:"tempWarm"`
	TempCold  float64 `json:"tempCold"`
	Precip    float64 `json:"precip"` // mm a year
	Biome     string  `json:"biome"`
	Discharge float64 `json:"discharge,omitempty"` // m³/s, where a stream of some size runs
	Ice       float64 `json:"ice,omitempty"`
	Country   string  `json:"country,omitempty"`
	Culture   string  `json:"culture,omitempty"`
	Density   float64 `json:"density,omitempty"` // people per km²
}

// At reads a pixel; ok is false off the raster.
func (r *Region) At(x, y int) (Probe, bool) {
	w := r.Size
	if x < 0 || y < 0 || x >= w || y >= w {
		return Probe{}, false
	}
	i := y*w + x
	p := Probe{X: x, Y: y, Height: math.Round(float64(r.Height[i])) + 0, // + 0: never −0
		TempMean: round1(r.TempMean[i]), TempWarm: round1(r.TempWarm[i]), TempCold: round1(r.TempCold[i]),
		Precip: math.Round(float64(r.Precip[i])), Ice: math.Round(float64(r.Ice[i]))}
	p.Lon, p.Lat = r.LonLat(float64(x)+0.5, float64(y)+0.5)
	p.Lon, p.Lat = math.Round(p.Lon*1000)/1000, math.Round(p.Lat*1000)/1000
	switch {
	case r.Ocean[i] != 0:
		p.Water, p.Depth = "sea", math.Round(-float64(r.Height[i]))
	case r.Lake[i] != 0:
		p.Water, p.Depth = "lake", math.Round(float64(r.Surface[i]-r.Height[i]))
	}
	if q := float64(r.Discharge[i]); p.Water == "" && q >= 0.1 {
		p.Discharge = math.Round(q*10) / 10
	}
	for _, b := range r.BiomeTable {
		if uint8(b.ID) == r.Biome[i] {
			p.Biome = b.Name
			break
		}
	}
	if c := r.countries; c != nil && r.Country != nil {
		if id := int(r.Country[i]); id != int(world.CountryWater) && id != int(world.CountryUnclaimed) {
			for _, row := range c.Table {
				if row.ID == id {
					p.Country = row.Name
					break
				}
			}
		}
		if r.Culture != nil {
			if id := int(r.Culture[i]); id >= 1 && id <= len(c.Cultures) {
				p.Culture = c.Cultures[id-1].Name
			}
		}
		if r.Density != nil {
			p.Density = math.Round(float64(r.Density[i])*10) / 10
		}
	}
	return p, true
}

func round1(v float32) float64 { return math.Round(float64(v)*10) / 10 }
