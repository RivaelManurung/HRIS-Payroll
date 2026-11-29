"use client";

import { Suspense, useEffect, useMemo, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { toast } from "sonner";
import { ApiError, apiFetch } from "@/lib/api";
import {
  DEFAULT_MAX_DAYS_BACK, correctionErrorTitle, earliestCorrectionDate, previewTimes, validateCorrection,
  type CorrectionErrors, type RecordImage,
} from "@/lib/attendance-corrections";
import type { ClockRecord } from "@/lib/attendance-clock";
import { friendlyMessage } from "@/lib/error-message";
import { formatTanggal } from "@/lib/formatters";
import { imageText } from "@/components/app/attendance-history-dialog";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

interface Month {
  records: ClockRecord[];
  shift: { name: string; start: string; end: string; grace_minutes: number } | null;
  work_date: string;
  correction_max_days_back: number;
}

function Content() {
  const router = useRouter();
  const preset = useSearchParams().get("date") ?? "";
  const [meta, setMeta] = useState<Month | null>(null);
  const [date, setDate] = useState(preset);
  const [clockIn, setClockIn] = useState("");
  const [clockOut, setClockOut] = useState("");
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<CorrectionErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const month = (date || preset || "").slice(0, 7);
  useEffect(() => {
    apiFetch<Month>(`/api/portal/attendance${month ? `?month=${month}` : ""}`)
      .then(setMeta)
      .catch((e) => toast.error(friendlyMessage(e, "Data kehadiran belum bisa dimuat")));
  }, [month]);

  const today = meta?.work_date ?? "";
  const maxDays = meta?.correction_max_days_back ?? DEFAULT_MAX_DAYS_BACK;
  const earliest = today ? earliestCorrectionDate(today, maxDays) : null;
  const original: RecordImage | null = useMemo(() => {
    const r = meta?.records.find((x) => x.date === date);
    return r ? { exists: true, clock_in: r.clock_in, clock_out: r.clock_out, late_minutes: r.late_minutes, early_leave_minutes: r.early_leave_minutes } : { exists: false };
  }, [meta, date]);
  const preview = previewTimes(meta?.shift ?? null, clockIn, clockOut);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    const found = validateCorrection({ date, clockIn, clockOut, reason }, today || date, maxDays);
    setErrors(found);
    if (Object.keys(found).length > 0) return;
    setSubmitting(true);
    try {
      await apiFetch("/api/portal/attendance/corrections", { method: "POST", body: JSON.stringify({ work_date: date, clock_in: clockIn, clock_out: clockOut, reason: reason.trim() }) });
      toast.success("Pengajuan koreksi dikirim");
      router.push("/portal/attendance/corrections");
    } catch (err) {
      const title = err instanceof ApiError ? correctionErrorTitle(err.code) : null;
      setFormError(title ? `${title}. ${friendlyMessage(err)}` : friendlyMessage(err, "Pengajuan belum bisa dikirim"));
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Ajukan Koreksi Absensi</h2>
      <Card>
        <CardContent className="space-y-1 p-5 text-sm text-muted-foreground">
          <p>Koreksi dapat diajukan sampai {maxDays} hari ke belakang{earliest ? ` (mulai ${formatTanggal(earliest)})` : ""}. Atasan langsung atau HR akan memutuskannya; absensi baru berubah setelah disetujui.</p>
          <p>Tanggal yang masuk periode payroll yang sudah dikunci atau dibayar tidak dapat dikoreksi. Hubungi HR bila itu terjadi.</p>
        </CardContent>
      </Card>
      <Card>
        <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-3">
          <Field id="k-date" label="Tanggal yang dikoreksi"><DatePicker id="k-date" value={date} onChange={setDate} /></Field>
          <Field id="k-in" label="Jam masuk yang benar (HH:MM)"><Input id="k-in" inputMode="numeric" placeholder="08:00" value={clockIn} onChange={(e) => setClockIn(e.target.value)} className="bg-card" /></Field>
          <Field id="k-out" label="Jam pulang yang benar (HH:MM)" hint="Kosongkan bila belum pulang."><Input id="k-out" inputMode="numeric" placeholder="17:00" value={clockOut} onChange={(e) => setClockOut(e.target.value)} className="bg-card" /></Field>
          {(errors.date || errors.clockIn || errors.clockOut) && (
            <p role="alert" className="text-sm text-destructive md:col-span-3">{[errors.date, errors.clockIn, errors.clockOut].filter(Boolean).join(" ")}</p>
          )}
          <div className="md:col-span-3">
            <Field id="k-reason" label="Alasan koreksi" hint="Jelaskan apa yang terjadi, minimal 10 karakter.">
              <Textarea id="k-reason" maxLength={1000} value={reason} onChange={(e) => setReason(e.target.value)} />
            </Field>
            {errors.reason && <p role="alert" className="mt-1 text-sm text-destructive">{errors.reason}</p>}
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardHeader><CardTitle className="text-base">Pratinjau sebelum dan sesudah</CardTitle></CardHeader>
        <CardContent className="space-y-2 text-sm">
          <p className="text-muted-foreground">Sebelum: <span className="text-foreground">{date ? imageText(original) : "Pilih tanggal"}</span></p>
          <p className="text-muted-foreground">
            Sesudah: <span className="text-foreground">Masuk {clockIn || "-"} · Pulang {clockOut || "-"}
              {preview ? ` · Terlambat ${preview.late} mnt · Pulang cepat ${preview.early} mnt` : ""}</span>
          </p>
          <p className="text-sm text-muted-foreground">Keterlambatan dihitung ulang server dari shift pada tanggal itu; angka di atas perkiraan.</p>
        </CardContent>
      </Card>
      <FormError message={formError} />
      <div className="sticky bottom-0 flex justify-end gap-2 bg-background py-3">
        <Button type="button" variant="outline" onClick={() => router.push("/portal/attendance")}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Mengirim..." : "Kirim Pengajuan"}</Button>
      </div>
    </form>
  );
}

export default function NewCorrectionPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
