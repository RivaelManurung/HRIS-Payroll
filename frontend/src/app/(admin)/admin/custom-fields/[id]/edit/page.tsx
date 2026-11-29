"use client";

import { Suspense } from "react";
import { useParams, useSearchParams } from "next/navigation";
import { CustomFieldForm } from "@/components/app/forms/custom-field-form";

function Content() {
  const { id } = useParams<{ id: string }>();
  return <CustomFieldForm id={id} entity={useSearchParams().get("entity") ?? "employee"} />;
}

export default function EditCustomFieldPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
