package middleware

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
)

const MaxClientJSONBodyBytes = 16 * 1024

// SecurityHeaders sets baseline API security headers on all responses.
func SecurityHeaders() fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		return c.Next()
	}
}

// NoStore enforces Cache-Control: no-store on sensitive checkout, payment, and admin endpoints.
func NoStore() fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set("Cache-Control", "no-store")
		c.Set("Pragma", "no-cache")
		return c.Next()
	}
}

// RequireJSONAndBodyLimit enforces Content-Type: application/json (when body present or required)
// and a strict 16KB body limit on browser JSON endpoints.
func RequireJSONAndBodyLimit(maxBytes int, bodyRequired bool) fiber.Handler {
	if maxBytes <= 0 {
		maxBytes = MaxClientJSONBodyBytes
	}
	return func(c *fiber.Ctx) error {
		if len(c.Body()) > maxBytes {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "PAYLOAD_TOO_LARGE",
					"message": "Request body exceeds allowed size limit.",
				},
			})
		}
		if bodyRequired || len(c.Body()) > 0 {
			ct := strings.ToLower(strings.TrimSpace(c.Get("Content-Type")))
			if !strings.HasPrefix(ct, "application/json") {
				return c.Status(fiber.StatusUnsupportedMediaType).JSON(fiber.Map{
					"error": fiber.Map{
						"code":    "UNSUPPORTED_MEDIA_TYPE",
						"message": "Content-Type must be application/json.",
					},
				})
			}
		}
		return c.Next()
	}
}

// OriginCheck validates Origin or Referer on browser state-changing POST requests against allowed origins or same-host.
func OriginCheck(allowedOrigins []string) fiber.Handler {
	allowedSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		clean := strings.TrimRight(strings.ToLower(strings.TrimSpace(o)), "/")
		if clean != "" {
			allowedSet[clean] = struct{}{}
		}
	}

	return func(c *fiber.Ctx) error {
		if c.Method() != fiber.MethodPost && c.Method() != fiber.MethodPut && c.Method() != fiber.MethodDelete {
			return c.Next()
		}

		origin := strings.TrimRight(strings.ToLower(strings.TrimSpace(c.Get("Origin"))), "/")
		if origin == "" {
			if ref := strings.TrimSpace(c.Get("Referer")); ref != "" {
				if parsed, err := url.Parse(ref); err == nil && parsed.Scheme != "" && parsed.Host != "" {
					origin = strings.ToLower(parsed.Scheme + "://" + parsed.Host)
				}
			}
		}

		// Non-browser server-to-server/test requests without Origin or Referer are allowed if no browser origin is spoofed.
		if origin == "" {
			return c.Next()
		}

		if _, ok := allowedSet[origin]; ok {
			return c.Next()
		}

		// Also allow exact same-host origin (supports Next.js same-origin rewrite proxy).
		if parsed, err := url.Parse(origin); err == nil {
			reqHost := strings.ToLower(strings.TrimSpace(c.Hostname()))
			if reqHost != "" && strings.EqualFold(parsed.Host, reqHost) {
				return c.Next()
			}
			// Check X-Forwarded-Host ONLY when behind a trusted proxy.
			if c.IsProxyTrusted() {
				fwdHost := strings.ToLower(strings.TrimSpace(c.Get("X-Forwarded-Host")))
				if fwdHost != "" && strings.EqualFold(parsed.Host, fwdHost) {
					return c.Next()
				}
			}
		}

		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": fiber.Map{
				"code":    "INVALID_ORIGIN",
				"message": "Request origin is not permitted.",
			},
		})
	}
}

// RedactingLogger logs only safe request metadata (method, path, status, latency) without bodies, headers, tokens, or PII.
func RedactingLogger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		latency := time.Since(start)
		status := c.Response().StatusCode()
		if err != nil {
			if fe, ok := err.(*fiber.Error); ok {
				status = fe.Code
			} else {
				status = fiber.StatusInternalServerError
			}
		}
		log.Printf("http method=%s path=%s status=%d latency_ms=%d", c.Method(), c.Path(), status, latency.Milliseconds())
		return err
	}
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

const maxRateLimitBuckets = 10000

// RateLimiter provides a bounded in-memory per-IP fixed-window rate limiter (excluded from Stripe webhook route).
// Relies strictly on Fiber's trusted-proxy-aware c.IP() and route pattern c.Route().Path to prevent header/path spoofing and OOM.
func RateLimiter(maxPerMin int) fiber.Handler {
	if maxPerMin <= 0 {
		maxPerMin = 60
	}
	var (
		mu          sync.Mutex
		buckets     = make(map[string]*rateEntry)
		lastPruneAt = time.Now()
	)
	return func(c *fiber.Ctx) error {
		ip := c.IP()
		routePath := c.Path()
		if r := c.Route(); r != nil && r.Path != "" {
			routePath = r.Path
		}
		key := ip + "|" + routePath
		now := time.Now()

		mu.Lock()
		if now.Sub(lastPruneAt) >= time.Minute || len(buckets) >= maxRateLimitBuckets {
			for k, v := range buckets {
				if now.After(v.resetAt) {
					delete(buckets, k)
				}
			}
			if len(buckets) >= maxRateLimitBuckets {
				clear(buckets)
			}
			lastPruneAt = now
		}

		entry, exists := buckets[key]
		if !exists || now.After(entry.resetAt) {
			entry = &rateEntry{count: 1, resetAt: now.Add(time.Minute)}
			buckets[key] = entry
			mu.Unlock()
			return c.Next()
		}
		entry.count++
		remaining := entry.resetAt.Sub(now)
		over := entry.count > maxPerMin
		mu.Unlock()

		if over {
			retrySecs := int(remaining.Seconds())
			if retrySecs < 1 {
				retrySecs = 1
			}
			c.Set("Retry-After", fmt.Sprintf("%d", retrySecs))
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    "RATE_LIMIT_EXCEEDED",
					"message": "Too many requests. Please wait a moment and try again.",
				},
			})
		}
		return c.Next()
	}
}
