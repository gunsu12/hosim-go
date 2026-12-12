package ledger

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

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

func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	// Buku Besar Akun
	ledger := router.Group("/accounting/ledger")
	{
		ledger.GET("/:id", middleware.RequireAnyPermission("accounting:journal:read", "accounting:read"), h.GetAccountLedger)
	}

	// Neraca Saldo (Trial Balance)
	router.GET("/accounting/trial-balance", middleware.RequireAnyPermission("accounting:journal:read", "accounting:read"), h.GetTrialBalance)
}

// GetAccountLedger mengambil rincian mutasi transaksi dan saldo berjalan satu akun.
func (h *Handler) GetAccountLedger(ctx *gin.Context) {
	id := ctx.Param("id")
	if strings.TrimSpace(id) == "" {
		response.Error(ctx, http.StatusBadRequest, "ID atau kode akun diperlukan", nil)
		return
	}

	params := LedgerFilterParams{}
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
	if dept := strings.TrimSpace(ctx.Query("department_id")); dept != "" {
		params.DepartmentID = &dept
	}
	if l := strings.TrimSpace(ctx.Query("limit")); l != "" {
		if limit, err := strconv.Atoi(l); err == nil && limit > 0 {
			params.Limit = limit
		}
	}
	if p := strings.TrimSpace(ctx.Query("page")); p != "" {
		if page, err := strconv.Atoi(p); err == nil && page > 0 {
			limit := params.Limit
			if limit <= 0 {
				limit = 1000
			}
			params.Offset = (page - 1) * limit
		}
	} else if o := strings.TrimSpace(ctx.Query("offset")); o != "" {
		if offset, err := strconv.Atoi(o); err == nil && offset >= 0 {
			params.Offset = offset
		}
	}

	res, err := h.service.GetAccountLedger(ctx.Request.Context(), id, params)
	if err != nil {
		if errors.Is(err, ErrAccountNotFound) {
			response.Error(ctx, http.StatusNotFound, "Akun tidak ditemukan", err.Error())
			return
		}
		response.Error(ctx, http.StatusInternalServerError, "Gagal memuat buku besar", err.Error())
		return
	}

	response.Success(ctx, http.StatusOK, "Buku besar akun berhasil dimuat", res)
}

// GetTrialBalance mengambil neraca saldo (Trial Balance) seluruh akun.
func (h *Handler) GetTrialBalance(ctx *gin.Context) {
	params := LedgerFilterParams{}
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
	if dept := strings.TrimSpace(ctx.Query("department_id")); dept != "" {
		params.DepartmentID = &dept
	}

	res, err := h.service.GetTrialBalance(ctx.Request.Context(), params)
	if err != nil {
		response.Error(ctx, http.StatusInternalServerError, "Gagal memuat neraca saldo", err.Error())
		return
	}

	response.Success(ctx, http.StatusOK, "Neraca saldo berhasil dimuat", res)
}
