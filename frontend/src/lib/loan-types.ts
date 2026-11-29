export interface Loan {
  id: string;
  employee_id: string;
  employee_name: string;
  product_name: string;
  principal: number;
  tenor_months: number;
  start_month: string;
  status: string;
  notes: string;
  deducted_count: number;
  remaining_amount: number;
  outstanding_principal: number;
  arrears: number;
  next_due: string;
}

export interface LoanInstallment {
  seq: number;
  due_month: string;
  amount: number;
  principal: number;
  interest: number;
  status: string;
  period: string;
}

export interface LoanSummary {
  principal_total: number;
  interest_total: number;
  paid_principal: number;
  paid_interest: number;
  outstanding_principal: number;
  outstanding_interest: number;
  arrears: number;
  penalty_owed: number;
  prepaid_principal: number;
  next_due: string;
}

export interface LoanLedgerRow {
  kind: string;
  component: string;
  amount: number;
  value_date: string;
  period: string;
}

export interface LoanRules {
  name?: string;
  method?: string;
  rate_bps?: number;
  max_tenor_months?: number;
  max_salary_multiple?: number;
  max_amount?: number;
  min_service_months?: number;
  penalty_enabled?: boolean;
  penalty_kind?: string;
  penalty_value?: number;
  penalty_grace_days?: number;
  penalty_cap_pct?: number;
  max_postpone_months?: number;
  payoff_discount_max_pct?: number;
  early_repayment?: string;
}

export interface LoanDetail {
  loan: Loan;
  installments: LoanInstallment[];
  summary: LoanSummary;
  ledger: LoanLedgerRow[];
  rules: LoanRules;
}

export interface LoanProduct {
  id: string;
  name: string;
  is_active: boolean;
  max_salary_multiple: number;
  max_amount: number;
  max_tenor_months: number;
  min_service_months: number;
  method: string;
  rate_bps: number;
  penalty_enabled: boolean;
  penalty_kind: string;
  penalty_value: number;
  penalty_grace_days: number;
  penalty_cap_pct: number;
  max_postpone_months: number;
  payoff_discount_max_pct: number;
  early_repayment: string;
  loans_count: number;
}

export interface LoanPreview {
  rows: Array<{ seq: number; due_month: string; principal: number; interest: number; total: number }>;
  interest_total: number;
  total: number;
}

export interface PayoffQuote {
  date: string;
  principal: number;
  interest: number;
  penalty: number;
  discount_max: number;
  total: number;
}
