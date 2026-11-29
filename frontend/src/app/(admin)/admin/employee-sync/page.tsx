"use client";

import { useState } from "react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { 
  Upload, FileSpreadsheet, CheckCircle2, AlertTriangle, Users, 
  ArrowRight, Download, RefreshCw 
} from "lucide-react";
import { apiFetch } from "@/lib/api";
import { toast } from "sonner";
import { formatRupiah } from "@/lib/formatters";

export default function EmployeeSyncPage() {
  const [file, setFile] = useState<File | null>(null);
  const [uploading, setUploading] = useState(false);
  const [diff, setDiff] = useState<any | null>(null);
  const [parsedRecords, setParsedRecords] = useState<any[]>([]);
  const [committing, setCommitting] = useState(false);

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files && e.target.files[0]) {
      setFile(e.target.files[0]);
    }
  };

  const handleUpload = async () => {
    if (!file) {
      toast.error("Pilih file CSV atau Excel terlebih dahulu");
      return;
    }

    setUploading(true);
    const formData = new FormData();
    formData.append("file", file);

    try {
      const res = await apiFetch<any>("/api/admin/sync/upload", {
        method: "POST",
        body: formData,
      });
      setDiff(res.diff);
      setParsedRecords(res.records);
      toast.success("File berhasil dianalisis!");
    } catch (err: any) {
      toast.error(err.message || "Gagal mengunggah file");
    } finally {
      setUploading(false);
    }
  };

  const handleConfirmSync = async () => {
    if (parsedRecords.length === 0) return;
    setCommitting(true);

    try {
      const res = await apiFetch<any>("/api/admin/sync/confirm", {
        method: "POST",
        body: JSON.stringify({ records: parsedRecords }),
      });
      toast.success(res.message);
      setDiff(null);
      setParsedRecords([]);
      setFile(null);
    } catch (err: any) {
      toast.error(err.message);
    } finally {
      setCommitting(false);
    }
  };

  const downloadSampleCSV = () => {
    const csvContent = 
`employee_external_id,name,job_title,department,manager_external_id,join_date,employment_status,work_email,npwp,ptkp_status,bpjs_ketenagakerjaan_no,bpjs_kesehatan_no,bank_name,bank_account_no,bank_account_holder,base_salary
EMP-001,Dewi Lestari,Senior Software Engineer,Engineering,EMP-SUP-01,2022-03-01,permanent,dewi@payroll.com,12.345.678.9-012.000,TK/0,00012345671,00098765431,BCA,1234567890,Dewi Lestari,12000000
EMP-002,Joko Susanto,QA Automation Lead,Engineering,EMP-SUP-01,2023-05-15,permanent,joko@payroll.com,23.456.789.0-123.000,K/1,00012345672,00098765432,Mandiri,9876543210,Joko Susanto,10500000
EMP-003,Rina Melati,Product Manager,Product,EMP-ADM-01,2021-08-10,permanent,rina@payroll.com,34.567.890.1-234.000,K/2,00012345673,00098765433,BCA,1122334455,Rina Melati,15000000
EMP-004,Agus Setiawan,Operations Specialist,Operations,,2024-01-10,contract,agus@payroll.com,45.678.901.2-345.000,TK/1,00012345674,00098765434,BNI,5566778899,Agus Setiawan,7000000`;

    const blob = new Blob([csvContent], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.setAttribute("download", "sample_employee_sync.csv");
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
  };

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Sinkronisasi Data</h2>

      {/* Upload Box */}
      <Card className="rounded-xl border-border">
        <CardHeader>
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
            <p className="text-sm text-muted-foreground">Unggah berkas CSV atau Excel berisi data karyawan.</p>
            <Button variant="outline" size="sm" onClick={downloadSampleCSV} className="gap-1.5 text-sm">
              <Download className="size-3.5" /> Unduh Format Contoh (CSV)
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="file-upload">Berkas CSV / XLSX</Label>
            <Input
              id="file-upload"
              type="file"
              accept=".csv, .xlsx, .xls"
              onChange={handleFileChange}
              className="h-auto bg-card py-2 file:mr-3 file:rounded-md file:border-0 file:bg-muted file:px-3 file:py-1 file:text-sm file:font-medium"
            />
            <p className="text-sm text-muted-foreground">
              {file ? file.name : "Maksimal 10MB dengan header standar."}
            </p>
          </div>

          <div className="flex justify-end">
            <Button onClick={handleUpload} disabled={!file || uploading} className="gap-2">
              <RefreshCw className={`size-4 ${uploading ? "animate-spin" : ""}`} />
              {uploading ? "Menganalisis..." : "Pratinjau Sinkronisasi (Diff)"}
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Diff Results */}
      {diff && (
        <div className="space-y-6">
          {/* Summary Badges */}
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
            <StatTile label="Karyawan baru" value={String(diff.new_joiners?.length || 0)} accent="amber" />
            <StatTile label="Data berubah" value={String(diff.updated_employees?.length || 0)} />
            <StatTile label="Tidak berubah" value={String(diff.unchanged_count || 0)} />
            <StatTile label="Karyawan keluar" value={String(diff.leavers?.length || 0)} />
          </div>

          {/* Validation Errors Alert if any */}
          {diff.validation_errors && diff.validation_errors.length > 0 && (
            <Card className="border-warning/30 bg-warning/10/40">
              <CardHeader className="p-4">
                <CardTitle>Ditemukan {diff.validation_errors.length} Peringatan Validasi:
                </CardTitle>
                <CardContent className="p-0 pt-2 text-sm text-warning space-y-1">
                  {diff.validation_errors.slice(0, 5).map((errStr: string, idx: number) => (
                    <p key={idx}>• {errStr}</p>
                  ))}
                  {diff.validation_errors.length > 5 && (
                    <p className="font-semibold italic">...dan {diff.validation_errors.length - 5} kesalahan lainnya.</p>
                  )}
                </CardContent>
              </CardHeader>
            </Card>
          )}

          {/* Parsed Preview Table */}
          <div className="rounded-xl border border-border bg-card overflow-hidden">
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <div>
                <h3 className="text-sm font-medium text-foreground">Pratinjau data karyawan ({parsedRecords.length} baris)</h3>
              </div>
              <Button 
                onClick={handleConfirmSync} 
                disabled={committing || parsedRecords.length === 0}
                className="gap-2"
              >
                <CheckCircle2 className="size-4" />
                {committing ? "Menyimpan Snapshot..." : "Konfirmasi & Simpan Snapshot"}
              </Button>
            </div>
            <div>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>ID</TableHead>
                    <TableHead>Nama Lengkap</TableHead>
                    <TableHead>Jabatan & Dept</TableHead>
                    <TableHead>Manager ID</TableHead>
                    <TableHead>PTKP</TableHead>
                    <TableHead>Bank / Rekening</TableHead>
                    <TableHead className="text-right">Gaji Pokok</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {parsedRecords.map((r, i) => (
                    <TableRow key={i}>
                      <TableCell className="text-sm font-medium text-foreground">{r.employee_external_id}</TableCell>
                      <TableCell className="font-medium text-foreground">{r.name}</TableCell>
                      <TableCell className="text-sm">{r.job_title} ({r.department})</TableCell>
                      <TableCell className="text-sm font-medium text-muted-foreground">{r.manager_external_id || "-"}</TableCell>
                      <TableCell><Badge variant="outline" className="text-sm">{r.ptkp_status}</Badge></TableCell>
                      <TableCell className="text-sm">{r.bank_name} - {r.bank_account_no}</TableCell>
                      <TableCell className="text-right text-sm">{formatRupiah(r.base_salary)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
