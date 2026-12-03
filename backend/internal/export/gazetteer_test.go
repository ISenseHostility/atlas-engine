package export

import (
	"strings"
	"testing"
)

func TestGazetteerWritesBothForms(t *testing.T) {
	g := Gazetteer{
		Title: "Terra", Seed: "terra", Summary: []string{"2 countries"},
		Countries: []GazCountry{{
			Name: "Monora <b>", Capital: "Ast", FlagSVG: `<svg id="flag"></svg>`, Population: 1234567, CapitalPopulation: 45000,
			AreaKm2: 1.5e6, Neighbours: []string{"Kel", "Ur", "Va"}, Exports: []string{"grain (12% of the world's)"},
			Climate: &GazClimate{Temp: [12]float64{-5, 0, 5, 10, 15, 20, 22, 20, 15, 10, 5, 0}, Rain: [12]float64{50, 60, 70, 80, 90, 100, 90, 80, 70, 60, 50, 40}, TempMean: 9.4, RainYear: 840, Code: "Cfb", Zone: "Oceanic"},
		}},
		Faiths: []GazFaith{{Name: "The Way", YearsAgo: 1200, People: 2e6}, {Name: "Free Way", From: "The Way", YearsAgo: 0, People: 5e5}},
	}
	page := string(GazetteerHTML(g))
	for _, want := range []string{"<!DOCTYPE html>", `<svg id="flag"></svg>`, "Monora &lt;b&gt;", "1.2 million", "Kel, Ur and Va", "Oceanic (Cfb)", "1.5 million km²", `class="chart"`, "broke away from The Way in the present era", "founded 1,200 years ago"} {
		if !strings.Contains(page, want) {
			t.Errorf("the HTML lacks %q", want)
		}
	}
	md := string(GazetteerMarkdown(g))
	for _, want := range []string{"# Terra", "## Monora <b>", "- **Exports:** grain (12% of the world's)", "| °C | -5 | 0 |", "## Faiths"} {
		if !strings.Contains(md, want) {
			t.Errorf("the Markdown lacks %q", want)
		}
	}
	if People(950) != "950" || People(45000) != "45,000" || People(2.5e9) != "2.5 billion" || Whole(4210.4) != "4,210" {
		t.Fatal("numbers")
	}
}
