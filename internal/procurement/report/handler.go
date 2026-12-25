package report

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"hosim-go/internal/middleware"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP laporan ringkasan pengadaan.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler laporan pengadaan.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes mendaftarkan rute /procurement/reports/summary.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	grp := router.Group("/procurement/reports")
	{
		grp.GET("/summary", middleware.RequireAnyPermission("procurement:report:read", "procurement:po:read", "procurement:invoice:read"), h.GetSummary)
	}
}

// GetSummary mengembalikan ringkasan KPI pengadaan, breakdown pemasok, item, dan retur.
func (h *Handler) GetSummary(c *gin.Context) {
	filter := SummaryFilter{
		FromDate:   strings.TrimSpace(c.Query("from")),
		ToDate:     strings.TrimSpace(c.Query("to")),
		SupplierID: strings.TrimSpace(c.Query("supplier_id")),
	}
	res, err := h.service.GetSummary(c.Request.Context(), filter)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) || errors.Is(err, sitecontext.ErrCrossSiteForbidden) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrInvalidDateRange) {
			response.Error(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		log.Printf("[PROCUREMENT][REPORT][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memuat laporan ringkasan pengadaan", nil)
		return
	}
	response.Success(c, http.StatusOK, "Laporan ringkasan pengadaan berhasil diambil", res)
}
