export interface Obligation {
  key: string;
  title: string;
  masa: string;
  due: Date;
  daysLeft: number;
}

// Statutory due dates: BPJS Kes day 10, BPJS TK day 15, PPh 21 payment day 10, SPT Masa day 20 of the month after the tax period.
const RULES = [
  { key: "bpjs-kes", title: "Bayar iuran BPJS Kesehatan", day: 10 },
  { key: "pph-setor", title: "Setor PPh 21", day: 10 },
  { key: "bpjs-tk", title: "Bayar iuran BPJS Ketenagakerjaan", day: 15 },
  { key: "pph-lapor", title: "Lapor SPT Masa PPh 21", day: 20 },
];

const MS_DAY = 86_400_000;

function masaLabel(due: Date): string {
  const prev = new Date(due.getFullYear(), due.getMonth() - 1, 1);
  return `${prev.getFullYear()}-${String(prev.getMonth() + 1).padStart(2, "0")}`;
}

export function upcomingObligations(now: Date, horizonDays = 45): Obligation[] {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const out: Obligation[] = [];
  for (let offset = 0; offset <= 2; offset++) {
    for (const rule of RULES) {
      const due = new Date(today.getFullYear(), today.getMonth() + offset, rule.day);
      const daysLeft = Math.round((due.getTime() - today.getTime()) / MS_DAY);
      if (daysLeft >= 0 && daysLeft <= horizonDays) {
        out.push({ key: `${rule.key}-${offset}`, title: rule.title, masa: masaLabel(due), due, daysLeft });
      }
    }
  }
  return out.sort((a, b) => a.due.getTime() - b.due.getTime());
}
