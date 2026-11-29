"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { downloadFile } from "@/lib/download";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { KIND_LABEL, decideRequest, type ApprovalKind, type ApprovalRequest } from "@/lib/approvals";
import { ReasonAction } from "@/components/app/recruitment-decision";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";

interface HistoryEntry {
  action: string;
  actor: string;
  at: string;
}

interface Detail {
  request: ApprovalRequest;
  history: HistoryEntry[];
  attachment: string;
  can_decide: boolean;
  can_cancel: boolean;
}

const ACTION_LABEL: Record<string, string> = {
  SUBMIT_REQUEST: "Diajukan",
  CANCEL_REQUEST: "Dibatalkan oleh pengaju",
  DECIDE_REQUEST: "Diputuskan",
};

const MIN_REASON = 10;
const MAX_NOTE = 500;

const CONSEQUENCE: Partial<Record<ApprovalKind, { approve: string; reject: string }>> = {
  leave: { approve: "Saldo cuti karyawan langsung dikurangi sesuai jumlah hari dan keputusan tidak dapat diubah.", reject: "Saldo cuti tidak berubah dan keputusan tidak dapat diubah." },
  overtime: { approve: "Lembur masuk ke input variabel payroll periode berjalan dan dibayarkan bersama gaji. Keputusan tidak dapat diubah.", reject: "Lembur tidak dibayarkan dan keputusan tidak dapat diubah." },
  reimbursement: { approve: "Klaim dibayarkan bersama gaji sebagai penggantian non-pajak. Keputusan tidak dapat diubah.", reject: "Klaim tidak dibayarkan dan keputusan tidak dapat diubah." },
};

const STATUS_LABEL: Record<string, string> = { pending: "Menunggu", approved: "Disetujui", rejected: "Ditolak", cancelled: "Dibatalkan" };

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 text-sm text-foreground">{value || "-"}</dd>
    </div>
  );
}

