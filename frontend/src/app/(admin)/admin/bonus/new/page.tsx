"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { PeriodSelect, usePeriods } from "@/components/app/period-select";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

export default function NewBonusRunPage() {
  const router = useRouter();
  const periods = usePeriods().filter((p) => p.status === "draft" || p.status === "calculated");
  const [kind, setKind] = useState("thr");
  const [name, setName] = useState("");
  const [periodId, setPeriodId] = useState("");
  const [reference, setReference] = useState(format(new Date(), "yyyy-MM-dd"));
  const [multiplier, setMultiplier] = useState("");
  const [fixed, setFixed] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!name.trim()) return setError("Nama wajib diisi.");
    if (!periodId) return setError("Pilih periode payroll yang masih terbuka.");
    const m = multiplier.trim() === "" ? undefined : Number(multiplier.replace(",", "."));
    if (m !== undefined && !Number.isFinite(m)) return setError("Pengali tidak valid.");
    if (kind === "bonus" && !m && !fixed) return setError("Isi pengali gaji atau nominal tetap.");
    setSubmitting(true);
    try {
      const res = await apiFetch<{ id: string }>("/api/admin/bonus-runs", {
        method: "POST",
        body: JSON.stringify({ kind, name, period_id: periodId, reference_date: reference, multiplier: m, fixed_amount: fixed ?? 0 }),
      });
      toast.success("Perhitungan dibuat sebagai draf");
      router.push(`/admin/bonus/${res.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat perhitungan");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">THR atau Bonus Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="b-kind" label="Jenis">
            <Select value={kind} onValueChange={setKind}>
              <SelectTrigger id="b-kind" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="thr">THR (proporsional masa kerja)</SelectItem>
                <SelectItem value="bonus">Bonus (pengali gaji atau nominal tetap)</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field id="b-name" label="Nama"><Input id="b-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Contoh THR Idulfitri 2027" className="bg-card" /></Field>
          <Field id="b-period" label="Periode payroll tujuan" hint="Hanya periode yang belum direview.">
            <PeriodSelect periods={periods} value={periodId} onChange={setPeriodId} />
          </Field>
          <Field id="b-ref" label="Tanggal acuan" hint={kind === "thr" ? "Masa kerja dihitung sampai tanggal ini." : "Dasar gaji dan karyawan aktif pada tanggal ini."}>
            <DatePicker id="b-ref" value={reference} onChange={setReference} />
          </Field>
          <Field id="b-mult" label={kind === "thr" ? "Pengali (kosongkan untuk pakai parameter)" : "Pengali gaji pokok"}>
            <Input id="b-mult" inputMode="decimal" value={multiplier} onChange={(e) => setMultiplier(e.target.value)} placeholder={kind === "thr" ? "Bawaan dari Setup Payroll" : "Contoh 2"} className="bg-card" />
          </Field>
          {kind === "bonus" && (
            <Field id="b-fixed" label="Atau nominal tetap per orang (Rp)">
              <MoneyInput id="b-fixed" value={fixed} onValueChange={setFixed} className="bg-card" />
            </Field>
          )}
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/bonus")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menghitung..." : "Hitung"}</Button>
      </div>
    </form>
  );
}
