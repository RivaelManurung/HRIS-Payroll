"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus, CheckCircle2, AlertTriangle } from "lucide-react";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { can, P } from "@/lib/roles";
import { PayrollSteps, STATUS_LABEL } from "@/components/app/payroll-steps";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface PayrollPeriod {
  id: string;
  name: string;
  status: string;
  return_note?: string;
}

interface Anomaly {
  code: string;
  severity: string;
  description: string;
}

interface PayrollItem {
  id: string;
  name: string;
  job_title: string;
  department: string;
  base_salary: number;
  gross_income: number;
  bpjs_employee: number;
  pph21_amount: number;
  loan_deduction: number;
  net_income: number;
  anomalies?: Anomaly[] | null;
}

type NumericKey = "gross_income" | "pph21_amount" | "bpjs_employee" | "net_income";
type PeriodAction = "calculate" | "review" | "approve" | "return" | "lock" | "paid";
type Dialogs = "lock" | "return" | null;


const sum = (items: PayrollItem[], key: NumericKey): number =>
  items.reduce((acc, i) => acc + (Number(i[key]) || 0), 0);

function StatusCell({ anomalies }: { anomalies?: Anomaly[] | null }) {
  const list = anomalies ?? [];
  if (list.length === 0) {
    return (
      <span className="inline-flex items-center gap-1 text-sm text-success">
        <CheckCircle2 className="size-3.5" /> Normal
      </span>
    );
  }
  const critical = list.some((a) => a.severity === "critical");
  return (
    <span
      title={list.map((a) => a.description).join("\n")}
      className={`inline-flex items-center gap-1 text-sm ${critical ? "text-destructive" : "text-warning"}`}
    >
      <AlertTriangle className="size-3.5" /> {list.length} anomali
    </span>
  );
}

