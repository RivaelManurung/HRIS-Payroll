"use client";

import { Suspense, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiah, formatTanggal } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { StatTile } from "@/components/app/dashboard/stat-tile";
import { RecordTable } from "@/components/app/record-table";
import { UrlTabs } from "@/components/app/url-tabs";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface Employee {
  employee_id: string;
  name: string;
  job_title: string;
  employment_status: string;
  manager_id: string;
  manager: string;
  join_date: string;
  department: string;
  office: string;
  base_salary: string;
}

interface Detail {
  kind: "department" | "office";
  info: Record<string, string>;
  employees: Employee[];
  positions: Array<{ job_title: string; count: string }>;
  children?: Array<{ id: string; name: string; headcount: string }>;
  openings?: Array<{ id: string; title: string; headcount: string; hired: string }>;
  show_salary: boolean;
}

const STATUS_LABEL: Record<string, string> = { permanent: "Tetap", contract: "Kontrak", probation: "Percobaan", intern: "Magang", daily: "Harian" };

interface TreeNode {
  emp: Employee;
  children: TreeNode[];
}

/** Reporting lines inside the unit: anyone whose manager is outside it (or empty) becomes a root. */
function buildTree(list: Employee[]): TreeNode[] {
  const byId = new Map(list.map((e) => [e.employee_id, { emp: e, children: [] as TreeNode[] }]));
  const roots: TreeNode[] = [];
  byId.forEach((node) => {
    const parent = node.emp.manager_id !== node.emp.employee_id ? byId.get(node.emp.manager_id) : undefined;
    if (parent) parent.children.push(node);
    else roots.push(node);
  });
  const seen = new Set<string>();
  const reachable = (n: TreeNode) => { seen.add(n.emp.employee_id); n.children.forEach(reachable); };
  roots.forEach(reachable);
  // A reporting loop leaves people unreachable from any root; list them so nobody disappears from the chart.
  byId.forEach((n) => { if (!seen.has(n.emp.employee_id)) { roots.push({ emp: n.emp, children: [] }); seen.add(n.emp.employee_id); } });
  return roots;
}

function Chart({ nodes, headId, depth = 0 }: { nodes: TreeNode[]; headId: string; depth?: number }) {
  const router = useRouter();
  if (depth > 12) return null;
  return (
    <ul className={depth === 0 ? "space-y-2" : "mt-2 ml-5 space-y-2 border-l border-border pl-4"}>
      {nodes.map((n) => (
        <li key={n.emp.employee_id}>
          <button type="button" onClick={() => router.push(`/admin/employees/${encodeURIComponent(n.emp.employee_id)}`)}
            className="flex w-full max-w-md items-center justify-between gap-3 rounded-lg border border-border bg-card px-3 py-2 text-left hover:border-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
            <span><span className="block text-sm font-medium text-foreground">{n.emp.name}</span><span className="block text-sm text-muted-foreground">{n.emp.job_title || "-"}</span></span>
            {n.emp.employee_id === headId && <Badge variant="outline" className="bg-warning/10 text-warning border-warning/30 font-medium">Kepala</Badge>}
          </button>
          {n.children.length > 0 && <Chart nodes={n.children} headId={headId} depth={depth + 1} />}
        </li>
      ))}
    </ul>
  );
}

