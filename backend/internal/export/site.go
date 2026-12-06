package export

import (
	"fmt"
	"strings"
)

// A world site is the world written up as a folder of linked pages: a front
// page, a page for every country with a map of where it lies and a page of
// the atlas cut to it, and a page for every faith, language and era of the
// history. The pages are plain HTML with one stylesheet and no scripts, so
// the folder opens from a disk and can be put on any web server as it is.

// SiteFile is one file of the site, by its path from the site's root.
type SiteFile struct {
	Path string
	Data []byte
}

// Site is what the pages are written from; the API gathers it and draws the
// pictures the pages show. Every picture is named by its path from the
// site's root, "" for one that is not there.
type Site struct {
	Title, Seed string
	// Summary lines about the whole world.
	Summary []string
	// WorldMap is the map of the whole world on the front page.
	WorldMap  string
	Countries []SiteCountry
	Faiths    []SiteFaith
	Languages []SiteLanguage
	// Eras are the eras of the history before the present, the oldest first.
	Eras []SiteEra
	// Chapters are the chapters about the whole world: its markets, its
	// calendar, its disasters. Each gets a page.
	Chapters []GazSection
}

// SiteCountry is one country's page.
type SiteCountry struct {
	GazCountry
	// Locator is a picture of the whole world with the country lit, and Lon
	// and Lat where the country lies on it, for the ring that finds a small one.
	Locator  string
	Lon, Lat float64
	// Map is the page of the atlas cut to the country.
	Map string
	// LanguageName and FaithName are its language and the faith most of its
	// people hold, as their pages are named; "" for none.
	LanguageName, FaithName string
	Towns                   []SiteTown
	// Since is the era its state first stood on the map, an index into the
	// site's eras; -1 where that is not known or is the present.
	Since int
}

// SiteTown is a town of a country.
type SiteTown struct {
	Name, Meaning string
	People        float64
	Port, Capital bool
}

// SiteShare is a country and a share of its people.
type SiteShare struct {
	Name string
	Pct  float64
}

// SiteFaith is one faith's page.
type SiteFaith struct {
	Name, From string // From: the faith it broke away from, "" for one founded anew
	YearsAgo   int
	People     float64
	// Hearth says where it began: "Velm, in Akova today". "" where unknown.
	Hearth   string
	Locator  string
	Lon, Lat float64
	// Held are the countries most of whose people hold it, and Also those
	// where at least a tenth do.
	Held []SiteShare
	Also []string
	// Events are what the history tells of it, the oldest first.
	Events []string
}

// SiteLanguage is one language's page.
type SiteLanguage struct {
	Name, Family, Parent string // Parent: the language it branched from, "" for a family's first
	SplitYearsAgo        int
	Speakers, AreaKm2    float64
	Locator              string
	Lon, Lat             float64
	// Words are roots and what they mean.
	Words [][2]string
	// Months are the names of the months in it, with what each says.
	Months [][2]string
	// Countries are the countries whose own language it is.
	Countries []string
	// Dialects are lines about how it is spoken from country to country.
	Dialects []string
}

// SiteEra is the page of one era of the history.
type SiteEra struct {
	YearsAgo int
	// Map is a picture of the whole world with every state in its colour,
	// and Labels the names that stand on it.
	Map    string
	Labels []SiteLabel
	Events []string
	States []SiteState
	People float64
	// Lost are the towns that stood then and are gone today.
	Lost []string
}

// SiteLabel is a name on a picture of the whole world.
type SiteLabel struct {
	Text     string
	Lon, Lat float64
}

// SiteState is a state of an era.
type SiteState struct {
	Name, Seat, Ruler string
	// Flag is the picture of its flag, and Country the country of today it
	// became, "" for a state that is gone.
	Flag, Country   string
	AreaKm2, People float64
	Empire          bool
}

// Slug is a name as part of a file's name: its letters and digits in lower
// case, everything else a dash. "" for a name with none.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			if folded, ok := unaccented[r]; ok {
				if dash && b.Len() > 0 {
					b.WriteByte('-')
				}
				dash = false
				b.WriteString(folded)
				continue
			}
			dash = true
		}
	}
	s := b.String()
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "-")
	}
	return s
}

