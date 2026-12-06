package planetfile

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"planet/internal/grid"
	"planet/internal/world"
)

// A .world file holds every field of every stage's output, found by
// reflection so that a field added to a stage is in the file without anyone
// remembering to put it there. The arrays that run over the grid are written
// raw; everything else of a stage goes into one JSON document.
//
// The JSON spells a field as the app's own API does, by its json tag. Fields
// the API leaves out (`json:"-"`: cell numbers, a plate's axis, the people of
// each province) are kept here under the field's own name in lower camel
// case, since a .world leaves nothing out.

// renamed gives the fields whose own name is already taken by another
// field's tag, by "Type.Field".
var renamed = map[string]string{
	"CountryInfo.Capital": "capitalCell",    // "capital" is the capital's name
	"Era.People":          "provincePeople", // "people" is the era's total
}

// leftOut are the types that are no part of a world: what a solver keeps to
// save itself work, rebuilt from the land mask whenever it is wanted.
var leftOut = map[reflect.Type]bool{
	reflect.TypeOf((*world.CurrentBasis)(nil)): true,
}

var frameList = reflect.TypeOf([]*world.Frame(nil))

// lowerCamel turns a Go field name into a JSON key: TempA → tempA, ID → id,
// RadiusKm → radiusKm.
func lowerCamel(name string) string {
	r := []rune(name)
	n := 0
	for n < len(r) && unicode.IsUpper(r[n]) {
		n++
	}
	switch {
	case n == 0:
		return name
	case n > 1 && n < len(r):
		n-- // the last capital of a run starts the next word
	}
	return strings.ToLower(string(r[:n])) + string(r[n:])
}

type fieldPlan struct {
	index     int
	key       string
	omitEmpty bool
}

var plans sync.Map // reflect.Type → []fieldPlan or error

// planOf lists the fields of a struct with the key each is written under. Two
// fields wanting one key is an error: one of them needs a row in renamed.
func planOf(t reflect.Type) ([]fieldPlan, error) {
	if hit, ok := plans.Load(t); ok {
		if err, bad := hit.(error); bad {
			return nil, err
		}
		return hit.([]fieldPlan), nil
	}
	var plan []fieldPlan
	seen := map[string]string{}
	var err error
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		p := fieldPlan{index: i}
		tag, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case tag != "" && tag != "-":
			p.key, p.omitEmpty = tag, strings.Contains(opts, "omitempty")
		case renamed[t.Name()+"."+f.Name] != "":
			p.key = renamed[t.Name()+"."+f.Name]
		default:
			p.key = lowerCamel(f.Name)
		}
		if other, dup := seen[p.key]; dup && err == nil {
			err = fmt.Errorf("planetfile: %s.%s and %s.%s would both be written as %q; give one a row in renamed", t.Name(), other, t.Name(), f.Name, p.key)
		}
		seen[p.key] = f.Name
		plan = append(plan, p)
	}
	if err != nil {
		plans.Store(t, err)
		return nil, err
	}
	plans.Store(t, plan)
	return plan, nil
}

// bulk is one raw array of a stage.
type bulk struct {
	key   string
	dtype string
	n     int
	bytes func() []byte // made when it is written, so only one copy lives at a time
}

// asBulk reports whether a value is one of the array types written raw.
func asBulk(v reflect.Value) (dtype string, n int, bytes func() []byte, ok bool) {
	if v.Kind() != reflect.Slice {
		return "", 0, nil, false
	}
	switch a := v.Interface().(type) {
	case []uint8:
		return "uint8", len(a), func() []byte { return a }, true
	case []uint16:
		return "uint16", len(a), func() []byte { return world.U16Bytes(a) }, true
	case []int16:
		return "int16", len(a), func() []byte { return world.I16Bytes(a) }, true
	case []int32:
		return "int32", len(a), func() []byte { return world.I32Bytes(a) }, true
	case []float32:
		return "float32", len(a), func() []byte { return world.F32Bytes(a) }, true
	}
	return "", 0, nil, false
}

// isBulkList reports whether a value is a set of raw arrays over a grid of
// the given number of cells: the two components of a wind, the twelve
// months. A list of lists of any other length (the cells each road runs
// over) is no such set, and is written with the rest.
func isBulkList(v reflect.Value, cells int) bool {
	t := v.Type()
	if (t.Kind() != reflect.Slice && t.Kind() != reflect.Array) || t.Elem().Kind() != reflect.Slice {
		return false
	}
	switch t.Elem().Elem().Kind() {
	case reflect.Uint8, reflect.Uint16, reflect.Int16, reflect.Int32, reflect.Float32:
	default:
		return false
	}
	if v.Len() == 0 || cells <= 0 {
		return false
	}
	for j := 0; j < v.Len(); j++ {
		if v.Index(j).Len() != cells {
			return false
		}
	}
	return true
}

