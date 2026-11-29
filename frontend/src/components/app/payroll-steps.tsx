const STEPS = [
  { key: "draft", label: "Draf" },
  { key: "calculated", label: "Dihitung" },
  { key: "reviewed", label: "Direview HR" },
  { key: "approved", label: "Disetujui Finance" },
  { key: "locked", label: "Terbit" },
];

export const STATUS_LABEL: Record<string, string> = {
  draft: "Draf",
  calculated: "Dihitung",
  reviewed: "Direview HR",
  approved: "Disetujui Finance",
  locked: "Terbit",
  paid: "Dibayar",
};

export function PayrollSteps({ status }: { status: string }) {
  const normalized = status === "paid" ? "locked" : status;
  const current = STEPS.findIndex((s) => s.key === normalized);

  return (
    <ol className="grid grid-cols-5 gap-2" aria-label="Tahapan payroll">
      {STEPS.map((step, i) => {
        const done = current >= 0 && i < current;
        const active = i === current;
        return (
          <li key={step.key} aria-current={active ? "step" : undefined}>
            <div className={`h-1 rounded-full ${done || active ? "bg-warning" : "bg-muted"}`} />
            <p className={`mt-2 text-sm ${active ? "font-medium text-foreground" : done ? "text-muted-foreground" : "text-muted-foreground"}`}>
              {i + 1}. {step.label}
            </p>
          </li>
        );
      })}
    </ol>
  );
}
