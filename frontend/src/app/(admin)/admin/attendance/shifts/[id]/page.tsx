"use client";

import { useParams } from "next/navigation";
import { ShiftForm } from "@/components/app/forms/shift-form";

export default function EditShiftPage() {
  const { id } = useParams<{ id: string }>();
  return <ShiftForm id={id} />;
}
