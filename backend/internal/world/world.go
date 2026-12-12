// Package world defines the data each pipeline stage produces. Fields are
// struct-of-arrays, one slice per field, indexed by grid cell.
package world

import (
	"encoding/binary"
	"io"
	"math"

	"planet/internal/geo"
)

// Crust types.
const (
	Oceanic     uint8 = 0
	Continental uint8 = 1
)

// Orogeny types.
const (
	OroNone      uint8 = 0
	OroAndean    uint8 = 1
	OroCollision uint8 = 2
	OroIslandArc uint8 = 3
	OroRift      uint8 = 4
	OroHotspot   uint8 = 5
)

// Boundary types (debug layer).
const (
	BoundNone       uint8 = 0
	BoundConvergent uint8 = 1
	BoundDivergent  uint8 = 2
	BoundTransform  uint8 = 3
)

// OceanDepth is the plate cooling model: depth below datum in metres for
// ocean crust of the given age in Myr. Ridges come out shallow, old basins deep.
func OceanDepth(ageMyr float64) float64 {
	if ageMyr < 0 {
		ageMyr = 0
	}
	d := 2500 + 350*math.Sqrt(ageMyr)
	if d > 6500 {
		d = 6500
	}
	return d
}

// Continental crust floats on the mantle: the thicker it is, the higher it
// stands. Old cores with a thick crust stay a few hundred metres up long
// after their mountains have worn away, and crust stretched thin at a rifted
// margin sinks below the sea as a shelf.
const (
	CrustRefKm     = 35.0  // ordinary continental crust…
	CrustRefElev   = 750.0 // …stands this high above datum
	CrustElevPerKm = 60.0  // m per km of crust, less than Airy's ~180: thick old crust has a cold, dense root
	MarginEdgeKm   = 18.0  // crust at the foot of a rifted margin, km
	MarginWidthKm  = 500.0 // and the distance inland it thickens back to CrustRefKm over
)

// CrustElevation is the height above datum continental crust of the given
// thickness settles at.
func CrustElevation(thickKm float64) float64 {
	return CrustRefElev + CrustElevPerKm*(thickKm-CrustRefKm)
}

// MarginThickness is the most crust a rifted margin keeps at dKm from its
// edge: MarginEdgeKm at the edge, CrustRefKm at MarginWidthKm, and rising on
// beyond, so thick crust well inland is not thinned. Applying it twice
// changes nothing.
func MarginThickness(dKm float64) float64 {
	return MarginEdgeKm + (CrustRefKm-MarginEdgeKm)*math.Max(0, dKm)/MarginWidthKm
}

// PlateInfo is one row of the plate table.
type PlateInfo struct {
	ID          int      `json:"id"`
	Continental bool     `json:"continental"`
	Axis        geo.Vec3 `json:"-"`       // unit Euler pole
	Rate        float64  `json:"-"`       // angular speed, rad/Myr
	Centroid    geo.Vec3 `json:"-"`       // unit vector
	Cells       int      `json:"cells"`   // tectonic cells owned
	Alive       bool     `json:"alive"`   // false once merged into another plate
	PoleLon     float64  `json:"poleLon"` // degrees, for the UI
	PoleLat     float64  `json:"poleLat"`
	SpeedCmYr   float64  `json:"speedCmYr"`
	CentroidLon float64  `json:"lon"`
	CentroidLat float64  `json:"lat"`
	VelEast     float64  `json:"velEast"` // velocity at the centroid, cm/yr
	VelNorth    float64  `json:"velNorth"`
}

// Omega is the plate's angular velocity vector, rad/Myr.
func (p PlateInfo) Omega() geo.Vec3 { return p.Axis.Scale(p.Rate) }

// CmPerYr converts an angular rate (rad/Myr) to a surface speed on a planet
// of the given radius.
func CmPerYr(radPerMyr, radiusKm float64) float64 { return radPerMyr * radiusKm / 10 }

// RadPerMyr converts a surface speed in cm/yr to an angular rate.
func RadPerMyr(cmPerYr, radiusKm float64) float64 { return cmPerYr * 10 / radiusKm }

// FillDerived computes the UI-facing fields of a plate row.
func (p *PlateInfo) FillDerived(radiusKm float64) {
	deg := 180 / math.Pi
	lon, lat := geo.LonLat(p.Axis)
	p.PoleLon, p.PoleLat = lon*deg, lat*deg
	lon, lat = geo.LonLat(p.Centroid)
	p.CentroidLon, p.CentroidLat = lon*deg, lat*deg
	p.SpeedCmYr = CmPerYr(p.Rate, radiusKm)
	v := p.Omega().Cross(p.Centroid)
	p.VelEast = CmPerYr(v.Dot(geo.East(p.Centroid)), radiusKm)
	p.VelNorth = CmPerYr(v.Dot(geo.North(p.Centroid)), radiusKm)
}

// ---- stage outputs ----------------------------------------------------------

type Supercontinent struct {
	Level     int
	Crust     []uint8
	Thickness []float32 // km
	Elevation []float32 // m against the fixed datum
	Craton    []float32 // 0…1 mask
	Center    geo.Vec3
	Fraction  float64 // achieved continental area fraction
}

type Plates struct {
	Level     int
	Plate     []uint16
	Crust     []uint8
	Thickness []float32
	Elevation []float32
	Age       []float32 // Myr, ocean crust
	Craton    []float32
	Orogeny   []uint8
	Boundary  []uint8
	// Block is the piece of the supercontinent each cell of continental
	// crust belongs to, from 1; 0 on ocean floor. The blocks are welded
	// together at the start, and the welds are where the drift rifts.
	Block  []uint16
	Table  []PlateInfo
	Center geo.Vec3
}

// Frame is one drift snapshot on the tectonic grid.
type Frame struct {
	Myr       float64
	Elevation []int16
	Plate     []uint16
	Crust     []uint8
	SeaLevel  float32 // provisional, for display only; the held one when the sea level is held
}

// Sea is the frame's sea level, sent along with a live frame.
func (f *Frame) Sea() float32 { return f.SeaLevel }