function Content({ kind, id }: { kind: "department" | "office"; id: string }) {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.organizationManage);
  const [d, setD] = useState<Detail | null>(null);
  const [q, setQ] = useState("");
  const base = kind === "department" ? "departments" : "offices";

  useEffect(() => {
    apiFetch<Detail>(`/api/admin/organization/${kind}/${id}`).then(setD).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat unit"));
  }, [kind, id]);

  const tree = useMemo(() => (d ? buildTree(d.employees) : []), [d]);
  if (!d) return <p className="text-sm text-muted-foreground">Memuat...</p>;

  const term = q.trim().toLowerCase();
  const filtered = d.employees.filter((e) => !term || e.name.toLowerCase().includes(term) || e.job_title.toLowerCase().includes(term) || e.employee_id.toLowerCase().includes(term));
  const total = d.employees.reduce((sum, e) => sum + (Number(e.base_salary) || 0), 0);
  const permanent = d.employees.filter((e) => e.employment_status === "permanent").length;
  const openSeats = (d.openings ?? []).reduce((sum, o) => sum + Math.max(0, Number(o.headcount) - Number(o.hired)), 0);
  const headId = d.info.head_id ?? "";

  return (
    <div className="w-full space-y-4">
      <section className="rounded-xl border border-warning/30 border-l-4 border-l-warning bg-accent px-6 py-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight text-foreground">{d.info.name}</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {d.info.code || "Tanpa kode"}
              {kind === "department" ? ` · Kepala: ${d.info.head || "belum ditentukan"}${d.info.parent ? ` · Induk: ${d.info.parent}` : ""}` : ` · ${[d.info.address, d.info.city].filter(Boolean).join(", ") || "Alamat belum diisi"}`}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline" className={`font-medium ${d.info.is_active === "true" ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground border-border"}`}>{d.info.is_active === "true" ? "Aktif" : "Nonaktif"}</Badge>
            {canManage && <Button asChild variant="outline" size="sm" className="h-8 bg-card"><Link href={`/admin/organization/${base}/${id}/edit`}>Ubah</Link></Button>}
          </div>
        </div>
      </section>

      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
        <StatTile label="Karyawan aktif" value={String(d.employees.length)} accent="amber" />
        <StatTile label="Karyawan tetap" value={String(permanent)} hint={`${d.employees.length - permanent} non-tetap`} />
        <StatTile label="Jabatan" value={String(d.positions.length)} />
        {d.show_salary ? <StatTile label="Gaji pokok per bulan" value={formatRupiah(total)} /> : <StatTile label="Lowongan terbuka" value={String(openSeats)} />}
      </div>

      <UrlTabs values={["employees", "chart", "positions", "more"]}>
        <TabsList>
          <TabsTrigger value="employees">Karyawan ({d.employees.length})</TabsTrigger>
          <TabsTrigger value="chart">Struktur</TabsTrigger>
          <TabsTrigger value="positions">Jabatan</TabsTrigger>
          {kind === "department" && <TabsTrigger value="more">Sub-departemen dan lowongan</TabsTrigger>}
        </TabsList>

        <TabsContent value="employees" className="mt-4 space-y-3">
          <Input aria-label="Cari karyawan" placeholder="Cari nama, jabatan, atau ID" value={q} onChange={(e) => setQ(e.target.value)} className="h-9 w-72 bg-card" />
          <RecordTable<Employee>
            rows={filtered}
            rowKey={(r) => r.employee_id}
            empty="Tidak ada karyawan yang cocok."
            onRowClick={(r) => router.push(`/admin/employees/${encodeURIComponent(r.employee_id)}`)}
            columns={[
              { header: "Karyawan", cell: (r) => <div><p className="font-medium text-foreground">{r.name}</p><p className="text-muted-foreground">{r.employee_id}</p></div> },
              { header: "Jabatan", cell: (r) => r.job_title || "-" },
              ...(kind === "office" ? [{ header: "Departemen", cell: (r: Employee) => r.department || "-" }] : [{ header: "Kantor", cell: (r: Employee) => r.office || "-" }]),
              { header: "Atasan", cell: (r) => r.manager || "-" },
              { header: "Status", cell: (r) => STATUS_LABEL[r.employment_status] ?? r.employment_status },
              { header: "Bergabung", cell: (r) => formatTanggal(r.join_date) },
              ...(d.show_salary ? [{ header: "Gaji pokok", cell: (r: Employee) => formatRupiah(Number(r.base_salary) || 0), className: "text-right" }] : []),
            ]}
          />
        </TabsContent>

        <TabsContent value="chart" className="mt-4">
          <div className="rounded-xl border border-border bg-card p-5">
            {tree.length === 0 ? <p className="text-sm text-muted-foreground">Belum ada karyawan.</p> : <Chart nodes={tree} headId={headId} />}
            <p className="mt-4 text-sm text-muted-foreground">Garis pelaporan mengikuti atasan langsung. Karyawan yang atasannya berada di unit lain tampil sebagai puncak bagan.</p>
          </div>
        </TabsContent>

        <TabsContent value="positions" className="mt-4">
          <RecordTable<{ job_title: string; count: string }>
            rows={d.positions}
            rowKey={(r) => r.job_title}
            empty="Belum ada jabatan."
            columns={[
              { header: "Jabatan", cell: (r) => <span className="font-medium text-foreground">{r.job_title}</span> },
              { header: "Jumlah karyawan", cell: (r) => r.count, className: "text-right" },
              { header: "Proporsi", cell: (r) => {
                const pct = d.employees.length ? Math.round((Number(r.count) / d.employees.length) * 100) : 0;
                return <div className="flex items-center gap-2"><div className="h-2 w-40 rounded-full bg-muted"><div className="h-2 rounded-full bg-warning" style={{ width: `${pct}%` }} /></div><span>{pct}%</span></div>;
              } },
            ]}
          />
        </TabsContent>

        {kind === "department" && (
          <TabsContent value="more" className="mt-4 space-y-4">
            <RecordTable<{ id: string; name: string; headcount: string }>
              rows={d.children ?? []}
              rowKey={(r) => r.id}
              empty="Tidak ada sub-departemen."
              onRowClick={(r) => router.push(`/admin/organization/departments/${r.id}`)}
              columns={[{ header: "Sub-departemen", cell: (r) => <span className="font-medium text-foreground">{r.name}</span> }, { header: "Karyawan aktif", cell: (r) => r.headcount, className: "text-right" }]}
            />
            {d.openings && (
              <RecordTable<{ id: string; title: string; headcount: string; hired: string }>
                rows={d.openings}
                rowKey={(r) => r.id}
                empty="Tidak ada lowongan terbuka untuk departemen ini."
                columns={[{ header: "Posisi yang dibuka", cell: (r) => <span className="font-medium text-foreground">{r.title}</span> }, { header: "Terisi", cell: (r) => `${r.hired} / ${r.headcount}`, className: "text-right" }]}
              />
            )}
          </TabsContent>
        )}
      </UrlTabs>
    </div>
  );
}

export function OrgDetail({ kind, id }: { kind: "department" | "office"; id: string }) {
  return (
    <Suspense fallback={null}>
      <Content kind={kind} id={id} />
    </Suspense>
  );
}
