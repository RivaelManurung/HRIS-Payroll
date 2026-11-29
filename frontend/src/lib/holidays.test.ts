import { describe, expect, it } from "vitest";
import { HOLIDAY_KINDS, holidayKindLabel, holidayYears, parseHolidayCsvLines } from "./holidays";

describe("holidays", () => {
  it("labels every kind and never throws on an unknown one", () => {
    expect(holidayKindLabel("national")).toBe("Libur nasional");
    expect(holidayKindLabel("joint_leave")).toBe("Cuti bersama");
    expect(holidayKindLabel("company")).toBe("Libur perusahaan");
    expect(holidayKindLabel("zzz")).toBe("zzz");
    expect(HOLIDAY_KINDS.map((k) => k.value)).toEqual(["national", "joint_leave", "company"]);
  });

  it("offers a window of years around the current one", () => {
    expect(holidayYears(2026)).toEqual([2025, 2026, 2027, 2028]);
  });

  it("previews CSV rows and skips the header and blank lines", () => {
    const preview = parseHolidayCsvLines("tanggal,nama,jenis\n2026-01-01,Tahun Baru,nasional\n\n2026-01-02,\"Cuti, Bersama\",cuti bersama\n");
    expect(preview).toEqual([
      { line: 2, date: "2026-01-01", name: "Tahun Baru", kind: "nasional" },
      { line: 4, date: "2026-01-02", name: "Cuti, Bersama", kind: "cuti bersama" },
    ]);
  });
});
