package export

import (
	"fmt"
	"html"
	"math"
	"strings"
)

// A gazetteer is a world written up as a book of its countries: for each its
// flag, capital, people, land, climate, trade, faith and dangers. It comes as
// one HTML page (flags and climate charts drawn inline, laid out to print)
// or as Markdown.

// Gazetteer is what the book is written from; the API gathers it.
type Gazetteer struct {
	Title string
	Seed  string
	// Summary lines about the whole world.
	Summary   []string
	Countries []GazCountry
	Faiths    []GazFaith
	// Sections are further chapters about the whole world, after the
	// countries and the faiths: its languages, its calendar, its past.
	Sections []GazSection
}

// GazSection is one chapter of plain lines. A line may start with a name and
// a colon: the name is then set in bold.
type GazSection struct {
	Title string
	// Intro is a sentence under the title; "" for none.
	Intro string
	Lines []string
}

// splitLine parts a section's line into the name before its first ": " and
// the rest; the name is "" when there is none.
func splitLine(line string) (name, rest string) {
	if k := strings.Index(line, ": "); k > 0 && k <= 48 {
		return line[:k], line[k+2:]
	}
	return "", line
}

// GazCountry is one country's entry.
type GazCountry struct {
	Name, Capital string
	// FlagSVG is a whole <svg> element; "" for none.
	FlagSVG           string
	Population        float64
	CapitalPopulation float64
	AreaKm2           float64
	Landlocked        bool
	Language          string
	Neighbours        []string
	Peak              string // "Mount Ar (4,210 m) in the Kel range"; "" for none
	River             string
	Climate           *GazClimate // at the capital; nil without months
	Exports, Imports  []string    // "Grain (12% of the world's)"
	Partners          []string
	Faith             string // "the Old Way, held by 84%"
	OtherFaiths       []string
	Hazards           []string // "cyclones over 34% of its land"
	Resources         string   // "3% of the world's ore, …"
	// CapitalMeaning is what the capital's name says, "" for a mere sound.
	CapitalMeaning string
	// More are further lines, label and text, after the ones above.
	More [][2]string
	// Reigns is the list of all who ruled it, the first first, a line each:
	// "Queen Ysa III the Conqueror, House of Velm, 420 to 398 years ago:
	// conquered Senar". Nil for a country whose rulers are not told.
	Reigns []string
	// Tides is a line for each of its harbours: "Velm: 3.2 m from low water
	// to high at springs, about 1.4 m at neaps".
	Tides []string
}

// GazClimate is the year at a capital.
type GazClimate struct {
	Temp, Rain         [12]float64
	TempMean, RainYear float64
	Code, Zone         string
	// Swing is the year's mean daily swing, °C; 0 where it is not known.
	Swing float64
}

// GazFaith is one faith of the world.
type GazFaith struct {
	Name, From string // From: the faith it broke away from, "" for one founded anew
	YearsAgo   int
	People     float64
}

// People writes a head count the way the book does: 1.2 million, 34,000.
func People(n float64) string {
	switch {
	case n >= 1e9:
		return trimFloat(n/1e9, 2) + " billion"
	case n >= 1e6:
		return trimFloat(n/1e6, 1) + " million"
	default:
		return commas(math.Round(n))
	}
}

