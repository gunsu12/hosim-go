package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/config"
	"hosim-go/internal/database"
	"hosim-go/internal/practitioner"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/jwt"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound               = errors.New("pengguna tidak ditemukan")
	ErrRoleNotFound               = errors.New("peran (role) tidak ditemukan")
	ErrPermissionNotFound         = errors.New("hak akses (permission) tidak ditemukan")
	ErrInvalidCredentials         = errors.New("username atau password tidak valid")
	ErrUserInactive               = errors.New("akun pengguna telah dinonaktifkan")
	ErrUsernameTaken              = errors.New("username sudah digunakan")
	ErrEmailTaken                 = errors.New("email sudah digunakan")
	ErrRoleCodeTaken              = errors.New("kode peran (role code) sudah digunakan")
	ErrPermCodeTaken              = errors.New("kode hak akses (permission code) sudah digunakan")
	ErrCannotDeleteAdmin          = errors.New("peran ADMIN adalah peran sistem bawaan dan tidak dapat dihapus")
	ErrInvalidRefreshToken        = errors.New("refresh token tidak valid atau telah kedaluwarsa")
	ErrPractitionerNotFound       = errors.New("tenaga medis tidak ditemukan")
	ErrPractitionerInactive       = errors.New("tenaga medis sedang tidak aktif")
	ErrPractitionerAlreadyLinked  = errors.New("tenaga medis sudah terhubung ke akun pengguna lain")
	ErrSelfAdminRegister          = errors.New("pendaftaran mandiri tidak diizinkan untuk peran ADMIN")
	ErrSelfRegisterPrivilegedRole = errors.New("pendaftaran mandiri hanya diizinkan untuk peran STAFF, peran lain harus dibuat oleh administrator")
	ErrSiteRequired               = errors.New("rumah sakit / site wajib ditentukan untuk akun non-ADMIN")
	ErrSiteNotFound               = errors.New("rumah sakit / site tidak ditemukan")
	ErrSiteInactive               = errors.New("rumah sakit / site sedang tidak aktif")
	ErrSameSiteTransfer           = errors.New("site tujuan harus berbeda dari site pengguna saat ini")
	ErrDirectSiteChangeNotAllowed = errors.New("perpindahan site pengguna harus dilakukan melalui aksi Transfer Site")
	ErrTransferReasonRequired     = errors.New("alasan perpindahan site wajib diisi minimal 3 karakter")
	ErrAdminRoleEscalation        = errors.New("hanya ADMIN yang diizinkan menetapkan, mengubah, atau menghapus akun/peran ADMIN")
	ErrCannotDeleteMainAdmin      = errors.New("pengguna admin utama tidak dapat dihapus")
)

// SiteBasic memuat informasi ringkas site yang dibutuhkan modul auth.
type SiteBasic struct {
	ID       string
	Code     string
	Name     string
	IsActive bool
}

// SiteReader adalah port sempit untuk membaca metadata site dari modul organization/site.
type SiteReader interface {
	GetSiteBasicByID(ctx context.Context, id string) (*SiteBasic, error)
	GetDefaultSiteBasic(ctx context.Context) (*SiteBasic, error)
	ListSiteBasicsByIDs(ctx context.Context, ids []string) (map[string]SiteBasic, error)
}

// CacheInvalidator membersihkan cache middleware site context saat state user berubah.
type CacheInvalidator interface {
	InvalidateUser(userID string)
}

// ServiceOption mengonfigurasi dependency opsional Service auth.
type ServiceOption func(*service)

func WithTransactionManager(tm database.TransactionManager) ServiceOption {
	return func(s *service) { s.txManager = tm }
}

func WithAuditWriter(w audit.AuditWriter) ServiceOption {
	return func(s *service) { s.auditWriter = w }
}

func WithSiteReader(r SiteReader) ServiceOption {
	return func(s *service) { s.siteReader = r }
}

func WithCacheInvalidator(c CacheInvalidator) ServiceOption {
	return func(s *service) { s.cacheInvalidator = c }
}

func isPractitionerUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	errMsg := strings.ToLower(err.Error())
	return strings.Contains(errMsg, "uq_users_practitioner_id") ||
		(strings.Contains(errMsg, "practitioner_id") && (strings.Contains(errMsg, "duplicate") || strings.Contains(errMsg, "unique")))
}

// PractitionerReader mendefinisikan port sempit untuk validasi data tenaga medis dari modul practitioner
type PractitionerReader interface {
	GetPractitionerByID(ctx context.Context, id string) (*practitioner.Practitioner, error)
}

