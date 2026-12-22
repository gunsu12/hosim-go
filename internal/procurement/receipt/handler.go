package receipt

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
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP Goods Receipt (GRN) dan Purchase Return.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler receipt.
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

// RegisterRoutes mendaftarkan rute /procurement/goods-receipts dan /procurement/returns.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	grns := router.Group("/procurement/goods-receipts")
	{
		grns.GET("", middleware.RequirePermission("procurement:receipt:read"), h.ListGRNs)
		grns.POST("", middleware.RequirePermission("procurement:receipt:create"), h.CreateGRNDraft)
		grns.PUT("/:id", middleware.RequireAnyPermission("procurement:receipt:update", "procurement:receipt:create"), h.UpdateGRNDraft)
		grns.POST("/direct-cash", middleware.RequirePermission("procurement:receipt:create"), h.CreateDirectCashGRNDraft)
		grns.POST("/donation", middleware.RequirePermission("procurement:receipt:create"), h.CreateDonationGRNDraft)
		grns.GET("/:id", middleware.RequirePermission("procurement:receipt:read"), h.GetGRNByID)
		grns.POST("/:id/post", middleware.RequirePermission("procurement:receipt:post"), h.PostGRN)
		grns.POST("/:id/cancel", middleware.RequirePermission("procurement:receipt:cancel"), h.CancelGRN)
	}

	rets := router.Group("/procurement/returns")
	{
		rets.GET("", middleware.RequirePermission("procurement:return:read"), h.ListReturns)
		rets.POST("", middleware.RequirePermission("procurement:return:create"), h.CreateReturnDraft)
		rets.GET("/:id", middleware.RequirePermission("procurement:return:read"), h.GetReturnByID)
		rets.POST("/:id/post", middleware.RequirePermission("procurement:return:post"), h.PostReturn)
		rets.POST("/:id/cancel", middleware.RequirePermission("procurement:return:cancel"), h.CancelReturn)
	}
}

func (h *Handler) ListGRNs(c *gin.Context) {
	params, page, limit := parseListParams(c)
	rows, total, err := h.service.ListGRNs(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar GRN berhasil diambil", rows, paginationMeta(page, limit, total))
}

func (h *Handler) CreateGRNDraft(c *gin.Context) {
	var req CreateGRNRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.CreateGRNDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf GRN berhasil dibuat", res)
}

func (h *Handler) UpdateGRNDraft(c *gin.Context) {
	var req UpdateGRNRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request pembaruan draf GRN tidak valid", nil)
		return
	}
	res, err := h.service.UpdateGRNDraft(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf GRN berhasil diperbarui", res)
}

// CreateDirectCashGRNDraft membuat draf Pembelian Tunai Langsung tanpa PO.
func (h *Handler) CreateDirectCashGRNDraft(c *gin.Context) {
	var req CreateDirectCashGRNRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request pembelian tunai tidak valid", nil)
		return
	}
	res, err := h.service.CreateDirectCashGRNDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf pembelian tunai berhasil dibuat", res)
}

// CreateDonationGRNDraft membuat draf Penerimaan Donasi / Hibah barang.
func (h *Handler) CreateDonationGRNDraft(c *gin.Context) {
	var req CreateDonationGRNRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request penerimaan donasi tidak valid", nil)
		return
	}
	res, err := h.service.CreateDonationGRNDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf penerimaan donasi berhasil dibuat", res)
}

func (h *Handler) GetGRNByID(c *gin.Context) {
	res, err := h.service.GetGRNByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail GRN berhasil diambil", res)
}

func (h *Handler) PostGRN(c *gin.Context) {
	var req PostDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	res, err := h.service.PostGRN(enrichAuditContext(c), c.Param("id"), req.IdempotencyKey, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "GRN berhasil diposting ke stok dan buku besar", res)
}

