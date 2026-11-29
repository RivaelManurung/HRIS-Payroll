"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { RATING_LABEL, RECOMMENDATION } from "@/components/app/recruitment-meta";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

interface Criterion {
  id: string;
  name: string;
  score: number;
  is_active: boolean;
}

interface Detail {
  candidate: string;
  posting: string;
  scheduled_at: string;
  interviewer: string;
  score: string;
  recommendation: string;
  feedback: string;
  peers?: Array<{ interviewer: string; score: string; recommendation: string; feedback: string }>;
  criteria: Criterion[];
}

interface ScorecardProps {
  id: string;
  /** "/api/admin/recruitment" for HR or "/api/portal" for an assigned interviewer. */
  base: string;
  back: string;
  canEdit: boolean;
}

export function InterviewScorecard({ id, base, back, canEdit }: ScorecardProps) {
  const router = useRouter();
  const canManage = canEdit;
  const [d, setD] = useState<Detail | null>(null);
  const [scores, setScores] = useState<Record<string, number>>({});
  const [recommendation, setRecommendation] = useState("");
  const [feedback, setFeedback] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<Detail>(`${base}/interviews/${id}`).then((r) => {
      setD(r);
      setScores(Object.fromEntries(r.criteria.filter((c) => c.score > 0).map((c) => [c.id, c.score])));
      setRecommendation(r.recommendation);
      setFeedback(r.feedback);
    }).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat interview"));
  }, [id, base]);

  if (!d) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const active = d.criteria.filter((c) => c.is_active);
  const rated = active.filter((c) => scores[c.id]);
  const average = rated.length === active.length && active.length > 0 ? active.reduce((sum, c) => sum + scores[c.id], 0) / active.length : null;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (rated.length < active.length) return setError("Semua kriteria harus dinilai.");
    if (!recommendation) return setError("Pilih rekomendasi pewawancara.");
    setSubmitting(true);
    try {
      await apiFetch(`${base}/interviews/${id}/score`, { method: "PUT", body: JSON.stringify({ scores, recommendation, feedback }) });
      toast.success("Penilaian disimpan");
      router.push(back);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan penilaian");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Penilaian Interview</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 sm:grid-cols-4 gap-x-8 gap-y-4">
          <div><p className="text-sm text-muted-foreground">Kandidat</p><p className="text-sm font-medium text-foreground">{d.candidate}</p></div>
          <div><p className="text-sm text-muted-foreground">Lowongan</p><p className="text-sm text-foreground">{d.posting}</p></div>
          <div><p className="text-sm text-muted-foreground">Jadwal</p><p className="text-sm text-foreground">{d.scheduled_at}</p></div>
          <div><p className="text-sm text-muted-foreground">Pewawancara</p><p className="text-sm text-foreground">{d.interviewer}</p></div>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Penilaian per kriteria</CardTitle></CardHeader>
        <CardContent className="divide-y divide-border">
          {d.criteria.map((c) => (
            <div key={c.id} className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0">
              <div className="min-w-48">
                <p className="text-sm font-medium text-foreground">{c.name}</p>
                <p className="text-sm text-muted-foreground">{scores[c.id] ? RATING_LABEL[scores[c.id]] : "Belum dinilai"}{!c.is_active ? " (kriteria nonaktif)" : ""}</p>
              </div>
              <div role="radiogroup" aria-label={`Nilai ${c.name}`} className="flex gap-1.5">
                {[1, 2, 3, 4, 5].map((n) => (
                  <Button
                    key={n}
                    type="button"
                    role="radio"
                    aria-checked={scores[c.id] === n}
                    aria-label={`${n} - ${RATING_LABEL[n]}`}
                    disabled={!canManage || !c.is_active}
                    variant={scores[c.id] === n ? "default" : "outline"}
                    onClick={() => setScores((cur) => ({ ...cur, [c.id]: n }))}
                    className={`size-10 ${scores[c.id] === n ? "bg-primary text-primary-foreground hover:bg-primary/90" : "bg-card"}`}
                  >
                    {n}
                  </Button>
                ))}
              </div>
            </div>
          ))}
          {d.criteria.length === 0 && <p className="py-4 text-sm text-muted-foreground">Belum ada kriteria penilaian. Tambahkan di Interview, Kriteria penilaian.</p>}
        </CardContent>
      </Card>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="iv-avg" label="Skor akhir (rata-rata)"><p id="iv-avg" className="h-9 flex items-center text-sm font-medium text-foreground">{average === null ? "Lengkapi semua kriteria" : `${average.toLocaleString("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 2 })} / 5`}</p></Field>
          <Field id="iv-rec" label="Rekomendasi">
            <Select value={recommendation} onValueChange={setRecommendation} disabled={!canManage}>
              <SelectTrigger id="iv-rec" className="bg-card"><SelectValue placeholder="Pilih rekomendasi" /></SelectTrigger>
              <SelectContent>{Object.entries(RECOMMENDATION).map(([v, s]) => <SelectItem key={v} value={v}>{s.label}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <div className="md:col-span-2"><Field id="iv-fb" label="Masukan"><Textarea id="iv-fb" value={feedback} onChange={(e) => setFeedback(e.target.value)} disabled={!canManage} /></Field></div>
        </CardContent>
      </Card>
      {d.peers && d.peers.length > 0 && (
        <Card>
          <CardHeader><CardTitle>Nilai pewawancara lain</CardTitle></CardHeader>
          <CardContent className="space-y-3 text-sm">
            {d.peers.map((p, i) => (
              <div key={i} className="rounded-lg border border-border px-3 py-2">
                <p className="font-medium text-foreground">{p.interviewer} · {Number(p.score).toLocaleString("id-ID", { maximumFractionDigits: 2 })} / 5 · {RECOMMENDATION[p.recommendation]?.label ?? p.recommendation}</p>
                {p.feedback && <p className="mt-1 whitespace-pre-wrap text-muted-foreground">{p.feedback}</p>}
              </div>
            ))}
          </CardContent>
        </Card>
      )}
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Kembali ke daftar</Button>
        {canManage && <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Penilaian"}</Button>}
      </div>
    </form>
  );
}
