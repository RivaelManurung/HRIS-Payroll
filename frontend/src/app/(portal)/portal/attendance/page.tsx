"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { ApiError, apiFetch } from "@/lib/api";
import { buttonState, clockErrorTitle, dayStatusLabel, serverClockText, zoneLabel, type ClockRecord, type TodayStatus } from "@/lib/attendance-clock";
import { flagLabel, flowStep, geoFailureText, getDeviceId, locationSummary, resultMessage, type FlowStep, type GeoFailure, type Position } from "@/lib/attendance-evidence";
import { GeoError, readPosition } from "@/lib/geolocation";
import { friendlyMessage } from "@/lib/error-message";
import { ConsentDialog } from "@/components/app/consent-dialog";
import { SelfieCapture } from "@/components/app/selfie-capture";
import { DEFAULT_MAX_DAYS_BACK, earliestCorrectionDate } from "@/lib/attendance-corrections";
import { AttendanceHistoryDialog } from "@/components/app/attendance-history-dialog";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { ESTIMATE_NOTE, type PortalMonthSummary } from "@/lib/attendance-payroll";
import { minutesText } from "@/components/app/attendance-meta";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Mark {
  date: string;
  kind: "holiday" | "leave";
  label: string;
}

interface History {
  summary?: PortalMonthSummary | null;
  records: ClockRecord[];
  marks: Mark[];
  work_date?: string;
  correction_max_days_back?: number;
}

type HistoryRow = { date: string; record?: ClockRecord; mark?: Mark };

const REFRESH_MS = 60_000;

const STEP_HINT: Partial<Record<FlowStep, string>> = {
  consent: "Setujui pemberitahuan privasi absen terlebih dahulu.",
  location: "Ambil lokasi Anda terlebih dahulu.",
  selfie: "Ambil foto selfie terlebih dahulu.",
};

const SUMMARY_TONE = { ok: "text-foreground", warn: "text-warning", bad: "text-destructive" } as const;

const TONE_CLASS = {
  success: "bg-success/10 text-success border-success/30",
  warning: "bg-warning/10 text-warning border-warning/30",
  neutral: "bg-muted/50 text-muted-foreground border-border",
} as const;

function windowText(status: TodayStatus): string | null {
  if (!status.window) return null;
  const at = (iso: string) => serverClockText(Date.parse(iso), status.timezone).slice(0, 5);
  return `Absen masuk ${at(status.window.clock_in_opens)} - ${at(status.window.clock_in_closes)}, absen pulang paling lambat ${at(status.window.clock_out_closes)}`;
}

function mergeHistory(history: History | null): HistoryRow[] {
  if (!history) return [];
  const rows = new Map<string, HistoryRow>();
  for (const m of history.marks) rows.set(m.date, { date: m.date, mark: m });
  for (const r of history.records) rows.set(r.date, { ...rows.get(r.date), date: r.date, record: r });
  return Array.from(rows.values()).sort((a, b) => b.date.localeCompare(a.date));
}

