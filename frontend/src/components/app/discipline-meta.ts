export const DISCIPLINE_KIND: Record<string, string> = { verbal: "Teguran lisan", sp1: "Surat Peringatan 1", sp2: "Surat Peringatan 2", sp3: "Surat Peringatan 3" };

export const DISCIPLINE_STATE: Record<string, { label: string; className: string }> = {
  active: { label: "Berlaku", className: "bg-warning/10 text-warning border-warning/30" },
  expired: { label: "Kedaluwarsa", className: "bg-muted/50 text-muted-foreground border-border" },
  revoked: { label: "Dicabut", className: "bg-sky-50 text-sky-700 border-sky-200" },
};
