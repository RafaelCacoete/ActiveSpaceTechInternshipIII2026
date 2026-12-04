package packet

import (
	"encoding/hex"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// The check value of the firmware's CRC over "123456789", taken from the
// firmware's own lib/CRC. It is 0x8497, NOT the 0x29B1 the previous generation
// of this file asserted -- that is CRC-16/CCITT-FALSE's check value, and it is
// the single clearest sign that the two protocols are different.
func TestCRCCheckValue(t *testing.T) {
	if got := CRC([]byte("123456789")); got != 0x8497 {
		t.Errorf("CRC(\"123456789\") = 0x%04X, want 0x8497", got)
	}
}

func TestCRCTableMatchesFirmware(t *testing.T) {
	// Spot values out of the generated table in lib/CRC/CRC.cpp.
	for _, c := range []struct {
		i    int
		want uint16
	}{{0, 0x0000}, {1, 0xD175}, {2, 0x739F}, {255, 0xC146}} {
		if crcTable[c.i] != c.want {
			t.Errorf("crcTable[%d] = 0x%04X, want 0x%04X", c.i, crcTable[c.i], c.want)
		}
	}
}

// An empty payload ends the frame at the header CRC. Appending a trailing CRC
// anyway makes the next frame start with two bytes of garbage, which the parser
// resynchronises past -- so this fails silently rather than loudly if wrong.
func TestEmptyPayloadHasNoTrailingCRC(t *testing.T) {
	p := NewEmpty(0, 1, 1) // MissionControl -> Cortex, Status
	got := p.ToBytes()

	if len(got) != HeaderSize {
		t.Fatalf("empty-payload frame is %d bytes, want %d", len(got), HeaderSize)
	}
	if want, _ := hex.DecodeString("55010001010043db"); string(got) != string(want) {
		t.Errorf("got %x, want %x", got, want)
	}
}

func TestSizesMatchFirmware(t *testing.T) {
	// sizeof() values taken from the firmware, not counted by hand.
	if HeaderSize != 8 {
		t.Errorf("HeaderSize = %d, want 8 (HEADER_SIZE)", HeaderSize)
	}
	// Since 2026-09-27 cortex's STATUS ACK carries the navigator's report,
	// appended to rocket_data_t, and it is the largest payload again.
	// 2026-10-01: copv_pressure grew pressures_t by two bytes, and
	// PRESSURE_COPV grew routing_config_t by one route.
	// 2026-10-02: injector_temp grew temperatures_t by two bytes, and
	// TEMP_INJECTOR grew routing_config_t by one route.
	// 2026-10-02 again: cortex's link quality appended to rocket_data_t.
	// 2026-10-21: cortex_flags appended to rocket_data_t.
	// 2026-12-01: main_pressure and main_temp grew rocket_data_t by four
	// bytes, and PRESSURE_MAIN / TEMP_MAIN routing_config_t by two routes.
	if MaxPayloadSize != 133 {
		t.Errorf("MaxPayloadSize = %d, want 133 (sizeof(payload_t))", MaxPayloadSize)
	}
	if MaxPacketSize != 143 {
		t.Errorf("MaxPacketSize = %d, want 143 (MAX_PACKET_SIZE)", MaxPacketSize)
	}
	if payload.RoutingSize != 70 {
		t.Errorf("RoutingSize = %d, want 70 (sizeof(routing_config_t))", payload.RoutingSize)
	}
	if payload.NavigatorDataSize != 66 {
		t.Errorf("NavigatorDataSize = %d, want 66 (sizeof(navigator_data_t))", payload.NavigatorDataSize)
	}
	// 54 for everything up to board_health_t, then the navigator's age byte
	// and its 66-byte report. A frame sized for the old struct is rejected
	// outright rather than read short.
	if payload.RocketDataSize != 132 {
		t.Errorf("RocketDataSize = %d, want 132 (sizeof(rocket_data_t))", payload.RocketDataSize)
	}
}
