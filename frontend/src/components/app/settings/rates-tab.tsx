"use client";

import { useEffect, useState } from "react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { apiFetch } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { formatRange, formatRatePct, type TaxRules } from "@/lib/tax-rules";

function Version({ date }: { date: string | undefined }) {
  return <Badge variant="outline" className="text-xs">Berlaku sejak {date || "-"}</Badge>;
}

export function RatesTab() {
  const [rules, setRules] = useState<TaxRules | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    apiFetch<TaxRules>("/api/admin/tax-rules")
      .then(setRules)
      .catch((e: unknown) => setError(e instanceof Error ? e.message : "Aturan tarif tidak dapat dimuat"));
  }, []);

  if (error) return <p className="text-sm text-destructive">{error}</p>;
  if (!rules) return <p className="text-sm text-muted-foreground">Memuat aturan tarif...</p>;

  const b = rules.bpjs.rates;
  const jkk = b.jkk_risk_class_rates;
  const bpjsRows = [
    { name: "Jaminan Hari Tua (JHT)", emp: formatRatePct(b.jht_employee_rate), empr: formatRatePct(b.jht_employer_rate), cap: "Tanpa batas (sesuai upah)" },
    { name: "Jaminan Pensiun (JP)", emp: formatRatePct(b.jp_employee_rate), empr: formatRatePct(b.jp_employer_rate), cap: `${formatRupiah(b.jp_wage_ceiling)} / bulan` },
    { name: "Jaminan Kematian (JKM)", emp: "-", empr: formatRatePct(b.jkm_employer_rate), cap: "Tanpa batas (sesuai upah)" },
    { name: "Jaminan Kecelakaan Kerja (JKK)", emp: "-", empr: `${formatRatePct(jkk[0])} - ${formatRatePct(jkk[jkk.length - 1])} (sesuai kelas risiko)`, cap: "Tanpa batas (sesuai upah)" },
    { name: "BPJS Kesehatan", emp: formatRatePct(b.kesehatan_employee_rate), empr: formatRatePct(b.kesehatan_employer_rate), cap: `${formatRupiah(b.kesehatan_wage_ceiling)} / bulan` },
  ];

  return (
    <div className="space-y-4">
      <Card className="rounded-xl border-border">
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="text-base font-semibold text-foreground">Tarif BPJS Ketenagakerjaan & BPJS Kesehatan</CardTitle>
              <CardDescription className="text-xs text-muted-foreground mt-0.5">
                Aturan berlaku per {rules.as_of}. Perusahaan hanya memilih kelas risiko JKK di tab Parameter.
              </CardDescription>
            </div>
            <Version date={rules.bpjs.effective_from} />
          </div>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Program BPJS</TableHead>
                <TableHead className="text-center">Iuran Karyawan</TableHead>
                <TableHead className="text-center">Iuran Perusahaan</TableHead>
                <TableHead className="text-right">Batas Upah (Plafon)</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {bpjsRows.map((r) => (
                <TableRow key={r.name}>
                  <TableCell className="font-medium text-foreground">{r.name}</TableCell>
                  <TableCell className="text-center text-sm">{r.emp}</TableCell>
                  <TableCell className="text-center text-sm">{r.empr}</TableCell>
                  <TableCell className="text-right text-sm">{r.cap}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Card className="rounded-xl border-border">
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="text-base font-semibold text-foreground">Tarif PPh Pasal 21</CardTitle>
              <CardDescription className="text-xs text-muted-foreground mt-0.5">
                Januari-November memakai TER; Desember atau masa pajak terakhir memakai tarif Pasal 17 setahun penuh.
              </CardDescription>
            </div>
            <Version date={rules.pasal17.effective_from} />
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Lapisan</TableHead>
                <TableHead className="text-right">Penghasilan Kena Pajak</TableHead>
                <TableHead className="text-center">Tarif</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rules.pasal17.brackets.map((br) => (
                <TableRow key={br.layer}>
                  <TableCell className="font-medium text-foreground">Lapisan {br.layer}</TableCell>
                  <TableCell className="text-right text-sm">{formatRange(br.min_taxable_income, br.max_taxable_income, formatRupiah)}</TableCell>
                  <TableCell className="text-center text-sm">{formatRatePct(br.rate)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div className="rounded-lg border border-border bg-card p-4 space-y-2">
              <div className="flex items-center justify-between">
                <h5 className="text-xs font-semibold text-foreground">Penghasilan Tidak Kena Pajak (PTKP)</h5>
                <Version date={rules.ptkp.effective_from} />
              </div>
              <div className="space-y-1 text-xs text-muted-foreground">
                {rules.ptkp.values.map((p) => (
                  <div key={p.status_code} className="flex justify-between border-b border-border py-0.5 last:border-0">
                    <span>{p.status_code} (TER {p.ter_category || "-"})</span>
                    <span className="font-medium tabular-nums text-foreground">{formatRupiah(p.annual_amount)} / thn</span>
                  </div>
                ))}
              </div>
            </div>
            <div className="rounded-lg border border-border bg-card p-4 space-y-2">
              <h5 className="text-xs font-semibold text-foreground">Pengurang penghasilan bruto</h5>
              <div className="space-y-1 text-xs text-muted-foreground">
                <div className="flex justify-between">
                  <span>Biaya jabatan</span>
                  <span className="font-medium text-foreground">{formatRatePct(rules.biaya_jabatan.rate)} (maks {formatRupiah(rules.biaya_jabatan.annual_cap)} / thn)</span>
                </div>
                <div className="flex justify-between">
                  <span>Iuran pensiun karyawan</span>
                  <span className="font-medium text-foreground">JHT dan JP yang dibayar karyawan</span>
                </div>
              </div>
            </div>
          </div>

          <div className="space-y-2">
            <h4 className="text-sm font-semibold text-foreground">Tarif Efektif Rata-Rata (TER)</h4>
            <Version date={rules.ter.effective_from} />
            {Object.entries(rules.ter.categories).sort(([x], [y]) => x.localeCompare(y)).map(([cat, tiers]) => (
              <details key={cat} className="rounded-lg border border-border p-3 text-xs">
                <summary className="cursor-pointer font-medium text-foreground">Kategori {cat} ({tiers.length} tingkat)</summary>
                <Table className="mt-2">
                  <TableBody>
                    {tiers.map((t) => (
                      <TableRow key={t.min_gross}>
                        <TableCell>{formatRange(t.min_gross, t.max_gross, formatRupiah)}</TableCell>
                        <TableCell className="text-right tabular-nums">{formatRatePct(t.rate)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </details>
            ))}
          </div>
          <p className="text-xs text-muted-foreground">
            Penambahan versi aturan baru (dengan tanggal efektif) tersedia lewat API oleh Super Admin; formulir di layar ini menyusul.
          </p>
        </CardContent>
      </Card>
    </div>
  );
}
