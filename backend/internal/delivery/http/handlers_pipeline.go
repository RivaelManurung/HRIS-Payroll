package http

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"sistem-payroll/backend/internal/domain/rbac"
	"sistem-payroll/backend/internal/domain/recruitment"
)

type stageRow struct {
	recruitment.Stage
	Name string
}

func (s *Server) loadStages(companyID string) []stageRow {
	rows, err := s.DB.Query(`SELECT key, name, position, kind, is_active FROM pipeline_stages WHERE company_id = $1 ORDER BY position`, companyID)
	out := []stageRow{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r stageRow
		if rows.Scan(&r.Key, &r.Name, &r.Position, &r.Kind, &r.Active) == nil {
			out = append(out, r)
		}
	}
	return out
}

func plainStages(in []stageRow) []recruitment.Stage {
	out := make([]recruitment.Stage, len(in))
	for i, r := range in {
		out[i] = r.Stage
	}
	return out
}

func (s *Server) stageKind(companyID, key string) (string, error) {
	var k string
	err := scanOptional(s.DB.QueryRow(`SELECT kind FROM pipeline_stages WHERE company_id = $1 AND key = $2`, companyID, key), &k)
	return k, err
}

func (s *Server) allowSkip(companyID string) bool {
	v, _ := s.loadSettings(companyID)["pipeline.allow_skip"].(bool)
	return v
}

type stageRule struct {
	Stage     string
	Mode      string
	MinLength int
}

func (s *Server) stageRule(companyID, stage string) (stageRule, error) {
	mode, min := recruitment.DefaultStageRule(stage)
	err := scanOptional(s.DB.QueryRow(`SELECT note_mode, min_length FROM pipeline_stage_rules WHERE company_id = $1 AND stage = $2`, companyID, stage), &mode, &min)
	return stageRule{stage, mode, min}, err
}

type stageActor struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Server) stageActors(companyID, stage string) []stageActor {
	rows, err := s.DB.Query(`
		SELECT a.actor_type, a.ref_id::text, COALESCE(CASE a.actor_type WHEN 'user' THEN (SELECT u.name FROM users u WHERE u.id = a.ref_id) ELSE (SELECT r.name FROM roles r WHERE r.id = a.ref_id) END, '')
		FROM pipeline_stage_actors a WHERE a.company_id = $1 AND a.stage = $2 ORDER BY a.actor_type, 3`, companyID, stage)
	out := []stageActor{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var a stageActor
		if rows.Scan(&a.Type, &a.ID, &a.Name) == nil {
			out = append(out, a)
		}
	}
	return out
}

// mayMoveInto: with no configured actors the stage follows the permission; otherwise only the listed users and roles may move candidates into it.
func (s *Server) mayMoveInto(r *http.Request, stage string) bool {
	pr := principalFrom(r.Context())
	actors := s.stageActors(claimsOf(r).CompanyID, stage)
	if len(actors) == 0 {
		return pr.Has(rbac.RecruitmentManage)
	}
	for _, a := range actors {
		if (a.Type == "user" && a.ID == pr.UserID) || (a.Type == "role" && a.ID == pr.RoleID) {
			return true
		}
	}
	return false
}

