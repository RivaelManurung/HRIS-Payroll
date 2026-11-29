"use client";

import { useRouter } from "next/navigation";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { KIND_LABEL, type ApprovalRequest, type ApprovalStatus } from "@/lib/approvals";

const STATUS_STYLE: Record<ApprovalStatus, { label: string; className: string }> = {
  pending: { label: "Menunggu", className: "bg-warning/10 text-warning border-warning/30" },
  approved: { label: "Disetujui", className: "bg-success/10 text-success border-success/30" },
  rejected: { label: "Ditolak", className: "bg-destructive/10 text-destructive border-destructive/30" },
  cancelled: { label: "Dibatalkan", className: "bg-muted/50 text-muted-foreground border-border" },
};
const FALLBACK_STYLE = { label: "-", className: "bg-muted/50 text-muted-foreground border-border" };

function describe(r: ApprovalRequest): string {
  const base = r.detail || "-";
  if (r.kind === "leave") return `${formatTanggal(r.start_date)} - ${formatTanggal(r.end_date)} (${r.days} hari) · ${base}`;
  if (r.kind === "overtime") return `${formatTanggal(r.start_date)}, ${r.hours} jam · ${base}`;
  return `${formatRupiah(r.amount)} · ${base}`;
}

interface ApprovalTableProps {
  items: ApprovalRequest[];
  loading?: boolean;
  emptyText: string;
}

/** Requests are only listed here; every decision is made on the request's own page, where the reason can be written and the consequence is shown. */
export function ApprovalTable({ items, loading, emptyText }: ApprovalTableProps) {
  const router = useRouter();
  const open = (r: ApprovalRequest) => router.push(`/portal/approvals/${r.kind}/${r.id}`);

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="px-6 text-sm font-medium text-muted-foreground">Diajukan</TableHead>
          <TableHead className="text-sm font-medium text-muted-foreground">Karyawan</TableHead>
          <TableHead className="text-sm font-medium text-muted-foreground">Jenis</TableHead>
          <TableHead className="text-sm font-medium text-muted-foreground">Rincian</TableHead>
          <TableHead className="px-6 text-sm font-medium text-muted-foreground">Status</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {items.map((r) => {
          const style = STATUS_STYLE[r.status] ?? FALLBACK_STYLE;
          return (
            <TableRow key={`${r.kind}-${r.id}`} tabIndex={0} onClick={() => open(r)} onKeyDown={(e) => e.key === "Enter" && open(r)} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
              <TableCell className="px-6 text-sm text-muted-foreground">{formatTanggal(r.submitted_at)}</TableCell>
              <TableCell>
                <p className="text-sm font-medium text-foreground">{r.employee_name}</p>
                <p className="text-sm text-muted-foreground">{r.employee_id}</p>
              </TableCell>
              <TableCell>
                <Badge variant="outline" className="text-sm font-medium">{KIND_LABEL[r.kind] ?? r.kind} · {r.label}</Badge>
              </TableCell>
              <TableCell className="text-sm text-muted-foreground">
                {describe(r)}
                {r.note && <span className="block text-sm text-muted-foreground mt-0.5">Catatan: {r.note}</span>}
              </TableCell>
              <TableCell className="px-6">
                <Badge variant="outline" className={`text-sm font-medium ${style.className}`}>{style.label}</Badge>
              </TableCell>
            </TableRow>
          );
        })}
        {items.length === 0 && (
          <TableRow className="hover:bg-transparent">
            <TableCell colSpan={5} className="py-12 text-center text-sm text-muted-foreground">{loading ? "Memuat..." : emptyText}</TableCell>
          </TableRow>
        )}
      </TableBody>
    </Table>
  );
}
