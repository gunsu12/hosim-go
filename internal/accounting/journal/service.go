package journal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"hosim-go/internal/audit"
	"hosim-go/internal/config"
	"hosim-go/internal/database"
)

type Service interface {
	JournalPostingPort

	CreateDraft(ctx context.Context, req CreateJournalRequest, actor string) (*JournalResponse, error)
	UpdateDraft(ctx context.Context, id string, req UpdateJournalRequest, actor string) (*JournalResponse, error)
	DeleteDraft(ctx context.Context, id string, actor string) error
	GetJournal(ctx context.Context, id string) (*JournalResponse, error)
	ListJournals(ctx context.Context, params ListJournalParams) ([]*JournalResponse, int64, error)
	PostJournal(ctx context.Context, id string, actor string) (*JournalResponse, error)
	BulkPostJournals(ctx context.Context, ids []string, actor string) (*BulkPostJournalsResult, error)
	ReverseJournal(ctx context.Context, id string, req ReverseJournalRequest, actor string) (*JournalResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk Journal Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk atomisitas penomoran, mutasi, dan audit.
func WithTransactionManager(txManager database.TransactionManager) ServiceOption {
	return func(s *service) {
		s.txManager = txManager
	}
}

// WithAuditWriter menyuntikkan AuditWriter untuk pencatatan jejak audit append-only.
func WithAuditWriter(auditWriter audit.AuditWriter) ServiceOption {
	return func(s *service) {
		s.auditWriter = auditWriter
	}
}

// WithMakerChecker mengaktifkan pemisahan wewenang pembuat (maker) dan pengesah (checker) jurnal manual.
func WithMakerChecker(enforce bool) ServiceOption {
	return func(s *service) {
		s.enforceMakerChecker = enforce
	}
}

// WithLocation menyuntikkan zona waktu bisnis untuk validasi tanggal transaksi.
func WithLocation(loc *time.Location) ServiceOption {
	return func(s *service) {
		if loc != nil {
			s.location = loc
		}
	}
}

type service struct {
	repo                Repository
	accountVerifier     AccountVerifier
	fiscalPeriodGuard   FiscalPeriodGuard
	txManager           database.TransactionManager
	auditWriter         audit.AuditWriter
	enforceMakerChecker bool
	location            *time.Location
}

func NewService(repo Repository, accountVerifier AccountVerifier, fiscalPeriodGuard FiscalPeriodGuard, opts ...ServiceOption) Service {
	s := &service{
		repo:              repo,
		accountVerifier:   accountVerifier,
		fiscalPeriodGuard: fiscalPeriodGuard,
		location:          config.BusinessLocation("Asia/Jakarta"),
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
		ResourceType:  "JOURNAL_ENTRY",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) businessTodayStr() string {
	return time.Now().In(s.location).Format("2006-01-02")
}

func ensureManualAccountsAllowed(accMap map[string]*AccountSummary) error {
	for _, acc := range accMap {
		if acc.IsControlAccount {
			return fmt.Errorf("%w: akun %s (%s) hanya boleh dijurnal oleh modul operasional terkait", ErrControlAccountManualPostingNotAllowed, acc.Code, acc.Name)
		}
	}
	return nil
}

func (s *service) CreateDraft(ctx context.Context, req CreateJournalRequest, actor string) (*JournalResponse, error) {
	// 0. Sanitasi & validasi tipe jurnal manual
	if !req.EntryType.IsValid() {
		return nil, ErrInvalidEntryType
	}
	if !req.EntryType.IsManualAllowed() {
		return nil, ErrManualEntryTypeNotAllowed
	}

	req.Description = strings.TrimSpace(req.Description)
	if req.ReferenceNumber != nil {
		trimmed := strings.TrimSpace(*req.ReferenceNumber)
		if trimmed == "" {
			req.ReferenceNumber = nil
		} else {
			req.ReferenceNumber = &trimmed
		}
	}

	// 1. Parse tanggal transaksi & validasi tanggal terhadap waktu bisnis
	entryDate, err := time.Parse("2006-01-02", req.EntryDate)
	if err != nil {
		return nil, fmt.Errorf("format tanggal tidak valid (harus YYYY-MM-DD): %w", err)
	}

	entryDateStr := entryDate.Format("2006-01-02")
	todayStr := s.businessTodayStr()
	if entryDateStr > todayStr {
		return nil, ErrFutureDateNotAllowed
	}
	if entryDateStr < todayStr && req.ReferenceNumber == nil {
		return nil, ErrBackdateReferenceRequired
	}

	// 2. Validasi periode buku via FiscalPeriodGuard
	periodInfo, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, entryDate)
	if err != nil {
		return nil, err
	}

	// 3. Kumpulkan account IDs dan validasi kelayakan akun postable (serta larangan akun kontrol untuk manual)
	accountIDs := make([]string, len(req.Lines))
	for i, l := range req.Lines {
		accountIDs[i] = l.AccountID
	}
	accMap, err := s.accountVerifier.ValidatePostableAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	if err := ensureManualAccountsAllowed(accMap); err != nil {
		return nil, err
	}

	// 4. Generate nomor voucher atomik, validasi, simpan draf & catat audit dalam satu transaksi
	var entry *JournalEntry
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		entryNumber, err := s.repo.GenerateNextEntryNumber(txCtx, req.EntryType, periodInfo.PeriodKey)
		if err != nil {
			return fmt.Errorf("gagal menghasilkan nomor voucher: %w", err)
		}

		now := time.Now().UTC()
		entryID := uuid.NewV7().String()

		lines := make([]*JournalEntryLine, len(req.Lines))
		for i, l := range req.Lines {
			acc := accMap[l.AccountID]
			lines[i] = &JournalEntryLine{
				ID:             uuid.NewV7().String(),
				JournalEntryID: entryID,
				LineNumber:     i + 1,
				AccountID:      acc.ID,
				AccountCode:    acc.Code,
				AccountName:    acc.Name,
				EntryPosition:  l.EntryPosition,
				Amount:         l.Amount,
				Memo:           l.Memo,
				DepartmentID:   l.DepartmentID,
				CreatedAt:      now,
			}
		}

		entry = &JournalEntry{
			ID:              entryID,
			EntryNumber:     entryNumber,
			EntryDate:       entryDate,
			FiscalPeriodID:  periodInfo.PeriodID,
			FiscalPeriod:    periodInfo.PeriodKey,
			EntryType:       req.EntryType,
			Status:          JournalStatusDraft,
			Description:     req.Description,
			ReferenceNumber: req.ReferenceNumber,
			CreatedAt:       now,
			UpdatedAt:       now,
			CreatedBy:       actor,
			UpdatedBy:       actor,
			Lines:           lines,
		}

		if err := entry.Validate(); err != nil {
			return err
		}

		if err := s.repo.SaveDraft(txCtx, entry); err != nil {
			return err
		}

		return s.writeAudit(txCtx, actor, "JOURNAL_DRAFT_CREATE", entry.ID, nil, ToJournalResponse(entry))
	})
	if err != nil {
		return nil, err
	}

	return ToJournalResponse(entry), nil
}

