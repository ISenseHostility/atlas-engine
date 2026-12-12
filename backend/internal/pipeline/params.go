package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"

	"planet/internal/geo"
	"planet/internal/rng"
	"planet/internal/sculpt"
)

// Params is the full recipe of a world. Same seed + same params = same world.
type Params struct {
	Seed string `json:"seed"`

	// supercontinent
	PlanetRadius    float64 `json:"planetRadius"`
	TectonicLevel   int     `json:"tectonicLevel"`
	LandPct         float64 `json:"landPct"`
	HoldSeaLevel    int     `json:"holdSeaLevel"` // 1: land % only sets the sea level at the start
	CrustFactor     float64 `json:"crustFactor"`
	ContinentalLock float64 `json:"continentalLock"`
	CratonCount     int     `json:"cratonCount"`
	CoastRoughness  float64 `json:"coastRoughness"`

	// plates
	ContinentalPlates int     `json:"continentalPlates"`
	OceanicPlates     int     `json:"oceanicPlates"`
	RiftWiggle        float64 `json:"riftWiggle"`
	SpeedMin          float64 `json:"speedMin"`
	SpeedMax          float64 `json:"speedMax"`

	// drift
	DriftSteps         int     `json:"driftSteps"`
	MyrPerStep         float64 `json:"myrPerStep"`
	SubductionStrength float64 `json:"subductionStrength"`
	CollisionStrength  float64 `json:"collisionStrength"`
	DriftErosion       float64 `json:"driftErosion"`
	SnapshotInterval   int     `json:"snapshotInterval"`
	SinkAge            float64 `json:"sinkAge"`
	Hotspots           int     `json:"hotspots"`
	IslandHeight       float64 `json:"islandHeight"`
	// CyclePhase says which moment of the supercontinent cycle the world is
	// taken at: 0 the end of the drift, 1 when the continents lay most
	// scattered, 2 when they had gathered again after that.
	CyclePhase int `json:"cyclePhase"`

	// surface
	SurfaceLevel    int     `json:"surfaceLevel"`
	DetailAmplitude float64 `json:"detailAmplitude"`
	DetailOctaves   int     `json:"detailOctaves"`
	CoastDetail     float64 `json:"coastDetail"`
	// Sketch is a land mask drawn by hand and Brushes the terrain strokes,
	// as the sculpt package writes them; "" for none.
	Sketch  string `json:"sketch"`
	Brushes string `json:"brushes"`
	// The shaping of the continents, on the terrain the drift leaves: how
	// many continents there are to be (0 leaves them as they drifted), how
	// far their lowlands are broken into sounds and islands, and how many
	// island chains and inland seas are added.
	Continents    int     `json:"continents"`
	Fragmentation float64 `json:"fragmentation"`
	Archipelagos  int     `json:"archipelagos"`
	InlandSeas    int     `json:"inlandSeas"`

	// climate
	AxialTilt    float64 `json:"axialTilt"`
	StarStrength float64 `json:"starStrength"`
	Monsoon      float64 `json:"monsoon"`
	DayLength    float64 `json:"dayLength"`
	Eccentricity float64 `json:"eccentricity"`
	Perihelion   float64 `json:"perihelion"`
	MonthlyRain  int     `json:"monthlyRain"` // 1: the rain of each month is modelled on its own

	// erosion
	ErosionIterations int     `json:"erosionIterations"`
	Erodibility       float64 `json:"erodibility"`
	ErosionM          float64 `json:"erosionM"`
	TalusAngle        float64 `json:"talusAngle"`
	SeaLevelShift     float64 `json:"seaLevelShift"`
	IceSeaLevel       int     `json:"iceSeaLevel"` // 1: the water held in the ice sheets is taken from the sea

	// hydrology
	RiverThreshold  float64 `json:"riverThreshold"`
	LakeEvaporation float64 `json:"lakeEvaporation"`

	// biomes: optional replacement for the built-in threshold table.
	BiomeTable json.RawMessage `json:"biomeTable,omitempty"`

	// habitability
	WeightTemperature float64 `json:"weightTemperature"`
	WeightWater       float64 `json:"weightWater"`
	WeightFood        float64 `json:"weightFood"`
	WeightTerrain     float64 `json:"weightTerrain"`
	CoastBonus        float64 `json:"coastBonus"`
	CoastReach        float64 `json:"coastReach"`
	HazardPenalty     float64 `json:"hazardPenalty"`
	HazardReach       float64 `json:"hazardReach"`
	RegionalShare     float64 `json:"regionalShare"`
	RegionalRadius    float64 `json:"regionalRadius"`
	RiverReach        float64 `json:"riverReach"`
	LakeWater         float64 `json:"lakeWater"`
	FloodplainBonus   float64 `json:"floodplainBonus"`
	VolcanicBonus     float64 `json:"volcanicBonus"`
	VolcanicReach     float64 `json:"volcanicReach"`

	// resources
	ResourceAbundance float64 `json:"resourceAbundance"`

	// chronicle
	Disasters float64 `json:"disasters"`

	// nature: the moons
	Moons     int     `json:"moons"`
	MoonMonth float64 `json:"moonMonth"`

	// countries
	CountryCount       int     `json:"countryCount"`
	CapitalSpread      float64 `json:"capitalSpread"`
	Wilderness         float64 `json:"wilderness"`
	MountainBarrier    float64 `json:"mountainBarrier"`
	RiverBarrier       float64 `json:"riverBarrier"`
	SeaReach           float64 `json:"seaReach"`
	WastelandBarrier   float64 `json:"wastelandBarrier"`
	RiverTravel        float64 `json:"riverTravel"`
	HeartlandAdvantage float64 `json:"heartlandAdvantage"`
	CityCount          int     `json:"cityCount"`
	CityPull           float64 `json:"cityPull"`
	WorldPopulation    float64 `json:"worldPopulation"`
	CultureCount       int     `json:"cultureCount"`
	CultureBarrier     float64 `json:"cultureBarrier"`
	NaturalBorders     float64 `json:"naturalBorders"`
	RoadDensity        float64 `json:"roadDensity"`
	ResourcePull       float64 `json:"resourcePull"`
	SeaRoutes          float64 `json:"seaRoutes"`
	// Edits holds the names and capitals given by hand, as canonical JSON
	// text; "" for none. See ParseEdits.
	Edits string `json:"edits"`

	// history
	HistoryCenturies int     `json:"historyCenturies"`
	HistoryTurmoil   float64 `json:"historyTurmoil"`
	// FreeHistory lets the history make the map (1): the countries of today
	// are the states its last era holds, and the countries stage draws the
	// map again from them. 0 draws the map first and fits the history to it.
	FreeHistory int `json:"freeHistory"`

	// faiths
	FaithCount int `json:"faithCount"`

	// Monsters puts the things out of tales among the beasts and plants,
	// and FantasyRaces makes some of the peoples something other than human
	// (1 for each, 0 for a world without). No stage reads either: the beasts
	// and the peoples are read off the finished world when asked for.
	Monsters     int `json:"monsters"`
	FantasyRaces int `json:"fantasyRaces"`
	// MadeRaces makes the peoples that are not human races of the world's
	// own, each put together for the country it arose in, in place of the
	// elves and dwarves of the tales. It does nothing without FantasyRaces.
	MadeRaces int `json:"madeRaces"`
	// SpeciesRichness is how many kinds of beast, plant and monster each
	// sort of country has in a realm: 1 is two to four beasts, a plant or
	// two and one to three monsters, 2 twice that. No stage reads it either.
	SpeciesRichness float64 `json:"speciesRichness"`
	// StrangeLife adds kinds no list foresaw, put together part by part
	// for this world: 0 none, 1 about two to each sort of country in each
	// realm. No stage reads it.
	StrangeLife float64 `json:"strangeLife"`

	// Notes holds the pins stuck on the planet by hand, as canonical JSON
	// (see notes.go). No stage reads it.
	Notes string `json:"notes"`
	// Region is the square of the regional zoom that is open,
	// "lon,lat,sizeKm,size", and Regions the named squares kept for later,
	// as canonical JSON (see regions.go). No stage reads either.
	Region  string `json:"region"`
	Regions string `json:"regions"`
	// View is what a shared link says of the page beside the world: the
	// layer, the clock's day and hour, the open card and the pinned spot,
	// as the app writes them (see CanonicalView). No stage reads it.
	View string `json:"view"`

	// ImportID ties a recipe to one uploaded .planet file (a hash of its
	// content). It is part of every stage key, so uploaded data can never be
	// served to someone generating the same seed and settings.
	ImportID string `json:"importId,omitempty"`
}

