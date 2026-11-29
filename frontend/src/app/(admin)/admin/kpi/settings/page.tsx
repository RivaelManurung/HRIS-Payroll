"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { DISCIPLINE_PENALTY_LABEL } from "@/lib/kpi-meta";
import { can, P } from "@/lib/roles";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

interface Scale { score_min: string; score_max: string; grade: string; bonus_multiplier: string }
interface Penalty { kind: string; points: string; blocks_bonus: boolean }

const KINDS = ["verbal", "sp1", "sp2", "sp3"];

export default function KpiSettingsPage() {
  const router = useRouter();
  const manage = can(getAuthUser(), P.kpiManage);
  const [scales, setScales] = useState<Scale[]>([]);
  const [penalties, setPenalties] = useState<Penalty[]>([]);
  const [busy, setBusy] = useState("");

  useEffect(() => {
    apiFetch<{ scales: Array<Record<string, number | string>>; penalties: Array<{ kind: string; points: number; blocks_bonus: boolean }> }>("/api/admin/kpi/settings")
      .then((r) => {
        setScales(r.scales.map((s) => ({ score_min: String(s.score_min), score_max: String(s.score_max), grade: String(s.grade), bonus_multiplier: String(s.bonus_multiplier) })));
        setPenalties(KINDS.map((k) => { const p = r.penalties.find((x) => x.kind === k); return { kind: k, points: String(p?.points ?? 0), blocks_bonus: p?.blocks_bonus ?? false }; }));
      })
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat pengaturan"));
  }, []);

  const save = async (which: "scales" | "penalties") => {
    setBusy(which);
    try {
      const body = which === "scales"
        ? { scales: scales.map((s) => ({ score_min: Number(s.score_min), score_max: Number(s.score_max), grade: s.grade, bonus_multiplier: Number(s.bonus_multiplier) })) }
        : { penalties: penalties.map((p) => ({ kind: p.kind, points: Number(p.points), blocks_bonus: p.blocks_bonus })) };
      const res = await apiFetch<{ message: string }>(`/api/admin/kpi/settings/${which}`, { method: "PUT", body: JSON.stringify(body) });
      toast.success(res.message);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal menyimpan");
    } finally {
      setBusy("");
    }
  };
  const setScale = (i: number, patch: Partial<Scale>) => setScales((cur) => cur.map((s, idx) => (idx === i ? { ...s, ...patch } : s)));
  const setPenalty = (i: number, patch: Partial<Penalty>) => setPenalties((cur) => cur.map((p, idx) => (idx === i ? { ...p, ...patch } : p)));

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Skala Nilai dan Hukuman KPI</h2>
      <Card>
        <CardHeader><CardTitle>Skala nilai dan pengali bonus</CardTitle></CardHeader>
        <CardContent className="p-5 pt-0 space-y-3">
          <p className="text-sm text-muted-foreground">Rentang harus menutup 0 sampai 100 tanpa tumpang tindih. Perubahan berlaku untuk finalisasi berikutnya; hasil yang sudah final tidak berubah.</p>
          {scales.map((s, i) => (
            <div key={i} className="grid grid-cols-2 md:grid-cols-[1fr_1fr_1fr_1fr_auto] gap-3 items-end">
              {([["score_min", "Dari"], ["score_max", "Sampai"], ["grade", "Grade"], ["bonus_multiplier", "Pengali bonus"]] as const).map(([k, label]) => (
                <div key={k} className="space-y-1.5"><Label htmlFor={`s-${k}-${i}`}>{label}</Label><Input id={`s-${k}-${i}`} disabled={!manage} value={s[k]} onChange={(e) => setScale(i, { [k]: e.target.value })} className="bg-card" /></div>
              ))}
              {manage && <Button type="button" variant="outline" size="icon" aria-label={`Hapus rentang ${i + 1}`} disabled={scales.length === 1} onClick={() => setScales((cur) => cur.filter((_, idx) => idx !== i))} className="size-9 bg-card"><Trash2 className="size-4" /></Button>}
            </div>
          ))}
          {manage && (
            <div className="flex justify-between pt-2">
              <Button type="button" variant="outline" size="sm" onClick={() => setScales((cur) => [...cur, { score_min: "", score_max: "", grade: "", bonus_multiplier: "0" }])} className="gap-1.5 bg-card"><Plus className="size-4" /> Tambah rentang</Button>
              <Button disabled={busy === "scales"} onClick={() => save("scales")} className="">Simpan Skala</Button>
            </div>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Pengaruh tindakan disiplin</CardTitle></CardHeader>
        <CardContent className="p-5 pt-0 space-y-3">
          <p className="text-sm text-muted-foreground">Tindakan yang belum dicabut dan berlaku pada tahun siklus mengurangi nilai akhir, dan dapat menahan bonus kinerja. Pengurangan terlihat jelas di hasil karyawan.</p>
          {penalties.map((p, i) => (
            <div key={p.kind} className="grid grid-cols-1 md:grid-cols-[1.5fr_1fr_2fr] gap-3 items-end">
              <p className="text-sm font-medium text-foreground pb-2">{DISCIPLINE_PENALTY_LABEL[p.kind]}</p>
              <div className="space-y-1.5"><Label htmlFor={`p-${p.kind}`}>Pengurang (poin)</Label><Input id={`p-${p.kind}`} disabled={!manage} inputMode="decimal" value={p.points} onChange={(e) => setPenalty(i, { points: e.target.value })} className="bg-card" /></div>
              <div className="flex items-center gap-2 pb-2"><Checkbox id={`b-${p.kind}`} disabled={!manage} checked={p.blocks_bonus} onCheckedChange={(v) => setPenalty(i, { blocks_bonus: v === true })} /><Label htmlFor={`b-${p.kind}`} className="font-normal">Tahan bonus kinerja</Label></div>
            </div>
          ))}
          {manage && <div className="flex justify-end pt-2"><Button disabled={busy === "penalties"} onClick={() => save("penalties")} className="">Simpan Aturan</Button></div>}
        </CardContent>
      </Card>
      <div className="flex justify-start"><Button variant="outline" onClick={() => router.push("/admin/kpi")} className="bg-card">Kembali</Button></div>
    </div>
  );
}
