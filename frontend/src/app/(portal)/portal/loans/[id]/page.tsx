"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { formatRateBps, installmentStatusLabel, ledgerLabel, loanStatusLabel, methodLabel, TONE_CLASS } from "@/lib/loan-meta";
import type { LoanDetail } from "@/lib/loan-types";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function PortalLoanDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [data, setData] = useState<LoanDetail | null>(null);
  const [missing, setMissing] = useState(false);

  useEffect(() => {
    apiFetch<LoanDetail>(`/api/portal/loans/${id}`).then(setData).catch(() => setMissing(true));
  }, [id]);

  if (missing) return <p className="text-sm text-muted-foreground">Pinjaman tidak ditemukan.</p>;
  if (!data) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const { loan, installments, summary, ledger, rules } = data;
  const st = loanStatusLabel(loan.status);
  const wrap = "overflow-hidden rounded-xl border border-border bg-card";

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{loan.product_name || "Pinjaman karyawan"}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{methodLabel(rules.method ?? "NONE")} · bunga {formatRateBps(rules.rate_bps ?? 0)}/tahun · mulai {formatTanggal(loan.start_month)}</p>
          </div>
          <Badge variant="outline" className={`text-sm font-medium ${TONE_CLASS[st.tone]}`}>{st.label}</Badge>
        </div>
      </section>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <StatTile label="Pokok pinjaman" value={formatRupiah(loan.principal)} hint={`${loan.tenor_months} bulan`} />
        <StatTile tone="success" label="Sudah dibayar" value={formatRupiah(summary.paid_principal + summary.paid_interest)} />
        <StatTile label="Sisa pokok" value={formatRupiah(summary.outstanding_principal)} hint={summary.next_due ? `Berikutnya ${formatTanggal(summary.next_due)}` : undefined} />
      </div>
      <div className={wrap}>
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Cicilan</TableHead><TableHead>Jatuh tempo</TableHead>
              <TableHead className="text-right">Pokok</TableHead><TableHead className="text-right">Bunga</TableHead><TableHead className="text-right">Total</TableHead><TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {installments.map((i) => (
              <TableRow key={i.seq}>
                <TableCell className="text-sm">{i.seq}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{formatTanggal(i.due_month)}</TableCell>
                <TableCell className="text-right text-sm tabular-nums">{formatRupiah(i.principal)}</TableCell>
                <TableCell className="text-right text-sm tabular-nums text-muted-foreground">{formatRupiah(i.interest)}</TableCell>
                <TableCell className="text-right text-sm font-medium tabular-nums">{formatRupiah(i.amount)}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{installmentStatusLabel(i.status)}</TableCell>
              </TableRow>
            ))}
            {installments.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-10 text-center text-sm text-muted-foreground">Jadwal dibuat setelah pengajuan disetujui.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      {ledger.length > 0 && (
        <div className={wrap}>
          <Table>
            <TableHeader><TableRow className="hover:bg-transparent"><TableHead>Tanggal</TableHead><TableHead>Keterangan</TableHead><TableHead className="text-right">Nominal</TableHead></TableRow></TableHeader>
            <TableBody>
              {ledger.map((r, idx) => (
                <TableRow key={idx}>
                  <TableCell className="text-sm text-muted-foreground">{formatTanggal(r.value_date)}</TableCell>
                  <TableCell className="text-sm">{ledgerLabel(r.kind, r.component)}</TableCell>
                  <TableCell className="text-right text-sm tabular-nums">{formatRupiah(r.amount)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  );
}