// ParamSpec describes one tunable for the UI.
type ParamSpec struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Stage    string  `json:"stage"`
	Kind     string  `json:"kind"` // "text", "int", "number" or "bool" (0 or 1)
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Step     float64 `json:"step"`
	Default  any     `json:"default"`
	Advanced bool    `json:"advanced,omitempty"`
	Hidden   bool    `json:"hidden,omitempty"` // never shown in the settings panel
	Hint     string  `json:"hint,omitempty"`
}

var specs = []ParamSpec{
	{Key: "seed", Label: "Seed", Stage: "supercontinent", Kind: "text", Default: "terra"},
	{Key: "planetRadius", Label: "Planet radius (km)", Stage: "supercontinent", Kind: "number", Min: 3000, Max: 15000, Step: 50, Default: geo.EarthRadiusKm, Hint: "Earth is 6371 km and Mars 3390; distances and areas scale with it, and a larger planet has more wind belts"},
	{Key: "tectonicLevel", Label: "Tectonic grid level", Stage: "supercontinent", Kind: "int", Min: 5, Max: 7, Step: 1, Default: 6, Advanced: true, Hint: "6 ≈ 110 km cells; 7 costs about 4× the drift time"},
	{Key: "landPct", Label: "Land %", Stage: "supercontinent", Kind: "number", Min: 5, Max: 95, Step: 1, Default: 29.0},
	{Key: "holdSeaLevel", Label: "Land % at the start only", Stage: "supercontinent", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 0, Hint: "fits the sea level to land % once, as the supercontinent breaks up, and holds it there: drift, mountain building and erosion then decide how much land the finished world has"},
	{Key: "crustFactor", Label: "Continental crust factor", Stage: "supercontinent", Kind: "number", Min: 1, Max: 2, Step: 0.01, Default: 1.35, Advanced: true, Hint: "continental crust = factor × land %"},
	{Key: "continentalLock", Label: "Continental crust % lock", Stage: "supercontinent", Kind: "number", Min: 0, Max: 95, Step: 1, Default: 0.0, Advanced: true, Hint: "0 = off. Set it to move sea level without rerunning the drift"},
	{Key: "cratonCount", Label: "Cratons", Stage: "supercontinent", Kind: "int", Min: 1, Max: 12, Step: 1, Default: 4},
	{Key: "coastRoughness", Label: "Coastline roughness", Stage: "supercontinent", Kind: "number", Min: 0, Max: 1, Step: 0.01, Default: 0.5},

	{Key: "continentalPlates", Label: "Continental blocks", Stage: "plates", Kind: "int", Min: 1, Max: 20, Step: 1, Default: 6, Hint: "the pieces the supercontinent is welded from. It starts as one plate and rifts along the welds, one at a time, where it is pulled apart; 1 = it never rifts"},
	{Key: "oceanicPlates", Label: "Oceanic plates", Stage: "plates", Kind: "int", Min: 1, Max: 20, Step: 1, Default: 6, Hint: "one is a giant and the rest fall away in size, as on Earth"},
	{Key: "riftWiggle", Label: "Rift wiggle", Stage: "plates", Kind: "number", Min: 0, Max: 1, Step: 0.01, Default: 0.5, Hint: "how much the welds between the blocks, where rifts open, wander"},
	{Key: "speedMin", Label: "Slab speed, young floor (cm/yr)", Stage: "plates", Kind: "number", Min: 0.5, Max: 10, Step: 0.1, Default: 2.0, Hint: "how fast new sea floor sinks at a trench. A plate pulled by a trench moves at about its slab's speed; plates without one creep"},
	{Key: "speedMax", Label: "Slab speed, old floor (cm/yr)", Stage: "plates", Kind: "number", Min: 1, Max: 15, Step: 0.1, Default: 8.0, Hint: "how fast sea floor 100 Myr old or more sinks: no plate moves faster than this"},

	{Key: "driftSteps", Label: "Steps", Stage: "drift", Kind: "int", Min: 1, Max: 500, Step: 1, Default: 100},
	{Key: "myrPerStep", Label: "Myr per step", Stage: "drift", Kind: "number", Min: 0.5, Max: 10, Step: 0.5, Default: 2.0},
	{Key: "subductionStrength", Label: "Subduction strength", Stage: "drift", Kind: "number", Min: 0, Max: 3, Step: 0.05, Default: 1.0},
	{Key: "collisionStrength", Label: "Collision strength", Stage: "drift", Kind: "number", Min: 0, Max: 3, Step: 0.05, Default: 1.0},
	{Key: "driftErosion", Label: "Drift erosion rate", Stage: "drift", Kind: "number", Min: 0, Max: 5, Step: 0.05, Default: 1.0},
	{Key: "snapshotInterval", Label: "Snapshot every N steps", Stage: "drift", Kind: "int", Min: 1, Max: 50, Step: 1, Default: 1},
	{Key: "sinkAge", Label: "Sea floor sinks after (Myr)", Stage: "drift", Kind: "number", Min: 60, Max: 400, Step: 10, Default: 180.0, Hint: "sea floor older than this starts down a trench of its own, also off a quiet coast: lower closes oceans sooner. Earth's oldest sea floor is about 180 Myr"},
	{Key: "hotspots", Label: "Hotspots", Stage: "drift", Kind: "int", Min: 0, Max: 24, Step: 1, Default: 6, Advanced: true, Hint: "mantle plumes that leave island chains"},
	{Key: "islandHeight", Label: "Island height", Stage: "drift", Kind: "number", Min: 0, Max: 3, Step: 0.05, Default: 1.5, Hint: "how high hotspot and island-arc volcanoes build; 0 keeps them all under water"},
	{Key: "cyclePhase", Label: "Supercontinent cycle", Stage: "drift", Kind: "int", Min: 0, Max: 2, Step: 1, Default: 0, Hint: "which moment of the drift the world is taken at: 0 its end, 1 when the continents lay most scattered, 2 when they had gathered again after that. The drift runs its whole length and the timeline stops at the moment taken; give it 400 Myr or more for the continents to gather again"},

	{Key: "surfaceLevel", Label: "Surface grid level", Stage: "surface", Kind: "int", Min: 7, Max: 9, Step: 1, Default: 8, Advanced: true, Hint: "8 ≈ 28 km cells; 9 is 4× slower"},
	{Key: "detailAmplitude", Label: "Detail noise amplitude", Stage: "surface", Kind: "number", Min: 0, Max: 3, Step: 0.05, Default: 1.0},
	{Key: "detailOctaves", Label: "Detail noise octaves", Stage: "surface", Kind: "int", Min: 1, Max: 10, Step: 1, Default: 6},
	{Key: "coastDetail", Label: "Coastline detail", Stage: "surface", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.6, Hint: "0 follows the tectonic cells; higher values break their edges into bays, capes and islands"},

	{Key: "continents", Label: "Continents", Stage: "surface", Kind: "int", Min: 0, Max: 12, Step: 1, Default: 0, Hint: "how many continents the world is to have: 0 leaves them as the drift made them. A great landmass is parted by a seaway through its lowlands, two that lie near are joined by an isthmus, and one too many far out at sea is drowned to its heights. A continent is a landmass of 5 million km² or more"},
	{Key: "fragmentation", Label: "Fragmentation", Stage: "surface", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0, Hint: "how far the lowlands of the continents are broken up by sounds and straits, leaving their heights as peninsulas and islands; 0 leaves the coasts as the drift made them. Land % still holds: the sea falls to make up for what is drowned"},
	{Key: "archipelagos", Label: "Archipelagos", Stage: "surface", Kind: "int", Min: 0, Max: 12, Step: 1, Default: 0, Hint: "chains of islands raised in the open sea, well away from the continents"},
	{Key: "inlandSeas", Label: "Inland seas", Stage: "surface", Kind: "int", Min: 0, Max: 6, Step: 1, Default: 0, Hint: "deep basins sunk into the interiors of the largest continents, each a sea of its own with no way out to the ocean"},
	{Key: "sketch", Label: "Sketch", Stage: "surface", Kind: "text", Default: "", Hidden: true},
	{Key: "brushes", Label: "Brushes", Stage: "surface", Kind: "text", Default: "", Hidden: true},

	{Key: "axialTilt", Label: "Axial tilt (°)", Stage: "climate", Kind: "number", Min: 0, Max: 60, Step: 0.5, Default: 23.5},
	{Key: "starStrength", Label: "Star strength", Stage: "climate", Kind: "number", Min: 0.7, Max: 1.3, Step: 0.01, Default: 1.0, Hint: "1 % is worth about 1.2 °C; below about 0.9 the planet freezes over"},
	{Key: "dayLength", Label: "Day length (hours)", Stage: "climate", Kind: "number", Min: 6, Max: 240, Step: 1, Default: 24.0, Hint: "a faster spin gives more and narrower wind belts and colder poles; a slow one evens the heat out"},
	{Key: "eccentricity", Label: "Orbit eccentricity", Stage: "climate", Kind: "number", Min: 0, Max: 0.4, Step: 0.005, Default: 0, Hint: "0 is a circle; Earth 0.017, Mars 0.093. The planet is nearer its star for part of the year, and the season there is shorter and stronger"},
	{Key: "perihelion", Label: "Perihelion (°)", Stage: "climate", Kind: "number", Min: 0, Max: 360, Step: 1, Default: 283, Advanced: true, Hint: "where in the year the planet is nearest its star, from the northern spring equinox: 90 at the northern summer solstice, 270 at the northern winter one (Earth 283)"},
	{Key: "monthlyRain", Label: "Rain month by month", Stage: "climate", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 0, Hint: "works out the winds and the rain of each of the twelve months on its own, so a monsoon breaks when its winds turn and not on a smooth curve; the year's totals stay as they are. Several times slower"},
	{Key: "monsoon", Label: "Monsoon pull", Stage: "climate", Kind: "number", Min: 0, Max: 2, Step: 0.05, Default: 1.0, Advanced: true, Hint: "summer winds drawn toward hot continents"},

	{Key: "erosionIterations", Label: "Iterations", Stage: "erosion", Kind: "int", Min: 0, Max: 60, Step: 1, Default: 20},
	{Key: "erodibility", Label: "Erodibility K", Stage: "erosion", Kind: "number", Min: 0, Max: 5, Step: 0.05, Default: 1.0},
	{Key: "erosionM", Label: "Area exponent m", Stage: "erosion", Kind: "number", Min: 0.3, Max: 0.7, Step: 0.01, Default: 0.5},
	{Key: "talusAngle", Label: "Talus angle (°)", Stage: "erosion", Kind: "number", Min: 1, Max: 20, Step: 0.5, Default: 4.0},
	{Key: "seaLevelShift", Label: "Sea level change (m)", Stage: "erosion", Kind: "number", Min: -300, Max: 300, Step: 5, Default: 0.0, Hint: "raises or lowers the sea on the finished terrain; land % no longer holds exactly when it is not 0"},
	{Key: "iceSeaLevel", Label: "Ice lowers the sea", Stage: "erosion", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 0, Hint: "takes the water held in the ice sheets out of the sea: a cold world has a lower sea and wider shores, and land % no longer holds exactly"},

	{Key: "riverThreshold", Label: "River threshold (m³/s)", Stage: "hydrology", Kind: "number", Min: 20, Max: 5000, Step: 10, Default: 300.0},
	{Key: "lakeEvaporation", Label: "Lake evaporation factor", Stage: "hydrology", Kind: "number", Min: 0, Max: 5, Step: 0.05, Default: 1.0},

	{Key: "weightTemperature", Label: "Temperature weight", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.30, Hint: "the four weights are shares: only their sizes relative to each other matter"},
	{Key: "weightWater", Label: "Water weight", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.30},
	{Key: "weightFood", Label: "Food weight", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.25},
	{Key: "weightTerrain", Label: "Terrain weight", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.15},
	{Key: "coastBonus", Label: "Coast bonus", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.25, Hint: "extra score right at the sea, for trade, fishing and a milder climate"},
	{Key: "hazardPenalty", Label: "Plate boundary hazard", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.30, Hint: "score lost where plates collide, to earthquakes and volcanoes"},
	{Key: "lakeWater", Label: "Lake water", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.80, Hint: "how well a freshwater lake supplies its shore; 0 leaves lakes out"},
	{Key: "regionalShare", Label: "Regional share", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.30, Hint: "how much of a place's score comes from the land around it"},
	{Key: "coastReach", Label: "Coast reach (km)", Stage: "habitability", Kind: "number", Min: 5, Max: 500, Step: 5, Default: 30.0, Advanced: true, Hint: "distance over which the coast bonus fades to about a third"},
	{Key: "hazardReach", Label: "Hazard reach (km)", Stage: "habitability", Kind: "number", Min: 10, Max: 1000, Step: 10, Default: 150.0, Advanced: true},
	{Key: "riverReach", Label: "River and lake reach (km)", Stage: "habitability", Kind: "number", Min: 5, Max: 500, Step: 5, Default: 50.0, Advanced: true, Hint: "distance over which water from a river or lake fades to about a third"},
	{Key: "regionalRadius", Label: "Regional radius (km)", Stage: "habitability", Kind: "number", Min: 0, Max: 1000, Step: 10, Default: 100.0, Advanced: true, Hint: "how far around a place its region reaches"},
	{Key: "floodplainBonus", Label: "Floodplain bonus", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.40, Advanced: true, Hint: "food added on flat land along a big river"},
	{Key: "volcanicBonus", Label: "Volcanic soil bonus", Stage: "habitability", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.15, Advanced: true, Hint: "food added near volcanic arcs and hotspots"},
	{Key: "volcanicReach", Label: "Volcanic soil reach (km)", Stage: "habitability", Kind: "number", Min: 10, Max: 1000, Step: 10, Default: 100.0, Advanced: true},

	{Key: "resourceAbundance", Label: "Abundance", Stage: "resources", Kind: "number", Min: 0.2, Max: 3, Step: 0.1, Default: 1.0, Hint: "how much of the land holds ore, coal, salt or fertile soil worth drawing; 1 is about Earth's"},

	{Key: "moons", Label: "Moons", Stage: "nature", Kind: "int", Min: 0, Max: 3, Step: 1, Default: 1, Hint: "each raises tides; with none only the star does, and the year is counted in twelve parts"},
	{Key: "moonMonth", Label: "Month (days)", Stage: "nature", Kind: "number", Min: 5, Max: 120, Step: 0.5, Default: 29.5, Hint: "how long the first moon takes to go round, in the planet's own days. A short month means a near moon and high tides; the calendar counts its months by it"},

	{Key: "countryCount", Label: "Countries", Stage: "countries", Kind: "int", Min: 2, Max: 250, Step: 1, Default: 40, Hint: "the map may hold fewer if the land runs out of room"},
	{Key: "capitalSpread", Label: "Capital spread", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.6, Hint: "0 puts capitals on the very best land wherever it is; 1 spreads them evenly"},
	{Key: "wilderness", Label: "Wilderness below", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.01, Default: 0.10, Hint: "land with a lower habitability score belongs to no one; 0 leaves no wilderness"},
	{Key: "mountainBarrier", Label: "Mountain barrier", Stage: "countries", Kind: "number", Min: 0, Max: 5, Step: 0.1, Default: 1.0, Hint: "how strongly high and steep ground stops a country growing"},
	{Key: "riverBarrier", Label: "River barrier", Stage: "countries", Kind: "number", Min: 0, Max: 5, Step: 0.1, Default: 1.0, Hint: "how strongly a big river stops a country that reaches it from outside"},
	{Key: "seaReach", Label: "Reach across water (km)", Stage: "countries", Kind: "number", Min: 0, Max: 2000, Step: 50, Default: 300.0, Hint: "the widest stretch of sea or lake a country can claim land across"},
	{Key: "cityCount", Label: "Cities", Stage: "countries", Kind: "int", Min: 0, Max: 1000, Step: 10, Default: 150, Hint: "placed after the capitals, on the best land still free; the map may hold fewer"},
	{Key: "cityPull", Label: "City pull (km)", Stage: "countries", Kind: "number", Min: 0, Max: 1000, Step: 10, Default: 150.0, Hint: "how much land around a city goes to the country that reaches it first; 0 switches it off"},
	{Key: "cultureCount", Label: "Cultures", Stage: "countries", Kind: "int", Min: 1, Max: 30, Step: 1, Default: 8, Hint: "peoples with a language of their own; each spreads from its own heartland, and several countries may share one"},
	{Key: "cultureBarrier", Label: "Culture barrier", Stage: "countries", Kind: "number", Min: 0, Max: 5, Step: 0.1, Default: 1.0, Hint: "how strongly a country keeps to the land of its own culture"},
	{Key: "naturalBorders", Label: "Natural borders (km)", Stage: "countries", Kind: "number", Min: 0, Max: 500, Step: 10, Default: 120.0, Hint: "how far a border may move to run along a crest, a river or the edge of poor land; 0 leaves it where the countries met"},
	{Key: "worldPopulation", Label: "World population (millions)", Stage: "countries", Kind: "number", Min: 1, Max: 20000, Step: 1, Default: 500.0, Hint: "shared out over the land by its habitability; Earth held about 500 million in 1500"},
	{Key: "roadDensity", Label: "Road network", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.5, Hint: "0 draws no roads; low values keep only the trunk roads, 1 links every pair of neighbouring towns"},
	{Key: "resourcePull", Label: "Pull of resources", Stage: "countries", Kind: "number", Min: 0, Max: 2, Step: 0.05, Default: 0.5, Hint: "how strongly ore, coal and salt draw cities and strengthen a capital; 0 leaves them out"},
	{Key: "seaRoutes", Label: "Sea routes", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.5, Hint: "0 draws no sea lanes; low values keep only the main crossings, 1 links every pair of neighbouring ports"},
	{Key: "wastelandBarrier", Label: "Poor land barrier", Stage: "countries", Kind: "number", Min: 0, Max: 5, Step: 0.1, Default: 1.0, Advanced: true, Hint: "how strongly land with a low habitability score stops a country growing"},
	{Key: "riverTravel", Label: "Travel along rivers", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.5, Advanced: true, Hint: "how much more easily a country spreads up and down a river than over open ground"},
	{Key: "heartlandAdvantage", Label: "Heartland advantage", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.5, Advanced: true, Hint: "the head start a capital gets from rich land around it; 0 treats every capital alike"},
	{Key: "fantasyRaces", Label: "Fantasy races", Stage: "countries", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 1, Hint: "about half the peoples are something other than human: elves in the old woods, dwarves under the mountains, orcs on the steppe, each where the land suits them. Off leaves a world of humans. With History makes the map on, the races have a hand in the history, dwarves holding their mountains and orcs overrunning their neighbours, and the world is generated again from its countries; with it off the map itself does not change"},
	{Key: "madeRaces", Label: "Peoples of its own", Stage: "countries", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 0, Hint: "the peoples that are not human are not the elves and dwarves of the tales but races made for this world alone, one for each kind of country: a stock, a size, limbs, senses, a diet, a way of breeding and a span of life, with what its country asked of its body. It needs Fantasy races on. With History makes the map on they have a hand in the history as the others do"},
	{Key: "speciesRichness", Label: "Kinds per place", Stage: "countries", Kind: "number", Min: 0.5, Max: 4, Step: 0.5, Default: 2, Hint: "how many beasts, plants and monsters each sort of country has in a realm: at 1 two to four beasts, a plant or two and one to three monsters, at 2 twice that, at 4 four times. It changes only what lives on the map, and generates nothing again"},
	{Key: "strangeLife", Label: "Strange life", Stage: "countries", Kind: "number", Min: 0, Max: 1, Step: 0.25, Default: 0, Hint: "adds beasts no list foresaw, each put together part by part for this world: a way of moving, a covering, a mark that sets it apart and a way of making a living. At 1 about two to each sort of country in each realm, at 0 none. The other beasts stay as they are, and nothing is generated again"},
	{Key: "monsters", Label: "Monsters", Stage: "countries", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 1, Hint: "puts dragons, trolls, krakens and the like among the beasts and plants, a few to each kind of country in each realm. Off leaves only the natural beasts, which stay as they are"},
	{Key: "edits", Label: "Edits", Stage: "countries", Kind: "text", Default: "", Hidden: true},
	// The pins and notes stuck on the planet: saved with the recipe, read by no stage.
	{Key: "notes", Label: "Notes", Stage: "notes", Kind: "text", Default: "", Hidden: true},
	// The regional zoom's open square and the named squares kept: saved with the recipe, read by no stage.
	{Key: "region", Label: "Open region", Stage: "regions", Kind: "text", Default: "", Hidden: true},
	{Key: "regions", Label: "Saved regions", Stage: "regions", Kind: "text", Default: "", Hidden: true},
	// What the page showed when the link was copied: saved with the recipe, read by no stage.
	{Key: "view", Label: "View", Stage: "view", Kind: "text", Default: "", Hidden: true},

	{Key: "historyCenturies", Label: "Centuries", Stage: "history", Kind: "int", Min: 0, Max: 50, Step: 1, Default: 20, Hint: "how far back the history reaches, in half-century steps; 0 writes none"},
	{Key: "freeHistory", Label: "History makes the map", Stage: "history", Kind: "bool", Min: 0, Max: 1, Step: 1, Default: 1, Hint: "the countries of today are the states the history ends with, on the land it left them: an old state may have swallowed its neighbours, an empire may still stand. Countries then sets about how many there are, not their seats. Off draws today's map first, as the Countries settings have it, and fits the history to end on it"},
	{Key: "faithCount", Label: "First faiths", Stage: "faiths", Kind: "int", Min: 1, Max: 8, Step: 1, Default: 3, Hint: "the faiths preached at the dawn of the history; more begin later, and some break apart"},

	{Key: "disasters", Label: "Disasters", Stage: "history", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.5, Hint: "how often eruptions, earthquakes, floods, storms, plagues and famines strike in the history. They fall where the land is dangerous, and a grave one can bring a state down or cost it land"},
	{Key: "historyTurmoil", Label: "Turmoil", Stage: "history", Kind: "number", Min: 0, Max: 1, Step: 0.05, Default: 0.5, Hint: "how often states conquer each other, break apart and gather into empires; 0 only lets them grow"},
}

