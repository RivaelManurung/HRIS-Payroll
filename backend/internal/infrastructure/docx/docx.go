package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const maxDocumentXMLBytes = 20 << 20

// ExtractText extracts plain text from a .docx file reader.
func ExtractText(r io.ReaderAt, size int64) (string, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return "", fmt.Errorf("berkas bukan berkas docx (ZIP) yang valid: %w", err)
	}

	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return "", errors.New("format docx tidak valid (word/document.xml tidak ditemukan)")
	}

	rc, err := docFile.Open()
	if err != nil {
		return "", fmt.Errorf("gagal membuka isi dokumen docx: %w", err)
	}
	defer rc.Close()

	// A small archive can inflate to gigabytes; read at most maxDocumentXMLBytes of it.
	limited := &io.LimitedReader{R: rc, N: maxDocumentXMLBytes + 1}
	text, err := ParseDocumentXML(limited)
	if limited.N <= 0 {
		return "", errors.New("isi dokumen docx terlalu besar")
	}
	return text, err
}

// ParseDocumentXML parses the XML stream of word/document.xml into formatted text.
func ParseDocumentXML(r io.Reader) (string, error) {
	dec := xml.NewDecoder(r)
	var sb strings.Builder
	var pText strings.Builder
	inParagraph := false

	for {
		token, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", fmt.Errorf("gagal membaca XML dokumen: %w", err)
		}

		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				inParagraph = true
				pText.Reset()
			case "tab":
				pText.WriteString("\t")
			case "br", "cr":
				pText.WriteString("\n")
			case "t":
				var textBuf strings.Builder
				for {
					inner, err := dec.Token()
					if err != nil {
						break
					}
					if cd, ok := inner.(xml.CharData); ok {
						textBuf.Write(cd)
					} else if end, ok := inner.(xml.EndElement); ok && end.Name.Local == "t" {
						break
					}
				}
				pText.WriteString(textBuf.String())
			}

		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				if inParagraph {
					line := strings.TrimRight(pText.String(), " ")
					sb.WriteString(line)
					sb.WriteString("\n\n")
					inParagraph = false
					pText.Reset()
				}
			case "tr":
				sb.WriteString("\n")
			case "tc":
				sb.WriteString("  ")
			}
		}
	}

	// Normalize excessive newlines
	res := sb.String()
	// Replace 3 or more consecutive newlines with 2
	reMultiNL := regexp.MustCompile(`\n{3,}`)
	res = reMultiNL.ReplaceAllString(res, "\n\n")

	return strings.TrimSpace(res), nil
}

// PlaceholderInfo represents a detected placeholder in the document.
type PlaceholderInfo struct {
	Placeholder    string `json:"placeholder"`     // Raw string e.g. "[NAMA_KARYAWAN]" or "{{nama}}"
	CleanText      string `json:"clean_text"`      // Cleaned label e.g. "NAMA_KARYAWAN"
	SuggestedField string `json:"suggested_field"` // System field e.g. "nama" if matched
}

var placeholderPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`),  // {{nama}}
	regexp.MustCompile(`<<\s*([^<>\r\n]+?)\s*>>`),        // <<Nama Karyawan>>
	regexp.MustCompile(`\[\s*([a-zA-Z0-9_\s/-]+?)\s*\]`), // [Nama Karyawan]
	regexp.MustCompile(`<([a-zA-Z0-9_\s]{2,40})>`),       // <Nama Karyawan>
	regexp.MustCompile(`\{([a-zA-Z0-9_\s]{2,40})\}`),     // {Nama Karyawan}
	regexp.MustCompile(`%([a-zA-Z0-9_]{2,40})%`),         // %NAMA%
}

// DetectPlaceholders scans text for all placeholder patterns and returns unique matches.
func DetectPlaceholders(text string, availableFields []string) []PlaceholderInfo {
	seen := make(map[string]bool)
	var list []PlaceholderInfo

	for _, re := range placeholderPatterns {
		matches := re.FindAllStringSubmatch(text, -1)
		for _, m := range matches {
			raw := m[0]
			clean := strings.TrimSpace(m[1])

			// Skip single digits/letters like [1], [2], [a] which are citations or numbered items
			if len(clean) < 2 {
				continue
			}
			if regexp.MustCompile(`^\d+$`).MatchString(clean) {
				continue
			}

			if seen[raw] {
				continue
			}
			// Skip single curly or angle bracket if double bracket variant was already captured
			if strings.HasPrefix(raw, "{") && !strings.HasPrefix(raw, "{{") && seen["{"+raw+"}"] {
				continue
			}
			if strings.HasPrefix(raw, "<") && !strings.HasPrefix(raw, "<<") && seen["<"+raw+">"] {
				continue
			}
			seen[raw] = true

			suggested := matchField(clean, availableFields)
			list = append(list, PlaceholderInfo{
				Placeholder:    raw,
				CleanText:      clean,
				SuggestedField: suggested,
			})
		}
	}

	return list
}

// Field keyword associations for Indonesian payroll & HR documents
var fieldKeywords = map[string][]string{
	"nomor_surat":    {"nomor", "no_surat", "nosurat", "number", "ref"},
	"tanggal_surat":  {"tanggal_surat", "tgl_surat", "tanggal", "date"},
	"nama":           {"nama", "karyawan", "pegawai", "kandidat", "name", "employee"},
	"id_karyawan":    {"id", "nik", "nip", "induk", "no_induk", "nomor_induk", "employee_id", "id_karyawan"},
	"jabatan":        {"jabatan", "posisi", "title", "role", "position"},
	"posisi":         {"posisi", "jabatan", "position", "role"},
	"departemen":     {"departemen", "divisi", "department", "unit", "bagian"},
	"gaji":           {"gaji", "salary", "upah", "nominal", "gaji_pokok"},
	"gaji_terbilang": {"terbilang", "gaji_terbilang", "in_words"},
	"tanggal_mulai":  {"mulai", "start", "join_date", "tgl_mulai", "masuk"},
	"batas_jawab":    {"batas", "deadline", "konfirmasi", "expired"},
	"perusahaan":     {"perusahaan", "company", "pt", "kantor"},
	"jenis_tindakan": {"jenis", "tindakan", "peringatan", "sp", "action"},
	"tanggal_terbit": {"terbit", "tanggal_terbit", "issue_date"},
	"berlaku_sampai": {"berlaku_sampai", "sampai", "kadaluarsa", "valid_until", "expiry", "masa_berlaku"},
	"pelanggaran":    {"pelanggaran", "uraian", "kesalahan", "violation", "alasan", "sebab"},
	"tanggal_masuk":  {"masuk", "bergabung", "join", "start_date"},
	"status_kerja":   {"status", "status_kerja", "pkwtt", "pkwt", "kontrak", "tetap"},
}

func matchField(clean string, availableFields []string) string {
	cleanLower := strings.ToLower(clean)
	cleanLower = strings.ReplaceAll(cleanLower, " ", "_")
	cleanLower = strings.ReplaceAll(cleanLower, "-", "_")

	// 1. Direct exact match with available field name
	for _, f := range availableFields {
		if cleanLower == f {
			return f
		}
	}

	bestField := ""
	bestScore := 0

	// Words in the placeholder
	words := strings.Split(cleanLower, "_")

	for _, f := range availableFields {
		keywords, ok := fieldKeywords[f]
		if !ok {
			continue
		}

		// Disambiguation rules
		if f == "nama" && (strings.Contains(cleanLower, "perusahaan") || strings.Contains(cleanLower, "company") ||
			strings.Contains(cleanLower, "induk") || strings.Contains(cleanLower, "nik") || strings.Contains(cleanLower, "nip") ||
			strings.Contains(cleanLower, "id_") || strings.Contains(cleanLower, "idkaryawan")) {
			continue
		}
		if f == "nomor_surat" && (strings.Contains(cleanLower, "induk") || strings.Contains(cleanLower, "nik") || strings.Contains(cleanLower, "nip")) {
			continue
		}
		if f == "tanggal_surat" && (strings.Contains(cleanLower, "terbit") || strings.Contains(cleanLower, "mulai") || strings.Contains(cleanLower, "masuk") || strings.Contains(cleanLower, "sampai")) {
			continue
		}
		if f == "tanggal_mulai" && strings.Contains(cleanLower, "surat") {
			continue
		}
		if f == "tanggal_terbit" && strings.Contains(cleanLower, "surat") && !strings.Contains(cleanLower, "terbit") {
			continue
		}

		for _, kw := range keywords {
			score := 0
			if cleanLower == kw {
				score = 100 + len(kw)*2
			} else {
				for _, w := range words {
					if w == kw {
						score = 60 + len(kw)*2
						break
					}
				}
				if score == 0 && strings.Contains(cleanLower, kw) {
					score = 20 + len(kw)
				}
			}

			if score > bestScore {
				bestScore = score
				bestField = f
			}
		}
	}

	return bestField
}

// GenerateSampleDocx creates a valid .docx file in memory with sample content for the specified kind.
func GenerateSampleDocx(kind, defaultBody string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// [Content_Types].xml
	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`
	if err := writeZipEntry(zw, "[Content_Types].xml", []byte(contentTypes)); err != nil {
		return nil, err
	}

	// _rels/.rels
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`
	if err := writeZipEntry(zw, "_rels/.rels", []byte(rels)); err != nil {
		return nil, err
	}

	// Build word/document.xml from defaultBody
	var docXML strings.Builder
	docXML.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>`)

	paragraphs := strings.Split(defaultBody, "\n")
	for _, p := range paragraphs {
		docXML.WriteString("<w:p><w:r><w:t xml:space=\"preserve\">")
		xml.EscapeText(&docXML, []byte(p))
		docXML.WriteString("</w:t></w:r></w:p>")
	}

	docXML.WriteString(`  </w:body>
</w:document>`)

	if err := writeZipEntry(zw, "word/document.xml", []byte(docXML.String())); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func writeZipEntry(zw *zip.Writer, name string, content []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(content)
	return err
}
