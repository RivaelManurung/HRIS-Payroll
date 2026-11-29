"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { EyeOff } from "lucide-react";
import { toast } from "sonner";
import { downloadFile } from "@/lib/download";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { employmentLabel } from "@/lib/employment";
import { STATUS_LABEL } from "@/components/app/payroll-steps";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ProfileView } from "@/components/app/profile-view";
import { DisciplineTab } from "@/components/app/discipline-tab";
import { CompensationTab } from "@/components/app/compensation-tab";
import { StatTile } from "@/components/app/dashboard/stat-tile";

interface PayrollRow {
  period_id: string;
  item_id: string;
  period: string;
  period_status: string;
  gross_income: number;
  bpjs_employee: number;
  pph21_amount: number;
  loan_deduction: number;
  net_income: number;
}

interface Person {
  employee_external_id: string;
  name: string;
  job_title: string;
  department: string;
  employment_status: string;
  work_email: string;
  ptkp_status: string;
  join_date: string;
  is_active: boolean;
  base_salary: number;
  supervisor_id: string;
  supervisor_name: string;
  npwp: string;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  office_name: string;
  bpjs_ketenagakerjaan_no: string;
  bpjs_kesehatan_no: string;
  sensitive_visible: boolean;
  leave_balances: Array<{ name: string; balance: number }>;
  payroll_history: PayrollRow[];
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-sm text-foreground mt-0.5">{value || "-"}</dd>
    </div>
  );
}

