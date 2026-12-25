package inventory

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
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler menangani endpoint HTTP untuk saldo stok, kartu stok, threshold, dan mutasi antar-depo.
type Handler struct {
	service Service
}

// NewHandler membuat instance Handler inventory.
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

func sanitizeCorrelationID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		isAllowed := isAlphaNum || ch == '-' || ch == '_' || ch == '.' || ch == ':'
		if !isAllowed {
			return ""
		}
	}
	return s
}

func enrichAuditContext(c *gin.Context) context.Context {
	principal := middleware.GetPrincipal(c)
	return audit.ContextWithActor(c.Request.Context(), audit.ActorInfo{
		ActorID:       principal.UserID,
		ActorUsername: principal.Username,
		ActorRole:     principal.Role,
		CorrelationID: sanitizeCorrelationID(c.GetHeader("X-Correlation-ID")),
	})
}

// RegisterRoutes mendaftarkan seluruh rute inventory di bawah router terproteksi.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	inv := router.Group("/inventory")
	{
		inv.GET("/balances", middleware.RequireAnyPermission("inventory:read", "inventory:distribution:read", "inventory:distribution:request", "inventory:distribution:manage"), h.ListBalances)
		inv.GET("/balances/:id", middleware.RequirePermission("inventory:read"), h.GetBalanceByID)
		inv.GET("/balances/:id/movements", middleware.RequirePermission("inventory:read"), h.ListMovements)
		inv.GET("/stock-intelligence", middleware.RequireAnyPermission("inventory:read", "procurement:requisition:read", "procurement:po:read"), h.GetStockIntelligence)
		inv.PUT("/balances/:id/threshold", middleware.RequirePermission("inventory:manage"), h.UpdateThreshold)
		inv.POST("/transfers", middleware.RequirePermission("inventory:manage"), h.TransferStock)

		// Near-Expiry & Karantina Batch
		inv.GET("/batches/expiring", middleware.RequirePermission("inventory:read"), h.ListExpiringBatches)
		inv.PATCH("/batches/:batch_id/status", middleware.RequirePermission("inventory:manage"), h.UpdateBatchStatus)

		// Stock Opname, Opening Stock & Expired Write-Off
		opn := inv.Group("/opnames")
		{
			opn.GET("", middleware.RequireAnyPermission("inventory:opname:read", "inventory:read"), h.ListOpnames)
			opn.POST("", middleware.RequireAnyPermission("inventory:opname:manage", "inventory:manage"), h.CreateOpnameDraft)
			opn.GET("/:id", middleware.RequireAnyPermission("inventory:opname:read", "inventory:read"), h.GetOpnameByID)
			opn.PUT("/:id", middleware.RequireAnyPermission("inventory:opname:manage", "inventory:manage"), h.UpdateOpnameDraft)
			opn.POST("/:id/post", middleware.RequireAnyPermission("inventory:opname:manage", "inventory:manage"), h.PostOpname)
			opn.POST("/:id/cancel", middleware.RequireAnyPermission("inventory:opname:manage", "inventory:manage"), h.CancelOpname)
		}

		// Permintaan Mutasi Depo (Stock Transfer Requests)
		tr := inv.Group("/transfer-requests")
		{
			tr.GET("", middleware.RequireAnyPermission("inventory:transfer_request:read", "inventory:read"), h.ListTransferRequests)
			tr.POST("", middleware.RequireAnyPermission("inventory:transfer_request:create", "inventory:manage"), h.CreateTransferRequest)
			tr.GET("/:id", middleware.RequireAnyPermission("inventory:transfer_request:read", "inventory:read"), h.GetTransferRequestByID)
			tr.POST("/:id/submit", middleware.RequireAnyPermission("inventory:transfer_request:create", "inventory:manage"), h.SubmitTransferRequest)
			tr.POST("/:id/approve", middleware.RequireAnyPermission("inventory:transfer_request:approve", "inventory:manage"), h.ApproveTransferRequest)
			tr.POST("/:id/reject", middleware.RequireAnyPermission("inventory:transfer_request:approve", "inventory:manage"), h.RejectTransferRequest)
			tr.POST("/:id/fulfill", middleware.RequireAnyPermission("inventory:transfer_request:approve", "inventory:manage"), h.FulfillTransferRequest)
			tr.POST("/:id/cancel", middleware.RequireAnyPermission("inventory:transfer_request:create", "inventory:manage"), h.CancelTransferRequest)
		}

		// Permintaan Distribusi (DRQ)
		drq := inv.Group("/distribution-requests")
		{
			drq.GET("", middleware.RequireAnyPermission("inventory:distribution:read", "inventory:distribution:request", "inventory:distribution:manage", "inventory:read"), h.ListDistributionRequests)
			drq.POST("", middleware.RequireAnyPermission("inventory:distribution:request", "inventory:manage"), h.CreateDistributionRequest)
			drq.GET("/:id", middleware.RequireAnyPermission("inventory:distribution:read", "inventory:distribution:request", "inventory:distribution:manage", "inventory:read"), h.GetDistributionRequestByID)
			drq.PUT("/:id", middleware.RequireAnyPermission("inventory:distribution:request", "inventory:manage"), h.UpdateDistributionRequest)
			drq.POST("/:id/propose", middleware.RequireAnyPermission("inventory:distribution:request", "inventory:manage"), h.ProposeDistributionRequest)
			drq.POST("/:id/reject", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.RejectDistributionRequest)
			drq.POST("/:id/close", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.CloseDistributionRequest)
			drq.POST("/:id/cancel", middleware.RequireAnyPermission("inventory:distribution:request", "inventory:manage"), h.CancelDistributionRequest)
		}

		// Distribusi Gudang / SBBK dengan Lokasi Virtual Transit (DST)
		dst := inv.Group("/distributions")
		{
			dst.GET("/available-batches", middleware.RequireAnyPermission("inventory:distribution:read", "inventory:distribution:manage", "inventory:read"), h.ListAvailableBatches)
			dst.GET("", middleware.RequireAnyPermission("inventory:distribution:read", "inventory:distribution:manage", "inventory:distribution:confirm", "inventory:distribution:request", "inventory:read"), h.ListDistributions)
			dst.POST("", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.CreateDistribution)
			dst.GET("/:id", middleware.RequireAnyPermission("inventory:distribution:read", "inventory:distribution:manage", "inventory:distribution:confirm", "inventory:distribution:request", "inventory:read"), h.GetDistributionByID)
			dst.PUT("/:id", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.UpdateDistribution)
			dst.POST("/:id/approve", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.ApproveDistribution)
			dst.POST("/:id/deliver", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.DeliverDistribution)
			dst.POST("/:id/confirm", middleware.RequireAnyPermission("inventory:distribution:confirm", "inventory:manage"), h.ConfirmDistribution)
			dst.POST("/:id/reject", middleware.RequireAnyPermission("inventory:distribution:confirm", "inventory:manage"), h.RejectDistribution)
			dst.POST("/:id/cancel", middleware.RequireAnyPermission("inventory:distribution:manage", "inventory:manage"), h.CancelDistribution)
		}
	}
}

