"use client";

import { useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { format } from "date-fns";
import { toast } from "sonner";
import { ApiError, apiFetch } from "@/lib/api";
import { MIN_REASON, correctionErrorTitle } from "@/lib/attendance-corrections";
import { friendlyMessage } from "@/lib/error-message";
import { DatePicker } from "@/components/app/date-picker";
import { Field, FormError } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

export default function CorrectAttendancePage() {
  const { ext } = useParams<{ ext: string }>();
  const id = decodeURIComponent(ext);
  const router = useRouter();
  const [date, setDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [clockIn, setClockIn] = useState("08:00");
  const [clockOut, setClockOut] = useState("17:00");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const back = `/admin/attendance/${encodeURIComponent(id)}`;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (reason.trim().length < MIN_REASON) return setError(`Alasan koreksi wajib diisi, minimal ${MIN_REASON} karakter.`);
    setSubmitting(true);
    try {
      await apiFetch("/api/admin/attendance/records", {
        method: "PUT",
        body: JSON.stringify({ employee_external_id: id, work_date: date, clock_in: clockIn, clock_out: clockOut, reason: reason.trim() }),
      });
      toast.success("Koreksi kehadiran disimpan");
      router.push(back);
    } catch (err) {
      const title = err instanceof ApiError ? correctionErrorTitle(err.code) : null;
      setError(title ? `${title}. ${friendlyMessage(err)}` : friendlyMessage(err, "Gagal menyimpan koreksi"));
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Koreksi Kehadiran {id}</h2>
      <p className="text-sm text-muted-foreground">Koreksi langsung berlaku, tercatat di riwayat, dan hanya dapat dilakukan sampai batas mundur yang diatur perusahaan. Koreksi absensi Anda sendiri harus diajukan lewat portal. Periode payroll yang sudah dikunci tidak dapat dikoreksi.</p>
      <Card>
        <CardContent className="p-5 grid grid-cols-1 md:grid-cols-3 gap-5">
          <Field id="c-date" label="Tanggal"><DatePicker id="c-date" value={date} onChange={setDate} /></Field>
          <Field id="c-in" label="Jam masuk (HH:MM)"><Input id="c-in" value={clockIn} onChange={(e) => setClockIn(e.target.value)} className="bg-card" /></Field>
          <Field id="c-out" label="Jam pulang (HH:MM)" hint="Kosongkan bila belum pulang."><Input id="c-out" value={clockOut} onChange={(e) => setClockOut(e.target.value)} className="bg-card" /></Field>
          <div className="md:col-span-3"><Field id="c-reason" label="Alasan koreksi"><Textarea id="c-reason" value={reason} onChange={(e) => setReason(e.target.value)} /></Field></div>
        </CardContent>
      </Card>
      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(back)}>Batal</Button>
        <Button type="submit" disabled={submitting} className="">{submitting ? "Menyimpan..." : "Simpan Koreksi"}</Button>
      </div>
    </form>
  );
}
