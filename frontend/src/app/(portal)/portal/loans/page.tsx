"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { loanStatusLabel, TONE_CLASS } from "@/lib/loan-meta";
import type { Loan } from "@/lib/loan-types";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function PortalLoansPage() {
  const router = useRouter();
  const [items, setItems] = useState<Loan[]>([]);

  const load = useCallback(
    () => apiFetch<Loan[]>("/api/portal/loans").then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat pinjaman")),
    [],
  );
  useEffect(() => {
    load();
  }, [load]);

  const cancel = async (id: string) => {
    try {
      await apiFetch(`/api/portal/loans/${id}/cancel`, { method: "POST" });
      toast.success("Pengajuan dibatalkan");
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal membatalkan");
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Pinjaman Saya</h2>
          <p className="text-sm text-muted-foreground">Cicilan dipotong otomatis dari gaji setiap bulan.</p>
        </div>
        <Button asChild size="sm" className="h-9 gap-1.5 text-sm"><Link href="/portal/loans/new"><Plus className="size-4" /> Ajukan pinjaman</Link></Button>
      </div>
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Jenis</TableHead>
              <TableHead className="text-right">Pokok</TableHead>
              <TableHead className="text-right">Sisa pokok</TableHead>
              <TableHead>Jatuh tempo berikutnya</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((l) => {
              const st = loanStatusLabel(l.status);
              const go = () => router.push(`/portal/loans/${l.id}`);
              return (
                <TableRow key={l.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer hover:bg-accent focus-visible:bg-accent focus-visible:outline-none">
                  <TableCell className="text-sm text-foreground">{l.product_name || "Pinjaman karyawan"}</TableCell>
                  <TableCell className="text-right text-sm tabular-nums">{formatRupiah(l.principal)}</TableCell>
                  <TableCell className="text-right text-sm tabular-nums">{formatRupiah(l.outstanding_principal)}</TableCell>
                  <TableCell className="text-sm text-muted-foreground">{l.next_due ? formatTanggal(l.next_due) : "-"}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${TONE_CLASS[st.tone]}`}>{st.label}</Badge></TableCell>
                  <TableCell onClick={(e) => e.stopPropagation()}>
                    {l.status === "requested" && <Button variant="outline" size="sm" className="h-8 bg-card" onClick={() => cancel(l.id)}>Batalkan</Button>}
                  </TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Belum ada pinjaman.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
