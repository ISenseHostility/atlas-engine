package planetfile

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"planet/internal/world"
)

func TestLowerCamel(t *testing.T) {
	for in, want := range map[string]string{"TempA": "tempA", "ID": "id", "RadiusKm": "radiusKm", "K": "k", "IceDropM": "iceDropM",
		"AreaKm2": "areaKm2", "X": "x", "HTTPPort": "httpPort", "already": "already"} {
		if got := lowerCamel(in); got != want {
			t.Errorf("lowerCamel(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every struct a stage's output is built from must give each of its fields a
// key of its own, also the ones no world of a test happens to fill.
func TestEveryFieldHasItsOwnKey(t *testing.T) {
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(t2 reflect.Type) {
		switch t2.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
			walk(t2.Elem())
		case reflect.Struct:
			if seen[t2] {
				return
			}
			seen[t2] = true
			if _, err := planOf(t2); err != nil {
				t.Error(err)
			}
			for i := 0; i < t2.NumField(); i++ {
				if f := t2.Field(i); f.IsExported() {
					walk(f.Type)
				}
			}
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Complex64, reflect.Complex128, reflect.UnsafePointer:
			t.Errorf("a stage's output holds a %s, which a .world cannot store", t2)
		}
	}
	for _, out := range []any{world.Supercontinent{}, world.Plates{}, world.Drift{}, world.Surface{}, world.SeaLevel{}, world.Climate{},
		world.Erosion{}, world.Hydrology{}, world.Biomes{}, world.Habitability{}, world.Resources{}, world.Countries{}, world.Nature{},
		world.Trade{}, world.History{}, world.Faiths{}, world.Chronicle{}} {
		walk(reflect.TypeOf(out))
	}
	if len(seen) < 40 {
		t.Fatalf("only %d types walked", len(seen))
	}
}

func TestEncodeStage(t *testing.T) {
	type row struct {
		Name   string  `json:"name"`
		Cell   int32   `json:"-"`
		Note   string  `json:"note,omitempty"`
		Hidden float64 `json:"-"`
	}
	type out struct {
		Level   int
		Height  []float32
		Wind    [2][]float32
		Months  [][]float32
		Kind    []uint8
		Paths   [][]int32
		Rows    []row
		Share   map[string]float64
		Empty   []row
		Basis   *world.CurrentBasis
		Frames  []*world.Frame
		Bad     float64
		private int
	}
	// Level 0 has twelve cells.
	twelve := func(v float32) []float32 {
		f := make([]float32, 12)
		for i := range f {
			f[i] = v + float32(i)
		}
		return f
	}
	o := &out{Level: 0, Height: twelve(0.5), Wind: [2][]float32{twelve(1), twelve(2)}, Kind: []uint8{7},
		Paths: [][]int32{{1, 2, 3}, {4}},
		Rows:  []row{{Name: "A \"quoted\"\n<name> é", Cell: 12, Hidden: 1e-9}},
		Share: map[string]float64{"b": 2, "a": 1}, Basis: &world.CurrentBasis{K: 3}, Frames: []*world.Frame{{}}, Bad: math.NaN()}
	arrays, data, level, err := encodeStage(o)
	if err != nil {
		t.Fatal(err)
	}
	if level != 0 {
		t.Fatalf("level %d", level)
	}
	var names []string
	for _, a := range arrays {
		names = append(names, a.key+":"+a.dtype)
	}
	if want := []string{"height:float32", "wind.0:float32", "wind.1:float32", "kind:uint8"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("arrays %v, want %v", names, want)
	}
	if got := world.BytesF32(arrays[0].bytes()); !reflect.DeepEqual(got, o.Height) {
		t.Fatalf("height came back as %v", got)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	want := map[string]any{
		"level":  0.0,
		"paths":  []any{[]any{1.0, 2.0, 3.0}, []any{4.0}},
		"months": []any{},
		"rows":   []any{map[string]any{"name": o.Rows[0].Name, "cell": 12.0, "hidden": 1e-9}},
		"share":  map[string]any{"a": 1.0, "b": 2.0},
		"empty":  []any{},
		"bad":    nil,
	}
	if !reflect.DeepEqual(doc, want) {
		t.Fatalf("document:\n%s\ngot  %v\nwant %v", data, doc, want)
	}
}