func (s *service) UpdateDraft(ctx context.Context, id string, req UpdateJournalRequest, actor string) (*JournalResponse, error) {
	entry, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if entry.Status != JournalStatusDraft {
		return nil, ErrJournalNotDraft
	}

	// Pastikan periode asal draf masih berstatus OPEN sebelum mengizinkan modifikasi
	if _, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, entry.EntryDate); err != nil {
		return nil, err
	}

	beforeSnapshot := ToJournalResponse(entry)
	now := time.Now().UTC()
	var periodChanged bool
	var targetPeriodKey string

	// 1. Update tanggal jika disediakan
	if req.EntryDate != nil && *req.EntryDate != "" {
		newDate, err := time.Parse("2006-01-02", *req.EntryDate)
		if err != nil {
			return nil, fmt.Errorf("format tanggal tidak valid: %w", err)
		}
		if newDate.Format("2006-01-02") > s.businessTodayStr() {
			return nil, ErrFutureDateNotAllowed
		}
		periodInfo, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, newDate)
		if err != nil {
			return nil, err
		}

		if entry.FiscalPeriod != periodInfo.PeriodKey {
			periodChanged = true
			targetPeriodKey = periodInfo.PeriodKey
		}

		entry.EntryDate = newDate
		entry.FiscalPeriodID = periodInfo.PeriodID
		entry.FiscalPeriod = periodInfo.PeriodKey
	}

	if req.Description != nil {
		trimmed := strings.TrimSpace(*req.Description)
		if trimmed != "" {
			entry.Description = trimmed
		}
	}
	if req.ReferenceNumber != nil {
		trimmed := strings.TrimSpace(*req.ReferenceNumber)
		if trimmed == "" {
			entry.ReferenceNumber = nil
		} else {
			entry.ReferenceNumber = &trimmed
		}
	}

	// Validasi backdate: jika tanggal transaksi sebelum hari ini, nomor referensi dokumen fisik wajib diisi
	todayStr := s.businessTodayStr()
	if entry.EntryDate.Format("2006-01-02") < todayStr && entry.ReferenceNumber == nil {
		return nil, ErrBackdateReferenceRequired
	}

	// 2. Update baris jika disediakan
	if len(req.Lines) > 0 {
		accountIDs := make([]string, len(req.Lines))
		for i, l := range req.Lines {
			accountIDs[i] = l.AccountID
		}
		accMap, err := s.accountVerifier.ValidatePostableAccounts(ctx, accountIDs)
		if err != nil {
			return nil, err
		}
		if err := ensureManualAccountsAllowed(accMap); err != nil {
			return nil, err
		}

		newLines := make([]*JournalEntryLine, len(req.Lines))
		for i, l := range req.Lines {
			acc := accMap[l.AccountID]
			newLines[i] = &JournalEntryLine{
				ID:             uuid.NewV7().String(),
				JournalEntryID: entry.ID,
				LineNumber:     i + 1,
				AccountID:      acc.ID,
				AccountCode:    acc.Code,
				AccountName:    acc.Name,
				EntryPosition:  l.EntryPosition,
				Amount:         l.Amount,
				Memo:           l.Memo,
				DepartmentID:   l.DepartmentID,
				CreatedAt:      now,
			}
		}
		entry.Lines = newLines
	}

	entry.UpdatedAt = now
	entry.UpdatedBy = actor

	// 3. Validasi keseimbangan & presisi
	if err := entry.Validate(); err != nil {
		return nil, err
	}

	err = s.runInTx(ctx, func(txCtx context.Context) error {
		if periodChanged {
			newEntryNumber, err := s.repo.GenerateNextEntryNumber(txCtx, entry.EntryType, targetPeriodKey)
			if err != nil {
				return fmt.Errorf("gagal menghasilkan nomor voucher baru untuk periode %s: %w", targetPeriodKey, err)
			}
			entry.EntryNumber = newEntryNumber
		}
		if err := s.repo.UpdateDraft(txCtx, entry); err != nil {
			return err
		}
		return s.writeAudit(txCtx, actor, "JOURNAL_DRAFT_UPDATE", entry.ID, beforeSnapshot, ToJournalResponse(entry))
	})
	if err != nil {
		return nil, err
	}

	return ToJournalResponse(entry), nil
}

