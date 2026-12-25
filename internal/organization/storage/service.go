package storage

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrStorageNotFound              = errors.New("lokasi gudang/depo tidak ditemukan")
	ErrNameRequired                 = errors.New("nama lokasi gudang/depo wajib diisi")
	ErrNameTooLong                  = errors.New("nama lokasi gudang/depo maksimal 150 karakter")
	ErrLocationRequired             = errors.New("lokasi fisik wajib diisi")
	ErrLocationTooLong              = errors.New("lokasi fisik maksimal 150 karakter")
	ErrInvalidStorageType           = errors.New("tipe storage tidak valid (pilih: central, depo, cabinet, atau virtual)")
	ErrInvalidCapacity              = errors.New("kapasitas storage tidak boleh negatif atau tidak valid")
	ErrDepartmentNotFound           = errors.New("departemen penanggung jawab tidak ditemukan")
	ErrParentNotFound               = errors.New("storage induk tidak ditemukan")
	ErrCircularHierarchy            = errors.New("hierarki storage melingkar: induk tidak boleh dirinya sendiri atau turunannya")
	ErrStorageHasChildren           = errors.New("tidak dapat menghapus storage karena masih memiliki sub-depo/lemari aktif")
	ErrStorageHasActiveStock        = errors.New("tidak dapat menghapus storage karena masih memiliki saldo stok aktif")
	ErrStorageHasActiveDistribution = errors.New("tidak dapat menghapus storage karena masih terkait dengan permintaan atau dokumen distribusi aktif")
	ErrStorageLinkedToServiceUnit   = errors.New("tidak dapat menghapus storage karena masih tertaut ke unit layanan aktif")
	ErrProtectedVirtualStorage      = errors.New("lokasi virtual (is_virtual_storage = true) tidak dapat dihapus")
	ErrVirtualStorageAlreadyExists  = errors.New("lokasi virtual transit sistem sudah tersedia dan dikelola oleh sistem")
	ErrInvalidVirtualStorageFlag    = errors.New("flag is_virtual_storage harus bernilai true untuk tipe virtual dan false untuk tipe non-virtual")
	ErrVirtualStorageTypeImmutable  = errors.New("lokasi virtual (is_virtual_storage = true) tidak dapat diubah menjadi tipe non-virtual")
)

const maxStorageFieldLen = 150

// StockDependencyChecker memeriksa ketergantungan saldo stok & distribusi aktif milik modul inventory.
type StockDependencyChecker interface {
	HasActiveStockBalance(ctx context.Context, storageID string) (bool, error)
	HasActiveDistribution(ctx context.Context, storageID string) (bool, error)
}

// CreateStorageRequest adalah payload pembuatan master gudang/depo.
type CreateStorageRequest struct {
	DepartementID    *string           `json:"departement_id" binding:"omitempty,max=36"`
	Name             string            `json:"name" binding:"required,max=150"`
	Type             enums.StorageType `json:"storage_type" binding:"required,max=20"`
	IsVirtualStorage *bool             `json:"is_virtual_storage"`
	Capacity         float64           `json:"capacity"`
	StorageParentID  *string           `json:"storage_parent_id" binding:"omitempty,max=36"`
	Location         string            `json:"location" binding:"required,max=150"`
}

// UpdateStorageRequest adalah payload pembaruan master gudang/depo.
type UpdateStorageRequest struct {
	DepartementID    *string           `json:"departement_id" binding:"omitempty,max=36"`
	Name             string            `json:"name" binding:"required,max=150"`
	Type             enums.StorageType `json:"storage_type" binding:"required,max=20"`
	IsVirtualStorage *bool             `json:"is_virtual_storage"`
	Capacity         float64           `json:"capacity"`
	StorageParentID  *string           `json:"storage_parent_id" binding:"omitempty,max=36"`
	Location         string            `json:"location" binding:"required,max=150"`
}

