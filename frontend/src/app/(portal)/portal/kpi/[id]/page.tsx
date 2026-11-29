"use client";

import { useCallback, useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { ASSIGNMENT_STATUS, CYCLE_STATUS } from "@/lib/kpi-meta";
import { post } from "@/lib/use-list";
import { MAX_REASON, reasonHint } from "@/components/app/recruitment-decision";
import { Field } from "@/components/app/forms/form-parts";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";

interface Item { id: string; indicator: string; unit: string; target_value: number; weight: number; actual_value: number; self_score: number; supervisor_score?: number; comments: string }
interface Result { raw_score: number; final_score: number; penalty_points: number; penalty_detail: string; grade: string; bonus_multiplier: number; bonus_blocked: boolean }
interface Detail {
  id: string; employee_name: string; employee_id: string; cycle: string; template: string; status: string; cycle_status: string; items: Item[];
  can_self: boolean; can_review: boolean; can_calibrate: boolean; calibrated_score: string; calibration_reason: string; result?: Result;
}

interface Row { actual: string; self: string; sup: string; comments: string }
const fmt = (n: number) => n.toLocaleString("id-ID", { maximumFractionDigits: 2 });

export default function KpiAssignmentPage() {
  const { id } = useParams<{ id: string }>();
  const [d, setD] = useState<Detail | null>(null);
  const [rows, setRows] = useState<Record<string, Row>>({});
  const [score, setScore] = useState("");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<Detail>(`/api/portal/kpi/assignments/${id}`);
      setD(res);
      setRows(Object.fromEntries(res.items.map((i) => [i.id, { actual: String(i.actual_value), self: String(i.self_score), sup: String(i.supervisor_score ?? 0), comments: i.comments }])));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Penilaian tidak ditemukan");
    }
  }, [id]);
  useEffect(() => {
    load();
  }, [load]);

  if (!d) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const editing = d.can_self || d.can_review;
  const setRow = (key: string, patch: Partial<Row>) => setRows((cur) => ({ ...cur, [key]: { ...cur[key], ...patch } }));
  const valid = (v: string) => v !== "" && Number.isFinite(Number(v)) && Number(v) >= 0 && Number(v) <= 100;
  const allValid = d.items.every((i) => valid(d.can_self ? rows[i.id]?.self : rows[i.id]?.sup));

  const save = async () => {
    setBusy(true);
    const scores = d.items.map((i) => ({ id: i.id, actual_value: Number(rows[i.id].actual) || 0, self_score: Number(rows[i.id].self), supervisor_score: Number(rows[i.id].sup), comments: rows[i.id].comments }));
    const ok = await post(`/api/portal/kpi/assignments/${id}/${d.can_self ? "self" : "review"}`, { scores }, "PUT");
    setBusy(false);
    if (ok) await load();
  };
  const calibrate = async () => {
    setBusy(true);
    const ok = await post(`/api/admin/kpi/assignments/${id}/calibrate`, { score: Number(score), reason });
    setBusy(false);
    if (ok) await load();
  };

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{d.employee_name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{d.cycle} · {d.template}</p>
          </div>
          <div className="flex gap-2">
            <Badge variant="outline" className="bg-card font-medium">{CYCLE_STATUS[d.cycle_status] ?? d.cycle_status}</Badge>
            <Badge variant="outline" className="bg-card font-medium">{ASSIGNMENT_STATUS[d.status] ?? d.status}</Badge>
          </div>
        </div>
      </section>

      {d.result && (
        <Card>
          <CardHeader><CardTitle>Hasil akhir</CardTitle></CardHeader>
          <CardContent className="p-5 pt-0 grid grid-cols-2 md:grid-cols-4 gap-4">
            <div><p className="text-sm text-muted-foreground">Nilai akhir</p><p className="text-2xl font-semibold tabular-nums text-foreground">{fmt(d.result.final_score)}</p></div>
            <div><p className="text-sm text-muted-foreground">Grade</p><p className="text-2xl font-semibold text-foreground">{d.result.grade}</p></div>
            <div><p className="text-sm text-muted-foreground">Nilai sebelum hukuman</p><p className="text-lg tabular-nums text-foreground">{fmt(d.result.raw_score)}</p></div>
            <div><p className="text-sm text-muted-foreground">Pengali bonus</p><p className="text-lg tabular-nums text-foreground">{d.result.bonus_blocked ? "Ditahan" : `${fmt(d.result.bonus_multiplier)}x`}</p></div>
            {d.result.penalty_points > 0 && (
              <p className="col-span-full rounded-lg border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-sm text-destructive">
                Dikurangi {fmt(d.result.penalty_points)} poin karena tindakan disiplin: {d.result.penalty_detail}.{d.result.bonus_blocked && " Bonus kinerja tidak dibayarkan pada siklus ini."}
              </p>
            )}
          </CardContent>
        </Card>
      )}

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="px-4">Indikator</TableHead><TableHead className="text-right">Target</TableHead><TableHead className="text-right">Bobot</TableHead>
              <TableHead className="text-right">Capaian</TableHead><TableHead className="text-right">Nilai diri</TableHead>
              {(d.can_review || d.items.some((i) => i.supervisor_score !== undefined)) && <TableHead className="text-right">Nilai atasan</TableHead>}
              <TableHead>Catatan</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {d.items.map((i) => {
              const r = rows[i.id];
              const showSup = d.can_review || i.supervisor_score !== undefined;
              return (
                <TableRow key={i.id}>
                  <TableCell className="px-4 font-medium text-foreground">{i.indicator}<span className="ml-1.5 text-sm font-normal text-muted-foreground">({i.unit})</span></TableCell>
                  <TableCell className="text-right tabular-nums">{fmt(i.target_value)}</TableCell>
                  <TableCell className="text-right tabular-nums">{fmt(i.weight)}%</TableCell>
                  <TableCell className="text-right">{d.can_self ? <Input aria-label={`Capaian ${i.indicator}`} inputMode="decimal" value={r?.actual ?? ""} onChange={(e) => setRow(i.id, { actual: e.target.value })} className="ml-auto h-9 w-24 bg-card text-right" /> : <span className="tabular-nums">{fmt(i.actual_value)}</span>}</TableCell>
                  <TableCell className="text-right">{d.can_self ? <Input aria-label={`Nilai diri ${i.indicator}`} inputMode="decimal" value={r?.self ?? ""} onChange={(e) => setRow(i.id, { self: e.target.value })} className="ml-auto h-9 w-20 bg-card text-right" /> : <span className="tabular-nums">{fmt(i.self_score)}</span>}</TableCell>
                  {showSup && <TableCell className="text-right">{d.can_review ? <Input aria-label={`Nilai atasan ${i.indicator}`} inputMode="decimal" value={r?.sup ?? ""} onChange={(e) => setRow(i.id, { sup: e.target.value })} className="ml-auto h-9 w-20 bg-card text-right" /> : <span className="tabular-nums">{fmt(i.supervisor_score ?? 0)}</span>}</TableCell>}
                  <TableCell>{editing ? <Input aria-label={`Catatan ${i.indicator}`} value={r?.comments ?? ""} maxLength={1000} onChange={(e) => setRow(i.id, { comments: e.target.value })} className="h-9 bg-card" /> : i.comments || "-"}</TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
        {editing && (
          <div className="flex items-center justify-between gap-3 border-t border-border px-4 py-3">
            <p className={`text-sm ${allValid ? "text-muted-foreground" : "text-destructive"}`}>{allValid ? "Nilai berkisar 0 sampai 100. Semua indikator wajib diisi." : "Isi semua nilai dengan angka 0 sampai 100."}</p>
            <Button disabled={!allValid || busy} onClick={save} className="">{d.can_self ? "Simpan Penilaian Diri" : "Simpan Penilaian Atasan"}</Button>
          </div>
        )}
      </div>

      {d.calibration_reason && !d.can_calibrate && <p className="rounded-lg border border-border bg-card px-4 py-3 text-sm text-foreground">Dikalibrasi ke {d.calibrated_score}: {d.calibration_reason}</p>}
      {d.can_calibrate && (
        <Card>
          <CardHeader><CardTitle>Kalibrasi nilai</CardTitle></CardHeader>
          <CardContent className="p-5 pt-0 space-y-4">
            <p className="text-sm text-muted-foreground">Hanya bila nilai atasan perlu disesuaikan antar tim. Nilai ini menggantikan nilai berbobot sebelum hukuman SP dihitung. Alasan wajib dan tercatat.</p>
            <div className="grid grid-cols-1 md:grid-cols-[160px_1fr] gap-4">
              <Field id="cal-score" label="Nilai kalibrasi (0-100)"><Input id="cal-score" inputMode="decimal" value={score} onChange={(e) => setScore(e.target.value)} className="bg-card" /></Field>
              <Field id="cal-reason" label="Alasan" hint={reasonHint(reason)}><Textarea id="cal-reason" maxLength={MAX_REASON} value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
            </div>
            <Button disabled={busy || !valid(score) || reason.trim().length < 10} onClick={calibrate} className="">Simpan Kalibrasi</Button>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
