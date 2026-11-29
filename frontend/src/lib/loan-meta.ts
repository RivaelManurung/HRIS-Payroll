export type LoanTone = "success" | "warning" | "neutral" | "danger";

const STATUS: Record<string, { label: string; tone: LoanTone }> = {
  active: { label: "Aktif", tone: "success" },
  paid_off: { label: "Lunas", tone: "neutral" },
  closed: { label: "Ditutup", tone: "warning" },
  requested: { label: "Menunggu persetujuan", tone: "warning" },
  rejected: { label: "Ditolak", tone: "danger" },
  cancelled: { label: "Dibatalkan", tone: "neutral" },
};

const METHOD: Record<string, string> = { NONE: "Tanpa bunga", FLAT: "Flat", ANNUITY: "Anuitas" };

export const TONE_CLASS: Record<LoanTone, string> = {
  success: "bg-success/10 text-success border-success/30",
  warning: "bg-warning/10 text-warning border-warning/30",
  neutral: "bg-muted text-muted-foreground border-border",
  danger: "bg-destructive/10 text-destructive border-destructive/30",
};

export function loanStatusLabel(status: string): { label: string; tone: LoanTone } {
  return STATUS[status] ?? { label: status || "-", tone: "neutral" };
}

export function methodLabel(method: string): string {
  return METHOD[method] ?? (method || "-");
}

export function installmentStatusLabel(status: string): string {
  return ({ scheduled: "Terjadwal", deducted: "Sudah dipotong", cancelled: "Dibatalkan" } as Record<string, string>)[status] ?? status;
}

export function ledgerLabel(kind: string, component: string): string {
  const k = ({ disbursement: "Pencairan", payment: "Pembayaran", reversal: "Koreksi", waiver: "Penghapusan", writeoff: "Dihapuskan" } as Record<string, string>)[kind] ?? kind;
  const c = ({ principal: "pokok", interest: "bunga", penalty: "denda" } as Record<string, string>)[component] ?? component;
  return `${k} ${c}`;
}

/** Basis points as a percent string: 1200 -> "12%", 1250 -> "12,5%". */
export function formatRateBps(bps: number): string {
  return `${(bps / 100).toLocaleString("id-ID", { maximumFractionDigits: 2 })}%`;
}

export interface PenaltyRuleLike {
  penalty_enabled?: boolean;
  penalty_kind?: string;
  penalty_value?: number;
  penalty_grace_days?: number;
  penalty_cap_pct?: number;
}

/** One line describing a product's penalty, e.g. "0,1% per hari, tenggang 3 hari". */
export function penaltyLabel(r: PenaltyRuleLike): string {
  if (!r.penalty_enabled || !r.penalty_value) return "Tanpa denda";
  const value = r.penalty_kind === "FLAT_PER_MONTH"
    ? `Rp ${r.penalty_value.toLocaleString("id-ID")} per bulan terlambat`
    : `${formatRateBps(r.penalty_value)} per hari`;
  const grace = r.penalty_grace_days ? `, tenggang ${r.penalty_grace_days} hari` : "";
  const cap = r.penalty_cap_pct ? `, maks ${r.penalty_cap_pct}% dari pokok` : "";
  return `${value}${grace}${cap}`;
}

const EARLY: Record<string, string> = {
  KEEP_INTEREST: "Bunga tetap dibayar penuh",
  RECALCULATE: "Hitung ulang jadwal dari sisa pokok",
};

export function earlyRepaymentLabel(policy: string | undefined): string {
  return EARLY[policy ?? "KEEP_INTEREST"] ?? (policy || "-");
}