type DriftStats struct {
	Substeps       int     `json:"substeps"`
	Particles      int     `json:"particles"`
	Cells          int     `json:"cells"`
	MinParticles   int     `json:"minParticles"`
	MaxParticles   int     `json:"maxParticles"`
	Subducted      int     `json:"subducted"`
	Collided       int     `json:"collided"`
	Spawned        int     `json:"spawned"`
	Healed         int     `json:"healed"` // pinholes in a continent closed with crust
	PlateMerges    int     `json:"plateMerges"`
	PlateSplits    int     `json:"plateSplits"`
	Rifts          int     `json:"rifts"`         // plates torn in two where their continent was pulled apart
	Trenches       int     `json:"trenches"`      // trenches opened by sea floor grown old
	MarginsFailed  int     `json:"marginsFailed"` // …of which along a continent's own margin
	BackArcs       int     `json:"backArcs"`      // arcs torn off a plate by a trench rolling back
	Resamples      int     `json:"resamples"`
	ContinentalPct float64 `json:"continentalPct"`
	TotalMyr       float64 `json:"totalMyr"`
	// Gathered is how close together the continents lie at the end, 0 to 1:
	// near 1 for one landmass, near 0 for continents all round the planet.
	Gathered float64 `json:"gathered"`
}

type Drift struct {
	Level     int
	Plate     []uint16
	Crust     []uint8
	Thickness []float32
	Elevation []float32
	Age       []float32
	Orogeny   []uint8
	Boundary  []uint8
	Table     []PlateInfo
	Frames    []*Frame
	Stats     DriftStats
	SeaLevel  float32 // provisional, for display only
}

type Surface struct {
	Level     int
	Elevation []float32
	// Shape is what the shaping of the continents did, nil when the settings
	// asked for none. Not part of the hash: the terrain already is.
	Shape *ShapeStats
}

// ShapeStats counts what the shaping of the continents did to the terrain
// the drift left.
type ShapeStats struct {
	// Continents is how many landmasses of a continent's size the shaped
	// surface holds, at the sea level that fits it.
	Continents int `json:"continents"`
	// Parted are the seaways cut through a continent, Joined the isthmuses
	// raised between two, and Drowned the continents sunk to their heights.
	Parted  int `json:"parted"`
	Joined  int `json:"joined"`
	Drowned int `json:"drowned"`
	// InlandSeas and Archipelagos are those made, and Sunk the tectonic
	// cells of lowland the fragmentation lowered.
	InlandSeas   int `json:"inlandSeas"`
	Archipelagos int `json:"archipelagos"`
	Sunk         int `json:"sunk"`
}

// CurrentBasis holds what the ocean-current solve needs that depends only on
// the land mask: the landmass labels and one unit streamfunction per landmass.
type CurrentBasis struct {
	Level int
	Label []int16     // landmass index per cell, -1 = water
	K     int         // landmass count; landmass 0 is the largest and pinned at ψ = 0
	Psi   [][]float32 // Psi[k], k ≥ 1: solution with ψ = 1 on coast k, 0 on the others
}

func (b *CurrentBasis) SizeBytes() int64 {
	if b == nil {
		return 0
	}
	n := int64(len(b.Label)) * 2
	for _, p := range b.Psi {
		n += int64(len(p)) * 4
	}
	return n
}

type SeaLevel struct {
	Level    int
	SeaLevel float32
	Ocean    []uint8 // 1 = below sea level
	LandFrac float64 // achieved land fraction
	Basis    *CurrentBasis
}

type Climate struct {
	Level int
	TempA []float32 // °C, mean of the half-year that is warm in the north
	TempB []float32 // °C, mean of the other half-year
	// Mean of the warmest and of the coldest month, °C. A half-year mean hides
	// about a third of the swing between them.
	TempWarm []float32
	TempCold []float32
	PrecipA  []float32 // mm per half-year
	PrecipB  []float32
	WindA    [2][]float32 // east, north, m/s
	WindB    [2][]float32
	Current  [2][]float32 // east, north, relative (0…1)
	Ice      []float32    // m of ice sheet; 0 where there is none
	// The twelve months, °C and mm per month; nil on the pass before erosion.
	// Month 0 starts at the northern spring equinox, and months 1…6 are the
	// half-year A: they average to TempA and add up to PrecipA.
	TempMonth   [][]float32
	PrecipMonth [][]float32
	// Swing is the year's mean daily swing, °C: from the cold before dawn
	// to the warm of the afternoon. Wide in dry air and far from the sea,
	// narrow in wet air, on the coast and near the poles.
	Swing []float32
	Stats ClimateStats
}

// SwingMax is the widest daily swing the map knows, °C.
const SwingMax = 26.0

type ClimateStats struct {
	MeanTemp       float64 `json:"meanTemp"`
	MeanLandPrecip float64 `json:"meanLandPrecip"` // mm/yr
	MeanPrecip     float64 `json:"meanPrecip"`     // mm/yr, whole globe
	Landmasses     int     `json:"landmasses"`
	IcePct         float64 `json:"icePct"` // share of the land under an ice sheet
}

type Erosion struct {
	// IceDropM is how far the water held in the ice sheets lowered the sea,
	// in metres; 0 unless the setting asks for it.
	IceDropM  float32
	Level     int
	Elevation []float32
	SeaLevel  float32
	Ocean     []uint8
	LandFrac  float64
	Basis     *CurrentBasis
	RadiusKm  float64 // the planet's radius, for whoever measures on this terrain
}

// River is one polyline: lon°, lat°, discharge m³/s per vertex.
type River struct {
	Order  int          `json:"order"` // Strahler order
	Points [][3]float32 `json:"points"`
}

type HydroStats struct {
	Rivers       int     `json:"rivers"`
	RiverCells   int     `json:"riverCells"`
	Lakes        int     `json:"lakes"`
	LakeCells    int     `json:"lakeCells"`
	DryBasins    int     `json:"dryBasins"`
	Undrained    int     `json:"undrained"` // land cells whose flow path ends nowhere (must be 0)
	MaxDischarge float64 `json:"maxDischarge"`
	MaxOrder     int     `json:"maxOrder"`
}

type Hydrology struct {
	Level     int
	Ocean     []uint8   // shared with the erosion output
	Receiver  []int32   // downstream cell, -1 for ocean cells and sinks
	Discharge []float32 // m³/s
	Lake      []uint8   // 1 = lake
	Rivers    []River
	Stats     HydroStats
}

// BiomeDef is one row of the biome table as the UI needs it.
type BiomeDef struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Biomes struct {
	Level int
	Biome []uint8
	Table []BiomeDef
	Share []float64 // area share per biome id
}

// Limiting factors: which of the four habitability factors scored lowest.
// The two remaining ids mark cells without a score.
const (
	LimitNone        uint8 = 0 // no data: ocean or lake
	LimitTemperature uint8 = 1
	LimitWater       uint8 = 2
	LimitTerrain     uint8 = 3
	LimitFood        uint8 = 4
	LimitUnscored    uint8 = 5 // no data: land the settings leave out (ice sheets)
)

