package fiscalperiod

import (
	"context"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/config"
	"hosim-go/internal/database"
)

// Service mendefinisikan seluruh operasi use-case kalender akuntansi dan periode fiskal.
type Service interface {
	FiscalPeriodGuard

	CreateFiscalYear(ctx context.Context, req CreateFiscalYearRequest, actor string) (*FiscalYearResponse, error)
	GetFiscalYear(ctx context.Context, id string) (*FiscalYearResponse, error)
	ListFiscalYears(ctx context.Context) ([]*FiscalYearResponse, error)
	CloseFiscalYear(ctx context.Context, id string, req *CloseFiscalYearRequest, actor string) (*FiscalYearResponse, error)

	ListFiscalPeriods(ctx context.Context, year *int, status *string) ([]*FiscalPeriodResponse, error)
	GetFiscalPeriod(ctx context.Context, id string) (*FiscalPeriodResponse, error)
	GetCurrentPeriod(ctx context.Context) (*FiscalPeriodResponse, error)
	LockFiscalPeriod(ctx context.Context, id string, notes *string, actor string) (*FiscalPeriodResponse, error)
	UnlockFiscalPeriod(ctx context.Context, id string, notes *string, actor string) (*FiscalPeriodResponse, error)
	CloseFiscalPeriod(ctx context.Context, id string, notes *string, actor string) (*FiscalPeriodResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk FiscalPeriod Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk operasi tutup buku atomik.
func WithTransactionManager(txManager database.TransactionManager) ServiceOption {
	return func(s *service) {
		s.txManager = txManager
	}
}

// WithAuditWriter menyuntikkan AuditWriter untuk mencatat audit trail periode/tahun fiskal.
func WithAuditWriter(auditWriter audit.AuditWriter) ServiceOption {
	return func(s *service) {
		s.auditWriter = auditWriter
	}
}

// WithClosingGuard menyuntikkan validasi prasyarat penutupan periode (draft = 0 & neraca seimbang).
func WithClosingGuard(guard PeriodClosingGuard) ServiceOption {
	return func(s *service) {
		s.closingGuard = guard
	}
}

// WithYearClosingExecutor menyuntikkan generator jurnal penutup akhir tahun (CLOSING).
func WithYearClosingExecutor(closer YearClosingExecutor) ServiceOption {
	return func(s *service) {
		s.yearCloser = closer
	}
}

// WithLocation menyuntikkan zona waktu bisnis (default WIB Asia/Jakarta).
func WithLocation(loc *time.Location) ServiceOption {
	return func(s *service) {
		if loc != nil {
			s.location = loc
		}
	}
}

type service struct {
	repo         Repository
	txManager    database.TransactionManager
	auditWriter  audit.AuditWriter
	closingGuard PeriodClosingGuard
	yearCloser   YearClosingExecutor
	location     *time.Location
}

func NewService(repo Repository, opts ...ServiceOption) Service {
	s := &service{
		repo:     repo,
		location: config.BusinessLocation("Asia/Jakarta"),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) runInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceType, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) CreateFiscalYear(ctx context.Context, req CreateFiscalYearRequest, actor string) (*FiscalYearResponse, error) {
	// 1. Cek apakah tahun fiskal sudah ada
	existing, err := s.repo.FindYearByYear(ctx, req.Year)
	if err == nil && existing != nil {
		return nil, ErrYearAlreadyExists
	}

	// 2. Buat entity tahun beserta 12 periode bulanannya
	fy, periods, err := GenerateFiscalYearWithPeriods(req.Year, req.Notes, actor)
	if err != nil {
		return nil, err
	}

	// 3. Simpan secara atomik + tulis audit
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.CreateFiscalYearWithPeriods(txCtx, fy, periods); err != nil {
			return err
		}
		fy.Periods = periods
		return s.writeAudit(txCtx, actor, "FISCAL_YEAR_CREATE", "FISCAL_YEAR", fy.ID, nil, ToFiscalYearResponse(fy, false))
	})
	if err != nil {
		return nil, err
	}

	return ToFiscalYearResponse(fy, true), nil
}

func (s *service) GetFiscalYear(ctx context.Context, id string) (*FiscalYearResponse, error) {
	fy, err := s.repo.FindYearByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return ToFiscalYearResponse(fy, true), nil
}

func (s *service) ListFiscalYears(ctx context.Context) ([]*FiscalYearResponse, error) {
	years, err := s.repo.ListYears(ctx)
	if err != nil {
		return nil, err
	}
	return ToFiscalYearResponseList(years), nil
}

