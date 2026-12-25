package room

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

var (
	ErrRoomNotFound          = errors.New("ruangan tidak ditemukan")
	ErrRoomCodeAlreadyExists = errors.New("ruangan dengan kode tersebut sudah terdaftar")
	ErrInvalidRoomType       = errors.New("tipe ruangan tidak valid (pilihan: OUTPATIENT, INPATIENT, EMERGENCY, OPERATING)")
	ErrNegativeCapacity      = errors.New("kapasitas ruangan tidak boleh negatif")
	ErrCodeRequired          = errors.New("kode ruangan wajib diisi")
	ErrNameRequired          = errors.New("nama ruangan wajib diisi")
	ErrServiceUnitIDRequired = errors.New("unit layanan (service_unit_id) wajib diisi")
	ErrServiceUnitNotFound   = errors.New("unit layanan tidak ditemukan pada site aktif")
)

type CreateRoomRequest struct {
	Code          string         `json:"code" binding:"required"`
	Name          string         `json:"name" binding:"required"`
	Capacity      int            `json:"capacity"`
	Location      string         `json:"location"`
	RoomType      enums.RoomType `json:"room_type" binding:"required"`
	ServiceUnitID string         `json:"service_unit_id" binding:"required"`
}

type UpdateRoomRequest struct {
	Code          string         `json:"code" binding:"required"`
	Name          string         `json:"name" binding:"required"`
	Capacity      int            `json:"capacity"`
	Location      string         `json:"location"`
	RoomType      enums.RoomType `json:"room_type" binding:"required"`
	ServiceUnitID string         `json:"service_unit_id" binding:"required"`
}

func isValidRoomType(t enums.RoomType) bool {
	switch t {
	case enums.RoomTypeOutpatient,
		enums.RoomTypeInpatient,
		enums.RoomTypeEmergency,
		enums.RoomTypeOperating:
		return true
	default:
		return false
	}
}

type Service interface {
	CreateRoom(ctx context.Context, req CreateRoomRequest, operatorID string) (*Room, error)
	UpdateRoom(ctx context.Context, id string, req UpdateRoomRequest, operatorID string) (*Room, error)
	DeleteRoom(ctx context.Context, id string, operatorID string) error
	GetRoomByID(ctx context.Context, id string) (*Room, error)
	ListRooms(ctx context.Context, params ListParams) ([]Room, int64, error)
}

type Option func(*service)

func WithAuditWriter(w audit.AuditWriter) Option {
	return func(s *service) { s.auditWriter = w }
}

type service struct {
	repo        Repository
	auditWriter audit.AuditWriter
}

func NewService(repo Repository, opts ...Option) Service {
	s := &service{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) {
	if s.auditWriter == nil {
		return
	}
	actor := audit.ResolveActor(ctx, operator)
	_ = s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "ROOM",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func translateRoomPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23503" && strings.Contains(strings.ToLower(pgErr.ConstraintName), "service_unit") {
		return ErrServiceUnitNotFound
	}
	return err
}

func (s *service) CreateRoom(ctx context.Context, req CreateRoomRequest, operatorID string) (*Room, error) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Location = strings.TrimSpace(req.Location)
	req.ServiceUnitID = strings.TrimSpace(req.ServiceUnitID)

	if req.Code == "" {
		return nil, ErrCodeRequired
	}
	if req.Name == "" {
		return nil, ErrNameRequired
	}
	if req.ServiceUnitID == "" {
		return nil, ErrServiceUnitIDRequired
	}
	if req.Capacity < 0 {
		return nil, ErrNegativeCapacity
	}
	if !isValidRoomType(req.RoomType) {
		return nil, ErrInvalidRoomType
	}

	existing, err := s.repo.FindByCode(ctx, req.Code)
	if err == nil && existing != nil {
		return nil, ErrRoomCodeAlreadyExists
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	room := &Room{
		SiteID:        sitecontext.SiteIDFromContext(ctx),
		Code:          req.Code,
		Name:          req.Name,
		Capacity:      req.Capacity,
		Location:      req.Location,
		RoomType:      req.RoomType,
		ServiceUnitID: req.ServiceUnitID,
		CreatedBy:     operatorID,
		UpdatedBy:     operatorID,
	}

	created, err := s.repo.Create(ctx, room)
	if err != nil {
		return nil, translateRoomPGError(err)
	}
	s.writeAudit(ctx, operatorID, "ROOM_CREATED", created.ID, nil, created)
	return created, nil
}

func (s *service) UpdateRoom(ctx context.Context, id string, req UpdateRoomRequest, operatorID string) (*Room, error) {
	room, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}

	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Location = strings.TrimSpace(req.Location)
	req.ServiceUnitID = strings.TrimSpace(req.ServiceUnitID)

	if req.Code == "" {
		return nil, ErrCodeRequired
	}
	if req.Name == "" {
		return nil, ErrNameRequired
	}
	if req.ServiceUnitID == "" {
		return nil, ErrServiceUnitIDRequired
	}
	if req.Capacity < 0 {
		return nil, ErrNegativeCapacity
	}
	if !isValidRoomType(req.RoomType) {
		return nil, ErrInvalidRoomType
	}

	if req.Code != room.Code {
		existing, err := s.repo.FindByCode(ctx, req.Code)
		if err == nil && existing != nil && existing.ID != id {
			return nil, ErrRoomCodeAlreadyExists
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	room.Code = req.Code
	room.Name = req.Name
	room.Capacity = req.Capacity
	room.Location = req.Location
	room.RoomType = req.RoomType
	room.ServiceUnitID = req.ServiceUnitID
	room.UpdatedBy = operatorID

	updated, err := s.repo.Update(ctx, room)
	if err != nil {
		return nil, translateRoomPGError(err)
	}
	s.writeAudit(ctx, operatorID, "ROOM_UPDATED", updated.ID, nil, updated)
	return updated, nil
}

func (s *service) DeleteRoom(ctx context.Context, id string, operatorID string) error {
	room, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoomNotFound
		}
		return err
	}
	if err := s.repo.Delete(ctx, id, operatorID); err != nil {
		return err
	}
	s.writeAudit(ctx, operatorID, "ROOM_DELETED", id, room, nil)
	return nil
}

func (s *service) GetRoomByID(ctx context.Context, id string) (*Room, error) {
	room, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}
	return room, nil
}

func (s *service) ListRooms(ctx context.Context, params ListParams) ([]Room, int64, error) {
	return s.repo.FindAll(ctx, params)
}
