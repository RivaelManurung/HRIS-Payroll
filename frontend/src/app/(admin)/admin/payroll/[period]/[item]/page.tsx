"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { STATUS_LABEL } from "@/components/app/payroll-steps";
import { Button } from "@/components/ui/button";
import { StatTile } from "@/components/app/dashboard/stat-tile";

interface Calculation {
  base_salary: number;
  fixed_allowances_total: number;
  variable_allowances_total: number;
  overtime_amount: number;
  bonus_amount: number;
  kpi_bonus_amount: number;
  gross_income: number;
  bpjs_result: Record<string, number>;
  tax_result: { method: string; ter_category?: string; ter_rate?: number; tax_amount: number; ptkp_amount: number; biaya_jabatan: number; non_npwp_surcharge_amount: number };
  unpaid_leave_deduction: number;
  loan_deduction: number;
  other_deductions: number;
  total_employee_deductions: number;
  non_taxable_reimbursement: number;
  net_income: number;
  anomalies?: Array<{ code: string; severity: string; description: string }> | null;
  attendance?: {
    work_days: number;
    present_days: number;
    late_count: number;
    late_minutes: number;
    early_leave_count: number;
    absent_days: number;
    rules_version?: string;
    deductions?: Array<{ code: string; label: string; amount: number }>;
    allowances?: Array<{ code: string; label: string; amount: number }>;
  };
}

interface Detail {
  employee_external_id: string;
  name: string;
  job_title: string;
  department: string;
  period: string;
  period_status: string;
  calculation: Calculation;
}

type Row = [label: string, value: number, hint?: string];

function Section({ title, rows, total }: { title: string; rows: Row[]; total?: Row }) {
  return (
    <div className="rounded-xl border border-border bg-card p-5">
      <h3 className="text-sm font-medium text-foreground">{title}</h3>
      <dl className="mt-3 divide-y divide-border">
        {rows.map(([label, value, hint]) => (
          <div key={label} className="flex items-center justify-between gap-4 py-2 text-sm">
            <dt className="text-muted-foreground">{label}{hint && <span className="ml-1.5 text-sm text-muted-foreground">{hint}</span>}</dt>
            <dd className={value < 0 ? "text-destructive" : "text-foreground"}>{formatRupiah(value)}</dd>
          </div>
        ))}
        {total && (
          <div className="flex items-center justify-between gap-4 pt-3 text-sm font-medium text-foreground">
            <dt>{total[0]}</dt>
            <dd>{formatRupiah(total[1])}</dd>
          </div>
        )}
      </dl>
    </div>
  );
}

