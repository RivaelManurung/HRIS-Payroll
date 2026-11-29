"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { HOLIDAY_KINDS, type Holiday } from "@/lib/holidays";
import { DatePicker } from "@/components/app/date-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FormError } from "./form-parts";

const BACK = "/admin/attendance?tab=holidays";

export function HolidayForm({ id }: { id?: string }) {
  const router = useRouter();
  const [date, setDate] = useState("");
  const [name, setName] = useState("");
  const [kind, setKind] = useState<string>("national");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!id) return;
    apiFetch<Holiday>(`/api/admin/holidays/${id}`)
      .then((h) => {
        setDate(h.date);
        setName(h.name);
        setKind(h.kind);
      })
      .catch(() => setError("Gagal memuat hari libur"));
  }, [id]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!date) return setError("Tanggal wajib diisi.");
    if (!name.trim()) return setError("Nama libur wajib diisi.");
    setSubmitting(true);
    try {
      await apiFetch(id ? `/api/admin/holidays/${id}` : "/api/admin/holidays", { method: id ? "PUT" : "POST", body: JSON.stringify({ date, name, kind }) });
      toast.success("Hari libur disimpan");
      router.push(BACK);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan hari libur");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Hari Libur" : "Tambah Hari Libur"}</h2>
      <Card>
        <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-2">
          <Field id="hol-date" label="Tanggal"><DatePicker id="hol-date" value={date} onChange={setDate} /></Field>
          <Field id="hol-kind" label="Jenis">
            <Select value={kind} onValueChange={setKind}>
              <SelectTrigger id="hol-kind" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{HOLIDAY_KINDS.map((k) => <SelectItem key={k.value} value={k.value}>{k.label}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <div className="md:col-span-2">
            <Field id="hol-name" label="Nama libur" hint="Isi sesuai SKB resmi, misalnya nama hari raya atau cuti bersama.">
              <Input id="hol-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" maxLength={255} />
            </Field>
          </div>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(BACK)}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Menyimpan..." : id ? "Simpan Perubahan" : "Simpan Hari Libur"}</Button>
      </div>
    </form>
  );
}
