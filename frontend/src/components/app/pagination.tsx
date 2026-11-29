"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

export const PAGE_SIZES = [25, 50, 100];

interface PaginationProps {
  page: number;
  pageSize: number;
  total: number;
  onPage: (page: number) => void;
  onPageSize?: (size: number) => void;
}

export function Pagination({ page, pageSize, total, onPage, onPageSize }: PaginationProps) {
  const pages = Math.max(1, Math.ceil(total / pageSize));
  const from = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const to = Math.min(total, page * pageSize);
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-2 text-sm text-muted-foreground">
      <span>{total === 0 ? "Tidak ada data" : `${from}-${to} dari ${total}`}</span>
      <div className="flex items-center gap-2">
        {onPageSize && (
          <Select value={String(pageSize)} onValueChange={(v) => onPageSize(Number(v))}>
            <SelectTrigger aria-label="Baris per halaman" className="h-8 w-28 bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>{PAGE_SIZES.map((n) => <SelectItem key={n} value={String(n)}>{n} baris</SelectItem>)}</SelectContent>
          </Select>
        )}
        <Button variant="outline" size="icon" aria-label="Halaman sebelumnya" disabled={page <= 1} onClick={() => onPage(page - 1)} className="size-8 bg-card"><ChevronLeft className="size-4" /></Button>
        <span>{page} / {pages}</span>
        <Button variant="outline" size="icon" aria-label="Halaman berikutnya" disabled={page >= pages} onClick={() => onPage(page + 1)} className="size-8 bg-card"><ChevronRight className="size-4" /></Button>
      </div>
    </div>
  );
}