type Service interface {
	Register(ctx context.Context, req RegisterRequest) (*UserResponse, error)
	Login(ctx context.Context, req LoginRequest) (*TokenResponse, error)
	RefreshToken(ctx context.Context, req RefreshTokenRequest) (*TokenResponse, error)
	Logout(ctx context.Context, refreshToken string) error
	GetMe(ctx context.Context, userID string) (*UserResponse, error)

	// User Management
	ListUsers(ctx context.Context, search string, roleID string, siteID string, isActive *bool, page, limit int) ([]UserResponse, int64, error)
	CreateUser(ctx context.Context, req CreateUserRequest, operator string) (*UserResponse, error)
	GetUserByID(ctx context.Context, id string) (*UserResponse, error)
	UpdateUser(ctx context.Context, id string, req UpdateUserRequest, operator string) (*UserResponse, error)
	DeleteUser(ctx context.Context, id string, operator string) error
	TransferUserSite(ctx context.Context, userID string, req TransferUserSiteRequest, operator string) (*UserResponse, error)
	LinkPractitioner(ctx context.Context, userID string, practitionerID string, operator string) (*UserResponse, error)
	UnlinkPractitioner(ctx context.Context, userID string, operator string) (*UserResponse, error)

	// Role Management
	GetRoles(ctx context.Context) ([]Role, error)
	GetRoleByID(ctx context.Context, id string) (*Role, error)
	CreateRole(ctx context.Context, req CreateRoleRequest) (*Role, error)
	UpdateRole(ctx context.Context, id string, req UpdateRoleRequest) (*Role, error)
	DeleteRole(ctx context.Context, id string) error

	// Permission Management
	GetPermissions(ctx context.Context) ([]Permission, error)
	CreatePermission(ctx context.Context, req CreatePermissionRequest) (*Permission, error)
	UpdatePermission(ctx context.Context, id string, req UpdatePermissionRequest) (*Permission, error)
	DeletePermission(ctx context.Context, id string) error
}

type service struct {
	repo               Repository
	cfg                *config.Config
	practitionerReader PractitionerReader
	txManager          database.TransactionManager
	auditWriter        audit.AuditWriter
	siteReader         SiteReader
	cacheInvalidator   CacheInvalidator
}

func NewService(repo Repository, cfg *config.Config, practitionerReader ...PractitionerReader) Service {
	var pr PractitionerReader
	if len(practitionerReader) > 0 {
		pr = practitionerReader[0]
	}
	return &service{
		repo:               repo,
		cfg:                cfg,
		practitionerReader: pr,
	}
}

// NewServiceWithOptions membuat Service auth dengan dependency opsional multi-site & audit.
func NewServiceWithOptions(repo Repository, cfg *config.Config, practitionerReader PractitionerReader, opts ...ServiceOption) Service {
	s := &service{
		repo:               repo,
		cfg:                cfg,
		practitionerReader: practitionerReader,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) enrichUserResponse(ctx context.Context, user *User) UserResponse {
	res := ToUserResponse(user)
	if s.siteReader != nil && user != nil && user.SiteID != nil && strings.TrimSpace(*user.SiteID) != "" {
		if info, err := s.siteReader.GetSiteBasicByID(ctx, strings.TrimSpace(*user.SiteID)); err == nil && info != nil {
			res.SiteCode = info.Code
			res.SiteName = info.Name
		}
	}
	return res
}

func (s *service) enrichUserResponses(ctx context.Context, users []User) []UserResponse {
	responses := make([]UserResponse, len(users))
	idSet := make(map[string]struct{})
	ids := make([]string, 0)
	for i := range users {
		if users[i].SiteID != nil {
			if sid := strings.TrimSpace(*users[i].SiteID); sid != "" {
				if _, seen := idSet[sid]; !seen {
					idSet[sid] = struct{}{}
					ids = append(ids, sid)
				}
			}
		}
	}
	var siteMap map[string]SiteBasic
	if s.siteReader != nil && len(ids) > 0 {
		siteMap, _ = s.siteReader.ListSiteBasicsByIDs(ctx, ids)
	}
	for i := range users {
		uCopy := users[i]
		r := ToUserResponse(&uCopy)
		if uCopy.SiteID != nil && siteMap != nil {
			if info, ok := siteMap[strings.TrimSpace(*uCopy.SiteID)]; ok {
				r.SiteCode = info.Code
				r.SiteName = info.Name
			}
		}
		responses[i] = r
	}
	return responses
}

func (s *service) writeAudit(ctx context.Context, siteID *string, operator, action, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		SiteID:        siteID,
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "USER",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) scopePractitionerCtx(ctx context.Context, siteID *string) context.Context {
	if siteID != nil && strings.TrimSpace(*siteID) != "" {
		return sitecontext.WithScope(ctx, sitecontext.Scope{
			SiteID:  strings.TrimSpace(*siteID),
			IsAdmin: true,
		})
	}
	return ctx
}

func isNonAdminCaller(ctx context.Context) bool {
	scope, ok := sitecontext.FromContext(ctx)
	return ok && !scope.IsAdmin
}

func (s *service) runInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithTx(ctx, fn)
	}
	return fn(ctx)
}