// unaccented are the letters with marks the made-up languages use, as plain letters.
var unaccented = map[rune]string{
	'á': "a", 'à': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a", 'ā': "a", 'æ': "ae",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ī': "i",
	'ó': "o", 'ò': "o", 'ô': "o", 'ö': "o", 'õ': "o", 'ø': "o", 'ō': "o", 'œ': "oe",
	'ú': "u", 'ù': "u", 'û': "u", 'ü': "u", 'ū': "u",
	'ý': "y", 'ÿ': "y", 'ñ': "n", 'ç': "c", 'š': "s", 'ž': "z", 'č': "c", 'ß': "ss", 'ð': "d", 'þ': "th",
}

const siteCSS = `:root{--ink:#2a231a;--soft:#6b5d4b;--line:#d9cfbd;--paper:#fbf8f1;--card:#fffdf8;--link:#7a3e12;--sea:#cfe0ea}
*{box-sizing:border-box}
body{font:16px/1.55 Georgia,'Times New Roman',serif;color:var(--ink);background:var(--paper);margin:0}
a{color:var(--link);text-decoration:none}a:hover{text-decoration:underline}
.top{display:flex;flex-wrap:wrap;gap:6px 22px;align-items:baseline;padding:12px 24px;border-bottom:1px solid var(--line);background:var(--card)}
.top .home{font-size:20px;font-weight:bold;color:var(--ink);letter-spacing:.04em}
.top nav{display:flex;flex-wrap:wrap;gap:4px 16px;font-size:15px}
main{max-width:980px;margin:0 auto;padding:26px 24px 56px}
h1{font-size:34px;line-height:1.15;margin:0 0 6px}h2{font-size:23px;margin:34px 0 10px;padding-top:14px;border-top:1px solid var(--line)}
h3{font-size:16px;margin:18px 0 6px;color:#5a4630}
.crumbs{font-size:14px;color:var(--soft);margin:0 0 14px}
.lede{color:var(--soft);margin:0 0 16px}
.summary{columns:2;padding-left:18px;margin:10px 0}
.head{display:flex;align-items:center;gap:16px;margin-bottom:14px}
.head svg,.head img{border:1px solid #888;flex:none;width:96px;height:auto}
.cols{display:flex;gap:28px;align-items:flex-start;flex-wrap:wrap}
.cols>.facts{flex:1 1 380px;min-width:0}.cols>.side{flex:0 1 380px;min-width:260px}
dl{display:grid;grid-template-columns:150px 1fr;gap:5px 12px;margin:0}
dt{font-weight:bold;color:#5a4630}dd{margin:0}
figure{margin:0 0 16px}figcaption{font-size:13px;color:var(--soft);margin-top:4px}
.pin-box{position:relative;line-height:0;border:1px solid var(--line);background:var(--sea)}
.pin-box img{width:100%;height:auto;display:block}
.ring{position:absolute;width:30px;height:30px;margin:-15px 0 0 -15px;border:2px solid #b3261e;border-radius:50%;box-shadow:0 0 0 1px #fff8}
.tag{position:absolute;transform:translate(-50%,-50%);font:bold 11px/1.1 Georgia,serif;color:#2a231a;text-shadow:0 0 2px #fff,0 0 2px #fff,0 0 3px #fff;white-space:nowrap;letter-spacing:.03em}
.sheet{display:block;border:1px solid var(--line);background:#fff;line-height:0}.sheet img{width:100%;height:auto}
.chart{font:10px sans-serif;fill:#555;background:#fff;border:1px solid #e3dccd;max-width:100%;height:auto}
.cards{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(210px,1fr));gap:10px}
.cards li{background:var(--card);border:1px solid var(--line);border-radius:4px}
.cards a{display:flex;gap:10px;align-items:center;padding:8px 10px;color:var(--ink)}
.cards svg,.cards img{width:42px;height:auto;border:1px solid #999;flex:none}
.cards small{display:block;color:var(--soft);font-size:12.5px;line-height:1.3}
.plain{padding-left:20px;margin:6px 0}.plain li{margin-bottom:4px}
.time{list-style:none;padding:0;margin:0;columns:2;column-gap:28px}.time li{break-inside:avoid;padding:2px 0}
.time small{color:var(--soft)}
table{border-collapse:collapse;width:100%;font-size:15px}
th,td{text-align:left;padding:5px 10px 5px 0;border-bottom:1px solid #e6dece;vertical-align:middle}
th{color:#5a4630;font-size:13px;text-transform:uppercase;letter-spacing:.05em}
td.n,th.n{text-align:right;font-variant-numeric:tabular-nums}
td img{width:34px;height:auto;border:1px solid #999;display:block}
.words{columns:3;column-gap:24px;list-style:none;padding:0;margin:6px 0}.words li{break-inside:avoid}.words i{color:var(--soft)}
.pager{display:flex;justify-content:space-between;gap:16px;margin-top:34px;padding-top:14px;border-top:1px solid var(--line);font-size:15px}
details summary{cursor:pointer;font-weight:bold;color:#5a4630;margin-top:14px}
details ol{padding-left:28px;font-size:15px}
footer{max-width:980px;margin:0 auto;padding:0 24px 30px;color:var(--soft);font-size:13px}
@media (max-width:640px){.summary,.time{columns:1}.words{columns:2}dl{grid-template-columns:1fr}dt{margin-top:6px}}
@media print{body{background:#fff}.top nav,.pager{display:none}main{padding:0}}
`

