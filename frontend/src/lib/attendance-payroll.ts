import { formatRupiah } from "@/lib/formatters";

export type DeductionKind = "late" | "early_leave";
export type DeductionMethod = "fixed_per_incident" | "per_minute" | "percent_of_daily_wage";
export type AllowanceBasis = "present_day" | "on_time_day";

export interface DeductionRule {
  kind: DeductionKind;
  method: DeductionMethod;
  value: number;
  grace_minutes: number;
  monthly_cap: number | null;
}

export interface AllowanceRule {
  name: string;
  amount: number;
  applies_to: AllowanceBasis;
}

export interface RuleSet {
  version: string;
  deductions: DeductionRule[];
  allowances: AllowanceRule[];
}

export interface RuleVersion extends Omit<RuleSet, "version"> {
  version: string;
  created_at: string;
  created_by: string;
}

export interface RulesResponse {
  integration: "off" | "rules";
  current: RuleSet;
  versions: RuleVersion[];
  earliest_effective: string;
}

export interface MonthSummary {
  work_days: number;
  present_days: number;
  on_time_days: number;
  late_count: number;
  late_minutes: number;
  early_leave_count: number;
  early_leave_minutes: number;
  leave_days: number;
  absent_days: number;
}

export interface PreviewRow {
  employee_id: string;
  name: string;
  department: string;
  summary: MonthSummary;
  deduction: number;
  allowance: number;
}

export interface PreviewResponse {
  month: string;
  employees: number;
  affected: number;
  total_deduction: number;
  total_allowance: number;
  rows: PreviewRow[];
}

export const KIND_LABEL: Record<DeductionKind, string> = { late: "Terlambat", early_leave: "Pulang lebih awal" };

export const METHOD_LABEL: Record<DeductionMethod, string> = {
  fixed_per_incident: "Nominal tetap per kejadian",
  per_minute: "Nominal per menit",
  percent_of_daily_wage: "Persen dari upah harian per kejadian",
};

export const BASIS_LABEL: Record<AllowanceBasis, string> = {
  present_day: "Setiap hari hadir",
  on_time_day: "Setiap hari hadir tepat waktu",
};

export const LEGAL_NOTE =
  "Potongan karena terlambat atau pulang lebih awal hanya sah bila dasar pemotongannya tertulis dalam perjanjian kerja, peraturan perusahaan, atau perjanjian kerja bersama. Pastikan dasar tersebut ada dan sudah diketahui karyawan sebelum aturan diaktifkan; konsultasikan dengan pihak hukum perusahaan. Sistem tidak menilai kesesuaiannya.";

export const TAX_NOTE =
  "Potongan dikenakan setelah pajak, jadi tidak mengurangi dasar PPh 21. Tunjangan kehadiran dihitung sebagai tunjangan tidak tetap: ikut dasar PPh 21 dan tidak masuk dasar BPJS.";

/** Basis points of one day's wage as the percent a person types (5000 -> "50"). */
export function basisToPercentText(bp: number): string {
  return String(bp / 100).replace(".", ",");
}

/** "12,5" or "12.5" percent to basis points; null when not a number within 0-100 with at most two decimals. */
export function percentTextToBasis(text: string): number | null {
  const t = text.trim().replace(",", ".");
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(t)) return null;
  const n = Math.round(Number(t) * 100);
  return n >= 0 && n <= 10000 ? n : null;
}

export function describeDeduction(r: DeductionRule): string {
  const amount =
    r.method === "percent_of_daily_wage" ? `${basisToPercentText(r.value)}% upah harian per kejadian` : r.method === "per_minute" ? `${formatRupiah(r.value)} per menit` : `${formatRupiah(r.value)} per kejadian`;
  const parts = [amount, r.grace_minutes > 0 ? `toleransi ${r.grace_minutes} menit` : "tanpa toleransi tambahan"];
  parts.push(r.monthly_cap === null ? "tanpa batas per bulan" : `maksimal ${formatRupiah(r.monthly_cap)} per bulan`);
  return parts.join(", ");
}

export function describeAllowance(r: AllowanceRule): string {
  return `${formatRupiah(r.amount)}, ${BASIS_LABEL[r.applies_to].toLowerCase()}`;
}

export interface DeductionDraft {
  enabled: boolean;
  method: DeductionMethod;
  /** Rupiah for the fixed and per-minute methods. */
  amount: number | null;
  /** Percent text for the percent method. */
  percent: string;
  grace: string;
  cap: number | null;
}

export interface AllowanceDraft {
  name: string;
  amount: number | null;
  basis: AllowanceBasis;
}

export interface RulesDraft {
  effectiveStart: string;
  late: DeductionDraft;
  early: DeductionDraft;
  allowances: AllowanceDraft[];
}

export const EMPTY_DEDUCTION: DeductionDraft = { enabled: false, method: "fixed_per_incident", amount: null, percent: "", grace: "0", cap: null };

export const MAX_ALLOWANCES = 10;

