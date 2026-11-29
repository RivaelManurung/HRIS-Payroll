"use client";

import { useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { friendlyMessage } from "@/lib/error-message";
import { formatRupiah } from "@/lib/formatters";
import {
  BASIS_LABEL, buildRulesPayload, EMPTY_DEDUCTION, KIND_LABEL, LEGAL_NOTE, MAX_ALLOWANCES, METHOD_LABEL, recentMonths, TAX_NOTE,
  type AllowanceBasis, type AllowanceDraft, type DeductionDraft, type DeductionKind, type DeductionMethod, type PreviewResponse, type RulesDraft, type RulesResponse,
} from "@/lib/attendance-payroll";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { DatePicker } from "@/components/app/date-picker";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Field, FormError } from "./form-parts";

const BACK = "/admin/attendance/payroll-rules";
const METHODS = Object.keys(METHOD_LABEL) as DeductionMethod[];
const BASES = Object.keys(BASIS_LABEL) as AllowanceBasis[];

function DeductionSection({ kind, draft, onChange }: { kind: DeductionKind; draft: DeductionDraft; onChange: (d: DeductionDraft) => void }) {
  const id = `ded-${kind}`;
  const set = (patch: Partial<DeductionDraft>) => onChange({ ...draft, ...patch });
  return (
    <Card>
      <CardHeader className="pb-2">
        <div className="flex items-center gap-2">
          <Checkbox id={`${id}-on`} checked={draft.enabled} onCheckedChange={(v) => set({ enabled: v === true })} />
          <Label htmlFor={`${id}-on`} className="text-base font-medium">Potongan {KIND_LABEL[kind].toLowerCase()}</Label>
        </div>
      </CardHeader>
      {draft.enabled && (
        <CardContent className="grid grid-cols-1 gap-5 md:grid-cols-2">
          <Field id={`${id}-method`} label="Cara menghitung">
            <Select value={draft.method} onValueChange={(v) => set({ method: v as DeductionMethod })}>
              <SelectTrigger id={`${id}-method`} className="bg-card"><SelectValue /></SelectTrigger>
              <SelectContent>{METHODS.map((m) => <SelectItem key={m} value={m}>{METHOD_LABEL[m]}</SelectItem>)}</SelectContent>
            </Select>
          </Field>
          {draft.method === "percent_of_daily_wage" ? (
            <Field id={`${id}-percent`} label="Persen upah harian (%)" hint="Upah harian = gaji pokok dibagi pembagi hari kerja pada parameter perhitungan. 50 berarti setengah hari upah per kejadian.">
              <Input id={`${id}-percent`} inputMode="decimal" value={draft.percent} onChange={(e) => set({ percent: e.target.value })} className="bg-card" />
            </Field>
          ) : (
            <Field id={`${id}-amount`} label={draft.method === "per_minute" ? "Nominal per menit (Rp)" : "Nominal per kejadian (Rp)"}>
              <MoneyInput id={`${id}-amount`} value={draft.amount} onValueChange={(v) => set({ amount: v })} className="bg-card" />
            </Field>
          )}
          <Field id={`${id}-grace`} label="Toleransi tambahan (menit)" hint="Kejadian baru dihitung bila melebihi angka ini. Toleransi shift tetap berlaku lebih dulu.">
            <Input id={`${id}-grace`} inputMode="numeric" value={draft.grace} onChange={(e) => set({ grace: e.target.value.replace(/\D/g, "") })} className="bg-card" />
          </Field>
          <Field id={`${id}-cap`} label="Batas potongan per bulan (Rp)" hint="Kosongkan bila tanpa batas.">
            <MoneyInput id={`${id}-cap`} value={draft.cap} onValueChange={(v) => set({ cap: v })} className="bg-card" />
          </Field>
        </CardContent>
      )}
    </Card>
  );
}

