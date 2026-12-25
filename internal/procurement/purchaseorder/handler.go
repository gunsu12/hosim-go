package purchaseorder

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
	"hosim-go/internal/procurement/requisition"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP Purchase Order / Surat Pesanan.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler purchaseorder.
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

// RegisterRoutes mendaftarkan rute /procurement/purchase-orders.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	g := router.Group("/procurement/purchase-orders")
	{
		g.GET("", middleware.RequireAnyPermission("procurement:po:read", "procurement:receipt:create", "procurement:receipt:read"), h.List)
		g.POST("", middleware.RequirePermission("procurement:po:create"), h.CreateDraft)
		g.GET("/open-qty", middleware.RequireAnyPermission("procurement:po:read", "procurement:requisition:read", "inventory:read"), h.GetOpenPOQty)
		g.POST("/from-pr-workbench", middleware.RequirePermission("procurement:po:create"), h.CreateFromPRWorkbench)
		g.GET("/:id", middleware.RequireAnyPermission("procurement:po:read", "procurement:receipt:create", "procurement:receipt:read"), h.GetByID)
		g.PUT("/:id", middleware.RequirePermission("procurement:po:update"), h.UpdateDraft)
		g.POST("/:id/submit", middleware.RequirePermission("procurement:po:submit"), h.Submit)
		g.POST("/:id/approve", middleware.RequirePermission("procurement:po:approve"), h.Approve)
		g.POST("/:id/issue", middleware.RequirePermission("procurement:po:issue"), h.Issue)
		g.POST("/:id/close", middleware.RequirePermission("procurement:po:close"), h.CloseShort)
		g.POST("/:id/close-and-new", middleware.RequirePermission("procurement:po:close"), h.CloseAndNew)
		g.POST("/:id/cancel", middleware.RequirePermission("procurement:po:cancel"), h.Cancel)
	}
}

