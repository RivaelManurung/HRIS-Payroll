-- 002_seed_data.sql
-- Seed default roles, company, admin accounts, PTKP, BPJS, PPh21 TER, Leave types, KPI grades

-- 1. ROLES
INSERT INTO roles (id, name, description) VALUES
('10000000-0000-0000-0000-000000000001', 'Super Admin', 'Full system access and tenant management'),
('10000000-0000-0000-0000-000000000002', 'HR Payroll', 'Manages payroll calculations, components, and approvals'),
('10000000-0000-0000-0000-000000000003', 'Finance', 'Reviews payroll costs, bank transfers, and financial reports'),
('10000000-0000-0000-0000-000000000004', 'Approver', 'Workflow approver for leaves, requests, and payrolls'),
('10000000-0000-0000-0000-000000000005', 'Auditor', 'Read-only access for compliance and audit logs'),
('10000000-0000-0000-0000-000000000006', 'Supervisor', 'Access to team leaves, KPI reviews, and subordinate requests'),
('10000000-0000-0000-0000-000000000007', 'Employee', 'Self-service portal access for own profile, payslips, leaves, KPI')
ON CONFLICT (id) DO NOTHING;

-- 2. COMPANY
INSERT INTO companies (id, code, name) VALUES
('20000000-0000-0000-0000-000000000001', 'CMP-001', 'PT Nusantara Digital Solusi')
ON CONFLICT (id) DO NOTHING;

-- 3. USERS (Passwords hashed with bcrypt: default 'password123')
-- Hash for 'password123': $2a$10$7rXg5Y5k10sY7dCg0f7j9.s5eKq5R0W8Yk5mR7j0K9lQ0w2G0w3yK
-- Using valid bcrypt hash: $2a$10$wT8BcvsV99.F7P6xT8H2EerP1nS8eD74U5u7uS1zP/k6U1Xp4JvVy
INSERT INTO users (id, company_id, employee_external_id, email, password_hash, role_id, name, is_active) VALUES
('30000000-0000-0000-0000-000000000001', '20000000-0000-0000-0000-000000000001', 'EMP-ADM-01', 'admin@payroll.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', '10000000-0000-0000-0000-000000000001', 'Budi Administrator', TRUE),
('30000000-0000-0000-0000-000000000002', '20000000-0000-0000-0000-000000000001', 'EMP-HR-01', 'hr@payroll.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', '10000000-0000-0000-0000-000000000002', 'Siti Rahma HR', TRUE),
('30000000-0000-0000-0000-000000000003', '20000000-0000-0000-0000-000000000001', 'EMP-FIN-01', 'finance@payroll.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', '10000000-0000-0000-0000-000000000003', 'Ahmad Finance', TRUE),
('30000000-0000-0000-0000-000000000004', '20000000-0000-0000-0000-000000000001', 'EMP-SUP-01', 'supervisor@payroll.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', '10000000-0000-0000-0000-000000000006', 'Hendro Supervisor', TRUE),
('30000000-0000-0000-0000-000000000005', '20000000-0000-0000-0000-000000000001', 'EMP-001', 'employee@payroll.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', '10000000-0000-0000-0000-000000000007', 'Dewi Lestari', TRUE),
('30000000-0000-0000-0000-000000000006', '20000000-0000-0000-0000-000000000001', 'EMP-002', 'joko@payroll.com', '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi', '10000000-0000-0000-0000-000000000007', 'Joko Susanto', TRUE)
ON CONFLICT (id) DO NOTHING;

-- 4. PTKP VALUES (TODO-VERIFY)
INSERT INTO ptkp_values (id, status_code, annual_amount, effective_start) VALUES
(uuid_generate_v4(), 'TK/0', 54000000, '2024-01-01'),
(uuid_generate_v4(), 'TK/1', 58500000, '2024-01-01'),
(uuid_generate_v4(), 'TK/2', 63000000, '2024-01-01'),
(uuid_generate_v4(), 'TK/3', 67500000, '2024-01-01'),
(uuid_generate_v4(), 'K/0', 58500000, '2024-01-01'),
(uuid_generate_v4(), 'K/1', 63000000, '2024-01-01'),
(uuid_generate_v4(), 'K/2', 67500000, '2024-01-01'),
(uuid_generate_v4(), 'K/3', 72000000, '2024-01-01')
ON CONFLICT (status_code) DO NOTHING;

