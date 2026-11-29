"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { apiFetch, getAuthUser, UserSession } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { downloadPayslipPdf, type Payslip } from "@/lib/payslip";
import type { ApprovalRequest } from "@/lib/approvals";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { ApprovalTable } from "@/components/app/approval-table";
import { Button } from "@/components/ui/button";

interface LeaveBalance {
  leave_type_id: string;
  name: string;
  balance: number;
}

function greeting(hour: number): string {
  if (hour < 11) return "Selamat pagi";
  if (hour < 15) return "Selamat siang";
  if (hour < 18) return "Selamat sore";
  return "Selamat malam";
}

export default function EmployeeHomePage() {
  const [user, setUser] = useState<UserSession | null>(null);
  const [payslips, setPayslips] = useState<Payslip[]>([]);
  const [balances, setBalances] = useState<LeaveBalance[]>([]);
  const [requests, setRequests] = useState<ApprovalRequest[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    setUser(getAuthUser());
    Promise.allSettled([
      apiFetch<Payslip[]>("/api/portal/payslips"),
      apiFetch<LeaveBalance[]>("/api/portal/leave/balance"),
      apiFetch<ApprovalRequest[]>("/api/portal/requests"),
    ]).then(([p, b, r]) => {
      if (p.status === "fulfilled") setPayslips(p.value || []);
      if (b.status === "fulfilled") setBalances(b.value || []);
      if (r.status === "fulfilled") setRequests(r.value || []);
      setLoading(false);
    });
  }, []);

  const latest = payslips[0];
  const pendingCount = requests.filter((r) => r.status === "pending").length;

  const handleDownload = async () => {
    if (!latest) return;
    try {
      await downloadPayslipPdf(latest);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mengunduh slip gaji");
    }
  };

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 className="text-[28px] leading-9 font-semibold tracking-tight text-foreground">
              {greeting(new Date().getHours())}, {user?.name?.split(" ")[0] ?? "Karyawan"}
            </h2>
            <p className="text-sm text-muted-foreground mt-1">Ringkasan hari ini · PT Nusantara Digital</p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button asChild variant="outline" size="sm" className="h-9 text-sm bg-card">
              <Link href="/portal/requests/new">Lembur / Reimbursement</Link>
            </Button>
            <Button asChild size="sm" className="h-9 text-sm">
              <Link href="/portal/leave">Ajukan cuti</Link>
            </Button>
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <StatTile
          label="Slip gaji terakhir"
          value={latest ? formatRupiah(latest.net_income) : "Belum tersedia"}
          hint={latest ? latest.period_name : "Muncul setelah periode payroll diterbitkan"}
          accent="amber"
        />
        <StatTile
          label="Saldo cuti"
          value={balances.length ? `${balances.reduce((a, b) => a + b.balance, 0)} hari` : "-"}
          hint={balances.map((b) => `${b.name.split(" (")[0]} ${b.balance}`).join(" · ") || (loading ? "Memuat..." : "Belum ada saldo cuti")}
        />
        <StatTile label="Pengajuan menunggu" value={String(pendingCount)} hint="cuti · lembur · reimbursement" />
      </div>

      {latest && (
        <div>
          <Button variant="outline" size="sm" onClick={handleDownload} className="h-9 text-sm bg-card">
            Unduh slip gaji {latest.period_name} (PDF)
          </Button>
        </div>
      )}

      <div className="bg-card rounded-xl border border-border overflow-hidden">
        <div className="px-5 py-4 flex items-center justify-between border-b border-border">
          <h2 className="text-sm font-medium text-foreground">Pengajuan terbaru</h2>
          <Button asChild variant="ghost" size="sm" className="text-sm h-8 text-muted-foreground">
            <Link href="/portal/requests">Lihat semua →</Link>
          </Button>
        </div>
        <ApprovalTable items={requests.slice(0, 5)} loading={loading} emptyText="Belum ada pengajuan." />
      </div>
    </div>
  );
}