func trimFloat(v float64, places int) string {
	s := fmt.Sprintf("%.*f", places, v)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// commas writes a whole number with commas.
func commas(v float64) string {
	s := fmt.Sprintf("%.0f", math.Abs(v))
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if v < 0 {
		return "-" + b.String()
	}
	return b.String()
}

// Whole writes a measure rounded to a whole number, with commas.
func Whole(v float64) string { return commas(math.Round(v)) }

// Area writes an area in km².
func Area(km2 float64) string {
	if km2 >= 1e6 {
		return trimFloat(km2/1e6, 2) + " million km²"
	}
	return commas(math.Round(km2/10)*10) + " km²"
}

func list(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}

// anchor is a country's id in the HTML page.
func anchor(k int) string { return fmt.Sprintf("c%d", k+1) }

// facts are a country's lines, label and text, the same in both forms.
func (c GazCountry) facts() [][2]string {
	var out [][2]string
	add := func(label, text string) {
		if text != "" {
			out = append(out, [2]string{label, text})
		}
	}
	capital := fmt.Sprintf("%s (%s people)", c.Capital, People(c.CapitalPopulation))
	if c.CapitalMeaning != "" {
		capital = fmt.Sprintf("%s, “%s” (%s people)", c.Capital, c.CapitalMeaning, People(c.CapitalPopulation))
	}
	add("Capital", capital)
	add("People", People(c.Population))
	land := Area(c.AreaKm2)
	if c.Landlocked {
		land += ", with no coast"
	}
	add("Land", land)
	add("Language", c.Language)
	add("Neighbours", list(c.Neighbours))
	add("Highest point", c.Peak)
	add("Longest river", c.River)
	if c.Climate != nil {
		cl := c.Climate
		zone := ""
		if cl.Code != "" {
			zone = fmt.Sprintf("%s (%s), ", cl.Zone, cl.Code)
		}
		swing := ""
		if cl.Swing >= 1 {
			swing = fmt.Sprintf("; the afternoons are about %s °C warmer than the nights", trimFloat(cl.Swing, 0))
		}
		add("Climate at the capital", fmt.Sprintf("%s%s °C on average, %s mm of rain a year%s", zone, trimFloat(cl.TempMean, 1), commas(cl.RainYear), swing))
	}
	add("Exports", list(c.Exports))
	add("Imports", list(c.Imports))
	add("Trades most with", list(c.Partners))
	faith := c.Faith
	if len(c.OtherFaiths) > 0 {
		faith += "; also " + list(c.OtherFaiths)
	}
	add("Faith", faith)
	add("Natural hazards", list(c.Hazards))
	add("Resources", c.Resources)
	for _, m := range c.More {
		add(m[0], m[1])
	}
	return out
}

// GazetteerMarkdown writes the book as Markdown.
func GazetteerMarkdown(g Gazetteer) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", g.Title)
	fmt.Fprintf(&b, "A gazetteer of the world of seed *%s*.\n\n", g.Seed)
	for _, line := range g.Summary {
		fmt.Fprintf(&b, "- %s\n", line)
	}
	b.WriteString("\n## Countries\n\n")
	for k, c := range g.Countries {
		fmt.Fprintf(&b, "%d. %s\n", k+1, c.Name)
	}
	for _, c := range g.Countries {
		fmt.Fprintf(&b, "\n## %s\n\n", c.Name)
		for _, f := range c.facts() {
			fmt.Fprintf(&b, "- **%s:** %s\n", f[0], f[1])
		}
		if len(c.Tides) > 0 {
			b.WriteString("\n**Tides at its harbours**\n\n")
			for _, line := range c.Tides {
				fmt.Fprintf(&b, "- %s\n", line)
			}
		}
		if len(c.Reigns) > 0 {
			fmt.Fprintf(&b, "\n**Its rulers** (%d)\n\n", len(c.Reigns))
			for k, line := range c.Reigns {
				fmt.Fprintf(&b, "%d. %s\n", k+1, line)
			}
		}
		if cl := c.Climate; cl != nil {
			b.WriteString("\n| Month |")
			for m := 1; m <= 12; m++ {
				fmt.Fprintf(&b, " %d |", m)
			}
			b.WriteString("\n|---|" + strings.Repeat("---:|", 12) + "\n| °C |")
			for _, t := range cl.Temp {
				fmt.Fprintf(&b, " %s |", trimFloat(t, 1))
			}
			b.WriteString("\n| mm |")
			for _, r := range cl.Rain {
				fmt.Fprintf(&b, " %.0f |", r)
			}
			b.WriteString("\n")
		}
	}
	if len(g.Faiths) > 0 {
		b.WriteString("\n## Faiths\n\n")
		for _, f := range g.Faiths {
			fmt.Fprintf(&b, "- **%s**: %s\n", f.Name, faithLine(f))
		}
	}
	for _, s := range g.Sections {
		fmt.Fprintf(&b, "\n## %s\n\n", s.Title)
		if s.Intro != "" {
			fmt.Fprintf(&b, "%s\n\n", s.Intro)
		}
		for _, line := range s.Lines {
			if name, rest := splitLine(line); name != "" {
				fmt.Fprintf(&b, "- **%s**: %s\n", name, rest)
			} else {
				fmt.Fprintf(&b, "- %s\n", line)
			}
		}
	}
	return []byte(b.String())
}

