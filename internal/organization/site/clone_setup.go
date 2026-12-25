package site

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/sitecontext"
)

var (
	ErrCloneSameSite              = errors.New("site sumber dan site tujuan tidak boleh sama")
	ErrCloneNothingSelected       = errors.New("pilih minimal satu jenis master setup untuk disalin")
	ErrCloneTargetInactive        = errors.New("site tujuan harus dalam status aktif untuk menerima clone setup")
	ErrCloneMissingTargetCOA      = errors.New("kode COA referensi belum tersedia atau tidak memenuhi syarat di site tujuan")
	ErrCloneMissingTargetCategory = errors.New("kategori item referensi belum tersedia di site tujuan")
	ErrCloneMissingTargetProdLine = errors.New("lini produk referensi belum tersedia di site tujuan")
	ErrCloneNotConfigured         = errors.New("layanan clone setup belum dikonfigurasi")
)

// CloneSetupCommand adalah command aplikasi tervalidasi untuk penyalinan setup antar-site.
type CloneSetupCommand struct {
	SourceSiteID          string
	TargetSiteID          string
	CloneCOA              bool
	CloneItemCategories   bool
	CloneProductLines     bool
	CloneItems            bool
	CloneTariffComponents bool
	Operator              string
}

// SetupCloner adalah port persistence untuk menyalin master setup antar-site secara bulk & atomik.
type SetupCloner interface {
	CloneSetup(ctx context.Context, cmd CloneSetupCommand) (CloneSetupResult, error)
}

// WithSetupCloner menyuntikkan implementasi SetupCloner ke Service Site.
func WithSetupCloner(c SetupCloner) Option {
	return func(s *service) { s.setupCloner = c }
}

func (s *service) CloneSiteSetup(ctx context.Context, targetSiteID string, req CloneSetupRequest, operator string) (*CloneSetupResult, error) {
	targetSiteID = strings.TrimSpace(targetSiteID)
	sourceSiteID := strings.TrimSpace(req.SourceSiteID)
	if targetSiteID == "" || sourceSiteID == "" {
		return nil, ErrSiteNotFound
	}
	if sourceSiteID == targetSiteID {
		return nil, ErrCloneSameSite
	}
	if !req.CloneCOA && !req.CloneItemCategories && !req.CloneProductLines && !req.CloneItems && !req.CloneTariffComponents {
		return nil, ErrCloneNothingSelected
	}
	if s.setupCloner == nil {
		return nil, ErrCloneNotConfigured
	}

	op := normalizeOperator(operator)
	cmd := CloneSetupCommand{
		SourceSiteID:          sourceSiteID,
		TargetSiteID:          targetSiteID,
		CloneCOA:              req.CloneCOA,
		CloneItemCategories:   req.CloneItemCategories,
		CloneProductLines:     req.CloneProductLines,
		CloneItems:            req.CloneItems,
		CloneTariffComponents: req.CloneTariffComponents,
		Operator:              op,
	}

	var result CloneSetupResult
	run := func(txCtx context.Context) error {
		if _, err := s.repo.FindByID(txCtx, sourceSiteID); err != nil {
			if errors.Is(err, ErrSiteNotFound) {
				return fmt.Errorf("%w: site sumber", ErrSiteNotFound)
			}
			return err
		}
		target, err := s.repo.FindByIDForUpdate(txCtx, targetSiteID)
		if err != nil {
			if errors.Is(err, ErrSiteNotFound) {
				return fmt.Errorf("%w: site tujuan", ErrSiteNotFound)
			}
			return err
		}
		if !target.IsActive {
			return ErrCloneTargetInactive
		}

		cloned, err := s.setupCloner.CloneSetup(txCtx, cmd)
		if err != nil {
			return err
		}
		result = cloned

		if s.auditWriter != nil {
			actor := audit.ResolveActor(txCtx, op)
			targetIDCopy := targetSiteID
			scopedCtx := sitecontext.WithScope(txCtx, sitecontext.Scope{SiteID: targetSiteID, SiteCode: target.Code})
			if err := s.auditWriter.Write(scopedCtx, audit.AuditEntry{
				SiteID:        &targetIDCopy,
				ActorID:       actor.ActorID,
				ActorUsername: actor.ActorUsername,
				ActorRole:     actor.ActorRole,
				Action:        "SITE_SETUP_CLONED",
				ResourceType:  "SITE",
				ResourceID:    targetSiteID,
				After:         result,
				CorrelationID: actor.CorrelationID,
				Timestamp:     time.Now().UTC(),
			}); err != nil {
				return err
			}
		}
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

	return &result, nil
}
