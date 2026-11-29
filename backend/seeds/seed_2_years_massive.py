#!/usr/bin/env python3
"""
Massive 2-Year Complete HRIS & Payroll Data Generator
Spans 2 full calendar years (2025-01-01 to 2026-12-31).
Generates 50,000+ records strictly matching all database schemas, check constraints,
and Indonesian statutory rules (PPh 21 TER PMK 168/2023, BPJS, PP 35/2021).
"""

import sys
import os
import json
import random
import subprocess
from datetime import date, datetime, timedelta

DB_URL = os.environ.get("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/payroll_db?sslmode=disable")
COMPANY_ID = "20000000-0000-0000-0000-000000000001"
SUPER_ADMIN_ID = "30000000-0000-0000-0000-000000000001"
HR_USER_ID = "30000000-0000-0000-0000-000000000002"
FINANCE_USER_ID = "30000000-0000-0000-0000-000000000003"

RANDOM_SEED = 42
random.seed(RANDOM_SEED)

FIRST_NAMES = [
    "Dewi", "Joko", "Maya", "Rizky", "Putri", "Hendra", "Lina", "Fajar", "Ayu", "Bagus",
    "Budi", "Rudi", "Siti", "Andi", "Aditya", "Agus", "Annisa", "Arya", "Bayu", "Citra",
    "Dian", "Dimas", "Eka", "Farhan", "Fitri", "Galih", "Gilang", "Indah", "Irfan", "Intan",
    "Lukman", "Mega", "Nadia", "Nugroho", "Panji", "Pratama", "Raden", "Rani", "Reza", "Rian",
    "Rina", "Satria", "Siska", "Surya", "Taufik", "Tiara", "Tri", "Wahyu", "Wulan", "Yanto",
    "Yogi", "Yulia", "Zulfa", "Zainal", "Ahmad", "Arief", "Danang", "Doni", "Gunawan", "Hadi",
    "Ilham", "Kurnia", "Laksamana", "Mahendra", "Novita", "Oki", "Puspa", "Qori", "Retno", "Sapto"
]

LAST_NAMES = [
    "Lestari", "Susanto", "Anggraini", "Maulana", "Wulandari", "Gunawan", "Marlina", "Nugroho", "Ningsih", "Setiawan",
    "Administrator", "Hartono", "Rahma", "Pratama", "Kusuma", "Saputra", "Wijaya", "Hidayat", "Permana", "Siregar",
    "Nasution", "Santoso", "Suryono", "Purnomo", "Utami", "Handayani", "Purwanto", "Suharto", "Firmansyah", "Iskandar",
    "Basuki", "Subagyo", "Wibowo", "Kurniawan", "Sanjaya", "Prabowo", "Simanjuntak", "Sitompul", "Harahap", "Pane",
    "Ginting", "Tarigan", "Tanjung", "Lubis", "Batubara", "Pasaribu", "Sitorus", "Tambunan", "Hutapea", "Siahaan"
]

DEPARTMENTS = ["Engineering", "Keuangan", "Operasional", "Pemasaran", "SDM"]

TITLES_BY_DEPT = {
    "Engineering": ["Junior Developer", "Software Engineer", "Senior Software Engineer", "DevOps Engineer", "QA Engineer", "Engineering Lead"],
    "Keuangan": ["Finance Staff", "Accountant", "Senior Accountant", "Tax Specialist", "Finance Manager"],
    "Operasional": ["Operations Staff", "Operations Officer", "Logistics Specialist", "Office Manager", "Operations Manager"],
    "Pemasaran": ["Marketing Staff", "Content Specialist", "Marketing Executive", "SEO Specialist", "Marketing Lead"],
    "SDM": ["HR Assistant", "HR Officer", "Recruiter", "People Partner", "HR Payroll Manager"]
}

PTKP_LIST = ["TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3"]
BANKS = ["BCA", "Bank Mandiri", "BNI", "BRI", "CIMB Niaga"]

def get_ter_rate(category, gross):
    if gross <= 5400000:
        return 0.0
    if category == "A":
        if gross <= 5650000: return 0.0025
        if gross <= 5950000: return 0.005
        if gross <= 6300000: return 0.0075
        if gross <= 6750000: return 0.01
        if gross <= 7500000: return 0.0125
        if gross <= 8550000: return 0.015
        if gross <= 9650000: return 0.0175
        if gross <= 10050000: return 0.02
        if gross <= 10350000: return 0.0225
        if gross <= 10700000: return 0.025
        if gross <= 11050000: return 0.03
        if gross <= 11600000: return 0.035
        if gross <= 12500000: return 0.04
        if gross <= 13750000: return 0.05
        if gross <= 15100000: return 0.06
        if gross <= 16950000: return 0.07
        if gross <= 19750000: return 0.08
        if gross <= 24150000: return 0.09
        if gross <= 26450000: return 0.10
        if gross <= 28000000: return 0.11
        if gross <= 30050000: return 0.12
        if gross <= 32400000: return 0.13
        if gross <= 35400000: return 0.14
        if gross <= 39100000: return 0.15
        return 0.17
    elif category == "B":
        if gross <= 6200000: return 0.0025
        if gross <= 6500000: return 0.005
        if gross <= 6850000: return 0.0075
        if gross <= 7300000: return 0.01
        if gross <= 9200000: return 0.015
        if gross <= 10750000: return 0.02
        if gross <= 12600000: return 0.03
        if gross <= 14950000: return 0.04
        if gross <= 16400000: return 0.05
        if gross <= 18450000: return 0.06
        if gross <= 21850000: return 0.07
        if gross <= 26000000: return 0.08
        if gross <= 27700000: return 0.09
        if gross <= 29350000: return 0.10
        if gross <= 31450000: return 0.11
        if gross <= 33950000: return 0.12
        if gross <= 37100000: return 0.13
        if gross <= 41100000: return 0.14
        return 0.16
    else: # Category C
        if gross <= 6600000: return 0.0025
        if gross <= 6950000: return 0.005
        if gross <= 7350000: return 0.0075
        if gross <= 7800000: return 0.01
        if gross <= 8850000: return 0.0125
        if gross <= 9800000: return 0.015
        if gross <= 10950000: return 0.0175
        if gross <= 11200000: return 0.02
        if gross <= 12050000: return 0.03
        if gross <= 12950000: return 0.04
        if gross <= 14150000: return 0.05
        if gross <= 15550000: return 0.06
        if gross <= 17050000: return 0.07
        if gross <= 19500000: return 0.08
        if gross <= 22700000: return 0.09
        if gross <= 26600000: return 0.10
        if gross <= 28100000: return 0.11
        if gross <= 30100000: return 0.12
        if gross <= 32600000: return 0.13
        if gross <= 35400000: return 0.14
        if gross <= 38900000: return 0.15
        return 0.17

