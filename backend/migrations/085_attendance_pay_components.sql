-- System components for the attendance payroll integration. The engine keys on the codes; the rows give reports and
-- payslips a name. Idempotent per company.
INSERT INTO pay_components (id, company_id, code, name, type, is_taxable, is_bpjs_base, is_fixed, default_amount)
SELECT uuid_generate_v4(), c.id, v.code, v.name, v.type, v.taxable, FALSE, FALSE, 0
FROM companies c
CROSS JOIN (VALUES
    ('DED_LATE',         'Potongan Keterlambatan',        'deduction',          FALSE),
    ('DED_EARLY',        'Potongan Pulang Lebih Awal',    'deduction',          FALSE),
    ('ALLOW_ATTENDANCE', 'Tunjangan Kehadiran',           'variable_allowance', TRUE)
) AS v(code, name, type, taxable)
ON CONFLICT (company_id, code) DO NOTHING;
