export const BONUS_KIND: Record<string, string> = { thr: "THR", bonus: "Bonus" };

export const BONUS_STATUS: Record<string, { label: string; className: string }> = {
  draft: { label: "Draf", className: "bg-warning/10 text-warning border-warning/30" },
  applied: { label: "Diterapkan", className: "bg-success/10 text-success border-success/30" },
  cancelled: { label: "Dibatalkan", className: "bg-muted/50 text-muted-foreground border-border" },
};
