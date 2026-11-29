"use client";

import { useCallback, useEffect, useState } from "react";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { ComponentForm, type PayComponent } from "@/components/app/forms/component-form";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Component {
  id: string;
  code: string;
  name: string;
  type: string;
  is_taxable: boolean;
  is_bpjs_base: boolean;
  default_amount: number;
  editable: boolean;
  is_active: boolean;
  created_by: string;
  created_at: string;
  assigned_count: number;
}

const TYPE_LABEL: Record<string, string> = {
  fixed_allowance: "Tunjangan tetap",
  variable_allowance: "Tunjangan variabel",
  bonus: "Bonus",
  deduction: "Potongan",
  reimbursement: "Reimbursement",
};

export default function CompensationPage() {
  const canManage = can(getAuthUser(), P.compensationManage);
  const [items, setItems] = useState<Component[]>([]);
  const [panel, setPanel] = useState<Component | "new" | null>(null);

  const load = useCallback(() => {
    apiFetch<Component[]>("/api/admin/components").then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat komponen"));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const done = () => {
    setPanel(null);
    load();
  };
  const editing = panel !== null && panel !== "new" ? panel : null;

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Kompensasi</h2>
        {canManage && (
          <Button size="sm" onClick={() => setPanel("new")} className="h-9 gap-1.5 text-sm">
            <Plus className="size-4" /> Tambah komponen
          </Button>
        )}
      </div>

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Komponen</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Kena pajak</TableHead>
              <TableHead>Dasar BPJS</TableHead>
              <TableHead className="text-right">Nominal bawaan</TableHead>
              <TableHead className="text-right">Karyawan</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Dibuat oleh</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((c) => (
              <TableRow key={c.id} tabIndex={0} onClick={() => setPanel(c)} onKeyDown={(e) => e.key === "Enter" && setPanel(c)}
                className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                <TableCell>
                  <p className="text-sm font-medium text-foreground">{c.name}</p>
                  <p className="text-sm text-muted-foreground">{c.code}</p>
                </TableCell>
                <TableCell><Badge variant="outline" className="text-sm font-medium">{TYPE_LABEL[c.type] ?? c.type}</Badge></TableCell>
                <TableCell className="text-sm text-muted-foreground">{c.is_taxable ? "Ya" : "Tidak"}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{c.is_bpjs_base ? "Ya" : "Tidak"}</TableCell>
                <TableCell className="text-right text-sm text-foreground">{formatRupiah(c.default_amount)}</TableCell>
                <TableCell className="text-right text-sm text-foreground">{c.assigned_count}</TableCell>
                <TableCell><Badge variant="outline" className={`font-medium ${c.is_active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground border-border"}`}>{c.is_active ? "Aktif" : "Nonaktif"}</Badge></TableCell>
                <TableCell className="text-sm text-muted-foreground">{c.created_by}<span className="block text-muted-foreground">{formatTanggal(c.created_at)}</span></TableCell>
              </TableRow>
            ))}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={8} className="py-12 text-center text-sm text-muted-foreground">Belum ada komponen.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>

      <Sheet open={panel !== null} onOpenChange={(o) => !o && setPanel(null)}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>{panel === "new" ? "Komponen baru" : editing?.name}</SheetTitle>
            <SheetDescription>{panel === "new" ? "Komponen baru dapat dipasang ke karyawan dari profilnya." : editing?.code}</SheetDescription>
          </SheetHeader>
          <div className="flex-1 overflow-y-auto px-6 py-5">
            {panel === "new" && <ComponentForm embedded={{ onSaved: done, onCancel: () => setPanel(null) }} />}
            {editing && editing.editable && canManage && (
              <ComponentForm key={editing.id} id={editing.id} embedded={{ onSaved: done, onCancel: () => setPanel(null), initial: editing as PayComponent }} />
            )}
            {editing && !(editing.editable && canManage) && (
              <dl className="space-y-4 text-sm">
                <div><dt className="text-muted-foreground">Jenis</dt><dd className="mt-0.5 text-foreground">{TYPE_LABEL[editing.type] ?? editing.type}</dd></div>
                <div><dt className="text-muted-foreground">Kena pajak</dt><dd className="mt-0.5 text-foreground">{editing.is_taxable ? "Ya" : "Tidak"}</dd></div>
                <div><dt className="text-muted-foreground">Dasar BPJS</dt><dd className="mt-0.5 text-foreground">{editing.is_bpjs_base ? "Ya" : "Tidak"}</dd></div>
                <div><dt className="text-muted-foreground">Status</dt><dd className="mt-0.5 text-foreground">{editing.is_active ? "Aktif" : "Nonaktif"}</dd></div>
                <div><dt className="text-muted-foreground">Dibuat oleh</dt><dd className="mt-0.5 text-foreground">{editing.created_by}, {formatTanggal(editing.created_at)}</dd></div>
                <div><dt className="text-muted-foreground">Nominal bawaan</dt><dd className="mt-0.5 text-foreground">{formatRupiah(editing.default_amount)}</dd></div>
                <p className="rounded-lg bg-muted/50 px-3 py-2 text-muted-foreground">{editing.editable ? "Anda tidak memiliki izin untuk mengubah komponen." : "Komponen bawaan sistem dipakai langsung oleh mesin perhitungan sehingga tidak dapat diubah."}</p>
              </dl>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
