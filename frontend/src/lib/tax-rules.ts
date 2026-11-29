export interface TERTierRule { min_gross: number; max_gross: number; rate: number }
export interface BracketRule { layer: number; min_taxable_income: number; max_taxable_income: number; rate: number }
export interface PTKPRule { status_code: string; annual_amount: number; ter_category: string }
export interface BPJSRates {
  jht_employee_rate: number; jht_employer_rate: number; jp_employee_rate: number; jp_employer_rate: number; jp_wage_ceiling: number;
  jkm_employer_rate: number; jkk_risk_class_rates: number[]; kesehatan_employee_rate: number; kesehatan_employer_rate: number; kesehatan_wage_ceiling: number;
}
export interface TaxRules {
  as_of: string;
  ter: { effective_from: string; categories: Record<string, TERTierRule[]> };
  pasal17: { effective_from: string; brackets: BracketRule[] };
  ptkp: { effective_from: string; values: PTKPRule[] };
  bpjs: { effective_from: string; rates: BPJSRates };
  biaya_jabatan: { rate: number; annual_cap: number; monthly_cap: number };
  versions: Record<string, string[]>;
}

// Rates arrive as fractions (0.02 = 2%); the percentage is display only.
export function formatRatePct(rate: number | undefined | null): string {
  if (rate === undefined || rate === null || !Number.isFinite(rate)) return "-";
  return `${(rate * 100).toLocaleString("id-ID", { maximumFractionDigits: 4 })}%`;
}

export function formatRange(min: number, max: number, formatter: (n: number) => string): string {
  return max === -1 ? `di atas ${formatter(min)}` : `${formatter(min)} s/d ${formatter(max)}`;
}
