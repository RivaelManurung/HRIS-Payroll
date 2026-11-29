"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { X } from "lucide-react";
import { apiFetch } from "@/lib/api";
import { EMPTY_LOCATION, parseCoordinate, validateLocation, type AdminLocation, type LocationDraft } from "@/lib/attendance-admin";
import { friendlyMessage } from "@/lib/error-message";
import { SearchPicker, type PickerOption } from "@/components/app/search-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Field, FormError } from "./form-parts";

const BACK = "/admin/attendance?tab=locations";

interface Assigned {
  employee_external_id: string;
  name: string;
}

function AssignmentCard({ id }: { id: string }) {
  const [people, setPeople] = useState<Assigned[]>([]);
  const [candidate, setCandidate] = useState<PickerOption | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ items: Assigned[] }>(`/api/admin/work-locations/${id}/employees`);
      setPeople(res.items ?? []);
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal memuat penugasan"));
    }
  }, [id]);

  useEffect(() => {
    load();
  }, [load]);

  const add = (o: PickerOption) => {
    setCandidate(null);
    setPeople((cur) => (cur.some((p) => p.employee_external_id === o.id) ? cur : [...cur, { employee_external_id: o.id, name: o.name }]));
  };

  const save = async () => {
    setSaving(true);
    try {
      await apiFetch(`/api/admin/work-locations/${id}/employees`, { method: "PUT", body: JSON.stringify({ employee_external_ids: people.map((p) => p.employee_external_id) }) });
      toast.success("Penugasan lokasi disimpan");
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal menyimpan penugasan"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card>
      <CardHeader><CardTitle className="text-base">Penugasan karyawan</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        <p className="text-sm text-muted-foreground">
          Kosongkan untuk mengizinkan semua karyawan. Karyawan yang ditugaskan ke satu lokasi atau lebih hanya diperiksa terhadap lokasi yang ditugaskan padanya.
        </p>
        <SearchPicker value={candidate} onChange={add} placeholder="Cari karyawan untuk ditambahkan" endpoint={(q) => `/api/admin/templates/people?q=${encodeURIComponent(q)}`} />
        <ul className="space-y-1">
          {people.map((p) => (
            <li key={p.employee_external_id} className="flex items-center justify-between rounded-lg border border-border bg-card px-3 py-2 text-sm">
              <span><span className="font-medium text-foreground">{p.name}</span> <span className="text-muted-foreground">{p.employee_external_id}</span></span>
              <Button type="button" variant="ghost" size="icon" aria-label={`Hapus ${p.name} dari penugasan`} onClick={() => setPeople((cur) => cur.filter((x) => x.employee_external_id !== p.employee_external_id))}><X className="size-4" /></Button>
            </li>
          ))}
          {people.length === 0 && <li className="text-sm text-muted-foreground">Belum ada penugasan: semua karyawan boleh absen di lokasi ini.</li>}
        </ul>
        <div className="flex justify-end"><Button type="button" onClick={save} disabled={saving}>{saving ? "Menyimpan..." : "Simpan Penugasan"}</Button></div>
      </CardContent>
    </Card>
  );
}

export function WorkLocationForm({ id }: { id?: string }) {
  const router = useRouter();
  const [draft, setDraft] = useState<LocationDraft>(EMPTY_LOCATION);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const set = (patch: Partial<LocationDraft>) => setDraft((d) => ({ ...d, ...patch }));

  useEffect(() => {
    if (!id) return;
    apiFetch<AdminLocation>(`/api/admin/work-locations/${id}`)
      .then((l) => setDraft({ name: l.name, latitude: String(l.latitude), longitude: String(l.longitude), radius: String(l.radius_m) }))
      .catch(() => setError("Gagal memuat lokasi kerja"));
  }, [id]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const problem = validateLocation(draft);
    if (problem) return setError(problem);
    setError(null);
    setSubmitting(true);
    try {
      await apiFetch(id ? `/api/admin/work-locations/${id}` : "/api/admin/work-locations", {
        method: id ? "PUT" : "POST",
        body: JSON.stringify({ name: draft.name.trim(), latitude: parseCoordinate(draft.latitude), longitude: parseCoordinate(draft.longitude), radius_m: Number(draft.radius) }),
      });
      toast.success("Lokasi kerja disimpan");
      router.push(BACK);
    } catch (err) {
      setError(friendlyMessage(err, "Gagal menyimpan lokasi kerja"));
      setSubmitting(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <form onSubmit={submit} noValidate className="space-y-4">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Lokasi Kerja" : "Lokasi Kerja Baru"}</h2>
        <Card>
          <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-2">
            <Field id="wl-name" label="Nama lokasi"><Input id="wl-name" value={draft.name} onChange={(e) => set({ name: e.target.value })} className="bg-card" /></Field>
            <Field id="wl-radius" label="Radius (meter)" hint="Antara 10 dan 5000 meter. GPS di dalam gedung bisa meleset puluhan meter, jadi jangan terlalu kecil."><Input id="wl-radius" inputMode="numeric" value={draft.radius} onChange={(e) => set({ radius: e.target.value.replace(/\D/g, "") })} className="bg-card tabular-nums" /></Field>
            <Field id="wl-lat" label="Lintang" hint="Contoh -6,175392. Salin dari peta (klik kanan pada titik kantor)."><Input id="wl-lat" inputMode="decimal" value={draft.latitude} onChange={(e) => set({ latitude: e.target.value })} className="bg-card tabular-nums" /></Field>
            <Field id="wl-lng" label="Bujur" hint="Contoh 106,827153."><Input id="wl-lng" inputMode="decimal" value={draft.longitude} onChange={(e) => set({ longitude: e.target.value })} className="bg-card tabular-nums" /></Field>
          </CardContent>
        </Card>
        <FormError message={error} />
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => router.push(BACK)}>Batal</Button>
          <Button type="submit" disabled={submitting}>{submitting ? "Menyimpan..." : "Simpan Lokasi"}</Button>
        </div>
      </form>
      {id && <AssignmentCard id={id} />}
    </div>
  );
}