// siteBook writes the pages of a site; it knows the page of every name.
type siteBook struct {
	s                          Site
	country, faith, language   map[string]string // name to its page, from the root
	countryAt, faithAt, langAt []string          // the same by position
	eraAt, chapterAt           []string
	files                      []SiteFile
}

// SiteFiles writes the pages of a site and its stylesheet. The pictures the
// pages show are not among them: whoever gathered the site adds those.
func SiteFiles(s Site) []SiteFile {
	b := &siteBook{s: s, country: map[string]string{}, faith: map[string]string{}, language: map[string]string{}}
	taken := map[string]bool{}
	path := func(dir, name, fallback string) string {
		slug := Slug(name)
		if slug == "" {
			slug = fallback
		}
		p := dir + "/" + slug + ".html"
		for n := 2; taken[p]; n++ {
			p = fmt.Sprintf("%s/%s-%d.html", dir, slug, n)
		}
		taken[p] = true
		return p
	}
	for k, c := range s.Countries {
		p := path("countries", c.Name, fmt.Sprintf("country-%d", k+1))
		b.countryAt = append(b.countryAt, p)
		if _, dup := b.country[c.Name]; !dup {
			b.country[c.Name] = p
		}
	}
	for k, f := range s.Faiths {
		p := path("faiths", f.Name, fmt.Sprintf("faith-%d", k+1))
		b.faithAt = append(b.faithAt, p)
		if _, dup := b.faith[f.Name]; !dup {
			b.faith[f.Name] = p
		}
	}
	for k, l := range s.Languages {
		p := path("languages", l.Name, fmt.Sprintf("language-%d", k+1))
		b.langAt = append(b.langAt, p)
		if _, dup := b.language[l.Name]; !dup {
			b.language[l.Name] = p
		}
	}
	for _, e := range s.Eras {
		b.eraAt = append(b.eraAt, path("history", fmt.Sprintf("%d-years-ago", e.YearsAgo), "era"))
	}
	for k, c := range s.Chapters {
		b.chapterAt = append(b.chapterAt, path("more", c.Title, fmt.Sprintf("chapter-%d", k+1)))
	}
	b.files = append(b.files, SiteFile{Path: "style.css", Data: []byte(siteCSS)})
	b.front()
	for k := range s.Countries {
		b.countryPage(k)
	}
	for k := range s.Faiths {
		b.faithPage(k)
	}
	for k := range s.Languages {
		b.languagePage(k)
	}
	for k := range s.Eras {
		b.eraPage(k)
	}
	for k := range s.Chapters {
		b.chapterPage(k)
	}
	return b.files
}

// page puts a page among the files: its head, the bar across the top, the
// body, and the foot. root is the way from the page to the site's root: ""
// or "../".
func (b *siteBook) page(path, root, title, body string) {
	var w strings.Builder
	full := b.s.Title
	if title != "" {
		full = title + " · " + b.s.Title
	}
	fmt.Fprintf(&w, "<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>%s</title><link rel=\"stylesheet\" href=\"%sstyle.css\"></head><body>\n", esc(full), root)
	fmt.Fprintf(&w, `<header class="top"><a class="home" href="%sindex.html">%s</a><nav>`, root, esc(b.s.Title))
	link := func(id, text string, has bool) {
		if has {
			fmt.Fprintf(&w, `<a href="%sindex.html#%s">%s</a>`, root, id, text)
		}
	}
	link("countries", "Countries", len(b.s.Countries) > 0)
	link("faiths", "Faiths", len(b.s.Faiths) > 0)
	link("languages", "Languages", len(b.s.Languages) > 0)
	link("history", "History", len(b.s.Eras) > 0)
	link("more", "More", len(b.s.Chapters) > 0)
	w.WriteString("</nav></header>\n<main>\n")
	w.WriteString(body)
	fmt.Fprintf(&w, "\n</main>\n<footer>The world of seed <i>%s</i>, made with Atlas Engine.</footer>\n</body></html>\n", esc(b.s.Seed))
	b.files = append(b.files, SiteFile{Path: path, Data: []byte(w.String())})
}

