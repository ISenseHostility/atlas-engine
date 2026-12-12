package sky_test

import (
	"encoding/xml"
	"math"
	"strings"
	"testing"

	"planet/internal/sky"
	"planet/internal/stages/stagetest"
	"planet/internal/world"
)

func build(t *testing.T) (*sky.Sky, *world.Countries, world.Calendar) {
	t.Helper()
	p := stagetest.Small()
	out := stagetest.Run(t, p, "countries")
	co := out["countries"].(*world.Countries)
	cal := world.Calendar{DayHours: 24, YearDays: 365, Moons: []world.Moon{{Days: 29.5, Size: 1}}}
	return sky.Build(p.MasterSeed(), p.AxialTilt, co), co, cal
}

func TestEveryPeopleNamesItsSky(t *testing.T) {
	s, co, _ := build(t)
	if len(s.Stars) < 500 {
		t.Fatalf("%d stars", len(s.Stars))
	}
	bright := 0
	for i, st := range s.Stars {
		if st.ID != i || st.RA < 0 || st.RA >= 360.005 || st.Dec < -90 || st.Dec > 90 || st.Mag < -1.3 || st.Mag > 4.61 || !strings.HasPrefix(st.Hue, "#") {
			t.Fatalf("star %d is %+v", i, st)
		}
		if i > 0 && st.Mag < s.Stars[i-1].Mag {
			t.Fatal("the stars are not listed the brightest first")
		}
		if st.Mag < 2 {
			bright++
		}
	}
	if bright < 15 || bright > 120 {
		t.Errorf("%d stars brighter than 2", bright)
	}
	if len(s.Lore) != len(co.Cultures) {
		t.Fatalf("%d skies for %d cultures", len(s.Lore), len(co.Cultures))
	}
	roads, poles := 0, 0
	byFamily := map[int]sky.Lore{}
	for _, l := range s.Lore {
		if len(l.Figures) < 6 || l.Band == "" || l.BandMeaning == "" || l.People == "" {
			t.Fatalf("the %s see %d figures and call the band %q", l.People, len(l.Figures), l.Band)
		}
		names := map[string]bool{}
		used := map[int]bool{}
		for _, f := range l.Figures {
			if f.Name == "" || !strings.HasPrefix(f.Meaning, "the ") || names[f.Name] || len(f.Stars) < 3 || len(f.Lines) < len(f.Stars)-1 {
				t.Fatalf("%s: figure %+v", l.People, f)
			}
			names[f.Name] = true
			in := map[int]bool{}
			for _, i := range f.Stars {
				if i < 0 || i >= len(s.Stars) || used[i] {
					t.Fatalf("%s: %s takes star %d, which is another figure's or none", l.People, f.Name, i)
				}
				used[i], in[i] = true, true
			}
			for _, ln := range f.Lines {
				if !in[ln[0]] || !in[ln[1]] || ln[0] == ln[1] {
					t.Fatalf("%s: %s joins %v", l.People, f.Name, ln)
				}
			}
			if f.Road {
				roads++
			}
		}
		if l.Pole != nil {
			poles++
			if st := s.Stars[l.Pole.Star]; 90-math.Abs(st.Dec) > 14.01 || l.Pole.Name == "" {
				t.Errorf("the %s steer by a star at %v°", l.People, st.Dec)
			}
		}
		for _, n := range l.Bright {
			if n.Name == "" || names[n.Name] || s.Stars[n.Star].Mag > 1.6 {
				t.Errorf("%s: bright star %+v", l.People, n)
			}
			names[n.Name] = true
		}
		// One family sees the same figures, each people in its own words.
		if kin, ok := byFamily[l.Family]; ok {
			if len(kin.Figures) > 0 && len(l.Figures) > 0 && kin.Figures[0].Meaning != l.Figures[0].Meaning && len(kin.Figures) == len(l.Figures) {
				t.Errorf("the %s and the %s are kin and see other figures", kin.People, l.People)
			}
		} else {
			byFamily[l.Family] = l
		}
		if s.Of(l.Culture) == nil {
			t.Error("a sky that is not found again")
		}
	}
	if roads == 0 {
		t.Error("no figure on the star's road")
	}
	if len(byFamily) > 1 {
		var two []sky.Lore
		for _, l := range byFamily {
			two = append(two, l)
		}
		if len(two[0].Figures) == len(two[1].Figures) && two[0].Figures[0].Stars[0] == two[1].Figures[0].Stars[0] && two[0].Figures[0].Meaning == two[1].Figures[0].Meaning {
			t.Error("two families see the same sky")
		}
	}
	t.Logf("%d stars, %d bright; %d peoples, %d of them with a star to steer by", len(s.Stars), bright, len(s.Lore), poles)
	if s.Of(0) != nil {
		t.Error("a sky for no one")
	}
}