function deductionPayload(kind: DeductionKind, d: DeductionDraft): { rule?: DeductionRule; error?: string } {
  if (!d.enabled) return {};
  const label = KIND_LABEL[kind].toLowerCase();
  let value: number;
  if (d.method === "percent_of_daily_wage") {
    const bp = percentTextToBasis(d.percent);
    if (bp === null) return { error: `Persentase potongan ${label} harus angka 0 sampai 100 dengan paling banyak dua desimal.` };
    value = bp;
  } else {
    if (d.amount === null || d.amount < 0) return { error: `Nominal potongan ${label} wajib diisi dengan bilangan bulat rupiah.` };
    value = d.amount;
  }
  if (!/^\d{1,3}$/.test(d.grace.trim()) || Number(d.grace) > 240) return { error: `Toleransi potongan ${label} harus 0 sampai 240 menit.` };
  return { rule: { kind, method: d.method, value, grace_minutes: Number(d.grace), monthly_cap: d.cap } };
}

/** Turns the form into the API body, or the first problem in Indonesian. */
export function buildRulesPayload(draft: RulesDraft): { payload?: { effective_start: string; deductions: DeductionRule[]; allowances: AllowanceRule[] }; error?: string } {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(draft.effectiveStart)) return { error: "Tanggal efektif wajib diisi." };
  const deductions: DeductionRule[] = [];
  for (const [kind, d] of [["late", draft.late], ["early_leave", draft.early]] as const) {
    const r = deductionPayload(kind, d);
    if (r.error) return { error: r.error };
    if (r.rule) deductions.push(r.rule);
  }
  const allowances: AllowanceRule[] = [];
  const names = new Set<string>();
  for (const a of draft.allowances) {
    const name = a.name.trim();
    if (!name) return { error: "Nama tunjangan wajib diisi." };
    if (a.amount === null || a.amount < 1) return { error: `Nominal tunjangan "${name}" harus lebih dari nol.` };
    if (names.has(name)) return { error: `Nama tunjangan "${name}" tidak boleh kembar.` };
    names.add(name);
    allowances.push({ name, amount: a.amount, applies_to: a.basis });
  }
  return { payload: { effective_start: draft.effectiveStart, deductions, allowances } };
}

/** The last `count` months, newest first, as YYYY-MM values with Indonesian labels. */
export function recentMonths(count: number, from: Date = new Date()): Array<{ value: string; label: string }> {
  const names = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];
  const out: Array<{ value: string; label: string }> = [];
  for (let i = 0; i < count; i++) {
    const d = new Date(from.getFullYear(), from.getMonth() - i, 1);
    out.push({ value: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`, label: `${names[d.getMonth()]} ${d.getFullYear()}` });
  }
  return out;
}

export type TeamStatus = "on_time" | "late" | "not_yet" | "done" | "leave" | "off";

export const TEAM_STATUS: Record<TeamStatus, { label: string; className: string }> = {
  on_time: { label: "Hadir tepat waktu", className: "bg-success/10 text-success border-success/30" },
  late: { label: "Terlambat", className: "bg-warning/10 text-warning border-warning/30" },
  not_yet: { label: "Belum absen", className: "bg-muted/50 text-muted-foreground border-border" },
  done: { label: "Sudah pulang", className: "bg-primary/10 text-primary border-primary/30" },
  leave: { label: "Cuti", className: "bg-accent text-accent-foreground border-border" },
  off: { label: "Libur / bukan hari kerja", className: "bg-muted/50 text-muted-foreground border-border" },
};

/** Unknown statuses fall back to a neutral badge instead of breaking the page. */
export function teamStatusMeta(status: string): { label: string; className: string } {
  return (TEAM_STATUS as Record<string, { label: string; className: string }>)[status] ?? { label: "Tidak diketahui", className: TEAM_STATUS.off.className };
}

export interface TeamRow {
  employee_id: string;
  name: string;
  department: string;
  status: string;
  clock_in: string;
  clock_out: string;
  late_minutes: number;
  flagged: boolean;
}

export interface TeamResponse {
  date: string;
  is_workday: boolean;
  scope: "company" | "team";
  counts: Record<string, number>;
  departments: string[];
  total: number;
  items: TeamRow[];
}

export interface RecapRow {
  employee_id: string;
  name: string;
  department: string;
  work_days: number;
  present_days: number;
  late_count: number;
  late_minutes: number;
  early_leave_count: number;
  early_leave_minutes: number;
  absent_days: number;
  leave_days: number;
  overtime_hours: number;
  flagged_count: number;
  estimated_deduction: number | null;
  estimated_allowance: number | null;
}

export interface RecapResponse {
  month: string;
  integration: boolean;
  departments: string[];
  total: number;
  totals: { late_count: number; late_minutes: number; early_leave_count: number; absent_days: number; flagged_count: number };
  items: RecapRow[];
}

export interface PortalMonthSummary {
  work_days: number;
  present_days: number;
  late_count: number;
  late_minutes: number;
  early_leave_count: number;
  early_leave_minutes: number;
  absent_days: number;
  leave_days: number;
  integration: boolean;
  estimated_deduction?: number;
  estimated_allowance?: number;
}

export const ESTIMATE_NOTE = "Ini perkiraan dari aturan perusahaan, belum termasuk koreksi yang masih diproses. Angka final ada pada slip gaji setelah payroll dihitung.";
