import { describe, expect, it } from "vitest";
import { CLOCK_CODES, buttonState, clockErrorTitle, dayStatusLabel, serverClockText, zoneLabel, type TodayStatus } from "./attendance-clock";

const base: TodayStatus = {
  server_time: "2031-03-05T08:00:00+07:00",
  timezone: "Asia/Jakarta",
  work_date: "2031-03-05",
  day: { kind: "workday", on_leave: false, overtime_approved: false },
  action: "clock_in",
  reason_code: "",
  reason: "",
  record: null,
  shift: { name: "Shift Reguler", start: "08:00", end: "17:00", grace_minutes: 10, overnight: false },
  window: null,
};

describe("clockErrorTitle", () => {
  it("has friendly Indonesian text for every code the server can send", () => {
    for (const code of CLOCK_CODES) {
      const text = clockErrorTitle(code);
      expect(text.length).toBeGreaterThan(5);
      expect(text).not.toBe(code);
    }
  });

  it("falls back to a generic message for unknown or missing codes", () => {
    expect(clockErrorTitle("SOMETHING_NEW")).toBe("Absen belum bisa dicatat");
    expect(clockErrorTitle(undefined)).toBe("Absen belum bisa dicatat");
  });

  it("tells the employee to contact HR when there is no shift", () => {
    expect(clockErrorTitle("NO_SHIFT")).toContain("HR");
  });
});

describe("buttonState", () => {
  it("enables only clock in when the server says clock_in", () => {
    expect(buttonState(base, false)).toEqual({ clockIn: true, clockOut: false, reason: "" });
  });

  it("enables only clock out when the server says clock_out", () => {
    expect(buttonState({ ...base, action: "clock_out" }, false)).toEqual({ clockIn: false, clockOut: true, reason: "" });
  });

  it("disables both with the server reason when nothing is allowed", () => {
    const s: TodayStatus = { ...base, action: "none", reason_code: "HOLIDAY", reason: "Hari ini libur (Libur Uji)." };
    expect(buttonState(s, false)).toEqual({ clockIn: false, clockOut: false, reason: "Hari ini libur (Libur Uji)." });
  });

  it("falls back to the friendly text when the server sends a code without a reason", () => {
    const s: TodayStatus = { ...base, action: "none", reason_code: "ON_LEAVE", reason: "" };
    expect(buttonState(s, false).reason).toBe(clockErrorTitle("ON_LEAVE"));
  });

  it("disables everything while a request is running or before the status has loaded", () => {
    expect(buttonState(base, true)).toEqual({ clockIn: false, clockOut: false, reason: "" });
    expect(buttonState(null, false)).toEqual({ clockIn: false, clockOut: false, reason: "Memuat status absen..." });
  });
});

describe("dayStatusLabel", () => {
  it("names the kind of day", () => {
    expect(dayStatusLabel(base.day)).toEqual({ label: "Hari kerja", tone: "success" });
    expect(dayStatusLabel({ kind: "holiday", holiday_name: "Tahun Baru", on_leave: false, overtime_approved: false }).label).toBe("Libur: Tahun Baru");
    expect(dayStatusLabel({ kind: "rest_day", on_leave: false, overtime_approved: false }).label).toBe("Hari istirahat");
    expect(dayStatusLabel({ kind: "workday", on_leave: true, overtime_approved: false }).label).toBe("Cuti disetujui");
  });

  it("mentions approved overtime on a day off", () => {
    expect(dayStatusLabel({ kind: "rest_day", on_leave: false, overtime_approved: true }).label).toBe("Hari istirahat (lembur disetujui)");
  });
});

describe("serverClockText", () => {
  it("renders the time in the company zone, not the browser zone", () => {
    const instant = Date.parse("2031-03-05T16:30:00Z");
    expect(serverClockText(instant, "Asia/Jakarta")).toBe("23:30:00");
    expect(serverClockText(instant, "Asia/Makassar")).toBe("00:30:00");
    expect(serverClockText(instant, "Asia/Jayapura")).toBe("01:30:00");
  });

  it("falls back to Jakarta for a zone the browser does not know", () => {
    expect(serverClockText(Date.parse("2031-03-05T16:30:00Z"), "Mars/Olympus")).toBe("23:30:00");
  });
});

describe("zoneLabel", () => {
  it("uses the Indonesian zone abbreviations", () => {
    expect(zoneLabel("Asia/Jakarta")).toBe("WIB");
    expect(zoneLabel("Asia/Makassar")).toBe("WITA");
    expect(zoneLabel("Asia/Jayapura")).toBe("WIT");
    expect(zoneLabel("America/New_York")).toBe("America/New_York");
  });
});
