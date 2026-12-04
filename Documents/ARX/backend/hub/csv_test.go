package hub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSVHandler(t *testing.T) {
	t.Chdir("..") // stream.LogDir is relative to the backend's directory

	rec := httptest.NewRecorder()
	CSVHandler(rec, httptest.NewRequest("GET", "/api/logs/csv?file=demo_fill_and_launch.arxlog", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="demo_fill_and_launch.csv"`) {
		t.Errorf("Content-Disposition %q", cd)
	}
	if !strings.HasPrefix(rec.Body.String(), "t_s,time_utc,") {
		t.Errorf("body starts %q", rec.Body.String()[:min(40, rec.Body.Len())])
	}

	// A name is only ever a file in the log directory.
	rec = httptest.NewRecorder()
	CSVHandler(rec, httptest.NewRequest("GET", "/api/logs/csv?file=../../go.mod", nil))
	if rec.Code == http.StatusOK {
		t.Error("served a file outside the log directory")
	}
}
