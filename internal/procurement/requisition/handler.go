package requisition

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
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP Purchase Requisition.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler requisition.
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

// RegisterRoutes mendaftarkan rute /procurement/requisitions.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	g := router.Group("/procurement/requisitions")
	{
		g.GET("", middleware.RequirePermission("procurement:requisition:read"), h.List)
		g.POST("", middleware.RequirePermission("procurement:requisition:create"), h.CreateDraft)
		g.GET("/low-stock-suggestions", middleware.RequirePermission("procurement:requisition:read"), h.SuggestLowStock)
		g.GET("/reorder-suggestions", middleware.RequirePermission("procurement:requisition:read"), h.SuggestSmartReorder)
		g.GET("/approved-items", middleware.RequireAnyPermission("procurement:po:create", "procurement:requisition:read"), h.ListApprovedItemsForWorkbench)
		g.GET("/:id", middleware.RequirePermission("procurement:requisition:read"), h.GetByID)
		g.PUT("/:id", middleware.RequirePermission("procurement:requisition:update"), h.UpdateDraft)
		g.POST("/:id/submit", middleware.RequirePermission("procurement:requisition:submit"), h.Submit)
		g.POST("/:id/approve", middleware.RequirePermission("procurement:requisition:approve"), h.Approve)
		g.POST("/:id/items/:item_id/close", middleware.RequirePermission("procurement:requisition:approve"), h.CloseItem)
		g.POST("/:id/reject", middleware.RequirePermission("procurement:requisition:approve"), h.Reject)
		g.POST("/:id/cancel", middleware.RequirePermission("procurement:requisition:cancel"), h.Cancel)
	}
}

