package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"
	"sistem-payroll/backend/internal/domain/attendance"
	"sistem-payroll/backend/internal/infrastructure/auth"
	"sistem-payroll/backend/internal/infrastructure/security"
)

const (
	defaultClockAttemptsPerMinute = 10
	maxDeviceIDLen                = 128
	maxUserAgentLen               = 300
	selfieFreshness               = 5 * time.Minute
	consentKind                   = "attendance_evidence"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// clockBody is the optional evidence a client attaches to a clock request. Everything is optional at the API level
// so older clients keep working; the company policy decides what is required.
type clockBody struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Accuracy  *float64 `json:"accuracy"`
	DeviceID  string   `json:"device_id"`
	SelfieRef string   `json:"selfie_ref"`
}

func readClockBody(r *http.Request) (clockBody, error) {
	var b clockBody
	if r.Body == nil {
		return b, nil
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil && !errors.Is(err, io.EOF) {
		return clockBody{}, err
	}
	b.DeviceID = strings.TrimSpace(b.DeviceID)
	b.SelfieRef = strings.TrimSpace(b.SelfieRef)
	return b, nil
}

type evidenceConfig struct {
	geo         attendance.GeofencePolicy
	maxAccuracy float64
	selfie      string
	device      attendance.DevicePolicy
	maxDevices  int
	notice      string
}

func evidenceConfigOf(cfg map[string]interface{}) evidenceConfig {
	str := func(key string) string { v, _ := cfg[key].(string); return v }
	return evidenceConfig{
		geo:         attendance.GeofencePolicy(str("attendance.geofence_policy")),
		maxAccuracy: num(cfg, "attendance.max_gps_accuracy_m"),
		selfie:      str("attendance.selfie_policy"),
		device:      attendance.DevicePolicy(str("attendance.device_policy")),
		maxDevices:  int(num(cfg, "attendance.max_devices")),
		notice:      str("attendance.evidence_notice"),
	}
}

// active is true when any kind of evidence is collected, which is what makes consent mandatory.
func (c evidenceConfig) active() bool {
	return c.geo != attendance.GeofenceOff || c.selfie != "off" || c.device != attendance.DeviceOff
}

func (c evidenceConfig) noticeVersion() string { return attendance.NoticeVersion(c.notice) }

// evidence is everything assessed about one clock attempt before it is stored.
type evidence struct {
	cfg          evidenceConfig
	locs         []attendance.Location
	consented    bool
	fix          *attendance.Fix
	accuracy     *float64
	geo          attendance.GeofenceResult
	locationName string
	deviceHash   string
	device       attendance.DeviceResult
	deviceKnown  bool
	selfieRef    string
	ip, ua       string
}

func (ev *evidence) flags() []string {
	return append(append([]string{}, ev.geo.Flags...), ev.device.Flags...)
}

type clockRejection struct {
	status  int
	code    string
	message string
}

var errSelfieUnavailable = errors.New("selfie is not available")

// loadEvidencePolicy resolves the company policy as it applies to one employee. A geofence with no usable location
// collects nothing, so it is treated as off and does not by itself make consent mandatory.
func (s *Server) loadEvidencePolicy(companyID, ext string) (evidenceConfig, []attendance.Location, error) {
	cfg := evidenceConfigOf(s.loadSettings(companyID))
	if cfg.geo == attendance.GeofenceOff {
		return cfg, nil, nil
	}
	locs, err := s.candidateLocations(s.DB, companyID, ext)
	if err == nil && len(locs) == 0 {
		cfg.geo = attendance.GeofenceOff
	}
	return cfg, locs, err
}

func (s *Server) candidateLocations(q execer, companyID, ext string) ([]attendance.Location, error) {
	rows, err := q.Query(`SELECT l.id::text, l.name, l.latitude::float8, l.longitude::float8, l.radius_m FROM work_locations l
		WHERE l.company_id = $1 AND l.is_active AND (
		  NOT EXISTS (SELECT 1 FROM employee_work_locations a JOIN work_locations x ON x.id = a.location_id
		              WHERE a.company_id = $1 AND a.employee_external_id = $2 AND x.is_active)
		  OR EXISTS (SELECT 1 FROM employee_work_locations a WHERE a.location_id = l.id AND a.company_id = $1 AND a.employee_external_id = $2))
		ORDER BY l.name`, companyID, ext)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []attendance.Location
	for rows.Next() {
		var l attendance.Location
		if err := rows.Scan(&l.ID, &l.Name, &l.Lat, &l.Lng, &l.RadiusM); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Server) hasConsent(companyID, ext, version string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM employee_consents WHERE company_id = $1 AND employee_external_id = $2 AND kind = $3 AND notice_version = $4)`,
		companyID, ext, consentKind, version).Scan(&ok)
	return ok, err
}

func clientAgent(r *http.Request) string {
	ua := r.UserAgent()
	if len(ua) > maxUserAgentLen {
		ua = ua[:maxUserAgentLen]
	}
	return ua
}

// deviceHashOf digests the client's random id with the server key, so a leaked table cannot be replayed as ids.
func deviceHashOf(deviceID string) string { return security.Hash("device:" + deviceID) }

func (s *Server) deviceState(companyID, ext, hash string) (attendance.DeviceState, int, error) {
	state := attendance.DeviceUnknown
	var status string
	err := s.DB.QueryRow(`SELECT status FROM employee_devices WHERE company_id = $1 AND employee_external_id = $2 AND device_hash = $3`, companyID, ext, hash).Scan(&status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return state, 0, err
	case status == "revoked":
		state = attendance.DeviceRevokedState
	default:
		state = attendance.DeviceBoundState
	}
	var bound int
	err = s.DB.QueryRow(`SELECT COUNT(*) FROM employee_devices WHERE company_id = $1 AND employee_external_id = $2 AND status = 'bound'`, companyID, ext).Scan(&bound)
	return state, bound, err
}

// checkSelfie confirms the reference is the employee's own, unused, recent and still on disk.
func (s *Server) checkSelfie(companyID, ext, ref string, now time.Time) bool {
	var created time.Time
	var used, purged sql.NullTime
	err := s.DB.QueryRow(`SELECT created_at, used_at, purged_at FROM attendance_selfies WHERE id = $1::uuid AND company_id = $2 AND employee_external_id = $3`,
		ref, companyID, ext).Scan(&created, &used, &purged)
	if err != nil || used.Valid || purged.Valid {
		return false
	}
	age := now.Sub(created)
	return age >= -time.Minute && age <= selfieFreshness
}

// assessEvidence judges the attached evidence against company policy. It never writes. A non-nil rejection stops the
// clock; the returned evidence still describes what was seen so the rejected attempt can be recorded.
func (s *Server) assessEvidence(r *http.Request, claims *auth.Claims, plan clockPlan, body clockBody) (*evidence, *clockRejection, error) {
	cfg, locs, err := s.loadEvidencePolicy(claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		return nil, nil, err
	}
	ev := &evidence{cfg: cfg, locs: locs, ip: r.RemoteAddr, ua: clientAgent(r), geo: attendance.GeofenceResult{Status: attendance.GeofenceDisabled}, device: attendance.DeviceResult{Status: attendance.DeviceStatusOff}}
	if !cfg.active() {
		return ev, nil, nil
	}
	ok, err := s.hasConsent(claims.CompanyID, claims.EmployeeExternalID, cfg.noticeVersion())
	if err != nil {
		return ev, nil, err
	}
	if !ok {
		return ev, &clockRejection{http.StatusConflict, attendance.CodeConsentRequired, "Anda perlu menyetujui pemberitahuan privasi bukti absen sebelum absen."}, nil
	}
	ev.consented = true

	if cfg.geo != attendance.GeofenceOff {
		if rej := assessLocation(body, ev); rej != nil {
			return ev, rej, nil
		}
	}
	if cfg.selfie != "off" {
		switch {
		case body.SelfieRef == "" && cfg.selfie == "required":
			return ev, &clockRejection{http.StatusUnprocessableEntity, attendance.CodeSelfieRequired, "Foto selfie wajib dilampirkan untuk absen."}, nil
		case body.SelfieRef != "" && !s.checkSelfie(claims.CompanyID, claims.EmployeeExternalID, body.SelfieRef, plan.now):
			return ev, &clockRejection{http.StatusUnprocessableEntity, attendance.CodeSelfieInvalid, "Foto selfie tidak valid atau sudah kedaluwarsa. Ambil foto lagi."}, nil
		}
		ev.selfieRef = body.SelfieRef
	}
	if cfg.device == attendance.DeviceFlag {
		if err := s.assessDevice(claims, body, ev); err != nil {
			return ev, nil, err
		}
	}
	return ev, nil, nil
}

func assessLocation(body clockBody, ev *evidence) *clockRejection {
	var fix *attendance.Fix
	if body.Latitude != nil || body.Longitude != nil {
		if body.Latitude == nil || body.Longitude == nil || !(attendance.Fix{Lat: *body.Latitude, Lng: *body.Longitude}).Valid() {
			return &clockRejection{http.StatusUnprocessableEntity, attendance.CodeInvalidLocation, "Data lokasi tidak valid. Muat ulang halaman lalu coba lagi."}
		}
		fix = &attendance.Fix{Lat: *body.Latitude, Lng: *body.Longitude, AccuracyM: body.Accuracy}
		ev.fix, ev.accuracy = fix, body.Accuracy
	}
	ev.geo = attendance.EvaluateGeofence(ev.cfg.geo, ev.cfg.maxAccuracy, fix, ev.locs)
	for _, l := range ev.locs {
		if l.ID == ev.geo.LocationID {
			ev.locationName = l.Name
		}
	}
	if ev.geo.RejectCode == "" {
		return nil
	}
	return &clockRejection{http.StatusUnprocessableEntity, ev.geo.RejectCode, geofenceMessage(ev.geo)}
}

func geofenceMessage(g attendance.GeofenceResult) string {
	switch g.RejectCode {
	case attendance.CodeLocationRequired:
		return "Lokasi diperlukan untuk absen. Izinkan akses lokasi pada peramban lalu coba lagi."
	case attendance.CodeLocationAccuracy:
		return "Akurasi lokasi terlalu rendah. Pindah ke tempat terbuka atau aktifkan GPS presisi tinggi, lalu coba lagi."
	}
	return "Anda berada di luar area absen. Absen hanya dapat dilakukan di lokasi kerja."
}

func (s *Server) assessDevice(claims *auth.Claims, body clockBody, ev *evidence) error {
	hasID := body.DeviceID != "" && len(body.DeviceID) <= maxDeviceIDLen
	state, bound := attendance.DeviceUnknown, 0
	if hasID {
		ev.deviceHash = deviceHashOf(body.DeviceID)
		var err error
		if state, bound, err = s.deviceState(claims.CompanyID, claims.EmployeeExternalID, ev.deviceHash); err != nil {
			return err
		}
	}
	ev.deviceKnown = state != attendance.DeviceUnknown
	ev.device = attendance.EvaluateDevice(ev.cfg.device, hasID, state, bound, ev.cfg.maxDevices)
	return nil
}

// persistEvidenceTx writes what a successful clock leaves behind, inside the clock's own transaction.
func (s *Server) persistEvidenceTx(tx *sql.Tx, r *http.Request, claims *auth.Claims, kind string, plan clockPlan, ev *evidence, recordID string) error {
	flags := ev.flags()
	if len(flags) > 0 {
		if _, err := tx.Exec(`UPDATE attendance_records SET review_status = 'needs_review',
			flags = ARRAY(SELECT DISTINCT f FROM unnest(flags || $2::text[]) f ORDER BY f) WHERE id = $1::uuid`, recordID, pq.Array(flags)); err != nil {
			return err
		}
	}
	if ev.selfieRef != "" {
		res, err := tx.Exec(`UPDATE attendance_selfies SET used_at = $4 WHERE id = $1::uuid AND company_id = $2 AND employee_external_id = $3
			AND used_at IS NULL AND purged_at IS NULL`, ev.selfieRef, claims.CompanyID, claims.EmployeeExternalID, plan.now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return errSelfieUnavailable
		}
	}
	if ev.deviceHash != "" && (ev.device.Bind || ev.deviceKnown) && ev.device.Status != attendance.DeviceStatusRevoked {
		if _, err := tx.Exec(`INSERT INTO employee_devices (company_id, employee_external_id, device_hash, label, first_seen, last_seen)
			VALUES ($1, $2, $3, $4, $5, $5)
			ON CONFLICT (company_id, employee_external_id, device_hash) DO UPDATE SET last_seen = EXCLUDED.last_seen`,
			claims.CompanyID, claims.EmployeeExternalID, ev.deviceHash, deviceLabel(ev.ua), plan.now); err != nil {
			return err
		}
	}
	return insertAttendanceEvent(tx, claims, kind, "OK", plan, ev, recordID)
}

// insertAttendanceEvent stores one row of the append-only evidence trail. Position, device and selfie columns are only
// filled when the employee consented, so an attempt made without consent leaves no personal evidence behind.
func insertAttendanceEvent(q execer, claims *auth.Claims, kind, code string, plan clockPlan, ev *evidence, recordID string) error {
	var lat, lng, acc interface{}
	var locID, selfie, record interface{}
	if ev.fix != nil && ev.consented {
		lat, lng = round6(ev.fix.Lat), round6(ev.fix.Lng)
		if ev.accuracy != nil {
			acc = round1(*ev.accuracy)
		}
	}
	var dist interface{}
	if ev.geo.LocationID != "" {
		locID, dist = ev.geo.LocationID, ev.geo.DistanceM
	}
	if ev.selfieRef != "" && ev.consented {
		selfie = ev.selfieRef
	}
	if recordID != "" {
		record = recordID
	}
	var hash interface{}
	if ev.deviceHash != "" {
		hash = ev.deviceHash
	}
	var workDate interface{}
	if !plan.day.Date.IsZero() {
		workDate = plan.day.Date
	}
	_, err := q.Exec(`INSERT INTO attendance_events (company_id, employee_external_id, work_date, kind, result_code, server_time, latitude, longitude, accuracy_m,
			location_id, distance_m, geofence_status, device_hash, device_status, ip, user_agent, selfie_ref, flags, record_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::uuid, $11, $12, $13, $14, $15, $16, $17::uuid, $18, $19::uuid)`,
		claims.CompanyID, claims.EmployeeExternalID, workDate, kind, code, plan.now, lat, lng, acc,
		locID, dist, string(ev.geo.Status), hash, string(ev.device.Status), ev.ip, ev.ua, selfie, pq.Array(ev.flags()), record)
	return err
}

func round6(f float64) float64 { return float64(int64(f*1e6+sign(f)*0.5)) / 1e6 }
func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }
func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}

// deviceLabel is a short human description of a browser, enough for an admin to recognise the device.
func deviceLabel(ua string) string {
	platform := "Perangkat"
	for _, p := range []struct{ needle, name string }{{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, p.needle) {
			platform = p.name
			break
		}
	}
	browser := "peramban"
	for _, b := range []struct{ needle, name string }{{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(ua, b.needle) {
			browser = b.name
			break
		}
	}
	return platform + " - " + browser
}

func evidenceView(ev *evidence) map[string]interface{} {
	flags := ev.flags()
	return map[string]interface{}{
		"geofence_status": string(ev.geo.Status),
		"distance_m":      ev.geo.DistanceM,
		"location_name":   ev.locationName,
		"device_status":   string(ev.device.Status),
		"flags":           flags,
		"needs_review":    len(flags) > 0,
	}
}

// failClock answers a rejected attempt and records it in the evidence trail.
func (s *Server) failClock(w http.ResponseWriter, r *http.Request, claims *auth.Claims, action attendance.Action, plan clockPlan, ev *evidence, rej *clockRejection) {
	kind := "rejected"
	if err := insertAttendanceEvent(s.DB, claims, kind, rej.code, plan, ev, ""); err != nil {
		internalError(w, r, err)
		return
	}
	RecordAuditLog(s.DB, claims.UserID, "CLOCK_REJECTED", "Attendance", claims.EmployeeExternalID,
		map[string]interface{}{"code": rej.code, "action": string(action), "work_date": plan.day.Date.Format(dateLayout), "at": plan.now.UTC().Format(time.RFC3339)}, r.RemoteAddr)
	writeJSON(w, rej.status, map[string]interface{}{"error": rej.message, "code": rej.code,
		"record": s.loadRecordView(claims.CompanyID, claims.EmployeeExternalID, plan.day.Date, plan.loc), "evidence": evidenceView(ev)})
}

// allowClockAttempt counts an attempt and reports how long the employee must wait when over the per-minute cap.
func (s *Server) allowClockAttempt(key string) (time.Duration, bool) {
	if s.clockLimiter == nil {
		return 0, true
	}
	limit := s.ClockAttemptsPerMinute
	if limit <= 0 {
		limit = defaultClockAttemptsPerMinute
	}
	now := time.Now()
	if wait := s.clockLimiter.retryAfter(key, limit, now); wait > 0 {
		return wait, false
	}
	s.clockLimiter.fail(key, now)
	return 0, true
}
