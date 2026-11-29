"use client";

import Link from "next/link";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

const ROLES_OVERVIEW = [
  {
    role: "Super Admin",
    description: "Akses penuh ke seluruh modul sistem, pengaturan parameter, hak akses peran, audit log, dan master data.",
    scope: "Semua Departemen",
  },
  {
    role: "HR Payroll",
    description: "Mengelola data karyawan, absensi, proses kalkulasi payroll, BPJS, PPh 21, dan persetujuan cuti.",
    scope: "Operasional HR & Payroll",
  },
  {
    role: "Finance",
    description: "Review dan approval payroll, verifikasi reimbursement, disbursement bank, dan export e-Bupot/SPT.",
    scope: "Keuangan & Payroll Review",
  },
  {
    role: "Supervisor",
    description: "Melihat data tim, persetujuan kehadiran/cuti/lembur bawahan langsung, dan evaluasi KPI.",
    scope: "Tim / Divisi Kerja",
  },
  {
    role: "Employee",
    description: "Akses employee self-service portal: absensi, pengajuan cuti & klaim, unduh slip gaji, dan KPI pribadi.",
    scope: "Data Pribadi",
  },
];

export function SecurityTab() {
  return (
    <div className="space-y-4">
      {/* Navigation Shortcuts */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <Card className="rounded-xl border-border">
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-semibold text-foreground">Peran & Hak Akses</CardTitle>
            <CardDescription className="text-xs text-muted-foreground">
              Konfigurasi matriks izin per peran yang tersimpan di sistem.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-2">
            <Button asChild size="sm" variant="outline" className="w-full text-xs h-8 bg-card">
              <Link href="/admin/roles">Buka Manajemen Peran</Link>
            </Button>
          </CardContent>
        </Card>

        <Card className="rounded-xl border-border">
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-semibold text-foreground">Pengguna Sistem</CardTitle>
            <CardDescription className="text-xs text-muted-foreground">
              Daftar akun admin, HR, finance, dan karyawan serta reset kata sandi.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-2">
            <Button asChild size="sm" variant="outline" className="w-full text-xs h-8 bg-card">
              <Link href="/admin/users">Buka Daftar Pengguna</Link>
            </Button>
          </CardContent>
        </Card>

        <Card className="rounded-xl border-border">
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-semibold text-foreground">Log Audit</CardTitle>
            <CardDescription className="text-xs text-muted-foreground">
              Penelusuran jejak perubahan data dan aktivitas penting pengguna.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-2">
            <Button asChild size="sm" variant="outline" className="w-full text-xs h-8 bg-card">
              <Link href="/admin/audit-logs">Buka Log Audit</Link>
            </Button>
          </CardContent>
        </Card>
      </div>

      {/* Roles & Scope Table */}
      <Card className="rounded-xl border-border">
        <CardHeader>
          <CardTitle className="text-base font-semibold text-foreground">
            Cakupan Peran Pengguna (Role-Based Access Control)
          </CardTitle>
          <CardDescription className="text-xs text-muted-foreground mt-0.5">
            Daftar peran standar sistem dan cakupan tanggung jawab wewenang.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow className="bg-muted/50/70">
                <TableHead className="font-semibold text-foreground">Peran Pengguna</TableHead>
                <TableHead className="font-semibold text-foreground">Deskripsi Wewenang</TableHead>
                <TableHead className="text-right font-semibold text-foreground">Cakupan Akses</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {ROLES_OVERVIEW.map((r) => (
                <TableRow key={r.role}>
                  <TableCell className="font-medium text-foreground">{r.role}</TableCell>
                  <TableCell className="text-xs text-muted-foreground max-w-md">{r.description}</TableCell>
                  <TableCell className="text-right">
                    <Badge variant="outline" className="text-xs">{r.scope}</Badge>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  );
}
