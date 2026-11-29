package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/letter"
	"sistem-payroll/backend/internal/infrastructure/pdf"
)

// writeLetter renders the active template of a kind with the given merge fields and streams the PDF.
// Documents carry personal data, so every download is audited together with the template version used.
func (s *Server) writeLetter(w http.ResponseWriter, r *http.Request, kind string, vars map[string]string, number, recipient, subject, entityType, entityID, company string) {
	c := claimsOf(r)
	t, err := s.loadActiveTemplate(c.CompanyID, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Templat dokumen belum siap")
		return
	}
	vars["tanggal_surat"] = letter.LongDate(localDate(time.Now()))
	vars["nomor_surat"], vars["perusahaan"] = number, company
	if _, has := vars["batas_jawab"]; has {
		vars["batas_jawab"] = letter.LongDate(localDate(time.Now()).AddDate(0, 0, t.ValidDays))
	}
	text, err := letter.Render(t.Body, vars)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	head, headType := t.Letterhead, ""
	if len(head) > 8 {
		headType = "jpg"
		if string(head[1:4]) == "PNG" {
			headType = "png"
		}
	}
	profile, _ := s.loadCompany(c.CompanyID)
	data, err := pdf.GenerateLetterPDF(pdf.LetterData{
		CompanyName: company, CompanyLine: profile.line(), Number: number, Date: vars["tanggal_surat"], Recipient: recipient, Subject: subject, Body: text,
		SignerName: t.SignerName, SignerTitle: t.SignerTitle, Letterhead: head, LetterheadType: headType,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat dokumen")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "DOWNLOAD_DOCUMENT", entityType, entityID, map[string]interface{}{"kind": kind, "template_version": t.Version}, r.RemoteAddr)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.NewReplacer("/", "-", " ", "-").Replace(kind+"-"+number)+`.pdf"`)
	_, _ = w.Write(data)
}

func (s *Server) HandleOfferLetter(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var number, candidate, posting, dept, company, status string
	var salary int64
	var start time.Time
	err := s.DB.QueryRow(`
		SELECT COALESCE(o.letter_number, ''), ca.name, p.title, COALESCE(d.name, ''), co.name, o.status, o.monthly_salary, o.start_date
		FROM offers o JOIN applications a ON a.id = o.application_id JOIN candidates ca ON ca.id = a.candidate_id
		JOIN job_postings p ON p.id = a.posting_id JOIN requisitions q ON q.id = p.requisition_id
		LEFT JOIN departments d ON d.id = q.department_id JOIN companies co ON co.id = o.company_id
		WHERE o.id = $1::uuid AND o.company_id = $2`, chi.URLParam(r, "id"), c.CompanyID).
		Scan(&number, &candidate, &posting, &dept, &company, &status, &salary, &start)
	if err != nil {
		writeError(w, http.StatusNotFound, "Penawaran tidak ditemukan")
		return
	}
	if status == "cancelled" {
		writeError(w, http.StatusConflict, "Penawaran yang dibatalkan tidak dapat dicetak")
		return
	}
	if dept == "" {
		dept = "unit kerja terkait"
	}
	s.writeLetter(w, r, "offer_letter", map[string]string{
		"nama": candidate, "posisi": strings.TrimPrefix(posting, "Lowongan "), "departemen": dept, "gaji": letter.Rupiah(salary),
		"gaji_terbilang": letter.Terbilang(salary), "tanggal_mulai": letter.LongDate(start), "batas_jawab": "",
	}, number, candidate, "Penawaran Kerja", "Offer", chi.URLParam(r, "id"), company)
}

var disciplineTitles = map[string]string{"verbal": "Teguran Lisan", "sp1": "Surat Peringatan 1", "sp2": "Surat Peringatan 2", "sp3": "Surat Peringatan 3"}

func (s *Server) HandleDisciplineLetter(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var ext, name, title, kind, number, violation, company string
	var issued, until time.Time
	err := s.DB.QueryRow(`
		SELECT d.employee_external_id, COALESCE(es.name, d.employee_external_id), COALESCE(es.job_title, '-'), d.kind, COALESCE(d.document_number, ''), d.violation, d.issued_date, d.valid_until, co.name
		FROM disciplinary_cases d JOIN companies co ON co.id = d.company_id
		LEFT JOIN employee_snapshots es ON es.company_id = d.company_id AND es.employee_external_id = d.employee_external_id AND es.period_id IS NULL
		WHERE d.id = $1::uuid AND d.company_id = $2`, chi.URLParam(r, "id"), c.CompanyID).
		Scan(&ext, &name, &title, &kind, &number, &violation, &issued, &until, &company)
	if err != nil {
		writeError(w, http.StatusNotFound, "Tindakan disiplin tidak ditemukan")
		return
	}
	if number == "" {
		number = "SP/" + issued.Format("2006") + "/" + ext
	}
	s.writeLetter(w, r, "warning_letter", map[string]string{
		"nama": name, "id_karyawan": ext, "jabatan": title, "jenis_tindakan": disciplineTitles[kind], "tanggal_terbit": letter.LongDate(issued),
		"berlaku_sampai": letter.LongDate(until), "pelanggaran": violation,
	}, number, name, disciplineTitles[kind], "DisciplinaryCase", chi.URLParam(r, "id"), company)
}

var employmentLabels = map[string]string{"permanent": "karyawan tetap (PKWTT)", "contract": "karyawan kontrak (PKWT)", "probation": "masa percobaan", "intern": "magang"}

func (s *Server) HandleEmploymentCertificate(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	ext := chi.URLParam(r, "ext")
	var name, title, dept, status, company string
	var joined time.Time
	err := s.DB.QueryRow(`
		SELECT es.name, COALESCE(es.job_title, '-'), COALESCE(es.department, '-'), es.employment_status, es.join_date, co.name
		FROM employee_snapshots es JOIN companies co ON co.id = es.company_id
		WHERE es.company_id = $1 AND es.employee_external_id = $2 AND es.period_id IS NULL AND es.is_active`, c.CompanyID, ext).
		Scan(&name, &title, &dept, &status, &joined, &company)
	if err != nil {
		writeError(w, http.StatusNotFound, "Karyawan aktif tidak ditemukan")
		return
	}
	label := employmentLabels[status]
	if label == "" {
		label = status
	}
	now := localDate(time.Now())
	s.writeLetter(w, r, "employment_certificate", map[string]string{
		"nama": name, "id_karyawan": ext, "jabatan": title, "departemen": dept, "tanggal_masuk": letter.LongDate(joined), "status_kerja": label,
	}, "SKK/"+now.Format("20060102")+"/"+ext, name, "Surat Keterangan Kerja", "Employee", ext, company)
}