func (s *service) DeleteDraft(ctx context.Context, id string, actor string) error {
	entry, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if entry.Status != JournalStatusDraft {
		return ErrJournalNotDraft
	}
	if _, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, entry.EntryDate); err != nil {
		return err
	}

	beforeSnapshot := ToJournalResponse(entry)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.DeleteDraft(txCtx, id, actor); err != nil {
			return err
		}
		return s.writeAudit(txCtx, actor, "JOURNAL_DRAFT_DELETE", id, beforeSnapshot, nil)
	})
}

func (s *service) GetJournal(ctx context.Context, id string) (*JournalResponse, error) {
	entry, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return ToJournalResponse(entry), nil
}

func (s *service) ListJournals(ctx context.Context, params ListJournalParams) ([]*JournalResponse, int64, error) {
	entries, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	return ToJournalResponseList(entries), total, nil
}

func (s *service) PostJournal(ctx context.Context, id string, actor string) (*JournalResponse, error) {
	entry, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// 0. Maker-Checker check untuk jurnal manual bila diaktifkan
	if s.enforceMakerChecker && entry.CreatedBy != "" && !strings.EqualFold(entry.CreatedBy, "SYSTEM") && strings.EqualFold(entry.CreatedBy, actor) {
		return nil, ErrMakerCheckerViolation
	}

	// 1. Verifikasi kembali apakah periode tanggal transaksi masih OPEN saat mau posting
	if _, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, entry.EntryDate); err != nil {
		return nil, err
	}

	// 2. Verifikasi ulang akun postable (dan larangan control account untuk manual)
	accountIDs := make([]string, len(entry.Lines))
	for i, l := range entry.Lines {
		accountIDs[i] = l.AccountID
	}
	accMap, err := s.accountVerifier.ValidatePostableAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	if entry.EntryType.IsManualAllowed() {
		if err := ensureManualAccountsAllowed(accMap); err != nil {
			return nil, err
		}
	}

	beforeSnapshot := ToJournalResponse(entry)

	// 3. Ubah status menjadi POSTED
	if err := entry.Post(actor); err != nil {
		return nil, err
	}

	// 4. Simpan transaksi & catat audit trail secara atomik
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.PostEntry(txCtx, entry); err != nil {
			return err
		}
		return s.writeAudit(txCtx, actor, "JOURNAL_POST", entry.ID, beforeSnapshot, ToJournalResponse(entry))
	})
	if err != nil {
		return nil, err
	}

	return ToJournalResponse(entry), nil
}