export default function EmployeeDetailPage() {
  const { ext } = useParams<{ ext: string }>();
  const router = useRouter();
  const canOpenPayroll = can(getAuthUser(), P.payrollView);
  const [person, setPerson] = useState<Person | null>(null);
  const [missing, setMissing] = useState(false);

  useEffect(() => {
    apiFetch<Person>(`/api/admin/people/${encodeURIComponent(ext)}`)
      .then(setPerson)
      .catch((err) => {
        setMissing(true);
        toast.error(err instanceof Error ? err.message : "Gagal memuat karyawan");
      });
  }, [ext]);

  if (missing) {
    return (
      <div className="space-y-4">
        <Button asChild variant="outline" size="sm" className="bg-card"><Link href="/admin/employees">Kembali ke daftar</Link></Button>
        <p className="text-sm text-muted-foreground">Karyawan tidak ditemukan.</p>
      </div>
    );
  }
  if (!person) return <p className="text-sm text-muted-foreground">Memuat...</p>;

  const latest = person.payroll_history[0];

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{person.name}</h2>
            <p className="text-sm text-muted-foreground mt-1">{person.job_title || "-"} · {person.department || "-"} · {person.employee_external_id}</p>
          </div>
          <div className="flex items-center gap-2">
            {can(getAuthUser(), P.employeesManage) && person.is_active && (
              <Button variant="outline" size="sm" className="h-8 text-sm bg-card"
                onClick={() => downloadFile(`/api/admin/people/${encodeURIComponent(person.employee_external_id)}/certificate`, `surat-keterangan-${person.employee_external_id}.pdf`).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal mengunduh surat"))}>
                Surat keterangan kerja
              </Button>
            )}
            {can(getAuthUser(), P.employeesManage) && (
              <Button asChild variant="outline" size="sm" className="h-8 text-sm bg-card">
                <Link href={`/admin/employees/${encodeURIComponent(person.employee_external_id)}/edit`}>Ubah</Link>
              </Button>
            )}
            <Badge variant="outline" className="bg-card text-sm font-medium">{employmentLabel(person.employment_status)}</Badge>
            <Badge variant="outline" className={`text-sm font-medium ${person.is_active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground"}`}>
              {person.is_active ? "Aktif" : "Nonaktif"}
            </Badge>
          </div>
        </div>
      </section>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatTile label="Gaji pokok" value={formatRupiah(person.base_salary)} />
        <StatTile label="Gaji bersih terakhir" value={latest ? formatRupiah(latest.net_income) : "-"} hint={latest?.period} accent="amber" />
        <StatTile label="Atasan" value={person.supervisor_name || "-"} hint={person.supervisor_id || "Belum ditentukan"} />
      </div>

      <Tabs defaultValue="profil">
        <TabsList>
          <TabsTrigger value="profil">Profil</TabsTrigger>
          <TabsTrigger value="payroll">Riwayat payroll</TabsTrigger>
          <TabsTrigger value="cuti">Saldo cuti</TabsTrigger>
          {can(getAuthUser(), P.irView) && <TabsTrigger value="disiplin">Surat peringatan</TabsTrigger>}
          {can(getAuthUser(), P.compensationView) && <TabsTrigger value="kompensasi">Kompensasi</TabsTrigger>}
        </TabsList>

        <TabsContent value="profil" className="mt-4">
          <ProfileView person={person} />
        </TabsContent>

        {can(getAuthUser(), P.irView) && <TabsContent value="disiplin" className="mt-4"><DisciplineTab ext={person.employee_external_id} /></TabsContent>}

        <TabsContent value="payroll" className="mt-4">
          <div className="rounded-xl border border-border bg-card overflow-hidden">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className="px-4 text-sm font-medium text-muted-foreground">Periode</TableHead>
                  <TableHead className="text-sm font-medium text-muted-foreground">Status</TableHead>
                  <TableHead className="text-right text-sm font-medium text-muted-foreground">Bruto</TableHead>
                  <TableHead className="text-right text-sm font-medium text-muted-foreground">BPJS</TableHead>
                  <TableHead className="text-right text-sm font-medium text-muted-foreground">PPh 21</TableHead>
                  <TableHead className="text-right text-sm font-medium text-muted-foreground">Pot. pinjaman</TableHead>
                  <TableHead className="px-4 text-right text-sm font-medium text-foreground">Gaji bersih</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {person.payroll_history.map((h) => {
                  const open = () => router.push(`/admin/payroll/${h.period_id}/${h.item_id}`);
                  return (
                  <TableRow
                    key={h.item_id}
                    className={canOpenPayroll ? "cursor-pointer hover:bg-accent focus-visible:bg-accent focus-visible:outline-none" : "hover:bg-muted/50"}
                    tabIndex={canOpenPayroll ? 0 : undefined}
                    onClick={canOpenPayroll ? open : undefined}
                    onKeyDown={canOpenPayroll ? (e) => e.key === "Enter" && open() : undefined}
                    aria-label={canOpenPayroll ? `Buka rincian ${h.period}` : undefined}
                  >
                    <TableCell className="px-4 text-sm text-foreground">{h.period}</TableCell>
                    <TableCell className="text-sm text-muted-foreground">{STATUS_LABEL[h.period_status] ?? h.period_status}</TableCell>
                    <TableCell className="text-right text-sm text-foreground">{formatRupiah(h.gross_income)}</TableCell>
                    <TableCell className="text-right text-sm text-foreground">{formatRupiah(h.bpjs_employee)}</TableCell>
                    <TableCell className="text-right text-sm text-foreground">{formatRupiah(h.pph21_amount)}</TableCell>
                    <TableCell className="text-right text-sm text-foreground">{formatRupiah(h.loan_deduction)}</TableCell>
                    <TableCell className={`px-4 text-right text-sm font-medium ${h.net_income < 0 ? "text-destructive" : "text-foreground"}`}>{formatRupiah(h.net_income)}</TableCell>
                  </TableRow>
                  );
                })}
                {person.payroll_history.length === 0 && (
                  <TableRow className="hover:bg-transparent">
                    <TableCell colSpan={7} className="py-10 text-center text-sm text-muted-foreground">Belum ada riwayat payroll.</TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </div>
        </TabsContent>

        <TabsContent value="cuti" className="mt-4">
          <div className="rounded-xl border border-border bg-card p-6">
            {person.leave_balances.length === 0 ? (
              <p className="text-sm text-muted-foreground">Belum ada saldo cuti.</p>
            ) : (
              <ul className="divide-y divide-border">
                {person.leave_balances.map((b) => (
                  <li key={b.name} className="flex items-center justify-between py-2.5 text-sm">
                    <span className="text-foreground">{b.name}</span>
                    <span className="text-foreground">{b.balance} hari</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </TabsContent>
        <TabsContent value="kompensasi" className="mt-4">
          <CompensationTab ext={person.employee_external_id} />
        </TabsContent>
      </Tabs>
    </div>
  );
}
