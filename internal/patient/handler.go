package patient

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"hosim-go/internal/audit"
	"hosim-go/internal/middleware"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

func enrichAuditContext(c *gin.Context) context.Context {
	principal := middleware.GetPrincipal(c)
	return audit.ContextWithActor(c.Request.Context(), audit.ActorInfo{
		ActorID:       principal.UserID,
		ActorUsername: principal.Username,
		ActorRole:     principal.Role,
		CorrelationID: strings.TrimSpace(c.GetHeader("X-Correlation-ID")),
	})
}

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
	return "petugas-loket"
}

func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	patients := router.Group("/patients")
	{
		patients.POST("", middleware.RequirePermission("patient:create"), h.Create)
		patients.GET("", middleware.RequirePermission("patient:read"), h.List)
		patients.GET("/:id", middleware.RequirePermission("patient:read"), h.GetByID)
		patients.GET("/nik/:nik", middleware.RequirePermission("patient:read"), h.GetByNIK)
		patients.GET("/rm/:rmNo", middleware.RequirePermission("patient:read"), h.GetByMedicalRecordNo)
		patients.PUT("/:id", middleware.RequirePermission("patient:update"), h.Update)
		patients.DELETE("/:id", middleware.RequirePermission("patient:delete"), h.Delete)
	}
}

func (h *Handler) Create(ctx *gin.Context) {
	var req CreatePatientRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", err.Error())
		return
	}

	operatorID := getOperator(ctx)

	patient, err := h.service.RegisterPatient(enrichAuditContext(ctx), req, operatorID)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) {
			response.Error(ctx, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrNIKAlreadyExists) || errors.Is(err, ErrMedicalRecordNoExists) {
			response.Error(ctx, http.StatusConflict, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrInvalidDateFormat) || errors.Is(err, ErrBirthDateInFuture) ||
			errors.Is(err, ErrInvalidNIKFormat) || errors.Is(err, ErrInvalidFamilyCardFormat) ||
			errors.Is(err, ErrInvalidGender) || errors.Is(err, ErrInvalidEmail) ||
			errors.Is(err, ErrInvalidDeceasedDate) || errors.Is(err, ErrMaxMedicalRecordExceeded) ||
			errors.Is(err, ErrInvalidMedicalRecordFormat) || errors.Is(err, ErrInvalidInsuranceExpiryDateFormat) ||
			errors.Is(err, ErrCustomerNotFound) {
			response.Error(ctx, http.StatusBadRequest, err.Error(), nil)
			return
		}
		response.Error(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(ctx, http.StatusCreated, "Pasien berhasil didaftarkan", patient)

}

func (h *Handler) List(ctx *gin.Context) {
	params := ListParams{
		Page:   1,
		Limit:  10,
		Search: ctx.Query("search"),
	}
	if ctx.Query("page") != "" {
		page, err := strconv.Atoi(ctx.Query("page"))
		if err != nil {
			response.Error(ctx, http.StatusBadRequest, "Invalid page number", nil)
			return
		}
		params.Page = page
	}
	if ctx.Query("limit") != "" {
		limit, err := strconv.Atoi(ctx.Query("limit"))
		if err != nil {
			response.Error(ctx, http.StatusBadRequest, "Invalid limit", nil)
			return
		}
		params.Limit = limit
	}

	patients, count, err := h.service.ListPatients(ctx.Request.Context(), params)
	if err != nil {
		response.Error(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(ctx, http.StatusOK, "List pasien berhasil diambil", gin.H{
		"data":  patients,
		"count": count,
	})
}

func (h *Handler) GetByID(ctx *gin.Context) {
	id := ctx.Param("id")
	patient, err := h.service.GetPatientByID(enrichAuditContext(ctx), id)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) {
			response.Error(ctx, http.StatusForbidden, err.Error(), nil)
			return
		}
		response.Error(ctx, http.StatusNotFound, "Pasien tidak ditemukan", nil)
		return
	}
	response.Success(ctx, http.StatusOK, "Pasien berhasil diambil", patient)
}

func (h *Handler) GetByNIK(ctx *gin.Context) {
	nik := ctx.Param("nik")
	patient, err := h.service.GetPatientByNIK(enrichAuditContext(ctx), nik)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) {
			response.Error(ctx, http.StatusForbidden, err.Error(), nil)
			return
		}
		response.Error(ctx, http.StatusNotFound, "Pasien tidak ditemukan", nil)
		return
	}
	response.Success(ctx, http.StatusOK, "Pasien berhasil diambil", patient)
}

func (h *Handler) GetByMedicalRecordNo(ctx *gin.Context) {
	rmNo := ctx.Param("rmNo")
	patient, err := h.service.GetPatientByMedicalRecordNo(enrichAuditContext(ctx), rmNo)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) {
			response.Error(ctx, http.StatusForbidden, err.Error(), nil)
			return
		}
		response.Error(ctx, http.StatusNotFound, "Pasien tidak ditemukan", nil)
		return
	}
	response.Success(ctx, http.StatusOK, "Pasien berhasil diambil", patient)
}

func (h *Handler) Update(ctx *gin.Context) {
	id := ctx.Param("id")
	var req UpdatePatientRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}
	operatorID := getOperator(ctx)

	patient, err := h.service.UpdatePatient(enrichAuditContext(ctx), id, req, operatorID)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) {
			response.Error(ctx, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrPatientNotFound) {
			response.Error(ctx, http.StatusNotFound, "Pasien tidak ditemukan", err.Error())
			return
		}
		if errors.Is(err, ErrNIKAlreadyExists) {
			response.Error(ctx, http.StatusConflict, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrInvalidDateFormat) || errors.Is(err, ErrBirthDateInFuture) ||
			errors.Is(err, ErrInvalidNIKFormat) || errors.Is(err, ErrInvalidFamilyCardFormat) ||
			errors.Is(err, ErrInvalidGender) || errors.Is(err, ErrInvalidEmail) ||
			errors.Is(err, ErrInvalidDeceasedDate) || errors.Is(err, ErrMaxMedicalRecordExceeded) ||
			errors.Is(err, ErrInvalidMedicalRecordFormat) || errors.Is(err, ErrInvalidInsuranceExpiryDateFormat) ||
			errors.Is(err, ErrCustomerNotFound) {
			response.Error(ctx, http.StatusBadRequest, err.Error(), nil)
			return
		}
		response.Error(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(ctx, http.StatusOK, "Pasien berhasil diupdate", patient)
}

func (h *Handler) Delete(ctx *gin.Context) {
	id := ctx.Param("id")
	operatorID := getOperator(ctx)

	err := h.service.DeletePatient(enrichAuditContext(ctx), id, operatorID)
	if err != nil {
		if errors.Is(err, sitecontext.ErrSiteContextMissing) {
			response.Error(ctx, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrPatientNotFound) {
			response.Error(ctx, http.StatusNotFound, "Pasien tidak ditemukan", err.Error())
			return
		}
		response.Error(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(ctx, http.StatusOK, "Pasien berhasil dihapus", nil)
}
