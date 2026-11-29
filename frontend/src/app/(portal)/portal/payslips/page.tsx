"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { downloadPayslipPdf, type Payslip } from "@/lib/payslip";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export default function EmployeePayslipsPage() {
  const [payslips, setPayslips] = useState<Payslip[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    apiFetch<Payslip[]>("/api/portal/payslips")
      .then((res) => setPayslips(res || []))
      .catch((err) => toast.error(err instanceof Error ? err.message : "Gagal memuat slip gaji"))
      .finally(() => setLoading(false));
  }, []);

  const handleDownload = async (p: Payslip) => {
    try {
      await downloadPayslipPdf(p);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal membuka PDF");
    }
  };

  const year = new Date().getFullYear();
  const thisYear = payslips.filter((p) => p.year === year);
  const ytdNet = thisYear.reduce((acc, p) => acc + (p.net_income || 0), 0);
  const ytdGross = thisYear.reduce((acc, p) => acc + (p.gross_income || 0), 0);

  return (
    <div className="w-full space-y-4">
      <div className="pb-6 border-b border-border">
        <h1 className="text-xl font-semibold tracking-tight text-foreground">Slip Gaji</h1>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <StatTile label={`Take home pay ${year}`} value={formatRupiah(ytdNet)} hint={`${thisYear.length} slip gaji diterbitkan tahun ini`} accent="amber" />
        <StatTile label={`Penghasilan bruto ${year}`} value={formatRupiah(ytdGross)} hint="Dasar perhitungan PPh 21" />
      </div>

      <div className="bg-card rounded-xl border border-border overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="px-6 text-sm font-medium text-muted-foreground">Periode</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">Bruto</TableHead>
              <TableHead className="text-right text-sm font-medium text-muted-foreground">Gaji bersih</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Terbit</TableHead>
              <TableHead className="text-sm font-medium text-muted-foreground">Status</TableHead>
              <TableHead className="px-6 text-right text-sm font-medium text-muted-foreground">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {payslips.map((p) => (
              <TableRow key={p.id} className="hover:bg-muted/50/60">
                <TableCell className="px-6 text-sm font-medium text-foreground">{p.period_name}</TableCell>
                <TableCell className="text-right text-sm text-muted-foreground">{formatRupiah(p.gross_income)}</TableCell>
                <TableCell className="text-right text-sm font-medium text-foreground">{formatRupiah(p.net_income)}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{formatTanggal(p.published_at)}</TableCell>
                <TableCell>
                  <Badge variant="outline" className="text-sm font-medium">
                    {p.view_status === "unseen" ? "Baru" : "Sudah dilihat"}
                  </Badge>
                </TableCell>
                <TableCell className="px-6 text-right">
                  <Button size="sm" variant="outline" onClick={() => handleDownload(p)} className="h-8 text-sm">
                    Unduh PDF
                  </Button>
                </TableCell>
              </TableRow>
            ))}
            {payslips.length === 0 && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">
                  {loading ? "Memuat..." : "Belum ada slip gaji. Slip muncul setelah periode payroll diterbitkan."}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
