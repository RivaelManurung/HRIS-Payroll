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
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Field, FormError } from "./form-parts";

export interface PayComponent {
  id: string;
  code: string;
  name: string;
  type: string;
  is_taxable: boolean;
  is_bpjs_base: boolean;
  default_amount: number;
  is_active?: boolean;
}

interface ComponentFormProps {
  id?: string;
  /** Rendered inside a side panel: no page title or card, and the parent decides what happens after saving or cancelling. */
  embedded?: { onSaved: () => void; onCancel: () => void; initial?: PayComponent };
}

export function ComponentForm({ id, embedded }: ComponentFormProps) {
  const router = useRouter();
  const initial = embedded?.initial;
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [type, setType] = useState("fixed_allowance");
  const [taxable, setTaxable] = useState(true);
  const [bpjsBase, setBpjsBase] = useState(false);
  const [active, setActive] = useState(true);
  const [amount, setAmount] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!id) return;
    const fill = (c: PayComponent) => {
      setCode(c.code);
      setName(c.name);
      setType(c.type);
      setTaxable(c.is_taxable);
      setBpjsBase(c.is_bpjs_base);
      setAmount(c.default_amount || null);
      setActive(c.is_active !== false);
    };
    if (initial) {
      fill(initial);
      return;
    }
    apiFetch<PayComponent[]>("/api/admin/components").then((list) => {
      const c = list?.find((x) => x.id === id);
      if (!c) return;
      setCode(c.code);
      setName(c.name);
      setType(c.type);
      setTaxable(c.is_taxable);
      setBpjsBase(c.is_bpjs_base);
      setAmount(c.default_amount || null);
      setActive(c.is_active !== false);
    }).catch(() => setError("Gagal memuat komponen"));
  }, [id, initial]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return setError("Nama komponen wajib diisi.");
    if (!id && !code.trim()) return setError("Kode komponen wajib diisi.");
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch(id ? `/api/admin/components/${id}` : "/api/admin/components", {
        method: id ? "PUT" : "POST",
        body: JSON.stringify({ code, name, type, is_taxable: taxable, is_bpjs_base: bpjsBase, default_amount: amount ?? 0, ...(id ? { is_active: active } : {}) }),
      });
      toast.success("Komponen disimpan");
      if (embedded) embedded.onSaved();
      else router.push("/admin/compensation");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan komponen");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      {!embedded && <h2 className="text-xl font-semibold tracking-tight text-foreground">{id ? "Ubah Komponen" : "Komponen Baru"}</h2>}
      <Card className={embedded ? "border-0 shadow-none" : ""}>
        <CardContent className={embedded ? "p-0 grid grid-cols-1 gap-5" : "p-5 grid grid-cols-1 md:grid-cols-2 gap-5"}>
          <Field id="c-code" label="Kode" hint={id ? undefined : "Huruf besar, angka, garis bawah. Tidak bisa diubah setelah dibuat."}>
            <Input id="c-code" value={code} disabled={Boolean(id)} onChange={(e) => setCode(e.target.value.toUpperCase())} placeholder="Contoh TJ_SHIFT" className="bg-card" />
          </Field>
          <Field id="c-name" label="Nama komponen">
            <Input id="c-name" value={name} onChange={(e) => setName(e.target.value)} className="bg-card" />
          </Field>
          <Field id="c-type" label="Jenis">
            <Select value={type} onValueChange={setType} disabled={Boolean(id)}>
              <SelectTrigger id="c-type" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="fixed_allowance">Tunjangan tetap</SelectItem>
                <SelectItem value="variable_allowance">Tunjangan variabel</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field id="c-default" label="Nominal bawaan (Rp)">
            <MoneyInput id="c-default" value={amount} onValueChange={setAmount} className="bg-card" />
          </Field>
          <div className="flex items-center gap-2">
            <Checkbox id="c-taxable" checked={taxable} onCheckedChange={(v) => setTaxable(v === true)} />
            <Label htmlFor="c-taxable">Kena pajak (masuk penghasilan bruto PPh 21)</Label>
          </div>
          {id && (
            <Field id="c-active" label="Status" hint="Komponen nonaktif tidak dapat dipasang ke karyawan baru. Pemasangan yang sudah berjalan tetap dibayarkan sampai diakhiri.">
              <Select value={active ? "true" : "false"} onValueChange={(v) => setActive(v === "true")}>
                <SelectTrigger id="c-active" className="bg-card"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="true">Aktif</SelectItem>
                  <SelectItem value="false">Nonaktif</SelectItem>
                </SelectContent>
              </Select>
            </Field>
          )}
          <div className="flex items-center gap-2">
            <Checkbox id="c-bpjs" checked={bpjsBase} onCheckedChange={(v) => setBpjsBase(v === true)} />
            <Label htmlFor="c-bpjs">Masuk dasar upah BPJS</Label>
          </div>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => (embedded ? embedded.onCancel() : router.push("/admin/compensation"))}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">
          {submitting ? "Menyimpan..." : id ? "Simpan Perubahan" : "Tambah Komponen"}
        </Button>
      </div>
    </form>
  );
}
