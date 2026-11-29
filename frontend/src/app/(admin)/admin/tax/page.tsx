"use client";

import { Suspense, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadCsv, downloadFile } from "@/lib/download";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { Download, Eye, FileText } from "lucide-react";
import { UrlTabs } from "@/components/app/url-tabs";
import { PdfPreviewDialog } from "@/components/app/pdf-preview-dialog";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { STATUS_LABEL } from "@/components/app/payroll-steps";
import { ListToolbar } from "@/components/app/list-toolbar";
import { Pagination } from "@/components/app/pagination";
import { useClientList } from "@/lib/use-client-list";
import { PeriodSelect, usePeriods } from "@/components/app/period-select";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Row {
  item_id: string;
  employee_id: string;
  name: string;
  npwp: string;
  has_npwp: boolean;
  ptkp_status: string;
  method: string;
  ter_category: string;
  ter_rate: number;
  gross_income: number;
  tax_amount: number;
}

interface Monthly {
  period: { id: string; name: string; status: string };
  items: Row[];
  total_gross: number;
  total_tax: number;
  final: boolean;
}

interface AnnualRow {
  employee_id: string;
  name: string;
  tax_by_month: number[];
  gross_total: number;
  tax_total: number;
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];

function MonthlyTab() {
  const router = useRouter();
  const canExport = can(getAuthUser(), P.taxExport);
  const periods = usePeriods();
  const [periodId, setPeriodId] = useState("");
  const [data, setData] = useState<Monthly | null>(null);

  useEffect(() => {
    if (!periodId && periods[0]) setPeriodId(periods[0].id);
  }, [periods, periodId]);

  useEffect(() => {
    if (!periodId) return;
    apiFetch<Monthly>(`/api/admin/tax/pph21?period=${periodId}`).then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat laporan"));
  }, [periodId]);

  const [kind, setKind] = useState("all");
  const sorters = useMemo(() => ({
    name: (a: Monthly["items"][number], b: Monthly["items"][number]) => a.name.localeCompare(b.name),
    tax_desc: (a: Monthly["items"][number], b: Monthly["items"][number]) => b.tax_amount - a.tax_amount,
    gross_desc: (a: Monthly["items"][number], b: Monthly["items"][number]) => b.gross_income - a.gross_income,
  }), []);
  const list = useClientList(data?.items ?? [], {
    searchText: (r) => `${r.name} ${r.employee_id} ${r.npwp} ${r.ptkp_status}`,
    sorters, defaultSort: "name",
  });
  useEffect(() => {
    list.setFilter(kind === "all" ? null : kind === "no_npwp" ? (r) => !r.has_npwp : (r) => r.method === kind);
    // setFilter is stable; the filter value is what should retrigger it
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind]);

  const exportCsv = () =>
    downloadCsv(`/api/admin/tax/pph21/export?period=${periodId}`, `pph21_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.csv`).catch((e) =>
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh"));

  const exportEbupot = () =>
    downloadCsv(`/api/admin/tax/ebupot?period_id=${periodId}`, `ebupot_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.csv`).catch((e) =>
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh e-Bupot CSV"));

  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewPdfUrl, setPreviewPdfUrl] = useState<string | null>(null);
  const [previewTitle, setPreviewTitle] = useState("Bukti Potong BPA1");
  const [previewFilename, setPreviewFilename] = useState("BPA1.pdf");

  const previewBpa1 = async (empId?: string, empName?: string) => {
    const url = empId ? `/api/admin/tax/bpa1?period_id=${periodId}&employee_id=${empId}` : `/api/admin/tax/bpa1?period_id=${periodId}`;
    const fname = empId ? `BPA1_${empId}_${periodId}.pdf` : `BPA1_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.pdf`;
    try {
      const blob = await apiFetch<Blob>(url);
      const blobUrl = URL.createObjectURL(blob);
      setPreviewPdfUrl(blobUrl);
      setPreviewFilename(fname);
      setPreviewTitle(empName ? `Bukti Potong BPA1 - ${empName}` : `Bukti Potong BPA1 - Periode ${data?.period.name ?? ""}`);
      setPreviewOpen(true);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat pratinjau BPA1");
    }
  };

  const exportBpa1 = (empId?: string) => {
    const url = empId ? `/api/admin/tax/bpa1?period_id=${periodId}&employee_id=${empId}` : `/api/admin/tax/bpa1?period_id=${periodId}`;
    const fname = empId ? `BPA1_${empId}_${periodId}.pdf` : `BPA1_${data?.period.name.replace(/\s+/g, "_") ?? periodId}.pdf`;
    downloadFile(url, fname).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh Bukti Potong BPA1"));
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <PeriodSelect periods={periods} value={periodId} onChange={setPeriodId} />
        {canExport && (
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" disabled={!data} onClick={exportCsv} className="h-9 text-sm bg-card">Unduh CSV</Button>
            <Button variant="outline" size="sm" disabled={!data} onClick={exportEbupot} className="h-9 gap-1.5 text-sm bg-card border-warning/30 text-warning hover:bg-accent">
              <Download className="size-4" /> Ekspor e-Bupot (CSV)
            </Button>
            <Button variant="outline" size="sm" disabled={!data} onClick={() => previewBpa1()} className="h-9 gap-1.5 text-sm bg-card border-blue-300 text-blue-800 hover:bg-blue-50">
              <Eye className="size-4" /> Pratinjau BPA1 (PDF)
            </Button>
          </div>
        )}
      </div>
      {data && !data.final && (
        <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-warning">
          Periode ini masih {STATUS_LABEL[data.period.status] ?? data.period.status}. Angka bisa berubah sampai periode dikunci.
        </p>
      )}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatTile label="Karyawan" value={String(data?.items.length ?? 0)} />
        <StatTile label="Penghasilan bruto" value={formatRupiah(data?.total_gross)} />
        <StatTile label="Total PPh 21 dipotong" value={formatRupiah(data?.total_tax)} accent="amber" />
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <ListToolbar
          search={list.search}
          onSearch={list.setSearch}
          placeholder="Cari nama, ID, NPWP, atau PTKP"
          dirty={list.dirty || kind !== "all"}
          onReset={() => { list.reset(); setKind("all"); }}
          summary={data ? `${list.total} dari ${data.items.length} karyawan` : undefined}
        >
          <Select value={kind} onValueChange={setKind}>
            <SelectTrigger aria-label="Metode" className="h-9 w-48 bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Semua metode</SelectItem>
              <SelectItem value="TER">TER</SelectItem>
              <SelectItem value="DECEMBER_RECONCILIATION">Rekonsiliasi Desember</SelectItem>
              <SelectItem value="no_npwp">Tanpa NPWP</SelectItem>
            </SelectContent>
          </Select>
          <Select value={list.sort} onValueChange={list.setSort}>
            <SelectTrigger aria-label="Urutkan" className="h-9 w-48 bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="name">Nama A-Z</SelectItem>
              <SelectItem value="tax_desc">PPh 21 terbesar</SelectItem>
              <SelectItem value="gross_desc">Bruto terbesar</SelectItem>
            </SelectContent>
          </Select>
        </ListToolbar>
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>NPWP</TableHead>
              <TableHead>PTKP</TableHead>
              <TableHead>Metode</TableHead>
              <TableHead className="text-right">Bruto</TableHead>
              <TableHead className="text-right">PPh 21</TableHead>
              <TableHead className="text-center w-28">Bukti Potong</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.rows.map((r) => {
              const go = () => router.push(`/admin/payroll/${data?.period.id}/${r.item_id}`);
              return (
                <TableRow key={r.item_id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell>
                    <span className="font-medium text-foreground">{r.name}</span>
                    <span className="ml-2 text-sm text-muted-foreground">{r.employee_id}</span>
                  </TableCell>
                  <TableCell>{r.has_npwp ? r.npwp : <Badge variant="outline" className="text-sm font-medium bg-warning/10 text-warning border-warning/30">Tanpa NPWP</Badge>}</TableCell>
                  <TableCell>{r.ptkp_status}</TableCell>
                  <TableCell>{r.method === "TER" ? `TER ${r.ter_category} ${r.ter_rate}%` : "Rekonsiliasi Desember"}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.gross_income)}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.tax_amount)}</TableCell>
                  <TableCell className="text-center" onClick={(e) => e.stopPropagation()}>
                    <div className="flex items-center justify-center gap-1">
                      <Button variant="ghost" size="sm" className="h-7 px-1.5 text-xs text-blue-600 hover:text-blue-800 hover:bg-blue-50" onClick={() => previewBpa1(r.employee_id, r.name)}>
                        <Eye className="size-3.5 mr-1" /> Pratinjau
                      </Button>
                      <Button variant="ghost" size="sm" className="h-7 px-1.5 text-xs text-muted-foreground hover:text-foreground" onClick={() => exportBpa1(r.employee_id)}>
                        <Download className="size-3.5" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              );
            })}
            {data && list.total === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">{data.items.length === 0 ? "Periode ini belum dihitung." : "Tidak ada karyawan yang cocok dengan filter."}</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
        <Pagination page={list.page} pageSize={list.pageSize} total={list.total} onPage={list.setPage} onPageSize={list.setPageSize} />
      </div>

      <PdfPreviewDialog
        open={previewOpen}
        onOpenChange={setPreviewOpen}
        title={previewTitle}
        pdfUrl={previewPdfUrl}
        filename={previewFilename}
        subtitle="Bukti Pemotongan Pajak Penghasilan Pasal 21 (BPA1) Resmi"
      />
    </div>
  );
}

