"use client";

import { Suspense, useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { MoneyInput } from "@/components/ui/money-input";
import { Field, FormError, PersonPicker } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Component {
  Code: string;
  Name: string;
}

function NewInputForm() {
  const router = useRouter();
  const periodId = useSearchParams().get("period") ?? "";
  const [components, setComponents] = useState<Component[]>([]);
  const [employee, setEmployee] = useState("");
  const [code, setCode] = useState("");
  const [amount, setAmount] = useState<number | null>(null);
  const [notes, setNotes] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!periodId) return;
    apiFetch<{ components: Component[] }>(`/api/admin/payroll/periods/${periodId}/inputs`)
      .then((r) => setComponents((r.components || []).filter((c) => c.Code !== "DED_LOAN")))
      .catch(() => setError("Gagal memuat komponen"));
  }, [periodId]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!employee) return setError("Pilih karyawan.");
    if (!code) return setError("Pilih komponen.");
    if (amount === null || amount < 1) return setError("Nominal wajib diisi.");
    setSubmitting(true);
    try {
      await apiFetch(`/api/admin/payroll/periods/${periodId}/inputs`, {
        method: "POST",
        body: JSON.stringify({ employee_external_id: employee, component_code: code, amount, notes }),
      });
      toast.success("Input ditambahkan");
      router.push("/admin/payroll-inputs");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menambahkan input");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Input Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="in-emp" label="Karyawan"><PersonPicker id="in-emp" value={employee} onChange={setEmployee} /></Field>
          <Field id="in-comp" label="Komponen">
            <Select value={code} onValueChange={setCode}>
              <SelectTrigger id="in-comp" className="bg-card"><SelectValue placeholder="Pilih komponen" /></SelectTrigger>
              <SelectContent>{components.map((c) => <SelectItem key={c.Code} value={c.Code}>{c.Name}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="in-amount" label="Nominal (Rp)">
            <MoneyInput id="in-amount" value={amount} onValueChange={setAmount} placeholder="Contoh 1.250.000" className="bg-card" />
          </Field>
          <Field id="in-notes" label="Catatan">
            <Input id="in-notes" value={notes} onChange={(e) => setNotes(e.target.value)} className="bg-card" />
          </Field>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/payroll-inputs")}>Batal</Button>
        <Button type="submit" disabled={submitting || !periodId} className="">
          {submitting ? "Menyimpan..." : "Tambah Input"}
        </Button>
      </div>
    </form>
  );
}

export default function NewPayrollInputPage() {
  return (
    <Suspense fallback={null}>
      <NewInputForm />
    </Suspense>
  );
}
