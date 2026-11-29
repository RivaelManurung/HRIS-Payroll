package tests

import (
	"encoding/base64"
	"net/http"
	"testing"
)

func TestCandidateProfileAndDocuments(t *testing.T) {
	e := newEnv(t)
	e.db.Exec(`DELETE FROM recruitment_approvals; DELETE FROM approval_workflow_steps; DELETE FROM approval_workflows`)
	e.db.Exec(`DELETE FROM offers; DELETE FROM interviews; DELETE FROM applications; DELETE FROM job_postings; DELETE FROM requisitions; DELETE FROM candidate_documents; DELETE FROM candidates`)

	full := map[string]interface{}{
		"name": "Rani Kusuma", "email": "Rani@Example.com", "phone": "0812-1111-2222", "gender": "female", "birth_date": "1996-04-12", "city": "Bandung",
		"education_level": "s1", "institution": "ITB", "major": "Informatika", "current_company": "PT Maju", "current_title": "Backend Developer",
		"years_experience": 5, "expected_salary": 18000000, "notice_days": 30, "skills": "Go, PostgreSQL", "linkedin_url": "https://www.linkedin.com/in/rani",
	}
	code, out := e.call(hr, "POST", "/api/admin/recruitment/candidates", full)
	if code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := out["id"].(string)

	t.Run("fields are normalised and returned", func(t *testing.T) {
		_, got := e.call(hr, "GET", "/api/admin/recruitment/candidates/"+id, nil)
		if got["email"] != "rani@example.com" || got["phone"] != "628121111222" && got["phone"] != "6281211112222" {
			t.Errorf("email/phone not normalised: %v %v", got["email"], got["phone"])
		}
		if got["current_title"] != "Backend Developer" || got["expected_salary"] != "18000000" {
			t.Errorf("profile fields: %v", got)
		}
	})

	t.Run("validation", func(t *testing.T) {
		for name, mutate := range map[string]func(map[string]interface{}){
			"bad phone":       func(m map[string]interface{}) { m["phone"] = "12" },
			"script link":     func(m map[string]interface{}) { m["linkedin_url"] = "javascript:alert(1)" },
			"negative salary": func(m map[string]interface{}) { m["expected_salary"] = -1 },
			"future birth":    func(m map[string]interface{}) { m["birth_date"] = "2999-01-01" },
		} {
			in := map[string]interface{}{}
			for k, v := range full {
				in[k] = v
			}
			in["email"] = "x" + name[:3] + "@example.com"
			mutate(in)
			if c, _ := e.call(hr, "POST", "/api/admin/recruitment/candidates", in); c != http.StatusBadRequest {
				t.Errorf("%s: want 400 got %d", name, c)
			}
		}
		if c, _ := e.call(hr, "POST", "/api/admin/recruitment/candidates", full); c != http.StatusConflict {
			t.Errorf("same email: want 409 got %d", c)
		}
		if c, _ := e.call(employee, "GET", "/api/admin/recruitment/candidates/"+id, nil); c != http.StatusForbidden {
			t.Errorf("employee: want 403 got %d", c)
		}
	})

	t.Run("documents keep history and downloads are audited", func(t *testing.T) {
		doc := func(name string, data []byte, ctype string) int {
			c, _ := e.call(hr, "POST", "/api/admin/recruitment/candidates/"+id+"/documents", map[string]interface{}{
				"kind": "cv", "filename": name, "content_type": ctype, "data_base64": base64.StdEncoding.EncodeToString(data)})
			return c
		}
		if doc("cv-1.pdf", []byte("%PDF-1.4 satu"), "application/pdf") != http.StatusCreated {
			t.Fatal("first CV")
		}
		if doc("cv-2.pdf", []byte("%PDF-1.4 dua"), "application/pdf") != http.StatusCreated {
			t.Fatal("second CV")
		}
		if doc("fake.pdf", []byte("bukan pdf"), "application/pdf") != http.StatusBadRequest {
			t.Error("content that is not a PDF: want 400")
		}
		if doc("a.exe", []byte("MZ"), "application/x-msdownload") != http.StatusBadRequest {
			t.Error("executables: want 400")
		}
		_, got := e.call(hr, "GET", "/api/admin/recruitment/candidates/"+id, nil)
		docs := got["documents"].([]interface{})
		if len(docs) != 2 {
			t.Fatalf("both versions must be kept, got %d", len(docs))
		}
		current := 0
		var newest string
		for _, d := range docs {
			m := d.(map[string]interface{})
			if m["is_current"] == "true" {
				current++
				newest = m["filename"].(string)
			}
		}
		if current != 1 || newest != "cv-2.pdf" {
			t.Errorf("exactly the newest CV is current: %d %s", current, newest)
		}
		var before, after int
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DOWNLOAD_CANDIDATE_DOCUMENT'`).Scan(&before)
		docID := docs[0].(map[string]interface{})["id"].(string)
		if c, _ := e.call(hr, "GET", "/api/admin/recruitment/candidates/"+id+"/documents/"+docID, nil); c != http.StatusOK {
			t.Errorf("download: %d", c)
		}
		e.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'DOWNLOAD_CANDIDATE_DOCUMENT'`).Scan(&after)
		if after != before+1 {
			t.Errorf("a download must be audited: %d -> %d", before, after)
		}
		if c, _ := e.call(auditor, "POST", "/api/admin/recruitment/candidates/"+id+"/documents", map[string]interface{}{"kind": "cv"}); c != http.StatusForbidden {
			t.Errorf("auditor upload: want 403 got %d", c)
		}
	})
}
