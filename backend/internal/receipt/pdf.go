package receipt

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// ReceiptItem is one server-priced line shown on the PDF receipt.
type ReceiptItem struct {
	Name            string
	Quantity        int
	LineAmountMinor int64
}

// ReceiptData holds strictly allowlisted fields for server-generated PDF receipts.
// Never includes raw PAN, CVV, card expiration date, or clientSecret.
type ReceiptData struct {
	TransactionID  string
	OrderID        string
	ItemName       string
	Items          []ReceiptItem
	AmountMinor    int64
	Currency       string
	CardholderName string
	Email          string
	CardBrand      *string
	CardLast4      *string
	Status         string
	ConfirmedAt    time.Time
}

// GenerateReceiptPDF builds a valid, self-contained PDF 1.4 document with zero external dependencies.
func GenerateReceiptPDF(data ReceiptData) []byte {
	baht := float64(data.AmountMinor) / 100.0
	amountStr := fmt.Sprintf("THB %.2f", baht)
	paymentMethod := formatMaskedCard(data.CardBrand, data.CardLast4)
	confirmedUTC := data.ConfirmedAt.UTC().Format("2006-01-02 15:04:05 UTC")

	var stream bytes.Buffer
	// Header accent bar (Trust Blue #0F52FF)
	stream.WriteString("0.059 0.322 1.000 rg\n")
	stream.WriteString("40 735 515 65 re f\n")

	// White title inside header bar
	stream.WriteString("1 1 1 rg\n")
	writeText(&stream, "F2", 20, 58, 772, "FLOW PAYMENT")
	writeText(&stream, "F1", 11, 58, 752, "Official Payment Receipt (Server-Confirmed)")

	// Status badge pill on right side of header
	stream.WriteString("0.020 0.588 0.412 rg\n")
	stream.WriteString("445 754 95 26 re f\n")
	stream.WriteString("1 1 1 rg\n")
	writeText(&stream, "F2", 11, 463, 763, strings.ToUpper(pdfSafeASCII(data.Status)))

	// Total Paid box
	stream.WriteString("0.957 0.969 0.996 rg\n")
	stream.WriteString("40 650 515 68 re f\n")
	stream.WriteString("0.859 0.898 0.961 RG 1 w\n")
	stream.WriteString("40 650 515 68 re S\n")

	stream.WriteString("0.322 0.388 0.478 rg\n")
	writeText(&stream, "F2", 10, 58, 696, "AMOUNT PAID")
	stream.WriteString("0.059 0.322 1.000 rg\n")
	writeText(&stream, "F2", 22, 58, 667, amountStr)
	stream.WriteString("0.322 0.388 0.478 rg\n")
	writeText(&stream, "F1", 10, 350, 673, "Confirmed: "+confirmedUTC)

	// Receipt detail rows
	rows := [][2]string{
		{"Transaction Reference", data.TransactionID},
		{"Order ID", data.OrderID},
	}
	if len(data.Items) == 0 {
		rows = append(rows, [2]string{"Item Purchased", truncateASCII(data.ItemName, 60)})
	} else {
		const maxItemRows = 6
		limit := len(data.Items)
		if limit > maxItemRows {
			limit = maxItemRows
		}
		for i := 0; i < limit; i++ {
			it := data.Items[i]
			label := it.Name
			if it.Quantity > 1 {
				label = fmt.Sprintf("%s x%d", label, it.Quantity)
			}
			label = fmt.Sprintf("%s - THB %.2f", label, float64(it.LineAmountMinor)/100.0)
			rows = append(rows, [2]string{"Item Purchased", truncateASCII(label, 60)})
		}
		if len(data.Items) > limit {
			rows = append(rows, [2]string{"More Items", fmt.Sprintf("+%d more item(s)", len(data.Items)-limit)})
		}
	}
	rows = append(rows,
		[2]string{"Cardholder Name", formatNameForPDF(data.CardholderName)},
		[2]string{"Receipt Email", data.Email},
		[2]string{"Payment Method", paymentMethod},
		[2]string{"Currency", strings.ToUpper(data.Currency)},
	)

	y := 608
	for _, row := range rows {
		// Divider line
		stream.WriteString("0.886 0.910 0.941 RG 0.7 w\n")
		fmt.Fprintf(&stream, "40 %d m 555 %d l S\n", y-12, y-12)

		stream.WriteString("0.322 0.388 0.478 rg\n")
		writeText(&stream, "F2", 10, 52, y, row[0])
		stream.WriteString("0.043 0.098 0.173 rg\n")
		writeText(&stream, "F1", 10, 210, y, row[1])
		y -= 34
	}

	// Footer security note
	stream.WriteString("0.322 0.388 0.478 rg\n")
	writeText(&stream, "F1", 9, 52, 110, "PCI-DSS Scope Minimized: Full card numbers (PAN), CVV, and expiration dates are never stored.")
	writeText(&stream, "F1", 9, 52, 95, "This receipt was issued only after server-verified payment settlement.")

	return assemblePDF(stream.Bytes())
}

func formatMaskedCard(brand, last4 *string) string {
	b := ""
	if brand != nil {
		b = strings.ToUpper(strings.TrimSpace(*brand))
	}
	l4 := ""
	if last4 != nil {
		l4 = strings.TrimSpace(*last4)
	}
	if b == "" && l4 == "" {
		return "Card payment"
	}
	if l4 == "" {
		return b + " card payment"
	}
	if b == "" {
		return "CARD **** " + l4
	}
	return fmt.Sprintf("%s **** %s", b, l4)
}

func formatNameForPDF(raw string) string {
	cleaned := pdfSafeASCII(raw)
	if cleaned != "" {
		return cleaned
	}
	// Pure non-Latin (e.g., Thai) cardholder name fallback for standard Type1 Helvetica font.
	return "(Unicode cardholder name - view web receipt for native script)"
}

func pdfSafeASCII(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			out.WriteRune(r)
		} else if unicode.IsSpace(r) {
			out.WriteByte(' ')
		}
	}
	return strings.TrimSpace(out.String())
}

func truncateASCII(s string, maxLen int) string {
	clean := pdfSafeASCII(s)
	if len(clean) <= maxLen {
		return clean
	}
	if maxLen <= 3 {
		return clean[:maxLen]
	}
	return strings.TrimSpace(clean[:maxLen-3]) + "..."
}

func escapePDFString(s string) string {
	safe := pdfSafeASCII(s)
	replacer := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	return replacer.Replace(safe)
}

func writeText(buf *bytes.Buffer, font string, size, x, y int, text string) {
	fmt.Fprintf(buf, "BT /%s %d Tf %d %d Td (%s) Tj ET\n", font, size, x, y, escapePDFString(text))
}

func assemblePDF(contentStream []byte) []byte {
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")

	offsets := make([]int, 6)
	writeObj := func(id int, body string) {
		offsets[id] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 6 0 R >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")

	offsets = append(offsets, pdf.Len())
	fmt.Fprintf(&pdf, "6 0 obj\n<< /Length %d >>\nstream\n", len(contentStream))
	pdf.Write(contentStream)
	pdf.WriteString("\nendstream\nendobj\n")

	xrefOffset := pdf.Len()
	pdf.WriteString("xref\n0 7\n0000000000 65535 f \n")
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 7 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOffset)
	return pdf.Bytes()
}
