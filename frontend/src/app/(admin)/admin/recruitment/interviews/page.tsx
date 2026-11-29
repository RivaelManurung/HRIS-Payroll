"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ListChecks, Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RECOMMENDATION, statusOf } from "@/components/app/recruitment-meta";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface Row {
  id: string;
  candidate: string;
  posting: string;
  scheduled_at: string;
  interviewer: string;
  score: string;
  recommendation: string;
  department_id: string;
  department: string;
}

const ALL = "all";
const NO_DIVISION = "none";

export default function InterviewsPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [rows] = useList<Row>("/api/admin/recruitment/interviews");
  const [division, setDivision] = useState(ALL);

  // Interviews are grouped by the division that owns the vacancy, because each division has its own interviewers.
  const groups = useMemo(() => {
    const map = new Map<string, { id: string; name: string; total: number; unscored: number }>();
    (rows ?? []).forEach((r) => {
      const id = r.department_id || NO_DIVISION;
      const g = map.get(id) ?? { id, name: r.department || "Tanpa divisi", total: 0, unscored: 0 };
      g.total += 1;
      if (!r.recommendation) g.unscored += 1;
      map.set(id, g);
    });
    return Array.from(map.values()).sort((a, b) => b.unscored - a.unscored || a.name.localeCompare(b.name));
  }, [rows]);

  const visible = (rows ?? []).filter((r) => division === ALL || (r.department_id || NO_DIVISION) === division);

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Interview</h2>
        <div className="flex gap-2">
          {canManage && <Button asChild variant="outline" size="sm" className="h-9 gap-1.5 bg-card"><Link href="/admin/recruitment/settings?tab=criteria"><ListChecks className="size-4" /> Kriteria penilaian</Link></Button>}
          {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/interviews/new"><Plus className="size-4" /> Jadwalkan</Link></Button>}
        </div>
      </div>

      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
        {[{ id: ALL, name: "Semua divisi", total: rows?.length ?? 0, unscored: (rows ?? []).filter((r) => !r.recommendation).length }, ...groups].map((g) => (
          <button key={g.id} type="button" aria-pressed={division === g.id} onClick={() => setDivision(g.id)}
            className={`rounded-xl border px-4 py-3 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${division === g.id ? "border-slate-900 bg-card" : "border-border bg-card hover:border-border"}`}>
            <p className="text-sm font-medium text-foreground">{g.name}</p>
            <p className="mt-1 text-sm text-muted-foreground">{g.total} interview · {g.unscored} belum dinilai</p>
          </button>
        ))}
      </div>

      <RecordTable<Row>
        rows={rows === null ? null : visible}
        rowKey={(r) => r.id}
        empty="Belum ada interview pada divisi ini."
        onRowClick={(r) => router.push(`/admin/recruitment/interviews/${r.id}`)}
        columns={[
          { header: "Kandidat", cell: (r) => <span className="font-medium text-foreground">{r.candidate}</span> },
          { header: "Posisi", cell: (r) => <div><p>{r.posting.replace(/^Lowongan /, "")}</p><p className="text-muted-foreground">{r.department || "-"}</p></div> },
          { header: "Jadwal", cell: (r) => r.scheduled_at },
          { header: "Pewawancara", cell: (r) => r.interviewer },
          { header: "Skor", cell: (r) => (r.score ? `${Number(r.score).toLocaleString("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 2 })} / 5` : "Belum dinilai"), className: "text-right" },
          { header: "Rekomendasi", cell: (r) => { if (!r.recommendation) return "-"; const s = statusOf(RECOMMENDATION, r.recommendation); return <Badge variant="outline" className={`font-medium ${s.className}`}>{s.label}</Badge>; } },
        ]}
      />
    </div>
  );
}
