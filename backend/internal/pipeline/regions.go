package pipeline

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Regions of the regional zoom that travel with the recipe: the one that is
// open, and a list of named ones kept for later. A region is a square of the
// planet: its middle in degrees, its width in km and its raster in pixels a
// side. No stage reads either setting; the region itself is worked out again
// from the world when it is opened.
//
// "region" holds the open one as "lon,lat,sizeKm,size"; "regions" holds the
// kept ones as a line of JSON,
// [{"name":"The delta","lon":12.5,"lat":-3.25,"sizeKm":600,"size":768}].

const (
	MaxSavedRegions = 24
	// A region is between these many km across here; the planet's own
	// radius narrows that further when the region is worked out.
	minRegionKm = 1
	maxRegionKm = 20000
	// The raster a region gets when the text names none the server draws.
	defaultRegionSize = 768
)

var regionSizes = []int{512, 768, 1024}

// SavedRegion is one square, named or not.
type SavedRegion struct {
	Name   string  `json:"name,omitempty"`
	Lon    float64 `json:"lon"`
	Lat    float64 `json:"lat"`
	SizeKm float64 `json:"sizeKm"`
	Size   int     `json:"size"`
}

// clean puts a region in range; ok is false for one that is no region.
func (s SavedRegion) clean() (SavedRegion, bool) {
	for _, v := range []float64{s.Lon, s.Lat, s.SizeKm} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return s, false
		}
	}
	if s.SizeKm <= 0 {
		return s, false
	}
	s.Lon, s.Lat = spot(s.Lon, s.Lat)
	s.SizeKm = math.Round(math.Max(minRegionKm, math.Min(maxRegionKm, s.SizeKm)))
	ok := false
	for _, size := range regionSizes {
		ok = ok || s.Size == size
	}
	if !ok {
		s.Size = defaultRegionSize
	}
	s.Name = CleanName(s.Name)
	return s, true
}

// ParseRegion reads the open region, "lon,lat,sizeKm,size"; ok is false
// when there is none or the text is not one.
func ParseRegion(text string) (SavedRegion, bool) {
	parts := strings.Split(strings.TrimSpace(text), ",")
	if len(parts) != 4 || len(text) > 100 {
		return SavedRegion{}, false
	}
	var v [4]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return SavedRegion{}, false
		}
		v[i] = f
	}
	if math.IsNaN(v[3]) || math.Abs(v[3]) > 1e6 {
		return SavedRegion{}, false
	}
	return SavedRegion{Lon: v[0], Lat: v[1], SizeKm: v[2], Size: int(v[3])}.clean()
}

// CanonicalRegion puts the open region in its canonical form; "" for none.
func CanonicalRegion(text string) string {
	r, ok := ParseRegion(text)
	if !ok {
		return ""
	}
	return degrees(r.Lon) + "," + degrees(r.Lat) + "," + degrees(r.SizeKm) + "," + strconv.Itoa(r.Size)
}

// ParseRegions reads the kept regions. What is not a region is left out,
// as is a second one of the same square; text that cannot be read gives none.
func ParseRegions(text string) []SavedRegion {
	out := []SavedRegion{}
	var raw []json.RawMessage
	if strings.TrimSpace(text) == "" || len(text) > 1<<16 || json.Unmarshal([]byte(text), &raw) != nil {
		return out
	}
	for _, item := range raw {
		if len(out) == MaxSavedRegions {
			break
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(item, &m) != nil || m == nil {
			continue
		}
		lon, okLon := number(m["lon"])
		lat, okLat := number(m["lat"])
		km, okKm := number(m["sizeKm"])
		if !okLon || !okLat || !okKm {
			continue
		}
		size, _ := number(m["size"])
		var name string
		_ = json.Unmarshal(m["name"], &name)
		if math.Abs(size) > 1e6 {
			size = 0
		}
		r, ok := SavedRegion{Name: name, Lon: lon, Lat: lat, SizeKm: km, Size: int(size)}.clean()
		if !ok {
			continue
		}
		same := false
		for _, o := range out {
			same = same || (o.Lon == r.Lon && o.Lat == r.Lat && o.SizeKm == r.SizeKm && o.Size == r.Size)
		}
		if !same {
			out = append(out, r)
		}
	}
	return out
}

// RegionsText writes the kept regions in the canonical form; none is "".
func RegionsText(regions []SavedRegion) string {
	if len(regions) == 0 {
		return ""
	}
	parts := make([]string, len(regions))
	for i, r := range regions {
		s := "{"
		if r.Name != "" {
			s += `"name":` + jsonText(r.Name) + ","
		}
		parts[i] = s + `"lon":` + degrees(r.Lon) + `,"lat":` + degrees(r.Lat) + `,"sizeKm":` + degrees(r.SizeKm) + `,"size":` + strconv.Itoa(r.Size) + "}"
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// CanonicalRegions puts the kept regions in their canonical form. Reading
// it a second time changes nothing.
func CanonicalRegions(text string) string { return RegionsText(ParseRegions(text)) }

// MaxViewText is the longest view a recipe carries, in bytes.
const MaxViewText = 200

// CanonicalView keeps the view a shared link carries when it is one the app
// could have written: a few words of letters, digits, ".", "-" and "_", such
// as "Ltides_D12_T750_C3_P12.5x-33.25_Fm_Obnrs_V12.5x-33.2x240". Anything else is no view: "". The
// server does not read what it says; the page does.
func CanonicalView(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > MaxViewText {
		return ""
	}
	for _, c := range text {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		default:
			return ""
		}
	}
	return text
}
