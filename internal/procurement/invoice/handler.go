package invoice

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
	"hosim-go/internal/procurement/receipt"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP Purchase Invoice (3-way matching & AP).
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler invoice.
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

// RegisterRoutes mendaftarkan rute /procurement/invoices.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	g := router.Group("/procurement/invoices")
	{
		g.GET("", middleware.RequirePermission("procurement:invoice:read"), h.List)
		g.POST("", middleware.RequirePermission("procurement:invoice:create"), h.CreateDraft)
		g.GET("/:id", middleware.RequirePermission("procurement:invoice:read"), h.GetByID)
		g.POST("/:id/match", middleware.RequirePermission("procurement:invoice:match"), h.Match3Way)
		g.POST("/:id/post", middleware.RequirePermission("procurement:invoice:post"), h.PostInvoice)
		g.POST("/:id/void", middleware.RequirePermission("procurement:invoice:void"), h.VoidInvoice)
	}
}

func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	page, limit = normPage(page, limit)

	params := ListParams{
		Search:     strings.TrimSpace(c.Query("search")),
		SupplierID: strings.TrimSpace(c.Query("supplier_id")),
		Page:       page,
		Limit:      limit,
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := InvoiceStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	if ps := strings.TrimSpace(c.Query("payment_status")); ps != "" {
		p := procurement.PayablePaymentStatus(strings.ToUpper(ps))
		params.PaymentStatus = &p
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
	response.SuccessWithMeta(c, http.StatusOK, "Daftar faktur pembelian berhasil diambil", rows, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

func (h *Handler) CreateDraft(c *gin.Context) {
	var req CreateInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}
	res, err := h.service.CreateDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf faktur pembelian berhasil dibuat", res)
}

func (h *Handler) GetByID(c *gin.Context) {
	res, err := h.service.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail faktur pembelian berhasil diambil", res)
}

func (h *Handler) Match3Way(c *gin.Context) {
	res, err := h.service.Match3Way(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "3-way matching faktur pembelian berhasil", res)
}

func (h *Handler) PostInvoice(c *gin.Context) {
	var req PostInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	res, err := h.service.PostInvoice(enrichAuditContext(c), c.Param("id"), req.IdempotencyKey, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Faktur pembelian berhasil diposting dan hutang PBF diakui", res)
}

func (h *Handler) VoidInvoice(c *gin.Context) {
	var req VoidInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan pembatalan wajib diisi", nil)
		return
	}
	res, err := h.service.VoidInvoice(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Faktur pembelian berhasil dibatalkan", res)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrInvoiceNotFound),
		errors.Is(err, receipt.ErrGRNItemNotFound),
		errors.Is(err, receipt.ErrReturnNotFound),
		errors.Is(err, supplier.ErrSupplierNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrInvoiceDuplicateVendorNo):
		response.Error(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, ErrInvoiceInvalidTransition),
		errors.Is(err, ErrInvoiceSupplierMismatch),
		errors.Is(err, ErrInvoiceAlreadyPaid),
		errors.Is(err, ErrInvoiceNotPayable),
		errors.Is(err, ErrVarianceCOARequired),
		errors.Is(err, ErrInvoiceGRIRCOAMismatch),
		errors.Is(err, ErrInvoiceCreditNoteInvalid),
		errors.Is(err, ErrInvoiceCreditNoteExceedsTotal),
		errors.Is(err, ErrInvoiceDuplicateCreditNote),
		errors.Is(err, receipt.ErrOverInvoiceGRN),
		errors.Is(err, receipt.ErrGRNNotPostedForInvoice),
		errors.Is(err, receipt.ErrReturnNotCreditNote),
		errors.Is(err, receipt.ErrReturnNotPosted),
		errors.Is(err, receipt.ErrReturnSupplierMismatch),
		errors.Is(err, receipt.ErrCreditNoteBalanceExceeded),
		errors.Is(err, procurement.ErrDuplicateIdempotencyKey),
		errors.Is(err, procurement.ErrAccountNotPostable),
		errors.Is(err, procurement.ErrInvalidAccountType):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, ErrInvoiceEmptyItems),
		errors.Is(err, ErrInvoiceVoidReasonReq),
		errors.Is(err, ErrIdempotencyRequired),
		errors.Is(err, ErrInvalidInvoiceInput),
		errors.Is(err, ErrInvalidDateFormat):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	default:
		log.Printf("[PROCUREMENT][INVOICE][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada layanan pengadaan", nil)
	}
}
