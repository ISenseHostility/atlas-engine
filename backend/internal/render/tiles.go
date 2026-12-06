package render

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"

	"planet/internal/world"
)

// Map tiles: the world cut into the squares web maps are made of. A tile is
// TileSize pixels a side in the Web Mercator projection; zoom z has 2^z of
// them each way, numbered x from the antimeridian eastwards and y from the
// north down (the XYZ scheme of Leaflet, MapLibre and OpenStreetMap).

// TileSize is the side of a tile in pixels.
const TileSize = 256

// MaxTileZoom is the deepest zoom tiles are cut at: 4,096 tiles across.
const MaxTileZoom = 6

// MercatorLimit is the latitude Web Mercator reaches, north and south: where
// the world becomes a square.
const MercatorLimit = 85.0511287798066

// Flat is the world drawn flat in colour, as Preview draws it: an
// equirectangular picture width pixels across and half as high.
func Flat(width, level int, radiusKm float64, elev []float32, sea float32, ocean, biome []uint8, table []world.BiomeDef, lake []uint8) *image.NRGBA {
	img, _ := paint(width, level, radiusKm, elev, sea, ocean, biome, table, lake)
	return img
}

// TileLat is the latitude, in degrees, of a height on the Mercator square at
// zoom z: y counts tiles from the north edge, and need not be whole.
func TileLat(z int, y float64) float64 {
	n := float64(int(1) << z)
	return math.Atan(math.Sinh(math.Pi*(1-2*y/n))) * 180 / math.Pi
}

// Pyramid cuts tiles out of an equirectangular picture of the whole world.
// It keeps the picture at half, a quarter… of its size too, so a tile that
// shows much of the world is cut from a picture about as coarse as itself.
type Pyramid struct {
	mips []*image.NRGBA // the picture, then each half as wide as the one before
}

// NewPyramid makes ready to cut tiles from src, which spans 180° W to 180° E
// and 90° N to 90° S.
func NewPyramid(src *image.NRGBA) *Pyramid {
	p := &Pyramid{mips: []*image.NRGBA{src}}
	for m := src; m.Rect.Dx() > TileSize && m.Rect.Dx()%2 == 0 && m.Rect.Dy()%2 == 0; {
		m = halve(m)
		p.mips = append(p.mips, m)
	}
	return p
}

// halve is a picture at half its size: each pixel the mean of four.
func halve(src *image.NRGBA) *image.NRGBA {
	w, h := src.Rect.Dx()/2, src.Rect.Dy()/2
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		a := src.Pix[(2*y)*src.Stride:]
		b := src.Pix[(2*y+1)*src.Stride:]
		o := out.Pix[y*out.Stride:]
		for x := 0; x < w; x++ {
			for c := 0; c < 4; c++ {
				o[4*x+c] = uint8((int(a[8*x+c]) + int(a[8*x+4+c]) + int(b[8*x+c]) + int(b[8*x+4+c]) + 2) / 4)
			}
		}
	}
	return out
}

// Tile is tile x, y of zoom z. x wraps round the world; a y outside the
// square is an error, as is a zoom below 0 or above MaxTileZoom.
func (p *Pyramid) Tile(z, x, y int) (*image.NRGBA, error) {
	if z < 0 || z > MaxTileZoom {
		return nil, fmt.Errorf("zoom must be from 0 to %d", MaxTileZoom)
	}
	n := 1 << z
	if y < 0 || y >= n {
		return nil, fmt.Errorf("at zoom %d a tile's y is from 0 to %d", z, n-1)
	}
	x = ((x % n) + n) % n
	// The coarsest picture that is still as fine as the tiles of this zoom at the equator.
	src := p.mips[0]
	for _, m := range p.mips[1:] {
		if m.Rect.Dx() < TileSize*n {
			break
		}
		src = m
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, TileSize, TileSize))
	for py := 0; py < TileSize; py++ {
		lat := TileLat(z, float64(y)+(float64(py)+0.5)/TileSize)
		sy := (90-lat)/180*float64(h) - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		y1 := min(max(y0+1, 0), h-1)
		y0 = min(max(y0, 0), h-1)
		for px := 0; px < TileSize; px++ {
			sx := (float64(x)+(float64(px)+0.5)/TileSize)/float64(n)*float64(w) - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			x1 := ((x0+1)%w + w) % w
			x0 = (x0%w + w) % w
			a, b := src.Pix[y0*src.Stride+4*x0:], src.Pix[y0*src.Stride+4*x1:]
			c, d := src.Pix[y1*src.Stride+4*x0:], src.Pix[y1*src.Stride+4*x1:]
			o := out.Pix[py*out.Stride+4*px:]
			for k := 0; k < 3; k++ {
				top := float64(a[k])*(1-fx) + float64(b[k])*fx
				bottom := float64(c[k])*(1-fx) + float64(d[k])*fx
				o[k] = uint8(top*(1-fy) + bottom*fy + 0.5)
			}
			o[3] = 255
		}
	}
	return out, nil
}

// EncodeTile packs a tile as "jpg" (small, and what a photograph of the
// ground wants) or "png" (exact).
func EncodeTile(img *image.NRGBA, format string) ([]byte, error) {
	var buf bytes.Buffer
	switch format {
	case "jpg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err != nil {
			return nil, err
		}
	case "png":
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := enc.Encode(&buf, img); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("a tile is jpg or png")
	}
	return buf.Bytes(), nil
}
