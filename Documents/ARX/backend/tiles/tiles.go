// Package tiles serves the map panel's OpenStreetMap tiles from a disk cache.
//
// ARX has to work at the launch site, where there is usually no internet. The
// page asks the backend for /api/tiles/{z}/{x}/{y}.png instead of
// tile.openstreetmap.org; the backend answers from Dir, and only on a miss
// fetches the tile from OSM and keeps it. A tile that is neither cached nor
// reachable is a 404, which Leaflet draws as a blank square: the position and
// the marker still show.
//
// Fill the cache before going out with cmd/tiles (make map-tiles), or just by
// looking at the area on the map while online.
package tiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Dir is where tiles live, relative to the backend's working directory like
// log/. ARX_TILES overrides it.
var Dir = func() string {
	if d := os.Getenv("ARX_TILES"); d != "" {
		return d
	}
	return "tiles"
}()

// MaxZoom is OSM's deepest standard zoom.
const MaxZoom = 19

// Upstream is the tile server; {z}/{x}/{y} are filled in by Fetch.
var Upstream = "https://tile.openstreetmap.org/%d/%d/%d.png"

// userAgent identifies ARX, which OSM's tile usage policy requires.
const userAgent = "ARX/1.0 (Porto Space Team ground station; +https://github.com/PortoSpaceTeamNI/ARX)"

var client = &http.Client{Timeout: 10 * time.Second}

// Tile is one map tile's address.
type Tile struct{ Z, X, Y int }

// Valid reports whether t exists in the web-mercator pyramid.
func (t Tile) Valid() bool {
	n := 1 << t.Z
	return t.Z >= 0 && t.Z <= MaxZoom && t.X >= 0 && t.X < n && t.Y >= 0 && t.Y < n
}

func (t Tile) path() string {
	return filepath.Join(Dir, strconv.Itoa(t.Z), strconv.Itoa(t.X), strconv.Itoa(t.Y)+".png")
}

// Cached reports whether t is on disk.
func Cached(t Tile) bool {
	_, err := os.Stat(t.path())
	return err == nil
}

// Fetch downloads t from Upstream into the cache. The file is written beside
// its final name and renamed, so a half-written tile is never served.
func Fetch(ctx context.Context, t Tile) error {
	if !t.Valid() {
		return fmt.Errorf("no such tile %d/%d/%d", t.Z, t.X, t.Y)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(Upstream, t.Z, t.X, t.Y), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tile %d/%d/%d: %s", t.Z, t.X, t.Y, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	p := t.path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tile-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Handler serves GET /api/tiles/{z}/{x}/{y}.png.
func Handler(w http.ResponseWriter, r *http.Request) {
	t, err := parse(r.PathValue("z"), r.PathValue("x"), r.PathValue("y"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !Cached(t) {
		if err := Fetch(r.Context(), t); err != nil {
			// Offline, most likely. Not worth a log line per tile.
			http.Error(w, "tile not cached and not reachable", http.StatusNotFound)
			return
		}
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	http.ServeFile(w, r, t.path())
}

func parse(zs, xs, ys string) (Tile, error) {
	ys, ok := strings.CutSuffix(ys, ".png")
	if !ok {
		return Tile{}, errors.New("tiles are .png")
	}
	z, ez := strconv.Atoi(zs)
	x, ex := strconv.Atoi(xs)
	y, ey := strconv.Atoi(ys)
	t := Tile{z, x, y}
	if ez != nil || ex != nil || ey != nil || !t.Valid() {
		return Tile{}, errors.New("no such tile")
	}
	return t, nil
}
