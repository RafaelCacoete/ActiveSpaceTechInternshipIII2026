package export

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"slices"
	"testing"

	"missioncontrol/backend/models/command"
)

// The demo recording flies the whole sequence, so it exercises every column:
// a navigator that answers late, an orientation that appears, and boards.
func TestStatusCSVDemo(t *testing.T) {
	var buf bytes.Buffer
	if err := StatusCSV("../log/demo_fill_and_launch.arxlog", &buf); err != nil {
		t.Fatal(err)
	}

	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("not valid CSV: %v", err)
	}
	if len(rows) < 100 {
		t.Fatalf("%d rows; the demo is minutes of 10 Hz STATUS", len(rows))
	}

	head := rows[0]
	for _, want := range []string{
		"t_s", "time_utc", "obc.state", "hydraLf.tankBottomPressure",
		"navigator.kalman.altitude", "navigator.orientation.w", "boards.Navigator.ageS",
	} {
		if !slices.Contains(head, want) {
			t.Errorf("no %q column in %v", want, head)
		}
	}
	if slices.Contains(head, "navigator.orientation") {
		t.Error("a nil orientation became its own column")
	}

	state := slices.Index(head, "obc.state")
	if rows[1][state] == "" || rows[1][state] == "0" {
		t.Errorf("obc.state %q: want the state's name", rows[1][state])
	}
}

func TestFlattenNilReadingIsEmpty(t *testing.T) {
	var s command.ParsedStatusResponse
	got := map[string]string{}
	for _, c := range flatten("", reflect.ValueOf(s)) {
		got[c.key] = c.val
	}

	if v, ok := got["hydraUf.regOutPressure"]; !ok || v != "" {
		t.Errorf("nil reading = %q (present %v), want empty", v, ok)
	}
	if _, ok := got["navigator.orientation.z"]; !ok {
		t.Error("nil orientation lost its columns")
	}
	if got["hydraUf.ventValve"] != "Close" {
		t.Errorf("valve = %q, want its name", got["hydraUf.ventValve"])
	}
}
