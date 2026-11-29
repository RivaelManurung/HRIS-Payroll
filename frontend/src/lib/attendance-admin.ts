export interface AdminLocation {
  id: string;
  name: string;
  latitude: number;
  longitude: number;
  radius_m: number;
  is_active: boolean;
  assigned_count: number;
}

export interface AdminDevice {
  id: string;
  label: string;
  status: "bound" | "revoked";
  first_seen: string;
  last_seen: string;
}

export interface AnomalyEvent {
  id: string;
  kind: "clock_in" | "clock_out" | "rejected";
  server_time: string;
  geofence_status: string;
  distance_m: number | null;
  device_status: string;
  has_selfie: boolean;
  flags: string[];
}

export interface Anomaly {
  record_id: string;
  employee_external_id: string;
  name: string;
  work_date: string;
  clock_in: string;
  clock_out: string;
  review_status: "needs_review" | "reviewed";
  flags: string[];
  severity: "" | "medium" | "high";
  review_reason?: string;
  events: AnomalyEvent[];
}

export const GEOFENCE_LABELS: Record<string, string> = {
  inside: "Di dalam area",
  outside: "Di luar area",
  no_location: "Tanpa lokasi",
  low_accuracy: "Akurasi rendah",
  disabled: "Tidak diperiksa",
};

export const DEVICE_LABELS: Record<string, string> = {
  bound: "Perangkat dikenal",
  new: "Perangkat baru",
  revoked: "Perangkat dicabut",
  off: "Tidak diperiksa",
  missing: "Tanpa pengenal",
};

export const KIND_LABELS: Record<string, string> = { clock_in: "Masuk", clock_out: "Pulang", rejected: "Ditolak" };

export function severityLabel(s: Anomaly["severity"]): { label: string; className: string } {
  if (s === "high") return { label: "Tinggi", className: "border-destructive/30 bg-destructive/10 text-destructive" };
  if (s === "medium") return { label: "Sedang", className: "border-warning/30 bg-warning/10 text-warning" };
  return { label: "Rendah", className: "border-border bg-muted/50 text-muted-foreground" };
}

export interface LocationDraft {
  name: string;
  latitude: string;
  longitude: string;
  radius: string;
}

export const EMPTY_LOCATION: LocationDraft = { name: "", latitude: "", longitude: "", radius: "100" };

/** Accepts a decimal comma as people type it; returns null for anything that is not a finite number. */
export function parseCoordinate(text: string): number | null {
  const n = Number(text.trim().replace(",", "."));
  return text.trim() !== "" && Number.isFinite(n) ? n : null;
}

/** Returns an Indonesian message for the first problem, or null when the draft is valid. */
export function validateLocation(d: LocationDraft): string | null {
  if (!d.name.trim()) return "Nama lokasi wajib diisi.";
  const lat = parseCoordinate(d.latitude);
  if (lat === null || lat < -90 || lat > 90) return "Lintang harus berupa angka antara -90 dan 90.";
  const lng = parseCoordinate(d.longitude);
  if (lng === null || lng < -180 || lng > 180) return "Bujur harus berupa angka antara -180 dan 180.";
  const radius = Number(d.radius);
  if (!Number.isInteger(radius) || radius < 10 || radius > 5000) return "Radius harus bilangan bulat antara 10 dan 5000 meter.";
  return null;
}
