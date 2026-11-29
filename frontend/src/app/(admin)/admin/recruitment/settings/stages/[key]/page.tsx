"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { StageForm, type StageRecord } from "@/components/app/forms/stage-form";

export default function EditStagePage() {
  const { key } = useParams<{ key: string }>();
  const [stage, setStage] = useState<StageRecord | null | undefined>(undefined);
  useEffect(() => {
    apiFetch<StageRecord[]>("/api/admin/recruitment/stage-rules").then((l) => setStage((l ?? []).find((s) => s.stage === key) ?? null)).catch(() => setStage(null));
  }, [key]);
  if (stage === undefined) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  if (stage === null) return <p className="text-sm text-muted-foreground">Tahap tidak ditemukan.</p>;
  return <StageForm stage={stage} />;
}
