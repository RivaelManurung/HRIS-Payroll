-- Demo data for local development only. Safe to re-run: skips employees that already exist.
-- Bank, NPWP and account numbers are obviously fake placeholders.

DO $$
DECLARE
    cid UUID := '20000000-0000-0000-0000-000000000001';
BEGIN
    INSERT INTO employee_snapshots
        (id, company_id, period_id, employee_external_id, name, job_title, department, manager_external_id,
         join_date, employment_status, work_email, npwp, ptkp_status, bank_name, bank_account_no, bank_account_holder, is_active)
    SELECT uuid_generate_v4(), cid, NULL, v.ext, v.name, v.title, v.dept, v.mgr,
           v.joined::date, v.status, v.email, '00.000.000.0-000.000', v.ptkp, v.bank, v.acct, v.name, TRUE
    FROM (VALUES
        ('EMP-ADM-01', 'Budi Administrator',  'Super Admin',          'Operasional', NULL,         '2019-03-01', 'permanent', 'admin@payroll.com',      'K/2',  'BCA',     '0000000001'),
        ('EMP-HR-01',  'Siti Rahma',          'HR Payroll Manager',   'SDM',         NULL,         '2020-06-15', 'permanent', 'hr@payroll.com',         'K/1',  'BCA',     '0000000002'),
        ('EMP-FIN-01', 'Rudi Hartono',        'Finance Manager',      'Keuangan',    NULL,         '2018-01-10', 'permanent', 'finance@payroll.com',    'K/2',  'Mandiri', '0000000003'),
        ('EMP-SUP-01', 'Andi Pratama',        'Engineering Lead',     'Engineering', NULL,         '2019-09-02', 'permanent', 'supervisor@payroll.com', 'K/1',  'BCA',     '0000000004'),
        ('EMP-001',    'Dewi Lestari',        'Software Engineer',    'Engineering', 'EMP-SUP-01', '2022-02-14', 'permanent', 'employee@payroll.com',   'TK/0', 'BCA',     '0000000005'),
        ('EMP-002',    'Joko Susanto',        'Software Engineer',    'Engineering', 'EMP-SUP-01', '2023-05-08', 'contract',  'joko@payroll.com',       'K/0',  'Mandiri', '0000000006'),
        ('EMP-003',    'Maya Anggraini',      'QA Engineer',          'Engineering', 'EMP-SUP-01', '2024-01-22', 'permanent', 'maya@payroll.com',       'TK/0', 'BCA',     '0000000007'),
        ('EMP-004',    'Rizky Maulana',       'Accountant',           'Keuangan',    'EMP-FIN-01', '2021-07-05', 'permanent', 'rizky@payroll.com',      'K/0',  'BCA',     '0000000008'),
        ('EMP-005',    'Putri Wulandari',     'Tax Specialist',       'Keuangan',    'EMP-FIN-01', '2022-10-17', 'permanent', 'putri@payroll.com',      'TK/0', 'Mandiri', '0000000009'),
        ('EMP-006',    'Hendra Gunawan',      'Operations Officer',   'Operasional', 'EMP-ADM-01', '2020-11-30', 'permanent', 'hendra@payroll.com',     'K/3',  'BCA',     '0000000010'),
        ('EMP-007',    'Lina Marlina',        'Marketing Executive',  'Pemasaran',   'EMP-ADM-01', '2024-08-12', 'contract',  'lina@payroll.com',       'TK/0', 'BCA',     '0000000011'),
        ('EMP-008',    'Fajar Nugroho',       'Content Specialist',   'Pemasaran',   'EMP-ADM-01', '2025-04-01', 'contract',  'fajar@payroll.com',      'TK/0', 'Mandiri', '0000000012'),
        ('EMP-009',    'Ayu Ningsih',         'HR Officer',           'SDM',         'EMP-HR-01',  '2023-03-20', 'permanent', 'ayu@payroll.com',        'K/0',  'BCA',     '0000000013'),
        ('EMP-010',    'Bagus Setiawan',      'Junior Developer',     'Engineering', 'EMP-SUP-01', '2026-11-10', 'contract',  'bagus@payroll.com',      'TK/0', 'BCA',     '0000000014')
    ) AS v(ext, name, title, dept, mgr, joined, status, email, ptkp, bank, acct)
    WHERE NOT EXISTS (
        SELECT 1 FROM employee_snapshots e
        WHERE e.company_id = cid AND e.employee_external_id = v.ext AND e.period_id IS NULL
    );

    INSERT INTO salary_structures (id, company_id, employee_external_id, base_salary, effective_start_date)
    SELECT uuid_generate_v4(), cid, v.ext, v.salary, LEAST(COALESCE(j.join_date, DATE '2026-01-01'), DATE '2026-01-01')
    FROM (VALUES
        ('EMP-ADM-01', 25000000), ('EMP-HR-01', 18000000), ('EMP-FIN-01', 22000000), ('EMP-SUP-01', 20000000),
        ('EMP-001', 12000000), ('EMP-002', 9500000), ('EMP-003', 8500000), ('EMP-004', 10000000),
        ('EMP-005', 11000000), ('EMP-006', 8000000), ('EMP-007', 7500000), ('EMP-008', 7000000),
        ('EMP-009', 8500000), ('EMP-010', 6500000)
    ) AS v(ext, salary)
    LEFT JOIN (SELECT DISTINCT employee_external_id, join_date FROM employee_snapshots WHERE company_id = cid AND period_id IS NULL) j ON j.employee_external_id = v.ext
    WHERE NOT EXISTS (SELECT 1 FROM salary_structures s WHERE s.company_id = cid AND s.employee_external_id = v.ext);

    INSERT INTO supervisor_mappings (id, company_id, employee_external_id, supervisor_external_id)
    SELECT uuid_generate_v4(), cid, e.employee_external_id, e.manager_external_id
    FROM employee_snapshots e
    WHERE e.company_id = cid AND e.period_id IS NULL AND e.manager_external_id IS NOT NULL
    ON CONFLICT (company_id, employee_external_id) DO NOTHING;

    INSERT INTO leave_balance_ledgers (id, company_id, employee_external_id, leave_type_id, transaction_type, amount, reference_id, notes)
    SELECT uuid_generate_v4(), cid, e.employee_external_id, lt.id, 'accrual', 12, 'demo-accrual-2026', 'Hak cuti tahunan 2026'
    FROM employee_snapshots e CROSS JOIN leave_types lt
    WHERE e.company_id = cid AND e.period_id IS NULL AND lt.code = 'ANNUAL'
      AND NOT EXISTS (SELECT 1 FROM leave_balance_ledgers l
                      WHERE l.employee_external_id = e.employee_external_id AND l.reference_id = 'demo-accrual-2026');

    IF NOT EXISTS (SELECT 1 FROM employee_requests WHERE company_id = cid AND reason LIKE '[demo]%') THEN
        INSERT INTO employee_requests (id, company_id, employee_external_id, type, amount, hours, request_date, reason, status)
        VALUES
            (uuid_generate_v4(), cid, 'EMP-001', 'overtime', 0, 3, '2026-11-24', '[demo] Deployment rilis v2.0', 'pending'),
            (uuid_generate_v4(), cid, 'EMP-002', 'reimbursement', 450000, 0, '2026-11-20', '[demo] Resep rawat jalan', 'pending'),
            (uuid_generate_v4(), cid, 'EMP-003', 'overtime', 0, 2, '2026-11-18', '[demo] Pengujian regresi akhir bulan', 'pending');
    END IF;

    IF NOT EXISTS (SELECT 1 FROM leave_requests WHERE company_id = cid AND reason LIKE '[demo]%') THEN
        INSERT INTO leave_requests (id, company_id, employee_external_id, leave_type_id, start_date, end_date, total_days, reason, status)
        SELECT uuid_generate_v4(), cid, 'EMP-001', lt.id, '2026-12-22', '2026-12-24', 3, '[demo] Acara keluarga akhir tahun', 'pending'
        FROM leave_types lt WHERE lt.code = 'ANNUAL';
    END IF;
