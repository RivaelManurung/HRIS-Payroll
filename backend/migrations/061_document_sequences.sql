-- DYN-12: official document numbers (bukti potong) come from an atomic per-company, per-kind, per-year counter instead of
-- a constant. document_numbers remembers the number issued to each subject so a re-download shows the same number.
CREATE TABLE IF NOT EXISTS document_sequences (
  company_id UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
  kind       VARCHAR(30) NOT NULL,
  year       INT NOT NULL,
  last_value INT NOT NULL DEFAULT 0 CHECK (last_value >= 0),
  PRIMARY KEY (company_id, kind, year)
);

CREATE TABLE IF NOT EXISTS document_numbers (
  company_id UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
  kind       VARCHAR(30) NOT NULL,
  year       INT NOT NULL,
  subject    VARCHAR(100) NOT NULL,
  seq        INT NOT NULL CHECK (seq > 0),
  issued_by  UUID,
  issued_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (company_id, kind, year, subject),
  UNIQUE (company_id, kind, year, seq)
);

CREATE OR REPLACE FUNCTION document_numbers_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'document_numbers bersifat append-only; nomor dokumen yang sudah terbit tidak dapat diubah atau dihapus';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS document_numbers_guard ON document_numbers;
CREATE TRIGGER document_numbers_guard BEFORE UPDATE OR DELETE ON document_numbers
  FOR EACH ROW EXECUTE FUNCTION document_numbers_append_only();
DROP TRIGGER IF EXISTS document_numbers_no_truncate ON document_numbers;
CREATE TRIGGER document_numbers_no_truncate BEFORE TRUNCATE ON document_numbers
  FOR EACH STATEMENT EXECUTE FUNCTION document_numbers_append_only();