func (s *service) BulkPostJournals(ctx context.Context, ids []string, actor string) (*BulkPostJournalsResult, error) {
	uniqueMap := make(map[string]struct{})
	var cleanIDs []string
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" {
			if _, exists := uniqueMap[trimmed]; !exists {
				uniqueMap[trimmed] = struct{}{}
				cleanIDs = append(cleanIDs, trimmed)
			}
		}
	}

	if len(cleanIDs) == 0 {
		return nil, errors.New("minimal 1 ID jurnal yang valid wajib disertakan")
	}
	if len(cleanIDs) > MaxBulkPostBatchSize {
		return nil, fmt.Errorf("maksimal %d voucher jurnal dapat diposting dalam satu transaksi masal", MaxBulkPostBatchSize)
	}

	result := &BulkPostJournalsResult{
		TotalRequested: len(cleanIDs),
		SuccessIDs:     make([]string, 0, len(cleanIDs)),
		Errors:         make(map[string]string),
	}

	for _, id := range cleanIDs {
		_, err := s.PostJournal(ctx, id, actor)
		if err != nil {
			result.FailedCount++
			result.Errors[id] = err.Error()
		} else {
			result.SuccessCount++
			result.SuccessIDs = append(result.SuccessIDs, id)
		}
	}

	return result, nil
}

