package tests

import (
	"net/http"
	"testing"
)

func TestRecruitmentApprovalWorkflow(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM recruitment_approvals; DELETE FROM approval_workflow_steps; DELETE FROM approval_workflows`)
	e.db.Exec(`DELETE FROM offers; DELETE FROM interviews; DELETE FROM applications; DELETE FROM job_postings; DELETE FROM requisitions; DELETE FROM candidates`)
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM recruitment_approvals; DELETE FROM approval_workflow_steps; DELETE FROM approval_workflows`)
	})
	financeRole, adminRole := e.roleID("Finance"), e.roleID("Super Admin")
	step := func(role, label string) map[string]interface{} {
		return map[string]interface{}{"approver_type": "role", "role_id": role, "label": label}
	}
	wf := func(a actor, body map[string]interface{}) (int, map[string]interface{}) {
		return e.call(a, "POST", "/api/admin/recruitment/workflows", body)
	}

	t.Run("defining workflows", func(t *testing.T) {
		good := map[string]interface{}{"kind": "requisition", "name": "Standar", "steps": []interface{}{step(financeRole, "Finance"), step(adminRole, "Direksi")}}
		if code, _ := wf(finance, good); code != http.StatusForbidden {
			t.Errorf("finance holds no settings.manage: want 403 got %d", code)
		}
		if code, out := wf(admin, good); code != http.StatusOK {
			t.Fatalf("create: %d %v", code, out)
		}
		if code, _ := wf(admin, good); code != http.StatusConflict {
			t.Errorf("duplicate name: want 409 got %d", code)
		}
		for i, bad := range []map[string]interface{}{
			{"kind": "requisition", "name": "Kosong", "steps": []interface{}{}},
			{"kind": "other", "name": "X", "steps": []interface{}{step(financeRole, "F")}},
			{"kind": "requisition", "name": "Role palsu", "steps": []interface{}{step("00000000-0000-0000-0000-000000000000", "F")}},
			{"kind": "requisition", "name": "Tanpa nama tahap", "steps": []interface{}{step(financeRole, "")}},
		} {
			if code, _ := wf(admin, bad); code != http.StatusBadRequest {
				t.Errorf("bad workflow %d: want 400 got %d", i, code)
			}
		}
	})

	_, rq := e.call(hr, "POST", "/api/admin/recruitment/requisitions", map[string]interface{}{"title": "Analis", "headcount": 1, "monthly_budget": 9000000})
	req := rq["id"].(string)
	base := "/api/admin/recruitment/approvals/requisition/" + req

	t.Run("a requisition follows the chain in order", func(t *testing.T) {
		_, info := e.call(hr, "GET", base, nil)
		if len(info["steps"].([]interface{})) != 2 || info["can_decide"] != false {
			t.Fatalf("submitter sees two steps and cannot decide: %v", info)
		}
		if code, _ := e.call(finance, "POST", "/api/admin/recruitment/requisitions/"+req+"/move", map[string]interface{}{"status": "approved"}); code != http.StatusConflict {
			t.Errorf("the plain approve path must be closed for governed records: got %d", code)
		}
		if code, _ := e.call(admin, "POST", base+"/decide", map[string]interface{}{"decision": "approve"}); code != http.StatusForbidden {
			t.Errorf("step 2 holder cannot jump the queue: got %d", code)
		}
		if code, _ := e.call(hr, "POST", base+"/decide", map[string]interface{}{"decision": "approve"}); code != http.StatusForbidden {
			t.Errorf("the submitter cannot approve: got %d", code)
		}
		if code, _ := e.call(finance, "POST", base+"/decide", map[string]interface{}{"decision": "approve"}); code != http.StatusOK {
			t.Fatalf("step 1: %d", code)
		}
		var status string
		e.db.QueryRow(`SELECT status FROM requisitions WHERE id = $1::uuid`, req).Scan(&status)
		if status != "draft" {
			t.Errorf("still waiting for step 2, status = %s", status)
		}
		if code, _ := e.call(admin, "POST", base+"/decide", map[string]interface{}{"decision": "approve"}); code != http.StatusOK {
			t.Fatalf("step 2: %d", code)
		}
		e.db.QueryRow(`SELECT status FROM requisitions WHERE id = $1::uuid`, req).Scan(&status)
		if status != "approved" {
			t.Errorf("all steps approved: status = %s", status)
		}
		if code, _ := e.call(admin, "POST", base+"/decide", map[string]interface{}{"decision": "approve"}); code != http.StatusConflict {
			t.Errorf("deciding twice: want 409 got %d", code)
		}
	})

	t.Run("a rejection needs a reason and ends the requisition", func(t *testing.T) {
		_, r2 := e.call(hr, "POST", "/api/admin/recruitment/requisitions", map[string]interface{}{"title": "Staf", "headcount": 1, "monthly_budget": 5000000})
		p := "/api/admin/recruitment/approvals/requisition/" + r2["id"].(string) + "/decide"
		if code, _ := e.call(finance, "POST", p, map[string]interface{}{"decision": "reject"}); code != http.StatusBadRequest {
			t.Errorf("no reason: want 400 got %d", code)
		}
		if code, _ := e.call(finance, "POST", p, map[string]interface{}{"decision": "reject", "note": "Anggaran penuh"}); code != http.StatusOK {
			t.Fatalf("reject: %d", code)
		}
		var status string
		e.db.QueryRow(`SELECT status FROM requisitions WHERE id = $1::uuid`, r2["id"]).Scan(&status)
		if status != "rejected" {
			t.Errorf("status = %s", status)
		}
	})

	t.Run("an offer cannot be sent before its chain is approved", func(t *testing.T) {
		if code, _ := wf(admin, map[string]interface{}{"kind": "offer", "name": "Penawaran", "steps": []interface{}{step(financeRole, "Finance")}}); code != http.StatusOK {
			t.Fatal("offer workflow")
		}
		_, po := e.call(hr, "POST", "/api/admin/recruitment/postings", map[string]interface{}{"requisition_id": req, "title": "Lowongan Analis", "description": "d"})
		_, ca := e.call(hr, "POST", "/api/admin/recruitment/candidates", map[string]interface{}{"name": "Dewi", "email": "dewi@example.com"})
		_, ap := e.call(hr, "POST", "/api/admin/recruitment/applications", map[string]interface{}{"posting_id": po["id"], "candidate_id": ca["id"]})
		for _, st := range []string{"screening", "interview", "offer"} {
			e.call(hr, "POST", "/api/admin/recruitment/applications/"+ap["id"].(string)+"/move", map[string]interface{}{"stage": st})
		}
		_, of := e.call(hr, "POST", "/api/admin/recruitment/offers", map[string]interface{}{"application_id": ap["id"], "monthly_salary": 12000000, "start_date": dayOffset(14)})
		oid := of["id"].(string)
		if code, _ := e.call(hr, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "sent"}); code != http.StatusConflict {
			t.Errorf("unapproved offer: want 409 got %d", code)
		}
		if code, _ := e.call(finance, "POST", "/api/admin/recruitment/approvals/offer/"+oid+"/decide", map[string]interface{}{"decision": "approve"}); code != http.StatusOK {
			t.Fatalf("approve offer: %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "sent"}); code != http.StatusOK {
			t.Errorf("approved offer can be sent by HR: got %d", code)
		}
	})
}
