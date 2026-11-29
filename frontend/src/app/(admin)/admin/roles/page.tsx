"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Lock, Plus } from "lucide-react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, allNavSections, navFor, setDisabledMenus } from "@/lib/roles";
import { groupPermissionsByMenu, type PermissionDef } from "@/lib/rbac-menus";
import { RolePermissions } from "@/components/app/role-permissions";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

interface Role {
  id: string;
  name: string;
  is_system: boolean;
  permissions: string[];
  user_count: number;
}

interface RolesResponse {
  roles: Role[];
  catalog: PermissionDef[];
}

const PROTECTED = new Set(["/admin", "/portal", "/admin/pengaturan", "/admin/roles"]);

function labelOf(catalog: PermissionDef[], key: string): string {
  return catalog.find((p) => p.key === key)?.label ?? key;
}

export default function RolesPage() {
  const me = getAuthUser();
  const router = useRouter();
  const [data, setData] = useState<RolesResponse | null>(null);
  const [activeId, setActiveId] = useState("");
  const [draft, setDraft] = useState<Set<string> | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [disabled, setDisabled] = useState<string[]>([]);
  const [menusDraft, setMenusDraft] = useState<string[] | null>(null);

  const load = useCallback(async () => {
    try {
      const [res, menus] = await Promise.all([apiFetch<RolesResponse>("/api/admin/roles"), apiFetch<{ disabled: string[] }>("/api/menus")]);
      setData(res);
      setDisabled(menus.disabled ?? []);
      setDraft(null);
      setMenusDraft(null);
      setActiveId((cur) => (res.roles.some((r) => r.id === cur) ? cur : res.roles[0]?.id ?? ""));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat peran");
    }
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  const map = useMemo(() => groupPermissionsByMenu(data?.catalog ?? []), [data]);
  const role = data?.roles.find((r) => r.id === activeId);
  const selected = useMemo(() => draft ?? new Set(role?.permissions ?? []), [draft, role]);
  const lockReason = !role ? null : role.is_system ? "Peran bawaan sistem tidak dapat diubah." : role.name === me?.role ? "Ini peran Anda sendiri; minta administrator lain mengubahnya." : null;
  const isDisabled = (key: string) => Boolean(lockReason) || !can(me, key);

  const selectedList = Array.from(selected);
  const added = selectedList.filter((k) => !role?.permissions.includes(k));
  const removed = (role?.permissions ?? []).filter((k) => !selected.has(k));
  const dirty = added.length + removed.length > 0;

  const effectiveDisabled = menusDraft ?? disabled;
  const visibleMenus = useMemo(() => {
    setDisabledMenus(effectiveDisabled);
    const sections = navFor({ permissions: Array.from(selected) });
    setDisabledMenus(disabled);
    return sections;
  }, [selected, effectiveDisabled, disabled]);

  const run = async (fn: () => Promise<unknown>, ok: string) => {
    setBusy(true);
    try {
      await fn();
      toast.success(ok);
      await load();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyimpan");
    } finally {
      setBusy(false);
      setConfirm(false);
      setRemoving(false);
    }
  };

  const savePermissions = () => run(() => apiFetch(`/api/admin/roles/${role!.id}/permissions`, { method: "PUT", body: JSON.stringify({ permissions: Array.from(selected) }) }), `Hak akses ${role!.name} disimpan`);
  const saveMenus = () => run(() => apiFetch("/api/admin/menus", { method: "PUT", body: JSON.stringify({ disabled: menusDraft }) }), "Pengaturan menu disimpan");
  const deleteRole = () => run(() => apiFetch(`/api/admin/roles/${role!.id}`, { method: "DELETE" }), "Peran dihapus");

  const toggleMenu = (href: string) => {
    const cur = new Set(effectiveDisabled);
    if (cur.has(href)) cur.delete(href);
    else cur.add(href);
    setMenusDraft(Array.from(cur));
  };

  return (
    <div className="w-full space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Peran & Hak Akses</h2>
        <Button asChild size="sm" className="h-9 gap-1.5"><Link href="/admin/roles/new"><Plus className="size-4" /> Peran baru</Link></Button>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-[260px_1fr] gap-4">
        <nav aria-label="Daftar peran" className="rounded-xl border border-border bg-card p-2 space-y-1 self-start">
          {data?.roles.map((r) => (
            <button key={r.id} type="button" onClick={() => { setActiveId(r.id); setDraft(null); }} aria-current={r.id === activeId}
              className={`flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${r.id === activeId ? "bg-warning/10 text-foreground font-medium" : "text-muted-foreground hover:bg-muted/50"}`}>
              <span className="flex items-center gap-1.5">{r.is_system && <Lock className="size-3.5 text-muted-foreground" aria-label="Terkunci" />}{r.name}</span>
              <span className="text-muted-foreground">{r.user_count}</span>
            </button>
          ))}
        </nav>

        {role && (
          <div className="space-y-4 min-w-0">
            <section className="rounded-xl border border-border bg-card px-5 py-4 flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 className="text-lg font-semibold text-foreground">{role.name}</h3>
                <p className="text-sm text-muted-foreground">{role.user_count} pengguna · {role.permissions.length} izin</p>
              </div>
              {!role.is_system && (
                <div className="flex gap-2">
                  <Button asChild variant="outline" size="sm" className="bg-card"><Link href={`/admin/roles/${role.id}`}>Ubah nama</Link></Button>
                  <Button variant="outline" size="sm" disabled={role.user_count > 0 || role.name === me?.role} onClick={() => setRemoving(true)} className="bg-card text-destructive border-destructive/30 hover:bg-destructive/10">Hapus</Button>
                </div>
              )}
            </section>
            {lockReason && <p role="status" className="rounded-lg border border-border bg-muted/50 px-3.5 py-3 text-sm text-muted-foreground">{lockReason}</p>}

            <Tabs defaultValue="access">
              <TabsList>
                <TabsTrigger value="access">Hak akses per menu</TabsTrigger>
                <TabsTrigger value="preview">Menu yang terlihat</TabsTrigger>
                <TabsTrigger value="company">Menu perusahaan</TabsTrigger>
              </TabsList>
              <TabsContent value="access" className="mt-4 space-y-4">
                <RolePermissions map={map} selected={selected} isDisabled={isDisabled} onChange={setDraft} />
                {dirty && (
                  <div className="sticky bottom-0 -mx-1 flex items-center justify-between gap-3 rounded-xl border border-warning/30 bg-warning/10 px-4 py-3">
                    <p className="text-sm text-foreground">{added.length} izin ditambah, {removed.length} dicabut. Belum disimpan.</p>
                    <div className="flex gap-2">
                      <Button variant="outline" size="sm" className="bg-card" onClick={() => setDraft(null)}>Batalkan</Button>
                      <Button size="sm" onClick={() => setConfirm(true)} className="">Tinjau dan simpan</Button>
                    </div>
                  </div>
                )}
              </TabsContent>
              <TabsContent value="preview" className="mt-4">
                <div className="rounded-xl border border-border bg-card p-5 space-y-4">
                  <p className="text-sm text-muted-foreground">Menu sidebar yang dilihat pemegang peran ini dengan izin di atas, termasuk perubahan yang belum disimpan.</p>
                  {visibleMenus.map((s) => (
                    <div key={s.title}>
                      <p className="text-sm font-medium uppercase tracking-wider text-muted-foreground">{s.title}</p>
                      <div className="mt-1.5 flex flex-wrap gap-1.5">{s.items.map((i) => <Badge key={i.href} variant="outline" className="font-normal">{i.name}</Badge>)}</div>
                    </div>
                  ))}
                  {visibleMenus.length === 0 && <p className="text-sm text-muted-foreground">Peran ini tidak melihat menu apa pun.</p>}
                </div>
              </TabsContent>
              <TabsContent value="company" className="mt-4 space-y-4">
                <div className="rounded-xl border border-border bg-card p-5 space-y-4">
                  <p className="text-sm text-muted-foreground">Matikan menu yang tidak dipakai perusahaan. Berlaku untuk semua peran. Ini hanya menyembunyikan menu; hak akses tetap dijaga di server.</p>
                  {allNavSections().map((s) => (
                    <div key={s.title}>
                      <p className="text-sm font-medium uppercase tracking-wider text-muted-foreground">{s.title}</p>
                      <ul className="mt-1.5 divide-y divide-border">
                        {s.items.map((i) => {
                          const off = effectiveDisabled.includes(i.href);
                          const locked = PROTECTED.has(i.href);
                          return (
                            <li key={i.href} className="flex items-center justify-between py-2 text-sm">
                              <span className={off ? "text-muted-foreground line-through" : "text-foreground"}>{i.name}</span>
                              <Button variant="outline" size="sm" disabled={locked} onClick={() => toggleMenu(i.href)} className="h-8 bg-card">{locked ? "Selalu aktif" : off ? "Aktifkan" : "Nonaktifkan"}</Button>
                            </li>
                          );
                        })}
                      </ul>
                    </div>
                  ))}
                  {menusDraft && (
                    <div className="flex justify-end gap-2 border-t border-border pt-4">
                      <Button variant="outline" size="sm" className="bg-card" onClick={() => setMenusDraft(null)}>Batalkan</Button>
                      <Button size="sm" disabled={busy} onClick={saveMenus} className="">Simpan menu</Button>
                    </div>
                  )}
                </div>
              </TabsContent>
            </Tabs>
          </div>
        )}
      </div>

      <Dialog open={confirm} onOpenChange={setConfirm}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Simpan perubahan hak akses {role?.name}?</DialogTitle>
            <DialogDescription>Berlaku langsung untuk {role?.user_count ?? 0} pengguna pada permintaan berikutnya. Perubahan tercatat di audit.</DialogDescription>
          </DialogHeader>
          <div className="max-h-64 overflow-auto space-y-3 text-sm">
            {added.length > 0 && <div><p className="font-medium text-success">Ditambah</p><ul className="list-disc pl-5 text-foreground">{added.map((k) => <li key={k}>{labelOf(data?.catalog ?? [], k)}</li>)}</ul></div>}
            {removed.length > 0 && <div><p className="font-medium text-destructive">Dicabut</p><ul className="list-disc pl-5 text-foreground">{removed.map((k) => <li key={k}>{labelOf(data?.catalog ?? [], k)}</li>)}</ul></div>}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(false)}>Kembali</Button>
            <Button disabled={busy} onClick={savePermissions} className="">Simpan Hak Akses</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={removing} onOpenChange={setRemoving}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Hapus peran {role?.name}?</DialogTitle>
            <DialogDescription>Peran dihapus permanen beserta pengaturan izinnya. Peran yang masih dipakai pengguna tidak dapat dihapus.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRemoving(false)}>Kembali</Button>
            <Button disabled={busy} onClick={deleteRole} className="bg-destructive hover:bg-destructive/90 text-white">Hapus Peran</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
