export interface StatusStyle {
  label: string;
  className: string;
}

const NEUTRAL = "bg-muted/50 text-muted-foreground border-border";
const AMBER = "bg-warning/10 text-warning border-warning/30";
const GREEN = "bg-success/10 text-success border-success/30";
const RED = "bg-destructive/10 text-destructive border-destructive/30";
const BLUE = "bg-sky-50 text-sky-700 border-sky-200";

export const REQUISITION_STATUS: Record<string, StatusStyle> = {
  draft: { label: "Menunggu persetujuan", className: AMBER },
  approved: { label: "Disetujui", className: GREEN },
  rejected: { label: "Ditolak", className: RED },
  closed: { label: "Ditutup", className: NEUTRAL },
};

export const POSTING_STATUS: Record<string, StatusStyle> = {
  open: { label: "Dibuka", className: GREEN },
  closed: { label: "Ditutup", className: NEUTRAL },
};

export const OFFER_STATUS: Record<string, StatusStyle> = {
  draft: { label: "Draf", className: NEUTRAL },
  sent: { label: "Terkirim", className: BLUE },
  accepted: { label: "Diterima", className: GREEN },
  declined: { label: "Ditolak kandidat", className: RED },
  cancelled: { label: "Dibatalkan", className: NEUTRAL },
};

export function statusOf(map: Record<string, StatusStyle>, key: string): StatusStyle {
  return map[key] ?? { label: key, className: NEUTRAL };
}

export const RECOMMENDATION: Record<string, StatusStyle> = {
  proceed: { label: "Lanjutkan", className: GREEN },
  consider: { label: "Pertimbangkan", className: AMBER },
  reject: { label: "Tidak lanjut", className: RED },
};

export const RATING_LABEL: Record<number, string> = { 1: "Kurang", 2: "Cukup", 3: "Baik", 4: "Sangat baik", 5: "Istimewa" };
