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
}

export interface DayInfo {
  kind: "workday" | "rest_day" | "holiday";
  holiday_name?: string;
  on_leave: boolean;
  overtime_approved: boolean;
}

export interface ClockRecord {
  date: string;
  clock_in: string;
  clock_out: string;
  late_minutes: number;
  early_leave_minutes: number;
  worked_minutes: number;
  source: string;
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
