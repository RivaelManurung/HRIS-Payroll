"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { minutesText } from "@/components/app/attendance-meta";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Record {
  date: string;
  clock_in: string;
  clock_out: string;
  late_minutes: number;
  early_leave_minutes: number;
  worked_minutes: number;
  source: string;
}

interface Response {
  shift: { name: string; start: string; end: string; grace_minutes: number };
  today: Record | null;
  records: Record[];
}

export default function MyAttendancePage() {
  const [data, setData] = useState<Response | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => apiFetch<Response>("/api/portal/attendance").then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kehadiran")), []);

  useEffect(() => {
    load();
  }, [load]);

  const clock = async (action: "in" | "out") => {
    setBusy(true);
    try {
      const res = await apiFetch<{ message: string }>(`/api/portal/attendance/clock-${action}`, { method: "POST" });
      toast.success(res.message);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mencatat absen");
    } finally {
      setBusy(false);
    }
  };

  const today = data?.today;
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Kehadiran Saya</h2>
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatTile label="Shift" value={data ? `${data.shift.start} - ${data.shift.end}` : "-"} hint={data ? `${data.shift.name} · toleransi ${data.shift.grace_minutes} menit` : undefined} />
        <StatTile label="Masuk hari ini" value={today?.clock_in || "-"} hint={today && today.late_minutes > 0 ? `Terlambat ${today.late_minutes} menit` : undefined} accent="amber" />
        <StatTile label="Pulang hari ini" value={today?.clock_out || "-"} />
      </div>
      <div className="flex gap-2">
        <Button disabled={busy || Boolean(today?.clock_in)} onClick={() => clock("in")} className="">Absen masuk</Button>
        <Button variant="outline" disabled={busy || !today?.clock_in || Boolean(today?.clock_out)} onClick={() => clock("out")} className="bg-card">Absen pulang</Button>
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Tanggal</TableHead>
              <TableHead>Masuk</TableHead>
              <TableHead>Pulang</TableHead>
              <TableHead>Terlambat</TableHead>
              <TableHead>Pulang cepat</TableHead>
              <TableHead>Durasi kerja</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.records.map((r) => (
              <TableRow key={r.date}>
                <TableCell>{formatTanggal(r.date)}{r.source === "correction" && <span className="ml-2 text-sm text-muted-foreground">dikoreksi HR</span>}</TableCell>
                <TableCell>{r.clock_in || "-"}</TableCell>
                <TableCell>{r.clock_out || "-"}</TableCell>
                <TableCell>{minutesText(r.late_minutes)}</TableCell>
                <TableCell>{minutesText(r.early_leave_minutes)}</TableCell>
                <TableCell>{minutesText(r.worked_minutes)}</TableCell>
              </TableRow>
            ))}
            {data && data.records.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Belum ada catatan kehadiran bulan ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