func (s *service) ReverseJournal(ctx context.Context, id string, req ReverseJournalRequest, actor string) (*JournalResponse, error) {
	req.Reason = strings.TrimSpace(req.Reason)

	original, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// 1. Tentukan tanggal jurnal pembalik (eksplisit atau hari ini sesuai zona waktu bisnis)
	var reversalDate time.Time
	if req.ReversalDate != nil && strings.TrimSpace(*req.ReversalDate) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*req.ReversalDate))
		if err != nil {
			return nil, fmt.Errorf("format reversal_date tidak valid (harus YYYY-MM-DD): %w", err)
		}
		reversalDate = parsed
	} else {
		nowBiz := time.Now().In(s.location)
		reversalDate = time.Date(nowBiz.Year(), nowBiz.Month(), nowBiz.Day(), 0, 0, 0, 0, time.UTC)
	}

	if reversalDate.Format("2006-01-02") > s.businessTodayStr() {
		return nil, ErrFutureDateNotAllowed
	}

	// 2. Pastikan periode tanggal reversal OPEN untuk menampung jurnal reversal
	periodInfo, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, reversalDate)
	if err != nil {
		return nil, err
	}

	beforeSnapshot := ToJournalResponse(original)

	var reversalEntry *JournalEntry
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		reversalNumber, err := s.repo.GenerateNextEntryNumber(txCtx, JournalTypeReversal, periodInfo.PeriodKey)
		if err != nil {
			return fmt.Errorf("gagal menghasilkan nomor voucher reversal: %w", err)
		}

		reversalEntry, err = original.CreateReversalEntry(reversalNumber, reversalDate, req.Reason, actor)
		if err != nil {
			return err
		}
		reversalEntry.FiscalPeriodID = periodInfo.PeriodID
		reversalEntry.FiscalPeriod = periodInfo.PeriodKey

		if err := s.repo.ReverseEntry(txCtx, original, reversalEntry); err != nil {
			return err
		}
		return s.writeAudit(txCtx, actor, "JOURNAL_REVERSE", original.ID, beforeSnapshot, ToJournalResponse(reversalEntry))
	})
	if err != nil {
		return nil, err
	}

	return ToJournalResponse(reversalEntry), nil
}

