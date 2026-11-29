"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import type { LoanDetail } from "@/lib/loan-types";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

const MIN_REASON = 10;
const MAX_REASON = 500;

export type LoanAction = "close" | "reject" | "waive" | "writeoff" | "postpone";

interface ActionConfig {
  title: string;
  endpoint: string;
  needsReason: boolean;
  destructive: boolean;
  submit: string;
  done: string;
  consequence: (d: LoanDetail) => string[];
  body?: (d: LoanDetail, reason: string, months: number) => Record<string, unknown>;
}

const ACTIONS: Record<LoanAction, ActionConfig> = {
  close: {
    title: "Tutup pinjaman",
    endpoint: "close",
    needsReason: true,
    destructive: true,
    submit: "Tutup pinjaman",
    done: "Pinjaman ditutup",
    consequence: () => ["Hanya untuk pinjaman yang sisa pokoknya sudah nol. Sisa pokok tidak pernah dihapus lewat menu ini; gunakan Hapuskan sisa pinjaman (izin khusus) bila sisa tidak akan ditagih.", "Cicilan yang belum dipotong dibatalkan dan tidak masuk payroll lagi.", "Pinjaman berstatus Ditutup. Riwayat pembayaran tetap tersimpan. Tidak dapat dibatalkan."],
  },
  reject: {
    title: "Tolak pengajuan",
    endpoint: "reject",
    needsReason: true,
    destructive: true,
    submit: "Tolak pengajuan",
    done: "Pengajuan ditolak",
    consequence: () => ["Pengajuan ditutup dengan status Ditolak dan alasan ini dicatat.", "Karyawan perlu mengajukan ulang bila masih membutuhkan pinjaman."],
  },
  waive: {
    title: "Hapus denda",
    endpoint: "waive-penalty",
    needsReason: true,
    destructive: true,
    submit: "Hapus denda",
    done: "Denda dihapus",
    consequence: (d) => [
      `Seluruh denda yang terutang saat ini (${formatRupiah(d.summary.penalty_owed)}) dihapus dan tidak ditagih.`,
      "Pokok dan bunga tidak berubah. Penghapusan tercatat di riwayat pinjaman.",
      "Tidak dapat dibatalkan.",
    ],
    body: (d, reason) => ({ amount: d.summary.penalty_owed, reason }),
  },
  writeoff: {
    title: "Hapuskan sisa pinjaman",
    endpoint: "write-off",
    needsReason: true,
    destructive: true,
    submit: "Hapuskan sisa pinjaman",
    done: "Sisa pinjaman dihapuskan",
    consequence: (d) => [
      `Sisa pokok ${formatRupiah(d.summary.outstanding_principal)} dinyatakan tidak ditagih lagi (pemutihan) dan dicatat di riwayat.`,
      "Cicilan yang belum jatuh tempo dibatalkan, tidak ada potongan gaji lagi, dan pinjaman ditutup.",
      "Pemutihan bisa berdampak pada pajak karyawan; pastikan perlakuannya sudah dicek sebelum dilanjutkan.",
      "Tidak dapat dibatalkan.",
    ],
  },
  postpone: {
    title: "Tunda cicilan",
    endpoint: "postpone",
    needsReason: false,
    destructive: false,
    submit: "Tunda cicilan",
    done: "Jadwal cicilan digeser",
    consequence: (d) => [`Cicilan yang belum jatuh tempo digeser. Total bunga tidak berubah. Maksimal ${d.rules.max_postpone_months ?? 3} bulan per pinjaman.`],
    body: (_d, _reason, months) => ({ months }),
  },
};

interface LoanActionDialogProps {
  loanId: string;
  action: LoanAction | null;
  data: LoanDetail;
  onClose: () => void;
  onDone: () => void;
}

export function LoanActionDialog({ loanId, action, data, onClose, onDone }: LoanActionDialogProps) {
  const [reason, setReason] = useState("");
  const [months, setMonths] = useState("1");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const config = action ? ACTIONS[action] : null;

  useEffect(() => {
    setReason("");
    setMonths("1");
    setError(null);
  }, [action]);

  const trimmed = reason.trim().length;
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!config) return;
    setError(null);
    if (config.needsReason && trimmed < MIN_REASON) return setError(`Alasan minimal ${MIN_REASON} karakter.`);
    const count = Number(months);
    if (action === "postpone" && (!Number.isInteger(count) || count < 1)) return setError("Jumlah bulan tunda tidak valid.");
    setSubmitting(true);
    try {
      const body = config.body ? config.body(data, reason.trim(), count) : { reason: reason.trim() };
      await apiFetch(`/api/admin/loans/${loanId}/${config.endpoint}`, { method: "POST", body: JSON.stringify(body) });
      toast.success(config.done);
      onClose();
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Tindakan gagal");
    } finally {
      setSubmitting(false);
    }
  };

  const { loan, summary } = data;
  return (
    <Dialog open={action !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-lg">
        {config && (
          <form onSubmit={submit} noValidate className="space-y-5">
            <DialogHeader>
              <DialogTitle>{config.title}</DialogTitle>
              <DialogDescription>Pinjaman {loan.employee_name} · sisa pokok {formatRupiah(summary.outstanding_principal)}</DialogDescription>
            </DialogHeader>
            <div className={`rounded-lg border p-4 text-sm ${config.destructive ? "border-destructive/30 bg-destructive/5" : "border-border bg-muted/40"}`}>
              <p className="mb-2 font-medium text-foreground">Yang akan terjadi</p>
              <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
                {config.consequence(data).map((line) => <li key={line}>{line}</li>)}
              </ul>
            </div>
            {action === "postpone" && (
              <Field id="a-months" label="Tunda berapa bulan">
                <Input id="a-months" inputMode="numeric" value={months} onChange={(e) => setMonths(e.target.value.replace(/\D/g, ""))} className="max-w-40 bg-card" />
              </Field>
            )}
            {config.needsReason && (
              <Field id="a-reason" label="Alasan" hint={trimmed < MIN_REASON ? `Minimal ${MIN_REASON} karakter (${trimmed} / ${MIN_REASON}).` : `${reason.length} / ${MAX_REASON}`}>
                <Textarea id="a-reason" maxLength={MAX_REASON} value={reason} onChange={(e) => setReason(e.target.value)} className="bg-card" />
              </Field>
            )}
            <FormError message={error} />
            <DialogFooter>
              <Button type="button" variant="outline" onClick={onClose}>Batal</Button>
              <Button type="submit" variant={config.destructive ? "destructive" : "default"} disabled={submitting}>{submitting ? "Memproses..." : config.submit}</Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
