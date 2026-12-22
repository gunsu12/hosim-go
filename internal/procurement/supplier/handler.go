package supplier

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
	"hosim-go/internal/procurement"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP master supplier.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler supplier.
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
		CorrelationID: c.GetHeader("X-Correlation-ID"),
	})
}

// RegisterRoutes mendaftarkan rute /procurement/suppliers dan /procurement/supplier-items pada router terproteksi.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	g := router.Group("/procurement/suppliers")
	{
		g.GET("", middleware.RequireAnyPermission("procurement:supplier:read", "finance:payable:read", "finance:payment:read", "finance:payment:create", "finance:payment:update"), h.List)
		g.POST("", middleware.RequirePermission("procurement:supplier:create"), h.Create)
		g.GET("/:id", middleware.RequireAnyPermission("procurement:supplier:read", "finance:payable:read", "finance:payment:read", "finance:payment:create", "finance:payment:update"), h.GetByID)
		g.PUT("/:id", middleware.RequirePermission("procurement:supplier:update"), h.Update)
		g.DELETE("/:id", middleware.RequirePermission("procurement:supplier:delete"), h.Delete)
	}

	si := router.Group("/procurement/supplier-items")
	{
		si.GET("", middleware.RequirePermission("procurement:supplier:read"), h.ListSupplierItems)
		si.POST("", middleware.RequirePermission("procurement:supplier:create"), h.CreateSupplierItem)
		si.GET("/:id", middleware.RequirePermission("procurement:supplier:read"), h.GetSupplierItemByID)
		si.PUT("/:id", middleware.RequirePermission("procurement:supplier:update"), h.UpdateSupplierItem)
		si.DELETE("/:id", middleware.RequirePermission("procurement:supplier:delete"), h.DeleteSupplierItem)
	}
}

// List mengambil daftar pemasok terpaginasi.
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	params := ListParams{
		Search: strings.TrimSpace(c.Query("search")),
		Page:   page,
		Limit:  limit,
	}
	if st := strings.TrimSpace(c.Query("supplier_type")); st != "" {
		t := SupplierType(strings.ToUpper(st))
		if t.IsValid() {
			params.SupplierType = &t
		}
	}
	if act := strings.TrimSpace(c.Query("is_active")); act != "" {
		if b, err := strconv.ParseBool(act); err == nil {
			params.IsActive = &b
		}
	}

	rows, total, err := h.service.List(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar supplier berhasil diambil", rows, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

// Create mendaftarkan pemasok baru.
func (h *Handler) Create(c *gin.Context) {
	var req CreateSupplierRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}

	res, err := h.service.Create(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Supplier berhasil dibuat", res)
}

// GetByID mengambil detail pemasok berdasarkan ID.
func (h *Handler) GetByID(c *gin.Context) {
	res, err := h.service.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail supplier berhasil diambil", res)
}

// Update memperbarui data pemasok.
func (h *Handler) Update(c *gin.Context) {
	var req UpdateSupplierRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}

	res, err := h.service.Update(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Supplier berhasil diperbarui", res)
}

// Delete melakukan soft delete pada pemasok yang tidak memiliki PO aktif.
func (h *Handler) Delete(c *gin.Context) {
	if err := h.service.Delete(enrichAuditContext(c), c.Param("id"), getOperator(c)); err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Supplier berhasil dihapus", nil)
}

// ListSupplierItems mengambil daftar katalog harga item per supplier terpaginasi.
func (h *Handler) ListSupplierItems(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	params := SupplierItemListParams{
		SupplierID: strings.TrimSpace(c.Query("supplier_id")),
		ItemID:     strings.TrimSpace(c.Query("item_id")),
		Search:     strings.TrimSpace(c.Query("search")),
		Page:       page,
		Limit:      limit,
	}
	if pref := strings.TrimSpace(c.Query("is_preferred")); pref != "" {
		if b, err := strconv.ParseBool(pref); err == nil {
			params.IsPreferred = &b
		}
	}
	if act := strings.TrimSpace(c.Query("is_active")); act != "" {
		if b, err := strconv.ParseBool(act); err == nil {
			params.IsActive = &b
		}
	}

	rows, total, err := h.service.ListSupplierItems(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Katalog harga supplier item berhasil diambil", rows, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

// GetSupplierItemByID mengambil detail satu entri katalog harga supplier item.
func (h *Handler) GetSupplierItemByID(c *gin.Context) {
	res, err := h.service.GetSupplierItemByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail katalog harga supplier item berhasil diambil", res)
}

// CreateSupplierItem menambahkan katalog harga item baru dari supplier.
func (h *Handler) CreateSupplierItem(c *gin.Context) {
	var req UpsertSupplierItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request katalog harga supplier item tidak valid", nil)
		return
	}
	res, err := h.service.CreateSupplierItem(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Katalog harga supplier item berhasil ditambahkan", res)
}

// UpdateSupplierItem memperbarui entri katalog harga supplier item.
func (h *Handler) UpdateSupplierItem(c *gin.Context) {
	var req UpsertSupplierItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request katalog harga supplier item tidak valid", nil)
		return
	}
	res, err := h.service.UpdateSupplierItem(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Katalog harga supplier item berhasil diperbarui", res)
}

// DeleteSupplierItem menghapus lunak entri katalog harga supplier item.
func (h *Handler) DeleteSupplierItem(c *gin.Context) {
	if err := h.service.DeleteSupplierItem(enrichAuditContext(c), c.Param("id"), getOperator(c)); err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Katalog harga supplier item berhasil dihapus", nil)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrSupplierNotFound), errors.Is(err, ErrSupplierItemNotFound), errors.Is(err, procurement.ErrItemNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrSupplierCodeAlreadyExists), errors.Is(err, ErrSupplierHasActivePO), errors.Is(err, ErrDuplicateSupplierItem):
		response.Error(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, ErrInvalidSupplierInput), errors.Is(err, ErrInvalidDateFormat),
		errors.Is(err, ErrInvalidDiscountPercent), errors.Is(err, ErrInvalidMinOrderQty),
		errors.Is(err, ErrInvalidLeadTime), errors.Is(err, ErrInvalidUnitPrice):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, ErrInvalidSupplierType),
		errors.Is(err, ErrPBFLicenseRequired),
		errors.Is(err, ErrInvalidPaymentTerm),
		errors.Is(err, procurement.ErrAccountNotPostable),
		errors.Is(err, procurement.ErrInvalidAccountType),
		errors.Is(err, procurement.ErrItemInactive):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	default:
		log.Printf("[PROCUREMENT][SUPPLIER][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada layanan pengadaan", nil)
	}
}
