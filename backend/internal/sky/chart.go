package sky

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"planet/internal/world"
)

// ChartOptions say whose sky a chart shows, and when.
type ChartOptions struct {
	// Place is what the chart is headed with: the town's name.
	Place string
	// LatDeg is how far north of the equator the place lies.
	LatDeg float64
	// Day is the day, counted from a spring equinox of the north: day 0 is
	// that equinox, and the days run on through the years. Time is the hour
	// there by the star, as a share of the day: 0 midnight, 0.5 noon.
	Day  float64
	Time float64
	// Culture is the people whose figures and names are drawn; 0 or one
	// the world has not draws the stars alone.
	Culture int
	// Calendar is the world's: the length of its year and its moons. A
	// year of no days is taken for 360.
	Calendar world.Calendar
	// Size is the width of the picture in pixels; 0 for 760.
	Size int
}

// Where each moon is in its round on day 0, as a share of the round: the
// same the map's own moons keep.
var moonStart = []float64{0.12, 0.47, 0.81}

var moonNames = []string{"First moon", "Second moon", "Third moon"}

func frac(v float64) float64 { return v - math.Floor(v) }

func ff(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }

// Reading is a chart in words: what stands where at that hour.
type Reading struct {
	// StarUp says the world's own star is over the horizon, and Twilight
	// that it is under it by less than a hand's breadth: no stars are seen
	// by day, and only the bright ones in twilight.
	StarUp   bool `json:"starUp"`
	Twilight bool `json:"twilight"`
	// StarIn is the figure the star stands in that day, "" for none.
	StarIn string `json:"starIn"`
	// Up are the figures wholly or mostly over the horizon, and Moons a
	// line for each moon that is up: "First moon, waxing gibbous".
	Up    []string `json:"up"`
	Moons []string `json:"moons"`
	// PoleAltDeg is how high the star steered by stands, 0 with none.
	PoleAltDeg float64 `json:"poleAltDeg"`
}

// view is the sky over one place at one moment.
type view struct {
	lat      float64 // radians
	sidereal float64 // radians: what stands on the meridian
	tilt     float64 // degrees
}

// horizon is where a direction of the sky stands: how high, and how far
// round from north through east, in degrees.
func (v view) horizon(d vec) (alt, az float64) {
	ra := math.Atan2(d[1], d[0])
	dec := math.Asin(math.Max(-1, math.Min(1, d[2])))
	h := v.sidereal - ra
	sinAlt := math.Sin(v.lat)*math.Sin(dec) + math.Cos(v.lat)*math.Cos(dec)*math.Cos(h)
	alt = math.Asin(math.Max(-1, math.Min(1, sinAlt)))
	az = math.Atan2(-math.Cos(dec)*math.Sin(h), math.Sin(dec)*math.Cos(v.lat)-math.Cos(dec)*math.Sin(v.lat)*math.Cos(h))
	return alt / rad, math.Mod(az/rad+360, 360)
}

func phaseName(p float64) string {
	switch p = frac(p); {
	case p < 0.03 || p >= 0.97:
		return "new"
	case p < 0.22:
		return "waxing crescent"
	case p < 0.28:
		return "first quarter"
	case p < 0.47:
		return "waxing gibbous"
	case p < 0.53:
		return "full"
	case p < 0.72:
		return "waning gibbous"
	case p < 0.78:
		return "last quarter"
	}
	return "waning crescent"
}

func (s *Sky) viewOf(o ChartOptions) (v view, sunLon float64) {
	year := o.Calendar.YearDays
	if !(year > 0) {
		year = 360
	}
	sunLon = 360 * frac(o.Day/year)
	sun := onRoad(sunLon, s.TiltDeg)
	// The star stands on the meridian at noon; the sky has turned on from
	// there by the hour.
	return view{lat: o.LatDeg * rad, sidereal: math.Atan2(sun[1], sun[0]) + (o.Time-0.5)*2*math.Pi, tilt: s.TiltDeg}, sunLon
}