END $$;

-- Offices, office assignment and department heads (needs migration 006).
DO $$
DECLARE cid UUID := '20000000-0000-0000-0000-000000000001';
BEGIN
    INSERT INTO offices (id, company_id, code, name, city, address)
    VALUES (uuid_generate_v4(), cid, 'HQ', 'Kantor Pusat', 'Jakarta', 'Jl. Jenderal Sudirman No. 1, Jakarta'),
           (uuid_generate_v4(), cid, 'BDG', 'Cabang Bandung', 'Bandung', 'Jl. Asia Afrika No. 10, Bandung')
    ON CONFLICT (company_id, name) DO NOTHING;

    UPDATE employee_snapshots e
    SET office_id = (SELECT o.id FROM offices o WHERE o.company_id = cid
                     AND o.name = CASE WHEN e.department = 'Engineering' THEN 'Cabang Bandung' ELSE 'Kantor Pusat' END)
    WHERE e.company_id = cid AND e.period_id IS NULL AND e.office_id IS NULL;

    UPDATE departments d SET head_external_id = v.head
    FROM (VALUES ('Engineering', 'EMP-SUP-01'), ('Keuangan', 'EMP-FIN-01'), ('SDM', 'EMP-HR-01'),
                 ('Operasional', 'EMP-ADM-01'), ('Pemasaran', 'EMP-007')) AS v(name, head)
    WHERE d.company_id = cid AND d.name = v.name AND d.head_external_id IS NULL;
END $$;
