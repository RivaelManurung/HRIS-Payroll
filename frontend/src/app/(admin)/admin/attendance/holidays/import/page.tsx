"use client";

import { useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { parseHolidayCsvLines } from "@/lib/holidays";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Field, FormError } from "@/components/app/forms/form-parts";

const BACK = "/admin/attendance?tab=holidays";
const MAX_FILE_BYTES = 200 * 1024;
const PREVIEW_ROWS = 10;

export default function ImportHolidaysPage() {
  const router = useRouter();
  const [csv, setCsv] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const rows = useMemo(() => parseHolidayCsvLines(csv), [csv]);

  const readFile = async (file: File | undefined) => {
    if (!file) return;
    if (file.size > MAX_FILE_BYTES) return setError("Berkas terlalu besar (maksimal 200 KB).");
    setError(null);
    setCsv(await file.text());
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!csv.trim()) return setError("Tempel isi CSV atau pilih berkas terlebih dahulu.");
    setSubmitting(true);
    try {
      const res = await apiFetch<{ message: string }>("/api/admin/holidays/import", { method: "POST", body: JSON.stringify({ csv }) });
      toast.success(res.message);
      router.push(BACK);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengimpor hari libur");
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Impor Hari Libur</h2>
      <Card>
        <CardContent className="space-y-5 p-5">
          <p className="text-sm text-muted-foreground">
            Satu baris per hari libur dengan kolom <span className="font-mono">tanggal,nama,jenis</span>. Tanggal berformat TTTT-BB-HH; jenis: nasional, cuti bersama, atau perusahaan.
            Isi dari SKB resmi. Tanggal yang sudah ada diperbarui, dan bila ada satu baris yang salah, tidak ada yang diimpor.
          </p>
          <Field id="csv-file" label="Berkas CSV (opsional)">
            <Input id="csv-file" type="file" accept=".csv,text/csv,text/plain" onChange={(e) => readFile(e.target.files?.[0])} className="bg-card" />
          </Field>
          <Field id="csv-text" label="Isi CSV">
            <Textarea id="csv-text" value={csv} onChange={(e) => setCsv(e.target.value)} rows={10} className="bg-card font-mono text-sm" placeholder={"tanggal,nama,jenis\n2031-01-01,Tahun Baru,nasional"} />
          </Field>
        </CardContent>
      </Card>

      {rows.length > 0 && (
        <div className="overflow-hidden rounded-xl border border-border bg-card">
          <p className="border-b border-border px-4 py-2 text-sm text-muted-foreground">Pratinjau {Math.min(rows.length, PREVIEW_ROWS)} dari {rows.length} baris (pemeriksaan akhir dilakukan server)</p>
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Baris</TableHead><TableHead>Tanggal</TableHead><TableHead>Nama</TableHead><TableHead>Jenis</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.slice(0, PREVIEW_ROWS).map((r) => (
                <TableRow key={r.line}><TableCell>{r.line}</TableCell><TableCell>{r.date}</TableCell><TableCell>{r.name}</TableCell><TableCell>{r.kind}</TableCell></TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}

      <FormError message={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={() => router.push(BACK)}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Mengimpor..." : "Impor Hari Libur"}</Button>
      </div>
    </form>
  );
}
