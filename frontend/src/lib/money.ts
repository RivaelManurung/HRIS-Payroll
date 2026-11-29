const MAX_AMOUNT = 999_999_999_999;

// Dots are thousands separators; a decimal comma or any other character is rejected.
export function parseRupiahInput(raw: string): number | null {
  const cleaned = raw.trim().replace(/^Rp\s*/i, "");
  if (!/^\d{1,3}(\.\d{3})*$|^\d+$/.test(cleaned)) return null;
  const value = Number(cleaned.replace(/\./g, ""));
  if (!Number.isSafeInteger(value) || value < 1 || value > MAX_AMOUNT) return null;
  return value;
}
