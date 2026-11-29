"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { AttendanceHistoryDialog } from "@/components/app/attendance-history-dialog";
import { minutesText } from "@/components/app/attendance-meta";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Rec {
  id?: string;
  date: string;
  clock_in: string;
  clock_out: string;
  late_minutes: number;
  early_leave_minutes: number;
  worked_minutes: number;
  source: string;
  note: string;
}

export default function EmployeeAttendancePage() {
  const { ext } = useParams<{ ext: string }>();
  const id = decodeURIComponent(ext);
  const canManage = can(getAuthUser(), P.attendanceManage);
  const [month] = useState(format(new Date(), "yyyy-MM"));
  const [items, setItems] = useState<Rec[]>([]);
  const [historyId, setHistoryId] = useState<string | null>(null);

  useEffect(() => {
    apiFetch<Rec[]>(`/api/admin/attendance/employee/${encodeURIComponent(id)}?month=${month}`).then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kehadiran"));
  }, [id, month]);

  const late = items.filter((r) => r.late_minutes > 0).length;
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Kehadiran {id}</h2>
        <div className="flex items-center gap-2">
          <Button asChild variant="outline" size="sm" className="h-9 text-sm bg-card"><Link href={`/admin/employees/${encodeURIComponent(id)}`}>Profil karyawan</Link></Button>
          {canManage && <Button asChild size="sm" className="h-9 text-sm"><Link href={`/admin/attendance/${encodeURIComponent(id)}/correct`}>Koreksi kehadiran</Link></Button>}
        </div>
      </div>
      <p className="text-sm text-muted-foreground">Bulan {month}: {items.length} hari tercatat, {late} hari terlambat.</p>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Tanggal</TableHead>
              <TableHead>Masuk</TableHead>
              <TableHead>Pulang</TableHead>
              <TableHead>Terlambat</TableHead>
              <TableHead>Pulang cepat</TableHead>
              <TableHead>Durasi</TableHead>
              <TableHead>Catatan</TableHead>
              <TableHead className="text-right">Riwayat</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((r) => (
              <TableRow key={r.date}>
                <TableCell>{formatTanggal(r.date)}</TableCell>
                <TableCell>{r.clock_in || "-"}</TableCell>
                <TableCell>{r.clock_out || "-"}</TableCell>
                <TableCell>{minutesText(r.late_minutes)}</TableCell>
                <TableCell>{minutesText(r.early_leave_minutes)}</TableCell>
                <TableCell>{minutesText(r.worked_minutes)}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{r.source === "correction" ? `Koreksi: ${r.note}` : ""}</TableCell>
                <TableCell className="text-right">{r.id && <Button variant="ghost" size="sm" onClick={() => setHistoryId(r.id ?? null)}>Lihat</Button>}</TableCell>
              </TableRow>
            ))}
            {items.length === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={8} className="py-12 text-center text-sm text-muted-foreground">Belum ada catatan bulan ini.</TableCell></TableRow>}
          </TableBody>
        </Table>
      </div>
      <AttendanceHistoryDialog recordId={historyId} base="/api/admin" onClose={() => setHistoryId(null)} />
    </div>
  );
}
