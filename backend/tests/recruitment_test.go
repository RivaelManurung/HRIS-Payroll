package tests

import (
	"net/http"
	"testing"
)

func TestRecruitmentFlow(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM recruitment_approvals; DELETE FROM approval_workflow_steps; DELETE FROM approval_workflows`)
	e.db.Exec(`DELETE FROM offers; DELETE FROM interviews; DELETE FROM applications; DELETE FROM job_postings; DELETE FROM requisitions; DELETE FROM candidates`)
	call := func(a actor, m, p string, b map[string]interface{}) (int, map[string]interface{}) {
		return e.call(a, m, p, b)
	}

	_, rq := call(hr, "POST", "/api/admin/recruitment/requisitions", map[string]interface{}{"title": "Backend Engineer", "headcount": 2, "monthly_budget": 15000000})
	req := rq["id"].(string)
	if code, _ := call(employee, "GET", "/api/admin/recruitment/requisitions", nil); code != http.StatusForbidden {
		t.Errorf("employee: want 403 got %d", code)
	}
	if code, _ := call(hr, "POST", "/api/admin/recruitment/requisitions", map[string]interface{}{"title": "", "headcount": 0}); code != http.StatusBadRequest {
		t.Errorf("invalid requisition: want 400 got %d", code)
	}

	t.Run("a posting needs an approved requisition and only finance or admin approve", func(t *testing.T) {
		if code, _ := call(hr, "POST", "/api/admin/recruitment/postings", map[string]interface{}{"requisition_id": req, "title": "BE", "description": "d"}); code != http.StatusConflict {
			t.Errorf("unapproved: want 409 got %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/requisitions/"+req+"/move", map[string]interface{}{"status": "approved"}); code != http.StatusForbidden {
			t.Errorf("hr approving: want 403 got %d", code)
		}
		if code, _ := call(auditor, "POST", "/api/admin/recruitment/requisitions/"+req+"/move", map[string]interface{}{"status": "closed"}); code != http.StatusForbidden {
			t.Errorf("auditor closing: want 403 got %d", code)
		}
		if code, _ := call(finance, "POST", "/api/admin/recruitment/requisitions/"+req+"/move", map[string]interface{}{"status": "approved"}); code != http.StatusOK {
			t.Fatalf("finance approve: %d", code)
		}
		if code, _ := call(finance, "POST", "/api/admin/recruitment/requisitions/"+req+"/move", map[string]interface{}{"status": "rejected", "note": "Alasan yang jelas dan cukup"}); code != http.StatusConflict {
			t.Errorf("approved to rejected: want 409 got %d", code)
		}
	})

	_, po := call(hr, "POST", "/api/admin/recruitment/postings", map[string]interface{}{"requisition_id": req, "title": "BE", "description": "d"})
	_, ca := call(hr, "POST", "/api/admin/recruitment/candidates", map[string]interface{}{"name": "Sari", "email": "sari@example.com"})
	if code, _ := call(hr, "POST", "/api/admin/recruitment/candidates", map[string]interface{}{"name": "Sari 2", "email": "SARI@example.com"}); code != http.StatusConflict {
		t.Errorf("duplicate email: want 409 got %d", code)
	}
	_, ap := call(hr, "POST", "/api/admin/recruitment/applications", map[string]interface{}{"posting_id": po["id"], "candidate_id": ca["id"]})
	app := ap["id"].(string)
	if code, _ := call(hr, "POST", "/api/admin/recruitment/applications", map[string]interface{}{"posting_id": po["id"], "candidate_id": ca["id"]}); code != http.StatusConflict {
		t.Errorf("duplicate application: want 409 got %d", code)
	}
	move := func(stage string) int {
		code, _ := call(hr, "POST", "/api/admin/recruitment/applications/"+app+"/move", map[string]interface{}{"stage": stage, "reason": "tidak cocok"})
		return code
	}

	t.Run("short reasons are refused for hard-to-undo decisions", func(t *testing.T) {
		var rid string
		e.db.QueryRow(`SELECT id::text FROM requisitions LIMIT 1`).Scan(&rid)
		if code, _ := call(hr, "POST", "/api/admin/recruitment/requisitions/"+rid+"/move", map[string]interface{}{"status": "closed", "note": "habis"}); code != http.StatusBadRequest {
			t.Errorf("closing with a 5 character reason: want 400 got %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/applications/"+app+"/move", map[string]interface{}{"stage": "rejected", "reason": "kurang"}); code != http.StatusBadRequest {
			t.Errorf("rejecting a candidate with a short reason: want 400 got %d", code)
		}
	})

	t.Run("pipeline cannot skip stages", func(t *testing.T) {
		if move("offer") != http.StatusConflict || move("hired") != http.StatusConflict {
			t.Error("skipping stages must be refused")
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/interviews", map[string]interface{}{"application_id": app, "scheduled_at": "2026-12-01 10:00", "interviewer": "Andi"}); code != http.StatusConflict {
			t.Errorf("interview before screening: want 409 got %d", code)
		}
		if move("screening") != http.StatusOK {
			t.Fatal("screening")
		}
		code, iv := call(hr, "POST", "/api/admin/recruitment/interviews", map[string]interface{}{"application_id": app, "scheduled_at": "2026-12-01 10:00", "interviewer": "Andi"})
		if code != http.StatusCreated {
			t.Fatalf("interview: %d", code)
		}
		ivPath := "/api/admin/recruitment/interviews/" + iv["id"].(string)
		_, detail := call(hr, "GET", ivPath, nil)
		crit := detail["criteria"].([]interface{})
		if len(crit) != 5 {
			t.Fatalf("default criteria = %d want 5", len(crit))
		}
		full := map[string]interface{}{}
		for i, c := range crit {
			full[c.(map[string]interface{})["id"].(string)] = 3 + i%3 // 3,4,5,3,4
		}
		score := func(scores map[string]interface{}, rec string) int {
			code, _ := call(hr, "PUT", ivPath+"/score", map[string]interface{}{"scores": scores, "recommendation": rec})
			return code
		}
		if score(map[string]interface{}{}, "proceed") != http.StatusBadRequest {
			t.Error("no ratings: want 400")
		}
		partial := map[string]interface{}{}
		for k, v := range full {
			partial[k] = v
			break
		}
		if score(partial, "proceed") != http.StatusBadRequest {
			t.Error("a criterion left unrated: want 400")
		}
		if score(full, "hire") != http.StatusBadRequest {
			t.Error("unknown recommendation: want 400")
		}
		bad := map[string]interface{}{}
		for k := range full {
			bad[k] = 9
		}
		if score(bad, "proceed") != http.StatusBadRequest {
			t.Error("rating 9: want 400")
		}
		if score(full, "proceed") != http.StatusOK {
			t.Fatal("scorecard")
		}
		_, saved := call(hr, "GET", ivPath, nil)
		if saved["score"] != "3.80" || saved["recommendation"] != "proceed" {
			t.Errorf("average of 3,4,5,3,4 = 3.80, got %v / %v", saved["score"], saved["recommendation"])
		}
		if code, _ := call(auditor, "PUT", ivPath+"/score", map[string]interface{}{"scores": full, "recommendation": "proceed"}); code != http.StatusForbidden {
			t.Errorf("auditor scoring: want 403 got %d", code)
		}
		if move("interview") != http.StatusOK || move("offer") != http.StatusOK {
			t.Fatal("advance to offer")
		}
	})

	t.Run("offer rules and hiring", func(t *testing.T) {
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers", map[string]interface{}{"application_id": app, "monthly_salary": 0, "start_date": dayOffset(10)}); code != http.StatusBadRequest {
			t.Errorf("zero salary: want 400 got %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers", map[string]interface{}{"application_id": app, "monthly_salary": 14000000, "start_date": dayOffset(-2)}); code != http.StatusBadRequest {
			t.Errorf("past start: want 400 got %d", code)
		}
		code, of := call(hr, "POST", "/api/admin/recruitment/offers", map[string]interface{}{"application_id": app, "monthly_salary": 14000000, "start_date": dayOffset(10)})
		if code != http.StatusCreated {
			t.Fatalf("offer: %d", code)
		}
		oid := of["id"].(string)
		var number string
		e.db.QueryRow(`SELECT letter_number FROM offers WHERE id = $1::uuid`, oid).Scan(&number)
		if len(number) != len("OFR/2026/0001") || number[:4] != "OFR/" {
			t.Errorf("letter number = %q", number)
		}
		if code, _ := call(hr, "GET", "/api/admin/recruitment/offers/"+oid+"/letter", nil); code != http.StatusOK {
			t.Errorf("offer letter: want 200 got %d", code)
		}
		if code, _ := call(employee, "GET", "/api/admin/recruitment/offers/"+oid+"/letter", nil); code != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers", map[string]interface{}{"application_id": app, "monthly_salary": 14000000, "start_date": dayOffset(10)}); code != http.StatusConflict {
			t.Errorf("second live offer: want 409 got %d", code)
		}
		if move("hired") != http.StatusConflict {
			t.Error("cannot hire before the offer is accepted")
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "sent"}); code != http.StatusForbidden {
			t.Errorf("hr sending: want 403 got %d", code)
		}
		if code, _ := call(finance, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "sent"}); code != http.StatusOK {
			t.Fatalf("send: %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "declined", "category": "salary"}); code != http.StatusBadRequest {
			t.Errorf("declining without a reason: want 400 got %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "declined", "note": "x"}); code != http.StatusBadRequest {
			t.Errorf("declining without a category: want 400 got %d", code)
		}
		_, detail := call(hr, "GET", "/api/admin/recruitment/offers/"+oid, nil)
		if detail["status"] != "sent" {
			t.Errorf("a refused decision must not change the offer: %v", detail["status"])
		}
		if code, _ := call(finance, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "accepted"}); code != http.StatusForbidden {
			t.Errorf("finance accepting: want 403 got %d", code)
		}
		if code, _ := call(hr, "POST", "/api/admin/recruitment/offers/"+oid+"/move", map[string]interface{}{"status": "accepted", "note": "Setuju dengan semua ketentuan"}); code != http.StatusOK {
			t.Fatalf("accept: %d", code)
		}
		_, done := call(hr, "GET", "/api/admin/recruitment/offers/"+oid, nil)
		if done["response_note"] != "Setuju dengan semua ketentuan" || done["responded_by"] == "" {
			t.Errorf("the acceptance and who recorded it must be kept: %v", done)
		}
		if move("hired") != http.StatusOK {
			t.Error("hire after acceptance")
		}
		if move("rejected") != http.StatusConflict {
			t.Error("a hired candidate cannot be rejected")
		}
	})

	t.Run("manpower plan", func(t *testing.T) {
		var dept string
		e.db.QueryRow(`SELECT id::text FROM departments WHERE company_id = $1 LIMIT 1`, companyID).Scan(&dept)
		if dept == "" {
			t.Skip("no department")
		}
		if code, _ := call(hr, "PUT", "/api/admin/recruitment/manpower", map[string]interface{}{"year": 2027, "department_id": dept, "planned_headcount": -1}); code != http.StatusBadRequest {
			t.Errorf("negative plan: want 400 got %d", code)
		}
		for i := 0; i < 2; i++ {
			if code, _ := call(hr, "PUT", "/api/admin/recruitment/manpower", map[string]interface{}{"year": 2027, "department_id": dept, "planned_headcount": 5 + i}); code != http.StatusOK {
				t.Errorf("save %d: got %d", i, code)
			}
		}
		var n int
		e.db.QueryRow(`SELECT COUNT(*) FROM manpower_plans WHERE year = 2027 AND department_id = $1::uuid`, dept).Scan(&n)
		if n != 1 {
			t.Errorf("saving twice must update, got %d rows", n)
		}
	})
}

func TestInterviewerSeesOnlyAssignedInterviews(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM recruitment_approvals; DELETE FROM approval_workflow_steps; DELETE FROM approval_workflows`)
	e.db.Exec(`DELETE FROM offers; DELETE FROM interviews; DELETE FROM applications; DELETE FROM job_postings; DELETE FROM requisitions; DELETE FROM candidates`)
	e.grant("Employee", "recruitment.interview")
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM role_permissions WHERE permission = 'recruitment.interview' AND role_id = $1`, e.roleID("Employee"))
	})

	_, rq := e.call(hr, "POST", "/api/admin/recruitment/requisitions", map[string]interface{}{"title": "Analis", "headcount": 1, "monthly_budget": 9000000})
	e.call(finance, "POST", "/api/admin/recruitment/requisitions/"+rq["id"].(string)+"/move", map[string]interface{}{"status": "approved"})
	_, po := e.call(hr, "POST", "/api/admin/recruitment/postings", map[string]interface{}{"requisition_id": rq["id"], "title": "Lowongan Analis", "description": "d"})
	_, ca := e.call(hr, "POST", "/api/admin/recruitment/candidates", map[string]interface{}{"name": "Lina", "email": "lina@example.com"})
	_, ap := e.call(hr, "POST", "/api/admin/recruitment/applications", map[string]interface{}{"posting_id": po["id"], "candidate_id": ca["id"]})
	e.call(hr, "POST", "/api/admin/recruitment/applications/"+ap["id"].(string)+"/move", map[string]interface{}{"stage": "screening"})

	mine := func(userID string) string {
		code, iv := e.call(hr, "POST", "/api/admin/recruitment/interviews", map[string]interface{}{"application_id": ap["id"], "scheduled_at": "2026-12-01 10:00", "interviewer_user_id": userID})
		id, _ := iv["id"].(string)
		if id == "" {
			t.Logf("create interview: %d %v (user %s)", code, iv, userID)
		}
		return id
	}
	if code, _ := e.call(hr, "POST", "/api/admin/recruitment/interviews", map[string]interface{}{"application_id": ap["id"], "scheduled_at": "2026-12-01 10:00", "interviewer_user_id": "00000000-0000-0000-0000-000000000000"}); code != http.StatusBadRequest {
		t.Errorf("unknown interviewer: want 400 got %d", code)
	}
	assigned, other := mine(employee.userID), mine(otherEmp.userID)
	if assigned == "" || other == "" {
		t.Fatal("interviews not created")
	}

	_, list := e.callList(employee, "/api/portal/interviews")
	if len(list) != 1 || list[0]["id"] != assigned {
		t.Errorf("an interviewer sees only their own interview: %v", list)
	}
	if code, _ := e.call(employee, "GET", "/api/portal/interviews/"+other, nil); code != http.StatusNotFound {
		t.Errorf("someone else's interview: want 404 got %d", code)
	}
	_, detail := e.call(employee, "GET", "/api/portal/interviews/"+assigned, nil)
	scores := map[string]interface{}{}
	for _, c := range detail["criteria"].([]interface{}) {
		scores[c.(map[string]interface{})["id"].(string)] = 4
	}
	body := map[string]interface{}{"scores": scores, "recommendation": "proceed", "feedback": "Baik"}
	if code, _ := e.call(employee, "PUT", "/api/portal/interviews/"+other+"/score", body); code != http.StatusNotFound {
		t.Errorf("scoring someone else's interview: want 404 got %d", code)
	}
	if code, _ := e.call(employee, "PUT", "/api/portal/interviews/"+assigned+"/score", body); code != http.StatusOK {
		t.Errorf("scoring the assigned interview: got %d", code)
	}
	if code, _ := e.call(auditor, "GET", "/api/portal/interviews", nil); code != http.StatusForbidden {
		t.Errorf("without recruitment.interview: want 403 got %d", code)
	}

	t.Run("peer scores stay hidden unless the company allows them and the viewer has scored", func(t *testing.T) {
		t.Cleanup(func() { e.db.Exec(`DELETE FROM company_settings WHERE key = 'interview.peer_scores_visible'`) })
		e.call(hr, "PUT", "/api/admin/settings", map[string]interface{}{"values": map[string]interface{}{"interview.peer_scores_visible": true}})
		if code, _ := e.call(otherEmp, "GET", "/api/portal/interviews/"+other, nil); code != http.StatusForbidden && code != http.StatusOK {
			t.Fatalf("other interviewer: %d", code)
		}
		_, seen := e.call(otherEmp, "GET", "/api/portal/interviews/"+other, nil)
		if _, leaked := seen["peers"]; leaked {
			t.Error("peers shown before the viewer submitted their own result")
		}
		e.call(otherEmp, "PUT", "/api/portal/interviews/"+other+"/score", body)
		_, after := e.call(otherEmp, "GET", "/api/portal/interviews/"+other, nil)
		peers, _ := after["peers"].([]interface{})
		if len(peers) != 1 {
			t.Errorf("after scoring with the setting on: want 1 peer, got %v", after["peers"])
		}
		e.db.Exec(`DELETE FROM company_settings WHERE key = 'interview.peer_scores_visible'`)
		_, off := e.call(otherEmp, "GET", "/api/portal/interviews/"+other, nil)
		if _, leaked := off["peers"]; leaked {
			t.Error("peers shown while the setting is off")
		}
	})
}
