import type { EvidencePolicy, WorkLocation } from "./attendance-clock";

const EARTH_RADIUS_M = 6_371_000;

/** Great-circle distance in meters. Only a preview for the user: the server decides with its own calculation. */
export function distanceMeters(lat1: number, lng1: number, lat2: number, lng2: number): number {
  const rad = Math.PI / 180;
  const dLat = (lat2 - lat1) * rad;
  const dLng = (lng2 - lng1) * rad;
  const a = Math.sin(dLat / 2) ** 2 + Math.cos(lat1 * rad) * Math.cos(lat2 * rad) * Math.sin(dLng / 2) ** 2;
  return 2 * EARTH_RADIUS_M * Math.asin(Math.min(1, Math.sqrt(a)));
}

export interface Position {
  latitude: number;
  longitude: number;
  accuracy: number;
}

export interface NearestResult {
  location: WorkLocation;
  distance: number;
  inside: boolean;
}

export function nearestLocation(pos: Position, locations: WorkLocation[]): NearestResult | null {
  let best: NearestResult | null = null;
  for (const location of locations) {
    const distance = Math.round(distanceMeters(pos.latitude, pos.longitude, location.latitude, location.longitude));
    if (!best || distance < best.distance) best = { location, distance, inside: distance <= location.radius_m };
  }
  return best;
}

export function formatDistance(meters: number): string {
  if (meters < 1000) return `${Math.round(meters)} m`;
  return `${(meters / 1000).toFixed(1).replace(".", ",")} km`;
}

/** The sentence under the clock buttons once a position is known. It never promises that anything is verified. */
export function locationSummary(pos: Position, policy: EvidencePolicy): { text: string; tone: "ok" | "warn" | "bad" } {
  if (policy.geofence_policy === "off") return { text: "Lokasi tidak diperlukan.", tone: "ok" };
  if (pos.accuracy > policy.max_gps_accuracy_m) {
    return { text: `Akurasi lokasi ${Math.round(pos.accuracy)} m kurang tepat (batas ${policy.max_gps_accuracy_m} m). Pindah ke tempat terbuka lalu ambil ulang lokasi.`, tone: policy.geofence_policy === "reject" ? "bad" : "warn" };
  }
  const near = nearestLocation(pos, policy.locations);
  if (!near) return { text: "Belum ada lokasi kerja yang bisa dipakai.", tone: "ok" };
  if (near.inside) return { text: `Anda sekitar ${formatDistance(near.distance)} dari ${near.location.name}. Akurasi ${Math.round(pos.accuracy)} m.`, tone: "ok" };
  const outside = policy.geofence_policy === "reject" ? "Di luar area absen, absen tidak dapat dilakukan." : "Di luar area absen, absen akan ditandai untuk ditinjau.";
  return { text: `Anda sekitar ${formatDistance(near.distance)} dari ${near.location.name}. ${outside}`, tone: policy.geofence_policy === "reject" ? "bad" : "warn" };
}

export type GeoFailure = "denied" | "unavailable" | "timeout" | "unsupported";

const GEO_CODES: Record<number, GeoFailure> = { 1: "denied", 2: "unavailable", 3: "timeout" };

export function geoFailureOf(code: number | undefined): GeoFailure {
  return (code !== undefined && GEO_CODES[code]) || "unavailable";
}

export function geoFailureText(kind: GeoFailure): { title: string; steps: string } {
  switch (kind) {
    case "denied":
      return { title: "Izin lokasi ditolak", steps: "Buka pengaturan situs di peramban (ikon gembok di sebelah alamat), izinkan Lokasi, lalu muat ulang halaman ini." };
    case "timeout":
      return { title: "Lokasi belum didapat", steps: "Pastikan GPS aktif dan sinyal baik, pindah ke tempat terbuka, lalu coba lagi." };
    case "unsupported":
      return { title: "Peramban tidak mendukung lokasi", steps: "Gunakan peramban terbaru dan akses lewat alamat HTTPS." };
    default:
      return { title: "Lokasi tidak tersedia", steps: "Aktifkan layanan lokasi pada perangkat Anda, lalu coba lagi." };
  }
}

export type CameraFailure = "denied" | "missing" | "unsupported" | "failed";

