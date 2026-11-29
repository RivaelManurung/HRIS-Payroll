const LABELS: Array<[RegExp, string]> = [
  [/perm|tetap/i, "Tetap (PKWTT)"],
  [/contract|kontrak|pkwt/i, "Kontrak (PKWT)"],
  [/prob/i, "Probation"],
  [/intern|magang/i, "Magang"],
  [/daily|harian/i, "Harian lepas"],
];

export function employmentLabel(raw: string): string {
  return LABELS.find(([re]) => re.test(raw))?.[1] ?? (raw || "Lainnya");
}
