package http

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/letter"
	"sistem-payroll/backend/internal/domain/people"
	"sistem-payroll/backend/internal/infrastructure/docx"
	"sistem-payroll/backend/internal/infrastructure/pdf"
)

const maxLetterheadBytes = 1 << 20

var letterheadTypes = map[string]bool{"image/png": true, "image/jpeg": true}

// ensureTemplate makes sure the company has a template row and a first version for the kind, built from the default text.
func (s *Server) ensureTemplate(companyID, kind string) (string, error) {
	var id string
	err := s.DB.QueryRow(`INSERT INTO document_templates (company_id, kind) VALUES ($1, $2)
		ON CONFLICT (company_id, kind) DO UPDATE SET kind = EXCLUDED.kind RETURNING id::text`, companyID, kind).Scan(&id)
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec(`INSERT INTO document_template_versions (template_id, version, body, signer_name, signer_title, valid_days, change_note)
		SELECT $1::uuid, 1, $2, 'Direktur Sumber Daya Manusia', 'HR Manager', 7, 'Versi awal'
		WHERE NOT EXISTS (SELECT 1 FROM document_template_versions WHERE template_id = $1::uuid)`, id, letter.Kinds[kind].DefaultBody)
	return id, err
}

type activeTemplate struct {
	Version     int
	Body        string
	SignerName  string
	SignerTitle string
	ValidDays   int
	Letterhead  []byte
}

func (s *Server) loadActiveTemplate(companyID, kind string) (activeTemplate, error) {
	var t activeTemplate
	id, err := s.ensureTemplate(companyID, kind)
	if err != nil {
		return t, err
	}
	err = s.DB.QueryRow(`SELECT v.version, v.body, v.signer_name, v.signer_title, v.valid_days, v.letterhead
		FROM document_templates d JOIN document_template_versions v ON v.template_id = d.id AND v.version = d.active_version WHERE d.id = $1::uuid`, id).
		Scan(&t.Version, &t.Body, &t.SignerName, &t.SignerTitle, &t.ValidDays, &t.Letterhead)
	return t, err
}

