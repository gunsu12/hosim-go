package journal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/audit"
	"hosim-go/internal/middleware"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service Service
}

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

func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	journals := router.Group("/accounting/journals")
	{
		journals.POST("", middleware.RequirePermission("accounting:journal:create"), h.Create)
		journals.GET("", middleware.RequirePermission("accounting:journal:read"), h.List)
		journals.GET("/:id", middleware.RequirePermission("accounting:journal:read"), h.GetByID)
		journals.PUT("/:id", middleware.RequirePermission("accounting:journal:update"), h.Update)
		journals.DELETE("/:id", middleware.RequirePermission("accounting:journal:delete"), h.Delete)
		journals.POST("/:id/post", middleware.RequirePermission("accounting:journal:post"), h.Post)
		journals.POST("/:id/reverse", middleware.RequirePermission("accounting:journal:reverse"), h.Reverse)
		journals.POST("/bulk-post", middleware.RequirePermission("accounting:journal:post"), h.BulkPost)
		journals.POST("/post-all", middleware.RequirePermission("accounting:journal:post"), h.BulkPost)
	}
}

// Create menangani pembuatan draf voucher jurnal manual baru.
func (h *Handler) Create(ctx *gin.Context) {
	var req CreateJournalRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", err.Error())
		return
	}

	operator := getOperator(ctx)
	res, err := h.service.CreateDraft(enrichAuditContext(ctx), req, operator)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusCreated, "Draf jurnal berhasil dibuat", res)
}

// List mengambil daftar jurnal terpaginasi dengan filter.
func (h *Handler) List(ctx *gin.Context) {
	page, _ := strconv.Atoi(ctx.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(ctx.DefaultQuery("limit", "10"))

	params := ListJournalParams{
		Page:   page,
		Limit:  limit,
		Search: strings.TrimSpace(ctx.Query("search")),
	}

	if s := strings.TrimSpace(ctx.Query("start_date")); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			params.StartDate = &t
		}
	}
	if e := strings.TrimSpace(ctx.Query("end_date")); e != "" {
		if t, err := time.Parse("2006-01-02", e); err == nil {
			params.EndDate = &t
		}
	}
	if fp := strings.TrimSpace(ctx.Query("fiscal_period")); fp != "" {
		params.FiscalPeriod = &fp
	}
	if st := strings.TrimSpace(ctx.Query("status")); st != "" {
		status := JournalStatus(strings.ToUpper(st))
		if status.IsValid() {
			params.Status = &status
		}
	}
	if et := strings.TrimSpace(ctx.Query("entry_type")); et != "" {
		eType := JournalType(strings.ToUpper(et))
		if eType.IsValid() {
			params.EntryType = &eType
		}
	}

	res, total, err := h.service.ListJournals(ctx.Request.Context(), params)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.SuccessWithMeta(ctx, http.StatusOK, "Daftar jurnal berhasil dimuat", res, map[string]interface{}{
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetByID mengambil detail satu voucher jurnal beserta baris rinciannya.
func (h *Handler) GetByID(ctx *gin.Context) {
	id := ctx.Param("id")
	res, err := h.service.GetJournal(ctx.Request.Context(), id)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Detail jurnal berhasil dimuat", res)
}

// Update memperbarui isi draf voucher jurnal.
func (h *Handler) Update(ctx *gin.Context) {
	id := ctx.Param("id")
	var req UpdateJournalRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", err.Error())
		return
	}

	operator := getOperator(ctx)
	res, err := h.service.UpdateDraft(enrichAuditContext(ctx), id, req, operator)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Draf jurnal berhasil diperbarui", res)
}

// Delete menghapus draf jurnal (hanya boleh jika status DRAFT).
func (h *Handler) Delete(ctx *gin.Context) {
	id := ctx.Param("id")
	operator := getOperator(ctx)

	if err := h.service.DeleteDraft(enrichAuditContext(ctx), id, operator); err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Draf jurnal berhasil dihapus", nil)
}

// Post mengesahkan draf jurnal menjadi POSTED ke Buku Besar.
func (h *Handler) Post(ctx *gin.Context) {
	id := ctx.Param("id")
	operator := getOperator(ctx)

	res, err := h.service.PostJournal(enrichAuditContext(ctx), id, operator)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Jurnal berhasil disahkan (POSTED) ke Buku Besar", res)
}

// BulkPost mengesahkan banyak draf voucher jurnal sekaligus ke Buku Besar.
func (h *Handler) BulkPost(ctx *gin.Context) {
	var req BulkPostJournalsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", err.Error())
		return
	}

	ids := req.JournalIDs
	if len(ids) == 0 {
		ids = req.IDs
	}
	if len(ids) == 0 && req.ID != "" {
		ids = []string{req.ID}
	}

	if len(ids) == 0 {
		response.Error(ctx, http.StatusBadRequest, "Validasi gagal: minimal 1 ID voucher jurnal wajib disertakan", nil)
		return
	}

	if len(ids) > MaxBulkPostBatchSize {
		response.Error(ctx, http.StatusBadRequest, fmt.Sprintf("Validasi gagal: maksimal %d voucher jurnal dapat diposting dalam satu transaksi masal", MaxBulkPostBatchSize), nil)
		return
	}

	operator := getOperator(ctx)
	res, err := h.service.BulkPostJournals(enrichAuditContext(ctx), ids, operator)
	if err != nil {
		response.Error(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	if res.SuccessCount == 0 && res.FailedCount > 0 {
		response.Error(ctx, http.StatusBadRequest, "Semua voucher jurnal yang dipilih gagal diposting ke Buku Besar", res.Errors)
		return
	}

	msg := fmt.Sprintf("%d voucher jurnal berhasil disahkan (POSTED) ke Buku Besar", res.SuccessCount)
	if res.FailedCount > 0 {
		msg = fmt.Sprintf("%d voucher jurnal berhasil disahkan, %d gagal", res.SuccessCount, res.FailedCount)
	}

	response.Success(ctx, http.StatusOK, msg, res)
}

// Reverse membatalkan jurnal berstatus POSTED dengan menerbitkan jurnal pembalik.
func (h *Handler) Reverse(ctx *gin.Context) {
	id := ctx.Param("id")
	var req ReverseJournalRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, http.StatusBadRequest, "Validasi gagal: alasan pembatalan wajib diisi", err.Error())
		return
	}

	operator := getOperator(ctx)
	res, err := h.service.ReverseJournal(enrichAuditContext(ctx), id, req, operator)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Jurnal berhasil di-reverse (dibatalkan dengan jurnal pembalik)", res)
}

