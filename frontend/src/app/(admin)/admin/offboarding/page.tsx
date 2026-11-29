"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { OFFBOARDING_KIND, OFFBOARDING_STATUS } from "@/components/app/offboarding-meta";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Row {
  id: string;
  employee_id: string;
  employee_name: string;
  kind: string;
  last_working_date: string;
  status: string;
  tasks_done: number;
  tasks_total: number;
}

export default function OffboardingPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.offboardingManage);
  const [status, setStatus] = useState("in_progress");
  const [items, setItems] = useState<Row[]>([]);

  useEffect(() => {
    const qs = status === "all" ? "" : `?status=${status}`;
    apiFetch<Row[]>(`/api/admin/offboardings${qs}`).then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat data"));
  }, [status]);

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Offboarding</h2>
        <div className="flex items-center gap-2">
          <Select value={status} onValueChange={setStatus}>
            <SelectTrigger aria-label="Filter status" className="h-9 w-40 bg-card text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="in_progress">Berjalan</SelectItem>
              <SelectItem value="completed">Selesai</SelectItem>
              <SelectItem value="cancelled">Dibatalkan</SelectItem>
              <SelectItem value="all">Semua</SelectItem>
            </SelectContent>
          </Select>
          {canManage && (
            <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
              <Link href="/admin/offboarding/new"><Plus className="size-4" /> Mulai offboarding</Link>
            </Button>
          )}
        </div>
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Hari kerja terakhir</TableHead>
              <TableHead>Checklist</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((r) => {
              const st = OFFBOARDING_STATUS[r.status] ?? OFFBOARDING_STATUS.cancelled;
              const go = () => router.push(`/admin/offboarding/${r.id}`);
              return (
                <TableRow key={r.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell><span className="font-medium text-foreground">{r.employee_name}</span><span className="ml-2 text-sm text-muted-foreground">{r.employee_id}</span></TableCell>
                  <TableCell>{OFFBOARDING_KIND[r.kind] ?? r.kind}</TableCell>
                  <TableCell>{formatTanggal(r.last_working_date)}</TableCell>
                  <TableCell>{r.tasks_done} dari {r.tasks_total}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={5} className="py-12 text-center text-sm text-muted-foreground">Tidak ada proses offboarding.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
