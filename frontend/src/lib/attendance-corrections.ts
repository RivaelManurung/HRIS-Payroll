export type CorrectionStatus = "pending" | "approved" | "rejected" | "cancelled";

export interface RecordImage {
  exists: boolean;
  clock_in?: string;
  clock_out?: string;
  late_minutes?: number;
  early_leave_minutes?: number;
  source?: string;
}

export interface Correction {
  id: string;
  employee_id: string;
  employee_name: string;
  work_date: string;
  requested_clock_in: string;
  requested_clock_out: string;
  reason: string;
  status: CorrectionStatus;
  original: RecordImage | null;
  decided_by_name: string;
  decision_note: string;
  created_at: string;
  decided_at: string | null;
}

export interface HistoryEntry {
  id: string;
  change_kind: "correction" | "hr_correction" | "clock";
  request_id: string;
  before: RecordImage | null;
  after: RecordImage | null;
  changed_by_name: string;
  changed_at: string;
}

export const MIN_REASON = 10;
export const DEFAULT_MAX_DAYS_BACK = 7;

export const CORRECTION_STATUS: Record<CorrectionStatus, { label: string; className: string }> = {
  pending: { label: "Menunggu keputusan", className: "border-warning/30 bg-warning/10 text-warning" },
  approved: { label: "Disetujui", className: "border-success/30 bg-success/10 text-success" },
  rejected: { label: "Ditolak", className: "border-destructive/30 bg-destructive/10 text-destructive" },
  cancelled: { label: "Dibatalkan", className: "border-border bg-muted/50 text-muted-foreground" },
};

const NEUTRAL_STATUS = { label: "Tidak diketahui", className: "border-border bg-muted/50 text-muted-foreground" };

export function correctionStatus(status: string): { label: string; className: string } {
  return CORRECTION_STATUS[status as CorrectionStatus] ?? NEUTRAL_STATUS;
}

export const HISTORY_KIND_LABELS: Record<string, string> = {
  correction: "Koreksi disetujui",
  hr_correction: "Koreksi langsung HR",
  clock: "Absen",
};

const ERROR_TITLES: Record<string, string> = {
  PERIOD_LOCKED: "Periode payroll sudah dikunci",
  CORRECTION_WINDOW: "Tanggal melewati batas koreksi",
};

/** Headline for the error codes the corrections endpoints add; the server message carries the details. */
export function correctionErrorTitle(code: string | undefined): string | null {
  return (code && ERROR_TITLES[code]) || null;
}

const DAY_MS = 86_400_000;

function toUtcDay(iso: string): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  if (!m) return null;
  const t = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  const d = new Date(t);
  return d.getUTCMonth() === Number(m[2]) - 1 ? t : null;
}

/** Oldest work date a correction may still touch (ISO), counted back from the server's today. */
export function earliestCorrectionDate(today: string, maxDaysBack: number): string | null {
  const t = toUtcDay(today);
  if (t === null) return null;
  return new Date(t - maxDaysBack * DAY_MS).toISOString().slice(0, 10);
}

export function parseClock(text: string): number | null {
  const m = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(text.trim());
  return m ? Number(m[1]) * 60 + Number(m[2]) : null;
}

export interface CorrectionDraft {
  date: string;
  clockIn: string;
  clockOut: string;
  reason: string;
}

export type CorrectionErrors = Partial<Record<keyof CorrectionDraft, string>>;

export function validateCorrection(draft: CorrectionDraft, today: string, maxDaysBack: number): CorrectionErrors {
  const errors: CorrectionErrors = {};
  const day = toUtcDay(draft.date);
  const todayMs = toUtcDay(today);
  const earliest = earliestCorrectionDate(today, maxDaysBack);
  if (day === null) errors.date = "Pilih tanggal yang akan dikoreksi.";
  else if (todayMs !== null && day > todayMs) errors.date = "Tanggal tidak boleh di masa depan.";
  else if (earliest && draft.date < earliest) errors.date = `Koreksi hanya sampai ${maxDaysBack} hari ke belakang.`;
  if (parseClock(draft.clockIn) === null) errors.clockIn = "Isi jam masuk dengan format HH:MM.";
  if (draft.clockOut.trim() !== "" && parseClock(draft.clockOut) === null) errors.clockOut = "Isi jam pulang dengan format HH:MM atau kosongkan.";
  if (draft.reason.trim().length < MIN_REASON) errors.reason = `Alasan minimal ${MIN_REASON} karakter.`;
  return errors;
}

export interface ShiftTimes {
  start: string;
  end: string;
  grace_minutes: number;
}

export interface Preview {
  late: number;
  early: number;
  worked: number | null;
}

/** Estimate shown before submitting; the server recomputes it from the shift in force on the work date. */
export function previewTimes(shift: ShiftTimes | null, clockIn: string, clockOut: string): Preview | null {
  const inMin = parseClock(clockIn);
  if (!shift || inMin === null) return null;
  const start = parseClock(shift.start);
  const end = parseClock(shift.end);
  if (start === null || end === null) return null;
  const overnight = end <= start;
  const outMin = clockOut.trim() === "" ? null : parseClock(clockOut);
  if (clockOut.trim() !== "" && outMin === null) return null;
  let outAbs = outMin;
  if (outAbs !== null && outAbs < inMin) outAbs += overnight ? 1440 : 0;
  if (outAbs !== null && outAbs < inMin) return null;
  const endAbs = overnight ? end + 1440 : end;
  return {
    late: Math.max(0, inMin - (start + shift.grace_minutes)),
    early: outAbs === null ? 0 : Math.max(0, endAbs - outAbs),
    worked: outAbs === null ? null : outAbs - inMin,
  };
}
