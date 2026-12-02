package biomes

import "testing"

// Real places, from their climate normals, must land in the biome that grows
// there. Temperatures in °C, precipitation in mm per half-year.
func TestEarthPlacesGetTheirBiome(t *testing.T) {
	table, err := ParseTable(builtin)
	if err != nil {
		t.Fatal(err)
	}
	name := map[uint8]string{}
	for _, d := range table.Defs() {
		name[uint8(d.ID)] = d.Name
	}
	places := []struct {
		place string
		s     site
		want  string
	}{
		{"Yakutsk", site{height: 100, tWarm: 19.9, tCold: -37, tSummer: 10, tWinter: -27.5, pSummer: 170, pWinter: 70}, "Boreal forest"},
		{"Fairbanks", site{height: 130, tWarm: 17.2, tCold: -22, tSummer: 10.5, tWinter: -15.5, pSummer: 190, pWinter: 100}, "Boreal forest"},
		{"Arkhangelsk", site{height: 10, tWarm: 16.3, tCold: -12.5, tSummer: 10, tWinter: -7, pSummer: 350, pWinter: 260}, "Boreal forest"},
		{"Reykjavik", site{height: 20, tWarm: 11.6, tCold: 0.1, tSummer: 9.2, tWinter: 1.5, pSummer: 350, pWinter: 530}, "Boreal forest"},
		// Cold winters with a long warm summer are not taiga.
		{"Moscow", site{height: 150, tWarm: 19.7, tCold: -6.2, tSummer: 14.4, tWinter: -1.8, pSummer: 420, pWinter: 290}, "Temperate forest"},
		{"Chicago", site{height: 180, tWarm: 24.3, tCold: -4, tSummer: 18.9, tWinter: 2, pSummer: 560, pWinter: 400}, "Temperate forest"},
		{"Minneapolis", site{height: 250, tWarm: 23.5, tCold: -9, tSummer: 17.5, tWinter: -1.5, pSummer: 520, pWinter: 280}, "Temperate forest"},
		{"London", site{height: 20, tWarm: 19, tCold: 5.5, tSummer: 15.5, tWinter: 7.5, pSummer: 300, pWinter: 320}, "Temperate forest"},
		{"Regina", site{height: 580, tWarm: 19, tCold: -15, tSummer: 13.5, tWinter: -7.5, pSummer: 280, pWinter: 110}, "Temperate grassland"},
		{"Astrakhan", site{height: 0, tWarm: 25.5, tCold: -4.5, tSummer: 19.5, tWinter: 1.5, pSummer: 120, pWinter: 110}, "Steppe"},
		{"Kyzylorda", site{height: 130, tWarm: 28, tCold: -8, tSummer: 21, tWinter: -0.5, pSummer: 50, pWinter: 100}, "Cold desert"},
		{"Cairo", site{height: 20, tWarm: 29, tCold: 14, tSummer: 26.5, tWinter: 17.5, pSummer: 3, pWinter: 22}, "Hot desert"},
		{"Perth", site{height: 20, tWarm: 25, tCold: 13, tSummer: 22, tWinter: 15, pSummer: 110, pWinter: 620}, "Mediterranean shrubland"},
		{"Hokitika", site{height: 40, tWarm: 15.5, tCold: 7.5, tSummer: 14, tWinter: 9.5, pSummer: 1400, pWinter: 1450}, "Temperate rainforest"},
		{"Manaus", site{height: 60, tWarm: 28, tCold: 26.5, tSummer: 27.7, tWinter: 26.8, pSummer: 700, pWinter: 1600}, "Tropical rainforest"},
		{"Mumbai", site{height: 10, tWarm: 30, tCold: 24, tSummer: 28.5, tWinter: 26, pSummer: 2330, pWinter: 70}, "Tropical seasonal forest"},
		{"Bamako", site{height: 350, tWarm: 32, tCold: 25, tSummer: 29, tWinter: 27, pSummer: 940, pWinter: 50}, "Savanna"},
		{"Khatanga", site{height: 30, tWarm: 12.5, tCold: -32, tSummer: 1.5, tWinter: -26, pSummer: 180, pWinter: 100}, "Tundra"},
		{"Utqiagvik", site{height: 10, tWarm: 4.9, tCold: -26, tSummer: -1, tWinter: -21.5, pSummer: 75, pWinter: 40}, "Tundra"},
		{"Nagqu", site{height: 4500, tWarm: 9.5, tCold: -12, tSummer: 5.6, tWinter: -7.5, pSummer: 390, pWinter: 40}, "Alpine"},
		{"central Greenland", site{height: 3200, tWarm: -12, tCold: -42, tSummer: -18, tWinter: -38, pSummer: 60, pWinter: 80, ice: 3000}, "Ice sheet"},
		{"central Arctic Ocean", site{ocean: true, height: -4000, tWarm: 0, tCold: -32, tSummer: -6, tWinter: -28, pSummer: 90, pWinter: 70}, "Perennial sea ice"},
		{"Sea of Okhotsk", site{ocean: true, height: -800, tWarm: 12, tCold: -15, tSummer: 7, tWinter: -9, pSummer: 400, pWinter: 300}, "Seasonal sea ice"},
	}
	for _, p := range places {
		v := p.s.cell()
		if got := name[table.classify(&v)]; got != p.want {
			t.Errorf("%s: %s, want %s", p.place, got, p.want)
		}
	}
}