func TestTheChartShowsTheSkyOfAnHour(t *testing.T) {
	s, co, cal := build(t)
	c := co.Cultures[0]
	night := sky.ChartOptions{Place: "Velm & Co", LatDeg: 40, Day: 100, Time: 0, Culture: c.ID, Calendar: cal}
	svg := string(s.Chart(night))
	if err := xml.Unmarshal([]byte(svg), new(any)); err != nil {
		t.Fatalf("the chart is not XML: %v", err)
	}
	for _, want := range []string{"The sky over Velm &amp; Co", "Day 101 of the year, 00:00", "as the " + c.Name + " name it", ">N<", ">E<"} {
		if !strings.Contains(svg, want) {
			t.Errorf("the chart lacks %q", want)
		}
	}
	read := s.Read(night)
	if read.StarUp || read.Twilight || len(read.Up) == 0 {
		t.Errorf("at midnight: %+v", read)
	}
	if strings.Count(svg, "<circle") < 150 {
		t.Errorf("%d stars drawn at midnight", strings.Count(svg, "<circle"))
	}
	for _, name := range read.Up {
		if !strings.Contains(svg, ">"+name+"<") {
			t.Errorf("%s is up and not named", name)
		}
	}
	// By day the star is up and no star is drawn; the same hour draws the same.
	day := night
	day.Time = 0.5
	noon := string(s.Chart(day))
	if !s.Read(day).StarUp || !strings.Contains(noon, "The star is up") || strings.Count(noon, "<circle") > 8 {
		t.Errorf("at noon: %+v, %d circles", s.Read(day), strings.Count(noon, "<circle"))
	}
	if string(s.Chart(night)) != svg {
		t.Error("the same hour is drawn otherwise the second time")
	}
	// Half a year on, other stars are up at midnight.
	later := night
	later.Day += cal.YearDays / 2
	if string(s.Chart(later)) == svg {
		t.Error("the sky does not turn with the year")
	}
	// A full moon is up at midnight and a new one is not.
	full := night
	full.Day = (0.5 - 0.12) * cal.Moons[0].Days
	if got := s.Read(full).Moons; len(got) != 1 || got[0] != "The moon, full" {
		t.Errorf("a full moon at midnight: %v", got)
	}
	full.Day = (1 - 0.12) * cal.Moons[0].Days
	if got := s.Read(full).Moons; len(got) != 0 {
		t.Errorf("a new moon at midnight: %v", got)
	}
	// From the pole, the star steered by stands high; no culture, no names.
	bare := night
	bare.Culture = 0
	if strings.Contains(string(s.Chart(bare)), "name it") {
		t.Error("a chart for no one is named")
	}
	// On the days the star stands in a figure, the chart says so.
	said := false
	for d := 0.0; d < cal.YearDays; d += 5 {
		o := night
		o.Day = d
		if in := s.Read(o).StarIn; in != "" {
			said = true
			if !strings.Contains(string(s.Chart(o)), "The star stands in "+in) {
				t.Errorf("day %v: the chart does not say the star stands in %s", d, in)
			}
			break
		}
	}
	if !said {
		t.Error("the star never stands in a figure")
	}
}