// LimitNames are the factor names by limit id, as the settings and the UI spell them.
var LimitNames = [5]string{"", "temperature", "water", "terrain", "food"}

// Scored reports whether a limit id belongs to a cell that has a score.
func Scored(limit uint8) bool { return limit >= LimitTemperature && limit <= LimitFood }

type HabitabilityStats struct {
	ScoredPct    float64            `json:"scoredPct"`    // share of the globe that got a score
	MeanScore    float64            `json:"meanScore"`    // area-weighted, over scored land
	GoodPct      float64            `json:"goodPct"`      // share of scored land at 0.6 or better
	LimitedByPct map[string]float64 `json:"limitedByPct"` // share of scored land per limiting factor
}

type Habitability struct {
	Level int
	Score []float32 // 0…1; 0 where there is no score
	Limit []uint8   // the lowest-scoring factor, or LimitNone / LimitUnscored where there is no score
	// Filled is Score carried a few cells into the no-data area, so a texture
	// interpolates cleanly right up to a coast. Only for drawing.
	Filled []float32
	Stats  HabitabilityStats
}

// Country ids. Everything between the two is a country.
const (
	CountryWater     uint8 = 0   // ocean or lake
	CountryUnclaimed uint8 = 255 // land without a country
	MaxCountries           = 250
)

// CountryInfo is one row of the country table.
type CountryInfo struct {
	ID int `json:"id"` // 1…N, the value in Countries.Country
	// Key names the country however its neighbours change: "c" and the cell
	// its capital was generated on. CapitalKey is "t" and the same cell, so a
	// capital moved by hand keeps its key and its name.
	Key        string `json:"key"`
	CapitalKey string `json:"capitalKey"`
	// Origin is the cell the capital was generated on, or for a capital added
	// by hand the cell it was put on. Pinned says a hand edit put it where it stands.
	Origin       int32   `json:"-"`
	Pinned       bool    `json:"pinned,omitempty"`
	Capital      int32   `json:"-"`   // surface cell
	CapitalLon   float64 `json:"lon"` // degrees
	CapitalLat   float64 `json:"lat"`
	AreaKm2      float64 `json:"areaKm2"`
	Habitability float64 `json:"habitability"` // area-weighted mean over its scored land
	Color        int     `json:"color"`        // colour index; land neighbours never share one
	Name         string  `json:"name"`
	CapitalName  string  `json:"capital"`
	// CapitalMeaning is what the capital's name says in its language, "" for a mere sound.
	CapitalMeaning string  `json:"capitalMeaning,omitempty"`
	LabelLon       float64 `json:"labelLon"` // deep inside the country, for its name on a map
	LabelLat       float64 `json:"labelLat"`
	Population     float64 `json:"population"` // people
	// People living in the capital itself.
	CapitalPopulation float64 `json:"capitalPopulation"`
	// The id of the culture whose language the country speaks, 0 for none.
	Culture int `json:"culture"`
	// The countries it shares a land border with, the longest border first.
	Neighbours []int `json:"neighbours"`
	// No sea coast of its own.
	Landlocked bool `json:"landlocked"`
	// Its highest point, and the named river with the longest run inside it;
	// nil when it has none.
	Peak  *CountryPeak  `json:"peak,omitempty"`
	River *CountryRiver `json:"river,omitempty"`
	// The capital is a port.
	CapitalPort bool `json:"capitalPort,omitempty"`
	// Its share of the world's ore, coal, salt and soil; nil when the world
	// has no resources.
	Resources *ResourceShare `json:"resources,omitempty"`
}

// ResourceShare is a country's share of the world's total of each resource,
// summed over land, in percent.
type ResourceShare struct {
	Ore  float64 `json:"ore"`
	Coal float64 `json:"coal"`
	Salt float64 `json:"salt"`
	Soil float64 `json:"soil"`
}

// CountryPeak is the highest point of a country.
type CountryPeak struct {
	Key  string `json:"key"` // "k" and its cell
	Name string `json:"name"`
	// Meaning is what the name says in its language, "" for a mere sound.
	Meaning string  `json:"meaning,omitempty"`
	Cell    int32   `json:"-"`
	Lon     float64 `json:"lon"` // degrees
	Lat     float64 `json:"lat"`
	Height  float64 `json:"height"` // m above the sea
	// The named range it stands in, "" for none.
	Range string `json:"range,omitempty"`
}

// CountryRiver is the named river that runs furthest through a country.
type CountryRiver struct {
	Name string `json:"name"`
	// Km is the stretch inside the country, TotalKm the whole river.
	Km      float64 `json:"km"`
	TotalKm float64 `json:"totalKm"`
	Lon     float64 `json:"lon"` // where the river's name stands, degrees
	Lat     float64 `json:"lat"`
}

type CountryStats struct {
	Countries   int     `json:"countries"`
	ClaimedPct  float64 `json:"claimedPct"` // share of land (lakes excluded) that has a country
	LargestKm2  float64 `json:"largestKm2"`
	SmallestKm2 float64 `json:"smallestKm2"`
	Cities      int     `json:"cities"`
	Population  float64 `json:"population"`  // people on all land, claimed or not
	PeakDensity float64 `json:"peakDensity"` // people per km² on the best land
	RoadKm      float64 `json:"roadKm"`
	Places      int     `json:"places"` // named seas, lakes, rivers, ranges, deserts, islands and continents
	Cultures    int     `json:"cultures"`
	Sights      int     `json:"sights"`
	Ports       int     `json:"ports"`
	LaneKm      float64 `json:"laneKm"`
	Deposits    int     `json:"deposits"`
}

// City is a settlement other than a capital.
type City struct {
	Key     string  `json:"key"` // "t" and its cell
	Name    string  `json:"name"`
	Cell    int32   `json:"-"`   // surface cell
	Lon     float64 `json:"lon"` // degrees
	Lat     float64 `json:"lat"`
	Country int     `json:"country"` // the id of the country it lies in, 0 for none
	// People living in the city itself.
	Population float64 `json:"population"`
	Port       bool    `json:"port,omitempty"`
	// Meaning is what the name says in its language, "" for a mere sound.
	Meaning string `json:"meaning,omitempty"`
	// Placed says the town was put there by hand.
	Placed bool `json:"placed,omitempty"`
}