export function PayrollRulesForm() {
  const router = useRouter();
  const months = useMemo(() => recentMonths(12), []);
  const [draft, setDraft] = useState<RulesDraft>({ effectiveStart: "", late: EMPTY_DEDUCTION, early: EMPTY_DEDUCTION, allowances: [] });
  const [earliest, setEarliest] = useState("");
  const [month, setMonth] = useState(months[1]?.value ?? months[0].value);
  const [preview, setPreview] = useState<PreviewResponse | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    apiFetch<RulesResponse>("/api/admin/attendance/payroll-rules")
      .then((r) => {
        setEarliest(r.earliest_effective);
        setDraft((d) => (d.effectiveStart ? d : { ...d, effectiveStart: r.earliest_effective }));
      })
      .catch((e) => setError(friendlyMessage(e, "Gagal memuat aturan yang berlaku")));
  }, []);

  const patchAllowance = (i: number, patch: Partial<AllowanceDraft>) =>
    setDraft((d) => ({ ...d, allowances: d.allowances.map((a, j) => (j === i ? { ...a, ...patch } : a)) }));

  const built = () => {
    const r = buildRulesPayload(draft);
    if (r.error) setError(r.error);
    else setError(null);
    return r.payload;
  };

  const runPreview = async () => {
    const payload = built();
    if (!payload) return;
    setPreviewing(true);
    try {
      setPreview(await apiFetch<PreviewResponse>("/api/admin/attendance/payroll-rules/preview", { method: "POST", body: JSON.stringify({ ...payload, month }) }));
    } catch (e) {
      setError(friendlyMessage(e, "Pratinjau belum bisa dihitung"));
    } finally {
      setPreviewing(false);
    }
  };

  const submit = async () => {
    const payload = built();
    if (!payload) {
      setConfirmOpen(false);
      return;
    }
    setSubmitting(true);
    try {
      await apiFetch("/api/admin/attendance/payroll-rules", { method: "POST", body: JSON.stringify(payload) });
      toast.success("Versi aturan disimpan");
      router.push(BACK);
    } catch (e) {
      setConfirmOpen(false);
      setError(friendlyMessage(e, "Versi aturan belum bisa disimpan"));
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={(e) => { e.preventDefault(); if (built()) setConfirmOpen(true); }} noValidate className="w-full space-y-4">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Versi Aturan Payroll Absensi Baru</h2>
        <p className="text-sm text-muted-foreground">Versi baru menggantikan seluruh aturan sebelumnya mulai tanggal efektif. Versi tanpa aturan mematikan semua potongan dan tunjangan absensi.</p>
      </div>

      <p role="note" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-foreground">{LEGAL_NOTE}</p>
      <p role="note" className="rounded-lg border border-border bg-muted/50 px-3.5 py-3 text-sm text-foreground">{TAX_NOTE}</p>

      <Card>
        <CardContent className="grid grid-cols-1 gap-5 p-5 md:grid-cols-2">
          <Field id="pr-start" label="Tanggal efektif" hint={`Berlaku untuk periode payroll yang berakhir pada atau setelah tanggal ini. Paling awal ${earliest || "..."}. Disarankan hari pertama periode.`}>
            <DatePicker id="pr-start" value={draft.effectiveStart} onChange={(v) => setDraft((d) => ({ ...d, effectiveStart: v }))} />
          </Field>
        </CardContent>
      </Card>

      <DeductionSection kind="late" draft={draft.late} onChange={(late) => setDraft((d) => ({ ...d, late }))} />
      <DeductionSection kind="early_leave" draft={draft.early} onChange={(early) => setDraft((d) => ({ ...d, early }))} />

      <Card>
        <CardHeader className="pb-2"><CardTitle className="text-base">Tunjangan kehadiran</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          {draft.allowances.length === 0 && <p className="text-sm text-muted-foreground">Belum ada tunjangan. Tunjangan dibayar per hari yang memenuhi syarat.</p>}
          {draft.allowances.map((a, i) => (
            <div key={i} className="grid grid-cols-1 items-end gap-4 md:grid-cols-[1fr_1fr_1fr_auto]">
              <Field id={`al-name-${i}`} label="Nama"><Input id={`al-name-${i}`} value={a.name} onChange={(e) => patchAllowance(i, { name: e.target.value })} className="bg-card" /></Field>
              <Field id={`al-amount-${i}`} label="Nominal per hari (Rp)"><MoneyInput id={`al-amount-${i}`} value={a.amount} onValueChange={(v) => patchAllowance(i, { amount: v })} className="bg-card" /></Field>
              <Field id={`al-basis-${i}`} label="Dibayar untuk">
                <Select value={a.basis} onValueChange={(v) => patchAllowance(i, { basis: v as AllowanceBasis })}>
                  <SelectTrigger id={`al-basis-${i}`} className="bg-card"><SelectValue /></SelectTrigger>
                  <SelectContent>{BASES.map((b) => <SelectItem key={b} value={b}>{BASIS_LABEL[b]}</SelectItem>)}</SelectContent>
                </Select>
              </Field>
              <Button type="button" variant="outline" size="icon" aria-label={`Hapus tunjangan ${a.name || i + 1}`} className="bg-card" onClick={() => setDraft((d) => ({ ...d, allowances: d.allowances.filter((_, j) => j !== i) }))}><Trash2 className="size-4" /></Button>
            </div>
          ))}
          <Button type="button" variant="outline" size="sm" className="gap-1.5 bg-card" disabled={draft.allowances.length >= MAX_ALLOWANCES} onClick={() => setDraft((d) => ({ ...d, allowances: [...d.allowances, { name: "", amount: null, basis: "present_day" }] }))}><Plus className="size-4" /> Tambah tunjangan</Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="pb-2"><CardTitle className="text-base">Pratinjau dampak</CardTitle></CardHeader>
        <CardContent className="space-y-4">
          <p className="text-sm text-muted-foreground">Menghitung aturan di atas terhadap absensi nyata satu bulan. Hanya membaca; tidak ada data yang berubah.</p>
          <div className="flex flex-wrap items-center gap-2">
            <Select value={month} onValueChange={setMonth}>
              <SelectTrigger aria-label="Bulan pratinjau" className="h-9 w-48 bg-card text-sm"><SelectValue /></SelectTrigger>
              <SelectContent>{months.map((m) => <SelectItem key={m.value} value={m.value}>{m.label}</SelectItem>)}</SelectContent>
            </Select>
            <Button type="button" variant="outline" size="sm" className="h-9 bg-card" disabled={previewing} onClick={runPreview}>{previewing ? "Menghitung..." : "Hitung pratinjau"}</Button>
          </div>
          {preview && (
            <div className="space-y-3">
              <p className="text-sm text-foreground">
                {preview.affected} dari {preview.employees} karyawan terdampak. Total potongan {formatRupiah(preview.total_deduction)}, total tunjangan {formatRupiah(preview.total_allowance)}.
              </p>
              <div className="overflow-x-auto rounded-xl border border-border">
                <Table>
                  <TableHeader>
                    <TableRow className="hover:bg-transparent">
                      <TableHead>Karyawan</TableHead>
                      <TableHead className="text-right">Hadir</TableHead>
                      <TableHead className="text-right">Terlambat</TableHead>
                      <TableHead className="text-right">Pulang cepat</TableHead>
                      <TableHead className="text-right">Potongan</TableHead>
                      <TableHead className="text-right">Tunjangan</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {preview.rows.map((r) => (
                      <TableRow key={r.employee_id}>
                        <TableCell><span className="font-medium text-foreground">{r.name}</span><span className="block text-sm text-muted-foreground">{r.employee_id}</span></TableCell>
                        <TableCell className="text-right tabular-nums">{r.summary.present_days}/{r.summary.work_days}</TableCell>
                        <TableCell className="text-right tabular-nums">{r.summary.late_count}x</TableCell>
                        <TableCell className="text-right tabular-nums">{r.summary.early_leave_count}x</TableCell>
                        <TableCell className="text-right tabular-nums">{formatRupiah(r.deduction)}</TableCell>
                        <TableCell className="text-right tabular-nums">{formatRupiah(r.allowance)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
              <p className="text-sm text-muted-foreground">Menampilkan sampai 20 karyawan dengan potongan terbesar.</p>
            </div>
          )}
        </CardContent>
      </Card>

      <FormError message={error} />
      <div className="sticky bottom-0 -mx-1 flex justify-end gap-2 bg-background/95 px-1 py-3 backdrop-blur md:static md:bg-transparent md:p-0">
        <Button type="button" variant="outline" onClick={() => router.push(BACK)}>Batal</Button>
        <Button type="submit" disabled={submitting}>{submitting ? "Menyimpan..." : "Simpan Versi Aturan"}</Button>
      </div>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title="Simpan versi aturan baru?"
        description={`Versi ini berlaku mulai ${draft.effectiveStart} dan tidak dapat diubah atau dihapus. Hitungan payroll berikutnya akan memakainya; periode yang sudah dikunci tidak berubah. Kesalahan hanya dapat dikoreksi dengan versi yang lebih baru.`}
        confirmLabel="Simpan versi"
        onConfirm={submit}
      />
    </form>
  );
}
