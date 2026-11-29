"use client";

import { useCallback, useEffect, useState } from "react";
import { apiFetch } from "@/lib/api";

export type ApprovalKind = "leave" | "overtime" | "reimbursement" | "loan";
export type ApprovalStatus = "pending" | "approved" | "rejected" | "cancelled";

export interface ApprovalRequest {
  kind: ApprovalKind;
  id: string;
  employee_id: string;
  employee_name: string;
  label: string;
  detail: string;
  status: ApprovalStatus;
  submitted_at: string;
  start_date: string;
  end_date: string;
  days: number;
  amount: number;
  hours: number;
  note: string;
}

export const KIND_LABEL: Record<ApprovalKind, string> = {
  leave: "Cuti",
  overtime: "Lembur",
  reimbursement: "Reimbursement",
  loan: "Pinjaman",
};

const APPROVAL_PERMISSIONS = ["approvals.decide_all", "approvals.decide_team", "approvals.decide_money"];

const CHANGED = "approvals:changed";

export function notifyApprovalsChanged(): void {
  window.dispatchEvent(new Event(CHANGED));
}

export async function decideRequest(
  kind: ApprovalKind,
  id: string,
  decision: "approve" | "reject",
  note?: string,
): Promise<void> {
  await apiFetch(`/api/approvals/${kind}/${id}/${decision}`, {
    method: "POST",
    body: JSON.stringify({ note: note ?? "" }),
  });
  notifyApprovalsChanged();
}

export function useApprovals(status: "pending" | "all", enabled = true) {
  const [items, setItems] = useState<ApprovalRequest[]>([]);
  const [loading, setLoading] = useState(enabled);

  const load = useCallback(async () => {
    if (!enabled) return;
    try {
      const qs = status === "all" ? "" : `?status=${status}`;
      setItems((await apiFetch<ApprovalRequest[]>(`/api/approvals/${qs}`)) || []);
    } catch {
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, [status, enabled]);

  useEffect(() => {
    load();
    window.addEventListener(CHANGED, load);
    return () => window.removeEventListener(CHANGED, load);
  }, [load]);

  return { items, loading };
}

export function usePendingCount(permissions: string[] | undefined): number {
  const enabled = Boolean(permissions?.some((p) => APPROVAL_PERMISSIONS.includes(p)));
  return useApprovals("pending", enabled).items.length;
}