// to links a name to its page where it has one, and writes it plainly where not.
func to(pages map[string]string, root, name string) string {
	if p, ok := pages[name]; ok {
		return fmt.Sprintf(`<a href="%s%s">%s</a>`, root, p, esc(name))
	}
	return esc(name)
}

// each links every name of a list and joins them as a sentence does.
func each(pages map[string]string, root string, names []string) string {
	linked := make([]string, len(names))
	for i, n := range names {
		linked[i] = to(pages, root, n)
	}
	return list(linked)
}

// ago words a time in the past: "1,200 years ago", or "in the present era".
func ago(years int) string {
	if years <= 0 {
		return "in the present era"
	}
	return thousands(int64(years)) + " years ago"
}

// located is a picture of the whole world with a ring where something lies.
func located(root, picture, alt, caption string, lon, lat float64) string {
	if picture == "" {
		return ""
	}
	return fmt.Sprintf(`<figure><div class="pin-box"><img src="%s%s" alt="%s"><span class="ring" style="left:%.2f%%;top:%.2f%%"></span></div><figcaption>%s</figcaption></figure>`,
		root, picture, esc(alt), (lon+180)/3.6, (90-lat)/1.8, esc(caption))
}

func (b *siteBook) pager(w *strings.Builder, root string, pages []string, names []string, k int) {
	w.WriteString(`<div class="pager"><span>`)
	if k > 0 {
		fmt.Fprintf(w, `← <a href="%s%s">%s</a>`, root, pages[k-1], esc(names[k-1]))
	}
	w.WriteString(`</span><span>`)
	if k+1 < len(pages) {
		fmt.Fprintf(w, `<a href="%s%s">%s</a> →`, root, pages[k+1], esc(names[k+1]))
	}
	w.WriteString(`</span></div>`)
}

