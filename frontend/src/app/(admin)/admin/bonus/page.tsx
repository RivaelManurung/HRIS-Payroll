"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { BONUS_KIND, BONUS_STATUS } from "@/components/app/bonus-meta";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Run {
  id: string;
  kind: string;
  name: string;
  period: string;
  reference_date: string;
  status: string;
  employee_count: number;
  total_amount: number;
}

export default function BonusPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.bonusManage);
  const [items, setItems] = useState<Run[]>([]);

  useEffect(() => {
    apiFetch<Run[]>("/api/admin/bonus-runs").then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat data"));
  }, []);

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">THR & Bonus</h2>
        {canManage && (
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/admin/bonus/new"><Plus className="size-4" /> Buat baru</Link>
          </Button>
        )}
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Nama</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Periode payroll</TableHead>
              <TableHead>Tanggal acuan</TableHead>
              <TableHead className="text-right">Penerima</TableHead>
              <TableHead className="text-right">Total</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((r) => {
              const st = BONUS_STATUS[r.status] ?? BONUS_STATUS.draft;
              const go = () => router.push(`/admin/bonus/${r.id}`);
              return (
                <TableRow key={r.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell className="font-medium text-foreground">{r.name}</TableCell>
                  <TableCell>{BONUS_KIND[r.kind] ?? r.kind}</TableCell>
                  <TableCell>{r.period}</TableCell>
                  <TableCell>{formatTanggal(r.reference_date)}</TableCell>
                  <TableCell className="text-right">{r.employee_count}</TableCell>
                  <TableCell className="text-right">{formatRupiah(r.total_amount)}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={7} className="py-12 text-center text-sm text-muted-foreground">Belum ada THR atau bonus.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
