-- Migration 026 seeded empty version-1 bodies for kinds that had no earlier template. The server now creates version 1 from the built-in default on first use.
ALTER TABLE document_template_versions DISABLE TRIGGER trg_versions_immutable;
DELETE FROM document_template_versions WHERE body = '';
ALTER TABLE document_template_versions ENABLE TRIGGER trg_versions_immutable;
