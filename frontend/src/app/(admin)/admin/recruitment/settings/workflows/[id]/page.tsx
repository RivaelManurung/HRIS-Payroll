"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { WorkflowForm, type WorkflowRecord } from "@/components/app/forms/workflow-form";

export default function EditWorkflowPage() {
  const { id } = useParams<{ id: string }>();
  const [record, setRecord] = useState<WorkflowRecord | null | undefined>(undefined);
  useEffect(() => {
    apiFetch<WorkflowRecord[]>("/api/admin/recruitment/workflows").then((l) => setRecord((l ?? []).find((w) => w.id === id) ?? null)).catch(() => setRecord(null));
  }, [id]);
  if (record === undefined) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  if (record === null) return <p className="text-sm text-muted-foreground">Alur tidak ditemukan.</p>;
  return <WorkflowForm initial={record} />;
}
