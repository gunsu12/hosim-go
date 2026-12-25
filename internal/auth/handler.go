package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"hosim-go/internal/audit"
	"hosim-go/internal/middleware"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/response"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service        Service
	jwtSecret      string
	siteMiddleware gin.HandlerFunc
}

func NewHandler(service Service, jwtSecret string, siteMiddleware ...gin.HandlerFunc) *Handler {
	var sm gin.HandlerFunc
	if len(siteMiddleware) > 0 {
		sm = siteMiddleware[0]
	}
	return &Handler{
		service:        service,
		jwtSecret:      jwtSecret,
		siteMiddleware: sm,
	}
}

func enrichAuditContext(c *gin.Context) context.Context {
	principal := middleware.GetPrincipal(c)
	return audit.ContextWithActor(c.Request.Context(), audit.ActorInfo{
		ActorID:       principal.UserID,
		ActorUsername: principal.Username,
		ActorRole:     principal.Role,
		CorrelationID: strings.TrimSpace(c.GetHeader("X-Correlation-ID")),
	})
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

func (h *Handler) RegisterRoutes(router *gin.RouterGroup) {
	authGroup := router.Group("/auth")
	{
		authGroup.POST("/register", h.Register)
		authGroup.POST("/login", h.Login)
		authGroup.POST("/refresh", h.RefreshToken)
		authGroup.POST("/logout", h.Logout)

		// Endpoint terproteksi yang membutuhkan token JWT
		protected := authGroup.Group("")
		protected.Use(middleware.AuthMiddleware(h.jwtSecret))
		if h.siteMiddleware != nil {
			protected.Use(h.siteMiddleware)
		}
		{
			protected.GET("/me", h.GetMe)

			// Manajemen Pengguna (Users)
			usersGroup := protected.Group("/users")
			{
				usersGroup.GET("", middleware.RequirePermission("user:read"), h.ListUsers)
				usersGroup.POST("", middleware.RequirePermission("user:create"), h.CreateUser)
				usersGroup.GET("/:id", middleware.RequirePermission("user:read"), h.GetUserByID)
				usersGroup.PUT("/:id", middleware.RequirePermission("user:update"), h.UpdateUser)
				usersGroup.DELETE("/:id", middleware.RequirePermission("user:delete"), h.DeleteUser)
				usersGroup.POST("/:id/transfer-site", middleware.RequireRole("ADMIN"), h.TransferUserSite)
				usersGroup.POST("/:id/link-practitioner", middleware.RequireAnyPermission("user:link_practitioner", "user:update"), h.LinkPractitioner)
				usersGroup.POST("/:id/unlink-practitioner", middleware.RequireAnyPermission("user:link_practitioner", "user:update"), h.UnlinkPractitioner)
			}

			// Manajemen Peran (Roles)
			rolesGroup := protected.Group("/roles")
			{
				rolesGroup.GET("", middleware.RequirePermission("role:read"), h.GetRoles)
				rolesGroup.POST("", middleware.RequireRole("ADMIN"), h.CreateRole)
				rolesGroup.GET("/:id", middleware.RequirePermission("role:read"), h.GetRoleByID)
				rolesGroup.PUT("/:id", middleware.RequireRole("ADMIN"), h.UpdateRole)
				rolesGroup.DELETE("/:id", middleware.RequireRole("ADMIN"), h.DeleteRole)
			}

			// Manajemen Hak Akses (Permissions)
			permsGroup := protected.Group("/permissions")
			{
				permsGroup.GET("", middleware.RequirePermission("role:read"), h.GetPermissions)
				permsGroup.POST("", middleware.RequireRole("ADMIN"), h.CreatePermission)
				permsGroup.PUT("/:id", middleware.RequireRole("ADMIN"), h.UpdatePermission)
				permsGroup.DELETE("/:id", middleware.RequireRole("ADMIN"), h.DeletePermission)
			}
		}
	}
}

func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	result, err := h.service.Register(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, ErrSelfAdminRegister) || errors.Is(err, ErrSelfRegisterPrivilegedRole) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUsernameTaken) || errors.Is(err, ErrEmailTaken) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrSiteInactive) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] Register gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal saat mendaftarkan pengguna", nil)
		return
	}

	response.Success(c, http.StatusCreated, "Pendaftaran pengguna berhasil", result)
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Username dan password wajib diisi", nil)
		return
	}

	result, err := h.service.Login(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			response.Error(c, http.StatusUnauthorized, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserInactive) || errors.Is(err, ErrSiteInactive) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] Login gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal saat memproses login", nil)
		return
	}

	response.Success(c, http.StatusOK, "Login berhasil", result)
}

func (h *Handler) RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Refresh token wajib dikirim", nil)
		return
	}

	result, err := h.service.RefreshToken(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidRefreshToken) {
			response.Error(c, http.StatusUnauthorized, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserInactive) || errors.Is(err, ErrSiteInactive) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] RefreshToken gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal saat memperbarui sesi", nil)
		return
	}

	response.Success(c, http.StatusOK, "Token berhasil diperbarui", result)
}

