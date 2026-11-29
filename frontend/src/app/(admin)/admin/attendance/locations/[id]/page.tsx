"use client";

import { useParams } from "next/navigation";
import { WorkLocationForm } from "@/components/app/forms/work-location-form";

export default function EditWorkLocationPage() {
  const { id } = useParams<{ id: string }>();
  return <WorkLocationForm id={id} />;
}