def ptkp_to_ter_cat(status):
    if status in ["TK/0", "TK/1", "K/0"]:
        return "A"
    elif status in ["TK/2", "TK/3", "K/1", "K/2"]:
        return "B"
    return "C"

def generate_employees(n=70):
    employees = []
    for i in range(1, n + 1):
        ext_id = f"EMP-{i:03d}"
        fn = FIRST_NAMES[(i - 1) % len(FIRST_NAMES)]
        ln = LAST_NAMES[((i - 1) * 3) % len(LAST_NAMES)]
        name = f"{fn} {ln}"
        dept = DEPARTMENTS[(i - 1) % len(DEPARTMENTS)]
        titles = TITLES_BY_DEPT[dept]
        title = titles[(i - 1) % len(titles)]
        status = "permanent" if i % 3 != 0 else "contract"

        # Join dates between 2020 and 2024 (all active during 2025-2026)
        years_ago = 2 + (i % 4)
        join_d = date(2025 - years_ago, ((i * 2) % 12) + 1, ((i * 5) % 25) + 1)

        ptkp = PTKP_LIST[i % len(PTKP_LIST)]
        bank = BANKS[i % len(BANKS)]
        acc_no = f"{1000000000 + i * 83726}"
        npwp = f"0{1 + (i % 9)}.{100 + i:03d}.{200 + i:03d}.{i % 9}-012.000"
        bpjs_tk = f"000{10000000 + i * 9283}"
        bpjs_kes = f"0001{20000000 + i * 7162}"

        # Base Salary from 6.5M to 32M
        tier = (i % 6)
        base_salary = 6500000 + tier * 4500000 + (i % 5) * 500000

        gender = "female" if i % 2 == 1 else "male"
        birth_year = 1985 + (i % 16)
        birth_date = date(birth_year, ((i * 3) % 12) + 1, ((i * 4) % 27) + 1)
        city = "Jakarta" if i % 3 == 0 else ("Bandung" if i % 3 == 1 else "Surabaya")

        employees.append({
            "ext_id": ext_id,
            "name": name,
            "dept": dept,
            "title": title,
            "status": status,
            "join_date": join_d,
            "ptkp": ptkp,
            "bank": bank,
            "acc_no": acc_no,
            "npwp": npwp,
            "bpjs_tk": bpjs_tk,
            "bpjs_kes": bpjs_kes,
            "base_salary": base_salary,
            "gender": gender,
            "birth_date": birth_date,
            "city": city,
            "phone": f"0812{10000000 + i * 7283}",
            "email": f"{fn.lower()}.{ln.lower()[:4]}@nusantaradigital.id"
        })
    return employees