// Kinds of named places other than countries and cities.
const (
	PlaceOcean     = "ocean"
	PlaceSea       = "sea"
	PlaceLake      = "lake"
	PlaceRiver     = "river"
	PlaceRange     = "range"
	PlaceDesert    = "desert"
	PlaceIsland    = "island"
	PlaceContinent = "continent"
)

// Feature is a named piece of geography: a sea, a mountain range, a river.
type Feature struct {
	Kind string  `json:"kind"`
	Key  string  `json:"key"` // "p-", its kind, "-" and its cell
	Name string  `json:"name"`
	Cell int32   `json:"-"`   // the surface cell its name stands on
	Lon  float64 `json:"lon"` // degrees
	Lat  float64 `json:"lat"`
	// Size is the area in km², or for a river its length in km. It decides how
	// early the name shows on a map.
	Size float64 `json:"size"`
	// Path is the line a river's or a range's name runs along: lon°, lat° per
	// vertex, 2 to 40 of them. nil for other kinds.
	Path [][2]float64 `json:"path,omitempty"`
	// Meaning is what the name says in its language, "" for a mere sound.
	Meaning string `json:"meaning,omitempty"`
}

// Culture ids. Everything between the two is a culture.
const (
	CultureWater uint8 = 0   // ocean or lake
	CultureNone  uint8 = 255 // land no culture lives on
	MaxCultures        = 30
)

// CultureInfo is one row of the culture table. A culture is a people with a
// language of its own; several countries may share one.
type CultureInfo struct {
	ID       int     `json:"id"`  // 1…K, the value in Countries.Culture
	Key      string  `json:"key"` // "u" and its hearth cell
	Name     string  `json:"name"`
	Hearth   int32   `json:"-"`   // the surface cell it spread from
	Lon      float64 `json:"lon"` // the hearth, degrees
	Lat      float64 `json:"lat"`
	AreaKm2  float64 `json:"areaKm2"`
	Speakers float64 `json:"speakers"` // people living on its land
	// Family is the language family it belongs to, 1…F. Parent is the culture
	// it branched from, 0 for the family's homeland, and SplitYearsAgo when.
	Family        int `json:"family"`
	Parent        int `json:"parent"`
	SplitYearsAgo int `json:"splitYearsAgo,omitempty"`
}

// FamilyInfo is one language family: cultures whose languages come from one
// proto-language.
type FamilyInfo struct {
	ID   int    `json:"id"` // 1…F
	Name string `json:"name"`
	// Homeland is the culture the others branched from, and Cultures all of
	// them in the order they branched.
	Homeland int   `json:"homeland"`
	Cultures []int `json:"cultures"`
}

// Word is one root of a language and the idea it stands for.
type Word struct {
	Root  string `json:"root"`
	Means string `json:"means"`
}

// Kinds of sight.
const (
	SightPeak      = "peak"
	SightVolcano   = "volcano"
	SightTrench    = "trench"
	SightWaterfall = "waterfall"
	SightCanyon    = "canyon"
	SightStrait    = "strait"
	SightPass      = "pass"
	SightDelta     = "delta"
	SightLake      = "lake"
)

// Sight is a notable natural place, pinned on the map.
type Sight struct {
	Kind  string  `json:"kind"`
	Key   string  `json:"key"` // "s-", its kind, "-" and its cell
	Name  string  `json:"name"`
	Cell  int32   `json:"-"`
	Lon   float64 `json:"lon"` // degrees
	Lat   float64 `json:"lat"`
	Note  string  `json:"note"`  // one line: its figure and what makes it notable
	Major bool    `json:"major"` // the greatest of its kind: shown from far out
	// Meaning is what the name says in its language, "" for a mere sound.
	Meaning string `json:"meaning,omitempty"`
}

// Road is one stretch of the road network, or one sea lane: lon°, lat° per vertex.
type Road struct {
	Points [][2]float32 `json:"points"`
}

// Port is a town with a harbour.
type Port struct {
	// Site is the town's number as the route finder counts them: the
	// capitals in table order, then the cities.
	Site int   `json:"site"`
	Town int32 `json:"-"` // the town's surface cell
	Cell int32 `json:"-"` // the harbour's: land beside the sea
	// Lon and Lat are the harbour's, degrees.
	Lon float64 `json:"lon"`
	Lat float64 `json:"lat"`
	// Harbour is how good the harbour is, 0…1: sheltered water and a river.
	Harbour float64 `json:"harbour"`
}

// Deposit is a named deposit of ore, coal or salt.
type Deposit struct {
	Key      string  `json:"key"`  // "d" and its cell
	Kind     string  `json:"kind"` // "ore", "coal" or "salt"
	What     string  `json:"what"` // the metal of an ore deposit, else the kind again
	Name     string  `json:"name"`
	Cell     int32   `json:"-"`
	Lon      float64 `json:"lon"` // degrees
	Lat      float64 `json:"lat"`
	Richness float64 `json:"richness"` // 0…1
	Country  int     `json:"country"`  // the id of the country it lies in, 0 for none
	// Contested holds the country it lies in and the other country whose
	// land comes close to it; nil when none does.
	Contested []int  `json:"contested,omitempty"`
	Note      string `json:"note"` // one line: what it holds, and who disputes it
	// Meaning is what the name says in its language, "" for a mere sound.
	Meaning string `json:"meaning,omitempty"`
}

type Countries struct {
	Level int
	// RadiusKm is the planet's radius: the route finder and the exports
	// measure with it.
	RadiusKm float64
	Country  []uint8 // CountryWater, a country id, or CountryUnclaimed
	Table    []CountryInfo
	Cities   []City
	// Density is people per km² living on the land; 0 on water and unscored land.
	Density []float32
	Roads   []Road
	// RoadPaths are the same stretches of road as paths of surface cells, for
	// finding the way from one town to another.
	RoadPaths [][]int32
	Features  []Feature
	// Culture is CultureWater, a culture id, or CultureNone; nil when no
	// cultures were grown.
	Culture  []uint8
	Cultures []CultureInfo
	// Families are the language families the cultures belong to.
	Families []FamilyInfo
	Sights   []Sight
	// Ports by site. Lanes are the sea routes between their harbours, and
	// LanePaths the same as paths of surface cells: sea cells, with a
	// harbour at each end.
	Ports     []Port
	Lanes     []Road
	LanePaths [][]int32
	Deposits  []Deposit
	Stats     CountryStats
	// Languages are the made-up languages names are drawn in, one per culture
	// (one in all without cultures), so the history can name its states in
	// them. Not part of the hash: the names already are.
	Languages []Language
	// Told is the history that made this map, when one did: the history
	// stage then hands it on as it is. nil for a map drawn first, which the
	// history is fitted to. Not part of the hash: the map already is.
	Told *History
}

