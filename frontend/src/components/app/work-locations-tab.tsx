"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";
import type { AdminLocation } from "@/lib/attendance-admin";
import { friendlyMessage } from "@/lib/error-message";
import { ConfirmDialog } from "@/components/app/confirm-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";

export function WorkLocationsTab({ canManage }: { canManage: boolean }) {
  const [items, setItems] = useState<AdminLocation[] | null>(null);
  const [target, setTarget] = useState<AdminLocation | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await apiFetch<{ items: AdminLocation[] }>("/api/admin/work-locations");
      setItems(res.items ?? []);
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal memuat lokasi kerja"));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const setActive = async (l: AdminLocation, active: boolean) => {
    try {
      await apiFetch(`/api/admin/work-locations/${l.id}/${active ? "activate" : "deactivate"}`, { method: "POST" });
      toast.success(active ? "Lokasi kerja diaktifkan kembali" : "Lokasi kerja dinonaktifkan");
      setTarget(null);
      await load();
    } catch (e) {
      toast.error(friendlyMessage(e, "Gagal mengubah status lokasi"));
    }
  };

  const activeCount = items?.filter((l) => l.is_active).length ?? 0;

  return (
    <div className="space-y-4">
      {canManage && (
        <div className="flex justify-end">
          <Button asChild size="sm" className="h-9 gap-1.5 text-sm"><Link href="/admin/attendance/locations/new"><Plus className="size-4" /> Lokasi baru</Link></Button>
        </div>
      )}
      {items && activeCount === 0 && (
        <p role="status" className="rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-sm text-foreground">
          Belum ada lokasi kerja aktif, jadi area absen (geofence) tidak berlaku dan lokasi karyawan tidak dicatat. Tambahkan lokasi kantor untuk mulai memakainya; atur kebijakannya di parameter kelompok Kehadiran.
        </p>
      )}
      <div className="overflow-hidden rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Lokasi</TableHead>
              <TableHead>Koordinat</TableHead>
              <TableHead>Radius</TableHead>
              <TableHead>Karyawan</TableHead>
              <TableHead>Status</TableHead>
              {canManage && <TableHead className="text-right">Aksi</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {items?.map((l) => (
              <TableRow key={l.id}>
                <TableCell className="font-medium text-foreground">{l.name}</TableCell>
                <TableCell className="tabular-nums">{l.latitude}, {l.longitude}</TableCell>
                <TableCell className="tabular-nums">{l.radius_m} m</TableCell>
                <TableCell>{l.assigned_count === 0 ? "Semua karyawan" : `${l.assigned_count} ditugaskan`}</TableCell>
                <TableCell>
                  <Badge variant="outline" className={`text-sm font-medium ${l.is_active ? "border-success/30 bg-success/10 text-success" : "border-border bg-muted/50 text-muted-foreground"}`}>{l.is_active ? "Aktif" : "Nonaktif"}</Badge>
                </TableCell>
                {canManage && (
                  <TableCell className="text-right">
                    <div className="flex justify-end gap-2">
                      <Button asChild variant="outline" size="sm"><Link href={`/admin/attendance/locations/${l.id}`}>Ubah</Link></Button>
                      {l.is_active ? <Button variant="outline" size="sm" onClick={() => setTarget(l)}>Nonaktifkan</Button> : <Button variant="outline" size="sm" onClick={() => setActive(l, true)}>Aktifkan</Button>}
                    </div>
                  </TableCell>
                )}
              </TableRow>
            ))}
            {items && items.length === 0 && (
              <TableRow className="hover:bg-transparent"><TableCell colSpan={canManage ? 6 : 5} className="py-12 text-center text-sm text-muted-foreground">Belum ada lokasi kerja.</TableCell></TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      <ConfirmDialog
        open={target !== null}
        onOpenChange={(o) => !o && setTarget(null)}
        title="Nonaktifkan lokasi kerja?"
        description={target ? `${target.name} tidak lagi dipakai untuk memeriksa area absen. Bila ini lokasi aktif terakhir, area absen tidak berlaku lagi untuk semua karyawan. Riwayat absen tidak berubah dan lokasi bisa diaktifkan kembali.` : ""}
        confirmLabel="Nonaktifkan"
        destructive
        onConfirm={() => (target ? setActive(target, false) : undefined)}
      />
    </div>
  );
}
