import { describe, expect, it } from "vitest";
import { formatRange, formatRatePct } from "./tax-rules";

describe("tax rule formatting", () => {
  it("shows fractions as percentages", () => {
    expect(formatRatePct(0.02)).toBe("2%");
    expect(formatRatePct(0.037)).toBe("3,7%");
  });
  it("falls back on invalid input", () => {
    expect(formatRatePct(undefined)).toBe("-");
    expect(formatRatePct(NaN)).toBe("-");
  });
  it("describes open ended ranges", () => {
    const f = (n: number) => `Rp ${n}`;
    expect(formatRange(0, 100, f)).toBe("Rp 0 s/d Rp 100");
    expect(formatRange(500, -1, f)).toBe("di atas Rp 500");
  });
});
