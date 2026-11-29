"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { endOfMonth, format } from "date-fns";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatMonthName } from "@/lib/formatters";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { DatePicker } from "@/components/app/date-picker";

const MONTHS = Array.from({ length: 12 }, (_, i) => i + 1);

function monthRange(year: number, month: number): { start: string; end: string } {
  const first = new Date(year, month - 1, 1);
  return { start: format(first, "yyyy-MM-dd"), end: format(endOfMonth(first), "yyyy-MM-dd") };
}

export default function NewPayrollPeriodPage() {
  const router = useRouter();
  const today = new Date();
  const [year, setYear] = useState(today.getFullYear());
  const [month, setMonth] = useState(today.getMonth() + 1);
  const [startDate, setStartDate] = useState(() => monthRange(today.getFullYear(), today.getMonth() + 1).start);
  const [endDate, setEndDate] = useState(() => monthRange(today.getFullYear(), today.getMonth() + 1).end);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const years = [today.getFullYear() - 1, today.getFullYear(), today.getFullYear() + 1];

  const changePeriod = (nextYear: number, nextMonth: number) => {
    setYear(nextYear);
    setMonth(nextMonth);
    const range = monthRange(nextYear, nextMonth);
    setStartDate(range.start);
    setEndDate(range.end);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!startDate || !endDate || endDate < startDate) {
      setError("Tanggal selesai tidak boleh sebelum tanggal mulai.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await apiFetch("/api/admin/payroll/periods", {
        method: "POST",
        body: JSON.stringify({
          name: `Payroll ${formatMonthName(month)} ${year}`,
          year,
          month,
          start_date: startDate,
          end_date: endDate,
        }),
      });
      toast.success("Periode payroll baru berhasil dibuat");
      router.push("/admin/payroll");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat periode payroll");
      setSubmitting(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="pb-6 border-b border-border">
        <h1 className="text-xl font-semibold tracking-tight text-foreground">Buka Periode Payroll Baru</h1>
      </div>

      <form onSubmit={handleSubmit} noValidate className="space-y-6">
        <Card className="rounded-xl border-border">
          <CardContent className="p-6 grid grid-cols-1 md:grid-cols-2 gap-6">
            <div className="space-y-2">
              <Label htmlFor="month">Bulan</Label>
              <Select value={String(month)} onValueChange={(v) => changePeriod(year, Number(v))}>
                <SelectTrigger id="month" className="bg-card">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {MONTHS.map((m) => (
                    <SelectItem key={m} value={String(m)}>{formatMonthName(m)}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-2">
              <Label htmlFor="year">Tahun</Label>
              <Select value={String(year)} onValueChange={(v) => changePeriod(Number(v), month)}>
                <SelectTrigger id="year" className="bg-card">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {years.map((y) => (
                    <SelectItem key={y} value={String(y)}>{y}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className="space-y-2">
              <Label htmlFor="start-date">Tanggal mulai</Label>
              <DatePicker id="start-date" value={startDate} onChange={setStartDate} />
            </div>

            <div className="space-y-2">
              <Label htmlFor="end-date">Tanggal selesai</Label>
              <DatePicker id="end-date" value={endDate} onChange={setEndDate} fromDate={startDate} />
            </div>

            {error && (
              <p role="alert" className="md:col-span-2 text-sm text-destructive">{error}</p>
            )}
          </CardContent>
        </Card>

        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => router.push("/admin/payroll")}>
            Batal
          </Button>
          <Button type="submit" disabled={submitting} className="">
            {submitting ? "Menyimpan..." : "Buka Periode"}
          </Button>
        </div>
      </form>
    </div>
  );
}