-- 5. ARTICLE 17 PROGRESSIVE TAX BRACKETS (UU HPP No. 7/2021) (TODO-VERIFY)
INSERT INTO pph21_brackets (id, layer, min_taxable_income, max_taxable_income, rate_percentage, effective_start) VALUES
(uuid_generate_v4(), 1, 0, 60000000, 0.0500, '2024-01-01'),
(uuid_generate_v4(), 2, 60000001, 250000000, 0.1500, '2024-01-01'),
(uuid_generate_v4(), 3, 250000001, 500000000, 0.2500, '2024-01-01'),
(uuid_generate_v4(), 4, 500000001, 5000000000, 0.3000, '2024-01-01'),
(uuid_generate_v4(), 5, 5000000001, -1, 0.3500, '2024-01-01');

-- 6. BPJS RULES (TODO-VERIFY)
INSERT INTO bpjs_rules (
    id, jht_employee_rate, jht_employer_rate, jp_employee_rate, jp_employer_rate,
    jp_wage_ceiling, jkm_employer_rate, jkk_risk_class_1_rate, jkk_risk_class_2_rate,
    jkk_risk_class_3_rate, jkk_risk_class_4_rate, jkk_risk_class_5_rate,
    kesehatan_employee_rate, kesehatan_employer_rate, kesehatan_wage_ceiling, effective_start
) VALUES (
    '40000000-0000-0000-0000-000000000001',
    0.0200, 0.0370, 0.0100, 0.0200,
    10042300, 0.0030, 0.0024, 0.0054,
    0.0089, 0.0127, 0.0174,
    0.0100, 0.0400, 12000000, '2024-01-01'
) ON CONFLICT (id) DO NOTHING;