// List mengambil daftar PO terpaginasi.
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
		Search:     strings.TrimSpace(c.Query("search")),
		SupplierID: strings.TrimSpace(c.Query("supplier_id")),
		Page:       page,
		Limit:      limit,
	}
	if cat := strings.TrimSpace(c.Query("order_category")); cat != "" {
		oc := procurement.OrderCategory(strings.ToUpper(cat))
		if oc.IsValid() {
			params.OrderCategory = &oc
		}
	}
	if rawStatuses := c.QueryArray("status"); len(rawStatuses) > 0 {
		seen := make(map[POStatus]struct{})
		var valid []POStatus
		for _, raw := range rawStatuses {
			for _, part := range strings.Split(raw, ",") {
				s := POStatus(strings.ToUpper(strings.TrimSpace(part)))
				if !s.IsValid() {
					continue
				}
				if _, exists := seen[s]; exists {
					continue
				}
				seen[s] = struct{}{}
				valid = append(valid, s)
			}
		}
		if len(valid) == 1 {
			params.Status = &valid[0]
		} else if len(valid) > 1 {
			params.Statuses = valid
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
	response.SuccessWithMeta(c, http.StatusOK, "Daftar PO berhasil diambil", rows, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

// CreateDraft membuat draf PO / Surat Pesanan baru.
func (h *Handler) CreateDraft(c *gin.Context) {
	var req CreatePORequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.CreateDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf PO berhasil dibuat", res)
}

// GetByID mengambil detail PO.
func (h *Handler) GetByID(c *gin.Context) {
	res, err := h.service.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail PO berhasil diambil", res)
}

// UpdateDraft memperbarui draf PO berstatus DRAFT.
func (h *Handler) UpdateDraft(c *gin.Context) {
	var req UpdatePORequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.UpdateDraft(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf PO berhasil diperbarui", res)
}

// Submit mengajukan PO untuk persetujuan.
func (h *Handler) Submit(c *gin.Context) {
	res, err := h.service.Submit(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PO berhasil diajukan", res)
}

// Approve menyetujui PO.
func (h *Handler) Approve(c *gin.Context) {
	res, err := h.service.Approve(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PO berhasil disetujui", res)
}

// Issue menerbitkan PO / Surat Pesanan ke pemasok.
func (h *Handler) Issue(c *gin.Context) {
	res, err := h.service.Issue(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PO berhasil diterbitkan ke pemasok", res)
}

// CloseShort menutup sisa PO yang tidak akan dipenuhi lagi.
func (h *Handler) CloseShort(c *gin.Context) {
	var req ReasonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan penutupan wajib diisi", nil)
		return
	}
	res, err := h.service.CloseShort(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PO berhasil ditutup", res)
}

// Cancel membatalkan PO sebelum ada penerimaan barang.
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
	response.Success(c, http.StatusOK, "PO berhasil dibatalkan", res)
}

// GetOpenPOQty mengembalikan agregasi qty PO terbuka (base unit) per item untuk cek duplikasi order & smart reorder.
func (h *Handler) GetOpenPOQty(c *gin.Context) {
	var itemIDs []string
	for _, q := range c.QueryArray("item_ids") {
		for _, part := range strings.Split(q, ",") {
			if t := strings.TrimSpace(part); t != "" {
				itemIDs = append(itemIDs, t)
			}
		}
	}
	if single := strings.TrimSpace(c.Query("item_id")); single != "" {
		itemIDs = append(itemIDs, single)
	}
	if len(itemIDs) > 200 {
		response.Error(c, http.StatusBadRequest, "Maksimal 200 item per permintaan", nil)
		return
	}
	var storagePtr *string
	if sid := strings.TrimSpace(c.Query("storage_id")); sid != "" {
		storagePtr = &sid
	}
	res, err := h.service.GetOpenPOQtyByItems(c.Request.Context(), itemIDs, storagePtr)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Kuantitas PO terbuka berhasil diambil", res)
}

// CreateFromPRWorkbench mengonversi item PR disetujui menjadi beberapa Draft PO terpisah per supplier & kategori SP BPOM.
func (h *Handler) CreateFromPRWorkbench(c *gin.Context) {
	var req CreatePOFromWorkbenchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request konversi workbench PR tidak valid", nil)
		return
	}
	res, err := h.service.CreateFromPRWorkbench(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draft PO dari workbench PR berhasil dibuat", res)
}

// CloseAndNew menutup PO lama dan membuat Draft PO pengganti atas sisa kuantitas secara atomik.
func (h *Handler) CloseAndNew(c *gin.Context) {
	var req CloseAndNewPORequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request Close & New PO tidak valid", nil)
		return
	}
	res, err := h.service.CloseAndNew(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "PO lama ditutup dan Draft PO pengganti berhasil dibuat", res)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrPONotFound), errors.Is(err, ErrPOItemNotFound), errors.Is(err, supplier.ErrSupplierNotFound), errors.Is(err, requisition.ErrPRItemNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrPOMakerCheckerViolation),
		errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrPONotDraft),
		errors.Is(err, ErrPOInvalidTransition),
		errors.Is(err, ErrPOSupplierInactive),
		errors.Is(err, ErrPOCategoryMismatch),
		errors.Is(err, ErrPOPharmacistRequired),
		errors.Is(err, ErrPOHasReceipts),
		errors.Is(err, ErrPOOverReceive),
		errors.Is(err, ErrPOOverReturn),
		errors.Is(err, ErrPONotReceivable),
		errors.Is(err, requisition.ErrPRQtyExceeded),
		errors.Is(err, requisition.ErrPRNotApproved),
		errors.Is(err, requisition.ErrPRItemMismatch),
		errors.Is(err, procurement.ErrItemNotFound),
		errors.Is(err, procurement.ErrItemInactive),
		errors.Is(err, procurement.ErrItemNotPurchasable),
		errors.Is(err, procurement.ErrPurchaseUnitNotFound),
		errors.Is(err, procurement.ErrStorageNotFound),
		errors.Is(err, procurement.ErrStorageNotReceivable):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, ErrInvalidQuantity),
		errors.Is(err, ErrInvalidDateFormat),
		errors.Is(err, ErrPOEmptyItems),
		errors.Is(err, ErrPOInvalidCategory),
		errors.Is(err, ErrPOInvalidPriceOrDiscount),
		errors.Is(err, ErrPOInvalidAdditionalCost),
		errors.Is(err, ErrPOInvalidPaymentTerms),
		errors.Is(err, ErrPOInvalidEnum),
		errors.Is(err, ErrPOReasonRequired),
		errors.Is(err, supplier.ErrInvalidPaymentTerm),
		errors.Is(err, procurement.ErrInvalidConversionFactor):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	default:
		log.Printf("[PROCUREMENT][PO][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada layanan pengadaan", nil)
	}
}
