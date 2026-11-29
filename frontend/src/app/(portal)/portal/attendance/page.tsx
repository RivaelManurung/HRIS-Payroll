"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { ApiError, apiFetch } from "@/lib/api";
import { buttonState, clockErrorTitle, dayStatusLabel, serverClockText, zoneLabel, type ClockRecord, type TodayStatus } from "@/lib/attendance-clock";
import { formatTanggal } from "@/lib/formatters";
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
  records: ClockRecord[];
  marks: Mark[];
}

type HistoryRow = { date: string; record?: ClockRecord; mark?: Mark };

const REFRESH_MS = 60_000;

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

  const clock = async (action: "in" | "out") => {
    setBusy(true);
    setConfirmation(null);
    try {
      const res = await apiFetch<{ message: string }>(`/api/portal/attendance/clock-${action}`, { method: "POST" });
      setConfirmation(res.message);
      toast.success(res.message);
    } catch (err) {
      const code = err instanceof ApiError ? err.code : undefined;
      toast.error(clockErrorTitle(code), { description: err instanceof Error ? err.message : undefined });
    } finally {
      await load();
      setBusy(false);
    }
  };

  const buttons = buttonState(status, busy);
  const zone = status?.timezone ?? "Asia/Jakarta";
  const nowText = useMemo(() => serverClockText(Date.now() + offsetMs, zone), [offsetMs, zone, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const day = status ? dayStatusLabel(status.day) : null;
  const today = status?.record;
  const rows = mergeHistory(history);

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Kehadiran Saya</h2>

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
          {buttons.reason && <p role="status" className="rounded-lg border border-border bg-muted/50 px-3.5 py-3 text-sm text-foreground">{buttons.reason}</p>}
          {confirmation && <p role="status" className="rounded-lg border border-success/30 bg-success/10 px-3.5 py-3 text-sm text-success">{confirmation}</p>}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <StatTile label="Masuk hari ini" value={today?.clock_in || "-"} hint={today && today.late_minutes > 0 ? `Terlambat ${today.late_minutes} menit` : undefined} accent="amber" />
        <StatTile label="Pulang hari ini" value={today?.clock_out || "-"} hint={today && today.early_leave_minutes > 0 ? `Pulang ${today.early_leave_minutes} menit lebih awal` : undefined} />
        <StatTile label="Durasi kerja" value={minutesText(today?.worked_minutes ?? 0)} />
      </div>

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
                </TableCell>
                <TableCell>{row.record?.clock_in || "-"}</TableCell>
                <TableCell>{row.record?.clock_out || "-"}</TableCell>
                <TableCell>{minutesText(row.record?.late_minutes ?? 0)}</TableCell>
                <TableCell>{minutesText(row.record?.early_leave_minutes ?? 0)}</TableCell>
                <TableCell>{minutesText(row.record?.worked_minutes ?? 0)}</TableCell>
              </TableRow>
            ))}
            {history && rows.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">Belum ada catatan kehadiran bulan ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