// starIn is the figure of a people's that the star stands in when it is
// lon degrees along its road: the nearest on the road, if it is near.
func starIn(l *Lore, lon float64) string {
	best, name := 20.0, ""
	if l == nil {
		return ""
	}
	for _, f := range l.Figures {
		if !f.Road {
			continue
		}
		if d := math.Abs(math.Mod(f.RoadLon-lon+540, 360) - 180); d < best {
			best, name = d, f.Name
		}
	}
	return name
}

// Read says in words what a chart shows.
func (s *Sky) Read(o ChartOptions) Reading {
	v, sunLon := s.viewOf(o)
	out := Reading{Up: []string{}, Moons: []string{}}
	alt, _ := v.horizon(onRoad(sunLon, s.TiltDeg))
	out.StarUp, out.Twilight = alt > 0, alt <= 0 && alt > -6
	l := s.Of(o.Culture)
	out.StarIn = starIn(l, sunLon)
	if l != nil {
		for _, f := range l.Figures {
			up := 0
			for _, i := range f.Stars {
				if a, _ := v.horizon(unit(s.Stars[i].RA, s.Stars[i].Dec)); a > 0 {
					up++
				}
			}
			if 2*up > len(f.Stars) {
				out.Up = append(out.Up, f.Name)
			}
		}
		if l.Pole != nil {
			p := s.Stars[l.Pole.Star]
			a, _ := v.horizon(unit(p.RA, p.Dec))
			out.PoleAltDeg = math.Round(a)
		}
	}
	for k, m := range o.Calendar.Moons {
		if k >= len(moonNames) || !(m.Days > 0) {
			break
		}
		phase := frac(o.Day/m.Days + moonStart[k])
		if a, _ := v.horizon(onRoad(sunLon+360*phase, s.TiltDeg)); a > 0 {
			name := moonNames[k]
			if len(o.Calendar.Moons) == 1 {
				name = "The moon"
			}
			out.Moons = append(out.Moons, name+", "+phaseName(phase))
		}
	}
	return out
}

