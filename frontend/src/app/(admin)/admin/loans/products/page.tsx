"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { formatRateBps, methodLabel } from "@/lib/loan-meta";
import type { LoanProduct } from "@/lib/loan-types";
import { can, P } from "@/lib/roles";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function LoanProductsPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.loansManage);
  const [items, setItems] = useState<LoanProduct[]>([]);
  const [target, setTarget] = useState<LoanProduct | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    () => apiFetch<LoanProduct[]>("/api/admin/loan-products").then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat jenis pinjaman")),
    [],
  );
  useEffect(() => {
    load();
  }, [load]);

  const deactivate = async () => {
    if (!target) return;
    setBusy(true);
    try {
      await apiFetch(`/api/admin/loan-products/${target.id}/deactivate`, { method: "POST" });
      toast.success("Jenis pinjaman dinonaktifkan");
      setTarget(null);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menonaktifkan");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Jenis Pinjaman</h2>
          <p className="text-sm text-muted-foreground">Aturan bunga dan batas pinjaman. Pinjaman yang sudah berjalan tidak berubah saat jenisnya diubah.</p>
        </div>
        {canManage && (
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/admin/loans/products/new"><Plus className="size-4" /> Jenis baru</Link>
          </Button>
        )}
      </div>
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Nama</TableHead>
              <TableHead>Bunga</TableHead>
              <TableHead>Batas</TableHead>
              <TableHead className="text-right">Dipakai</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((p) => (
              <TableRow key={p.id}>
                <TableCell className="text-sm font-medium text-foreground">{p.name}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{methodLabel(p.method)}{p.rate_bps > 0 ? ` · ${formatRateBps(p.rate_bps)}/tahun` : ""}</TableCell>
                <TableCell className="text-sm text-muted-foreground">
                  {p.max_tenor_months} bln
                  {p.max_salary_multiple > 0 ? ` · ${p.max_salary_multiple}× gaji` : ""}
                  {p.max_amount > 0 ? ` · maks ${formatRupiah(p.max_amount)}` : ""}
                </TableCell>
                <TableCell className="text-right text-sm tabular-nums text-muted-foreground">{p.loans_count}</TableCell>
                <TableCell>
                  <Badge variant="outline" className={p.is_active ? "border-success/30 bg-success/10 text-success" : "border-border bg-muted text-muted-foreground"}>
                    {p.is_active ? "Aktif" : "Nonaktif"}
                  </Badge>
                </TableCell>
                <TableCell>
                  {canManage && p.is_active && (
                    <div className="flex gap-2">
                      <Button variant="outline" size="sm" className="h-8 bg-card" onClick={() => router.push(`/admin/loans/products/${p.id}/edit`)}>Ubah</Button>
                      <Button variant="outline" size="sm" className="h-8 bg-card text-destructive" onClick={() => setTarget(p)}>Nonaktifkan</Button>
                    </div>
                  )}
                </TableCell>
              </TableRow>
            ))}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Belum ada jenis pinjaman.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <Dialog open={target !== null} onOpenChange={(o) => !o && setTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Nonaktifkan {target?.name}?</DialogTitle>
            <DialogDescription>Pinjaman baru tidak bisa memakai jenis ini lagi. Pinjaman yang sudah berjalan tetap berjalan sampai lunas.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setTarget(null)}>Kembali</Button>
            <Button variant="destructive" disabled={busy} onClick={deactivate}>Nonaktifkan</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
