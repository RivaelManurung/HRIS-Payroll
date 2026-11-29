"use client";

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { apiFetch } from "@/lib/api";

export function useList<T>(endpoint: string): [T[] | null, () => Promise<void>] {
  const [rows, setRows] = useState<T[] | null>(null);
  const load = useCallback(async () => {
    try {
      setRows((await apiFetch<T[]>(endpoint)) || []);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Gagal memuat data");
      setRows([]);
    }
  }, [endpoint]);
  useEffect(() => {
    load();
  }, [load]);
  return [rows, load];
}

export async function post(endpoint: string, body: unknown, method: "POST" | "PUT" = "POST"): Promise<boolean> {
  const { toast: t } = await import("sonner");
  try {
    const res = await apiFetch<{ message?: string }>(endpoint, { method, body: JSON.stringify(body) });
    t.success(res?.message ?? "Berhasil");
    return true;
  } catch (e) {
    t.error(e instanceof Error ? e.message : "Gagal menyimpan");
    return false;
  }
}
