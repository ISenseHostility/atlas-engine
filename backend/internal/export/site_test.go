package export

import (
	"path"
	"regexp"
	"strings"
	"testing"
)

var siteLink = regexp.MustCompile(`(?:href|src)="([^"#]+)(?:#[^"]*)?"`)

// brokenLinks lists the links of a site's pages that lead to no file of it:
// "page -> target".
func brokenLinks(files []SiteFile) []string {
	have := map[string]bool{}
	for _, f := range files {
		have[f.Path] = true
	}
	var broken []string
	for _, f := range files {
		if !strings.HasSuffix(f.Path, ".html") {
			continue
		}
		for _, m := range siteLink.FindAllStringSubmatch(string(f.Data), -1) {
			if target := path.Join(path.Dir(f.Path), m[1]); !have[target] {
				broken = append(broken, f.Path+" -> "+m[1])
			}
		}
	}
	return broken
}

func smallSite() Site {
	return Site{
		Title: "Terra", Seed: "terra", Summary: []string{"2 countries"}, WorldMap: "maps/world.svg",
		Countries: []SiteCountry{
			{GazCountry: GazCountry{Name: "Ákova & Sons", Capital: "Velm", Population: 2e6, CapitalPopulation: 9e4, AreaKm2: 3e5, FlagSVG: `<svg width="72"></svg>`,
				Language: "Akovan, of the Old family", Neighbours: []string{"Zkun", "Nowhere"}, Partners: []string{"Zkun"}, Faith: "the Old Way, held by 84%", OtherFaiths: []string{"the New Way"},
				Reigns: []string{"Queen Ysa"}, Tides: []string{"Velm: 3 m"}, Climate: &GazClimate{TempMean: 12, RainYear: 800}},
				Locator: "maps/country-001-where.png", Map: "maps/country-001.svg", Lon: 10, Lat: 45, LanguageName: "Akovan", FaithName: "the Old Way", Since: 0,
				Towns: []SiteTown{{Name: "Velm", People: 9e4, Capital: true, Port: true, Meaning: "white harbour"}, {Name: "Sar", People: 1e4}}},
			{GazCountry: GazCountry{Name: "Zkun", Capital: "Zk", Population: 1e6, Neighbours: []string{"Ákova & Sons"}}, Locator: "maps/country-002-where.png", Since: -1},
		},
		Faiths: []SiteFaith{
			{Name: "the Old Way", YearsAgo: 900, People: 2e6, Hearth: "Velm, in Ákova & Sons today", Locator: "maps/faith-001.png", Held: []SiteShare{{"Ákova & Sons", 84}}, Also: []string{"Zkun"}, Events: []string{"900 years ago: the Old Way was founded"}},
			{Name: "the New Way", From: "the Old Way", YearsAgo: 0, People: 1e5},
		},
		Languages: []SiteLanguage{
			{Name: "Akovan", Family: "Old", Speakers: 2e6, AreaKm2: 3e5, Locator: "maps/language-001.png", Words: [][2]string{{"vel", "white"}}, Months: [][2]string{{"Velar", "the white month"}}, Countries: []string{"Ákova & Sons"}, Dialects: []string{"Low Akovan: spoken in Zkun"}},
			{Name: "Zkunic", Family: "Old", Parent: "Akovan", SplitYearsAgo: 700, Speakers: 1e6},
			{Name: "Akovan", Speakers: 5}, // a second of the same name gets a page of its own
		},
		Eras: []SiteEra{
			{YearsAgo: 1200, Map: "maps/era-00.png", Labels: []SiteLabel{{"Old <Realm>", 10, 40}}, Events: []string{"The Old Realm rose"}, People: 5e5, Lost: []string{"Gonehaven"},
				States: []SiteState{{Name: "Old <Realm>", Seat: "Velm", Ruler: "King Ar", Flag: "flags/state-005.svg", Country: "Ákova & Sons", AreaKm2: 2e6, People: 5e5, Empire: true}, {Name: "Zkun", Country: "Zkun"}}},
			{YearsAgo: 600},
		},
		Chapters: []GazSection{{Title: "Market towns", Intro: "The busiest first.", Lines: []string{"Velm: capital of Ákova & Sons", "Zkun: a country that leads a line", "A line without a name"}}},
	}
}

