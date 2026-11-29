"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import type { LoanProduct } from "@/lib/loan-types";
import { LoanProductForm } from "@/components/app/forms/loan-product-form";

export default function EditLoanProductPage() {
  const { id } = useParams<{ id: string }>();
  const [product, setProduct] = useState<LoanProduct | null>(null);
  const [missing, setMissing] = useState(false);

  useEffect(() => {
    apiFetch<LoanProduct[]>("/api/admin/loan-products")
      .then((list) => {
        const found = (list || []).find((p) => p.id === id);
        if (found) setProduct(found);
        else setMissing(true);
      })
      .catch(() => setMissing(true));
  }, [id]);

  if (missing) return <p className="text-sm text-muted-foreground">Jenis pinjaman tidak ditemukan.</p>;
  if (!product) return <p className="text-sm text-muted-foreground">Memuat...</p>;
  return <LoanProductForm product={product} />;
}
