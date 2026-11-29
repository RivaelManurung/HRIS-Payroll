"use client";

import { Suspense } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowDown, ArrowUp, Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { formatRupiah } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { post, useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { UrlTabs } from "@/components/app/url-tabs";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface Workflow {
  id: string;
  kind: string;
  name: string;
  department: string;
  min_amount: number;
  is_active: boolean;
  steps: Array<{ label: string; approver: string }>;
}

interface Criterion {
  id: string;
  name: string;
  position: string;
  is_active: string;
}

const KIND_LABEL: Record<string, string> = { requisition: "Requisition", offer: "Penawaran kerja" };

function Workflows() {
  const router = useRouter();
  const canEdit = can(getAuthUser(), P.settingsManage);
  const [rows] = useList<Workflow>("/api/admin/recruitment/workflows");
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">Tentukan siapa yang menyetujui requisition dan penawaran. Alur khusus departemen didahulukan, lalu nominal terbesar yang terlampaui. Tanpa alur, persetujuan memakai izin Menyetujui requisition dan penawaran.</p>
        {canEdit && <Button asChild size="sm" className="h-9 shrink-0 gap-1.5"><Link href="/admin/recruitment/settings/workflows/new"><Plus className="size-4" /> Alur baru</Link></Button>}
      </div>
      <RecordTable<Workflow>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada alur persetujuan."
        onRowClick={canEdit ? (r) => router.push(`/admin/recruitment/settings/workflows/${r.id}`) : undefined}
        columns={[
          { header: "Alur", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> },
          { header: "Untuk", cell: (r) => KIND_LABEL[r.kind] ?? r.kind },
          { header: "Departemen", cell: (r) => r.department },
          { header: "Mulai nominal", cell: (r) => (r.min_amount > 0 ? formatRupiah(r.min_amount) : "-"), className: "text-right" },
          { header: "Tahapan", cell: (r) => r.steps.map((s) => `${s.label} (${s.approver})`).join(" → ") },
          { header: "Status", cell: (r) => <Badge variant="outline" className={`font-medium ${r.is_active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground border-border"}`}>{r.is_active ? "Aktif" : "Nonaktif"}</Badge> },
        ]}
      />
    </div>
  );
}

interface StageRow {
  stage: string;
  name: string;
  kind: string;
  position: number;
  is_active: boolean;
  candidates: number;
  note_mode: string;
  min_length: number;
  actors: Array<{ name: string }>;
}

const KIND_LABEL_STAGE: Record<string, string> = { start: "Awal", normal: "Seleksi", interview: "Interview", offer: "Penawaran", hired: "Diterima", rejected: "Ditolak" };
const NOTE_LABEL: Record<string, string> = { none: "Tanpa catatan", optional: "Opsional", required: "Wajib" };

function Stages() {
  const router = useRouter();
  const canEdit = can(getAuthUser(), P.settingsManage);
  const [rows, reload] = useList<StageRow>("/api/admin/recruitment/stage-rules");
  const working = (rows ?? []).filter((r) => r.kind !== "start" && r.kind !== "hired" && r.kind !== "rejected");
  const swap = async (key: string, dir: -1 | 1) => {
    const keys = working.map((r) => r.stage);
    const i = keys.indexOf(key);
    const j = i + dir;
    if (i < 0 || j < 0 || j >= keys.length) return;
    [keys[i], keys[j]] = [keys[j], keys[i]];
    if (await post("/api/admin/recruitment/stages/order", { keys }, "PUT")) await reload();
  };
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">Susun tahapan seleksi sesuai proses perusahaan. Tiap tahap dapat meminta catatan (wajib atau opsional) dan dibatasi siapa yang boleh memindahkan kandidat ke dalamnya.</p>
        {canEdit && <Button asChild size="sm" className="h-9 shrink-0 gap-1.5"><Link href="/admin/recruitment/settings/stages/new"><Plus className="size-4" /> Tahap baru</Link></Button>}
      </div>
      <RecordTable<StageRow>
        rows={rows}
        rowKey={(r) => r.stage}
        empty="Belum ada tahap."
        onRowClick={canEdit ? (r) => router.push(`/admin/recruitment/settings/stages/${r.stage}`) : undefined}
        columns={[
          { header: "Urutan", cell: (r) => r.position, className: "w-20" },
          { header: "Tahap", cell: (r) => <div><p className="font-medium text-foreground">{r.name}</p><p className="text-muted-foreground">{KIND_LABEL_STAGE[r.kind] ?? r.kind}</p></div> },
          { header: "Kandidat", cell: (r) => r.candidates, className: "text-right" },
          { header: "Catatan", cell: (r) => (r.note_mode === "required" ? `Wajib, min. ${r.min_length} karakter` : NOTE_LABEL[r.note_mode]) },
          { header: "Yang boleh memindahkan", cell: (r) => (r.actors.length ? r.actors.map((a) => a.name).join(", ") : "Pemegang izin Mengelola rekrutmen") },
          { header: "Status", cell: (r) => (r.is_active ? "Aktif" : "Nonaktif") },
          {
            header: "Urutkan",
            cell: (r) => canEdit && working.some((w) => w.stage === r.stage) ? (
              <div className="flex gap-1" onClick={(e) => e.stopPropagation()}>
                <Button variant="outline" size="icon" aria-label={`Naikkan ${r.name}`} disabled={working[0]?.stage === r.stage} onClick={() => swap(r.stage, -1)} className="size-8 bg-card"><ArrowUp className="size-4" /></Button>
                <Button variant="outline" size="icon" aria-label={`Turunkan ${r.name}`} disabled={working[working.length - 1]?.stage === r.stage} onClick={() => swap(r.stage, 1)} className="size-8 bg-card"><ArrowDown className="size-4" /></Button>
              </div>
            ) : null,
          },
        ]}
      />
    </div>
  );
}

