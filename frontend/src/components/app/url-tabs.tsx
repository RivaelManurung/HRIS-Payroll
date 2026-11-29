"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Tabs } from "@/components/ui/tabs";

interface UrlTabsProps {
  values: readonly string[];
  children: React.ReactNode;
}

/** Tabs whose selection lives in ?tab=, so a sidebar sub-menu (or a shared link) can open a specific tab. The first value is the default. */
export function UrlTabs({ values, children }: UrlTabsProps) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const tabParam = searchParams.get("tab");
  const gParam = searchParams.get("g");

  const resolveTab = () => {
    if (tabParam && values.includes(tabParam)) return tabParam;
    if (gParam) {
      if (gParam === "data" && values.includes("company")) return "company";
      if (gParam === "payroll" && values.includes("payroll")) return "payroll";
      if (gParam === "attendance" && values.includes("leave")) return "leave";
      if (gParam === "documents" && values.includes("templates")) return "templates";
      if (gParam === "security" && values.includes("security")) return "security";
    }
    return values[0];
  };

  const tab = resolveTab();
  return (
    <Tabs value={tab} onValueChange={(v) => router.replace(v === values[0] ? pathname : `${pathname}?tab=${v}`)}>
      {children}
    </Tabs>
  );
}
