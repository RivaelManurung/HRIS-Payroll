package http

import (
	"database/sql"
	"encoding/base64"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/candidate"
	"sistem-payroll/backend/internal/domain/people"
)

type candidateBody struct {
	Name            string `json:"name"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	Gender          string `json:"gender"`
	BirthDate       string `json:"birth_date"`
	City            string `json:"city"`
	EducationLevel  string `json:"education_level"`
	Institution     string `json:"institution"`
	Major           string `json:"major"`
	CurrentCompany  string `json:"current_company"`
	CurrentTitle    string `json:"current_title"`
	YearsExperience int    `json:"years_experience"`
	ExpectedSalary  int64  `json:"expected_salary"`
	NoticeDays      int    `json:"notice_days"`
	Skills          string `json:"skills"`
	LinkedIn        string `json:"linkedin_url"`
	Portfolio       string `json:"portfolio_url"`
	Source          string `json:"source"`
	Notes           string `json:"notes"`
}

func (b candidateBody) input() candidate.Input {
	return candidate.Input{Name: b.Name, Email: b.Email, Phone: b.Phone, Gender: b.Gender, BirthDate: b.BirthDate, City: b.City, EducationLevel: b.EducationLevel,
		Institution: b.Institution, Major: b.Major, CurrentCompany: b.CurrentCompany, CurrentTitle: b.CurrentTitle, YearsExperience: b.YearsExperience,
		ExpectedSalary: b.ExpectedSalary, NoticeDays: b.NoticeDays, Skills: b.Skills, LinkedIn: b.LinkedIn, Portfolio: b.Portfolio, Source: b.Source, Notes: b.Notes}
}

const candidateColumns = `c.id::text, c.name, c.email, COALESCE(c.phone, ''), COALESCE(c.gender, ''), COALESCE(c.birth_date::text, ''), COALESCE(c.city, ''), COALESCE(c.education_level, ''),
	COALESCE(c.institution, ''), COALESCE(c.major, ''), COALESCE(c.current_company, ''), COALESCE(c.current_title, ''), COALESCE(c.years_experience::text, ''),
	COALESCE(c.expected_salary::text, ''), COALESCE(c.notice_days::text, ''), COALESCE(c.skills, ''), COALESCE(c.linkedin_url, ''), COALESCE(c.portfolio_url, ''),
	COALESCE(c.source, ''), COALESCE(c.notes, '')`

var candidateKeys = []string{"id", "name", "email", "phone", "gender", "birth_date", "city", "education_level", "institution", "major", "current_company", "current_title",
	"years_experience", "expected_salary", "notice_days", "skills", "linkedin_url", "portfolio_url", "source", "notes"}

func (s *Server) HandleListCandidates(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	q := "%" + people.EscapeLike(strings.TrimSpace(r.URL.Query().Get("q"))) + "%"
	s.respondList(w, `
		SELECT `+candidateColumns+`,
		       (SELECT COUNT(*) FROM applications a WHERE a.candidate_id = c.id)::text,
		       COALESCE((SELECT string_agg(DISTINCT d.name, ', ') FROM applications a JOIN job_postings p ON p.id = a.posting_id JOIN requisitions rq ON rq.id = p.requisition_id
		                 JOIN departments d ON d.id = rq.department_id WHERE a.candidate_id = c.id), ''),
		       COALESCE((SELECT u.name FROM users u WHERE u.id = c.created_by), '-'), to_char(c.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD'),
		       EXISTS (SELECT 1 FROM candidate_documents cd WHERE cd.candidate_id = c.id AND cd.kind = 'cv')::text
		FROM candidates c
		WHERE c.company_id = $1 AND (c.name ILIKE $2 OR c.email ILIKE $2 OR COALESCE(c.current_title, '') ILIKE $2)
		  AND ($3 = '' OR EXISTS (SELECT 1 FROM applications a JOIN job_postings p ON p.id = a.posting_id JOIN requisitions rq ON rq.id = p.requisition_id
		                          WHERE a.candidate_id = c.id AND rq.department_id::text = $3))
		ORDER BY c.created_at DESC LIMIT 300`,
		append(append([]string{}, candidateKeys...), "applications", "departments", "created_by", "created_at", "has_cv"), c.CompanyID, q, r.URL.Query().Get("department_id"))
}

func (s *Server) HandleGetCandidate(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	rows, err := s.listRows(`SELECT `+candidateColumns+`, COALESCE((SELECT u.name FROM users u WHERE u.id = c.created_by), '-'), to_char(c.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD')
		FROM candidates c WHERE c.id = $1::uuid AND c.company_id = $2`, append(append([]string{}, candidateKeys...), "created_by", "created_at"), chi.URLParam(r, "id"), c.CompanyID)
	if err != nil || len(rows) == 0 {
		writeError(w, http.StatusNotFound, "Kandidat tidak ditemukan")
		return
	}
	docs, _ := s.listRows(`SELECT cd.id::text, cd.kind, cd.filename, cd.content_type, cd.size_bytes::text, COALESCE(u.name, ''), to_char(cd.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
		(cd.id = (SELECT x.id FROM candidate_documents x WHERE x.candidate_id = cd.candidate_id AND x.kind = cd.kind ORDER BY x.created_at DESC LIMIT 1))::text
		FROM candidate_documents cd LEFT JOIN users u ON u.id = cd.uploaded_by WHERE cd.candidate_id = $1::uuid ORDER BY cd.created_at DESC`,
		[]string{"id", "kind", "filename", "content_type", "size_bytes", "uploaded_by", "uploaded_at", "is_current"}, chi.URLParam(r, "id"))
	apps, _ := s.listRows(`SELECT a.id::text, p.title, COALESCE(d.name, ''), a.stage, ps.name FROM applications a JOIN pipeline_stages ps ON ps.company_id = a.company_id AND ps.key = a.stage JOIN job_postings p ON p.id = a.posting_id
		JOIN requisitions rq ON rq.id = p.requisition_id LEFT JOIN departments d ON d.id = rq.department_id WHERE a.candidate_id = $1::uuid ORDER BY a.created_at DESC`,
		[]string{"id", "posting", "department", "stage", "stage_name"}, chi.URLParam(r, "id"))
	out := rows[0]
	out["documents"], out["applications"] = docs, apps
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) saveCandidate(w http.ResponseWriter, r *http.Request, id string) {
	c := claimsOf(r)
	var body candidateBody
	if !decodeBody(w, r, &body) {
		return
	}
	in := body.input()
	if err := in.Normalise(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	nz := func(v string) interface{} {
		if v == "" {
			return nil
		}
		return v
	}
	var birth interface{}
	if in.BirthDate != "" {
		birth, _ = time.Parse("2006-01-02", in.BirthDate)
	}
	args := []interface{}{in.Name, in.Email, nz(in.Phone), nz(in.Gender), birth, nz(in.City), nz(in.EducationLevel), nz(in.Institution), nz(in.Major), nz(in.CurrentCompany),
		nz(in.CurrentTitle), in.YearsExperience, in.ExpectedSalary, in.NoticeDays, nz(in.Skills), nz(in.LinkedIn), nz(in.Portfolio), nz(in.Source), nz(in.Notes)}
	var err error
	if id == "" {
		args = append(args, c.CompanyID, c.UserID)
		err = s.DB.QueryRow(`INSERT INTO candidates (name, email, phone, gender, birth_date, city, education_level, institution, major, current_company, current_title,
			years_experience, expected_salary, notice_days, skills, linkedin_url, portfolio_url, source, notes, company_id, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21) RETURNING id::text`, args...).Scan(&id)
	} else {
		args = append(args, id, c.CompanyID)
		var res sql.Result
		if res, err = s.DB.Exec(`UPDATE candidates SET name = $1, email = $2, phone = $3, gender = $4, birth_date = $5, city = $6, education_level = $7, institution = $8, major = $9,
			current_company = $10, current_title = $11, years_experience = $12, expected_salary = $13, notice_days = $14, skills = $15, linkedin_url = $16, portfolio_url = $17,
			source = $18, notes = $19 WHERE id = $20::uuid AND company_id = $21`, args...); err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				writeError(w, http.StatusNotFound, "Kandidat tidak ditemukan")
				return
			}
		}
	}
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "Kandidat dengan email ini sudah ada")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan kandidat")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SAVE_CANDIDATE", "Candidate", id, nil, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Kandidat disimpan", "id": id})
}

func (s *Server) HandleCreateCandidate(w http.ResponseWriter, r *http.Request) {
	s.saveCandidate(w, r, "")
}
func (s *Server) HandleUpdateCandidate(w http.ResponseWriter, r *http.Request) {
	s.saveCandidate(w, r, chi.URLParam(r, "id"))
}

func (s *Server) HandleUploadCandidateDocument(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Kind        string `json:"kind"`
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		Data        string `json:"data_base64"`
	}
	if !decodeBodyLimit(w, r, &in, 8<<20) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Isi berkas tidak valid")
		return
	}
	if err := candidate.ValidateDocument(in.Kind, in.ContentType, in.Filename, data); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var id string
	err = s.DB.QueryRow(`INSERT INTO candidate_documents (company_id, candidate_id, kind, filename, content_type, size_bytes, data, uploaded_by)
		SELECT $1, c.id, $3, $4, $5, $6, $7, $8 FROM candidates c WHERE c.id = $2::uuid AND c.company_id = $1 RETURNING id::text`,
		c.CompanyID, chi.URLParam(r, "id"), in.Kind, strings.TrimSpace(in.Filename), in.ContentType, len(data), data, c.UserID).Scan(&id)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Kandidat tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan berkas")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "UPLOAD_CANDIDATE_DOCUMENT", "Candidate", chi.URLParam(r, "id"), map[string]interface{}{"kind": in.Kind, "file": in.Filename}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Berkas diunggah", "id": id})
}

// HandleDownloadCandidateDocument serves a stored file only through an authorised, audited request.
func (s *Server) HandleDownloadCandidateDocument(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var name, typ string
	var data []byte
	err := s.DB.QueryRow(`SELECT filename, content_type, data FROM candidate_documents WHERE id = $1::uuid AND candidate_id = $2::uuid AND company_id = $3`,
		chi.URLParam(r, "docId"), chi.URLParam(r, "id"), c.CompanyID).Scan(&name, &typ, &data)
	if err != nil {
		writeError(w, http.StatusNotFound, "Berkas tidak ditemukan")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "DOWNLOAD_CANDIDATE_DOCUMENT", "Candidate", chi.URLParam(r, "id"), map[string]interface{}{"file": name}, r.RemoteAddr)
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(name)+`"`)
	_, _ = w.Write(data)
}

// HandleParseCV parses structured candidate fields from CV raw text or base64 text
func (s *Server) HandleParseCV(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RawText string `json:"raw_text"`
		FileB64 string `json:"file_base64"`
	}
	if !decodeBody(w, r, &in) {
		return
	}

	text := in.RawText
	if text == "" && in.FileB64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(in.FileB64); err == nil {
			text = string(raw)
		}
	}

	if strings.TrimSpace(text) == "" {
		writeError(w, http.StatusBadRequest, "Teks atau berkas CV tidak boleh kosong")
		return
	}

	// 1. Email extraction
	emailRe := regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`)
	extractedEmail := emailRe.FindString(text)

	// 2. Phone extraction (Indonesian/Intl formats)
	phoneRe := regexp.MustCompile(`(?:\+62|62|08)[0-9\s-]{8,15}`)
	extractedPhone := phoneRe.FindString(text)
	extractedPhone = strings.ReplaceAll(extractedPhone, " ", "")
	extractedPhone = strings.ReplaceAll(extractedPhone, "-", "")

	// 3. Name extraction (heuristic: first non-empty line without email/phone/url)
	lines := strings.Split(text, "\n")
	var extractedName string
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" || len(trimmed) > 50 {
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.Contains(lower, "curriculum vitae") || strings.Contains(lower, "resume") || strings.Contains(lower, "@") || strings.Contains(lower, "http") || strings.Contains(lower, "phone") {
			continue
		}
		// First reasonable name line
		extractedName = trimmed
		break
	}

	// 4. Experience Years extraction
	expRe := regexp.MustCompile(`(?i)(\d+)\s*(?:\+|plus)?\s*(?:tahun|thn|years|yrs)`)
	expMatch := expRe.FindStringSubmatch(text)
	var expYears int
	if len(expMatch) > 1 {
		expYears, _ = strconv.Atoi(expMatch[1])
	}

	// 5. Education Level extraction
	var eduLevel, institution string
	textLower := strings.ToLower(text)
	switch {
	case strings.Contains(textLower, "s3") || strings.Contains(textLower, "phd") || strings.Contains(textLower, "doktor"):
		eduLevel = "S3"
	case strings.Contains(textLower, "s2") || strings.Contains(textLower, "magister") || strings.Contains(textLower, "master"):
		eduLevel = "S2"
	case strings.Contains(textLower, "s1") || strings.Contains(textLower, "sarjana") || strings.Contains(textLower, "bachelor"):
		eduLevel = "S1"
	case strings.Contains(textLower, "d3") || strings.Contains(textLower, "diploma"):
		eduLevel = "D3"
	case strings.Contains(textLower, "sma") || strings.Contains(textLower, "smk"):
		eduLevel = "SMA"
	}

	instRe := regexp.MustCompile(`(?i)(?:universitas|institut|politeknik|university)\s+[a-zA-Z\s]{3,30}`)
	instMatch := instRe.FindString(text)
	if instMatch != "" {
		institution = strings.TrimSpace(instMatch)
	}

	// 6. Skills extraction
	skillKeywords := []string{
		"Go", "Golang", "TypeScript", "JavaScript", "React", "Next.js", "Node.js", "Python",
		"PostgreSQL", "MySQL", "Docker", "Kubernetes", "AWS", "GCP", "Linux", "Git", "REST API",
		"GraphQL", "Tailwind", "Java", "Spring", "PHP", "Laravel", "Payroll", "PPh 21", "BPJS",
		"HRIS", "Accounting", "Figma", "UI/UX", "Scrum", "Agile",
	}
	var matchedSkills []string
	for _, sk := range skillKeywords {
		pattern := `(?i)\b` + regexp.QuoteMeta(sk) + `\b`
		if matched, _ := regexp.MatchString(pattern, text); matched {
			matchedSkills = append(matchedSkills, sk)
		}
	}

	// 7. Role / Title heuristic
	var currentTitle string
	titleKeywords := []string{
		"Software Engineer", "Backend Developer", "Frontend Developer", "Fullstack Developer",
		"DevOps Engineer", "Product Manager", "UI/UX Designer", "HR Manager", "Payroll Specialist",
		"Finance Specialist", "Data Analyst", "Data Engineer", "QA Engineer", "Accountant",
	}
	for _, tit := range titleKeywords {
		if matched, _ := regexp.MatchString(`(?i)\b`+regexp.QuoteMeta(tit)+`\b`, text); matched {
			currentTitle = tit
			break
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"name":             extractedName,
		"email":            extractedEmail,
		"phone":            extractedPhone,
		"current_title":    currentTitle,
		"years_experience": expYears,
		"education_level":  eduLevel,
		"institution":      institution,
		"skills":           strings.Join(matchedSkills, ", "),
		"source":           "CV Parser",
	})
}
