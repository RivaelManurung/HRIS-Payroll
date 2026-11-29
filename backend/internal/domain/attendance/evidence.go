package attendance

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
)

const earthRadiusM = 6371000.0

// DistanceMeters is the great-circle distance by the haversine formula.
func DistanceMeters(lat1, lng1, lat2, lng2 float64) float64 {
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusM * math.Asin(math.Min(1, math.Sqrt(a)))
}

// Codes and flags are a contract with the frontend and the review screens.
const (
	CodeLocationRequired = "LOCATION_REQUIRED"
	CodeLocationAccuracy = "LOCATION_LOW_ACCURACY"
	CodeOutsideGeofence  = "OUTSIDE_GEOFENCE"
	CodeInvalidLocation  = "INVALID_LOCATION"
	CodeConsentRequired  = "CONSENT_REQUIRED"
	CodeSelfieRequired   = "SELFIE_REQUIRED"
	CodeSelfieInvalid    = "SELFIE_INVALID"

	FlagOutsideGeofence = "outside_geofence"
	FlagNoLocation      = "no_location"
	FlagLowAccuracy     = "low_accuracy"
	FlagNewDevice       = "device_new"
	FlagDeviceLimit     = "device_over_limit"
	FlagDeviceRevoked   = "device_revoked"
	FlagDeviceMissing   = "device_missing"
	FlagNoSelfie        = "selfie_missing"
)

type GeofencePolicy string

const (
	GeofenceOff    GeofencePolicy = "off"
	GeofenceFlag   GeofencePolicy = "flag"
	GeofenceReject GeofencePolicy = "reject"
)

type GeofenceStatus string

const (
	GeofenceInside      GeofenceStatus = "inside"
	GeofenceOutside     GeofenceStatus = "outside"
	GeofenceNoLocation  GeofenceStatus = "no_location"
	GeofenceLowAccuracy GeofenceStatus = "low_accuracy"
	GeofenceDisabled    GeofenceStatus = "disabled"
)

type Location struct {
	ID      string
	Name    string
	Lat     float64
	Lng     float64
	RadiusM int
}

// Fix is the position the client reported. AccuracyM nil means the client did not say.
type Fix struct {
	Lat       float64
	Lng       float64
	AccuracyM *float64
}

func (f Fix) Valid() bool {
	return !math.IsNaN(f.Lat) && !math.IsNaN(f.Lng) && f.Lat >= -90 && f.Lat <= 90 && f.Lng >= -180 && f.Lng <= 180
}

type GeofenceResult struct {
	Status     GeofenceStatus
	LocationID string
	DistanceM  int
	Flags      []string
	RejectCode string
}

// EvaluateGeofence judges one position against the locations the employee may use. With no locations the geofence
// does not apply. Under the flag policy a problem only marks the attempt; under reject it carries a RejectCode.
func EvaluateGeofence(policy GeofencePolicy, maxAccuracyM float64, fix *Fix, locations []Location) GeofenceResult {
	if policy == GeofenceOff || policy == "" || len(locations) == 0 {
		return GeofenceResult{Status: GeofenceDisabled}
	}
	problem := func(status GeofenceStatus, flag, code string, res GeofenceResult) GeofenceResult {
		res.Status = status
		if policy == GeofenceReject {
			res.RejectCode = code
		} else {
			res.Flags = []string{flag}
		}
		return res
	}
	if fix == nil {
		return problem(GeofenceNoLocation, FlagNoLocation, CodeLocationRequired, GeofenceResult{})
	}
	if fix.AccuracyM == nil || *fix.AccuracyM > maxAccuracyM {
		return problem(GeofenceLowAccuracy, FlagLowAccuracy, CodeLocationAccuracy, GeofenceResult{})
	}
	best, bestDist := locations[0], math.MaxFloat64
	for _, l := range locations {
		if d := DistanceMeters(fix.Lat, fix.Lng, l.Lat, l.Lng); d < bestDist {
			best, bestDist = l, d
		}
	}
	res := GeofenceResult{LocationID: best.ID, DistanceM: int(math.Round(bestDist))}
	if res.DistanceM <= best.RadiusM {
		res.Status = GeofenceInside
		return res
	}
	return problem(GeofenceOutside, FlagOutsideGeofence, CodeOutsideGeofence, res)
}

type DevicePolicy string

const (
	DeviceOff  DevicePolicy = "off"
	DeviceFlag DevicePolicy = "flag"
)

type DeviceStatus string

const (
	DeviceStatusBound   DeviceStatus = "bound"
	DeviceStatusNew     DeviceStatus = "new"
	DeviceStatusRevoked DeviceStatus = "revoked"
	DeviceStatusOff     DeviceStatus = "off"
	DeviceStatusMissing DeviceStatus = "missing"
)

// DeviceState is what the registry already knows about the presented device.
type DeviceState int

const (
	DeviceUnknown DeviceState = iota
	DeviceBoundState
	DeviceRevokedState
)

type DeviceResult struct {
	Status DeviceStatus
	Flags  []string
	// Bind asks the caller to register the device as bound.
	Bind bool
}

// EvaluateDevice applies the binding rules: the first device binds silently, later ones up to max are bound but
// flagged for this attempt, and anything beyond max or revoked is flagged without being bound.
func EvaluateDevice(policy DevicePolicy, hasID bool, known DeviceState, boundCount, max int) DeviceResult {
	if policy != DeviceFlag {
		return DeviceResult{Status: DeviceStatusOff}
	}
	if !hasID {
		return DeviceResult{Status: DeviceStatusMissing, Flags: []string{FlagDeviceMissing}}
	}
	switch known {
	case DeviceBoundState:
		return DeviceResult{Status: DeviceStatusBound}
	case DeviceRevokedState:
		return DeviceResult{Status: DeviceStatusRevoked, Flags: []string{FlagDeviceRevoked}}
	}
	switch {
	case boundCount == 0:
		return DeviceResult{Status: DeviceStatusBound, Bind: true}
	case boundCount < max:
		return DeviceResult{Status: DeviceStatusNew, Flags: []string{FlagNewDevice}, Bind: true}
	}
	return DeviceResult{Status: DeviceStatusNew, Flags: []string{FlagDeviceLimit}}
}

// NoticeVersion identifies a privacy notice text; consent is tied to it, so editing the text asks again.
func NoticeVersion(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])[:16]
}

// SeverityOf grades a set of flags for the review list: revoked or over-limit devices and a missing/poor position
// are stronger signals than a new device or a position just outside the radius.
func SeverityOf(flags []string) string {
	sev := ""
	for _, f := range flags {
		switch f {
		case FlagDeviceRevoked, FlagDeviceLimit:
			return "high"
		default:
			sev = "medium"
		}
	}
	return sev
}
