package world

import (
	"encoding/binary"
	"io"
)

// Resource ids, the values in Resources.Kind.
const (
	ResourceNone uint8 = 0
	ResourceOre  uint8 = 1
	ResourceCoal uint8 = 2
	ResourceSalt uint8 = 3
	ResourceSoil uint8 = 4
)

// ResourceKeys are the resource names by id, as the stats, the sites and the
// UI spell them.
var ResourceKeys = [5]string{"", "ore", "coal", "salt", "soil"}

// ResourceDef is one row of the resource table as the UI needs it.
type ResourceDef struct {
	ID    int    `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// ResourceTable lists the resources by id. The colours are picked to stand
// out over muted terrain and from each other.
var ResourceTable = []ResourceDef{
	{ID: int(ResourceOre), Key: "ore", Name: "Metal ores", Color: "#d4582a"},
	{ID: int(ResourceCoal), Key: "coal", Name: "Coal", Color: "#2b3038"},
	{ID: int(ResourceSalt), Key: "salt", Name: "Salt", Color: "#f6dde6"},
	{ID: int(ResourceSoil), Key: "soil", Name: "Fertile soil", Color: "#2f9a48"},
}

// ResourceSite is the richest spot of one deposit of ore, coal or salt.
type ResourceSite struct {
	Kind string `json:"kind"` // "ore", "coal" or "salt"
	// What is mined there: the metal of an ore site (iron, copper, gold,
	// silver or tin), else the kind again.
	What     string  `json:"what"`
	Cell     int32   `json:"-"`   // surface cell
	Lon      float64 `json:"lon"` // degrees
	Lat      float64 `json:"lat"`
	Richness float64 `json:"richness"` // 0…1, the site and the land right around it
}

type ResourceStats struct {
	// SharePct is the share of the land where each resource is the one drawn.
	SharePct map[string]float64 `json:"sharePct"`
	Sites    int                `json:"sites"`
}

type Resources struct {
	Level int
	// How rich the ground is in each resource, 0…1; 0 on water.
	Ore, Coal, Salt, Soil []float32
	// Kind is the resource drawn at a cell: ResourceNone or one of the four.
	Kind  []uint8
	Sites []ResourceSite // ore, then coal, then salt; the richest first
	Stats ResourceStats
}

// Field returns the richness of one resource by id, nil for ResourceNone.
func (o *Resources) Field(kind uint8) []float32 {
	switch kind {
	case ResourceOre:
		return o.Ore
	case ResourceCoal:
		return o.Coal
	case ResourceSalt:
		return o.Salt
	case ResourceSoil:
		return o.Soil
	}
	return nil
}

func (o *Resources) SizeBytes() int64 {
	return int64(len(o.Kind))*17 + 96*int64(len(o.Sites))
}

func (o *Resources) HashTo(w io.Writer) {
	for _, f := range [][]float32{o.Ore, o.Coal, o.Salt, o.Soil} {
		w.Write(F32Bytes(f))
	}
	w.Write(o.Kind)
	for _, s := range o.Sites {
		binary.Write(w, binary.LittleEndian, s.Cell)
		binary.Write(w, binary.LittleEndian, s.Richness)
		io.WriteString(w, s.Kind+"\n"+s.What+"\n")
	}
}