// List mengambil daftar PR terpaginasi.
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	page, limit = normPage(page, limit)

	params := ListParams{
		Search:       strings.TrimSpace(c.Query("search")),
		DepartmentID: strings.TrimSpace(c.Query("department_id")),
		Page:         page,
		Limit:        limit,
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := PRStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	if pr := strings.TrimSpace(c.Query("priority")); pr != "" {
		p := PRPriority(strings.ToUpper(pr))
		if p.IsValid() {
			params.Priority = &p
		}
	}

	rows, total, err := h.service.List(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar PR berhasil diambil", rows, paginationMeta(page, limit, total))
}

// SuggestLowStock mengembalikan saran pengadaan berdasarkan saldo di bawah min_stock.
func (h *Handler) SuggestLowStock(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	page, limit = normPage(page, limit)

	var storagePtr *string
	if st := strings.TrimSpace(c.Query("storage_id")); st != "" {
		storagePtr = &st
	}

	rows, total, err := h.service.SuggestLowStock(c.Request.Context(), procurement.LowStockFilter{
		StorageID: storagePtr,
		Page:      page,
		Limit:     limit,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Saran pengadaan stok menipis berhasil diambil", rows, paginationMeta(page, limit, total))
}

// CreateDraft membuat draf Purchase Requisition baru.
func (h *Handler) CreateDraft(c *gin.Context) {
	var req CreatePRRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.CreateDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf PR berhasil dibuat", res)
}

// GetByID mengambil detail PR beserta baris itemnya.
func (h *Handler) GetByID(c *gin.Context) {
	res, err := h.service.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail PR berhasil diambil", res)
}

// UpdateDraft memperbarui draf PR yang masih berstatus DRAFT.
func (h *Handler) UpdateDraft(c *gin.Context) {
	var req UpdatePRRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.UpdateDraft(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf PR berhasil diperbarui", res)
}

// Submit mengajukan PR untuk persetujuan.
func (h *Handler) Submit(c *gin.Context) {
	res, err := h.service.Submit(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PR berhasil diajukan", res)
}

// Approve menyetujui PR keseluruhan atau per baris item.
func (h *Handler) Approve(c *gin.Context) {
	var req ApprovePRRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "Format request persetujuan PR tidak valid", nil)
			return
		}
	}
	res, err := h.service.ApproveWithDecisions(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Persetujuan PR berhasil diproses", res)
}

// SuggestSmartReorder mengembalikan rekomendasi Re-Order Permintaan Pembelian sesuai formula MIN/MAKS & open PR/PO.
func (h *Handler) SuggestSmartReorder(c *gin.Context) {
	usageDays, _ := strconv.Atoi(c.DefaultQuery("usage_window_days", "30"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "200"))
	rows, err := h.service.SuggestSmartReorder(c.Request.Context(), SmartReorderQuery{
		StorageID:       strings.TrimSpace(c.Query("storage_id")),
		ProductLineID:   strings.TrimSpace(c.Query("product_line_id")),
		OrderCategory:   strings.TrimSpace(c.Query("order_category")),
		SupplierID:      strings.TrimSpace(c.Query("supplier_id")),
		Target:          strings.TrimSpace(c.DefaultQuery("target", "MAKS")),
		OnHandScope:     strings.TrimSpace(c.DefaultQuery("on_hand_scope", "LOCATION")),
		ShowMode:        strings.TrimSpace(c.DefaultQuery("show_mode", "NEEDED_ONLY")),
		UsageWindowDays: usageDays,
		Limit:           limit,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Rekomendasi re-order PR berhasil dihitung", rows)
}

// ListApprovedItemsForWorkbench mengembalikan antrian item PR disetujui untuk konversi menjadi Draft PO.
func (h *Handler) ListApprovedItemsForWorkbench(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	sortOnHand, _ := strconv.ParseBool(c.DefaultQuery("sort_by_on_hand", "true"))
	rows, total, err := h.service.ListApprovedItemsForWorkbench(c.Request.Context(), WorkbenchPRItemFilter{
		StorageID:     strings.TrimSpace(c.Query("storage_id")),
		ProductLineID: strings.TrimSpace(c.Query("product_line_id")),
		OrderCategory: strings.TrimSpace(c.Query("order_category")),
		PRNumber:      strings.TrimSpace(c.Query("pr_number")),
		SortByOnHand:  sortOnHand,
		Page:          page,
		Limit:         limit,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar item PR disetujui berhasil diambil", rows, paginationMeta(page, limit, total))
}

// CloseItem menutup sisa item PR yang tidak akan dilanjutkan ke PO.
func (h *Handler) CloseItem(c *gin.Context) {
	var req ClosePRItemRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "Format request tutup item PR tidak valid", nil)
			return
		}
	}
	res, err := h.service.CloseItem(enrichAuditContext(c), c.Param("id"), c.Param("item_id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Baris item PR berhasil ditutup", res)
}

// Reject menolak PR dengan alasan wajib.
func (h *Handler) Reject(c *gin.Context) {
	var req ReasonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan penolakan wajib diisi", nil)
		return
	}
	res, err := h.service.Reject(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PR berhasil ditolak", res)
}

// Cancel membatalkan PR yang masih DRAFT atau APPROVED tanpa PO aktif.
func (h *Handler) Cancel(c *gin.Context) {
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.Cancel(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PR berhasil dibatalkan", res)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrPRNotFound), errors.Is(err, ErrPRItemNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrPRMakerCheckerViolation),
		errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrPRNotDraft),
		errors.Is(err, ErrPRInvalidTransition),
		errors.Is(err, ErrPRAlreadyOrdered),
		errors.Is(err, ErrPRQtyExceeded),
		errors.Is(err, ErrPRNotApproved),
		errors.Is(err, ErrPRItemMismatch),
		errors.Is(err, ErrPRItemNotCloseable),
		errors.Is(err, procurement.ErrItemNotFound),
		errors.Is(err, procurement.ErrItemInactive),
		errors.Is(err, procurement.ErrItemNotPurchasable),
		errors.Is(err, procurement.ErrPurchaseUnitNotFound),
		errors.Is(err, procurement.ErrStorageNotFound),
		errors.Is(err, procurement.ErrStorageNotReceivable),
		errors.Is(err, procurement.ErrDepartmentNotFound):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, ErrInvalidPriority),
		errors.Is(err, ErrInvalidOrderCategory),
		errors.Is(err, ErrInvalidDiscountPercent),
		errors.Is(err, ErrInvalidApprovalDecisions),
		errors.Is(err, ErrInvalidQuantity),
		errors.Is(err, ErrPREmptyItems),
		errors.Is(err, ErrPRReasonRequired),
		errors.Is(err, ErrInvalidPrice),
		errors.Is(err, ErrInvalidDateFormat),
		errors.Is(err, procurement.ErrInvalidConversionFactor):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	default:
		log.Printf("[PROCUREMENT][REQUISITION][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada layanan pengadaan", nil)
	}
}

func normPage(page, limit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}

func paginationMeta(page, limit int, total int64) response.PaginationMeta {
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	return response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	}
}
