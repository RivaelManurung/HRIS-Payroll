"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { formatRupiahCompact } from "@/lib/formatters";
import { can, P } from "@/lib/roles";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

interface Department {
  id: string;
  code: string;
  name: string;
  parent_name: string;
  head_name: string;
  is_active: boolean;
  headcount: number;
  base_salary_total: number | null;
}

interface Office {
  id: string;
  code: string;
  name: string;
  city: string;
  is_active: boolean;
  headcount: number;
}

function ActiveBadge({ active }: { active: boolean }) {
  return (
    <Badge variant="outline" className={`text-sm font-medium ${active ? "bg-success/10 text-success border-success/30" : "bg-muted/50 text-muted-foreground"}`}>
      {active ? "Aktif" : "Nonaktif"}
    </Badge>
  );
}

function OrganizationContent() {
  const router = useRouter();
  const tab = useSearchParams().get("tab") === "offices" ? "offices" : "departments";
  const canManage = can(getAuthUser(), P.organizationManage);
  const [departments, setDepartments] = useState<Department[]>([]);
  const [offices, setOffices] = useState<Office[]>([]);

  useEffect(() => {
    apiFetch<Department[]>("/api/admin/departments").then((l) => setDepartments(l || [])).catch((e) => toast.error(e instanceof Error ? e.message : "Gagal memuat departemen"));
    apiFetch<Office[]>("/api/admin/offices").then((l) => setOffices(l || [])).catch(() => undefined);
  }, []);

  const showCost = departments.some((d) => d.base_salary_total !== null);

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">Organisasi</h2>

      <Tabs value={tab} onValueChange={(v) => router.replace(v === "offices" ? "/admin/organization?tab=offices" : "/admin/organization")}>
        <div className="flex items-center justify-between">
          <TabsList>
            <TabsTrigger value="departments">Departemen ({departments.length})</TabsTrigger>
            <TabsTrigger value="offices">Kantor ({offices.length})</TabsTrigger>
          </TabsList>
          {canManage && (
            <Button asChild size="sm" className="h-9 gap-1.5 text-sm">
              <Link href={tab === "offices" ? "/admin/organization/offices/new" : "/admin/organization/departments/new"}>
                <Plus className="size-4" /> {tab === "offices" ? "Tambah kantor" : "Tambah departemen"}
              </Link>
            </Button>
          )}
        </div>

        <TabsContent value="departments" className="mt-4">
          <div className="rounded-xl border border-border bg-card overflow-hidden">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>Departemen</TableHead>
                  <TableHead>Induk</TableHead>
                  <TableHead>Kepala</TableHead>
                  <TableHead className="text-right">Karyawan aktif</TableHead>
                  {showCost && <TableHead className="text-right">Gaji pokok per bulan</TableHead>}
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {departments.map((d) => (
                  <TableRow key={d.id} tabIndex={0} className="cursor-pointer"
                    onClick={() => router.push(`/admin/organization/departments/${d.id}`)}>
                    <TableCell>
                      <p className="text-sm font-medium text-foreground">{d.name}</p>
                      {d.code && <p className="text-sm text-muted-foreground">{d.code}</p>}
                    </TableCell>
                    <TableCell className="text-sm text-muted-foreground">{d.parent_name || "-"}</TableCell>
                    <TableCell className="text-sm text-muted-foreground">{d.head_name || "-"}</TableCell>
                    <TableCell className="text-right text-sm text-foreground">{d.headcount}</TableCell>
                    {showCost && <TableCell className="text-right text-sm text-foreground">{formatRupiahCompact(d.base_salary_total)}</TableCell>}
                    <TableCell><ActiveBadge active={d.is_active} /></TableCell>
                  </TableRow>
                ))}
                {departments.length === 0 && (
                  <TableRow className="hover:bg-transparent"><TableCell colSpan={6} className="py-12 text-center text-sm text-muted-foreground">Belum ada departemen.</TableCell></TableRow>
                )}
              </TableBody>
            </Table>
          </div>
        </TabsContent>

        <TabsContent value="offices" className="mt-4">
          <div className="rounded-xl border border-border bg-card overflow-hidden">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>Kantor</TableHead>
                  <TableHead>Kota</TableHead>
                  <TableHead className="text-right">Karyawan aktif</TableHead>
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {offices.map((o) => (
                  <TableRow key={o.id} tabIndex={0} className="cursor-pointer"
                    onClick={() => router.push(`/admin/organization/offices/${o.id}`)}>
                    <TableCell>
                      <p className="text-sm font-medium text-foreground">{o.name}</p>
                      {o.code && <p className="text-sm text-muted-foreground">{o.code}</p>}
                    </TableCell>
                    <TableCell className="text-sm text-muted-foreground">{o.city || "-"}</TableCell>
                    <TableCell className="text-right text-sm text-foreground">{o.headcount}</TableCell>
                    <TableCell><ActiveBadge active={o.is_active} /></TableCell>
                  </TableRow>
                ))}
                {offices.length === 0 && (
                  <TableRow className="hover:bg-transparent"><TableCell colSpan={4} className="py-12 text-center text-sm text-muted-foreground">Belum ada kantor.</TableCell></TableRow>
                )}
              </TableBody>
            </Table>
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}

export default function OrganizationPage() {
  return (
    <Suspense fallback={null}>
      <OrganizationContent />
    </Suspense>
  );
}
