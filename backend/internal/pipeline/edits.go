package pipeline

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Hand edits travel as one text setting, "edits": a line of JSON with the
// names given by hand, by the key of the thing renamed, and the capitals put
// or moved by hand, and the towns added by hand.
//
//	{"names":{"c123":"Monora"},"capitals":[{"lon":12.5,"lat":-3.25,"from":[10.1,-2]},{"lon":40,"lat":5}],"towns":[{"lon":8,"lat":51.5}]}
//
// The text is kept canonical: keys sorted, degrees to three decimals, names
// trimmed, empty parts left out, and "" for no edits.
const (
	MaxEditsText     = 20000 // bytes; longer text is not read at all
	MaxEditNames     = 500
	MaxEditCapitals  = 250
	MaxEditTowns     = 250
	MaxEditNameRunes = 40
	maxEditKey       = 32
)

// CapitalEdit is a capital put down by hand, in degrees. With From it moves
// the generated capital nearest that point there; without, it adds one.
type CapitalEdit struct {
	Lon, Lat float64
	From     *[2]float64
}

// TownEdit is a town put down by hand, in degrees.
type TownEdit struct {
	Lon, Lat float64
}

// Edits is the edits setting, read.
type Edits struct {
	Names    map[string]string // the new name of each thing, by its key
	Capitals []CapitalEdit     // in the order they were made
	Towns    []TownEdit        // in the order they were made
}

// Empty says there is nothing to apply.
func (e Edits) Empty() bool { return len(e.Names) == 0 && len(e.Capitals) == 0 && len(e.Towns) == 0 }

// round3 keeps three decimals, rounding halves up as JavaScript does, and
// never gives a negative zero.
func round3(v float64) float64 {
	v = math.Floor(v*1000+0.5) / 1000
	if v == 0 {
		return 0
	}
	return v
}

// spot puts a point in range: longitude in −180…180, latitude in −90…90,
// three decimals each.
func spot(lon, lat float64) (float64, float64) {
	lon = round3(math.Mod(math.Mod(lon+180, 360)+360, 360) - 180)
	if lon >= 180 {
		lon -= 360
	}
	return lon, round3(math.Max(-90, math.Min(90, lat)))
}

// validKey says whether a key looks like one the countries stage hands out:
// a letter, then letters, digits and dashes.
func validKey(k string) bool {
	if k == "" || len(k) > maxEditKey {
		return false
	}
	for i, c := range k {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && (i == 0 || !(c >= '0' && c <= '9' || c == '-')) {
			return false
		}
	}
	return true
}

// CleanName is a name as it is kept: no control characters, every run of
// white space one space, trimmed, and at most 40 characters.
func CleanName(s string) string {
	var b strings.Builder
	space := false
	for _, c := range s {
		switch {
		case unicode.IsSpace(c) || c == 0xFEFF: // a browser counts the byte order mark as space
			space = true
		case unicode.IsControl(c):
		default:
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(c)
		}
	}
	r := []rune(b.String())
	if len(r) > MaxEditNameRunes {
		r = r[:MaxEditNameRunes]
	}
	return strings.TrimSpace(string(r))
}

