package sitecontext

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrSiteContextMissing = errors.New("konteks site aktif tidak ditemukan pada sesi")
	ErrCrossSiteForbidden = errors.New("akses lintas site tidak diizinkan")
	ErrSiteInactive       = errors.New("rumah sakit / site sedang tidak aktif atau tidak ditemukan")
)

type scopeContextKey struct{}

// Scope menyimpan konteks isolasi site aktif yang telah diverifikasi server-side.
type Scope struct {
	SiteID   string
	SiteCode string
	IsAdmin  bool
}

// WithScope menyisipkan Scope site ke dalam context.
func WithScope(ctx context.Context, scope Scope) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	scope.SiteID = strings.TrimSpace(scope.SiteID)
	scope.SiteCode = strings.TrimSpace(scope.SiteCode)
	return context.WithValue(ctx, scopeContextKey{}, scope)
}

// FromContext mengambil Scope site dari context jika tersedia.
func FromContext(ctx context.Context) (Scope, bool) {
	if ctx == nil {
		return Scope{}, false
	}
	scope, ok := ctx.Value(scopeContextKey{}).(Scope)
	if !ok {
		return Scope{}, false
	}
	return scope, true
}

// SiteIDFromContext mengembalikan site_id aktif atau string kosong jika tidak ada.
func SiteIDFromContext(ctx context.Context) string {
	if scope, ok := FromContext(ctx); ok {
		return scope.SiteID
	}
	return ""
}

// SiteCodeFromContext mengembalikan site_code aktif atau string kosong jika tidak ada.
func SiteCodeFromContext(ctx context.Context) string {
	if scope, ok := FromContext(ctx); ok {
		return scope.SiteCode
	}
	return ""
}

// RequireSiteID mengembalikan site_id aktif atau ErrSiteContextMissing jika kosong.
func RequireSiteID(ctx context.Context) (string, error) {
	if id := SiteIDFromContext(ctx); id != "" {
		return id, nil
	}
	return "", ErrSiteContextMissing
}
