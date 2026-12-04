package missioncontrol

import (
	"testing"

	"missioncontrol/backend/models/telemetry"
)

func TestABoardPluggedInLaterIsTaken(t *testing.T) {
	none := telemetry.AvailablePort{}
	scan := []telemetry.AvailablePort{{Port: "/dev/ttyS0"}, {Port: "/dev/ttyACM0", State: true}}
	if p, ok := portToTake(none, scan); !ok || p != "/dev/ttyACM0" {
		t.Errorf("got %q %v", p, ok)
	}
}

func TestAWorkingPortIsKept(t *testing.T) {
	cur := telemetry.AvailablePort{Port: "/dev/ttyACM0", State: true}
	scan := []telemetry.AvailablePort{{Port: "/dev/ttyACM1", State: true}}
	if _, ok := portToTake(cur, scan); ok {
		t.Error("switched away from a port that answers")
	}
}

func TestNothingAnsweringTakesNothing(t *testing.T) {
	if _, ok := portToTake(telemetry.AvailablePort{}, []telemetry.AvailablePort{{Port: "/dev/ttyACM0"}}); ok {
		t.Error("took a port that did not answer")
	}
}

func TestAQuietPortIsLeftForOneThatAnswers(t *testing.T) {
	cur := telemetry.AvailablePort{Port: "/dev/ttyACM0"}
	scan := []telemetry.AvailablePort{{Port: "/dev/ttyACM1", State: true}}
	if p, ok := portToTake(cur, scan); !ok || p != "/dev/ttyACM1" {
		t.Errorf("got %q %v", p, ok)
	}
}
