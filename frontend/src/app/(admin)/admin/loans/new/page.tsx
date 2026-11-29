"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { format, startOfMonth } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { formatRateBps, methodLabel, penaltyLabel } from "@/lib/loan-meta";
import Link from "next/link";
import type { LoanPreview, LoanProduct } from "@/lib/loan-types";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError, PersonPicker } from "@/components/app/forms/form-parts";
import { EntityFieldSections, useEntityFields } from "@/components/app/forms/entity-fields";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function NewLoanPage() {
  const custom = useEntityFields("loan");
  const router = useRouter();
  const [products, setProducts] = useState<LoanProduct[]>([]);
  const [productId, setProductId] = useState("");
  const [preview, setPreview] = useState<LoanPreview | null>(null);
  const [previewError, setPreviewError] = useState<string | null>(null);
  const [employee, setEmployee] = useState("");
  const [principal, setPrincipal] = useState<number | null>(null);
  const [tenor, setTenor] = useState("12");
  const [start, setStart] = useState(format(startOfMonth(new Date()), "yyyy-MM-dd"));
  const [notes, setNotes] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const months = Number(tenor);
  const product = products.find((p) => p.id === productId);

  useEffect(() => {
    apiFetch<LoanProduct[]>("/api/admin/loan-products")
      .then((list) => {
        const active = (list || []).filter((p) => p.is_active);
        setProducts(active);
        setProductId((cur) => cur || active[0]?.id || "");
      })
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat jenis pinjaman"));
  }, []);

  useEffect(() => {
    setPreview(null);
    setPreviewError(null);
    if (!employee || !productId || !principal || !Number.isInteger(months) || months < 1) return;
    const timer = setTimeout(() => {
      apiFetch<LoanPreview>("/api/admin/loans/preview", {
        method: "POST",
        body: JSON.stringify({ employee_external_id: employee, product_id: productId, principal, tenor_months: months, start_month: start }),
      })
        .then(setPreview)
        .catch((err) => setPreviewError(err instanceof Error ? err.message : "Pratinjau gagal"));
    }, 400);
    return () => clearTimeout(timer);
  }, [employee, productId, principal, months, start]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!employee) return setError("Pilih karyawan.");
    if (!productId) return setError("Pilih jenis pinjaman.");
    if (principal === null || principal < 1) return setError("Nominal pinjaman wajib diisi.");
    if (!Number.isInteger(months) || months < 1) return setError("Tenor harus bilangan bulat bulan.");
    const missingExtra = custom.missingRequired();
    if (missingExtra) return setError(`${missingExtra} wajib diisi.`);
    setSubmitting(true);
    try {
      const res = await apiFetch<{ id: string }>("/api/admin/loans", {
        method: "POST",
        body: JSON.stringify({ employee_external_id: employee, product_id: productId, principal, tenor_months: months, start_month: start, notes }),
      });
      toast.success("Pengajuan pinjaman dikirim. Menunggu persetujuan orang lain.");
      await custom.save(res.id);
      router.push(`/admin/loans/${res.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat pinjaman");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Pinjaman Baru</h2>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-2 gap-5">
          <Field id="l-emp" label="Karyawan"><PersonPicker id="l-emp" value={employee} onChange={setEmployee} /></Field>
          <Field id="l-product" label="Jenis pinjaman">
            <Select value={productId} onValueChange={setProductId}>
              <SelectTrigger id="l-product" className="bg-card"><SelectValue placeholder="Pilih jenis pinjaman" /></SelectTrigger>
              <SelectContent>{products.map((p) => <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          {product && (
            <dl className="grid grid-cols-2 gap-x-6 gap-y-3 rounded-lg border border-border bg-muted/40 p-4 text-sm md:col-span-2 md:grid-cols-4">
              <div><dt className="text-xs text-muted-foreground">Metode bunga</dt><dd className="font-medium text-foreground">{methodLabel(product.method)}</dd></div>
              <div><dt className="text-xs text-muted-foreground">Bunga per tahun</dt><dd className="font-medium tabular-nums text-foreground">{formatRateBps(product.rate_bps)}</dd></div>
              <div><dt className="text-xs text-muted-foreground">Denda</dt><dd className="font-medium text-foreground">{penaltyLabel(product)}</dd></div>
              <div><dt className="text-xs text-muted-foreground">Batas</dt><dd className="font-medium text-foreground">{product.max_tenor_months} bln{product.max_salary_multiple > 0 ? ` · ${product.max_salary_multiple}× gaji` : ""}{product.max_amount > 0 ? ` · maks ${formatRupiah(product.max_amount)}` : ""}</dd></div>
              <p className="col-span-full text-xs text-muted-foreground">
                Bunga dan denda mengikuti jenis pinjaman, bukan diisi per pinjaman.{" "}
                <Link href={`/admin/loans/products/${product.id}/edit`} className="text-primary underline-offset-2 hover:underline">Ubah aturan jenis ini</Link>
                {" atau "}
                <Link href="/admin/loans/products/new" className="text-primary underline-offset-2 hover:underline">buat jenis baru (misalnya berbunga)</Link>.
              </p>
            </dl>
          )}
          <Field id="l-principal" label="Pokok pinjaman (Rp)"><MoneyInput id="l-principal" value={principal} onValueChange={setPrincipal} className="bg-card" /></Field>
          <Field id="l-tenor" label="Tenor (bulan)">
            <Input id="l-tenor" inputMode="numeric" value={tenor} onChange={(e) => setTenor(e.target.value.replace(/\D/g, ""))} className="bg-card" />
          </Field>
          <Field id="l-start" label="Mulai dipotong (bulan)"><DatePicker id="l-start" value={start} onChange={setStart} /></Field>
          <div className="md:col-span-2"><Field id="l-notes" label="Catatan"><Input id="l-notes" value={notes} onChange={(e) => setNotes(e.target.value)} className="bg-card" /></Field></div>
        </CardContent>
      </Card>
      {(preview || previewError) && (
        <Card>
          <CardContent className="space-y-3 p-5">
            <h3 className="text-sm font-semibold text-foreground">Pratinjau jadwal</h3>
            {previewError && <p className="text-sm text-muted-foreground">{previewError}</p>}
            {preview && (
              <>
                <p className="text-sm text-muted-foreground">
                  Total bunga <span className="font-medium tabular-nums text-foreground">{formatRupiah(preview.interest_total)}</span> · total dibayar{" "}
                  <span className="font-medium tabular-nums text-foreground">{formatRupiah(preview.total)}</span>. Sisa pembulatan masuk cicilan terakhir.
                </p>
                <div className="max-h-72 overflow-auto rounded-lg border border-border">
                  <Table>
                    <TableHeader>
                      <TableRow className="hover:bg-transparent">
                        <TableHead>Cicilan</TableHead><TableHead>Jatuh tempo</TableHead>
                        <TableHead className="text-right">Pokok</TableHead><TableHead className="text-right">Bunga</TableHead><TableHead className="text-right">Total</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {preview.rows.map((r) => (
                        <TableRow key={r.seq}>
                          <TableCell className="text-sm">{r.seq}</TableCell>
                          <TableCell className="text-sm text-muted-foreground">{formatTanggal(r.due_month)}</TableCell>
                          <TableCell className="text-right text-sm tabular-nums">{formatRupiah(r.principal)}</TableCell>
                          <TableCell className="text-right text-sm tabular-nums text-muted-foreground">{formatRupiah(r.interest)}</TableCell>
                          <TableCell className="text-right text-sm font-medium tabular-nums">{formatRupiah(r.total)}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              </>
            )}
          </CardContent>
        </Card>
      )}
      <EntityFieldSections state={custom} />
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/admin/loans")}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Menyimpan..." : "Ajukan Pinjaman"}</Button>
      </div>
    </form>
  );
}
