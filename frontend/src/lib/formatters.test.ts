import { describe, expect, it } from "vitest";
import { formatDateIndo, formatMonthName, formatRupiah, formatTanggal } from "./formatters";

describe("formatRupiah", () => {
  it("uses dots as thousands separators", () => {
    expect(formatRupiah(12500000)).toBe("Rp 12.500.000");
  });
  it("keeps the sign in front of Rp", () => {
    expect(formatRupiah(-1500)).toBe("-Rp 1.500");
  });
  it("falls back to zero for empty values", () => {
    expect(formatRupiah(null)).toBe("Rp 0");
    expect(formatRupiah(undefined)).toBe("Rp 0");
  });
});

describe("date formatters never throw", () => {
  it("return a dash for invalid input", () => {
    expect(formatTanggal("not a date")).toBe("-");
    expect(formatTanggal(null)).toBe("-");
    expect(formatDateIndo("")).toBe("-");
  });
  it("formats a valid date", () => {
    expect(formatDateIndo("2026-11-27T12:00:00")).toBe("27/11/2026");
  });
  it("names months, and is empty out of range", () => {
    expect(formatMonthName(1)).toBe("Januari");
    expect(formatMonthName(13)).toBe("");
  });
});