export default function PayrollItemDetailPage() {
  const { period, item } = useParams<{ period: string; item: string }>();
  const [data, setData] = useState<Detail | null>(null);
  const [missing, setMissing] = useState(false);

  useEffect(() => {
    apiFetch<Detail>(`/api/admin/payroll/periods/${period}/items/${item}`).then(setData).catch(() => setMissing(true));
  }, [period, item]);

  if (missing) return <p className="text-sm text-muted-foreground">Rincian gaji tidak ditemukan.</p>;
  if (!data) return <p className="text-sm text-muted-foreground">Memuat...</p>;

  const c = data.calculation;
  const b = c.bpjs_result ?? {};
  const t = c.tax_result;

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{data.name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {data.job_title || "-"} · {data.department || "-"} · {data.period} · {STATUS_LABEL[data.period_status] ?? data.period_status}
            </p>
          </div>
          <Button size="sm" variant="outline" className="no-print h-9 bg-card text-sm" onClick={() => window.print()}>
            Cetak
          </Button>
        </div>
      </section>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatTile label="Penghasilan bruto" value={formatRupiah(c.gross_income)} />
        <StatTile label="Total potongan" value={formatRupiah(c.total_employee_deductions)} />
        <StatTile label="Gaji bersih" value={formatRupiah(c.net_income)} accent="amber" />
      </div>

      {(c.anomalies ?? []).length > 0 && (
        <div role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-4 py-3 text-sm text-warning">
          {(c.anomalies ?? []).map((a) => <p key={a.code}>{a.description}</p>)}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <Section title="Penghasilan" total={["Penghasilan bruto", c.gross_income]} rows={[
          ["Gaji pokok", c.base_salary],
          ["Tunjangan tetap", c.fixed_allowances_total],
          ["Tunjangan variabel", c.variable_allowances_total],
          ["Lembur", c.overtime_amount],
          ["Bonus dan THR", c.bonus_amount],
          ["Bonus KPI", c.kpi_bonus_amount],
        ]} />
        <Section title="Potongan karyawan" total={["Total potongan", c.total_employee_deductions]} rows={[
          ["JHT", b.jht_employee ?? 0],
          ["JP", b.jp_employee ?? 0],
          ["BPJS Kesehatan", b.kesehatan_employee ?? 0],
          ["PPh 21", t?.tax_amount ?? 0, t ? (t.method === "TER" ? `TER ${t.ter_category ?? ""} ${t.ter_rate ?? ""}%` : "Rekonsiliasi Desember") : undefined],
          ["Cicilan pinjaman", c.loan_deduction],
          ["Cuti tidak berbayar", c.unpaid_leave_deduction],
          ["Potongan lain", c.other_deductions],
        ]} />
        {c.attendance && (
          <div className="rounded-xl border border-border bg-card p-5">
            <h3 className="text-sm font-medium text-foreground">Kehadiran</h3>
            <p className="mt-1 text-sm text-muted-foreground">
              Hadir {c.attendance.present_days} dari {c.attendance.work_days} hari kerja, terlambat {c.attendance.late_count} kali ({c.attendance.late_minutes} menit), pulang lebih awal {c.attendance.early_leave_count} kali, tidak hadir {c.attendance.absent_days} hari.
            </p>
            <dl className="mt-3 divide-y divide-border">
              {(c.attendance.deductions ?? []).map((d) => (
                <div key={`d-${d.label}`} className="flex items-center justify-between gap-4 py-2 text-sm">
                  <dt className="text-muted-foreground">{d.label}<span className="ml-1.5">dipotong setelah pajak</span></dt>
                  <dd className="text-foreground">{formatRupiah(d.amount)}</dd>
                </div>
              ))}
              {(c.attendance.allowances ?? []).map((a) => (
                <div key={`a-${a.label}`} className="flex items-center justify-between gap-4 py-2 text-sm">
                  <dt className="text-muted-foreground">{a.label}<span className="ml-1.5">tunjangan tidak tetap, kena pajak</span></dt>
                  <dd className="text-foreground">{formatRupiah(a.amount)}</dd>
                </div>
              ))}
            </dl>
            <p className="mt-3 text-sm text-muted-foreground">{c.attendance.rules_version ? `Aturan payroll absensi sejak ${c.attendance.rules_version}.` : "Tidak ada aturan payroll absensi yang berlaku pada periode ini."}</p>
          </div>
        )}
        <Section title="Beban perusahaan (tidak memotong gaji)" rows={[
          ["JHT", b.jht_employer ?? 0],
          ["JP", b.jp_employer ?? 0],
          ["JKM", b.jkm_employer ?? 0],
          ["JKK", b.jkk_employer ?? 0],
          ["BPJS Kesehatan", b.kesehatan_employer ?? 0],
        ]} />
        <Section title="Dasar pajak" rows={[
          ["PTKP setahun", t?.ptkp_amount ?? 0],
          ["Biaya jabatan", t?.biaya_jabatan ?? 0],
          ["Tambahan tanpa NPWP", t?.non_npwp_surcharge_amount ?? 0],
          ["Reimbursement (bukan objek pajak)", c.non_taxable_reimbursement],
        ]} />
      </div>
    </div>
  );
}
