-- FIN-12 / DB-01: payroll_runs.total_* were left at 0 by the seed. payroll_items is the source of truth; refresh the cache.
UPDATE payroll_runs pr
SET total_gross = t.gross, total_net = t.net, total_pph21 = t.pph, total_bpjs_employee = t.bpjs_e, total_bpjs_employer = t.bpjs_r
FROM (
    SELECT pr2.id,
           COALESCE(SUM(pi.gross_income), 0)::bigint AS gross, COALESCE(SUM(pi.net_income), 0)::bigint AS net,
           COALESCE(SUM(pi.pph21_amount), 0)::bigint AS pph, COALESCE(SUM(pi.bpjs_employee), 0)::bigint AS bpjs_e,
           COALESCE(SUM(pi.bpjs_employer), 0)::bigint AS bpjs_r
    FROM payroll_runs pr2 LEFT JOIN payroll_items pi ON pi.run_id = pr2.id
    GROUP BY pr2.id
) t
WHERE pr.id = t.id
  AND (pr.total_gross, pr.total_net, pr.total_pph21, pr.total_bpjs_employee, pr.total_bpjs_employer)
      IS DISTINCT FROM (t.gross, t.net, t.pph, t.bpjs_e, t.bpjs_r);
