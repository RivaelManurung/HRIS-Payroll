"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Plus, Upload } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { holidayKindLabel, holidayYears, type Holiday } from "@/lib/holidays";
import { formatTanggal } from "@/lib/formatters";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export function HolidaysTab({ canManage }: { canManage: boolean }) {
  const thisYear = new Date().getFullYear();
  const [year, setYear] = useState(thisYear);
  const [items, setItems] = useState<Holiday[] | null>(null);
  const [target, setTarget] = useState<Holiday | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ items: Holiday[] }>(`/api/admin/holidays?year=${year}`);
      setItems(res.items ?? []);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat kalender libur");
    }
  }, [year]);

  useEffect(() => {
    load();
  }, [load]);

  const deactivate = async () => {
    if (!target) return;
    try {
      await apiFetch(`/api/admin/holidays/${target.id}/deactivate`, { method: "POST" });
      toast.success("Hari libur dinonaktifkan");
      setTarget(null);
      await load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal menonaktifkan hari libur");
    }
  };

  const activate = async (h: Holiday) => {
    try {
      await apiFetch(`/api/admin/holidays/${h.id}/activate`, { method: "POST" });
      toast.success("Hari libur diaktifkan kembali");
      await load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal mengaktifkan hari libur");
    }
  };

  const activeCount = items?.filter((h) => h.is_active).length ?? 0;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="w-40">
          <Select value={String(year)} onValueChange={(v) => setYear(Number(v))}>
            <SelectTrigger aria-label="Tahun kalender" className="bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>
              {holidayYears(thisYear).map((y) => <SelectItem key={y} value={String(y)}>{y}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>
        {canManage && (
          <div className="flex gap-2">
            <Button asChild variant="outline" size="sm" className="h-9 gap-1.5 text-sm"><Link href="/admin/attendance/holidays/import"><Upload className="size-4" /> Impor CSV</Link></Button>
            <Button asChild size="sm" className="h-9 gap-1.5 text-sm"><Link href="/admin/attendance/holidays/new"><Plus className="size-4" /> Tambah libur</Link></Button>
          </div>
        )}
      </div>

      {items && activeCount === 0 && (
        <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-foreground">
          Kalender libur tahun {year} masih kosong. Isi dari SKB resmi (tambah satu per satu atau impor CSV). Selama kosong, semua hari kerja dianggap hari biasa dan potongan tidak hadir akan menolak perhitungan payroll.
        </p>
      )}

      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Tanggal</TableHead>
              <TableHead>Nama</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Status</TableHead>
              {canManage && <TableHead className="text-right">Aksi</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {items?.map((h) => (
              <TableRow key={h.id}>
                <TableCell>{formatTanggal(h.date)}</TableCell>
                <TableCell className="font-medium text-foreground">
                  {h.name}
                  {h.is_shared && <span className="ml-2 text-sm font-normal text-muted-foreground">kalender nasional bersama</span>}
                </TableCell>
                <TableCell>{holidayKindLabel(h.kind)}</TableCell>
                <TableCell>
                  <Badge variant="outline" className={`text-sm font-medium ${h.is_active ? "border-success/30 bg-success/10 text-success" : "border-border bg-muted/50 text-muted-foreground"}`}>
                    {h.is_active ? "Aktif" : "Nonaktif"}
                  </Badge>
                </TableCell>
                {canManage && (
                  <TableCell className="text-right">
                    {!h.is_shared && (
                      <div className="flex justify-end gap-2">
                        <Button asChild variant="outline" size="sm"><Link href={`/admin/attendance/holidays/${h.id}`}>Ubah</Link></Button>
                        {h.is_active ? (
                          <Button variant="outline" size="sm" onClick={() => setTarget(h)}>Nonaktifkan</Button>
                        ) : (
                          <Button variant="outline" size="sm" onClick={() => activate(h)}>Aktifkan</Button>
                        )}
                      </div>
                    )}
                  </TableCell>
                )}
              </TableRow>
            ))}
            {items && items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={canManage ? 5 : 4} className="py-12 text-center text-sm text-muted-foreground">Belum ada hari libur untuk tahun {year}.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <ConfirmDialog
        open={target !== null}
        onOpenChange={(o) => !o && setTarget(null)}
        title="Nonaktifkan hari libur?"
        description={target ? `${target.name} (${formatTanggal(target.date)}) tidak lagi dianggap libur: karyawan boleh absen dan hari itu dihitung sebagai hari kerja di payroll. Data tidak dihapus dan bisa diaktifkan kembali.` : ""}
        confirmLabel="Nonaktifkan"
        destructive
        onConfirm={deactivate}
      />
    </div>
  );
}