function AnnualTab() {
  const thisYear = new Date().getFullYear();
  const [year, setYear] = useState(String(thisYear));
  const [data, setData] = useState<{ items: AnnualRow[]; total_gross: number; total_tax: number } | null>(null);
  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewPdfUrl, setPreviewPdfUrl] = useState<string | null>(null);
  const [previewTitle, setPreviewTitle] = useState("Formulir 1721-A1");
  const [previewFilename, setPreviewFilename] = useState("1721-A1.pdf");

  useEffect(() => {
    apiFetch<{ items: AnnualRow[]; total_gross: number; total_tax: number }>(`/api/admin/tax/annual?year=${year}`).then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat rekap"));
  }, [year]);

  const preview1721A1 = async (empId?: string, empName?: string) => {
    const url = empId ? `/api/admin/tax/1721-a1?year=${year}&employee_id=${empId}` : `/api/admin/tax/1721-a1?year=${year}`;
    const fname = empId ? `1721_A1_${empId}_${year}.pdf` : `1721_A1_Semua_${year}.pdf`;
    try {
      const blob = await apiFetch<Blob>(url);
      const blobUrl = URL.createObjectURL(blob);
      setPreviewPdfUrl(blobUrl);
      setPreviewFilename(fname);
      setPreviewTitle(empName ? `Formulir 1721-A1 - ${empName}` : `Formulir 1721-A1 - Tahun ${year}`);
      setPreviewOpen(true);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat pratinjau 1721-A1");
    }
  };

  const export1721A1 = (empId?: string) => {
    const url = empId ? `/api/admin/tax/1721-a1?year=${year}&employee_id=${empId}` : `/api/admin/tax/1721-a1?year=${year}`;
    const fname = empId ? `1721_A1_${empId}_${year}.pdf` : `1721_A1_Semua_${year}.pdf`;
    downloadFile(url, fname).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh Bukti Potong 1721-A1"));
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Select value={year} onValueChange={setYear}>
          <SelectTrigger aria-label="Tahun pajak" className="h-9 w-32 bg-card text-sm"><SelectValue /></SelectTrigger>
          <SelectContent>{[thisYear + 1, thisYear, thisYear - 1, thisYear - 2].map((y) => <SelectItem key={y} value={String(y)} className="text-sm">{y}</SelectItem>)}</SelectContent>
        </Select>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => preview1721A1()} className="h-9 gap-1.5 text-sm bg-card border-blue-300 text-blue-800 hover:bg-blue-50">
            <Eye className="size-4" /> Pratinjau 1721-A1 Tahunan (PDF)
          </Button>
          <Button variant="outline" size="sm" onClick={() => export1721A1()} className="h-9 gap-1.5 text-sm bg-card">
            <Download className="size-4" /> Unduh PDF
          </Button>
        </div>
      </div>
      <p className="text-sm text-muted-foreground">Hanya periode yang sudah dikunci atau dibayar yang dihitung.</p>
      <div className="rounded-xl border border-border bg-card overflow-x-auto">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              {MONTHS.map((m) => <TableHead key={m} className="text-right">{m}</TableHead>)}
              <TableHead className="text-right">Total PPh</TableHead>
              <TableHead className="text-right">Total bruto</TableHead>
              <TableHead className="text-center w-36">1721-A1</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.items.map((r) => (
              <TableRow key={r.employee_id}>
                <TableCell className="font-medium text-foreground whitespace-nowrap">{r.name}</TableCell>
                {r.tax_by_month.map((v, i) => <TableCell key={i} className="text-right text-muted-foreground">{v ? v.toLocaleString("id-ID") : "-"}</TableCell>)}
                <TableCell className="text-right font-medium text-foreground">{formatRupiah(r.tax_total)}</TableCell>
                <TableCell className="text-right">{formatRupiah(r.gross_total)}</TableCell>
                <TableCell className="text-center">
                  <div className="flex items-center justify-center gap-1">
                    <Button variant="ghost" size="sm" className="h-7 px-1.5 text-xs text-blue-600 hover:text-blue-800 hover:bg-blue-50" onClick={() => preview1721A1(r.employee_id, r.name)}>
                      <Eye className="size-3.5 mr-1" /> Pratinjau
                    </Button>
                    <Button variant="ghost" size="sm" className="h-7 px-1.5 text-xs text-muted-foreground hover:text-foreground" onClick={() => export1721A1(r.employee_id)}>
                      <Download className="size-3.5" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
            {data && data.items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={16} className="py-12 text-center text-sm text-muted-foreground">Belum ada periode final di tahun {year}.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <PdfPreviewDialog
        open={previewOpen}
        onOpenChange={setPreviewOpen}
        title={previewTitle}
        pdfUrl={previewPdfUrl}
        filename={previewFilename}
        subtitle="Formulir 1721-A1 Bukti Pemotongan Pajak Penghasilan Pasal 21 Tahunan"
      />
    </div>
  );
}

function TaxContent() {
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Pajak PPh 21</h2>
      <UrlTabs values={["monthly", "annual"]}>
        <TabsList>
          <TabsTrigger value="monthly">Bulanan</TabsTrigger>
          <TabsTrigger value="annual">Rekap tahunan</TabsTrigger>
        </TabsList>
        <TabsContent value="monthly" className="mt-4"><MonthlyTab /></TabsContent>
        <TabsContent value="annual" className="mt-4"><AnnualTab /></TabsContent>
      </UrlTabs>
    </div>
  );
}

export default function TaxPage() {
  return (
    <Suspense fallback={null}>
      <TaxContent />
    </Suspense>
  );
}
