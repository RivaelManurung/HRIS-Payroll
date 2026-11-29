"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { STATUS_LABEL } from "@/components/app/payroll-steps";
import { PeriodSelect, usePeriods } from "@/components/app/period-select";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";

const FILES = [
  { label: "Transfer BCA (CSV)", path: "export-bank?bank=BCA", name: "transfer_bca" },
  { label: "Mandiri MCM (CSV)", path: "export-bank?bank=MANDIRI", name: "mandiri_mcm" },
  { label: "Jurnal akuntansi (CSV)", path: "export-journal", name: "jurnal" },
];

export default function DisbursementPage() {
  const me = getAuthUser();
  const periods = usePeriods();
  const [periodId, setPeriodId] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [statusOverride, setStatusOverride] = useState<Record<string, string>>({});

  useEffect(() => {
    if (!periodId && periods[0]) setPeriodId(periods[0].id);
  }, [periods, periodId]);

  const period = periods.find((p) => p.id === periodId);
  const status = (period && statusOverride[period.id]) || period?.status || "";
  const ready = ["approved", "locked", "paid"].includes(status);

  const download = async (path: string, name: string) => {
    if (!period) return;
    try {
      const blob = await apiFetch<Blob>(`/api/admin/payroll/periods/${period.id}/${path}`);
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${name}_${period.name.replace(/\s+/g, "_")}.csv`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.URL.revokeObjectURL(url);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mengunduh file");
    }
  };

  const markPaid = async () => {
    if (!period) return;
    setBusy(true);
    try {
      await apiFetch(`/api/admin/payroll/periods/${period.id}/paid`, { method: "POST" });
      setStatusOverride((s) => ({ ...s, [period.id]: "paid" }));
      toast.success("Periode ditandai sudah dibayar");
      setConfirm(false);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menandai dibayar");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Pencairan & Jurnal</h2>
        <PeriodSelect periods={periods} value={periodId} onChange={setPeriodId} />
      </div>

      <div className="rounded-xl border border-border bg-card p-5 space-y-4">
        <p className="text-sm text-muted-foreground">
          Status periode: <span className="font-medium text-foreground">{STATUS_LABEL[status] ?? (status || "-")}</span>
          {!ready && " · berkas tersedia setelah payroll disetujui Finance"}
        </p>
        <div className="flex flex-wrap gap-2">
          {FILES.map((f) => (
            <Button key={f.path} variant="outline" size="sm" disabled={!ready} onClick={() => download(f.path, f.name)} className="h-9 text-sm bg-card">
              {f.label}
            </Button>
          ))}
        </div>
      </div>

      {can(me, P.payrollPay) && (
        <div className="rounded-xl border border-border bg-card p-5 flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-muted-foreground">Setelah transfer bank selesai, tandai periode sebagai sudah dibayar.</p>
          <Button size="sm" disabled={status !== "locked"} onClick={() => setConfirm(true)} className="h-9 text-sm">
            Tandai sudah dibayar
          </Button>
        </div>
      )}

      <Dialog open={confirm} onOpenChange={setConfirm}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Tandai {period?.name} sudah dibayar?</DialogTitle>
            <DialogDescription>Status berubah menjadi Dibayar dan tidak dapat dikembalikan.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(false)}>Batal</Button>
            <Button disabled={busy} onClick={markPaid} className="">Tandai Dibayar</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
