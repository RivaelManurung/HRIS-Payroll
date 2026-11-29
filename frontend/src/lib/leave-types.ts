export const GENDER_LABEL: Record<string, string> = { all: "Semua", male: "Laki-laki", female: "Perempuan" };
export const YES_NO = [{ value: "true", label: "Ya" }, { value: "false", label: "Tidak" }];
export const GENDER_OPTIONS = Object.entries(GENDER_LABEL).map(([value, label]) => ({ value, label }));

export const toLeaveBody = (v: Record<string, string | number | null>): Record<string, unknown> => ({
  code: v.code,
  name: v.name,
  max_consecutive_days: Number(v.max_consecutive_days) || 0,
  gender: v.gender,
  is_paid: v.is_paid === "true",
  requires_attachment: v.requires_attachment === "true",
  half_day_allowed: v.half_day_allowed === "true",
  is_active: v.is_active !== "false",
});
