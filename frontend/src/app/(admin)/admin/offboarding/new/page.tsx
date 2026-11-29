"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { OFFBOARDING_KIND } from "@/components/app/offboarding-meta";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError, PersonPicker } from "@/components/app/forms/form-parts";
import { EntityFieldSections, useEntityFields } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

export default function NewOffboardingPage() {
  const custom = useEntityFields("offboarding");
  const router = useRouter();
  const [employee, setEmployee] = useState("");
  const [kind, setKind] = useState("resign");
  const [last, setLast] = useState(format(new Date(), "yyyy-MM-dd"));
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!employee) return setError("Pilih karyawan.");
    const missingExtra = custom.missingRequired();
    if (missingExtra) return setError(`${missingExtra} wajib diisi.`);
    setSubmitting(true);
    try {
      const res = await apiFetch<{ id: string }>("/api/admin/offboardings", {
        method: "POST",
        body: JSON.stringify({ employee_external_id: employee, kind, last_working_date: last, reason }),
      });
      toast.success("Proses offboarding dimulai");
      await custom.save(res.id);
      router.push(`/admin/offboarding/${res.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal memulai offboarding");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Mulai Offboarding</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="o-emp" label="Karyawan"><PersonPicker id="o-emp" value={employee} onChange={setEmployee} /></Field>
          <Field id="o-kind" label="Jenis">
            <Select value={kind} onValueChange={setKind}>
              <SelectTrigger id="o-kind" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(OFFBOARDING_KIND).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="o-last" label="Hari kerja terakhir" hint="Karyawan tetap aktif sampai proses diselesaikan, jadi gaji terakhir masih bisa dihitung."><DatePicker id="o-last" value={last} onChange={setLast} /></Field>
          <div className="md:col-span-2"><Field id="o-reason" label="Alasan"><Textarea id="o-reason" value={reason} onChange={(e) => setReason(e.target.value)} /></Field></div>
        </CardContent>
      </Card>
      <EntityFieldSections state={custom} />
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/offboarding")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Memulai..." : "Mulai Offboarding"}</Button>
      </div>
    </form>
  );
}
