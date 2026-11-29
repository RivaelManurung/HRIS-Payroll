-- DB-14: indexes for foreign keys that had none (payroll_runs and payslips are covered by the unique indexes in 057).
CREATE INDEX IF NOT EXISTS idx_users_role ON users (role_id);
CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_leave_requests_type ON leave_requests (leave_type_id);
CREATE INDEX IF NOT EXISTS idx_leave_ledger_type ON leave_balance_ledgers (leave_type_id);
CREATE INDEX IF NOT EXISTS idx_variable_inputs_component ON variable_inputs (pay_component_id);
CREATE INDEX IF NOT EXISTS idx_loan_installments_period ON loan_installments (payroll_period_id);
CREATE INDEX IF NOT EXISTS idx_kpi_assignments_template ON kpi_assignments (template_id);
CREATE INDEX IF NOT EXISTS idx_kpi_template_items_template ON kpi_template_items (template_id);
CREATE INDEX IF NOT EXISTS idx_workflow_steps_instance ON workflow_steps (instance_id);
CREATE INDEX IF NOT EXISTS idx_workflow_steps_approver ON workflow_steps (approver_user_id);
CREATE INDEX IF NOT EXISTS idx_workflow_instances_definition ON workflow_instances (definition_id);
CREATE INDEX IF NOT EXISTS idx_bonus_runs_period ON bonus_runs (period_id);
CREATE INDEX IF NOT EXISTS idx_interviews_application ON interviews (application_id);
CREATE INDEX IF NOT EXISTS idx_interviews_interviewer ON interviews (interviewer_user_id);
CREATE INDEX IF NOT EXISTS idx_applications_candidate ON applications (candidate_id);
CREATE INDEX IF NOT EXISTS idx_job_postings_requisition ON job_postings (requisition_id);
CREATE INDEX IF NOT EXISTS idx_offers_application ON offers (application_id);

-- DB-23: vocabularies the code already restricts, now also enforced by the database.
ALTER TABLE pay_components DROP CONSTRAINT IF EXISTS pay_components_type_check;
ALTER TABLE pay_components ADD CONSTRAINT pay_components_type_check
  CHECK (type IN ('fixed_allowance', 'variable_allowance', 'bonus', 'deduction', 'reimbursement'));
ALTER TABLE employee_requests DROP CONSTRAINT IF EXISTS employee_requests_type_check;
ALTER TABLE employee_requests ADD CONSTRAINT employee_requests_type_check
  CHECK (type IN ('leave', 'overtime', 'reimbursement', 'loan'));
ALTER TABLE document_templates DROP CONSTRAINT IF EXISTS document_templates_kind_check;
ALTER TABLE document_templates ADD CONSTRAINT document_templates_kind_check
  CHECK (kind IN ('offer_letter', 'warning_letter', 'employment_certificate'));
ALTER TABLE recruitment_approvals DROP CONSTRAINT IF EXISTS recruitment_approvals_kind_check;
ALTER TABLE recruitment_approvals ADD CONSTRAINT recruitment_approvals_kind_check
  CHECK (kind IN ('requisition', 'offer'));
ALTER TABLE loan_schedules DROP CONSTRAINT IF EXISTS loan_schedules_status_check;
ALTER TABLE loan_schedules ADD CONSTRAINT loan_schedules_status_check CHECK (status IN ('pending', 'deducted'));
ALTER TABLE workflow_instances DROP CONSTRAINT IF EXISTS workflow_instances_status_check;
ALTER TABLE workflow_instances ADD CONSTRAINT workflow_instances_status_check
  CHECK (status IN ('in_progress', 'approved', 'rejected', 'cancelled'));
ALTER TABLE workflow_steps DROP CONSTRAINT IF EXISTS workflow_steps_status_check;
ALTER TABLE workflow_steps ADD CONSTRAINT workflow_steps_status_check CHECK (status IN ('pending', 'approved', 'rejected'));

-- DB-20: business dates follow Asia/Jakarta whatever the server default is.
DO $$ BEGIN
  EXECUTE format('ALTER DATABASE %I SET timezone = %L', current_database(), 'Asia/Jakarta');
END $$;
