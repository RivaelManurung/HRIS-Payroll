export interface FieldDef {
  id: string;
  key: string;
  label: string;
  field_type: "text" | "number" | "date" | "select" | "boolean";
  options: string[];
  is_required: boolean;
  is_sensitive: boolean;
  section: string;
  position: number;
  is_active: boolean;
}

export type FieldKind = "text" | "textarea" | "date" | "select";

export interface StandardField {
  key: string;
  label: string;
  kind: FieldKind;
  options?: Array<[value: string, label: string]>;
  sensitive?: boolean;
}

export interface StandardSection {
  title: string;
  fields: StandardField[];
}

const GENDER: Array<[string, string]> = [["male", "Laki-laki"], ["female", "Perempuan"]];
const RELIGION: Array<[string, string]> = [["islam", "Islam"], ["kristen", "Kristen"], ["katolik", "Katolik"], ["hindu", "Hindu"], ["buddha", "Buddha"], ["konghucu", "Konghucu"], ["lainnya", "Lainnya"]];
const MARITAL: Array<[string, string]> = [["single", "Belum menikah"], ["married", "Menikah"], ["divorced", "Cerai"], ["widowed", "Janda atau duda"]];
const EDUCATION: Array<[string, string]> = [["sd", "SD"], ["smp", "SMP"], ["sma", "SMA/SMK"], ["d3", "D3"], ["s1", "S1"], ["s2", "S2"], ["s3", "S3"]];

export const STANDARD_SECTIONS: StandardSection[] = [
  {
    title: "Data pribadi",
    fields: [
      { key: "nickname", label: "Nama panggilan", kind: "text" },
      { key: "gender", label: "Jenis kelamin", kind: "select", options: GENDER },
      { key: "birth_place", label: "Tempat lahir", kind: "text" },
      { key: "birth_date", label: "Tanggal lahir", kind: "date" },
      { key: "religion", label: "Agama", kind: "select", options: RELIGION },
      { key: "marital_status", label: "Status pernikahan", kind: "select", options: MARITAL },
      { key: "nationality", label: "Kewarganegaraan", kind: "text" },
      { key: "nik", label: "NIK", kind: "text", sensitive: true },
      { key: "kk_number", label: "Nomor KK", kind: "text", sensitive: true },
    ],
  },
  {
    title: "Kontak",
    fields: [
      { key: "personal_email", label: "Email pribadi", kind: "text" },
      { key: "phone", label: "Nomor telepon", kind: "text" },
    ],
  },
  {
    title: "Alamat",
    fields: [
      { key: "address", label: "Alamat sesuai KTP", kind: "textarea" },
      { key: "domicile_address", label: "Alamat domisili", kind: "textarea" },
      { key: "city", label: "Kota", kind: "text" },
      { key: "province", label: "Provinsi", kind: "text" },
      { key: "postal_code", label: "Kode pos", kind: "text" },
    ],
  },
  {
    title: "Kontak darurat",
    fields: [
      { key: "emergency_name", label: "Nama", kind: "text" },
      { key: "emergency_relation", label: "Hubungan", kind: "text" },
      { key: "emergency_phone", label: "Nomor telepon", kind: "text" },
    ],
  },
  {
    title: "Pendidikan",
    fields: [
      { key: "education_level", label: "Jenjang terakhir", kind: "select", options: EDUCATION },
      { key: "education_institution", label: "Institusi", kind: "text" },
      { key: "education_major", label: "Jurusan", kind: "text" },
    ],
  },
];

export function optionLabel(field: StandardField, value: string): string {
  return field.options?.find(([v]) => v === value)?.[1] ?? value;
}
