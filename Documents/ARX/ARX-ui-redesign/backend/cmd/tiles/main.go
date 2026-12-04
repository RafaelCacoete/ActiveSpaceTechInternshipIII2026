// Command tiles fills the map cache (backend/tiles) for one site, so the map
// panel works there with no internet.
//
// It fetches every tile within -radius km of -lat/-lon at each zoom in -zoom,
// skipping the ones already cached, one at a time. OSM's tile usage policy
// forbids bulk downloading, so it refuses more than -max tiles: one launch
// site, not a country.
//
//	go run ./cmd/tiles -lat 39.6 -lon -8.4                # 2 km, zooms 10-17
//	go run ./cmd/tiles -lat 39.6 -lon -8.4 -radius 5 -zoom 12-16
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"time"

	"missioncontrol/backend/tiles"
)

func main() {
	lat := flag.Float64("lat", math.NaN(), "site latitude, degrees")
	lon := flag.Float64("lon", math.NaN(), "site longitude, degrees")
	radius := flag.Float64("radius", 2, "km around the site")
	zooms := flag.String("zoom", "10-17", "zoom range, min-max")
	max := flag.Int("max", 2000, "refuse to fetch more tiles than this")
	flag.Parse()

	if math.IsNaN(*lat) || math.IsNaN(*lon) {
		log.Fatal("-lat and -lon are required")
	}
	var zmin, zmax int
	if _, err := fmt.Sscanf(*zooms, "%d-%d", &zmin, &zmax); err != nil || zmin < 0 || zmax > tiles.MaxZoom || zmin > zmax {
		log.Fatalf("-zoom %q: want min-max within 0-%d", *zooms, tiles.MaxZoom)
	}

	// A bounding box around the site, in degrees.
	dLat := *radius / 111.32
	dLon := *radius / (111.32 * math.Cos(*lat*math.Pi/180))

	var todo []tiles.Tile
	total := 0
	for z := zmin; z <= zmax; z++ {
		x0, y0 := tileOf(*lat+dLat, *lon-dLon, z)
		x1, y1 := tileOf(*lat-dLat, *lon+dLon, z)
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				total++
				if t := (tiles.Tile{Z: z, X: x, Y: y}); !tiles.Cached(t) {
					todo = append(todo, t)
				}
			}
		}
	}
	log.Printf("%d tiles in the area, %d already in %s, %d to fetch", total, total-len(todo), tiles.Dir, len(todo))
	if len(todo) > *max {
		log.Fatalf("that is more than -max %d; shrink -radius or -zoom", *max)
	}

	failed := 0
	for i, t := range todo {
		if err := tiles.Fetch(context.Background(), t); err != nil {
			log.Printf("%v", err)
			failed++
		}
		if (i+1)%100 == 0 {
			log.Printf("%d/%d", i+1, len(todo))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if failed > 0 {
		log.Fatalf("%d of %d tiles failed; run it again to retry them", failed, len(todo))
	}
	log.Printf("done")
}

// tileOf is the web-mercator tile containing lat/lon at zoom z.
func tileOf(lat, lon float64, z int) (int, int) {
	n := float64(int(1) << z)
	r := lat * math.Pi / 180
	x := int((lon + 180) / 360 * n)
	y := int((1 - math.Log(math.Tan(r)+1/math.Cos(r))/math.Pi) / 2 * n)
	clamp := func(v int) int { return min(max(v, 0), int(n)-1) }
	return clamp(x), clamp(y)
}