// Language is one made-up language: the sounds and endings its words are
// built from, and its words for a few dozen plain ideas.
type Language struct {
	Onsets, Vowels, Codas  []string
	CountryEnds, PlaceEnds []string
	Words                  []Word
}

// ---- history -------------------------------------------------------------------

// Province is one town and the land of its country nearest to it: the unit
// the history hands from state to state.
type Province struct {
	Town    int32   `json:"-"`
	Name    string  `json:"name"` // the town's
	Lon     float64 `json:"lon"`  // the town, degrees
	Lat     float64 `json:"lat"`
	Country int     `json:"country"` // the present country it lies in
	Culture int     `json:"culture"` // the culture of the town's ground, 0 for none
	AreaKm2 float64 `json:"areaKm2"`
	People  float64 `json:"people"` // living on its land today
	// Settled is the first era the province belongs to any state.
	Settled int `json:"settled"`
	// Founded is the era its town was founded in: the era the land was
	// settled or a later one, and never after the town first seats a state.
	Founded int `json:"founded"`
}

// Why a town of the past is gone.
const (
	LostDwindled = "dwindled" // its people drifted away
	LostWar      = "war"      // sacked when the land changed hands
	LostDisaster = "disaster" // destroyed by a calamity
	LostMine     = "mine"     // its mine gave out
	LostMarch    = "march"    // an outpost in the wild, left when its state gave the land up
)

// March is a stretch of land no country holds today that a state of the
// past held for a while: the edge of the wild, with an outpost in it.
type March struct {
	Name    string  `json:"name"`
	Cell    int32   `json:"-"`   // where its outpost stood
	Lon     float64 `json:"lon"` // the outpost, degrees
	Lat     float64 `json:"lat"`
	Culture int     `json:"culture"` // of its ground, 0 for none
	AreaKm2 float64 `json:"areaKm2"`
	// From and To are the first and the last era a state held it.
	From int `json:"from"`
	To   int `json:"to"`
}

// LostTown is a town that stood for a while in the past and is gone today.
type LostTown struct {
	Name     string  `json:"name"`
	Cell     int32   `json:"-"`
	Lon      float64 `json:"lon"` // degrees
	Lat      float64 `json:"lat"`
	Province int     `json:"province"`
	// From and To are the first and the last era it stood in; To is before
	// the present.
	From int `json:"from"`
	To   int `json:"to"`
	// Peak is the most people it held.
	Peak float64 `json:"peak"`
	// Cause is why it was left; By the polity that took the land when it was
	// sacked and Of the one that lost it, 0 for none.
	Cause string `json:"cause"`
	By    int    `json:"by,omitempty"`
	Of    int    `json:"of,omitempty"`
	// What is what was dug there, for a mining town: "silver", "coal", "salt".
	What string `json:"what,omitempty"`
}

// Polity is one state that held land at some time in the history. The
// present countries are polities too: polity k is country k+1.
type Polity struct {
	ID      int    `json:"id"` // index + 1
	Name    string `json:"name"`
	Culture int    `json:"culture"` // of its first capital, 0 for none
	Color   int    `json:"color"`   // colour index; neighbours never share one in any era
	// Country is the present country it is, 0 for a state that is gone.
	Country int `json:"country"`
	// Empire marks a state that rose by bringing others under it.
	Empire bool `json:"empire,omitempty"`
	// From and To are the first and the last era it held land; To is the
	// number of eras for a state that lasts to the present.
	From int `json:"from"`
	To   int `json:"to"`
	// Ruler is who rules it today, or who ruled it last, with the title:
	// "Queen Ysa III". House is that ruler's house, "" for an elected one,
	// and Reigns how many rulers it has had.
	Ruler  string `json:"ruler,omitempty"`
	House  string `json:"house,omitempty"`
	Reigns int    `json:"reigns,omitempty"`
}

// Reign is one ruler of one state.
type Reign struct {
	// Name is the ruler's with the number among those of the name: "Ysa III".
	Name  string `json:"name"`
	Title string `json:"title"` // "Queen"
	// Epithet is what the ruler is remembered as, "" for most: "the Conqueror".
	Epithet string `json:"epithet,omitempty"`
	// House is the ruling house, "" for a ruler who was chosen.
	House string `json:"house,omitempty"`
	// The reign runs from FromYearsAgo to ToYearsAgo; 0 for one who rules today.
	FromYearsAgo int `json:"fromYearsAgo"`
	ToYearsAgo   int `json:"toYearsAgo"`
	// Deeds are what happened in the reign, in the order it happened.
	Deeds []string `json:"deeds,omitempty"`
}

// Styled is the ruler with the title: "Queen Ysa III".
func (r Reign) Styled() string { return r.Title + " " + r.Name }

// EraState is one state's holdings in one era.
type EraState struct {
	ID        int     `json:"id"`       // its value in the era's layer, 1…254
	Polity    int     `json:"polity"`   // polity id
	Capital   int     `json:"capital"`  // province index of its seat
	LabelLon  float64 `json:"labelLon"` // deep inside its land, for its name on a map
	LabelLat  float64 `json:"labelLat"`
	AreaKm2   float64 `json:"areaKm2"`
	People    float64 `json:"people"` // living on its land in that era
	Provinces int     `json:"provinces"`
	// Ruler is who ruled it then, with the title.
	Ruler string `json:"ruler,omitempty"`
}

// Kinds of event.
const (
	EventRise     = "rise"     // a state appears on unclaimed land
	EventSettle   = "settle"   // a state takes unclaimed land
	EventConquest = "conquest" // a state takes another whole
	EventSplit    = "split"    // a state breaks away from another
	EventCollapse = "collapse" // an empire falls apart into several states
	EventUnite    = "unite"    // several states come under one empire
	EventWar      = "war"      // a state takes land from another, and both live on
	EventColony   = "colony"   // a state founds a colony over the sea
	EventMine     = "mine"     // a mine opens, or gives out
	EventLeave    = "leave"    // a state gives up land in the wild, and no one holds it after
)

// Event is something that happened between the era before and this one.
type Event struct {
	Kind string  `json:"kind"`
	Text string  `json:"text"`
	Lon  float64 `json:"lon"` // where it happened, degrees
	Lat  float64 `json:"lat"`
	// Polities are the ids of the states it concerns, the main one first.
	Polities []int `json:"polities"`
}

