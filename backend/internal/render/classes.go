package render

import (
	"fmt"
	"image"
	"image/color"

	"planet/internal/grid"
)

// Classes draws the world flat with each cell in the colour of its class:
// class holds, per cell, an index into the palette. The picture is a PNG
// with that palette, width pixels wide and half as high, so a map of a few
// plain colours (where a country lies, who held what) is a small file.
func Classes(level int, class []uint8, palette color.Palette, width int) ([]byte, error) {
	if err := checkSize(width); err != nil {
		return nil, err
	}
	if len(class) != grid.CellCount(level) || len(palette) == 0 || len(palette) > 256 {
		return nil, fmt.Errorf("a class to every cell and at most 256 colours are needed")
	}
	top := 0
	for _, c := range class {
		top = max(top, int(c))
	}
	if top >= len(palette) {
		return nil, fmt.Errorf("class %d has no colour", top)
	}
	gray := raster(category("classes", level, class), width).(*image.Gray)
	return encode(&image.Paletted{Pix: gray.Pix, Stride: gray.Stride, Rect: gray.Rect, Palette: palette})
}

// Category draws a class to every cell as a layer the page colours itself:
// a greyscale PNG whose pixels are the class ids, width pixels wide and
// half as high.
func Category(level int, class []uint8, width int) ([]byte, error) {
	if err := checkSize(width); err != nil {
		return nil, err
	}
	if len(class) != grid.CellCount(level) {
		return nil, fmt.Errorf("a class to every cell is needed")
	}
	return encode(raster(category("classes", level, class), width))
}
