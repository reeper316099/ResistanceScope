package core

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestWorldMapBuilds(t *testing.T) {
	m, err := World()
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Countries) < 170 || m.Ocean == "" || m.Width != 960 || m.Height != 480 {
		t.Fatalf("%d countries", len(m.Countries))
	}
	byISO := map[string]MapShape{}
	size := len(m.Ocean)
	for _, c := range m.Countries {
		if c.D == "" || !strings.HasPrefix(c.D, "M") || !strings.HasSuffix(c.D, "Z") {
			t.Errorf("%s: bad path start/end", c.Name)
		}
		byISO[c.ISO3] = c
		size += len(c.D)
	}
	for _, iso := range []string{"USA", "GBR", "DEU", "FJI", "RUS", "BRA", "AUS", "CHN"} {
		if byISO[iso].D == "" {
			t.Errorf("%s missing from the map", iso)
		}
	}
	if _, ok := byISO["ATA"]; ok {
		t.Error("Antarctica should be left out")
	}
	if size > 400_000 {
		t.Errorf("map path data is %d bytes; keep the JSON small", size)
	}
	// Every code the country table maps (except Antarctica) must have a shape, or its data could never be drawn.
	drawn := DrawnCountries()
	for _, iso := range NumericToISO3 {
		if iso != "ATA" && !drawn[iso] {
			t.Errorf("%s has a name but no shape", iso)
		}
	}
}

// Every coordinate must land inside the drawing area and be a real number (no NaN, no runaway lines).
func TestWorldMapCoordinatesStayInsideTheFrame(t *testing.T) {
	m, _ := World()
	num := regexp.MustCompile(`-?\d+\.\d`)
	check := func(name, d string) {
		vals := num.FindAllString(d, -1)
		if len(vals)%2 != 0 || len(vals) < 6 {
			t.Errorf("%s: odd coordinate count %d", name, len(vals))
		}
		for i, s := range vals {
			v, _ := strconv.ParseFloat(s, 64)
			limit := m.Width
			if i%2 == 1 {
				limit = m.Height
			}
			if v < -1 || v > limit+1 {
				t.Errorf("%s: coordinate %v outside 0..%v", name, v, limit)
				return
			}
		}
		if strings.Contains(d, "NaN") || strings.Contains(d, "Inf") {
			t.Errorf("%s: NaN in path", name)
		}
	}
	check("ocean", m.Ocean)
	for _, c := range m.Countries {
		check(c.Name, c.D)
	}
}

func TestProjectionLandmarks(t *testing.T) {
	p := fitSphere()
	// The map centre is (0,0) in lon/lat, and the equator is a horizontal line through the middle.
	x, y := p.project(0, 0)
	if x < 479 || x > 481 || y < 239 || y > 241 {
		t.Errorf("(0,0) projects to %.1f,%.1f", x, y)
	}
	xe, _ := p.project(180, 0)
	xw, _ := p.project(-180, 0)
	if xe <= x || xw >= x || xe-x-(x-xw) > 0.001 {
		t.Error("east/west should be symmetric")
	}
	_, yn := p.project(0, 60)
	_, ys := p.project(0, -60)
	if yn >= y || ys <= y {
		t.Error("north must be above the equator")
	}
}