func checkUserSiteAccess(ctx context.Context, target *User) error {
	if scope, ok := sitecontext.FromContext(ctx); ok && !scope.IsAdmin && scope.SiteID != "" {
		if target == nil || target.SiteID == nil || strings.TrimSpace(*target.SiteID) != scope.SiteID {
			return sitecontext.ErrCrossSiteForbidden
		}
	}
	return nil
}

func (s *service) Register(ctx context.Context, req RegisterRequest) (*UserResponse, error) {
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if existingUser, err := s.repo.FindByUsername(ctx, req.Username); err == nil && existingUser != nil {
		return nil, ErrUsernameTaken
	}

	if existingUser, err := s.repo.FindByEmail(ctx, req.Email); err == nil && existingUser != nil {
		return nil, ErrEmailTaken
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("gagal mengenkripsi kata sandi: %w", err)
	}

	roleName := strings.ToUpper(strings.TrimSpace(req.Role))
	if roleName == "ADMIN" {
		return nil, ErrSelfAdminRegister
	}
	if roleName != "" && roleName != "STAFF" {
		return nil, ErrSelfRegisterPrivilegedRole
	}
	if roleName == "" {
		roleName = "STAFF"
	}

	roleModel, err := s.repo.FindRoleByCode(ctx, roleName)
	if err != nil || roleModel == nil {
		return nil, fmt.Errorf("role '%s' tidak valid atau belum terdaftar dalam sistem", roleName)
	}

	var defaultSiteID *string
	if s.siteReader != nil {
		defSite, err := s.siteReader.GetDefaultSiteBasic(ctx)
		if err != nil || defSite == nil || !defSite.IsActive {
			return nil, ErrSiteInactive
		}
		sid := defSite.ID
		defaultSiteID = &sid
	} else if fromCtx := sitecontext.SiteIDFromContext(ctx); fromCtx != "" {
		defaultSiteID = &fromCtx
	}

	newUser := &User{
		Username:     req.Username,
		Email:        req.Email,
		Password:     string(hashedPassword),
		Name:         strings.TrimSpace(req.Name),
		RoleID:       &roleModel.ID,
		Role:         roleModel,
		SiteID:       defaultSiteID,
		ScopeVersion: 1,
		IsActive:     true,
	}

	created, err := s.repo.CreateUser(ctx, newUser)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat akun pengguna: %w", err)
	}

	res := s.enrichUserResponse(ctx, created)
	return &res, nil
}

func (s *service) Login(ctx context.Context, req LoginRequest) (*TokenResponse, error) {
	identifier := strings.TrimSpace(req.Username)
	user, err := s.repo.FindByUsernameOrEmail(ctx, identifier)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if !user.IsActive {
		return nil, ErrUserInactive
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	roleCode := user.GetRoleCode()
	if roleCode == "" {
		roleCode = "STAFF"
	}
	if !strings.EqualFold(roleCode, "ADMIN") && s.siteReader != nil {
		if user.SiteID == nil || strings.TrimSpace(*user.SiteID) == "" {
			return nil, ErrSiteInactive
		}
		siteInfo, err := s.siteReader.GetSiteBasicByID(ctx, strings.TrimSpace(*user.SiteID))
		if err != nil || siteInfo == nil || !siteInfo.IsActive {
			return nil, ErrSiteInactive
		}
	}
	permissions := user.GetPermissionCodes()
	scopeVersion := user.ScopeVersion
	if scopeVersion <= 0 {
		scopeVersion = 1
	}

	accessToken, err := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
		UserID:         user.ID,
		Username:       user.Username,
		Role:           roleCode,
		Permissions:    permissions,
		PractitionerID: user.PractitionerID,
		SiteID:         user.SiteID,
		ScopeVersion:   scopeVersion,
	}, s.cfg.JWTSecret, s.cfg.JWTAccessDuration)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat access token: %w", err)
	}

	refreshTokenStr, err := jwt.GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("gagal membuat refresh token: %w", err)
	}

	refreshTokenModel := &RefreshToken{
		UserID:    user.ID,
		Token:     refreshTokenStr,
		ExpiresAt: time.Now().Add(s.cfg.JWTRefreshDuration),
	}

	if err := s.repo.SaveRefreshToken(ctx, refreshTokenModel); err != nil {
		return nil, fmt.Errorf("gagal menyimpan refresh token: %w", err)
	}

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshTokenStr,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.JWTAccessDuration.Seconds()),
		User:         s.enrichUserResponse(ctx, user),
	}, nil
}

