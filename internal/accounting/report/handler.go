package report

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hosim-go/internal/middleware"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani HTTP request untuk endpoint laporan keuangan.
type Handler struct {
	service ReportService
}

// NewHandler menginisialisasi Handler laporan keuangan.
func NewHandler(service ReportService) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes mendaftarkan seluruh rute pelaporan keuangan di bawah prefix /accounting/reports.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	reports := router.Group("/accounting/reports")
	reports.Use(middleware.RequirePermission("accounting:read"))
	{
		reports.GET("/income-statement", h.GetIncomeStatement)
		reports.GET("/balance-sheet", h.GetBalanceSheet)
		reports.GET("/cash-flow", h.GetCashFlow)
		reports.GET("/equity-changes", h.GetEquityChanges)
	}
}

// GetIncomeStatement menyusun dan mengembalikan Laporan Laba Rugi.
func (h *Handler) GetIncomeStatement(ctx *gin.Context) {
	params, err := parseReportFilter(ctx)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	res, err := h.service.GetIncomeStatement(ctx.Request.Context(), params)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Laporan laba rugi berhasil dimuat", res)
}

// GetBalanceSheet menyusun dan mengembalikan Laporan Posisi Keuangan (Neraca).
func (h *Handler) GetBalanceSheet(ctx *gin.Context) {
	params, err := parseReportFilter(ctx)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	res, err := h.service.GetBalanceSheet(ctx.Request.Context(), params)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Laporan posisi keuangan (neraca) berhasil dimuat", res)
}

// GetCashFlow menyusun dan mengembalikan Laporan Arus Kas.
func (h *Handler) GetCashFlow(ctx *gin.Context) {
	params, err := parseReportFilter(ctx)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	res, err := h.service.GetCashFlow(ctx.Request.Context(), params)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Laporan arus kas berhasil dimuat", res)
}

// GetEquityChanges menyusun dan mengembalikan Laporan Perubahan Ekuitas.
func (h *Handler) GetEquityChanges(ctx *gin.Context) {
	params, err := parseReportFilter(ctx)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	res, err := h.service.GetEquityChanges(ctx.Request.Context(), params)
	if err != nil {
		h.handleError(ctx, err)
		return
	}

	response.Success(ctx, http.StatusOK, "Laporan perubahan ekuitas berhasil dimuat", res)
}

func parseReportFilter(ctx *gin.Context) (ReportFilterParams, error) {
	var params ReportFilterParams

	if fp := strings.TrimSpace(ctx.Query("fiscal_period")); fp != "" {
		params.FiscalPeriod = &fp
	}
	if cp := strings.TrimSpace(ctx.Query("compare_period")); cp != "" {
		params.ComparePeriod = &cp
	}
	if dept := strings.TrimSpace(ctx.Query("department_id")); dept != "" {
		params.DepartmentID = &dept
	}
	if s := strings.TrimSpace(ctx.Query("start_date")); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			return ReportFilterParams{}, ErrInvalidDateFormat
		}
		params.StartDate = &t
	}
	if e := strings.TrimSpace(ctx.Query("end_date")); e != "" {
		t, err := time.Parse("2006-01-02", e)
		if err != nil {
			return ReportFilterParams{}, ErrInvalidDateFormat
		}
		params.EndDate = &t
	}
	if l := strings.TrimSpace(ctx.Query("level")); l != "" {
		lvl, err := strconv.Atoi(l)
		if err != nil || lvl < MinReportLevel || lvl > MaxReportLevel {
			return ReportFilterParams{}, ErrInvalidLevel
		}
		params.Level = lvl
	}

	return params, nil
}

func (h *Handler) handleError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidFilter),
		errors.Is(err, ErrInvalidDateFormat),
		errors.Is(err, ErrInvalidDateRange),
		errors.Is(err, ErrInvalidFiscalPeriod),
		errors.Is(err, ErrInvalidLevel):
		response.Error(ctx, http.StatusBadRequest, err.Error(), nil)
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(ctx, http.StatusGatewayTimeout, "Permintaan laporan melebihi batas waktu pemrosesan", nil)
	case errors.Is(err, context.Canceled):
		response.Error(ctx, http.StatusRequestTimeout, "Permintaan laporan dibatalkan", nil)
	default:
		response.Error(ctx, http.StatusInternalServerError, "Gagal menyusun laporan keuangan", nil)
	}
}
