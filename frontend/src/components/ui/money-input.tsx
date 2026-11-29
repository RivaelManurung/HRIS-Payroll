"use client";

import * as React from "react";
import { Input } from "@/components/ui/input";

const MAX_AMOUNT = 999_999_999_999;

interface MoneyInputProps extends Omit<React.ComponentProps<"input">, "value" | "onChange" | "type"> {
  value: number | null;
  onValueChange: (value: number | null) => void;
  max?: number;
}

// Shows thousand separators while typing. Only digits are accepted, so a decimal comma can never enter.
export const MoneyInput = React.forwardRef<HTMLInputElement, MoneyInputProps>(
  ({ value, onValueChange, max = MAX_AMOUNT, className, ...props }, ref) => {
    const display = value === null ? "" : value.toLocaleString("id-ID");

    const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
      const digits = e.target.value.replace(/\D/g, "");
      if (digits === "") {
        onValueChange(null);
        return;
      }
      const n = Number(digits);
      if (Number.isSafeInteger(n) && n <= max) onValueChange(n);
    };

    return <Input ref={ref} inputMode="numeric" autoComplete="off" value={display} onChange={handleChange} className={className} {...props} />;
  },
);
MoneyInput.displayName = "MoneyInput";