// number reads one JSON number; anything else is not one.
func number(raw json.RawMessage) (float64, bool) {
	var v float64
	if json.Unmarshal(raw, &v) != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// ParseEdits reads the edits setting. What is not an edit, in whole or in
// part, is left out; text that cannot be read gives no edits.
func ParseEdits(text string) Edits {
	var e Edits
	if len(text) > MaxEditsText {
		return e
	}
	var top map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &top) != nil {
		return e
	}
	var names map[string]json.RawMessage
	if json.Unmarshal(top["names"], &names) == nil {
		var keys []string
		for k := range names {
			if validKey(k) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			var v string
			if json.Unmarshal(names[k], &v) != nil {
				continue
			}
			if v = CleanName(v); v == "" {
				continue
			}
			if e.Names == nil {
				e.Names = map[string]string{}
			}
			e.Names[k] = v
			if len(e.Names) == MaxEditNames {
				break
			}
		}
	}
	var caps []json.RawMessage
	if json.Unmarshal(top["capitals"], &caps) == nil {
		for _, raw := range caps {
			var c map[string]json.RawMessage
			if json.Unmarshal(raw, &c) != nil {
				continue
			}
			lon, okLon := number(c["lon"])
			lat, okLat := number(c["lat"])
			if !okLon || !okLat {
				continue
			}
			edit := CapitalEdit{}
			edit.Lon, edit.Lat = spot(lon, lat)
			var from []json.RawMessage
			if json.Unmarshal(c["from"], &from) == nil && len(from) == 2 {
				a, okA := number(from[0])
				b, okB := number(from[1])
				if okA && okB {
					x, y := spot(a, b)
					edit.From = &[2]float64{x, y}
				}
			}
			e.Capitals = append(e.Capitals, edit)
			if len(e.Capitals) == MaxEditCapitals {
				break
			}
		}
	}
	var towns []json.RawMessage
	if json.Unmarshal(top["towns"], &towns) == nil {
		for _, raw := range towns {
			var c map[string]json.RawMessage
			if json.Unmarshal(raw, &c) != nil {
				continue
			}
			lon, okLon := number(c["lon"])
			lat, okLat := number(c["lat"])
			if !okLon || !okLat {
				continue
			}
			edit := TownEdit{}
			edit.Lon, edit.Lat = spot(lon, lat)
			e.Towns = append(e.Towns, edit)
			if len(e.Towns) == MaxEditTowns {
				break
			}
		}
	}
	return e
}

// jsonText writes a string as JSON does, but leaves <, > and & as they are,
// as a browser does.
func jsonText(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func degrees(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Text writes edits in the canonical form; no edits is "". When that comes
// out longer than MaxEditsText the last names, then the last towns, then the
// last capitals, are left out, so the text can always be read back.
func (e Edits) Text() string {
	keys := make([]string, 0, len(e.Names))
	for k := range e.Names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = jsonText(k) + ":" + jsonText(e.Names[k])
	}
	caps := make([]string, len(e.Capitals))
	for i, c := range e.Capitals {
		s := `{"lon":` + degrees(c.Lon) + `,"lat":` + degrees(c.Lat)
		if c.From != nil {
			s += `,"from":[` + degrees(c.From[0]) + "," + degrees(c.From[1]) + "]"
		}
		caps[i] = s + "}"
	}
	towns := make([]string, len(e.Towns))
	for i, c := range e.Towns {
		towns[i] = `{"lon":` + degrees(c.Lon) + `,"lat":` + degrees(c.Lat) + "}"
	}
	// The length of the text, worked out without writing it: {"names":{…},"capitals":[…],"towns":[…]}.
	sum := func(parts []string) int {
		n := 0
		for _, p := range parts {
			n += len(p) + 1
		}
		return n
	}
	size := 2 + sum(names) + len(`"names":{}`) + sum(caps) + len(`"capitals":[]`) + sum(towns) + len(`"towns":[]`)
	for size > MaxEditsText {
		if len(names) > 0 {
			size -= len(names[len(names)-1]) + 1
			names = names[:len(names)-1]
		} else if len(towns) > 0 {
			size -= len(towns[len(towns)-1]) + 1
			towns = towns[:len(towns)-1]
		} else {
			size -= len(caps[len(caps)-1]) + 1
			caps = caps[:len(caps)-1]
		}
	}
	if len(names) == 0 && len(caps) == 0 && len(towns) == 0 {
		return ""
	}
	var parts []string
	if len(names) > 0 {
		parts = append(parts, `"names":{`+strings.Join(names, ",")+"}")
	}
	if len(caps) > 0 {
		parts = append(parts, `"capitals":[`+strings.Join(caps, ",")+"]")
	}
	if len(towns) > 0 {
		parts = append(parts, `"towns":[`+strings.Join(towns, ",")+"]")
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// CanonicalEdits puts the edits setting in its canonical form. Reading it a
// second time changes nothing.
func CanonicalEdits(text string) string { return ParseEdits(text).Text() }
