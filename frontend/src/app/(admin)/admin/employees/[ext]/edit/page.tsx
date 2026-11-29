"use client";

import { useParams } from "next/navigation";
import { EmployeeForm } from "@/components/app/forms/employee-form";

export default function EditEmployeePage() {
  const { ext } = useParams<{ ext: string }>();
  return <EmployeeForm ext={decodeURIComponent(ext)} />;
}
