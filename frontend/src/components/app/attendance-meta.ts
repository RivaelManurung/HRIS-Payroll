export const ATTENDANCE_STATUS: Record<string, { label: string; className: string }> = {
  present: { label: "Hadir", className: "bg-success/10 text-success border-success/30" },
  late: { label: "Terlambat", className: "bg-warning/10 text-warning border-warning/30" },
  leave: { label: "Cuti", className: "bg-sky-50 text-sky-700 border-sky-200" },
  absent: { label: "Tidak hadir", className: "bg-destructive/10 text-destructive border-destructive/30" },
  off: { label: "Libur", className: "bg-muted/50 text-muted-foreground border-border" },
  pending: { label: "Belum absen", className: "bg-muted/50 text-muted-foreground border-border" },
};

export function minutesText(min: number): string {
  if (!min) return "-";
  const h = Math.floor(min / 60);
  const m = min % 60;
  return h ? `${h} j ${m} m` : `${m} m`;
}