export default function MyAttendancePage() {
  const [status, setStatus] = useState<TodayStatus | null>(null);
  const [history, setHistory] = useState<History | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmation, setConfirmation] = useState<string | null>(null);
  const [offsetMs, setOffsetMs] = useState(0);
  const [tick, setTick] = useState(0);
  const [position, setPosition] = useState<Position | null>(null);
  const [geoFailure, setGeoFailure] = useState<GeoFailure | null>(null);
  const [locating, setLocating] = useState(false);
  const [selfie, setSelfie] = useState<Blob | null>(null);
  const [consentOpen, setConsentOpen] = useState(false);
  const [flagged, setFlagged] = useState(false);
  const [historyId, setHistoryId] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [today, hist] = await Promise.all([apiFetch<TodayStatus>("/api/portal/attendance/today"), apiFetch<History>("/api/portal/attendance")]);
      setStatus(today);
      setHistory(hist);
      setOffsetMs(Date.parse(today.server_time) - Date.now());
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat kehadiran");
    }
  }, []);

  useEffect(() => {
    load();
    const refresh = window.setInterval(load, REFRESH_MS);
    const clock = window.setInterval(() => setTick((n) => n + 1), 1000);
    return () => {
      window.clearInterval(refresh);
      window.clearInterval(clock);
    };
  }, [load]);

  const policy = status?.evidence ?? null;
  const consentAccepted = !policy?.consent.required || policy.consent.accepted;
  const needsLocation = !!policy && policy.geofence_policy !== "off";
  const step = flowStep({ policy, consentAccepted, position, selfieTaken: selfie !== null, locationFailed: geoFailure !== null });

  const locate = useCallback(async (): Promise<Position | null> => {
    setLocating(true);
    try {
      const p = await readPosition();
      setPosition(p);
      setGeoFailure(null);
      return p;
    } catch (e) {
      setPosition(null);
      setGeoFailure(e instanceof GeoError ? e.kind : "unavailable");
      return null;
    } finally {
      setLocating(false);
    }
  }, []);

  useEffect(() => {
    if (needsLocation && consentAccepted && !position && !geoFailure && !locating) void locate();
  }, [needsLocation, consentAccepted, position, geoFailure, locating, locate]);

  useEffect(() => {
    if (policy?.consent.required && !policy.consent.accepted) setConsentOpen(true);
  }, [policy?.consent.required, policy?.consent.accepted, policy?.consent.version]);

  const acceptConsent = async () => {
    if (!policy) return;
    try {
      await apiFetch("/api/portal/attendance/consent", { method: "POST", body: JSON.stringify({ notice_version: policy.consent.version }) });
      setConsentOpen(false);
      toast.success("Persetujuan tercatat");
      await load();
    } catch (err) {
      toast.error(friendlyMessage(err, "Persetujuan belum bisa dicatat"));
      await load();
    }
  };

  const uploadSelfie = async (photo: Blob): Promise<string> => {
    const form = new FormData();
    form.append("photo", photo, "selfie.jpg");
    const res = await apiFetch<{ selfie_ref: string }>("/api/portal/attendance/selfie", { method: "POST", body: form });
    return res.selfie_ref;
  };

  const clock = async (action: "in" | "out") => {
    setBusy(true);
    setConfirmation(null);
    setFlagged(false);
    try {
      const body: Record<string, unknown> = {};
      if (policy?.device_policy === "flag") body.device_id = getDeviceId(typeof window === "undefined" ? null : window.localStorage);
      if (needsLocation) {
        const fresh = await locate();
        if (fresh) Object.assign(body, { latitude: fresh.latitude, longitude: fresh.longitude, accuracy: fresh.accuracy });
        else if (policy?.geofence_policy === "reject") throw new ApiError("Lokasi diperlukan untuk absen. Ikuti petunjuk perbaikan di bawah lalu coba lagi.", 422, "LOCATION_REQUIRED");
      }
      if (selfie && policy && policy.selfie_policy !== "off") body.selfie_ref = await uploadSelfie(selfie);
      const res = await apiFetch<{ message: string; evidence?: { needs_review?: boolean } }>(`/api/portal/attendance/clock-${action}`, { method: "POST", body: JSON.stringify(body) });
      const result = resultMessage(res.message, res.evidence);
      setConfirmation(result.text);
      setFlagged(result.flagged);
      setSelfie(null);
      toast.success(res.message);
    } catch (err) {
      const code = err instanceof ApiError ? err.code : undefined;
      if (code === "SELFIE_INVALID") setSelfie(null);
      if (code === "CONSENT_REQUIRED") setConsentOpen(true);
      toast.error(clockErrorTitle(code), { description: friendlyMessage(err) });
    } finally {
      await load();
      setBusy(false);
    }
  };

  const base = buttonState(status, busy);
  const blocked = base.clockIn || base.clockOut ? step !== "ready" && step !== "loading" : false;
  const buttons = blocked ? { clockIn: false, clockOut: false, reason: STEP_HINT[step] ?? "" } : base;
  const summary = position && policy ? locationSummary(position, policy) : null;
  const geoProblem = geoFailure ? geoFailureText(geoFailure) : null;
  const zone = status?.timezone ?? "Asia/Jakarta";
  const nowText = useMemo(() => serverClockText(Date.now() + offsetMs, zone), [offsetMs, zone, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const day = status ? dayStatusLabel(status.day) : null;
  const today = status?.record;
  const rows = mergeHistory(history);
  const earliest = history?.work_date ? earliestCorrectionDate(history.work_date, history.correction_max_days_back ?? DEFAULT_MAX_DAYS_BACK) : null;
  const canCorrect = (date: string) => earliest !== null && date >= earliest && date <= (history?.work_date ?? "");

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Kehadiran Saya</h2>
        <Button asChild variant="outline" size="sm" className="bg-card"><Link href="/portal/attendance/corrections">Pengajuan koreksi saya</Link></Button>
      </div>

      <Card>
        <CardContent className="space-y-4 p-5">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <p className="text-sm text-muted-foreground">Jam server ({zoneLabel(zone)})</p>
              <p className="text-4xl font-semibold tabular-nums text-foreground" aria-live="off">{status ? nowText : "--:--:--"}</p>
              <p className="text-sm text-muted-foreground">{status ? formatTanggal(status.work_date) : "-"}</p>
            </div>
            <div className="space-y-2 sm:text-right">
              {day && <Badge variant="outline" className={`text-sm font-medium ${TONE_CLASS[day.tone]}`}>{day.label}</Badge>}
              {status?.shift ? (
                <p className="text-sm text-foreground">
                  {status.shift.name}: {status.shift.start} - {status.shift.end}
                  {status.shift.overnight && <span className="ml-1 text-muted-foreground">(berakhir keesokan harinya)</span>}
                  <span className="block text-muted-foreground">Toleransi terlambat {status.shift.grace_minutes} menit</span>
                </p>
              ) : (
                status && <p className="text-sm text-muted-foreground">Belum ada jadwal shift</p>
              )}
            </div>
          </div>

          {status && windowText(status) && <p className="text-sm text-muted-foreground">{windowText(status)}</p>}

          <div className="flex flex-wrap gap-2">
            <Button disabled={!buttons.clockIn} onClick={() => clock("in")}>Absen Masuk</Button>
            <Button variant="outline" disabled={!buttons.clockOut} onClick={() => clock("out")} className="bg-card">Absen Pulang</Button>
          </div>
          {policy?.active && (
            <div className="space-y-4 rounded-lg border border-border p-4">
              <p className="text-sm font-medium text-foreground">Bukti kehadiran</p>
              {needsLocation && (
                <div className="space-y-2">
                  {locating && <p role="status" className="text-sm text-muted-foreground">Mengambil lokasi...</p>}
                  {summary && !locating && <p role="status" className={`text-sm ${SUMMARY_TONE[summary.tone]}`}>{summary.text}</p>}
                  {geoProblem && !locating && (
                    <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-sm text-destructive">
                      <span className="font-medium">{geoProblem.title}.</span> {geoProblem.steps}
                      {policy.geofence_policy === "flag" && " Anda tetap dapat absen; absen akan ditandai untuk ditinjau."}
                    </p>
                  )}
                  {consentAccepted && <Button type="button" variant="outline" size="sm" className="bg-card" disabled={locating || busy} onClick={() => void locate()}>{position ? "Ambil ulang lokasi" : "Ambil lokasi"}</Button>}
                </div>
              )}
              {policy.selfie_policy !== "off" && consentAccepted && <SelfieCapture required={policy.selfie_policy === "required"} onChange={setSelfie} disabled={busy} />}
              {policy.device_policy === "flag" && <p className="text-sm text-muted-foreground">Perangkat ini dikenali dengan pengenal acak agar HR dapat menandai absen dari perangkat yang tidak biasa.</p>}
              {!consentAccepted && <Button type="button" variant="outline" size="sm" className="bg-card" onClick={() => setConsentOpen(true)}>Baca pemberitahuan privasi</Button>}
            </div>
          )}
          {buttons.reason && <p role="status" className="rounded-lg border border-border bg-muted/50 px-3.5 py-3 text-sm text-foreground">{buttons.reason}</p>}
          {confirmation && <p role="status" className={`rounded-lg border px-3.5 py-3 text-sm ${flagged ? "border-warning/30 bg-warning/10 text-foreground" : "border-success/30 bg-success/10 text-success"}`}>{confirmation}</p>}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <StatTile label="Masuk hari ini" value={today?.clock_in || "-"} hint={today && today.late_minutes > 0 ? `Terlambat ${today.late_minutes} menit` : undefined} accent="amber" />
        <StatTile label="Pulang hari ini" value={today?.clock_out || "-"} hint={today && today.early_leave_minutes > 0 ? `Pulang ${today.early_leave_minutes} menit lebih awal` : undefined} />
        <StatTile label="Durasi kerja" value={minutesText(today?.worked_minutes ?? 0)} />
      </div>

      {history?.summary && (
        <Card>
          <CardContent className="space-y-3 p-5">
            <p className="text-sm font-medium text-foreground">Ringkasan bulan ini</p>
            <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
              <StatTile label="Hari hadir" value={`${history.summary.present_days} dari ${history.summary.work_days}`} hint="Hari kerja sampai kemarin" />
              <StatTile label="Terlambat" value={`${history.summary.late_count} kali`} hint={history.summary.late_minutes > 0 ? `${history.summary.late_minutes} menit` : undefined} tone="warning" />
              <StatTile label="Pulang lebih awal" value={`${history.summary.early_leave_count} kali`} hint={history.summary.early_leave_minutes > 0 ? `${history.summary.early_leave_minutes} menit` : undefined} />
              <StatTile label="Tidak hadir" value={`${history.summary.absent_days} hari`} hint={history.summary.leave_days > 0 ? `Cuti ${history.summary.leave_days} hari` : undefined} />
            </div>
            {history.summary.integration && (
              <div className="rounded-lg border border-border bg-muted/50 px-3.5 py-3 text-sm text-foreground">
                <p>
                  Perkiraan potongan {formatRupiah(history.summary.estimated_deduction ?? 0)}, perkiraan tunjangan kehadiran {formatRupiah(history.summary.estimated_allowance ?? 0)}.
                </p>
                <p className="mt-1 text-muted-foreground">{ESTIMATE_NOTE}</p>
              </div>
            )}
          </CardContent>
        </Card>
      )}

      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Tanggal</TableHead>
              <TableHead>Keterangan</TableHead>
              <TableHead>Masuk</TableHead>
              <TableHead>Pulang</TableHead>
              <TableHead>Terlambat</TableHead>
              <TableHead>Pulang cepat</TableHead>
              <TableHead>Durasi kerja</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow key={row.date}>
                <TableCell>{formatTanggal(row.date)}</TableCell>
                <TableCell>
                  {row.mark && (
                    <Badge variant="outline" className={`text-sm font-medium ${TONE_CLASS[row.mark.kind === "holiday" ? "warning" : "neutral"]}`}>
                      {row.mark.kind === "holiday" ? `Libur: ${row.mark.label}` : `Cuti: ${row.mark.label}`}
                    </Badge>
                  )}
                  {row.record?.source === "correction" && <span className="ml-2 text-sm text-muted-foreground">dikoreksi HR</span>}
                  {row.record?.review_status === "needs_review" && (
                    <Badge variant="outline" className={`ml-2 text-sm font-medium ${TONE_CLASS.warning}`} title={(row.record.flags ?? []).map(flagLabel).join(", ")}>Menunggu tinjauan HR</Badge>
                  )}
                  {row.record?.review_status === "reviewed" && <span className="ml-2 text-sm text-muted-foreground">sudah ditinjau</span>}
                </TableCell>
                <TableCell>{row.record?.clock_in || "-"}</TableCell>
                <TableCell>{row.record?.clock_out || "-"}</TableCell>
                <TableCell>{minutesText(row.record?.late_minutes ?? 0)}</TableCell>
                <TableCell>{minutesText(row.record?.early_leave_minutes ?? 0)}</TableCell>
                <TableCell>{minutesText(row.record?.worked_minutes ?? 0)}</TableCell>
                <TableCell className="space-x-1 whitespace-nowrap text-right">
                  {row.record?.id && <Button variant="ghost" size="sm" onClick={() => setHistoryId(row.record?.id ?? null)}>Riwayat</Button>}
                  {canCorrect(row.date) && <Button asChild variant="outline" size="sm" className="bg-card"><Link href={`/portal/attendance/corrections/new?date=${row.date}`}>Ajukan koreksi</Link></Button>}
                </TableCell>
              </TableRow>
            ))}
            {history && rows.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={8} className="py-12 text-center text-sm text-muted-foreground">Belum ada catatan kehadiran bulan ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      <AttendanceHistoryDialog recordId={historyId} base="/api/portal" onClose={() => setHistoryId(null)} />
      {policy && <ConsentDialog open={consentOpen} notice={policy.consent.notice} onAccept={acceptConsent} onClose={() => setConsentOpen(false)} />}
    </div>
  );
}
