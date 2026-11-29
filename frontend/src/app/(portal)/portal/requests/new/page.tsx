"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { MoneyInput } from "@/components/ui/money-input";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { DatePicker } from "@/components/app/date-picker";

type RequestType = "overtime" | "reimbursement";

export default function NewRequestPage() {
  const router = useRouter();
  const [type, setType] = useState<RequestType>("overtime");
  const [date, setDate] = useState(() => format(new Date(), "yyyy-MM-dd"));
  const [hours, setHours] = useState("");
  const [amount, setAmount] = useState<number | null>(null);
  const [reason, setReason] = useState("");
  const [idempotencyKey] = useState(() => crypto.randomUUID());
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    const body: Record<string, unknown> = {
      type,
      request_date: date,
      reason,
      idempotency_key: idempotencyKey,
    };
    if (type === "overtime") {
      const h = Number(hours.replace(",", "."));
      if (!Number.isFinite(h) || h <= 0 || h > 24) {
        setError("Jam lembur harus antara 0 dan 24.");
        return;
      }
      body.hours = h;
    } else {
      if (amount === null || amount < 1) {
        setError("Nominal wajib diisi.");
        return;
      }
      body.amount = amount;
    }
    if (!reason.trim()) {
      setError("Alasan wajib diisi.");
      return;
    }

    setSubmitting(true);
    try {
      await apiFetch("/api/portal/requests", { method: "POST", body: JSON.stringify(body) });
      toast.success("Pengajuan berhasil dikirim");
      router.push("/portal/requests");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengirim pengajuan");
      setSubmitting(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="pb-6 border-b border-border">
        <h1 className="text-xl font-semibold tracking-tight text-foreground">Pengajuan Baru</h1>
      </div>

      <form onSubmit={handleSubmit} noValidate className="space-y-6">
        <Card className="rounded-xl border-border">
          <CardContent className="p-6 grid grid-cols-1 md:grid-cols-2 gap-6">
            <div className="space-y-2">
              <Label htmlFor="type">Jenis pengajuan</Label>
              <Select value={type} onValueChange={(v) => setType(v as RequestType)}>
                <SelectTrigger id="type" className="bg-card"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="overtime">Lembur</SelectItem>
                  <SelectItem value="reimbursement">Reimbursement</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-2">
              <Label htmlFor="date">Tanggal</Label>
              <DatePicker id="date" value={date} onChange={setDate} />
            </div>

            {type === "overtime" ? (
              <div className="space-y-2">
                <Label htmlFor="hours">Jam lembur</Label>
                <Input id="hours" inputMode="decimal" value={hours} onChange={(e) => setHours(e.target.value)} placeholder="Contoh 2,5" className="bg-card" />
              </div>
            ) : (
              <div className="space-y-2">
                <Label htmlFor="amount">Nominal (Rp)</Label>
                <MoneyInput id="amount" value={amount} onValueChange={setAmount} placeholder="Contoh 1.250.000" className="bg-card" />
              </div>
            )}

            <div className="space-y-2 md:col-span-2">
              <Label htmlFor="reason">Alasan</Label>
              <Textarea id="reason" value={reason} onChange={(e) => setReason(e.target.value)} />
            </div>

            {error && <p role="alert" className="md:col-span-2 text-sm text-destructive">{error}</p>}
          </CardContent>
        </Card>

        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => router.push("/portal/requests")}>Batal</Button>
          <Button type="submit" disabled={submitting} className="">
            {submitting ? "Mengirim..." : "Kirim Pengajuan"}
          </Button>
        </div>
      </form>
    </div>
  );
}
