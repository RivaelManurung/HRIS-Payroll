"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FormError, NONE } from "./form-parts";

interface Step {
  approver_type: "role" | "user";
  role_id: string;
  user_id: string;
  label: string;
}

interface Options {
  roles: Array<{ id: string; name: string }>;
  users: Array<{ id: string; name: string; role: string }>;
}

export interface WorkflowRecord {
  id: string;
  kind: string;
  name: string;
  department_id: string;
  min_amount: number;
  is_active: boolean;
  steps: Array<{ approver_type: "role" | "user"; role_id: string; user_id: string; label: string }>;
}

const back = "/admin/recruitment/settings";
const KIND_LABEL: Record<string, string> = { requisition: "Requisition", offer: "Penawaran kerja" };

export function WorkflowForm({ initial }: { initial?: WorkflowRecord }) {
  const router = useRouter();
  const [kind, setKind] = useState(initial?.kind ?? "requisition");
  const [name, setName] = useState(initial?.name ?? "");
  const [dept, setDept] = useState(initial?.department_id || NONE);
  const [min, setMin] = useState<number | null>(initial && initial.min_amount > 0 ? initial.min_amount : null);
  const [active, setActive] = useState(initial?.is_active ?? true);
  const [steps, setSteps] = useState<Step[]>(initial?.steps.map((s) => ({ ...s })) ?? [{ approver_type: "role", role_id: "", user_id: "", label: "" }]);
  const [options, setOptions] = useState<Options>({ roles: [], users: [] });
  const [depts, setDepts] = useState<Array<{ id: string; name: string; is_active: boolean }>>([]);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<Options>("/api/admin/recruitment/approver-options").then(setOptions).catch(() => setError("Gagal memuat daftar penyetuju"));
    apiFetch<typeof depts>("/api/admin/departments").then((l) => setDepts((l ?? []).filter((d) => d.is_active))).catch(() => undefined);
  }, []);

  const patch = (i: number, p: Partial<Step>) => setSteps((cur) => cur.map((s, idx) => (idx === i ? { ...s, ...p } : s)));
  const move = (i: number, dir: -1 | 1) => setSteps((cur) => {
    const j = i + dir;
    if (j < 0 || j >= cur.length) return cur;
    const next = [...cur];
    [next[i], next[j]] = [next[j], next[i]];
    return next;
  });

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!name.trim()) return setError("Nama alur wajib diisi.");
    const bad = steps.findIndex((s) => !s.label.trim() || (s.approver_type === "role" ? !s.role_id : !s.user_id));
    if (bad >= 0) return setError(`Lengkapi nama tahap dan penyetuju pada tahap ${bad + 1}.`);
    setSubmitting(true);
    try {
      await apiFetch(initial ? `/api/admin/recruitment/workflows/${initial.id}` : "/api/admin/recruitment/workflows", {
        method: initial ? "PUT" : "POST",
        body: JSON.stringify({ kind, name, department_id: dept === NONE ? "" : dept, min_amount: min ?? 0, is_active: active, steps }),
      });
      toast.success("Alur persetujuan disimpan");
      router.push(back);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan alur");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{initial ? "Ubah Alur Persetujuan" : "Alur Persetujuan Baru"}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="w-kind" label="Berlaku untuk" hint={initial ? "Tidak dapat diubah setelah dibuat." : undefined}>
            <Select value={kind} onValueChange={setKind} disabled={Boolean(initial)}>
              <SelectTrigger id="w-kind" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(KIND_LABEL).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="w-name" label="Nama alur"><Input id="w-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" /></Field>
          <Field id="w-dept" label="Departemen" hint="Alur khusus departemen didahulukan dibanding alur untuk semua departemen.">
            <Select value={dept} onValueChange={setDept}>
              <SelectTrigger id="w-dept" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE}>Semua departemen</SelectItem>
                {depts.map((d) => <SelectItem key={d.id} value={d.id}>{d.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="w-min" label="Berlaku mulai nominal (Rp)" hint={kind === "requisition" ? "Dibandingkan dengan jumlah kebutuhan x anggaran gaji per bulan." : "Dibandingkan dengan gaji pokok penawaran."}>
            <MoneyInput id="w-min" value={min} onValueChange={setMin} placeholder="Kosongkan bila tanpa batas" className="bg-card" />
          </Field>
          {initial && (
            <Field id="w-active" label="Status" hint="Alur nonaktif tidak dipakai untuk pengajuan baru. Pengajuan yang sedang berjalan tetap mengikuti alur lamanya.">
              <Select value={active ? "true" : "false"} onValueChange={(v) => setActive(v === "true")}>
                <SelectTrigger id="w-active" className="bg-card"><SelectValue /></SelectTrigger>
                <SelectContent><SelectItem value="true">Aktif</SelectItem><SelectItem value="false">Nonaktif</SelectItem></SelectContent>
              </Select>
            </Field>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle>Tahap persetujuan (berurutan)</CardTitle></CardHeader>
        <CardContent className="space-y-3">
          {steps.map((s, i) => (
            <div key={i} className="grid grid-cols-1 md:grid-cols-[2rem_1fr_9rem_1fr_auto] gap-3 items-end rounded-lg border border-border p-3">
              <span className="pb-2 text-sm font-medium text-muted-foreground">{i + 1}</span>
              <Field id={`s-label-${i}`} label="Nama tahap"><Input id={`s-label-${i}`} value={s.label} onChange={(e) => patch(i, { label: e.target.value })} placeholder="Contoh: Kepala departemen" className="bg-card" /></Field>
              <Field id={`s-type-${i}`} label="Penyetuju">
                <Select value={s.approver_type} onValueChange={(v) => patch(i, { approver_type: v as "role" | "user", role_id: "", user_id: "" })}>
                  <SelectTrigger id={`s-type-${i}`} className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent><SelectItem value="role">Peran</SelectItem><SelectItem value="user">Orang tertentu</SelectItem></SelectContent>
                </Select>
              </Field>
              <Field id={`s-who-${i}`} label={s.approver_type === "role" ? "Peran" : "Nama"}>
                <Select value={(s.approver_type === "role" ? s.role_id : s.user_id) || undefined} onValueChange={(v) => patch(i, s.approver_type === "role" ? { role_id: v } : { user_id: v })}>
                  <SelectTrigger id={`s-who-${i}`} className="bg-card"><SelectValue placeholder="Pilih" /></SelectTrigger>
                  <SelectContent>
                    {s.approver_type === "role"
                      ? options.roles.map((r) => <SelectItem key={r.id} value={r.id}>{r.name}</SelectItem>)
                      : options.users.map((u) => <SelectItem key={u.id} value={u.id}>{u.name} ({u.role})</SelectItem>)}
                  </SelectContent>
                </Select>
              </Field>
              <div className="flex gap-1 pb-0.5">
                <Button type="button" variant="outline" size="icon" aria-label="Naikkan tahap" disabled={i === 0} onClick={() => move(i, -1)} className="size-9 bg-card"><ArrowUp className="size-4" /></Button>
                <Button type="button" variant="outline" size="icon" aria-label="Turunkan tahap" disabled={i === steps.length - 1} onClick={() => move(i, 1)} className="size-9 bg-card"><ArrowDown className="size-4" /></Button>
                <Button type="button" variant="outline" size="icon" aria-label="Hapus tahap" disabled={steps.length === 1} onClick={() => setSteps((cur) => cur.filter((_, idx) => idx !== i))} className="size-9 bg-card text-destructive"><Trash2 className="size-4" /></Button>
              </div>
            </div>
          ))}
          {steps.length < 8 && (
            <Button type="button" variant="outline" size="sm" className="bg-card gap-1.5" onClick={() => setSteps((cur) => [...cur, { approver_type: "role", role_id: "", user_id: "", label: "" }])}><Plus className="size-4" /> Tambah tahap</Button>
          )}
          <p className="text-sm text-muted-foreground">Pembuat pengajuan tidak dapat menyetujui pengajuannya sendiri. Perubahan alur hanya berlaku untuk pengajuan baru.</p>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Alur"}</Button>
      </div>
    </form>
  );
}
