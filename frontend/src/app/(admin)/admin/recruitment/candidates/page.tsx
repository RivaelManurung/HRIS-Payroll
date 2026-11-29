"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { ALL_DIVISIONS, DivisionSelect, divisionQuery } from "@/components/app/division-select";
import { RecordTable } from "@/components/app/record-table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

interface Row {
  id: string;
  name: string;
  email: string;
  phone: string;
  source: string;
  current_title: string;
  current_company: string;
  years_experience: string;
  departments: string;
  has_cv: string;
  applications: string;
  created_by: string;
  created_at: string;
}

export default function CandidatesPage() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [q, setQ] = useState("");
  const [division, setDivision] = useState(ALL_DIVISIONS);
  const [rows, setRows] = useState<Row[] | null>(null);
  useEffect(() => {
    const t = setTimeout(() => {
      apiFetch<Row[]>(`/api/admin/recruitment/candidates?q=${encodeURIComponent(q)}${division === ALL_DIVISIONS ? "" : `&department_id=${division}`}`).then((l) => setRows(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat kandidat"));
    }, 250);
    return () => clearTimeout(t);
  }, [q, division]);
  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Kandidat</h2>
        <div className="flex gap-2">
          <DivisionSelect value={division} onChange={setDivision} />
          <Input aria-label="Cari kandidat" placeholder="Cari nama atau email" value={q} onChange={(e) => setQ(e.target.value)} className="h-9 w-64 bg-card" />
          {canManage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/recruitment/candidates/new"><Plus className="size-4" /> Kandidat baru</Link></Button>}
        </div>
      </div>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada kandidat."
        onRowClick={(r) => router.push(`/admin/recruitment/candidates/${r.id}`)}
        columns={[
          { header: "Nama", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> },
          { header: "Email", cell: (r) => r.email },
          { header: "Posisi saat ini", cell: (r) => [r.current_title, r.current_company].filter(Boolean).join(" · ") || "-" },
          { header: "Pengalaman", cell: (r) => (r.years_experience ? `${r.years_experience} th` : "-"), className: "text-right" },
          { header: "Divisi", cell: (r) => r.departments || "-" },
          { header: "CV", cell: (r) => (r.has_cv === "true" ? "Ada" : "-") },
          { header: "Lamaran", cell: (r) => r.applications, className: "text-right" },
          { header: "Dibuat oleh", cell: (r) => <div><p>{r.created_by}</p><p className="text-muted-foreground">{formatTanggal(r.created_at)}</p></div> },
        ]}
      />
    </div>
  );
}
