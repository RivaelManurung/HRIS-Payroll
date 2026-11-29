"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { PeriodSelect, usePeriods } from "@/components/app/period-select";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface InputRow {
  id: string;
  employee_id: string;
  employee_name: string;
  component: string;
  component_code: string;
  amount: number;
  source: string;
  notes: string;
}

const SOURCE_LABEL: Record<string, string> = { manual: "Manual", request: "Pengajuan", import: "Impor" };
const DEDUCTIONS = ["DED_LOAN", "DED_UNPAID_LEAVE"];

export default function PayrollInputsPage() {
  const canEdit = can(getAuthUser(), P.payrollInputs);
  const periods = usePeriods();
  const [periodId, setPeriodId] = useState("");
  const [items, setItems] = useState<InputRow[]>([]);
  const [busy, setBusy] = useState(false);

  const period = periods.find((p) => p.id === periodId);
  const editable = period?.status === "draft" || period?.status === "calculated";

  useEffect(() => {
    if (!periodId && periods[0]) setPeriodId(periods[0].id);
  }, [periods, periodId]);

  const load = useCallback(async () => {
    if (!periodId) return;
    try {
      const res = await apiFetch<{ items: InputRow[] }>(`/api/admin/payroll/periods/${periodId}/inputs`);
      setItems(res.items || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat input");
    }
  }, [periodId]);

  useEffect(() => {
    load();
  }, [load]);

  const act = async (fn: () => Promise<unknown>, message: string) => {
    setBusy(true);
    try {
      await fn();
      toast.success(message);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Aksi gagal");
    } finally {
      setBusy(false);
    }
  };

  const sync = () =>
    act(async () => {
      const res = await apiFetch<{ synced_count: number }>(`/api/admin/payroll/periods/${periodId}/sync-inputs`, { method: "POST" });
      toast.message(`${res.synced_count} pengajuan baru ditarik`);
    }, "Sinkronisasi selesai");

  const remove = (row: InputRow) =>
    act(() => apiFetch(`/api/admin/payroll/periods/${periodId}/inputs/${row.id}`, { method: "DELETE" }), "Input dihapus");

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Input Variabel</h2>
        <div className="flex flex-wrap items-center gap-2">
          <PeriodSelect periods={periods} value={periodId} onChange={setPeriodId} />
          {canEdit && (
            <>
              <Button variant="outline" size="sm" disabled={busy || !editable} onClick={sync} className="h-9 text-sm bg-card">
                Tarik dari pengajuan
              </Button>
              <Button asChild size="sm" className={`h-9 gap-1.5 text-sm bg-primary hover:bg-primary/90 text-primary-foreground ${editable ? "" : "pointer-events-none opacity-50"}`}>
                <Link href={`/admin/payroll-inputs/new?period=${periodId}`}><Plus className="size-4" /> Tambah input</Link>
              </Button>
            </>
          )}
        </div>
      </div>

      {period && !editable && (
        <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-warning">
          Input terkunci karena periode sudah masuk tahap review atau lebih. Kembalikan periode ke tahap dihitung untuk mengubahnya.
        </p>
      )}

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Komponen</TableHead>
              <TableHead className="text-right">Nominal</TableHead>
              <TableHead>Sumber</TableHead>
              <TableHead>Catatan</TableHead>
              {canEdit && <TableHead className="text-right">Aksi</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((r) => (
              <TableRow key={r.id}>
                <TableCell>
                  <p className="text-sm font-medium text-foreground">{r.employee_name}</p>
                  <p className="text-sm text-muted-foreground">{r.employee_id}</p>
                </TableCell>
                <TableCell className="text-sm text-foreground">{r.component}</TableCell>
                <TableCell className={`text-right text-sm ${DEDUCTIONS.includes(r.component_code) ? "text-destructive" : "text-foreground"}`}>
                  {DEDUCTIONS.includes(r.component_code) ? "-" : ""}{formatRupiah(r.amount)}
                </TableCell>
                <TableCell><Badge variant="outline" className="text-sm font-medium">{SOURCE_LABEL[r.source] ?? r.source}</Badge></TableCell>
                <TableCell className="text-sm text-muted-foreground">{r.notes || "-"}</TableCell>
                {canEdit && (
                  <TableCell className="text-right">
                    <Button size="sm" variant="outline" disabled={busy || !editable} onClick={() => remove(r)} className="h-8 text-sm text-destructive border-destructive/30 hover:bg-destructive/10">
                      Hapus
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent">
                <TableCell colSpan={canEdit ? 6 : 5} className="py-12 text-center text-sm text-muted-foreground">Belum ada input untuk periode ini.</TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
