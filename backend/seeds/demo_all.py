#!/usr/bin/env python3
"""Fills the DEV database with demo data for every module, through the API wherever the server owns the rules
(contracts, loans, recruitment ...) and with SQL only for history the API cannot import (attendance).
Idempotent: re-running skips rows that already exist. All data is fake. Never run against a real server.
Usage: python3 seeds/demo_all.py [http://localhost:8088]   (env DATABASE_URL for the SQL part)"""
import json, os, subprocess, sys, urllib.request, urllib.error
from datetime import date, datetime, timedelta

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8088"
DB = os.environ.get("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/payroll_db?sslmode=disable")
TODAY = date.today()
results = {}


def call(method, path, token=None, body=None):
    req = urllib.request.Request(BASE + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json", **({"Authorization": "Bearer " + token} if token else {})})
    try:
        with urllib.request.urlopen(req) as r:
            return r.status, json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read() or b"null")
        except Exception:
            return e.code, None


def sql(query):
    out = subprocess.run(["psql", DB, "-Atc", query], capture_output=True, text=True)
    if out.returncode != 0:
        print("SQL error:", out.stderr.strip())
    return [line.split("|") for line in out.stdout.strip().splitlines() if line]


def login(email):
    code, res = call("POST", "/api/auth/login", None, {"email": email, "password": "password123"})
    if code != 200:
        sys.exit(f"login {email} failed: {code}")
    return res["token"]


def record(section, code):
    ok = code in (200, 201)
    entry = results.setdefault(section, [0, 0, 0])
    repeat = code == 409 or (code == 400 and section in ("movements", "leave requests"))
    entry[0 if ok else (1 if repeat else 2)] += 1
    return ok


def d(days):
    return (TODAY + timedelta(days=days)).isoformat()


admin = login("admin@payroll.com")
people = [(r[0], r[1], r[2]) for r in sql("SELECT employee_external_id, name, employment_status FROM employee_snapshots WHERE period_id IS NULL AND is_active ORDER BY employee_external_id")]
exts = [p[0] for p in people]
_, depts = call("GET", "/api/admin/departments", admin)
dept_id = {x["name"]: x["id"] for x in depts or []}

# Shifts
for name, start, end, grace in [("Shift Pagi", "07:00", "16:00", 10), ("Shift Siang", "13:00", "22:00", 5)]:
    record("shifts", call("POST", "/api/admin/shifts", admin, {"name": name, "start": start, "end": end, "grace_minutes": grace})[0])
_, shifts = call("GET", "/api/admin/shifts", admin)
siang = next((s["id"] for s in shifts or [] if s["name"] == "Shift Siang"), None)
for ext in exts[-2:]:
    if siang:
        record("shift assignments", call("POST", "/api/admin/shifts/assign", admin, {"employee_external_id": ext, "shift_id": siang, "effective_from": d(-120)})[0])

# Attendance history (SQL: the API only offers self clock-in and audited corrections)
rows = []
for i, ext in enumerate(exts):
    for back in range(1, 29):
        day = TODAY - timedelta(days=back)
        if day.weekday() >= 5:
            continue
        roll = (i * 7 + back * 13) % 23
        if roll == 0:
            continue  # absent
        late = 0 if roll % 4 else 5 + (roll * 3) % 40
        start_min = 8 * 60 + (-12 + (roll % 15) if not late else late)
        out_min = 17 * 60 + (roll % 9) * 4
        rows.append(f"('{ext}', '{day}', {start_min}, {out_min}, {max(0, start_min - 8 * 60 - 10) and start_min - 8 * 60})")
if rows:
    values = ",".join(
        f"((SELECT id FROM companies LIMIT 1), '{r.split(chr(39))[1]}', '{r.split(chr(39))[3]}', "
        f"('{r.split(chr(39))[3]} 00:00:00+07'::timestamptz + make_interval(mins => {r.split(', ')[2]})), "
        f"('{r.split(chr(39))[3]} 00:00:00+07'::timestamptz + make_interval(mins => {r.split(', ')[3]})), {r.rstrip(')').split(', ')[4]})"
        for r in rows)
    sql(f"INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out, late_minutes) VALUES {values} ON CONFLICT DO NOTHING")
    results["attendance"] = [len(rows), 0, 0]

