"use client";

import { useCallback, useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { CustomValuesCard } from "@/components/app/forms/entity-fields";
import { POSTING_STATUS, statusOf } from "@/components/app/recruitment-meta";
import { ReasonAction } from "@/components/app/recruitment-decision";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

interface Posting {
  id: string;
  title: string;
  channel: string;
  status: string;
  requisition: string;
  description: string;
  department: string;
  applicants: string;
}

export default function PostingDetailPage() {
  const { id } = useParams<{ id: string }>();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [p, setP] = useState<Posting | null>(null);

  const load = useCallback(() => apiFetch<Posting[]>("/api/admin/recruitment/postings").then((l) => setP((l ?? []).find((x) => x.id === id) ?? null)).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat lowongan")), [id]);
  useEffect(() => {
    load();
  }, [load]);

  if (!p) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  const st = statusOf(POSTING_STATUS, p.status);
  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-border bg-gradient-to-br from-primary/10 via-accent to-card px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{p.title}</h2>
            <p className="mt-1 text-sm text-muted-foreground">{p.requisition} · {p.department || "Tanpa departemen"} · {p.channel || "Tanpa kanal"} · {p.applicants} pelamar</p>
          </div>
          <Badge variant="outline" className={`font-medium ${st.className}`}>{st.label}</Badge>
        </div>
      </section>
      <Card>
        <CardHeader><CardTitle>Deskripsi dan kualifikasi</CardTitle></CardHeader>
        <CardContent><p className="text-sm text-foreground whitespace-pre-wrap">{p.description}</p></CardContent>
      </Card>
      {p.status === "open" && canManage && (
        <Card>
          <CardHeader><CardTitle>Tutup lowongan</CardTitle></CardHeader>
          <CardContent>
            <ReasonAction
              id="close-posting"
              title="Alasan penutupan"
              label="Tutup lowongan"
              description="Misalnya posisi sudah terisi atau lowongan dihentikan."
              confirmTitle="Tutup lowongan?"
              confirmText="Lowongan tidak menerima pelamar baru dan tidak dapat dibuka kembali. Pelamar yang sudah ada tetap diproses."
              confirmLabel="Tutup lowongan"
              endpoint={`/api/admin/recruitment/postings/${id}/close`}
              body={(reason) => ({ note: reason })}
              onDone={load}
            />
          </CardContent>
        </Card>
      )}
      <CustomValuesCard entity="posting" recordId={id} />
    </div>
  );
}
