export const EDUCATION_OPTIONS: Array<[string, string]> = [["sd", "SD"], ["smp", "SMP"], ["sma", "SMA/SMK"], ["d3", "D3"], ["s1", "S1"], ["s2", "S2"], ["s3", "S3"]];
export const GENDER_OPTIONS: Array<[string, string]> = [["male", "Laki-laki"], ["female", "Perempuan"]];
export const DOCUMENT_KIND: Record<string, string> = { cv: "CV", portfolio: "Portofolio", other: "Dokumen lain" };
export const MAX_DOCUMENT_BYTES = 5 * 1024 * 1024;
export const DOCUMENT_TYPES = ["application/pdf", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/msword", "image/png", "image/jpeg"];

export interface CandidateFields {
  name: string;
  email: string;
  phone: string;
  gender: string;
  birth_date: string;
  city: string;
  education_level: string;
  institution: string;
  major: string;
  current_company: string;
  current_title: string;
  years_experience: string;
  expected_salary: string;
  notice_days: string;
  skills: string;
  linkedin_url: string;
  portfolio_url: string;
  source: string;
  notes: string;
}

export function toBase64(buffer: ArrayBuffer): string {
  let binary = "";
  const bytes = new Uint8Array(buffer);
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) binary += String.fromCharCode.apply(null, Array.from(bytes.subarray(i, i + chunk)));
  return btoa(binary);
}
