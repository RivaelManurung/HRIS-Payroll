"use client";

import { useCallback, useEffect, useState } from "react";
import { ChevronDown } from "lucide-react";
import { toast } from "sonner";
import { useParams } from "next/navigation";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { earlyRepaymentLabel, formatRateBps, installmentStatusLabel, ledgerLabel, loanStatusLabel, methodLabel, TONE_CLASS } from "@/lib/loan-meta";
import type { LoanDetail } from "@/lib/loan-types";
import { can, P } from "@/lib/roles";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { LoanActionDialog, type LoanAction } from "@/components/app/loan-action-dialog";
import { LoanPayoffSheet } from "@/components/app/loan-payoff-sheet";
import { LoanPaymentSheet } from "@/components/app/loan-payment-sheet";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const tableWrap = "overflow-hidden rounded-xl border border-border bg-card";

export default function LoanDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [action, setAction] = useState<LoanAction | null>(null);
  const [paying, setPaying] = useState(false);
  const [payingOff, setPayingOff] = useState(false);
  const me = getAuthUser();
  const canManage = can(me, P.loansManage);
  const canApprove = can(me, P.loansApprove);
  const canWaive = can(me, P.loansWaive);
  const [data, setData] = useState<LoanDetail | null>(null);
  const [missing, setMissing] = useState(false);

  const load = useCallback(() => apiFetch<LoanDetail>(`/api/admin/loans/${id}`).then(setData).catch(() => setMissing(true)), [id]);

  useEffect(() => {
    load();
  }, [load]);

  const approve = async () => {
    try {
      await apiFetch(`/api/admin/loans/${id}/approve`, { method: "POST" });
      toast.success("Pengajuan disetujui");
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyetujui");
    }
  };

  if (missing) return <p className="text-sm text-muted-foreground">Pinjaman tidak ditemukan.</p>;
  if (!data) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const { loan, installments, summary, ledger, rules } = data;
  const status = loanStatusLabel(loan.status);
  const paidTotal = summary.paid_principal + summary.paid_interest + (summary.prepaid_principal ?? 0);

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">Pinjaman {loan.employee_name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {loan.employee_id} · {loan.product_name || "Pinjaman karyawan"} · mulai {formatTanggal(loan.start_month)}
              {loan.notes ? ` · ${loan.notes}` : ""}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`text-sm font-medium ${TONE_CLASS[status.tone]}`}>{status.label}</Badge>
            {canApprove && loan.status === "requested" && (
              <>
                <Button size="sm" className="h-8 text-sm" onClick={approve}>Setujui</Button>
                <Button variant="outline" size="sm" className="h-8 bg-card text-sm" onClick={() => setAction("reject")}>Tolak</Button>
              </>
            )}
            {canApprove && loan.status === "active" && (
              <Button size="sm" className="h-8 text-sm" onClick={() => setPaying(true)}>Catat pembayaran</Button>
            )}
            {loan.status === "active" && (canApprove || canWaive || canManage) && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="sm" className="h-8 gap-1 bg-card text-sm">Tindakan <ChevronDown className="size-4" /></Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-56">
                  {canApprove && <DropdownMenuItem onSelect={() => setPayingOff(true)}>Lunasi sekarang</DropdownMenuItem>}
                  {canApprove && <DropdownMenuItem onSelect={() => setAction("postpone")}>Tunda cicilan</DropdownMenuItem>}
                  {canWaive && summary.penalty_owed > 0 && <DropdownMenuItem onSelect={() => setAction("waive")}>Hapus denda</DropdownMenuItem>}
                  {(canWaive || (canManage && summary.outstanding_principal === 0)) && <DropdownMenuSeparator />}
                  {canWaive && <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={() => setAction("writeoff")}>Hapuskan sisa pinjaman</DropdownMenuItem>}
                  {canManage && summary.outstanding_principal === 0 && <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={() => setAction("close")}>Tutup pinjaman</DropdownMenuItem>}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatTile label="Pokok pinjaman" value={formatRupiah(loan.principal)} hint={`${loan.tenor_months} bulan · bunga ${formatRateBps(rules.rate_bps ?? 0)}/tahun`} />
        <StatTile tone="success" label="Sudah dibayar" value={formatRupiah(paidTotal)} hint={`${loan.deducted_count} dari ${loan.tenor_months} cicilan`} />
        <StatTile label="Sisa pokok" value={formatRupiah(summary.outstanding_principal)} hint={summary.next_due ? `Jatuh tempo berikutnya ${formatTanggal(summary.next_due)}` : undefined} />
        <StatTile
          tone={summary.arrears > 0 || summary.penalty_owed > 0 ? "warning" : "neutral"}
          label="Tunggakan"
          value={formatRupiah(summary.arrears)}
          hint={summary.penalty_owed > 0 ? `+ denda ${formatRupiah(summary.penalty_owed)}` : summary.arrears > 0 ? "Cicilan lewat jatuh tempo yang belum terpotong" : "Tidak ada tunggakan"}
        />
      </div>

      <Tabs defaultValue="schedule">
        <TabsList>
          <TabsTrigger value="schedule">Jadwal</TabsTrigger>
          <TabsTrigger value="ledger">Riwayat</TabsTrigger>
          <TabsTrigger value="rules">Aturan</TabsTrigger>
        </TabsList>

        <TabsContent value="schedule" className="mt-4">
          <div className={tableWrap}>
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>Cicilan</TableHead>
                  <TableHead>Jatuh tempo</TableHead>
                  <TableHead className="text-right">Pokok</TableHead>
                  <TableHead className="text-right">Bunga</TableHead>
                  <TableHead className="text-right">Total</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Periode payroll</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {installments.map((i) => (
                  <TableRow key={i.seq}>
                    <TableCell className="text-sm text-foreground">{i.seq}</TableCell>
                    <TableCell className="text-sm text-muted-foreground">{formatTanggal(i.due_month)}</TableCell>
                    <TableCell className="text-right text-sm tabular-nums text-foreground">{formatRupiah(i.principal)}</TableCell>
                    <TableCell className="text-right text-sm tabular-nums text-muted-foreground">{formatRupiah(i.interest)}</TableCell>
                    <TableCell className="text-right text-sm font-medium tabular-nums text-foreground">{formatRupiah(i.amount)}</TableCell>
                    <TableCell className="text-sm text-muted-foreground">{installmentStatusLabel(i.status)}</TableCell>
                    <TableCell className="text-sm text-muted-foreground">{i.period || "-"}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </TabsContent>

        <TabsContent value="ledger" className="mt-4">
          <div className={tableWrap}>
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>Tanggal</TableHead>
                  <TableHead>Keterangan</TableHead>
                  <TableHead className="text-right">Nominal</TableHead>
                  <TableHead>Periode payroll</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {ledger.map((r, idx) => (
                  <TableRow key={idx}>
                    <TableCell className="text-sm text-muted-foreground">{formatTanggal(r.value_date)}</TableCell>
                    <TableCell className="text-sm text-foreground">{ledgerLabel(r.kind, r.component)}</TableCell>
                    <TableCell className="text-right text-sm tabular-nums text-foreground">{formatRupiah(r.amount)}</TableCell>
                    <TableCell className="text-sm text-muted-foreground">{r.period || "-"}</TableCell>
                  </TableRow>
                ))}
                {ledger.length === 0 && (
                  <TableRow className="hover:bg-transparent"><TableCell colSpan={4} className="py-10 text-center text-sm text-muted-foreground">Belum ada riwayat.</TableCell></TableRow>
                )}
              </TableBody>
            </Table>
          </div>
        </TabsContent>

        <TabsContent value="rules" className="mt-4">
          <dl className="grid grid-cols-1 gap-4 rounded-xl border border-border bg-card p-5 text-sm sm:grid-cols-2">
            <div><dt className="text-muted-foreground">Jenis pinjaman</dt><dd className="font-medium text-foreground">{rules.name || loan.product_name || "-"}</dd></div>
            <div><dt className="text-muted-foreground">Metode bunga</dt><dd className="font-medium text-foreground">{methodLabel(rules.method ?? "NONE")}</dd></div>
            <div><dt className="text-muted-foreground">Bunga per tahun</dt><dd className="font-medium tabular-nums text-foreground">{formatRateBps(rules.rate_bps ?? 0)}</dd></div>
            <div className="sm:col-span-2"><dt className="text-muted-foreground">Bayar lebih awal</dt><dd className="font-medium text-foreground">{earlyRepaymentLabel(rules.early_repayment)}</dd></div>
            <div><dt className="text-muted-foreground">Total bunga</dt><dd className="font-medium tabular-nums text-foreground">{formatRupiah(summary.interest_total)}</dd></div>
            <p className="text-xs text-muted-foreground sm:col-span-2">Aturan di atas disalin saat pinjaman dibuat, sehingga perubahan jenis pinjaman tidak mengubah pinjaman yang sedang berjalan.</p>
          </dl>
        </TabsContent>
      </Tabs>

      <LoanActionDialog loanId={id} action={action} data={data} onClose={() => setAction(null)} onDone={load} />
      <LoanPayoffSheet loanId={id} open={payingOff} onOpenChange={setPayingOff} onSaved={load} />
      <LoanPaymentSheet loanId={id} borrower={loan.employee_name} open={paying} onOpenChange={setPaying} onSaved={load} onPayoff={() => setPayingOff(true)} />
      <CustomValuesCard entity="loan" recordId={id} />
    </div>
  );
}
