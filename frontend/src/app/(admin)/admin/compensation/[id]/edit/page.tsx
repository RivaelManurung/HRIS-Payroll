"use client";

import { useParams } from "next/navigation";
import { ComponentForm } from "@/components/app/forms/component-form";

export default function EditComponentPage() {
  const { id } = useParams<{ id: string }>();
  return <ComponentForm id={id} />;
}
