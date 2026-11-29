"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { KIND_LABEL, type ApprovalKind, type ApprovalRequest } from "@/lib/approvals";
import { ApprovalTable } from "@/components/app/approval-table";
import { DatePicker } from "@/components/app/date-picker";
import { ListToolbar } from "@/components/app/list-toolbar";
import { Pagination } from "@/components/app/pagination";
import { MoneyInput } from "@/components/ui/money-input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

interface Page {
  items: ApprovalRequest[];
  total: number;
  total_amount: number;
}

interface Filters {
  q: string;
  status: string;
  kind: string;
  from: string;
  to: string;
  min: number | null;
  max: number | null;
  sort: string;
}

const STATUS_OPTIONS = [["pending", "Menunggu"], ["approved", "Disetujui"], ["rejected", "Ditolak"], ["cancelled", "Dibatalkan"], ["all", "Semua status"]];
const SORT_OPTIONS = [["newest", "Terbaru"], ["oldest", "Terlama"], ["amount_desc", "Nominal terbesar"], ["amount_asc", "Nominal terkecil"]];

interface ApprovalListProps {
  /** Fixes the kind (for example only reimbursement); otherwise a kind filter is shown. */
  kind?: ApprovalKind;
  /** Shows the amount range and the amount-based sorts, for lists of money requests. */
  money?: boolean;
  emptyText: string;
}

export function ApprovalList({ kind, money = false, emptyText }: ApprovalListProps) {
  const initial: Filters = { q: "", status: "pending", kind: kind ?? "all", from: "", to: "", min: null, max: null, sort: "newest" };
  const [f, setF] = useState<Filters>(initial);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  const [data, setData] = useState<Page | null>(null);
  const [loading, setLoading] = useState(true);
  const set = useCallback(<K extends keyof Filters>(key: K, value: Filters[K]) => { setF((cur) => ({ ...cur, [key]: value })); setPage(1); }, []);

  const query = useCallback(() => {
    const p = new URLSearchParams({ page: String(page), page_size: String(size), sort: f.sort });
    if (f.q) p.set("q", f.q);
    if (f.status !== "all") p.set("status", f.status);
    if (f.kind !== "all") p.set("kind", f.kind);
    if (f.from) p.set("from", f.from);
    if (f.to) p.set("to", f.to);
    if (f.min) p.set("min_amount", String(f.min));
    if (f.max) p.set("max_amount", String(f.max));
    return p.toString();
  }, [f, page, size]);

  const load = useCallback(async () => {
    try {
      setData(await apiFetch<Page>(`/api/approvals?${query()}`));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat daftar");
    } finally {
      setLoading(false);
    }
  }, [query]);

  useEffect(() => {
    load();
    window.addEventListener("approvals:changed", load);
    return () => window.removeEventListener("approvals:changed", load);
  }, [load]);

  const dirty = f.q !== "" || f.status !== initial.status || (!kind && f.kind !== "all") || f.from !== "" || f.to !== "" || f.min !== null || f.max !== null || f.sort !== "newest";
  const onSearch = useCallback((v: string) => set("q", v), [set]);

  return (
    <div>
      <ListToolbar
        search={f.q}
        onSearch={onSearch}
        dirty={dirty}
        onReset={() => { setF(initial); setPage(1); }}
        summary={data ? `${data.total} pengajuan${money ? ` · total ${formatRupiah(data.total_amount)}` : ""}` : undefined}
      >
        <Select value={f.status} onValueChange={(v) => set("status", v)}>
          <SelectTrigger aria-label="Status" className="h-9 w-40 bg-card"><SelectValue /></SelectTrigger>
          <SelectContent>{STATUS_OPTIONS.map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
        </Select>
        {!kind && (
          <Select value={f.kind} onValueChange={(v) => set("kind", v)}>
            <SelectTrigger aria-label="Jenis" className="h-9 w-44 bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Semua jenis</SelectItem>
              {(Object.keys(KIND_LABEL) as ApprovalKind[]).map((k) => <SelectItem key={k} value={k}>{KIND_LABEL[k]}</SelectItem>)}
            </SelectContent>
          </Select>
        )}
        <div className="w-44"><DatePicker id="al-from" value={f.from} onChange={(v) => set("from", v)} placeholder="Diajukan dari" /></div>
        <div className="w-44"><DatePicker id="al-to" value={f.to} onChange={(v) => set("to", v)} placeholder="Sampai" /></div>
        {money && (
          <>
            <MoneyInput aria-label="Nominal minimal" value={f.min} onValueChange={(v) => set("min", v)} placeholder="Nominal min" className="h-9 w-36 bg-card" />
            <MoneyInput aria-label="Nominal maksimal" value={f.max} onValueChange={(v) => set("max", v)} placeholder="Nominal maks" className="h-9 w-36 bg-card" />
          </>
        )}
        <Select value={f.sort} onValueChange={(v) => set("sort", v)}>
          <SelectTrigger aria-label="Urutkan" className="h-9 w-44 bg-card"><SelectValue /></SelectTrigger>
          <SelectContent>{SORT_OPTIONS.filter(([v]) => money || !v.startsWith("amount")).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}</SelectContent>
        </Select>
      </ListToolbar>
      <ApprovalTable items={data?.items ?? []} loading={loading} emptyText={dirty ? "Tidak ada pengajuan yang cocok dengan filter." : emptyText} />
      <Pagination page={page} pageSize={size} total={data?.total ?? 0} onPage={setPage} onPageSize={(n) => { setSize(n); setPage(1); }} />
    </div>
  );
}
