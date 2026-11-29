"use client";

import { useParams } from "next/navigation";
import { DepartmentForm } from "@/components/app/forms/department-form";

export default function EditDepartmentPage() {
  const { id } = useParams<{ id: string }>();
  return <DepartmentForm id={id} />;
}
