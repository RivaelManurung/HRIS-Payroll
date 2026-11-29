-- 001_initial_schema.sql
-- Indonesian HRIS & Payroll Complete Schema
-- Supporting Row Level Security, Immutable Audit Trail, and Period Snapshots

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- 1. COMPANIES & ROLES
CREATE TABLE IF NOT EXISTS companies (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS roles (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(50) UNIQUE NOT NULL,
    description TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 2. USERS & RBAC
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) UNIQUE,
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role_id UUID NOT NULL REFERENCES roles(id),
    name VARCHAR(255) NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_users_employee_ext ON users(employee_external_id);
CREATE INDEX IF NOT EXISTS idx_users_company ON users(company_id);

-- 3. AUDIT LOGS (Immutable)
CREATE TABLE IF NOT EXISTS audit_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID REFERENCES users(id),
    action VARCHAR(100) NOT NULL,
    entity_type VARCHAR(100) NOT NULL,
    entity_id VARCHAR(100) NOT NULL,
    changes_json JSONB,
    ip_address VARCHAR(50),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_entity ON audit_logs(entity_type, entity_id);

-- 4. EMPLOYEE SNAPSHOTS (Locked per period)
CREATE TABLE IF NOT EXISTS employee_snapshots (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    period_id UUID, -- nullable until tied to a specific period or base pool
    employee_external_id VARCHAR(100) NOT NULL,
    name VARCHAR(255) NOT NULL,
    job_title VARCHAR(150),
    department VARCHAR(150),
    manager_external_id VARCHAR(100),
    join_date DATE NOT NULL,
    employment_status VARCHAR(50) NOT NULL, -- permanent, contract, daily
    work_email VARCHAR(255),
    npwp VARCHAR(50), -- Encrypted or masked at rest
    ptkp_status VARCHAR(10) NOT NULL, -- TK/0..TK/3, K/0..K/3
    bpjs_ketenagakerjaan_no VARCHAR(100),
    bpjs_kesehatan_no VARCHAR(100),
    bank_name VARCHAR(100),
    bank_account_no VARCHAR(100), -- Encrypted at rest
    bank_account_holder VARCHAR(255),
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_emp_snap_ext_period ON employee_snapshots(employee_external_id, period_id);

-- 5. SUPERVISOR MANUAL MAPPING
CREATE TABLE IF NOT EXISTS supervisor_mappings (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    supervisor_external_id VARCHAR(100) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(company_id, employee_external_id)
);

-- 6. SALARY STRUCTURE & PAY COMPONENTS
CREATE TABLE IF NOT EXISTS salary_structures (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    base_salary BIGINT NOT NULL, -- Stored in whole Rupiah (int64)
    effective_start_date DATE NOT NULL,
    effective_end_date DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_salary_struct_ext ON salary_structures(employee_external_id);

CREATE TABLE IF NOT EXISTS pay_components (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(150) NOT NULL,
    type VARCHAR(50) NOT NULL, -- fixed_allowance, variable_allowance, bonus, deduction, reimbursement
    is_taxable BOOLEAN DEFAULT TRUE,
    is_bpjs_base BOOLEAN DEFAULT FALSE,
    is_fixed BOOLEAN DEFAULT TRUE,
    default_amount BIGINT DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(company_id, code)
);

-- 7. REGULATORY CONFIGURATION (TODO-VERIFY flags apply)
CREATE TABLE IF NOT EXISTS tax_rules (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(100) NOT NULL,
    year INT NOT NULL,
    effective_start DATE NOT NULL,
    effective_end DATE,
    description TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS ter_rates (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    category VARCHAR(5) NOT NULL, -- 'A', 'B', 'C'
    min_gross BIGINT NOT NULL,
    max_gross BIGINT NOT NULL, -- -1 represents no ceiling
    rate_percentage NUMERIC(6, 4) NOT NULL, -- e.g. 0.0525 for 5.25%
    effective_start DATE NOT NULL,
    effective_end DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_ter_lookup ON ter_rates(category, min_gross, max_gross);

CREATE TABLE IF NOT EXISTS pph21_brackets (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    layer INT NOT NULL,
    min_taxable_income BIGINT NOT NULL,
    max_taxable_income BIGINT NOT NULL, -- -1 represents no ceiling
    rate_percentage NUMERIC(6, 4) NOT NULL,
    effective_start DATE NOT NULL,
    effective_end DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS ptkp_values (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    status_code VARCHAR(10) UNIQUE NOT NULL, -- TK/0, TK/1, ..., K/3
    annual_amount BIGINT NOT NULL,
    effective_start DATE NOT NULL,
    effective_end DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS bpjs_rules (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    jht_employee_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.02,
    jht_employer_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.037,
    jp_employee_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.01,
    jp_employer_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.02,
    jp_wage_ceiling BIGINT NOT NULL DEFAULT 10042300,
    jkm_employer_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.003,
    jkk_risk_class_1_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.0024,
    jkk_risk_class_2_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.0054,
    jkk_risk_class_3_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.0089,
    jkk_risk_class_4_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.0127,
    jkk_risk_class_5_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.0174,
    kesehatan_employee_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.01,
    kesehatan_employer_rate NUMERIC(6, 4) NOT NULL DEFAULT 0.04,
    kesehatan_wage_ceiling BIGINT NOT NULL DEFAULT 12000000,
    effective_start DATE NOT NULL,
    effective_end DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 8. PAYROLL PROCESSING
CREATE TABLE IF NOT EXISTS payroll_periods (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    year INT NOT NULL,
    month INT NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'draft', -- draft, calculated, approved, locked, paid
    locked_at TIMESTAMP WITH TIME ZONE,
    locked_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(company_id, year, month)
);

CREATE TABLE IF NOT EXISTS payroll_runs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    period_id UUID NOT NULL REFERENCES payroll_periods(id) ON DELETE CASCADE,
    run_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    total_gross BIGINT NOT NULL DEFAULT 0,
    total_net BIGINT NOT NULL DEFAULT 0,
    total_pph21 BIGINT NOT NULL DEFAULT 0,
    total_bpjs_employee BIGINT NOT NULL DEFAULT 0,
    total_bpjs_employer BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS payroll_items (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    run_id UUID NOT NULL REFERENCES payroll_runs(id) ON DELETE CASCADE,
    employee_snapshot_id UUID NOT NULL REFERENCES employee_snapshots(id),
    base_salary BIGINT NOT NULL,
    fixed_allowances BIGINT NOT NULL DEFAULT 0,
    variable_allowances BIGINT NOT NULL DEFAULT 0,
    overtime_amount BIGINT NOT NULL DEFAULT 0,
    bonus_amount BIGINT NOT NULL DEFAULT 0,
    kpi_bonus_amount BIGINT NOT NULL DEFAULT 0,
    gross_income BIGINT NOT NULL,
    bpjs_employee BIGINT NOT NULL DEFAULT 0,
    bpjs_employer BIGINT NOT NULL DEFAULT 0,
    pph21_amount BIGINT NOT NULL DEFAULT 0,
    loan_deduction BIGINT NOT NULL DEFAULT 0,
    unpaid_leave_deduction BIGINT NOT NULL DEFAULT 0,
    other_deductions BIGINT NOT NULL DEFAULT 0,
    non_taxable_reimbursement BIGINT NOT NULL DEFAULT 0,
    net_income BIGINT NOT NULL,
    result_snapshot JSONB NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_payroll_items_run ON payroll_items(run_id);
CREATE INDEX IF NOT EXISTS idx_payroll_items_snapshot ON payroll_items(employee_snapshot_id);

CREATE TABLE IF NOT EXISTS variable_inputs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    period_id UUID NOT NULL REFERENCES payroll_periods(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    pay_component_id UUID NOT NULL REFERENCES pay_components(id),
    amount BIGINT NOT NULL,
    source VARCHAR(50) NOT NULL, -- manual, import, leave, kpi, request
    source_ref_id VARCHAR(100),
    notes TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_var_inputs_period_emp ON variable_inputs(period_id, employee_external_id);

CREATE TABLE IF NOT EXISTS payslips (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    payroll_item_id UUID NOT NULL REFERENCES payroll_items(id) ON DELETE CASCADE,
    file_path VARCHAR(500),
    published_at TIMESTAMP WITH TIME ZONE,
    view_status VARCHAR(50) DEFAULT 'unseen', -- unseen, viewed, downloaded
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 9. LEAVE MODULE
CREATE TABLE IF NOT EXISTS leave_types (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(150) NOT NULL,
    is_paid BOOLEAN DEFAULT TRUE,
    requires_attachment BOOLEAN DEFAULT FALSE,
    max_consecutive_days INT DEFAULT 0, -- 0 for unlimited
    gender_specific VARCHAR(20) DEFAULT 'all', -- all, male, female
    half_day_allowed BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(company_id, code)
);

CREATE TABLE IF NOT EXISTS leave_policies (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    leave_type_id UUID NOT NULL REFERENCES leave_types(id) ON DELETE CASCADE,
    entitlement_days INT NOT NULL,
    accrual_method VARCHAR(50) DEFAULT 'annual_frontload', -- annual_frontload, monthly
    eligibility_months INT DEFAULT 0,
    carry_over_limit INT DEFAULT 0,
    expiry_months INT DEFAULT 12,
    effective_start DATE NOT NULL,
    effective_end DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS leave_balance_ledgers (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    leave_type_id UUID NOT NULL REFERENCES leave_types(id) ON DELETE CASCADE,
    transaction_type VARCHAR(50) NOT NULL, -- accrual, usage, adjustment, carry_over, expiry
    amount NUMERIC(5, 2) NOT NULL, -- Positive for accrual/adjustment, negative for usage
    reference_id VARCHAR(100), -- E.g. leave_request_id
    notes TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_leave_ledger_emp ON leave_balance_ledgers(company_id, employee_external_id, leave_type_id);

CREATE TABLE IF NOT EXISTS holidays (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID REFERENCES companies(id) ON DELETE CASCADE, -- NULL means national universal
    date DATE NOT NULL,
    name VARCHAR(255) NOT NULL,
    is_joint_leave BOOLEAN DEFAULT FALSE, -- Cuti Bersama
    year INT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_holidays_date ON holidays(date);

CREATE TABLE IF NOT EXISTS leave_requests (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    leave_type_id UUID NOT NULL REFERENCES leave_types(id),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    is_half_day BOOLEAN DEFAULT FALSE,
    half_day_portion VARCHAR(20), -- first_half, second_half
    total_days NUMERIC(5, 2) NOT NULL,
    reason TEXT NOT NULL,
    attachment_url VARCHAR(500),
    status VARCHAR(50) NOT NULL DEFAULT 'pending', -- draft, pending, approved, rejected, cancelled
    workflow_instance_id UUID,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 10. KPI MODULE
CREATE TABLE IF NOT EXISTS kpi_templates (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    description TEXT,
    target_role VARCHAR(100),
    target_department VARCHAR(100),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS kpi_template_items (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    template_id UUID NOT NULL REFERENCES kpi_templates(id) ON DELETE CASCADE,
    indicator VARCHAR(255) NOT NULL,
    unit VARCHAR(50) NOT NULL,
    target_value NUMERIC(12, 2) NOT NULL,
    weight NUMERIC(5, 2) NOT NULL, -- e.g. 20.00 (%)
    scoring_type VARCHAR(50) DEFAULT 'higher_better', -- higher_better, lower_better, exact
    sort_order INT DEFAULT 0
);

CREATE TABLE IF NOT EXISTS kpi_cycles (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    period_type VARCHAR(50) NOT NULL, -- quarterly, semester, annual
    year INT NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'setup', -- setup, active, self_assessment, supervisor_review, calibration, finalized
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS kpi_assignments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    cycle_id UUID NOT NULL REFERENCES kpi_cycles(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    template_id UUID NOT NULL REFERENCES kpi_templates(id),
    status VARCHAR(50) DEFAULT 'assigned',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(cycle_id, employee_external_id)
);

CREATE TABLE IF NOT EXISTS kpi_scores (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    assignment_id UUID NOT NULL REFERENCES kpi_assignments(id) ON DELETE CASCADE,
    indicator VARCHAR(255) NOT NULL,
    unit VARCHAR(50) NOT NULL,
    target_value NUMERIC(12, 2) NOT NULL,
    weight NUMERIC(5, 2) NOT NULL,
    actual_value NUMERIC(12, 2) DEFAULT 0,
    self_score NUMERIC(5, 2) DEFAULT 0,
    supervisor_score NUMERIC(5, 2) DEFAULT 0,
    comments TEXT,
    evidence_url VARCHAR(500),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS kpi_grade_scales (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    score_min NUMERIC(5, 2) NOT NULL,
    score_max NUMERIC(5, 2) NOT NULL,
    grade VARCHAR(10) NOT NULL, -- A, B, C, D, E
    bonus_multiplier NUMERIC(5, 2) NOT NULL, -- e.g. 1.5, 1.0, 0.5
    effective_start DATE NOT NULL,
    effective_end DATE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS kpi_results (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    assignment_id UUID UNIQUE NOT NULL REFERENCES kpi_assignments(id) ON DELETE CASCADE,
    raw_weighted_score NUMERIC(5, 2) NOT NULL,
    calibrated_score NUMERIC(5, 2) NOT NULL,
    grade VARCHAR(10) NOT NULL,
    bonus_multiplier NUMERIC(5, 2) NOT NULL,
    calibration_notes TEXT,
    finalized_by UUID REFERENCES users(id),
    finalized_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 11. EMPLOYEE REQUESTS & LOANS
CREATE TABLE IF NOT EXISTS employee_requests (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    type VARCHAR(50) NOT NULL, -- overtime, reimbursement, loan
    amount BIGINT DEFAULT 0,
    hours NUMERIC(4, 2) DEFAULT 0,
    request_date DATE NOT NULL,
    reason TEXT NOT NULL,
    attachment_url VARCHAR(500),
    status VARCHAR(50) NOT NULL DEFAULT 'pending', -- draft, pending, approved, rejected, cancelled
    workflow_instance_id UUID,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS loan_schedules (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    employee_request_id UUID NOT NULL REFERENCES employee_requests(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    installment_number INT NOT NULL,
    total_installments INT NOT NULL,
    amount BIGINT NOT NULL,
    deduction_period_id UUID REFERENCES payroll_periods(id),
    status VARCHAR(50) DEFAULT 'pending', -- pending, deducted
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 12. GENERIC WORKFLOW APPROVAL ENGINE
CREATE TABLE IF NOT EXISTS workflow_definitions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    module_type VARCHAR(50) NOT NULL, -- leave, kpi, request_overtime, request_reimbursement, request_loan
    name VARCHAR(150) NOT NULL,
    steps_json JSONB NOT NULL, -- e.g. [{"step": 1, "role": "Supervisor"}, {"step": 2, "role": "HR Payroll"}]
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS workflow_instances (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    definition_id UUID NOT NULL REFERENCES workflow_definitions(id),
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    current_step INT NOT NULL DEFAULT 1,
    status VARCHAR(50) NOT NULL DEFAULT 'in_progress', -- in_progress, approved, rejected, cancelled
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS workflow_steps (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    instance_id UUID NOT NULL REFERENCES workflow_instances(id) ON DELETE CASCADE,
    step_number INT NOT NULL,
    approver_role VARCHAR(50) NOT NULL,
    approver_user_id UUID REFERENCES users(id),
    status VARCHAR(50) NOT NULL DEFAULT 'pending', -- pending, approved, rejected
    comments TEXT,
    decided_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 13. NOTIFICATIONS & ANNOUNCEMENTS
CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    message TEXT NOT NULL,
    channel VARCHAR(50) DEFAULT 'in_app', -- in_app, email
    is_read BOOLEAN DEFAULT FALSE,
    metadata_json JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS announcements (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    content TEXT NOT NULL,
    priority VARCHAR(20) DEFAULT 'normal', -- low, normal, high
    published_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
