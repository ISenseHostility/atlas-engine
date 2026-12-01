package habitability

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
)

//go:embed habitability.json
var builtin []byte

var (
	mu       sync.RWMutex
	override []byte
)

// DefaultConfig returns the settings file in use: the built-in one, or the one
// the server was started with.
func DefaultConfig() []byte {
	mu.RLock()
	defer mu.RUnlock()
	if override != nil {
		return override
	}
	return builtin
}

// SetDefaultConfig replaces the built-in settings (the server's -habitability
// flag). nil goes back to the built-in file.
func SetDefaultConfig(raw []byte) error {
	if raw != nil {
		if _, err := ParseConfig(raw); err != nil {
			return err
		}
	}
	mu.Lock()
	override = raw
	mu.Unlock()
	return nil
}

// Curve is a list of [input, score] points joined by straight lines. Beyond
// either end it holds the end point's score.
type Curve [][2]float64

// At reads the curve at x.
func (c Curve) At(x float64) float64 {
	if x <= c[0][0] {
		return c[0][1]
	}
	for i := 1; i < len(c); i++ {
		if x <= c[i][0] {
			a, b := c[i-1], c[i]
			return a[1] + (b[1]-a[1])*(x-a[0])/(b[0]-a[0])
		}
	}
	return c[len(c)-1][1]
}

func (c Curve) check(name string, positive bool) error {
	if len(c) == 0 {
		return fmt.Errorf("habitability settings: %s needs at least one [input, score] point", name)
	}
	for i, p := range c {
		if math.IsNaN(p[0]) || math.IsInf(p[0], 0) || !(p[1] >= 0 && p[1] <= 1) {
			return fmt.Errorf("habitability settings: %s point %d must be a finite input with a score between 0 and 1", name, i+1)
		}
		if positive && p[0] <= 0 {
			return fmt.Errorf("habitability settings: %s inputs must be above 0 (the curve is read on a logarithmic axis)", name)
		}
		if i > 0 && p[0] <= c[i-1][0] {
			return fmt.Errorf("habitability settings: %s inputs must increase from point to point", name)
		}
	}
	return nil
}

// log10 returns the curve with its inputs on a logarithmic axis.
func (c Curve) log10() Curve {
	out := make(Curve, len(c))
	for i, p := range c {
		out[i] = [2]float64{math.Log10(p[0]), p[1]}
	}
	return out
}

// Config is the parsed settings file: the curve behind each factor and the
// food value of each biome. Weights, bonuses and distances are stage params.
type Config struct {
	Version     int    `json:"version"`
	Comment     string `json:"comment,omitempty"`
	Temperature struct {
		Mean       Curve `json:"mean"`
		ColdSeason Curve `json:"coldSeason"`
		WarmSeason Curve `json:"warmSeason"`
	} `json:"temperature"`
	Water struct {
		Rain           Curve `json:"rain"`
		RiverDischarge Curve `json:"riverDischarge"`
	} `json:"water"`
	Terrain struct {
		Slope     Curve `json:"slope"`
		Elevation Curve `json:"elevation"`
	} `json:"terrain"`
	Food struct {
		Biomes     map[string]float64 `json:"biomes"`
		Default    float64            `json:"default"`
		NoData     []string           `json:"noData"`
		Floodplain struct {
			Slope     Curve `json:"slope"`
			Discharge Curve `json:"discharge"`
		} `json:"floodplain"`
	} `json:"food"`

	// Derived on parse.
	riverLog, floodLog Curve              // the discharge curves, inputs as log10
	food               map[string]float64 // by lower-case biome name
	noData             map[string]bool
}

func biomeKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// ParseConfig validates a settings file. Unknown fields are refused, so a
// misspelt setting cannot be silently ignored.
func ParseConfig(raw []byte) (*Config, error) {
	var c Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("habitability settings: %w", err)
	}
	if c.Version != 1 {
		return nil, fmt.Errorf("habitability settings: unsupported version %d", c.Version)
	}
	curves := []struct {
		name     string
		c        Curve
		positive bool
	}{
		{"temperature.mean", c.Temperature.Mean, false},
		{"temperature.coldSeason", c.Temperature.ColdSeason, false},
		{"temperature.warmSeason", c.Temperature.WarmSeason, false},
		{"water.rain", c.Water.Rain, false},
		{"water.riverDischarge", c.Water.RiverDischarge, true},
		{"terrain.slope", c.Terrain.Slope, false},
		{"terrain.elevation", c.Terrain.Elevation, false},
		{"food.floodplain.slope", c.Food.Floodplain.Slope, false},
		{"food.floodplain.discharge", c.Food.Floodplain.Discharge, true},
	}
	for _, cv := range curves {
		if err := cv.c.check(cv.name, cv.positive); err != nil {
			return nil, err
		}
	}
	unit := func(name string, v float64) error {
		if !(v >= 0 && v <= 1) {
			return fmt.Errorf("habitability settings: %s must be between 0 and 1", name)
		}
		return nil
	}
	if err := unit("food.default", c.Food.Default); err != nil {
		return nil, err
	}

	c.food, c.noData = map[string]float64{}, map[string]bool{}
	for name, v := range c.Food.Biomes {
		if err := unit(fmt.Sprintf("food.biomes[%q]", name), v); err != nil {
			return nil, err
		}
		c.food[biomeKey(name)] = v
	}
	for _, name := range c.Food.NoData {
		c.noData[biomeKey(name)] = true
	}
	c.riverLog = c.Water.RiverDischarge.log10()
	c.floodLog = c.Food.Floodplain.Discharge.log10()
	return &c, nil
}
