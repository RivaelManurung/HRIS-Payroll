"use client";

import { useRouter } from "next/navigation";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";

interface Row {
  kind: string;
  label: string;
  active_version: number;
  versions: number;
  has_letterhead: boolean;
}

export default function TemplatesPage() {
  const router = useRouter();
  const [rows] = useList<Row>("/api/admin/templates");
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Templat Dokumen</h2>
      <RecordTable<Row>
        rows={rows}
        rowKey={(r) => r.kind}
        empty="Belum ada templat."
        onRowClick={(r) => router.push(`/admin/templates/${r.kind}`)}
        columns={[
          { header: "Dokumen", cell: (r) => <span className="font-medium text-foreground">{r.label}</span> },
          { header: "Versi aktif", cell: (r) => `v${r.active_version}`, className: "text-right" },
          { header: "Jumlah versi", cell: (r) => r.versions, className: "text-right" },
          { header: "Kop surat", cell: (r) => (r.has_letterhead ? "Ada" : "Memakai nama perusahaan") },
        ]}
      />
    </div>
  );
}
