"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { BONUS_KIND, BONUS_STATUS } from "@/components/app/bonus-meta";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { MAX_REASON, MIN_REASON, reasonHint } from "@/components/app/recruitment-decision";
import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { MoneyInput } from "@/components/ui/money-input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Run {
  id: string;
  kind: string;
  name: string;
  period: string;
  reference_date: string;
  multiplier: number;
  fixed_amount: number;
  status: string;
  employee_count: number;
  total_amount: number;
}

interface Item {
  id: string;
  employee_id: string;
  employee_name: string;
  service_months: number;
  basis_amount: number;
  amount: number;
  excluded: boolean;
  notes: string;
}

export default function BonusRunPage() {
  const { id } = useParams<{ id: string }>();
  const canManage = can(getAuthUser(), P.bonusManage);
  const [data, setData] = useState<{ run: Run; items: Item[] } | null>(null);
  const [missing, setMissing] = useState(false);
  const [dialog, setDialog] = useState<"apply" | "cancel" | null>(null);
  const [busy, setBusy] = useState(false);
  const [reason, setReason] = useState("");

  const load = useCallback(() => apiFetch<{ run: Run; items: Item[] }>(`/api/admin/bonus-runs/${id}`).then(setData).catch(() => setMissing(true)), [id]);

  useEffect(() => {
    load();
  }, [load]);

  const patchItem = async (item: Item, body: { excluded?: boolean; amount?: number }) => {
    try {
      await apiFetch(`/api/admin/bonus-runs/${id}/items/${item.id}`, { method: "PUT", body: JSON.stringify(body) });
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyimpan perubahan");
    }
  };

  const act = async (action: "apply" | "cancel") => {
    setBusy(true);
    try {
      const res = await apiFetch<{ message: string }>(`/api/admin/bonus-runs/${id}/${action}`, { method: "POST", body: JSON.stringify({ reason: reason.trim() }) });
      toast.success(res.message);
      setDialog(null);
      setReason("");
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Aksi gagal");
      setDialog(null);
    } finally {
      setBusy(false);
    }
  };

  if (missing) return <p className="text-sm text-muted-foreground">Data tidak ditemukan.</p>;
  if (!data) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const { run, items } = data;
  const st = BONUS_STATUS[run.status] ?? BONUS_STATUS.draft;
  const draft = run.status === "draft";

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{run.name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {BONUS_KIND[run.kind]} · {run.period} · acuan {formatTanggal(run.reference_date)}
              {run.multiplier > 0 ? ` · pengali ${run.multiplier}` : ""}{run.fixed_amount > 0 ? ` · nominal tetap ${formatRupiah(run.fixed_amount)}` : ""}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge>
            {canManage && run.status !== "cancelled" && (
              <Button variant="outline" size="sm" onClick={() => setDialog("cancel")} className="h-8 text-sm bg-card text-destructive border-destructive/30 hover:bg-destructive/10">Batalkan</Button>
            )}
            {canManage && draft && (
              <Button size="sm" onClick={() => setDialog("apply")} className="h-8 text-sm">Terapkan ke payroll</Button>
            )}
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <StatTile label="Penerima" value={String(run.employee_count)} />
        <StatTile label="Total" value={formatRupiah(run.total_amount)} accent="amber" />
      </div>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              {draft && canManage && <TableHead className="w-10">Ikut</TableHead>}
              <TableHead>Karyawan</TableHead>
              <TableHead className="text-right">Masa kerja</TableHead>
              <TableHead className="text-right">Dasar upah</TableHead>
              <TableHead className="text-right w-52">Nominal</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((i) => (
              <TableRow key={i.id} className={i.excluded ? "opacity-60" : ""}>
                {draft && canManage && (
                  <TableCell><Checkbox aria-label={`Ikutkan ${i.employee_name}`} checked={!i.excluded} onCheckedChange={(v) => patchItem(i, { excluded: v !== true })} /></TableCell>
                )}
                <TableCell>
                  <span className="font-medium text-foreground">{i.employee_name}</span>
                  <span className="ml-2 text-sm text-muted-foreground">{i.employee_id}{i.notes ? ` · ${i.notes}` : ""}</span>
                </TableCell>
                <TableCell className="text-right">{i.service_months} bln</TableCell>
                <TableCell className="text-right">{formatRupiah(i.basis_amount)}</TableCell>
                <TableCell className="text-right">
                  {draft && canManage ? (
                    <MoneyInput aria-label={`Nominal ${i.employee_name}`} value={i.amount} className="h-8 bg-card text-right"
                      onValueChange={(v) => setData((d) => d && { ...d, items: d.items.map((x) => (x.id === i.id ? { ...x, amount: v ?? 0 } : x)) })}
                      onBlur={() => patchItem(i, { amount: i.amount })} />
                  ) : (
                    formatRupiah(i.amount)
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      <Dialog open={dialog !== null} onOpenChange={(o) => !o && setDialog(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{dialog === "apply" ? "Terapkan ke periode payroll?" : "Batalkan perhitungan ini?"}</DialogTitle>
            <DialogDescription>
              {dialog === "apply"
                ? `Nominal setiap penerima masuk sebagai input di ${run.period}. Hitung ulang periode setelahnya.`
                : "Input yang sudah masuk ke periode payroll ditarik kembali. Tindakan ini tidak dapat dibatalkan."}
            </DialogDescription>
          </DialogHeader>
          {dialog === "cancel" && (
            <div className="space-y-2">
              <label htmlFor="bonus-reason" className="text-sm font-medium text-foreground">Alasan pembatalan</label>
              <Textarea id="bonus-reason" maxLength={MAX_REASON} value={reason} onChange={(e) => setReason(e.target.value)} />
              <p className="text-sm text-muted-foreground">{reasonHint(reason)}</p>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialog(null)}>Kembali</Button>
            <Button disabled={busy || (dialog === "cancel" && reason.trim().length < MIN_REASON)} onClick={() => dialog && act(dialog)} className={dialog === "cancel" ? "bg-destructive hover:bg-destructive/90 text-white" : "bg-primary hover:bg-primary/90 text-primary-foreground"}>
              {dialog === "apply" ? "Terapkan" : "Batalkan"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
