package countries

import (
	"math/rand/v2"
	"strings"
	"testing"

	"planet/internal/pipeline"
	"planet/internal/world"
)

func TestLexiconHasARootForEveryIdea(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	lg := newLanguage(r)
	lg.words = lg.lexicon(r)
	seen := map[string]string{}
	for _, idea := range append(append([]string(nil), descriptorIdeas...), nounIdeas...) {
		rt, ok := lg.words[idea]
		if !ok || rt.String() == "" {
			t.Fatalf("no root for %q", idea)
		}
		if other, dup := seen[rt.String()]; dup {
			t.Errorf("%q and %q share the root %q", idea, other, rt)
		}
		seen[rt.String()] = idea
	}
	if got := len(lg.glossary()); got != len(descriptorIdeas)+len(nounIdeas) {
		t.Errorf("glossary has %d words, want %d", got, len(descriptorIdeas)+len(nounIdeas))
	}
}

func TestDaughterLanguagesKeepCognates(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 9))
	proto := newLanguage(r)
	proto.words = proto.lexicon(r)
	d := proto.derive(r, 2)
	same, changed := 0, 0
	for idea, rt := range proto.words {
		if d.words[idea] == rt {
			same++
		} else {
			changed++
		}
		// A shift changes sounds, never the shape of a root.
		if (d.words[idea][2] == "") != (rt[2] == "") {
			t.Errorf("%q: %q became %q", idea, rt, d.words[idea])
		}
	}
	if changed == 0 {
		t.Error("two sound shifts changed no word")
	}
	if same == 0 {
		t.Error("two sound shifts changed every word: the languages are no longer alike")
	}
	if len(d.vowels) != len(proto.vowels) || len(d.onsets) != len(proto.onsets) {
		t.Error("a shift changed the size of a sound pool")
	}
}

func TestCompoundsReadAsOneWord(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 2))
	for k := 0; k < 20; k++ {
		lg := newLanguage(r)
		lg.words = lg.lexicon(r)
		for _, desc := range descriptorIdeas {
			for _, noun := range nounIdeas {
				w := lg.compound(desc, noun)
				if w != title(strings.ToLower(w)) {
					t.Fatalf("%q is not one capitalised word", w)
				}
				run := 0
				for i := 0; i < len(w); i++ {
					if isVowel(strings.ToLower(w)[i]) {
						run = 0
					} else if run++; run > 5 {
						t.Fatalf("%q piles up consonants (%s + %s)", w, lg.words[desc], lg.words[noun])
					}
				}
			}
		}
	}
}

func TestMeaningfulNamesSayWhatTheyMean(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	lg := newLanguage(r)
	lg.words = lg.lexicon(r)
	n := namer{used: map[string]bool{}}
	meant := 0
	for k := 0; k < 200; k++ {
		name, meaning := n.meaningful(r, lg, 0.5, wordsFor(world.PlaceSea, ground{lat: 70}), lg.root)
		if name == "" {
			t.Fatal("empty name")
		}
		if meaning == "" {
			continue
		}
		meant++
		parts := strings.Fields(meaning)
		if len(parts) != 2 {
			t.Fatalf("meaning %q is not a descriptor and a noun", meaning)
		}
		if got := lg.compound(parts[0], parts[1]); !strings.HasPrefix(name, got) {
			t.Errorf("%q is said to mean %q, which is %q", name, meaning, got)
		}
	}
	if meant == 0 {
		t.Error("no name out of 200 means anything")
	}
	// A language without words only makes sounds.
	bare := newLanguage(r)
	if _, meaning := n.meaningful(r, bare, 1, wordsFor("town", ground{}), bare.place); meaning != "" {
		t.Errorf("a language without words gave the meaning %q", meaning)
	}
}

func TestGroupCulturesBuildsOneTreePerFamily(t *testing.T) {
	// Six hearths on a line: three near 0, three near 100.
	at := []float64{0, 1, 3, 100, 102, 105}
	cultures := make([]world.CultureInfo, len(at))
	for k := range cultures {
		cultures[k] = world.CultureInfo{ID: k + 1, Hearth: int32(k)}
	}
	km := func(a, b int32) float64 {
		d := at[a] - at[b]
		if d < 0 {
			d = -d
		}
		return d
	}
	fams := groupCultures(cultures, km)
	if len(fams) != 2 {
		t.Fatalf("got %d families, want 2", len(fams))
	}
	for _, f := range fams {
		if len(f.Cultures) != 3 || f.Cultures[0] != f.Homeland {
			t.Errorf("family %d: cultures %v, homeland %d", f.ID, f.Cultures, f.Homeland)
		}
	}
	if cultures[0].Family != cultures[2].Family || cultures[0].Family == cultures[3].Family {
		t.Errorf("families do not follow the hearths: %+v", cultures)
	}
	for k, c := range cultures {
		home := fams[c.Family-1].Homeland == c.ID
		if home != (c.Parent == 0) {
			t.Errorf("culture %d: homeland %v but parent %d", k+1, home, c.Parent)
		}
		if !home {
			if cultures[c.Parent-1].Family != c.Family {
				t.Errorf("culture %d branched from another family", k+1)
			}
			if c.SplitYearsAgo < firstSplitYears {
				t.Errorf("culture %d split %d years ago", k+1, c.SplitYearsAgo)
			}
		}
	}
	// The culture nearer the homeland branched off first, so longer ago.
	if !(cultures[1].SplitYearsAgo > cultures[2].SplitYearsAgo) {
		t.Errorf("splits out of order: %d then %d", cultures[1].SplitYearsAgo, cultures[2].SplitYearsAgo)
	}
	if got := groupCultures(nil, km); got != nil {
		t.Errorf("no cultures gave %v", got)
	}
}

func TestEditsCarryTowns(t *testing.T) {
	text := `{"towns":[{"lon":8.12345,"lat":51.5},{"lon":"x","lat":1},{"lon":190,"lat":-95}]}`
	e := pipeline.ParseEdits(text)
	if len(e.Towns) != 2 {
		t.Fatalf("read %d towns, want 2: %+v", len(e.Towns), e.Towns)
	}
	if e.Towns[0].Lon != 8.123 || e.Towns[1].Lon != -170 || e.Towns[1].Lat != -90 {
		t.Errorf("towns not put in range: %+v", e.Towns)
	}
	canon := pipeline.CanonicalEdits(text)
	if want := `{"towns":[{"lon":8.123,"lat":51.5},{"lon":-170,"lat":-90}]}`; canon != want {
		t.Errorf("canonical %s, want %s", canon, want)
	}
	if again := pipeline.CanonicalEdits(canon); again != canon {
		t.Errorf("not stable: %s", again)
	}
}