function Criteria() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.recruitmentManage);
  const [rows] = useList<Criterion>("/api/admin/recruitment/criteria");
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">Kriteria yang dinilai pewawancara pada setiap interview. Kriteria nonaktif tidak muncul di penilaian baru, nilai lama tetap terbaca.</p>
        {canManage && <Button asChild size="sm" className="h-9 shrink-0 gap-1.5"><Link href="/admin/recruitment/interviews/criteria/new"><Plus className="size-4" /> Kriteria baru</Link></Button>}
      </div>
      <RecordTable<Criterion>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada kriteria."
        onRowClick={canManage ? (r) => router.push(`/admin/recruitment/interviews/criteria/${r.id}?name=${encodeURIComponent(r.name)}&position=${r.position}&active=${r.is_active}`) : undefined}
        columns={[
          { header: "Kriteria", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> },
          { header: "Urutan", cell: (r) => r.position, className: "text-right" },
          { header: "Status", cell: (r) => (r.is_active === "true" ? "Aktif" : "Nonaktif") },
        ]}
      />
    </div>
  );
}

function Shortcuts() {
  const items = [
    { href: "/admin/templates/offer_letter", title: "Surat penawaran kerja", text: "Isi surat, kop surat, penandatangan, dan riwayat versi." },
    { href: "/admin/custom-fields?entity=candidate", title: "Field tambahan kandidat", text: "Data kandidat khas perusahaan." },
    { href: "/admin/custom-fields?entity=requisition", title: "Field tambahan requisition", text: "Informasi tambahan pada permintaan posisi." },
    { href: "/admin/custom-fields?entity=posting", title: "Field tambahan lowongan", text: "Informasi tambahan pada lowongan." },
  ];
  return (
    <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
      {items.map((i) => (
        <Link key={i.href} href={i.href} className="rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <Card className="h-full hover:border-border transition-colors"><CardContent className="p-5"><p className="text-sm font-medium text-foreground">{i.title}</p><p className="mt-1 text-sm text-muted-foreground">{i.text}</p></CardContent></Card>
        </Link>
      ))}
    </div>
  );
}

function Content() {
  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Pengaturan Rekrutmen</h2>
      <UrlTabs values={["workflows", "stages", "criteria", "documents"]}>
        <TabsList>
          <TabsTrigger value="workflows">Alur persetujuan</TabsTrigger>
          <TabsTrigger value="stages">Tahapan pipeline</TabsTrigger>
          <TabsTrigger value="criteria">Kriteria interview</TabsTrigger>
          <TabsTrigger value="documents">Surat dan field</TabsTrigger>
        </TabsList>
        <TabsContent value="workflows" className="mt-4"><Workflows /></TabsContent>
        <TabsContent value="stages" className="mt-4"><Stages /></TabsContent>
        <TabsContent value="criteria" className="mt-4"><Criteria /></TabsContent>
        <TabsContent value="documents" className="mt-4"><Shortcuts /></TabsContent>
      </UrlTabs>
    </div>
  );
}

export default function RecruitmentSettingsPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
