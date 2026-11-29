# Flow rework: one app, role-based menus, payroll approval, real approvals

## Rulings
- Ruling: single app, menus per role, `/portal` redirects into it — user chose it — cost if wrong: route churn.
- Ruling: payroll status `draft → calculated → reviewed → approved → locked(published) → paid` — user chose Finance approval step — cost if wrong: extra step for small companies.
- Ruling: build approvals backend now, delete mock store `frontend/src/lib/approvals.ts` — user chose it.

## Findings that drive the work (from backend map)
- Every role in the `/api/admin` allow-list can call every write route; no per-route guard. Supervisor cannot reach admin at all.
- `calculate` inserts a new `payroll_runs` row on every call; `lock` updates unconditionally and publishes payslips; `approved`/`paid` are never set.
- Nothing lists/approves/rejects `leave_requests` or `employee_requests`; leave submit writes no ledger usage, audit, or notification.
- Employee ↔ user ↔ supervisor links are only by `employee_external_id` strings; seed has no employees, supervisor mappings, or balances.
- `payroll_periods.status`, `leave_requests.status`, `employee_requests.status` have no CHECK constraint.

## Phase 1 — Foundation (frontend)
Single shell with role-based nav, `/portal/*` redirects, role from JWT, route guard per menu. No backend change.
Menus: Employee = Beranda, Slip Gaji, Cuti, Pengajuan. Supervisor adds Persetujuan Tim. HR = Beranda, Meja Saya, Payroll, Sinkronisasi, Cuti, KPI, Pengaturan. Finance = Beranda, Meja Saya, Payroll (approve/export), Pengaturan (read).

## Phase 2 — Backend permissions + payroll flow (needs migration 003)
- Migration 003: CHECK on the three status columns; `reviewed_at/by`, `approved_at/by` on payroll_periods; decided_by/decided_at/decision_note on leave_requests and employee_requests; supervisor seed.
- Per-route role guards (HR: calculate/review/sync; Finance: approve/export; Super Admin: all).
- Transition methods with current-state checks inside `DB::transaction`-style `tx` + `FOR UPDATE`; calculate reuses the period's run instead of inserting a new one; publish payslips only on lock.
- Tests: transitions, role matrix, double-calculate, double-lock.

## Phase 3 — Approvals backend + frontend
- Endpoints: portal submit overtime/reimbursement, list own requests, cancel; supervisor/HR list + approve/reject; ledger usage row on leave approval; audit + notification rows.
- Meja Saya and Persetujuan Tim read the API; delete `lib/approvals.ts`.

## Phase 4 — Employee pages redesign
Beranda (saldo cuti, slip terbaru, pengajuan saya), Slip Gaji, Cuti, Pengajuan — same shell and design system.

## Needs user permission before it runs
- Applying migration 003 to `payroll_db` (dev database).

## Status (2026-11-27)
- Phase 1 done (shared shell, role nav, redirects).
- Phase 2 done: migration 003 applied, status machine + per-route guards, `review/approve/return/lock`, frontend payroll page rewritten.
- Phase 3 done: migration 004 applied, `/api/approvals`, `/api/portal/requests*`, ledger usage on leave approval, notifications + audit; mock store removed; `/portal/requests` pages added.
- Integration tests run against `payroll_test` only: `TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/payroll_test?sslmode=disable go test ./tests`.

## Carry-over
- Calculate is not one transaction; two concurrent calculates can overwrite each other's run.
- Dev DB has no employees or supervisor mappings, so approval screens are empty until data is synced/seeded.
- No vitest in the frontend yet; `lib/money.ts` and formatters are untested on the client.
- Loan requests exist in the schema and permission rules but have no submit UI or repayment schedule.
- Notifications are written but nothing displays them yet.
- Phase 4 (employee pages redesign) still open.