// front is the front page: the world in a few lines, its map, and the way
// to every other page.
func (b *siteBook) front() {
	s := b.s
	var w strings.Builder
	fmt.Fprintf(&w, "<h1>%s</h1><p class=\"lede\">The world of seed <i>%s</i>: its countries, faiths and languages, and how it came to be.</p>\n", esc(s.Title), esc(s.Seed))
	if len(s.Summary) > 0 {
		w.WriteString(`<ul class="summary">`)
		for _, line := range s.Summary {
			fmt.Fprintf(&w, "<li>%s</li>", esc(line))
		}
		w.WriteString("</ul>\n")
	}
	if s.WorldMap != "" {
		fmt.Fprintf(&w, `<a class="sheet" href="%s"><img src="%s" alt="A map of the whole world"></a>`+"\n", s.WorldMap, s.WorldMap)
	}
	if len(s.Countries) > 0 {
		fmt.Fprintf(&w, `<h2 id="countries">Countries <small>(%d)</small></h2><ul class="cards">`, len(s.Countries))
		for k, c := range s.Countries {
			// The flag is drawn by the server's own heraldry: trusted markup.
			fmt.Fprintf(&w, `<li><a href="%s">%s<span>%s<small>%s · %s people</small></span></a></li>`, b.countryAt[k], c.FlagSVG, esc(c.Name), esc(c.Capital), People(c.Population))
		}
		w.WriteString("</ul>\n")
	}
	if len(s.Faiths) > 0 {
		fmt.Fprintf(&w, `<h2 id="faiths">Faiths <small>(%d)</small></h2><ul class="plain">`, len(s.Faiths))
		for k, f := range s.Faiths {
			fmt.Fprintf(&w, `<li><a href="%s">%s</a>: %s</li>`, b.faithAt[k], esc(f.Name), esc(faithLine(GazFaith{Name: f.Name, From: f.From, YearsAgo: f.YearsAgo, People: f.People})))
		}
		w.WriteString("</ul>\n")
	}
	if len(s.Languages) > 0 {
		fmt.Fprintf(&w, `<h2 id="languages">Languages <small>(%d)</small></h2>`, len(s.Languages))
		// Family by family, in the order the languages come.
		var families []string
		of := map[string][]int{}
		for k, l := range s.Languages {
			if _, seen := of[l.Family]; !seen {
				families = append(families, l.Family)
			}
			of[l.Family] = append(of[l.Family], k)
		}
		w.WriteString(`<ul class="plain">`)
		for _, f := range families {
			var names []string
			for _, k := range of[f] {
				names = append(names, fmt.Sprintf(`<a href="%s">%s</a>`, b.langAt[k], esc(s.Languages[k].Name)))
			}
			if f == "" {
				fmt.Fprintf(&w, "<li>%s</li>", strings.Join(names, ", "))
			} else {
				fmt.Fprintf(&w, "<li><b>%s family</b>: %s</li>", esc(f), strings.Join(names, ", "))
			}
		}
		w.WriteString("</ul>\n")
	}
	if len(s.Eras) > 0 {
		fmt.Fprintf(&w, `<h2 id="history">History <small>(%d eras)</small></h2><p class="lede">The world era by era, the oldest first: who held what, and what happened.</p><ul class="time">`, len(s.Eras))
		for k, e := range s.Eras {
			states := fmt.Sprintf("%d states", len(e.States))
			if len(e.States) == 1 {
				states = "1 state"
			}
			fmt.Fprintf(&w, `<li><a href="%s">%s</a> <small>%s, %s people</small></li>`, b.eraAt[k], esc(strings.ToUpper(ago(e.YearsAgo)[:1])+ago(e.YearsAgo)[1:]), states, People(e.People))
		}
		w.WriteString("</ul>\n")
	}
	if len(s.Chapters) > 0 {
		w.WriteString(`<h2 id="more">More about this world</h2><ul class="plain">`)
		for k, c := range s.Chapters {
			fmt.Fprintf(&w, `<li><a href="%s">%s</a>`, b.chapterAt[k], esc(c.Title))
			if c.Intro != "" {
				fmt.Fprintf(&w, `: %s`, esc(c.Intro))
			}
			w.WriteString("</li>")
		}
		w.WriteString("</ul>\n")
	}
	b.page("index.html", "", "", w.String())
}

