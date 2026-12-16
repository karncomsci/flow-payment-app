package receipt

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateReceiptPDF_IncludesEveryLineItemAndTotal(t *testing.T) {
	pdf := GenerateReceiptPDF(ReceiptData{
		TransactionID: "pay_multi_1",
		OrderID:       "ord_multi_1",
		ItemName:      "Express Study Voucher #004 +1 more",
		Items: []ReceiptItem{
			{Name: "Express Study Voucher #004", Quantity: 2, LineAmountMinor: 2960},
			{Name: "Studio Study Voucher #008", Quantity: 1, LineAmountMinor: 2120},
		},
		AmountMinor:    5080,
		Currency:       "thb",
		CardholderName: "Somchai Jaidee",
		Email:          "somchai@example.com",
		Status:         "succeeded",
		ConfirmedAt:    time.Now(),
	})

	body := string(pdf)
	for _, want := range []string{
		"Express Study Voucher #004 x2 - THB 29.60",
		"Studio Study Voucher #008 - THB 21.20",
		"THB 50.80",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("PDF receipt is missing %q", want)
		}
	}
}
