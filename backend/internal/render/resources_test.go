package render

import (
	"image"
	"testing"

	"planet/internal/geo"
	"planet/internal/grid"
	"planet/internal/world"
)

func TestResourceLayers(t *testing.T) {
	g := grid.Get(4)
	rs := &world.Resources{Level: 4, Ore: make([]float32, g.N), Coal: make([]float32, g.N),
		Salt: make([]float32, g.N), Soil: make([]float32, g.N), Kind: make([]uint8, g.N)}
	// Ore in the north, soil in the south.
	for i, p := range g.Pos {
		if p.Z > 0 {
			rs.Ore[i], rs.Kind[i] = 1, world.ResourceOre
		} else {
			rs.Soil[i], rs.Kind[i] = 0.75, world.ResourceSoil
		}
	}
	want := []LayerInfo{
		{Name: "resource", Format: "gray8", Min: 0, Max: 255, Categorical: true, Level: 4},
		{Name: "ore", Format: "gray16", Min: 0, Max: 1, Level: 4},
		{Name: "coal", Format: "gray16", Min: 0, Max: 1, Level: 4},
		{Name: "salt", Format: "gray16", Min: 0, Max: 1, Level: 4},
		{Name: "soil", Format: "gray16", Min: 0, Max: 1, Level: 4},
	}
	got := Layers(rs)
	if len(got) != len(want) {
		t.Fatalf("resource layers: %+v", got)
	}
	for k := range want {
		if got[k] != want[k] {
			t.Fatalf("layer %d: %+v, want %+v", k, got[k], want[k])
		}
	}

	b, err := Render(rs, geo.EarthRadiusKm, "resource", 64)
	if err != nil {
		t.Fatal(err)
	}
	kind := decode(t, b).(*image.Gray)
	if north, south := kind.GrayAt(5, 2).Y, kind.GrayAt(5, 29).Y; north != world.ResourceOre || south != world.ResourceSoil {
		t.Fatalf("resource ids %d in the north and %d in the south", north, south)
	}
	for _, v := range kind.Pix {
		if v != world.ResourceOre && v != world.ResourceSoil {
			t.Fatalf("blended resource id %d", v)
		}
	}
	b, err = Render(rs, geo.EarthRadiusKm, "soil", 64)
	if err != nil {
		t.Fatal(err)
	}
	soil := decode(t, b).(*image.Gray16)
	if north, south := soil.Gray16At(5, 2).Y, soil.Gray16At(5, 29).Y; north != 0 || south != 49151 {
		t.Fatalf("soil reads %d in the north and %d in the south, want 0 and 49151 (0.75)", north, south)
	}
	for _, layer := range []string{"resource", "ore", "coal", "salt", "soil"} {
		if _, err := DebugPNG(rs, geo.EarthRadiusKm, layer, 64, 0); err != nil {
			t.Fatalf("layer %s: %v", layer, err)
		}
	}
	if _, err := Render(rs, geo.EarthRadiusKm, "elevation", 64); err == nil {
		t.Fatal("resources have no elevation layer")
	}
}
