"use client";

import { useParams } from "next/navigation";
import { OfficeForm } from "@/components/app/forms/office-form";

export default function EditOfficePage() {
  const { id } = useParams<{ id: string }>();
  return <OfficeForm id={id} />;
}
