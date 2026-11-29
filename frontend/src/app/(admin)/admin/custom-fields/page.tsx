"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import type { FieldDef } from "@/lib/profile-fields";
import { FIELD_TYPE_LABEL } from "@/components/app/forms/custom-field-form";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface EntityOption {
  key: string;
  label: string;
}

function Content() {
  const router = useRouter();
  const entity = useSearchParams().get("entity") ?? "employee";
  const [entities, setEntities] = useState<EntityOption[]>([]);
  const [items, setItems] = useState<FieldDef[]>([]);

  useEffect(() => {
    apiFetch<EntityOption[]>("/api/admin/custom-entities").then((l) => setEntities(l ?? [])).catch(() => undefined);
  }, []);

  useEffect(() => {
    apiFetch<FieldDef[]>(`/api/admin/custom-fields?all=1&entity=${entity}`).then((l) => setItems(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat field"));
  }, [entity]);

  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Field Tambahan</h2>
        <div className="flex items-center gap-2">
          <Select value={entity} onValueChange={(v) => router.replace(`/admin/custom-fields?entity=${v}`)}>
            <SelectTrigger aria-label="Halaman" className="h-9 w-56 bg-card"><SelectValue /></SelectTrigger>
            <SelectContent>{entities.map((e) => <SelectItem key={e.key} value={e.key}>{e.label}</SelectItem>)}</SelectContent>
          </Select>
          <Button asChild size="sm" className="h-9 gap-1.5">
            <Link href={`/admin/custom-fields/new?entity=${entity}`}><Plus className="size-4" /> Field baru</Link>
          </Button>
        </div>
      </div>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Field</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Bagian</TableHead>
              <TableHead>Wajib</TableHead>
              <TableHead>Sensitif</TableHead>
              <TableHead>Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((f) => {
              const go = () => router.push(`/admin/custom-fields/${f.id}/edit?entity=${entity}`);
              return (
                <TableRow key={f.id} tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="cursor-pointer focus-visible:outline-none focus-visible:bg-accent">
                  <TableCell><span className="font-medium text-foreground">{f.label}</span><span className="ml-2 text-sm text-muted-foreground">{f.key}</span></TableCell>
                  <TableCell>{FIELD_TYPE_LABEL[f.field_type] ?? f.field_type}</TableCell>
                  <TableCell>{f.section}</TableCell>
                  <TableCell>{f.is_required ? "Ya" : "Tidak"}</TableCell>
                  <TableCell>{f.is_sensitive ? "Ya" : "Tidak"}</TableCell>
                  <TableCell><Badge variant="outline" className={`text-sm font-medium ${f.is_active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground"}`}>{f.is_active ? "Aktif" : "Nonaktif"}</Badge></TableCell>
                </TableRow>
              );
            })}
            {items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Belum ada field tambahan untuk halaman ini.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}

export default function CustomFieldsPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
