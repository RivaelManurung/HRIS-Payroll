"use client";

import { useEffect, useState } from "react";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";

interface PaymentQuote {
  date: string;
  owed_interest: number;
  owed_principal: number;
  owed_penalty: number;
  owed_total: number;
  outstanding_principal: number;
  next_installment: { amount: number; due: string };
  policy: string;
  allocation: {
    interest: number;
    principal: number;
    penalty: number;
    ahead: number;
    excess: number;
    recalc?: { old_count: number; old_installment: number; old_interest: number; new_count: number; new_installment: number; new_interest: number };
    installments: Array<{ seq: number; due: string; total: number; paid_now: number; paid_after: number; settled: boolean }>;
  } | null;
}

interface LoanPaymentSheetProps {
  loanId: string;
  borrower: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved: () => void;
  onPayoff: () => void;
}

export function LoanPaymentSheet({ loanId, borrower, open, onOpenChange, onSaved, onPayoff }: LoanPaymentSheetProps) {
  const [amount, setAmount] = useState<number | null>(null);
  const [date, setDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [channel, setChannel] = useState("transfer");
  const [note, setNote] = useState("");
  const [mode, setMode] = useState("SHORTEN_TENOR");
  const [quote, setQuote] = useState<PaymentQuote | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  // One key per opening, so a double click or a retry is recorded once.
  const [key, setKey] = useState(() => crypto.randomUUID());

  useEffect(() => {
    if (!open) return;
    setAmount(null);
    setNote("");
    setError(null);
    setKey(crypto.randomUUID());
  }, [open]);

  // The server splits the amount, so the preview always matches what will be recorded.
  useEffect(() => {
    if (!open) return;
    const timer = setTimeout(() => {
      apiFetch<PaymentQuote>(`/api/admin/loans/${loanId}/payment-quote?date=${date}${amount ? `&amount=${amount}&mode=${mode}` : ""}`)
        .then(setQuote)
        .catch((e) => setError(e instanceof Error ? e.message : "Gagal memuat tagihan"));
    }, 250);
    return () => clearTimeout(timer);
  }, [open, loanId, date, amount, mode]);

  const split = amount ? quote?.allocation ?? null : null;
  const dueCovered = split ? split.interest + split.principal + split.penalty - split.ahead : 0;
  const remaining = quote ? Math.max(0, quote.owed_total - dueCovered) : 0;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (amount === null || amount < 1) return setError("Nominal pembayaran wajib diisi.");
    if (split && split.excess > 0) return setError("Nominal melebihi tagihan. Gunakan Lunasi sekarang untuk melunasi seluruhnya.");
    setSubmitting(true);
    try {
      await apiFetch(`/api/admin/loans/${loanId}/payments`, { method: "POST", body: JSON.stringify({ amount, date, channel, note, mode, idempotency_key: key }) });
      toast.success("Pembayaran dicatat");
      onOpenChange(false);
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mencatat pembayaran");
    } finally {
      setSubmitting(false);
    }
  };

  const chip = "rounded-full border border-border bg-card px-3 py-1 text-xs font-medium text-foreground transition-colors hover:border-primary hover:bg-accent disabled:pointer-events-none disabled:opacity-50";
  const row = "flex items-center justify-between py-1.5 text-sm";
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="flex w-full flex-col gap-0 sm:max-w-md">
        <form onSubmit={submit} noValidate className="flex h-full min-h-0 flex-col">
          <SheetHeader>
            <SheetTitle>Catat pembayaran</SheetTitle>
            <SheetDescription>Pinjaman {borrower}. Yang sudah jatuh tempo ditutup lebih dulu (bunga, pokok, denda); kelebihannya membayar cicilan berikutnya di muka.</SheetDescription>
          </SheetHeader>
          <div className="flex-1 space-y-6 overflow-y-auto px-6 py-5">
            <section className="rounded-xl border border-border bg-muted/40 p-4">
              <h3 className="mb-1 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Tagihan per {formatTanggal(date)}</h3>
              {quote ? (
                <div className="divide-y divide-border">
                  <div className={row}><span className="text-muted-foreground">Bunga jatuh tempo</span><span className="tabular-nums">{formatRupiah(quote.owed_interest)}</span></div>
                  <div className={row}><span className="text-muted-foreground">Pokok jatuh tempo</span><span className="tabular-nums">{formatRupiah(quote.owed_principal)}</span></div>
                  <div className={row}><span className="text-muted-foreground">Denda terutang</span><span className="tabular-nums">{formatRupiah(quote.owed_penalty)}</span></div>
                  <div className={`${row} font-semibold`}><span>Total tagihan</span><span className="tabular-nums">{formatRupiah(quote.owed_total)}</span></div>
                </div>
              ) : (
                <p className="py-2 text-sm text-muted-foreground">Memuat tagihan...</p>
              )}
              {quote && quote.next_installment.amount > 0 && (
                <p className="mt-2 text-xs text-muted-foreground">
                  Cicilan berikutnya {formatRupiah(quote.next_installment.amount)} jatuh tempo {formatTanggal(quote.next_installment.due)}.
                </p>
              )}
            </section>

            <Field id="pay-amount" label="Nominal dibayar (Rp)">
              <MoneyInput id="pay-amount" value={amount} onValueChange={setAmount} className="bg-card" />
            </Field>
            {quote && (
              <div className="-mt-3 flex flex-wrap gap-2">
                <button type="button" className={chip} disabled={quote.owed_total <= 0} onClick={() => setAmount(quote.owed_total)}>Seluruh tagihan · {formatRupiah(quote.owed_total)}</button>
                <button type="button" className={chip} disabled={quote.next_installment.amount <= 0} onClick={() => setAmount(quote.next_installment.amount)}>Cicilan berikutnya · {formatRupiah(quote.next_installment.amount)}</button>
              </div>
            )}

            {split?.recalc && split.ahead > 0 && (
              <section className="space-y-3 rounded-xl border border-border p-4">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Pembayaran lebih mengurangi pokok</h3>
                <div className="grid grid-cols-2 gap-2">
                  {[
                    { value: "SHORTEN_TENOR", label: "Percepat tenor", hint: "Cicilan tetap, bulan berkurang" },
                    { value: "REDUCE_INSTALLMENT", label: "Kurangi cicilan", hint: "Bulan tetap, cicilan mengecil" },
                  ].map((o) => (
                    <button
                      key={o.value}
                      type="button"
                      onClick={() => setMode(o.value)}
                      className={`rounded-lg border p-3 text-left text-sm transition-colors ${mode === o.value ? "border-primary bg-accent" : "border-border hover:bg-muted/50"}`}
                    >
                      <p className="font-medium text-foreground">{o.label}</p>
                      <p className="text-xs text-muted-foreground">{o.hint}</p>
                    </button>
                  ))}
                </div>
                <div className="divide-y divide-border text-sm">
                  <div className={row}><span className="text-muted-foreground">Sebelumnya</span><span className="tabular-nums">{split.recalc.old_count} × {formatRupiah(split.recalc.old_installment)}</span></div>
                  <div className={`${row} font-medium`}><span>Jadwal baru</span><span className="tabular-nums">{split.recalc.new_count} × {formatRupiah(split.recalc.new_installment)}</span></div>
                  {split.recalc.old_interest > split.recalc.new_interest && (
                    <div className={row}><span className="text-muted-foreground">Bunga lebih hemat</span><span className="tabular-nums text-success">{formatRupiah(split.recalc.old_interest - split.recalc.new_interest)}</span></div>
                  )}
                </div>
              </section>
            )}

            {split && split.installments.length > 0 && (
              <section className="rounded-xl border border-border p-4">
                <h3 className="mb-1 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Cicilan yang ditutup</h3>
                <ul className="divide-y divide-border">
                  {split.installments.map((i) => (
                    <li key={i.seq} className="flex items-center justify-between gap-3 py-2 text-sm">
                      <div>
                        <p className="font-medium text-foreground">Cicilan {i.seq}</p>
                        <p className="text-xs text-muted-foreground">Jatuh tempo {formatTanggal(i.due)}</p>
                      </div>
                      <div className="text-right">
                        <p className="tabular-nums text-foreground">{formatRupiah(i.paid_now)}</p>
                        <p className={`text-xs ${i.settled ? "text-success" : "text-warning"}`}>
                          {i.settled ? "Lunas" : `Sebagian · ${formatRupiah(i.paid_after)} dari ${formatRupiah(i.total)}`}
                        </p>
                      </div>
                    </li>
                  ))}
                </ul>
              </section>
            )}

            {split && (
              <section className="rounded-xl border border-border p-4">
                <h3 className="mb-1 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Rincian per komponen</h3>
                <div className="divide-y divide-border">
                  <div className={row}><span className="text-muted-foreground">Bunga</span><span className="tabular-nums">{formatRupiah(split.interest)}</span></div>
                  <div className={row}><span className="text-muted-foreground">Pokok</span><span className="tabular-nums">{formatRupiah(split.principal)}</span></div>
                  <div className={row}><span className="text-muted-foreground">Denda</span><span className="tabular-nums">{formatRupiah(split.penalty)}</span></div>
                  {split.ahead > 0 && <div className={row}><span className="text-muted-foreground">Termasuk dibayar di muka</span><span className="tabular-nums">{formatRupiah(split.ahead)}</span></div>}
                  <div className={`${row} font-medium`}><span>Sisa tagihan jatuh tempo</span><span className="tabular-nums">{formatRupiah(Math.max(0, remaining))}</span></div>
                </div>
                {split.excess > 0 && (
                  <p role="alert" className="mt-3 rounded-lg bg-warning/10 px-3 py-2 text-xs text-warning">
                    Melebihi sisa pinjaman sebesar {formatRupiah(split.excess)}.{" "}
                    <button type="button" className="font-semibold underline underline-offset-2" onClick={() => { onOpenChange(false); onPayoff(); }}>Lunasi sekarang</button> untuk membayar seluruhnya.
                  </p>
                )}
              </section>
            )}

            <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
              <Field id="pay-date" label="Tanggal pembayaran"><DatePicker id="pay-date" value={date} onChange={setDate} /></Field>
              <Field id="pay-channel" label="Cara pembayaran">
                <Select value={channel} onValueChange={setChannel}>
                  <SelectTrigger id="pay-channel" className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="transfer">Transfer</SelectItem>
                    <SelectItem value="cash">Tunai</SelectItem>
                    <SelectItem value="other">Lainnya</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
            </div>
            <Field id="pay-note" label="Catatan"><Input id="pay-note" placeholder="Nomor referensi atau keterangan" value={note} onChange={(e) => setNote(e.target.value)} className="bg-card" /></Field>
            <FormError message={error} />
          </div>
          <SheetFooter className="gap-2 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
            <Button type="submit" disabled={submitting || !amount || (split?.excess ?? 0) > 0}>
              {submitting ? "Menyimpan..." : amount ? `Catat ${formatRupiah(amount)}` : "Catat pembayaran"}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}
