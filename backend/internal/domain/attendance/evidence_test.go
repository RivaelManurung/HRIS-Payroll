package attendance

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestDistanceMetersUsesTheHaversineFormula(t *testing.T) {
	// One degree of longitude on the equator is R*pi/180 = 6371000*0.0174532925 = 111194.93 m.
	if d := DistanceMeters(0, 0, 0, 1); math.Abs(d-111194.93) > 1 {
		t.Errorf("1 degree of longitude = %.2f m, want 111194.93", d)
	}
	// 0.001 degree of latitude = 111.19 m.
	if d := DistanceMeters(-6.2, 106.8, -6.199, 106.8); math.Abs(d-111.19) > 0.1 {
		t.Errorf("0.001 degree of latitude = %.2f m, want 111.19", d)
	}
	if d := DistanceMeters(-6.2, 106.8, -6.2, 106.8); d != 0 {
		t.Errorf("same point = %v", d)
	}
	// Antipodal points are half the circumference: pi*R = 20015086.8 m.
	if d := DistanceMeters(0, 0, 0, 180); math.Abs(d-20015086.8) > 5 {
		t.Errorf("antipodal = %.1f", d)
	}
}

var hq = Location{ID: "hq", Name: "Kantor Pusat", Lat: -6.2, Lng: 106.8, RadiusM: 100}

func fix(lat, lng, acc float64) *Fix { return &Fix{Lat: lat, Lng: lng, AccuracyM: &acc} }

func TestEvaluateGeofence(t *testing.T) {
	near := fix(-6.2+0.0005, 106.8, 20) // about 55.6 m north
	far := fix(-6.2+0.002, 106.8, 20)   // about 222 m north
	cases := []struct {
		name       string
		policy     GeofencePolicy
		fix        *Fix
		locs       []Location
		wantStatus GeofenceStatus
		wantReject string
		wantFlags  []string
	}{
		{"policy off ignores everything", GeofenceOff, far, []Location{hq}, GeofenceDisabled, "", nil},
		{"no active locations means no geofence", GeofenceFlag, far, nil, GeofenceDisabled, "", nil},
		{"inside the radius", GeofenceFlag, near, []Location{hq}, GeofenceInside, "", nil},
		{"outside is flagged under flag", GeofenceFlag, far, []Location{hq}, GeofenceOutside, "", []string{FlagOutsideGeofence}},
		{"outside is rejected under reject", GeofenceReject, far, []Location{hq}, GeofenceOutside, CodeOutsideGeofence, nil},
		{"missing location is flagged under flag", GeofenceFlag, nil, []Location{hq}, GeofenceNoLocation, "", []string{FlagNoLocation}},
		{"missing location is rejected under reject", GeofenceReject, nil, []Location{hq}, GeofenceNoLocation, CodeLocationRequired, nil},
		{"poor accuracy is flagged under flag", GeofenceFlag, fix(-6.2, 106.8, 250), []Location{hq}, GeofenceLowAccuracy, "", []string{FlagLowAccuracy}},
		{"poor accuracy is rejected under reject", GeofenceReject, fix(-6.2, 106.8, 250), []Location{hq}, GeofenceLowAccuracy, CodeLocationAccuracy, nil},
		{"unknown accuracy counts as poor", GeofenceFlag, &Fix{Lat: -6.2, Lng: 106.8}, []Location{hq}, GeofenceLowAccuracy, "", []string{FlagLowAccuracy}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := EvaluateGeofence(c.policy, 100, c.fix, c.locs)
			if got.Status != c.wantStatus || got.RejectCode != c.wantReject || !reflect.DeepEqual(got.Flags, c.wantFlags) {
				t.Errorf("got %+v", got)
			}
		})
	}

	t.Run("the nearest location wins and its distance is reported", func(t *testing.T) {
		branch := Location{ID: "br", Name: "Cabang", Lat: -6.2, Lng: 106.8005, RadiusM: 100} // about 55.6 m east
		got := EvaluateGeofence(GeofenceFlag, 100, fix(-6.2, 106.8004, 10), []Location{hq, branch})
		if got.Status != GeofenceInside || got.LocationID != "br" || got.DistanceM < 10 || got.DistanceM > 12 {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("the radius is inclusive", func(t *testing.T) {
		edge := Location{ID: "e", Lat: 0, Lng: 0, RadiusM: 111}
		got := EvaluateGeofence(GeofenceFlag, 100, fix(0, 0.001, 5), []Location{edge}) // 111.19 m -> rounds to 111
		if got.Status != GeofenceInside {
			t.Errorf("got %+v", got)
		}
	})
}

func TestValidFix(t *testing.T) {
	for _, c := range []struct {
		lat, lng float64
		ok       bool
	}{{0, 0, true}, {-6.2, 106.8, true}, {90, 180, true}, {91, 0, false}, {0, -181, false}, {math.NaN(), 0, false}, {0, math.Inf(1), false}} {
		if got := (Fix{Lat: c.lat, Lng: c.lng}).Valid(); got != c.ok {
			t.Errorf("(%v,%v) valid=%v", c.lat, c.lng, got)
		}
	}
}

func TestEvaluateDevice(t *testing.T) {
	cases := []struct {
		name       string
		policy     DevicePolicy
		hasID      bool
		known      DeviceState
		bound      int
		max        int
		wantStatus DeviceStatus
		wantFlags  []string
		wantBind   bool
	}{
		{"policy off", DeviceOff, true, DeviceUnknown, 0, 2, DeviceStatusOff, nil, false},
		{"first device binds silently", DeviceFlag, true, DeviceUnknown, 0, 2, DeviceStatusBound, nil, true},
		{"known bound device", DeviceFlag, true, DeviceBoundState, 1, 2, DeviceStatusBound, nil, false},
		{"second device is new and flagged but bound", DeviceFlag, true, DeviceUnknown, 1, 2, DeviceStatusNew, []string{FlagNewDevice}, true},
		{"past the limit is flagged hard and not bound", DeviceFlag, true, DeviceUnknown, 2, 2, DeviceStatusNew, []string{FlagDeviceLimit}, false},
		{"revoked device is flagged hard", DeviceFlag, true, DeviceRevokedState, 1, 2, DeviceStatusRevoked, []string{FlagDeviceRevoked}, false},
		{"missing id is flagged", DeviceFlag, false, DeviceUnknown, 0, 2, DeviceStatusMissing, []string{FlagDeviceMissing}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := EvaluateDevice(c.policy, c.hasID, c.known, c.bound, c.max)
			if got.Status != c.wantStatus || !reflect.DeepEqual(got.Flags, c.wantFlags) || got.Bind != c.wantBind {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestNoticeVersionChangesWithTheText(t *testing.T) {
	a, b := NoticeVersion("Teks A"), NoticeVersion("Teks B")
	if a == b || a != NoticeVersion("Teks A") || len(a) != 16 {
		t.Errorf("versions %q %q", a, b)
	}
	if NoticeVersion("Teks A ") != a {
		t.Error("surrounding whitespace must not change the version")
	}
	if strings.ToLower(a) != a {
		t.Error("version is lower-case hex")
	}
}

func TestSeverityOfFlags(t *testing.T) {
	if SeverityOf([]string{FlagNewDevice}) != "medium" || SeverityOf([]string{FlagOutsideGeofence, FlagDeviceRevoked}) != "high" || SeverityOf(nil) != "" {
		t.Error("severity mapping")
	}
}
