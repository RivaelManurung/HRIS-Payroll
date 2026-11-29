"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { CONTRACT_STATE, CONTRACT_TYPE } from "@/components/app/contract-meta";
import { DatePicker } from "@/components/app/date-picker";
import { Badge } from "@/components/ui/badge";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";

interface Contract {
  id: string;
  employee_id: string;
  employee_name: string;
  contract_type: string;
  contract_number: string;
  start_date: string;
  end_date: string;
  end_reason: string;
  notes: string;
  state: string;
  days_left: number | null;
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 text-sm text-foreground">{value || "-"}</dd>
    </div>
  );
}

export default function ContractDetailPage() {
  const { id } = useParams<{ id: string }>();
  const canManage = can(getAuthUser(), P.contractsManage);
  const [c, setC] = useState<Contract | null>(null);
  const [missing, setMissing] = useState(false);
  const [dialog, setDialog] = useState(false);
  const [endDate, setEndDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => apiFetch<Contract>(`/api/admin/contracts/${id}`).then(setC).catch(() => setMissing(true)), [id]);

  useEffect(() => {
    load();
  }, [load]);

  const end = async () => {
    setBusy(true);
    try {
      await apiFetch(`/api/admin/contracts/${id}/end`, { method: "POST", body: JSON.stringify({ end_date: endDate, reason }) });
      toast.success("Kontrak diakhiri");
      setDialog(false);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mengakhiri kontrak");
    } finally {
      setBusy(false);
    }
  };

  if (missing) return <p className="text-sm text-muted-foreground">Kontrak tidak ditemukan.</p>;
  if (!c) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const st = CONTRACT_STATE[c.state] ?? CONTRACT_STATE.ended;

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{c.employee_name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{CONTRACT_TYPE[c.contract_type] ?? c.contract_type} · {c.employee_id}</p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge>
            <Button asChild variant="outline" size="sm" className="h-8 text-sm bg-card"><Link href={`/admin/employees/${encodeURIComponent(c.employee_id)}`}>Profil karyawan</Link></Button>
            {canManage && c.state !== "ended" && (
              <Button variant="outline" size="sm" onClick={() => setDialog(true)} className="h-8 text-sm bg-card text-destructive border-destructive/30 hover:bg-destructive/10">Akhiri kontrak</Button>
            )}
          </div>
        </div>
      </section>

      <div className="rounded-xl border border-border bg-card p-5">
        <dl className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-x-8 gap-y-5">
          <Field label="Nomor kontrak" value={c.contract_number} />
          <Field label="Mulai" value={formatTanggal(c.start_date)} />
          <Field label="Berakhir" value={c.end_date ? formatTanggal(c.end_date) : "Tanpa batas"} />
          <Field label="Sisa waktu" value={c.days_left === null ? "-" : `${c.days_left} hari`} />
          <Field label="Catatan" value={c.notes} />
          {c.end_reason && <Field label="Alasan berakhir" value={c.end_reason} />}
        </dl>
      </div>

      <Dialog open={dialog} onOpenChange={setDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Akhiri kontrak lebih awal?</DialogTitle>
            <DialogDescription>Tanggal berakhir diubah dan alasannya dicatat. Tindakan ini tidak dapat dibatalkan.</DialogDescription>
          </DialogHeader>
          <div className="space-y-4">
            <div className="space-y-2"><Label htmlFor="end-date">Tanggal berakhir</Label><DatePicker id="end-date" value={endDate} onChange={setEndDate} /></div>
            <div className="space-y-2"><Label htmlFor="end-reason">Alasan</Label><Textarea id="end-reason" value={reason} onChange={(e) => setReason(e.target.value)} /></div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialog(false)}>Batal</Button>
            <Button disabled={busy || !reason.trim()} onClick={end} className="bg-destructive hover:bg-destructive/90 text-white">Akhiri Kontrak</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <CustomValuesCard entity="contract" recordId={id} />
    </div>
  );
}
