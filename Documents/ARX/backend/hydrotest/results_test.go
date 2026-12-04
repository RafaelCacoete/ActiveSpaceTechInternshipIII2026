package hydrotest

import (
	"path/filepath"
	"testing"
)

func TestResultsAreKeptInOrder(t *testing.T) {
	r := &Results{Path: filepath.Join(t.TempDir(), "results.json")}

	got, err := r.List()
	if err != nil || len(got) != 0 {
		t.Fatalf("before anything is kept: %v, %v", got, err)
	}
	for _, name := range []string{"first", "second"} {
		if err := r.Add(Result{Name: name, Section: "N2O tank", RateBarS: -0.01}); err != nil {
			t.Fatal(err)
		}
	}
	got, err = r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "first" || got[1].RateBarS != -0.01 {
		t.Errorf("kept %+v", got)
	}
}
