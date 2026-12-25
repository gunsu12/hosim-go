package http

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/finance/treasury"
	"hosim-go/internal/middleware"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani seluruh endpoint REST API AP Payment & AP Aging (/api/v1/finance/...).
type Handler struct {
	createDraft *treasury.CreateAPPaymentDraft
	updateDraft *treasury.UpdateAPPaymentDraft
	submit      *treasury.SubmitAPPayment
	approve     *treasury.ApproveAPPayment
	reject      *treasury.RejectAPPayment
	returnRev   *treasury.ReturnAPPaymentForRevision
	cancel      *treasury.CancelAPPayment
	post        *treasury.PostAPPayment
	void        *treasury.VoidAPPayment
	queries     *treasury.QueryService
}

// NewHandler membuat instance HTTP Handler treasury.
func NewHandler(
	createDraft *treasury.CreateAPPaymentDraft,
	updateDraft *treasury.UpdateAPPaymentDraft,
	submit *treasury.SubmitAPPayment,
	approve *treasury.ApproveAPPayment,
	reject *treasury.RejectAPPayment,
	returnRev *treasury.ReturnAPPaymentForRevision,
	cancel *treasury.CancelAPPayment,
	post *treasury.PostAPPayment,
	void *treasury.VoidAPPayment,
	queries *treasury.QueryService,
) *Handler {
	return &Handler{
		createDraft: createDraft,
		updateDraft: updateDraft,
		submit:      submit,
		approve:     approve,
		reject:      reject,
		returnRev:   returnRev,
		cancel:      cancel,
		post:        post,
		void:        void,
		queries:     queries,
	}
}

// RegisterRoutes mendaftarkan seluruh endpoint /finance/payables dan /finance/ap-payments.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	f := router.Group("/finance")
	{
		payables := f.Group("/payables")
		{
			payables.GET("/open", middleware.RequirePermission("finance:payable:read"), h.ListOpenPayables)
			payables.GET("/aging", middleware.RequirePermission("finance:payable:read"), h.GetPayableAging)
			payables.GET("/summary", middleware.RequirePermission("finance:payable:read"), h.GetPayableSummary)
		}

		payments := f.Group("/ap-payments")
		{
			payments.GET("", middleware.RequirePermission("finance:payment:read"), h.ListAPPayments)
			payments.GET("/:id", middleware.RequirePermission("finance:payment:read"), h.GetAPPayment)
			payments.POST("", middleware.RequirePermission("finance:payment:create"), h.CreateDraft)
			payments.PUT("/:id", middleware.RequirePermission("finance:payment:update"), h.UpdateDraft)
			payments.POST("/:id/submit", middleware.RequirePermission("finance:payment:submit"), h.Submit)
			payments.POST("/:id/approve", middleware.RequirePermission("finance:payment:approve"), h.Approve)
			payments.POST("/:id/reject", middleware.RequirePermission("finance:payment:approve"), h.Reject)
			payments.POST("/:id/return", middleware.RequirePermission("finance:payment:approve"), h.ReturnForRevision)
			payments.POST("/:id/post", middleware.RequirePermission("finance:payment:post"), h.Post)
			payments.POST("/:id/void", middleware.RequirePermission("finance:payment:void"), h.Void)
			payments.POST("/:id/cancel", middleware.RequirePermission("finance:payment:cancel"), h.Cancel)
		}
	}
}

const maxCorrelationIDRunes = 100

func sanitizeCorrelationID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if count >= maxCorrelationIDRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

// actorFromContext hanya mengambil identitas terverifikasi dari JWT middleware (PRD D10, AGENTS.md §14).
func actorFromContext(c *gin.Context) (string, context.Context, error) {
	principal := middleware.GetPrincipal(c)
	actor := strings.TrimSpace(principal.Username)
	if actor == "" {
		actor = strings.TrimSpace(principal.UserID)
	}
	if actor == "" {
		return "", nil, treasury.ErrUnauthenticated
	}
	ctx := audit.ContextWithActor(c.Request.Context(), audit.ActorInfo{
		ActorID:       principal.UserID,
		ActorUsername: principal.Username,
		ActorRole:     principal.Role,
		CorrelationID: sanitizeCorrelationID(c.GetHeader("X-Correlation-ID")),
	})
	return actor, ctx, nil
}

