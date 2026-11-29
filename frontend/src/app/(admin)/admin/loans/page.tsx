"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus, Settings2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { loanStatusLabel, TONE_CLASS } from "@/lib/loan-meta";
import type { Loan } from "@/lib/loan-types";
import { can, P } from "@/lib/roles";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const ALL = "all";

export default function LoansPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.loansManage);
  const [items, setItems] = useState<Loan[]>([]);
  const [status, setStatus] = useState(ALL);

  useEffect(() => {
    const query = status === ALL ? "" : `?status=${status}`;
    apiFetch<Loan[]>(`/api/admin/loans${query}`).then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat pinjaman"));
  }, [status]);

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Pinjaman</h2>
          <p className="text-sm text-muted-foreground">Saldo dan tunggakan dihitung dari riwayat pembayaran.</p>
        </div>
        <div className="flex items-center gap-2">
          <Select value={status} onValueChange={setStatus}>
            <SelectTrigger aria-label="Filter status" className="h-9 w-40 bg-card text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>Semua status</SelectItem>
              <SelectItem value="active">Aktif</SelectItem>
              <SelectItem value="paid_off">Lunas</SelectItem>
              <SelectItem value="closed">Ditutup</SelectItem>
              <SelectItem value="requested">Menunggu persetujuan</SelectItem>
              <SelectItem value="rejected">Ditolak</SelectItem>
            </SelectContent>
          </Select>
          {canManage && (
            <>
              <Button asChild variant="outline" size="sm" className="h-9 gap-1.5 bg-card text-sm">
                <Link href="/admin/loans/products"><Settings2 className="size-4" /> Jenis pinjaman</Link>
              </Button>
              <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
                <Link href="/admin/loans/new"><Plus className="size-4" /> Pinjaman baru</Link>
              </Button>
            </>
          )}
        </div>
      </div>
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead className="text-right">Pokok pinjaman</TableHead>
              <TableHead>Mulai</TableHead>
              <TableHead className="text-right">Sisa pokok</TableHead>
              <TableHead className="text-right">Tunggakan</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((l) => {
              const st = loanStatusLabel(l.status);
              const go = () => router.push(`/admin/loans/${l.id}`);
              return (
                <TableRow key={l.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer hover:bg-accent focus-visible:bg-accent focus-visible:outline-none">
                  <TableCell>
                    <p className="text-sm font-medium text-foreground">{l.employee_name}</p>
                    <p className="text-sm text-muted-foreground">{l.employee_id}</p>
                  </TableCell>
                  <TableCell className="text-sm text-muted-foreground">{l.product_name || "-"}</TableCell>
                  <TableCell className="text-right text-sm tabular-nums text-foreground">{formatRupiah(l.principal)}</TableCell>
                  <TableCell className="text-sm text-muted-foreground">{formatTanggal(l.start_month)}</TableCell>
                  <TableCell className="text-right text-sm tabular-nums text-foreground">{formatRupiah(l.outstanding_principal)}</TableCell>
                  <TableCell className={`text-right text-sm tabular-nums ${l.arrears > 0 ? "font-medium text-warning" : "text-muted-foreground"}`}>
                    {l.arrears > 0 ? formatRupiah(l.arrears) : "-"}
                  </TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${TONE_CLASS[st.tone]}`}>{st.label}</Badge></TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">Belum ada pinjaman.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
