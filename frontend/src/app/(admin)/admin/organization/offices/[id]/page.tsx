"use client";

import { useParams } from "next/navigation";
import { OrgDetail } from "@/components/app/org-detail";

export default function OfficeDetailPage() {
  const { id } = useParams<{ id: string }>();
  return <OrgDetail kind="office" id={id} />;
}