// HandleListStageRules lists the tenant's stages in order, each with its note rule, who may move candidates into it, and how many candidates are in it.
func (s *Server) HandleListStageRules(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	stages := s.loadStages(c.CompanyID)
	out := make([]map[string]interface{}, 0, len(stages))
	for _, st := range stages {
		rule, err := s.stageRule(c.CompanyID, st.Key)
		if err != nil {
			internalError(w, r, err)
			return
		}
		var count int
		if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM applications WHERE company_id = $1 AND stage = $2`, c.CompanyID, st.Key), &count); err != nil {
			internalError(w, r, err)
			return
		}
		out = append(out, map[string]interface{}{"stage": st.Key, "name": st.Name, "kind": st.Kind, "position": st.Position, "is_active": st.Active, "candidates": count,
			"note_mode": rule.Mode, "min_length": rule.MinLength, "actors": s.stageActors(c.CompanyID, st.Key)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) HandlePutStageRule(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	stage := chi.URLParam(r, "stage")
	var in struct {
		NoteMode  string       `json:"note_mode"`
		MinLength int          `json:"min_length"`
		Actors    []stageActor `json:"actors"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.MinLength == 0 {
		in.MinLength = recruitment.MinReasonLength
	}
	if err := recruitment.ValidateStageRule(stage, in.NoteMode, in.MinLength); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	kind, err := s.stageKind(c.CompanyID, stage)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if kind == "" {
		writeError(w, http.StatusNotFound, "Tahap tidak ditemukan")
		return
	}
	if kind == recruitment.KindRejected && in.NoteMode != "required" {
		writeError(w, http.StatusBadRequest, "Penolakan kandidat selalu wajib disertai alasan")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	for _, a := range in.Actors {
		var ok bool
		switch a.Type {
		case "user":
			if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1::uuid AND company_id = $2 AND is_active)`, a.ID, c.CompanyID), &ok); err != nil {
				internalError(w, r, err)
				return
			}
		case "role":
			if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM roles WHERE id = $1::uuid)`, a.ID), &ok); err != nil {
				internalError(w, r, err)
				return
			}
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "Pengguna atau peran yang dipilih tidak valid")
			return
		}
	}
	if _, err := tx.Exec(`INSERT INTO pipeline_stage_rules (company_id, stage, note_mode, min_length, updated_by) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (company_id, stage) DO UPDATE SET note_mode = EXCLUDED.note_mode, min_length = EXCLUDED.min_length, updated_by = EXCLUDED.updated_by`, c.CompanyID, stage, in.NoteMode, in.MinLength, c.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan aturan tahap")
		return
	}
	if _, err := tx.Exec(`DELETE FROM pipeline_stage_actors WHERE company_id = $1 AND stage = $2`, c.CompanyID, stage); err != nil {
		internalError(w, r, err)
		return
	}
	for _, a := range in.Actors {
		if _, err := tx.Exec(`INSERT INTO pipeline_stage_actors (company_id, stage, actor_type, ref_id) VALUES ($1, $2, $3, $4::uuid) ON CONFLICT DO NOTHING`, c.CompanyID, stage, a.Type, a.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "Gagal menyimpan penanggung jawab tahap")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan aturan tahap")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "SAVE_STAGE_RULE", "PipelineStage", stage, map[string]interface{}{"mode": in.NoteMode, "min": in.MinLength, "actors": len(in.Actors)}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Aturan tahap disimpan"})
}

// HandleGetApplication shows one candidate in the pipeline: where they are, how they got there, and what the caller may do next.
func (s *Server) HandleGetApplication(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	id := chi.URLParam(r, "id")
	rows, err := s.listRows(`
		SELECT a.id::text, ca.id::text, ca.name, ca.email, COALESCE(ca.current_title, ''), p.title, COALESCE(d.name, ''), a.stage, COALESCE(a.reject_reason, ''),
		       to_char(a.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD'), ps.name, ps.kind
		FROM applications a JOIN pipeline_stages ps ON ps.company_id = a.company_id AND ps.key = a.stage JOIN candidates ca ON ca.id = a.candidate_id JOIN job_postings p ON p.id = a.posting_id JOIN requisitions q ON q.id = p.requisition_id
		LEFT JOIN departments d ON d.id = q.department_id WHERE a.id = $1::uuid AND a.company_id = $2`,
		[]string{"id", "candidate_id", "candidate", "email", "current_title", "posting", "department", "stage", "reject_reason", "applied_at", "stage_name", "stage_kind"}, id, c.CompanyID)
	if err != nil || len(rows) == 0 {
		writeError(w, http.StatusNotFound, "Lamaran tidak ditemukan")
		return
	}
	out := rows[0]
	stage, _ := out["stage"].(string)
	events, _ := s.listRows(`SELECT COALESCE(e.from_stage, ''), e.to_stage, COALESCE(e.note, ''), COALESCE(u.name, 'Sistem'), to_char(e.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI')
		FROM application_events e LEFT JOIN users u ON u.id = e.actor_id WHERE e.application_id = $1::uuid ORDER BY e.created_at`, []string{"from", "to", "note", "actor", "at"}, id)
	interviews, _ := s.listRows(`SELECT i.id::text, to_char(i.scheduled_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), i.interviewer, COALESCE(i.score::text, ''), COALESCE(i.recommendation, '')
		FROM interviews i WHERE i.application_id = $1::uuid ORDER BY i.scheduled_at`, []string{"id", "scheduled_at", "interviewer", "score", "recommendation"}, id)
	offers, _ := s.listRows(`SELECT o.id::text, o.monthly_salary::text, o.status, COALESCE(o.letter_number, '') FROM offers o WHERE o.application_id = $1::uuid ORDER BY o.created_at`, []string{"id", "monthly_salary", "status", "letter_number"}, id)

	next := []map[string]interface{}{}
	stages := s.loadStages(c.CompanyID)
	skip := s.allowSkip(c.CompanyID)
	for _, st := range stages {
		if !recruitment.CanMove(plainStages(stages), stage, st.Key, skip) {
			continue
		}
		rule, err := s.stageRule(c.CompanyID, st.Key)
		if err != nil {
			internalError(w, r, err)
			return
		}
		next = append(next, map[string]interface{}{"stage": st.Key, "name": st.Name, "kind": st.Kind, "note_mode": rule.Mode, "min_length": rule.MinLength, "allowed": s.mayMoveInto(r, st.Key)})
	}
	out["events"], out["interviews"], out["offers"], out["next"] = events, interviews, offers, next
	writeJSON(w, http.StatusOK, out)
}

