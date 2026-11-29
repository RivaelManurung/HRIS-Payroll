"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { Banknote, CalendarDays, FileSignature, HandCoins, Inbox, Landmark, ShieldCheck, TrendingUp, UserCheck, UserPlus, Users, Wallet } from "lucide-react";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatMonthName } from "@/lib/formatters";
import { useApprovals } from "@/lib/approvals";
import { Button } from "@/components/ui/button";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { PayrollCostChart } from "@/components/app/dashboard/payroll-cost-chart";
import { ObligationsCard } from "@/components/app/dashboard/obligations-card";
import { BarsCard, DonutCard } from "@/components/app/dashboard/breakdown-card";
import { upcomingObligations } from "@/components/app/dashboard/obligations";
import { STATUS_LABEL } from "@/components/app/payroll-steps";

interface Period {
  id: string;
  name: string;
  month: number;
  year: number;
  start_date: string;
  status: string;
  total_gross: number;
  total_net: number;
}

interface Employee {
  department: string;
  employment_status: string;
  join_date: string;
  is_active: boolean;
}

const EMPLOYEE_PAGE_SIZE = 200;
const EMPLOYEE_MAX_PAGES = 25;

/** The dashboard charts need every employee; the API caps a page at 200, so read page by page. */
async function fetchAllEmployees(): Promise<Employee[]> {
  const all: Employee[] = [];
  for (let page = 1; page <= EMPLOYEE_MAX_PAGES; page++) {
    const rows = (await apiFetch<Employee[]>(`/api/admin/employees?limit=${EMPLOYEE_PAGE_SIZE}&page=${page}`)) || [];
    all.push(...rows);
    if (rows.length < EMPLOYEE_PAGE_SIZE) break;
  }
  return all;
}

interface DashboardMetrics {
  active_employees: number;
  headcount_total: number;
  ytd_payroll_cost: number;
  ytd_net_payroll: number;
  ytd_tax_paid: number;
  ytd_bpjs_paid: number;
  avg_net_salary: number;
  turnover_rate: number;
  attendance_rate: number;
}

const EMPLOYMENT_LABEL: Array<[RegExp, string]> = [
  [/perm|tetap/i, "Tetap (PKWTT)"],
  [/contract|kontrak|pkwt/i, "Kontrak (PKWT)"],
  [/prob/i, "Probation"],
  [/intern|magang/i, "Magang"],
];

function employmentLabel(raw: string): string {
  return EMPLOYMENT_LABEL.find(([re]) => re.test(raw))?.[1] ?? (raw || "Lainnya");
}

function greeting(hour: number): string {
  if (hour < 11) return "Selamat pagi";
  if (hour < 15) return "Selamat siang";
  if (hour < 18) return "Selamat sore";
  return "Selamat malam";
}

function countBy<T>(list: T[], key: (item: T) => string): Array<{ name: string; value: number }> {
  const map = new Map<string, number>();
  list.forEach((item) => map.set(key(item), (map.get(key(item)) ?? 0) + 1));
  return Array.from(map.entries()).map(([name, value]) => ({ name, value })).sort((a, b) => b.value - a.value);
}

function tenureBucket(joinDate: string, now: Date): string {
  const years = (now.getTime() - new Date(joinDate).getTime()) / (365.25 * 86_400_000);
  if (years < 1) return "< 1 th";
  if (years < 3) return "1-2 th";
  if (years < 6) return "3-5 th";
  return "> 5 th";
}

