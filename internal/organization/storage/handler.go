package storage

import (
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"hosim-go/internal/middleware"
	"hosim-go/pkg/enums"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// StorageListItem adalah DTO ringkas untuk daftar lokasi gudang/depo.
type StorageListItem struct {
	ID            string            `json:"id"`
	DepartementID *string           `json:"departement_id,omitempty"`
	Name          string            `json:"name"`
	Type          enums.StorageType `json:"storage_type"`
	Location      string            `json:"location"`
}

// Handler menyediakan endpoint read-only daftar gudang/depo untuk lookup modul lain.
type Handler struct {
	repo Repository
}

// NewHandler membuat instance Handler storage dengan repository berbasis GORM.
func NewHandler(db *gorm.DB) *Handler {
	return &Handler{repo: NewRepository(db)}
}

// NewHandlerWithRepo membuat instance Handler storage dengan Repository injeksi.
func NewHandlerWithRepo(repo Repository) *Handler {
	return &Handler{repo: repo}
}

// RegisterRoutes mendaftarkan endpoint GET /storages pada router terproteksi.
func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	router.GET(
		"/storages",
		middleware.RequireAnyPermission(
			"storage:read",
			"inventory:read",
			"procurement:requisition:read",
			"procurement:po:read",
			"procurement:receipt:read",
			"procurement:return:read",
		),
		h.List,
	)
}

// List mengembalikan daftar lokasi gudang/depo aktif terpaginasi.
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "200"))
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}

	excl, _ := strconv.ParseBool(strings.TrimSpace(c.Query("exclude_virtual")))
	rows, total, err := h.repo.List(c.Request.Context(), ListParams{
		ExcludeVirtual: excl,
		Search:         strings.TrimSpace(c.Query("search")),
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		log.Printf("[STORAGE][ERROR] gagal mengambil daftar lokasi gudang: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil daftar lokasi gudang", nil)
		return
	}

	res := make([]StorageListItem, len(rows))
	for i, s := range rows {
		res[i] = StorageListItem{
			ID:            s.ID,
			DepartementID: s.DepartementID,
			Name:          s.Name,
			Type:          s.Type,
			Location:      s.Location,
		}
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}
	response.SuccessWithMeta(c, http.StatusOK, "Daftar lokasi gudang berhasil diambil", res, response.PaginationMeta{
		CurrentPage: page,
		PerPage:     limit,
		TotalItems:  total,
		TotalPages:  totalPages,
	})
}
