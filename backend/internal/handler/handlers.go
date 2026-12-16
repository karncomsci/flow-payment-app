package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/flow-payment-app/backend/internal/auth"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/mailer"
	"github.com/flow-payment-app/backend/internal/receipt"
	"github.com/flow-payment-app/backend/internal/service"
	"github.com/gofiber/fiber/v2"
)

// Handler exposes HTTP endpoints for Guest Card Checkout, receipts, and Stripe webhooks.
type Handler struct {
	repo         domain.Repository
	checkoutSvc  *service.CheckoutService
	paymentSvc   *service.PaymentService
	webhookSvc   *service.WebhookService
	sessionMgr   *auth.SessionManager
	mailSender   mailer.Sender
	appPublicURL string
	secureCookie bool
}

// NewHandler creates a Handler.
func NewHandler(
	repo domain.Repository,
	checkoutSvc *service.CheckoutService,
	paymentSvc *service.PaymentService,
	webhookSvc *service.WebhookService,
	sessionMgr *auth.SessionManager,
	mailSender mailer.Sender,
	appPublicURL string,
	secureCookie bool,
) *Handler {
	return &Handler{
		repo:         repo,
		checkoutSvc:  checkoutSvc,
		paymentSvc:   paymentSvc,
		webhookSvc:   webhookSvc,
		sessionMgr:   sessionMgr,
		mailSender:   mailSender,
		appPublicURL: strings.TrimRight(strings.TrimSpace(appPublicURL), "/"),
		secureCookie: secureCookie,
	}
}

// Health checks service liveness and bounded PostgreSQL connectivity.
func (h *Handler) Health(c *fiber.Ctx) error {
	if err := h.repo.Ping(c.UserContext()); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "unavailable"})
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ok"})
}

// ListCatalogSKUs handles GET /api/v1/catalog/skus.
func (h *Handler) ListCatalogSKUs(c *fiber.Ctx) error {
	filter := domain.CatalogFilter{
		Query:    c.Query("q"),
		Category: c.Query("category"),
		Limit:    50,
		Offset:   0,
	}
	if raw := strings.TrimSpace(c.Query("minPriceMinor")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_QUERY", "minPriceMinor must be a non-negative integer.", nil)
		}
		filter.MinPriceMinor = &v
	}
	if raw := strings.TrimSpace(c.Query("maxPriceMinor")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_QUERY", "maxPriceMinor must be a non-negative integer.", nil)
		}
		filter.MaxPriceMinor = &v
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_QUERY", "limit must be between 1 and 200.", nil)
		}
		filter.Limit = v
	}
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_QUERY", "offset must be a non-negative integer.", nil)
		}
		filter.Offset = v
	}

	result, err := h.checkoutSvc.ListCatalog(c.UserContext(), filter)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load catalog items.", nil)
	}
	return c.Status(fiber.StatusOK).JSON(result)
}

type checkoutSessionItem struct {
	SKUID    string `json:"skuId"`
	Quantity int    `json:"quantity"`
}

type checkoutSessionRequest struct {
	SKUID    string                `json:"skuId"`
	Items    []checkoutSessionItem `json:"items"`
	StartNew bool                  `json:"startNew"`
}