export default function RequestDetailPage() {
  const { kind, id } = useParams<{ kind: ApprovalKind; id: string }>();
  const router = useRouter();
  const [data, setData] = useState<Detail | null>(null);
  const [missing, setMissing] = useState(false);
  const [rejecting, setRejecting] = useState(false);
  const [approving, setApproving] = useState(false);
  const [note, setNote] = useState("");
  const [approveNote, setApproveNote] = useState("");
  const [busy, setBusy] = useState(false);

  const load = () =>
    apiFetch<Detail>(`/api/requests/${kind}/${id}`).then(setData).catch(() => setMissing(true));

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [kind, id]);

  const decide = async (decision: "approve" | "reject") => {
    setBusy(true);
    try {
      await decideRequest(kind, id, decision, (decision === "reject" ? note : approveNote).trim());
      toast.success(decision === "approve" ? "Pengajuan disetujui" : "Pengajuan ditolak");
      setRejecting(false);
      setApproving(false);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyimpan keputusan");
    } finally {
      setBusy(false);
    }
  };

  if (missing) {
    return (
      <div className="space-y-4">
        <Button variant="outline" size="sm" className="bg-card" onClick={() => router.back()}>Kembali</Button>
        <p className="text-sm text-muted-foreground">Pengajuan tidak ditemukan atau Anda tidak berhak melihatnya.</p>
      </div>
    );
  }
  if (!data) return <p className="text-sm text-muted-foreground">Memuat...</p>;

  const r = data.request;
  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{KIND_LABEL[r.kind]} · {r.label}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{r.employee_name} · {r.employee_id}</p>
          </div>
          <Badge variant="outline" className="bg-card text-sm font-medium">{STATUS_LABEL[r.status] ?? r.status}</Badge>
        </div>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div className="lg:col-span-2 rounded-xl border border-border bg-card p-5">
          <h3 className="text-sm font-medium text-foreground">Rincian</h3>
          <dl className="mt-4 grid grid-cols-1 sm:grid-cols-2 gap-x-8 gap-y-5">
            <Field label="Diajukan" value={formatTanggal(r.submitted_at)} />
            {r.kind === "leave" && <Field label="Periode cuti" value={`${formatTanggal(r.start_date)} - ${formatTanggal(r.end_date)} (${r.days} hari)`} />}
            {r.kind === "overtime" && <Field label="Tanggal dan durasi" value={`${formatTanggal(r.start_date)}, ${r.hours} jam`} />}
            {r.kind === "reimbursement" && <Field label="Nominal" value={formatRupiah(r.amount)} />}
            <Field label="Keterangan" value={r.detail} />
            {r.note && <Field label="Catatan keputusan" value={r.note} />}
            {data.attachment && (
              <div>
                <dt className="text-sm text-muted-foreground">Lampiran</dt>
                <dd className="mt-0.5">
                  <Button variant="outline" size="sm" className="h-8 bg-card" onClick={() => downloadFile(`/api/requests/leave/${id}/attachment`, data.attachment).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh lampiran"))}>{data.attachment}</Button>
                </dd>
              </div>
            )}
          </dl>
          {data.can_decide && (
            <div className="mt-6 flex justify-end gap-2 border-t border-border pt-4">
              <Button variant="outline" disabled={busy} onClick={() => setRejecting(true)} className="text-destructive border-destructive/30 hover:bg-destructive/10">Tolak</Button>
              <Button disabled={busy} onClick={() => setApproving(true)} className="bg-success hover:bg-success/90 text-white">Setujui</Button>
            </div>
          )}
          {data.can_cancel && (
            <div className="mt-6 border-t border-border pt-4">
              <ReasonAction
                id="cancel-request"
                title="Alasan pembatalan"
                label="Batalkan pengajuan"
                description="Wajib diisi dan dicatat."
                confirmTitle="Batalkan pengajuan?"
                confirmText="Pengajuan ditarik dan tidak dapat dibuka kembali. Ajukan ulang bila masih diperlukan."
                confirmLabel="Batalkan pengajuan"
                endpoint={`/api/portal/requests/${kind}/${id}/cancel`}
                body={(reason) => ({ reason })}
                onDone={load}
              />
            </div>
          )}
          {!data.can_decide && !data.can_cancel && r.status === "pending" && <p className="mt-6 border-t border-border pt-4 text-sm text-muted-foreground">Anda tidak dapat memutuskan pengajuan ini. Pengajuan milik sendiri atau di luar cakupan Anda diputuskan oleh orang lain.</p>}
        </div>

        <div className="rounded-xl border border-border bg-card p-5">
          <h3 className="text-sm font-medium text-foreground">Riwayat</h3>
          <ol className="mt-4 space-y-4">
            {data.history.map((h, i) => (
              <li key={i} className="border-l-2 border-warning/30 pl-3">
                <p className="text-sm text-foreground">{ACTION_LABEL[h.action] ?? h.action}</p>
                <p className="text-sm text-muted-foreground">{h.actor} · {formatTanggal(h.at)}</p>
              </li>
            ))}
            {data.history.length === 0 && <li className="text-sm text-muted-foreground">Belum ada riwayat.</li>}
          </ol>
          <Button asChild variant="ghost" size="sm" className="mt-4 -ml-2 h-8 text-sm text-muted-foreground">
            <Link href={`/admin/employees/${encodeURIComponent(r.employee_id)}`}>Profil karyawan →</Link>
          </Button>
        </div>
      </div>

      <Dialog open={approving} onOpenChange={setApproving}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Setujui pengajuan?</DialogTitle>
            <DialogDescription>{CONSEQUENCE[r.kind]?.approve ?? "Keputusan tidak dapat diubah setelah disimpan."}</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="approve-note">Catatan (opsional)</Label>
            <Textarea id="approve-note" maxLength={MAX_NOTE} value={approveNote} onChange={(e) => setApproveNote(e.target.value)} />
            <p className="text-sm text-muted-foreground">{approveNote.length} / {MAX_NOTE}</p>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setApproving(false)}>Kembali</Button>
            <Button disabled={busy} onClick={() => decide("approve")} className="bg-success hover:bg-success/90 text-white">Setujui Pengajuan</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={rejecting} onOpenChange={setRejecting}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Tolak pengajuan?</DialogTitle>
            <DialogDescription>{CONSEQUENCE[r.kind]?.reject ?? "Keputusan tidak dapat diubah setelah disimpan."} Alasan dikirim ke {r.employee_name} sebagai notifikasi.</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="reject-note">Alasan penolakan</Label>
            <Textarea id="reject-note" maxLength={MAX_NOTE} value={note} onChange={(e) => setNote(e.target.value)} />
            <p className={`text-sm ${note.trim().length > 0 && note.trim().length < MIN_REASON ? "text-destructive" : "text-muted-foreground"}`}>
              {note.trim().length < MIN_REASON ? `Minimal ${MIN_REASON} karakter (${note.trim().length} / ${MIN_REASON}).` : `${note.length} / ${MAX_NOTE}`}
            </p>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRejecting(false)}>Kembali</Button>
            <Button disabled={note.trim().length < MIN_REASON || busy} onClick={() => decide("reject")} className="bg-destructive hover:bg-destructive/90 text-white">Tolak Pengajuan</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
