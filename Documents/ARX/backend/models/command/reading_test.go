package command

import "testing"

// The wire's "no reading" sentinels must never reach the frontend as numbers:
// PRESSURE_NO_READING is UINT16_MAX and HYDRA_TEMP_NO_READING is INT16_MIN
// (firmware lib/comms/comms.h, src/hydra/include/thermo.h).

func TestPressureSentinelIsNil(t *testing.T) {
	if bar(0xFFFF) != nil {
		t.Fatal("UINT16_MAX must be no reading, not 655.35 bar")
	}
	if got := bar(11); got == nil || *got != 0.11 {
		t.Fatalf("11 centi-bar = %v, want 0.11", got)
	}
	if got := bar(0); got == nil || *got != 0 {
		t.Fatalf("0 centi-bar is a reading of 0 bar, got %v", got)
	}
}

func TestTemperatureSentinelIsNil(t *testing.T) {
	if degC(-32768) != nil {
		t.Fatal("INT16_MIN must be no reading, not -3276.8 degC")
	}
	if got := degC(-2500); got == nil || *got != -250 {
		t.Fatalf("-2500 deci-degC = %v, want -250", got)
	}
}
