"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Item { indicator: string; unit: string; target: string; weight: string; scoring: string }

const EMPTY: Item = { indicator: "", unit: "", target: "", weight: "", scoring: "higher_better" };
const SCORING = [["higher_better", "Makin tinggi makin baik"], ["lower_better", "Makin rendah makin baik"], ["exact", "Harus tepat"]];
const MAX_ITEMS = 20;

const num = (s: string) => Number(s.replace(",", "."));

export default function NewTemplatePage() {
  const router = useRouter();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [items, setItems] = useState<Item[]>([{ ...EMPTY }]);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const total = items.reduce((sum, i) => sum + (Number.isFinite(num(i.weight)) ? num(i.weight) : 0), 0);
  const set = (idx: number, patch: Partial<Item>) => setItems((cur) => cur.map((it, i) => (i === idx ? { ...it, ...patch } : it)));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (name.trim().length < 2) return setError("Nama templat wajib diisi.");
    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      if (!it.indicator.trim() || !it.unit.trim()) return setError(`Indikator ${i + 1}: nama dan satuan wajib diisi.`);
      if (!Number.isFinite(num(it.target)) || num(it.target) < 0 || it.target === "") return setError(`Indikator ${i + 1}: target harus angka 0 atau lebih.`);
      if (!Number.isFinite(num(it.weight)) || num(it.weight) <= 0 || it.weight === "") return setError(`Indikator ${i + 1}: bobot harus lebih dari 0.`);
    }
    if (Math.abs(total - 100) > 0.01) return setError(`Total bobot harus 100% (sekarang ${total}%).`);
    setSubmitting(true);
    try {
      await apiFetch("/api/admin/kpi/templates", {
        method: "POST",
        body: JSON.stringify({ name, description, items: items.map((i) => ({ indicator: i.indicator, unit: i.unit, target_value: num(i.target), weight: num(i.weight), scoring_type: i.scoring })) }),
      });
      toast.success("Templat dibuat");
      router.push("/admin/kpi?tab=templates");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan templat");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Templat KPI Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="t-name" label="Nama templat"><Input id="t-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" /></Field>
          <Field id="t-desc" label="Keterangan (opsional)"><Input id="t-desc" value={description} onChange={(e) => setDescription(e.target.value)} className="bg-card" /></Field>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Indikator</CardTitle></CardHeader>
        <CardContent className="p-5 pt-0 space-y-4">
          {items.map((it, idx) => (
            <div key={idx} className="grid grid-cols-1 md:grid-cols-[2fr_1fr_1fr_1fr_2fr_auto] gap-3 items-end rounded-lg border border-border p-3">
              <Field id={`i-name-${idx}`} label="Indikator"><Input id={`i-name-${idx}`} value={it.indicator} onChange={(e) => set(idx, { indicator: e.target.value })} className="bg-card" /></Field>
              <Field id={`i-unit-${idx}`} label="Satuan"><Input id={`i-unit-${idx}`} value={it.unit} onChange={(e) => set(idx, { unit: e.target.value })} className="bg-card" placeholder="%, Rp, unit" /></Field>
              <Field id={`i-target-${idx}`} label="Target"><Input id={`i-target-${idx}`} inputMode="decimal" value={it.target} onChange={(e) => set(idx, { target: e.target.value })} className="bg-card" /></Field>
              <Field id={`i-weight-${idx}`} label="Bobot (%)"><Input id={`i-weight-${idx}`} inputMode="decimal" value={it.weight} onChange={(e) => set(idx, { weight: e.target.value })} className="bg-card" /></Field>
              <Field id={`i-scoring-${idx}`} label="Penilaian">
                <Select value={it.scoring} onValueChange={(v) => set(idx, { scoring: v })}>
                  <SelectTrigger id={`i-scoring-${idx}`} className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent>{SCORING.map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
              <Button type="button" variant="outline" size="icon" aria-label={`Hapus indikator ${idx + 1}`} disabled={items.length === 1} onClick={() => setItems((cur) => cur.filter((_, i) => i !== idx))} className="size-9 bg-card"><Trash2 className="size-4" /></Button>
            </div>
          ))}
          <div className="flex items-center justify-between">
            <Button type="button" variant="outline" size="sm" disabled={items.length >= MAX_ITEMS} onClick={() => setItems((cur) => [...cur, { ...EMPTY }])} className="gap-1.5 bg-card"><Plus className="size-4" /> Tambah indikator</Button>
            <p className={`text-sm font-medium tabular-nums ${Math.abs(total - 100) <= 0.01 ? "text-success" : "text-destructive"}`}>Total bobot {total}% dari 100%</p>
          </div>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/kpi?tab=templates")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Templat"}</Button>
      </div>
    </form>
  );
}
