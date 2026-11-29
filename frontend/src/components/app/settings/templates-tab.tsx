"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { Button } from "@/components/ui/button";

interface TemplateRow {
  kind: string;
  label: string;
  active_version: number;
  versions: number;
  has_letterhead: boolean;
}

export function TemplatesTab() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.templatesManage);
  const [rows] = useList<TemplateRow>("/api/admin/templates");

  const downloadSampleDocx = async (kind: string) => {
    try {
      const blob = await apiFetch<Blob>(`/api/admin/templates/${kind}/sample-docx`);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `format-template-${kind}.docx`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      toast.success("Berkas contoh template Word (.docx) berhasil diunduh.");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal mengunduh format Word");
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-sm text-muted-foreground">
          Kelola templat naskah surat resmi, merge field, dan versi dokumen Microsoft Word (.docx).
        </p>
      </div>

      <RecordTable<TemplateRow>
        rows={rows}
        rowKey={(r) => r.kind}
        empty="Belum ada templat."
        onRowClick={(r) => router.push(`/admin/templates/${r.kind}`)}
        columns={[
          {
            header: "Dokumen",
            cell: (r) => <span className="font-medium text-foreground">{r.label}</span>,
          },
          {
            header: "Versi aktif",
            cell: (r) => `v${r.active_version}`,
            className: "text-right",
          },
          {
            header: "Jumlah versi",
            cell: (r) => r.versions,
            className: "text-right",
          },
          {
            header: "Kop surat",
            cell: (r) => (r.has_letterhead ? "Ada" : "Memakai nama perusahaan"),
          },
          {
            header: "Aksi",
            cell: (r) => (
              <div className="flex items-center justify-end gap-2" onClick={(e) => e.stopPropagation()}>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-8 text-xs bg-card"
                  onClick={() => downloadSampleDocx(r.kind)}
                >
                  Format Word
                </Button>
                {canManage && (
                  <Button asChild variant="outline" size="sm" className="h-8 text-xs bg-card">
                    <Link href={`/admin/templates/${r.kind}/new`}>Unggah .docx</Link>
                  </Button>
                )}
                <Button asChild size="sm" className="h-8 text-xs">
                  <Link href={`/admin/templates/${r.kind}`}>Kelola</Link>
                </Button>
              </div>
            ),
            className: "text-right",
          },
        ]}
      />
    </div>
  );
}
