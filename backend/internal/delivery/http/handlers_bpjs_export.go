package http

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"sistem-payroll/backend/internal/infrastructure/auth"
)

// HandleBPJSExportSIPP generates official SIPP Online BPJS Ketenagakerjaan upload CSV
func (s *Server) HandleBPJSExportSIPP(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID := r.URL.Query().Get("period")
	if periodID == "" {
		writeError(w, http.StatusBadRequest, "Parameter period wajib diisi")
		return
	}

	period, rows, code, msg := s.loadReportRows(claims.CompanyID, periodID)
	if code != 0 {
		writeError(w, code, msg)
		return
	}

	identities, ok := s.bpjsIdentities(w, r, claims.CompanyID, rows, func(x reportRow) string { return x.BPJSTK }, "nomor KPJ")
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"sipp_bpjstk_%04d%02d.csv\"", period.Year, period.Month))

	cw := csv.NewWriter(w)
	// SIPP standard upload format
	_ = cw.Write([]string{
		"NOMOR_KPJ", "NIK", "NAMA_TENAGA_KERJA", "TANGGAL_LAHIR", "UPAH_DASAR",
		"IURAN_JHT_PEKERJA", "IURAN_JHT_PERUSAHAAN", "IURAN_JP_PEKERJA", "IURAN_JP_PERUSAHAAN",
		"IURAN_JKM", "IURAN_JKK", "TOTAL_IURAN_BPJSTK",
	})

	for _, item := range rows {
		bpjsRes := item.Calc.BPJSResult
		totalTK := bpjsRes.JHTEmployee + bpjsRes.JHTEmployer +
			bpjsRes.JPEmployee + bpjsRes.JPEmployer +
			bpjsRes.JKMEmployer + bpjsRes.JKKEmployer

		id := identities[item.Ext]
		_ = cw.Write([]string{
			csvSafe(item.BPJSTK),
			csvSafe(id.NIK),
			csvSafe(item.Name),
			id.BirthDate,
			strconv.FormatInt(bpjsRes.WageBase, 10),
			strconv.FormatInt(bpjsRes.JHTEmployee, 10),
			strconv.FormatInt(bpjsRes.JHTEmployer, 10),
			strconv.FormatInt(bpjsRes.JPEmployee, 10),
			strconv.FormatInt(bpjsRes.JPEmployer, 10),
			strconv.FormatInt(bpjsRes.JKMEmployer, 10),
			strconv.FormatInt(bpjsRes.JKKEmployer, 10),
			strconv.FormatInt(totalTK, 10),
		})
	}

	cw.Flush()
	if err := RecordAuditLogTx(s.DB, claims.UserID, "EXPORT_BPJS_SIPP", "PayrollPeriod", period.ID, map[string]interface{}{"rows": len(rows)}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
}

// HandleBPJSExportEDabu generates official e-Dabu BPJS Kesehatan upload CSV
func (s *Server) HandleBPJSExportEDabu(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(UserContextKey).(*auth.Claims)
	periodID := r.URL.Query().Get("period")
	if periodID == "" {
		writeError(w, http.StatusBadRequest, "Parameter period wajib diisi")
		return
	}

	period, rows, code, msg := s.loadReportRows(claims.CompanyID, periodID)
	if code != 0 {
		writeError(w, code, msg)
		return
	}

	identities, ok := s.bpjsIdentities(w, r, claims.CompanyID, rows, func(x reportRow) string { return x.BPJSKes }, "nomor kartu BPJS Kesehatan")
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"edabu_bpjskes_%04d%02d.csv\"", period.Year, period.Month))

	cw := csv.NewWriter(w)
	// e-Dabu standard upload format
	_ = cw.Write([]string{
		"NO_KARTU_BPJS_KES", "NIK", "NAMA_LENGKAP", "HUBUNGAN_KELUARGA", "TANGGAL_LAHIR",
		"UPAH", "IURAN_PEKERJA_1_PERSEN", "IURAN_BADAN_USAHA_4_PERSEN", "TOTAL_IURAN_5_PERSEN",
	})

	for _, item := range rows {
		bpjsRes := item.Calc.BPJSResult
		totalKes := bpjsRes.KesehatanEmployee + bpjsRes.KesehatanEmployer

		id := identities[item.Ext]
		_ = cw.Write([]string{
			csvSafe(item.BPJSKes),
			csvSafe(id.NIK),
			csvSafe(item.Name),
			"Peserta",
			id.BirthDate,
			strconv.FormatInt(bpjsRes.WageBase, 10),
			strconv.FormatInt(bpjsRes.KesehatanEmployee, 10),
			strconv.FormatInt(bpjsRes.KesehatanEmployer, 10),
			strconv.FormatInt(totalKes, 10),
		})
	}

	cw.Flush()
	if err := RecordAuditLogTx(s.DB, claims.UserID, "EXPORT_BPJS_EDABU", "PayrollPeriod", period.ID, map[string]interface{}{"rows": len(rows)}, r.RemoteAddr); err != nil {
		internalError(w, r, err)
		return
	}
}

// bpjsIdentities loads NIK and birth date for the period's employees and refuses the whole file, listing who is
// incomplete, when any required field is missing: an upload with invented values would be rejected or, worse, accepted.
func (s *Server) bpjsIdentities(w http.ResponseWriter, r *http.Request, companyID string, rows []reportRow, cardNo func(reportRow) string, cardLabel string) (map[string]personIdentity, bool) {
	identities, err := loadIdentities(s.DB, companyID)
	if err != nil {
		internalError(w, r, err)
		return nil, false
	}
	var incomplete []string
	for _, item := range rows {
		var missing []string
		if cardNo(item) == "" {
			missing = append(missing, cardLabel)
		}
		id := identities[item.Ext]
		if id.NIK == "" {
			missing = append(missing, "NIK")
		}
		if id.BirthDate == "" {
			missing = append(missing, "tanggal lahir")
		}
		if len(missing) > 0 {
			incomplete = append(incomplete, fmt.Sprintf("%s (%s): %s", item.Name, item.Ext, strings.Join(missing, ", ")))
		}
	}
	if len(incomplete) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "Berkas BPJS tidak dapat dibuat karena data karyawan berikut belum lengkap: "+strings.Join(incomplete, "; "))
		return nil, false
	}
	return identities, true
}
