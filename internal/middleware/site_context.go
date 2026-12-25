package middleware

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

const HeaderSiteID = "X-Site-ID"

// UserSiteState menyimpan status site dan scope version terkini user dari DB.
type UserSiteState struct {
	UserID       string
	SiteID       *string
	ScopeVersion int
	IsActive     bool
}

// SiteInfo menyimpan metadata minimal site yang dibutuhkan oleh SiteContextMiddleware.
type SiteInfo struct {
	ID       string
	Code     string
	Name     string
	IsActive bool
}

// SiteContextResolver adalah kontrak lookup ringan untuk memvalidasi scope site request.
type SiteContextResolver interface {
	GetUserSiteState(ctx context.Context, userID string) (*UserSiteState, error)
	GetSiteByID(ctx context.Context, siteID string) (*SiteInfo, error)
	GetDefaultSite(ctx context.Context) (*SiteInfo, error)
}

type cachedUserEntry struct {
	state     *UserSiteState
	expiresAt time.Time
}

type cachedSiteEntry struct {
	site      *SiteInfo
	expiresAt time.Time
}

// CachedSiteContextResolver membungkus SiteContextResolver dengan cache in-memory ber-TTL pendek
// yang dapat diinvalidasi seketika saat TransferUserSite atau mutasi status site.
type CachedSiteContextResolver struct {
	base    SiteContextResolver
	ttl     time.Duration
	mu      sync.RWMutex
	users   map[string]cachedUserEntry
	sites   map[string]cachedSiteEntry
	defSite cachedSiteEntry
}

// NewCachedSiteContextResolver membuat resolver ber-cache (default TTL 30 detik).
func NewCachedSiteContextResolver(base SiteContextResolver, ttl time.Duration) *CachedSiteContextResolver {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	return &CachedSiteContextResolver{
		base:  base,
		ttl:   ttl,
		users: make(map[string]cachedUserEntry),
		sites: make(map[string]cachedSiteEntry),
	}
}

func (c *CachedSiteContextResolver) InvalidateUser(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.users, strings.TrimSpace(userID))
}

func (c *CachedSiteContextResolver) InvalidateSite(siteID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sites, strings.TrimSpace(siteID))
	c.defSite = cachedSiteEntry{}
}

