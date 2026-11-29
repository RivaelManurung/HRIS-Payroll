"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import type { PayoffQuote } from "@/lib/loan-types";
import { can, P } from "@/lib/roles";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { MoneyInput } from "@/components/ui/money-input";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";

interface LoanPayoffSheetProps {
  loanId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved: () => void;
}

export function LoanPayoffSheet({ loanId, open, onOpenChange, onSaved }: LoanPayoffSheetProps) {
  const canWaive = can(getAuthUser(), P.loansWaive);
  const [quote, setQuote] = useState<PayoffQuote | null>(null);
  const [discount, setDiscount] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [key, setKey] = useState(() => crypto.randomUUID());

  useEffect(() => {
    if (!open) return;
    setQuote(null);
    setDiscount(null);
    setError(null);
    setKey(crypto.randomUUID());
    apiFetch<PayoffQuote>(`/api/admin/loans/${loanId}/payoff`).then(setQuote).catch((e) => setError(e instanceof Error ? e.message : "Gagal memuat kuotasi"));
  }, [open, loanId]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!quote) return;
    if ((discount ?? 0) > quote.discount_max) return setError(`Diskon maksimal ${formatRupiah(quote.discount_max)}.`);
    setSubmitting(true);
    try {
      await apiFetch(`/api/admin/loans/${loanId}/payoff`, { method: "POST", body: JSON.stringify({ discount: discount ?? 0, idempotency_key: key }) });
      toast.success("Pinjaman dilunasi");
      onOpenChange(false);
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal melunasi pinjaman");
    } finally {
      setSubmitting(false);
    }
  };

  const row = "flex items-center justify-between border-b border-border py-2 text-sm last:border-0";
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="flex w-full flex-col gap-0 sm:max-w-md">
        <form onSubmit={submit} noValidate className="flex h-full flex-col">
          <SheetHeader>
            <SheetTitle>Lunasi pinjaman</SheetTitle>
            <SheetDescription>Bunga bulan-bulan yang belum ditagih tidak dikenakan. Cicilan berikutnya dibatalkan dan pinjaman ditutup sebagai lunas.</SheetDescription>
          </SheetHeader>
          <div className="flex-1 space-y-5 overflow-y-auto px-6 py-5">
            {quote ? (
              <>
                <div>
                  <div className={row}><span className="text-muted-foreground">Sisa pokok</span><span className="tabular-nums">{formatRupiah(quote.principal)}</span></div>
                  <div className={row}><span className="text-muted-foreground">Bunga yang sudah ditagih</span><span className="tabular-nums">{formatRupiah(quote.interest)}</span></div>
                  <div className={row}><span className="text-muted-foreground">Denda terutang</span><span className="tabular-nums">{formatRupiah(quote.penalty)}</span></div>
                  {(discount ?? 0) > 0 && <div className={row}><span className="text-muted-foreground">Diskon</span><span className="tabular-nums">-{formatRupiah(discount)}</span></div>}
                  <div className={`${row} font-semibold`}><span>Total pelunasan</span><span className="tabular-nums">{formatRupiah(quote.total - (discount ?? 0))}</span></div>
                </div>
                {canWaive && quote.discount_max > 0 && (
                  <Field id="po-discount" label="Diskon (Rp)" hint={`Atas bunga dan denda, maksimal ${formatRupiah(quote.discount_max)} sesuai jenis pinjaman.`}>
                    <MoneyInput id="po-discount" value={discount} onValueChange={setDiscount} className="bg-card" />
                  </Field>
                )}
              </>
            ) : (
              !error && <p className="text-sm text-muted-foreground">Memuat kuotasi...</p>
            )}
            <FormError message={error} />
          </div>
          <SheetFooter className="gap-2 border-t border-border px-6 py-4 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
            <Button type="submit" disabled={submitting || !quote}>{submitting ? "Memproses..." : "Lunasi pinjaman"}</Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}
