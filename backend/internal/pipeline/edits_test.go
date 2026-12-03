package pipeline

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestEditsSetting(t *testing.T) {
	for _, s := range Schema() {
		if s.Key == "edits" {
			if s.Stage != "countries" || s.Kind != "text" || !s.Hidden || s.Default != "" || s.Label != "Edits" {
				t.Fatalf("the edits setting: %+v", s)
			}
			if Defaults().Edits != "" {
				t.Fatalf("default edits %q", Defaults().Edits)
			}
			return
		}
	}
	t.Fatal("no edits setting in the schema")
}

func TestCanonicalEdits(t *testing.T) {
	for in, want := range map[string]string{
		"":                           "",
		"   ":                        "",
		"{":                          "",
		"[1,2]":                      "",
		"null":                       "",
		`{}`:                         "",
		`{"names":{},"capitals":[]}`: "",
		// The browser's own form is canonical already.
		`{"names":{"c12":"New name","t5":"Port"},"capitals":[{"lon":12.5,"lat":-3.25,"from":[10.1,-2]},{"lon":40,"lat":5}]}`: `{"names":{"c12":"New name","t5":"Port"},"capitals":[{"lon":12.5,"lat":-3.25,"from":[10.1,-2]},{"lon":40,"lat":5}]}`,
		// Keys sorted, names cleaned, empty and odd ones left out.
		`{"names":{"t5":"  Port \t of\n Call ","c12":"A","x":"","1abc":"digit first","bad key":"x","p-sea-3":7}}`: `{"names":{"c12":"A","t5":"Port of Call"}}`,
		// Three decimals, longitude wrapped, latitude clamped, the parts in order.
		`{"capitals":[{"lat":91,"lon":190.12345,"from":[-180.0004,-0.0001]}],"names":{"c1":"<A & B>"}}`: `{"names":{"c1":"<A & B>"},"capitals":[{"lon":-169.877,"lat":90,"from":[-180,0]}]}`,
		// A capital without a position is left out; one with a bad from is a new one.
		`{"capitals":[{"lon":"1","lat":2},{"lat":3},null,{"lon":1e2,"lat":2,"from":[1]},{"lon":1,"lat":2,"from":"x"}]}`: `{"capitals":[{"lon":100,"lat":2},{"lon":1,"lat":2}]}`,
		// Numbers too large to read spoil only their own capital.
		`{"capitals":[{"lon":1e999,"lat":2},{"lon":3,"lat":4}]}`: `{"capitals":[{"lon":3,"lat":4}]}`,
	} {
		got := CanonicalEdits(in)
		if got != want {
			t.Fatalf("canonical form of %s:\n got %s\nwant %s", in, got, want)
		}
		if again := CanonicalEdits(got); again != got {
			t.Fatalf("a second pass changed %s to %s", got, again)
		}
	}
}

func TestCanonicalEditsClampTheirSize(t *testing.T) {
	// Names are cut to 40 characters, counted as characters.
	long := strings.Repeat("é", 50)
	got := ParseEdits(fmt.Sprintf(`{"names":{"c1":%q}}`, long)).Names["c1"]
	if len([]rune(got)) != MaxEditNameRunes {
		t.Fatalf("a long name kept %d characters", len([]rune(got)))
	}
	// At most 500 names and 250 capitals.
	var names, caps []string
	for k := 0; k < 600; k++ {
		names = append(names, fmt.Sprintf(`"c%d":"N%d"`, k, k))
	}
	for k := 0; k < 300; k++ {
		caps = append(caps, fmt.Sprintf(`{"lon":%d,"lat":0}`, k%180))
	}
	text := `{"names":{` + strings.Join(names, ",") + `},"capitals":[` + strings.Join(caps, ",") + `]}`
	if len(text) > MaxEditsText {
		t.Fatalf("the test text is %d bytes, too long to be read", len(text))
	}
	e := ParseEdits(text)
	if len(e.Names) != MaxEditNames || len(e.Capitals) != MaxEditCapitals {
		t.Fatalf("kept %d names and %d capitals", len(e.Names), len(e.Capitals))
	}
	if e.Capitals[0].Lon != 0 || e.Capitals[249].Lon != 69 {
		t.Fatal("the first capitals are the ones kept")
	}
	c := CanonicalEdits(text)
	if len(c) > MaxEditsText || CanonicalEdits(c) != c {
		t.Fatalf("canonical text of %d bytes, stable: %v", len(c), CanonicalEdits(c) == c)
	}
	// Text over the limit is not read at all.
	if got := CanonicalEdits(text + strings.Repeat(" ", MaxEditsText)); got != "" {
		t.Fatalf("text over the limit gave %d bytes of edits", len(got))
	}
	// Names that come out longer than they went in (a stray byte becomes the
	// three of U+FFFD) and would make the text too long are left out, the last first.
	names = names[:0]
	for k := 0; k < 300; k++ {
		names = append(names, fmt.Sprintf(`"k%03d":"%s"`, k, strings.Repeat("\xff", 30)))
	}
	text = `{"names":{` + strings.Join(names, ",") + `}}`
	c = CanonicalEdits(text)
	if len(c) > MaxEditsText || CanonicalEdits(c) != c || !strings.Contains(c, `"k000"`) || strings.Contains(c, `"k299"`) {
		t.Fatalf("over-long edits: %d bytes", len(c))
	}
}

func TestEditsTravelInTheRecipe(t *testing.T) {
	p := Defaults()
	p.Edits = `{"capitals":[{"lon":40,"lat":5}],"names":{"c12":" Monora  "}}`
	p = Normalize(p)
	want := `{"names":{"c12":"Monora"},"capitals":[{"lon":40,"lat":5}]}`
	if p.Edits != want {
		t.Fatalf("normalised edits %s", p.Edits)
	}
	values, err := url.ParseQuery(p.Query())
	if err != nil {
		t.Fatal(err)
	}
	back, given := FromQuery(values)
	if !given || !reflect.DeepEqual(back, p) {
		t.Fatalf("read back %q from %q", back.Edits, p.Query())
	}
	// Garbage in a link gives no edits, and the same stage keys as none.
	values, _ = url.ParseQuery("edits=" + url.QueryEscape("{not json"))
	if p, _ := FromQuery(values); p.Edits != "" {
		t.Fatalf("garbage edits read as %q", p.Edits)
	}
}