// Era is the political map at one moment.
type Era struct {
	YearsAgo int `json:"yearsAgo"`
	// Owner is the polity id holding each province, 0 for none.
	Owner []int `json:"owner"`
	// Marches is the polity id holding each march, 0 for none.
	Marches []int      `json:"marches"`
	States  []EraState `json:"states"`
	Events  []Event    `json:"events"`
	// Towns is the people living in each province's town, 0 for a town not
	// yet founded, and People those on each province's land, its town among
	// them. Total is everyone living under a state.
	Towns  []float64 `json:"towns"`
	People []float64 `json:"-"`
	Total  float64   `json:"people"`
}

type HistoryStats struct {
	Eras      int `json:"eras"`
	Years     int `json:"years"`
	Polities  int `json:"polities"`
	Empires   int `json:"empires"`
	Provinces int `json:"provinces"`
	Events    int `json:"events"`
	// The most states at once, and the largest share of the land one ever held.
	MostStates  int     `json:"mostStates"`
	LargestPct  float64 `json:"largestPct"`
	LargestName string  `json:"largestName"`
	// LostTowns is how many towns of the past are gone, and FirstPeople how
	// many people lived under the first states.
	LostTowns   int     `json:"lostTowns"`
	FirstPeople float64 `json:"firstPeople"`
	// Wars are the provinces taken in war, Colonies the colonies founded
	// over the sea, Mines the mines of the past that gave out, and Felled
	// the disasters that brought a change of their own.
	Wars     int `json:"wars"`
	Colonies int `json:"colonies"`
	Mines    int `json:"mines"`
	Felled   int `json:"felled"`
	// Marches are the stretches of the wild a state once held, and Risen
	// the countries of today that did not stand among the first states.
	Marches int `json:"marches"`
	Risen   int `json:"risen"`
}

// History is how the present countries came to be: a run of eras, oldest
// first, each a map of who held which province. The present itself is the
// countries stage's map and is not among the eras.
type History struct {
	Level int
	// Province is the province of each cell: -1 for water, -2 for land in no
	// province (land no country holds today).
	Province  []int32
	Provinces []Province
	// March is the march of each cell, -1 for none; nil when the history
	// has no marches. Marches are those some state held at some time.
	March    []int32
	Marches  []March
	Polities []Polity
	Eras     []Era
	// Lost are the towns that stood for a while and are gone today.
	Lost []LostTown
	// Reigns are the rulers of each polity, by polity id - 1, the first
	// ruler first.
	Reigns [][]Reign
	// Disasters are the calamities of the past, the oldest first: where and
	// when each struck, whom, and what came of it. The chronicle words them.
	Disasters []Disaster
	// StepYears is the time between two eras.
	StepYears int
	Stats     HistoryStats
	// Free says the history made the map: its ending was open, and the
	// countries of today are the states its last era holds.
	Free bool
}

// Province ids that are not provinces.
const (
	ProvinceWater = -1
	ProvinceNone  = -2
)

// EraIDs is the era's layer: per cell CountryWater, a state's id in the era,
// or CountryUnclaimed.
func (h *History) EraIDs(e int) []uint8 {
	era := h.Eras[e]
	local := make(map[int]uint8, len(era.States))
	for _, s := range era.States {
		local[s.Polity] = uint8(s.ID)
	}
	ids := make([]uint8, len(h.Province))
	for i, p := range h.Province {
		switch {
		case p == ProvinceWater:
			ids[i] = CountryWater
		default:
			if id, ok := local[h.Holder(e, i)]; ok {
				ids[i] = id
			} else {
				ids[i] = CountryUnclaimed
			}
		}
	}
	return ids
}

// Holder is the polity that held a cell in an era, 0 for none: the holder
// of its province, or of the march it lies in.
func (h *History) Holder(e, cell int) int {
	era := h.Eras[e]
	if p := h.Province[cell]; p >= 0 {
		return era.Owner[p]
	}
	if cell < len(h.March) {
		if m := h.March[cell]; m >= 0 && int(m) < len(era.Marches) {
			return era.Marches[m]
		}
	}
	return 0
}

func (o *History) SizeBytes() int64 {
	n := int64(len(o.Province)+len(o.March))*4 + 96*int64(len(o.Provinces)+len(o.Marches)) + 96*int64(len(o.Polities))
	for _, e := range o.Eras {
		n += 8*int64(len(e.Owner)) + 96*int64(len(e.States)) + 160*int64(len(e.Events)) + 8*int64(len(e.Towns)+len(e.People))
	}
	for _, list := range o.Reigns {
		n += 144 * int64(len(list))
	}
	return n + 128*int64(len(o.Lost)) + 256*int64(len(o.Disasters))
}

func (o *History) HashTo(w io.Writer) {
	w.Write(I32Bytes(o.Province))
	w.Write(I32Bytes(o.March))
	for _, m := range o.Marches {
		binary.Write(w, binary.LittleEndian, []int32{m.Cell, int32(m.Culture), int32(m.From), int32(m.To)})
		io.WriteString(w, m.Name)
	}
	for _, p := range o.Provinces {
		binary.Write(w, binary.LittleEndian, []int32{p.Town, int32(p.Country), int32(p.Culture), int32(p.Settled), int32(p.Founded)})
		io.WriteString(w, p.Name+"\n")
	}
	for _, p := range o.Polities {
		binary.Write(w, binary.LittleEndian, []int32{int32(p.Culture), int32(p.Color), int32(p.Country), int32(p.From), int32(p.To), int32(boolByte(p.Empire))})
		io.WriteString(w, p.Name+"\n")
	}
	for _, t := range o.Lost {
		binary.Write(w, binary.LittleEndian, []int32{t.Cell, int32(t.Province), int32(t.From), int32(t.To), int32(t.By), int32(t.Of)})
		binary.Write(w, binary.LittleEndian, t.Peak)
		io.WriteString(w, t.Name+"\n"+t.Cause+"\n"+t.What+"\n")
	}
	for _, d := range o.Disasters {
		binary.Write(w, binary.LittleEndian, []int32{int32(d.Era), int32(d.YearsAgo), int32(d.Province), int32(d.Polity), int32(d.Other), int32(len(d.Reached))})
		binary.Write(w, binary.LittleEndian, d.Severity)
		io.WriteString(w, d.Kind+"\n"+d.Outcome+"\n"+d.Taken+"\n")
	}
	for _, list := range o.Reigns {
		for _, r := range list {
			binary.Write(w, binary.LittleEndian, []int32{int32(r.FromYearsAgo), int32(r.ToYearsAgo)})
			io.WriteString(w, r.Title+"\n"+r.Name+"\n"+r.Epithet+"\n"+r.House+"\n")
		}
	}
	for _, e := range o.Eras {
		binary.Write(w, binary.LittleEndian, int32(e.YearsAgo))
		for _, v := range e.Owner {
			binary.Write(w, binary.LittleEndian, int32(v))
		}
		for _, v := range e.Marches {
			binary.Write(w, binary.LittleEndian, int32(v))
		}
		binary.Write(w, binary.LittleEndian, e.Towns)
		binary.Write(w, binary.LittleEndian, e.People)
		for _, s := range e.States {
			binary.Write(w, binary.LittleEndian, []int32{int32(s.ID), int32(s.Polity), int32(s.Capital)})
			binary.Write(w, binary.LittleEndian, []float64{s.LabelLon, s.LabelLat})
		}
		for _, ev := range e.Events {
			io.WriteString(w, ev.Kind+"\n"+ev.Text+"\n")
		}
	}
}