// BootstrapCheckoutSession handles POST /api/v1/checkout/session.
func (h *Handler) BootstrapCheckoutSession(c *fiber.Ctx) error {
	var req checkoutSessionRequest
	if len(bytes.TrimSpace(c.Body())) > 0 {
		if err := decodeStrictJSON(c.Body(), &req); err != nil {
			return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		}
	}

	cookieVal := c.Cookies(auth.GuestCookieName)
	ownerHash, err := h.sessionMgr.VerifyGuestSession(cookieVal)
	if err != nil {
		newCookie, newHash, genErr := h.sessionMgr.GenerateGuestSession()
		if genErr != nil {
			return writeError(c, fiber.StatusInternalServerError, "SESSION_ERROR", "Unable to initialize guest session.", nil)
		}
		ownerHash = newHash
		c.Cookie(&fiber.Cookie{
			Name:     auth.GuestCookieName,
			Value:    newCookie,
			Path:     "/",
			HTTPOnly: true,
			Secure:   h.secureCookie,
			SameSite: fiber.CookieSameSiteLaxMode,
			MaxAge:   int(auth.GuestSessionTTL.Seconds()),
			Expires:  time.Now().Add(auth.GuestSessionTTL),
		})
	}

	var items []service.CheckoutItemRequest
	if req.Items != nil {
		items = make([]service.CheckoutItemRequest, 0, len(req.Items))
		for _, it := range req.Items {
			items = append(items, service.CheckoutItemRequest{SKUID: it.SKUID, Quantity: it.Quantity})
		}
	}

	out, err := h.checkoutSvc.BootstrapOrUpdateSession(c.UserContext(), ownerHash, service.CheckoutSessionInput{
		SKUID:    req.SKUID,
		Items:    items,
		StartNew: req.StartNew,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return writeError(c, fiber.StatusNotFound, "SKU_NOT_FOUND", "Selected catalog item was not found.", nil)
		case errors.Is(err, domain.ErrInvalidOrderItems), errors.Is(err, domain.ErrOrderAmountOutOfRange):
			return writeError(c, fiber.StatusUnprocessableEntity, "INVALID_ORDER_ITEMS", "Please check the selected items and quantities.", nil)
		case errors.Is(err, domain.ErrOrderAlreadyPaid), errors.Is(err, domain.ErrOrderHasActivePayment):
			return writeError(c, fiber.StatusConflict, "ORDER_LOCKED", "Cannot change item on an order with an active or completed payment.", nil)
		default:
			return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to initialize checkout order.", nil)
		}
	}

	status := fiber.StatusOK
	if out.CreatedNew {
		status = fiber.StatusCreated
	}
	return c.Status(status).JSON(fiber.Map{
		"orderId":             out.Order.ID,
		"skuId":               out.Order.SKUID,
		"itemName":            out.Order.ItemName,
		"description":         out.Order.Description,
		"items":               nonNilOrderItems(out.Order.Items),
		"amountMinor":         out.Order.AmountMinor,
		"currency":            out.Order.Currency,
		"status":              out.Order.Status,
		"activeTransactionId": out.ActiveTransactionID,
	})
}

type createIntentRequest struct {
	OrderID        string `json:"orderId"`
	CardholderName string `json:"cardholderName"`
	Email          string `json:"email"`
}

// CreatePaymentIntent handles POST /api/v1/payments/intents.
func (h *Handler) CreatePaymentIntent(c *fiber.Ctx) error {
	ownerHash, err := h.sessionMgr.VerifyGuestSession(c.Cookies(auth.GuestCookieName))
	if err != nil {
		return writeError(c, fiber.StatusUnauthorized, "SESSION_REQUIRED", "A valid checkout session is required.", nil)
	}

	var req createIntentRequest
	if err := decodeStrictJSON(c.Body(), &req); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload or unexpected fields.", nil)
	}

	out, err := h.paymentSvc.CreateOrReuseIntent(c.UserContext(), service.CreateIntentInput{
		OrderID:          req.OrderID,
		OwnerSessionHash: ownerHash,
		IdempotencyKey:   c.Get("Idempotency-Key"),
		CardholderName:   req.CardholderName,
		Email:            req.Email,
	})
	if err != nil {
		var valErr service.ValidationErrors
		switch {
		case errors.As(err, &valErr):
			if _, hasIdem := valErr["idempotencyKey"]; hasIdem && len(valErr) == 1 {
				return writeError(c, fiber.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", valErr["idempotencyKey"], valErr)
			}
			return writeError(c, fiber.StatusUnprocessableEntity, "VALIDATION_ERROR", "Please check the highlighted fields.", valErr)
		case errors.Is(err, domain.ErrNotFound):
			return writeError(c, fiber.StatusNotFound, "ORDER_NOT_FOUND", "Order not found.", nil)
		case errors.Is(err, domain.ErrForbidden):
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "You do not have access to this order.", nil)
		case errors.Is(err, domain.ErrOrderAlreadyPaid):
			return writeError(c, fiber.StatusConflict, "ORDER_ALREADY_PAID", "This order has already been paid.", nil)
		case errors.Is(err, domain.ErrIdempotencyMismatch):
			return writeError(c, fiber.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency-Key was reused with different payment details.", nil)
		case errors.Is(err, domain.ErrPaymentInProgress), errors.Is(err, domain.ErrIdempotencyInFlight):
			c.Set("Retry-After", "2")
			return writeError(c, fiber.StatusConflict, "PAYMENT_IN_PROGRESS", "A payment request is already being processed. Please wait.", nil)
		default:
			return writeError(c, fiber.StatusBadGateway, "GATEWAY_ERROR", "Unable to start payment right now. Please try again.", nil)
		}
	}

	status := fiber.StatusOK
	if out.CreatedNew {
		status = fiber.StatusCreated
	}
	return c.Status(status).JSON(out)
}

