package http

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"hosim-go/internal/audit"
	"hosim-go/internal/finance/treasury"
	"hosim-go/internal/middleware"
	"hosim-go/pkg/jwt"

	"github.com/gin-gonic/gin"
)

func TestHandleErrorStatusMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{}

	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"unauthenticated", treasury.ErrUnauthenticated, http.StatusUnauthorized},
		{"not found", treasury.ErrPaymentNotFound, http.StatusNotFound},
		{"maker checker forbidden", treasury.ErrPaymentMakerCheckerViolation, http.StatusForbidden},
		{"voider cannot be poster forbidden", treasury.ErrPaymentVoiderCannotBePoster, http.StatusForbidden},
		{"duplicate idempotency conflict", treasury.ErrDuplicateIdempotencyKey, http.StatusConflict},
		{"concurrent modification conflict", treasury.ErrConcurrentModification, http.StatusConflict},
		{"invalid treasury account", treasury.ErrInvalidTreasuryAccount, http.StatusUnprocessableEntity},
		{"allocation exceeds available", treasury.ErrAllocationExceedsAvailable, http.StatusUnprocessableEntity},
		{"fiscal period not open", treasury.ErrFiscalPeriodNotOpen, http.StatusUnprocessableEntity},
		{"invalid precision bad request", treasury.ErrInvalidAmountPrecision, http.StatusBadRequest},
		{"invalid adjustment bad request", treasury.ErrInvalidPaymentAdjustment, http.StatusBadRequest},
		{"reason required bad request", treasury.ErrReasonRequired, http.StatusBadRequest},
		{"input too long bad request", treasury.ErrInputTooLong, http.StatusBadRequest},
		{"invalid query param bad request", treasury.ErrInvalidQueryParam, http.StatusBadRequest},
		{"context deadline exceeded", context.DeadlineExceeded, http.StatusGatewayTimeout},
		{"context canceled", context.Canceled, 499},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/finance/ap-payments", nil)
			h.handleError(c, tc.err)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}

	t.Run("internal error does not leak details", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/finance/ap-payments", nil)
		h.handleError(c, errors.New("pq: secret_table constraint failed"))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if strings.Contains(w.Body.String(), "secret_table") {
			t.Fatalf("response leaked internal SQL detail: %s", w.Body.String())
		}
	})
}

func TestActorFromContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("ignores raw headers and sanitizes correlation id", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/finance/ap-payments", bytes.NewBufferString(`{}`))
		req.Header.Set("X-User-ID", "spoofed-header-user")
		req.Header.Set("X-Actor", "spoofed-actor")
		req.Header.Set("X-Correlation-ID", "cid-\r\n"+strings.Repeat("x", 150))
		c.Request = req
		c.Set(middleware.ContextUserID, "uid-123")
		c.Set(middleware.ContextUsername, "real.user")
		c.Set(middleware.ContextUserRole, "FINANCE_STAFF")

		actor, ctx, err := actorFromContext(c)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if actor != "real.user" {
			t.Fatalf("expected actor 'real.user', got %q", actor)
		}
		info := audit.ResolveActor(ctx, "")
		if strings.ContainsAny(info.CorrelationID, "\r\n") {
			t.Fatalf("expected control chars stripped from correlation id, got %q", info.CorrelationID)
		}
		if n := utf8.RuneCountInString(info.CorrelationID); n != maxCorrelationIDRunes {
			t.Fatalf("expected correlation id len %d, got %d", maxCorrelationIDRunes, n)
		}
	})

	t.Run("rejects empty principal instead of falling back to SYSTEM", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/finance/ap-payments", bytes.NewBufferString(`{}`))
		if _, _, err := actorFromContext(c); !errors.Is(err, treasury.ErrUnauthenticated) {
			t.Fatalf("expected ErrUnauthenticated, got %v", err)
		}
	})
}

func TestRoutes_AuthRBACAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "test-secret-key-for-treasury-handler-tests-123456"

	r := gin.New()
	protected := r.Group("/api/v1")
	protected.Use(middleware.AuthMiddleware(secret))
	h := &Handler{}
	h.RegisterRoutes(protected)

	makeToken := func(perms []string) string {
		tok, err := jwt.GenerateAccessToken("u-1", "finance.user", "STAFF", perms, nil, secret, 5*time.Minute)
		if err != nil {
			t.Fatalf("GenerateAccessToken failed: %v", err)
		}
		return tok
	}

	t.Run("401 without token", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/finance/ap-payments", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("403 without required permission", func(t *testing.T) {
		tok := makeToken([]string{"finance:payable:read"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/finance/ap-payments", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", w.Code)
		}
	})

	t.Run("400 on cancel malformed JSON", func(t *testing.T) {
		tok := makeToken([]string{"finance:payment:cancel"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/finance/ap-payments/pv-1/cancel", bytes.NewBufferString(`{invalid-json`))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (body=%s)", w.Code, w.Body.String())
		}
	})

	t.Run("400 on invalid list query params", func(t *testing.T) {
		tok := makeToken([]string{"finance:payment:read"})
		urls := []string{
			"/api/v1/finance/ap-payments?status=BOGUS",
			"/api/v1/finance/ap-payments?payment_method=CRYPTO",
			"/api/v1/finance/ap-payments?page=abc",
			"/api/v1/finance/ap-payments?limit=0",
		}
		for _, u := range urls {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, u, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			r.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("url %s status = %d, want 400 (body=%s)", u, w.Code, w.Body.String())
			}
		}
	})

	t.Run("400 on create draft reference_number exceeding 100 chars", func(t *testing.T) {
		tok := makeToken([]string{"finance:payment:create"})
		body := `{"supplier_id":"sup-1","payment_date":"2026-12-15","payment_method":"BANK_TRANSFER","treasury_coa_code":"1113","reference_number":"` + strings.Repeat("X", 101) + `","allocations":[{"purchase_invoice_id":"inv-1","allocated_amount":"1000.00"}]}`
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/finance/ap-payments", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (body=%s)", w.Code, w.Body.String())
		}
	})
}