# Contracts and movements
for i, (ext, name, status) in enumerate(people):
    if status == "contract" or i % 5 == 4:
        body = {"employee_external_id": ext, "contract_type": "pkwt", "contract_number": f"PKWT/{2026}/{i + 1:03d}", "start_date": d(-300 + i * 9), "end_date": d(20 + i * 17)}
    else:
        body = {"employee_external_id": ext, "contract_type": "pkwtt", "contract_number": f"PKWTT/{2026}/{i + 1:03d}", "start_date": d(-700 + i * 11)}
    record("contracts", call("POST", "/api/admin/contracts", admin, body)[0])
if "EMP-001" in exts:
    record("movements", call("POST", "/api/admin/movements", admin, {"employee_external_id": "EMP-001", "kind": "promotion", "effective_date": d(-45), "job_title": "Senior Software Engineer", "notes": "Promosi tahunan"})[0])
if "EMP-003" in exts and "Pemasaran" in dept_id:
    record("movements", call("POST", "/api/admin/movements", admin, {"employee_external_id": "EMP-003", "kind": "transfer", "effective_date": d(-20), "department_id": dept_id["Pemasaran"], "notes": "Penyesuaian struktur"})[0])

# Compensation
comp_ids = {}
for code, name, typ, taxable, base, amount in [("TUNJ_JAB", "Tunjangan Jabatan", "fixed_allowance", True, True, 1500000),
                                                ("TUNJ_TRANSPORT", "Tunjangan Transport", "fixed_allowance", True, False, 500000),
                                                ("TUNJ_MAKAN", "Uang Makan", "variable_allowance", True, False, 600000)]:
    c, res = call("POST", "/api/admin/components", admin, {"code": code, "name": name, "type": typ, "is_taxable": taxable, "is_bpjs_base": base, "default_amount": amount})
    record("components", c)
_, comps = call("GET", "/api/admin/components", admin)
for c in comps or []:
    comp_ids[c.get("code")] = c.get("id")
for i, ext in enumerate(exts):
    for code, amount in [("TUNJ_JAB", 1000000 + (i % 4) * 500000), ("TUNJ_TRANSPORT", 500000)]:
        if comp_ids.get(code):
            record("compensation", call("POST", f"/api/admin/people/{ext}/compensation", admin, {"component_id": comp_ids[code], "amount": amount, "effective_start": d(-200)})[0])

# Loans
_, loans_now = call("GET", "/api/admin/loans", admin)
loaned = {l.get("employee_id") or l.get("employee_external_id") for l in loans_now or []}
for ext, principal, tenor in [("EMP-001", 5000000, 10), ("EMP-004", 3000000, 6), ("EMP-006", 10000000, 12)]:
    if ext in exts and ext not in loaned:
        record("loans", call("POST", "/api/admin/loans", admin, {"employee_external_id": ext, "principal": principal, "tenor_months": tenor, "start_month": TODAY.strftime("%Y-%m") + "-01", "notes": "Pinjaman karyawan (demo)"})[0])

# Employee requests (portal), left pending so the approval queue is populated
employee, joko, supervisor = login("employee@payroll.com"), login("joko@payroll.com"), login("supervisor@payroll.com")
annual = "50000000-0000-0000-0000-000000000001"
for tok, start, end in [(employee, d(14), d(16)), (joko, d(30), d(31))]:
    record("leave requests", call("POST", "/api/portal/leave/requests", tok, {"leave_type_id": annual, "start_date": start, "end_date": end, "reason": "Keperluan keluarga"})[0])
for n, tok in enumerate([employee, joko, supervisor]):
    record("overtime", call("POST", "/api/portal/requests", tok, {"type": "overtime", "hours": 2 + n, "request_date": d(-3 - n), "reason": "Penyelesaian rilis", "idempotency_key": f"seed-ot-{n}"})[0])
    record("reimbursement", call("POST", "/api/portal/requests", tok, {"type": "reimbursement", "amount": 150000 * (n + 1), "request_date": d(-2 - n), "reason": "Transport klien", "idempotency_key": f"seed-rb-{n}"})[0])

