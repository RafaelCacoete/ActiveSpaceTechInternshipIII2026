package tiles

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func serve(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tiles/{z}/{x}/{y}", Handler)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// A miss is fetched once and then served from disk with the upstream gone,
// which is the whole point: the second request is the launch site.
func TestMissFetchesThenServesOffline(t *testing.T) {
	Dir = t.TempDir()
	hits := 0
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent: OSM refuses those")
		}
		w.Write([]byte("\x89PNG fake"))
	}))
	Upstream = up.URL + "/%d/%d/%d.png"

	if rec := serve(t, "/api/tiles/12/1950/1540.png"); rec.Code != 200 || rec.Body.String() != "\x89PNG fake" {
		t.Fatalf("first request: %d %q", rec.Code, rec.Body.String())
	}
	up.Close()
	if rec := serve(t, "/api/tiles/12/1950/1540.png"); rec.Code != 200 || rec.Body.String() != "\x89PNG fake" {
		t.Fatalf("offline request: %d %q", rec.Code, rec.Body.String())
	}
	if hits != 1 {
		t.Fatalf("upstream hit %d times, want 1", hits)
	}
}

func TestOfflineMissIs404AndLeavesNothing(t *testing.T) {
	Dir = t.TempDir()
	up := httptest.NewServer(http.NotFoundHandler())
	Upstream = up.URL + "/%d/%d/%d.png"
	up.Close()

	if rec := serve(t, "/api/tiles/3/1/2.png"); rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
	if entries, _ := os.ReadDir(Dir); len(entries) != 0 {
		t.Fatalf("cache has %d entries after a failed fetch", len(entries))
	}
}

func TestRejectsTilesOutsideThePyramid(t *testing.T) {
	Dir = t.TempDir()
	for _, p := range []string{
		"/api/tiles/2/4/0.png",  // x >= 2^z
		"/api/tiles/20/0/0.png", // beyond MaxZoom
		"/api/tiles/1/-1/0.png",
		"/api/tiles/1/0/0.jpg",
		"/api/tiles/a/0/0.png",
	} {
		if rec := serve(t, p); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", p, rec.Code)
		}
	}
}
