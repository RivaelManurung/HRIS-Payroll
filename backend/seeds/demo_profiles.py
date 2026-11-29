#!/usr/bin/env python3
"""Fills identity profiles and sample custom fields for the demo employees through the API (so NIK is encrypted).
Usage: python3 seeds/demo_profiles.py [http://localhost:8088]. All values are fake."""
import json, sys, urllib.request, urllib.error

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8088"

def call(method, path, token=None, body=None):
    req = urllib.request.Request(BASE + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json", **({"Authorization": "Bearer " + token} if token else {})})
    try:
        with urllib.request.urlopen(req) as r:
            return r.status, json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b"null")

_, login = call("POST", "/api/auth/login", None, {"email": "hr@payroll.com", "password": "password123"})
token = login["token"]

fields = [
    {"key": "uniform_size", "label": "Ukuran seragam", "field_type": "select", "options": ["S", "M", "L", "XL"], "section": "Perlengkapan"},
    {"key": "has_driver_license", "label": "Memiliki SIM", "field_type": "boolean", "section": "Perlengkapan"},
    {"key": "hobby", "label": "Hobi", "field_type": "text", "section": "Data tambahan"},
    {"key": "blood_type", "label": "Golongan darah", "field_type": "select", "options": ["A", "B", "AB", "O"], "section": "Kesehatan"},
]
for f in fields:
    call("POST", "/api/admin/custom-fields", token, f)

people = [
    # ext, name, gender, birth, place, religion, marital, city, education
    ("EMP-ADM-01", "female", "1984-03-12", "Jakarta", "islam", "married", "Jakarta Selatan", "s2"),
    ("EMP-HR-01", "female", "1988-07-21", "Bandung", "islam", "married", "Bandung", "s1"),
    ("EMP-FIN-01", "male", "1979-11-02", "Surabaya", "kristen", "married", "Jakarta Barat", "s2"),
    ("EMP-SUP-01", "male", "1986-01-30", "Yogyakarta", "islam", "married", "Bandung", "s1"),
    ("EMP-001", "female", "1994-09-14", "Bandung", "islam", "single", "Bandung", "s1"),
    ("EMP-002", "male", "1995-05-23", "Semarang", "islam", "married", "Bandung", "d3"),
    ("EMP-003", "female", "1997-12-08", "Malang", "katolik", "single", "Bandung", "s1"),
    ("EMP-004", "male", "1992-04-19", "Medan", "kristen", "married", "Jakarta Pusat", "s1"),
    ("EMP-005", "female", "1993-10-27", "Padang", "islam", "single", "Jakarta Timur", "s1"),
    ("EMP-006", "male", "1985-06-05", "Makassar", "islam", "married", "Jakarta Utara", "sma"),
    ("EMP-007", "female", "1999-02-17", "Denpasar", "hindu", "single", "Jakarta Selatan", "s1"),
    ("EMP-008", "male", "2000-08-09", "Solo", "islam", "single", "Jakarta Selatan", "d3"),
    ("EMP-009", "female", "1996-03-30", "Cirebon", "islam", "married", "Jakarta Timur", "s1"),
    ("EMP-010", "male", "2002-12-01", "Bogor", "islam", "single", "Bandung", "s1"),
]
sizes = ["S", "M", "L", "XL"]
bloods = ["A", "B", "AB", "O"]
for i, (ext, gender, birth, place, religion, marital, city, edu) in enumerate(people, start=1):
    ddmmyy = birth[8:10] + birth[5:7] + birth[2:4]
    code, out = call("PUT", f"/api/admin/people/{ext}/profile", token, {
        "profile": {
            "gender": gender, "birth_date": birth, "birth_place": place, "religion": religion, "marital_status": marital, "nationality": "WNI",
            "nik": f"317405{ddmmyy}{i:04d}", "kk_number": f"317405{ddmmyy}9{i:03d}",
            "personal_email": f"{ext.lower()}@example.com", "phone": f"08120000{i:04d}",
            "address": f"Jl. Contoh No. {i * 3}, RT 0{i % 9 + 1}/RW 0{i % 5 + 1}", "city": city, "province": "DKI Jakarta" if "Jakarta" in city else "Jawa Barat",
            "postal_code": f"4{i:04d}"[:5], "emergency_name": f"Kontak {ext}", "emergency_relation": "Keluarga", "emergency_phone": f"08130000{i:04d}",
            "education_level": edu, "education_institution": "Universitas Contoh", "education_major": "Manajemen",
        },
        "custom": {"uniform_size": sizes[i % 4], "has_driver_license": i % 2 == 0, "hobby": "Membaca", "blood_type": bloods[i % 4]},
    })
    print(ext, code, "" if code == 200 else out)