// ---- size + hashing ---------------------------------------------------------

func (o *Supercontinent) SizeBytes() int64 { return int64(len(o.Crust)) * 13 }
func (o *Plates) SizeBytes() int64         { return int64(len(o.Crust)) * 26 }
func (o *Drift) SizeBytes() int64 {
	n := int64(len(o.Crust)) * 21
	for _, f := range o.Frames {
		n += int64(len(f.Elevation)) * 5
	}
	return n
}
func (o *Surface) SizeBytes() int64 { return int64(len(o.Elevation)) * 4 }
func (o *SeaLevel) SizeBytes() int64 {
	return int64(len(o.Ocean)) + o.Basis.SizeBytes()
}
func (o *Climate) SizeBytes() int64 {
	return int64(len(o.TempA))*int64(52+4*(len(o.TempMonth)+len(o.PrecipMonth))) + int64(len(o.Swing))*4
}
func (o *Erosion) SizeBytes() int64 {
	return int64(len(o.Elevation))*5 + o.Basis.SizeBytes()
}
func (o *Hydrology) SizeBytes() int64 {
	n := int64(len(o.Receiver)) * 9
	for _, r := range o.Rivers {
		n += int64(len(r.Points))*12 + 32
	}
	return n
}
func (o *Biomes) SizeBytes() int64       { return int64(len(o.Biome)) }
func (o *Habitability) SizeBytes() int64 { return int64(len(o.Score)) * 9 }

func (o *Supercontinent) HashTo(w io.Writer) {
	w.Write(o.Crust)
	w.Write(F32Bytes(o.Thickness))
	w.Write(F32Bytes(o.Elevation))
	w.Write(F32Bytes(o.Craton))
}

func hashTable(w io.Writer, t []PlateInfo) {
	for _, p := range t {
		binary.Write(w, binary.LittleEndian, []float64{p.Axis.X, p.Axis.Y, p.Axis.Z, p.Rate})
	}
}

func (o *Plates) HashTo(w io.Writer) {
	w.Write(U16Bytes(o.Plate))
	w.Write(o.Crust)
	w.Write(F32Bytes(o.Thickness))
	w.Write(F32Bytes(o.Elevation))
	w.Write(F32Bytes(o.Age))
	w.Write(o.Orogeny)
	w.Write(o.Boundary)
	w.Write(U16Bytes(o.Block))
	hashTable(w, o.Table)
}

func (o *Drift) HashTo(w io.Writer) {
	w.Write(U16Bytes(o.Plate))
	w.Write(o.Crust)
	w.Write(F32Bytes(o.Thickness))
	w.Write(F32Bytes(o.Elevation))
	w.Write(F32Bytes(o.Age))
	w.Write(o.Orogeny)
	w.Write(o.Boundary)
	hashTable(w, o.Table)
	for _, f := range o.Frames {
		w.Write(I16Bytes(f.Elevation))
		w.Write(U16Bytes(f.Plate))
		w.Write(f.Crust)
	}
}

func (o *Surface) HashTo(w io.Writer) { w.Write(F32Bytes(o.Elevation)) }

func (o *SeaLevel) HashTo(w io.Writer) {
	w.Write(F32Bytes([]float32{o.SeaLevel}))
	w.Write(o.Ocean)
}

func (o *Climate) HashTo(w io.Writer) {
	for _, f := range [][]float32{o.TempA, o.TempB, o.TempWarm, o.TempCold, o.PrecipA, o.PrecipB,
		o.WindA[0], o.WindA[1], o.WindB[0], o.WindB[1], o.Current[0], o.Current[1], o.Ice} {
		w.Write(F32Bytes(f))
	}
	for _, f := range o.TempMonth {
		w.Write(F32Bytes(f))
	}
	for _, f := range o.PrecipMonth {
		w.Write(F32Bytes(f))
	}
	w.Write(F32Bytes(o.Swing))
}

func (o *Erosion) HashTo(w io.Writer) {
	w.Write(F32Bytes(o.Elevation))
	w.Write(F32Bytes([]float32{o.SeaLevel}))
	w.Write(o.Ocean)
}

func (o *Hydrology) HashTo(w io.Writer) {
	w.Write(I32Bytes(o.Receiver))
	w.Write(F32Bytes(o.Discharge))
	w.Write(o.Lake)
	for _, r := range o.Rivers {
		w.Write([]byte{byte(r.Order)})
		for _, p := range r.Points {
			w.Write(F32Bytes(p[:]))
		}
	}
}

func (o *Biomes) HashTo(w io.Writer) { w.Write(o.Biome) }

func (o *Habitability) HashTo(w io.Writer) {
	w.Write(F32Bytes(o.Score))
	w.Write(o.Limit)
}

func (o *Countries) SizeBytes() int64 {
	n := int64(len(o.Country)) + int64(len(o.Culture)) + 4*int64(len(o.Density)) + 160*int64(len(o.Table)) + 80*int64(len(o.Cities)) +
		112*int64(len(o.Features)) + 112*int64(len(o.Cultures)) + 176*int64(len(o.Sights))
	for _, f := range o.Features {
		n += 16 * int64(len(f.Path))
	}
	for _, r := range o.Roads {
		n += int64(len(r.Points))*8 + 24
	}
	for _, r := range o.RoadPaths {
		n += int64(len(r))*4 + 24
	}
	for _, r := range o.Lanes {
		n += int64(len(r.Points))*8 + 24
	}
	for _, r := range o.LanePaths {
		n += int64(len(r))*4 + 24
	}
	n += 48*int64(len(o.Ports)) + 40*int64(len(o.Table))
	for _, d := range o.Deposits {
		n += 160 + 8*int64(len(d.Contested))
	}
	return n
}

