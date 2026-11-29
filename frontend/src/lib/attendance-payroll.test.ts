import { describe, expect, it } from "vitest";
import { basisToPercentText, buildRulesPayload, describeDeduction, EMPTY_DEDUCTION, percentTextToBasis, recentMonths, teamStatusMeta, type RulesDraft } from "./attendance-payroll";

const draft = (over: Partial<RulesDraft> = {}): RulesDraft => ({ effectiveStart: "2026-01-01", late: EMPTY_DEDUCTION, early: EMPTY_DEDUCTION, allowances: [], ...over });

describe("percent conversion", () => {
  it("round-trips basis points with a decimal comma", () => {
    expect(percentTextToBasis("50")).toBe(5000);
    expect(percentTextToBasis("12,5")).toBe(1250);
    expect(percentTextToBasis("12.55")).toBe(1255);
    expect(basisToPercentText(1250)).toBe("12,5");
  });
  it("rejects text, negatives, more than 100 and more than two decimals", () => {
    for (const bad of ["", "abc", "-5", "100,01", "101", "1,234", "1e2"]) expect(percentTextToBasis(bad)).toBeNull();
  });
});

describe("buildRulesPayload", () => {
  it("builds an empty version that switches the rules off", () => {
    expect(buildRulesPayload(draft()).payload).toEqual({ effective_start: "2026-01-01", deductions: [], allowances: [] });
  });
  it("builds deductions and allowances", () => {
    const r = buildRulesPayload(
      draft({
        late: { enabled: true, method: "fixed_per_incident", amount: 25000, percent: "", grace: "10", cap: 100000 },
        early: { enabled: true, method: "percent_of_daily_wage", amount: null, percent: "50", grace: "0", cap: null },
        allowances: [{ name: "Tunjangan Hadir", amount: 5000, basis: "present_day" }],
      }),
    );
    expect(r.payload?.deductions).toEqual([
      { kind: "late", method: "fixed_per_incident", value: 25000, grace_minutes: 10, monthly_cap: 100000 },
      { kind: "early_leave", method: "percent_of_daily_wage", value: 5000, grace_minutes: 0, monthly_cap: null },
    ]);
    expect(r.payload?.allowances).toEqual([{ name: "Tunjangan Hadir", amount: 5000, applies_to: "present_day" }]);
  });
  it("explains each problem in Indonesian", () => {
    expect(buildRulesPayload(draft({ effectiveStart: "" })).error).toContain("Tanggal efektif");
    expect(buildRulesPayload(draft({ late: { ...EMPTY_DEDUCTION, enabled: true } })).error).toContain("Nominal");
    expect(buildRulesPayload(draft({ late: { ...EMPTY_DEDUCTION, enabled: true, method: "percent_of_daily_wage", percent: "150" } })).error).toContain("Persentase");
    expect(buildRulesPayload(draft({ late: { ...EMPTY_DEDUCTION, enabled: true, amount: 1, grace: "999" } })).error).toContain("Toleransi");
    expect(buildRulesPayload(draft({ allowances: [{ name: " ", amount: 1, basis: "present_day" }] })).error).toContain("Nama");
    expect(buildRulesPayload(draft({ allowances: [{ name: "A", amount: 0, basis: "present_day" }] })).error).toContain("lebih dari nol");
    const dup = { name: "A", amount: 1, basis: "present_day" as const };
    expect(buildRulesPayload(draft({ allowances: [dup, dup] })).error).toContain("kembar");
  });
});

describe("describeDeduction", () => {
  it("reads like a policy sentence", () => {
    const text = describeDeduction({ kind: "late", method: "per_minute", value: 1000, grace_minutes: 5, monthly_cap: null });
    expect(text).toContain("per menit");
    expect(text).toContain("toleransi 5 menit");
    expect(text).toContain("tanpa batas");
  });
});

describe("teamStatusMeta", () => {
  it("falls back to a neutral badge for an unknown status", () => {
    expect(teamStatusMeta("late").label).toBe("Terlambat");
    expect(teamStatusMeta("zzz").label).toBe("Tidak diketahui");
  });
});

describe("recentMonths", () => {
  it("lists months newest first across a year boundary", () => {
    const m = recentMonths(3, new Date(2026, 0, 15));
    expect(m.map((x) => x.value)).toEqual(["2026-01", "2025-12", "2025-11"]);
    expect(m[1].label).toBe("Desember 2025");
  });
});
