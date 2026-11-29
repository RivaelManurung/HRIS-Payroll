"use client";

import { useEffect, useState } from "react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle, CardFooter } from "@/components/ui/card";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import { Textarea } from "@/components/ui/textarea";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { DatePicker } from "@/components/app/date-picker";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Calendar, Paperclip, Plus, Palmtree, HeartPulse, Clock, AlertCircle } from "lucide-react";
import { apiFetch } from "@/lib/api";
import { toast } from "sonner";

const MAX_FILE_BYTES = 5 * 1024 * 1024;

function toBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1] ?? "");
    reader.onerror = () => reject(new Error("Gagal membaca berkas"));
    reader.readAsDataURL(file);
  });
}

export default function EmployeeLeavePage() {
  const [balances, setBalances] = useState<any[]>([]);
  const [leaveTypeID, setLeaveTypeID] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [isHalfDay, setIsHalfDay] = useState(false);
  const [reason, setReason] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const selected = balances.find((b) => b.leave_type_id === leaveTypeID);
  const needsFile = Boolean(selected?.requires_attachment);

  useEffect(() => {
    loadBalances();
  }, []);

  async function loadBalances() {
    try {
      const res = await apiFetch<any[]>("/api/portal/leave/balance");
      setBalances(res || []);
      if (res && res.length > 0) {
        setLeaveTypeID(res[0].leave_type_id);
      }
    } catch (err: any) {
      console.error(err);
    }
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!leaveTypeID || !startDate || !endDate || !reason) {
      toast.error("Mohon lengkapi seluruh field formulir cuti");
      return;
    }

    if (needsFile && !file) {
      toast.error("Jenis cuti ini wajib melampirkan dokumen pendukung");
      return;
    }
    if (file && file.size > MAX_FILE_BYTES) {
      toast.error("Ukuran lampiran maksimal 5 MB");
      return;
    }

    setSubmitting(true);
    try {
      let attachmentId = "";
      if (file) {
        const up = await apiFetch<{ id: string }>("/api/portal/leave/attachments", {
          method: "POST",
          body: JSON.stringify({ filename: file.name, content_type: file.type, data_base64: await toBase64(file) }),
        });
        attachmentId = up.id;
      }
      const res = await apiFetch<any>("/api/portal/leave/requests", {
        method: "POST",
        body: JSON.stringify({
          leave_type_id: leaveTypeID,
          start_date: startDate,
          end_date: endDate,
          is_half_day: isHalfDay,
          reason,
          attachment_id: attachmentId,
        }),
      });
      toast.success(res.message);
      setStartDate("");
      setEndDate("");
      setReason("");
      setFile(null);
      loadBalances();
    } catch (err: any) {
      toast.error(err.message || "Gagal mengajukan cuti");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="w-full space-y-4">
      <div className="pb-6 border-b border-border">
        <h1 className="text-xl font-semibold tracking-tight text-foreground">Cuti & Izin</h1>
      </div>

      {/* Leave Balances Grid */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        {balances.map((b) => (
          <StatTile key={b.leave_type_id} label={b.name} value={b.balance_mode === "unlimited" ? "Tanpa batas" : `${b.balance} hari`} />
        ))}
      </div>

      {/* Form Submission */}
      <Card className="rounded-xl border-border">
        <CardHeader>
          <CardTitle>Formulir Pengajuan Cuti Baru
          </CardTitle>
        </CardHeader>
        <form onSubmit={handleSubmit} noValidate>
          <CardContent className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="leave-type">Jenis Cuti</Label>
                <Select value={leaveTypeID} onValueChange={setLeaveTypeID}>
                  <SelectTrigger id="leave-type" className="bg-card">
                    <SelectValue placeholder="Pilih jenis cuti" />
                  </SelectTrigger>
                  <SelectContent>
                    {balances.map((b) => (
                      <SelectItem key={b.leave_type_id} value={b.leave_type_id}>
                        {b.name} ({b.balance_mode === "unlimited" ? "tanpa batas" : `Sisa: ${b.balance} hari`})
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="flex items-center gap-3 sm:pt-6">
                <Checkbox
                  id="half-day"
                  checked={isHalfDay}
                  onCheckedChange={(v) => setIsHalfDay(v === true)}
                />
                <Label htmlFor="half-day" className="cursor-pointer">
                  Cuti Setengah Hari (0.5 hari kerja)
                </Label>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label htmlFor="start-date">Tanggal Mulai</Label>
                <DatePicker id="start-date" value={startDate} onChange={setStartDate} />
              </div>

              <div className="space-y-2">
                <Label htmlFor="end-date">Tanggal Selesai</Label>
                <DatePicker id="end-date" value={endDate} onChange={setEndDate} fromDate={startDate} />
              </div>
            </div>

            <div className="space-y-2">
              <Label htmlFor="leave-file" className="flex items-center gap-1.5"><Paperclip className="size-4" />Lampiran {needsFile ? "(wajib)" : "(opsional)"}</Label>
              <Input id="leave-file" type="file" accept=".pdf,.jpg,.jpeg,.png" onChange={(e) => setFile(e.target.files?.[0] ?? null)} className="bg-card" />
              <p className="text-sm text-muted-foreground">PDF, JPG, atau PNG, maksimal 5 MB. Contoh: surat dokter.</p>
            </div>

            <div className="space-y-2">
              <Label htmlFor="reason">Alasan Cuti</Label>
              <Textarea
                id="reason"
                placeholder="Tuliskan keterangan keperluan cuti..."
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </div>
          </CardContent>
          <CardFooter className="flex justify-end">
            <Button type="submit" disabled={submitting} className="gap-2">
              <Plus className="size-4" />
              {submitting ? "Mengirim..." : "Kirim Pengajuan Cuti"}
            </Button>
          </CardFooter>
        </form>
      </Card>
    </div>
  );
}