export default function AdminDashboardPage() {
  const user = getAuthUser();
  const [periods, setPeriods] = useState<Period[]>([]);
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [metrics, setMetrics] = useState<DashboardMetrics | null>(null);
  const { items: pending } = useApprovals("pending");
  const [expiringContracts, setExpiringContracts] = useState<number | null>(null);
  const [warnDays, setWarnDays] = useState(30);

  useEffect(() => {
    apiFetch<{ expiring_count: number; warning_days: number }>("/api/admin/contracts?state=expiring")
      .then((r) => { setExpiringContracts(r.expiring_count); setWarnDays(r.warning_days); })
      .catch(() => undefined);
    apiFetch<DashboardMetrics>("/api/admin/dashboard/metrics")
      .then((m) => setMetrics(m))
      .catch(() => undefined);
    Promise.allSettled([
      apiFetch<Period[]>("/api/admin/payroll/periods"),
      fetchAllEmployees(),
    ]).then(([p, e]) => {
      if (p.status === "fulfilled") setPeriods(p.value || []);
      if (e.status === "fulfilled") setEmployees(e.value || []);
    });
  }, []);

  const now = useMemo(() => new Date(), []);
  const active = employees.filter((e) => e.is_active);
  const obligations = useMemo(() => upcomingObligations(now), [now]);
  const dueSoon = obligations.filter((o) => o.daysLeft <= 7);
  const newHires = active.filter((e) => now.getTime() - new Date(e.join_date).getTime() <= 30 * 86_400_000).length;
  const started = periods.filter((p) => new Date(p.start_date).getTime() <= now.getTime());
  const latest = started[0];

  const chartData = [...started]
    .filter((p) => p.total_net > 0)
    .reverse()
    .slice(-6)
    .map((p) => ({ label: formatMonthName(p.month).slice(0, 3), net: p.total_net }));

  const statusSlices = countBy(active, (e) => employmentLabel(e.employment_status));
  const departments = countBy(active, (e) => e.department || "Tanpa departemen").slice(0, 5);
  const tenure = ["< 1 th", "1-2 th", "3-5 th", "> 5 th"].map((name) => ({
    name,
    value: active.filter((e) => tenureBucket(e.join_date, now) === name).length,
  }));

  const dateLabel = now.toLocaleDateString("id-ID", { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  const chip = "inline-flex items-center gap-1.5 rounded-full border border-border bg-card/80 px-3 py-1 text-sm text-foreground";
  const latestName = latest?.name.replace("Payroll ", "") ?? "";
  const ytd = (v: number | undefined) => (metrics ? formatRupiah(v ?? 0) : "…");

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 className="text-[28px] font-semibold leading-9 tracking-tight text-foreground">
              {greeting(now.getHours())}, {user?.name?.split(" ")[0] ?? "Admin"}
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">Ringkasan hari ini · PT Nusantara Digital</p>
          </div>
          <p className="inline-flex items-center gap-1.5 text-sm text-primary">
            <CalendarDays className="size-3.5" /> {dateLabel}
          </p>
        </div>
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap gap-2">
            <span className={chip}><Inbox className="size-3.5 text-primary" /> {pending.length} approval menunggu</span>
            <span className={chip}><Landmark className="size-3.5 text-primary" /> {dueSoon.length} kewajiban dalam 7 hari</span>
            <span className={chip}><UserPlus className="size-3.5 text-primary" /> {newHires} karyawan baru ≤ 30 hari</span>
            {expiringContracts !== null && <span className={chip}><FileSignature className="size-3.5 text-primary" /> {expiringContracts} kontrak berakhir ≤ {warnDays} hari</span>}
          </div>
          <div className="flex gap-2">
            <Button asChild variant="outline" size="sm" className="h-9 gap-1.5 bg-card text-sm">
              <Link href="/admin/meja-saya"><Inbox className="size-4" /> Buka approval</Link>
            </Button>
            <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
              <Link href="/admin/payroll">Proses payroll</Link>
            </Button>
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatTile icon={Users} label="Karyawan aktif" value={String(active.length)} hint={`${employees.length - active.length} nonaktif`} />
        <StatTile icon={Inbox} tone="warning" label="Menunggu approval" value={String(pending.length)} hint="cuti · lembur · reimbursement" />
        <StatTile
          icon={Wallet}
          tone="success"
          label={latest ? `Gaji bersih ${latestName}` : "Periode payroll"}
          value={latest ? formatRupiah(latest.total_net) : "-"}
          hint={latest ? STATUS_LABEL[latest.status] ?? latest.status : "Belum ada periode"}
        />
        <StatTile
          icon={Landmark}
          tone={obligations[0] && obligations[0].daysLeft <= 7 ? "warning" : "neutral"}
          label="Kewajiban terdekat"
          value={obligations[0] ? (obligations[0].daysLeft === 0 ? "Hari ini" : `${obligations[0].daysLeft} hari`) : "-"}
          hint={obligations[0]?.title}
        />
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatTile icon={Banknote} label="Beban payroll YTD" value={ytd(metrics?.ytd_payroll_cost)} hint="Bruto + BPJS perusahaan" />
        <StatTile icon={HandCoins} tone="warning" label="PPh 21 disetor YTD" value={ytd(metrics?.ytd_tax_paid)} hint="Pajak TER & Pasal 17" />
        <StatTile icon={ShieldCheck} tone="success" label="Iuran BPJS YTD" value={ytd(metrics?.ytd_bpjs_paid)} hint="Ketenagakerjaan & Kesehatan" />
        <StatTile
          icon={TrendingUp}
          label="Rata-rata gaji bersih"
          value={ytd(metrics?.avg_net_salary)}
          hint={metrics ? `Kehadiran 14 hari: ${metrics.attendance_rate}%` : undefined}
        />
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <div className="lg:col-span-2"><PayrollCostChart data={chartData} /></div>
        <ObligationsCard items={obligations} />
      </div>

      <p className="pt-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Insight tenaga kerja</p>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <DonutCard title="Status kerja" slices={statusSlices} centerLabel="karyawan" />
        <BarsCard title="Karyawan per departemen" rows={departments} />
        <BarsCard title="Masa kerja" rows={tenure} footer={`${active.length} karyawan aktif`} />
        <div className="rounded-xl border border-border bg-card p-5 shadow-sm">
          <h2 className="text-sm font-semibold text-foreground">Payroll {latestName}</h2>
          <div className="mt-4 grid grid-cols-2 gap-3">
            <StatTile icon={Wallet} tone="success" label="Gaji bersih" value={formatRupiah(latest?.total_net)} hint={latest ? STATUS_LABEL[latest.status] ?? latest.status : undefined} />
            <StatTile icon={UserCheck} label="Penghasilan bruto" value={formatRupiah(latest?.total_gross)} hint={latest ? STATUS_LABEL[latest.status] : undefined} />
          </div>
        </div>
      </div>
    </div>
  );
}
