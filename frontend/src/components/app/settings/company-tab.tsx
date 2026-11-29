"use client";

import { useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch, getAuthUser } from "@/lib/api";
import { can, P } from "@/lib/roles";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

const TIMEZONES = [
  { value: "Asia/Jakarta", label: "WIB (Asia/Jakarta)" },
  { value: "Asia/Makassar", label: "WITA (Asia/Makassar)" },
  { value: "Asia/Jayapura", label: "WIT (Asia/Jayapura)" },
];

interface CompanyData {
  id: string;
  code: string;
  name: string;
  legal_name?: string;
  address?: string;
  city?: string;
  phone?: string;
  email?: string;
  npwp?: string;
  website?: string;
  timezone?: string;
}

export function CompanyTab() {
  const canManage = can(getAuthUser(), P.settingsManage);
  const [data, setData] = useState<CompanyData | null>(null);
  const [form, setForm] = useState<Record<string, string>>({
    name: "",
    legal_name: "",
    address: "",
    city: "",
    phone: "",
    email: "",
    npwp: "",
    website: "",
    timezone: "Asia/Jakarta",
  });
  const [saving, setSaving] = useState(false);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    loadCompany();
  }, []);

  const loadCompany = async () => {
    setLoading(true);
    try {
      const res = await apiFetch<CompanyData>("/api/admin/company");
      setData(res);
      setForm({
        name: res.name || "",
        legal_name: res.legal_name || "",
        address: res.address || "",
        city: res.city || "",
        phone: res.phone || "",
        email: res.email || "",
        npwp: res.npwp || "",
        website: res.website || "",
        timezone: res.timezone || "Asia/Jakarta",
      });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal memuat data perusahaan");
    } finally {
      setLoading(false);
    }
  };

  const handleChange = (key: string, value: string) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!canManage) return;

    setSaving(true);
    try {
      await apiFetch("/api/admin/company", {
        method: "PUT",
        body: JSON.stringify(form),
      });
      toast.success("Profil perusahaan berhasil disimpan.");
      await loadCompany();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Gagal menyimpan profil perusahaan");
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="rounded-xl border border-border bg-card p-8 text-center text-sm text-muted-foreground">
        Memuat data profil perusahaan...
      </div>
    );
  }

  return (
    <form onSubmit={handleSave} className="space-y-4">
      <Card className="rounded-xl border-border">
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <CardTitle className="text-base font-semibold text-foreground">Profil Perusahaan</CardTitle>
              <CardDescription className="text-xs text-muted-foreground mt-0.5">
                Nama, alamat, kontak, dan NPWP yang dipakai pada surat dan dokumen resmi.
              </CardDescription>
            </div>
            {data?.code && (
              <span className="rounded-md bg-muted px-2.5 py-1 text-xs font-mono font-medium text-muted-foreground">
                Kode: {data.code}
              </span>
            )}
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div className="space-y-1.5">
              <Label htmlFor="c-name" className="text-xs font-medium text-foreground">
                Nama perusahaan <span className="text-destructive">*</span>
              </Label>
              <Input
                id="c-name"
                value={form.name}
                disabled={!canManage}
                onChange={(e) => handleChange("name", e.target.value)}
                placeholder="Contoh: PT Nusantara Digital Solusi"
                className="bg-card"
                required
              />
              <p className="text-[11px] text-muted-foreground">Tampil di sidebar, surat, dan slip gaji.</p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="c-legal" className="text-xs font-medium text-foreground">
                Nama badan hukum
              </Label>
              <Input
                id="c-legal"
                value={form.legal_name}
                disabled={!canManage}
                onChange={(e) => handleChange("legal_name", e.target.value)}
                placeholder="Contoh: PT NUSANTARA DIGITAL SOLUSI TBK"
                className="bg-card"
              />
              <p className="text-[11px] text-muted-foreground">Nama lengkap sesuai akta pendirian.</p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="c-npwp" className="text-xs font-medium text-foreground">
                NPWP perusahaan
              </Label>
              <Input
                id="c-npwp"
                value={form.npwp}
                disabled={!canManage}
                onChange={(e) => handleChange("npwp", e.target.value)}
                placeholder="15 atau 16 digit"
                className="bg-card font-mono"
              />
              <p className="text-[11px] text-muted-foreground">Dipakai pada bukti potong dan SPT Masa.</p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="c-tz" className="text-xs font-medium text-foreground">
                Zona waktu
              </Label>
              <Select value={form.timezone} disabled={!canManage} onValueChange={(v) => handleChange("timezone", v)}>
                <SelectTrigger id="c-tz" className="bg-card"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {TIMEZONES.map((z) => <SelectItem key={z.value} value={z.value}>{z.label}</SelectItem>)}
                </SelectContent>
              </Select>
              <p className="text-[11px] text-muted-foreground">Menentukan tanggal kerja, jam absen, dan hari kerja payroll. Perubahan berlaku untuk absen berikutnya.</p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="c-city" className="text-xs font-medium text-foreground">
                Kota domisili
              </Label>
              <Input
                id="c-city"
                value={form.city}
                disabled={!canManage}
                onChange={(e) => handleChange("city", e.target.value)}
                placeholder="Contoh: Jakarta Selatan"
                className="bg-card"
              />
              <p className="text-[11px] text-muted-foreground">Dicetak pada penanggalan surat resmi.</p>
            </div>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="c-addr" className="text-xs font-medium text-foreground">
              Alamat kantor pusat
            </Label>
            <Textarea
              id="c-addr"
              rows={3}
              value={form.address}
              disabled={!canManage}
              onChange={(e) => handleChange("address", e.target.value)}
              placeholder="Alamat kantor lengkap..."
              className="bg-card text-xs leading-relaxed"
            />
            <p className="text-[11px] text-muted-foreground">Dicetak di bawah nama perusahaan pada surat tanpa kop gambar.</p>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4 pt-1">
            <div className="space-y-1.5">
              <Label htmlFor="c-phone" className="text-xs font-medium text-foreground">
                Telepon
              </Label>
              <Input
                id="c-phone"
                value={form.phone}
                disabled={!canManage}
                onChange={(e) => handleChange("phone", e.target.value)}
                placeholder="021-..."
                className="bg-card"
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="c-email" className="text-xs font-medium text-foreground">
                Email
              </Label>
              <Input
                id="c-email"
                type="email"
                value={form.email}
                disabled={!canManage}
                onChange={(e) => handleChange("email", e.target.value)}
                placeholder="hr@..."
                className="bg-card"
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="c-web" className="text-xs font-medium text-foreground">
                Situs web
              </Label>
              <Input
                id="c-web"
                value={form.website}
                disabled={!canManage}
                onChange={(e) => handleChange("website", e.target.value)}
                placeholder="https://..."
                className="bg-card"
              />
            </div>
          </div>

          {canManage && (
            <div className="flex justify-end pt-3 border-t border-border">
              <Button
                type="submit"
                disabled={saving}
                className="h-9"
              >
                {saving ? "Menyimpan..." : "Simpan Profil"}
              </Button>
            </div>
          )}
        </CardContent>
      </Card>
    </form>
  );
}