func (o *Countries) HashTo(w io.Writer) {
	w.Write(o.Country)
	for _, c := range o.Table {
		binary.Write(w, binary.LittleEndian, c.Capital)
		io.WriteString(w, c.Name+"\n"+c.CapitalName+"\n")
	}
	for _, c := range o.Cities {
		binary.Write(w, binary.LittleEndian, c.Cell)
		io.WriteString(w, c.Name+"\n")
	}
	w.Write(F32Bytes(o.Density))
	for _, c := range o.Table {
		binary.Write(w, binary.LittleEndian, []float64{c.Population, c.CapitalPopulation})
	}
	for _, c := range o.Cities {
		binary.Write(w, binary.LittleEndian, c.Population)
	}
	for _, r := range o.Roads {
		for _, p := range r.Points {
			w.Write(F32Bytes(p[:]))
		}
		w.Write([]byte{0})
	}
	for _, f := range o.Features {
		binary.Write(w, binary.LittleEndian, f.Cell)
		io.WriteString(w, f.Kind+"\n"+f.Name+"\n")
	}
	w.Write(o.Culture)
	for _, c := range o.Cultures {
		binary.Write(w, binary.LittleEndian, c.Hearth)
		io.WriteString(w, c.Name+"\n")
	}
	for _, s := range o.Sights {
		binary.Write(w, binary.LittleEndian, s.Cell)
		io.WriteString(w, s.Kind+"\n"+s.Name+"\n"+s.Note+"\n")
	}
	for _, c := range o.Table {
		for _, id := range c.Neighbours {
			binary.Write(w, binary.LittleEndian, int32(id))
		}
		w.Write([]byte{0})
		if c.Peak != nil {
			binary.Write(w, binary.LittleEndian, c.Peak.Cell)
			io.WriteString(w, c.Peak.Name+"\n")
		}
		if c.River != nil {
			binary.Write(w, binary.LittleEndian, c.River.Km)
			io.WriteString(w, c.River.Name+"\n")
		}
	}
	// Keys, hand edits and the lines names run along.
	for _, c := range o.Table {
		pinned := byte(0)
		if c.Pinned {
			pinned = 1
		}
		io.WriteString(w, c.Key+"\n"+c.CapitalKey+"\n")
		w.Write([]byte{pinned})
		if c.Peak != nil {
			io.WriteString(w, c.Peak.Key+"\n")
		}
	}
	for _, c := range o.Cities {
		io.WriteString(w, c.Key+"\n")
	}
	for _, c := range o.Cultures {
		io.WriteString(w, c.Key+"\n")
	}
	for _, f := range o.Features {
		io.WriteString(w, f.Key+"\n")
		for _, p := range f.Path {
			binary.Write(w, binary.LittleEndian, p)
		}
		w.Write([]byte{0})
	}
	for _, s := range o.Sights {
		io.WriteString(w, s.Key+"\n")
	}
	// Resources, ports and sea lanes.
	for _, c := range o.Table {
		w.Write([]byte{boolByte(c.CapitalPort)})
		if r := c.Resources; r != nil {
			binary.Write(w, binary.LittleEndian, []float64{r.Ore, r.Coal, r.Salt, r.Soil})
		}
	}
	for _, c := range o.Cities {
		w.Write([]byte{boolByte(c.Port)})
	}
	for _, p := range o.Ports {
		binary.Write(w, binary.LittleEndian, []int32{int32(p.Site), p.Town, p.Cell})
		binary.Write(w, binary.LittleEndian, p.Harbour)
	}
	for _, r := range o.Lanes {
		for _, p := range r.Points {
			w.Write(F32Bytes(p[:]))
		}
		w.Write([]byte{0})
	}
	for _, d := range o.Deposits {
		binary.Write(w, binary.LittleEndian, d.Cell)
		binary.Write(w, binary.LittleEndian, d.Richness)
		io.WriteString(w, d.Key+"\n"+d.Kind+"\n"+d.What+"\n"+d.Name+"\n"+d.Note+"\n")
		binary.Write(w, binary.LittleEndian, int32(d.Country))
		for _, id := range d.Contested {
			binary.Write(w, binary.LittleEndian, int32(id))
		}
		w.Write([]byte{0})
	}
	binary.Write(w, binary.LittleEndian, []float64{float64(o.Stats.Ports), o.Stats.LaneKm, float64(o.Stats.Deposits)})
	// Families, what the names mean, and the towns put by hand.
	for _, c := range o.Cultures {
		binary.Write(w, binary.LittleEndian, []int32{int32(c.Family), int32(c.Parent), int32(c.SplitYearsAgo)})
	}
	for _, f := range o.Families {
		io.WriteString(w, f.Name+"\n")
	}
	for _, c := range o.Table {
		io.WriteString(w, c.CapitalMeaning+"\n")
	}
	for _, c := range o.Cities {
		io.WriteString(w, c.Meaning+"\n")
		w.Write([]byte{boolByte(c.Placed)})
	}
	for _, f := range o.Features {
		io.WriteString(w, f.Meaning+"\n")
	}
	for _, s := range o.Sights {
		io.WriteString(w, s.Meaning+"\n")
	}
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// ---- little-endian array codecs (also the .planet file format) -------------

func F32Bytes(f []float32) []byte {
	b := make([]byte, 4*len(f))
	for i, v := range f {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	return b
}

func BytesF32(b []byte) []float32 {
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return f
}

func U16Bytes(f []uint16) []byte {
	b := make([]byte, 2*len(f))
	for i, v := range f {
		binary.LittleEndian.PutUint16(b[2*i:], v)
	}
	return b
}

func BytesU16(b []byte) []uint16 {
	f := make([]uint16, len(b)/2)
	for i := range f {
		f[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return f
}

func I16Bytes(f []int16) []byte {
	b := make([]byte, 2*len(f))
	for i, v := range f {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	return b
}

func BytesI16(b []byte) []int16 {
	f := make([]int16, len(b)/2)
	for i := range f {
		f[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return f
}

func I32Bytes(f []int32) []byte {
	b := make([]byte, 4*len(f))
	for i, v := range f {
		binary.LittleEndian.PutUint32(b[4*i:], uint32(v))
	}
	return b
}
