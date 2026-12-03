package world

import "io"

// Hazard ids, the values in Nature.Hazard: the greatest natural danger at a
// place, where one is high enough to draw.
const (
	HazardNone       uint8 = 0
	HazardVolcano    uint8 = 1
	HazardEarthquake uint8 = 2
	HazardCyclone    uint8 = 3
	HazardFlood      uint8 = 4
)

// Ecosystem ids, the values in Nature.Eco.
const (
	EcoNone       uint8 = 0
	EcoReef       uint8 = 1
	EcoKelp       uint8 = 2
	EcoMangrove   uint8 = 3
	EcoPermafrost uint8 = 4
)

// NatureDef is one row of the hazard or ecosystem table as the UI needs it.
type NatureDef struct {
	ID    int    `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
	About string `json:"about"`
}

// HazardTable and EcoTable list the classes by id.
var HazardTable = []NatureDef{
	{ID: int(HazardVolcano), Key: "volcano", Name: "Volcanoes", Color: "#d7301f", About: "near volcanic arcs, hotspots and rifts"},
	{ID: int(HazardEarthquake), Key: "earthquake", Name: "Earthquakes", Color: "#8c6bb1", About: "along converging and sliding plate edges"},
	{ID: int(HazardCyclone), Key: "cyclone", Name: "Cyclones", Color: "#2b8cbe", About: "over and beside warm tropical seas"},
	{ID: int(HazardFlood), Key: "flood", Name: "Floods", Color: "#41ae76", About: "on the plains of great rivers and low coasts"},
}

var EcoTable = []NatureDef{
	{ID: int(EcoReef), Key: "reef", Name: "Coral reefs", Color: "#ff7f6e", About: "warm, clear, shallow seas"},
	{ID: int(EcoKelp), Key: "kelp", Name: "Kelp forests", Color: "#7a8c2e", About: "cool, shallow coastal seas"},
	{ID: int(EcoMangrove), Key: "mangrove", Name: "Mangroves", Color: "#1f6e43", About: "low, warm, wet tropical shores"},
	{ID: int(EcoPermafrost), Key: "permafrost", Name: "Permafrost", Color: "#b9c7d6", About: "ground frozen all year, not under an ice sheet"},
}

// HazardKeys and EcoKeys are the class names by id, as the stats spell them.
var (
	HazardKeys = [5]string{"", "volcano", "earthquake", "cyclone", "flood"}
	EcoKeys    = [5]string{"", "reef", "kelp", "mangrove", "permafrost"}
)

type NatureStats struct {
	// HazardPct is the share of the land where each hazard is the one drawn;
	// EcoPct the share of the globe each ecosystem covers.
	HazardPct map[string]float64 `json:"hazardPct"`
	EcoPct    map[string]float64 `json:"ecoPct"`
	// CycloneSeaPct is the share of the sea where cyclones form or pass.
	CycloneSeaPct float64 `json:"cycloneSeaPct"`
}

// Nature is the natural hazards of each place and the ecosystems of its
// shores and frozen ground. It feeds no other stage.
type Nature struct {
	Level int
	// Risk of each hazard, 0…1. Volcano, Earthquake and Flood are 0 at sea;
	// Cyclone is drawn over sea and land alike.
	Volcano, Earthquake, Cyclone, Flood []float32
	// Hazard is the greatest hazard where its risk is HazardFrom or more.
	Hazard []uint8
	Eco    []uint8
	Stats  NatureStats
}

// HazardFrom is the risk from which a hazard is drawn on the map.
const HazardFrom = 0.4

// Field returns the risk of one hazard by id, nil for HazardNone.
func (o *Nature) Field(kind uint8) []float32 {
	switch kind {
	case HazardVolcano:
		return o.Volcano
	case HazardEarthquake:
		return o.Earthquake
	case HazardCyclone:
		return o.Cyclone
	case HazardFlood:
		return o.Flood
	}
	return nil
}

func (o *Nature) SizeBytes() int64 { return int64(len(o.Hazard)) * 18 }

func (o *Nature) HashTo(w io.Writer) {
	for _, f := range [][]float32{o.Volcano, o.Earthquake, o.Cyclone, o.Flood} {
		w.Write(F32Bytes(f))
	}
	w.Write(o.Hazard)
	w.Write(o.Eco)
}
