package site

import (
	"context"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"hosim-go/internal/audit"
	"hosim-go/internal/middleware"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menyediakan endpoint HTTP CRUD /sites khusus role ADMIN.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler Site.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func getOperator(c *gin.Context) string {
	if username := middleware.GetUsername(c); username != "" {
		return username
	}
	if uid := middleware.GetUserID(c); uid != "" {
		return uid
	}
	return "SYSTEM"
}

func enrichAuditContext(c *gin.Context) context.Context {
	principal := middleware.GetPrincipal(c)
	return audit.ContextWithActor(c.Request.Context(), audit.ActorInfo{
		ActorID:       principal.UserID,
		ActorUsername: principal.Username,
		ActorRole:     principal.Role,
		CorrelationID: strings.TrimSpace(c.GetHeader("X-Correlation-ID")),
	})
}

// RegisterRoutes mendaftarkan seluruh endpoint /sites (khusus ADMIN).
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	sites := router.Group("/sites")
	sites.Use(middleware.RequireRole("ADMIN"))
	{
		sites.GET("", middleware.RequirePermission("site:read"), h.List)
		sites.GET("/:id", middleware.RequirePermission("site:read"), h.GetByID)
		sites.POST("", middleware.RequirePermission("site:create"), h.Create)
		sites.PUT("/:id", middleware.RequirePermission("site:update"), h.Update)
		sites.DELETE("/:id", middleware.RequirePermission("site:delete"), h.Delete)
		sites.POST("/:id/clone-setup", middleware.RequirePermission("site:clone"), h.CloneSetup)
	}
}

func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var isActive *bool
	if raw := strings.TrimSpace(c.Query("is_active")); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "Parameter is_active tidak valid", nil)
			return
		}
		isActive = &b
	}

	rows, total, err := h.service.ListSites(c.Request.Context(), ListParams{
		Page:     page,
		Limit:    limit,
		Search:   strings.TrimSpace(c.Query("search")),
		SiteType: strings.TrimSpace(c.Query("site_type")),
		IsActive: isActive,
	})
	if err != nil {
		h.writeError(c, err, "gagal mengambil daftar site")
		return
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar rumah sakit / site berhasil diambil", rows, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

func (h *Handler) GetByID(c *gin.Context) {
	item, err := h.service.GetSiteByID(c.Request.Context(), strings.TrimSpace(c.Param("id")))
	if err != nil {
		h.writeError(c, err, "gagal mengambil detail site")
		return
	}
	response.Success(c, http.StatusOK, "Detail rumah sakit / site berhasil diambil", item)
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateSiteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	created, err := h.service.CreateSite(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.writeError(c, err, "gagal menambahkan site baru")
		return
	}
	response.Success(c, http.StatusCreated, "Rumah sakit / site berhasil dibuat", created)
}

func (h *Handler) Update(c *gin.Context) {
	var req UpdateSiteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	updated, err := h.service.UpdateSite(enrichAuditContext(c), strings.TrimSpace(c.Param("id")), req, getOperator(c))
	if err != nil {
		h.writeError(c, err, "gagal memperbarui site")
		return
	}
	response.Success(c, http.StatusOK, "Rumah sakit / site berhasil diperbarui", updated)
}

func (h *Handler) Delete(c *gin.Context) {
	if err := h.service.DeleteSite(enrichAuditContext(c), strings.TrimSpace(c.Param("id")), getOperator(c)); err != nil {
		h.writeError(c, err, "gagal menghapus site")
		return
	}
	response.Success(c, http.StatusOK, "Rumah sakit / site berhasil dihapus", nil)
}

func (h *Handler) CloneSetup(c *gin.Context) {
	var req CloneSetupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format payload clone setup tidak sesuai", nil)
		return
	}

	result, err := h.service.CloneSiteSetup(enrichAuditContext(c), strings.TrimSpace(c.Param("id")), req, getOperator(c))
	if err != nil {
		h.writeError(c, err, "gagal menyalin setup antar-site")
		return
	}
	response.Success(c, http.StatusOK, "Clone setup antar-site berhasil dijalankan", result)
}

func (h *Handler) writeError(c *gin.Context, err error, logMsg string) {
	switch {
	case errors.Is(err, context.Canceled):
		c.AbortWithStatus(499)
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(c, http.StatusGatewayTimeout, "Permintaan melebihi batas waktu", nil)
	case errors.Is(err, ErrSiteNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrSiteCodeAlreadyExists):
		response.Error(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, ErrInvalidSiteCode),
		errors.Is(err, ErrInvalidSiteType),
		errors.Is(err, ErrInvalidHospitalClass),
		errors.Is(err, ErrInvalidTimezone),
		errors.Is(err, ErrInvalidEmail),
		errors.Is(err, ErrNameRequired),
		errors.Is(err, ErrNameTooLong),
		errors.Is(err, ErrCloneSameSite),
		errors.Is(err, ErrCloneNothingSelected):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, ErrSiteCodeImmutable),
		errors.Is(err, ErrCannotDeleteDefaultSite),
		errors.Is(err, ErrCannotDeactivateDefault),
		errors.Is(err, ErrSiteHasDependencies),
		errors.Is(err, ErrCloneTargetInactive),
		errors.Is(err, ErrCloneMissingTargetCOA),
		errors.Is(err, ErrCloneMissingTargetCategory),
		errors.Is(err, ErrCloneMissingTargetProdLine):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	default:
		log.Printf("[SITE][ERROR] %s: %v", logMsg, err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal saat memproses data site", nil)
	}
}
