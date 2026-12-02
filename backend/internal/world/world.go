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

// CmPerYr converts an angular rate (rad/Myr) to a surface speed.
func CmPerYr(radPerMyr float64) float64 { return radPerMyr * geo.EarthRadiusKm / 10 }

// RadPerMyr converts a surface speed in cm/yr to an angular rate.
func RadPerMyr(cmPerYr float64) float64 { return cmPerYr * 10 / geo.EarthRadiusKm }

// FillDerived computes the UI-facing fields of a plate row.
func (p *PlateInfo) FillDerived() {
	deg := 180 / math.Pi
	lon, lat := geo.LonLat(p.Axis)
	p.PoleLon, p.PoleLat = lon*deg, lat*deg
	lon, lat = geo.LonLat(p.Centroid)
	p.CentroidLon, p.CentroidLat = lon*deg, lat*deg
	p.SpeedCmYr = CmPerYr(p.Rate)
	v := p.Omega().Cross(p.Centroid)
	p.VelEast = CmPerYr(v.Dot(geo.East(p.Centroid)))
	p.VelNorth = CmPerYr(v.Dot(geo.North(p.Centroid)))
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
	Table     []PlateInfo
	Center    geo.Vec3
}

// Frame is one drift snapshot on the tectonic grid.
type Frame struct {
	Myr       float64
	Elevation []int16
	Plate     []uint16
	Crust     []uint8
	SeaLevel  float32 // provisional, for display only
}

type DriftStats struct {
	Substeps       int     `json:"substeps"`
	Particles      int     `json:"particles"`
	Cells          int     `json:"cells"`
	MinParticles   int     `json:"minParticles"`
	MaxParticles   int     `json:"maxParticles"`
	Subducted      int     `json:"subducted"`
	Collided       int     `json:"collided"`
	Spawned        int     `json:"spawned"`
	PlateMerges    int     `json:"plateMerges"`
	Resamples      int     `json:"resamples"`
	ContinentalPct float64 `json:"continentalPct"`
	TotalMyr       float64 `json:"totalMyr"`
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
	Stats    ClimateStats
}

type ClimateStats struct {
	MeanTemp       float64 `json:"meanTemp"`
	MeanLandPrecip float64 `json:"meanLandPrecip"` // mm/yr
	MeanPrecip     float64 `json:"meanPrecip"`     // mm/yr, whole globe
	Landmasses     int     `json:"landmasses"`
	IcePct         float64 `json:"icePct"` // share of the land under an ice sheet
}

type Erosion struct {
	Level     int
	Elevation []float32
	SeaLevel  float32
	Ocean     []uint8
	LandFrac  float64
	Basis     *CurrentBasis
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
	ID           int     `json:"id"`  // 1…N, the value in Countries.Country
	Capital      int32   `json:"-"`   // surface cell
	CapitalLon   float64 `json:"lon"` // degrees
	CapitalLat   float64 `json:"lat"`
	AreaKm2      float64 `json:"areaKm2"`
	Habitability float64 `json:"habitability"` // area-weighted mean over its scored land
	Color        int     `json:"color"`        // colour index; land neighbours never share one
	Name         string  `json:"name"`
	CapitalName  string  `json:"capital"`
	LabelLon     float64 `json:"labelLon"` // deep inside the country, for its name on a map
	LabelLat     float64 `json:"labelLat"`
	Population   float64 `json:"population"` // people
	// People living in the capital itself.
	CapitalPopulation float64 `json:"capitalPopulation"`
	// The id of the culture whose language the country speaks, 0 for none.
	Culture int `json:"culture"`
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
}

// City is a settlement other than a capital.
type City struct {
	Name    string  `json:"name"`
	Cell    int32   `json:"-"`   // surface cell
	Lon     float64 `json:"lon"` // degrees
	Lat     float64 `json:"lat"`
	Country int     `json:"country"` // the id of the country it lies in, 0 for none
	// People living in the city itself.
	Population float64 `json:"population"`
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
	Name string  `json:"name"`
	Cell int32   `json:"-"`   // the surface cell its name stands on
	Lon  float64 `json:"lon"` // degrees
	Lat  float64 `json:"lat"`
	// Size is the area in km², or for a river its length in km. It decides how
	// early the name shows on a map.
	Size float64 `json:"size"`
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
	ID       int     `json:"id"` // 1…K, the value in Countries.Culture
	Name     string  `json:"name"`
	Hearth   int32   `json:"-"`   // the surface cell it spread from
	Lon      float64 `json:"lon"` // the hearth, degrees
	Lat      float64 `json:"lat"`
	AreaKm2  float64 `json:"areaKm2"`
	Speakers float64 `json:"speakers"` // people living on its land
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
	Name  string  `json:"name"`
	Cell  int32   `json:"-"`
	Lon   float64 `json:"lon"` // degrees
	Lat   float64 `json:"lat"`
	Note  string  `json:"note"`  // one line: its figure and what makes it notable
	Major bool    `json:"major"` // the greatest of its kind: shown from far out
}

// Road is one stretch of the road network: lon°, lat° per vertex.
type Road struct {
	Points [][2]float32 `json:"points"`
}

type Countries struct {
	Level   int
	Country []uint8 // CountryWater, a country id, or CountryUnclaimed
	Table   []CountryInfo
	Cities  []City
	// Density is people per km² living on the land; 0 on water and unscored land.
	Density  []float32
	Roads    []Road
	Features []Feature
	// Culture is CultureWater, a culture id, or CultureNone; nil when no
	// cultures were grown.
	Culture  []uint8
	Cultures []CultureInfo
	Sights   []Sight
	Stats    CountryStats
}

// ---- size + hashing ---------------------------------------------------------

func (o *Supercontinent) SizeBytes() int64 { return int64(len(o.Crust)) * 13 }
func (o *Plates) SizeBytes() int64         { return int64(len(o.Crust)) * 24 }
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
func (o *Climate) SizeBytes() int64 { return int64(len(o.TempA)) * 52 }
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
	n := int64(len(o.Country)) + int64(len(o.Culture)) + 4*int64(len(o.Density)) + 128*int64(len(o.Table)) + 64*int64(len(o.Cities)) +
		96*int64(len(o.Features)) + 96*int64(len(o.Cultures)) + 160*int64(len(o.Sights))
	for _, r := range o.Roads {
		n += int64(len(r.Points))*8 + 24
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
