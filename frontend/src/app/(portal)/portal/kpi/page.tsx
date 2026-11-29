"use client";

import { useRouter } from "next/navigation";
import { ASSIGNMENT_STATUS, CYCLE_STATUS } from "@/lib/kpi-meta";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";

interface Row { id: string; employee_name: string; cycle: string; cycle_status: string; status: string; mine: boolean; grade: string; final_score: string }

function todo(r: Row): string {
  if (r.mine && r.cycle_status === "self_assessment" && r.status === "assigned") return "Isi penilaian diri";
  if (!r.mine && r.cycle_status === "supervisor_review" && r.status !== "reviewed") return "Beri penilaian";
  return "";
}

export default function PortalKpiPage() {
  const router = useRouter();
  const [rows] = useList<Row>("/api/portal/kpi");
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">KPI</h2>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada penilaian KPI untuk Anda atau tim Anda."
        onRowClick={(r) => router.push(`/portal/kpi/${r.id}`)}
        columns={[
          { header: "Karyawan", cell: (r) => <div><p className="font-medium text-foreground">{r.employee_name}</p><p className="text-sm text-muted-foreground">{r.mine ? "Penilaian saya" : "Anggota tim"}</p></div> },
          { header: "Siklus", cell: (r) => r.cycle },
          { header: "Tahap", cell: (r) => CYCLE_STATUS[r.cycle_status] ?? r.cycle_status },
          { header: "Status", cell: (r) => ASSIGNMENT_STATUS[r.status] ?? r.status },
          { header: "Hasil", cell: (r) => (r.grade ? `${r.grade} · ${Number(r.final_score).toLocaleString("id-ID")}` : "-") },
          { header: "Perlu tindakan", cell: (r) => (todo(r) ? <Badge variant="outline" className="bg-warning/10 text-warning border-warning/30">{todo(r)}</Badge> : null) },
        ]}
      />
    </div>
  );
}
