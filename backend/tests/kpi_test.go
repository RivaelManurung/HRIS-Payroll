package tests

import (
	"net/http"
	"testing"
)

const kpiCompany = "20000000-0000-0000-0000-000000000001"

func kpiCleanup(e *env) {
	// results are append-only; the replica role lets the cascade through for test cleanup only
	tx, err := e.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.Exec(`DELETE FROM kpi_results; DELETE FROM kpi_scores; DELETE FROM kpi_assignments; DELETE FROM kpi_cycles; DELETE FROM kpi_template_items; DELETE FROM kpi_templates`)
	tx.Exec(`DELETE FROM disciplinary_cases WHERE employee_external_id = 'EMP-001'`)
	tx.Commit()
}

func TestKpiCycleWithDisciplinePenalty(t *testing.T) {
	e := newEnv(t)
	kpiCleanup(e)
	t.Cleanup(func() { kpiCleanup(e) })
	e.db.Exec(`INSERT INTO employee_snapshots (company_id, employee_external_id, name, join_date, employment_status, ptkp_status) SELECT $1, 'EMP-001', 'Eko Karyawan', '2024-01-01', 'PERMANENT', 'TK/0'
		WHERE NOT EXISTS (SELECT 1 FROM employee_snapshots WHERE employee_external_id = 'EMP-001' AND period_id IS NULL)`, kpiCompany)
	e.db.Exec(`INSERT INTO supervisor_mappings (company_id, employee_external_id, supervisor_external_id) VALUES ($1, 'EMP-001', 'EMP-SUP-01') ON CONFLICT (company_id, employee_external_id) DO UPDATE SET supervisor_external_id = 'EMP-SUP-01'`, kpiCompany)
	e.db.Exec(`UPDATE kpi_penalty_rules SET points = CASE kind WHEN 'verbal' THEN 2 WHEN 'sp1' THEN 5 WHEN 'sp2' THEN 10 ELSE 20 END, blocks_bonus = kind IN ('sp2','sp3')`)

	items := []map[string]interface{}{
		{"indicator": "Penjualan", "unit": "Rp", "target_value": 100, "weight": 60, "scoring_type": "higher_better"},
		{"indicator": "Kehadiran", "unit": "%", "target_value": 95, "weight": 40, "scoring_type": "higher_better"},
	}

	t.Run("only managers create templates and cycles, and weights must total 100", func(t *testing.T) {
		if code, _ := e.call(supervisor, "POST", "/api/admin/kpi/templates", map[string]interface{}{"name": "Staf", "items": items}); code != http.StatusForbidden {
			t.Errorf("supervisor: want 403 got %d", code)
		}
		bad := []map[string]interface{}{{"indicator": "A", "unit": "%", "target_value": 1, "weight": 50, "scoring_type": "exact"}}
		if code, _ := e.call(hr, "POST", "/api/admin/kpi/templates", map[string]interface{}{"name": "Salah", "items": bad}); code != http.StatusBadRequest {
			t.Errorf("weights 50: want 400 got %d", code)
		}
	})

	_, tpl := e.call(hr, "POST", "/api/admin/kpi/templates", map[string]interface{}{"name": "Staf", "items": items})
	_, cyc := e.call(hr, "POST", "/api/admin/kpi/cycles", map[string]interface{}{"name": "KPI 2026", "period_type": "annual", "year": 2026})
	cycle := cyc["id"].(string)

	if code, _ := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/advance", nil); code != http.StatusConflict {
		t.Errorf("starting an empty cycle: want 409 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/assign", map[string]interface{}{"template_id": tpl["id"], "employee_ids": []string{"NOPE-1"}}); code != http.StatusBadRequest {
		t.Errorf("unknown employee: want 400 got %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/assign", map[string]interface{}{"template_id": tpl["id"], "employee_ids": []string{"EMP-001"}}); code != http.StatusOK {
		t.Fatalf("assign: %d", code)
	}
	_, detail := e.call(hr, "GET", "/api/admin/kpi/cycles/"+cycle, nil)
	aid := detail["assignments"].([]interface{})[0].(map[string]interface{})["id"].(string)
	if code, _ := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/advance", nil); code != http.StatusOK {
		t.Fatal("start self assessment")
	}

	scoresOf := func(a actor) []interface{} {
		_, d := e.call(a, "GET", "/api/portal/kpi/assignments/"+aid, nil)
		return d["items"].([]interface{})
	}
	payload := func(field string, v1, v2 float64) map[string]interface{} {
		its := scoresOf(hr)
		return map[string]interface{}{"scores": []map[string]interface{}{
			{"id": its[0].(map[string]interface{})["id"], field: v1, "actual_value": 80},
			{"id": its[1].(map[string]interface{})["id"], field: v2, "actual_value": 90},
		}}
	}

	t.Run("self assessment belongs to the owner alone", func(t *testing.T) {
		if code, _ := e.call(otherEmp, "GET", "/api/portal/kpi/assignments/"+aid, nil); code != http.StatusNotFound {
			t.Errorf("a stranger sees it: want 404 got %d", code)
		}
		if code, _ := e.call(supervisor, "PUT", "/api/portal/kpi/assignments/"+aid+"/self", payload("self_score", 80, 80)); code != http.StatusForbidden {
			t.Errorf("supervisor filling self assessment: want 403 got %d", code)
		}
		if code, _ := e.call(employee, "PUT", "/api/portal/kpi/assignments/"+aid+"/self", payload("self_score", 120, 80)); code != http.StatusBadRequest {
			t.Errorf("score 120: want 400 got %d", code)
		}
		partial := payload("self_score", 80, 80)
		partial["scores"] = partial["scores"].([]map[string]interface{})[:1]
		if code, _ := e.call(employee, "PUT", "/api/portal/kpi/assignments/"+aid+"/self", partial); code != http.StatusBadRequest {
			t.Errorf("one indicator only: want 400 got %d", code)
		}
		if code, _ := e.call(employee, "PUT", "/api/portal/kpi/assignments/"+aid+"/self", payload("self_score", 85, 80)); code != http.StatusOK {
			t.Fatalf("self score: %d", code)
		}
	})

	t.Run("supervisor review only in its stage, never for oneself", func(t *testing.T) {
		if code, _ := e.call(supervisor, "PUT", "/api/portal/kpi/assignments/"+aid+"/review", payload("supervisor_score", 90, 80)); code != http.StatusForbidden {
			t.Errorf("review during self stage: want 403 got %d", code)
		}
		e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/advance", nil)
		if code, _ := e.call(employee, "PUT", "/api/portal/kpi/assignments/"+aid+"/review", payload("supervisor_score", 100, 100)); code != http.StatusForbidden {
			t.Errorf("employee scoring themselves as supervisor: want 403 got %d", code)
		}
		if code, _ := e.call(employee, "PUT", "/api/portal/kpi/assignments/"+aid+"/self", payload("self_score", 100, 100)); code != http.StatusForbidden {
			t.Errorf("editing self assessment after its stage: want 403 got %d", code)
		}
		if code, _ := e.call(supervisor, "PUT", "/api/portal/kpi/assignments/"+aid+"/review", payload("supervisor_score", 90, 80)); code != http.StatusOK {
			t.Fatalf("supervisor review: %d", code)
		}
	})

	t.Run("the employee cannot see the supervisor's score before the result", func(t *testing.T) {
		for _, it := range scoresOf(employee) {
			if _, leaked := it.(map[string]interface{})["supervisor_score"]; leaked {
				t.Error("supervisor_score leaked to the employee")
			}
		}
	})

	// 90*0.6 + 80*0.4 = 86
	e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/advance", nil)

	t.Run("calibration needs a reason and a valid score", func(t *testing.T) {
		if code, _ := e.call(supervisor, "POST", "/api/admin/kpi/assignments/"+aid+"/calibrate", map[string]interface{}{"score": 80, "reason": "Disesuaikan dengan rata-rata divisi"}); code != http.StatusForbidden {
			t.Errorf("supervisor calibrating: want 403 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/kpi/assignments/"+aid+"/calibrate", map[string]interface{}{"score": 80, "reason": "pendek"}); code != http.StatusBadRequest {
			t.Errorf("short reason: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/kpi/assignments/"+aid+"/calibrate", map[string]interface{}{"score": 101, "reason": "Disesuaikan dengan rata-rata divisi"}); code != http.StatusBadRequest {
			t.Errorf("score 101: want 400 got %d", code)
		}
	})

	// an active SP2 (-10, blocks bonus) falls in the cycle year
	if code, _ := e.call(hr, "POST", "/api/admin/discipline", map[string]interface{}{"employee_external_id": "EMP-001", "kind": "sp1", "issued_date": "2026-02-01", "violation": "Terlambat berulang"}); code != http.StatusCreated {
		t.Fatalf("sp1: %d", code)
	}
	if code, _ := e.call(hr, "POST", "/api/admin/discipline", map[string]interface{}{"employee_external_id": "EMP-001", "kind": "sp2", "issued_date": "2026-03-01", "violation": "Mangkir tanpa keterangan"}); code != http.StatusCreated {
		t.Fatalf("sp2: %d", code)
	}

	t.Run("finalizing applies the warning penalties and freezes the result", func(t *testing.T) {
		if code, _ := e.call(supervisor, "POST", "/api/admin/kpi/cycles/"+cycle+"/finalize", nil); code != http.StatusForbidden {
			t.Errorf("supervisor finalize: want 403 got %d", code)
		}
		if code, body := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/finalize", nil); code != http.StatusOK {
			t.Fatalf("finalize: %d %v", code, body)
		}
		if code, _ := e.call(hr, "POST", "/api/admin/kpi/cycles/"+cycle+"/finalize", nil); code != http.StatusConflict {
			t.Errorf("finalizing twice: want 409 got %d", code)
		}
		_, d := e.call(employee, "GET", "/api/portal/kpi/assignments/"+aid, nil)
		res := d["result"].(map[string]interface{})
		// 86 raw - (5 + 10) = 71 -> grade C; SP2 blocks the bonus
		if res["raw_score"].(float64) != 86 || res["final_score"].(float64) != 71 || res["penalty_points"].(float64) != 15 {
			t.Errorf("result = %v", res)
		}
		if res["grade"] != "C" || res["bonus_blocked"] != true || res["bonus_multiplier"].(float64) != 0 {
			t.Errorf("grade/bonus = %v", res)
		}
	})

	t.Run("a finalized result cannot be changed or deleted", func(t *testing.T) {
		if _, err := e.db.Exec(`UPDATE kpi_results SET grade = 'A'`); err == nil {
			t.Error("UPDATE on kpi_results succeeded")
		}
		if _, err := e.db.Exec(`DELETE FROM kpi_results`); err == nil {
			t.Error("DELETE on kpi_results succeeded")
		}
		if _, err := e.db.Exec(`TRUNCATE kpi_results`); err == nil {
			t.Error("TRUNCATE on kpi_results succeeded")
		}
		if code, _ := e.call(supervisor, "PUT", "/api/portal/kpi/assignments/"+aid+"/review", payload("supervisor_score", 100, 100)); code != http.StatusForbidden {
			t.Errorf("editing after finalize: want 403 got %d", code)
		}
	})

	t.Run("grade scales must stay whole", func(t *testing.T) {
		if code, _ := e.call(hr, "PUT", "/api/admin/kpi/settings/scales", map[string]interface{}{"scales": []map[string]interface{}{{"score_min": 0, "score_max": 50, "grade": "E", "bonus_multiplier": 0}}}); code != http.StatusBadRequest {
			t.Errorf("scale ending at 50: want 400 got %d", code)
		}
		if code, _ := e.call(hr, "PUT", "/api/admin/kpi/settings/penalties", map[string]interface{}{"penalties": []map[string]interface{}{{"kind": "sp1", "points": 5}}}); code != http.StatusBadRequest {
			t.Errorf("penalties missing kinds: want 400 got %d", code)
		}
	})
}
