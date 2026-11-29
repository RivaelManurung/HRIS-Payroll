"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { CustomFieldForm } from "@/components/app/forms/custom-field-form";

function Content() {
  return <CustomFieldForm entity={useSearchParams().get("entity") ?? "employee"} />;
}

export default function NewCustomFieldPage() {
  return (
    <Suspense fallback={null}>
      <Content />
    </Suspense>
  );
}
