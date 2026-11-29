"use client";

import { useState } from "react";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ApprovalTable } from "@/components/app/approval-table";
import { useApprovals } from "@/lib/approvals";

export default function SupervisorTeamPage() {
  const [view, setView] = useState<"pending" | "all">("pending");
  const { items, loading } = useApprovals(view);

  return (
    <div className="w-full space-y-4">
      <div className="pb-6 border-b border-border">
        <h1 className="text-xl font-semibold tracking-tight text-foreground">Persetujuan Tim</h1>
      </div>

      <div className="bg-card rounded-xl border border-border overflow-hidden">
        <div className="px-5 py-4 flex items-center justify-between border-b border-border">
          <h2 className="text-sm font-medium text-foreground">Pengajuan Tim</h2>
          <Tabs value={view} onValueChange={(v) => setView(v as "pending" | "all")}>
            <TabsList>
              <TabsTrigger value="pending">Menunggu</TabsTrigger>
              <TabsTrigger value="all">Semua</TabsTrigger>
            </TabsList>
          </Tabs>
        </div>
        <ApprovalTable
          items={items}
          loading={loading}
          emptyText="Belum ada pengajuan dari anggota tim."
        />
      </div>
    </div>
  );
}
