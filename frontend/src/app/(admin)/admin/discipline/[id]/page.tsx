"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadFile } from "@/lib/download";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { DISCIPLINE_KIND, DISCIPLINE_STATE } from "@/components/app/discipline-meta";
import { Badge } from "@/components/ui/badge";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";

interface Detail {
  id: string;
  employee_id: string;
  employee_name: string;
  kind: string;
  document_number: string;
  issued_date: string;
  valid_until: string;
  violation: string;
  revoke_reason: string;
  state: string;
  created_by: string;
  created_at: string;
}

export default function DisciplineDetailPage() {
  const { id } = useParams<{ id: string }>();
  const canManage = can(getAuthUser(), P.irManage);
  const [d, setD] = useState<Detail | null>(null);
  const [missing, setMissing] = useState(false);
  const [dialog, setDialog] = useState(false);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => apiFetch<Detail>(`/api/admin/discipline/${id}`).then(setD).catch(() => setMissing(true)), [id]);

  useEffect(() => {
    load();
  }, [load]);

  const revoke = async () => {
    setBusy(true);
    try {
      await apiFetch(`/api/admin/discipline/${id}/revoke`, { method: "POST", body: JSON.stringify({ reason }) });
      toast.success("Tindakan disiplin dicabut");
      setDialog(false);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mencabut");
    } finally {
      setBusy(false);
    }
  };

  if (missing) return <p className="text-sm text-muted-foreground">Data tidak ditemukan.</p>;
  if (!d) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const st = DISCIPLINE_STATE[d.state] ?? DISCIPLINE_STATE.expired;

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{DISCIPLINE_KIND[d.kind] ?? d.kind}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{d.employee_name} · {d.employee_id}{d.document_number ? ` · ${d.document_number}` : ""}</p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge>
            <Button variant="outline" size="sm" className="h-8 text-sm bg-card" onClick={() => downloadFile(`/api/admin/discipline/${id}/letter`, `surat-${d.kind}-${d.employee_id}.pdf`).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh surat"))}>Unduh surat</Button>
            <Button asChild variant="outline" size="sm" className="h-8 text-sm bg-card"><Link href={`/admin/employees/${encodeURIComponent(d.employee_id)}`}>Profil karyawan</Link></Button>
            {canManage && d.state !== "revoked" && (
              <Button variant="outline" size="sm" onClick={() => setDialog(true)} className="h-8 text-sm bg-card text-destructive border-destructive/30 hover:bg-destructive/10">Cabut</Button>
            )}
          </div>
        </div>
      </section>
      <div className="rounded-xl border border-border bg-card p-5">
        <dl className="grid grid-cols-1 sm:grid-cols-3 gap-x-8 gap-y-5">
          <div><dt className="text-sm text-muted-foreground">Diterbitkan</dt><dd className="mt-0.5 text-sm text-foreground">{formatTanggal(d.issued_date)}</dd></div>
          <div><dt className="text-sm text-muted-foreground">Berlaku sampai</dt><dd className="mt-0.5 text-sm text-foreground">{formatTanggal(d.valid_until)}</dd></div>
          {d.revoke_reason && <div><dt className="text-sm text-muted-foreground">Alasan pencabutan</dt><dd className="mt-0.5 text-sm text-foreground">{d.revoke_reason}</dd></div>}
          <div className="sm:col-span-3"><dt className="text-sm text-muted-foreground">Uraian pelanggaran</dt><dd className="mt-0.5 text-sm text-foreground whitespace-pre-wrap">{d.violation}</dd></div>
        </dl>
      </div>
      <Dialog open={dialog} onOpenChange={setDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Cabut tindakan disiplin?</DialogTitle>
            <DialogDescription>Tindakan tidak lagi dihitung dalam eskalasi. Alasan pencabutan dicatat dan tindakan ini tidak dapat dibatalkan.</DialogDescription>
          </DialogHeader>
          <div className="space-y-2"><Label htmlFor="revoke-reason">Alasan</Label><Textarea id="revoke-reason" value={reason} onChange={(e) => setReason(e.target.value)} /></div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialog(false)}>Batal</Button>
            <Button disabled={busy || !reason.trim()} onClick={revoke} className="bg-destructive hover:bg-destructive/90 text-white">Cabut</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <CustomValuesCard entity="discipline" recordId={id} />
    </div>
  );
}