-- 7. TER RATES SAMPLE / BASE SEED (PMK 168/2023) (TODO-VERIFY)
-- Category A: TK/0, TK/1, K/0
INSERT INTO ter_rates (id, category, min_gross, max_gross, rate_percentage, effective_start) VALUES
(uuid_generate_v4(), 'A', 0, 5400000, 0.0000, '2024-01-01'),
(uuid_generate_v4(), 'A', 5400001, 5650000, 0.0025, '2024-01-01'),
(uuid_generate_v4(), 'A', 5650001, 5950000, 0.0050, '2024-01-01'),
(uuid_generate_v4(), 'A', 5950001, 6300000, 0.0075, '2024-01-01'),
(uuid_generate_v4(), 'A', 6300001, 6750000, 0.0100, '2024-01-01'),
(uuid_generate_v4(), 'A', 6750001, 7500000, 0.0125, '2024-01-01'),
(uuid_generate_v4(), 'A', 7500001, 8550000, 0.0150, '2024-01-01'),
(uuid_generate_v4(), 'A', 8550001, 9650000, 0.0175, '2024-01-01'),
(uuid_generate_v4(), 'A', 9650001, 10050000, 0.0200, '2024-01-01'),
(uuid_generate_v4(), 'A', 10050001, 10350000, 0.0225, '2024-01-01'),
(uuid_generate_v4(), 'A', 10350001, 10700000, 0.0250, '2024-01-01'),
(uuid_generate_v4(), 'A', 10700001, 11050000, 0.0300, '2024-01-01'),
(uuid_generate_v4(), 'A', 11050001, 11600000, 0.0350, '2024-01-01'),
(uuid_generate_v4(), 'A', 11600001, 12500000, 0.0400, '2024-01-01'),
(uuid_generate_v4(), 'A', 12500001, 13750000, 0.0500, '2024-01-01'),
(uuid_generate_v4(), 'A', 13750001, 15100000, 0.0600, '2024-01-01'),
(uuid_generate_v4(), 'A', 15100001, 16950000, 0.0700, '2024-01-01'),
(uuid_generate_v4(), 'A', 16950001, 19750000, 0.0800, '2024-01-01'),
(uuid_generate_v4(), 'A', 19750001, 24150000, 0.0900, '2024-01-01'),
(uuid_generate_v4(), 'A', 24150001, 26450000, 0.1000, '2024-01-01'),
(uuid_generate_v4(), 'A', 26450001, 28000000, 0.1100, '2024-01-01'),
(uuid_generate_v4(), 'A', 28000001, 30050000, 0.1200, '2024-01-01'),
(uuid_generate_v4(), 'A', 30050001, 32400000, 0.1300, '2024-01-01'),
(uuid_generate_v4(), 'A', 32400001, 35400000, 0.1400, '2024-01-01'),
(uuid_generate_v4(), 'A', 35400001, 39100000, 0.1500, '2024-01-01'),
(uuid_generate_v4(), 'A', 39100001, 43850000, 0.1600, '2024-01-01'),
(uuid_generate_v4(), 'A', 43850001, 47800000, 0.1700, '2024-01-01'),
(uuid_generate_v4(), 'A', 47800001, 51400000, 0.1800, '2024-01-01'),
(uuid_generate_v4(), 'A', 51400001, 56300000, 0.1900, '2024-01-01'),
(uuid_generate_v4(), 'A', 56300001, 62200000, 0.2000, '2024-01-01'),
(uuid_generate_v4(), 'A', 62200001, 68600000, 0.2100, '2024-01-01'),
(uuid_generate_v4(), 'A', 68600001, 77500000, 0.2200, '2024-01-01'),
(uuid_generate_v4(), 'A', 77500001, 89000000, 0.2300, '2024-01-01'),
(uuid_generate_v4(), 'A', 8900001, 103000000, 0.2400, '2024-01-01'),
(uuid_generate_v4(), 'A', 103000001, 125000000, 0.2500, '2024-01-01'),
(uuid_generate_v4(), 'A', 125000001, 157000000, 0.2600, '2024-01-01'),
(uuid_generate_v4(), 'A', 157000001, 206000000, 0.2700, '2024-01-01'),
(uuid_generate_v4(), 'A', 206000001, 337000000, 0.2800, '2024-01-01'),
(uuid_generate_v4(), 'A', 337000001, 454000000, 0.2900, '2024-01-01'),
(uuid_generate_v4(), 'A', 454000001, 550000000, 0.3000, '2024-01-01'),
(uuid_generate_v4(), 'A', 550000001, 695000000, 0.3100, '2024-01-01'),
(uuid_generate_v4(), 'A', 695000001, 910000000, 0.3200, '2024-01-01'),
(uuid_generate_v4(), 'A', 910000001, 1400000000, 0.3300, '2024-01-01'),
(uuid_generate_v4(), 'A', 1400000001, -1, 0.3400, '2024-01-01');

-- Category B: TK/2, TK/3, K/1, K/2
INSERT INTO ter_rates (id, category, min_gross, max_gross, rate_percentage, effective_start) VALUES
(uuid_generate_v4(), 'B', 0, 6200000, 0.0000, '2024-01-01'),
(uuid_generate_v4(), 'B', 6200001, 6500000, 0.0025, '2024-01-01'),
(uuid_generate_v4(), 'B', 6500001, 6850000, 0.0050, '2024-01-01'),
(uuid_generate_v4(), 'B', 6850001, 7300000, 0.0075, '2024-01-01'),
(uuid_generate_v4(), 'B', 7300001, 9200000, 0.0100, '2024-01-01'),
(uuid_generate_v4(), 'B', 9200001, 10750000, 0.0150, '2024-01-01'),
(uuid_generate_v4(), 'B', 10750001, 12500000, 0.0200, '2024-01-01'),
(uuid_generate_v4(), 'B', 12500001, 15000000, 0.0400, '2024-01-01'),
(uuid_generate_v4(), 'B', 15000001, 20000000, 0.0700, '2024-01-01'),
(uuid_generate_v4(), 'B', 20000001, 30000000, 0.1000, '2024-01-01'),
(uuid_generate_v4(), 'B', 30000001, 50000000, 0.1500, '2024-01-01'),
(uuid_generate_v4(), 'B', 50000001, 100000000, 0.2000, '2024-01-01'),
(uuid_generate_v4(), 'B', 100000001, -1, 0.2500, '2024-01-01');