func (b *siteBook) countryPage(k int) {
	const root = "../"
	c := b.s.Countries[k]
	var w strings.Builder
	fmt.Fprintf(&w, `<p class="crumbs"><a href="%sindex.html#countries">Countries</a> ›</p>`, root)
	// The flag is drawn by the server's own heraldry: trusted markup.
	fmt.Fprintf(&w, `<div class="head">%s<h1>%s</h1></div>`+"\n", c.FlagSVG, esc(c.Name))
	w.WriteString(`<div class="cols"><div class="facts"><dl>`)
	for _, f := range c.facts() {
		text := esc(f[1])
		switch f[0] {
		case "Neighbours":
			text = each(b.country, root, c.Neighbours)
		case "Trades most with":
			text = each(b.country, root, c.Partners)
		case "Language":
			if rest, ok := strings.CutPrefix(f[1], c.LanguageName); ok && c.LanguageName != "" {
				text = to(b.language, root, c.LanguageName) + esc(rest)
			}
		case "Faith":
			if rest, ok := strings.CutPrefix(c.Faith, c.FaithName); ok && c.FaithName != "" {
				text = to(b.faith, root, c.FaithName) + esc(rest)
				if len(c.OtherFaiths) > 0 {
					text += "; also " + each(b.faith, root, c.OtherFaiths)
				}
			}
		}
		fmt.Fprintf(&w, "<dt>%s</dt><dd>%s</dd>", esc(f[0]), text)
	}
	if c.Since >= 0 && c.Since < len(b.eraAt) {
		fmt.Fprintf(&w, `<dt>On the map since</dt><dd><a href="%s%s">%s</a></dd>`, root, b.eraAt[c.Since], esc(ago(b.s.Eras[c.Since].YearsAgo)))
	}
	w.WriteString(`</dl></div><div class="side">`)
	w.WriteString(located(root, c.Locator, "Where "+c.Name+" lies in the world", c.Name+" in the world", c.Lon, c.Lat))
	if c.Climate != nil {
		fmt.Fprintf(&w, `<figure>%s<figcaption>The year at %s: rain in mm as bars, temperature in °C as the line.</figcaption></figure>`, climateSVG(c.Climate), esc(c.Capital))
	}
	w.WriteString("</div></div>\n")
	if c.Map != "" {
		fmt.Fprintf(&w, `<h2>Map</h2><a class="sheet" href="%s%s"><img src="%s%s" alt="A map of %s" loading="lazy"></a><p class="lede">The page of the atlas cut to %s. It is a drawing that stays sharp at any size: open it to look closer or to print it.</p>`+"\n",
			root, c.Map, root, c.Map, esc(c.Name), esc(c.Name))
	}
	if len(c.Towns) > 0 {
		w.WriteString(`<h2>Towns</h2><table><tr><th>Town</th><th>What its name says</th><th class="n">People</th></tr>`)
		for _, t := range c.Towns {
			name := esc(t.Name)
			var marks []string
			if t.Capital {
				marks = append(marks, "the capital")
			}
			if t.Port {
				marks = append(marks, "a port")
			}
			if len(marks) > 0 {
				name += " <small>(" + strings.Join(marks, ", ") + ")</small>"
			}
			fmt.Fprintf(&w, `<tr><td>%s</td><td>%s</td><td class="n">%s</td></tr>`, name, esc(t.Meaning), People(t.People))
		}
		w.WriteString("</table>\n")
	}
	if len(c.Tides) > 0 {
		w.WriteString(`<h2>Tides at its harbours</h2><ul class="plain">`)
		for _, line := range c.Tides {
			if name, rest := splitLine(line); name != "" {
				fmt.Fprintf(&w, "<li><b>%s</b>: %s</li>", esc(name), esc(rest))
			} else {
				fmt.Fprintf(&w, "<li>%s</li>", esc(line))
			}
		}
		w.WriteString("</ul>\n")
	}
	if len(c.Reigns) > 0 {
		fmt.Fprintf(&w, `<h2>Its rulers</h2><details><summary>All %d, the first first</summary><ol>`, len(c.Reigns))
		for _, line := range c.Reigns {
			fmt.Fprintf(&w, "<li>%s</li>", esc(line))
		}
		w.WriteString("</ol></details>\n")
	}
	names := make([]string, len(b.s.Countries))
	for i, o := range b.s.Countries {
		names[i] = o.Name
	}
	b.pager(&w, root, b.countryAt, names, k)
	b.page(b.countryAt[k], root, c.Name, w.String())
}

func (b *siteBook) faithPage(k int) {
	const root = "../"
	f := b.s.Faiths[k]
	var w strings.Builder
	fmt.Fprintf(&w, `<p class="crumbs"><a href="%sindex.html#faiths">Faiths</a> ›</p><h1>%s</h1>`+"\n", root, esc(f.Name))
	w.WriteString(`<div class="cols"><div class="facts"><dl>`)
	began := "Founded " + ago(f.YearsAgo)
	if f.From != "" {
		began = "Broke away from " + to(b.faith, root, f.From) + " " + esc(ago(f.YearsAgo))
	} else {
		began = esc(began)
	}
	fmt.Fprintf(&w, "<dt>Began</dt><dd>%s</dd>", began)
	if f.Hearth != "" {
		fmt.Fprintf(&w, "<dt>Where</dt><dd>%s</dd>", esc(f.Hearth))
	}
	fmt.Fprintf(&w, "<dt>Held by</dt><dd>%s people</dd>", People(f.People))
	if len(f.Held) > 0 {
		parts := make([]string, len(f.Held))
		for i, h := range f.Held {
			parts[i] = fmt.Sprintf("%s (%.0f%%)", to(b.country, root, h.Name), h.Pct)
		}
		fmt.Fprintf(&w, "<dt>The faith of</dt><dd>%s</dd>", list(parts))
	}
	if len(f.Also) > 0 {
		fmt.Fprintf(&w, "<dt>Also held in</dt><dd>%s</dd>", each(b.country, root, f.Also))
	}
	var away []string
	for _, o := range b.s.Faiths {
		if o.From == f.Name {
			away = append(away, o.Name)
		}
	}
	if len(away) > 0 {
		fmt.Fprintf(&w, "<dt>Broke away from it</dt><dd>%s</dd>", each(b.faith, root, away))
	}
	w.WriteString(`</dl></div><div class="side">`)
	w.WriteString(located(root, f.Locator, "Where "+f.Name+" is held", "Where it is held today; the ring is where it began.", f.Lon, f.Lat))
	w.WriteString("</div></div>\n")
	if len(f.Events) > 0 {
		w.WriteString(`<h2>What the history tells of it</h2><ul class="plain">`)
		for _, line := range f.Events {
			fmt.Fprintf(&w, "<li>%s</li>", esc(line))
		}
		w.WriteString("</ul>\n")
	}
	names := make([]string, len(b.s.Faiths))
	for i, o := range b.s.Faiths {
		names[i] = o.Name
	}
	b.pager(&w, root, b.faithAt, names, k)
	b.page(b.faithAt[k], root, f.Name, w.String())
}

