"use client";

import { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { Field, PersonPicker } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Allowance {
  name: string;
  amount: number | null;
  taxable: boolean;
  bpjs_base: boolean;
}

interface Calc {
  base_salary: number;
  gross_income: number;
  bpjs_result: { total_employee_deduction: number; total_employer_contribution: number };
  tax_result: { method: string; ter_category?: string; ter_rate?: number; tax_amount: number };
  total_employee_deductions: number;
  net_income: number;
}

interface Response {
  calculation: Calc;
  baseline: Calc | null;
  input: { base_salary: number; ptkp_status: string; has_npwp: boolean; allowances?: Array<{ code: string; amount: number; taxable: boolean; bpjs_base: boolean }> | null };
}

const MONTHS = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];
const PTKP = ["TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3"];

export default function SimulationPage() {
  const now = new Date();
  const [employee, setEmployee] = useState("");
  const [year, setYear] = useState(String(now.getFullYear()));
  const [month, setMonth] = useState(String(now.getMonth() + 1));
  const [ptkp, setPtkp] = useState("TK/0");
  const [npwp, setNpwp] = useState(true);
  const [base, setBase] = useState<number | null>(null);
  const [allowances, setAllowances] = useState<Allowance[]>([]);
  const [overtime, setOvertime] = useState<number | null>(null);
  const [bonus, setBonus] = useState<number | null>(null);
  const [loan, setLoan] = useState<number | null>(null);
  const [reimbursement, setReimbursement] = useState<number | null>(null);
  const [unpaid, setUnpaid] = useState("");
  const [result, setResult] = useState<Response | null>(null);
  const [busy, setBusy] = useState(false);

  const body = () => ({
    employee_external_id: employee || undefined,
    year: Number(year),
    month: Number(month),
    ptkp_status: ptkp,
    has_npwp: npwp,
    base_salary: base ?? 0,
    allowances: allowances.filter((a) => a.name.trim() && a.amount).map((a) => ({ name: a.name, amount: a.amount, taxable: a.taxable, bpjs_base: a.bpjs_base })),
    overtime_amount: overtime ?? 0,
    bonus_amount: bonus ?? 0,
    loan_deduction: loan ?? 0,
    non_taxable_reimbursement: reimbursement ?? 0,
    unpaid_leave_days: Number(unpaid.replace(",", ".")) || 0,
  });

  const run = async () => {
    setBusy(true);
    try {
      setResult(await apiFetch<Response>("/api/admin/payroll/simulate", { method: "POST", body: JSON.stringify(body()) }));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Simulasi gagal");
    } finally {
      setBusy(false);
    }
  };

  // Picking an employee loads their current figures as the starting point and the baseline.
  const pickEmployee = async (ext: string) => {
    setEmployee(ext);
    if (!ext) {
      setResult(null);
      return;
    }
    try {
      const res = await apiFetch<Response>("/api/admin/payroll/simulate", { method: "POST", body: JSON.stringify({ employee_external_id: ext, year: Number(year), month: Number(month) }) });
      setBase(res.input.base_salary);
      setPtkp(res.input.ptkp_status);
      setNpwp(res.input.has_npwp);
      setAllowances((res.input.allowances ?? []).map((a) => ({ name: a.code, amount: a.amount, taxable: a.taxable, bpjs_base: a.bpjs_base })));
      setResult(res);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat data karyawan");
    }
  };

  const setAllowance = (i: number, patch: Partial<Allowance>) => setAllowances((list) => list.map((a, idx) => (idx === i ? { ...a, ...patch } : a)));

  const rows: Array<[string, (c: Calc) => number]> = result
    ? [
        ["Penghasilan bruto", (c) => c.gross_income],
        ["BPJS karyawan", (c) => c.bpjs_result.total_employee_deduction],
        ["PPh 21", (c) => c.tax_result.tax_amount],
        ["Total potongan", (c) => c.total_employee_deductions],
        ["Gaji bersih", (c) => c.net_income],
        ["BPJS ditanggung perusahaan", (c) => c.bpjs_result.total_employer_contribution],
      ]
    : [];

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Simulasi Gaji</h2>

      <div className="grid grid-cols-1 xl:grid-cols-2 gap-4 items-start">
        <div className="space-y-4">
          <Card>
            <CardHeader><CardTitle>Karyawan dan periode</CardTitle></CardHeader>
            <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-5">
              <div className="md:col-span-2">
                <Field id="s-emp" label="Karyawan (opsional)" hint="Pilih untuk memakai data saat ini dan membandingkannya dengan skenario.">
                  <PersonPicker id="s-emp" value={employee} onChange={pickEmployee} placeholder="Karyawan hipotetis" />
                </Field>
              </div>
              <Field id="s-month" label="Bulan">
                <Select value={month} onValueChange={setMonth}>
                  <SelectTrigger id="s-month" className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent>{MONTHS.map((m, i) => <SelectItem key={m} value={String(i + 1)}>{m}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
              <Field id="s-year" label="Tahun">
                <Input id="s-year" inputMode="numeric" value={year} onChange={(e) => setYear(e.target.value.replace(/\D/g, "").slice(0, 4))} className="bg-card" />
              </Field>
              <Field id="s-ptkp" label="Status PTKP">
                <Select value={ptkp} onValueChange={setPtkp}>
                  <SelectTrigger id="s-ptkp" className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent>{PTKP.map((v) => <SelectItem key={v} value={v}>{v}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
              <div className="flex items-center gap-2 pt-7">
                <Checkbox id="s-npwp" checked={npwp} onCheckedChange={(v) => setNpwp(v === true)} />
                <Label htmlFor="s-npwp">Memiliki NPWP</Label>
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle>Penghasilan dan potongan</CardTitle></CardHeader>
            <CardContent className="space-y-5">
              <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
                <Field id="s-base" label="Gaji pokok (Rp)"><MoneyInput id="s-base" value={base} onValueChange={setBase} className="bg-card" /></Field>
                <Field id="s-ot" label="Lembur (Rp)"><MoneyInput id="s-ot" value={overtime} onValueChange={setOvertime} className="bg-card" /></Field>
                <Field id="s-bonus" label="Bonus atau THR (Rp)"><MoneyInput id="s-bonus" value={bonus} onValueChange={setBonus} className="bg-card" /></Field>
                <Field id="s-loan" label="Cicilan pinjaman (Rp)"><MoneyInput id="s-loan" value={loan} onValueChange={setLoan} className="bg-card" /></Field>
                <Field id="s-reimb" label="Reimbursement (Rp)"><MoneyInput id="s-reimb" value={reimbursement} onValueChange={setReimbursement} className="bg-card" /></Field>
                <Field id="s-unpaid" label="Hari cuti tidak berbayar"><Input id="s-unpaid" inputMode="decimal" value={unpaid} onChange={(e) => setUnpaid(e.target.value)} className="bg-card" /></Field>
              </div>

              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <Label>Tunjangan</Label>
                  <Button type="button" variant="outline" size="sm" onClick={() => setAllowances((l) => [...l, { name: "", amount: null, taxable: true, bpjs_base: false }])} className="h-8 gap-1 text-sm bg-card">
                    <Plus className="size-3.5" /> Tambah
                  </Button>
                </div>
                {allowances.map((a, i) => (
                  <div key={i} className="grid grid-cols-[1fr_1fr_auto_auto_auto] items-center gap-2">
                    <Input aria-label="Nama tunjangan" placeholder="Nama" value={a.name} onChange={(e) => setAllowance(i, { name: e.target.value })} className="h-9 bg-card" />
                    <MoneyInput aria-label="Nominal tunjangan" value={a.amount} onValueChange={(v) => setAllowance(i, { amount: v })} className="h-9 bg-card" />
                    <Label className="flex items-center gap-1.5 text-sm font-normal"><Checkbox checked={a.taxable} onCheckedChange={(v) => setAllowance(i, { taxable: v === true })} /> Pajak</Label>
                    <Label className="flex items-center gap-1.5 text-sm font-normal"><Checkbox checked={a.bpjs_base} onCheckedChange={(v) => setAllowance(i, { bpjs_base: v === true })} /> BPJS</Label>
                    <Button type="button" variant="ghost" size="icon" aria-label="Hapus tunjangan" onClick={() => setAllowances((l) => l.filter((_, idx) => idx !== i))} className="size-8 text-muted-foreground"><Trash2 className="size-4" /></Button>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>

          <div className="flex justify-end">
            <Button disabled={busy} onClick={run} className="">{busy ? "Menghitung..." : "Hitung simulasi"}</Button>
          </div>
        </div>

        <div className="rounded-xl border border-border bg-card overflow-hidden">
          <div className="px-5 py-4 border-b border-border">
            <h3 className="text-sm font-medium text-foreground">Hasil</h3>
            {result && (
              <p className="mt-0.5 text-sm text-muted-foreground">
                {result.calculation.tax_result.method === "TER" ? `PPh 21 memakai TER kategori ${result.calculation.tax_result.ter_category} (${result.calculation.tax_result.ter_rate}%)` : "PPh 21 memakai rekonsiliasi Desember"}
              </p>
            )}
          </div>
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Komponen</TableHead>
                <TableHead className="text-right">Skenario</TableHead>
                {result?.baseline && <TableHead className="text-right">Saat ini</TableHead>}
                {result?.baseline && <TableHead className="text-right">Selisih</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map(([label, pick]) => {
                const now = pick(result!.calculation);
                const was = result!.baseline ? pick(result!.baseline) : null;
                const diff = was === null ? null : now - was;
                const strong = label === "Gaji bersih";
                return (
                  <TableRow key={label} className={strong ? "bg-warning/10/50 hover:bg-accent" : ""}>
                    <TableCell className={strong ? "font-medium text-foreground" : ""}>{label}</TableCell>
                    <TableCell className={`text-right ${strong ? "font-medium text-foreground" : ""}`}>{formatRupiah(now)}</TableCell>
                    {was !== null && <TableCell className="text-right text-muted-foreground">{formatRupiah(was)}</TableCell>}
                    {diff !== null && <TableCell className={`text-right ${diff > 0 ? "text-success" : diff < 0 ? "text-destructive" : "text-muted-foreground"}`}>{diff > 0 ? "+" : ""}{formatRupiah(diff)}</TableCell>}
                  </TableRow>
                );
              })}
              {!result && (
                <TableRow className="hover:bg-transparent"><TableCell colSpan={4} className="py-12 text-center text-sm text-muted-foreground">Isi data lalu jalankan simulasi.</TableCell></TableRow>
              )}
            </TableBody>
          </Table>
        </div>
      </div>
    </div>
  );
}
