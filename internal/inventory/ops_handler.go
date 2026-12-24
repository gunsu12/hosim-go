package inventory

import (
	"net/http"
	"strconv"
	"strings"

	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

func (h *Handler) ListExpiringBatches(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	days, _ := strconv.Atoi(c.DefaultQuery("days", "90"))
	includeExpired := c.DefaultQuery("include_expired", "true") != "false"
	onlyActive := c.DefaultQuery("only_active", "true") != "false"

	rows, total, err := h.service.ListExpiringBatches(c.Request.Context(), ListExpiringBatchesParams{
		StorageID:      strings.TrimSpace(c.Query("storage_id")),
		Days:           days,
		IncludeExpired: includeExpired,
		OnlyActive:     onlyActive,
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar batch mendekati kedaluwarsa berhasil diambil", rows, buildPagination(page, limit, total))
}

func (h *Handler) UpdateBatchStatus(c *gin.Context) {
	var req UpdateBatchStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request status batch tidak valid", nil)
		return
	}
	res, err := h.service.UpdateBatchStatus(enrichAuditContext(c), c.Param("batch_id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Status batch stok berhasil diperbarui", res)
}

func (h *Handler) ListOpnames(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	params := ListOpnamesParams{
		StorageID: strings.TrimSpace(c.Query("storage_id")),
		Search:    strings.TrimSpace(c.Query("search")),
		Page:      page,
		Limit:     limit,
	}
	if ot := strings.TrimSpace(c.Query("opname_type")); ot != "" {
		t := OpnameType(strings.ToUpper(ot))
		if t.IsValid() {
			params.OpnameType = &t
		}
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := OpnameStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	rows, total, err := h.service.ListOpnames(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar dokumen stock opname berhasil diambil", rows, buildPagination(page, limit, total))
}

func (h *Handler) CreateOpnameDraft(c *gin.Context) {
	var req CreateOpnameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request stock opname tidak valid", nil)
		return
	}
	res, err := h.service.CreateOpnameDraft(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Draf stock opname berhasil dibuat", res)
}

func (h *Handler) UpdateOpnameDraft(c *gin.Context) {
	var req UpdateOpnameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request revisi stock opname tidak valid", nil)
		return
	}
	res, err := h.service.UpdateOpnameDraft(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf stock opname berhasil diperbarui", res)
}

func (h *Handler) GetOpnameByID(c *gin.Context) {
	res, err := h.service.GetOpnameByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail stock opname berhasil diambil", res)
}

func (h *Handler) PostOpname(c *gin.Context) {
	var req PostOpnameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	res, err := h.service.PostOpname(enrichAuditContext(c), c.Param("id"), req.IdempotencyKey, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Stock opname berhasil diposting", res)
}

func (h *Handler) CancelOpname(c *gin.Context) {
	var req CancelDocumentRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CancelOpname(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Draf stock opname berhasil dibatalkan", res)
}

func (h *Handler) ListTransferRequests(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	params := ListTransferRequestsParams{
		FromStorageID: strings.TrimSpace(c.Query("from_storage_id")),
		ToStorageID:   strings.TrimSpace(c.Query("to_storage_id")),
		Search:        strings.TrimSpace(c.Query("search")),
		Page:          page,
		Limit:         limit,
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		s := TransferRequestStatus(strings.ToUpper(st))
		if s.IsValid() {
			params.Status = &s
		}
	}
	rows, total, err := h.service.ListTransferRequests(c.Request.Context(), params)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar permintaan mutasi depo berhasil diambil", rows, buildPagination(page, limit, total))
}

func (h *Handler) CreateTransferRequest(c *gin.Context) {
	var req CreateTransferRequestPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Format request permintaan mutasi tidak valid", nil)
		return
	}
	res, err := h.service.CreateTransferRequest(enrichAuditContext(c), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "Permintaan mutasi depo berhasil dibuat", res)
}

func (h *Handler) GetTransferRequestByID(c *gin.Context) {
	res, err := h.service.GetTransferRequestByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Detail permintaan mutasi depo berhasil diambil", res)
}

func (h *Handler) SubmitTransferRequest(c *gin.Context) {
	res, err := h.service.SubmitTransferRequest(enrichAuditContext(c), c.Param("id"), getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan mutasi depo berhasil diajukan", res)
}

func (h *Handler) ApproveTransferRequest(c *gin.Context) {
	var req ApproveTransferRequestPayload
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.ApproveTransferRequest(enrichAuditContext(c), c.Param("id"), req, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan mutasi depo berhasil disetujui", res)
}

func (h *Handler) RejectTransferRequest(c *gin.Context) {
	var req RejectTransferRequestPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Alasan penolakan wajib diisi", nil)
		return
	}
	res, err := h.service.RejectTransferRequest(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan mutasi depo berhasil ditolak", res)
}

func (h *Handler) FulfillTransferRequest(c *gin.Context) {
	var req FulfillTransferRequestPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "idempotency_key wajib diisi", nil)
		return
	}
	res, err := h.service.FulfillTransferRequest(enrichAuditContext(c), c.Param("id"), req.IdempotencyKey, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan mutasi depo berhasil dipenuhi", res)
}

func (h *Handler) CancelTransferRequest(c *gin.Context) {
	var req CancelDocumentRequest
	_ = c.ShouldBindJSON(&req)
	res, err := h.service.CancelTransferRequest(enrichAuditContext(c), c.Param("id"), req.Reason, getOperator(c))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "Permintaan mutasi depo berhasil dibatalkan", res)
}
