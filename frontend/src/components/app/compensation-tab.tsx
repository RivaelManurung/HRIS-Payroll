"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Row {
  id: string;
  component_name: string;
  amount: number;
  effective_start: string;
  effective_end: string;
  notes: string;
}

export function CompensationTab({ ext }: { ext: string }) {
  const canManage = can(getAuthUser(), P.compensationManage);
  const [rows, setRows] = useState<Row[]>([]);

  const load = useCallback(async () => {
    try {
      setRows((await apiFetch<Row[]>(`/api/admin/people/${encodeURIComponent(ext)}/compensation`)) || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat kompensasi");
    }
  }, [ext]);

  useEffect(() => {
    load();
  }, [load]);

  const end = async (row: Row) => {
    try {
      await apiFetch(`/api/admin/people/${encodeURIComponent(ext)}/compensation/${row.id}/end`, {
        method: "POST",
        body: JSON.stringify({ effective_end: new Date().toISOString().slice(0, 10) }),
      });
      toast.success("Kompensasi diakhiri hari ini");
      load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal mengakhiri kompensasi");
    }
  };

  return (
    <div className="rounded-xl border border-border bg-card overflow-hidden">
      <div className="flex items-center justify-between px-5 py-4 border-b border-border">
        <h3 className="text-sm font-medium text-foreground">Tunjangan karyawan</h3>
        {canManage && (
          <Button asChild size="sm" className="h-8 text-sm">
            <Link href={`/admin/employees/${encodeURIComponent(ext)}/compensation/new`}>Atur komponen</Link>
          </Button>
        )}
      </div>
      <Table>
        <TableHeader>
          <TableRow className="hover:bg-transparent">
            <TableHead>Komponen</TableHead>
            <TableHead className="text-right">Nominal</TableHead>
            <TableHead>Berlaku</TableHead>
            <TableHead>Status</TableHead>
            {canManage && <TableHead className="text-right">Aksi</TableHead>}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((r) => (
            <TableRow key={r.id}>
              <TableCell className="text-sm text-foreground">{r.component_name}{r.notes && <span className="block text-sm text-muted-foreground">{r.notes}</span>}</TableCell>
              <TableCell className="text-right text-sm text-foreground">{formatRupiah(r.amount)}</TableCell>
              <TableCell className="text-sm text-muted-foreground">{formatTanggal(r.effective_start)} - {r.effective_end ? formatTanggal(r.effective_end) : "sekarang"}</TableCell>
              <TableCell>
                <Badge variant="outline" className={`text-sm font-medium ${r.effective_end ? "bg-muted/50 text-muted-foreground" : "bg-success/10 text-success border-success/30"}`}>
                  {r.effective_end ? "Berakhir" : "Aktif"}
                </Badge>
              </TableCell>
              {canManage && (
                <TableCell className="text-right">
                  {!r.effective_end && <Button size="sm" variant="outline" onClick={() => end(r)} className="h-8 text-sm">Akhiri</Button>}
                </TableCell>
              )}
            </TableRow>
          ))}
          {rows.length === 0 && (
            <TableRow className="hover:bg-transparent"><TableCell colSpan={canManage ? 5 : 4} className="py-10 text-center text-sm text-muted-foreground">Belum ada tunjangan untuk karyawan ini.</TableCell></TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  );
}