func (h *Handler) handleError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrJournalNotFound):
		response.Error(ctx, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, ErrMakerCheckerViolation):
		response.Error(ctx, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrJournalUnbalanced),
		errors.Is(err, ErrJournalMinimumLines),
		errors.Is(err, ErrJournalNotDraft),
		errors.Is(err, ErrJournalAlreadyPosted),
		errors.Is(err, ErrJournalAlreadyReversed),
		errors.Is(err, ErrCannotReverseUnpostedJournal),
		errors.Is(err, ErrCannotReverseReversalJournal),
		errors.Is(err, ErrInvalidReversalDate),
		errors.Is(err, ErrFutureDateNotAllowed),
		errors.Is(err, ErrInvalidEntryPosition),
		errors.Is(err, ErrInvalidAmount),
		errors.Is(err, ErrInvalidAmountPrecision),
		errors.Is(err, ErrInvalidEntryType),
		errors.Is(err, ErrManualEntryTypeNotAllowed),
		errors.Is(err, ErrControlAccountManualPostingNotAllowed),
		errors.Is(err, ErrReversalReasonRequired),
		errors.Is(err, ErrAccountNotPostable),
		errors.Is(err, ErrBackdateReferenceRequired),
		errors.Is(err, fiscalperiod.ErrPeriodClosed),
		errors.Is(err, fiscalperiod.ErrPeriodLocked):
		response.Error(ctx, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, ErrTrialBalanceCorrupted):
		response.Error(ctx, http.StatusUnprocessableEntity, err.Error(), nil)
	default:
		response.Error(ctx, http.StatusInternalServerError, err.Error(), nil)
	}
}