func (b *siteBook) languagePage(k int) {
	const root = "../"
	l := b.s.Languages[k]
	var w strings.Builder
	fmt.Fprintf(&w, `<p class="crumbs"><a href="%sindex.html#languages">Languages</a> ›</p><h1>%s</h1>`+"\n", root, esc(l.Name))
	w.WriteString(`<div class="cols"><div class="facts"><dl>`)
	if l.Family != "" {
		var kin []string
		for _, o := range b.s.Languages {
			if o.Family == l.Family && o.Name != l.Name {
				kin = append(kin, o.Name)
			}
		}
		text := "The " + esc(l.Family) + " family"
		if len(kin) > 0 {
			text += ", with " + each(b.language, root, kin)
		} else {
			text += ", its only language"
		}
		fmt.Fprintf(&w, "<dt>Family</dt><dd>%s</dd>", text)
	}
	switch {
	case l.Parent != "":
		fmt.Fprintf(&w, "<dt>Came from</dt><dd>%s, which it branched from %s</dd>", to(b.language, root, l.Parent), esc(ago(l.SplitYearsAgo)))
	case l.Family != "":
		w.WriteString("<dt>Came from</dt><dd>The homeland of its family: the others branched from it</dd>")
	}
	var daughters []string
	for _, o := range b.s.Languages {
		if o.Parent == l.Name {
			daughters = append(daughters, o.Name)
		}
	}
	if len(daughters) > 0 {
		fmt.Fprintf(&w, "<dt>Branched from it</dt><dd>%s</dd>", each(b.language, root, daughters))
	}
	fmt.Fprintf(&w, "<dt>Speakers</dt><dd>%s</dd>", People(l.Speakers))
	if l.AreaKm2 > 0 {
		fmt.Fprintf(&w, "<dt>Spoken over</dt><dd>%s</dd>", Area(l.AreaKm2))
	}
	if len(l.Countries) > 0 {
		fmt.Fprintf(&w, "<dt>The language of</dt><dd>%s</dd>", each(b.country, root, l.Countries))
	}
	w.WriteString(`</dl></div><div class="side">`)
	w.WriteString(located(root, l.Locator, "Where "+l.Name+" is spoken", "Where it is spoken; the ring is where it spread from.", l.Lon, l.Lat))
	w.WriteString("</div></div>\n")
	if len(l.Words) > 0 {
		w.WriteString(`<h2>Words</h2><p class="lede">The names on the map are made of these.</p><ul class="words">`)
		for _, wd := range l.Words {
			fmt.Fprintf(&w, "<li><b>%s</b> <i>%s</i></li>", esc(wd[0]), esc(wd[1]))
		}
		w.WriteString("</ul>\n")
	}
	if len(l.Months) > 0 {
		w.WriteString(`<h2>The months</h2><ol class="plain">`)
		for _, m := range l.Months {
			fmt.Fprintf(&w, "<li><b>%s</b>: %s</li>", esc(m[0]), esc(m[1]))
		}
		w.WriteString("</ol>\n")
	}
	if len(l.Dialects) > 0 {
		w.WriteString(`<h2>How it is spoken</h2><ul class="plain">`)
		for _, line := range l.Dialects {
			if name, rest := splitLine(line); name != "" {
				fmt.Fprintf(&w, "<li><b>%s</b>: %s</li>", esc(name), esc(rest))
			} else {
				fmt.Fprintf(&w, "<li>%s</li>", esc(line))
			}
		}
		w.WriteString("</ul>\n")
	}
	names := make([]string, len(b.s.Languages))
	for i, o := range b.s.Languages {
		names[i] = o.Name
	}
	b.pager(&w, root, b.langAt, names, k)
	b.page(b.langAt[k], root, l.Name, w.String())
}

