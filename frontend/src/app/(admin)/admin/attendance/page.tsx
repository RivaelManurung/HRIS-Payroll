"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { format } from "date-fns";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { ATTENDANCE_STATUS, minutesText } from "@/components/app/attendance-meta";
import { DatePicker } from "@/components/app/date-picker";
import { HolidaysTab } from "@/components/app/holidays-tab";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Daily {
  date: string;
  is_workday: boolean;
  counts: Record<string, number>;
  items: Array<{ employee_id: string; name: string; department: string; status: string; clock_in: string; clock_out: string; late_minutes: number; worked_minutes: number }>;
}

interface Shift {
  id: string;
  name: string;
  start: string;
  end: string;
  grace_minutes: number;
  uses_default_grace: boolean;
  overnight: boolean;
  is_default: boolean;
  is_active: boolean;
}

function DailyTab() {
  const router = useRouter();
  const [date, setDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [data, setData] = useState<Daily | null>(null);

  useEffect(() => {
    apiFetch<Daily>(`/api/admin/attendance/daily?date=${date}`).then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kehadiran"));
  }, [date]);

  const c = data?.counts ?? {};
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <div className="w-56"><DatePicker id="att-date" value={date} onChange={setDate} /></div>
        {data && !data.is_workday && <span className="text-sm text-muted-foreground">Bukan hari kerja</span>}
      </div>
      <div className="grid grid-cols-2 lg:grid-cols-5 gap-4">
        <StatTile label="Hadir" value={String((c.present ?? 0) + (c.late ?? 0))} accent="amber" />
        <StatTile label="Terlambat" value={String(c.late ?? 0)} />
        <StatTile label="Cuti" value={String(c.leave ?? 0)} />
        <StatTile label="Tidak hadir" value={String(c.absent ?? 0)} />
        <StatTile label="Belum absen" value={String(c.pending ?? 0)} />
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Departemen</TableHead>
              <TableHead>Masuk</TableHead>
              <TableHead>Pulang</TableHead>
              <TableHead>Terlambat</TableHead>
              <TableHead>Durasi</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.items.map((r) => {
              const st = ATTENDANCE_STATUS[r.status] ?? ATTENDANCE_STATUS.pending;
              const go = () => router.push(`/admin/attendance/${encodeURIComponent(r.employee_id)}`);
              return (
                <TableRow key={r.employee_id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell><span className="font-medium text-foreground">{r.name}</span><span className="ml-2 text-sm text-muted-foreground">{r.employee_id}</span></TableCell>
                  <TableCell>{r.department || "-"}</TableCell>
                  <TableCell>{r.clock_in || "-"}</TableCell>
                  <TableCell>{r.clock_out || "-"}</TableCell>
                  <TableCell>{minutesText(r.late_minutes)}</TableCell>
                  <TableCell>{minutesText(r.worked_minutes)}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

function ShiftsTab({ canManage }: { canManage: boolean }) {
  const router = useRouter();
  const [items, setItems] = useState<Shift[]>([]);

  useEffect(() => {
    apiFetch<Shift[]>("/api/admin/shifts").then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat shift"));
  }, []);

  return (
    <div className="space-y-4">
      {canManage && (
        <div className="flex justify-end">
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm"><Link href="/admin/attendance/new-shift"><Plus className="size-4" /> Shift baru</Link></Button>
        </div>
      )}
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Shift</TableHead>
              <TableHead>Jam kerja</TableHead>
              <TableHead>Toleransi</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((s) => {
              const go = () => canManage && router.push(`/admin/attendance/shifts/${s.id}`);
              return (
                <TableRow key={s.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className={canManage ? "cursor-pointer focus-visible:outline-none focus-visible:bg-accent" : ""}>
                  <TableCell className="font-medium text-foreground">{s.name}{s.is_default && <Badge variant="outline" className="ml-2 text-sm font-medium">Bawaan</Badge>}</TableCell>
                  <TableCell>{s.start} - {s.end}{s.overnight ? " (berakhir keesokan harinya)" : ""}</TableCell>
                  <TableCell>{s.grace_minutes} menit{s.uses_default_grace ? " (bawaan perusahaan)" : ""}</TableCell>
                  <TableCell>{s.is_active ? "Aktif" : "Nonaktif"}</TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

function Content() {
  const router = useRouter();
  const tabParam = useSearchParams().get("tab");
  const tab = tabParam === "shifts" || tabParam === "holidays" ? tabParam : "daily";
  const canManage = can(getAuthUser(), P.attendanceManage);
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Kehadiran</h2>
      <Tabs value={tab} onValueChange={(v) => router.replace(v === "daily" ? "/admin/attendance" : `/admin/attendance?tab=${v}`)}>
        <TabsList>
          <TabsTrigger value="daily">Harian</TabsTrigger>
          <TabsTrigger value="shifts">Shift</TabsTrigger>
          <TabsTrigger value="holidays">Kalender libur</TabsTrigger>
        </TabsList>
        <TabsContent value="daily" className="mt-4"><DailyTab /></TabsContent>
        <TabsContent value="shifts" className="mt-4"><ShiftsTab canManage={canManage} /></TabsContent>
        <TabsContent value="holidays" className="mt-4"><HolidaysTab canManage={canManage} /></TabsContent>
      </Tabs>
    </div>
  );
}

export default function AttendancePage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