# Discipline and offboarding
_, disc_now = call("GET", "/api/admin/discipline?state=all", admin)
disciplined = {(x["employee_id"], x["kind"]) for x in disc_now or []}
if "EMP-004" in exts and ("EMP-004", "sp1") not in disciplined:
    record("discipline", call("POST", "/api/admin/discipline", admin, {"employee_external_id": "EMP-004", "kind": "sp1", "issued_date": d(-40), "document_number": "SP1/2026/011", "violation": "Terlambat lebih dari 5 kali dalam sebulan"})[0])
if "EMP-005" in exts and ("EMP-005", "verbal") not in disciplined:
    record("discipline", call("POST", "/api/admin/discipline", admin, {"employee_external_id": "EMP-005", "kind": "verbal", "issued_date": d(-10), "violation": "Tidak mengikuti prosedur serah terima"})[0])
if "EMP-006" in exts:
    record("offboarding", call("POST", "/api/admin/offboardings", admin, {"employee_external_id": "EMP-006", "kind": "resign", "last_working_date": d(30), "reason": "Pindah kota"})[0])

# Recruitment
rec = "/api/admin/recruitment"
req_ids = []
_, reqs_now = call("GET", f"{rec}/requisitions", admin)
known_reqs = {r["title"] for r in reqs_now or []}
for title, dept, headcount, budget in [("Backend Engineer", "Engineering", 2, 18000000), ("Product Designer", "Pemasaran", 1, 14000000), ("HR Generalist", "SDM", 1, 9000000)]:
    if title in known_reqs:
        continue
    c, res = call("POST", f"{rec}/requisitions", admin, {"title": title, "department_id": dept_id.get(dept), "headcount": headcount, "monthly_budget": budget, "reason": "Pertumbuhan tim"})
    record("requisitions", c)
    if c == 201:
        req_ids.append(res["id"])
_, existing = call("GET", f"{rec}/requisitions", admin)
by_title = {r["title"]: r for r in existing or []}
for title in ("Backend Engineer", "Product Designer"):
    r = by_title.get(title)
    if r and r["status"] == "draft":
        record("requisition decisions", call("POST", f"{rec}/requisitions/{r['id']}/move", admin, {"status": "approved"})[0])
post_ids = {}
_, posts_now = call("GET", f"{rec}/postings", admin)
known_posts = {p["title"] for p in posts_now or []}
for title in ("Backend Engineer", "Product Designer"):
    r = by_title.get(title)
    if r and f"Lowongan {title}" not in known_posts:
        c, res = call("POST", f"{rec}/postings", admin, {"requisition_id": r["id"], "title": f"Lowongan {title}", "description": f"Mencari {title} yang berpengalaman.", "channel": "LinkedIn"})
        record("postings", c)
_, postings = call("GET", f"{rec}/postings", admin)
post_ids = {p["requisition"]: p["id"] for p in postings or []}
names = ["Sari Wulandari", "Bagus Prakoso", "Citra Lestari", "Dimas Anggara", "Eka Putri", "Fajar Ramadhan", "Gita Maharani", "Hendra Wijaya"]
for n in names:
    record("candidates", call("POST", f"{rec}/candidates", admin, {"name": n, "email": n.split()[0].lower() + "@example.com", "source": "LinkedIn", "phone": "0812" + str(abs(hash(n)) % 10**8).zfill(8)})[0])
_, cands = call("GET", f"{rec}/candidates?q=", admin)
cand = {c["name"]: c["id"] for c in cands or []}
be, pd = post_ids.get("Backend Engineer"), post_ids.get("Product Designer")
plan = [(be, "Sari Wulandari", ["screening", "interview", "offer"]), (be, "Bagus Prakoso", ["screening", "interview"]), (be, "Citra Lestari", ["screening"]),
        (be, "Dimas Anggara", []), (pd, "Eka Putri", ["screening", "interview"]), (pd, "Fajar Ramadhan", []), (pd, "Gita Maharani", ["screening"])]
