"use client";

import { useParams } from "next/navigation";
import { HolidayForm } from "@/components/app/forms/holiday-form";

export default function EditHolidayPage() {
  const { id } = useParams<{ id: string }>();
  return <HolidayForm id={id} />;
}
