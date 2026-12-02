package core

// World map geometry. The Natural Earth shapes (via the world-atlas package, public domain) are shipped as a
// TopoJSON file; this file decodes it, projects it with the Natural Earth projection and returns SVG path
// strings, so the page needs no mapping library.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

//go:embed worlddata/countries-110m.json
var worldTopoJSON []byte

// Map drawing size (the legend is drawn below it by the page).
const (
	MapWidth  = 960.0
	MapHeight = 480.0
)

// MapShape is one country outline.
type MapShape struct {
	ISO3 string `json:"iso3"` // "" for shapes without a code (e.g. Kosovo): drawn as "no data"
	Name string `json:"name"`
	D    string `json:"d"`
}

// WorldMap is the projected map: the sphere outline plus every country (Antarctica left out).
type WorldMap struct {
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Ocean     string     `json:"ocean"`
	Countries []MapShape `json:"countries"`
}

type topology struct {
	Transform struct {
		Scale     [2]float64 `json:"scale"`
		Translate [2]float64 `json:"translate"`
	} `json:"transform"`
	Arcs    [][][2]float64 `json:"arcs"`
	Objects struct {
		Countries struct {
			Geometries []struct {
				Type       string          `json:"type"`
				ID         json.RawMessage `json:"id"`
				Arcs       json.RawMessage `json:"arcs"`
				Properties struct {
					Name string `json:"name"`
				} `json:"properties"`
			} `json:"geometries"`
		} `json:"countries"`
	} `json:"objects"`
}

// naturalEarth1 projects longitude/latitude (radians) with the Natural Earth projection (same formula as d3-geo).
func naturalEarth1(lambda, phi float64) (x, y float64) {
	p2 := phi * phi
	p4 := p2 * p2
	x = lambda * (0.8707 - 0.131979*p2 + p4*(-0.013791+p4*(0.003971*p2-0.001529*p4)))
	y = phi * (1.007226 + p2*(0.015085+p4*(-0.044475+0.028874*p2-0.005916*p4)))
	return
}

type projector struct{ k, tx, ty float64 }

func (p projector) project(lonDeg, latDeg float64) (float64, float64) {
	x, y := naturalEarth1(lonDeg*math.Pi/180, latDeg*math.Pi/180)
	return p.tx + p.k*x, p.ty - p.k*y
}

// sphereOutline lists the points of the sphere's edge (meridians at +-180 degrees), one degree apart.
func sphereOutline() [][2]float64 {
	var pts [][2]float64
	for lat := -90.0; lat <= 90; lat++ {
		pts = append(pts, [2]float64{180, lat})
	}
	for lat := 90.0; lat >= -90; lat-- {
		pts = append(pts, [2]float64{-180, lat})
	}
	return pts
}

// fitSphere scales and centres the projected sphere inside [4,4]..[W-4,H-4], like d3's fitExtent.
func fitSphere() projector {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, pt := range sphereOutline() {
		x, y := naturalEarth1(pt[0]*math.Pi/180, pt[1]*math.Pi/180)
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, -y), math.Max(maxY, -y) // pixel y points down
	}
	x0, y0, x1, y1 := 4.0, 4.0, MapWidth-4, MapHeight-4
	k := math.Min((x1-x0)/(maxX-minX), (y1-y0)/(maxY-minY))
	return projector{k: k, tx: (x0+x1)/2 - k*(minX+maxX)/2, ty: (y0+y1)/2 - k*(minY+maxY)/2}
}

