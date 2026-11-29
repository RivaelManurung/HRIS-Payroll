"use client";

import { useParams } from "next/navigation";
import { OrgDetail } from "@/components/app/org-detail";

export default function DepartmentDetailPage() {
  const { id } = useParams<{ id: string }>();
  return <OrgDetail kind="department" id={id} />;
}