func (b *siteBook) eraPage(k int) {
	const root = "../"
	e := b.s.Eras[k]
	when := ago(e.YearsAgo)
	title := strings.ToUpper(when[:1]) + when[1:]
	var w strings.Builder
	fmt.Fprintf(&w, `<p class="crumbs"><a href="%sindex.html#history">History</a> ›</p><h1>%s</h1>`, root, esc(title))
	states := fmt.Sprintf("%d states", len(e.States))
	if len(e.States) == 1 {
		states = "1 state"
	}
	fmt.Fprintf(&w, `<p class="lede">%s, with %s people living under them.</p>`+"\n", states, People(e.People))
	if e.Map != "" {
		fmt.Fprintf(&w, `<figure><div class="pin-box"><img src="%s%s" alt="The states of the world %s">`, root, e.Map, esc(when))
		for _, l := range e.Labels {
			fmt.Fprintf(&w, `<span class="tag" style="left:%.2f%%;top:%.2f%%">%s</span>`, (l.Lon+180)/3.6, (90-l.Lat)/1.8, esc(l.Text))
		}
		w.WriteString(`</div><figcaption>Every state in its own colour, on the land of today; pale land was no one's.</figcaption></figure>` + "\n")
	}
	if len(e.Events) > 0 {
		w.WriteString(`<h2>What happened</h2><ul class="plain">`)
		for _, line := range e.Events {
			fmt.Fprintf(&w, "<li>%s</li>", esc(line))
		}
		w.WriteString("</ul>\n")
	}
	if len(e.States) > 0 {
		w.WriteString(`<h2>The states</h2><table><tr><th></th><th>State</th><th>Seat</th><th>Ruler</th><th class="n">Land</th><th class="n">People</th></tr>`)
		for _, st := range e.States {
			flag := ""
			if st.Flag != "" {
				flag = fmt.Sprintf(`<img src="%s%s" alt="" loading="lazy">`, root, st.Flag)
			}
			name := esc(st.Name)
			switch {
			case st.Country == st.Name:
				name = to(b.country, root, st.Country)
			case st.Country != "":
				name += " <small>(" + to(b.country, root, st.Country) + " today)</small>"
			}
			if st.Empire {
				name += " <small>· an empire</small>"
			}
			fmt.Fprintf(&w, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td class="n">%s</td><td class="n">%s</td></tr>`,
				flag, name, esc(st.Seat), esc(st.Ruler), Area(st.AreaKm2), People(st.People))
		}
		w.WriteString("</table>\n")
	}
	if len(e.Lost) > 0 {
		fmt.Fprintf(&w, `<h2>Towns that are gone</h2><p>These stood then and are ruins or less today: %s.</p>`+"\n", esc(list(e.Lost)))
	}
	names := make([]string, len(b.s.Eras))
	for i, o := range b.s.Eras {
		a := ago(o.YearsAgo)
		names[i] = strings.ToUpper(a[:1]) + a[1:]
	}
	b.pager(&w, root, b.eraAt, names, k)
	b.page(b.eraAt[k], root, title, w.String())
}

func (b *siteBook) chapterPage(k int) {
	const root = "../"
	c := b.s.Chapters[k]
	var w strings.Builder
	fmt.Fprintf(&w, `<p class="crumbs"><a href="%sindex.html#more">More about this world</a> ›</p><h1>%s</h1>`, root, esc(c.Title))
	if c.Intro != "" {
		fmt.Fprintf(&w, `<p class="lede">%s</p>`, esc(c.Intro))
	}
	w.WriteString(`<ul class="plain">`)
	for _, line := range c.Lines {
		if name, rest := splitLine(line); name != "" {
			// A line that begins with a country's name leads to its page.
			fmt.Fprintf(&w, "<li><b>%s</b>: %s</li>", to(b.country, root, name), esc(rest))
		} else {
			fmt.Fprintf(&w, "<li>%s</li>", esc(line))
		}
	}
	w.WriteString("</ul>\n")
	names := make([]string, len(b.s.Chapters))
	for i, o := range b.s.Chapters {
		names[i] = o.Title
	}
	b.pager(&w, root, b.chapterAt, names, k)
	b.page(b.chapterAt[k], root, c.Title, w.String())
}

// Tint is the colour of a colour index of the country table, as "#rrggbb":
// the colours the app and the map drawings give the countries.
func Tint(index int) string { return tint(index) }
