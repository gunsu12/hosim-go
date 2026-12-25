package storage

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
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler menyediakan endpoint HTTP master lokasi gudang/depo.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler storage dengan service & repository berbasis GORM.
func NewHandler(db *gorm.DB) *Handler {
	return &Handler{service: NewService(NewRepository(db))}
}

// NewHandlerWithRepo membuat instance Handler storage dengan Repository injeksi.
func NewHandlerWithRepo(repo Repository) *Handler {
	return &Handler{service: NewService(repo)}
}

// NewHandlerWithService membuat instance Handler storage dengan Service injeksi.
func NewHandlerWithService(svc Service) *Handler {
	return &Handler{service: svc}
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

func sanitizeCorrelationID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		isAllowed := isAlphaNum || ch == '-' || ch == '_' || ch == '.' || ch == ':'
		if !isAllowed {
			return ""
		}
	}
	return s
}

func enrichAuditContext(c *gin.Context) context.Context {
	principal := middleware.GetPrincipal(c)
	return audit.ContextWithActor(c.Request.Context(), audit.ActorInfo{
		ActorID:       principal.UserID,
		ActorUsername: principal.Username,
		ActorRole:     principal.Role,
		CorrelationID: sanitizeCorrelationID(c.GetHeader("X-Correlation-ID")),
	})
}

// RegisterRoutes mendaftarkan endpoint CRUD /storages pada router terproteksi.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	storages := router.Group("/storages")
	{
		storages.GET(
			"",
			middleware.RequireAnyPermission(
				"storage:read",
				"inventory:read",
				"inventory:distribution:read",
				"inventory:distribution:request",
				"inventory:distribution:manage",
				"inventory:distribution:confirm",
				"procurement:requisition:read",
				"procurement:po:read",
				"procurement:receipt:read",
				"procurement:return:read",
			),
			h.List,
		)
		storages.GET(
			"/:id",
			middleware.RequireAnyPermission(
				"storage:read",
				"inventory:read",
				"inventory:distribution:read",
			),
			h.GetByID,
		)
		storages.POST("", middleware.RequirePermission("storage:create"), h.Create)
		storages.PUT("/:id", middleware.RequirePermission("storage:update"), h.Update)
		storages.DELETE("/:id", middleware.RequirePermission("storage:delete"), h.Delete)
	}
}

// List mengembalikan daftar lokasi gudang/depo aktif terpaginasi.
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "200"))
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}

	excl, _ := strconv.ParseBool(strings.TrimSpace(c.Query("exclude_virtual")))
	rows, total, err := h.service.ListStorages(c.Request.Context(), ListParams{
		ExcludeVirtual: excl,
		StorageType:    strings.TrimSpace(c.Query("storage_type")),
		DepartementID:  strings.TrimSpace(c.Query("departement_id")),
		Search:         strings.TrimSpace(c.Query("search")),
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		h.writeError(c, err, "gagal mengambil daftar lokasi gudang")
		return
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar lokasi gudang berhasil diambil", rows, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

// GetByID mengembalikan detail satu lokasi gudang/depo.
func (h *Handler) GetByID(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	item, err := h.service.GetStorageByID(c.Request.Context(), id)
	if err != nil {
		h.writeError(c, err, "gagal mengambil detail lokasi gudang")
		return
	}
	response.Success(c, http.StatusOK, "Detail lokasi gudang berhasil diambil", item)
}

// Create membuat lokasi gudang/depo baru.
func (h *Handler) Create(c *gin.Context) {
	var req CreateStorageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	created, err := h.service.CreateStorage(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.writeError(c, err, "gagal menambahkan lokasi gudang")
		return
	}
	response.Success(c, http.StatusCreated, "Lokasi gudang/depo berhasil ditambahkan", created)
}

// Update memperbarui lokasi gudang/depo.
func (h *Handler) Update(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	var req UpdateStorageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	updated, err := h.service.UpdateStorage(enrichAuditContext(c), id, req, getOperator(c))
	if err != nil {
		h.writeError(c, err, "gagal memperbarui lokasi gudang")
		return
	}
	response.Success(c, http.StatusOK, "Lokasi gudang/depo berhasil diperbarui", updated)
}

// Delete menghapus (soft-delete) lokasi gudang/depo setelah seluruh guard terpenuhi.
func (h *Handler) Delete(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if err := h.service.DeleteStorage(enrichAuditContext(c), id, getOperator(c)); err != nil {
		h.writeError(c, err, "gagal menghapus lokasi gudang")
		return
	}
	response.Success(c, http.StatusOK, "Lokasi gudang/depo berhasil dihapus", nil)
}

func (h *Handler) writeError(c *gin.Context, err error, logMsg string) {
	switch {
	case errors.Is(err, context.Canceled):
		c.AbortWithStatus(499)
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(c, http.StatusGatewayTimeout, "Permintaan ke layanan gudang/depo melebihi batas waktu", nil)
	case errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrStorageNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrNameRequired),
		errors.Is(err, ErrNameTooLong),
		errors.Is(err, ErrLocationRequired),
		errors.Is(err, ErrLocationTooLong),
		errors.Is(err, ErrInvalidStorageType),
		errors.Is(err, ErrInvalidCapacity),
		errors.Is(err, ErrDepartmentNotFound),
		errors.Is(err, ErrParentNotFound),
		errors.Is(err, ErrInvalidVirtualStorageFlag):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, ErrCircularHierarchy),
		errors.Is(err, ErrStorageHasChildren),
		errors.Is(err, ErrStorageHasActiveStock),
		errors.Is(err, ErrStorageHasActiveDistribution),
		errors.Is(err, ErrStorageLinkedToServiceUnit),
		errors.Is(err, ErrProtectedVirtualStorage),
		errors.Is(err, ErrVirtualStorageAlreadyExists),
		errors.Is(err, ErrVirtualStorageTypeImmutable):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	default:
		log.Printf("[STORAGE][ERROR] %s: %v", logMsg, err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal saat memproses data gudang/depo", nil)
	}
}
