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
	"hosim-go/internal/inventory"
	"hosim-go/internal/middleware"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/internal/sitecontext"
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
		grns.POST("/return-replacement", middleware.RequirePermission("procurement:receipt:create"), h.CreateReplacementGRNDraft)
		grns.GET("/:id", middleware.RequirePermission("procurement:receipt:read"), h.GetGRNByID)
		grns.POST("/:id/post", middleware.RequirePermission("procurement:receipt:post"), h.PostGRN)
		grns.POST("/:id/cancel", middleware.RequirePermission("procurement:receipt:cancel"), h.CancelGRN)
	}

	rets := router.Group("/procurement/returns")
	{
		rets.GET("", middleware.RequirePermission("procurement:return:read"), h.ListReturns)
		rets.POST("", middleware.RequirePermission("procurement:return:create"), h.CreateReturnDraft)
		rets.PUT("/:id", middleware.RequireAnyPermission("procurement:return:update", "procurement:return:create"), h.UpdateReturnDraft)
		rets.GET("/:id", middleware.RequirePermission("procurement:return:read"), h.GetReturnByID)
		rets.PATCH("/:id/credit-note", middleware.RequireAnyPermission("procurement:return:update", "procurement:return:create", "procurement:return:post"), h.UpdateReturnCreditNoteMeta)
		rets.POST("/:id/post", middleware.RequirePermission("procurement:return:post"), h.PostReturn)
		rets.POST("/:id/cancel", middleware.RequirePermission("procurement:return:cancel"), h.CancelReturn)
		rets.POST("/:id/refunds", middleware.RequireAnyPermission("procurement:return:refund", "procurement:return:post"), h.RecordReturnRefund)
		rets.POST("/:id/refunds/:refund_id/void", middleware.RequireAnyPermission("procurement:return:refund", "procurement:return:post"), h.VoidReturnRefund)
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

// CreateReplacementGRNDraft membuat draf penerimaan barang pengganti (tukar guling) atas Purchase Return.
func (h *Handler) CreateReplacementGRNDraft(c *gin.Context) {
	var req CreateReplacementGRNRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request penerimaan barang pengganti tidak valid", nil)
		return
	}
	res, err := h.service.CreateReplacementGRNDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf penerimaan barang pengganti berhasil dibuat", res)
}

// UpdateReturnCreditNoteMeta memperbarui nomor Nota Kredit PBF / Nota Retur Pajak pada retur bertipe CREDIT_NOTE.
func (h *Handler) UpdateReturnCreditNoteMeta(c *gin.Context) {
	var req UpdateReturnCreditNoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request pembaruan nota kredit tidak valid", nil)
		return
	}
	res, err := h.service.UpdateReturnCreditNoteMeta(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Informasi nota kredit retur berhasil diperbarui", res)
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

func (h *Handler) UpdateReturnDraft(c *gin.Context) {
	var req UpdateReturnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request pembaruan draf retur tidak valid", nil)
		return
	}
	res, err := h.service.UpdateReturnDraft(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf retur pembelian berhasil diperbarui", res)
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

func (h *Handler) RecordReturnRefund(c *gin.Context) {
	var req RecordReturnRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request penerimaan refund tidak valid", nil)
		return
	}
	res, err := h.service.RecordReturnRefund(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Penerimaan dana refund retur berhasil dicatat", res)
}

func (h *Handler) VoidReturnRefund(c *gin.Context) {
	var req VoidReturnRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request pembatalan refund tidak valid", nil)
		return
	}
	res, err := h.service.VoidReturnRefund(enrichAuditContext(c), c.Param("id"), c.Param("refund_id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Penerimaan dana refund berhasil dibatalkan", res)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrGRNNotFound),
		errors.Is(err, ErrGRNItemNotFound),
		errors.Is(err, ErrReturnNotFound),
		errors.Is(err, ErrRefundNotFound),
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
		errors.Is(err, ErrReturnNotCreditNote),
		errors.Is(err, ErrReturnNotPosted),
		errors.Is(err, ErrReturnSupplierMismatch),
		errors.Is(err, ErrCreditNoteBalanceExceeded),
		errors.Is(err, ErrReturnNotReplacement),
		errors.Is(err, ErrReplacementAmountExceeded),
		errors.Is(err, ErrReturnNotCashRefund),
		errors.Is(err, ErrRefundAmountExceeded),
		errors.Is(err, ErrRefundInvalidTransition),
		errors.Is(err, purchaseorder.ErrPOOverReceive),
		errors.Is(err, purchaseorder.ErrPOOverReturn),
		errors.Is(err, purchaseorder.ErrPONotReceivable),
		errors.Is(err, procurement.ErrBatchAndExpiryRequired),
		errors.Is(err, procurement.ErrStorageNotFound),
		errors.Is(err, procurement.ErrStorageNotReceivable),
		errors.Is(err, inventory.ErrCrossSiteOperationNotAllowed),
		errors.Is(err, procurement.ErrInsufficientStockForReturn),
		errors.Is(err, procurement.ErrBatchNotFoundForReturn),
		errors.Is(err, procurement.ErrDuplicateIdempotencyKey),
		errors.Is(err, procurement.ErrAccountNotPostable),
		errors.Is(err, procurement.ErrInvalidAccountType),
		errors.Is(err, procurement.ErrInvalidTreasuryAccount):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, ErrGRNEmptyItems),
		errors.Is(err, ErrReturnEmptyItems),
		errors.Is(err, ErrReturnReasonRequired),
		errors.Is(err, ErrDonorNameRequired),
		errors.Is(err, ErrInvalidReceiptType),
		errors.Is(err, ErrInvalidReturnResolution),
		errors.Is(err, ErrInvalidReturnTax),
		errors.Is(err, ErrInvalidPaymentMethod),
		errors.Is(err, ErrReferenceNumberRequired),
		errors.Is(err, ErrInvalidRefundAmount),
		errors.Is(err, ErrRefundDateInvalid),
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
		Search:              strings.TrimSpace(c.Query("search")),
		SupplierID:          strings.TrimSpace(c.Query("supplier_id")),
		OnlyUninvoiced:      c.Query("only_uninvoiced") == "true" || c.Query("only_uninvoiced") == "1",
		OnlyOpenCreditNotes: c.Query("only_open_credit_notes") == "true" || c.Query("only_open_credit_notes") == "1",
		Page:                page,
		Limit:               limit,
	}
	if rt := strings.TrimSpace(c.Query("receipt_type")); rt != "" {
		r := ReceiptType(strings.ToUpper(rt))
		if r.IsValid() {
			params.ReceiptType = &r
		}
	}
	if resType := strings.TrimSpace(c.Query("resolution_type")); resType != "" {
		r := ReturnResolutionType(strings.ToUpper(resType))
		if r.IsValid() {
			params.ResolutionType = &r
		}
	}
	if ss := strings.TrimSpace(c.Query("settlement_status")); ss != "" {
		s := ReturnSettlementStatus(strings.ToUpper(ss))
		if s.IsValid() {
			params.SettlementStatus = &s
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
