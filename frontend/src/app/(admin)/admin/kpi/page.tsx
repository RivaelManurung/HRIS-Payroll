"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { CYCLE_STATUS, PERIOD_TYPE } from "@/lib/kpi-meta";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { UrlTabs } from "@/components/app/url-tabs";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface Cycle { id: string; name: string; period_type: string; year: number; status: string }
interface Template { id: string; name: string; items: Array<{ indicator: string; weight: number }> }

export default function KpiPage() {
  const router = useRouter();
  const manage = can(getAuthUser(), P.kpiManage);
  const [cycles] = useList<Cycle>("/api/admin/kpi/cycles");
  const [templates] = useList<Template>("/api/admin/kpi/templates");

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Manajemen KPI</h2>
        <div className="flex gap-2">
          <Button asChild variant="outline" size="sm" className="h-9 bg-card"><Link href="/admin/kpi/settings">Skala nilai dan hukuman</Link></Button>
          {manage && <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/kpi/cycles/new"><Plus className="size-4" /> Siklus baru</Link></Button>}
        </div>
      </div>
      <UrlTabs values={["cycles", "templates"]}>
        <TabsList>
          <TabsTrigger value="cycles">Siklus penilaian</TabsTrigger>
          <TabsTrigger value="templates">Templat indikator</TabsTrigger>
        </TabsList>
        <TabsContent value="cycles" className="mt-4">
          <RecordTable<Cycle>
            rows={cycles}
            rowKey={(r) => r.id}
            empty="Belum ada siklus penilaian."
            onRowClick={(r) => router.push(`/admin/kpi/cycles/${r.id}`)}
            columns={[
              { header: "Siklus", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> },
              { header: "Periode", cell: (r) => PERIOD_TYPE[r.period_type] ?? r.period_type },
              { header: "Tahun", cell: (r) => r.year },
              { header: "Tahap", cell: (r) => <Badge variant="outline" className="text-sm font-medium">{CYCLE_STATUS[r.status] ?? r.status}</Badge> },
            ]}
          />
        </TabsContent>
        <TabsContent value="templates" className="mt-4 space-y-3">
          {manage && <div className="flex justify-end"><Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/kpi/templates/new"><Plus className="size-4" /> Templat baru</Link></Button></div>}
          <RecordTable<Template>
            rows={templates}
            rowKey={(r) => r.id}
            empty="Belum ada templat. Buat templat indikator lebih dulu."
            columns={[
              { header: "Templat", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> },
              { header: "Indikator", cell: (r) => r.items.map((i) => `${i.indicator} (${i.weight}%)`).join(", ") },
            ]}
          />
        </TabsContent>
      </UrlTabs>
    </div>
  );
}
