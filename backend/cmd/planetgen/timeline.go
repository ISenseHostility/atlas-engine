package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"planet/internal/grid"
	"planet/internal/world"
)

// writeTimeline draws n evenly spaced drift frames side by side as
// drift_timeline.png: land green to white by height, sea blue by depth, and
// the plate boundaries in black. It is for watching how the plates move.
// With n = 1 it draws the last frame alone, three times the size.
func writeTimeline(d *world.Drift, n int, out string) {
	if len(d.Frames) == 0 || n < 1 {
		return
	}
	n = min(n, len(d.Frames))
	w, h, cols := 480, 240, 3
	if n == 1 { // the last frame alone, large
		w, h, cols = 1440, 720, 1
	}
	rows := (n + cols - 1) / cols
	img := image.NewNRGBA(image.Rect(0, 0, cols*w, rows*h))
	g := grid.Get(d.Level)
	cell := make([]int32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cell[y*w+x] = g.Nearest(grid.PixelDir(x, y, w, h))
		}
	}
	mix := func(a, b color.NRGBA, t float64) color.NRGBA {
		t = math.Max(0, math.Min(1, t))
		l := func(p, q uint8) uint8 { return uint8(float64(p) + (float64(q)-float64(p))*t) }
		return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
	}
	for k := 0; k < n; k++ {
		f := d.Frames[len(d.Frames)-1]
		if n > 1 {
			f = d.Frames[k*(len(d.Frames)-1)/(n-1)]
		}
		ox, oy := (k%cols)*w, (k/cols)*h
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := cell[y*w+x]
				e := float64(f.Elevation[c]) - float64(f.SeaLevel)
				var col color.NRGBA
				switch {
				case e < 0 && f.Crust[c] == world.Continental: // a flooded shelf
					col = color.NRGBA{120, 175, 215, 255}
				case e < 0:
					col = mix(color.NRGBA{70, 120, 190, 255}, color.NRGBA{10, 25, 70, 255}, -e/6000)
				case e < 1500:
					col = mix(color.NRGBA{60, 140, 70, 255}, color.NRGBA{170, 150, 90, 255}, e/1500)
				default:
					col = mix(color.NRGBA{170, 150, 90, 255}, color.NRGBA{255, 255, 255, 255}, (e-1500)/3500)
				}
				if (x+1 < w && f.Plate[cell[y*w+x+1]] != f.Plate[c]) || (y+1 < h && f.Plate[cell[(y+1)*w+x]] != f.Plate[c]) {
					col = color.NRGBA{0, 0, 0, 255}
				}
				if x == 0 || y == 0 {
					col = color.NRGBA{255, 255, 255, 255}
				}
				img.SetNRGBA(ox+x, oy+y, col)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "drift_timeline.png"), buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
