"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { CONTRACT_TYPE } from "@/components/app/contract-meta";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError, PersonPicker } from "@/components/app/forms/form-parts";
import { EntityFieldSections, useEntityFields } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

export default function NewContractPage() {
  const custom = useEntityFields("contract");
  const router = useRouter();
  const [employee, setEmployee] = useState("");
  const [type, setType] = useState("pkwt");
  const [number, setNumber] = useState("");
  const [start, setStart] = useState(format(new Date(), "yyyy-MM-dd"));
  const [end, setEnd] = useState("");
  const [notes, setNotes] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const open = type === "pkwtt";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!employee) return setError("Pilih karyawan.");
    if (!open && !end) return setError("Tanggal berakhir wajib diisi untuk jenis kontrak ini.");
    const missingExtra = custom.missingRequired();
    if (missingExtra) return setError(`${missingExtra} wajib diisi.`);
    setSubmitting(true);
    try {
      const res = await apiFetch<{ id: string }>("/api/admin/contracts", {
        method: "POST",
        body: JSON.stringify({ employee_external_id: employee, contract_type: type, contract_number: number, start_date: start, end_date: open ? "" : end, notes }),
      });
      toast.success("Kontrak disimpan");
      await custom.save(res.id);
      router.push(`/admin/contracts/${res.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan kontrak");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Kontrak Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="k-emp" label="Karyawan"><PersonPicker id="k-emp" value={employee} onChange={setEmployee} /></Field>
          <Field id="k-type" label="Jenis kontrak">
            <Select value={type} onValueChange={setType}>
              <SelectTrigger id="k-type" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{Object.entries(CONTRACT_TYPE).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="k-start" label="Mulai"><DatePicker id="k-start" value={start} onChange={setStart} /></Field>
          {!open && <Field id="k-end" label="Berakhir"><DatePicker id="k-end" value={end} onChange={setEnd} fromDate={start} /></Field>}
          <Field id="k-number" label="Nomor kontrak"><Input id="k-number" value={number} onChange={(e) => setNumber(e.target.value)} className="bg-card" /></Field>
          <Field id="k-notes" label="Catatan"><Input id="k-notes" value={notes} onChange={(e) => setNotes(e.target.value)} className="bg-card" /></Field>
        </CardContent>
      </Card>
      <EntityFieldSections state={custom} />
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/contracts")}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Kontrak"}</Button>
      </div>
    </form>
  );
}
