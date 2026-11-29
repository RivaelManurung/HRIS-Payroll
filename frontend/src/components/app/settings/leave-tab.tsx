"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { getAuthUser } from "@/lib/api";
import { GENDER_LABEL } from "@/lib/leave-types";
import { can, P } from "@/lib/roles";
import { useList } from "@/lib/use-list";
import { RecordTable } from "@/components/app/record-table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface LeaveTypeRow {
  id: string;
  code: string;
  name: string;
  is_paid: string;
  requires_attachment: string;
  max_consecutive_days: string;
  gender: string;
  half_day_allowed: string;
  is_active: string;
  requests: string;
}

export function LeaveTab() {
  const router = useRouter();
  const canManage = can(getAuthUser(), P.settingsManage);
  const [rows] = useList<LeaveTypeRow>("/api/admin/leave-types");

  const edit = (r: LeaveTypeRow) => {
    router.push(
      `/admin/settings/leave-types/${r.id}?${new URLSearchParams({
        code: r.code,
        name: r.name,
        max: r.max_consecutive_days,
        gender: r.gender,
        paid: r.is_paid,
        attachment: r.requires_attachment,
        half: r.half_day_allowed,
        active: r.is_active,
      })}`
    );
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-sm text-muted-foreground">
          Daftar jenis cuti, batas hari berturut-turut, dan aturan kehadiran.
        </p>
        {canManage && (
          <Button asChild size="sm" className="h-9 gap-1.5">
            <Link href="/admin/settings/leave-types/new">
              <Plus className="size-4" /> Jenis cuti baru
            </Link>
          </Button>
        )}
      </div>

      <RecordTable<LeaveTypeRow>
        rows={rows}
        rowKey={(r) => r.id}
        empty="Belum ada jenis cuti."
        onRowClick={canManage ? edit : undefined}
        columns={[
          {
            header: "Jenis cuti",
            cell: (r) => (
              <div>
                <p className="font-medium text-foreground">{r.name}</p>
                <p className="text-muted-foreground text-xs">{r.code}</p>
              </div>
            ),
          },
          {
            header: "Dibayar",
            cell: (r) => (r.is_paid === "true" ? "Ya" : "Tidak"),
          },
          {
            header: "Maksimal berturut-turut",
            cell: (r) => `${r.max_consecutive_days} hari`,
            className: "text-right",
          },
          {
            header: "Berlaku untuk",
            cell: (r) => GENDER_LABEL[r.gender] ?? r.gender,
          },
          {
            header: "Perlu lampiran",
            cell: (r) => (r.requires_attachment === "true" ? "Ya" : "Tidak"),
          },
          {
            header: "Setengah hari",
            cell: (r) => (r.half_day_allowed === "true" ? "Boleh" : "Tidak"),
          },
          {
            header: "Pengajuan",
            cell: (r) => r.requests,
            className: "text-right",
          },
          {
            header: "Status",
            cell: (r) => (
              <Badge
                variant="outline"
                className={`font-medium ${
                  r.is_active === "true"
                    ? "bg-success/10 text-success border-success/30"
                    : "bg-muted/50 text-muted-foreground border-border"
                }`}
              >
                {r.is_active === "true" ? "Aktif" : "Nonaktif"}
              </Badge>
            ),
          },
        ]}
      />
    </div>
  );
}
