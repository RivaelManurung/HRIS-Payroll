"use client";

import { useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Component {
  is_active?: boolean;
  id: string;
  name: string;
  type: string;
  editable: boolean;
  default_amount: number;
}

export default function AssignCompensationPage() {
  const { ext } = useParams<{ ext: string }>();
  const employeeId = decodeURIComponent(ext);
  const router = useRouter();
  const [components, setComponents] = useState<Component[]>([]);
  const [componentId, setComponentId] = useState("");
  const [amount, setAmount] = useState<number | null>(null);
  const [start, setStart] = useState(format(new Date(), "yyyy-MM-dd"));
  const [notes, setNotes] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const back = `/admin/employees/${encodeURIComponent(employeeId)}`;

  useEffect(() => {
    apiFetch<Component[]>("/api/admin/components").then((l) => setComponents((l || []).filter((c) => c.editable && c.is_active !== false))).catch(() => setError("Gagal memuat komponen"));
  }, []);

  const pick = (id: string) => {
    setComponentId(id);
    const c = components.find((x) => x.id === id);
    if (c && amount === null && c.default_amount > 0) setAmount(c.default_amount);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!componentId) return setError("Pilih komponen.");
    if (amount === null || amount < 1) return setError("Nominal wajib diisi.");
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch(`/api/admin/people/${encodeURIComponent(employeeId)}/compensation`, {
        method: "POST",
        body: JSON.stringify({ component_id: componentId, amount, effective_start: start, notes }),
      });
      toast.success("Kompensasi disimpan");
      router.push(back);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan kompensasi");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Atur Kompensasi {employeeId}</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="k-comp" label="Komponen">
            <Select value={componentId} onValueChange={pick}>
              <SelectTrigger id="k-comp" className="bg-card"><SelectValue placeholder="Pilih komponen" /></SelectTrigger>
              <SelectContent>{components.map((c) => <SelectItem key={c.id} value={c.id}>{c.name}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="k-amount" label="Nominal per bulan (Rp)" hint="Mengubah nominal komponen yang sama menutup nominal lama sehari sebelum tanggal berlaku.">
            <MoneyInput id="k-amount" value={amount} onValueChange={setAmount} className="bg-card" />
          </Field>
          <Field id="k-start" label="Berlaku mulai"><DatePicker id="k-start" value={start} onChange={setStart} /></Field>
          <Field id="k-notes" label="Catatan"><Input id="k-notes" value={notes} onChange={(e) => setNotes(e.target.value)} className="bg-card" /></Field>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Kompensasi"}</Button>
      </div>
    </form>
  );
}
