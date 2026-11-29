"use client";

import { useCallback, useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { downloadFile } from "@/lib/download";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { post } from "@/lib/use-list";
import { OFFER_STATUS, statusOf } from "@/components/app/recruitment-meta";
import { MAX_REASON, MIN_REASON, reasonHint } from "@/components/app/recruitment-decision";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

interface Step {
  position: number;
  label: string;
  status: string;
  note: string;
  decided_by: string;
  decided_at: string;
}

interface Offer {
  id: string;
  candidate: string;
  email: string;
  posting: string;
  department: string;
  monthly_salary: string;
  start_date: string;
  status: string;
  letter_number: string;
  created_by: string;
  created_at: string;
  response_category: string;
  response_note: string;
  responded_by: string;
  responded_at: string;
  steps: Step[];
  can_decide: boolean;
}

const DECLINE_CATEGORY: Record<string, string> = {
  salary: "Gaji tidak sesuai harapan",
  competing_offer: "Menerima tawaran perusahaan lain",
  personal: "Alasan pribadi atau keluarga",
  role_mismatch: "Posisi tidak sesuai",
  other: "Lainnya",
};

const STEP_LABEL: Record<string, string> = { pending: "Menunggu", approved: "Disetujui", rejected: "Ditolak" };
type Outcome = "accepted" | "declined" | "cancelled" | "sent";

const CONSEQUENCE: Record<Outcome, { title: string; text: string; confirm: string }> = {
  sent: { title: "Kirim penawaran?", text: "Penawaran dianggap diberikan kepada kandidat dan tidak dapat diubah lagi. Pastikan surat penawaran sudah diperiksa.", confirm: "Kirim" },
  accepted: { title: "Catat penawaran diterima?", text: "Tanggapan kandidat tercatat bersama nama Anda dan tidak dapat diubah. Kandidat kemudian dapat dipindah ke tahap Diterima dan dibuatkan data karyawan.", confirm: "Catat diterima" },
  declined: { title: "Catat penawaran ditolak?", text: "Penawaran ditutup dan tidak dapat dibuka kembali. Penawaran baru harus dibuat bila kandidat berubah pikiran. Alasan tercatat dan ikut dipakai untuk evaluasi rekrutmen.", confirm: "Catat ditolak" },
  cancelled: { title: "Batalkan penawaran?", text: "Penawaran ditarik dan tidak dapat dibuka kembali. Alasan pembatalan tercatat.", confirm: "Batalkan penawaran" },
};

export default function OfferDetailPage() {
  const { id } = useParams<{ id: string }>();
  const user = getAuthUser();
  const canManage = can(user, P.recruitmentManage);
  const canApprove = can(user, P.recruitmentApprove);
  const [o, setO] = useState<Offer | null>(null);
  const [response, setResponse] = useState<"accepted" | "declined">("accepted");
  const [category, setCategory] = useState("");
  const [note, setNote] = useState("");
  const [cancelNote, setCancelNote] = useState("");
  const [rejectNote, setRejectNote] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<Outcome | "reject-approval" | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => apiFetch<Offer>(`/api/admin/recruitment/offers/${id}`).then(setO).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat penawaran")), [id]);
  useEffect(() => {
    load();
  }, [load]);

  if (!o) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const st = statusOf(OFFER_STATUS, o.status);
  const governed = o.steps.length > 0;
  const approved = governed && o.steps.every((s) => s.status === "approved");
  const pendingApproval = governed && !approved && o.status === "draft";
  const canSend = o.status === "draft" && (governed ? approved && canManage : canApprove);

  const validateResponse = (): string | null => {
    if (response === "declined" && !category) return "Pilih kategori alasan kandidat menolak.";
    if (response === "declined" && note.trim().length < MIN_REASON) return `Alasan penolakan wajib diisi (minimal ${MIN_REASON} karakter).`;
    return null;
  };

  const run = async (action: Outcome | "reject-approval") => {
    setBusy(true);
    let ok = false;
    if (action === "reject-approval") ok = await post(`/api/admin/recruitment/approvals/offer/${id}/decide`, { decision: "reject", note: rejectNote });
    else if (action === "sent") ok = await post(`/api/admin/recruitment/offers/${id}/move`, { status: "sent" });
    else if (action === "cancelled") ok = await post(`/api/admin/recruitment/offers/${id}/move`, { status: "cancelled", note: cancelNote });
    else ok = await post(`/api/admin/recruitment/offers/${id}/move`, { status: action, category: action === "declined" ? category : "", note });
    setBusy(false);
    setConfirm(null);
    if (ok) await load();
  };

  const approve = async () => {
    if (await post(`/api/admin/recruitment/approvals/offer/${id}/decide`, { decision: "approve" })) await load();
  };

  const askResponse = () => {
    const problem = validateResponse();
    setError(problem);
    if (!problem) setConfirm(response);
  };

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{o.candidate}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{o.posting.replace(/^Lowongan /, "")} · {o.department || "Tanpa departemen"} · {o.letter_number}</p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`font-medium ${st.className}`}>{st.label}</Badge>
            {o.status !== "cancelled" && (
              <Button variant="outline" size="sm" className="h-8 bg-card" onClick={() => downloadFile(`/api/admin/recruitment/offers/${id}/letter`, `surat-penawaran-${o.letter_number.replace(/\//g, "-")}.pdf`).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh surat"))}>Unduh surat</Button>
            )}
          </div>
        </div>
      </section>

      <Card>
        <CardContent className="p-5 grid grid-cols-1 sm:grid-cols-4 gap-x-8 gap-y-4">
          <div><p className="text-xs text-muted-foreground">Gaji pokok per bulan</p><p className="text-sm font-medium text-foreground">{formatRupiah(Number(o.monthly_salary))}</p></div>
          <div><p className="text-xs text-muted-foreground">Mulai bekerja</p><p className="text-sm text-foreground">{formatTanggal(o.start_date)}</p></div>
          <div><p className="text-xs text-muted-foreground">Email kandidat</p><p className="text-sm text-foreground">{o.email}</p></div>
          <div><p className="text-xs text-muted-foreground">Dibuat</p><p className="text-sm text-foreground">{o.created_by}, {o.created_at}</p></div>
        </CardContent>
      </Card>

      {governed && (
        <Card>
          <CardHeader><CardTitle>Persetujuan internal</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            {o.steps.map((s) => (
              <div key={s.position} className="flex flex-wrap items-start justify-between gap-2 text-sm">
                <div><p className="font-medium text-foreground">{s.position}. {s.label}</p>{s.note && <p className="text-muted-foreground">{s.note}</p>}</div>
                <div className="text-right"><p className="text-foreground">{STEP_LABEL[s.status] ?? s.status}</p>{s.decided_by && <p className="text-muted-foreground">{s.decided_by}, {s.decided_at}</p>}</div>
              </div>
            ))}
            {pendingApproval && o.can_decide && (
              <div className="space-y-3 border-t border-border pt-3">
                <Field id="a-note" label="Alasan bila menolak" hint={reasonHint(rejectNote)}><Textarea id="a-note" maxLength={MAX_REASON} value={rejectNote} onChange={(e) => setRejectNote(e.target.value)} /></Field>
                <div className="flex gap-2">
                  <Button onClick={approve} className="">Setujui tahap ini</Button>
                  <Button variant="outline" disabled={rejectNote.trim().length < MIN_REASON} onClick={() => setConfirm("reject-approval")} className="bg-card text-destructive border-destructive/30">Tolak penawaran</Button>
                </div>
              </div>
            )}
          </CardContent>
        </Card>
      )}

      {(o.status === "accepted" || o.status === "declined" || o.status === "cancelled") && (
        <Card>
          <CardHeader><CardTitle>{o.status === "accepted" ? "Penawaran diterima" : o.status === "declined" ? "Penawaran ditolak kandidat" : "Penawaran dibatalkan"}</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {o.response_category && <p><span className="text-muted-foreground">Kategori: </span>{DECLINE_CATEGORY[o.response_category] ?? o.response_category}</p>}
            <p><span className="text-muted-foreground">Keterangan: </span>{o.response_note || "-"}</p>
            <p className="text-muted-foreground">Dicatat oleh {o.responded_by || "-"}{o.responded_at ? `, ${o.responded_at}` : ""}</p>
          </CardContent>
        </Card>
      )}

      {pendingApproval && !o.can_decide && <p className="text-sm text-muted-foreground">Penawaran belum dapat dikirim sampai seluruh tahap persetujuan internal selesai.</p>}

      {canSend && (
        <Card>
          <CardHeader><CardTitle>Kirim penawaran</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            <p className="text-sm text-muted-foreground">Setelah dikirim, isi penawaran tidak dapat diubah. Unduh dan periksa suratnya lebih dulu.</p>
            <Button onClick={() => setConfirm("sent")} className="">Kirim penawaran</Button>
          </CardContent>
        </Card>
      )}

      {o.status === "sent" && canManage && (
        <Card>
          <CardHeader><CardTitle>Tanggapan kandidat</CardTitle></CardHeader>
          <CardContent className="space-y-4">
            <Field id="r-type" label="Kandidat">
              <Select value={response} onValueChange={(v) => { setResponse(v as "accepted" | "declined"); setError(null); }}>
                <SelectTrigger id="r-type" className="bg-card md:w-72"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="accepted">Menerima penawaran</SelectItem>
                  <SelectItem value="declined">Menolak penawaran</SelectItem>
                </SelectContent>
              </Select>
            </Field>
            {response === "declined" && (
              <Field id="r-cat" label="Kategori alasan">
                <Select value={category} onValueChange={setCategory}>
                  <SelectTrigger id="r-cat" className="bg-card md:w-72"><SelectValue placeholder="Pilih kategori" /></SelectTrigger>
                  <SelectContent>{Object.entries(DECLINE_CATEGORY).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
            )}
            <Field id="r-note" label={response === "declined" ? "Alasan penolakan" : "Keterangan (opsional)"} hint={response === "declined" ? `Wajib diisi, dipakai untuk evaluasi rekrutmen. ${reasonHint(note)}` : "Misalnya syarat tambahan yang disepakati atau tanggal konfirmasi."}>
              <Textarea id="r-note" maxLength={MAX_REASON} value={note} onChange={(e) => setNote(e.target.value)} />
            </Field>
            <FormError message={error} />
            <Button onClick={askResponse} className={response === "declined" ? "bg-destructive hover:bg-destructive/90 text-white" : "bg-primary hover:bg-primary/90 text-primary-foreground"}>
              {response === "declined" ? "Catat penolakan" : "Catat penerimaan"}
            </Button>
          </CardContent>
        </Card>
      )}

      {(o.status === "draft" || o.status === "sent") && canManage && (
        <Card>
          <CardHeader><CardTitle>Batalkan penawaran</CardTitle></CardHeader>
          <CardContent className="space-y-3">
            <Field id="c-note" label="Alasan pembatalan" hint={`Wajib diisi. Penawaran yang dibatalkan tidak dapat dibuka kembali. ${reasonHint(cancelNote)}`}><Textarea id="c-note" maxLength={MAX_REASON} value={cancelNote} onChange={(e) => setCancelNote(e.target.value)} /></Field>
            <Button variant="outline" disabled={cancelNote.trim().length < MIN_REASON} onClick={() => setConfirm("cancelled")} className="bg-card text-destructive border-destructive/30 hover:bg-destructive/10">Batalkan penawaran</Button>
          </CardContent>
        </Card>
      )}

      <Dialog open={confirm !== null} onOpenChange={(open) => !open && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{confirm === "reject-approval" ? "Tolak penawaran?" : confirm ? CONSEQUENCE[confirm].title : ""}</DialogTitle>
            <DialogDescription>{confirm === "reject-approval" ? "Penawaran dibatalkan dan perlu dibuat ulang bila tetap ingin ditawarkan. Alasan tercatat." : confirm ? CONSEQUENCE[confirm].text : ""}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(null)}>Kembali</Button>
            <Button disabled={busy} onClick={() => confirm && run(confirm)} className={confirm === "accepted" || confirm === "sent" ? "bg-primary hover:bg-primary/90 text-primary-foreground" : "bg-destructive hover:bg-destructive/90 text-white"}>
              {confirm === "reject-approval" ? "Tolak penawaran" : confirm ? CONSEQUENCE[confirm].confirm : ""}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
