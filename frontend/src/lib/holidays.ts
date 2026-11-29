export interface Holiday {
  id: string;
  date: string;
  name: string;
  kind: string;
  is_active: boolean;
  is_shared: boolean;
}

export const HOLIDAY_KINDS = [
  { value: "national", label: "Libur nasional" },
  { value: "joint_leave", label: "Cuti bersama" },
  { value: "company", label: "Libur perusahaan" },
] as const;

export function holidayKindLabel(kind: string): string {
  return HOLIDAY_KINDS.find((k) => k.value === kind)?.label ?? kind;
}

/** The years offered in the calendar filter: one back, the current one and two ahead. */
export function holidayYears(current: number): number[] {
  return [current - 1, current, current + 1, current + 2];
}

export interface CsvPreviewRow {
  line: number;
  date: string;
  name: string;
  kind: string;
}

function splitCsvLine(text: string): string[] {
  const cells: string[] = [];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') {
        cell += '"';
        i++;
      } else if (ch === '"') quoted = false;
      else cell += ch;
    } else if (ch === '"') quoted = true;
    else if (ch === ",") {
      cells.push(cell.trim());
      cell = "";
    } else cell += ch;
  }
  cells.push(cell.trim());
  return cells;
}

/** A client-side preview only; the server validates and is the authority. */
export function parseHolidayCsvLines(text: string): CsvPreviewRow[] {
  const rows: CsvPreviewRow[] = [];
  text.split(/\r?\n/).forEach((raw, i) => {
    if (!raw.trim()) return;
    const [date = "", name = "", kind = ""] = splitCsvLine(raw);
    if (i === 0 && date.toLowerCase() === "tanggal") return;
    rows.push({ line: i + 1, date, name, kind });
  });
  return rows;
}
