"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { CHANGE_LABEL, CONTRACT_STATE, CONTRACT_TYPE, MOVEMENT_KIND } from "@/components/app/contract-meta";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Contract {
  id: string;
  employee_id: string;
  employee_name: string;
  contract_type: string;
  contract_number: string;
  start_date: string;
  end_date: string;
  state: string;
  days_left: number | null;
}

interface Movement {
  id: string;
  employee_id: string;
  employee_name: string;
  kind: string;
  effective_date: string;
  changes: Record<string, { from: string; to: string }>;
}

function ContractsTab({ canManage }: { canManage: boolean }) {
  const router = useRouter();
  const [state, setState] = useState("active");
  const [items, setItems] = useState<Contract[]>([]);
  const [expiring, setExpiring] = useState(0);

  useEffect(() => {
    apiFetch<{ items: Contract[]; expiring_count: number }>(`/api/admin/contracts?state=${state}`)
      .then((r) => { setItems(r.items || []); setExpiring(r.expiring_count); })
      .catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kontrak"));
  }, [state]);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <Select value={state} onValueChange={setState}>
            <SelectTrigger aria-label="Filter kontrak" className="h-9 w-48 bg-card text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="active">Berjalan</SelectItem>
              <SelectItem value="expiring">Segera berakhir</SelectItem>
              <SelectItem value="upcoming">Akan datang</SelectItem>
              <SelectItem value="ended">Berakhir</SelectItem>
              <SelectItem value="all">Semua</SelectItem>
            </SelectContent>
          </Select>
          {expiring > 0 && <span className="text-sm text-warning">{expiring} kontrak segera berakhir</span>}
        </div>
        {canManage && (
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/admin/contracts/new"><Plus className="size-4" /> Kontrak baru</Link>
          </Button>
        )}
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Mulai</TableHead>
              <TableHead>Berakhir</TableHead>
              <TableHead>Sisa</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((c) => {
              const st = CONTRACT_STATE[c.state] ?? CONTRACT_STATE.ended;
              const go = () => router.push(`/admin/contracts/${c.id}`);
              return (
                <TableRow key={c.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell><span className="font-medium text-foreground">{c.employee_name}</span><span className="ml-2 text-sm text-muted-foreground">{c.employee_id}</span></TableCell>
                  <TableCell>{CONTRACT_TYPE[c.contract_type] ?? c.contract_type}</TableCell>
                  <TableCell>{formatTanggal(c.start_date)}</TableCell>
                  <TableCell>{c.end_date ? formatTanggal(c.end_date) : "Tanpa batas"}</TableCell>
                  <TableCell>{c.days_left === null ? "-" : `${c.days_left} hari`}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${st.className}`}>{st.label}</Badge></TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada kontrak pada filter ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

function MovementsTab({ canManage }: { canManage: boolean }) {
  const router = useRouter();
  const [items, setItems] = useState<Movement[]>([]);

  useEffect(() => {
    apiFetch<Movement[]>("/api/admin/movements").then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat mutasi"));
  }, []);

  return (
    <div className="space-y-4">
      {canManage && (
        <div className="flex justify-end">
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/admin/contracts/movements/new"><Plus className="size-4" /> Mutasi baru</Link>
          </Button>
        </div>
      )}
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Karyawan</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Berlaku</TableHead>
              <TableHead>Perubahan</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((m) => {
              const go = () => router.push(`/admin/employees/${encodeURIComponent(m.employee_id)}`);
              return (
                <TableRow key={m.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell><span className="font-medium text-foreground">{m.employee_name}</span><span className="ml-2 text-sm text-muted-foreground">{m.employee_id}</span></TableCell>
                  <TableCell>{MOVEMENT_KIND[m.kind] ?? m.kind}</TableCell>
                  <TableCell>{formatTanggal(m.effective_date)}</TableCell>
                  <TableCell className="text-muted-foreground">
                    {Object.entries(m.changes).map(([k, v]) => `${CHANGE_LABEL[k] ?? k}: ${v.from || "-"} → ${v.to || "-"}`).join("; ")}
                  </TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={4} className="py-12 text-center text-sm text-muted-foreground">Belum ada mutasi.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

function Content() {
  const router = useRouter();
  const tab = useSearchParams().get("tab") === "movements" ? "movements" : "contracts";
  const canManage = can(getAuthUser(), P.contractsManage);
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Kontrak & Mutasi</h2>
      <Tabs value={tab} onValueChange={(v) => router.replace(v === "movements" ? "/admin/contracts?tab=movements" : "/admin/contracts")}>
        <TabsList>
          <TabsTrigger value="contracts">Kontrak</TabsTrigger>
          <TabsTrigger value="movements">Mutasi</TabsTrigger>
        </TabsList>
        <TabsContent value="contracts" className="mt-4"><ContractsTab canManage={canManage} /></TabsContent>
        <TabsContent value="movements" className="mt-4"><MovementsTab canManage={canManage} /></TabsContent>
      </Tabs>
    </div>
  );
}

export default function ContractsPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
