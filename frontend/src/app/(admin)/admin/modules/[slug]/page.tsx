"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Button } from "@/components/ui/button";
import { MODULES } from "@/lib/modules";

export default function ModulePage() {
  const { slug } = useParams<{ slug: string }>();
  const info = MODULES[slug];

  if (!info) {
    return (
      <div className="space-y-4">
        <h2 className="text-xl font-semibold tracking-tight text-foreground">Halaman tidak ditemukan</h2>
        <Button asChild variant="outline" size="sm" className="bg-card"><Link href="/admin">Kembali ke dashboard</Link></Button>
      </div>
    );
  }

  return (
    <div className="w-full space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-foreground">{info.title}</h2>
      <div className="rounded-xl border border-dashed border-border bg-card px-6 py-10">
        <p className="text-sm font-medium text-foreground">Modul ini belum tersedia.</p>
        <p className="mt-1 text-sm text-muted-foreground">Data dan alurnya belum dibangun, jadi tidak ada angka yang ditampilkan di sini.</p>
        <p className="mt-6 text-sm font-medium uppercase tracking-wider text-muted-foreground">Rencana cakupan</p>
        <ul className="mt-2 space-y-1.5">
          {info.scope.map((s) => (
            <li key={s} className="flex items-start gap-2 text-sm text-foreground">
              <span className="mt-2 size-1.5 shrink-0 rounded-full bg-warning" /> {s}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
