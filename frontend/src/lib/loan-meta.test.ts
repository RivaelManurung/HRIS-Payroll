import { describe, expect, it } from "vitest";
import { earlyRepaymentLabel, formatRateBps, installmentStatusLabel, ledgerLabel, loanStatusLabel, methodLabel, penaltyLabel } from "./loan-meta";

describe("loan-meta", () => {
  it("labels known statuses and never throws on unknown ones", () => {
    expect(loanStatusLabel("active").label).toBe("Aktif");
    expect(loanStatusLabel("paid_off").label).toBe("Lunas");
    expect(loanStatusLabel("closed").label).toBe("Ditutup");
    expect(loanStatusLabel("zzz")).toEqual({ label: "zzz", tone: "neutral" });
    expect(loanStatusLabel("").label).toBe("-");
  });

  it("labels methods with a neutral fallback", () => {
    expect(methodLabel("FLAT")).toBe("Flat");
    expect(methodLabel("ANNUITY")).toBe("Anuitas");
    expect(methodLabel("NONE")).toBe("Tanpa bunga");
    expect(methodLabel("x")).toBe("x");
  });

  it("formats basis points", () => {
    expect(formatRateBps(1200)).toBe("12%");
    expect(formatRateBps(1250)).toBe("12,5%");
    expect(formatRateBps(0)).toBe("0%");
  });

  it("labels installments and ledger rows", () => {
    expect(installmentStatusLabel("deducted")).toBe("Sudah dipotong");
    expect(installmentStatusLabel("odd")).toBe("odd");
    expect(ledgerLabel("payment", "interest")).toBe("Pembayaran bunga");
    expect(ledgerLabel("what", "ever")).toBe("what ever");
  });

  it("describes penalties", () => {
    expect(penaltyLabel({})).toBe("Tanpa denda");
    expect(penaltyLabel({ penalty_enabled: true, penalty_kind: "RATE_PER_DAY", penalty_value: 10, penalty_grace_days: 3 })).toBe("0,1% per hari, tenggang 3 hari");
    expect(penaltyLabel({ penalty_enabled: true, penalty_kind: "FLAT_PER_MONTH", penalty_value: 50000, penalty_cap_pct: 5 })).toBe("Rp 50.000 per bulan terlambat, maks 5% dari pokok");
    expect(loanStatusLabel("requested").tone).toBe("warning");
    expect(ledgerLabel("waiver", "penalty")).toBe("Penghapusan denda");
  });

  it("labels the early repayment policy", () => {
    expect(earlyRepaymentLabel("RECALCULATE")).toBe("Hitung ulang jadwal dari sisa pokok");
    expect(earlyRepaymentLabel(undefined)).toBe("Bunga tetap dibayar penuh");
    expect(earlyRepaymentLabel("odd")).toBe("odd");
  });
});