// ListBalances mengembalikan daftar saldo stok per depo dengan filter opsional.
func (h *Handler) ListBalances(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	params := ListBalanceParams{
		StorageID: strings.TrimSpace(c.Query("storage_id")),
		ItemID:    strings.TrimSpace(c.Query("item_id")),
		Page:      page,
		Limit:     limit,
	}
	if low := strings.TrimSpace(c.Query("is_low_stock")); low != "" {
		b, err := strconv.ParseBool(low)
		if err == nil {
			params.IsLowStock = &b
		}
	}

	rows, total, err := h.service.ListBalances(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.SuccessWithMeta(c, http.StatusOK, "Daftar saldo stok berhasil diambil", rows, buildPagination(page, limit, total))
}

// GetStockIntelligence mengembalikan snapshot on-hand lokasi, on-hand RS, min/maks, dan rata-rata pemakaian harian.
func (h *Handler) GetStockIntelligence(c *gin.Context) {
	storageID := strings.TrimSpace(c.Query("storage_id"))
	usageDays, _ := strconv.Atoi(c.DefaultQuery("usage_window_days", "30"))

	var itemIDs []string
	for _, q := range c.QueryArray("item_ids") {
		for _, part := range strings.Split(q, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				itemIDs = append(itemIDs, trimmed)
			}
		}
	}
	if single := strings.TrimSpace(c.Query("item_id")); single != "" {
		itemIDs = append(itemIDs, single)
	}
	if len(itemIDs) > 200 {
		response.Error(c, http.StatusBadRequest, "Maksimal 200 item per permintaan stock intelligence", nil)
		return
	}

	intel, err := h.service.GetStockIntelligence(c.Request.Context(), storageID, itemIDs, usageDays)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Informasi stok item berhasil diambil", intel)
}

// GetBalanceByID mengembalikan detail saldo stok beserta batch aktif FEFO.
func (h *Handler) GetBalanceByID(c *gin.Context) {
	id := c.Param("id")
	res, err := h.service.GetBalanceByID(c.Request.Context(), id)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail saldo stok berhasil diambil", res)
}