-- Category C: K/3
INSERT INTO ter_rates (id, category, min_gross, max_gross, rate_percentage, effective_start) VALUES
(uuid_generate_v4(), 'C', 0, 6600000, 0.0000, '2024-01-01'),
(uuid_generate_v4(), 'C', 6600001, 6950000, 0.0025, '2024-01-01'),
(uuid_generate_v4(), 'C', 6950001, 7350000, 0.0050, '2024-01-01'),
(uuid_generate_v4(), 'C', 7350001, 7800000, 0.0075, '2024-01-01'),
(uuid_generate_v4(), 'C', 7800001, 10000000, 0.0100, '2024-01-01'),
(uuid_generate_v4(), 'C', 10000001, 15000000, 0.0300, '2024-01-01'),
(uuid_generate_v4(), 'C', 15000001, 25000000, 0.0600, '2024-01-01'),
(uuid_generate_v4(), 'C', 25000001, 50000000, 0.1200, '2024-01-01'),
(uuid_generate_v4(), 'C', 50000001, -1, 0.2000, '2024-01-01');

-- 8. STANDARD PAY COMPONENTS
INSERT INTO pay_components (id, company_id, code, name, type, is_taxable, is_bpjs_base, is_fixed, default_amount) VALUES
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'BASE', 'Gaji Pokok (Base Salary)', 'fixed_allowance', TRUE, TRUE, TRUE, 8000000),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'TJ_JABATAN', 'Tunjangan Jabatan', 'fixed_allowance', TRUE, TRUE, TRUE, 1500000),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'TJ_KOMUNIKASI', 'Tunjangan Komunikasi', 'fixed_allowance', TRUE, FALSE, TRUE, 500000),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'TJ_MAKAN', 'Tunjangan Makan', 'variable_allowance', TRUE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'TJ_TRANSPORT', 'Tunjangan Transportasi', 'variable_allowance', TRUE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'OVERTIME', 'Uang Lembur (Overtime)', 'variable_allowance', TRUE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'BONUS_KPI', 'Bonus Kinerja (KPI)', 'bonus', TRUE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'THR', 'Tunjangan Hari Raya (THR)', 'bonus', TRUE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'REIMBURSEMENT', 'Klaim Penggantian Biaya (Reimbursement)', 'reimbursement', FALSE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'DED_LOAN', 'Cicilan Pinjaman Karyawan', 'deduction', FALSE, FALSE, FALSE, 0),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'DED_UNPAID_LEAVE', 'Potongan Cuti Tidak Berbayar (Unpaid Leave)', 'deduction', FALSE, FALSE, FALSE, 0)
ON CONFLICT (company_id, code) DO NOTHING;

-- 9. LEAVE TYPES & POLICIES
INSERT INTO leave_types (id, company_id, code, name, is_paid, requires_attachment, max_consecutive_days, gender_specific, half_day_allowed) VALUES
('50000000-0000-0000-0000-000000000001', '20000000-0000-0000-0000-000000000001', 'ANNUAL', 'Cuti Tahunan (Annual Leave)', TRUE, FALSE, 12, 'all', TRUE),
('50000000-0000-0000-0000-000000000002', '20000000-0000-0000-0000-000000000001', 'SICK', 'Cuti Sakit (Sick Leave)', TRUE, TRUE, 14, 'all', FALSE),
('50000000-0000-0000-0000-000000000003', '20000000-0000-0000-0000-000000000001', 'MATERNITY', 'Cuti Melahirkan (Maternity Leave)', TRUE, TRUE, 90, 'female', FALSE),
('50000000-0000-0000-0000-000000000004', '20000000-0000-0000-0000-000000000001', 'UNPAID', 'Cuti Di Luar Tanggungan (Unpaid Leave)', FALSE, FALSE, 30, 'all', FALSE)
ON CONFLICT (company_id, code) DO NOTHING;

