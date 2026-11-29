"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { ApprovalTable } from "@/components/app/approval-table";
import type { ApprovalRequest } from "@/lib/approvals";

export default function MyRequestsPage() {
  const [items, setItems] = useState<ApprovalRequest[]>([]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      setItems((await apiFetch<ApprovalRequest[]>("/api/portal/requests")) || []);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat pengajuan");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);



  return (
    <div className="w-full space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-foreground">Pengajuan Saya</h1>
        </div>
        <div className="flex gap-2">
          <Button asChild variant="outline" size="sm" className="h-9 text-sm bg-card">
            <Link href="/portal/leave">Ajukan Cuti</Link>
          </Button>
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
            <Link href="/portal/requests/new"><Plus className="size-3.5" /> Lembur / Reimbursement</Link>
          </Button>
        </div>
      </div>

      <div className="bg-card rounded-xl border border-border overflow-hidden">
        <ApprovalTable items={items} loading={loading} emptyText="Belum ada pengajuan." />
      </div>

    </div>
  );
}