export function cameraFailureOf(name: string | undefined): CameraFailure {
  if (name === "NotAllowedError" || name === "SecurityError" || name === "PermissionDeniedError") return "denied";
  if (name === "NotFoundError" || name === "OverconstrainedError" || name === "DevicesNotFoundError") return "missing";
  return "failed";
}

export function cameraFailureText(kind: CameraFailure): { title: string; steps: string } {
  switch (kind) {
    case "denied":
      return { title: "Izin kamera ditolak", steps: "Izinkan Kamera pada pengaturan situs di peramban (ikon gembok di sebelah alamat), lalu coba lagi." };
    case "missing":
      return { title: "Kamera tidak ditemukan", steps: "Pastikan perangkat memiliki kamera depan yang tidak dipakai aplikasi lain." };
    case "unsupported":
      return { title: "Peramban tidak mendukung kamera", steps: "Gunakan peramban terbaru dan akses lewat alamat HTTPS." };
    default:
      return { title: "Kamera tidak dapat dibuka", steps: "Tutup aplikasi lain yang memakai kamera lalu coba lagi." };
  }
}

/** A random id the browser keeps for this device; stored apart from the login session on purpose. */
export const DEVICE_KEY = "payroll_device_id";

export interface KeyValueStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

const DEVICE_ID = /^[A-Za-z0-9-]{16,128}$/;

export function getDeviceId(store: KeyValueStore | null, random: () => string = () => crypto.randomUUID()): string {
  try {
    const existing = store?.getItem(DEVICE_KEY);
    if (existing && DEVICE_ID.test(existing)) return existing;
    const created = random();
    store?.setItem(DEVICE_KEY, created);
    return created;
  } catch {
    return random();
  }
}

export type FlowStep = "loading" | "consent" | "location" | "selfie" | "ready";

export interface FlowInput {
  policy: EvidencePolicy | null;
  consentAccepted: boolean;
  position: Position | null;
  selfieTaken: boolean;
  /** Location was tried and failed; under the flag policy the employee may still continue and be marked. */
  locationFailed: boolean;
}

/** The next thing the clock screen must ask for. */
export function flowStep(i: FlowInput): FlowStep {
  const p = i.policy;
  if (!p) return "loading";
  if (p.consent.required && !i.consentAccepted) return "consent";
  const needsLocation = p.geofence_policy !== "off";
  if (needsLocation && !i.position && !(i.locationFailed && p.geofence_policy === "flag")) return "location";
  if (p.selfie_policy === "required" && !i.selfieTaken) return "selfie";
  return "ready";
}

/** The message after a clock succeeded; a flagged result is explained without blaming the employee. */
export function resultMessage(message: string, evidence: { needs_review?: boolean } | undefined): { text: string; flagged: boolean } {
  if (evidence?.needs_review) {
    return { text: `${message}. Absen Anda tercatat dan ditandai untuk ditinjau HR, ini hal yang biasa dan tidak perlu tindakan dari Anda.`, flagged: true };
  }
  return { text: message, flagged: false };
}

export const FLAG_LABELS: Record<string, string> = {
  outside_geofence: "Di luar area absen",
  no_location: "Lokasi tidak ada",
  low_accuracy: "Akurasi lokasi rendah",
  device_new: "Perangkat baru",
  device_over_limit: "Melebihi batas perangkat",
  device_revoked: "Perangkat dicabut",
  device_missing: "Pengenal perangkat tidak ada",
};

export function flagLabel(flag: string): string {
  return FLAG_LABELS[flag] ?? "Perlu ditinjau";
}

/** Longest side of the compressed selfie and the size ceiling the server accepts (500 KB); we aim lower. */
export const SELFIE_MAX_SIDE = 640;
export const SELFIE_TARGET_BYTES = 300 * 1024;

/** Picks the first JPEG quality whose output fits the target, from a list the caller can render. */
export function pickQuality(sizeAt: (quality: number) => number, qualities: number[] = [0.8, 0.7, 0.6, 0.5, 0.4, 0.3]): number {
  for (const q of qualities) if (sizeAt(q) <= SELFIE_TARGET_BYTES) return q;
  return qualities[qualities.length - 1];
}

export function scaledSize(width: number, height: number, maxSide: number = SELFIE_MAX_SIDE): { width: number; height: number } {
  const longest = Math.max(width, height);
  if (longest <= maxSide) return { width, height };
  const k = maxSide / longest;
  return { width: Math.round(width * k), height: Math.round(height * k) };
}
