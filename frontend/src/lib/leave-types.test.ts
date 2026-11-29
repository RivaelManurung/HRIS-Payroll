import { describe, expect, it } from "vitest";
import { toLeaveBody } from "./leave-types";

const base = { code: "ANNUAL", name: "Cuti", max_consecutive_days: 5, gender: "all", is_paid: "true", requires_attachment: "false", half_day_allowed: "false", is_active: "true" };

describe("toLeaveBody balance policy", () => {
  it("sends the negative limit only when negative balances are allowed", () => {
    expect(toLeaveBody({ ...base, balance_mode: "accrual", allow_negative: "true", max_negative: 3 })).toMatchObject({ allow_negative: true, max_negative: 3, balance_mode: "accrual" });
    expect(toLeaveBody({ ...base, balance_mode: "accrual", allow_negative: "false", max_negative: 3 })).toMatchObject({ allow_negative: false, max_negative: 0 });
  });

  it("never combines an unlimited type with a negative allowance", () => {
    expect(toLeaveBody({ ...base, balance_mode: "unlimited", allow_negative: "true", max_negative: 3 })).toMatchObject({ balance_mode: "unlimited", allow_negative: false, max_negative: 0 });
  });

  it("falls back to accrual when the mode is missing", () => {
    expect(toLeaveBody(base)).toMatchObject({ balance_mode: "accrual", allow_negative: false, max_negative: 0 });
  });
});
