"use client";

import { Suspense, useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { format } from "date-fns";
import { Calendar, Clock, Download, Eye, FileText, Filter, Plus, SlidersHorizontal, Table as TableIcon, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadCsv, downloadPost } from "@/lib/download";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { PeriodSelect, usePeriods } from "@/components/app/period-select";
import { UrlTabs } from "@/components/app/url-tabs";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { PdfPreviewDialog } from "@/components/app/pdf-preview-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface ReportTable {
  title: string;
  columns: string[];
  numeric: boolean[];
  rows: string[][];
}

const REPORTS: Array<{ key: string; label: string; filter: "none" | "year" | "month" | "period"; money?: number[]; needs?: string }> = [
  { key: "headcount", label: "Headcount", filter: "none" },
  { key: "turnover", label: "Masuk & keluar", filter: "year" },
  { key: "payroll-cost", label: "Biaya tenaga kerja", filter: "period", money: [2, 3, 4, 5], needs: P.payrollView },
  { key: "leave", label: "Pemakaian cuti", filter: "year" },
  { key: "contracts", label: "Kontrak berakhir", filter: "none" },
  { key: "attendance", label: "Kehadiran", filter: "month" },
];

function StandardReportsTab() {
  const router = useRouter();
  const params = useSearchParams();
  const user = getAuthUser();
  const visible = REPORTS.filter((r) => !r.needs || can(user, r.needs));
  const key = visible.find((r) => r.key === params.get("r"))?.key ?? visible[0]?.key ?? "headcount";
  const def = REPORTS.find((r) => r.key === key)!;
  const canExport = can(user, P.reportsExport);

  const [year, setYear] = useState(String(new Date().getFullYear()));
  const [month, setMonth] = useState(format(new Date(), "yyyy-MM"));
  const periods = usePeriods();
  const [periodId, setPeriodId] = useState("");
  const [data, setData] = useState<ReportTable | null>(null);

  useEffect(() => {
    if (!periodId && periods[0]) setPeriodId(periods[0].id);
  }, [periods, periodId]);

  const query = def.filter === "year" ? `year=${year}` : def.filter === "month" ? `month=${month}` : def.filter === "period" ? `period=${periodId}` : "";
  const ready = def.filter !== "period" || Boolean(periodId);

  useEffect(() => {
    if (!ready) return;
    setData(null);
    apiFetch<ReportTable>(`/api/admin/reports/${key}?${query}`).then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat laporan"));
  }, [key, query, ready]);

  const cell = (rowIdx: number, colIdx: number, value: string) => (def.money?.includes(colIdx) ? formatRupiah(Number(value)) : value);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <Select value={key} onValueChange={(v) => router.replace(`/admin/reports?tab=standard&r=${v}`)}>
            <SelectTrigger aria-label="Jenis laporan" className="h-9 w-52 bg-card text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>{visible.map((r) => <SelectItem key={r.key} value={r.key}>{r.label}</SelectItem>)}</SelectContent>
          </Select>
          {def.filter === "year" && <Input aria-label="Tahun" inputMode="numeric" value={year} onChange={(e) => setYear(e.target.value.replace(/\D/g, "").slice(0, 4))} className="h-9 w-24 bg-card text-sm" />}
          {def.filter === "month" && <Input aria-label="Bulan" value={month} onChange={(e) => setMonth(e.target.value)} placeholder="YYYY-MM" className="h-9 w-28 bg-card text-sm" />}
          {def.filter === "period" && <PeriodSelect periods={periods} value={periodId} onChange={setPeriodId} />}
        </div>
        {canExport && (
          <div className="flex items-center gap-2">
            {(["xlsx", "csv"] as const).map((fmt) => (
              <Button key={fmt} variant="outline" size="sm" disabled={!ready} className="h-9 gap-1.5 text-sm bg-card"
                onClick={() => downloadCsv(`/api/admin/reports/${key}?format=${fmt}&${query}`, `laporan-${key}.${fmt}`).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengekspor"))}>
                <Download className="size-4" /> {fmt === "xlsx" ? "Unduh Excel" : "Ekspor CSV"}
              </Button>
            ))}
          </div>
        )}
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        {data && <div className="px-4 py-3 border-b border-border text-sm font-medium text-foreground">{data.title}</div>}
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              {(data?.columns ?? []).map((c, i) => <TableHead key={c} className={data?.numeric[i] ? "text-right" : ""}>{c}</TableHead>)}
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.rows.map((row, ri) => (
              <TableRow key={ri}>
                {row.map((v, ci) => <TableCell key={ci} className={data.numeric[ci] ? "text-right" : ""}>{cell(ri, ci, v)}</TableCell>)}
              </TableRow>
            ))}
            {data && data.rows.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={data.columns.length} className="py-12 text-center text-sm text-muted-foreground">Tidak ada data untuk filter ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

const DATASETS = {
  employees: {
    label: "Data Master Karyawan",
    columns: [
      { key: "employee_id", label: "ID Karyawan" },
      { key: "name", label: "Nama Lengkap" },
      { key: "job_title", label: "Jabatan" },
      { key: "department", label: "Departemen" },
      { key: "employment_status", label: "Status Kerja" },
      { key: "join_date", label: "Tanggal Masuk" },
      { key: "ptkp_status", label: "Status PTKP" },
      { key: "npwp", label: "NPWP" },
      { key: "bank_name", label: "Nama Bank" },
      { key: "bank_account_no", label: "Nomor Rekening" },
      { key: "bpjs_tk", label: "No. BPJS Ketenagakerjaan" },
      { key: "bpjs_kes", label: "No. BPJS Kesehatan" },
    ],
  },
  payroll: {
    label: "Riwayat Payroll",
    columns: [
      { key: "employee_id", label: "ID Karyawan" },
      { key: "name", label: "Nama Lengkap" },
      { key: "job_title", label: "Jabatan" },
      { key: "department", label: "Departemen" },
      { key: "base_salary", label: "Gaji Pokok" },
      { key: "gross_income", label: "Penghasilan Bruto" },
      { key: "pph21", label: "PPh 21 Terpotong" },
      { key: "bpjs_employee", label: "BPJS Karyawan" },
      { key: "net_income", label: "Gaji Bersih (Take Home Pay)" },
    ],
  },
  attendance: {
    label: "Kehadiran & Absensi",
    columns: [
      { key: "employee_id", label: "ID Karyawan" },
      { key: "name", label: "Nama Lengkap" },
      { key: "date", label: "Tanggal Kerja" },
      { key: "clock_in", label: "Jam Masuk" },
      { key: "clock_out", label: "Jam Pulang" },
      { key: "late_minutes", label: "Keterlambatan (Menit)" },
    ],
  },
  leave: {
    label: "Rekapitulasi Cuti",
    columns: [
      { key: "employee_id", label: "ID Karyawan" },
      { key: "name", label: "Nama Lengkap" },
      { key: "leave_type", label: "Jenis Cuti" },
      { key: "start_date", label: "Tanggal Mulai" },
      { key: "end_date", label: "Tanggal Selesai" },
      { key: "total_days", label: "Jumlah Hari" },
      { key: "status", label: "Status Pengajuan" },
    ],
  },
};

function CustomReportBuilderTab() {
  const [dataset, setDataset] = useState<keyof typeof DATASETS>("employees");
  const [selectedCols, setSelectedCols] = useState<string[]>(
    DATASETS.employees.columns.slice(0, 6).map((c) => c.key)
  );
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<ReportTable | null>(null);

  const [previewModalOpen, setPreviewModalOpen] = useState(false);
  const [previewPdfUrl, setPreviewPdfUrl] = useState<string | null>(null);
  const [previewFilename, setPreviewFilename] = useState("laporan.pdf");

  const toggleCol = (key: string) => {
    setSelectedCols((prev) =>
      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]
    );
  };

  const handleDatasetChange = (val: keyof typeof DATASETS) => {
    setDataset(val);
    setSelectedCols(DATASETS[val].columns.slice(0, 6).map((c) => c.key));
    setResult(null);
  };

  const runPreview = async () => {
    if (selectedCols.length === 0) {
      toast.error("Pilih minimal 1 kolom untuk laporan");
      return;
    }
    setLoading(true);
    try {
      const data = await apiFetch<ReportTable>("/api/admin/reports/custom", {
        method: "POST",
        body: JSON.stringify({
          module: dataset,
          dataset,
          columns: selectedCols,
          format: "json",
        }),
      });
      setResult(data);
      toast.success(`Berhasil memuat ${data.rows.length} baris data`);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memproses laporan");
    } finally {
      setLoading(false);
    }
  };

  const exportReport = async (fmt: "csv" | "pdf" | "xlsx") => {
    if (selectedCols.length === 0) {
      toast.error("Pilih minimal 1 kolom untuk laporan");
      return;
    }
    const filename = `Laporan_Kustom_${dataset}_${format(new Date(), "yyyyMMdd")}.${fmt}`;
    if (fmt === "pdf") {
      try {
        const blob = await apiFetch<Blob>("/api/admin/reports/custom", {
          method: "POST",
          body: JSON.stringify({ module: dataset, dataset, columns: selectedCols, format: "pdf" }),
        });
        const url = URL.createObjectURL(blob);
        setPreviewPdfUrl(url);
        setPreviewFilename(filename);
        setPreviewModalOpen(true);
      } catch (e) {
        toast.error(e instanceof Error ? e.message : "Gagal membuat PDF laporan");
      }
      return;
    }
    downloadPost("/api/admin/reports/custom", { module: dataset, dataset, columns: selectedCols, format: fmt }, filename)
      .catch((e) => toast.error(e instanceof Error ? e.message : `Gagal mengunduh file ${fmt.toUpperCase()}`));
  };

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-border bg-card p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <SlidersHorizontal className="size-5 text-muted-foreground" />
            <h3 className="text-base font-semibold text-foreground">Pilih Dataset & Kolom Laporan</h3>
          </div>
          <div className="w-56">
            <Select value={dataset} onValueChange={(v) => handleDatasetChange(v as keyof typeof DATASETS)}>
              <SelectTrigger className="h-9 bg-card text-sm"><SelectValue /></SelectTrigger>
              <SelectContent>
                {Object.entries(DATASETS).map(([k, v]) => (
                  <SelectItem key={k} value={k}>{v.label}</SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>

        <div className="border-t border-border pt-3">
          <p className="text-xs font-medium text-muted-foreground mb-2">Pilih kolom yang akan disertakan:</p>
          <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2.5">
            {DATASETS[dataset].columns.map((c) => {
              const checked = selectedCols.includes(c.key);
              return (
                <label
                  key={c.key}
                  className={`flex items-center gap-2 px-3 py-2 rounded-lg border text-xs cursor-pointer transition-colors ${
                    checked ? "border-warning/30 bg-warning/10/50 text-foreground font-medium" : "border-border hover:bg-muted/50 text-muted-foreground"
                  }`}
                >
                  <Checkbox
                    checked={checked}
                    onCheckedChange={() => toggleCol(c.key)}
                  />
                  <span>{c.label}</span>
                </label>
              );
            })}
          </div>
        </div>

        <div className="border-t border-border pt-3 flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs text-muted-foreground">
            {selectedCols.length} kolom terpilih
          </span>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              onClick={runPreview}
              disabled={loading}
              className="h-9 gap-1.5 text-sm"
            >
              <TableIcon className="size-4" /> {loading ? "Memproses..." : "Pratinjau Tabel"}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => exportReport("pdf")}
              className="h-9 gap-1.5 text-sm bg-card border-blue-200 text-blue-800 hover:bg-blue-50"
            >
              <Eye className="size-4" /> Pratinjau PDF
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => exportReport("xlsx")}
              className="h-9 gap-1.5 text-sm bg-card border-success/30 text-success hover:bg-success/10"
            >
              <Download className="size-4" /> Unduh Excel (XLSX)
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => exportReport("csv")}
              className="h-9 gap-1.5 text-sm bg-card"
            >
              <Download className="size-4" /> Ekspor CSV
            </Button>
          </div>
        </div>
      </div>

      {result && (
        <div className="rounded-xl border border-border bg-card overflow-hidden">
          <div className="px-4 py-3 border-b border-border flex items-center justify-between">
            <span className="text-sm font-semibold text-foreground">{result.title}</span>
            <Badge variant="outline" className="text-xs bg-muted/50">
              {result.rows.length} baris
            </Badge>
          </div>
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  {result.columns.map((c, i) => (
                    <TableHead key={c} className={result.numeric[i] ? "text-right" : ""}>{c}</TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {result.rows.map((row, ri) => (
                  <TableRow key={ri}>
                    {row.map((v, ci) => (
                      <TableCell key={ci} className={result.numeric[ci] ? "text-right" : ""}>
                        {result.numeric[ci] && Number(v) > 1000 ? formatRupiah(Number(v)) : v}
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
                {result.rows.length === 0 && (
                  <TableRow className="hover:bg-transparent">
                    <TableCell colSpan={result.columns.length} className="py-12 text-center text-sm text-muted-foreground">
                      Tidak ada data yang ditemukan.
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>
        </div>
      )}

      <PdfPreviewDialog
        open={previewModalOpen}
        onOpenChange={setPreviewModalOpen}
        title={`Laporan Kustom: ${DATASETS[dataset].label}`}
        pdfUrl={previewPdfUrl}
        filename={previewFilename}
        subtitle="Format tabel siap cetak dengan logo dan ringkasan"
      />
    </div>
  );
}

interface ScheduledReport {
  id: string;
  name: string;
  dataset: string;
  columns: string[];
  format: string;
  frequency: string;
  day_of_month: number;
  recipients: string;
  is_active: boolean;
  last_run_at: string;
  created_at: string;
}

function ScheduledReportsTab() {
  const [schedules, setSchedules] = useState<ScheduledReport[]>([]);
  const [open, setOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<ScheduledReport | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // Form states
  const [name, setName] = useState("");
  const [dataset, setDataset] = useState("payroll");
  const [fmt, setFmt] = useState("xlsx");
  const [frequency, setFrequency] = useState("monthly");
  const [dayOfMonth, setDayOfMonth] = useState("1");
  const [recipients, setRecipients] = useState("");

  const load = () => {
    apiFetch<ScheduledReport[]>("/api/admin/reports/scheduled")
      .then((data) => setSchedules(data || []))
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat jadwal laporan"));
  };

  useEffect(() => {
    load();
  }, []);

  const createSchedule = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return void toast.error("Nama jadwal laporan wajib diisi");
    setSubmitting(true);
    try {
      await apiFetch("/api/admin/reports/scheduled", {
        method: "POST",
        body: JSON.stringify({
          name: name.trim(),
          dataset,
          columns: DATASETS[dataset as keyof typeof DATASETS]?.columns.map((c) => c.key) || [],
          format: fmt,
          frequency,
          day_of_month: Number(dayOfMonth) || 1,
          recipients: recipients.trim(),
        }),
      });
      toast.success("Jadwal disimpan. Pengiriman otomatis belum aktif.");
      setOpen(false);
      setName("");
      setRecipients("");
      load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal membuat jadwal laporan");
    } finally {
      setSubmitting(false);
    }
  };

  const toggleActive = async (id: string) => {
    try {
      await apiFetch(`/api/admin/reports/scheduled/${id}/toggle`, { method: "POST" });
      toast.success("Status jadwal berhasil diperbarui");
      load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memperbarui status");
    }
  };

  const deleteSchedule = async (id: string) => {
    try {
      await apiFetch(`/api/admin/reports/scheduled/${id}`, { method: "DELETE" });
      toast.success("Jadwal laporan berhasil dihapus");
      setDeleteTarget(null);
      load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal menghapus jadwal");
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">
          Jadwal laporan rutin. Pengiriman otomatis belum aktif: jadwal hanya tersimpan dan belum ada laporan yang dibuat atau dikirim. Unduh laporan lewat tab Laporan Standar.
        </p>
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger asChild>
            <Button size="sm" className="h-9 gap-1.5">
              <Plus className="size-4" /> Buat Jadwal Baru
            </Button>
          </DialogTrigger>
          <DialogContent className="max-w-md">
            <DialogHeader>
              <DialogTitle>Buat Jadwal Laporan Otomatis</DialogTitle>
              <DialogDescription>
                Jadwal disimpan, tetapi pengiriman otomatis belum aktif.
              </DialogDescription>
            </DialogHeader>
            <form onSubmit={createSchedule} className="space-y-3.5 py-2">
              <div className="space-y-1">
                <Label htmlFor="sched-name">Nama Jadwal Laporan</Label>
                <Input
                  id="sched-name"
                  placeholder="misal: Laporan Rekap Gaji Bulanan Direksi"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label htmlFor="sched-ds">Dataset</Label>
                  <Select value={dataset} onValueChange={setDataset}>
                    <SelectTrigger id="sched-ds"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="payroll">Riwayat Payroll</SelectItem>
                      <SelectItem value="employees">Master Karyawan</SelectItem>
                      <SelectItem value="attendance">Kehadiran Harian</SelectItem>
                      <SelectItem value="leave">Rekap Cuti</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="space-y-1">
                  <Label htmlFor="sched-fmt">Format Output</Label>
                  <Select value={fmt} onValueChange={setFmt}>
                    <SelectTrigger id="sched-fmt"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="xlsx">Excel (.XLSX)</SelectItem>
                      <SelectItem value="pdf">Dokumen PDF Resmi</SelectItem>
                      <SelectItem value="csv">CSV (Spreadsheet)</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label htmlFor="sched-freq">Frekuensi</Label>
                  <Select value={frequency} onValueChange={setFrequency}>
                    <SelectTrigger id="sched-freq"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="monthly">Bulanan</SelectItem>
                      <SelectItem value="weekly">Mingguan</SelectItem>
                      <SelectItem value="quarterly">Tiap Kuartal</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="space-y-1">
                  <Label htmlFor="sched-day">Tgl Eksekusi</Label>
                  <Input
                    id="sched-day"
                    type="number"
                    min="1"
                    max="31"
                    value={dayOfMonth}
                    onChange={(e) => setDayOfMonth(e.target.value)}
                  />
                </div>
              </div>
              <div className="space-y-1">
                <Label htmlFor="sched-rec">Email Penerima (Pisahkan koma)</Label>
                <Input
                  id="sched-rec"
                  placeholder="direksi@perusahaan.co.id, finance@perusahaan.co.id"
                  value={recipients}
                  onChange={(e) => setRecipients(e.target.value)}
                />
              </div>
              <DialogFooter className="pt-2">
                <Button type="button" variant="outline" onClick={() => setOpen(false)}>Batal</Button>
                <Button type="submit" disabled={submitting} className="">
                  {submitting ? "Menyimpan..." : "Simpan Jadwal"}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
      </div>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Nama Jadwal</TableHead>
              <TableHead>Dataset</TableHead>
              <TableHead>Format</TableHead>
              <TableHead>Frekuensi</TableHead>
              <TableHead>Penerima</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Terakhir Dijalankan</TableHead>
              <TableHead className="text-right w-44">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {schedules.map((s) => (
              <TableRow key={s.id}>
                <TableCell className="font-medium text-foreground">{s.name}</TableCell>
                <TableCell>
                  <Badge variant="outline" className="text-xs bg-muted/50 uppercase">
                    {s.dataset}
                  </Badge>
                </TableCell>
                <TableCell>
                  <Badge variant="outline" className="text-xs bg-blue-50 text-blue-700 border-blue-200 uppercase font-semibold">
                    {s.format}
                  </Badge>
                </TableCell>
                <TableCell className="text-xs text-muted-foreground capitalize">
                  {s.frequency} (Tgl {s.day_of_month})
                </TableCell>
                <TableCell className="text-xs text-muted-foreground max-w-xs truncate">
                  {s.recipients || "-"}
                </TableCell>
                <TableCell>
                  <button
                    onClick={() => toggleActive(s.id)}
                    className="cursor-pointer"
                    title="Klik untuk mengubah status"
                  >
                    <Badge variant="outline" className={s.is_active ? "bg-success/10 text-success border-success/30 text-xs" : "bg-muted text-muted-foreground border-border text-xs"}>
                      {s.is_active ? "Aktif" : "Nonaktif"}
                    </Badge>
                  </button>
                </TableCell>
                <TableCell className="text-xs text-muted-foreground">{s.last_run_at}</TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1.5">
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-8 text-xs bg-card text-destructive border-destructive/30 hover:bg-destructive/10"
                      onClick={() => setDeleteTarget(s)}
                      title="Hapus jadwal"
                      aria-label={`Hapus jadwal ${s.name}`}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
            {schedules.length === 0 && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={8} className="py-12 text-center text-sm text-muted-foreground">
                  Belum ada jadwal laporan otomatis. Buat jadwal baru untuk menjalankan pelaporan rutin.
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(o) => !o && setDeleteTarget(null)}
        title="Hapus jadwal laporan?"
        description={`Jadwal "${deleteTarget?.name ?? ""}" dihapus dan tidak bisa dikembalikan. Laporan yang sudah diunduh tidak terpengaruh.`}
        confirmLabel="Hapus jadwal"
        destructive
        onConfirm={() => (deleteTarget ? deleteSchedule(deleteTarget.id) : undefined)}
      />
    </div>
  );
}

export default function ReportsPage() {
  return (
    <Suspense fallback={null}>
      <div className="w-full space-y-4">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Laporan & Ekspor Data</h2>
        <UrlTabs values={["standard", "custom", "scheduled"]}>
          <TabsList>
            <TabsTrigger value="standard">Laporan Standar</TabsTrigger>
            <TabsTrigger value="custom">Pembuat Laporan Kustom (Builder)</TabsTrigger>
            <TabsTrigger value="scheduled">Jadwal Laporan (Scheduler)</TabsTrigger>
          </TabsList>
          <TabsContent value="standard" className="mt-4">
            <StandardReportsTab />
          </TabsContent>
          <TabsContent value="custom" className="mt-4">
            <CustomReportBuilderTab />
          </TabsContent>
          <TabsContent value="scheduled" className="mt-4">
            <ScheduledReportsTab />
          </TabsContent>
        </UrlTabs>
      </div>
    </Suspense>
  );
}