func (h *Handler) CancelGRN(c *gin.Context) {
	var req CancelDocumentRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CancelGRN(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf GRN berhasil dibatalkan", res)
}

func (h *Handler) ListReturns(c *gin.Context) {
	params, page, limit := parseListParams(c)
	rows, total, err := h.service.ListReturns(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar retur pembelian berhasil diambil", rows, paginationMeta(page, limit, total))
}

func (h *Handler) CreateReturnDraft(c *gin.Context) {
	var req CreateReturnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.CreateReturnDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf retur pembelian berhasil dibuat", res)
}

func (h *Handler) GetReturnByID(c *gin.Context) {
	res, err := h.service.GetReturnByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail retur pembelian berhasil diambil", res)
}

func (h *Handler) PostReturn(c *gin.Context) {
	var req PostDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	res, err := h.service.PostReturn(enrichAuditContext(c), c.Param("id"), req.IdempotencyKey, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Retur pembelian berhasil diposting", res)
}

func (h *Handler) CancelReturn(c *gin.Context) {
	var req CancelDocumentRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CancelReturn(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf retur pembelian berhasil dibatalkan", res)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrGRNNotFound),
		errors.Is(err, ErrGRNItemNotFound),
		errors.Is(err, ErrReturnNotFound),
		errors.Is(err, purchaseorder.ErrPONotFound),
		errors.Is(err, purchaseorder.ErrPOItemNotFound),
		errors.Is(err, supplier.ErrSupplierNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrGRNInvalidTransition),
		errors.Is(err, ErrReturnInvalidTransition),
		errors.Is(err, ErrGRNStorageRequired),
		errors.Is(err, ErrReturnAssetUnsupported),
		errors.Is(err, ErrProductLineCOAMissing),
		errors.Is(err, ErrOverInvoiceGRN),
		errors.Is(err, ErrGRNNotPostedForInvoice),
		errors.Is(err, ErrReturnGRNInvalid),
		errors.Is(err, ErrGRNNotMatchableForInvoice),
		errors.Is(err, purchaseorder.ErrPOOverReceive),
		errors.Is(err, purchaseorder.ErrPOOverReturn),
		errors.Is(err, purchaseorder.ErrPONotReceivable),
		errors.Is(err, procurement.ErrBatchAndExpiryRequired),
		errors.Is(err, procurement.ErrStorageNotReceivable),
		errors.Is(err, procurement.ErrInsufficientStockForReturn),
		errors.Is(err, procurement.ErrBatchNotFoundForReturn),
		errors.Is(err, procurement.ErrDuplicateIdempotencyKey),
		errors.Is(err, procurement.ErrAccountNotPostable),
		errors.Is(err, procurement.ErrInvalidAccountType):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, ErrGRNEmptyItems),
		errors.Is(err, ErrReturnEmptyItems),
		errors.Is(err, ErrReturnReasonRequired),
		errors.Is(err, ErrDonorNameRequired),
		errors.Is(err, ErrInvalidReceiptType),
		errors.Is(err, ErrInvalidAdditionalCost),
		errors.Is(err, ErrIdempotencyRequired),
		errors.Is(err, ErrInvalidQuantity),
		errors.Is(err, ErrInvalidDateFormat),
		errors.Is(err, procurement.ErrInvalidConversionFactor):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	default:
		log.Printf("[PROCUREMENT][RECEIPT][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada layanan pengadaan", nil)
	}
}

func parseListParams(c *gin.Context) (ListParams, int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	page, limit = normPage(page, limit)
	params := ListParams{
		Search:         strings.TrimSpace(c.Query("search")),
		SupplierID:     strings.TrimSpace(c.Query("supplier_id")),
		OnlyUninvoiced: c.Query("only_uninvoiced") == "true" || c.Query("only_uninvoiced") == "1",
		Page:           page,
		Limit:          limit,
	}
	if rt := strings.TrimSpace(c.Query("receipt_type")); rt != "" {
		r := ReceiptType(strings.ToUpper(rt))
		if r.IsValid() {
			params.ReceiptType = &r
		}
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := DocStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	return params, page, limit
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