func (s *service) RefreshToken(ctx context.Context, req RefreshTokenRequest) (*TokenResponse, error) {
	rt, err := s.repo.FindRefreshToken(ctx, req.RefreshToken)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidRefreshToken
		}
		return nil, err
	}

	if !rt.IsValid() {
		return nil, ErrInvalidRefreshToken
	}

	user := rt.User
	if user == nil {
		user, err = s.repo.FindUserByID(ctx, rt.UserID)
		if err != nil {
			return nil, ErrUserNotFound
		}
	}

	if !user.IsActive {
		return nil, ErrUserInactive
	}

	_ = s.repo.RevokeRefreshToken(ctx, rt.Token)

	roleCode := user.GetRoleCode()
	if roleCode == "" {
		roleCode = "STAFF"
	}
	if !strings.EqualFold(roleCode, "ADMIN") && s.siteReader != nil {
		if user.SiteID == nil || strings.TrimSpace(*user.SiteID) == "" {
			return nil, ErrSiteInactive
		}
		siteInfo, err := s.siteReader.GetSiteBasicByID(ctx, strings.TrimSpace(*user.SiteID))
		if err != nil || siteInfo == nil || !siteInfo.IsActive {
			return nil, ErrSiteInactive
		}
	}
	permissions := user.GetPermissionCodes()
	scopeVersion := user.ScopeVersion
	if scopeVersion <= 0 {
		scopeVersion = 1
	}

	accessToken, err := jwt.GenerateAccessTokenWithScope(jwt.TokenInput{
		UserID:         user.ID,
		Username:       user.Username,
		Role:           roleCode,
		Permissions:    permissions,
		PractitionerID: user.PractitionerID,
		SiteID:         user.SiteID,
		ScopeVersion:   scopeVersion,
	}, s.cfg.JWTSecret, s.cfg.JWTAccessDuration)
	if err != nil {
		return nil, fmt.Errorf("gagal memperbarui access token: %w", err)
	}

	newRefreshTokenStr, err := jwt.GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("gagal membuat refresh token baru: %w", err)
	}

	newRefreshTokenModel := &RefreshToken{
		UserID:    user.ID,
		Token:     newRefreshTokenStr,
		ExpiresAt: time.Now().Add(s.cfg.JWTRefreshDuration),
	}

	if err := s.repo.SaveRefreshToken(ctx, newRefreshTokenModel); err != nil {
		return nil, fmt.Errorf("gagal menyimpan refresh token baru: %w", err)
	}

	return &TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshTokenStr,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.JWTAccessDuration.Seconds()),
		User:         s.enrichUserResponse(ctx, user),
	}, nil
}

func (s *service) Logout(ctx context.Context, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	return s.repo.RevokeRefreshToken(ctx, refreshToken)
}

func (s *service) GetMe(ctx context.Context, userID string) (*UserResponse, error) {
	user, err := s.repo.FindUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	res := s.enrichUserResponse(ctx, user)
	return &res, nil
}

// ========================================================
// User Management Implementations
// ========================================================

func (s *service) ListUsers(ctx context.Context, search string, roleID string, siteID string, isActive *bool, page, limit int) ([]UserResponse, int64, error) {
	// Non-ADMIN selalu dipaksa terisolasi ke site aktifnya sendiri.
	if scope, ok := sitecontext.FromContext(ctx); ok && !scope.IsAdmin && scope.SiteID != "" {
		siteID = scope.SiteID
	}

	users, total, err := s.repo.ListUsers(ctx, search, roleID, siteID, isActive, page, limit)
	if err != nil {
		return nil, 0, err
	}

	return s.enrichUserResponses(ctx, users), total, nil
}

