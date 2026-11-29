package pdf

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/jung-kurt/gofpdf"
)

type LetterData struct {
	CompanyName    string
	CompanyLine    string // address and contact details printed under the name when there is no letterhead image
	Number         string
	Date           string
	Recipient      string
	Subject        string
	Body           string
	SignerName     string
	SignerTitle    string
	Letterhead     []byte // PNG or JPG; replaces the text header when present
	LetterheadType string // "png" or "jpg"
	Watermark      string // printed diagonally on every page, used for test prints
}

const (
	marginLeft  = 25.0
	marginRight = 25.0
	pageWidth   = 210.0
	pageHeight  = 297.0
)

var (
	reListItem = regexp.MustCompile(`^(\d+[\.\)]|[a-zA-Z][\.\)])\s+(.*)$`)
	reDocTitle = regexp.MustCompile(`^(SURAT\s+[A-Z0-9\s/-]+|PERJANJIAN\s+[A-Z0-9\s/-]+)$`)
)

// parseKeyValue checks if a line has a key-value pattern like "Nama : Dimas" or "Jabatan: HR"
func parseKeyValue(line string) (label string, value string, isKV bool) {
	trimmed := strings.TrimSpace(line)
	colonIdx := strings.Index(trimmed, ":")
	if colonIdx <= 0 || colonIdx >= len(trimmed)-1 {
		return "", "", false
	}

	left := strings.TrimSpace(trimmed[:colonIdx])
	right := strings.TrimSpace(trimmed[colonIdx+1:])

	// Must have a value
	if right == "" {
		return "", "", false
	}

	// Must be a concise label, not a full sentence or explanatory phrase
	leftLower := strings.ToLower(left)
	if len(left) > 35 ||
		strings.Contains(leftLower, "bahwa") ||
		strings.Contains(leftLower, "berikut") ||
		strings.Contains(leftLower, "hormat") ||
		strings.Contains(leftLower, "kepada") ||
		strings.Contains(leftLower, "sehubungan") {
		return "", "", false
	}

	// If it starts with list numbering (e.g. "1. Gaji pokok:"), handle as list item instead
	if reListItem.MatchString(left) {
		return "", "", false
	}

	return left, right, true
}