func parseDateQuery(raw string) (*time.Time, error) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", clean)
	if err != nil {
		return nil, treasury.ErrInvalidDateFormat
	}
	norm := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return &norm, nil
}

func parsePagination(c *gin.Context) (int, int, error) {
	page := 1
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p <= 0 {
			return 0, 0, treasury.ErrInvalidQueryParam
		}
		page = p
	}
	limit := 20
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		l, err := strconv.Atoi(raw)
		if err != nil || l <= 0 {
			return 0, 0, treasury.ErrInvalidQueryParam
		}
		limit = l
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit, nil
}

func parseWHTType(raw *string) (*treasury.WithholdingTaxType, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	t := treasury.WithholdingTaxType(strings.ToUpper(strings.TrimSpace(*raw)))
	if !t.IsValid() {
		return nil, treasury.ErrInvalidWithholdingTaxType
	}
	return &t, nil
}

func mapAllocations(dtos []AllocationRequestDTO) []treasury.AllocationInput {
	out := make([]treasury.AllocationInput, len(dtos))
	for i, d := range dtos {
		out[i] = treasury.AllocationInput{
			PurchaseInvoiceID: d.PurchaseInvoiceID,
			AllocatedAmount:   d.AllocatedAmount,
			Notes:             d.Notes,
		}
	}
	return out
}

