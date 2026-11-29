"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DISCIPLINE_KIND } from "@/components/app/discipline-meta";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError, PersonPicker } from "@/components/app/forms/form-parts";
import { EntityFieldSections, useEntityFields } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

export default function NewDisciplinePage() {
  const custom = useEntityFields("discipline");
  const router = useRouter();
  const [employee, setEmployee] = useState(() => (typeof window === "undefined" ? "" : new URLSearchParams(window.location.search).get("employee") ?? ""));
  const [kind, setKind] = useState("sp1");
  const [number, setNumber] = useState("");
  const [issued, setIssued] = useState(format(new Date(), "yyyy-MM-dd"));
  const [violation, setViolation] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!employee) return setError("Pilih karyawan.");
    if (!violation.trim()) return setError("Uraian pelanggaran wajib diisi.");
    const missingExtra = custom.missingRequired();
    if (missingExtra) return setError(`${missingExtra} wajib diisi.`);
    setSubmitting(true);
    try {
      const res = await apiFetch<{ id: string }>("/api/admin/discipline", {
        method: "POST",
        body: JSON.stringify({ employee_external_id: employee, kind, document_number: number, issued_date: issued, violation }),
      });
      toast.success("Tindakan disiplin dicatat");
      await custom.save(res.id);
      router.push(`/admin/discipline/${res.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Tindakan Disiplin Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="d-emp" label="Karyawan"><PersonPicker id="d-emp" value={employee} onChange={setEmployee} /></Field>
          <Field id="d-kind" label="Tindakan">
            <Select value={kind} onValueChange={setKind}>
              <SelectTrigger id="d-kind" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(DISCIPLINE_KIND).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="d-date" label="Tanggal terbit" hint="Masa berlaku dihitung otomatis sesuai parameter perusahaan."><DatePicker id="d-date" value={issued} onChange={setIssued} /></Field>
          <Field id="d-number" label="Nomor surat"><Input id="d-number" value={number} onChange={(e) => setNumber(e.target.value)} className="bg-card" /></Field>
          <div className="md:col-span-2"><Field id="d-violation" label="Uraian pelanggaran"><Textarea id="d-violation" value={violation} onChange={(e) => setViolation(e.target.value)} /></Field></div>
        </CardContent>
      </Card>
      <EntityFieldSections state={custom} />
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/discipline")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Catat Tindakan"}</Button>
      </div>
    </form>
  );
}