// GetPaymentStatus handles GET /api/v1/payments/:id.
func (h *Handler) GetPaymentStatus(c *fiber.Ctx) error {
	ownerHash, err := h.sessionMgr.VerifyGuestSession(c.Cookies(auth.GuestCookieName))
	if err != nil {
		return writeError(c, fiber.StatusUnauthorized, "SESSION_REQUIRED", "A valid checkout session is required.", nil)
	}

	paymentID := strings.TrimSpace(c.Params("id"))
	if paymentID == "" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_ID", "Payment ID is required.", nil)
	}

	dto, err := h.paymentSvc.GetPaymentStatusForOwner(c.UserContext(), paymentID, ownerHash)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return writeError(c, fiber.StatusNotFound, "PAYMENT_NOT_FOUND", "Payment not found.", nil)
		case errors.Is(err, domain.ErrForbidden):
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "You do not have access to this payment.", nil)
		default:
			return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to fetch payment status.", nil)
		}
	}

	return c.Status(fiber.StatusOK).JSON(dto)
}

// HandleStripeWebhook handles POST /api/v1/webhooks/stripe using exact raw body bytes.
func (h *Handler) HandleStripeWebhook(c *fiber.Ctx) error {
	rawBody := c.BodyRaw()
	sigHeader := c.Get("Stripe-Signature")

	err := h.webhookSvc.ProcessStripeWebhook(c.UserContext(), rawBody, sigHeader)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidWebhookSignature), errors.Is(err, service.ErrInvalidWebhookPayload):
			return writeError(c, fiber.StatusBadRequest, "INVALID_WEBHOOK", "Webhook signature or payload verification failed.", nil)
		default:
			return writeError(c, fiber.StatusServiceUnavailable, "WEBHOOK_RETRY", "Temporary processing failure.", nil)
		}
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"received": true})
}

// authorizeReceiptAccess verifies either the owning guest session cookie OR a valid signed ?token=... for paymentID.
func (h *Handler) authorizeReceiptAccess(c *fiber.Ctx, paymentID string) (*domain.Payment, *domain.Order, error) {
	p, err := h.repo.GetPaymentByID(c.UserContext(), paymentID)
	if err != nil {
		return nil, nil, err
	}

	token := strings.TrimSpace(c.Query("token"))
	authorized := false
	if token != "" {
		if err := h.sessionMgr.VerifyReceiptToken(token, p.ID); err == nil {
			authorized = true
		}
	}
	if !authorized {
		if ownerHash, err := h.sessionMgr.VerifyGuestSession(c.Cookies(auth.GuestCookieName)); err == nil && ownerHash == p.OwnerSessionHash {
			authorized = true
		}
	}
	if !authorized {
		return nil, nil, domain.ErrForbidden
	}

	if p.Status != domain.PaymentStatusSucceeded {
		return nil, nil, domain.ErrPaymentInProgress
	}

	o, err := h.repo.GetOrderByID(c.UserContext(), p.OrderID)
	if err != nil {
		return nil, nil, err
	}
	return p, o, nil
}