func (s *service) CreateUser(ctx context.Context, req CreateUserRequest, operator string) (*UserResponse, error) {
	username := strings.TrimSpace(req.Username)
	email := strings.TrimSpace(strings.ToLower(req.Email))

	if existing, err := s.repo.FindByUsername(ctx, username); err == nil && existing != nil {
		return nil, ErrUsernameTaken
	}
	if existing, err := s.repo.FindByEmail(ctx, email); err == nil && existing != nil {
		return nil, ErrEmailTaken
	}

	targetRoleCode := ""
	if req.RoleID != nil && strings.TrimSpace(*req.RoleID) != "" {
		roleID := strings.TrimSpace(*req.RoleID)
		role, err := s.repo.FindRoleByID(ctx, roleID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrRoleNotFound
			}
			return nil, err
		}
		if role != nil {
			targetRoleCode = role.Code
		}
	}
	isTargetAdmin := strings.EqualFold(targetRoleCode, "ADMIN")
	if isTargetAdmin && isNonAdminCaller(ctx) {
		return nil, ErrAdminRoleEscalation
	}

	var siteID *string
	if req.SiteID != nil && strings.TrimSpace(*req.SiteID) != "" {
		sid := strings.TrimSpace(*req.SiteID)
		siteID = &sid
	} else if fromCtx := sitecontext.SiteIDFromContext(ctx); fromCtx != "" {
		siteID = &fromCtx
	}

	if scope, ok := sitecontext.FromContext(ctx); ok && !scope.IsAdmin && scope.SiteID != "" {
		if siteID != nil && *siteID != scope.SiteID {
			return nil, sitecontext.ErrCrossSiteForbidden
		}
		callerSiteID := scope.SiteID
		siteID = &callerSiteID
	}

	if s.siteReader != nil {
		if !isTargetAdmin && siteID == nil {
			return nil, ErrSiteRequired
		}
		if siteID != nil {
			siteInfo, err := s.siteReader.GetSiteBasicByID(ctx, *siteID)
			if err != nil || siteInfo == nil {
				return nil, ErrSiteNotFound
			}
			if !siteInfo.IsActive {
				return nil, ErrSiteInactive
			}
		}
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("gagal mengenkripsi kata sandi: %w", err)
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var practitionerID *string
	if req.PractitionerID != nil && strings.TrimSpace(*req.PractitionerID) != "" {
		trimmedPrac := strings.TrimSpace(*req.PractitionerID)
		if s.practitionerReader != nil {
			pracCtx := s.scopePractitionerCtx(ctx, siteID)
			prac, err := s.practitionerReader.GetPractitionerByID(pracCtx, trimmedPrac)
			if err != nil {
				return nil, ErrPractitionerNotFound
			}
			if !prac.IsActive {
				return nil, ErrPractitionerInactive
			}
		}
		existing, err := s.repo.FindByPractitionerID(ctx, trimmedPrac)
		if err == nil && existing != nil {
			return nil, ErrPractitionerAlreadyLinked
		}
		practitionerID = &trimmedPrac
	}

	newUser := &User{
		Username:       username,
		Email:          email,
		Password:       string(hashedPassword),
		Name:           strings.TrimSpace(req.Name),
		RoleID:         req.RoleID,
		SiteID:         siteID,
		ScopeVersion:   1,
		PractitionerID: practitionerID,
		IsActive:       isActive,
		CreatedBy:      operator,
		UpdatedBy:      operator,
	}

	var created *User
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		var createErr error
		created, createErr = s.repo.CreateUser(txCtx, newUser)
		if createErr != nil {
			if isPractitionerUniqueViolation(createErr) {
				return ErrPractitionerAlreadyLinked
			}
			return createErr
		}
		return s.writeAudit(txCtx, siteID, operator, "USER_CREATED", created.ID, nil, map[string]any{
			"username": created.Username,
			"role_id":  created.RoleID,
			"site_id":  created.SiteID,
		})
	}); err != nil {
		return nil, err
	}

	fullUser, err := s.repo.FindUserByID(ctx, created.ID)
	if err != nil {
		res := s.enrichUserResponse(ctx, created)
		return &res, nil
	}

	res := s.enrichUserResponse(ctx, fullUser)
	return &res, nil
}

func (s *service) GetUserByID(ctx context.Context, id string) (*UserResponse, error) {
	user, err := s.repo.FindUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	if err := checkUserSiteAccess(ctx, user); err != nil {
		return nil, err
	}
	res := s.enrichUserResponse(ctx, user)
	return &res, nil
}

