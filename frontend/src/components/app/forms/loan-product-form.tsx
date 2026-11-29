"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { methodLabel } from "@/lib/loan-meta";
import type { LoanProduct } from "@/lib/loan-types";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

type FormState = {
  name: string; method: string; rate_pct: string; max_salary_multiple: string; max_amount: number | null; max_tenor_months: string; min_service_months: string;
  penalty_enabled: boolean; penalty_kind: string; penalty_value: string; penalty_grace_days: string; penalty_cap_pct: string; max_postpone_months: string; payoff_discount_max_pct: string; early_repayment: string;
};

const BLANK: FormState = { name: "", method: "NONE", rate_pct: "0", max_salary_multiple: "3", max_amount: null, max_tenor_months: "12", min_service_months: "0",
  penalty_enabled: false, penalty_kind: "RATE_PER_DAY", penalty_value: "0", penalty_grace_days: "0", penalty_cap_pct: "0", max_postpone_months: "3", payoff_discount_max_pct: "0", early_repayment: "KEEP_INTEREST" };

function parseDecimal(raw: string): number | null {
  const n = Number(raw.replace(",", "."));
  return raw.trim() !== "" && Number.isFinite(n) ? n : null;
}

export function LoanProductForm({ product }: { product?: LoanProduct }) {
  const router = useRouter();
  const [form, setForm] = useState<FormState>(
    product
      ? {
          name: product.name,
          method: product.method,
          rate_pct: String(product.rate_bps / 100).replace(".", ","),
          max_salary_multiple: String(product.max_salary_multiple),
          max_amount: product.max_amount || null,
          max_tenor_months: String(product.max_tenor_months),
          min_service_months: String(product.min_service_months),
          penalty_enabled: product.penalty_enabled,
          penalty_kind: product.penalty_kind,
          // Rate is stored in basis points per day (10 = 0,1%); the form shows percent.
          penalty_value: String(product.penalty_kind === "RATE_PER_DAY" ? product.penalty_value / 100 : product.penalty_value).replace(".", ","),
          penalty_grace_days: String(product.penalty_grace_days),
          penalty_cap_pct: String(product.penalty_cap_pct),
          max_postpone_months: String(product.max_postpone_months),
          payoff_discount_max_pct: String(product.payoff_discount_max_pct),
          early_repayment: product.early_repayment || "KEEP_INTEREST",
        }
      : BLANK,
  );
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const set = <K extends keyof FormState>(key: K, value: FormState[K]) => setForm((f) => ({ ...f, [key]: value }));
  const hasRate = form.method !== "NONE";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    const rate = hasRate ? parseDecimal(form.rate_pct) : 0;
    const multiple = parseDecimal(form.max_salary_multiple);
    const tenor = Number(form.max_tenor_months);
    const service = Number(form.min_service_months);
    if (!form.name.trim()) return setError("Nama jenis pinjaman wajib diisi.");
    if (rate === null || rate < 0 || rate > 100) return setError("Bunga harus antara 0 dan 100 persen per tahun.");
    if (hasRate && rate === 0) return setError("Isi bunga lebih dari 0, atau pilih metode Tanpa bunga.");
    if (multiple === null || multiple < 0) return setError("Batas kelipatan gaji tidak valid (isi 0 bila tanpa batas).");
    if (!Number.isInteger(tenor) || tenor < 1 || tenor > 120) return setError("Tenor maksimal harus 1 sampai 120 bulan.");
    if (!Number.isInteger(service) || service < 0) return setError("Masa kerja minimal tidak valid.");
    const penaltyInput = parseDecimal(form.penalty_value);
    const rateKind = form.penalty_kind === "RATE_PER_DAY";
    if (form.penalty_enabled && (penaltyInput === null || penaltyInput <= 0)) return setError("Isi nilai denda lebih dari 0, atau matikan denda.");
    if (form.penalty_enabled && rateKind && (penaltyInput ?? 0) > 10) return setError("Denda per hari maksimal 10%.");
    const intField = (raw: string, max: number, label: string) => {
      const n = Number(raw);
      return Number.isInteger(n) && n >= 0 && n <= max ? n : `${label} harus 0 sampai ${max}.`;
    };
    const grace = intField(form.penalty_grace_days, 365, "Masa tenggang");
    const cap = intField(form.penalty_cap_pct, 100, "Batas total denda");
    const postpone = intField(form.max_postpone_months, 24, "Tunda maksimal");
    const discount = intField(form.payoff_discount_max_pct, 100, "Diskon pelunasan");
    for (const v of [grace, cap, postpone, discount]) if (typeof v === "string") return setError(v);
    setSubmitting(true);
    try {
      await apiFetch(product ? `/api/admin/loan-products/${product.id}` : "/api/admin/loan-products", {
        method: product ? "PUT" : "POST",
        body: JSON.stringify({
          name: form.name.trim(),
          method: form.method,
          rate_bps: Math.round(rate * 100),
          max_salary_multiple: multiple,
          max_amount: form.max_amount ?? 0,
          max_tenor_months: tenor,
          min_service_months: service,
          penalty_enabled: form.penalty_enabled,
          penalty_kind: form.penalty_kind,
          penalty_value: form.penalty_enabled ? Math.round((penaltyInput ?? 0) * (rateKind ? 100 : 1)) : 0,
          penalty_grace_days: grace,
          penalty_cap_pct: cap,
          max_postpone_months: postpone,
          payoff_discount_max_pct: discount,
          early_repayment: form.early_repayment,
        }),
      });
      toast.success(product ? "Jenis pinjaman diperbarui" : "Jenis pinjaman dibuat");
      router.push("/admin/loans/products");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan jenis pinjaman");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{product ? "Ubah Jenis Pinjaman" : "Jenis Pinjaman Baru"}</h2>
      <Card>
        <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-2">
          <div className="md:col-span-2">
            <Field id="p-name" label="Nama"><Input id="p-name" value={form.name} onChange={(e) => set("name", e.target.value)} className="bg-card" /></Field>
          </div>
          <Field id="p-method" label="Metode bunga" hint="Tanpa bunga: cicilan = pokok dibagi tenor. Flat: bunga dihitung dari pokok awal. Anuitas: cicilan tetap, bunga dari sisa pokok.">
            <Select value={form.method} onValueChange={(v) => set("method", v)}>
              <SelectTrigger id="p-method" className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>
                {["NONE", "FLAT", "ANNUITY"].map((m) => <SelectItem key={m} value={m}>{methodLabel(m)}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field id="p-rate" label="Bunga per tahun (%)">
            <Input id="p-rate" inputMode="decimal" disabled={!hasRate} value={hasRate ? form.rate_pct : "0"} onChange={(e) => set("rate_pct", e.target.value)} className="bg-card" />
          </Field>
          <Field id="p-multiple" label="Batas pinjaman (kali gaji pokok)" hint="Isi 0 bila tanpa batas.">
            <Input id="p-multiple" inputMode="decimal" value={form.max_salary_multiple} onChange={(e) => set("max_salary_multiple", e.target.value)} className="bg-card" />
          </Field>
          <Field id="p-amount" label="Batas nominal (Rp)" hint="Kosongkan bila tanpa batas.">
            <MoneyInput id="p-amount" value={form.max_amount} onValueChange={(v) => set("max_amount", v)} className="bg-card" />
          </Field>
          <Field id="p-tenor" label="Tenor maksimal (bulan)">
            <Input id="p-tenor" inputMode="numeric" value={form.max_tenor_months} onChange={(e) => set("max_tenor_months", e.target.value.replace(/\D/g, ""))} className="bg-card" />
          </Field>
          <Field id="p-service" label="Masa kerja minimal (bulan)">
            <Input id="p-service" inputMode="numeric" value={form.min_service_months} onChange={(e) => set("min_service_months", e.target.value.replace(/\D/g, ""))} className="bg-card" />
          </Field>
        </CardContent>
      </Card>
      <Card>
        <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-2">
          <div className="flex items-center gap-3 md:col-span-2">
            <Checkbox id="p-penalty" checked={form.penalty_enabled} onCheckedChange={(v) => set("penalty_enabled", v === true)} />
            <Label htmlFor="p-penalty" className="text-sm font-medium">Kenakan denda keterlambatan</Label>
          </div>
          {form.penalty_enabled && (
            <>
              <Field id="p-pkind" label="Jenis denda">
                <Select value={form.penalty_kind} onValueChange={(v) => set("penalty_kind", v)}>
                  <SelectTrigger id="p-pkind" className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="RATE_PER_DAY">Persen per hari dari cicilan yang menunggak</SelectItem>
                    <SelectItem value="FLAT_PER_MONTH">Nominal tetap per bulan terlambat</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              <Field id="p-pvalue" label={form.penalty_kind === "RATE_PER_DAY" ? "Denda per hari (%)" : "Denda per bulan (Rp)"}>
                <Input id="p-pvalue" inputMode="decimal" value={form.penalty_value} onChange={(e) => set("penalty_value", e.target.value)} className="bg-card" />
              </Field>
              <Field id="p-grace" label="Masa tenggang (hari)">
                <Input id="p-grace" inputMode="numeric" value={form.penalty_grace_days} onChange={(e) => set("penalty_grace_days", e.target.value.replace(/\D/g, ""))} className="bg-card" />
              </Field>
              <Field id="p-cap" label="Batas total denda (% dari pokok)" hint="Isi 0 bila tanpa batas.">
                <Input id="p-cap" inputMode="numeric" value={form.penalty_cap_pct} onChange={(e) => set("penalty_cap_pct", e.target.value.replace(/\D/g, ""))} className="bg-card" />
              </Field>
            </>
          )}
          <div className="md:col-span-2">
            <Field
              id="p-early"
              label="Kalau karyawan membayar lebih awal"
              hint="Bunga tetap dibayar penuh: uang lebih menutup cicilan berikutnya, jadwal dan bunga tidak berubah. Hitung ulang jadwal: uang lebih mengurangi pokok, lalu sisa jadwal dan bunganya dihitung ulang dari sisa pokok (pilih percepat tenor atau kurangi cicilan saat mencatat pembayaran)."
            >
              <Select value={form.early_repayment} onValueChange={(v) => set("early_repayment", v)}>
                <SelectTrigger id="p-early" className="bg-card"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="KEEP_INTEREST">Bunga tetap dibayar penuh</SelectItem>
                  <SelectItem value="RECALCULATE">Hitung ulang jadwal dari sisa pokok</SelectItem>
                </SelectContent>
              </Select>
            </Field>
          </div>
          <Field id="p-postpone" label="Tunda cicilan maksimal (bulan)" hint="Isi 0 bila cicilan tidak boleh ditunda.">
            <Input id="p-postpone" inputMode="numeric" value={form.max_postpone_months} onChange={(e) => set("max_postpone_months", e.target.value.replace(/\D/g, ""))} className="bg-card" />
          </Field>
          <Field id="p-discount" label="Diskon pelunasan maksimal (%)" hint="Atas bunga dan denda terutang. 0 berarti tanpa diskon.">
            <Input id="p-discount" inputMode="numeric" value={form.payoff_discount_max_pct} onChange={(e) => set("payoff_discount_max_pct", e.target.value.replace(/\D/g, ""))} className="bg-card" />
          </Field>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/loans/products")}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Menyimpan..." : product ? "Simpan perubahan" : "Buat jenis pinjaman"}</Button>
      </div>
    </form>
  );
}
