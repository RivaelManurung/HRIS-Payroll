import { describe, expect, it } from "vitest";
import { EMPTY_LOCATION, parseCoordinate, severityLabel, validateLocation } from "./attendance-admin";

const valid = { name: "Kantor Pusat", latitude: "-6,2", longitude: "106.8", radius: "100" };

describe("parseCoordinate", () => {
  it("accepts a decimal point or comma and rejects text", () => {
    expect(parseCoordinate("-6,2")).toBe(-6.2);
    expect(parseCoordinate(" 106.8 ")).toBe(106.8);
    expect(parseCoordinate("")).toBeNull();
    expect(parseCoordinate("abc")).toBeNull();
    expect(parseCoordinate("Infinity")).toBeNull();
  });
});

describe("validateLocation", () => {
  it("accepts a valid draft", () => expect(validateLocation(valid)).toBeNull());
  it("explains each problem in Indonesian", () => {
    expect(validateLocation(EMPTY_LOCATION)).toContain("Nama");
    expect(validateLocation({ ...valid, latitude: "91" })).toContain("Lintang");
    expect(validateLocation({ ...valid, longitude: "-181" })).toContain("Bujur");
    expect(validateLocation({ ...valid, radius: "9" })).toContain("Radius");
    expect(validateLocation({ ...valid, radius: "5001" })).toContain("Radius");
    expect(validateLocation({ ...valid, radius: "10.5" })).toContain("Radius");
  });
});

describe("severityLabel", () => {
  it("grades flags", () => {
    expect(severityLabel("high").label).toBe("Tinggi");
    expect(severityLabel("medium").label).toBe("Sedang");
    expect(severityLabel("").label).toBe("Rendah");
  });
});
