package region

import (
	"math"

	"planet/internal/par"
)

// blur is a Gaussian blur of a square raster w pixels a side, as three box
// blurs (each a running sum, so its cost does not grow with sigma). The
// edge is extended outward.
func blur(src []float32, w int, sigma float64) []float32 {
	out := append([]float32(nil), src...)
	if sigma < 0.5 {
		return out
	}
	// Three boxes of width d have the variance of a Gaussian of sigma when
	// 3(d² − 1)/12 = sigma².
	r := int(math.Round((math.Sqrt(4*sigma*sigma+1) - 1) / 2))
	r = max(1, min(r, w))
	tmp := make([]float32, len(src))
	for pass := 0; pass < 3; pass++ {
		boxRows(out, tmp, w, r)
		boxCols(tmp, out, w, r)
	}
	return out
}

func boxRows(src, dst []float32, w, r int) {
	inv := 1 / float64(2*r+1)
	par.Do(w, func(y int) {
		row := src[y*w : (y+1)*w]
		at := func(x int) float64 { return float64(row[max(0, min(w-1, x))]) }
		sum := 0.0
		for x := -r; x <= r; x++ {
			sum += at(x)
		}
		for x := 0; x < w; x++ {
			dst[y*w+x] = float32(sum * inv)
			sum += at(x+r+1) - at(x-r)
		}
	})
}

func boxCols(src, dst []float32, w, r int) {
	inv := 1 / float64(2*r+1)
	par.Do(w, func(x int) {
		at := func(y int) float64 { return float64(src[max(0, min(w-1, y))*w+x]) }
		sum := 0.0
		for y := -r; y <= r; y++ {
			sum += at(y)
		}
		for y := 0; y < w; y++ {
			dst[y*w+x] = float32(sum * inv)
			sum += at(y+r+1) - at(y-r)
		}
	})
}

// parts labels the connected parts of a mask (eight neighbours), 0 for
// pixels outside it and 1, 2, … for the parts, and returns each part's
// pixel count (index 0 unused).
func parts(in []bool, w int) ([]int32, []int) {
	label := make([]int32, len(in))
	sizes := []int{0}
	stack := make([]int32, 0, 1024)
	for s := range in {
		if !in[s] || label[s] != 0 {
			continue
		}
		id := int32(len(sizes))
		size := 0
		label[s] = id
		stack = append(stack[:0], int32(s))
		for len(stack) > 0 {
			i := int(stack[len(stack)-1])
			stack = stack[:len(stack)-1]
			size++
			x, y := i%w, i/w
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					xx, yy := x+dx, y+dy
					if xx < 0 || yy < 0 || xx >= w || yy >= w {
						continue
					}
					j := yy*w + xx
					if in[j] && label[j] == 0 {
						label[j] = id
						stack = append(stack, int32(j))
					}
				}
			}
		}
		sizes = append(sizes, size)
	}
	return label, sizes
}

// inward is, for every pixel, its distance in pixels to the nearest pixel
// of another id or to the raster's edge (a two-pass chamfer transform). The
// pixel of an id furthest inward is where its name sits best.
func inward(id []uint8, w int) []float32 {
	const diag = 1.4142135
	d := make([]float32, len(id))
	inf := float32(math.MaxFloat32)
	for i := range d {
		x, y := i%w, i/w
		d[i] = inf
		if x == 0 || y == 0 || x == w-1 || y == w-1 {
			d[i] = 1
			continue
		}
		for _, j := range [4]int{i - 1, i + 1, i - w, i + w} {
			if id[j] != id[i] {
				d[i] = 1
				break
			}
		}
	}
	relax := func(i, j int, step float32) {
		if id[j] == id[i] && d[j]+step < d[i] {
			d[i] = d[j] + step
		}
	}
	for y := 1; y < w-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			relax(i, i-1, 1)
			relax(i, i-w, 1)
			relax(i, i-w-1, diag)
			relax(i, i-w+1, diag)
		}
	}
	for y := w - 2; y >= 1; y-- {
		for x := w - 2; x >= 1; x-- {
			i := y*w + x
			relax(i, i+1, 1)
			relax(i, i+w, 1)
			relax(i, i+w+1, diag)
			relax(i, i+w-1, diag)
		}
	}
	return d
}

func smoothstep(a, b, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