func (c *CachedSiteContextResolver) GetUserSiteState(ctx context.Context, userID string) (*UserSiteState, error) {
	now := time.Now()
	c.mu.RLock()
	if entry, ok := c.users[userID]; ok && now.Before(entry.expiresAt) {
		cp := *entry.state
		if entry.state.SiteID != nil {
			s := *entry.state.SiteID
			cp.SiteID = &s
		}
		c.mu.RUnlock()
		return &cp, nil
	}
	c.mu.RUnlock()

	state, err := c.base.GetUserSiteState(ctx, userID)
	if err != nil {
		return nil, err
	}
	cp := *state
	if state.SiteID != nil {
		s := *state.SiteID
		cp.SiteID = &s
	}

	c.mu.Lock()
	c.users[userID] = cachedUserEntry{state: &cp, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()

	out := cp
	if cp.SiteID != nil {
		s := *cp.SiteID
		out.SiteID = &s
	}
	return &out, nil
}

func (c *CachedSiteContextResolver) GetSiteByID(ctx context.Context, siteID string) (*SiteInfo, error) {
	now := time.Now()
	c.mu.RLock()
	if entry, ok := c.sites[siteID]; ok && now.Before(entry.expiresAt) {
		cp := *entry.site
		c.mu.RUnlock()
		return &cp, nil
	}
	c.mu.RUnlock()

	info, err := c.base.GetSiteByID(ctx, siteID)
	if err != nil {
		return nil, err
	}
	cp := *info

	c.mu.Lock()
	c.sites[siteID] = cachedSiteEntry{site: &cp, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()

	out := cp
	return &out, nil
}

func (c *CachedSiteContextResolver) GetDefaultSite(ctx context.Context) (*SiteInfo, error) {
	now := time.Now()
	c.mu.RLock()
	if c.defSite.site != nil && now.Before(c.defSite.expiresAt) {
		cp := *c.defSite.site
		c.mu.RUnlock()
		return &cp, nil
	}
	c.mu.RUnlock()

	info, err := c.base.GetDefaultSite(ctx)
	if err != nil {
		return nil, err
	}
	cp := *info

	c.mu.Lock()
	c.defSite = cachedSiteEntry{site: &cp, expiresAt: now.Add(c.ttl)}
	c.sites[cp.ID] = cachedSiteEntry{site: &cp, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()

	out := cp
	return &out, nil
}

// SiteContextMiddleware menegakkan isolasi site_id, validasi scope_version, dan status aktif site
// untuk setiap request terautentikasi (PRD §7.4).
func SiteContextMiddleware(resolver SiteContextResolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		if resolver == nil {
			response.Error(c, http.StatusInternalServerError, "Resolver konteks site belum dikonfigurasi", nil)
			c.Abort()
			return
		}

		userID := GetUserID(c)
		if userID == "" {
			response.Error(c, http.StatusUnauthorized, "Identitas pengguna tidak ditemukan pada sesi", nil)
			c.Abort()
			return
		}

		ctx := c.Request.Context()
		userState, err := resolver.GetUserSiteState(ctx, userID)
		if err != nil || userState == nil || !userState.IsActive {
			response.Error(c, http.StatusUnauthorized, "Sesi pengguna tidak aktif atau tidak ditemukan", nil)
			c.Abort()
			return
		}

		claimScopeVersion := GetScopeVersion(c)
		if claimScopeVersion != userState.ScopeVersion {
			response.Error(c, http.StatusUnauthorized, "Sesi tidak berlaku karena perubahan site atau hak akses, silakan login ulang", nil)
			c.Abort()
			return
		}

		role := GetUserRole(c)
		isAdmin := strings.EqualFold(role, "ADMIN")
		headerSiteID := strings.TrimSpace(c.GetHeader(HeaderSiteID))

		var activeSite *SiteInfo
		if isAdmin {
			if headerSiteID != "" {
				site, err := resolver.GetSiteByID(ctx, headerSiteID)
				if err != nil || site == nil {
					response.Error(c, http.StatusBadRequest, "Site yang dipilih pada header X-Site-ID tidak ditemukan", nil)
					c.Abort()
					return
				}
				activeSite = site
			} else if userState.SiteID != nil && strings.TrimSpace(*userState.SiteID) != "" {
				if site, err := resolver.GetSiteByID(ctx, strings.TrimSpace(*userState.SiteID)); err == nil && site != nil {
					activeSite = site
				}
			}
			if activeSite == nil {
				site, err := resolver.GetDefaultSite(ctx)
				if err != nil || site == nil {
					response.Error(c, http.StatusInternalServerError, "Site default tidak ditemukan", nil)
					c.Abort()
					return
				}
				activeSite = site
			}
		} else {
			if userState.SiteID == nil || strings.TrimSpace(*userState.SiteID) == "" {
				response.Error(c, http.StatusForbidden, "Akun pengguna belum ditugaskan ke rumah sakit / site mana pun", nil)
				c.Abort()
				return
			}
			assignedSiteID := strings.TrimSpace(*userState.SiteID)
			if headerSiteID != "" && headerSiteID != assignedSiteID {
				response.Error(c, http.StatusForbidden, "Akses lintas site ditolak", nil)
				c.Abort()
				return
			}

			site, err := resolver.GetSiteByID(ctx, assignedSiteID)
			if err != nil || site == nil || !site.IsActive {
				response.Error(c, http.StatusForbidden, "Rumah sakit / site Anda sedang non-aktif atau tidak ditemukan", nil)
				c.Abort()
				return
			}
			activeSite = site
		}

		scope := sitecontext.Scope{
			SiteID:   activeSite.ID,
			SiteCode: activeSite.Code,
			IsAdmin:  isAdmin,
		}
		c.Request = c.Request.WithContext(sitecontext.WithScope(ctx, scope))
		c.Set(ContextSiteID, activeSite.ID)
		c.Set(ContextSiteCode, activeSite.Code)
		c.Next()
	}
}