// ringPath turns lon/lat points into an SVG sub-path. Long segments are subdivided so straight lines in
// longitude/latitude bend with the projection; a jump of more than 180 degrees of longitude (a shape that
// crosses the date line) starts a new sub-path instead of drawing a line across the map.
func ringPath(b *strings.Builder, pts [][2]float64, p projector) {
	var prev [2]float64
	emit := func(lon, lat float64, cmd string) {
		x, y := p.project(lon, lat)
		b.WriteString(cmd)
		b.WriteString(strconv.FormatFloat(x, 'f', 1, 64))
		b.WriteByte(',')
		b.WriteString(strconv.FormatFloat(y, 'f', 1, 64))
	}
	for i, pt := range pts {
		if i == 0 {
			emit(pt[0], pt[1], "M")
			prev = pt
			continue
		}
		if math.Abs(pt[0]-prev[0]) > 180 {
			emit(pt[0], pt[1], "M")
			prev = pt
			continue
		}
		steps := int(math.Ceil(math.Max(math.Abs(pt[0]-prev[0]), math.Abs(pt[1]-prev[1])) / 2))
		for s := 1; s < steps; s++ {
			f := float64(s) / float64(steps)
			emit(prev[0]+(pt[0]-prev[0])*f, prev[1]+(pt[1]-prev[1])*f, "L")
		}
		emit(pt[0], pt[1], "L")
		prev = pt
	}
	b.WriteString("Z")
}

var (
	worldOnce sync.Once
	worldMap  *WorldMap
	worldErr  error
)

// World returns the projected map (computed once).
func World() (*WorldMap, error) {
	worldOnce.Do(func() { worldMap, worldErr = buildWorld() })
	return worldMap, worldErr
}

func buildWorld() (*WorldMap, error) {
	var topo topology
	if err := json.Unmarshal(worldTopoJSON, &topo); err != nil {
		return nil, fmt.Errorf("world map data: %w", err)
	}
	// Decode the delta-encoded, quantised arcs into lon/lat.
	arcs := make([][][2]float64, len(topo.Arcs))
	for i, arc := range topo.Arcs {
		var x, y float64
		pts := make([][2]float64, len(arc))
		for j, d := range arc {
			x += d[0]
			y += d[1]
			pts[j] = [2]float64{x*topo.Transform.Scale[0] + topo.Transform.Translate[0], y*topo.Transform.Scale[1] + topo.Transform.Translate[1]}
		}
		arcs[i] = pts
	}
	ring := func(idx []int) [][2]float64 {
		var pts [][2]float64
		for _, a := range idx {
			var seg [][2]float64
			if a >= 0 {
				seg = arcs[a]
			} else {
				src := arcs[^a]
				seg = make([][2]float64, len(src))
				for i := range src {
					seg[i] = src[len(src)-1-i]
				}
			}
			if len(pts) > 0 {
				pts = pts[:len(pts)-1] // arcs share their end points
			}
			pts = append(pts, seg...)
		}
		return pts
	}
	proj := fitSphere()
	m := &WorldMap{Width: MapWidth, Height: MapHeight}
	var ocean strings.Builder
	for i, pt := range sphereOutline() { // the sphere's edge is one closed outline; no date-line break here
		x, y := proj.project(pt[0], pt[1])
		if i == 0 {
			ocean.WriteString("M")
		} else {
			ocean.WriteString("L")
		}
		ocean.WriteString(strconv.FormatFloat(x, 'f', 1, 64) + "," + strconv.FormatFloat(y, 'f', 1, 64))
	}
	ocean.WriteString("Z")
	m.Ocean = ocean.String()

	for _, g := range topo.Objects.Countries.Geometries {
		id := strings.Trim(string(g.ID), `"`)
		if id == "010" { // Antarctica has no isolates and wastes map space
			continue
		}
		var polys [][][]int
		switch g.Type {
		case "Polygon":
			var rings [][]int
			if err := json.Unmarshal(g.Arcs, &rings); err != nil {
				return nil, err
			}
			polys = [][][]int{rings}
		case "MultiPolygon":
			if err := json.Unmarshal(g.Arcs, &polys); err != nil {
				return nil, err
			}
		default:
			continue
		}
		var b strings.Builder
		for _, rings := range polys {
			for _, r := range rings {
				ringPath(&b, ring(r), proj)
			}
		}
		if b.Len() == 0 {
			continue
		}
		m.Countries = append(m.Countries, MapShape{ISO3: NumericToISO3[id], Name: g.Properties.Name, D: b.String()})
	}
	return m, nil
}

// DrawnCountries is the set of ISO3 codes that have a shape on the map.
func DrawnCountries() map[string]bool {
	out := map[string]bool{}
	if m, err := World(); err == nil {
		for _, c := range m.Countries {
			if c.ISO3 != "" {
				out[c.ISO3] = true
			}
		}
	}
	return out
}
