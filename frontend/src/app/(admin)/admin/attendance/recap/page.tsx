"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Download } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadFile } from "@/lib/download";
import { friendlyMessage } from "@/lib/error-message";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { recentMonths, type RecapResponse } from "@/lib/attendance-payroll";
import { ListToolbar } from "@/components/app/list-toolbar";
import { Pagination, PAGE_SIZES } from "@/components/app/pagination";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const ALL = "all";
const MONTH_COUNT = 24;

export default function AttendanceRecapPage() {
  const months = useMemo(() => recentMonths(MONTH_COUNT), []);
  const [month, setMonth] = useState(months[0].value);
  const [data, setData] = useState<RecapResponse | null>(null);
  const [search, setSearch] = useState("");
  const [department, setDepartment] = useState(ALL);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(PAGE_SIZES[0]);
  const [loading, setLoading] = useState(true);
  const [exporting, setExporting] = useState(false);
  const canExport = can(getAuthUser(), P.reportsExport);

  const query = useCallback(
    (extra: Record<string, string> = {}) => {
      const qs = new URLSearchParams({ month, ...extra });
      if (search) qs.set("q", search);
      if (department !== ALL) qs.set("department", department);
      return qs;
    },
    [month, search, department],
  );

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setData(await apiFetch<RecapResponse>(`/api/admin/attendance/recap?${query({ page: String(page), limit: String(pageSize) })}`));
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal memuat rekap kehadiran"));
    } finally {
      setLoading(false);
    }
  }, [query, page, pageSize]);

  useEffect(() => {
    void load();
  }, [load]);

  const download = async (format: "csv" | "xlsx") => {
    setExporting(true);
    try {
      await downloadFile(`/api/admin/attendance/recap/export?${query({ format })}`, `rekap-kehadiran-${month}.${format}`);
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal mengunduh rekap"));
    } finally {
      setExporting(false);
    }
  };

  const t = data?.totals;
  const integration = data?.integration ?? false;
  const dirty = department !== ALL;

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Rekap kehadiran</h2>
          <p className="text-sm text-muted-foreground">Hari kerja dihitung dari jadwal dan kalender libur, sampai kemarin untuk bulan berjalan. Cuti yang disetujui tidak dihitung sebagai alpa.</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select value={month} onValueChange={(v) => { setMonth(v); setPage(1); }}>
            <SelectTrigger aria-label="Pilih bulan" className="h-9 w-48 bg-card text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>{months.map((m) => <SelectItem key={m.value} value={m.value}>{m.label}</SelectItem>)}</SelectContent>
          </Select>
          {canExport && (
            <>
              <Button variant="outline" size="sm" className="h-9 gap-1.5 bg-card" disabled={exporting} onClick={() => download("csv")}><Download className="size-4" /> CSV</Button>
              <Button variant="outline" size="sm" className="h-9 gap-1.5 bg-card" disabled={exporting} onClick={() => download("xlsx")}><Download className="size-4" /> Excel</Button>
            </>
          )}
        </div>
      </div>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <StatTile label="Kejadian terlambat" value={String(t?.late_count ?? 0)} hint={`${t?.late_minutes ?? 0} menit`} tone="warning" />
        <StatTile label="Pulang lebih awal" value={String(t?.early_leave_count ?? 0)} />
        <StatTile label="Hari alpa" value={String(t?.absent_days ?? 0)} />
        <StatTile label="Perlu ditinjau" value={String(t?.flagged_count ?? 0)} />
      </div>

      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <ListToolbar search={search} onSearch={(v) => { setSearch(v); setPage(1); }} dirty={dirty} onReset={() => { setDepartment(ALL); setSearch(""); setPage(1); }} summary={data ? `${data.total} karyawan` : undefined}>
          {data && data.departments.length > 0 && (
            <Select value={department} onValueChange={(v) => { setDepartment(v); setPage(1); }}>
              <SelectTrigger aria-label="Filter departemen" className="h-9 w-52 bg-card text-sm"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>Semua departemen</SelectItem>
                {data.departments.map((d) => <SelectItem key={d} value={d}>{d}</SelectItem>)}
              </SelectContent>
            </Select>
          )}
        </ListToolbar>

        <div className="hidden lg:block">
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Karyawan</TableHead>
                <TableHead className="text-right">Hari kerja</TableHead>
                <TableHead className="text-right">Hadir</TableHead>
                <TableHead className="text-right">Terlambat</TableHead>
                <TableHead className="text-right">Pulang cepat</TableHead>
                <TableHead className="text-right">Alpa</TableHead>
                <TableHead className="text-right">Cuti</TableHead>
                <TableHead className="text-right">Lembur (jam)</TableHead>
                <TableHead className="text-right">Ditinjau</TableHead>
                {integration && <TableHead className="text-right">Estimasi potongan</TableHead>}
                {integration && <TableHead className="text-right">Estimasi tunjangan</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {data?.items.map((r) => (
                <TableRow key={r.employee_id}>
                  <TableCell><span className="font-medium text-foreground">{r.name}</span><span className="block text-sm text-muted-foreground">{r.employee_id}{r.department ? ` - ${r.department}` : ""}</span></TableCell>
                  <TableCell className="text-right tabular-nums">{r.work_days}</TableCell>
                  <TableCell className="text-right tabular-nums">{r.present_days}</TableCell>
                  <TableCell className="text-right tabular-nums">{r.late_count}x / {r.late_minutes} mnt</TableCell>
                  <TableCell className="text-right tabular-nums">{r.early_leave_count}x / {r.early_leave_minutes} mnt</TableCell>
                  <TableCell className="text-right tabular-nums">{r.absent_days}</TableCell>
                  <TableCell className="text-right tabular-nums">{r.leave_days}</TableCell>
                  <TableCell className="text-right tabular-nums">{r.overtime_hours}</TableCell>
                  <TableCell className="text-right tabular-nums">{r.flagged_count}</TableCell>
                  {integration && <TableCell className="text-right tabular-nums">{formatRupiah(r.estimated_deduction ?? 0)}</TableCell>}
                  {integration && <TableCell className="text-right tabular-nums">{formatRupiah(r.estimated_allowance ?? 0)}</TableCell>}
                </TableRow>
              ))}
              {!loading && data && data.items.length === 0 && (
                <TableRow className="hover:bg-transparent"><TableCell colSpan={integration ? 11 : 9} className="py-12 text-center text-sm text-muted-foreground">Tidak ada karyawan yang sesuai.</TableCell></TableRow>
              )}
            </TableBody>
          </Table>
        </div>

        <ul className="divide-y divide-border lg:hidden">
          {data?.items.map((r) => (
            <li key={r.employee_id} className="space-y-1 px-4 py-3">
              <p className="font-medium text-foreground">{r.name} <span className="text-sm font-normal text-muted-foreground">{r.employee_id}</span></p>
              <p className="text-sm text-muted-foreground">Hadir {r.present_days}/{r.work_days} - Alpa {r.absent_days} - Cuti {r.leave_days}</p>
              <p className="text-sm text-muted-foreground">Terlambat {r.late_count}x ({r.late_minutes} mnt) - Pulang cepat {r.early_leave_count}x - Lembur {r.overtime_hours} jam</p>
              {integration && <p className="text-sm text-foreground">Estimasi potongan {formatRupiah(r.estimated_deduction ?? 0)}, tunjangan {formatRupiah(r.estimated_allowance ?? 0)}</p>}
            </li>
          ))}
          {!loading && data && data.items.length === 0 && <li className="px-4 py-10 text-center text-sm text-muted-foreground">Tidak ada karyawan yang sesuai.</li>}
        </ul>

        <Pagination page={page} pageSize={pageSize} total={data?.total ?? 0} onPage={setPage} onPageSize={(n) => { setPageSize(n); setPage(1); }} />
      </div>
      {integration && <p className="text-sm text-muted-foreground">Estimasi memakai aturan payroll absensi yang berlaku pada akhir bulan dan gaji pokok saat itu. Angka final ada pada hasil perhitungan payroll.</p>}
    </div>
  );
}