// encodeStage splits a stage's output into its raw arrays and a JSON document
// of everything else, and reads its grid level. Drift frames are not among
// either: the file stores them on their own.
func encodeStage(out any) (arrays []bulk, data []byte, level int, err error) {
	v := reflect.ValueOf(out)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil, nil, 0, fmt.Errorf("planetfile: a stage has no output")
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, nil, 0, fmt.Errorf("planetfile: a stage's output is a %s, not a struct", v.Kind())
	}
	plan, err := planOf(v.Type())
	if err != nil {
		return nil, nil, 0, err
	}
	cells := 0
	for _, p := range plan {
		if f := v.Field(p.index); p.key == "level" && f.CanInt() {
			level = int(f.Int())
			if level >= 0 && level <= grid.MaxLevel {
				cells = grid.CellCount(level)
			}
		}
	}
	e := &encoder{}
	e.buf.WriteString("{")
	first := true
	for _, p := range plan {
		f := v.Field(p.index)
		switch {
		case leftOut[f.Type()], f.Type() == frameList:
			continue
		case isBulkList(f, cells):
			for j := 0; j < f.Len(); j++ {
				dtype, n, b, _ := asBulk(f.Index(j))
				arrays = append(arrays, bulk{key: p.key + "." + strconv.Itoa(j), dtype: dtype, n: n, bytes: b})
			}
			continue
		}
		if dtype, n, b, ok := asBulk(f); ok {
			if n > 0 {
				arrays = append(arrays, bulk{key: p.key, dtype: dtype, n: n, bytes: b})
			}
			continue
		}
		if !first {
			e.buf.WriteString(",")
		}
		first = false
		// A key to a line: the document stays readable at its top level.
		e.buf.WriteString("\n")
		e.str(p.key)
		e.buf.WriteString(":")
		e.value(f)
	}
	e.buf.WriteString("\n}\n")
	if e.err != nil {
		return nil, nil, 0, e.err
	}
	return arrays, e.buf.Bytes(), level, nil
}

type encoder struct {
	buf bytes.Buffer
	err error
}

const hexDigits = "0123456789abcdef"

func (e *encoder) str(s string) {
	b := &e.buf
	b.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch {
			case c == '"' || c == '\\':
				b.WriteByte('\\')
				b.WriteByte(c)
			case c == '\n':
				b.WriteString(`\n`)
			case c == '\r':
				b.WriteString(`\r`)
			case c == '\t':
				b.WriteString(`\t`)
			case c < 0x20:
				b.WriteString(`\u00`)
				b.WriteByte(hexDigits[c>>4])
				b.WriteByte(hexDigits[c&15])
			default:
				b.WriteByte(c)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteString(`�`)
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	b.WriteByte('"')
}

func (e *encoder) float(f float64, bits int) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		e.buf.WriteString("null")
		return
	}
	format := byte('f')
	if abs := math.Abs(f); abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}
	var scratch [32]byte
	e.buf.Write(strconv.AppendFloat(scratch[:0], f, format, -1, bits))
}

func empty(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64, reflect.Interface, reflect.Pointer:
		return v.IsZero()
	}
	return false
}

func (e *encoder) value(v reflect.Value) {
	if e.err != nil {
		return
	}
	var scratch [24]byte
	switch v.Kind() {
	case reflect.Bool:
		e.buf.WriteString(strconv.FormatBool(v.Bool()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.buf.Write(strconv.AppendInt(scratch[:0], v.Int(), 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		e.buf.Write(strconv.AppendUint(scratch[:0], v.Uint(), 10))
	case reflect.Float32:
		e.float(v.Float(), 32)
	case reflect.Float64:
		e.float(v.Float(), 64)
	case reflect.String:
		e.str(v.String())
	case reflect.Slice, reflect.Array:
		e.buf.WriteByte('[')
		for i := 0; i < v.Len(); i++ {
			if i > 0 {
				e.buf.WriteByte(',')
			}
			e.value(v.Index(i))
		}
		e.buf.WriteByte(']')
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			e.err = fmt.Errorf("planetfile: cannot write a map keyed by %s", v.Type().Key())
			return
		}
		keys := v.MapKeys()
		sort.Slice(keys, func(a, b int) bool { return keys[a].String() < keys[b].String() })
		e.buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				e.buf.WriteByte(',')
			}
			e.str(k.String())
			e.buf.WriteByte(':')
			e.value(v.MapIndex(k))
		}
		e.buf.WriteByte('}')
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			e.buf.WriteString("null")
			return
		}
		e.value(v.Elem())
	case reflect.Struct:
		plan, err := planOf(v.Type())
		if err != nil {
			e.err = err
			return
		}
		e.buf.WriteByte('{')
		first := true
		for _, p := range plan {
			f := v.Field(p.index)
			if leftOut[f.Type()] || (p.omitEmpty && empty(f)) {
				continue
			}
			if !first {
				e.buf.WriteByte(',')
			}
			first = false
			e.str(p.key)
			e.buf.WriteByte(':')
			e.value(f)
		}
		e.buf.WriteByte('}')
	default:
		e.err = fmt.Errorf("planetfile: cannot write a %s", v.Type())
	}
}