// PostSystemJournal mengimplementasikan JournalPostingPort untuk modul lain (Billing, Kasir, Farmasi).
func (s *service) PostSystemJournal(ctx context.Context, cmd PostSystemJournalCommand) (*JournalEntry, error) {
	if !cmd.EntryType.IsValid() {
		return nil, ErrInvalidEntryType
	}

	// 0. Sanitasi input
	cmd.Description = strings.TrimSpace(cmd.Description)
	if cmd.ReferenceNumber != nil {
		trimmed := strings.TrimSpace(*cmd.ReferenceNumber)
		if trimmed == "" {
			cmd.ReferenceNumber = nil
		} else {
			cmd.ReferenceNumber = &trimmed
		}
	}
	if cmd.IdempotencyKey != nil {
		trimmed := strings.TrimSpace(*cmd.IdempotencyKey)
		if trimmed == "" {
			cmd.IdempotencyKey = nil
		} else {
			cmd.IdempotencyKey = &trimmed
		}
	}
	if cmd.SourceModule != nil {
		trimmed := strings.TrimSpace(*cmd.SourceModule)
		if trimmed == "" {
			cmd.SourceModule = nil
		} else {
			cmd.SourceModule = &trimmed
		}
	}
	if cmd.SourceID != nil {
		trimmed := strings.TrimSpace(*cmd.SourceID)
		if trimmed == "" {
			cmd.SourceID = nil
		} else {
			cmd.SourceID = &trimmed
		}
	}

	// 1. Cek Idempotency Key / Source Reference agar retry tidak menduplikasi jurnal
	if cmd.IdempotencyKey != nil {
		if existing, err := s.repo.FindByIdempotencyKey(ctx, *cmd.IdempotencyKey); err == nil && existing != nil {
			return existing, nil
		} else if err != nil && !errors.Is(err, ErrJournalNotFound) {
			return nil, err
		}
	}
	if cmd.SourceModule != nil && cmd.SourceID != nil {
		if existing, err := s.repo.FindBySourceRef(ctx, *cmd.SourceModule, *cmd.SourceID); err == nil && existing != nil {
			return existing, nil
		} else if err != nil && !errors.Is(err, ErrJournalNotFound) {
			return nil, err
		}
	}

	// 2. Validasi tanggal & periode buku
	entryDateStr := cmd.EntryDate.Format("2006-01-02")
	todayStr := s.businessTodayStr()
	if entryDateStr > todayStr {
		return nil, ErrFutureDateNotAllowed
	}
	if entryDateStr < todayStr && cmd.ReferenceNumber == nil {
		return nil, ErrBackdateReferenceRequired
	}

	periodInfo, err := s.fiscalPeriodGuard.ValidateDateForPosting(ctx, cmd.EntryDate)
	if err != nil {
		return nil, err
	}

	// 3. Validasi akun (system journal diperbolehkan memposting ke akun kontrol sub-ledger)
	accountIDs := make([]string, len(cmd.Lines))
	for i, l := range cmd.Lines {
		accountIDs[i] = l.AccountID
	}
	accMap, err := s.accountVerifier.ValidatePostableAccounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}

	// 4. Generate nomor voucher atomik & simpan posted entry dalam satu transaksi
	var entry *JournalEntry
	err = s.runInTx(ctx, func(txCtx context.Context) error {
		entryNumber, err := s.repo.GenerateNextEntryNumber(txCtx, cmd.EntryType, periodInfo.PeriodKey)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		entryID := uuid.NewV7().String()

		lines := make([]*JournalEntryLine, len(cmd.Lines))
		for i, l := range cmd.Lines {
			acc := accMap[l.AccountID]
			lines[i] = &JournalEntryLine{
				ID:             uuid.NewV7().String(),
				JournalEntryID: entryID,
				LineNumber:     i + 1,
				AccountID:      acc.ID,
				AccountCode:    acc.Code,
				AccountName:    acc.Name,
				EntryPosition:  l.EntryPosition,
				Amount:         l.Amount,
				Memo:           l.Memo,
				DepartmentID:   l.DepartmentID,
				CreatedAt:      now,
			}
		}

		entry = &JournalEntry{
			ID:              entryID,
			EntryNumber:     entryNumber,
			EntryDate:       cmd.EntryDate,
			FiscalPeriodID:  periodInfo.PeriodID,
			FiscalPeriod:    periodInfo.PeriodKey,
			EntryType:       cmd.EntryType,
			Status:          JournalStatusPosted,
			Description:     cmd.Description,
			ReferenceNumber: cmd.ReferenceNumber,
			IdempotencyKey:  cmd.IdempotencyKey,
			SourceModule:    cmd.SourceModule,
			SourceID:        cmd.SourceID,
			PostedAt:        &now,
			PostedBy:        &cmd.Actor,
			CreatedAt:       now,
			UpdatedAt:       now,
			CreatedBy:       cmd.Actor,
			UpdatedBy:       cmd.Actor,
			Lines:           lines,
		}

		if err := entry.Validate(); err != nil {
			return err
		}

		if err := s.repo.CreatePostedEntry(txCtx, entry); err != nil {
			return err
		}

		return s.writeAudit(txCtx, cmd.Actor, "JOURNAL_SYSTEM_POST", entry.ID, nil, ToJournalResponse(entry))
	})
	if err != nil {
		// Tangani race condition idempotency di DB unique index
		errLower := strings.ToLower(err.Error())
		if strings.Contains(errLower, "unique") || strings.Contains(errLower, "duplicate") {
			if cmd.IdempotencyKey != nil {
				if existing, findErr := s.repo.FindByIdempotencyKey(ctx, *cmd.IdempotencyKey); findErr == nil && existing != nil {
					return existing, nil
				}
			}
			if cmd.SourceModule != nil && cmd.SourceID != nil {
				if existing, findErr := s.repo.FindBySourceRef(ctx, *cmd.SourceModule, *cmd.SourceID); findErr == nil && existing != nil {
					return existing, nil
				}
			}
		}
		return nil, err
	}

	return entry, nil
}