// Chart draws the sky over a place at a moment as SVG: the whole sky in a
// round, the zenith in the middle and the horizon the rim, north at the
// top and east to the left, as it is seen lying on one's back.
func (s *Sky) Chart(o ChartOptions) []byte {
	size := float64(o.Size)
	if !(size > 0) {
		size = 760
	}
	const W, H = 760.0, 860.0
	cx, cy, R := W/2, 400.0, 340.0
	v, sunLon := s.viewOf(o)
	sunAlt, _ := v.horizon(onRoad(sunLon, s.TiltDeg))
	at := func(d vec) (x, y, alt float64) {
		alt, az := v.horizon(d)
		r := R * (90 - alt) / 90
		return cx - r*math.Sin(az*rad), cy - r*math.Cos(az*rad), alt
	}
	l := s.Of(o.Culture)
	read := s.Read(o)
	// How dark the sky is: by day no star is seen, in twilight the bright.
	sky, seenTo, dim := "#0a1030", faintest, 1.0
	switch {
	case sunAlt > 0:
		sky, seenTo, dim = "#5d8fc4", -9, 0.5
	case sunAlt > -6:
		sky, seenTo, dim = "#27406f", 2.2, 0.8
	case sunAlt > -12:
		sky, seenTo = "#141d47", 3.6
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g" width="%g" height="%g" font-family="Georgia, 'Times New Roman', serif">`+"\n", W, H, size, math.Round(size*H/W))
	fmt.Fprintf(&b, `<rect width="%g" height="%g" fill="#070b1c"/>`+"\n", W, H)
	fmt.Fprintf(&b, `<defs><clipPath id="sky"><circle cx="%g" cy="%g" r="%g"/></clipPath></defs>`+"\n", cx, cy, R)
	fmt.Fprintf(&b, `<circle cx="%g" cy="%g" r="%g" fill="%s"/>`+"\n", cx, cy, R, sky)
	b.WriteString(`<g clip-path="url(#sky)">` + "\n")
	// The road of the world's star, where it is over the horizon.
	b.WriteString(`<path fill="none" stroke="#e8c66a" stroke-opacity=".45" stroke-width="1" stroke-dasharray="2 5" d="`)
	pen := false
	for lon := 0.0; lon <= 360; lon += 3 {
		x, y, alt := at(onRoad(lon, s.TiltDeg))
		if alt < 0 {
			pen = false
			continue
		}
		if pen {
			fmt.Fprintf(&b, "L%s %s", ff(x), ff(y))
		} else {
			fmt.Fprintf(&b, "M%s %s", ff(x), ff(y))
		}
		pen = true
	}
	b.WriteString(`"/>` + "\n")
	// The figures of the people whose sky this is.
	if l != nil {
		b.WriteString(`<g stroke="#9fb2e8" stroke-opacity=".6" stroke-width="1">` + "\n")
		for _, f := range l.Figures {
			for _, ln := range f.Lines {
				x1, y1, a1 := at(unit(s.Stars[ln[0]].RA, s.Stars[ln[0]].Dec))
				x2, y2, a2 := at(unit(s.Stars[ln[1]].RA, s.Stars[ln[1]].Dec))
				if a1 > -3 && a2 > -3 {
					fmt.Fprintf(&b, `<line x1="%s" y1="%s" x2="%s" y2="%s"/>`, ff(x1), ff(y1), ff(x2), ff(y2))
				}
			}
		}
		b.WriteString("\n</g>\n")
	}
	// The stars.
	for _, st := range s.Stars {
		if st.Mag > seenTo {
			continue
		}
		x, y, alt := at(unit(st.RA, st.Dec))
		if alt <= 0 {
			continue
		}
		r := math.Max(0.55, 3.6-0.66*st.Mag)
		op := dim
		if st.Mag > 3.4 {
			op *= 0.7
		}
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" fill-opacity="%s"/>`, ff(x), ff(y), strconv.FormatFloat(math.Round(r*100)/100, 'f', -1, 64), st.Hue, strconv.FormatFloat(op, 'f', -1, 64))
	}
	b.WriteString("\n")
	// The moons, each on the star's road as far round from the star as its phase says.
	for k, m := range o.Calendar.Moons {
		if k >= len(moonNames) || !(m.Days > 0) {
			break
		}
		phase := frac(o.Day/m.Days + moonStart[k])
		x, y, alt := at(onRoad(sunLon+360*phase, s.TiltDeg))
		if alt <= 0 {
			continue
		}
		mr := 9 * math.Cbrt(math.Max(0.05, m.Size))
		mr = math.Max(5, math.Min(13, mr))
		fmt.Fprintf(&b, `<g transform="translate(%s %s)"><circle r="%s" fill="#1b2140" stroke="#cfd3df" stroke-opacity=".5" stroke-width=".6"/>`, ff(x), ff(y), ff(mr))
		// The lit part: half the round, and the line of the shadow across it.
		rx := mr * math.Abs(math.Cos(2*math.Pi*phase))
		// Drawn waxing, lit on the right, and turned over for a waning moon.
		// The shadow's line bulges toward the lit side on a crescent and
		// away from it on a gibbous moon.
		q, flip := phase, ""
		if phase > 0.5 {
			q, flip = 1-phase, ` transform="scale(-1 1)"`
		}
		sweep := 0
		if q > 0.25 {
			sweep = 1
		}
		// The waxing moon is lit on the side the star went down on: the west, to the right.
		fmt.Fprintf(&b, `<path%s fill="#ece8d6" d="M0 %s A%s %s 0 0 1 0 %s A%s %s 0 0 %d 0 %s"/></g>`+"\n", flip, ff(-mr), ff(mr), ff(mr), ff(mr), ff(rx), ff(mr), sweep, ff(-mr))
	}
	// The names, over everything else in the round.
	if l != nil && sunAlt <= 0 {
		b.WriteString(`<g fill="#d4dcf7" font-size="12" font-style="italic" text-anchor="middle" stroke="#0a1030" stroke-width="3" stroke-opacity=".7" paint-order="stroke">` + "\n")
		for _, f := range l.Figures {
			var sx, sy float64
			up := 0
			for _, i := range f.Stars {
				if x, y, alt := at(unit(s.Stars[i].RA, s.Stars[i].Dec)); alt > 0 {
					sx, sy, up = sx+x, sy+y, up+1
				}
			}
			if 2*up > len(f.Stars) {
				fmt.Fprintf(&b, `<text x="%s" y="%s">%s</text>`+"\n", ff(sx/float64(up)), ff(sy/float64(up)+16), html.EscapeString(f.Name))
			}
		}
		b.WriteString("</g>\n" + `<g fill="#f1e3b0" font-size="10" stroke="#0a1030" stroke-width="2.5" stroke-opacity=".7" paint-order="stroke">` + "\n")
		named := append([]Named(nil), l.Bright...)
		if l.Pole != nil {
			named = append(named, *l.Pole)
		}
		for _, n := range named {
			st := s.Stars[n.Star]
			if x, y, alt := at(unit(st.RA, st.Dec)); alt > 2 && st.Mag <= seenTo {
				fmt.Fprintf(&b, `<text x="%s" y="%s">%s</text>`+"\n", ff(x+6), ff(y-5), html.EscapeString(n.Name))
			}
		}
		b.WriteString("</g>\n")
	}
	b.WriteString("</g>\n")
	// The horizon and its four quarters.
	fmt.Fprintf(&b, `<circle cx="%g" cy="%g" r="%g" fill="none" stroke="#8f9bc4" stroke-width="1.5"/>`+"\n", cx, cy, R)
	b.WriteString(`<g fill="#c5cdea" font-size="16" text-anchor="middle">`)
	fmt.Fprintf(&b, `<text x="%g" y="%g">N</text><text x="%g" y="%g">S</text><text x="%g" y="%g">E</text><text x="%g" y="%g">W</text></g>`+"\n",
		cx, cy-R-9, cx, cy+R+21, cx-R-14, cy+5, cx+R+14, cy+5)
	// What it is a chart of.
	year := o.Calendar.YearDays
	if !(year > 0) {
		year = 360
	}
	hours := o.Calendar.DayHours
	if !(hours > 0) {
		hours = 24
	}
	minutes := int(math.Round(frac(o.Time)*hours*60)) % int(math.Round(hours*60))
	when := fmt.Sprintf("Day %d of the year, %02d:%02d", int(math.Floor(math.Mod(o.Day, year)))+1, minutes/60, minutes%60)
	title := "The sky"
	if o.Place != "" {
		title = "The sky over " + o.Place
	}
	fmt.Fprintf(&b, `<text x="%g" y="34" fill="#eef1fb" font-size="22" text-anchor="middle">%s</text>`+"\n", cx, html.EscapeString(title))
	sub := when
	if l != nil {
		sub += " · as the " + l.People + " name it"
	}
	fmt.Fprintf(&b, `<text x="%g" y="%g" fill="#b9c2e2" font-size="14" font-style="italic" text-anchor="middle">%s</text>`+"\n", cx, cy+R+52, html.EscapeString(sub))
	var notes []string
	switch {
	case read.StarUp:
		notes = append(notes, "The star is up: the stars are there, but none is seen")
	case read.Twilight:
		notes = append(notes, "Twilight: only the brightest stars are out")
	}
	if read.StarIn != "" {
		notes = append(notes, "The star stands in "+read.StarIn)
	}
	notes = append(notes, read.Moons...)
	if len(notes) > 0 {
		fmt.Fprintf(&b, `<text x="%g" y="%g" fill="#9aa5cc" font-size="13" text-anchor="middle">%s</text>`+"\n", cx, cy+R+76, html.EscapeString(strings.Join(notes, " · ")))
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}