func (s *service) UpdateUser(ctx context.Context, id string, req UpdateUserRequest, operator string) (*UserResponse, error) {
	user, err := s.repo.FindUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	if err := checkUserSiteAccess(ctx, user); err != nil {
		return nil, err
	}
	if isNonAdminCaller(ctx) && strings.EqualFold(user.GetRoleCode(), "ADMIN") {
		return nil, ErrAdminRoleEscalation
	}

	if req.RoleID != nil && strings.TrimSpace(*req.RoleID) != "" {
		targetRole, err := s.repo.FindRoleByID(ctx, strings.TrimSpace(*req.RoleID))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrRoleNotFound
			}
			return nil, err
		}
		if isNonAdminCaller(ctx) && targetRole != nil && strings.EqualFold(targetRole.Code, "ADMIN") {
			return nil, ErrAdminRoleEscalation
		}
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	if !strings.EqualFold(user.Email, email) {
		if existing, err := s.repo.FindByEmail(ctx, email); err == nil && existing != nil && existing.ID != id {
			return nil, ErrEmailTaken
		}
	}

	// Perpindahan site pengguna non-ADMIN wajib melalui TransferUserSite.
	if req.SiteID != nil && strings.TrimSpace(*req.SiteID) != "" {
		requestedSiteID := strings.TrimSpace(*req.SiteID)
		currentSiteID := ""
		if user.SiteID != nil {
			currentSiteID = strings.TrimSpace(*user.SiteID)
		}
		if requestedSiteID != currentSiteID {
			if !strings.EqualFold(user.GetRoleCode(), "ADMIN") {
				return nil, ErrDirectSiteChangeNotAllowed
			}
			if s.siteReader != nil {
				siteInfo, err := s.siteReader.GetSiteBasicByID(ctx, requestedSiteID)
				if err != nil || siteInfo == nil {
					return nil, ErrSiteNotFound
				}
				if !siteInfo.IsActive {
					return nil, ErrSiteInactive
				}
			}
			user.SiteID = &requestedSiteID
		}
	}

	shouldRevokeTokens := false

	if req.PractitionerID != nil {
		trimmedPrac := strings.TrimSpace(*req.PractitionerID)
		if trimmedPrac == "" {
			if user.PractitionerID != nil {
				shouldRevokeTokens = true
			}
			user.PractitionerID = nil
		} else {
			if s.practitionerReader != nil {
				pracCtx := s.scopePractitionerCtx(ctx, user.SiteID)
				prac, err := s.practitionerReader.GetPractitionerByID(pracCtx, trimmedPrac)
				if err != nil {
					return nil, ErrPractitionerNotFound
				}
				if !prac.IsActive {
					return nil, ErrPractitionerInactive
				}
			}
			existing, err := s.repo.FindByPractitionerID(ctx, trimmedPrac)
			if err == nil && existing != nil && existing.ID != id {
				return nil, ErrPractitionerAlreadyLinked
			}
			if user.PractitionerID == nil || *user.PractitionerID != trimmedPrac {
				shouldRevokeTokens = true
			}
			user.PractitionerID = &trimmedPrac
		}
	}

	user.Name = strings.TrimSpace(req.Name)
	user.Email = email
	if req.RoleID != nil && (user.RoleID == nil || *user.RoleID != *req.RoleID) {
		shouldRevokeTokens = true
	}
	user.RoleID = req.RoleID

	if req.IsActive != nil {
		if user.IsActive != *req.IsActive {
			shouldRevokeTokens = true
		}
		user.IsActive = *req.IsActive
	}
	user.UpdatedBy = operator

	// Jika ada reset password
	if strings.TrimSpace(req.Password) != "" {
		hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("gagal mengenkripsi kata sandi baru: %w", err)
		}
		user.Password = string(hashed)
		shouldRevokeTokens = true
	}

	if shouldRevokeTokens {
		if user.ScopeVersion <= 0 {
			user.ScopeVersion = 1
		}
		user.ScopeVersion++
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.UpdateUser(txCtx, user); err != nil {
			if isPractitionerUniqueViolation(err) {
				return ErrPractitionerAlreadyLinked
			}
			return err
		}
		if shouldRevokeTokens {
			if err := s.repo.RevokeAllUserTokens(txCtx, user.ID); err != nil {
				return fmt.Errorf("gagal mencabut token sesi pengguna: %w", err)
			}
		}
		return s.writeAudit(txCtx, user.SiteID, operator, "USER_UPDATED", user.ID, nil, map[string]any{
			"username":      user.Username,
			"role_id":       user.RoleID,
			"site_id":       user.SiteID,
			"is_active":     user.IsActive,
			"scope_version": user.ScopeVersion,
		})
	}); err != nil {
		return nil, err
	}

	if shouldRevokeTokens && s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateUser(user.ID)
	}

	fullUser, err := s.repo.FindUserByID(ctx, user.ID)
	if err != nil {
		res := s.enrichUserResponse(ctx, user)
		return &res, nil
	}

	res := s.enrichUserResponse(ctx, fullUser)
	return &res, nil
}

func (s *service) DeleteUser(ctx context.Context, id string, operator string) error {
	user, err := s.repo.FindUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return err
	}
	if err := checkUserSiteAccess(ctx, user); err != nil {
		return err
	}
	if isNonAdminCaller(ctx) && strings.EqualFold(user.GetRoleCode(), "ADMIN") {
		return ErrAdminRoleEscalation
	}

	if strings.EqualFold(user.Username, "admin") {
		return ErrCannotDeleteMainAdmin
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.DeleteUser(txCtx, id, operator); err != nil {
			return err
		}
		if err := s.repo.RevokeAllUserTokens(txCtx, id); err != nil {
			return fmt.Errorf("gagal mencabut token sesi pengguna: %w", err)
		}
		return s.writeAudit(txCtx, user.SiteID, operator, "USER_DELETED", id, map[string]any{
			"username": user.Username,
			"site_id":  user.SiteID,
		}, nil)
	}); err != nil {
		return err
	}
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateUser(id)
	}
	return nil
}

