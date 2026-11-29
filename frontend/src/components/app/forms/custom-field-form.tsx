"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import type { FieldDef } from "@/lib/profile-fields";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { Field, FormError } from "./form-parts";

export const FIELD_TYPE_LABEL: Record<string, string> = { text: "Teks", number: "Angka", date: "Tanggal", select: "Pilihan", boolean: "Ya atau tidak" };

interface EntityOption {
  key: string;
  label: string;
}

export function CustomFieldForm({ id, entity: initialEntity = "employee" }: { id?: string; entity?: string }) {
  const router = useRouter();
  const [entity, setEntity] = useState(initialEntity);
  const [entities, setEntities] = useState<EntityOption[]>([]);
  const [key, setKey] = useState("");
  const [label, setLabel] = useState("");
  const [type, setType] = useState("text");
  const [options, setOptions] = useState("");
  const [section, setSection] = useState("Data tambahan");
  const [position, setPosition] = useState("0");
  const [required, setRequired] = useState(false);
  const [sensitive, setSensitive] = useState(false);
  const [active, setActive] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<EntityOption[]>("/api/admin/custom-entities").then((l) => setEntities(l ?? [])).catch(() => undefined);
  }, []);

  useEffect(() => {
    if (!id) return;
    apiFetch<FieldDef[]>(`/api/admin/custom-fields?all=1&entity=${initialEntity}`).then((list) => {
      const f = list?.find((x) => x.id === id);
      if (!f) return;
      setKey(f.key);
      setLabel(f.label);
      setType(f.field_type);
      setOptions(f.options.join("\n"));
      setSection(f.section);
      setPosition(String(f.position));
      setRequired(f.is_required);
      setSensitive(f.is_sensitive);
      setActive(f.is_active);
    }).catch(() => setError("Gagal memuat field"));
  }, [id, initialEntity]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!label.trim()) return setError("Label wajib diisi.");
    if (!id && !key.trim()) return setError("Kunci wajib diisi.");
    setSubmitting(true);
    try {
      await apiFetch(id ? `/api/admin/custom-fields/${id}` : "/api/admin/custom-fields", {
        method: id ? "PUT" : "POST",
        body: JSON.stringify({
          entity, key, label, field_type: type, section, position: Number(position) || 0, is_required: required, is_sensitive: sensitive, is_active: active,
          options: type === "select" ? options.split("\n").map((o) => o.trim()).filter(Boolean) : [],
        }),
      });
      toast.success("Field disimpan");
      router.push(`/admin/custom-fields?entity=${entity}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan field");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Field" : "Field Baru"}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="f-entity" label="Dipasang di halaman" hint={id ? "Tidak dapat dipindah setelah dibuat." : "Field muncul di formulir dan detail halaman ini."}>
            <Select value={entity} onValueChange={setEntity} disabled={Boolean(id)}>
              <SelectTrigger id="f-entity" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{entities.map((e) => <SelectItem key={e.key} value={e.key}>{e.label}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="f-label" label="Label"><Input id="f-label" value={label} onChange={(e) => setLabel(e.target.value)} className="bg-card" /></Field>
          <Field id="f-key" label="Kunci" hint={id ? "Tidak dapat diubah." : "Huruf kecil, angka, garis bawah. Tidak dapat diubah setelah dibuat."}>
            <Input id="f-key" value={key} disabled={Boolean(id)} onChange={(e) => setKey(e.target.value.toLowerCase())} placeholder="Contoh uniform_size" className="bg-card" />
          </Field>
          <Field id="f-type" label="Jenis" hint={id ? "Tidak dapat diubah supaya data lama tetap valid." : undefined}>
            <Select value={type} onValueChange={setType} disabled={Boolean(id)}>
              <SelectTrigger id="f-type" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(FIELD_TYPE_LABEL).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="f-section" label="Bagian di formulir"><Input id="f-section" value={section} onChange={(e) => setSection(e.target.value)} className="bg-card" /></Field>
          {type === "select" && (
            <div className="md:col-span-2">
              <Field id="f-options" label="Opsi pilihan (satu per baris)"><Textarea id="f-options" value={options} onChange={(e) => setOptions(e.target.value)} /></Field>
            </div>
          )}
          <Field id="f-position" label="Urutan"><Input id="f-position" inputMode="numeric" value={position} onChange={(e) => setPosition(e.target.value.replace(/\D/g, ""))} className="bg-card" /></Field>
          <div className="space-y-3 pt-1">
            <div className="flex items-center gap-2"><Checkbox id="f-required" checked={required} onCheckedChange={(v) => setRequired(v === true)} /><Label htmlFor="f-required" className="font-normal">Wajib diisi</Label></div>
            <div className="flex items-center gap-2"><Checkbox id="f-sensitive" checked={sensitive} onCheckedChange={(v) => setSensitive(v === true)} /><Label htmlFor="f-sensitive" className="font-normal">Sensitif (disamarkan tanpa hak akses khusus)</Label></div>
            {id && <div className="flex items-center gap-2"><Checkbox id="f-active" checked={active} onCheckedChange={(v) => setActive(v === true)} /><Label htmlFor="f-active" className="font-normal">Aktif</Label></div>}
          </div>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/custom-fields")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : id ? "Simpan Perubahan" : "Tambah Field"}</Button>
      </div>
    </form>
  );
}
