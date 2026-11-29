"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Field, FormError } from "./form-parts";

interface Shift {
  id: string;
  name: string;
  start: string;
  end: string;
  grace_minutes: number;
  uses_default_grace: boolean;
  is_default: boolean;
  is_active: boolean;
}

export function ShiftForm({ id }: { id?: string }) {
  const router = useRouter();
  const [name, setName] = useState("");
  const [start, setStart] = useState("08:00");
  const [end, setEnd] = useState("17:00");
  const [grace, setGrace] = useState("");
  const [isDefault, setIsDefault] = useState(false);
  const [active, setActive] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const back = "/admin/attendance?tab=shifts";

  useEffect(() => {
    if (!id) return;
    apiFetch<Shift[]>("/api/admin/shifts").then((l) => {
      const s = l?.find((x) => x.id === id);
      if (!s) return;
      setName(s.name); setStart(s.start); setEnd(s.end); setGrace(s.uses_default_grace ? "" : String(s.grace_minutes)); setIsDefault(s.is_default); setActive(s.is_active);
    }).catch(() => setError("Gagal memuat shift"));
  }, [id]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!name.trim()) return setError("Nama shift wajib diisi.");
    setSubmitting(true);
    try {
      await apiFetch(id ? `/api/admin/shifts/${id}` : "/api/admin/shifts", {
        method: id ? "PUT" : "POST",
        body: JSON.stringify({ name, start, end, grace_minutes: grace === "" ? null : Number(grace), is_default: isDefault, is_active: active }),
      });
      toast.success("Shift disimpan");
      router.push(back);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan shift");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Shift" : "Shift Baru"}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="sh-name" label="Nama shift"><Input id="sh-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" /></Field>
          <Field id="sh-grace" label="Toleransi terlambat (menit)" hint="Kosongkan untuk memakai toleransi bawaan perusahaan (parameter Kehadiran)."><Input id="sh-grace" inputMode="numeric" value={grace} onChange={(e) => setGrace(e.target.value.replace(/\D/g, ""))} className="bg-card" /></Field>
          <Field id="sh-start" label="Jam masuk (HH:MM)"><Input id="sh-start" value={start} onChange={(e) => setStart(e.target.value)} className="bg-card" /></Field>
          <Field id="sh-end" label="Jam pulang (HH:MM)" hint="Jam pulang yang lebih awal dari jam masuk berarti shift berakhir keesokan harinya, misalnya 22:00 sampai 06:00."><Input id="sh-end" value={end} onChange={(e) => setEnd(e.target.value)} className="bg-card" /></Field>
          <div className="flex items-center gap-2"><Checkbox id="sh-default" checked={isDefault} onCheckedChange={(v) => setIsDefault(v === true)} /><Label htmlFor="sh-default" className="font-normal">Jadikan shift bawaan perusahaan</Label></div>
          {id && <div className="flex items-center gap-2"><Checkbox id="sh-active" checked={active} onCheckedChange={(v) => setActive(v === true)} /><Label htmlFor="sh-active" className="font-normal">Aktif</Label></div>}
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Shift"}</Button>
      </div>
    </form>
  );
}
