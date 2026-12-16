package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/flow-payment-app/backend/internal/config"
)

// ReceiptEmail carries non-sensitive receipt fields and signed download links.
type ReceiptEmail struct {
	To             string
	CardholderName string
	TransactionID  string
	ItemName       string
	AmountMinor    int64
	MaskedCard     string
	ReceiptURL     string
	PDFURL         string
}

// Sender dispatches receipt emails via Resend API, SMTP, or preview fallback.
type Sender interface {
	SendReceipt(ctx context.Context, msg ReceiptEmail) (deliveryMode string, err error)
}

// NewSender selects Resend, SMTP, or preview fallback based on environment configuration.
func NewSender(cfg *config.Config) Sender {
	from := cfg.ReceiptFromEmail
	if from == "" {
		from = "Flow Payment <receipts@example.com>"
	}
	if cfg.ResendAPIKey != "" {
		return &resendSender{
			apiKey: cfg.ResendAPIKey,
			from:   from,
			client: &http.Client{Timeout: 10 * time.Second},
		}
	}
	if cfg.SMTPHost != "" {
		port := cfg.SMTPPort
		if port == "" {
			port = "587"
		}
		return &smtpSender{
			host: cfg.SMTPHost,
			port: port,
			user: cfg.SMTPUser,
			pass: cfg.SMTPPass,
			from: from,
		}
	}
	return &previewSender{}
}

type previewSender struct{}

func (p *previewSender) SendReceipt(_ context.Context, _ ReceiptEmail) (string, error) {
	return "preview", nil
}

type resendSender struct {
	apiKey string
	from   string
	client *http.Client
}

func (r *resendSender) SendReceipt(ctx context.Context, msg ReceiptEmail) (string, error) {
	subject, textBody, htmlBody := renderEmailBodies(msg)
	payload, err := json.Marshal(map[string]any{
		"from":    r.from,
		"to":      []string{msg.To},
		"subject": subject,
		"text":    textBody,
		"html":    htmlBody,
	})
	if err != nil {
		return "resend", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return "resend", err
	}
	req.Header.Set("Authorization", "Bearer "+r.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return "resend", fmt.Errorf("resend request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "resend", fmt.Errorf("resend returned status %d", resp.StatusCode)
	}
	return "resend", nil
}

type smtpSender struct {
	host string
	port string
	user string
	pass string
	from string
}

func (s *smtpSender) SendReceipt(_ context.Context, msg ReceiptEmail) (string, error) {
	subject, textBody, _ := renderEmailBodies(msg)
	raw := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"utf-8\"\r\n\r\n%s",
		s.from, msg.To, subject, textBody)

	var auth smtp.Auth
	if s.user != "" && s.pass != "" {
		auth = smtp.PlainAuth("", s.user, s.pass, s.host)
	}
	addr := s.host + ":" + s.port
	if err := smtp.SendMail(addr, auth, extractEmailAddr(s.from), []string{msg.To}, []byte(raw)); err != nil {
		return "smtp", fmt.Errorf("smtp send failed: %w", err)
	}
	return "smtp", nil
}

func extractEmailAddr(from string) string {
	start := strings.IndexByte(from, '<')
	end := strings.IndexByte(from, '>')
	if start >= 0 && end > start {
		return strings.TrimSpace(from[start+1 : end])
	}
	return strings.TrimSpace(from)
}

func renderEmailBodies(msg ReceiptEmail) (subject, textBody, htmlBody string) {
	baht := fmt.Sprintf("฿%.2f THB", float64(msg.AmountMinor)/100.0)
	subject = fmt.Sprintf("Your Flow Payment Receipt (%s)", baht)
	textBody = fmt.Sprintf(
		"Thank you for your payment, %s!\n\nItem: %s\nAmount Paid: %s\nPayment Method: %s\nTransaction Reference: %s\n\nView / Print Receipt:\n%s\n\nDownload PDF Receipt:\n%s\n\n(This secure download link expires in 7 days.)",
		msg.CardholderName, msg.ItemName, baht, msg.MaskedCard, msg.TransactionID, msg.ReceiptURL, msg.PDFURL,
	)
	htmlBody = fmt.Sprintf(
		`<div style="font-family:Inter,Arial,sans-serif;max-width:560px;margin:0 auto;padding:24px;background:#f4f7fe;color:#0b192c;">
  <div style="background:#ffffff;border:1px solid #dbe5f5;border-radius:16px;padding:24px;">
    <h2 style="margin:0 0 8px;color:#0f52ff;">Payment Confirmed</h2>
    <p style="margin:0 0 16px;color:#52637a;font-size:14px;">Thank you, %s. Your payment has been verified.</p>
    <table style="width:100%%;border-collapse:collapse;font-size:14px;margin-bottom:20px;">
      <tr><td style="padding:8px 0;color:#52637a;">Item</td><td style="padding:8px 0;text-align:right;font-weight:600;">%s</td></tr>
      <tr><td style="padding:8px 0;color:#52637a;">Amount Paid</td><td style="padding:8px 0;text-align:right;font-weight:700;color:#0f52ff;">%s</td></tr>
      <tr><td style="padding:8px 0;color:#52637a;">Payment Method</td><td style="padding:8px 0;text-align:right;">%s</td></tr>
      <tr><td style="padding:8px 0;color:#52637a;">Transaction ID</td><td style="padding:8px 0;text-align:right;font-family:monospace;font-size:12px;">%s</td></tr>
    </table>
    <p style="margin:0 0 12px;">
      <a href="%s" style="display:inline-block;background:#0f52ff;color:#ffffff;text-decoration:none;padding:10px 18px;border-radius:10px;font-weight:600;font-size:14px;">Download PDF Receipt</a>
      <a href="%s" style="display:inline-block;margin-left:8px;border:1px solid #dbe5f5;color:#0b192c;text-decoration:none;padding:10px 18px;border-radius:10px;font-weight:600;font-size:14px;">View / Print Online</a>
    </p>
    <p style="margin:16px 0 0;font-size:12px;color:#52637a;">This signed download link expires in 7 days.</p>
  </div>
</div>`,
		html.EscapeString(msg.CardholderName),
		html.EscapeString(msg.ItemName),
		html.EscapeString(baht),
		html.EscapeString(msg.MaskedCard),
		html.EscapeString(msg.TransactionID),
		html.EscapeString(msg.PDFURL),
		html.EscapeString(msg.ReceiptURL),
	)
	return subject, textBody, htmlBody
}
