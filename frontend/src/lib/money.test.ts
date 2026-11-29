import { describe, expect, it } from "vitest";
import { parseRupiahInput } from "./money";

describe("parseRupiahInput", () => {
  it("accepts dots as thousands separators", () => {
    expect(parseRupiahInput("12.500.000")).toBe(12_500_000);
    expect(parseRupiahInput("Rp 1.000")).toBe(1000);
    expect(parseRupiahInput("5000")).toBe(5000);
  });

  it("rejects a decimal comma, misplaced dots, text, zero and negatives", () => {
    for (const bad of ["12,5", "1.50", "1..000", "abc", "0", "-5", "", "12.34.567"]) {
      expect(parseRupiahInput(bad), bad).toBeNull();
    }
  });

  it("rejects values above the ceiling", () => {
    expect(parseRupiahInput("1.000.000.000.000")).toBeNull();
    expect(parseRupiahInput("999.999.999.999")).toBe(999_999_999_999);
  });
});