func (h *Handler) ListOpenPayables(c *gin.Context) {
	page, limit, err := parsePagination(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	var supID *string
	if s := strings.TrimSpace(c.Query("supplier_id")); s != "" {
		supID = &s
	}
	dueBefore, err := parseDateQuery(c.Query("due_before"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	onlyOverdue := c.Query("only_overdue") == "true" || c.Query("only_overdue") == "1"

	rows, total, err := h.queries.ListOpenPayables(c.Request.Context(), treasury.PayableListFilter{
		SupplierID:  supID,
		DueBefore:   dueBefore,
		OnlyOverdue: onlyOverdue,
		Page:        page,
		Limit:       limit,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	dtos := make([]OpenPayableResponseDTO, len(rows))
	for i, r := range rows {
		dtos[i] = OpenPayableResponseDTO{
			InvoiceID:              r.InvoiceID,
			InvoiceNumber:          r.InvoiceNumber,
			SupplierID:             r.SupplierID,
			SupplierCode:           r.SupplierCode,
			SupplierName:           r.SupplierName,
			PayableCOACode:         r.PayableCOACode,
			InvoiceDate:            r.InvoiceDate.Format("2006-01-02"),
			DueDate:                r.DueDate.Format("2006-01-02"),
			TotalAmount:            r.TotalAmount,
			CreditNoteAmount:       r.CreditNoteAmount,
			PaidAmount:             r.PaidAmount,
			RemainingAmount:        r.RemainingAmount,
			PendingAllocatedAmount: r.PendingAllocatedAmount,
			AvailableToAllocate:    r.AvailableToAllocate,
			PaymentStatus:          r.PaymentStatus,
		}
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar hutang terbuka berhasil diambil", dtos, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

func (h *Handler) GetPayableAging(c *gin.Context) {
	asOf, err := parseDateQuery(c.Query("as_of_date"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	var supID *string
	if s := strings.TrimSpace(c.Query("supplier_id")); s != "" {
		supID = &s
	}

	rows, targetDate, err := h.queries.GetPayableAging(c.Request.Context(), asOf, supID)
	if err != nil {
		h.handleError(c, err)
		return
	}

	dtos := make([]PayableAgingRowDTO, len(rows))
	for i, r := range rows {
		dtos[i] = PayableAgingRowDTO{
			SupplierID:   r.SupplierID,
			SupplierCode: r.SupplierCode,
			SupplierName: r.SupplierName,
			InvoiceCount: r.InvoiceCount,
			NotYetDue:    r.NotYetDue,
			Days1To30:    r.Days1To30,
			Days31To60:   r.Days31To60,
			Days61To90:   r.Days61To90,
			Over90Days:   r.Over90Days,
			TotalAmount:  r.TotalAmount,
		}
	}

	response.Success(c, http.StatusOK, "Laporan umur hutang (AP Aging) berhasil diambil", PayableAgingResponseDTO{
		AsOfDate: targetDate.Format("2006-01-02"),
		Rows:     dtos,
	})
}

func (h *Handler) GetPayableSummary(c *gin.Context) {
	asOf, err := parseDateQuery(c.Query("as_of_date"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.queries.GetPayableSummary(c.Request.Context(), asOf)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Ringkasan KPI hutang usaha berhasil diambil", PayableSummaryResponseDTO{
		AsOfDate:           res.AsOfDate.Format("2006-01-02"),
		TotalOpenPayable:   res.TotalOpenPayable,
		DueToday:           res.DueToday,
		DueThisWeek:        res.DueThisWeek,
		TotalOverdue:       res.TotalOverdue,
		OpenInvoiceCount:   res.OpenInvoiceCount,
		TotalPaidThisMonth: res.TotalPaidThisMonth,
	})
}

func (h *Handler) ListAPPayments(c *gin.Context) {
	page, limit, err := parsePagination(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	startDate, err := parseDateQuery(c.Query("start_date"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	endDate, err := parseDateQuery(c.Query("end_date"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	filter := treasury.ListPaymentsFilter{
		SupplierID: strings.TrimSpace(c.Query("supplier_id")),
		StartDate:  startDate,
		EndDate:    endDate,
		Search:     strings.TrimSpace(c.Query("search")),
		Page:       page,
		Limit:      limit,
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := treasury.PaymentStatus(strings.ToUpper(st))
		if !s.IsValid() {
			h.handleError(c, treasury.ErrInvalidQueryParam)
			return
		}
		filter.Status = &s
	}
	if pm := strings.TrimSpace(c.Query("payment_method")); pm != "" {
		m := treasury.PaymentMethod(strings.ToUpper(pm))
		if !m.IsValid() {
			h.handleError(c, treasury.ErrInvalidQueryParam)
			return
		}
		filter.PaymentMethod = &m
	}

	rows, total, err := h.queries.ListAPPayments(c.Request.Context(), filter)
	if err != nil {
		h.handleError(c, err)
		return
	}
	dtos := make([]APPaymentResponseDTO, len(rows))
	for i, r := range rows {
		dtos[i] = toPaymentDTO(r)
	}
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar payment voucher berhasil diambil", dtos, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}

func (h *Handler) GetAPPayment(c *gin.Context) {
	res, err := h.queries.GetAPPayment(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail payment voucher berhasil diambil", toPaymentDTO(*res))
}

func (h *Handler) CreateDraft(c *gin.Context) {
	var req CreateAPPaymentRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request payment voucher tidak valid", nil)
		return
	}
	payDate, err := parseDateQuery(req.PaymentDate)
	if err != nil || payDate == nil {
		h.handleError(c, treasury.ErrInvalidDateFormat)
		return
	}
	whtType, err := parseWHTType(req.WithholdingTaxType)
	if err != nil {
		h.handleError(c, err)
		return
	}

	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.createDraft.Execute(ctx, treasury.CreateAPPaymentDraftCommand{
		SupplierID:            req.SupplierID,
		PaymentDate:           *payDate,
		PaymentMethod:         treasury.PaymentMethod(strings.ToUpper(strings.TrimSpace(string(req.PaymentMethod)))),
		TreasuryCOACode:       req.TreasuryCOACode,
		ReferenceNumber:       req.ReferenceNumber,
		BankFeeAmount:         req.BankFeeAmount,
		BankFeeCOACode:        req.BankFeeCOACode,
		EarlyDiscountAmount:   req.EarlyDiscountAmount,
		EarlyDiscountCOACode:  req.EarlyDiscountCOACode,
		WithholdingTaxAmount:  req.WithholdingTaxAmount,
		WithholdingTaxCOACode: req.WithholdingTaxCOACode,
		WithholdingTaxType:    whtType,
		WithholdingTaxRef:     req.WithholdingTaxRef,
		Notes:                 req.Notes,
		Allocations:           mapAllocations(req.Allocations),
		Actor:                 actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf payment voucher berhasil dibuat", toPaymentDTO(res))
}

func (h *Handler) UpdateDraft(c *gin.Context) {
	var req UpdateAPPaymentRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request pembaruan payment voucher tidak valid", nil)
		return
	}
	payDate, err := parseDateQuery(req.PaymentDate)
	if err != nil || payDate == nil {
		h.handleError(c, treasury.ErrInvalidDateFormat)
		return
	}
	whtType, err := parseWHTType(req.WithholdingTaxType)
	if err != nil {
		h.handleError(c, err)
		return
	}

	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.updateDraft.Execute(ctx, treasury.UpdateAPPaymentDraftCommand{
		ID:                    c.Param("id"),
		PaymentDate:           *payDate,
		PaymentMethod:         treasury.PaymentMethod(strings.ToUpper(strings.TrimSpace(string(req.PaymentMethod)))),
		TreasuryCOACode:       req.TreasuryCOACode,
		ReferenceNumber:       req.ReferenceNumber,
		BankFeeAmount:         req.BankFeeAmount,
		BankFeeCOACode:        req.BankFeeCOACode,
		EarlyDiscountAmount:   req.EarlyDiscountAmount,
		EarlyDiscountCOACode:  req.EarlyDiscountCOACode,
		WithholdingTaxAmount:  req.WithholdingTaxAmount,
		WithholdingTaxCOACode: req.WithholdingTaxCOACode,
		WithholdingTaxType:    whtType,
		WithholdingTaxRef:     req.WithholdingTaxRef,
		Notes:                 req.Notes,
		Allocations:           mapAllocations(req.Allocations),
		Actor:                 actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf payment voucher berhasil diperbarui", toPaymentDTO(res))
}

func (h *Handler) Submit(c *gin.Context) {
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.submit.Execute(ctx, treasury.SubmitAPPaymentCommand{
		ID:    c.Param("id"),
		Actor: actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Payment voucher berhasil diajukan untuk persetujuan", toPaymentDTO(res))
}

func (h *Handler) Approve(c *gin.Context) {
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.approve.Execute(ctx, treasury.ApproveAPPaymentCommand{
		ID:    c.Param("id"),
		Actor: actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Payment voucher berhasil disetujui", toPaymentDTO(res))
}

func (h *Handler) Reject(c *gin.Context) {
	var req ReasonRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan penolakan wajib diisi", nil)
		return
	}
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.reject.Execute(ctx, treasury.RejectAPPaymentCommand{
		ID:     c.Param("id"),
		Reason: req.Reason,
		Actor:  actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Payment voucher berhasil ditolak", toPaymentDTO(res))
}

func (h *Handler) ReturnForRevision(c *gin.Context) {
	var req ReasonRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan pengembalian revisi wajib diisi", nil)
		return
	}
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.returnRev.Execute(ctx, treasury.ReturnAPPaymentForRevisionCommand{
		ID:     c.Param("id"),
		Reason: req.Reason,
		Actor:  actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Payment voucher dikembalikan ke draf untuk revisi", toPaymentDTO(res))
}

func (h *Handler) Post(c *gin.Context) {
	var req PostPaymentRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.post.Execute(ctx, treasury.PostAPPaymentCommand{
		ID:              c.Param("id"),
		IdempotencyKey:  req.IdempotencyKey,
		ReferenceNumber: req.ReferenceNumber,
		Actor:           actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Pembayaran AP berhasil diposting dan jurnal SYSTEM_TREASURY diterbitkan", toPaymentDTO(res))
}

func (h *Handler) Void(c *gin.Context) {
	var req VoidPaymentRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan pembatalan dan idempotency_key wajib diisi", nil)
		return
	}
	var revDate *time.Time
	if req.ReversalDate != nil {
		var err error
		revDate, err = parseDateQuery(*req.ReversalDate)
		if err != nil {
			h.handleError(c, err)
			return
		}
	}
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.void.Execute(ctx, treasury.VoidAPPaymentCommand{
		ID:                 c.Param("id"),
		Reason:             req.Reason,
		VoidIdempotencyKey: req.IdempotencyKey,
		ReversalDate:       revDate,
		Actor:              actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Pembayaran AP berhasil di-void dan jurnal pembalik diterbitkan", toPaymentDTO(res))
}

func (h *Handler) Cancel(c *gin.Context) {
	var req CancelPaymentRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		response.Error(c, http.StatusBadRequest, "Format request pembatalan tidak valid", nil)
		return
	}
	actor, ctx, err := actorFromContext(c)
	if err != nil {
		h.handleError(c, err)
		return
	}
	res, err := h.cancel.Execute(ctx, treasury.CancelAPPaymentCommand{
		ID:     c.Param("id"),
		Reason: req.Reason,
		Actor:  actor,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Payment voucher berhasil dibatalkan", toPaymentDTO(res))
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		if c.Writer != nil && !c.Writer.Written() {
			c.AbortWithStatus(499)
		}
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(c, http.StatusGatewayTimeout, "Waktu pemrosesan permintaan habis, silakan coba lagi", nil)
	case errors.Is(err, treasury.ErrUnauthenticated):
		response.Error(c, http.StatusUnauthorized, err.Error(), nil)
	case errors.Is(err, treasury.ErrPaymentNotFound),
		errors.Is(err, treasury.ErrSupplierNotFound),
		errors.Is(err, treasury.ErrInvoiceNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, treasury.ErrPaymentMakerCheckerViolation),
		errors.Is(err, treasury.ErrPaymentVoiderCannotBePoster),
		errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, treasury.ErrDuplicateIdempotencyKey),
		errors.Is(err, treasury.ErrConcurrentModification):
		response.Error(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, treasury.ErrInvalidTransition),
		errors.Is(err, treasury.ErrSupplierInactive),
		errors.Is(err, treasury.ErrInvoiceNotPayable),
		errors.Is(err, treasury.ErrInvoiceSupplierMismatch),
		errors.Is(err, treasury.ErrPaymentDateBeforeInvoiceDate),
		errors.Is(err, treasury.ErrFutureDateNotAllowed),
		errors.Is(err, treasury.ErrInvalidReversalDate),
		errors.Is(err, treasury.ErrInvalidTreasuryAccount),
		errors.Is(err, treasury.ErrInvalidAdjustmentAccount),
		errors.Is(err, treasury.ErrAllocationExceedsAvailable),
		errors.Is(err, treasury.ErrSettlementExceedsBalance),
		errors.Is(err, treasury.ErrReferenceNumberRequired),
		errors.Is(err, treasury.ErrFiscalPeriodNotOpen):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, treasury.ErrInvalidPaymentMethod),
		errors.Is(err, treasury.ErrInvalidAmount),
		errors.Is(err, treasury.ErrInvalidAmountPrecision),
		errors.Is(err, treasury.ErrInvalidPaymentAdjustment),
		errors.Is(err, treasury.ErrInvalidWithholdingTaxType),
		errors.Is(err, treasury.ErrEmptyAllocations),
		errors.Is(err, treasury.ErrTooManyAllocations),
		errors.Is(err, treasury.ErrDuplicateInvoiceAllocation),
		errors.Is(err, treasury.ErrIdempotencyKeyRequired),
		errors.Is(err, treasury.ErrReasonRequired),
		errors.Is(err, treasury.ErrInvalidDateFormat),
		errors.Is(err, treasury.ErrInputTooLong),
		errors.Is(err, treasury.ErrInvalidQueryParam):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	default:
		reqCtx := context.Background()
		var method, path string
		if c.Request != nil {
			reqCtx = c.Request.Context()
			method = c.Request.Method
		}
		path = c.FullPath()
		slog.ErrorContext(reqCtx, "treasury internal error", "error", err, "method", method, "path", path)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada layanan treasury", nil)
	}
}