// ListMovements mengembalikan buku besar kartu stok untuk satu saldo depo.
func (h *Handler) ListMovements(c *gin.Context) {
	balanceID := c.Param("id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	params := ListMovementParams{
		Page:  page,
		Limit: limit,
	}
	if mt := strings.TrimSpace(c.Query("movement_type")); mt != "" {
		t := MovementType(strings.ToUpper(mt))
		if t.IsValid() {
			params.MovementType = &t
		}
	}

	rows, total, err := h.service.ListMovements(c.Request.Context(), balanceID, params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Kartu stok berhasil diambil", rows, buildPagination(page, limit, total))
}

// UpdateThreshold memperbarui nilai min_stock dan max_stock untuk saldo stok.
func (h *Handler) UpdateThreshold(c *gin.Context) {
	var req UpdateThresholdRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}

	res, err := h.service.UpdateThreshold(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Batas stok minimum dan maksimum berhasil diperbarui", res)
}

// TransferStock mengeksekusi mutasi stok antar-depo secara FEFO.
func (h *Handler) TransferStock(c *gin.Context) {
	var req TransferStockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request tidak valid", nil)
		return
	}

	res, err := h.service.TransferStock(enrichAuditContext(c), TransferStockCommand{
		FromStorageID:  req.FromStorageID,
		ToStorageID:    req.ToStorageID,
		ItemID:         req.ItemID,
		Quantity:       req.Quantity,
		ReferenceID:    req.ReferenceID,
		IdempotencyKey: req.IdempotencyKey,
		Notes:          req.Notes,
		Actor:          getOperator(c),
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Mutasi stok antar depo berhasil diproses", res)
}

func (h *Handler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		c.AbortWithStatus(499)
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(c, http.StatusGatewayTimeout, "Permintaan ke layanan inventory melebihi batas waktu", nil)
	case errors.Is(err, ErrBalanceNotFound),
		errors.Is(err, ErrBatchNotFound),
		errors.Is(err, ErrOpnameNotFound),
		errors.Is(err, ErrTransferRequestNotFound),
		errors.Is(err, ErrDistributionRequestNotFound),
		errors.Is(err, ErrDistributionNotFound):
		response.Error(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, sitecontext.ErrSiteContextMissing),
		errors.Is(err, sitecontext.ErrCrossSiteForbidden):
		response.Error(c, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, ErrInsufficientStock),
		errors.Is(err, ErrInsufficientBatchStock),
		errors.Is(err, ErrReservationExceedsStock),
		errors.Is(err, ErrBatchInactive),
		errors.Is(err, ErrDuplicateIdempotencyKey),
		errors.Is(err, ErrCrossSiteOperationNotAllowed),
		errors.Is(err, ErrAccountNotPostable),
		errors.Is(err, ErrInvalidAccountType),
		errors.Is(err, ErrStorageNotAllowed),
		errors.Is(err, ErrVirtualStorageNotFound),
		errors.Is(err, ErrOpnameInvalidTransition),
		errors.Is(err, ErrOpnameInvalidVariance),
		errors.Is(err, ErrOpnameBelowReserved),
		errors.Is(err, ErrOpnameItemNotStockable),
		errors.Is(err, ErrOpnameProductLineCOAMissing),
		errors.Is(err, ErrTransferRequestInvalidState),
		errors.Is(err, ErrTransferRequestMakerChecker),
		errors.Is(err, ErrTransferRequestInvalidApproveQt),
		errors.Is(err, ErrDistributionRequestInvalidState),
		errors.Is(err, ErrDistributionRequestCannotClose),
		errors.Is(err, ErrDistributionInvalidState),
		errors.Is(err, ErrDistributionItemNotInRequest),
		errors.Is(err, ErrDistributionQtyExceedsRequest),
		errors.Is(err, ErrDistributionInvalidReceiveQty),
		errors.Is(err, ErrDistributionDiscrepancyReasonReq),
		errors.Is(err, ErrDistributionMakerChecker),
		errors.Is(err, ErrDistributionReceiverSameAsDeliverer):
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, ErrInvalidQuantity),
		errors.Is(err, ErrInvalidThreshold),
		errors.Is(err, ErrInvalidPrice),
		errors.Is(err, ErrBatchAndExpiryRequired),
		errors.Is(err, ErrInvalidReference),
		errors.Is(err, ErrOpnameEmptyItems),
		errors.Is(err, ErrOpnameReasonRequired),
		errors.Is(err, ErrOpnameInvalidType),
		errors.Is(err, ErrInvalidDateFormat),
		errors.Is(err, ErrIdempotencyRequired),
		errors.Is(err, ErrReasonRequired),
		errors.Is(err, ErrTransferRequestEmptyItems),
		errors.Is(err, ErrTransferRequestSameStorage),
		errors.Is(err, ErrDistributionRequestEmptyItems),
		errors.Is(err, ErrDistributionRequestDuplicateItem),
		errors.Is(err, ErrDistributionRequestSameStorage),
		errors.Is(err, ErrDistributionEmptyItems),
		errors.Is(err, ErrDistributionSameStorage),
		errors.Is(err, ErrDistributionDuplicateBatch):
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
	default:
		log.Printf("[INVENTORY][ERROR] %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan pada layanan inventory", nil)
	}
}

func buildPagination(page, limit int, total int64) response.PaginationMeta {
	p, l := normalizePagination(page, limit, 20, 100)
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(l)))
	}
	return response.PaginationMeta{
		CurrentPage: p,
		PerPage:     l,
		TotalItems:  total,
		TotalPages:  totalPages,
	}
}
