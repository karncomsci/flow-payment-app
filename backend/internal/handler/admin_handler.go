package handler

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/flow-payment-app/backend/internal/auth"
	"github.com/flow-payment-app/backend/internal/domain"
	"github.com/flow-payment-app/backend/internal/service"
	"github.com/gofiber/fiber/v2"
)

// AdminHandler exposes password-protected Admin inspection and test-mode data reset endpoints.
type AdminHandler struct {
	adminSvc     *service.AdminService
	sessionMgr   *auth.SessionManager
	secureCookie bool
}

// NewAdminHandler creates an AdminHandler.
func NewAdminHandler(adminSvc *service.AdminService, sessionMgr *auth.SessionManager, secureCookie bool) *AdminHandler {
	return &AdminHandler{
		adminSvc:     adminSvc,
		sessionMgr:   sessionMgr,
		secureCookie: secureCookie,
	}
}

type adminLoginRequest struct {
	Password string `json:"password"`
}

// Login handles POST /api/v1/admin/login.
func (h *AdminHandler) Login(c *fiber.Ctx) error {
	var req adminLoginRequest
	if err := decodeStrictJSON(c.Body(), &req); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Invalid login request body.", nil)
	}
	if req.Password == "" {
		return writeError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "Password is required.", map[string]string{"password": "Password is required."})
	}

	configured, valid := h.sessionMgr.VerifyAdminPassword(req.Password)
	if !configured {
		return writeError(c, fiber.StatusServiceUnavailable, "ADMIN_NOT_CONFIGURED", "Admin access is not configured.", nil)
	}
	if !valid {
		return writeError(c, fiber.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid admin password.", nil)
	}

	token, err := h.sessionMgr.GenerateAdminSession()
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "SESSION_ERROR", "Unable to start admin session.", nil)
	}

	c.Cookie(&fiber.Cookie{
		Name:     auth.AdminCookieName,
		Value:    token,
		Path:     "/",
		HTTPOnly: true,
		Secure:   h.secureCookie,
		SameSite: fiber.CookieSameSiteLaxMode,
		MaxAge:   int(auth.AdminSessionTTL.Seconds()),
		Expires:  time.Now().Add(auth.AdminSessionTTL),
	})

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"authenticated":    true,
		"canClearTestData": h.adminSvc.CanClearTestData(),
	})
}

// Logout handles POST /api/v1/admin/logout.
func (h *AdminHandler) Logout(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{
		Name:     auth.AdminCookieName,
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   h.secureCookie,
		SameSite: fiber.CookieSameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"authenticated": false})
}

// GetOverview handles GET /api/v1/admin/overview.
func (h *AdminHandler) GetOverview(c *fiber.Ctx) error {
	if err := h.sessionMgr.VerifyAdminSession(c.Cookies(auth.AdminCookieName)); err != nil {
		return writeError(c, fiber.StatusUnauthorized, "ADMIN_AUTH_REQUIRED", "Admin authentication is required.", nil)
	}

	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			return writeError(c, fiber.StatusBadRequest, "INVALID_QUERY", "limit must be between 1 and 200.", nil)
		}
		limit = v
	}

	overview, err := h.adminSvc.GetOverview(c.UserContext(), domain.AdminFilter{
		Status: c.Query("status"),
		Query:  c.Query("q"),
		Limit:  limit,
	})
	if err != nil {
		return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load admin overview.", nil)
	}
	return c.Status(fiber.StatusOK).JSON(overview)
}

type clearTestDataRequest struct {
	Confirm string `json:"confirm"`
}

// ClearTestData handles POST /api/v1/admin/clear-test-data.
func (h *AdminHandler) ClearTestData(c *fiber.Ctx) error {
	if err := h.sessionMgr.VerifyAdminSession(c.Cookies(auth.AdminCookieName)); err != nil {
		return writeError(c, fiber.StatusUnauthorized, "ADMIN_AUTH_REQUIRED", "Admin authentication is required.", nil)
	}

	var req clearTestDataRequest
	if err := decodeStrictJSON(c.Body(), &req); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Invalid confirmation payload.", nil)
	}

	result, err := h.adminSvc.ClearTestData(c.UserContext(), req.Confirm)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrClearTestDataForbidden):
			return writeError(c, fiber.StatusForbidden, "CLEAR_FORBIDDEN", "Clearing test data is disabled in production or live mode.", nil)
		case errors.Is(err, service.ErrInvalidClearConfirm):
			return writeError(c, fiber.StatusBadRequest, "INVALID_CONFIRMATION", "Confirmation must equal CLEAR_TEST_DATA.", nil)
		default:
			return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to clear test data.", nil)
		}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"cleared": result})
}

// DeleteTestOrders handles POST /api/v1/admin/delete-test-orders.
func (h *AdminHandler) DeleteTestOrders(c *fiber.Ctx) error {
	if err := h.sessionMgr.VerifyAdminSession(c.Cookies(auth.AdminCookieName)); err != nil {
		return writeError(c, fiber.StatusUnauthorized, "ADMIN_AUTH_REQUIRED", "Admin authentication is required.", nil)
	}

	var req struct {
		Confirm  string   `json:"confirm"`
		OrderIDs []string `json:"orderIds"`
	}
	if err := decodeStrictJSON(c.Body(), &req); err != nil {
		return writeError(c, fiber.StatusBadRequest, "INVALID_JSON", "Invalid deletion payload.", nil)
	}
	result, err := h.adminSvc.DeleteTestOrders(c.UserContext(), req.Confirm, req.OrderIDs)
	switch {
	case err == nil:
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"deleted": result})
	case errors.Is(err, service.ErrClearTestDataForbidden):
		return writeError(c, fiber.StatusForbidden, "CLEAR_FORBIDDEN", "Deleting test orders is disabled in production or live mode.", nil)
	case errors.Is(err, service.ErrInvalidClearConfirm):
		return writeError(c, fiber.StatusBadRequest, "INVALID_CONFIRMATION", "Confirmation must equal DELETE_TEST_ORDERS.", nil)
	case errors.Is(err, service.ErrInvalidTestOrderIDs):
		return writeError(c, fiber.StatusBadRequest, "INVALID_ORDER_IDS", "Select between 1 and 100 distinct order IDs.", nil)
	case errors.Is(err, domain.ErrNotFound):
		return writeError(c, fiber.StatusConflict, "ORDER_SELECTION_CHANGED", "One or more selected orders are no longer available. Refresh the list and try again.", nil)
	case errors.Is(err, domain.ErrPaymentInProgress):
		return writeError(c, fiber.StatusConflict, "PAYMENT_IN_PROGRESS", "A selected order has a payment in progress. Wait until it finishes or deselect that order.", nil)
	default:
		return writeError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Unable to delete test orders.", nil)
	}
}
