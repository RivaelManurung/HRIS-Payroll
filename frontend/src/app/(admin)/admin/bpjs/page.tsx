"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadCsv } from "@/lib/download";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { STATUS_LABEL } from "@/components/app/payroll-steps";
import { PeriodSelect, usePeriods } from "@/components/app/period-select";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

import { Download } from "lucide-react";

interface Row {
  item_id: string;
  employee_id: string;
  name: string;
  wage_base: number;
  jht_employee: number;
  jht_employer: number;
  jp_employee: number;
  jp_employer: number;
  jkm_employer: number;
  jkk_employer: number;
  kesehatan_employee: number;
  kesehatan_employer: number;
  total_employee: number;
  total_employer: number;
}

interface Report {
  period: { id: string; name: string; status: string };
  items: Row[];
  totals: Record<string, number>;
  total_employee: number;
  total_employer: number;
  final: boolean;
}

const PROGRAMS: Array<[label: string, employee: string, employer: string]> = [
  ["JHT", "jht_employee", "jht_employer"],
  ["JP", "jp_employee", "jp_employer"],
  ["JKM", "", "jkm_employer"],
  ["JKK", "", "jkk_employer"],
  ["Kesehatan", "kesehatan_employee", "kesehatan_employer"],
];

export default function BpjsPage() {
  const router = useRouter();
  const canExport = can(getAuthUser(), P.bpjsExport);
  const periods = usePeriods();
  const [periodId, setPeriodId] = useState("");
  const [data, setData] = useState<Report | null>(null);

  useEffect(() => {
    if (!periodId && periods[0]) setPeriodId(periods[0].id);
  }, [periods, periodId]);

  useEffect(() => {
    if (!periodId) return;
    apiFetch<Report>(`/api/admin/bpjs?period=${periodId}`).then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat laporan"));
  }, [periodId]);

  const exportCsv = () =>
    downloadCsv(`/api/admin/bpjs/export?period=${periodId}`, `bpjs_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.csv`).catch((e) =>
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh"));

  const exportSipp = () =>
    downloadCsv(`/api/admin/bpjs/export-sipp?period_id=${periodId}`, `SIPP_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.csv`).catch((e) =>
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh file SIPP"));

  const exportEdabu = () =>
    downloadCsv(`/api/admin/bpjs/export-edabu?period_id=${periodId}`, `eDabu_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.csv`).catch((e) =>
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh file e-Dabu"));

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">BPJS</h2>
        <div className="flex flex-wrap items-center gap-2">
          <PeriodSelect periods={periods} value={periodId} onChange={setPeriodId} />
          {canExport && (
            <>
              <Button variant="outline" size="sm" disabled={!data} onClick={exportCsv} className="h-9 text-sm bg-card">Unduh CSV</Button>
              <Button variant="outline" size="sm" disabled={!data} onClick={exportSipp} className="h-9 gap-1.5 text-sm bg-card border-success/30 text-success hover:bg-success/10">
                <Download className="size-4" /> Ekspor SIPP (BPJSTK)
              </Button>
              <Button variant="outline" size="sm" disabled={!data} onClick={exportEdabu} className="h-9 gap-1.5 text-sm bg-card border-blue-300 text-blue-800 hover:bg-blue-50">
                <Download className="size-4" /> Ekspor e-Dabu (BPJS Kes)
              </Button>
            </>
          )}
        </div>
      </div>

      {data && !data.final && (
        <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-warning">
          Periode ini masih {STATUS_LABEL[data.period.status] ?? data.period.status}. Angka bisa berubah sampai periode dikunci.
        </p>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatTile label="Karyawan" value={String(data?.items.length ?? 0)} />
        <StatTile label="Ditanggung karyawan" value={formatRupiah(data?.total_employee)} />
        <StatTile label="Ditanggung perusahaan" value={formatRupiah(data?.total_employer)} accent="amber" />
      </div>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Program</TableHead>
              <TableHead className="text-right">Karyawan</TableHead>
              <TableHead className="text-right">Perusahaan</TableHead>
              <TableHead className="text-right">Total setoran</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {PROGRAMS.map(([label, emp, empr]) => {
              const e = emp ? data?.totals[emp] ?? 0 : 0;
              const r = data?.totals[empr] ?? 0;
              return (
                <TableRow key={label}>
                  <TableCell className="font-medium text-foreground">{label}</TableCell>
                  <TableCell className="text-right">{formatRupiah(e)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(e + r)}</TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </div>

      <div className="rounded-xl border border-border bg-card overflow-x-auto">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead className="text-right">Upah dasar</TableHead>
              <TableHead className="text-right">JHT</TableHead>
              <TableHead className="text-right">JP</TableHead>
              <TableHead className="text-right">Kesehatan</TableHead>
              <TableHead className="text-right">Total karyawan</TableHead>
              <TableHead className="text-right">Total perusahaan</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.items.map((r) => {
              const go = () => router.push(`/admin/payroll/${data.period.id}/${r.item_id}`);
              return (
                <TableRow key={r.item_id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell>
                    <span className="font-medium text-foreground">{r.name}</span>
                    <span className="ml-2 text-sm text-muted-foreground">{r.employee_id}</span>
                  </TableCell>
                  <TableCell className="text-right">{formatRupiah(r.wage_base)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.jht_employee)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.jp_employee)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.kesehatan_employee)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.total_employee)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.total_employer)}</TableCell>
                </TableRow>
              );
            })}
            {data && data.items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">Periode ini belum dihitung.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
