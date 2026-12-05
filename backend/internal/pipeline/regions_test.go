package pipeline

import (
	"strings"
	"testing"
)

func TestTheOpenRegionIsKeptClean(t *testing.T) {
	for text, want := range map[string]string{
		"12.50049,-3.25,600,768":  "12.5,-3.25,600,768",
		" 190 , 95 , 600.4 , 512": "-170,90,600,512",
		"1,2,300,300":             "1,2,300,768",
		"1,2,99999999,1024":       "1,2,20000,1024",
		"1,2,0,768":               "",
		"1,2,-5,768":              "",
		"1,2,600":                 "",
		"a,b,c,d":                 "",
		"NaN,2,600,768":           "",
		"1,2,600,1e99":            "",
		"":                        "",
	} {
		if got := CanonicalRegion(text); got != want {
			t.Errorf("%q gives %q, want %q", text, got, want)
		}
		if got := CanonicalRegion(text); CanonicalRegion(got) != got {
			t.Errorf("%q: the canonical form %q is not stable", text, got)
		}
	}
}

func TestKeptRegionsAreKeptClean(t *testing.T) {
	text := `[{"name":"  The   delta ","lon":12.50049,"lat":-3.25,"sizeKm":600,"size":768},
		{"lon":12.5,"lat":-3.25,"sizeKm":600,"size":768,"name":"the same square"},
		{"lon":1,"lat":2,"sizeKm":300},
		{"lon":"x","lat":2,"sizeKm":300}, {"lon":1,"lat":2}, 7, null, {"lon":1,"lat":2,"sizeKm":-1}]`
	want := `[{"name":"The delta","lon":12.5,"lat":-3.25,"sizeKm":600,"size":768},{"lon":1,"lat":2,"sizeKm":300,"size":768}]`
	if got := CanonicalRegions(text); got != want {
		t.Fatalf("got %s", got)
	}
	if CanonicalRegions(want) != want {
		t.Fatal("the canonical form is not stable")
	}
	for _, bad := range []string{"", " ", "{", "null", "[]", `"x"`, `{"lon":1}`} {
		if CanonicalRegions(bad) != "" {
			t.Errorf("%q gave regions", bad)
		}
	}
	many := "["
	for i := 0; i < MaxSavedRegions+6; i++ {
		if i > 0 {
			many += ","
		}
		many += `{"lon":` + degrees(float64(i)) + `,"lat":0,"sizeKm":600,"size":512}`
	}
	if got := ParseRegions(many + "]"); len(got) != MaxSavedRegions {
		t.Fatalf("%d regions kept, want %d", len(got), MaxSavedRegions)
	}
}

func TestRegionsDrawNothingAgain(t *testing.T) {
	p := Defaults()
	p.Region = " 1.00049, 2, 600, 768 "
	p.Regions = `[{"lon":1.00049,"lat":2,"sizeKm":600,"size":768,"name":" A   square "}]`
	n := Normalize(p)
	if n.Region != "1,2,600,768" || n.Regions != `[{"name":"A square","lon":1,"lat":2,"sizeKm":600,"size":768}]` {
		t.Fatalf("normalised: %q and %s", n.Region, n.Regions)
	}
	seen := 0
	for _, s := range Schema() {
		if s.Key == "region" || s.Key == "regions" {
			seen++
			if s.Stage != "regions" || s.Kind != "text" || !s.Hidden {
				t.Fatalf("the %s setting: %+v", s.Key, s)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("%d region settings listed", seen)
	}
}

// The view a link carries is kept as the app wrote it, draws nothing again,
// and anything the app could not have written is dropped.
func TestViewDrawsNothingAgain(t *testing.T) {
	p := Defaults()
	p.View = " Ltides_D12_T750_C3_P12.5x-33.25 "
	n := Normalize(p)
	if n.View != "Ltides_D12_T750_C3_P12.5x-33.25" {
		t.Fatalf("normalised: %q", n.View)
	}
	for _, bad := range []string{`L<script>`, "Ltides C3", "Lé", "a&b=c", strings.Repeat("L", MaxViewText+1)} {
		if got := CanonicalView(bad); got != "" {
			t.Errorf("%q was kept as %q", bad, got)
		}
	}
	seen := false
	for _, s := range Schema() {
		if s.Key == "view" {
			seen = s.Stage == "view" && s.Kind == "text" && s.Hidden
		}
	}
	if !seen {
		t.Fatal("the view setting is not listed as a hidden text")
	}
}
