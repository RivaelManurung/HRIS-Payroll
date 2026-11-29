import { describe, expect, it } from "vitest";
import { correctionErrorTitle, correctionStatus, earliestCorrectionDate, parseClock, previewTimes, validateCorrection } from "./attendance-corrections";

const draft = { date: "2031-03-04", clockIn: "08:30", clockOut: "16:00", reason: "Lupa absen kemarin" };

describe("earliestCorrectionDate", () => {
  it("counts back from today, across month boundaries", () => {
    expect(earliestCorrectionDate("2031-03-05", 7)).toBe("2031-02-26");
    expect(earliestCorrectionDate("2031-03-05", 60)).toBe("2031-01-04");
  });
  it("returns null for an unreadable date", () => {
    expect(earliestCorrectionDate("besok", 7)).toBeNull();
  });
});

describe("parseClock", () => {
  it("accepts HH:MM only", () => {
    expect(parseClock("08:30")).toBe(510);
    expect(parseClock("25:00")).toBeNull();
    expect(parseClock("8:30")).toBeNull();
    expect(parseClock("")).toBeNull();
  });
});

describe("validateCorrection", () => {
  it("passes a complete draft inside the window", () => {
    expect(validateCorrection(draft, "2031-03-05", 7)).toEqual({});
  });
  it("refuses the future, the too old and an unreadable date", () => {
    expect(validateCorrection({ ...draft, date: "2031-03-06" }, "2031-03-05", 7).date).toContain("masa depan");
    expect(validateCorrection({ ...draft, date: "2031-02-25" }, "2031-03-05", 7).date).toContain("7 hari");
    expect(validateCorrection({ ...draft, date: "2031-02-26" }, "2031-03-05", 7).date).toBeUndefined();
    expect(validateCorrection({ ...draft, date: "" }, "2031-03-05", 7).date).toBeDefined();
  });
  it("checks the clocks and the reason length", () => {
    const e = validateCorrection({ ...draft, clockIn: "", clockOut: "99:99", reason: "singkat" }, "2031-03-05", 7);
    expect(e.clockIn).toBeDefined();
    expect(e.clockOut).toBeDefined();
    expect(e.reason).toContain("10");
    expect(validateCorrection({ ...draft, clockOut: "" }, "2031-03-05", 7).clockOut).toBeUndefined();
  });
});

describe("previewTimes", () => {
  const day = { start: "08:00", end: "17:00", grace_minutes: 10 };
  it("measures lateness past the grace and early leave", () => {
    expect(previewTimes(day, "08:30", "16:00")).toEqual({ late: 20, early: 60, worked: 450 });
    expect(previewTimes(day, "08:05", "17:00")).toEqual({ late: 0, early: 0, worked: 535 });
  });
  it("leaves worked empty without a clock-out", () => {
    expect(previewTimes(day, "08:00", "")?.worked).toBeNull();
  });
  it("handles a shift that ends the next day", () => {
    expect(previewTimes({ start: "22:00", end: "06:00", grace_minutes: 0 }, "22:00", "05:00")).toEqual({ late: 0, early: 60, worked: 420 });
  });
  it("returns null for impossible input or a missing shift", () => {
    expect(previewTimes(day, "08:00", "07:00")).toBeNull();
    expect(previewTimes(null, "08:00", "17:00")).toBeNull();
    expect(previewTimes(day, "xx", "17:00")).toBeNull();
  });
});

describe("labels", () => {
  it("falls back to a neutral badge for an unknown status", () => {
    expect(correctionStatus("pending").label).toBe("Menunggu keputusan");
    expect(correctionStatus("weird").label).toBe("Tidak diketahui");
  });
  it("names the new error codes and ignores others", () => {
    expect(correctionErrorTitle("PERIOD_LOCKED")).toContain("dikunci");
    expect(correctionErrorTitle("CORRECTION_WINDOW")).toBeTruthy();
    expect(correctionErrorTitle("OTHER")).toBeNull();
    expect(correctionErrorTitle(undefined)).toBeNull();
  });
});
