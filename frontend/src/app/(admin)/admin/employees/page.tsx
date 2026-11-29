"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Search } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { formatTanggal } from "@/lib/formatters";
import { employmentLabel } from "@/lib/employment";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Person {
  employee_external_id: string;
  name: string;
  job_title: string;
  department: string;
  employment_status: string;
  join_date: string;
  work_email: string;
  is_active: boolean;
}

interface PeopleResponse {
  items: Person[];
  total: number;
  page: number;
  page_size: number;
  departments: string[];
  statuses: string[];
}

const ALL = "all";

export default function EmployeesPage() {
  const router = useRouter();
  const [data, setData] = useState<PeopleResponse | null>(null);
  const [term, setTerm] = useState("");
  const [query, setQuery] = useState("");
  const [department, setDepartment] = useState(ALL);
  const [status, setStatus] = useState(ALL);
  const [active, setActive] = useState("true");
  const [page, setPage] = useState(1);

  useEffect(() => {
    const t = setTimeout(() => {
      setQuery(term);
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [term]);

  const load = useCallback(async () => {
    const params = new URLSearchParams({ page: String(page) });
    if (query) params.set("q", query);
    if (department !== ALL) params.set("department", department);
    if (status !== ALL) params.set("status", status);
    if (active !== ALL) params.set("active", active);
    try {
      setData(await apiFetch<PeopleResponse>(`/api/admin/people?${params}`));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat karyawan");
    }
  }, [page, query, department, status, active]);

  useEffect(() => {
    load();
  }, [load]);

  const total = data?.total ?? 0;
  const pageSize = data?.page_size ?? 25;
  const lastPage = Math.max(1, Math.ceil(total / pageSize));
  const reset = (setter: (v: string) => void) => (v: string) => {
    setter(v);
    setPage(1);
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Karyawan</h2>
        {can(getAuthUser(), P.employeesManage) && (
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/admin/employees/new">Tambah karyawan</Link>
          </Button>
        )}
      </div>

      <div className="rounded-xl border border-border bg-card">
        <div className="flex flex-wrap items-center gap-2 px-5 py-4 border-b border-border">
          <div className="relative w-full sm:w-72">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 size-4 text-muted-foreground" />
            <Input aria-label="Cari karyawan" placeholder="Cari nama atau ID karyawan" value={term} onChange={(e) => setTerm(e.target.value)} className="pl-9 bg-card" />
          </div>
          <Select value={department} onValueChange={reset(setDepartment)}>
            <SelectTrigger aria-label="Filter departemen" className="w-44 bg-card"><SelectValue placeholder="Departemen" /></SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>Semua departemen</SelectItem>
              {data?.departments.map((d) => <SelectItem key={d} value={d}>{d}</SelectItem>)}
            </SelectContent>
          </Select>
          <Select value={status} onValueChange={reset(setStatus)}>
            <SelectTrigger aria-label="Filter status kerja" className="w-44 bg-card"><SelectValue placeholder="Status kerja" /></SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>Semua status kerja</SelectItem>
              {data?.statuses.map((s) => <SelectItem key={s} value={s}>{employmentLabel(s)}</SelectItem>)}
            </SelectContent>
          </Select>
          <Select value={active} onValueChange={reset(setActive)}>
            <SelectTrigger aria-label="Filter keaktifan" className="w-36 bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="true">Aktif</SelectItem>
              <SelectItem value="false">Nonaktif</SelectItem>
              <SelectItem value={ALL}>Semua</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="px-4 text-sm font-medium text-muted-foreground">Karyawan</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Jabatan</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Departemen</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Status kerja</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Tanggal masuk</TableHead>
              <TableHead className="px-4 text-sm font-medium text-muted-foreground">Keaktifan</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.items.map((p) => (
              <TableRow
                key={p.employee_external_id}
                tabIndex={0}
                onClick={() => router.push(`/admin/employees/${p.employee_external_id}`)}
                onKeyDown={(e) => e.key === "Enter" && router.push(`/admin/employees/${p.employee_external_id}`)}
                className="cursor-pointer hover:bg-accent focus-visible:outline-none focus-visible:bg-accent"
              >
                <TableCell className="px-4">
                  <p className="text-sm font-medium text-foreground">{p.name}</p>
                  <p className="text-sm text-muted-foreground">{p.employee_external_id} · {p.work_email || "-"}</p>
                </TableCell>
                <TableCell className="text-sm text-muted-foreground">{p.job_title || "-"}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{p.department || "-"}</TableCell>
                <TableCell><Badge variant="outline" className="text-sm font-medium">{employmentLabel(p.employment_status)}</Badge></TableCell>
                <TableCell className="text-sm text-muted-foreground">{formatTanggal(p.join_date)}</TableCell>
                <TableCell className="px-4">
                  <Badge variant="outline" className={`text-sm font-medium ${p.is_active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground border-border"}`}>
                    {p.is_active ? "Aktif" : "Nonaktif"}
                  </Badge>
                </TableCell>
              </TableRow>
            ))}
            {data && data.items.length === 0 && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada karyawan yang cocok dengan filter.</TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>

        <div className="flex items-center justify-between px-5 py-3 border-t border-border text-sm text-muted-foreground">
          <span>{total} karyawan · halaman {page} dari {lastPage}</span>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)} className="h-8 text-sm bg-card">Sebelumnya</Button>
            <Button variant="outline" size="sm" disabled={page >= lastPage} onClick={() => setPage((p) => p + 1)} className="h-8 text-sm bg-card">Berikutnya</Button>
          </div>
        </div>
      </div>
    </div>
  );
}
