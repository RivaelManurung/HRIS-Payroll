import { describe, expect, it } from "vitest";
import type { EvidencePolicy } from "./attendance-clock";
import { CLOCK_CODES, clockErrorTitle } from "./attendance-clock";
import {
  DEVICE_KEY, cameraFailureOf, cameraFailureText, distanceMeters, flagLabel, flowStep, formatDistance, geoFailureOf, geoFailureText,
  getDeviceId, locationSummary, nearestLocation, pickQuality, resultMessage, scaledSize, SELFIE_TARGET_BYTES,
} from "./attendance-evidence";

const hq = { id: "1", name: "Kantor Pusat", latitude: -6.2, longitude: 106.8, radius_m: 100 };

const policy = (over: Partial<EvidencePolicy> = {}): EvidencePolicy => ({
  active: true,
  geofence_policy: "flag",
  max_gps_accuracy_m: 100,
  selfie_policy: "off",
  device_policy: "off",
  locations: [hq],
  consent: { required: true, notice: "x", version: "v1", accepted: false, accepted_at: null },
  ...over,
});

describe("distanceMeters", () => {
  it("matches hand-computed haversine values", () => {
    expect(distanceMeters(0, 0, 0, 1)).toBeCloseTo(111194.93, 0);
    expect(distanceMeters(-6.2, 106.8, -6.199, 106.8)).toBeCloseTo(111.19, 1);
    expect(distanceMeters(-6.2, 106.8, -6.2, 106.8)).toBe(0);
    expect(distanceMeters(0, 0, 0, 180)).toBeCloseTo(20015086.8, -1);
  });
});

describe("nearestLocation and locationSummary", () => {
  const pos = (dLat: number, accuracy = 20) => ({ latitude: -6.2 + dLat, longitude: 106.8, accuracy });

  it("picks the closest location and tells inside from outside", () => {
    const branch = { ...hq, id: "2", name: "Cabang", latitude: -6.1 };
    expect(nearestLocation(pos(0.0003), [branch, hq])?.location.name).toBe("Kantor Pusat");
    expect(nearestLocation(pos(0.0003), [hq])?.inside).toBe(true);
    expect(nearestLocation(pos(0.01), [hq])?.inside).toBe(false);
    expect(nearestLocation(pos(0), [])).toBeNull();
  });

  it("describes the distance in plain Indonesian", () => {
    expect(locationSummary(pos(0.0003), policy()).text).toBe("Anda sekitar 33 m dari Kantor Pusat. Akurasi 20 m.");
    const out = locationSummary(pos(0.01), policy());
    expect(out.text).toContain("1,1 km dari Kantor Pusat");
    expect(out.text).toContain("ditandai untuk ditinjau");
    expect(out.tone).toBe("warn");
  });

  it("says absen cannot be done outside the area under the reject policy", () => {
    const out = locationSummary(pos(0.01), policy({ geofence_policy: "reject" }));
    expect(out.tone).toBe("bad");
    expect(out.text).toContain("tidak dapat dilakukan");
  });

  it("asks for a better fix when accuracy is poor", () => {
    expect(locationSummary(pos(0, 250), policy()).text).toContain("kurang tepat");
  });

  it("never claims the position was verified", () => {
    for (const t of [locationSummary(pos(0), policy()).text, locationSummary(pos(0.01), policy()).text]) expect(t).not.toMatch(/terverifikasi|palsu|valid/i);
  });
});

describe("formatDistance", () => {
  it("switches to kilometers with a decimal comma", () => {
    expect(formatDistance(35.4)).toBe("35 m");
    expect(formatDistance(999)).toBe("999 m");
    expect(formatDistance(1250)).toBe("1,3 km");
  });
});

describe("failure maps", () => {
  it("maps geolocation error codes and explains how to fix each", () => {
    expect(geoFailureOf(1)).toBe("denied");
    expect(geoFailureOf(2)).toBe("unavailable");
    expect(geoFailureOf(3)).toBe("timeout");
    expect(geoFailureOf(undefined)).toBe("unavailable");
    for (const k of ["denied", "unavailable", "timeout", "unsupported"] as const) {
      const t = geoFailureText(k);
      expect(t.title.length).toBeGreaterThan(5);
      expect(t.steps.length).toBeGreaterThan(20);
    }
  });
  it("maps camera errors", () => {
    expect(cameraFailureOf("NotAllowedError")).toBe("denied");
    expect(cameraFailureOf("NotFoundError")).toBe("missing");
    expect(cameraFailureOf("AbortError")).toBe("failed");
    for (const k of ["denied", "missing", "unsupported", "failed"] as const) expect(cameraFailureText(k).steps.length).toBeGreaterThan(20);
  });
  it("has headlines for every new server code", () => {
    for (const code of CLOCK_CODES) expect(clockErrorTitle(code)).not.toBe("Absen belum bisa dicatat");
  });
});