// whole says whether the setting only takes whole numbers: a count, or a
// switch (0 or 1).
func (s ParamSpec) whole() bool { return s.Kind == "int" || s.Kind == "bool" }

var importID = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// Schema lists every tunable with its range and default.
func Schema() []ParamSpec { return append([]ParamSpec(nil), specs...) }

// Defaults returns the default recipe.
func Defaults() Params {
	m := map[string]any{}
	for _, s := range specs {
		m[s.Key] = s.Default
	}
	raw, _ := json.Marshal(m)
	var p Params
	if err := json.Unmarshal(raw, &p); err != nil {
		panic(err)
	}
	return p
}

// Normalize clamps every numeric param into its allowed range.
func Normalize(p Params) Params {
	raw, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, s := range specs {
		if s.Kind == "text" {
			continue
		}
		v, _ := m[s.Key].(float64)
		if v != v { // NaN
			v = s.Min
		}
		if v < s.Min {
			v = s.Min
		}
		if v > s.Max {
			v = s.Max
		}
		if s.whole() {
			v = float64(int64(v + 0.5))
		}
		m[s.Key] = v
	}
	raw, _ = json.Marshal(m)
	var out Params
	_ = json.Unmarshal(raw, &out)
	out.BiomeTable = p.BiomeTable
	out.ImportID = ""
	if importID.MatchString(p.ImportID) {
		out.ImportID = p.ImportID
	}
	if out.SpeedMax < out.SpeedMin {
		out.SpeedMax = out.SpeedMin
	}
	if out.SurfaceLevel < out.TectonicLevel {
		out.SurfaceLevel = out.TectonicLevel
	}
	if len(out.Seed) > 200 {
		out.Seed = out.Seed[:200]
	}
	out.Edits = CanonicalEdits(p.Edits)
	out.Notes = CanonicalNotes(p.Notes)
	out.Region = CanonicalRegion(p.Region)
	out.Regions = CanonicalRegions(p.Regions)
	out.View = CanonicalView(p.View)
	out.Sketch = sculpt.Canonical(p.Sketch)
	out.Brushes = sculpt.CanonicalBrushes(p.Brushes)
	return out
}