func faithLine(f GazFaith) string {
	began := fmt.Sprintf("founded %s years ago", commas(float64(f.YearsAgo)))
	if f.From != "" {
		began = fmt.Sprintf("broke away from %s %s years ago", f.From, commas(float64(f.YearsAgo)))
	}
	if f.YearsAgo == 0 {
		began = "founded in the present era"
		if f.From != "" {
			began = "broke away from " + f.From + " in the present era"
		}
	}
	return fmt.Sprintf("%s; held by %s people", began, People(f.People))
}

// climateSVG draws the year at a capital: rain as bars, temperature as a line.
func climateSVG(cl *GazClimate) string {
	const w, h, left, bottom = 240.0, 110.0, 26.0, 16.0
	plotW, plotH := w-left-26, h-bottom-8
	maxRain := 100.0
	for _, r := range cl.Rain {
		maxRain = math.Max(maxRain, r)
	}
	maxRain = math.Ceil(maxRain/100) * 100
	lo, hi := -10.0, 30.0
	for _, t := range cl.Temp {
		lo, hi = math.Min(lo, math.Floor(t/10)*10), math.Max(hi, math.Ceil(t/10)*10)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %g %g" width="%g" height="%g" role="img" aria-label="Climate chart">`, w, h, w, h)
	bw := plotW / 12
	for m, r := range cl.Rain {
		bh := plotH * r / maxRain
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#6fa8dc"/>`, left+float64(m)*bw+1, 8+plotH-bh, bw-2, bh)
	}
	var pts []string
	for m, t := range cl.Temp {
		y := 8 + plotH*(hi-t)/(hi-lo)
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", left+(float64(m)+0.5)*bw, y))
	}
	if lo < 0 && hi > 0 {
		y := 8 + plotH*hi/(hi-lo)
		fmt.Fprintf(&b, `<line x1="%g" x2="%g" y1="%.1f" y2="%.1f" stroke="#bbb" stroke-dasharray="2 2"/>`, left, left+plotW, y, y)
	}
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="#c0392b" stroke-width="2"/>`, strings.Join(pts, " "))
	fmt.Fprintf(&b, `<text x="2" y="12" fill="#c0392b">%g°</text><text x="2" y="%g" fill="#c0392b">%g°</text>`, hi, 8+plotH, lo)
	fmt.Fprintf(&b, `<text x="%g" y="12" fill="#3d85c6">%g</text><text x="%g" y="%g" fill="#3d85c6">mm</text>`, left+plotW+3, maxRain, left+plotW+3, 8+plotH)
	for m := 0; m < 12; m += 3 {
		fmt.Fprintf(&b, `<text x="%.1f" y="%g" text-anchor="middle">%d</text>`, left+(float64(m)+0.5)*bw, h-3, m+1)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

const gazetteerCSS = `
body{font:15px/1.5 Georgia,'Times New Roman',serif;color:#222;background:#fbf8f1;margin:0}
main{max-width:820px;margin:0 auto;padding:32px 24px 64px}
h1{font-size:34px;margin:0 0 4px}h2{font-size:24px;margin:0}
.lede{color:#555;margin:0 0 16px}
.summary{columns:2;padding-left:18px}
nav ol{columns:3;padding-left:22px}
nav a{color:#7a3e12;text-decoration:none}
section{border-top:1px solid #d9cfbd;padding:22px 0;break-inside:avoid;page-break-inside:avoid}
.head{display:flex;align-items:center;gap:14px;margin-bottom:10px}
.head svg{border:1px solid #888;flex:none}
.body{display:flex;gap:20px;align-items:flex-start;flex-wrap:wrap}
dl{display:grid;grid-template-columns:150px 1fr;gap:4px 12px;margin:0;flex:1;min-width:300px}
dt{font-weight:bold;color:#5a4630}dd{margin:0}
.chart{font:10px sans-serif;fill:#555;flex:none;background:#fff;border:1px solid #e3dccd}
.faiths li{margin-bottom:4px}
h3{font-size:15px;margin:14px 0 4px;color:#5a4630}
.tides{margin:0;padding-left:20px}
.reigns{margin-top:12px}.reigns summary{cursor:pointer;font-weight:bold;color:#5a4630}
.reigns ol{margin:6px 0 0;padding-left:28px;font-size:14px;break-inside:auto}
@media print{body{background:#fff}main{padding:0}nav ol{columns:2}.reigns summary{list-style:none}}
`

// GazetteerHTML writes the book as one HTML page.
func GazetteerHTML(g Gazetteer) []byte {
	e := html.EscapeString
	var b strings.Builder
	fmt.Fprintf(&b, "<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>%s</title><style>%s</style></head><body><main>\n", e(g.Title), gazetteerCSS)
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"lede\">A gazetteer of the world of seed <i>%s</i>.</p>\n", e(g.Title), e(g.Seed))
	if len(g.Summary) > 0 {
		b.WriteString("<ul class=\"summary\">")
		for _, line := range g.Summary {
			fmt.Fprintf(&b, "<li>%s</li>", e(line))
		}
		b.WriteString("</ul>\n")
	}
	b.WriteString("<nav><h2>Countries</h2><ol>")
	for k, c := range g.Countries {
		fmt.Fprintf(&b, `<li><a href="#%s">%s</a></li>`, anchor(k), e(c.Name))
	}
	b.WriteString("</ol></nav>\n")
	for k, c := range g.Countries {
		fmt.Fprintf(&b, `<section id="%s"><div class="head">`, anchor(k))
		// The flag is drawn by the server's own heraldry: trusted markup.
		b.WriteString(c.FlagSVG)
		fmt.Fprintf(&b, "<h2>%s</h2></div><div class=\"body\"><dl>", e(c.Name))
		for _, f := range c.facts() {
			fmt.Fprintf(&b, "<dt>%s</dt><dd>%s</dd>", e(f[0]), e(f[1]))
		}
		b.WriteString("</dl>")
		if c.Climate != nil {
			b.WriteString(climateSVG(c.Climate))
		}
		b.WriteString("</div>")
		if len(c.Tides) > 0 {
			b.WriteString("<h3>Tides at its harbours</h3><ul class=\"tides\">")
			for _, line := range c.Tides {
				if name, rest := splitLine(line); name != "" {
					fmt.Fprintf(&b, "<li><b>%s</b>: %s</li>", e(name), e(rest))
				} else {
					fmt.Fprintf(&b, "<li>%s</li>", e(line))
				}
			}
			b.WriteString("</ul>")
		}
		if len(c.Reigns) > 0 {
			// The whole list is long: folded away on screen, open on paper.
			fmt.Fprintf(&b, "<details class=\"reigns\"><summary>Its rulers (%d)</summary><ol>", len(c.Reigns))
			for _, line := range c.Reigns {
				fmt.Fprintf(&b, "<li>%s</li>", e(line))
			}
			b.WriteString("</ol></details>")
		}
		b.WriteString("</section>\n")
	}
	if len(g.Faiths) > 0 {
		b.WriteString("<section><h2>Faiths</h2><ul class=\"faiths\">")
		for _, f := range g.Faiths {
			fmt.Fprintf(&b, "<li><b>%s</b>: %s</li>", e(f.Name), e(faithLine(f)))
		}
		b.WriteString("</ul></section>\n")
	}
	for _, s := range g.Sections {
		fmt.Fprintf(&b, "<section><h2>%s</h2>", e(s.Title))
		if s.Intro != "" {
			fmt.Fprintf(&b, "<p class=\"lede\">%s</p>", e(s.Intro))
		}
		b.WriteString("<ul class=\"faiths\">")
		for _, line := range s.Lines {
			if name, rest := splitLine(line); name != "" {
				fmt.Fprintf(&b, "<li><b>%s</b>: %s</li>", e(name), e(rest))
			} else {
				fmt.Fprintf(&b, "<li>%s</li>", e(line))
			}
		}
		b.WriteString("</ul></section>\n")
	}
	// The folded reign lists open for the printer.
	b.WriteString("</main><script>addEventListener('beforeprint',function(){document.querySelectorAll('details').forEach(function(d){d.open=true})})</script></body></html>\n")
	return []byte(b.String())
}