describe("getDeviceId", () => {
  const memory = () => {
    const m = new Map<string, string>();
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), m };
  };
  it("creates an id once and keeps it", () => {
    const s = memory();
    let n = 0;
    const id = getDeviceId(s, () => `generated-id-0000000${n++}`);
    expect(id).toBe("generated-id-00000000");
    expect(getDeviceId(s, () => "other-other-other-1")).toBe(id);
    expect(s.m.get(DEVICE_KEY)).toBe(id);
  });
  it("replaces a stored value that is not a plausible id", () => {
    const s = memory();
    s.setItem(DEVICE_KEY, "<script>");
    expect(getDeviceId(s, () => "fresh-fresh-fresh-1")).toBe("fresh-fresh-fresh-1");
  });
  it("still returns an id when storage is unavailable", () => {
    const broken = { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } };
    expect(getDeviceId(broken, () => "volatile-id-0000000")).toBe("volatile-id-0000000");
    expect(getDeviceId(null, () => "volatile-id-1111111")).toBe("volatile-id-1111111");
  });
});

describe("flowStep", () => {
  const base = { consentAccepted: false, position: null, selfieTaken: false, locationFailed: false };
  const fix = { latitude: 0, longitude: 0, accuracy: 10 };

  it("waits for the policy", () => expect(flowStep({ ...base, policy: null })).toBe("loading"));
  it("asks for consent first", () => expect(flowStep({ ...base, policy: policy() })).toBe("consent"));
  it("skips consent when none is required", () => {
    const p = policy({ consent: { required: false, notice: "", version: "", accepted: false, accepted_at: null }, geofence_policy: "off" });
    expect(flowStep({ ...base, policy: p })).toBe("ready");
  });
  it("then asks for the location", () => expect(flowStep({ ...base, policy: policy(), consentAccepted: true })).toBe("location"));
  it("lets a failed location continue under flag but not under reject", () => {
    expect(flowStep({ ...base, policy: policy(), consentAccepted: true, locationFailed: true })).toBe("ready");
    expect(flowStep({ ...base, policy: policy({ geofence_policy: "reject" }), consentAccepted: true, locationFailed: true })).toBe("location");
  });
  it("requires a selfie only when the policy says so", () => {
    const required = policy({ selfie_policy: "required" });
    expect(flowStep({ ...base, policy: required, consentAccepted: true, position: fix })).toBe("selfie");
    expect(flowStep({ ...base, policy: required, consentAccepted: true, position: fix, selfieTaken: true })).toBe("ready");
    expect(flowStep({ ...base, policy: policy({ selfie_policy: "optional" }), consentAccepted: true, position: fix })).toBe("ready");
  });
});

describe("resultMessage", () => {
  it("explains a flagged result without blaming", () => {
    const r = resultMessage("Absen masuk tercatat pukul 08:05", { needs_review: true });
    expect(r.flagged).toBe(true);
    expect(r.text).toContain("ditandai untuk ditinjau");
    expect(r.text).not.toMatch(/curang|salah|palsu|melanggar/i);
  });
  it("leaves a clean result alone", () => expect(resultMessage("Absen masuk tercatat", { needs_review: false })).toEqual({ text: "Absen masuk tercatat", flagged: false }));
});

describe("flagLabel", () => {
  it("labels known flags and falls back for new ones", () => {
    expect(flagLabel("outside_geofence")).toBe("Di luar area absen");
    expect(flagLabel("something_new")).toBe("Perlu ditinjau");
  });
});

describe("selfie sizing", () => {
  it("scales the long side down and never up", () => {
    expect(scaledSize(1280, 720)).toEqual({ width: 640, height: 360 });
    expect(scaledSize(480, 640)).toEqual({ width: 480, height: 640 });
    expect(scaledSize(300, 200)).toEqual({ width: 300, height: 200 });
  });
  it("picks the first quality that fits 300 KB, else the lowest", () => {
    expect(pickQuality((q) => q * 400_000)).toBe(0.7);
    expect(pickQuality(() => SELFIE_TARGET_BYTES + 1)).toBe(0.3);
    expect(pickQuality(() => 10)).toBe(0.8);
  });
});
