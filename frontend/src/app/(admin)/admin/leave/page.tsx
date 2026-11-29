"use client";

import { Suspense, useEffect, useState } from "react";
import { format } from "date-fns";
import { id as idLocale } from "date-fns/locale";
import { Calendar as CalendarIcon, Clock, Plus, ShieldAlert, Sparkles, UserCheck } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { formatTanggal } from "@/lib/formatters";
import { ApprovalList } from "@/components/app/approval-list";
import { UrlTabs } from "@/components/app/url-tabs";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface CalendarEvent {
  id: string;
  employee_external_id: string;
  employee_name: string;
  department: string;
  leave_type_name: string;
  start_date: string;
  end_date: string;
  total_days: number;
  status: string;
  reason: string;
}

function CalendarTab() {
  const [month, setMonth] = useState(format(new Date(), "yyyy-MM"));
  const [department, setDepartment] = useState("all");
  const [events, setEvents] = useState<CalendarEvent[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setLoading(true);
    const [yearStr, monthStr] = month.split("-");
    const y = parseInt(yearStr, 10);
    const m = parseInt(monthStr, 10);
    const startDate = `${y}-${String(m).padStart(2, "0")}-01`;
    const lastDay = new Date(y, m, 0).getDate();
    const endDate = `${y}-${String(m).padStart(2, "0")}-${lastDay}`;

    const url = `/api/admin/leave/calendar?start_date=${startDate}&end_date=${endDate}${department !== "all" ? `&department=${encodeURIComponent(department)}` : ""}`;
    apiFetch<CalendarEvent[]>(url)
      .then((data) => setEvents(data || []))
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kalender cuti"))
      .finally(() => setLoading(false));
  }, [month, department]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Input
            type="month"
            value={month}
            onChange={(e) => setMonth(e.target.value)}
            className="h-9 w-40 bg-card text-sm"
          />
          <Select value={department} onValueChange={setDepartment}>
            <SelectTrigger className="h-9 w-48 bg-card text-sm">
              <SelectValue placeholder="Semua Departemen" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Semua Departemen</SelectItem>
              <SelectItem value="Engineering">Engineering</SelectItem>
              <SelectItem value="Keuangan">Keuangan</SelectItem>
              <SelectItem value="Operasional">Operasional</SelectItem>
              <SelectItem value="Pemasaran">Pemasaran</SelectItem>
              <SelectItem value="SDM">SDM</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="text-sm text-muted-foreground">
          Total cuti bulan ini: <span className="font-semibold text-foreground">{events.length}</span> pengajuan
        </div>
      </div>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Departemen</TableHead>
              <TableHead>Jenis Cuti</TableHead>
              <TableHead>Periode</TableHead>
              <TableHead className="text-right">Durasi</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Keterangan</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {events.map((ev) => (
              <TableRow key={ev.id}>
                <TableCell>
                  <span className="font-medium text-foreground">{ev.employee_name}</span>
                  <span className="ml-2 text-xs text-muted-foreground">{ev.employee_external_id}</span>
                </TableCell>
                <TableCell>{ev.department}</TableCell>
                <TableCell>
                  <Badge variant="outline" className="text-xs bg-muted/50 text-foreground">
                    {ev.leave_type_name}
                  </Badge>
                </TableCell>
                <TableCell className="text-sm text-muted-foreground">
                  {formatTanggal(ev.start_date)} - {formatTanggal(ev.end_date)}
                </TableCell>
                <TableCell className="text-right font-medium text-foreground">
                  {ev.total_days} hari
                </TableCell>
                <TableCell>
                  <Badge variant="outline" className={ev.status === "approved" ? "bg-success/10 text-success border-success/30 text-xs" : "bg-warning/10 text-warning border-warning/30 text-xs"}>
                    {ev.status === "approved" ? "Disetujui" : "Menunggu"}
                  </Badge>
                </TableCell>
                <TableCell className="text-sm text-muted-foreground max-w-xs truncate">{ev.reason || "-"}</TableCell>
              </TableRow>
            ))}
            {events.length === 0 && !loading && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">
                  Tidak ada jadwal cuti karyawan pada bulan ini.
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

export default function AdminLeavePage() {
  const user = getAuthUser();
  const canManage = can(user, P.leaveManage);

  // Dialog states
  const [accrueOpen, setAccrueOpen] = useState(false);
  const [accrueAmount, setAccrueAmount] = useState("1.0");
  const [accrueNotes, setAccrueNotes] = useState("");

  const [jointOpen, setJointOpen] = useState(false);
  const [jointDate, setJointDate] = useState(format(new Date(), "yyyy-MM-dd"));
  const [jointReason, setJointReason] = useState("Cuti Bersama Nasional");

  const [expireOpen, setExpireOpen] = useState(false);
  const [expireYear, setExpireYear] = useState(String(new Date().getFullYear() - 1));

  const [submitting, setSubmitting] = useState(false);

  const handleAccrue = async () => {
    setSubmitting(true);
    try {
      const res = await apiFetch<{ message: string; count: number }>("/api/admin/leave/accrue", {
        method: "POST",
        body: JSON.stringify({ amount: parseFloat(accrueAmount) || 1.0, notes: accrueNotes }),
      });
      toast.success(res.message);
      setAccrueOpen(false);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memproses akrual");
    } finally {
      setSubmitting(false);
    }
  };

  const handleJointLeave = async () => {
    setSubmitting(true);
    try {
      const res = await apiFetch<{ message: string; count: number }>("/api/admin/leave/joint-leave", {
        method: "POST",
        body: JSON.stringify({ date: jointDate, reason: jointReason }),
      });
      toast.success(res.message);
      setJointOpen(false);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memproses cuti bersama");
    } finally {
      setSubmitting(false);
    }
  };

  const handleExpireCarryOver = async () => {
    setSubmitting(true);
    try {
      const res = await apiFetch<{ message: string; expired_count: number }>("/api/admin/leave/expire-carryover", {
        method: "POST",
        body: JSON.stringify({ year: parseInt(expireYear, 10) }),
      });
      toast.success(res.message);
      setExpireOpen(false);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memproses kadaluarsa");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Suspense fallback={null}>
      <div className="w-full space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-xl font-semibold tracking-tight text-foreground">Manajemen Cuti</h2>
          {canManage && (
            <div className="flex flex-wrap items-center gap-2">
              {/* Accrual Dialog */}
              <Dialog open={accrueOpen} onOpenChange={setAccrueOpen}>
                <DialogTrigger asChild>
                  <Button variant="outline" size="sm" className="h-9 gap-1.5 text-sm bg-card">
                    <Sparkles className="size-4 text-warning" /> Akrual Otomatis
                  </Button>
                </DialogTrigger>
                <DialogContent>
                  <DialogHeader>
                    <DialogTitle>Jalankan Akrual Cuti Otomatis</DialogTitle>
                    <DialogDescription>
                      Tambahkan hak saldo cuti tahunan berjalan kepada seluruh karyawan aktif.
                    </DialogDescription>
                  </DialogHeader>
                  <div className="space-y-3 py-2">
                    <div className="space-y-1">
                      <Label htmlFor="amount">Jumlah Hari Cuti</Label>
                      <Input
                        id="amount"
                        type="number"
                        step="0.5"
                        value={accrueAmount}
                        onChange={(e) => setAccrueAmount(e.target.value)}
                      />
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="notes">Catatan Transaksi</Label>
                      <Input
                        id="notes"
                        placeholder="Contoh: Akrual hak cuti bulanan"
                        value={accrueNotes}
                        onChange={(e) => setAccrueNotes(e.target.value)}
                      />
                    </div>
                  </div>
                  <DialogFooter>
                    <Button variant="outline" onClick={() => setAccrueOpen(false)}>Batal</Button>
                    <Button onClick={handleAccrue} disabled={submitting}>
                      {submitting ? "Memproses..." : "Eksekusi Akrual"}
                    </Button>
                  </DialogFooter>
                </DialogContent>
              </Dialog>

              {/* Joint Leave Dialog */}
              <Dialog open={jointOpen} onOpenChange={setJointOpen}>
                <DialogTrigger asChild>
                  <Button variant="outline" size="sm" className="h-9 gap-1.5 text-sm bg-card">
                    <Clock className="size-4 text-blue-500" /> Potong Cuti Bersama
                  </Button>
                </DialogTrigger>
                <DialogContent>
                  <DialogHeader>
                    <DialogTitle>Potong Cuti Bersama Pemerintah</DialogTitle>
                    <DialogDescription>
                      Secara otomatis memotong 1 hari saldo cuti tahunan seluruh karyawan aktif sesuai keputusan cuti bersama SKB 3 Menteri.
                    </DialogDescription>
                  </DialogHeader>
                  <div className="space-y-3 py-2">
                    <div className="space-y-1">
                      <Label htmlFor="jdate">Tanggal Cuti Bersama</Label>
                      <Input
                        id="jdate"
                        type="date"
                        value={jointDate}
                        onChange={(e) => setJointDate(e.target.value)}
                      />
                    </div>
                    <div className="space-y-1">
                      <Label htmlFor="jreason">Nama Cuti Bersama</Label>
                      <Input
                        id="jreason"
                        value={jointReason}
                        onChange={(e) => setJointReason(e.target.value)}
                      />
                    </div>
                  </div>
                  <DialogFooter>
                    <Button variant="outline" onClick={() => setJointOpen(false)}>Batal</Button>
                    <Button onClick={handleJointLeave} disabled={submitting}>
                      {submitting ? "Memproses..." : "Terapkan Cuti Bersama"}
                    </Button>
                  </DialogFooter>
                </DialogContent>
              </Dialog>

              {/* Expire Carry-over Dialog */}
              <Dialog open={expireOpen} onOpenChange={setExpireOpen}>
                <DialogTrigger asChild>
                  <Button variant="outline" size="sm" className="h-9 gap-1.5 text-sm bg-card border-destructive/30 text-destructive hover:bg-destructive/10">
                    <ShieldAlert className="size-4" /> Hanguskan Carry-Over
                  </Button>
                </DialogTrigger>
                <DialogContent>
                  <DialogHeader>
                    <DialogTitle>Hanguskan Saldo Kadaluarsa</DialogTitle>
                    <DialogDescription>
                      Hanguskan sisa hak cuti tahun sebelumnya yang telah melewati batas periode carry-over (misal per 30 Juni).
                    </DialogDescription>
                  </DialogHeader>
                  <div className="space-y-3 py-2">
                    <div className="space-y-1">
                      <Label htmlFor="eyear">Tahun Hak Cuti</Label>
                      <Input
                        id="eyear"
                        type="number"
                        value={expireYear}
                        onChange={(e) => setExpireYear(e.target.value)}
                      />
                    </div>
                  </div>
                  <DialogFooter>
                    <Button variant="outline" onClick={() => setExpireOpen(false)}>Batal</Button>
                    <Button variant="destructive" onClick={handleExpireCarryOver} disabled={submitting}>
                      {submitting ? "Memproses..." : "Hanguskan Saldo"}
                    </Button>
                  </DialogFooter>
                </DialogContent>
              </Dialog>
            </div>
          )}
        </div>

        <UrlTabs values={["approvals", "calendar"]}>
          <TabsList>
            <TabsTrigger value="approvals">Pengajuan Cuti</TabsTrigger>
            <TabsTrigger value="calendar">Kalender Cuti Tim</TabsTrigger>
          </TabsList>
          <TabsContent value="approvals" className="mt-4">
            <div className="rounded-xl border border-border bg-card overflow-hidden">
              <ApprovalList kind="leave" emptyText="Belum ada pengajuan cuti." />
            </div>
          </TabsContent>
          <TabsContent value="calendar" className="mt-4">
            <CalendarTab />
          </TabsContent>
        </UrlTabs>
      </div>
    </Suspense>
  );
}
