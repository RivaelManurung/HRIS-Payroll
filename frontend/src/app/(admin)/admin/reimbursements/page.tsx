"use client";

import { ApprovalList } from "@/components/app/approval-list";

export default function ReimbursementsPage() {
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Reimbursement</h2>
      <div className="rounded-xl border border-border bg-card overflow-hidden">
        <ApprovalList kind="reimbursement" money emptyText="Belum ada klaim reimbursement." />
      </div>
    </div>
  );
}
