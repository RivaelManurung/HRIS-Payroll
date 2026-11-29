"use client";

import { useCallback, useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { post } from "@/lib/use-list";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { REQUISITION_STATUS, statusOf } from "@/components/app/recruitment-meta";
import { ReasonAction } from "@/components/app/recruitment-decision";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";

interface Requisition {
  id: string;
  title: string;
  department: string;
  headcount: string;
  hired: string;
  monthly_budget: string;
  status: string;
  reason: string;
  decision_note: string;
  created_by: string;
  created_at: string;
  approval_state: string;
}

interface Approval {
  steps: Array<{ position: number; label: string; status: string; note: string; decided_by: string; decided_at: string }>;
  can_decide: boolean;
}

const STEP_LABEL: Record<string, string> = { pending: "Menunggu", approved: "Disetujui", rejected: "Ditolak" };

export default function RequisitionDetailPage() {
  const { id } = useParams<{ id: string }>();
  const user = getAuthUser();
  const canManage = can(user, P.recruitmentManage);
  const canApprove = can(user, P.recruitmentApprove);
  const [r, setR] = useState<Requisition | null>(null);
  const [a, setA] = useState<Approval>({ steps: [], can_decide: false });
  const [approving, setApproving] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const list = await apiFetch<Requisition[]>("/api/admin/recruitment/requisitions");
      setR((list ?? []).find((x) => x.id === id) ?? null);
      setA(await apiFetch<Approval>(`/api/admin/recruitment/approvals/requisition/${id}`));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat requisition");
    }
  }, [id]);
  useEffect(() => {
    load();
  }, [load]);

  if (!r) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const st = statusOf(REQUISITION_STATUS, r.status);
  const governed = a.steps.length > 0;
  const pending = r.status === "draft";
  const mayDecide = pending && (governed ? a.can_decide : canApprove);
  const decideEndpoint = governed ? `/api/admin/recruitment/approvals/requisition/${id}/decide` : `/api/admin/recruitment/requisitions/${id}/move`;

  const approve = async () => {
    setBusy(true);
    const ok = await post(decideEndpoint, governed ? { decision: "approve" } : { status: "approved" });
    setBusy(false);
    setApproving(false);
    if (ok) await load();
  };

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{r.title}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{r.department || "Tanpa departemen"} · dibuat oleh {r.created_by}, {r.created_at}</p>
          </div>
          <Badge variant="outline" className={`font-medium ${st.className}`}>{st.label}</Badge>
        </div>
      </section>

      <Card>
        <CardContent className="p-5 grid grid-cols-1 sm:grid-cols-4 gap-x-8 gap-y-4">
          <div><p className="text-xs text-muted-foreground">Kebutuhan</p><p className="text-sm text-foreground">{r.headcount} orang, terisi {r.hired}</p></div>
          <div><p className="text-xs text-muted-foreground">Anggaran gaji per bulan</p><p className="text-sm text-foreground">{formatRupiah(Number(r.monthly_budget))}</p></div>
          <div><p className="text-xs text-muted-foreground">Total anggaran per bulan</p><p className="text-sm text-foreground">{formatRupiah(Number(r.monthly_budget) * Number(r.headcount))}</p></div>
          <div className="sm:col-span-4"><p className="text-xs text-muted-foreground">Alasan kebutuhan</p><p className="text-sm text-foreground whitespace-pre-wrap">{r.reason || "-"}</p></div>
          {r.decision_note && <div className="sm:col-span-4"><p className="text-xs text-muted-foreground">Catatan keputusan</p><p className="text-sm text-foreground whitespace-pre-wrap">{r.decision_note}</p></div>}
        </CardContent>
      </Card>

      {governed && (
        <Card>
          <CardHeader><CardTitle>Persetujuan berjenjang</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            {a.steps.map((s) => (
              <div key={s.position} className="flex flex-wrap items-start justify-between gap-2 text-sm">
                <div><p className="font-medium text-foreground">{s.position}. {s.label}</p>{s.note && <p className="text-muted-foreground">{s.note}</p>}</div>
                <div className="text-right"><p className="text-foreground">{STEP_LABEL[s.status] ?? s.status}</p>{s.decided_by && <p className="text-muted-foreground">{s.decided_by}, {s.decided_at}</p>}</div>
              </div>
            ))}
          </CardContent>
        </Card>
      )}

      {mayDecide && (
        <Card>
          <CardHeader><CardTitle>Keputusan</CardTitle></CardHeader>
          <CardContent className="space-y-5">
            <div className="space-y-2">
              <p className="text-sm text-muted-foreground">Menyetujui membuka kebutuhan ini sehingga lowongan dapat dipublikasikan dan anggaran terpakai. Keputusan tidak dapat dibatalkan.</p>
              <Button onClick={() => setApproving(true)} className="">Setujui requisition</Button>
            </div>
            <div className="border-t border-border pt-5">
              <ReasonAction
                id="reject"
                title="Alasan penolakan"
                label="Tolak requisition"
                description="Wajib diisi dan dilihat oleh pembuat requisition."
                confirmTitle="Tolak requisition?"
                confirmText="Requisition ditutup sebagai ditolak dan tidak dapat dibuka kembali. Pembuat perlu mengajukan requisition baru."
                confirmLabel="Tolak requisition"
                endpoint={decideEndpoint}
                body={(reason) => (governed ? { decision: "reject", note: reason } : { status: "rejected", note: reason })}
                onDone={load}
              />
            </div>
          </CardContent>
        </Card>
      )}
      {pending && !mayDecide && <p className="text-sm text-muted-foreground">{governed ? "Menunggu persetujuan dari penyetuju yang ditentukan alur. Pembuat requisition tidak dapat menyetujui miliknya sendiri." : "Anda tidak memiliki izin menyetujui requisition."}</p>}

      {r.status === "approved" && canManage && (
        <Card>
          <CardHeader><CardTitle>Tutup requisition</CardTitle></CardHeader>
          <CardContent>
            <ReasonAction
              id="close"
              title="Alasan penutupan"
              label="Tutup requisition"
              description="Misalnya kebutuhan sudah terpenuhi atau dibatalkan."
              confirmTitle="Tutup requisition?"
              confirmText="Seluruh lowongan dari requisition ini ikut ditutup dan tidak dapat dibuka kembali."
              confirmLabel="Tutup requisition"
              endpoint={`/api/admin/recruitment/requisitions/${id}/move`}
              body={(reason) => ({ status: "closed", note: reason })}
              onDone={load}
            />
          </CardContent>
        </Card>
      )}

      <CustomValuesCard entity="requisition" recordId={id} />

      <Dialog open={approving} onOpenChange={setApproving}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Setujui requisition?</DialogTitle>
            <DialogDescription>Lowongan dapat dipublikasikan dan anggaran gaji {formatRupiah(Number(r.monthly_budget) * Number(r.headcount))} per bulan dialokasikan. Keputusan tidak dapat dibatalkan.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setApproving(false)}>Kembali</Button>
            <Button disabled={busy} onClick={approve} className="">Setujui requisition</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