// HandleMoveApplication moves a candidate one step. The tenant's rule decides whether a note is needed and who may do it.
func (s *Server) HandleMoveApplication(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Stage  string `json:"stage"`
		Note   string `json:"note"`
		Reason string `json:"reason"` // older clients sent the rejection text as "reason"
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Note == "" {
		in.Note = in.Reason
	}
	in.Note = strings.TrimSpace(in.Note)
	if !s.mayMoveInto(r, in.Stage) {
		writeError(w, http.StatusForbidden, "Anda tidak berhak memindahkan kandidat ke tahap ini")
		return
	}
	rule, err := s.stageRule(c.CompanyID, in.Stage)
	if err != nil {
		internalError(w, r, err)
		return
	}
	newKind, err := s.stageKind(c.CompanyID, in.Stage)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := recruitment.ValidateStageNote(rule.Mode, rule.MinLength, in.Note); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRow(`SELECT stage FROM applications WHERE id = $1::uuid AND company_id = $2 FOR UPDATE`, chi.URLParam(r, "id"), c.CompanyID).Scan(&current); err != nil {
		writeError(w, http.StatusNotFound, "Lamaran tidak ditemukan")
		return
	}
	if !recruitment.CanMove(plainStages(s.loadStages(c.CompanyID)), current, in.Stage, s.allowSkip(c.CompanyID)) {
		writeError(w, http.StatusConflict, "Tahap tidak dapat diubah dari "+current+" ke "+in.Stage)
		return
	}
	if newKind == recruitment.KindHired {
		var accepted bool
		if err := scanOptional(tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM offers WHERE application_id = $1::uuid AND status = 'accepted')`, chi.URLParam(r, "id")), &accepted); err != nil {
			internalError(w, r, err)
			return
		}
		if !accepted {
			writeError(w, http.StatusConflict, "Kandidat hanya dapat diterima setelah penawaran disetujui kandidat")
			return
		}
	}
	if _, err := tx.Exec(`UPDATE applications SET stage = $1, reject_reason = CASE WHEN $4 = 'rejected' THEN NULLIF($2, '') ELSE reject_reason END WHERE id = $3::uuid`, in.Stage, in.Note, chi.URLParam(r, "id"), newKind); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan tahap")
		return
	}
	if _, err := tx.Exec(`INSERT INTO application_events (company_id, application_id, from_stage, to_stage, note, actor_id) VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''), $6)`,
		c.CompanyID, chi.URLParam(r, "id"), current, in.Stage, in.Note, c.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mencatat riwayat tahap")
		return
	}
	if newKind == recruitment.KindRejected {
		if _, err := tx.Exec(`UPDATE offers SET status = 'cancelled' WHERE application_id = $1::uuid AND status IN ('draft', 'sent')`, chi.URLParam(r, "id")); err != nil {
			internalError(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan tahap")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "MOVE_APPLICATION", "Application", chi.URLParam(r, "id"), map[string]interface{}{"to": in.Stage, "note": in.Note}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Tahap lamaran diperbarui"})
}

// renumber lays the stages out as 1..n: the start stage first, working stages in the given order, then hired and rejected last.
func renumber(stages []stageRow, order []string) []stageRow {
	byKey := map[string]stageRow{}
	for _, st := range stages {
		byKey[st.Key] = st
	}
	var out []stageRow
	for _, st := range stages {
		if st.Kind == recruitment.KindStart {
			out = append(out, st)
		}
	}
	for _, k := range order {
		if st, ok := byKey[k]; ok && st.Kind != recruitment.KindStart && st.Kind != recruitment.KindHired && st.Kind != recruitment.KindRejected {
			out = append(out, st)
		}
	}
	for _, kind := range []string{recruitment.KindHired, recruitment.KindRejected} {
		for _, st := range stages {
			if st.Kind == kind {
				out = append(out, st)
			}
		}
	}
	for i := range out {
		out[i].Position = i + 1
	}
	return out
}

func (s *Server) savePositions(tx execer, companyID string, stages []stageRow) error {
	for _, st := range stages {
		if _, err := tx.Exec(`UPDATE pipeline_stages SET position = $1 WHERE company_id = $2 AND key = $3`, st.Position, companyID, st.Key); err != nil {
			return err
		}
	}
	return nil
}

// HandleCreateStage adds a working stage after the given one (or at the end of the working stages).
func (s *Server) HandleCreateStage(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Key   string `json:"key"`
		Name  string `json:"name"`
		Kind  string `json:"kind"`
		After string `json:"after"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Key, in.Name = strings.TrimSpace(in.Key), strings.TrimSpace(in.Name)
	if err := recruitment.ValidateStageDefinition(in.Key, in.Name, in.Kind); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO pipeline_stages (company_id, key, name, position, kind) VALUES ($1, $2, $3, 1000, $4)`, c.CompanyID, in.Key, in.Name, in.Kind); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "Kode tahap sudah dipakai")
			return
		}
		writeError(w, http.StatusInternalServerError, "Gagal menambah tahap")
		return
	}
	stages := s.loadStagesTx(tx, c.CompanyID)
	var order []string
	inserted := false
	for _, st := range stages {
		if st.Key == in.Key {
			continue
		}
		if st.Kind != recruitment.KindStart && st.Kind != recruitment.KindHired && st.Kind != recruitment.KindRejected {
			order = append(order, st.Key)
			if st.Key == in.After {
				order = append(order, in.Key)
				inserted = true
			}
		}
	}
	if !inserted {
		if in.After == "applied" {
			order = append([]string{in.Key}, order...)
		} else {
			order = append(order, in.Key)
		}
	}
	if err := s.savePositions(tx, c.CompanyID, renumber(stages, order)); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mengatur urutan tahap")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menambah tahap")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "CREATE_PIPELINE_STAGE", "PipelineStage", in.Key, map[string]interface{}{"name": in.Name, "kind": in.Kind}, r.RemoteAddr)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Tahap ditambahkan", "key": in.Key})
}

func (s *Server) loadStagesTx(tx execer, companyID string) []stageRow {
	rows, err := tx.Query(`SELECT key, name, position, kind, is_active FROM pipeline_stages WHERE company_id = $1 ORDER BY position, key`, companyID)
	out := []stageRow{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r stageRow
		if rows.Scan(&r.Key, &r.Name, &r.Position, &r.Kind, &r.Active) == nil {
			out = append(out, r)
		}
	}
	return out
}

// HandleUpdateStage renames a stage or switches it off. A stage that still holds candidates, and the start, hired and rejected stages, stay active.
func (s *Server) HandleUpdateStage(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	key := chi.URLParam(r, "stage")
	var in struct {
		Name   string `json:"name"`
		Active *bool  `json:"is_active"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 {
		writeError(w, http.StatusBadRequest, "Nama tahap wajib diisi (maksimal 60 karakter)")
		return
	}
	kind, err := s.stageKind(c.CompanyID, key)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if kind == "" {
		writeError(w, http.StatusNotFound, "Tahap tidak ditemukan")
		return
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	if !active {
		if kind == recruitment.KindStart || kind == recruitment.KindHired || kind == recruitment.KindRejected {
			writeError(w, http.StatusBadRequest, "Tahap awal, diterima, dan ditolak tidak dapat dinonaktifkan")
			return
		}
		var n int
		if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM applications WHERE company_id = $1 AND stage = $2`, c.CompanyID, key), &n); err != nil {
			internalError(w, r, err)
			return
		}
		if n > 0 {
			writeError(w, http.StatusConflict, "Masih ada kandidat di tahap ini. Pindahkan mereka lebih dulu.")
			return
		}
	}
	if _, err := s.DB.Exec(`UPDATE pipeline_stages SET name = $1, is_active = $2 WHERE company_id = $3 AND key = $4`, in.Name, active, c.CompanyID, key); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal menyimpan tahap")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "UPDATE_PIPELINE_STAGE", "PipelineStage", key, map[string]interface{}{"name": in.Name, "active": active}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Tahap disimpan"})
}

// HandleReorderStages sets the order of the working stages. The list must name every working stage exactly once.
func (s *Server) HandleReorderStages(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	var in struct {
		Keys []string `json:"keys"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal memulai transaksi")
		return
	}
	defer tx.Rollback()
	stages := s.loadStagesTx(tx, c.CompanyID)
	working := map[string]bool{}
	for _, st := range stages {
		if st.Kind != recruitment.KindStart && st.Kind != recruitment.KindHired && st.Kind != recruitment.KindRejected {
			working[st.Key] = true
		}
	}
	seen := map[string]bool{}
	for _, k := range in.Keys {
		if !working[k] || seen[k] {
			writeError(w, http.StatusBadRequest, "Daftar urutan tidak valid")
			return
		}
		seen[k] = true
	}
	if len(seen) != len(working) {
		writeError(w, http.StatusBadRequest, "Daftar urutan harus memuat semua tahap kerja")
		return
	}
	if err := s.savePositions(tx, c.CompanyID, renumber(stages, in.Keys)); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mengatur urutan tahap")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Gagal mengatur urutan tahap")
		return
	}
	RecordAuditLog(s.DB, c.UserID, "REORDER_PIPELINE_STAGES", "PipelineStage", "all", map[string]interface{}{"order": in.Keys}, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Urutan tahap disimpan"})
}
