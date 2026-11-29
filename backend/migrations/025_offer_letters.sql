CREATE TABLE IF NOT EXISTS offer_letter_templates (
    company_id UUID PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
    body TEXT NOT NULL,
    signer_name VARCHAR(150) NOT NULL,
    signer_title VARCHAR(150) NOT NULL,
    valid_days INT NOT NULL DEFAULT 7 CHECK (valid_days BETWEEN 1 AND 60),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO offer_letter_templates (company_id, body, signer_name, signer_title)
SELECT c.id,
'Dengan hormat,

Berdasarkan hasil seleksi yang telah Saudara/i ikuti, dengan ini {{perusahaan}} menawarkan posisi {{posisi}} pada {{departemen}} dengan ketentuan sebagai berikut:

1. Gaji pokok sebesar {{gaji}} ({{gaji_terbilang}} rupiah) per bulan, belum termasuk tunjangan sesuai ketentuan perusahaan.
2. Tanggal mulai bekerja: {{tanggal_mulai}}.
3. Hak dan kewajiban lainnya diatur dalam perjanjian kerja dan peraturan perusahaan.

Mohon konfirmasi penerimaan penawaran ini paling lambat {{batas_jawab}}. Penawaran dianggap gugur apabila tidak dijawab sampai batas waktu tersebut.

Demikian surat penawaran ini kami sampaikan. Kami berharap dapat bekerja sama dengan Saudara/i.',
'Direktur Sumber Daya Manusia', 'HR Manager'
FROM companies c
ON CONFLICT DO NOTHING;

ALTER TABLE offers ADD COLUMN IF NOT EXISTS letter_number VARCHAR(40);
UPDATE offers o SET letter_number = 'OFR/' || to_char(o.created_at, 'YYYY') || '/' || lpad(sub.rn::text, 4, '0')
FROM (SELECT id, row_number() OVER (PARTITION BY company_id, to_char(created_at, 'YYYY') ORDER BY created_at) rn FROM offers) sub
WHERE sub.id = o.id AND o.letter_number IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_offer_letter_number ON offers(company_id, letter_number);