// GetPaymentReceiptJSON handles GET /api/v1/payments/:id/receipt (cookie OR signed token).
func (h *Handler) GetPaymentReceiptJSON(c *fiber.Ctx) error {
	paymentID := strings.TrimSpace(c.Params("id"))
	if paymentID == "" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_ID", "Payment ID is required.", nil)
	}

	p, o, err := h.authorizeReceiptAccess(c, paymentID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return writeError(c, fiber.StatusNotFound, "PAYMENT_NOT_FOUND", "Payment receipt not found.", nil)
		case errors.Is(err, domain.ErrForbidden):
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "A valid session or signed receipt link is required.", nil)
		case errors.Is(err, domain.ErrPaymentInProgress):
			return writeError(c, fiber.StatusConflict, "RECEIPT_NOT_READY", "Receipt is only available after payment confirmation.", nil)
		default:
			return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load payment receipt.", nil)
		}
	}

	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		token = h.sessionMgr.GenerateReceiptToken(p.ID)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"transactionId":   p.ID,
		"orderId":         p.OrderID,
		"itemName":        o.ItemName,
		"items":           nonNilOrderItems(o.Items),
		"status":          p.Status,
		"amountMinor":     p.AmountMinor,
		"currency":        p.Currency,
		"cardholderName":  p.CardholderName,
		"email":           p.Email,
		"cardBrand":       p.CardBrand,
		"cardLast4":       p.CardLast4,
		"updatedAt":       p.UpdatedAt,
		"pdfDownloadPath": fmt.Sprintf("/api/v1/payments/%s/receipt.pdf?token=%s", url.PathEscape(p.ID), url.QueryEscape(token)),
	})
}

