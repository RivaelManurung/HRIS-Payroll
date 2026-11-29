"use client";

import { useCallback, useEffect, useState } from "react";
import { Clock, Flag, UserCheck, UserX, Users } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { friendlyMessage } from "@/lib/error-message";
import { formatTanggal } from "@/lib/formatters";
import { teamStatusMeta, TEAM_STATUS, type TeamResponse, type TeamStatus } from "@/lib/attendance-payroll";
import { minutesText } from "@/components/app/attendance-meta";
import { ListToolbar } from "@/components/app/list-toolbar";
import { Pagination, PAGE_SIZES } from "@/components/app/pagination";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const ALL = "all";
const FILTERS: Array<{ value: string; label: string }> = [
  { value: ALL, label: "Semua status" },
  ...(Object.keys(TEAM_STATUS) as TeamStatus[]).map((k) => ({ value: k, label: TEAM_STATUS[k].label })),
  { value: "flagged", label: "Ditandai untuk ditinjau" },
];

export default function TeamTodayPage() {
  const [data, setData] = useState<TeamResponse | null>(null);
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState(ALL);
  const [department, setDepartment] = useState(ALL);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(PAGE_SIZES[0]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
    if (search) qs.set("q", search);
    if (status !== ALL) qs.set("status", status);
    if (department !== ALL) qs.set("department", department);
    try {
      setData(await apiFetch<TeamResponse>(`/api/admin/attendance/team-today?${qs}`));
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal memuat kehadiran tim"));
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, search, status, department]);

  useEffect(() => {
    void load();
  }, [load]);

  const c = data?.counts ?? {};
  const present = (c.on_time ?? 0) + (c.late ?? 0) + (c.done ?? 0);
  const dirty = status !== ALL || department !== ALL;
  const reset = () => {
    setStatus(ALL);
    setDepartment(ALL);
    setSearch("");
    setPage(1);
  };
  const isCompany = data?.scope === "company";

  return (
    <div className="w-full space-y-4">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Tim hari ini</h2>
        <p className="text-sm text-muted-foreground">
          {data ? `${formatTanggal(data.date)}${data.is_workday ? "" : " (bukan hari kerja)"}` : "Memuat..."}
          {data && (isCompany ? " - seluruh karyawan perusahaan" : " - anggota tim Anda")}
        </p>
      </div>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-5">
        <StatTile label="Anggota" value={String(c.total ?? 0)} icon={Users} />
        <StatTile label="Sudah hadir" value={String(present)} icon={UserCheck} tone="success" />
        <StatTile label="Terlambat hari ini" value={String(c.late_today ?? 0)} icon={Clock} tone="warning" />
        <StatTile label="Belum absen" value={String(c.not_yet ?? 0)} icon={UserX} />
        <StatTile label="Ditandai" value={String(c.flagged ?? 0)} icon={Flag} hint={`Cuti ${c.leave ?? 0}`} />
      </div>

      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <ListToolbar
          search={search}
          onSearch={(v) => { setSearch(v); setPage(1); }}
          dirty={dirty}
          onReset={reset}
          summary={data ? `${data.total} karyawan sesuai filter` : undefined}
        >
          <Select value={status} onValueChange={(v) => { setStatus(v); setPage(1); }}>
            <SelectTrigger aria-label="Filter status" className="h-9 w-56 bg-card text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>{FILTERS.map((f) => <SelectItem key={f.value} value={f.value}>{f.label}</SelectItem>)}</SelectContent>
          </Select>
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

        <div className="hidden md:block">
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Karyawan</TableHead>
                <TableHead>Departemen</TableHead>
                <TableHead>Masuk</TableHead>
                <TableHead>Pulang</TableHead>
                <TableHead>Terlambat</TableHead>
                <TableHead>Status</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data?.items.map((r) => {
                const st = teamStatusMeta(r.status);
                return (
                  <TableRow key={r.employee_id}>
                    <TableCell><span className="font-medium text-foreground">{r.name}</span><span className="ml-2 text-sm text-muted-foreground">{r.employee_id}</span></TableCell>
                    <TableCell>{r.department || "-"}</TableCell>
                    <TableCell className="tabular-nums">{r.clock_in || "-"}</TableCell>
                    <TableCell className="tabular-nums">{r.clock_out || "-"}</TableCell>
                    <TableCell>{minutesText(r.late_minutes)}</TableCell>
                    <TableCell className="space-x-2">
                      <Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge>
                      {r.flagged && <Badge variant="outline" className="text-sm font-medium border-warning/30 bg-warning/10 text-warning">Ditandai</Badge>}
                    </TableCell>
                  </TableRow>
                );
              })}
              {!loading && data && data.items.length === 0 && (
                <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada karyawan yang sesuai.</TableCell></TableRow>
              )}
            </TableBody>
          </Table>
        </div>

        <ul className="divide-y divide-border md:hidden">
          {data?.items.map((r) => {
            const st = teamStatusMeta(r.status);
            return (
              <li key={r.employee_id} className="space-y-2 px-4 py-3">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <p className="font-medium text-foreground">{r.name}</p>
                    <p className="text-sm text-muted-foreground">{r.employee_id}{r.department ? ` - ${r.department}` : ""}</p>
                  </div>
                  <Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge>
                </div>
                <p className="text-sm text-muted-foreground tabular-nums">
                  Masuk {r.clock_in || "-"} - Pulang {r.clock_out || "-"}
                  {r.late_minutes > 0 && ` - Terlambat ${minutesText(r.late_minutes)}`}
                  {r.flagged && " - Ditandai"}
                </p>
              </li>
            );
          })}
          {!loading && data && data.items.length === 0 && <li className="px-4 py-10 text-center text-sm text-muted-foreground">Tidak ada karyawan yang sesuai.</li>}
        </ul>

        <Pagination page={page} pageSize={pageSize} total={data?.total ?? 0} onPage={setPage} onPageSize={(n) => { setPageSize(n); setPage(1); }} />
      </div>
    </div>
  );
}