export default function PayrollProcessPage() {
  const router = useRouter();
  const me = getAuthUser();
  const canManage = can(me, P.payrollManage);
  const canReview = can(me, P.payrollReview);
  const canApprove = can(me, P.payrollApprove);
  const canLock = can(me, P.payrollLock);
  const canExport = can(me, P.payrollExport);
  const canPay = can(me, P.payrollPay);

  const [periods, setPeriods] = useState<PayrollPeriod[]>([]);
  const [periodId, setPeriodId] = useState<string>("");
  const [items, setItems] = useState<PayrollItem[]>([]);
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<Dialogs>(null);
  const [returnNote, setReturnNote] = useState("");

  const period = periods.find((p) => p.id === periodId) ?? null;
  const status = period?.status ?? "";

  const loadItems = useCallback(async (id: string) => {
    try {
      setItems((await apiFetch<PayrollItem[]>(`/api/admin/payroll/periods/${id}/items`)) || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat rincian gaji");
    }
  }, []);

  const loadPeriods = useCallback(async (keepId?: string) => {
    try {
      const res = (await apiFetch<PayrollPeriod[]>("/api/admin/payroll/periods")) || [];
      setPeriods(res);
      const next = res.find((p) => p.id === keepId) ?? res[0];
      if (next) {
        setPeriodId(next.id);
        loadItems(next.id);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat periode payroll");
    }
  }, [loadItems]);

  useEffect(() => {
    loadPeriods();
  }, [loadPeriods]);

  const runAction = async (action: PeriodAction, body?: object) => {
    if (!period) return;
    setBusy(true);
    try {
      const res = await apiFetch<{ message: string }>(`/api/admin/payroll/periods/${period.id}/${action}`, {
        method: "POST",
        body: body ? JSON.stringify(body) : undefined,
      });
      toast.success(res.message);
      setDialog(null);
      setReturnNote("");
      await loadPeriods(period.id);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Aksi gagal dijalankan");
    } finally {
      setBusy(false);
    }
  };

  const download = async (path: string, filename: string, ext = "csv") => {
    if (!period) return;
    try {
      const blob = await apiFetch<Blob>(`/api/admin/payroll/periods/${period.id}/${path}`);
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${filename}_${period.name.replace(/\s+/g, "_")}.${ext}`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.URL.revokeObjectURL(url);
    } catch {
      toast.error("Gagal mengunduh file");
    }
  };

  const editable = status !== "locked" && status !== "paid";
  const exportReady = ["approved", "locked", "paid"].includes(status);

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-foreground">Pemrosesan Payroll Bulanan</h1>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select value={periodId} onValueChange={(v) => { setPeriodId(v); setItems([]); loadItems(v); }} disabled={periods.length === 0}>
            <SelectTrigger aria-label="Pilih periode payroll" className="h-9 w-52 bg-card text-sm">
              <SelectValue placeholder="Belum ada periode" />
            </SelectTrigger>
            <SelectContent>
              {periods.map((p) => (
                <SelectItem key={p.id} value={p.id} className="text-sm">{p.name}</SelectItem>
              ))}
            </SelectContent>
          </Select>
          {canManage && (
            <Button asChild variant="outline" size="sm" className="h-9 gap-1.5 text-sm bg-card">
              <Link href="/admin/payroll/new"><Plus className="size-3.5" /> Buka Periode Baru</Link>
            </Button>
          )}
        </div>
      </div>

      {period && (
        <div className="bg-card rounded-xl border border-border p-5 space-y-5">
          <PayrollSteps status={status} />

          {period.return_note && status === "calculated" && (
            <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-warning">
              Dikembalikan Finance: {period.return_note}
            </p>
          )}

          <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
            <p className="text-sm text-muted-foreground">
              Status: <span className="font-medium text-foreground">{STATUS_LABEL[status] ?? status}</span>
            </p>
            <div className="flex flex-wrap items-center gap-2">
              {canManage && editable && (
                <Button variant="outline" size="sm" disabled={busy} onClick={() => runAction("calculate")} className="h-9 text-sm bg-card">
                  {status === "draft" ? "Hitung Payroll" : "Hitung Ulang"}
                </Button>
              )}
              {canReview && status === "calculated" && (
                <Button size="sm" disabled={busy || items.length === 0} onClick={() => runAction("review")} className="h-9 text-sm">
                  Selesai Review
                </Button>
              )}
              {canApprove && (status === "reviewed" || status === "approved") && (
                <Button variant="outline" size="sm" disabled={busy} onClick={() => setDialog("return")} className="h-9 text-sm bg-card">
                  Kembalikan ke HR
                </Button>
              )}
              {canApprove && status === "reviewed" && (
                <Button size="sm" disabled={busy} onClick={() => runAction("approve")} className="h-9 text-sm">
                  Setujui Payroll
                </Button>
              )}
              {canLock && status === "approved" && (
                <Button size="sm" disabled={busy} onClick={() => setDialog("lock")} className="h-9 text-sm bg-destructive hover:bg-destructive/90 text-white">
                  Kunci & Terbitkan
                </Button>
              )}
              {canPay && status === "locked" && (
                <Button size="sm" disabled={busy} onClick={() => runAction("paid")} className="h-9 text-sm bg-success hover:bg-success/90 text-white gap-1.5">
                  <CheckCircle2 className="size-3.5" /> Tandai Dibayar
                </Button>
              )}
              {status === "paid" && (
                <span className="inline-flex items-center gap-1.5 text-xs font-medium text-success bg-success/10 px-3 py-1.5 rounded-md border border-success/30">
                  <CheckCircle2 className="size-3.5" /> Sudah Ditransfer & Dibayar
                </span>
              )}
            </div>
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <StatTile label="Total penghasilan bruto" value={formatRupiah(sum(items, "gross_income"))} hint={`${items.length} karyawan diproses`} />
        <StatTile label="Potongan PPh 21 (TER / Pasal 17)" value={formatRupiah(sum(items, "pph21_amount"))} hint="PMK 168/2023" accent="amber" />
        <StatTile label="BPJS karyawan" value={formatRupiah(sum(items, "bpjs_employee"))} hint="JHT 2% + JP 1% + Kes 1%" />
        <StatTile label="Total take home pay" value={formatRupiah(sum(items, "net_income"))} hint="Gaji bersih siap ditransfer" accent="amber" />
      </div>

      <div className="no-print bg-card rounded-xl border border-border px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
        <span className="text-sm text-foreground">Rincian gaji seluruh karyawan di periode ini</span>
        <div className="flex flex-wrap items-center gap-2">
          {canExport && (
            <Button size="sm" variant="outline" onClick={() => download("export?format=xlsx", "rincian-gaji", "xlsx")} className="h-9 text-sm">
              Unduh Excel
            </Button>
          )}
          <Button size="sm" variant="outline" onClick={() => window.print()} className="h-9 text-sm">
            Cetak
          </Button>
        </div>
      </div>

      {canExport && (
        <div className="no-print bg-card rounded-xl border border-border px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
          <span className="text-sm text-foreground">
            Berkas perbankan dan finansial {exportReady ? "" : "(tersedia setelah payroll disetujui)"}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="outline" disabled={!exportReady} onClick={() => download("export-bank?bank=BCA", "transfer_bca")} className="h-9 text-sm">
              Transfer BCA (CSV)
            </Button>
            <Button size="sm" variant="outline" disabled={!exportReady} onClick={() => download("export-bank?bank=MANDIRI", "mandiri_mcm")} className="h-9 text-sm">
              Mandiri MCM (CSV)
            </Button>
            <Button size="sm" variant="outline" disabled={!exportReady} onClick={() => download("export-journal", "jurnal")} className="h-9 text-sm">
              Jurnal Akuntansi (CSV)
            </Button>
          </div>
        </div>
      )}

      <div className="bg-card rounded-xl border border-border overflow-hidden">
        <div className="px-5 pt-5 pb-4">
          <h2 className="text-sm font-medium text-foreground">Rincian Gaji Karyawan ({items.length} terdaftar)</h2>
        </div>
        <Table>
          <TableHeader>
            <TableRow className="border-y border-border hover:bg-transparent">
              <TableHead className="px-6 text-sm font-medium text-muted-foreground">Karyawan</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Jabatan / Dept</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">Gaji Pokok</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">Bruto</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">BPJS</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">PPh 21</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">Pot. Pinjaman</TableHead>
              <TableHead className="text-right text-sm font-medium text-foreground">Gaji Bersih</TableHead>
              <TableHead className="px-6 text-sm font-medium text-muted-foreground">Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((item) => (
              <TableRow key={item.id} tabIndex={0} onClick={() => router.push(`/admin/payroll/${periodId}/${item.id}`)} onKeyDown={(e) => e.key === "Enter" && router.push(`/admin/payroll/${periodId}/${item.id}`)} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                <TableCell className="py-3 text-sm font-medium text-foreground">{item.name}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{item.job_title} · {item.department}</TableCell>
                <TableCell className="text-right text-sm text-foreground">{formatRupiah(item.base_salary)}</TableCell>
                <TableCell className="text-right text-sm text-foreground">{formatRupiah(item.gross_income)}</TableCell>
                <TableCell className="text-right text-sm text-foreground">{formatRupiah(item.bpjs_employee)}</TableCell>
                <TableCell className="text-right text-sm text-warning">{formatRupiah(item.pph21_amount)}</TableCell>
                <TableCell className="text-right text-sm text-foreground">{formatRupiah(item.loan_deduction)}</TableCell>
                <TableCell className="text-right text-sm font-medium text-foreground">{formatRupiah(item.net_income)}</TableCell>
                <TableCell className="px-6"><StatusCell anomalies={item.anomalies} /></TableCell>
              </TableRow>
            ))}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={9} className="py-14 text-center text-sm text-muted-foreground">
                  {period ? "Belum ada hasil perhitungan. HR perlu menjalankan Hitung Payroll." : "Belum ada periode payroll."}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <Dialog open={dialog === "lock"} onOpenChange={(o) => !o && setDialog(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Kunci periode dan terbitkan slip gaji?</DialogTitle>
            <DialogDescription>
              Slip gaji langsung tampil di portal seluruh karyawan dan periode tidak bisa dihitung ulang lagi. Tindakan ini tidak dapat dibatalkan.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialog(null)}>Batal</Button>
            <Button disabled={busy} onClick={() => runAction("lock")} className="bg-destructive hover:bg-destructive/90 text-white">
              Kunci & Terbitkan
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={dialog === "return"} onOpenChange={(o) => !o && setDialog(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Kembalikan ke HR</DialogTitle>
            <DialogDescription>Periode kembali ke tahap Dihitung dan HR harus mereview ulang.</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="return-note">Catatan untuk HR</Label>
            <Textarea id="return-note" value={returnNote} onChange={(e) => setReturnNote(e.target.value)} placeholder="Jelaskan yang perlu diperbaiki" />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialog(null)}>Batal</Button>
            <Button disabled={busy || !returnNote.trim()} onClick={() => runAction("return", { note: returnNote })}>
              Kembalikan
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