func (h *Handler) Logout(c *gin.Context) {
	var req LogoutRequest
	_ = c.ShouldBindJSON(&req)

	if err := h.service.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		log.Printf("[AUTH][ERROR] Logout gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memproses logout", nil)
		return
	}

	response.Success(c, http.StatusOK, "Logout berhasil", nil)
}

func (h *Handler) GetMe(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if userID == "" {
		response.Error(c, http.StatusUnauthorized, "Pengguna belum terautentikasi", nil)
		return
	}

	result, err := h.service.GetMe(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] GetMe gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil profil pengguna", nil)
		return
	}

	response.Success(c, http.StatusOK, "Profil pengguna berhasil diambil", result)
}

// ========================================================
// User Handlers
// ========================================================

func (h *Handler) ListUsers(c *gin.Context) {
	search := c.Query("search")
	roleID := c.Query("role_id")
	siteID := c.Query("site_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	var isActive *bool
	if activeStr := c.Query("is_active"); activeStr != "" {
		b := activeStr == "true" || activeStr == "1"
		isActive = &b
	}

	users, total, err := h.service.ListUsers(c.Request.Context(), search, roleID, siteID, isActive, page, limit)
	if err != nil {
		log.Printf("[AUTH][ERROR] ListUsers gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil daftar pengguna", nil)
		return
	}

	response.Success(c, http.StatusOK, "Daftar pengguna berhasil diambil", gin.H{
		"data":  users,
		"count": total,
		"page":  page,
		"limit": limit,
	})
}

func (h *Handler) CreateUser(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	operator := getOperator(c)
	result, err := h.service.CreateUser(enrichAuditContext(c), req, operator)
	if err != nil {
		if errors.Is(err, sitecontext.ErrCrossSiteForbidden) || errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUsernameTaken) || errors.Is(err, ErrEmailTaken) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrSiteRequired) {
			response.Error(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrSiteNotFound) || errors.Is(err, ErrRoleNotFound) || errors.Is(err, ErrPractitionerNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrSiteInactive) {
			response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrPractitionerInactive) || errors.Is(err, ErrPractitionerAlreadyLinked) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] CreateUser gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal membuat pengguna", nil)
		return
	}

	response.Success(c, http.StatusCreated, "Pengguna berhasil dibuat", result)
}

func (h *Handler) GetUserByID(c *gin.Context) {
	id := c.Param("id")
	result, err := h.service.GetUserByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, sitecontext.ErrCrossSiteForbidden) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] GetUserByID gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil detail pengguna", nil)
		return
	}

	response.Success(c, http.StatusOK, "Detail pengguna berhasil diambil", result)
}

func (h *Handler) UpdateUser(c *gin.Context) {
	id := c.Param("id")
	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	operator := getOperator(c)
	result, err := h.service.UpdateUser(enrichAuditContext(c), id, req, operator)
	if err != nil {
		if errors.Is(err, sitecontext.ErrCrossSiteForbidden) || errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserNotFound) || errors.Is(err, ErrRoleNotFound) || errors.Is(err, ErrSiteNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrEmailTaken) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrDirectSiteChangeNotAllowed) || errors.Is(err, ErrSiteInactive) {
			response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrPractitionerNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrPractitionerInactive) || errors.Is(err, ErrPractitionerAlreadyLinked) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] UpdateUser gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memperbarui pengguna", nil)
		return
	}

	response.Success(c, http.StatusOK, "Data pengguna berhasil diperbarui", result)
}

func (h *Handler) DeleteUser(c *gin.Context) {
	id := c.Param("id")
	operator := getOperator(c)

	if err := h.service.DeleteUser(enrichAuditContext(c), id, operator); err != nil {
		if errors.Is(err, sitecontext.ErrCrossSiteForbidden) || errors.Is(err, ErrAdminRoleEscalation) || errors.Is(err, ErrCannotDeleteMainAdmin) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] DeleteUser gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal menghapus pengguna", nil)
		return
	}

	response.Success(c, http.StatusOK, "Pengguna berhasil dinonaktifkan/dihapus", nil)
}

// TransferUserSite memindahkan akun pengguna antar-RS secara atomik (khusus role ADMIN).
func (h *Handler) TransferUserSite(c *gin.Context) {
	id := c.Param("id")
	var req TransferUserSiteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: target_site_id dan reason wajib diisi (minimal 3 karakter)", nil)
		return
	}

	operator := getOperator(c)
	result, err := h.service.TransferUserSite(enrichAuditContext(c), id, req, operator)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) || errors.Is(err, ErrSiteNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrTransferReasonRequired) || errors.Is(err, ErrSiteRequired) {
			response.Error(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrSiteInactive) || errors.Is(err, ErrSameSiteTransfer) {
			response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] TransferUserSite gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memindahkan site pengguna", nil)
		return
	}

	response.Success(c, http.StatusOK, "Pengguna berhasil dipindahkan ke site tujuan. Sesi lama telah dicabut.", result)
}

