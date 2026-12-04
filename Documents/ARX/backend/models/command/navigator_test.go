package command

import (
	"math"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// navigator_data_t says what it vouches for in its flags, and cortex says how
// old the report is. Every number below is only a number when both agree; the
// rest are nil, which the page draws as a dash rather than a zero.

func liveNavigator() *payload.RocketData {
	r := &payload.RocketData{}
	r.NavigatorAgeDS = 0
	r.Navigator = payload.NavigatorData{
		Flags: payload.NavFlagIMU | payload.NavFlagBaro1 | payload.NavFlagBaro2 |
			payload.NavFlagGPSTalking | payload.NavFlagGPSFix | payload.NavFlagFilterValid |
			payload.NavFlagTared,
		AccX: -1024, AccY: 0, AccZ: 2048,
		GyrX: 164, GyrY: -82, GyrZ: 0,
		Baro1Pressure: 101638, Baro1Temp: 135,
		Baro2Pressure: 100383, Baro2Temp: 280,
		GPSLat: 411496417, GPSLon: -86110345, GPSAlt: 104500, GPSSpeed: 1250,
		GPSHdop: 87, GPSSats: 9, GPSTime: 1790516096,
		Altitude: 123456, VelocityZ: -789, AccelerationZ: 4321,
		QuatW: 23170, QuatX: 0, QuatY: -16384, QuatZ: 16384,
	}
	r.Navigator.Flags |= payload.NavFlagOrientation
	return r
}

func near(t *testing.T, what string, got Reading, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %v", what, want)
		return
	}
	if math.Abs(*got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", what, *got, want)
	}
}

func isNil(t *testing.T, what string, got Reading) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %v, want nil", what, *got)
	}
}

func TestNavigatorLiveReportInDisplayUnits(t *testing.T) {
	n := navigatorFromRocketData(liveNavigator())

	near(t, "ageS", n.AgeS, 0)
	if !n.Live || !n.Tared || !n.FilterValid || !n.GPSFix {
		t.Errorf("flags lost: %+v", n)
	}

	near(t, "accelX", n.IMU.AccelX, -0.5) // g
	near(t, "accelZ", n.IMU.AccelZ, 1.0)
	near(t, "gyroX", n.IMU.GyroX, 10.0) // dps
	near(t, "gyroY", n.IMU.GyroY, -5.0)

	near(t, "baro1 pressure", n.Baro1.Pressure, 1016.38) // hPa
	near(t, "baro1 temp", n.Baro1.Temperature, 13.5)
	near(t, "baro2 pressure", n.Baro2.Pressure, 1003.83)
	near(t, "baro2 temp", n.Baro2.Temperature, 28.0)

	near(t, "lat", n.GPS.Latitude, 41.1496417)
	near(t, "lon", n.GPS.Longitude, -8.6110345)
	near(t, "gps alt", n.GPS.Altitude, 104.5)
	near(t, "gps speed", n.GPS.HorizontalVelocity, 1.25)
	near(t, "hdop", n.GPS.Hdop, 0.87)
	near(t, "sats", n.GPS.SatCount, 9)
	near(t, "time", n.GPS.Time, 1790516096)

	near(t, "altitude", n.Kalman.Altitude, 1234.56)         // m
	near(t, "velocityZ", n.Kalman.VelocityZ, -7.89)         // m/s
	near(t, "accelerationZ", n.Kalman.AccelerationZ, 4.321) // g
}

// A navigator cortex has never heard from sent nothing: every reading is nil
// and the age is nil rather than 0 s.
func TestNavigatorNeverHeardIsAllNil(t *testing.T) {
	r := liveNavigator()
	r.NavigatorAgeDS = payload.BoardAgeNever

	n := navigatorFromRocketData(r)

	isNil(t, "ageS", n.AgeS)
	if n.Live {
		t.Error("never-heard navigator reads live")
	}
	isNil(t, "accelZ", n.IMU.AccelZ)
	isNil(t, "baro2", n.Baro2.Pressure)
	isNil(t, "lat", n.GPS.Latitude)
	isNil(t, "altitude", n.Kalman.Altitude)
}

// A stale navigator still shows its last report -- the age beside it says how
// much to believe it -- but it does not read live.
func TestNavigatorStaleKeepsReadingsButIsNotLive(t *testing.T) {
	r := liveNavigator()
	r.NavigatorAgeDS = 30

	n := navigatorFromRocketData(r)

	near(t, "ageS", n.AgeS, 3.0)
	if n.Live {
		t.Error("a navigator 3 s quiet reads live")
	}
	near(t, "altitude", n.Kalman.Altitude, 1234.56)
}

func TestNavigatorFlagsGateTheirReadings(t *testing.T) {
	r := liveNavigator()
	r.Navigator.Flags = payload.NavFlagGPSTalking // nothing else vouched for

	n := navigatorFromRocketData(r)

	isNil(t, "accelZ", n.IMU.AccelZ)
	isNil(t, "gyroZ", n.IMU.GyroZ)
	isNil(t, "baro1", n.Baro1.Pressure)
	isNil(t, "baro2", n.Baro2.Pressure)
	// Talking but no fix: no position, but satellites and HDOP still say how
	// close it is.
	isNil(t, "lat", n.GPS.Latitude)
	isNil(t, "gps alt", n.GPS.Altitude)
	near(t, "sats", n.GPS.SatCount, 9)
	near(t, "hdop", n.GPS.Hdop, 0.87)
	isNil(t, "altitude", n.Kalman.Altitude)
	isNil(t, "velocityZ", n.Kalman.VelocityZ)
	if n.Tared || n.FilterValid || n.GPSFix {
		t.Errorf("flags invented: %+v", n)
	}
}

// The wire's own sentinels, inside a sensor that is otherwise vouched for.
func TestNavigatorSentinelsAreNil(t *testing.T) {
	r := liveNavigator()
	r.Navigator.Baro1Pressure = payload.NavPressureNoReading
	r.Navigator.Baro1Temp = temperatureNoReading
	r.Navigator.GPSHdop = 0xFFFF
	r.Navigator.GPSTime = 0

	n := navigatorFromRocketData(r)

	isNil(t, "baro1 pressure", n.Baro1.Pressure)
	isNil(t, "baro1 temp", n.Baro1.Temperature)
	isNil(t, "hdop", n.GPS.Hdop)
	isNil(t, "time", n.GPS.Time)
}

func TestNavTareIsAManualExecToCortex(t *testing.T) {
	pkt := (&NavTareCommand{}).ToPacket()
	b := pkt.ToBytes()
	// header, then man_cmd = MAN_CMD_NAV_TARE (4)
	if len(b) != 11 || b[4] != 7 || b[8] != 4 {
		t.Errorf("tare frame = %x", b)
	}
}

// The attitude: a unit quaternion over 32767, and only when the navigator's
// attitude filter is running.
func TestNavigatorOrientation(t *testing.T) {
	n := navigatorFromRocketData(liveNavigator())
	if n.Orientation == nil {
		t.Fatal("orientation nil with the flag set")
	}
	o := n.Orientation
	if math.Abs(o.W-0.7071) > 1e-3 || o.X != 0 || math.Abs(o.Y+0.5) > 1e-3 || math.Abs(o.Z-0.5) > 1e-3 {
		t.Errorf("orientation = %+v, want 0.7071, 0, -0.5, 0.5", *o)
	}

	r := liveNavigator()
	r.Navigator.Flags &^= payload.NavFlagOrientation
	if navigatorFromRocketData(r).Orientation != nil {
		t.Error("orientation without the flag")
	}
}
