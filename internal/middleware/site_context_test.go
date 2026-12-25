package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hosim-go/internal/middleware"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/jwt"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

type fakeSiteResolver struct {
	users   map[string]*middleware.UserSiteState
	sites   map[string]*middleware.SiteInfo
	defSite *middleware.SiteInfo
}

func (f *fakeSiteResolver) GetUserSiteState(_ context.Context, userID string) (*middleware.UserSiteState, error) {
	u, ok := f.users[userID]
	if !ok {
		return nil, errors.New("not found")
	}
	return u, nil
}

func (f *fakeSiteResolver) GetSiteByID(_ context.Context, siteID string) (*middleware.SiteInfo, error) {
	s, ok := f.sites[siteID]
	if !ok {
		return nil, errors.New("not found")
	}
	return s, nil
}

func (f *fakeSiteResolver) GetDefaultSite(_ context.Context) (*middleware.SiteInfo, error) {
	if f.defSite == nil {
		return nil, errors.New("no default")
	}
	return f.defSite, nil
}

func newSiteTestRouter(secret string, resolver middleware.SiteContextResolver) *gin.Engine {
	r := gin.New()
	api := r.Group("/api")
	api.Use(middleware.AuthMiddleware(secret), middleware.SiteContextMiddleware(resolver))
	api.GET("/whoami-site", func(c *gin.Context) {
		scope, _ := sitecontext.FromContext(c.Request.Context())
		response.Success(c, http.StatusOK, "OK", gin.H{
			"site_id":   scope.SiteID,
			"site_code": scope.SiteCode,
			"is_admin":  scope.IsAdmin,
		})
	})
	return r
}

func strPtr(s string) *string { return &s }

func TestSiteContextMiddleware(t *testing.T) {
	secret := "site-mw-secret"
	site1 := &middleware.SiteInfo{ID: "site-1", Code: "RS01", Name: "RS Satu", IsActive: true}
	site2 := &middleware.SiteInfo{ID: "site-2", Code: "RS02", Name: "RS Dua", IsActive: true}
	siteOff := &middleware.SiteInfo{ID: "site-off", Code: "RS99", Name: "RS Tutup", IsActive: false}

	resolver := &fakeSiteResolver{
		users: map[string]*middleware.UserSiteState{
			"usr-admin": {UserID: "usr-admin", SiteID: strPtr("site-1"), ScopeVersion: 1, IsActive: true},
			"usr-staff": {UserID: "usr-staff", SiteID: strPtr("site-1"), ScopeVersion: 2, IsActive: true},
			"usr-off":   {UserID: "usr-off", SiteID: strPtr("site-off"), ScopeVersion: 1, IsActive: true},
		},
		sites: map[string]*middleware.SiteInfo{
			"site-1":   site1,
			"site-2":   site2,
			"site-off": siteOff,
		},
		defSite: site1,
	}

	router := newSiteTestRouter(secret, resolver)

	t.Run("scope version mismatch returns 401", func(t *testing.T) {
		tok, _ := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
			UserID: "usr-staff", Username: "staf", Role: "STAFF", SiteID: strPtr("site-1"), ScopeVersion: 1,
		}, secret, time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/api/whoami-site", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("non-ADMIN cross-site X-Site-ID returns 403", func(t *testing.T) {
		tok, _ := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
			UserID: "usr-staff", Username: "staf", Role: "STAFF", SiteID: strPtr("site-1"), ScopeVersion: 2,
		}, secret, time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/api/whoami-site", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Site-ID", "site-2")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("non-ADMIN inactive site returns 403", func(t *testing.T) {
		tok, _ := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
			UserID: "usr-off", Username: "staf_off", Role: "STAFF", SiteID: strPtr("site-off"), ScopeVersion: 1,
		}, secret, time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/api/whoami-site", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d (%s)", w.Code, w.Body.String())
		}
	})

	t.Run("ADMIN can switch site via X-Site-ID", func(t *testing.T) {
		tok, _ := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
			UserID: "usr-admin", Username: "admin", Role: "ADMIN", SiteID: strPtr("site-1"), ScopeVersion: 1,
		}, secret, time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/api/whoami-site", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-Site-ID", "site-2")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"site_code":"RS02"`) {
			t.Fatalf("expected RS02 in body, got %s", w.Body.String())
		}
	})

	t.Run("ADMIN without header falls back to user/default site", func(t *testing.T) {
		tok, _ := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
			UserID: "usr-admin", Username: "admin", Role: "ADMIN", ScopeVersion: 1,
		}, secret, time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/api/whoami-site", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"site_code":"RS01"`) {
			t.Fatalf("expected RS01 in body, got %s", w.Body.String())
		}
	})

	t.Run("CachedSiteContextResolver invalidation", func(t *testing.T) {
		cached := middleware.NewCachedSiteContextResolver(resolver, time.Minute)
		st1, err := cached.GetUserSiteState(context.Background(), "usr-staff")
		if err != nil || st1.ScopeVersion != 2 {
			t.Fatalf("unexpected state: %+v, err=%v", st1, err)
		}
		resolver.users["usr-staff"].ScopeVersion = 3
		// Before invalidate, returns cached version 2
		stCached, _ := cached.GetUserSiteState(context.Background(), "usr-staff")
		if stCached.ScopeVersion != 2 {
			t.Fatalf("expected cached version 2, got %d", stCached.ScopeVersion)
		}
		cached.InvalidateUser("usr-staff")
		stFresh, _ := cached.GetUserSiteState(context.Background(), "usr-staff")
		if stFresh.ScopeVersion != 3 {
			t.Fatalf("expected fresh version 3 after invalidate, got %d", stFresh.ScopeVersion)
		}
	})
}