// TransferUserSite memindahkan akun pengguna antar-RS secara atomik (PRD §7.3):
// 1. Validasi target_site_id aktif & berbeda dari site saat ini
// 2. Revoke seluruh refresh_tokens
// 3. Putus tautan practitioner_id (data praktisi/SIP terisolasi per RS)
// 4. Update site_id & naikkan scope_version
// 5. Catat audit USER_SITE_TRANSFERRED
func (s *service) TransferUserSite(ctx context.Context, userID string, req TransferUserSiteRequest, operator string) (*UserResponse, error) {
	userID = strings.TrimSpace(userID)
	targetSiteID := strings.TrimSpace(req.TargetSiteID)
	reason := strings.TrimSpace(req.Reason)
	if len(reason) < 3 {
		return nil, ErrTransferReasonRequired
	}
	if targetSiteID == "" {
		return nil, ErrSiteRequired
	}

	if s.siteReader != nil {
		targetSite, err := s.siteReader.GetSiteBasicByID(ctx, targetSiteID)
		if err != nil || targetSite == nil {
			return nil, ErrSiteNotFound
		}
		if !targetSite.IsActive {
			return nil, ErrSiteInactive
		}
	}

	var transferred *User

	run := func(txCtx context.Context) error {
		user, err := s.repo.FindUserByIDForUpdate(txCtx, userID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrUserNotFound
			}
			return err
		}

		if user.SiteID != nil && strings.TrimSpace(*user.SiteID) == targetSiteID {
			return ErrSameSiteTransfer
		}

		var prevSiteID *string
		if user.SiteID != nil {
			cp := *user.SiteID
			prevSiteID = &cp
		}
		before := map[string]any{
			"site_id":         prevSiteID,
			"practitioner_id": user.PractitionerID,
			"scope_version":   user.ScopeVersion,
		}

		if err := s.repo.RevokeAllUserTokens(txCtx, user.ID); err != nil {
			return fmt.Errorf("gagal mencabut token sesi pengguna: %w", err)
		}

		if user.ScopeVersion <= 0 {
			user.ScopeVersion = 1
		}
		user.PractitionerID = nil
		user.SiteID = &targetSiteID
		user.ScopeVersion++
		user.UpdatedBy = operator
		user.UpdatedAt = time.Now().UTC()

		if err := s.repo.UpdateUser(txCtx, user); err != nil {
			return fmt.Errorf("gagal memperbarui site pengguna: %w", err)
		}

		after := map[string]any{
			"from_site_id":    prevSiteID,
			"to_site_id":      targetSiteID,
			"practitioner_id": nil,
			"scope_version":   user.ScopeVersion,
			"reason":          reason,
		}
		if err := s.writeAudit(txCtx, &targetSiteID, operator, "USER_SITE_TRANSFERRED", user.ID, before, after); err != nil {
			return fmt.Errorf("gagal mencatat audit transfer site pengguna: %w", err)
		}

		transferred = user
		return nil
	}

	if s.txManager != nil {
		if err := s.txManager.WithTx(ctx, run); err != nil {
			return nil, err
		}
	} else {
		if err := run(ctx); err != nil {
			return nil, err
		}
	}

	if s.cacheInvalidator != nil && transferred != nil {
		s.cacheInvalidator.InvalidateUser(transferred.ID)
	}

	res := s.enrichUserResponse(ctx, transferred)
	return &res, nil
}

func (s *service) LinkPractitioner(ctx context.Context, userID string, practitionerID string, operator string) (*UserResponse, error) {
	practitionerID = strings.TrimSpace(practitionerID)
	if practitionerID == "" {
		return nil, errors.New("practitioner_id tidak boleh kosong")
	}

	user, err := s.repo.FindUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	if err := checkUserSiteAccess(ctx, user); err != nil {
		return nil, err
	}
	if isNonAdminCaller(ctx) && strings.EqualFold(user.GetRoleCode(), "ADMIN") {
		return nil, ErrAdminRoleEscalation
	}

	// 1. Validasi keberadaan dan status tenaga medis dalam site pengguna
	if s.practitionerReader != nil {
		pracCtx := s.scopePractitionerCtx(ctx, user.SiteID)
		prac, err := s.practitionerReader.GetPractitionerByID(pracCtx, practitionerID)
		if err != nil {
			return nil, ErrPractitionerNotFound
		}
		if !prac.IsActive {
			return nil, ErrPractitionerInactive
		}
	}

	// 2. Cegah mapping 1 tenaga medis ke banyak user
	existing, err := s.repo.FindByPractitionerID(ctx, practitionerID)
	if err == nil && existing != nil && existing.ID != user.ID {
		return nil, ErrPractitionerAlreadyLinked
	}

	// 3. Simpan perubahan & naikkan scope_version
	if user.ScopeVersion <= 0 {
		user.ScopeVersion = 1
	}
	user.PractitionerID = &practitionerID
	user.ScopeVersion++
	user.UpdatedBy = operator

	if err := s.repo.UpdateUser(ctx, user); err != nil {
		if isPractitionerUniqueViolation(err) {
			return nil, ErrPractitionerAlreadyLinked
		}
		return nil, fmt.Errorf("gagal menghubungkan tenaga medis: %w", err)
	}

	// 4. Revoke token sesi lama agar klaim JWT diperbarui
	_ = s.repo.RevokeAllUserTokens(ctx, user.ID)
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateUser(user.ID)
	}

	res := s.enrichUserResponse(ctx, user)
	return &res, nil
}