// LandTarget is the land share in percent the sea level is fitted to: the
// sketch's own where one is drawn, else the land % setting.
func (p Params) LandTarget() float64 {
	if s, err := sculpt.ParseSketch(p.Sketch); err == nil && s != nil {
		return 100 * s.LandFrac()
	}
	return p.LandPct
}

// MasterSeed hashes the seed text to the uint64 every stream derives from.
func (p Params) MasterSeed() uint64 { return rng.SeedFromText(p.Seed) }

// Races is what the peoples of the world are: 0 all human, 1 humans and the
// peoples of the tales, 2 humans and peoples made for this world.
func (p Params) Races() int {
	switch {
	case p.FantasyRaces == 0:
		return 0
	case p.MadeRaces != 0:
		return 2
	}
	return 1
}

// HistoryMakesMap reports whether the countries of today are what the
// history ends with, and not a map the history is fitted to.
func (p Params) HistoryMakesMap() bool { return p.FreeHistory != 0 && p.HistoryCenturies > 0 }

// RadiusKm is the planet's radius. A recipe built by hand without one gets
// Earth's.
func (p Params) RadiusKm() float64 {
	if p.PlanetRadius <= 0 {
		return geo.EarthRadiusKm
	}
	return p.PlanetRadius
}

// ContinentalPct is the share of the sphere covered by continental crust:
// crust factor × land %, unless the advanced lock pins it.
func (p Params) ContinentalPct() float64 {
	v := p.CrustFactor * p.LandPct
	if p.ContinentalLock > 0 {
		v = p.ContinentalLock
	}
	if v > 97 {
		v = 97
	}
	return v
}

// HeldLandPct is the land % the sea level is fitted to at the start of the
// drift and then held at, or 0 when the sea level follows land % to the end.
// Only a stage that holds the sea level reads land % before the sea level
// stage, so the drift keys on this rather than on land % itself.
func (p Params) HeldLandPct() float64 {
	if p.HoldSeaLevel == 0 {
		return 0
	}
	return p.LandPct
}

// keyMap is what stage keys are built from: every JSON field plus derived
// values, so a stage can depend on exactly what it reads.
func (p Params) keyMap() map[string]any {
	raw, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["continentalPct"] = p.ContinentalPct()
	m["heldLandPct"] = p.HeldLandPct()
	delete(m, "biomeTable")
	m["importId"] = p.ImportID
	if len(p.BiomeTable) > 0 {
		sum := sha256.Sum256(p.BiomeTable)
		m["biomeTable"] = hex.EncodeToString(sum[:])
	} else {
		m["biomeTable"] = ""
	}
	return m
}
