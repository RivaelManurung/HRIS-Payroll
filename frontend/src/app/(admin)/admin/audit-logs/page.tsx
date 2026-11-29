"use client";

import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { DatePicker } from "@/components/app/date-picker";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Entry {
  id: string;
  user: string;
  action: string;
  entity_type: string;
  entity_id: string;
  changes: string;
  ip: string;
  created_at: string;
}

interface Response {
  items: Entry[];
  total: number;
  page: number;
  page_size: number;
  actions: string[];
}

const ALL = "all";

function formatWaktu(iso: string): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "-";
  return d.toLocaleString("id-ID", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}

export default function AuditLogsPage() {
  const [action, setAction] = useState(ALL);
  const [q, setQ] = useState("");
  const [term, setTerm] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Response | null>(null);

  useEffect(() => {
    const t = setTimeout(() => {
      setTerm(q);
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [q]);

  useEffect(() => {
    const params = new URLSearchParams({ page: String(page) });
    if (action !== ALL) params.set("action", action);
    if (term) params.set("q", term);
    if (from) params.set("from", from);
    if (to) params.set("to", to);
    apiFetch<Response>(`/api/admin/audit-logs?${params}`).then(setData).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat log audit"));
  }, [action, term, from, to, page]);

  const pages = data ? Math.max(1, Math.ceil(data.total / data.page_size)) : 1;

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Log Audit</h2>
      <div className="flex flex-wrap items-center gap-2">
        <Input aria-label="Cari" placeholder="Cari pengguna atau objek" value={q} onChange={(e) => setQ(e.target.value)} className="h-9 w-64 bg-card" />
        <Select value={action} onValueChange={(v) => { setAction(v); setPage(1); }}>
          <SelectTrigger aria-label="Aksi" className="h-9 w-56 bg-card"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL}>Semua aksi</SelectItem>
            {data?.actions.map((a) => <SelectItem key={a} value={a}>{a}</SelectItem>)}
          </SelectContent>
        </Select>
        <div className="w-44"><DatePicker id="audit-from" value={from} onChange={(v) => { setFrom(v); setPage(1); }} placeholder="Dari tanggal" /></div>
        <div className="w-44"><DatePicker id="audit-to" value={to} onChange={(v) => { setTo(v); setPage(1); }} placeholder="Sampai tanggal" /></div>
        {(from || to) && <Button variant="ghost" size="sm" onClick={() => { setFrom(""); setTo(""); }}>Reset tanggal</Button>}
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Waktu</TableHead>
              <TableHead>Pengguna</TableHead>
              <TableHead>Aksi</TableHead>
              <TableHead>Objek</TableHead>
              <TableHead>Detail</TableHead>
              <TableHead>IP</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.items.map((e) => (
              <TableRow key={e.id}>
                <TableCell className="whitespace-nowrap">{formatWaktu(e.created_at)}</TableCell>
                <TableCell>{e.user}</TableCell>
                <TableCell className="font-medium text-foreground">{e.action}</TableCell>
                <TableCell>{e.entity_type} <span className="text-muted-foreground">{e.entity_id}</span></TableCell>
                <TableCell className="max-w-xs truncate text-muted-foreground" title={e.changes}>{e.changes && e.changes !== "null" ? e.changes : "-"}</TableCell>
                <TableCell>{e.ip || "-"}</TableCell>
              </TableRow>
            ))}
            {data && data.items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Tidak ada catatan pada filter ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
        <div className="flex items-center justify-between border-t border-border px-4 py-2 text-sm text-muted-foreground">
          <span>{data ? `${data.total} catatan` : ""}</span>
          <div className="flex items-center gap-2">
            <Button variant="outline" size="icon" aria-label="Halaman sebelumnya" disabled={page <= 1} onClick={() => setPage(page - 1)} className="size-8 bg-card"><ChevronLeft className="size-4" /></Button>
            <span>{page} / {pages}</span>
            <Button variant="outline" size="icon" aria-label="Halaman berikutnya" disabled={page >= pages} onClick={() => setPage(page + 1)} className="size-8 bg-card"><ChevronRight className="size-4" /></Button>
          </div>
        </div>
      </div>
    </div>
  );
}
