package inventory

import (
	"net/http"
	"strconv"
	"strings"

	"hosim-go/internal/middleware"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

func canViewInventoryCost(c *gin.Context) bool {
	return middleware.HasAnyPermission(c, "inventory:read", "inventory:manage")
}

func redactDistributionCost(d *DistributionResponse) {
	if d == nil {
		return
	}
	for i := range d.Items {
		d.Items[i].UnitHNA = nil
		d.Items[i].UnitCost = nil
	}
}

type publicAvailableBatchResponse struct {
	BatchID             string          `json:"batch_id"`
	StockBalanceID      string          `json:"stock_balance_id"`
	StorageID           string          `json:"storage_id"`
	ItemID              string          `json:"item_id"`
	BatchNumber         string          `json:"batch_number"`
	ExpiredDate         string          `json:"expired_date"`
	Quantity            decimal.Decimal `json:"quantity"`
	AvailableBalanceQty decimal.Decimal `json:"available_balance_qty"`
	IsActive            bool            `json:"is_active"`
}

// ==================== Distribution Requests ====================

func (h *Handler) ListDistributionRequests(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	params := ListDistributionRequestsParams{
		FromStorageID: strings.TrimSpace(c.Query("from_storage_id")),
		ToStorageID:   strings.TrimSpace(c.Query("to_storage_id")),
		Search:        strings.TrimSpace(c.Query("search")),
		Page:          page,
		Limit:         limit,
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := DistributionRequestStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	if pr := strings.TrimSpace(c.Query("priority")); pr != "" {
		p := TransferRequestPriority(strings.ToUpper(pr))
		if p.IsValid() {
			params.Priority = &p
		}
	}
	rows, total, err := h.service.ListDistributionRequests(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar permintaan distribusi berhasil diambil", rows, buildPagination(page, limit, total))
}

func (h *Handler) CreateDistributionRequest(c *gin.Context) {
	var req CreateDistributionRequestPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request permintaan distribusi tidak valid", nil)
		return
	}
	res, err := h.service.CreateDistributionRequest(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf permintaan distribusi berhasil dibuat", res)
}

func (h *Handler) UpdateDistributionRequest(c *gin.Context) {
	var req UpdateDistributionRequestPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request revisi permintaan distribusi tidak valid", nil)
		return
	}
	res, err := h.service.UpdateDistributionRequest(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf permintaan distribusi berhasil diperbarui", res)
}

func (h *Handler) GetDistributionRequestByID(c *gin.Context) {
	res, err := h.service.GetDistributionRequestByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail permintaan distribusi berhasil diambil", res)
}

func (h *Handler) ProposeDistributionRequest(c *gin.Context) {
	res, err := h.service.ProposeDistributionRequest(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan distribusi berhasil diajukan ke gudang", res)
}

func (h *Handler) RejectDistributionRequest(c *gin.Context) {
	var req RejectTransferRequestPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan penolakan wajib diisi", nil)
		return
	}
	res, err := h.service.RejectDistributionRequest(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan distribusi berhasil ditolak", res)
}

func (h *Handler) CloseDistributionRequest(c *gin.Context) {
	var req CloseDistributionRequestPayload
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CloseDistributionRequest(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan distribusi berhasil ditutup", res)
}

func (h *Handler) CancelDistributionRequest(c *gin.Context) {
	var req CancelDocumentRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CancelDistributionRequest(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan distribusi berhasil dibatalkan", res)
}

// ==================== Stock Distributions ====================

func (h *Handler) ListAvailableBatches(c *gin.Context) {
	storageID := strings.TrimSpace(c.Query("storage_id"))
	itemID := strings.TrimSpace(c.Query("item_id"))
	if storageID == "" || itemID == "" {
		response.Error(c, http.StatusBadRequest, "Parameter storage_id dan item_id wajib diisi", nil)
		return
	}
	rows, err := h.service.ListAvailableBatches(c.Request.Context(), storageID, itemID)
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redacted := make([]publicAvailableBatchResponse, len(rows))
		for i, rw := range rows {
			redacted[i] = publicAvailableBatchResponse{
				BatchID:             rw.BatchID,
				StockBalanceID:      rw.StockBalanceID,
				StorageID:           rw.StorageID,
				ItemID:              rw.ItemID,
				BatchNumber:         rw.BatchNumber,
				ExpiredDate:         rw.ExpiredDate,
				Quantity:            rw.Quantity,
				AvailableBalanceQty: rw.AvailableBalanceQty,
				IsActive:            rw.IsActive,
			}
		}
		response.Success(c, http.StatusOK, "Daftar batch tersedia berhasil diambil", redacted)
		return
	}
	response.Success(c, http.StatusOK, "Daftar batch tersedia berhasil diambil", rows)
}

func (h *Handler) ListDistributions(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	inTransit, _ := strconv.ParseBool(strings.TrimSpace(c.Query("in_transit_only")))
	params := ListDistributionsParams{
		DistributionRequestID: strings.TrimSpace(c.Query("distribution_request_id")),
		FromStorageID:         strings.TrimSpace(c.Query("from_storage_id")),
		ToStorageID:           strings.TrimSpace(c.Query("to_storage_id")),
		InTransitOnly:         inTransit,
		Search:                strings.TrimSpace(c.Query("search")),
		Page:                  page,
		Limit:                 limit,
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := DistributionStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	rows, total, err := h.service.ListDistributions(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		for i := range rows {
			redactDistributionCost(&rows[i])
		}
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar dokumen distribusi berhasil diambil", rows, buildPagination(page, limit, total))
}

func (h *Handler) CreateDistribution(c *gin.Context) {
	var req CreateDistributionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request distribusi tidak valid", nil)
		return
	}
	res, err := h.service.CreateDistribution(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusCreated, "Dokumen distribusi berhasil dibuat", res)
}

func (h *Handler) UpdateDistribution(c *gin.Context) {
	var req UpdateDistributionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request revisi distribusi tidak valid", nil)
		return
	}
	res, err := h.service.UpdateDistribution(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Dokumen distribusi berhasil diperbarui", res)
}

func (h *Handler) GetDistributionByID(c *gin.Context) {
	res, err := h.service.GetDistributionByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Detail dokumen distribusi berhasil diambil", res)
}

func (h *Handler) ApproveDistribution(c *gin.Context) {
	res, err := h.service.ApproveDistribution(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Dokumen distribusi berhasil disetujui", res)
}

func (h *Handler) DeliverDistribution(c *gin.Context) {
	var req DeliverDistributionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	res, err := h.service.DeliverDistribution(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Barang distribusi berhasil dikirim ke lokasi virtual transit", res)
}

func (h *Handler) ConfirmDistribution(c *gin.Context) {
	var req ConfirmDistributionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format konfirmasi penerimaan tidak valid", nil)
		return
	}
	res, err := h.service.ConfirmDistribution(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Penerimaan barang distribusi berhasil dikonfirmasi", res)
}

func (h *Handler) RejectDistribution(c *gin.Context) {
	var req RejectDistributionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key dan alasan penolakan wajib diisi", nil)
		return
	}
	res, err := h.service.RejectDistribution(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Barang distribusi ditolak dan dikembalikan ke gudang asal", res)
}

func (h *Handler) CancelDistribution(c *gin.Context) {
	var req CancelDocumentRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CancelDistribution(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	if !canViewInventoryCost(c) {
		redactDistributionCost(res)
	}
	response.Success(c, http.StatusOK, "Dokumen distribusi berhasil dibatalkan", res)
}
