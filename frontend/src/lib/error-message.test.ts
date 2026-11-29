import { describe, expect, it } from "vitest";
import { friendlyApiMessage, friendlyMessage, isUserFacing, NETWORK_MESSAGE } from "./error-message";

describe("friendlyApiMessage", () => {
  it("keeps the server's own Indonesian message", () => {
    expect(friendlyApiMessage(400, "Nominal pinjaman terlalu besar")).toBe("Nominal pinjaman terlalu besar");
  });

  it("never shows raw HTTP status text", () => {
    expect(friendlyApiMessage(404, "HTTP 404: Not Found")).toMatch(/tidak ditemukan/i);
    expect(friendlyApiMessage(404)).toMatch(/tidak ditemukan/i);
  });

  it("hides database and driver text behind a plain message", () => {
    const raw = 'pq: duplicate key value violates unique constraint "uq_loan_ledger"';
    const out = friendlyApiMessage(500, raw);
    expect(out).not.toMatch(/pq:|constraint|duplicate/i);
    expect(out).toMatch(/gangguan/i);
    expect(friendlyApiMessage(409, 'ERROR: relation "x" does not exist')).toMatch(/berubah atau bentrok/i);
  });

  it("maps common statuses and falls back for unknown ones", () => {
    expect(friendlyApiMessage(401)).toMatch(/masuk lagi/i);
    expect(friendlyApiMessage(403)).toMatch(/akses/i);
    expect(friendlyApiMessage(429)).toMatch(/Terlalu banyak/i);
    expect(friendlyApiMessage(418)).toMatch(/kendala/i);
    expect(friendlyApiMessage(503)).toMatch(/sibuk|pemeliharaan/i);
  });

  it("rejects empty and oversized messages", () => {
    expect(isUserFacing("")).toBe(false);
    expect(isUserFacing("x".repeat(400))).toBe(false);
  });
});

describe("friendlyMessage", () => {
  it("turns fetch failures into a network message", () => {
    expect(friendlyMessage(new TypeError("Failed to fetch"))).toBe(NETWORK_MESSAGE);
  });

  it("replaces raw JS errors with the fallback", () => {
    expect(friendlyMessage(new TypeError("Cannot read properties of undefined (reading 'map')"), "Gagal memuat data")).toBe("Gagal memuat data");
    expect(friendlyMessage("meetings.map is not a function", "Gagal memuat data")).toBe("Gagal memuat data");
    expect(friendlyMessage(new Error("Jadwal tidak boleh kosong"), "Gagal")).toBe("Jadwal tidak boleh kosong");
  });
});