func (s *Server) HandleListTemplates(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	out := []map[string]any{}
	for _, kind := range []string{"offer_letter", "warning_letter", "employment_certificate"} {
		t, err := s.loadActiveTemplate(c.CompanyID, kind)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal memuat templat")
			return
		}
		var total int
		if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM document_template_versions v JOIN document_templates d ON d.id = v.template_id WHERE d.company_id = $1 AND d.kind = $2`, c.CompanyID, kind), &total); err != nil {
			internalError(w, r, err)
			return
		}
		out = append(out, map[string]any{"kind": kind, "label": letter.Kinds[kind].Label, "active_version": t.Version, "versions": total, "has_letterhead": len(t.Letterhead) > 0})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) HandleGetTemplate(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind := chi.URLParam(r, "kind")
	k, ok := letter.Kinds[kind]
	if !ok {
		writeError(w, http.StatusNotFound, "Jenis dokumen tidak dikenal")
		return
	}
	active, err := s.loadActiveTemplate(c.CompanyID, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat templat")
		return
	}
	versions, err := s.listRows(`
		SELECT v.version::text, to_char(v.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), COALESCE(u.name, ''), v.change_note, (v.letterhead IS NOT NULL)::text, (v.version = d.active_version)::text
		FROM document_template_versions v JOIN document_templates d ON d.id = v.template_id LEFT JOIN users u ON u.id = v.created_by
		WHERE d.company_id = $1 AND d.kind = $2 ORDER BY v.version DESC`, []string{"version", "created_at", "created_by", "change_note", "has_letterhead", "is_active"}, c.CompanyID, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memuat riwayat versi")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind": kind, "label": k.Label, "fields": k.Fields, "versions": versions,
		"active": map[string]any{"version": active.Version, "body": active.Body, "signer_name": active.SignerName, "signer_title": active.SignerTitle, "valid_days": active.ValidDays, "has_letterhead": len(active.Letterhead) > 0},
	})
}

// HandleCreateTemplateVersion saves a new version and makes it the active one.
func (s *Server) HandleCreateTemplateVersion(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind := chi.URLParam(r, "kind")
	var in struct {
		Body           string `json:"body"`
		SignerName     string `json:"signer_name"`
		SignerTitle    string `json:"signer_title"`
		ValidDays      int    `json:"valid_days"`
		ChangeNote     string `json:"change_note"`
		KeepLetterhead bool   `json:"keep_letterhead"`
		LetterheadB64  string `json:"letterhead_base64"`
		LetterheadType string `json:"letterhead_type"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := letter.ValidateBody(kind, in.Body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.SignerName, in.SignerTitle, in.ChangeNote = strings.TrimSpace(in.SignerName), strings.TrimSpace(in.SignerTitle), strings.TrimSpace(in.ChangeNote)
	if in.SignerName == "" || in.SignerTitle == "" || in.ChangeNote == "" || len(in.SignerName) > 150 || len(in.SignerTitle) > 150 || in.ValidDays < 1 || in.ValidDays > 60 {
		writeError(w, http.StatusBadRequest, "Penandatangan, batas jawab (1-60 hari), dan catatan perubahan wajib diisi")
		return
	}
	var head []byte
	if in.LetterheadB64 != "" {
		if !letterheadTypes[in.LetterheadType] {
			writeError(w, http.StatusBadRequest, "Kop surat harus berupa gambar PNG atau JPG")
			return
		}
		b, err := base64.StdEncoding.DecodeString(in.LetterheadB64)
		if err != nil || len(b) == 0 || len(b) > maxLetterheadBytes {
			writeError(w, http.StatusBadRequest, "Gambar kop surat tidak valid atau lebih dari 1 MB")
			return
		}
		if (in.LetterheadType == "image/png") != (len(b) > 8 && string(b[1:4]) == "PNG") {
			writeError(w, http.StatusBadRequest, "Isi berkas tidak sesuai dengan jenis gambar")
			return
		}
		head = b
	}
	templateID, err := s.ensureTemplate(c.CompanyID, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyiapkan templat")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var next int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version), 0) + 1 FROM document_template_versions WHERE template_id = $1::uuid`, templateID).Scan(&next); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menentukan versi")
		return
	}
	headType := any(nil)
	if head != nil {
		headType = in.LetterheadType
	}
	if head == nil && in.KeepLetterhead {
		if _, err := tx.Exec(`INSERT INTO document_template_versions (template_id, version, body, signer_name, signer_title, valid_days, letterhead, letterhead_type, change_note, created_by)
			SELECT $1::uuid, $2, $3, $4, $5, $6, v.letterhead, v.letterhead_type, $7, $8 FROM document_template_versions v JOIN document_templates d ON d.id = v.template_id AND v.version = d.active_version WHERE d.id = $1::uuid`,
			templateID, next, in.Body, in.SignerName, in.SignerTitle, in.ValidDays, in.ChangeNote, c.UserID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan versi")
			return
		}
	} else if _, err := tx.Exec(`INSERT INTO document_template_versions (template_id, version, body, signer_name, signer_title, valid_days, letterhead, letterhead_type, change_note, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, templateID, next, in.Body, in.SignerName, in.SignerTitle, in.ValidDays, head, headType, in.ChangeNote, c.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan versi")
		return
	}
	if _, err := tx.Exec(`UPDATE document_templates SET active_version = $1 WHERE id = $2::uuid`, next, templateID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mengaktifkan versi")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan versi")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_TEMPLATE_VERSION", "DocumentTemplate", kind, map[string]any{"version": next, "note": in.ChangeNote}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]any{"message": "Versi " + strconv.Itoa(next) + " disimpan dan diaktifkan", "version": next})
}

// HandleActivateTemplateVersion switches the active version (rollback or roll-forward) without touching history.
func (s *Server) HandleActivateTemplateVersion(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind := chi.URLParam(r, "kind")
	if _, ok := letter.Kinds[kind]; !ok {
		writeError(w, http.StatusNotFound, "Jenis dokumen tidak dikenal")
		return
	}
	version, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Versi tidak valid")
		return
	}
	res, err := s.DB.Exec(`UPDATE document_templates d SET active_version = $1 WHERE d.company_id = $2 AND d.kind = $3
		AND EXISTS (SELECT 1 FROM document_template_versions v WHERE v.template_id = d.id AND v.version = $1)`, version, c.CompanyID, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mengaktifkan versi")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Versi tidak ditemukan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "ACTIVATE_TEMPLATE_VERSION", "DocumentTemplate", kind, map[string]any{"version": version}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Versi " + strconv.Itoa(version) + " diaktifkan"})
}

func (s *Server) HandleTemplateLetterhead(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	version, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Versi tidak valid")
		return
	}
	var data []byte
	var typ sql.NullString
	err = s.DB.QueryRow(`SELECT v.letterhead, v.letterhead_type FROM document_template_versions v JOIN document_templates d ON d.id = v.template_id
		WHERE d.company_id = $1 AND d.kind = $2 AND v.version = $3`, c.CompanyID, chi.URLParam(r, "kind"), version).Scan(&data, &typ)
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusNotFound, "Kop surat tidak ada")
		return
	}
	w.Header().Set("Content-Type", typ.String)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// HandleTemplatePeople searches employees or candidates to use as the subject of a test print.
func (s *Server) HandleTemplatePeople(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	q := "%" + people.EscapeLike(strings.TrimSpace(r.URL.Query().Get("q"))) + "%"
	if r.URL.Query().Get("type") == "candidate" {
		s.respondList(w, `SELECT id::text, name, email FROM candidates WHERE company_id = $1 AND (name ILIKE $2 OR email ILIKE $2) ORDER BY name LIMIT 20`, []string{"id", "name", "detail"}, c.CompanyID, q)
		return
	}
	s.respondList(w, `SELECT employee_external_id, name, COALESCE(job_title, '') || CASE WHEN department IS NULL THEN '' ELSE ' · ' || department END FROM employee_snapshots
		WHERE company_id = $1 AND period_id IS NULL AND is_active AND (name ILIKE $2 OR employee_external_id ILIKE $2 OR COALESCE(job_title, '') ILIKE $2) ORDER BY name LIMIT 20`,
		[]string{"id", "name", "detail"}, c.CompanyID, q)
}

// HandlePreviewTemplate prints a version of a template with sample data, optionally personalised with a chosen employee or candidate.
// The page is watermarked so a test print cannot pass for an official document; the print is audited because it can carry personal data.
func (s *Server) HandlePreviewTemplate(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	kind := chi.URLParam(r, "kind")
	k, ok := letter.Kinds[kind]
	if !ok {
		writeError(w, http.StatusNotFound, "Jenis dokumen tidak dikenal")
		return
	}
	var in struct {
		Version     int    `json:"version"`
		PersonType  string `json:"person_type"`
		PersonID    string `json:"person_id"`
		Body        string `json:"body"`
		SignerName  string `json:"signer_name"`
		SignerTitle string `json:"signer_title"`
		ValidDays   int    `json:"valid_days"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if _, err := s.ensureTemplate(c.CompanyID, kind); err != nil {
		writeError(w, http.StatusInternalServerError, "Templat belum siap")
		return
	}
	var t activeTemplate
	version := in.Version
	if version == 0 {
		if err := scanOptional(s.DB.QueryRow(`SELECT active_version FROM document_templates WHERE company_id = $1 AND kind = $2`, c.CompanyID, kind), &version); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if version > 0 {
		err := s.DB.QueryRow(`SELECT v.version, v.body, v.signer_name, v.signer_title, v.valid_days, v.letterhead FROM document_template_versions v JOIN document_templates d ON d.id = v.template_id
			WHERE d.company_id = $1 AND d.kind = $2 AND v.version = $3`, c.CompanyID, kind, version).Scan(&t.Version, &t.Body, &t.SignerName, &t.SignerTitle, &t.ValidDays, &t.Letterhead)
		if err == sql.ErrNoRows && in.Version > 0 {
			writeError(w, http.StatusNotFound, "Versi templat tidak ditemukan")
			return
		}
	}
	if in.Body != "" {
		t.Body = in.Body
	}
	if in.SignerName != "" {
		t.SignerName = in.SignerName
	}
	if in.SignerTitle != "" {
		t.SignerTitle = in.SignerTitle
	}
	if in.ValidDays > 0 {
		t.ValidDays = in.ValidDays
	}
	if t.SignerName == "" {
		t.SignerName = "HR Manager"
	}
	if t.SignerTitle == "" {
		t.SignerTitle = "Departemen SDM"
	}
	if t.ValidDays <= 0 {
		t.ValidDays = 7
	}
	vars := letter.Samples(kind)
	var company string
	_ = s.DB.QueryRow(`SELECT name FROM companies WHERE id = $1`, c.CompanyID).Scan(&company)
	vars["perusahaan"] = company
	recipient := vars["nama"]
	switch in.PersonType {
	case "employee":
		var name, title, dept, status string
		var joined time.Time
		if err := s.DB.QueryRow(`SELECT name, COALESCE(job_title, '-'), COALESCE(department, '-'), employment_status, join_date FROM employee_snapshots
			WHERE company_id = $1 AND employee_external_id = $2 AND period_id IS NULL`, c.CompanyID, in.PersonID).Scan(&name, &title, &dept, &status, &joined); err != nil {
			writeError(w, http.StatusNotFound, "Karyawan tidak ditemukan")
			return
		}
		label := employmentLabels[status]
		if label == "" {
			label = status
		}
		for key, v := range map[string]string{"nama": name, "id_karyawan": in.PersonID, "jabatan": title, "posisi": title, "departemen": dept, "tanggal_masuk": letter.LongDate(joined), "status_kerja": label} {
			if _, has := vars[key]; has {
				vars[key] = v
			}
		}
		recipient = name
	case "candidate":
		var name string
		if err := s.DB.QueryRow(`SELECT name FROM candidates WHERE id = $1::uuid AND company_id = $2`, in.PersonID, c.CompanyID).Scan(&name); err != nil {
			writeError(w, http.StatusNotFound, "Kandidat tidak ditemukan")
			return
		}
		vars["nama"], recipient = name, name
	}
	today := localDate(time.Now())
	vars["tanggal_surat"] = letter.LongDate(today)
	if _, has := vars["batas_jawab"]; has {
		vars["batas_jawab"] = letter.LongDate(today.AddDate(0, 0, t.ValidDays))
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
	data, err := pdf.GenerateLetterPDF(pdf.LetterData{CompanyName: company, CompanyLine: profile.line(), Number: vars["nomor_surat"], Date: vars["tanggal_surat"], Recipient: recipient, Subject: k.Label,
		Body: text, SignerName: t.SignerName, SignerTitle: t.SignerTitle, Letterhead: head, LetterheadType: headType, Watermark: "PRATINJAU"})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat pratinjau")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "PREVIEW_DOCUMENT", "DocumentTemplate", kind, map[string]any{"version": t.Version, "person_type": in.PersonType}, r.RemoteAddr)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="pratinjau-`+kind+`.pdf"`)
	_, _ = w.Write(data)
}

// HandleParseDocxTemplate accepts a .docx file upload, extracts plain text and detected placeholders.
func (s *Server) HandleParseDocxTemplate(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	k, ok := letter.Kinds[kind]
	if !ok {
		writeError(w, http.StatusNotFound, "Jenis dokumen tidak dikenal")
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		if isBodyTooLarge(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "Ukuran berkas melebihi batas")
			return
		}
		writeError(w, http.StatusBadRequest, "Ukuran berkas melebihi batas atau form tidak valid")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Berkas docx wajib diunggah")
		return
	}
	defer file.Close()

	if !strings.HasSuffix(strings.ToLower(header.Filename), ".docx") {
		writeError(w, http.StatusBadRequest, "Hanya berkas format Microsoft Word (.docx) yang didukung")
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membaca berkas docx")
		return
	}

	text, err := docx.ExtractText(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Gagal memproses berkas docx: "+err.Error())
		return
	}

	placeholders := docx.DetectPlaceholders(text, k.Fields)

	writeJSON(w, http.StatusOK, map[string]any{
		"filename":              header.Filename,
		"text":                  text,
		"detected_placeholders": placeholders,
		"available_fields":      k.Fields,
	})
}

// HandleDownloadSampleDocx returns an example .docx template with the default body.
func (s *Server) HandleDownloadSampleDocx(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	k, ok := letter.Kinds[kind]
	if !ok {
		writeError(w, http.StatusNotFound, "Jenis dokumen tidak dikenal")
		return
	}

	b, err := docx.GenerateSampleDocx(kind, k.DefaultBody)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal membuat contoh docx")
		return
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", `attachment; filename="contoh-template-`+kind+`.docx"`)
	_, _ = w.Write(b)
}