INSERT INTO leave_policies (id, leave_type_id, entitlement_days, accrual_method, eligibility_months, carry_over_limit, expiry_months, effective_start) VALUES
(uuid_generate_v4(), '50000000-0000-0000-0000-000000000001', 12, 'annual_frontload', 12, 6, 6, '2024-01-01')
ON CONFLICT DO NOTHING;

-- 10. KPI GRADE SCALES
INSERT INTO kpi_grade_scales (id, company_id, score_min, score_max, grade, bonus_multiplier, effective_start) VALUES
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 90.00, 100.00, 'A', 1.50, '2024-01-01'),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 80.00, 89.99, 'B', 1.20, '2024-01-01'),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 70.00, 79.99, 'C', 1.00, '2024-01-01'),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 60.00, 69.99, 'D', 0.50, '2024-01-01'),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 0.00, 59.99, 'E', 0.00, '2024-01-01')
ON CONFLICT DO NOTHING;

-- 11. HOLIDAYS 2024 & 2025 (Sample Indonesian National Holidays & Cuti Bersama)
INSERT INTO holidays (id, company_id, date, name, is_joint_leave, year) VALUES
(uuid_generate_v4(), NULL, '2024-01-01', 'Tahun Baru 2024 Masehi', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-02-08', 'Isra Mikraj Nabi Muhammad SAW', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-02-09', 'Cuti Bersama Tahun Baru Imlek', TRUE, 2024),
(uuid_generate_v4(), NULL, '2024-02-10', 'Tahun Baru Imlek 2575 Kongzili', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-03-11', 'Hari Suci Nyepi', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-03-29', 'Wafat Yesus Kristus', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-04-10', 'Hari Raya Idul Fitri 1445 H', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-04-11', 'Hari Raya Idul Fitri 1445 H', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-04-08', 'Cuti Bersama Idul Fitri', TRUE, 2024),
(uuid_generate_v4(), NULL, '2024-04-09', 'Cuti Bersama Idul Fitri', TRUE, 2024),
(uuid_generate_v4(), NULL, '2024-04-12', 'Cuti Bersama Idul Fitri', TRUE, 2024),
(uuid_generate_v4(), NULL, '2024-04-15', 'Cuti Bersama Idul Fitri', TRUE, 2024),
(uuid_generate_v4(), NULL, '2024-05-01', 'Hari Buruh Internasional', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-05-09', 'Kenaikan Yesus Kristus', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-05-23', 'Hari Raya Waisak 2568 BE', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-06-01', 'Hari Lahir Pancasila', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-06-17', 'Hari Raya Idul Adha 1445 H', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-07-07', 'Tahun Baru Islam 1446 H', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-08-17', 'Hari Kemerdekaan RI Ke-79', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-09-16', 'Maulid Nabi Muhammad SAW', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-12-25', 'Hari Raya Natal', FALSE, 2024),
(uuid_generate_v4(), NULL, '2024-12-26', 'Cuti Bersama Hari Raya Natal', TRUE, 2024)
ON CONFLICT DO NOTHING;

-- 12. INITIAL WORKFLOW DEFINITIONS
INSERT INTO workflow_definitions (id, company_id, module_type, name, steps_json) VALUES
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'leave', 'Standard Leave Approval', '[{"step": 1, "role": "Supervisor"}, {"step": 2, "role": "HR Payroll"}]'::jsonb),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'request_overtime', 'Overtime Approval Workflow', '[{"step": 1, "role": "Supervisor"}, {"step": 2, "role": "HR Payroll"}]'::jsonb),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'request_reimbursement', 'Reimbursement Approval Workflow', '[{"step": 1, "role": "Supervisor"}, {"step": 2, "role": "Finance"}]'::jsonb),
(uuid_generate_v4(), '20000000-0000-0000-0000-000000000001', 'request_loan', 'Employee Loan Approval Workflow', '[{"step": 1, "role": "HR Payroll"}, {"step": 2, "role": "Finance"}]'::jsonb)
ON CONFLICT DO NOTHING;
