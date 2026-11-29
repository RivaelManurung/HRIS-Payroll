"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { post } from "@/lib/use-list";
import { MAX_REASON, reasonHint } from "@/components/app/recruitment-decision";
import { Field } from "@/components/app/forms/form-parts";
import { RECOMMENDATION, statusOf } from "@/components/app/recruitment-meta";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

interface Next {
  stage: string;
  name: string;
  kind: string;
  note_mode: "none" | "optional" | "required";
  min_length: number;
  allowed: boolean;
}

interface Detail {
  id: string;
  candidate_id: string;
  candidate: string;
  email: string;
  current_title: string;
  posting: string;
  department: string;
  stage: string;
  stage_name: string;
  stage_kind: string;
  reject_reason: string;
  applied_at: string;
  events: Array<{ from: string; to: string; note: string; actor: string; at: string }>;
  interviews: Array<{ id: string; scheduled_at: string; interviewer: string; score: string; recommendation: string }>;
  offers: Array<{ id: string; monthly_salary: string; status: string; letter_number: string }>;
  next: Next[];
}

export default function ApplicationDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [d, setD] = useState<Detail | null>(null);
  const [target, setTarget] = useState("");
  const [note, setNote] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => apiFetch<Detail>(`/api/admin/recruitment/applications/${id}`).then(setD).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat lamaran")), [id]);
  useEffect(() => {
    load();
  }, [load]);

  if (!d) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const option = d.next.find((n) => n.stage === target);
  const trimmed = note.trim().length;
  const noteProblem = option?.note_mode === "required" && trimmed < option.min_length ? `Catatan wajib diisi (minimal ${option.min_length} karakter).` : null;
  const stageName = (key: string) => (key ? d.next.find((n) => n.stage === key)?.name ?? key : "");

  const move = async () => {
    setBusy(true);
    const ok = await post(`/api/admin/recruitment/applications/${id}/move`, { stage: target, note });
    setBusy(false);
    setConfirm(false);
    if (ok) {
      setNote("");
      setTarget("");
      await load();
    }
  };

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{d.candidate}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{d.posting.replace(/^Lowongan /, "")} · {d.department || "Tanpa departemen"} · melamar {d.applied_at}</p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className="bg-card font-medium">{d.stage_name}</Badge>
            <Button asChild variant="outline" size="sm" className="h-8 bg-card"><Link href={`/admin/recruitment/candidates/${d.candidate_id}`}>Profil kandidat</Link></Button>
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div className="lg:col-span-2 space-y-4">
          <Card>
            <CardHeader><CardTitle>Pindahkan tahap</CardTitle></CardHeader>
            <CardContent className="space-y-4">
              {d.next.length === 0 && <p className="text-sm text-muted-foreground">Tidak ada tahap berikutnya. Lamaran ini sudah final.</p>}
              {d.next.length > 0 && (
                <>
                  <Field id="mv-stage" label="Pindahkan ke">
                    <Select value={target} onValueChange={(v) => { setTarget(v); setNote(""); }}>
                      <SelectTrigger id="mv-stage" className="bg-card md:w-80"><SelectValue placeholder="Pilih tahap" /></SelectTrigger>
                      <SelectContent>{d.next.map((n) => <SelectItem key={n.stage} value={n.stage} disabled={!n.allowed}>{n.name}{!n.allowed ? " (tidak ada akses)" : ""}</SelectItem>)}</SelectContent>
                    </Select>
                  </Field>
                  {option && option.note_mode !== "none" && (
                    <Field id="mv-note" label={option.note_mode === "required" ? "Catatan (wajib)" : "Catatan (opsional)"} hint={option.note_mode === "required" ? reasonHint(note).replace("10", String(option.min_length)) : "Dicatat di riwayat lamaran."}>
                      <Textarea id="mv-note" maxLength={MAX_REASON} value={note} onChange={(e) => setNote(e.target.value)} />
                    </Field>
                  )}
                  <Button disabled={!option || Boolean(noteProblem)} onClick={() => setConfirm(true)} className={option?.kind === "rejected" ? "bg-destructive hover:bg-destructive/90 text-white" : "bg-primary hover:bg-primary/90 text-primary-foreground"}>
                    {option ? `Pindahkan ke ${option.name}` : "Pilih tahap"}
                  </Button>
                </>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle>Interview</CardTitle></CardHeader>
            <CardContent className="space-y-2 text-sm">
              {d.interviews.map((i) => {
                const r = i.recommendation ? statusOf(RECOMMENDATION, i.recommendation) : null;
                return (
                  <Link key={i.id} href={`/admin/recruitment/interviews/${i.id}`} className="flex items-center justify-between rounded-lg border border-border px-3 py-2 hover:border-border">
                    <span>{i.scheduled_at} · {i.interviewer}</span>
                    <span>{i.score ? `${Number(i.score).toLocaleString("id-ID", { maximumFractionDigits: 2 })} / 5` : "Belum dinilai"}{r ? ` · ${r.label}` : ""}</span>
                  </Link>
                );
              })}
              {d.interviews.length === 0 && <p className="text-muted-foreground">Belum ada interview.</p>}
            </CardContent>
          </Card>

          {d.offers.length > 0 && (
            <Card>
              <CardHeader><CardTitle>Penawaran</CardTitle></CardHeader>
              <CardContent className="space-y-2 text-sm">
                {d.offers.map((o) => (
                  <Link key={o.id} href={`/admin/recruitment/offers/${o.id}`} className="flex items-center justify-between rounded-lg border border-border px-3 py-2 hover:border-border">
                    <span>{o.letter_number}</span><span>{formatRupiah(Number(o.monthly_salary))} · {o.status}</span>
                  </Link>
                ))}
              </CardContent>
            </Card>
          )}
        </div>

        <Card>
          <CardHeader><CardTitle>Riwayat tahap</CardTitle></CardHeader>
          <CardContent>
            <ol className="space-y-4">
              {d.events.map((e, i) => (
                <li key={i} className="border-l-2 border-warning/30 pl-3">
                  <p className="text-sm text-foreground">{stageName(e.from) ? `${stageName(e.from)} → ` : ""}{stageName(e.to)}</p>
                  {e.note && <p className="text-sm text-muted-foreground whitespace-pre-wrap">{e.note}</p>}
                  <p className="text-sm text-muted-foreground">{e.actor} · {e.at}</p>
                </li>
              ))}
              {d.events.length === 0 && <li className="text-sm text-muted-foreground">Belum ada perpindahan tahap.</li>}
            </ol>
          </CardContent>
        </Card>
      </div>

      <Dialog open={confirm} onOpenChange={setConfirm}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Pindahkan ke {option?.name}?</DialogTitle>
            <DialogDescription>{option?.kind === "rejected" ? "Kandidat ditolak, penawaran yang berjalan dibatalkan, dan tahap ini tidak dapat dibuka kembali." : "Perpindahan tercatat di riwayat bersama nama Anda dan tidak dapat dibatalkan."}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(false)}>Kembali</Button>
            <Button disabled={busy} onClick={move} className={option?.kind === "rejected" ? "bg-destructive hover:bg-destructive/90 text-white" : "bg-primary hover:bg-primary/90 text-primary-foreground"}>Pindahkan</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