func (h *Handler) LinkPractitioner(c *gin.Context) {
	id := c.Param("id")
	var req LinkPractitionerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	operator := getOperator(c)
	user, err := h.service.LinkPractitioner(enrichAuditContext(c), id, req.PractitionerID, operator)
	if err != nil {
		if errors.Is(err, sitecontext.ErrCrossSiteForbidden) || errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserNotFound) || errors.Is(err, ErrPractitionerNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrPractitionerInactive) || errors.Is(err, ErrPractitionerAlreadyLinked) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] LinkPractitioner gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal menghubungkan tenaga medis", nil)
		return
	}

	response.Success(c, http.StatusOK, "Berhasil menghubungkan pengguna ke tenaga medis", user)
}

func (h *Handler) UnlinkPractitioner(c *gin.Context) {
	id := c.Param("id")
	operator := getOperator(c)
	user, err := h.service.UnlinkPractitioner(enrichAuditContext(c), id, operator)
	if err != nil {
		if errors.Is(err, sitecontext.ErrCrossSiteForbidden) || errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrUserNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] UnlinkPractitioner gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memutuskan hubungan tenaga medis", nil)
		return
	}

	response.Success(c, http.StatusOK, "Berhasil memutuskan hubungan pengguna dari tenaga medis", user)
}

// ========================================================
// Role Handlers
// ========================================================

func (h *Handler) GetRoles(c *gin.Context) {
	roles, err := h.service.GetRoles(c.Request.Context())
	if err != nil {
		log.Printf("[AUTH][ERROR] GetRoles gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil data role", nil)
		return
	}
	response.Success(c, http.StatusOK, "Daftar role berhasil diambil", roles)
}

func (h *Handler) GetRoleByID(c *gin.Context) {
	id := c.Param("id")
	role, err := h.service.GetRoleByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] GetRoleByID gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil detail role", nil)
		return
	}
	response.Success(c, http.StatusOK, "Detail role berhasil diambil", role)
}

func (h *Handler) CreateRole(c *gin.Context) {
	var req CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	role, err := h.service.CreateRole(enrichAuditContext(c), req)
	if err != nil {
		if errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrRoleCodeTaken) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] CreateRole gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal membuat role", nil)
		return
	}

	response.Success(c, http.StatusCreated, "Role berhasil dibuat", role)
}

func (h *Handler) UpdateRole(c *gin.Context) {
	id := c.Param("id")
	var req UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	role, err := h.service.UpdateRole(enrichAuditContext(c), id, req)
	if err != nil {
		if errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrRoleNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] UpdateRole gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memperbarui role", nil)
		return
	}

	response.Success(c, http.StatusOK, "Role berhasil diperbarui", role)
}

func (h *Handler) DeleteRole(c *gin.Context) {
	id := c.Param("id")
	if err := h.service.DeleteRole(enrichAuditContext(c), id); err != nil {
		if errors.Is(err, ErrRoleNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		if errors.Is(err, ErrCannotDeleteAdmin) || errors.Is(err, ErrAdminRoleEscalation) {
			response.Error(c, http.StatusForbidden, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] DeleteRole gagal: %v", err)
		response.Error(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	response.Success(c, http.StatusOK, "Role berhasil dihapus", nil)
}

// ========================================================
// Permission Handlers
// ========================================================

func (h *Handler) GetPermissions(c *gin.Context) {
	perms, err := h.service.GetPermissions(c.Request.Context())
	if err != nil {
		log.Printf("[AUTH][ERROR] GetPermissions gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal mengambil data permissions", nil)
		return
	}
	response.Success(c, http.StatusOK, "Daftar permissions berhasil diambil", perms)
}

func (h *Handler) CreatePermission(c *gin.Context) {
	var req CreatePermissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	perm, err := h.service.CreatePermission(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, ErrPermCodeTaken) {
			response.Error(c, http.StatusConflict, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] CreatePermission gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal membuat permission", nil)
		return
	}

	response.Success(c, http.StatusCreated, "Permission berhasil dibuat", perm)
}

func (h *Handler) UpdatePermission(c *gin.Context) {
	id := c.Param("id")
	var req UpdatePermissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "Validasi gagal: format data tidak sesuai", nil)
		return
	}

	perm, err := h.service.UpdatePermission(c.Request.Context(), id, req)
	if err != nil {
		if errors.Is(err, ErrPermissionNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] UpdatePermission gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal memperbarui permission", nil)
		return
	}

	response.Success(c, http.StatusOK, "Permission berhasil diperbarui", perm)
}

func (h *Handler) DeletePermission(c *gin.Context) {
	id := c.Param("id")
	if err := h.service.DeletePermission(c.Request.Context(), id); err != nil {
		if errors.Is(err, ErrPermissionNotFound) {
			response.Error(c, http.StatusNotFound, err.Error(), nil)
			return
		}
		log.Printf("[AUTH][ERROR] DeletePermission gagal: %v", err)
		response.Error(c, http.StatusInternalServerError, "Gagal menghapus permission", nil)
		return
	}

	response.Success(c, http.StatusOK, "Permission berhasil dihapus", nil)
}