func (s *service) CloseFiscalYear(ctx context.Context, id string, req *CloseFiscalYearRequest, actor string) (*FiscalYearResponse, error) {
	var result *FiscalYearResponse
	err := s.runInTx(ctx, func(txCtx context.Context) error {
		fy, err := s.repo.FindYearByID(txCtx, id)
		if err != nil {
			return err
		}
		if fy.IsClosed {
			return ErrYearAlreadyClosed
		}

		beforeSnapshot := ToFiscalYearResponse(fy, false)

		// 1. Validasi seluruh 12 periode reguler harus berstatus CLOSED
		regularClosed := 0
		var period13 *FiscalPeriod
		for _, p := range fy.Periods {
			if p.PeriodNumber == 13 || p.IsAdjustmentPeriod {
				period13 = p
				continue
			}
			if p.Status != PeriodStatusClosed {
				return ErrCannotCloseYearWithOpenPeriods
			}
			regularClosed++
		}
		if regularClosed < 12 {
			return ErrCannotCloseYearWithOpenPeriods
		}

		// 2. Pastikan tidak ada jurnal DRAFT tersisa pada tahun buku ini
		if s.closingGuard != nil {
			draftCount, err := s.closingGuard.CountDraftEntriesInYear(txCtx, fy.StartDate, fy.EndDate)
			if err != nil {
				return err
			}
			if draftCount > 0 {
				return ErrPeriodHasDraftJournals
			}
		}

		// 3. Pastikan Periode 13 (Penyesuaian & Penutup) tersedia dan OPEN
		if period13 == nil {
			period13 = NewAdjustmentPeriod(fy, actor)
			if err := s.repo.CreatePeriod(txCtx, period13); err != nil {
				return err
			}
			fy.Periods = append(fy.Periods, period13)
		}

		// 4. Generate Jurnal Penutup (CLOSING) akun nominal -> Saldo Laba Ditahan secara atomik
		skipClosing := req != nil && req.SkipClosingJournal
		var retainedAccountID *string
		if req != nil && req.RetainedEarningsAccountID != nil && *req.RetainedEarningsAccountID != "" {
			retainedAccountID = req.RetainedEarningsAccountID
		}
		if s.yearCloser != nil && !skipClosing {
			closingRes, err := s.yearCloser.ExecuteYearEndClosing(txCtx, YearEndClosingRequest{
				Year:                      fy.Year,
				StartDate:                 fy.StartDate,
				EndDate:                   fy.EndDate,
				ClosingPeriodID:           period13.ID,
				ClosingPeriodKey:          period13.PeriodKey,
				RetainedEarningsAccountID: retainedAccountID,
				Actor:                     actor,
			})
			if err != nil {
				return err
			}
			if closingRes != nil {
				fy.ClosingJournalID = closingRes.ClosingJournalID
				if closingRes.RetainedEarningsAccountID != "" {
					reID := closingRes.RetainedEarningsAccountID
					fy.RetainedEarningsAccountID = &reID
				}
			}
		}

		// 5. Tutup Periode 13 secara permanen
		var closeNotes *string
		if req != nil && req.Notes != nil && *req.Notes != "" {
			closeNotes = req.Notes
			fy.Notes = req.Notes
		}
		if period13.Status != PeriodStatusClosed {
			if err := period13.Close(actor, closeNotes); err != nil {
				return err
			}
			if err := s.repo.UpdatePeriod(txCtx, period13); err != nil {
				return err
			}
		}

		// 6. Tutup buku tahunan
		if err := fy.CloseYear(fy.Periods, actor); err != nil {
			return err
		}
		if err := s.repo.UpdateYear(txCtx, fy); err != nil {
			return err
		}

		afterSnapshot := ToFiscalYearResponse(fy, false)
		if err := s.writeAudit(txCtx, actor, "FISCAL_YEAR_CLOSE", "FISCAL_YEAR", fy.ID, beforeSnapshot, afterSnapshot); err != nil {
			return err
		}

		result = ToFiscalYearResponse(fy, true)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) ListFiscalPeriods(ctx context.Context, year *int, status *string) ([]*FiscalPeriodResponse, error) {
	periods, err := s.repo.ListPeriods(ctx, year, status)
	if err != nil {
		return nil, err
	}
	return ToFiscalPeriodResponseList(periods), nil
}

func (s *service) GetFiscalPeriod(ctx context.Context, id string) (*FiscalPeriodResponse, error) {
	p, err := s.repo.FindPeriodByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return ToFiscalPeriodResponse(p), nil
}

func (s *service) GetCurrentPeriod(ctx context.Context) (*FiscalPeriodResponse, error) {
	now := time.Now().In(s.location)
	p, err := s.repo.FindPeriodByDate(ctx, now)
	if err != nil {
		return nil, err
	}
	return ToFiscalPeriodResponse(p), nil
}

func (s *service) LockFiscalPeriod(ctx context.Context, id string, notes *string, actor string) (*FiscalPeriodResponse, error) {
	var result *FiscalPeriodResponse
	err := s.runInTx(ctx, func(txCtx context.Context) error {
		p, err := s.repo.FindPeriodByID(txCtx, id)
		if err != nil {
			return err
		}
		beforeSnapshot := ToFiscalPeriodResponse(p)

		if err := p.Lock(actor, notes); err != nil {
			return err
		}
		if err := s.repo.UpdatePeriod(txCtx, p); err != nil {
			return err
		}

		res := ToFiscalPeriodResponse(p)
		if err := s.writeAudit(txCtx, actor, "FISCAL_PERIOD_LOCK", "FISCAL_PERIOD", p.ID, beforeSnapshot, res); err != nil {
			return err
		}
		result = res
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) UnlockFiscalPeriod(ctx context.Context, id string, notes *string, actor string) (*FiscalPeriodResponse, error) {
	var result *FiscalPeriodResponse
	err := s.runInTx(ctx, func(txCtx context.Context) error {
		p, err := s.repo.FindPeriodByID(txCtx, id)
		if err != nil {
			return err
		}
		beforeSnapshot := ToFiscalPeriodResponse(p)

		if err := p.Unlock(actor, notes); err != nil {
			return err
		}
		if err := s.repo.UpdatePeriod(txCtx, p); err != nil {
			return err
		}

		res := ToFiscalPeriodResponse(p)
		if err := s.writeAudit(txCtx, actor, "FISCAL_PERIOD_UNLOCK", "FISCAL_PERIOD", p.ID, beforeSnapshot, res); err != nil {
			return err
		}
		result = res
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *service) CloseFiscalPeriod(ctx context.Context, id string, notes *string, actor string) (*FiscalPeriodResponse, error) {
	var result *FiscalPeriodResponse
	err := s.runInTx(ctx, func(txCtx context.Context) error {
		p, err := s.repo.FindPeriodByID(txCtx, id)
		if err != nil {
			return err
		}
		if p.Status == PeriodStatusClosed {
			result = ToFiscalPeriodResponse(p)
			return nil
		}

		// 1. Penutupan berurutan: periode bulan N (N > 1) hanya boleh ditutup jika periode N-1 sudah CLOSED
		if p.PeriodNumber > 1 && !p.IsAdjustmentPeriod {
			yearPeriods, err := s.repo.ListPeriodsByYearID(txCtx, p.FiscalYearID)
			if err != nil {
				return err
			}
			for _, yp := range yearPeriods {
				if yp.PeriodNumber == p.PeriodNumber-1 && yp.Status != PeriodStatusClosed {
					return ErrPreviousPeriodNotClosed
				}
			}
		}

		// 2. Pastikan tidak ada draf jurnal tersisa dan neraca saldo periode seimbang
		if s.closingGuard != nil {
			draftCount, err := s.closingGuard.CountDraftEntriesInPeriod(txCtx, p.ID)
			if err != nil {
				return err
			}
			if draftCount > 0 {
				return ErrPeriodHasDraftJournals
			}

			discrepancy, err := s.closingGuard.CheckPeriodTrialBalanceDiscrepancy(txCtx, p.ID)
			if err != nil {
				return err
			}
			if !discrepancy.IsZero() {
				return ErrPeriodUnbalanced
			}
		}

		beforeSnapshot := ToFiscalPeriodResponse(p)
		if err := p.Close(actor, notes); err != nil {
			return err
		}
		if err := s.repo.UpdatePeriod(txCtx, p); err != nil {
			return err
		}

		res := ToFiscalPeriodResponse(p)
		if err := s.writeAudit(txCtx, actor, "FISCAL_PERIOD_CLOSE", "FISCAL_PERIOD", p.ID, beforeSnapshot, res); err != nil {
			return err
		}
		result = res
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ValidateDateForPosting mengimplementasikan interface FiscalPeriodGuard untuk modul jurnal.
func (s *service) ValidateDateForPosting(ctx context.Context, entryDate time.Time) (*ActivePeriodInfo, error) {
	p, err := s.repo.FindPeriodByDate(ctx, entryDate)
	if err != nil {
		return nil, err
	}

	info := &ActivePeriodInfo{
		PeriodID:  p.ID,
		PeriodKey: p.PeriodKey,
		Name:      p.Name,
		Status:    p.Status,
	}

	if p.Status == PeriodStatusLocked {
		return info, ErrPeriodLocked
	}
	if p.Status == PeriodStatusClosed {
		return info, ErrPeriodClosed
	}

	return info, nil
}
