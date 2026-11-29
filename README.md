# Sistem Payroll & HRIS Indonesia (Indonesian Payroll System)

Internal Payroll and Human Resource Information System (HRIS) designed specifically for companies in Indonesia, fully compliant with **PPh 21 TER (PMK 168/2023)**, **Pasal 17 UU HPP (UU No. 7/2021)**, **BPJS Ketenagakerjaan & Kesehatan**, and **PP 35/2021 (Overtime & PKWT)**.

Built with **Golang (Clean Architecture / DDD)** backend and **Next.js 14 App Router + shadcn/ui + Tailwind CSS** frontend.

---

## ⚡ 1-Command Startup Workflow

You can start the entire system (database migrations, seed data, unit tests, backend API, and frontend portal) with a single command:

```bash
./start.sh
```

Or using Makefile:

```bash
make dev
```

### URLs
- **Admin Dashboard**: [http://localhost:3000/admin](http://localhost:3000/admin) (Desktop-first for HR, Finance, Approvers, and Auditors)
- **Employee Portal**: [http://localhost:3000/portal](http://localhost:3000/portal) (Responsive web for all employees and supervisors)
- **Login Screen**: [http://localhost:3000/login](http://localhost:3000/login)
- **Backend REST API**: [http://localhost:8080](http://localhost:8080)

---

## 🔐 Demo Credentials

All seeded accounts use password `password123`, accepted only while the API runs with `DEMO_PASSWORD_LOGIN=true` (set by `start.sh`, development only).
The seeded accounts also carry a well-known password hash. With `APP_ENV=production` the API refuses to start if `DEMO_PASSWORD_LOGIN` is on, if `JWT_SECRET` / `DATA_ENCRYPTION_KEY` are missing, short or the built-in development values, if `DATABASE_URL`, `APP_URL` or `CORS_ALLOWED_ORIGINS` are missing, or if any active user still has a weak password. See "Go-live" below.

| Role | Email | External ID | Access Surface |
| :--- | :--- | :--- | :--- |
| **HR Payroll** | `hr@payroll.com` | `EMP-HR-01` | Admin Dashboard (Payroll, Sync, Leave, KPI) |
| **Super Admin** | `admin@payroll.com` | `EMP-ADM-01` | Full System Access & Tenant Settings |
| **Finance** | `finance@payroll.com` | `EMP-FIN-01` | Admin Dashboard (Financial Review & Bank Export) |
| **Supervisor** | `supervisor@payroll.com` | `EMP-SUP-01` | Employee Portal + Team Approvals & Calendar |
| **Employee** | `employee@payroll.com` | `EMP-001` | Employee Portal (Own Payslips, Leave, KPI) |

---

## Database migrations

All schema changes live in `backend/migrations/*.sql` and are applied by a runner that records each file (with a checksum) in `schema_migrations`, one transaction per file. An applied file that was edited afterwards makes the runner fail; add a new migration instead.

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/payroll_db?sslmode=disable"
make migrate                                  # = cd backend && go run ./cmd/migrate up
cd backend && go run ./cmd/migrate status     # applied / pending / changed / missing
cd backend && go run ./cmd/migrate baseline   # ONCE, on a database built by hand: record all files as applied without running them
```

## Continuous integration

`.github/workflows/ci.yml` runs on every push to `main` and every pull request.

- **backend**: starts a Postgres 16 service with an empty `payroll_test` database, applies every migration through the runner (`go run ./cmd/migrate up`), then runs `go build`, `go vet`, `gofmt -l` and `go test ./...` serially. The job fails if any database test skipped because the database was missing.
- **frontend**: `pnpm install --frozen-lockfile`, `tsc --noEmit`, `next lint`, `vitest run`, `pnpm build`.

Locally, point `TEST_DATABASE_URL` at a database whose name ends in `_test`; tests skip otherwise and never touch `payroll_db`.

Session and logging settings: `JWT_TTL` (Go duration, default `8h` in production and `24h` otherwise) sets the token lifetime; `POST /api/auth/logout` revokes the caller's earlier tokens. The API writes JSON logs (`log/slog`) with request id and user id, never request bodies or query strings.

## Go-live checklist

1. Back up the database (`pg_dump -Fc`), see `docs/ops/RUNBOOK.md`.
2. Set `APP_ENV=production`, `APP_URL`, `CORS_ALLOWED_ORIGINS`, `DATABASE_URL`, `JWT_SECRET` (>= 32 chars), `DATA_ENCRYPTION_KEY` (exactly 32 chars); leave `DEMO_PASSWORD_LOGIN` unset. `.env.example` lists everything.
3. `go run ./cmd/migrate up`, then create a real admin account with a strong password.
4. `go run ./cmd/migrate harden-production` disables the seeded demo accounts that still use a weak password and ends their sessions.
5. Start the API; `/health` (liveness) and `/ready` (database) must answer 200.

`docker compose up --build` runs the same flow (postgres, one-shot `migrate`, backend, frontend) and refuses to start until the required variables are set.

---

## 🏛️ System Architecture

```
Sistem-payroll/
├── backend/                             # Golang 1.22+ Clean Architecture
│   ├── cmd/api/main.go                  # Server entrypoint (Chi router, Postgres pool, graceful shutdown)
│   ├── cmd/migrate/main.go              # Migration runner + harden-production
│   ├── internal/domain/                 # PURE business logic (Zero DB or framework deps)
│   │   ├── payroll/                     # Pipeline: Base + Allowances - BPJS - PPh21 - Deductions
│   │   ├── tax/                         # PPh 21: TER (Categories A, B, C) + December Art. 17
│   │   ├── bpjs/                        # JHT (2%/3.7%), JP (1%/2% ceiling), JKK, JKM, Kesehatan
│   │   ├── leave/                       # Working days counter (excl. holidays/weekends), balance ledger
│   │   ├── kpi/                         # Weighted scoring, grade scale (A-E), bonus multiplier
│   │   ├── overtime/                    # PP 35/2021 overtime hourly divisor (1/173) & multipliers
│   │   └── workflow/                    # Generic multi-step approval state machine
│   ├── internal/infrastructure/         # Adapters & services
│   │   ├── syncadapter/                 # CsvEmployeeSource (CSV/Excel) & ApiEmployeeSource
│   │   ├── pdf/                         # Fast pure Go payslip PDF generator (gofpdf)
│   │   ├── exporter/                    # Bank transfer CSV (BCA, Mandiri) & Accounting Journal CSV
│   │   ├── security/                    # AES-256-GCM encryption for NPWP, bank accounts
│   │   └── auth/                        # JWT authentication & bcrypt password hashing
│   └── tests/                           # Authorization & RLS security unit tests
├── frontend/                            # Next.js 14 App Router (TypeScript strict mode)
│   ├── src/app/
│   │   ├── (admin)/admin/               # Desktop-first Admin Dashboard
│   │   │   ├── page.tsx                 # Overview metrics
│   │   │   ├── employee-sync/           # Employee Sync Adapter (CSV/Excel upload & diff preview)
│   │   │   ├── payroll/                 # Period calculation, anomaly review, lock, bank export
│   │   │   ├── leave/                   # Leave types, policies, holiday configuration, approvals
│   │   │   ├── kpi/                     # Cycles, template items, calibration & bonus finalization
│   │   │   └── settings/                # Regulatory rates with effective dates & TODO-VERIFY flags
│   │   ├── (portal)/portal/             # Responsive Mobile-first Employee Portal
│   │   │   ├── page.tsx                 # Portal dashboard (balances, latest payslip, cycle)
│   │   │   ├── payslips/                # Payslips list, YTD income summary, PDF download
│   │   │   ├── leave/                   # Request leave (auto holiday-aware day counter), history
│   │   │   └── team/                    # Supervisor additions: team approvals inbox & calendar
│   │   └── login/page.tsx               # Login page with quick demo switcher
│   └── src/components/ui/               # shadcn/ui primitives (Button, Card, Badge, Table, Tabs...)
├── Makefile                             # Workflow targets: dev, test, build, migrate, migrate-status
├── start.sh                             # Single-command startup orchestration
└── docker-compose.yml                   # Containerized stack
```

---

## 🧪 Unit Tests & Verification

### Running the Tests
```bash
make test
```
Or directly:
```bash
cd backend && go test ./internal/domain/... ./tests -v
```

### Test Coverage Highlights
- **Payroll Engine (25+ Scenarios)**:
  1. Regular employee with fixed allowances and TER Category A
  2. Salary exceeding JP wage ceiling (Rp 15M > Rp 10,042,300)
  3. Salary exceeding BPJS Kesehatan ceiling (Rp 25M > Rp 12M)
  4. Executive salary exceeding both JP and Kesehatan ceilings (Rp 60M)
  5. Workday overtime pay calculation (PP 35/2021)
  6. Weekend/holiday overtime pay calculation (PP 35/2021)
  7. Religious Holiday Allowance (THR) irregular income
  8. Mid-month joiner prorated salary
  9. Mid-month leaver prorated salary
  10. December reconciliation with underpayment (additional tax withheld)
  11. December reconciliation with overpayment (tax refund to employee)
  12. Non-NPWP tax surcharge calculation
  13. TER Category A mapping (TK/0, TK/1, K/0)
  14. TER Category B mapping (TK/2, TK/3, K/1, K/2)
  15. TER Category C mapping (K/3)
  16. Approved employee loan installment deduction
  17. Unpaid leave deduction (Base Salary / 21 working days)
  18. KPI performance bonus calculation (Grade A 1.5x multiplier)
  19. Non-taxable medical reimbursement (increases take-home pay without increasing tax)
  20. Negative net pay anomaly detection
  21. High-earner executive in Article 17 top layer (> Rp 5 Billion annual)
  22. Zero base salary intern edge case
  23. Minimum wage employee below taxable threshold (0% TER)
  24. Combined simultaneous inputs (overtime + bonus + loan + unpaid leave + reimbursement)
  25. Mid-year exit leaver reconciliation
- **Leave Engine Tests**:
  - Balance calculation from append-only ledger (accrual, usage, adjustment, carry-over, expiry)
  - Working days counting excluding Saturdays, Sundays, and Indonesian holidays / cuti bersama
  - Half-day leave counting (0.5 days)
  - Date interval overlap detection with active requests
  - Insufficient balance validation
  - Unpaid leave payroll deduction formula
- **KPI Engine Tests**:
  - Weighted indicator scoring
  - Validation that weights must sum to 100%
  - Enterprise grade scale mapping (A, B, C, D, E) and bonus multiplier calculation
- **Authorization & Security Tests**:
  - Employee A cannot read Employee B's payslip PDF (returns 403 Forbidden)
  - Supervisor cannot read direct reports' salary data in payroll processing (returns 403 Forbidden)
  - Regular employee cannot access admin employee sync (returns 403 Forbidden)
  - HR Payroll and Finance have authorized access to payroll runs and periods

---

## 📋 Regulatory Configurations (`TODO-VERIFY`)

All statutory numbers live in configuration tables with effective date ranges and are never hardcoded:

| Parameter | Configuration Value | Regulation Reference | Verification Flag |
| :--- | :--- | :--- | :--- |
| **BPJS JHT** | Employee: **2.0%**, Employer: **3.7%** | PP 46/2015 | `TODO-VERIFY` |
| **BPJS JP** | Employee: **1.0%**, Employer: **2.0%** | PP 45/2015 | `TODO-VERIFY` |
| **BPJS JP Ceiling** | **Rp 10.042.300 / month** | Kepmen/BPJS TK Annual Ceiling | `TODO-VERIFY` |
| **BPJS JKM** | Employer: **0.30%** | PP 44/2015 | `TODO-VERIFY` |
| **BPJS JKK** | Employer: **0.24% - 1.74%** (Class 1-5) | PP 44/2015 | `TODO-VERIFY` |
| **BPJS Kesehatan** | Employee: **1.0%**, Employer: **4.0%** | Perpres 64/2020 | `TODO-VERIFY` |
| **Kesehatan Ceiling**| **Rp 12.000.000 / month** | Perpres 64/2020 | `TODO-VERIFY` |
| **PPh 21 TER A** | TK/0 (54M), TK/1 (58.5M), K/0 (58.5M) | PMK 168/2023 | `TODO-VERIFY` |
| **PPh 21 TER B** | TK/2 (63M), TK/3 (67.5M), K/1 (63M), K/2 (67.5M) | PMK 168/2023 | `TODO-VERIFY` |
| **PPh 21 TER C** | K/3 (72M) | PMK 168/2023 | `TODO-VERIFY` |
| **PPh 21 Art. 17** | 0-60M (5%), 60-250M (15%), 250-500M (25%), 500M-5B (30%), >5B (35%) | UU HPP No. 7/2021 | `TODO-VERIFY` |
| **Biaya Jabatan** | 5% of gross, maximum **Rp 500.000/month** or **Rp 6.000.000/year** | UU PPh & PMK 168/2023 | `TODO-VERIFY` |
| **Overtime Divisor** | **1/173** of base salary + fixed allowances | PP 35/2021 Art 31 | `TODO-VERIFY` |
| **Overtime Workday** | 1st hour: **1.5×**, Subsequent hours: **2.0×** | PP 35/2021 Art 31 | `TODO-VERIFY` |
| **Overtime Holiday** | 1-8 hrs: **2.0×**, 9th hr: **3.0×**, 10+ hrs: **4.0×** | PP 35/2021 Art 31 | `TODO-VERIFY` |
| **Unpaid Leave Divisor**| Standard working days in month (Default: **21** or **22**) | Indonesian Labor Practice | `TODO-VERIFY` |
# HRIS-Payroll