_, apps0 = call("GET", f"{rec}/applications", admin)
have = {(a["posting_id"], a["candidate_id"]): a for a in apps0 or []}
for posting, name, stages in plan:
    if not posting or name not in cand:
        continue
    if (posting, cand[name]) not in have:
        c, res = call("POST", f"{rec}/applications", admin, {"posting_id": posting, "candidate_id": cand[name]})
        record("applications", c)
        if c != 201:
            continue
        app = res["id"]
        for st in stages:
            record("pipeline moves", call("POST", f"{rec}/applications/{app}/move", admin, {"stage": st})[0])
            if st == "screening":
                record("interviews", call("POST", f"{rec}/interviews", admin, {"application_id": app, "scheduled_at": f"{d(-5)} 10:00", "interviewer": "Andi Pratama"})[0])
        if "offer" in stages:
            c2, of = call("POST", f"{rec}/offers", admin, {"application_id": app, "monthly_salary": 16500000, "start_date": d(21)})
            record("offers", c2)
_, ivs = call("GET", f"{rec}/interviews", admin)
_, crit = call("GET", f"{rec}/criteria", admin)
active_crit = [c["id"] for c in crit or [] if c["is_active"] == "true"]
notes = [("proceed", "Pemahaman teknis kuat dan komunikasi jelas. Layak lanjut ke tahap offering."),
         ("consider", "Dasar teknis cukup, namun pengalaman skala besar masih terbatas. Perlu pembanding kandidat lain."),
         ("proceed", "Pemecahan masalah runtut dan cocok dengan budaya tim."),
         ("reject", "Jawaban teknis dangkal dan kurang siap untuk level posisi ini."),
         ("consider", "Portofolio baik, tetapi ekspektasi gaji di atas anggaran.")]
patterns = [[5, 4, 4, 5, 4], [3, 4, 3, 3, 4], [4, 5, 4, 4, 5], [2, 3, 2, 3, 3], [4, 3, 4, 3, 3]]
for n, iv in enumerate(ivs or []):
    if iv["recommendation"]:
        continue
    rec_value, feedback = notes[n % len(notes)]
    ratings = {cid: patterns[n % len(patterns)][i % 5] for i, cid in enumerate(active_crit)}
    record("interview scores", call("PUT", f"{rec}/interviews/{iv['id']}/score", admin, {"scores": ratings, "recommendation": rec_value, "feedback": feedback})[0])
_, offers = call("GET", f"{rec}/offers", admin)
for o in offers or []:
    if o["status"] == "draft":
        record("offer sent", call("POST", f"{rec}/offers/{o['id']}/move", admin, {"status": "sent"})[0])
_, mp = call("GET", f"{rec}/manpower?year={TODAY.year}", admin)
for row in mp or []:
    planned = max(int(row["actual"]) + 1, 2)
    record("manpower", call("PUT", f"{rec}/manpower", admin, {"year": TODAY.year, "department_id": row["department_id"], "planned_headcount": planned})[0])

# Candidate profiles (recruiter-collected data) for the demo candidates
profiles = {
    "Sari Wulandari": ("Bandung", "s1", "ITB", "Informatika", "PT Teknologi Maju", "Backend Developer", 5, 17000000, 30, "Go, PostgreSQL, Docker"),
    "Bagus Prakoso": ("Jakarta", "s1", "Universitas Indonesia", "Ilmu Komputer", "PT Digital Nusantara", "Software Engineer", 4, 15000000, 30, "Java, Spring, Kafka"),
    "Citra Lestari": ("Bekasi", "d3", "Politeknik Negeri Jakarta", "Teknik Informatika", "CV Kreasi Web", "Fullstack Developer", 3, 12000000, 14, "TypeScript, React, Node.js"),
    "Dimas Anggara": ("Depok", "s1", "Binus", "Sistem Informasi", "PT Solusi Data", "Data Engineer", 6, 20000000, 60, "Python, Airflow, SQL"),
    "Eka Putri": ("Bandung", "s1", "ITB", "Desain Komunikasi Visual", "Studio Pixel", "UI Designer", 4, 14000000, 30, "Figma, Design System, Riset pengguna"),
    "Fajar Ramadhan": ("Tangerang", "s1", "Universitas Multimedia Nusantara", "Desain Produk", "PT Aplikasi Kita", "Product Designer", 5, 16000000, 30, "Figma, Prototyping"),
    "Gita Maharani": ("Jakarta", "s2", "Universitas Gadjah Mada", "Psikologi", "PT Bangun Insani", "UX Researcher", 7, 19000000, 45, "Riset kualitatif, Usability testing"),
    "Hendra Wijaya": ("Surabaya", "s1", "ITS", "Teknik Informatika", "PT Jaringan Timur", "Backend Developer", 2, 11000000, 14, "PHP, Laravel, MySQL"),
}
_, cands_now = call("GET", f"{rec}/candidates?q=", admin)
for cd in cands_now or []:
    pf = profiles.get(cd["name"])
    if not pf or cd.get("current_title"):
        continue
    city, edu, inst, major, comp, title, yrs, sal, notice, skills = pf
    body = {"name": cd["name"], "email": cd["email"], "phone": cd["phone"], "source": cd.get("source") or "LinkedIn", "city": city, "education_level": edu, "institution": inst,
            "major": major, "current_company": comp, "current_title": title, "years_experience": yrs, "expected_salary": sal, "notice_days": notice, "skills": skills,
            "linkedin_url": "https://www.linkedin.com/in/" + cd["name"].lower().replace(" ", "-"), "notes": cd.get("notes", "")}
    record("candidate profiles", call("PUT", f"{rec}/candidates/{cd['id']}", admin, body)[0])

