"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FormError } from "./form-parts";

interface Actor {
  type: "user" | "role";
  id: string;
  name?: string;
}

export interface StageRecord {
  stage: string;
  name: string;
  kind: string;
  is_active: boolean;
  candidates: number;
  note_mode: "none" | "optional" | "required";
  min_length: number;
  actors: Actor[];
}

interface Options {
  roles: Array<{ id: string; name: string }>;
  users: Array<{ id: string; name: string; role: string }>;
}

const MODE_LABEL = { none: "Tidak ada catatan", optional: "Catatan opsional", required: "Catatan wajib" };
const back = "/admin/recruitment/settings?tab=stages";

export function StageForm({ stage }: { stage: StageRecord }) {
  const router = useRouter();
  const [name, setName] = useState(stage.name);
  const [active, setActive] = useState(stage.is_active);
  const [mode, setMode] = useState(stage.note_mode);
  const [min, setMin] = useState(String(stage.min_length));
  const [actors, setActors] = useState<Actor[]>(stage.actors);
  const [options, setOptions] = useState<Options>({ roles: [], users: [] });
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const locked = stage.kind === "rejected";
  const fixed = stage.kind === "start" || stage.kind === "hired" || stage.kind === "rejected";

  useEffect(() => {
    apiFetch<Options>("/api/admin/recruitment/approver-options").then(setOptions).catch(() => setError("Gagal memuat daftar pengguna"));
  }, []);

  const has = (type: Actor["type"], id: string) => actors.some((a) => a.type === type && a.id === id);
  const toggle = (type: Actor["type"], id: string) => setActors((cur) => (has(type, id) ? cur.filter((a) => !(a.type === type && a.id === id)) : [...cur, { type, id }]));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!name.trim()) return setError("Nama tahap wajib diisi.");
    const minLength = Number(min);
    if (mode === "required" && (!Number.isInteger(minLength) || minLength < 3 || minLength > 500)) return setError("Panjang minimal catatan harus 3 sampai 500 karakter.");
    setSubmitting(true);
    try {
      await apiFetch(`/api/admin/recruitment/stages/${stage.stage}`, { method: "PUT", body: JSON.stringify({ name, is_active: active }) });
      await apiFetch(`/api/admin/recruitment/stage-rules/${stage.stage}`, { method: "PUT", body: JSON.stringify({ note_mode: mode, min_length: minLength || 10, actors: actors.map(({ type, id }) => ({ type, id })) }) });
      toast.success("Tahap disimpan");
      router.push(back);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan tahap");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Tahap {stage.name}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="st-name" label="Nama tahap"><Input id="st-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" /></Field>
          <Field id="st-active" label="Status" hint={fixed ? "Tahap awal, diterima, dan ditolak selalu aktif." : stage.candidates > 0 ? "Tidak dapat dinonaktifkan selama masih ada kandidat di tahap ini." : "Tahap nonaktif tidak muncul di papan dan tidak bisa dituju."}>
            <Select value={active ? "true" : "false"} onValueChange={(v) => setActive(v === "true")} disabled={fixed || stage.candidates > 0}>
              <SelectTrigger id="st-active" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem value="true">Aktif</SelectItem><SelectItem value="false">Nonaktif</SelectItem></SelectContent>
            </Select>
          </Field>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Catatan saat kandidat masuk ke tahap ini</CardTitle></CardHeader>
        <CardContent className="p-5 pt-0 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="st-mode" label="Catatan" hint={locked ? "Penolakan selalu wajib disertai alasan." : undefined}>
            <Select value={mode} onValueChange={(v) => setMode(v as typeof mode)} disabled={locked}>
              <SelectTrigger id="st-mode" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(MODE_LABEL).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          {mode === "required" && <Field id="st-min" label="Panjang minimal (karakter)"><Input id="st-min" inputMode="numeric" value={min} onChange={(e) => setMin(e.target.value.replace(/\D/g, ""))} className="bg-card" /></Field>}
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Siapa yang boleh memindahkan kandidat ke tahap ini</CardTitle></CardHeader>
        <CardContent className="p-5 pt-0 space-y-4">
          <p className="text-sm text-muted-foreground">Kosongkan semua pilihan agar mengikuti izin Mengelola rekrutmen. Bila ada yang dipilih, hanya mereka yang dapat memindahkan.</p>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
            <div className="space-y-2">
              <p className="text-sm font-medium text-foreground">Peran</p>
              {options.roles.map((r) => (
                <div key={r.id} className="flex items-center gap-2"><Checkbox id={`ar-${r.id}`} checked={has("role", r.id)} onCheckedChange={() => toggle("role", r.id)} /><Label htmlFor={`ar-${r.id}`} className="font-normal">{r.name}</Label></div>
              ))}
            </div>
            <div className="space-y-2">
              <p className="text-sm font-medium text-foreground">Orang tertentu</p>
              {options.users.map((u) => (
                <div key={u.id} className="flex items-center gap-2"><Checkbox id={`au-${u.id}`} checked={has("user", u.id)} onCheckedChange={() => toggle("user", u.id)} /><Label htmlFor={`au-${u.id}`} className="font-normal">{u.name} <span className="text-muted-foreground">({u.role})</span></Label></div>
              ))}
            </div>
          </div>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Tahap"}</Button>
      </div>
    </form>
  );
}
