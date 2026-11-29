"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { format, startOfMonth } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { formatRateBps, methodLabel } from "@/lib/loan-meta";
import type { LoanPreview } from "@/lib/loan-types";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface PortalProduct {
  id: string;
  name: string;
  method: string;
  rate_bps: number;
  max_tenor_months: number;
  max_salary_multiple: number;
  max_amount: number;
}

export default function PortalLoanRequestPage() {
  const router = useRouter();
  const [products, setProducts] = useState<PortalProduct[]>([]);
  const [productId, setProductId] = useState("");
  const [principal, setPrincipal] = useState<number | null>(null);
  const [tenor, setTenor] = useState("12");
  const [start, setStart] = useState(format(startOfMonth(new Date()), "yyyy-MM-dd"));
  const [notes, setNotes] = useState("");
  const [preview, setPreview] = useState<LoanPreview | null>(null);
  const [previewError, setPreviewError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const months = Number(tenor);
  const product = products.find((p) => p.id === productId);

  useEffect(() => {
    apiFetch<PortalProduct[]>("/api/portal/loan-products")
      .then((list) => {
        setProducts(list || []);
        setProductId((cur) => cur || list?.[0]?.id || "");
      })
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat jenis pinjaman"));
  }, []);

  useEffect(() => {
    setPreview(null);
    setPreviewError(null);
    if (!productId || !principal || !Number.isInteger(months) || months < 1) return;
    const timer = setTimeout(() => {
      apiFetch<LoanPreview>("/api/portal/loans/preview", {
        method: "POST",
        body: JSON.stringify({ product_id: productId, principal, tenor_months: months, start_month: start }),
      })
        .then(setPreview)
        .catch((err) => setPreviewError(err instanceof Error ? err.message : "Simulasi gagal"));
    }, 400);
    return () => clearTimeout(timer);
  }, [productId, principal, months, start]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!productId) return setError("Pilih jenis pinjaman.");
    if (!principal || principal < 1) return setError("Nominal pinjaman wajib diisi.");
    if (!Number.isInteger(months) || months < 1) return setError("Tenor harus bilangan bulat bulan.");
    setSubmitting(true);
    try {
      await apiFetch("/api/portal/loans", { method: "POST", body: JSON.stringify({ product_id: productId, principal, tenor_months: months, start_month: start, notes }) });
      toast.success("Pengajuan dikirim");
      router.push("/portal/loans");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengajukan pinjaman");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Ajukan Pinjaman</h2>
      <Card>
        <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-2">
          <Field
            id="r-product"
            label="Jenis pinjaman"
            hint={product ? `${methodLabel(product.method)}${product.rate_bps ? ` ${formatRateBps(product.rate_bps)}/tahun` : ""} · tenor maks ${product.max_tenor_months} bulan` : undefined}
          >
            <Select value={productId} onValueChange={setProductId}>
              <SelectTrigger id="r-product" className="bg-card"><SelectValue placeholder="Pilih jenis pinjaman" /></SelectTrigger>
              <SelectContent>{products.map((p) => <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          <Field id="r-principal" label="Nominal pinjaman (Rp)"><MoneyInput id="r-principal" value={principal} onValueChange={setPrincipal} className="bg-card" /></Field>
          <Field id="r-tenor" label="Tenor (bulan)"><Input id="r-tenor" inputMode="numeric" value={tenor} onChange={(e) => setTenor(e.target.value.replace(/\D/g, ""))} className="bg-card" /></Field>
          <Field id="r-start" label="Mulai dipotong (bulan)"><DatePicker id="r-start" value={start} onChange={setStart} /></Field>
          <div className="md:col-span-2"><Field id="r-notes" label="Keperluan"><Input id="r-notes" value={notes} onChange={(e) => setNotes(e.target.value)} className="bg-card" /></Field></div>
        </CardContent>
      </Card>
      {(preview || previewError) && (
        <Card>
          <CardContent className="space-y-3 p-5">
            <h3 className="text-sm font-semibold text-foreground">Simulasi cicilan</h3>
            {previewError && <p className="text-sm text-muted-foreground">{previewError}</p>}
            {preview && (
              <>
                <p className="text-sm text-muted-foreground">
                  Total bunga <span className="font-medium tabular-nums text-foreground">{formatRupiah(preview.interest_total)}</span> · total dibayar{" "}
                  <span className="font-medium tabular-nums text-foreground">{formatRupiah(preview.total)}</span>. Cicilan dipotong dari gaji.
                </p>
                <div className="max-h-72 overflow-auto rounded-lg border border-border">
                  <Table>
                    <TableHeader>
                      <TableRow className="hover:bg-transparent"><TableHead>Cicilan</TableHead><TableHead>Jatuh tempo</TableHead><TableHead className="text-right">Total</TableHead></TableRow>
                    </TableHeader>
                    <TableBody>
                      {preview.rows.map((r) => (
                        <TableRow key={r.seq}>
                          <TableCell className="text-sm">{r.seq}</TableCell>
                          <TableCell className="text-sm text-muted-foreground">{formatTanggal(r.due_month)}</TableCell>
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
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push("/portal/loans")}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Mengirim..." : "Kirim pengajuan"}</Button>
      </div>
    </form>
  );
}
