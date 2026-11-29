"use client";

import { useEffect } from "react";
import { installToastGuard } from "@/lib/toast-guard";

export function ToastGuard() {
  useEffect(() => {
    installToastGuard();
  }, []);
  return null;
}