// GenerateLetterPDF lays a rendered letter on an A4 page with high-end corporate typography:
// - Official corporate header with double rule divider
// - Formatted reference metadata with aligned colons
// - Centered bold document titles
// - Strictly aligned key-value tables where colons (:) align at the exact same horizontal position
// - Proper hanging indent for numbered clauses
// - Executive right-aligned signature block
func GenerateLetterPDF(d LetterData) ([]byte, error) {
	p := gofpdf.New("P", "mm", "A4", "")
	p.SetMargins(marginLeft, 18, marginRight)
	p.SetAutoPageBreak(true, 22)
	p.AliasNbPages("")
	tr := p.UnicodeTranslatorFromDescriptor("")

	contentWidth := pageWidth - marginLeft - marginRight // 160 mm

	p.SetFooterFunc(func() {
		p.SetY(-16)
		p.SetDrawColor(203, 213, 225)
		p.SetLineWidth(0.3)
		p.Line(marginLeft, p.GetY(), pageWidth-marginRight, p.GetY())
		p.SetFont("Arial", "", 8)
		p.SetTextColor(100, 116, 139)
		p.Ln(2)
		docRef := d.Number
		if docRef == "" {
			docRef = d.Subject
		}
		p.CellFormat(0, 4, tr(fmt.Sprintf("%s  •  %s", d.CompanyName, docRef)), "", 0, "L", false, 0, "")
		p.SetX(marginLeft)
		p.CellFormat(0, 4, tr(fmt.Sprintf("Halaman %d dari {nb}", p.PageNo())), "", 0, "R", false, 0, "")
	})

	p.SetHeaderFunc(func() {
		if d.Watermark == "" {
			return
		}
		p.SetFont("Arial", "B", 70)
		p.SetTextColor(241, 245, 249)
		p.TransformBegin()
		p.TransformRotate(38, 105, 155)
		p.Text(25, 175, tr(d.Watermark))
		p.TransformEnd()
		p.SetTextColor(30, 41, 59)
	})

	p.AddPage()

	// 1. KOP SURAT (Letterhead)
	if len(d.Letterhead) > 0 && (d.LetterheadType == "png" || d.LetterheadType == "jpg") {
		name := "letterhead"
		p.RegisterImageOptionsReader(name, gofpdf.ImageOptions{ImageType: d.LetterheadType, ReadDpi: true}, bytes.NewReader(d.Letterhead))
		if p.Error() == nil {
			p.ImageOptions(name, marginLeft, p.GetY(), contentWidth, 0, true, gofpdf.ImageOptions{ImageType: d.LetterheadType}, 0, "")
		}
		p.Ln(4)
	} else {
		// Corporate Text Letterhead with Classic Double Divider
		p.SetFont("Arial", "B", 14)
		p.SetTextColor(15, 23, 42)
		p.CellFormat(0, 6.5, tr(strings.ToUpper(d.CompanyName)), "", 1, "C", false, 0, "")
		if d.CompanyLine != "" {
			p.SetFont("Arial", "", 8.5)
			p.SetTextColor(71, 85, 105)
			p.MultiCell(0, 4.2, tr(d.CompanyLine), "", "C", false)
		}
		p.Ln(2.5)
		// Official Indonesian Double Line Rule
		p.SetDrawColor(30, 41, 59)
		p.SetLineWidth(0.8)
		p.Line(marginLeft, p.GetY(), pageWidth-marginRight, p.GetY())
		p.SetLineWidth(0.25)
		p.Line(marginLeft, p.GetY()+1.0, pageWidth-marginRight, p.GetY()+1.0)
		p.Ln(6)
	}

	p.SetTextColor(30, 41, 59)

	// 2. REFERENCE BLOCK (Nomor, Lampiran, Perihal, & Tanggal)
	refY := p.GetY()
	refLabelWidth := 20.0
	refColonWidth := 4.0

	// Print Date on the right
	p.SetFont("Arial", "", 10)
	if d.Date != "" {
		p.SetXY(pageWidth-marginRight-70, refY)
		p.CellFormat(70, 5.2, tr(d.Date), "", 1, "R", false, 0, "")
	}

	// Print Nomor, Lampiran, Perihal on the left
	p.SetXY(marginLeft, refY)
	p.SetFont("Arial", "", 10)
	p.CellFormat(refLabelWidth, 5.2, tr("Nomor"), "", 0, "L", false, 0, "")
	p.CellFormat(refColonWidth, 5.2, ":", "", 0, "L", false, 0, "")
	p.CellFormat(80, 5.2, tr(d.Number), "", 1, "L", false, 0, "")

	p.SetX(marginLeft)
	p.CellFormat(refLabelWidth, 5.2, tr("Lampiran"), "", 0, "L", false, 0, "")
	p.CellFormat(refColonWidth, 5.2, ":", "", 0, "L", false, 0, "")
	p.CellFormat(80, 5.2, tr("-"), "", 1, "L", false, 0, "")

	p.SetX(marginLeft)
	p.CellFormat(refLabelWidth, 5.2, tr("Perihal"), "", 0, "L", false, 0, "")
	p.CellFormat(refColonWidth, 5.2, ":", "", 0, "L", false, 0, "")
	p.SetFont("Arial", "B", 10)
	p.CellFormat(80, 5.2, tr(d.Subject), "", 1, "L", false, 0, "")

	p.Ln(5)

	// 3. RECIPIENT BLOCK (Kepada Yth.)
	if d.Recipient != "" {
		p.SetFont("Arial", "", 10)
		p.CellFormat(0, 5.0, tr("Kepada Yth."), "", 1, "L", false, 0, "")
		p.SetFont("Arial", "B", 10)
		p.CellFormat(0, 5.0, tr(d.Recipient), "", 1, "L", false, 0, "")
		p.SetFont("Arial", "", 9.5)
		p.SetTextColor(71, 85, 105)
		p.CellFormat(0, 4.8, tr("di Tempat"), "", 1, "L", false, 0, "")
		p.SetTextColor(30, 41, 59)
		p.Ln(4)
	}

	// 4. BODY RENDERING WITH ALIGNED COLONS & CORPORATE LAYOUT
	lines := strings.Split(d.Body, "\n")
	p.SetFont("Arial", "", 10)

	// Settings for aligned key-value table:
	kvIndent := 4.0
	kvLabelWidth := 38.0
	kvColonWidth := 4.0
	kvValWidth := contentWidth - (kvIndent + kvLabelWidth + kvColonWidth)

	inKVBlock := false

	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r\n")
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			if inKVBlock {
				inKVBlock = false
				p.Ln(2.5)
			} else {
				p.Ln(3.0)
			}
			continue
		}

		// A. Check for Document Title (e.g. "SURAT PERINGATAN KARYAWAN" or "SURAT KETERANGAN KERJA")
		if reDocTitle.MatchString(trimmed) && len(trimmed) <= 45 {
			inKVBlock = false
			p.Ln(2)
			p.SetFont("Arial", "B", 12)
			p.CellFormat(0, 6.5, tr(trimmed), "", 1, "C", false, 0, "")
			// Underline for title
			titleW := p.GetStringWidth(tr(trimmed)) + 8
			startX := (pageWidth - titleW) / 2
			p.SetDrawColor(30, 41, 59)
			p.SetLineWidth(0.5)
			p.Line(startX, p.GetY(), startX+titleW, p.GetY())
			p.Ln(4)
			p.SetFont("Arial", "", 10)
			continue
		}

		// B. Check for Key-Value pair (e.g. "Nama: Dimas", "Jabatan: Accountant", etc.)
		label, value, isKV := parseKeyValue(trimmed)
		if isKV {
			inKVBlock = true
			curY := p.GetY()
			curX := marginLeft + kvIndent

			p.SetFont("Arial", "", 10)
			p.SetXY(curX, curY)
			p.CellFormat(kvLabelWidth, 5.2, tr(label), "", 0, "L", false, 0, "")
			p.CellFormat(kvColonWidth, 5.2, ":", "", 0, "L", false, 0, "")

			// Render value with MultiCell for proper wrapping
			valStartX := curX + kvLabelWidth + kvColonWidth
			p.SetXY(valStartX, curY)
			p.MultiCell(kvValWidth, 5.2, tr(value), "", "L", false)

			// Ensure Y is advanced appropriately
			nextY := p.GetY()
			if nextY < curY+5.2 {
				p.SetY(curY + 5.2)
			}
			continue
		}

		inKVBlock = false

		// C. Check for numbered list items (e.g. "1. Gaji pokok sebesar...")
		if match := reListItem.FindStringSubmatch(trimmed); len(match) == 3 {
			numPrefix := match[1]
			itemText := match[2]

			itemIndent := 3.0
			numWidth := 6.5
			textWidth := contentWidth - (itemIndent + numWidth)
			curY := p.GetY()

			p.SetFont("Arial", "", 10)
			p.SetXY(marginLeft+itemIndent, curY)
			p.CellFormat(numWidth, 5.4, tr(numPrefix), "", 0, "L", false, 0, "")

			p.SetXY(marginLeft+itemIndent+numWidth, curY)
			p.MultiCell(textWidth, 5.4, tr(itemText), "", "J", false)
			continue
		}

		// D. Regular Paragraph
		p.SetFont("Arial", "", 10)
		p.SetX(marginLeft)
		p.MultiCell(contentWidth, 5.4, tr(trimmed), "", "J", false)
	}

	// 5. SIGNATURE BLOCK (Corporate Right-Aligned Layout)
	if p.GetY() > pageHeight-60 {
		p.AddPage()
	}

	p.Ln(8)
	sigWidth := 75.0
	sigX := pageWidth - marginRight - sigWidth

	p.SetFont("Arial", "", 10)
	p.SetXY(sigX, p.GetY())
	p.CellFormat(sigWidth, 5.2, tr("Hormat kami,"), "", 1, "L", false, 0, "")

	p.SetXY(sigX, p.GetY())
	p.SetFont("Arial", "B", 10)
	p.CellFormat(sigWidth, 5.2, tr(d.CompanyName), "", 1, "L", false, 0, "")

	// Ample space for signature and digital stamp
	p.Ln(18)

	p.SetXY(sigX, p.GetY())
	p.SetFont("Arial", "B", 10.5)
	p.CellFormat(sigWidth, 5.2, tr("( "+d.SignerName+" )"), "", 1, "L", false, 0, "")

	p.SetXY(sigX, p.GetY())
	p.SetFont("Arial", "", 9.5)
	p.SetTextColor(71, 85, 105)
	p.CellFormat(sigWidth, 4.8, tr(d.SignerTitle), "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
