"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { homeFor } from "@/lib/roles";
import { getAuthUser } from "@/lib/api";

export default function RootRedirectPage() {
  const router = useRouter();

  useEffect(() => {
    const user = getAuthUser();
    if (!user) {
      router.push("/login");
    } else {
      router.push(homeFor(user));
    }
  }, [router]);

  return (
    <div className="min-h-screen flex items-center justify-center bg-muted/50">
      <div className="animate-spin rounded-full size-8 border-2 border-warning/30 border-t-transparent" />
    </div>
  );
}
