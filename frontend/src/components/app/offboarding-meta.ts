export const OFFBOARDING_KIND: Record<string, string> = {
  resign: "Resign",
  termination: "PHK",
  contract_end: "Kontrak berakhir",
  retirement: "Pensiun",
  other: "Lainnya",
};

export const OFFBOARDING_STATUS: Record<string, { label: string; className: string }> = {
  in_progress: { label: "Berjalan", className: "bg-warning/10 text-warning border-warning/30" },
  completed: { label: "Selesai", className: "bg-success/10 text-success border-success/30" },
  cancelled: { label: "Dibatalkan", className: "bg-muted/50 text-muted-foreground border-border" },
};