// DownloadPaymentReceiptPDF handles GET /api/v1/payments/:id/receipt.pdf (cookie OR signed token).
func (h *Handler) DownloadPaymentReceiptPDF(c *fiber.Ctx) error {
	paymentID := strings.TrimSpace(c.Params("id"))
	if paymentID == "" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_ID", "Payment ID is required.", nil)
	}

	p, o, err := h.authorizeReceiptAccess(c, paymentID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return writeError(c, fiber.StatusNotFound, "PAYMENT_NOT_FOUND", "Payment receipt not found.", nil)
		case errors.Is(err, domain.ErrForbidden):
			return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "A valid session or signed receipt link is required.", nil)
		case errors.Is(err, domain.ErrPaymentInProgress):
			return writeError(c, fiber.StatusConflict, "RECEIPT_NOT_READY", "PDF receipt is only available after payment confirmation.", nil)
		default:
			return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to generate PDF receipt.", nil)
		}
	}

	pdfItems := make([]receipt.ReceiptItem, 0, len(o.Items))
	for _, it := range o.Items {
		pdfItems = append(pdfItems, receipt.ReceiptItem{
			Name:            it.Name,
			Quantity:        it.Quantity,
			LineAmountMinor: it.LineAmountMinor,
		})
	}
	pdfBytes := receipt.GenerateReceiptPDF(receipt.ReceiptData{
		TransactionID:  p.ID,
		OrderID:        p.OrderID,
		ItemName:       o.ItemName,
		Items:          pdfItems,
		AmountMinor:    p.AmountMinor,
		Currency:       p.Currency,
		CardholderName: p.CardholderName,
		Email:          p.Email,
		CardBrand:      p.CardBrand,
		CardLast4:      p.CardLast4,
		Status:         string(p.Status),
		ConfirmedAt:    p.UpdatedAt,
	})

	shortID := p.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	c.Set("Content-Type", "application/pdf")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="receipt-%s.pdf"`, shortID))
	return c.Status(fiber.StatusOK).Send(pdfBytes)
}

// SendReceiptEmail handles POST /api/v1/payments/:id/receipt/email (owner session required).
func (h *Handler) SendReceiptEmail(c *fiber.Ctx) error {
	ownerHash, err := h.sessionMgr.VerifyGuestSession(c.Cookies(auth.GuestCookieName))
	if err != nil {
		return writeError(c, fiber.StatusUnauthorized, "SESSION_REQUIRED", "A valid checkout session is required.", nil)
	}

	paymentID := strings.TrimSpace(c.Params("id"))
	if paymentID == "" {
		return writeError(c, fiber.StatusBadRequest, "INVALID_ID", "Payment ID is required.", nil)
	}

	p, err := h.repo.GetPaymentByID(c.UserContext(), paymentID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return writeError(c, fiber.StatusNotFound, "PAYMENT_NOT_FOUND", "Payment not found.", nil)
		}
		return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load payment.", nil)
	}
	if p.OwnerSessionHash != ownerHash {
		return writeError(c, fiber.StatusForbidden, "FORBIDDEN", "You do not have access to this payment.", nil)
	}
	if p.Status != domain.PaymentStatusSucceeded {
		return writeError(c, fiber.StatusConflict, "RECEIPT_NOT_READY", "Receipt email can only be sent after payment confirmation.", nil)
	}

	o, err := h.repo.GetOrderByID(c.UserContext(), p.OrderID)
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load order details.", nil)
	}

	token := h.sessionMgr.GenerateReceiptToken(p.ID)
	baseURL := h.resolvePublicBaseURL(c)
	receiptPath := fmt.Sprintf("/receipt/%s?token=%s", url.PathEscape(p.ID), url.QueryEscape(token))
	pdfPath := fmt.Sprintf("/api/v1/payments/%s/receipt.pdf?token=%s", url.PathEscape(p.ID), url.QueryEscape(token))
	receiptURL := receiptPath
	pdfURL := pdfPath
	if baseURL != "" {
		receiptURL = baseURL + receiptPath
		pdfURL = baseURL + pdfPath
	}

	maskedCard := "Card payment"
	if p.CardBrand != nil && p.CardLast4 != nil {
		maskedCard = fmt.Sprintf("%s **** %s", strings.ToUpper(*p.CardBrand), *p.CardLast4)
	}

	mode := "preview"
	if h.mailSender != nil {
		m, sendErr := h.mailSender.SendReceipt(c.UserContext(), mailer.ReceiptEmail{
			To:             p.Email,
			CardholderName: p.CardholderName,
			TransactionID:  p.ID,
			ItemName:       orderItemsEmailSummary(o.Items, o.ItemName),
			AmountMinor:    p.AmountMinor,
			MaskedCard:     maskedCard,
			ReceiptURL:     receiptURL,
			PDFURL:         pdfURL,
		})
		if sendErr != nil {
			return writeError(c, fiber.StatusBadGateway, "EMAIL_SEND_FAILED", "Unable to send receipt email right now. You can still download the PDF directly.", nil)
		}
		mode = m
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"sent":         true,
		"deliveryMode": mode,
		"recipient":    p.Email,
		"receiptUrl":   receiptURL,
		"pdfUrl":       pdfURL,
	})
}

func nonNilOrderItems(items []domain.OrderItem) []domain.OrderItem {
	if items == nil {
		return []domain.OrderItem{}
	}
	return items
}

func orderItemsEmailSummary(items []domain.OrderItem, fallback string) string {
	if len(items) == 0 {
		return fallback
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		if it.Quantity > 1 {
			parts = append(parts, fmt.Sprintf("%s x%d", it.Name, it.Quantity))
		} else {
			parts = append(parts, it.Name)
		}
	}
	return strings.Join(parts, ", ")
}

func (h *Handler) resolvePublicBaseURL(c *fiber.Ctx) string {
	if h.appPublicURL != "" {
		return h.appPublicURL
	}
	if origin := strings.TrimRight(strings.TrimSpace(c.Get("Origin")), "/"); origin != "" {
		return origin
	}
	return ""
}

func decodeStrictJSON(body []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing data after JSON object")
	}
	return nil
}

func writeError(c *fiber.Ctx, status int, code, message string, fields map[string]string) error {
	errObj := fiber.Map{
		"code":    code,
		"message": message,
	}
	if len(fields) > 0 {
		errObj["fields"] = fields
	}
	return c.Status(status).JSON(fiber.Map{"error": errObj})
}
