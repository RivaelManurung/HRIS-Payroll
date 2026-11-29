package tests

import (
	"net/http"
	"testing"
)

func TestCustomPipeline(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM recruitment_approvals; DELETE FROM approval_workflow_steps; DELETE FROM approval_workflows`)
	e.db.Exec(`DELETE FROM offers; DELETE FROM interviews; DELETE FROM application_events; DELETE FROM applications; DELETE FROM job_postings; DELETE FROM requisitions; DELETE FROM candidates`)
	cleanup := func() {
		e.db.Exec(`DELETE FROM pipeline_stage_actors; DELETE FROM pipeline_stage_rules`)
		e.db.Exec(`DELETE FROM application_events; DELETE FROM applications`)
		e.db.Exec(`DELETE FROM pipeline_stages WHERE key IN ('psikotes', 'tes_teknis')`)
		e.db.Exec(`UPDATE pipeline_stages SET position = CASE key WHEN 'applied' THEN 1 WHEN 'screening' THEN 2 WHEN 'interview' THEN 3 WHEN 'offer' THEN 4 WHEN 'hired' THEN 5 ELSE 6 END, is_active = TRUE`)
		e.db.Exec(`DELETE FROM company_settings WHERE key = 'pipeline.allow_skip'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	_, rq := e.call(hr, "POST", "/api/admin/recruitment/requisitions", map[string]interface{}{"title": "Analis", "headcount": 1, "monthly_budget": 9000000})
	e.call(finance, "POST", "/api/admin/recruitment/requisitions/"+rq["id"].(string)+"/move", map[string]interface{}{"status": "approved"})
	_, po := e.call(hr, "POST", "/api/admin/recruitment/postings", map[string]interface{}{"requisition_id": rq["id"], "title": "Lowongan Analis", "description": "d"})
	_, ca := e.call(hr, "POST", "/api/admin/recruitment/candidates", map[string]interface{}{"name": "Maya", "email": "maya@example.com"})
	_, ap := e.call(hr, "POST", "/api/admin/recruitment/applications", map[string]interface{}{"posting_id": po["id"], "candidate_id": ca["id"]})
	app := ap["id"].(string)
	move := func(a actor, stage, note string) int {
		c, _ := e.call(a, "POST", "/api/admin/recruitment/applications/"+app+"/move", map[string]interface{}{"stage": stage, "note": note})
		return c
	}
	keys := func() []string {
		_, list := e.callList(hr, "/api/admin/recruitment/stage-rules")
		out := []string{}
		for _, s := range list {
			out = append(out, s["stage"].(string))
		}
		return out
	}

	t.Run("a tenant adds a stage and it sits where asked", func(t *testing.T) {
		if code, _ := e.call(auditor, "POST", "/api/admin/recruitment/stages", map[string]interface{}{"key": "psikotes", "name": "Psikotes", "kind": "normal", "after": "screening"}); code != http.StatusForbidden {
			t.Errorf("auditor lacks settings.manage: want 403 got %d", code)
		}
		for name, body := range map[string]map[string]interface{}{
			"hired kind": {"key": "diterima2", "name": "Diterima", "kind": "hired"}, "bad key": {"key": "Psi Kotes", "name": "X", "kind": "normal"}, "empty name": {"key": "psikotes", "name": " ", "kind": "normal"},
		} {
			if code, _ := e.call(admin, "POST", "/api/admin/recruitment/stages", body); code != http.StatusBadRequest {
				t.Errorf("%s: want 400 got %d", name, code)
			}
		}
		if code, _ := e.call(admin, "POST", "/api/admin/recruitment/stages", map[string]interface{}{"key": "psikotes", "name": "Psikotes", "kind": "normal", "after": "screening"}); code != http.StatusCreated {
			t.Fatalf("create: %d", code)
		}
		if code, _ := e.call(admin, "POST", "/api/admin/recruitment/stages", map[string]interface{}{"key": "psikotes", "name": "Lagi", "kind": "normal"}); code != http.StatusConflict {
			t.Errorf("duplicate key: want 409 got %d", code)
		}
		got := keys()
		want := []string{"applied", "screening", "psikotes", "interview", "offer", "hired", "rejected"}
		for i := range want {
			if i >= len(got) || got[i] != want[i] {
				t.Fatalf("order = %v want %v", got, want)
			}
		}
	})

	t.Run("candidates walk the custom pipeline in order", func(t *testing.T) {
		if move(hr, "psikotes", "") != http.StatusConflict {
			t.Error("skipping screening: want 409")
		}
		if move(hr, "screening", "") != http.StatusOK {
			t.Fatal("screening")
		}
		if move(hr, "interview", "") != http.StatusConflict {
			t.Error("skipping the custom stage: want 409")
		}
		if move(hr, "psikotes", "") != http.StatusOK {
			t.Fatal("psikotes")
		}
		_, detail := e.call(hr, "GET", "/api/admin/recruitment/applications/"+app, nil)
		if len(detail["events"].([]interface{})) != 2 {
			t.Errorf("every move is recorded: %v", detail["events"])
		}
	})

	t.Run("a tenant makes a note required and limits who may move candidates in", func(t *testing.T) {
		rule := func(stage string, mode string, min int, actors []map[string]interface{}) int {
			c, _ := e.call(admin, "PUT", "/api/admin/recruitment/stage-rules/"+stage, map[string]interface{}{"note_mode": mode, "min_length": min, "actors": actors})
			return c
		}
		if rule("interview", "required", 15, nil) != http.StatusOK {
			t.Fatal("save rule")
		}
		if move(hr, "interview", "singkat") != http.StatusBadRequest {
			t.Error("a note shorter than the minimum: want 400")
		}
		if rule("rejected", "optional", 10, nil) != http.StatusBadRequest {
			t.Error("rejection can never become optional")
		}
		if rule("nope", "required", 10, nil) != http.StatusNotFound {
			t.Error("unknown stage: want 404")
		}
		// only the named user may move candidates into interview
		if rule("interview", "required", 15, []map[string]interface{}{{"type": "user", "id": finance.userID}}) != http.StatusOK {
			t.Fatal("save actors")
		}
		if move(hr, "interview", "Lolos tes psikotes dengan baik") != http.StatusForbidden {
			t.Error("hr is no longer allowed: want 403")
		}
		if move(finance, "interview", "Lolos tes psikotes dengan baik") != http.StatusOK {
			t.Error("the named user may move the candidate")
		}
	})

	t.Run("stages can be reordered and switched off only when empty", func(t *testing.T) {
		if code, _ := e.call(admin, "PUT", "/api/admin/recruitment/stages/interview", map[string]interface{}{"name": "Interview", "is_active": false}); code != http.StatusConflict {
			t.Errorf("a stage holding a candidate: want 409 got %d", code)
		}
		if code, _ := e.call(admin, "PUT", "/api/admin/recruitment/stages/hired", map[string]interface{}{"name": "Diterima", "is_active": false}); code != http.StatusBadRequest {
			t.Errorf("hired cannot be switched off: want 400 got %d", code)
		}
		if code, _ := e.call(admin, "PUT", "/api/admin/recruitment/stages/order", map[string]interface{}{"keys": []string{"psikotes", "screening"}}); code != http.StatusBadRequest {
			t.Errorf("an incomplete order: want 400 got %d", code)
		}
		if code, _ := e.call(admin, "PUT", "/api/admin/recruitment/stages/order", map[string]interface{}{"keys": []string{"psikotes", "screening", "interview", "offer"}}); code != http.StatusOK {
			t.Fatalf("reorder: %d", code)
		}
		got := keys()
		if got[1] != "psikotes" || got[2] != "screening" || got[len(got)-1] != "rejected" {
			t.Errorf("order = %v", got)
		}
		if code, _ := e.call(admin, "PUT", "/api/admin/recruitment/stages/psikotes", map[string]interface{}{"name": "Psikotes Online"}); code != http.StatusOK {
			t.Errorf("rename: %d", code)
		}
	})
}
