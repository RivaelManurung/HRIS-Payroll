"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { Check, X } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { ASSIGNMENT_STATUS, CYCLE_ORDER, CYCLE_STATUS, NEXT_ACTION, PERIOD_TYPE } from "@/lib/kpi-meta";
import { can, P } from "@/lib/roles";
import { post } from "@/lib/use-list";
import { useClientList } from "@/lib/use-client-list";
import { ListToolbar } from "@/components/app/list-toolbar";
import { Pagination } from "@/components/app/pagination";
import { PickerOption, SearchPicker } from "@/components/app/search-picker";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Assignment { id: string; employee_id: string; employee_name: string; template: string; status: string; final_score: string; grade: string; bonus_blocked: boolean }
interface Cycle { id: string; name: string; period_type: string; year: number; status: string; next: string; assignments: Assignment[] }
interface Template { id: string; name: string }

const searchText = (a: Assignment) => `${a.employee_name} ${a.employee_id} ${a.template}`;
const sorters = { name: (a: Assignment, b: Assignment) => a.employee_name.localeCompare(b.employee_name) };

export default function KpiCyclePage() {
  const { id } = useParams<{ id: string }>();
  const manage = can(getAuthUser(), P.kpiManage);
  const [cycle, setCycle] = useState<Cycle | null>(null);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [templateId, setTemplateId] = useState("");
  const [picked, setPicked] = useState<PickerOption[]>([]);
  const [candidate, setCandidate] = useState<PickerOption | null>(null);
  const [confirm, setConfirm] = useState<"advance" | "finalize" | null>(null);
  const [busy, setBusy] = useState(false);
  const list = useClientList(cycle?.assignments ?? [], { searchText, sorters, defaultSort: "name" });

  const load = useCallback(() => apiFetch<Cycle>(`/api/admin/kpi/cycles/${id}`).then(setCycle).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat siklus")), [id]);
  useEffect(() => {
    load();
    apiFetch<Template[]>("/api/admin/kpi/templates").then((t) => setTemplates(t ?? [])).catch(() => undefined);
  }, [load]);

  if (!cycle) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const action = NEXT_ACTION[cycle.status];
  const run = async (fn: () => Promise<boolean>) => {
    setBusy(true);
    const ok = await fn();
    setBusy(false);
    setConfirm(null);
    if (ok) await load();
    return ok;
  };
  const assign = async () => {
    if (await run(() => post(`/api/admin/kpi/cycles/${id}/assign`, { template_id: templateId, employee_ids: picked.map((p) => p.id) }))) setPicked([]);
  };
  const stageIdx = CYCLE_ORDER.indexOf(cycle.status);

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{cycle.name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{PERIOD_TYPE[cycle.period_type]} · {cycle.year} · {cycle.assignments.length} karyawan</p>
          </div>
          {manage && action && <Button onClick={() => setConfirm("advance")} className="">{action.label}</Button>}
          {manage && cycle.status === "calibration" && <Button onClick={() => setConfirm("finalize")} className="">Finalkan siklus</Button>}
        </div>
        <ol className="mt-4 flex flex-wrap gap-2" aria-label="Tahap siklus">
          {CYCLE_ORDER.map((s, i) => (
            <li key={s} aria-current={i === stageIdx ? "step" : undefined} className={`flex items-center gap-1.5 rounded-full border px-3 py-1 text-sm ${i === stageIdx ? "border-warning/30 bg-card font-medium text-foreground" : i < stageIdx ? "border-success/30 bg-success/10 text-success" : "border-border bg-card text-muted-foreground"}`}>
              {i < stageIdx && <Check className="size-3.5" />}{CYCLE_STATUS[s]}
            </li>
          ))}
        </ol>
      </section>

      {manage && cycle.status === "setup" && (
        <Card>
          <CardHeader><CardTitle>Tugaskan KPI</CardTitle></CardHeader>
          <CardContent className="p-5 pt-0 space-y-4">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <Select value={templateId} onValueChange={setTemplateId}>
                <SelectTrigger aria-label="Templat" className="bg-card"><SelectValue placeholder="Pilih templat indikator" /></SelectTrigger>
                <SelectContent>{templates.map((t) => <SelectItem key={t.id} value={t.id}>{t.name}</SelectItem>)}</SelectContent>
              </Select>
              <SearchPicker value={candidate} onChange={(o) => { setCandidate(null); if (!picked.some((p) => p.id === o.id)) setPicked((cur) => [...cur, o]); }} placeholder="Cari karyawan untuk ditambahkan" endpoint={(q) => `/api/admin/templates/people?q=${encodeURIComponent(q)}`} />
            </div>
            <div className="flex flex-wrap gap-2">
              {picked.map((p) => (
                <Badge key={p.id} variant="outline" className="gap-1 bg-card font-normal">{p.name}<button type="button" aria-label={`Hapus ${p.name}`} onClick={() => setPicked((cur) => cur.filter((x) => x.id !== p.id))}><X className="size-3.5" /></button></Badge>
              ))}
              {picked.length === 0 && <p className="text-sm text-muted-foreground">Belum ada karyawan dipilih.</p>}
            </div>
            <Button disabled={!templateId || picked.length === 0 || busy} onClick={assign} className="">Tugaskan ke {picked.length} karyawan</Button>
          </CardContent>
        </Card>
      )}

      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <ListToolbar search={list.search} onSearch={list.setSearch} dirty={list.dirty} onReset={list.reset} placeholder="Cari nama, ID, atau templat" summary={`${list.total} dari ${cycle.assignments.length} penugasan`} />
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="px-4">Karyawan</TableHead><TableHead>Templat</TableHead><TableHead>Status</TableHead><TableHead className="text-right">Nilai akhir</TableHead><TableHead>Grade</TableHead><TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.rows.map((a) => (
              <TableRow key={a.id}>
                <TableCell className="px-4"><span className="font-medium text-foreground">{a.employee_name}</span><span className="ml-2 text-sm text-muted-foreground">{a.employee_id}</span></TableCell>
                <TableCell>{a.template}</TableCell>
                <TableCell>{ASSIGNMENT_STATUS[a.status] ?? a.status}</TableCell>
                <TableCell className="text-right tabular-nums">{a.final_score ? Number(a.final_score).toLocaleString("id-ID") : "-"}</TableCell>
                <TableCell>{a.grade ? <span>{a.grade}{a.bonus_blocked && <span className="ml-1.5 text-sm text-destructive">bonus ditahan</span>}</span> : "-"}</TableCell>
                <TableCell className="text-right pr-4"><Button asChild variant="outline" size="sm" className="h-8 bg-card"><Link href={`/portal/kpi/${a.id}`}>Buka</Link></Button></TableCell>
              </TableRow>
            ))}
            {list.total === 0 && <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-10 text-center text-sm text-muted-foreground">Belum ada penugasan.</TableCell></TableRow>}
          </TableBody>
        </Table>
        <Pagination page={list.page} pageSize={list.pageSize} total={list.total} onPage={list.setPage} onPageSize={list.setPageSize} />
      </div>

      <Dialog open={confirm !== null} onOpenChange={(o) => !o && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{confirm === "finalize" ? "Finalkan siklus?" : `${action?.label}?`}</DialogTitle>
            <DialogDescription>{confirm === "finalize" ? "Nilai akhir, hukuman SP, grade, dan pengali bonus dihitung dan dikunci. Hasil final tidak dapat diubah atau dihapus." : action?.consequence}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(null)}>Kembali</Button>
            <Button disabled={busy} onClick={() => run(() => post(`/api/admin/kpi/cycles/${id}/${confirm === "finalize" ? "finalize" : "advance"}`, {}))} className="">{confirm === "finalize" ? "Finalkan" : action?.label}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