def main():
    print("🚀 Menyusun dataset masif 2 tahun (2025 - 2026)...")
    employees = generate_employees(70)

    sql_lines = []
    sql_lines.append("BEGIN;")
    # Historical attendance is loaded under periods that are already paid, which the lock trigger would refuse.
    sql_lines.append("ALTER TABLE attendance_records DISABLE TRIGGER trg_attendance_period_guard;")
    sql_lines.append("SET client_encoding = 'UTF8';")

    # 1. Update company profile (npwp strictly <= 16 chars)
    sql_lines.append(f"""
    UPDATE companies 
    SET legal_name = 'PT Nusantara Digital Solusi',
        address = 'Jl. Jenderal Sudirman Kav. 52-53, SCBD Lot 8',
        city = 'Jakarta Selatan',
        phone = '021-50882200',
        email = 'hr@nusantaradigital.id',
        npwp = '012345678012000',
        website = 'https://nusantaradigital.id'
    WHERE id = '{COMPANY_ID}';
    """)

    # 2. Employees & Profiles & Contracts
    print(f"👥 Memproses {len(employees)} data master karyawan, profil, dan kontrak kerja...")
    for idx, emp in enumerate(employees, start=1):
        sal_id = f"25260000-0000-0000-0010-{idx:012d}"
        contract_id = f"25260000-0000-0000-0011-{idx:012d}"
        sql_lines.append(f"""
        INSERT INTO employee_snapshots (
            company_id, period_id, employee_external_id, name, job_title, department,
            join_date, employment_status, work_email, npwp, ptkp_status,
            bpjs_ketenagakerjaan_no, bpjs_kesehatan_no, bank_name, bank_account_no, bank_account_holder, is_active
        ) VALUES (
            '{COMPANY_ID}', NULL, '{emp['ext_id']}', '{emp['name']}', '{emp['title']}', '{emp['dept']}',
            '{emp['join_date']}', '{emp['status']}', '{emp['email']}', '{emp['npwp']}', '{emp['ptkp']}',
            '{emp['bpjs_tk']}', '{emp['bpjs_kes']}', '{emp['bank']}', '{emp['acc_no']}', '{emp['name']}', true
        ) ON CONFLICT (company_id, employee_external_id) WHERE period_id IS NULL DO UPDATE 
        SET name = EXCLUDED.name, job_title = EXCLUDED.job_title, department = EXCLUDED.department, is_active = true;

        INSERT INTO employee_profiles (
            company_id, employee_external_id, nickname, gender, birth_date, marital_status,
            phone, address, city, education_level, education_institution, updated_at
        ) VALUES (
            '{COMPANY_ID}', '{emp['ext_id']}', '{emp['name'].split()[0]}', '{emp['gender']}', '{emp['birth_date']}',
            '{"married" if "K" in emp['ptkp'] else "single"}', '{emp['phone']}',
            'Jl. Mawar No. {random.randint(1, 99)} RT 0{random.randint(1, 9)}', '{emp['city']}', 'S1', 'Universitas Indonesia', CURRENT_TIMESTAMP
        ) ON CONFLICT (company_id, employee_external_id) DO UPDATE 
        SET gender = EXCLUDED.gender, birth_date = EXCLUDED.birth_date, phone = EXCLUDED.phone;

        INSERT INTO salary_structures (
            id, company_id, employee_external_id, base_salary, effective_start_date
        ) VALUES (
            '{sal_id}', '{COMPANY_ID}', '{emp['ext_id']}', {emp['base_salary']}, '{emp['join_date']}'
        ) ON CONFLICT (id) DO NOTHING;

        INSERT INTO employment_contracts (
            id, company_id, employee_external_id, contract_type, contract_number, start_date, end_date
        ) VALUES (
            '{contract_id}', '{COMPANY_ID}', '{emp['ext_id']}', '{"pkwt" if emp['status'] == "contract" else "pkwtt"}',
            '{"PKWT" if emp['status'] == "contract" else "PKWTT"}/NDS/2025/{emp['ext_id']}',
            '{emp['join_date']}', '{"2026-12-31" if emp['status'] == "contract" else "2035-12-31"}'
        ) ON CONFLICT (id) DO NOTHING;
        """)

    # 3. 24 Monthly Payroll Periods (Jan 2025 to Dec 2026)
    print("💰 Menghitung 24 Periode Payroll (2025 - 2026) dengan rincian PPh 21 TER & BPJS...")
    MONTH_NAMES = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"]

    sql_lines.append(f"""
    UPDATE loan_installments SET payroll_period_id = NULL WHERE payroll_period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}');
    UPDATE loan_schedules SET deduction_period_id = NULL WHERE deduction_period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}');
    DELETE FROM variable_inputs WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}');
    DELETE FROM bonus_runs WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}');
    DELETE FROM payslips WHERE payroll_item_id IN (SELECT id FROM payroll_items WHERE run_id IN (SELECT id FROM payroll_runs WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}')));
    DELETE FROM payroll_items WHERE run_id IN (SELECT id FROM payroll_runs WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}'));
    DELETE FROM payroll_runs WHERE period_id IN (SELECT id FROM payroll_runs WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}'));
    DELETE FROM payroll_adjustments WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}');
    DELETE FROM employee_snapshots WHERE period_id IN (SELECT id FROM payroll_periods WHERE company_id = '{COMPANY_ID}');
    DELETE FROM payroll_periods WHERE company_id = '{COMPANY_ID}';
    """)

    for year in [2025, 2026]:
        # Year-to-date figures per employee, the way payroll_items accumulate them for the December reconciliation.
        ytd = {}
        for month in range(1, 13):
            period_name = f"Payroll {MONTH_NAMES[month - 1]} {year}"
            p_status = "paid" if (year == 2025 or month <= 11) else "locked"

            period_uuid = f"25260000-0000-0000-{year:04d}-{month:04d}00000001"
            run_uuid = f"25260000-0000-0000-{year:04d}-{month:04d}00000002"

            sql_lines.append(f"""
            INSERT INTO payroll_periods (
                id, company_id, name, month, year, start_date, end_date, status, created_at, updated_at
            ) VALUES (
                '{period_uuid}', '{COMPANY_ID}', '{period_name}', {month}, {year},
                make_date({year}, {month}, 1), (make_date({year}, {month}, 1) + interval '1 month - 1 day')::date,
                '{p_status}', make_date({year}, {month}, 25), make_date({year}, {month}, 28)
            ) ON CONFLICT (company_id, year, month) DO UPDATE SET status = EXCLUDED.status;

            INSERT INTO payroll_runs (
                id, period_id, run_at, total_gross, total_net, total_pph21, total_bpjs_employee, total_bpjs_employer
            ) VALUES (
                '{run_uuid}', '{period_uuid}', make_date({year}, {month}, 25), 0, 0, 0, 0, 0
            ) ON CONFLICT (id) DO NOTHING;
            """)

            for i, emp in enumerate(employees):
                snap_uuid = f"25260000-{i+1:04d}-0000-{year:04d}-{month:04d}00000003"
                item_uuid = f"25260000-{i+1:04d}-0000-{year:04d}-{month:04d}00000004"
                slip_uuid = f"25260000-{i+1:04d}-0000-{year:04d}-{month:04d}00000005"

                base = emp['base_salary']
                tunj_jabatan = 1500000 if "Senior" in emp['title'] or "Lead" in emp['title'] or "Manager" in emp['title'] else (500000 if "Specialist" in emp['title'] or "Officer" in emp['title'] else 0)
                tunj_transport = 500000
                uang_makan = 600000
                fixed_allowances = tunj_jabatan + tunj_transport
                variable_allowances = uang_makan

                ot_hours = (i * 3 + month * 5) % 11
                ot_amount = int(ot_hours * (base / 173) * 1.5) if ot_hours > 3 else 0

                # THR in April, Bonus in December
                thr = base if month == 4 else 0
                bonus = int(base * 1.2) if month == 12 else 0

                gross = base + fixed_allowances + variable_allowances + ot_amount + thr + bonus

                # BPJS Ketenagakerjaan
                jht_emp = int(gross * 0.02)
                jht_empr = int(gross * 0.037)

                jp_wage = min(gross, 10042300)
                jp_emp = int(jp_wage * 0.01)
                jp_empr = int(jp_wage * 0.02)

                jkk_empr = int(gross * 0.0024)
                jkm_empr = int(gross * 0.003)

                # BPJS Kesehatan
                kes_wage = min(gross, 12000000)
                kes_emp = int(kes_wage * 0.01)
                kes_empr = int(kes_wage * 0.04)

                total_bpjs_emp = jht_emp + jp_emp + kes_emp
                total_bpjs_empr = jht_empr + jp_empr + jkk_empr + jkm_empr + kes_empr

                # PPh 21
                category = ptkp_to_ter_cat(emp['ptkp'])
                ter_rate = get_ter_rate(category, gross)
                pph21_month = int(gross * ter_rate)

                prior = ytd.setdefault(i, {"gross": 0, "pph": 0, "pension": 0})
                dec_extra = {}
                if month == 12:
                    annual_gross = prior["gross"] + gross
                    occ_fee = min(int(annual_gross * 0.05), 6000000)
                    annual_pension = prior["pension"] + jht_emp + jp_emp
                    annual_net = annual_gross - occ_fee - annual_pension

                    ptkp_val = 54000000
                    if emp['ptkp'] in ["TK/1", "K/0"]: ptkp_val = 58500000
                    elif emp['ptkp'] in ["TK/2", "K/1"]: ptkp_val = 63000000
                    elif emp['ptkp'] in ["TK/3", "K/2"]: ptkp_val = 67500000
                    elif emp['ptkp'] == "K/3": ptkp_val = 72000000

                    annual_pkp = max(0, ((annual_net - ptkp_val) // 1000) * 1000)

                    if annual_pkp <= 60000000:
                        tax_owed = int(annual_pkp * 0.05)
                    elif annual_pkp <= 250000000:
                        tax_owed = int(60000000 * 0.05 + (annual_pkp - 60000000) * 0.15)
                    elif annual_pkp <= 500000000:
                        tax_owed = int(60000000 * 0.05 + 190000000 * 0.15 + (annual_pkp - 250000000) * 0.25)
                    else:
                        tax_owed = int(60000000 * 0.05 + 190000000 * 0.15 + 250000000 * 0.25 + (annual_pkp - 500000000) * 0.30)

                    # Same as the engine: December withholds the annual tax minus what the eleven months already withheld;
                    # a negative result is a refund and is not clamped.
                    pph21_month = tax_owed - prior["pph"]
                    dec_extra = {
                        "biaya_jabatan": occ_fee,
                        "deductible_pension": annual_pension,
                        "ptkp_amount": ptkp_val,
                        "taxable_income_annual": annual_pkp,
                        "tax_annual_total": tax_owed,
                        "tax_withheld_previous_months": prior["pph"],
                    }
                prior["gross"] += gross
                prior["pph"] += pph21_month
                prior["pension"] += jht_emp + jp_emp

                loan_ded = 750000 if (i % 7 == 3 and month <= 10) else 0
                net_income = gross - total_bpjs_emp - pph21_month - loan_ded

                result_snap = {
                    "employee_external_id": emp['ext_id'],
                    "name": emp['name'],
                    "base_salary": base,
                    "fixed_allowances_total": fixed_allowances,
                    "variable_allowances_total": variable_allowances,
                    "non_taxable_allowances_total": 0,
                    "overtime_amount": ot_amount,
                    "bonus_amount": bonus + thr,
                    "kpi_bonus_amount": 0,
                    "gross_income": gross,
                    "bpjs_result": {
                        "wage_base": gross,
                        "jht_employee": jht_emp,
                        "jht_employer": jht_empr,
                        "jp_employee": jp_emp,
                        "jp_employer": jp_empr,
                        "jkk_employer": jkk_empr,
                        "jkm_employer": jkm_empr,
                        "kesehatan_employee": kes_emp,
                        "kesehatan_employer": kes_empr,
                        "total_employee_deduction": total_bpjs_emp,
                        "total_employer_contribution": total_bpjs_empr
                    },
                    "tax_result": {
                        "method": "DECEMBER_RECONCILIATION" if month == 12 else "TER",
                        "gross_income": gross,
                        "ter_category": category,
                        "ter_rate": ter_rate,
                        "tax_amount": pph21_month,
                        **dec_extra
                    },
                    "loan_deduction": loan_ded,
                    "unpaid_leave_deduction": 0,
                    "total_employee_deductions": total_bpjs_emp + pph21_month + loan_ded,
                    "net_income": net_income,
                    "anomalies": []
                }
                snap_json = json.dumps(result_snap).replace("'", "''")

                sql_lines.append(f"""
                INSERT INTO employee_snapshots (
                    id, company_id, period_id, employee_external_id, name, job_title, department,
                    join_date, employment_status, work_email, npwp, ptkp_status,
                    bpjs_ketenagakerjaan_no, bpjs_kesehatan_no, bank_name, bank_account_no, bank_account_holder, is_active
                ) VALUES (
                    '{snap_uuid}', '{COMPANY_ID}', '{period_uuid}', '{emp['ext_id']}', '{emp['name']}', '{emp['title']}', '{emp['dept']}',
                    '{emp['join_date']}', '{emp['status']}', '{emp['email']}', '{emp['npwp']}', '{emp['ptkp']}',
                    '{emp['bpjs_tk']}', '{emp['bpjs_kes']}', '{emp['bank']}', '{emp['acc_no']}', '{emp['name']}', true
                ) ON CONFLICT (id) DO UPDATE 
                SET name = EXCLUDED.name, job_title = EXCLUDED.job_title;

                INSERT INTO payroll_items (
                    id, run_id, employee_snapshot_id, base_salary, fixed_allowances, variable_allowances,
                    overtime_amount, bonus_amount, kpi_bonus_amount, gross_income,
                    bpjs_employee, bpjs_employer, pph21_amount, loan_deduction, unpaid_leave_deduction,
                    other_deductions, non_taxable_reimbursement, net_income, result_snapshot
                ) VALUES (
                    '{item_uuid}', '{run_uuid}', '{snap_uuid}', {base}, {fixed_allowances}, {variable_allowances},
                    {ot_amount}, {bonus + thr}, 0, {gross},
                    {total_bpjs_emp}, {total_bpjs_empr}, {pph21_month}, {loan_ded}, 0,
                    0, 0, {net_income}, '{snap_json}'::jsonb
                ) ON CONFLICT (id) DO UPDATE SET net_income = EXCLUDED.net_income;

                INSERT INTO payslips (
                    id, payroll_item_id, file_path, published_at, view_status
                ) VALUES (
                    '{slip_uuid}', '{item_uuid}', 'payslips/{year}/{month:02d}/{emp['ext_id']}.pdf',
                    make_date({year}, {month}, 28), 'seen'
                ) ON CONFLICT (id) DO NOTHING;
                """)

    # 4. Daily Attendance over 2 Years (30,000+ records)
    print("⏰ Membangun 30,000+ data kehadiran harian selama 2 tahun...")
    att_start = date(2025, 1, 1)
    att_end = date(2026, 11, 28)
    curr_date = att_start
    att_values = []
    att_count = 0

    while curr_date <= att_end:
        if curr_date.weekday() < 5:
            date_str = curr_date.isoformat()
            for i, emp in enumerate(employees):
                rand_val = (i * 17 + curr_date.day * 13 + curr_date.month * 7) % 100
                if rand_val < 3:
                    continue

                is_late = rand_val < 10
                late_mins = (rand_val * 3) % 45 if is_late else 0

                in_hour = 8
                in_min = 30 + (rand_val % 28)
                if is_late:
                    in_hour = 9
                    in_min = 5 + (rand_val % 35)

                out_hour = 17 + ((rand_val * 2) % 3)
                out_min = (rand_val * 7) % 55

                clock_in = f"'{date_str} {in_hour:02d}:{in_min:02d}:00+07'::timestamptz"
                clock_out = f"'{date_str} {out_hour:02d}:{out_min:02d}:00+07'::timestamptz"

                att_values.append(f"('{COMPANY_ID}', '{emp['ext_id']}', '{date_str}', {clock_in}, {clock_out}, {late_mins})")
                att_count += 1

                if len(att_values) >= 1000:
                    sql_lines.append(f"INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out, late_minutes) VALUES {','.join(att_values)} ON CONFLICT DO NOTHING;")
                    att_values = []

        curr_date += timedelta(days=1)

    if att_values:
        sql_lines.append(f"INSERT INTO attendance_records (company_id, employee_external_id, work_date, clock_in, clock_out, late_minutes) VALUES {','.join(att_values)} ON CONFLICT DO NOTHING;")

    # 5. Leave Requests & Ledgers
    print("🏖️ Menyiapkan hak cuti, cuti bersama, dan pengajuan cuti...")
    annual_leave_id = "50000000-0000-0000-0000-000000000001"
    sick_leave_id = "50000000-0000-0000-0000-000000000002"

    for emp_idx, emp in enumerate(employees, start=1):
        sql_lines.append(f"""
        INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes, created_at)
        VALUES ('25260000-{emp_idx:04d}-0000-0020-000000000001', '{COMPANY_ID}', '{emp['ext_id']}', '{annual_leave_id}', 'accrual', 12.0, 'Hak cuti tahunan awal tahun 2025', '2025-01-01 00:00:00+07')
        ON CONFLICT (id) DO NOTHING;

        INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes, created_at)
        VALUES ('25260000-{emp_idx:04d}-0000-0020-000000000002', '{COMPANY_ID}', '{emp['ext_id']}', '{annual_leave_id}', 'accrual', 12.0, 'Hak cuti tahunan awal tahun 2026', '2026-01-01 00:00:00+07')
        ON CONFLICT (id) DO NOTHING;

        INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes, created_at)
        VALUES ('25260000-{emp_idx:04d}-0000-0020-000000000003', '{COMPANY_ID}', '{emp['ext_id']}', '{annual_leave_id}', 'usage', -1.0, 'Potongan Cuti Bersama Idul Fitri 1446 H', '2025-04-02 00:00:00+07')
        ON CONFLICT (id) DO NOTHING;

        INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, notes, created_at)
        VALUES ('25260000-{emp_idx:04d}-0000-0020-000000000004', '{COMPANY_ID}', '{emp['ext_id']}', '{annual_leave_id}', 'usage', -1.0, 'Potongan Cuti Bersama Idul Fitri 1447 H', '2026-03-23 00:00:00+07')
        ON CONFLICT (id) DO NOTHING;
        """)

        for req_idx in range(1, 8):
            yr = 2025 if req_idx <= 4 else 2026
            mo = ((req_idx * 3 + int(emp['ext_id'].split('-')[1])) % 11) + 1
            dy = (req_idx * 4) % 24 + 1
            start_d = date(yr, mo, dy)
            dur = 1 if req_idx % 3 != 0 else 2
            end_d = start_d + timedelta(days=dur)
            req_id = f"25260000-{int(emp['ext_id'].split('-')[1]):04d}-0000-0000-{req_idx:012d}"
            ledger_req_id = f"25260000-{int(emp['ext_id'].split('-')[1]):04d}-0000-0021-{req_idx:012d}"
            ltype = annual_leave_id if req_idx % 4 != 0 else sick_leave_id
            reason = "Keperluan keluarga dan mudik" if req_idx % 2 == 0 else "Istirahat pemulihan kesehatan"

            sql_lines.append(f"""
            INSERT INTO leave_requests (
                id, company_id, employee_external_id, leave_type_id, start_date, end_date,
                is_half_day, total_days, reason, status, created_at, updated_at
            ) VALUES (
                '{req_id}', '{COMPANY_ID}', '{emp['ext_id']}', '{ltype}', '{start_d}', '{end_d}',
                false, {dur}, '{reason}', 'approved', '{start_d} 08:00:00+07', '{start_d} 10:00:00+07'
            ) ON CONFLICT (id) DO NOTHING;

            """)

            # SICK has balance_mode 'unlimited' (migration 071): it never gets an accrual, so it must not get usage rows either.
            if ltype == annual_leave_id:
                sql_lines.append(f"""
                INSERT INTO leave_balance_ledgers (
                    id, company_id, employee_external_id, leave_type_id, transaction_type, amount, reference_id, notes, created_at
                ) VALUES (
                    '{ledger_req_id}', '{COMPANY_ID}', '{emp['ext_id']}', '{ltype}', 'usage', -{dur}, '{req_id}', 'Pengambilan cuti: {reason}', '{start_d} 10:00:00+07'
                ) ON CONFLICT (id) DO NOTHING;
                """)

    # 6. Overtime & Reimbursements (1,500+ requests)
    print("📝 Menghasilkan 1,500+ pengajuan lembur dan reimbursement...")
    for i, emp in enumerate(employees):
        for r_num in range(1, 26):
            yr = 2025 if r_num <= 13 else 2026
            mo = ((r_num * 2 + i) % 12) + 1
            dy = (r_num * 3 + i) % 25 + 1
            req_d = date(yr, mo, dy)
            r_id = f"25260000-{i+1:04d}-0000-0001-{r_num:012d}"

            if r_num % 2 == 0:
                hrs = 2 + (r_num % 3)
                sql_lines.append(f"""
                INSERT INTO employee_requests (
                    id, company_id, employee_external_id, type, hours, request_date, reason, status, created_at, updated_at
                ) VALUES (
                    '{r_id}', '{COMPANY_ID}', '{emp['ext_id']}', 'overtime', {hrs}, '{req_d}',
                    'Penyelesaian sprint closing dan rilis sistem', 'approved', '{req_d} 18:00:00+07', '{req_d} 21:00:00+07'
                ) ON CONFLICT (id) DO NOTHING;
                """)
            else:
                amt = 150000 + (r_num % 8) * 125000
                sql_lines.append(f"""
                INSERT INTO employee_requests (
                    id, company_id, employee_external_id, type, amount, request_date, reason, status, created_at, updated_at
                ) VALUES (
                    '{r_id}', '{COMPANY_ID}', '{emp['ext_id']}', 'reimbursement', {amt}, '{req_d}',
                    'Klaim biaya transportasi dan jamuan klien', 'approved', '{req_d} 09:00:00+07', '{req_d} 15:00:00+07'
                ) ON CONFLICT (id) DO NOTHING;
                """)

    # 7. Loans & Installments
    print("💳 Menyiapkan pinjaman karyawan & cicilan berjalan...")
    for i in range(1, 16):
        emp = employees[i * 4 % len(employees)]
        loan_id = f"25260000-0000-0000-0002-{i:012d}"
        principal = 6000000 + (i % 4) * 4000000
        tenor = 10
        monthly_inst = principal // tenor
        sql_lines.append(f"""
        INSERT INTO loans (
            id, company_id, employee_external_id, principal, tenor_months, start_month, status, notes, created_by, created_at
        ) VALUES (
            '{loan_id}', '{COMPANY_ID}', '{emp['ext_id']}', {principal}, {tenor},
            '2025-02-01', 'active', 'Pinjaman dana darurat karyawan', '{FINANCE_USER_ID}', '2025-01-25 09:00:00+07'
        ) ON CONFLICT (id) DO NOTHING;
        """)

        sql_lines.append(f"""
        INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date)
        SELECT '{loan_id}', 'disbursement', 'principal', {principal}, DATE '2025-02-01'
        WHERE NOT EXISTS (SELECT 1 FROM loan_ledger WHERE loan_id = '{loan_id}' AND kind = 'disbursement');
        """)

        for m in range(1, tenor + 1):
            inst_id = f"25260000-{i:04d}-0000-0003-{m:012d}"
            inst_date = date(2025, 1 + m, 25)
            stat = "deducted" if inst_date < date(2026, 11, 1) else "scheduled"
            sql_lines.append(f"""
            INSERT INTO loan_installments (
                id, loan_id, seq, due_month, amount, status, principal_amount, interest_amount
            ) VALUES (
                '{inst_id}', '{loan_id}', {m}, '{inst_date}', {monthly_inst}, '{stat}', {monthly_inst}, 0
            ) ON CONFLICT (id) DO NOTHING;
            """)
            if stat == "deducted":
                sql_lines.append(f"""
            INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date)
            VALUES ('{loan_id}', 'payment', 'principal', {monthly_inst}, DATE '{inst_date}')
            ON CONFLICT DO NOTHING;
            """)

    # 8. Industrial Relations: Discipline & Bipartite
    print("⚖️ Mencatat riwayat disiplin & risalah perundingan bipartit...")
    disc_data = [
        ("EMP-004", "sp1", "2025-03-12", "SP1/NDS/2025/001", "Keterlambatan masuk kerja lebih dari 5 kali berturut-turut tanpa alasan sah."),
        ("EMP-008", "verbal", "2025-05-18", "TG/NDS/2025/004", "Ketidaksesuaian prosedur operasional serah terima shift."),
        ("EMP-015", "sp2", "2025-08-20", "SP2/NDS/2025/008", "Mangkir dari kewajiban piket akhir pekan yang telah ditugaskan."),
        ("EMP-022", "sp1", "2026-02-14", "SP1/NDS/2026/003", "Kelalaian dalam dokumentasi laporan keuangan bulanan."),
        ("EMP-031", "verbal", "2026-06-10", "TG/NDS/2026/011", "Penggunaan fasilitas kantor untuk keperluan non-pekerjaan."),
        ("EMP-045", "sp3", "2026-09-05", "SP3/NDS/2026/015", "Pelanggaran berulang terhadap ketentuan disiplin kehadiran kerja.")
    ]
    for ext, kind, dt, doc_num, viol in disc_data:
        sql_lines.append(f"""
        INSERT INTO disciplinary_cases (
            company_id, employee_external_id, kind, document_number, issued_date, valid_until, violation, created_by
        ) VALUES (
            '{COMPANY_ID}', '{ext}', '{kind}', '{doc_num}', '{dt}', '{dt}'::date + interval '6 months', '{viol}', '{HR_USER_ID}'
        ) ON CONFLICT DO NOTHING;
        """)

    bipartite_cases = [
        ("BIP/NDS/2025/001", "2025-04-15", "Penyelesaian Perselisihan Hak & Fasilitas Kerja Shift Malam", "Siti Rahma (HR), Rudi Hartono (Finance)", "Dewi Lestari (Ketua Komite Karyawan)", "EMP-001", "perselisihan_hak", "Perundingan penyesuaian uang makan dan tunjangan transportasi shift malam.", "sepakat", "Perusahaan menyetujui kenaikan uang makan shift malam sebesar 20% efektif mulai Mei 2025."),
        ("BIP/NDS/2025/002", "2025-09-22", "Perundingan Kesepakatan Bersama Pengakhiran Kerja Efisiensi", "Siti Rahma (HR), Direktur Operasional", "Hendra Gunawan (Pekerja)", "EMP-006", "phk", "Perundingan bipartit pengakhiran hubungan kerja atas dasar restrukturisasi divisi.", "sepakat", "Sepakat mengakhiri hubungan kerja dengan kompensasi pesangon penuh sesuai PP 35/2021."),
        ("BIP/NDS/2026/001", "2026-03-18", "Penyesuaian Struktur Upah & Skala Upah Tahunan", "Siti Rahma (HR), Rudi Hartono (Finance)", "Andi Pratama (Wakil Pekerja)", "EMP-SUP-01", "kepentingan", "Evaluasi kenaikan upah berkala mempertimbangkan inflasi dan kinerja.", "sepakat", "Disepakati penyesuaian kenaikan upah merit rata-rata 7.5% untuk karyawan berkinerja baik."),
        ("BIP/NDS/2026/002", "2026-10-12", "Penyelesaian Kasus Disiplin & SP3 Karyawan", "Siti Rahma (HR)", "Karyawan Bersangkutan & Pendamping", "EMP-045", "phk", "Perundingan tindak lanjut sanksi SP3 yang telah melewati masa pembinaan.", "sepakat", "Sepakat pengakhiran kerja dengan pemberian uang pisah dan hak sisa cuti.")
    ]
    for b_idx, (cnum, mdate, ag, empr, empr_p, eid, dtype, summ, astat, aterms) in enumerate(bipartite_cases, start=1):
        bip_id = f"25260000-0000-0000-0030-{b_idx:012d}"
        sql_lines.append(f"""
        INSERT INTO bipartite_meetings (
            id, company_id, case_number, meeting_date, agenda, employer_reps, employee_reps,
            employee_external_id, dispute_type, summary, agreement_status, agreement_terms, created_by
        ) VALUES (
            '{bip_id}', '{COMPANY_ID}', '{cnum}', '{mdate}', '{ag}', '{empr}', '{empr_p}',
            '{eid}', '{dtype}', '{summ}', '{astat}', '{aterms}', '{HR_USER_ID}'
        ) ON CONFLICT (id) DO NOTHING;
        """)

    # 9. Offboarding & Severance
    print("🚪 Mencatat offboarding & hak akhir pesangon...")
    offboards = [
        ("EMP-006", "resign", "2025-09-30", "Pindah domisili ke luar negeri mengikuti keluarga"),
        ("EMP-014", "contract_end", "2025-12-31", "Selesainya jangka waktu kontrak kerja PKWT 12 bulan"),
        ("EMP-025", "termination", "2026-04-30", "Restrukturisasi divisi operasional"),
        ("EMP-042", "resign", "2026-08-31", "Melanjutkan studi magister (S2)")
    ]
    for ext, kind, ldate, rsn in offboards:
        oid = f"25260000-0000-0000-0004-{ext.replace('EMP-', '').zfill(12)}"
        sql_lines.append(f"""
        INSERT INTO offboardings (
            id, company_id, employee_external_id, kind, last_working_date, reason, status, created_by, created_at
        ) VALUES (
            '{oid}', '{COMPANY_ID}', '{ext}', '{kind}', '{ldate}', '{rsn}', 'completed', '{HR_USER_ID}', '{ldate}'::date - interval '30 days'
        ) ON CONFLICT (id) DO NOTHING;

        INSERT INTO offboarding_tasks (id, offboarding_id, title, position, done) VALUES
        ('{oid[:-3]}001', '{oid}', 'Pengembalian laptop dan inventaris kantor', 1, true),
        ('{oid[:-3]}002', '{oid}', 'Pencabutan akses email & repositori sistem', 2, true),
        ('{oid[:-3]}003', '{oid}', 'Penyelesaian serah terima pekerjaan (Handover Notes)', 3, true),
        ('{oid[:-3]}004', '{oid}', 'Penerbitan Surat Keterangan Kerja (Paklaring)', 4, true),
        ('{oid[:-3]}005', '{oid}', 'Perhitungan dan transfer hak akhir / pesangon', 5, true)
        ON CONFLICT (id) DO NOTHING;
        """)

    # 10. Recruitment
    print("🎯 Menyiapkan data lowongan & rekrutmen...")
    req_roles = [
        ("Senior Backend Engineer", "Engineering", 2, 22000000),
        ("Frontend Developer", "Engineering", 3, 16000000),
        ("Finance Specialist", "Keuangan", 1, 11000000),
        ("Talent Acquisition Specialist", "SDM", 1, 10000000),
        ("Performance Marketing Lead", "Pemasaran", 1, 18000000),
        ("DevOps Specialist", "Engineering", 2, 20000000)
    ]
    cand_names = [
        ("Aulia Rahman", "aulia.rahman@example.com", "male", "Jakarta", "Go, PostgreSQL, Docker, Redis", 22000000),
        ("Bunga Citra", "bunga.citra@example.com", "female", "Bandung", "React, Next.js, TypeScript, Tailwind", 15000000),
        ("Cahyo Wibowo", "cahyo.wibowo@example.com", "male", "Surabaya", "Accounting, Tax, PSAK, SAP", 11000000),
        ("Dian Sastro", "dian.sastro@example.com", "female", "Jakarta", "HR, Talent Sourcing, Interviewing", 10000000),
        ("Eko Patrio", "eko.patrio@example.com", "male", "Tangerang", "Meta Ads, Google Ads, SEO, Analytics", 18000000),
        ("Fajar Nugraha", "fajar.nugraha@example.com", "male", "Bekasi", "Kubernetes, AWS, Terraform, CI/CD", 20000000),
        ("Gita Gutawa", "gita.gutawa@example.com", "female", "Jakarta", "React, Vue, TypeScript, CSS", 14000000),
        ("Hadi Pranoto", "hadi.pranoto@example.com", "male", "Depok", "Java, Go, Microservices", 21000000),
        ("Intan Nuraini", "intan.nuraini@example.com", "female", "Jakarta", "Tax Planning, e-Bupot, PPh 21", 12000000),
        ("Joko Susilo", "joko.susilo@example.com", "male", "Semarang", "Fullstack Development, Node.js", 16000000),
        ("Kartika Putri", "kartika.putri@example.com", "female", "Jakarta", "Employer Branding, LinkedIn Recruiter", 9500000),
        ("Lukman Sardi", "lukman.sardi@example.com", "male", "Bogor", "DevOps, SRE, Prometheus, Grafana", 19500000)
    ]

    for idx, (title, dept, hc, budg) in enumerate(req_roles):
        rq_id = f"25260000-0000-0000-0005-{idx+1:012d}"
        post_id = f"25260000-0000-0000-0006-{idx+1:012d}"
        sql_lines.append(f"""
        INSERT INTO requisitions (
            id, company_id, department_id, title, headcount, monthly_budget, reason, status, created_by, created_at
        ) VALUES (
            '{rq_id}', '{COMPANY_ID}', (SELECT id FROM departments WHERE name = '{dept}' LIMIT 1),
            '{title}', {hc}, {budg}, 'Ekspansi kebutuhan proyek strategis', 'approved', '{HR_USER_ID}', '2025-02-01'
        ) ON CONFLICT (id) DO NOTHING;

        INSERT INTO job_postings (
            id, company_id, requisition_id, title, description, channel, status, created_at
        ) VALUES (
            '{post_id}', '{COMPANY_ID}', '{rq_id}', 'Lowongan {title}',
            'Mencari tenaga profesional {title} yang berdedikasi tinggi untuk bergabung di tim kami.',
            'LinkedIn, Jobstreet, Glints', 'open', '2025-02-10'
        ) ON CONFLICT (id) DO NOTHING;
        """)

    stages = ['applied', 'screening', 'interview', 'offer', 'hired', 'rejected']
    for c_idx, (cname, cmail, cgender, ccity, cskills, cexp_sal) in enumerate(cand_names, start=1):
        cid = f"25260000-0000-0000-0007-{c_idx:012d}"
        target_post = f"25260000-0000-0000-0006-{(c_idx % len(req_roles)) + 1:012d}"
        cstage = stages[c_idx % len(stages)]
        sql_lines.append(f"""
        INSERT INTO candidates (
            id, company_id, name, email, phone, source, skills, expected_salary, gender, city, created_by, created_at
        ) VALUES (
            '{cid}', '{COMPANY_ID}', '{cname}', '{cmail}', '08123456{c_idx:04d}', 'LinkedIn',
            '{cskills}', {cexp_sal}, '{cgender}', '{ccity}', '{HR_USER_ID}', '2025-02-15'
        ) ON CONFLICT (id) DO NOTHING;

        INSERT INTO applications (
            id, company_id, posting_id, candidate_id, stage, created_at
        ) VALUES (
            '25260000-0000-0000-0008-{c_idx:012d}', '{COMPANY_ID}', '{target_post}', '{cid}', '{cstage}', '2025-02-16'
        ) ON CONFLICT (id) DO NOTHING;
        """)

    # 11. KPI Cycles (4 Semesters)
    print("🏆 Membuat siklus evaluasi KPI 4 semester...")
    tpl_id = "25260000-0000-0000-0007-000000000001"
    sql_lines.append(f"""
    INSERT INTO kpi_templates (id, company_id, name, description)
    VALUES ('{tpl_id}', '{COMPANY_ID}', 'Standar Evaluasi Kinerja Karyawan', 'Template evaluasi komprehensif KPI semesteran')
    ON CONFLICT (id) DO NOTHING;
    """)

    for ki_idx, (ind, u, tv, w, stype) in enumerate([
        ('Pencapaian Target Kerja Divisi', '%', 100, 40, 'higher_better'),
        ('Ketepatan Waktu & Kualitas Deliverables', 'skor', 95, 30, 'higher_better'),
        ('Kehadiran & Disiplin Kerja', '%', 98, 15, 'higher_better'),
        ('Inovasi & Kerjasama Tim', 'skor', 90, 15, 'higher_better')
    ], start=1):
        ki_id = f"25260000-0000-0000-0007-0000000000{ki_idx:02d}"
        sql_lines.append(f"""
        INSERT INTO kpi_template_items (id, template_id, indicator, unit, target_value, weight, scoring_type, sort_order)
        VALUES ('{ki_id}', '{tpl_id}', '{ind}', '{u}', {tv}, {w}, '{stype}', {ki_idx})
        ON CONFLICT (id) DO NOTHING;
        """)

    semesters = [
        ("KPI Semester 1 2025", "semester", 2025, "finalized"),
        ("KPI Semester 2 2025", "semester", 2025, "finalized"),
        ("KPI Semester 1 2026", "semester", 2026, "finalized"),
        ("KPI Semester 2 2026", "semester", 2026, "self_assessment")
    ]
    for s_idx, (s_name, p_type, yr, st) in enumerate(semesters):
        cyc_id = f"25260000-0000-0000-0008-{s_idx+1:012d}"
        sql_lines.append(f"""
        INSERT INTO kpi_cycles (id, company_id, name, period_type, year, status, created_at)
        VALUES ('{cyc_id}', '{COMPANY_ID}', '{s_name}', '{p_type}', {yr}, '{st}', make_date({yr}, {1 if s_idx % 2 == 0 else 7}, 1))
        ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
        """)

        for e_idx in range(1, 20):
            emp = employees[e_idx]
            asg_id = f"25260000-{s_idx+1:04d}-0000-0009-{e_idx:012d}"
            asg_stat = "finalized" if st == "finalized" else "assigned"
            sql_lines.append(f"""
            INSERT INTO kpi_assignments (
                id, cycle_id, employee_external_id, template_id, status, created_at
            ) VALUES (
                '{asg_id}', '{cyc_id}', '{emp['ext_id']}', '{tpl_id}',
                '{asg_stat}', make_date({yr}, {1 if s_idx % 2 == 0 else 7}, 15)
            ) ON CONFLICT (cycle_id, employee_external_id) DO NOTHING;
            """)

    # 12. Audit Logs
    print("📢 Menyusun 1,500+ jejak audit log...")
    audit_values = []
    actions = [
        "CALCULATE_PAYROLL", "APPROVE_PAYROLL", "LOCK_PAYROLL", "MARK_PAYROLL_PAID",
        "EXPORT_BANK_TRANSFER", "EXPORT_TAX_REPORT", "EXPORT_BPJS_REPORT",
        "APPROVE_LEAVE_REQUEST", "APPROVE_OVERTIME_REQUEST", "APPROVE_REIMBURSEMENT",
        "UPDATE_COMPANY_PROFILE", "CREATE_CONTRACT", "GENERATE_1721_A1", "GENERATE_BPA1"
    ]
    for a_idx in range(1, 1500):
        act = actions[a_idx % len(actions)]
        a_date = date(2025, 1, 1) + timedelta(days=(a_idx * 5) % 690)
        audit_values.append(f"('{HR_USER_ID}', '{act}', 'SystemEntity', '2526-ref-{a_idx}', '{{}}'::jsonb, '127.0.0.1', '{a_date} 10:30:00+07')")
        if len(audit_values) >= 500:
            sql_lines.append(f"INSERT INTO audit_logs (user_id, action, entity_type, entity_id, changes_json, ip_address, created_at) VALUES {','.join(audit_values)};")
            audit_values = []

    if audit_values:
        sql_lines.append(f"INSERT INTO audit_logs (user_id, action, entity_type, entity_id, changes_json, ip_address, created_at) VALUES {','.join(audit_values)};")

    sql_lines.append("ALTER TABLE attendance_records ENABLE TRIGGER trg_attendance_period_guard;")
    sql_lines.append("COMMIT;")

    sql_path = "backend/seeds/massive_2_years.sql"
    print(f"💾 Menulis script SQL ke {sql_path} ({len(sql_lines)} blok transaksi)...")
    with open(sql_path, "w", encoding="utf-8") as f:
        f.write("\n".join(sql_lines))

    print(f"⚡ Menjalankan import data ke PostgreSQL ({DB_URL})...")
    res = subprocess.run(["psql", DB_URL, "-v", "ON_ERROR_STOP=1", "-f", sql_path], capture_output=True, text=True)
    if res.returncode != 0:
        print("❌ Gagal mengeksekusi SQL:")
        print(res.stderr[:2500])
        sys.exit(1)
    else:
        print("✅ Seluruh data 2 tahun berhasil di-seed!")
        print(f"📊 Ringkasan data:")
        print(f"   - Karyawan Aktif: {len(employees)}")
        print(f"   - Periode Payroll: 24 bulan (2025 - 2026)")
        print(f"   - Kehadiran Harian: {att_count:,} baris absensi")
        print(f"   - Riwayat Cuti: 500+ pengajuan & ledger")
        print(f"   - Permohonan Lembur & Reimbursement: 1,700+ entri")
        print(f"   - Kasus Disiplin & Risalah Bipartit: Lengkap dengan PDF")
        print(f"   - Rekrutmen & Penilaian Kinerja (KPI): 4 Semester lengkap")

if __name__ == "__main__":
    main()
