export const CLOCK_CODES = [
  "NOT_WORKDAY",
  "HOLIDAY",
  "ON_LEAVE",
  "OUTSIDE_WINDOW",
  "TOO_SOON",
  "ALREADY_CLOCKED_IN",
  "ALREADY_CLOCKED_OUT",
  "NO_SHIFT",
  "NOT_CLOCKED_IN",
  "CONSENT_REQUIRED",
  "LOCATION_REQUIRED",
  "LOCATION_LOW_ACCURACY",
  "OUTSIDE_GEOFENCE",
  "INVALID_LOCATION",
  "SELFIE_REQUIRED",
  "SELFIE_INVALID",
  "RATE_LIMITED",
  "PERIOD_LOCKED",
] as const;

export type ClockCode = (typeof CLOCK_CODES)[number];

const GENERIC_ERROR = "Absen belum bisa dicatat";

// The server sends a precise message too (with times); this map is the short headline shown above it.
const CLOCK_ERROR_TITLES: Record<ClockCode, string> = {
  NOT_WORKDAY: "Hari ini bukan hari kerja Anda",
  HOLIDAY: "Hari ini hari libur",
  ON_LEAVE: "Anda sedang cuti hari ini",
  OUTSIDE_WINDOW: "Di luar jam absen yang diizinkan",
  TOO_SOON: "Belum bisa absen pulang",
  ALREADY_CLOCKED_IN: "Anda sudah absen masuk",
  ALREADY_CLOCKED_OUT: "Anda sudah absen pulang",
  NO_SHIFT: "Jadwal shift Anda belum diatur. Hubungi HR.",
  NOT_CLOCKED_IN: "Anda belum absen masuk",
  CONSENT_REQUIRED: "Persetujuan privasi diperlukan",
  LOCATION_REQUIRED: "Lokasi diperlukan untuk absen",
  LOCATION_LOW_ACCURACY: "Akurasi lokasi kurang tepat",
  OUTSIDE_GEOFENCE: "Anda di luar area absen",
  INVALID_LOCATION: "Data lokasi tidak terbaca",
  SELFIE_REQUIRED: "Foto selfie diperlukan",
  SELFIE_INVALID: "Foto selfie perlu diambil ulang",
  RATE_LIMITED: "Terlalu banyak percobaan absen",
  PERIOD_LOCKED: "Periode payroll sudah dikunci",
};

export function clockErrorTitle(code: string | undefined): string {
  return (code && CLOCK_ERROR_TITLES[code as ClockCode]) || GENERIC_ERROR;
}

export interface TodayStatus {
  server_time: string;
  timezone: string;
  work_date: string;
  day: DayInfo;
  action: "clock_in" | "clock_out" | "none";
  reason_code: string;
  reason: string;
  record: ClockRecord | null;
  shift: { name: string; start: string; end: string; grace_minutes: number; overnight: boolean } | null;
  window: { clock_in_opens: string; clock_in_closes: string; clock_out_closes: string } | null;
  evidence?: EvidencePolicy;
}

export interface WorkLocation {
  id: string;
  name: string;
  latitude: number;
  longitude: number;
  radius_m: number;
}

export interface ConsentState {
  required: boolean;
  notice: string;
  version: string;
  accepted: boolean;
  accepted_at: string | null;
}

/** What the clock screen must collect, as decided by the company policy on the server. */
export interface EvidencePolicy {
  active: boolean;
  geofence_policy: "off" | "flag" | "reject";
  max_gps_accuracy_m: number;
  selfie_policy: "off" | "optional" | "required";
  device_policy: "off" | "flag";
  locations: WorkLocation[];
  consent: ConsentState;
}

export interface DayInfo {
  kind: "workday" | "rest_day" | "holiday";
  holiday_name?: string;
  on_leave: boolean;
  overtime_approved: boolean;
}

export interface ClockRecord {
  id?: string;
  date: string;
  clock_in: string;
  clock_out: string;
  late_minutes: number;
  early_leave_minutes: number;
  worked_minutes: number;
  source: string;
  review_status?: "ok" | "needs_review" | "reviewed";
  flags?: string[];
}

export interface ButtonState {
  clockIn: boolean;
  clockOut: boolean;
  reason: string;
}

/** Which buttons are live is decided by the server; the client never infers it from its own clock. */
export function buttonState(status: TodayStatus | null, busy: boolean): ButtonState {
  if (!status) return { clockIn: false, clockOut: false, reason: "Memuat status absen..." };
  if (busy) return { clockIn: false, clockOut: false, reason: "" };
  if (status.action === "clock_in") return { clockIn: true, clockOut: false, reason: "" };
  if (status.action === "clock_out") return { clockIn: false, clockOut: true, reason: "" };
  return { clockIn: false, clockOut: false, reason: status.reason || clockErrorTitle(status.reason_code) };
}

export function dayStatusLabel(day: DayInfo): { label: string; tone: "success" | "warning" | "neutral" } {
  if (day.on_leave) return { label: "Cuti disetujui", tone: "neutral" };
  const overtime = day.overtime_approved ? " (lembur disetujui)" : "";
  if (day.kind === "holiday") return { label: `Libur: ${day.holiday_name ?? "hari libur"}${overtime}`, tone: "warning" };
  if (day.kind === "rest_day") return { label: `Hari istirahat${overtime}`, tone: "warning" };
  return { label: "Hari kerja", tone: "success" };
}

const DEFAULT_ZONE = "Asia/Jakarta";

export function serverClockText(epochMs: number, timeZone: string): string {
  const format = (zone: string) =>
    new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false, timeZone: zone }).format(epochMs);
  try {
    return format(timeZone);
  } catch {
    return format(DEFAULT_ZONE);
  }
}

const ZONE_LABELS: Record<string, string> = { "Asia/Jakarta": "WIB", "Asia/Makassar": "WITA", "Asia/Jayapura": "WIT" };

export function zoneLabel(timeZone: string): string {
  return ZONE_LABELS[timeZone] ?? timeZone;
}
