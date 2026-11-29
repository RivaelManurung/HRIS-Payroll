"use client";

import { ApprovalList } from "@/components/app/approval-list";

export default function MejaSayaPage() {
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Approval</h2>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <ApprovalList money emptyText="Tidak ada pengajuan yang menunggu." />
      </div>
    </div>
  );
}