func TestSitePagesLinkToEachOther(t *testing.T) {
	s := smallSite()
	files := SiteFiles(s)
	at := map[string]string{}
	for _, f := range files {
		if _, dup := at[f.Path]; dup {
			t.Errorf("%s is written twice", f.Path)
		}
		at[f.Path] = string(f.Data)
	}
	for _, want := range []string{
		"index.html", "style.css", "countries/akova-sons.html", "countries/zkun.html", "faiths/the-old-way.html", "faiths/the-new-way.html",
		"languages/akovan.html", "languages/zkunic.html", "languages/akovan-2.html", "history/1200-years-ago.html", "history/600-years-ago.html", "more/market-towns.html",
	} {
		if at[want] == "" {
			t.Errorf("%s is not written", want)
		}
	}
	// Every link leads somewhere, once the pictures the site names are there.
	for _, p := range []string{"maps/world.svg", "maps/country-001-where.png", "maps/country-001.svg", "maps/country-002-where.png", "maps/faith-001.png", "maps/language-001.png", "maps/era-00.png", "flags/state-005.svg"} {
		files = append(files, SiteFile{Path: p})
	}
	if broken := brokenLinks(files); len(broken) > 0 {
		t.Errorf("links that lead nowhere: %v", broken)
	}

	country := at["countries/akova-sons.html"]
	for _, want := range []string{
		`<a href="../countries/zkun.html">Zkun</a>`, // a neighbour
		"Nowhere", // one without a page, plainly
		`<a href="../languages/akovan.html">Akovan</a>, of the Old family`,
		`<a href="../faiths/the-old-way.html">the Old Way</a>, held by 84%; also <a href="../faiths/the-new-way.html">the New Way</a>`,
		`<a href="../history/1200-years-ago.html">1,200 years ago</a>`, // on the map since
		`left:52.78%;top:25.00%`, // the ring: 10° E, 45° N
		`src="../maps/country-001.svg"`, "the capital, a port", "white harbour", "Queen Ysa", "<b>Velm</b>: 3 m", "Ákova &amp; Sons",
		`<a href="../countries/zkun.html">Zkun</a> →`,
	} {
		if !strings.Contains(country, want) {
			t.Errorf("the country's page lacks %q", want)
		}
	}
	if strings.Contains(at["countries/zkun.html"], "On the map since") || strings.Contains(at["countries/zkun.html"], "<h2>Map</h2>") {
		t.Error("a country without them has a first era or a map")
	}
	faith := at["faiths/the-new-way.html"]
	if !strings.Contains(faith, `Broke away from <a href="../faiths/the-old-way.html">the Old Way</a> in the present era`) {
		t.Errorf("the faith's page does not say what it broke from: %s", faith)
	}
	if old := at["faiths/the-old-way.html"]; !strings.Contains(old, `<a href="../countries/akova-sons.html">Ákova &amp; Sons</a> (84%)`) || !strings.Contains(old, `<dt>Broke away from it</dt><dd><a href="../faiths/the-new-way.html">the New Way</a>`) {
		t.Errorf("the old faith's page: %s", old)
	}
	if lang := at["languages/zkunic.html"]; !strings.Contains(lang, `<a href="../languages/akovan.html">Akovan</a>, which it branched from 700 years ago`) {
		t.Errorf("the language's page: %s", lang)
	}
	era := at["history/1200-years-ago.html"]
	for _, want := range []string{"Old &lt;Realm&gt;", `<small>(<a href="../countries/akova-sons.html">Ákova &amp; Sons</a> today)</small>`, `<a href="../countries/zkun.html">Zkun</a>`, "an empire", "Gonehaven", `<a href="../history/600-years-ago.html">600 years ago</a> →`, `src="../flags/state-005.svg"`} {
		if !strings.Contains(era, want) {
			t.Errorf("the era's page lacks %q", want)
		}
	}
	if strings.Contains(era, "<Realm>") {
		t.Error("a name went onto the page unescaped")
	}
	if more := at["more/market-towns.html"]; !strings.Contains(more, `<b><a href="../countries/zkun.html">Zkun</a></b>: a country`) || !strings.Contains(more, "<b>Velm</b>: capital") {
		t.Errorf("the chapter's page: %s", more)
	}
	front := at["index.html"]
	for _, want := range []string{`href="countries/akova-sons.html"`, `href="faiths/the-old-way.html"`, `<b>Old family</b>`, `href="history/1200-years-ago.html"`, `href="more/market-towns.html"`, `src="maps/world.svg"`, `id="countries"`, `id="history"`} {
		if !strings.Contains(front, want) {
			t.Errorf("the front page lacks %q", want)
		}
	}
}

func TestSlug(t *testing.T) {
	for name, want := range map[string]string{"Ákova & Sons": "akova-sons", "  the Old Way ": "the-old-way", "Zkûn-Thaï": "zkun-thai", "∆∆": "", "Æsir": "aesir"} {
		if got := Slug(name); got != want {
			t.Errorf("Slug(%q) = %q, want %q", name, got, want)
		}
	}
	// A site with nothing but a name is still a front page.
	if files := SiteFiles(Site{Title: "X"}); len(files) != 2 {
		t.Errorf("an empty site has %d files", len(files))
	}
}
