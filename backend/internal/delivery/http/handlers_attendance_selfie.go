package http

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers the decoder DecodeConfig needs
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/attendance"
)

const (
	maxSelfieBytes  = 500 << 10
	minSelfieSide   = 64
	maxSelfieSide   = 4096
	selfieFormLimit = maxSelfieBytes + 64<<10
)

var selfieTypes = map[string]string{"jpeg": "image/jpeg", "png": "image/png"}
var selfieExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// sniffSelfie accepts only a real, decodable JPEG or PNG of sane dimensions; the client's declared type is never trusted.
func sniffSelfie(data []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	mime, ok := selfieTypes[format]
	if err != nil || !ok {
		return "", errors.New("Berkas harus berupa foto JPEG atau PNG")
	}
	if cfg.Width < minSelfieSide || cfg.Height < minSelfieSide || cfg.Width > maxSelfieSide || cfg.Height > maxSelfieSide {
		return "", errors.New("Ukuran foto tidak wajar. Ambil ulang foto dengan kamera")
	}
	return mime, nil
}

// HandlePortalUploadSelfie stores a selfie on the private disk and returns an opaque reference the clock request carries.
func (s *Server) HandlePortalUploadSelfie(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	if claims.EmployeeExternalID == "" {
		writeError(w, http.StatusForbidden, "Akun ini tidak terhubung ke data karyawan")
		return
	}
	if wait, ok := s.allowClockAttempt("selfie:" + claims.CompanyID + ":" + claims.EmployeeExternalID); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak percobaan. Tunggu sebentar lalu coba lagi.", "code": "RATE_LIMITED"})
		return
	}
	cfg, _, err := s.loadEvidencePolicy(claims.CompanyID, claims.EmployeeExternalID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if cfg.selfie == "off" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Selfie tidak dipakai oleh perusahaan ini", "code": "SELFIE_DISABLED"})
		return
	}
	ok, err := s.hasConsent(claims.CompanyID, claims.EmployeeExternalID, cfg.noticeVersion())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Anda perlu menyetujui pemberitahuan privasi bukti absen terlebih dahulu.", "code": attendance.CodeConsentRequired})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, selfieFormLimit)
	file, _, err := r.FormFile("photo")
	if err != nil {
		if isBodyTooLarge(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "Ukuran foto melebihi 500 KB")
			return
		}
		writeError(w, http.StatusBadRequest, "Foto tidak ditemukan pada permintaan")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSelfieBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Foto tidak dapat dibaca")
		return
	}
	if len(data) > maxSelfieBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Ukuran foto melebihi 500 KB")
		return
	}
	mime, err := sniffSelfie(data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	id, err := newUUID()
	if err != nil {
		internalError(w, r, err)
		return
	}
	now := s.now()
	rel := filepath.Join(claims.CompanyID, strconv.Itoa(now.Year()), id+selfieExt[mime])
	abs := filepath.Join(s.StorageDir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		internalError(w, r, err)
		return
	}
	if err := os.WriteFile(abs, data, 0o600); err != nil {
		internalError(w, r, err)
		return
	}
	if _, err := s.DB.Exec(`INSERT INTO attendance_selfies (id, company_id, employee_external_id, storage_path, content_type, size_bytes, created_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)`, id, claims.CompanyID, claims.EmployeeExternalID, rel, mime, len(data), now); err != nil {
		os.Remove(abs)
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"selfie_ref": id, "expires_in_seconds": int(selfieFreshness.Seconds())})
}

// HandleAdminSelfie serves one selfie to a petugas with attendance.view of the same company; every access is audited
// before any byte is sent, so a failing audit write means no disclosure.
func (s *Server) HandleAdminSelfie(w http.ResponseWriter, r *http.Request) {
	claims := claimsOf(r)
	eventID := chi.URLParam(r, "event_id")
	if !isUUID(eventID) {
		writeError(w, http.StatusNotFound, "Bukti tidak ditemukan")
		return
	}
	var emp string
	var rel, mime *string
	var purged bool
	err := s.DB.QueryRow(`SELECT e.employee_external_id, s.storage_path, s.content_type, (s.id IS NOT NULL AND s.purged_at IS NOT NULL)
		FROM attendance_events e JOIN attendance_selfies s ON s.id = e.selfie_ref AND s.company_id = e.company_id
		WHERE e.id = $1::uuid AND e.company_id = $2`, eventID, claims.CompanyID).Scan(&emp, &rel, &mime, &purged)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "Bukti tidak ditemukan")
			return
		}
		internalError(w, r, err)
		return
	}
	if purged || rel == nil || mime == nil {
		writeError(w, http.StatusGone, "Selfie sudah dihapus sesuai kebijakan masa simpan")
		return
	}
	abs := filepath.Join(s.StorageDir, *rel)
	root := filepath.Clean(s.StorageDir) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(abs), root) {
		internalError(w, r, fmt.Errorf("selfie path escapes storage: %q", *rel))
		return
	}
	data, err := os.ReadFile(abs)
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusGone, "Berkas selfie tidak ditemukan di penyimpanan")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := RecordAuditLogTx(s.DB, claims.UserID, "VIEW_ATTENDANCE_SELFIE", "AttendanceEvent", eventID,
		map[string]interface{}{"employee_external_id": emp}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", *mime)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