func (s *service) UnlinkPractitioner(ctx context.Context, userID string, operator string) (*UserResponse, error) {
	user, err := s.repo.FindUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	if err := checkUserSiteAccess(ctx, user); err != nil {
		return nil, err
	}
	if isNonAdminCaller(ctx) && strings.EqualFold(user.GetRoleCode(), "ADMIN") {
		return nil, ErrAdminRoleEscalation
	}

	if user.ScopeVersion <= 0 {
		user.ScopeVersion = 1
	}
	user.PractitionerID = nil
	user.ScopeVersion++
	user.UpdatedBy = operator

	if err := s.repo.UpdateUser(ctx, user); err != nil {
		return nil, fmt.Errorf("gagal memutuskan hubungan tenaga medis: %w", err)
	}

	// Revoke token sesi lama
	_ = s.repo.RevokeAllUserTokens(ctx, user.ID)
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateUser(user.ID)
	}

	res := s.enrichUserResponse(ctx, user)
	return &res, nil
}

// ========================================================
// Role Management Implementations
// ========================================================

func (s *service) GetRoles(ctx context.Context) ([]Role, error) {
	return s.repo.FindAllRoles(ctx)
}

func (s *service) GetRoleByID(ctx context.Context, id string) (*Role, error) {
	role, err := s.repo.FindRoleByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}
	return role, nil
}

func (s *service) CreateRole(ctx context.Context, req CreateRoleRequest) (*Role, error) {
	if isNonAdminCaller(ctx) {
		return nil, ErrAdminRoleEscalation
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if existing, err := s.repo.FindRoleByCode(ctx, code); err == nil && existing != nil {
		return nil, ErrRoleCodeTaken
	}

	newRole := &Role{
		Code:        code,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}

	return s.repo.CreateRole(ctx, newRole, req.PermissionIDs)
}

func (s *service) UpdateRole(ctx context.Context, id string, req UpdateRoleRequest) (*Role, error) {
	if isNonAdminCaller(ctx) {
		return nil, ErrAdminRoleEscalation
	}
	role, err := s.repo.FindRoleByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}

	role.Name = strings.TrimSpace(req.Name)
	role.Description = strings.TrimSpace(req.Description)

	return s.repo.UpdateRole(ctx, role, req.PermissionIDs)
}

func (s *service) DeleteRole(ctx context.Context, id string) error {
	if isNonAdminCaller(ctx) {
		return ErrAdminRoleEscalation
	}
	role, err := s.repo.FindRoleByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoleNotFound
		}
		return err
	}

	if strings.EqualFold(role.Code, "ADMIN") {
		return ErrCannotDeleteAdmin
	}

	return s.repo.DeleteRole(ctx, id)
}

// ========================================================
// Permission Management Implementations
// ========================================================

func (s *service) GetPermissions(ctx context.Context) ([]Permission, error) {
	return s.repo.FindAllPermissions(ctx)
}

func (s *service) CreatePermission(ctx context.Context, req CreatePermissionRequest) (*Permission, error) {
	code := strings.TrimSpace(strings.ToLower(req.Code))
	if existing, err := s.repo.FindPermissionByCode(ctx, code); err == nil && existing != nil {
		return nil, ErrPermCodeTaken
	}

	newPerm := &Permission{
		Code:        code,
		Name:        strings.TrimSpace(req.Name),
		Module:      strings.TrimSpace(req.Module),
		Description: strings.TrimSpace(req.Description),
	}

	return s.repo.CreatePermission(ctx, newPerm)
}

func (s *service) UpdatePermission(ctx context.Context, id string, req UpdatePermissionRequest) (*Permission, error) {
	perm, err := s.repo.FindPermissionByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPermissionNotFound
		}
		return nil, err
	}

	perm.Name = strings.TrimSpace(req.Name)
	perm.Module = strings.TrimSpace(req.Module)
	perm.Description = strings.TrimSpace(req.Description)

	if err := s.repo.UpdatePermission(ctx, perm); err != nil {
		return nil, err
	}
	return perm, nil
}

func (s *service) DeletePermission(ctx context.Context, id string) error {
	_, err := s.repo.FindPermissionByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPermissionNotFound
		}
		return err
	}
	return s.repo.DeletePermission(ctx, id)
}