// StorageResponse adalah DTO respons standar untuk master gudang/depo.
// Mempertahankan seluruh field lama (id, departement_id, name, storage_type, location) agar kompatibel dengan caller inventory/procurement.
type StorageResponse struct {
	ID                string            `json:"id"`
	SiteID            string            `json:"site_id"`
	DepartementID     *string           `json:"departement_id,omitempty"`
	DepartementName   *string           `json:"departement_name,omitempty"`
	Name              string            `json:"name"`
	Type              enums.StorageType `json:"storage_type"`
	IsVirtualStorage  bool              `json:"is_virtual_storage"`
	Capacity          float64           `json:"capacity"`
	StorageParentID   *string           `json:"storage_parent_id,omitempty"`
	StorageParentName *string           `json:"storage_parent_name,omitempty"`
	Location          string            `json:"location"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// Option mengatur dependency opsional Service storage.
type Option func(*service)

// WithTransactionManager menyuntikkan transaction manager untuk operasi atomik.
func WithTransactionManager(tm database.TransactionManager) Option {
	return func(s *service) {
		s.txManager = tm
	}
}

// WithStockDependencyChecker menyuntikkan pengecek saldo stok & distribusi aktif lintas modul.
func WithStockDependencyChecker(checker StockDependencyChecker) Option {
	return func(s *service) {
		s.stockChecker = checker
	}
}

// WithAuditWriter menyuntikkan penulis jejak audit append-only untuk perubahan master storage.
func WithAuditWriter(w audit.AuditWriter) Option {
	return func(s *service) {
		s.auditWriter = w
	}
}

// Service mendefinisikan kontrak aplikasi master gudang/depo.
type Service interface {
	ListStorages(ctx context.Context, params ListParams) ([]StorageResponse, int64, error)
	GetStorageByID(ctx context.Context, id string) (*StorageResponse, error)
	CreateStorage(ctx context.Context, req CreateStorageRequest, operatorID string) (*StorageResponse, error)
	UpdateStorage(ctx context.Context, id string, req UpdateStorageRequest, operatorID string) (*StorageResponse, error)
	DeleteStorage(ctx context.Context, id string, operatorID string) error
}

type service struct {
	repo         Repository
	txManager    database.TransactionManager
	stockChecker StockDependencyChecker
	auditWriter  audit.AuditWriter
}

// NewService membuat instance Service master gudang/depo.
func NewService(repo Repository, opts ...Option) Service {
	s := &service{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) ListStorages(ctx context.Context, params ListParams) ([]StorageResponse, int64, error) {
	if st := strings.TrimSpace(params.StorageType); st != "" && !isValidStorageType(enums.StorageType(st)) {
		return nil, 0, ErrInvalidStorageType
	}
	rows, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]StorageResponse, len(rows))
	for i := range rows {
		res[i] = toStorageResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) GetStorageByID(ctx context.Context, id string) (*StorageResponse, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrStorageNotFound
	}
	row, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	resp := toStorageResponse(row)
	return &resp, nil
}

func (s *service) CreateStorage(ctx context.Context, req CreateStorageRequest, operatorID string) (*StorageResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > maxStorageFieldLen {
		return nil, ErrNameTooLong
	}
	location := strings.TrimSpace(req.Location)
	if location == "" {
		return nil, ErrLocationRequired
	}
	if utf8.RuneCountInString(location) > maxStorageFieldLen {
		return nil, ErrLocationTooLong
	}
	if !isValidStorageType(req.Type) {
		return nil, ErrInvalidStorageType
	}
	isVirtual, err := resolveIsVirtualStorage(req.Type, req.IsVirtualStorage)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(req.Capacity) || math.IsInf(req.Capacity, 0) || req.Capacity < 0 {
		return nil, ErrInvalidCapacity
	}

	parentID := sanitizeStringPtr(req.StorageParentID)
	operator := normalizeOperator(operatorID)
	var created *Storage

	runCreate := func(txCtx context.Context) error {
		if isVirtual || parentID != nil {
			if err := s.repo.LockHierarchy(txCtx); err != nil {
				return err
			}
		}
		if isVirtual {
			virtualCount, err := s.repo.CountActiveByType(txCtx, enums.StorageTypeVirtual)
			if err != nil {
				return err
			}
			if virtualCount > 0 {
				return ErrVirtualStorageAlreadyExists
			}
		}
		if parentID != nil {
			if _, err := s.repo.FindByIDForUpdate(txCtx, *parentID); err != nil {
				if errors.Is(err, ErrStorageNotFound) {
					return ErrParentNotFound
				}
				return err
			}
		}

		now := time.Now().UTC()
		entity := &Storage{
			SiteID:           sitecontext.SiteIDFromContext(ctx),
			DepartementID:    sanitizeStringPtr(req.DepartementID),
			Name:             name,
			Type:             req.Type,
			IsVirtualStorage: isVirtual,
			Capacity:         req.Capacity,
			StorageParentID:  parentID,
			Location:         location,
			CreatedAt:        now,
			UpdatedAt:        now,
			CreatedBy:        operator,
			UpdatedBy:        operator,
		}

		if err := s.repo.Create(txCtx, entity); err != nil {
			return translatePGError(err)
		}

		loaded, err := s.repo.FindByID(txCtx, entity.ID)
		if err != nil {
			return err
		}
		created = loaded
		return s.writeAudit(txCtx, operator, "STORAGE_CREATED", loaded.ID, nil, toStorageResponse(loaded))
	}

	if s.txManager != nil {
		if err := s.txManager.WithTx(ctx, runCreate); err != nil {
			return nil, err
		}
	} else {
		if err := runCreate(ctx); err != nil {
			return nil, err
		}
	}

	resp := toStorageResponse(created)
	return &resp, nil
}

func (s *service) UpdateStorage(ctx context.Context, id string, req UpdateStorageRequest, operatorID string) (*StorageResponse, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrStorageNotFound
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > maxStorageFieldLen {
		return nil, ErrNameTooLong
	}
	location := strings.TrimSpace(req.Location)
	if location == "" {
		return nil, ErrLocationRequired
	}
	if utf8.RuneCountInString(location) > maxStorageFieldLen {
		return nil, ErrLocationTooLong
	}
	if !isValidStorageType(req.Type) {
		return nil, ErrInvalidStorageType
	}
	isVirtual, err := resolveIsVirtualStorage(req.Type, req.IsVirtualStorage)
	if err != nil {
		return nil, err
	}
	if math.IsNaN(req.Capacity) || math.IsInf(req.Capacity, 0) || req.Capacity < 0 {
		return nil, ErrInvalidCapacity
	}

	parentID := sanitizeStringPtr(req.StorageParentID)
	operator := normalizeOperator(operatorID)
	var updated *Storage

	runUpdate := func(txCtx context.Context) error {
		if parentID != nil {
			if err := s.repo.LockHierarchy(txCtx); err != nil {
				return err
			}
		}

		existing, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		before := toStorageResponse(existing)

		if (existing.IsVirtualStorage || existing.Type == enums.StorageTypeVirtual) && (!isVirtual || req.Type != enums.StorageTypeVirtual) {
			return ErrVirtualStorageTypeImmutable
		}

		if parentID != nil {
			if err := s.validateParentHierarchy(txCtx, existing.ID, *parentID); err != nil {
				return err
			}
		}

		existing.DepartementID = sanitizeStringPtr(req.DepartementID)
		existing.Name = name
		existing.Type = req.Type
		existing.IsVirtualStorage = isVirtual
		existing.Capacity = req.Capacity
		existing.StorageParentID = parentID
		existing.Location = location
		existing.UpdatedAt = time.Now().UTC()
		existing.UpdatedBy = operator

		if err := s.repo.Update(txCtx, existing); err != nil {
			return translatePGError(err)
		}

		loaded, err := s.repo.FindByID(txCtx, id)
		if err != nil {
			return err
		}
		updated = loaded
		return s.writeAudit(txCtx, operator, "STORAGE_UPDATED", loaded.ID, before, toStorageResponse(loaded))
	}

	if s.txManager != nil {
		if err := s.txManager.WithTx(ctx, runUpdate); err != nil {
			return nil, err
		}
	} else {
		if err := runUpdate(ctx); err != nil {
			return nil, err
		}
	}

	resp := toStorageResponse(updated)
	return &resp, nil
}

func (s *service) DeleteStorage(ctx context.Context, id string, operatorID string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return ErrStorageNotFound
	}
	operator := normalizeOperator(operatorID)

	runDelete := func(txCtx context.Context) error {
		if err := s.repo.LockHierarchy(txCtx); err != nil {
			return err
		}

		existing, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		before := toStorageResponse(existing)

		if existing.IsVirtualStorage || existing.Type == enums.StorageTypeVirtual {
			return ErrProtectedVirtualStorage
		}

		childCount, err := s.repo.CountActiveChildren(txCtx, existing.ID)
		if err != nil {
			return err
		}
		if childCount > 0 {
			return ErrStorageHasChildren
		}

		linkedUnits, err := s.repo.CountLinkedServiceUnits(txCtx, existing.ID)
		if err != nil {
			return err
		}
		if linkedUnits > 0 {
			return ErrStorageLinkedToServiceUnit
		}

		if s.stockChecker != nil {
			hasStock, err := s.stockChecker.HasActiveStockBalance(txCtx, existing.ID)
			if err != nil {
				return err
			}
			if hasStock {
				return ErrStorageHasActiveStock
			}
			hasDist, err := s.stockChecker.HasActiveDistribution(txCtx, existing.ID)
			if err != nil {
				return err
			}
			if hasDist {
				return ErrStorageHasActiveDistribution
			}
		}

		if err := s.repo.SoftDelete(txCtx, existing.ID, operator); err != nil {
			return err
		}
		return s.writeAudit(txCtx, operator, "STORAGE_DELETED", existing.ID, before, nil)
	}

	if s.txManager != nil {
		return s.txManager.WithTx(ctx, runDelete)
	}
	return runDelete(ctx)
}

func (s *service) validateParentHierarchy(ctx context.Context, currentID string, parentID string) error {
	if parentID == currentID {
		return ErrCircularHierarchy
	}

	visited := map[string]bool{currentID: true}
	curID := parentID
	isFirst := true

	for curID != "" {
		if visited[curID] {
			return ErrCircularHierarchy
		}
		visited[curID] = true

		parent, err := s.repo.FindByID(ctx, curID)
		if err != nil {
			if errors.Is(err, ErrStorageNotFound) {
				if isFirst {
					return ErrParentNotFound
				}
				return nil
			}
			return err
		}
		isFirst = false

		if parent.StorageParentID == nil {
			return nil
		}
		curID = strings.TrimSpace(*parent.StorageParentID)
	}
	return nil
}

func toStorageResponse(s *Storage) StorageResponse {
	resp := StorageResponse{
		ID:               s.ID,
		SiteID:           s.SiteID,
		DepartementID:    s.DepartementID,
		Name:             s.Name,
		Type:             s.Type,
		IsVirtualStorage: s.IsVirtualStorage || s.Type == enums.StorageTypeVirtual,
		Capacity:         s.Capacity,
		StorageParentID:  s.StorageParentID,
		Location:         s.Location,
		CreatedAt:        s.CreatedAt,
		UpdatedAt:        s.UpdatedAt,
	}
	if s.Departement != nil {
		deptName := s.Departement.Name
		resp.DepartementName = &deptName
	}
	if s.StorageParent != nil {
		parentName := s.StorageParent.Name
		resp.StorageParentName = &parentName
	}
	return resp
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "STORAGE",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func translatePGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505":
		if strings.Contains(strings.ToLower(pgErr.ConstraintName), "virtual") {
			return ErrVirtualStorageAlreadyExists
		}
	case "23503":
		msg := strings.ToLower(pgErr.ConstraintName + " " + pgErr.Detail)
		if strings.Contains(msg, "departement") {
			return ErrDepartmentNotFound
		}
		if strings.Contains(msg, "parent") {
			return ErrParentNotFound
		}
	case "22001":
		return ErrNameTooLong
	}
	return err
}

func resolveIsVirtualStorage(storageType enums.StorageType, flag *bool) (bool, error) {
	if storageType == enums.StorageTypeVirtual {
		if flag != nil && !*flag {
			return false, ErrInvalidVirtualStorageFlag
		}
		return true, nil
	}
	if flag != nil && *flag {
		return false, ErrInvalidVirtualStorageFlag
	}
	return false, nil
}

func isValidStorageType(t enums.StorageType) bool {
	switch t {
	case enums.StorageTypeCentral, enums.StorageTypeDepo, enums.StorageTypeCabinet, enums.StorageTypeVirtual:
		return true
	default:
		return false
	}
}

func sanitizeStringPtr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeOperator(operatorID string) string {
	op := strings.TrimSpace(operatorID)
	if op == "" {
		return "SYSTEM"
	}
	return op
}
