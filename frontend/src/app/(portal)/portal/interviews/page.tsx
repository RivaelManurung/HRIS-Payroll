"use client";

import { useRouter } from "next/navigation";
import { useList } from "@/lib/use-list";
import { RECOMMENDATION, statusOf } from "@/components/app/recruitment-meta";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";

interface Row {
  id: string;
  candidate: string;
  posting: string;
  scheduled_at: string;
  score: string;
  recommendation: string;
  department: string;
}

export default function MyInterviewsPage() {
  const router = useRouter();
  const [rows] = useList<Row>("/api/portal/interviews");
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Interview Saya</h2>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada interview yang ditugaskan kepada Anda."
        onRowClick={(r) => router.push(`/portal/interviews/${r.id}`)}
        columns={[
          { header: "Kandidat", cell: (r) => <span className="font-medium text-foreground">{r.candidate}</span> },
          { header: "Posisi", cell: (r) => <div><p>{r.posting.replace(/^Lowongan /, "")}</p><p className="text-muted-foreground">{r.department || "-"}</p></div> },
          { header: "Jadwal", cell: (r) => r.scheduled_at },
          { header: "Penilaian", cell: (r) => { if (!r.recommendation) return <Badge variant="outline" className="font-medium bg-warning/10 text-warning border-warning/30">Belum dinilai</Badge>; const s = statusOf(RECOMMENDATION, r.recommendation); return <Badge variant="outline" className={`font-medium ${s.className}`}>{s.label}</Badge>; } },
        ]}
      />
    </div>
  );
}