# Approval workflows (only when the tenant has none): requisitions go Finance then Super Admin, offers go to Finance
_, wfs = call("GET", f"{rec}/workflows", admin)
if not wfs:
    _, opts = call("GET", f"{rec}/approver-options", admin)
    role = {r["name"]: r["id"] for r in (opts or {}).get("roles", [])}
    if "Finance" in role and "Super Admin" in role:
        record("workflows", call("POST", f"{rec}/workflows", admin, {"kind": "requisition", "name": "Requisition standar", "steps": [
            {"approver_type": "role", "role_id": role["Finance"], "label": "Finance (anggaran)"}, {"approver_type": "role", "role_id": role["Super Admin"], "label": "Direksi"}]})[0])
        record("workflows", call("POST", f"{rec}/workflows", admin, {"kind": "offer", "name": "Penawaran standar", "steps": [
            {"approver_type": "role", "role_id": role["Finance"], "label": "Finance (gaji)"}]})[0])

# KPI: one template and one running cycle (only when the tenant has no cycle yet)
_, kpi_cycles = call("GET", "/api/admin/kpi/cycles", admin)
if not kpi_cycles and exts:
    code, tpl = call("POST", "/api/admin/kpi/templates", admin, {"name": "Staf operasional", "description": "Indikator umum untuk staf", "items": [
        {"indicator": "Pencapaian target kerja", "unit": "%", "target_value": 100, "weight": 50, "scoring_type": "higher_better"},
        {"indicator": "Kehadiran", "unit": "%", "target_value": 95, "weight": 20, "scoring_type": "higher_better"},
        {"indicator": "Kualitas hasil kerja", "unit": "skor", "target_value": 90, "weight": 30, "scoring_type": "higher_better"}]})
    record("kpi templates", code)
    code, cyc = call("POST", "/api/admin/kpi/cycles", admin, {"name": f"KPI Tahunan {TODAY.year}", "period_type": "annual", "year": TODAY.year})
    record("kpi cycles", code)
    if code == 201 and tpl:
        record("kpi assignments", call("POST", f"/api/admin/kpi/cycles/{cyc['id']}/assign", admin, {"template_id": tpl["id"], "employee_ids": [e for e in exts if not e.startswith("EMP-ADM")][:8]})[0])
        record("kpi start", call("POST", f"/api/admin/kpi/cycles/{cyc['id']}/advance", admin, {})[0])

# Notifications for the demo users
sql("""INSERT INTO notifications (id, user_id, title, message, channel)
       SELECT uuid_generate_v4(), u.id, t.title, t.message, 'in_app' FROM users u
       CROSS JOIN (VALUES ('Selamat datang', 'Akun Anda sudah aktif. Lengkapi profil di menu Karyawan.'),
                          ('Slip gaji tersedia', 'Slip gaji periode terakhir sudah dapat dilihat.')) AS t(title, message)
       WHERE NOT EXISTS (SELECT 1 FROM notifications n WHERE n.user_id = u.id AND n.title = t.title)""")

print(f"{'section':24}{'created':>9}{'exists':>8}{'failed':>8}")
for section, (ok, skip, fail) in results.items():
    print(f"{section:24}{ok:>9}{skip:>8}{fail:>8}")
