"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { ALL_DIVISIONS, DivisionSelect, divisionQuery } from "@/components/app/division-select";
import { Button } from "@/components/ui/button";

interface Stage {
  stage: string;
  name: string;
  kind: string;
  is_active: boolean;
  candidates: number;
}

interface App {
  id: string;
  candidate: string;
  posting: string;
  stage: string;
  reject_reason: string;
  department: string;
}

export default function PipelinePage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [division, setDivision] = useState(ALL_DIVISIONS);
  const [stages] = useList<Stage>("/api/admin/recruitment/stage-rules");
  const [rows] = useList<App>(`/api/admin/recruitment/applications${divisionQuery(division)}`);
  const columns = (stages ?? []).filter((s) => s.is_active || (rows ?? []).some((a) => a.stage === s.stage));

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Pipeline</h2>
        <div className="flex items-center gap-2">
          <DivisionSelect value={division} onChange={setDivision} />
          {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/pipeline/new"><Plus className="size-4" /> Tambah lamaran</Link></Button>}
        </div>
      </div>
      <div className="grid gap-3 overflow-x-auto pb-2" style={{ gridTemplateColumns: `repeat(${Math.max(columns.length, 1)}, minmax(220px, 1fr))` }}>
        {columns.map((st) => {
          const cards = (rows ?? []).filter((a) => a.stage === st.stage);
          return (
            <section key={st.stage} aria-label={st.name} className="rounded-xl border border-border bg-muted/50/60 p-2.5 space-y-2">
              <h3 className="flex items-center justify-between px-1 text-sm font-medium text-foreground">{st.name}<span className="text-muted-foreground">{cards.length}</span></h3>
              {cards.map((a) => (
                <button key={a.id} type="button" onClick={() => router.push(`/admin/recruitment/pipeline/${a.id}`)}
                  className="block w-full rounded-lg border border-border bg-card p-3 text-left space-y-1 hover:border-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                  <span className="block text-sm font-medium text-foreground">{a.candidate}</span>
                  <span className="block text-sm text-muted-foreground">{a.posting.replace(/^Lowongan /, "")}{a.department ? ` · ${a.department}` : ""}</span>
                  {a.reject_reason && st.kind === "rejected" && <span className="block text-sm text-muted-foreground">Alasan: {a.reject_reason}</span>}
                </button>
              ))}
              {cards.length === 0 && <p className="px-1 py-4 text-center text-sm text-muted-foreground">Kosong</p>}
            </section>
          );
        })}
      </div>
      <p className="text-sm text-muted-foreground">Klik kandidat untuk melihat riwayat dan memindahkan tahap. Tahap, catatan wajib, dan siapa yang boleh memindahkan diatur di Rekrutmen, Pengaturan.</p>
    </div>
  );
}
