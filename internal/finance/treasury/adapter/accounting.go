package adapter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/accounting/journal"
	"hosim-go/internal/finance/treasury"
)

// AccountVerifierAdapter mengadaptasi account.Service menjadi treasury.AccountVerifier.
type AccountVerifierAdapter struct {
	svc account.Service
}

var _ treasury.AccountVerifier = (*AccountVerifierAdapter)(nil)

// NewAccountVerifierAdapter membuat adapter pembaca & verifikasi akun COA untuk treasury.
func NewAccountVerifierAdapter(svc account.Service) *AccountVerifierAdapter {
	return &AccountVerifierAdapter{svc: svc}
}

// ResolvePostableAccountByCode memuat informasi lengkap akun termasuk IsTreasuryAccount dan IsControlAccount.
func (a *AccountVerifierAdapter) ResolvePostableAccountByCode(ctx context.Context, code string) (*treasury.AccountInfo, error) {
	if a.svc == nil {
		return nil, errors.New("account service belum diinisialisasi")
	}
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return nil, fmt.Errorf("%w: kode akun COA kosong", treasury.ErrAccountNotFound)
	}
	acc, err := a.svc.GetByCode(ctx, cleanCode)
	if err != nil {
		if errors.Is(err, account.ErrAccountNotFound) {
			return nil, fmt.Errorf("%w: %s", treasury.ErrAccountNotFound, cleanCode)
		}
		return nil, err
	}
	return &treasury.AccountInfo{
		ID:                acc.ID,
		Code:              acc.Code,
		Name:              acc.Name,
		Type:              acc.Type,
		IsActive:          acc.IsActive,
		IsPostable:        acc.IsPostable,
		IsTreasuryAccount: acc.IsTreasuryAccount,
		IsControlAccount:  acc.IsControlAccount,
	}, nil
}

// ResolvePostableAccountsByCodes memuat beberapa akun COA sekaligus dalam satu query batch.
func (a *AccountVerifierAdapter) ResolvePostableAccountsByCodes(ctx context.Context, codes []string) (map[string]*treasury.AccountInfo, error) {
	if a.svc == nil {
		return nil, errors.New("account service belum diinisialisasi")
	}
	resMap, err := a.svc.GetByCodes(ctx, codes)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*treasury.AccountInfo, len(resMap))
	for code, acc := range resMap {
		if acc == nil {
			continue
		}
		out[code] = &treasury.AccountInfo{
			ID:                acc.ID,
			Code:              acc.Code,
			Name:              acc.Name,
			Type:              acc.Type,
			IsActive:          acc.IsActive,
			IsPostable:        acc.IsPostable,
			IsTreasuryAccount: acc.IsTreasuryAccount,
			IsControlAccount:  acc.IsControlAccount,
		}
	}
	return out, nil
}

type journalBackendPort interface {
	journal.JournalPostingPort
	ReverseJournal(ctx context.Context, id string, req journal.ReverseJournalRequest, actor string) (*journal.JournalResponse, error)
}

// AccountingJournalAdapter mengadaptasi journal.Service menjadi treasury.AccountingJournalPort.
type AccountingJournalAdapter struct {
	port journalBackendPort
}

var _ treasury.AccountingJournalPort = (*AccountingJournalAdapter)(nil)

// NewAccountingJournalAdapter membuat adapter posting & reversal jurnal SYSTEM_TREASURY.
func NewAccountingJournalAdapter(port journalBackendPort) *AccountingJournalAdapter {
	return &AccountingJournalAdapter{port: port}
}

// PostTreasuryJournal memposting jurnal otomatis bertipe SYSTEM_TREASURY (prefix TRS/).
// Sesuai PRD D11, bila reference_number kosong (mis. pembayaran CASH bertanggal mundur),
// adapter wajib mengisi fallback ReferenceNumber = PaymentNumber agar tidak ditolak ErrBackdateReferenceRequired.
func (a *AccountingJournalAdapter) PostTreasuryJournal(ctx context.Context, input treasury.TreasuryJournalInput) (*treasury.TreasuryJournalOutput, error) {
	if a.port == nil {
		return nil, errors.New("journal posting port belum diinisialisasi")
	}

	lines := make([]journal.SystemJournalLine, len(input.Lines))
	for i, l := range input.Lines {
		pos := journal.EntryPositionDebit
		if l.EntryPosition == treasury.JournalPositionCredit {
			pos = journal.EntryPositionCredit
		}
		lines[i] = journal.SystemJournalLine{
			AccountID:     l.AccountID,
			EntryPosition: pos,
			Amount:        l.Amount.Round(2),
			Memo:          l.Memo,
		}
	}

	var refPtr *string
	if input.ReferenceNumber != nil && strings.TrimSpace(*input.ReferenceNumber) != "" {
		trimmed := strings.TrimSpace(*input.ReferenceNumber)
		refPtr = &trimmed
	} else if trimmed := strings.TrimSpace(input.PaymentNumber); trimmed != "" {
		refPtr = &trimmed
	}

	var idempPtr *string
	if trimmed := strings.TrimSpace(input.IdempotencyKey); trimmed != "" {
		idempPtr = &trimmed
	}
	sourceMod := "TREASURY"
	sourceID := strings.TrimSpace(input.SourceID)

	entry, err := a.port.PostSystemJournal(ctx, journal.PostSystemJournalCommand{
		EntryDate:       input.EntryDate,
		EntryType:       journal.JournalTypeSystemTreasury,
		Description:     input.Description,
		ReferenceNumber: refPtr,
		IdempotencyKey:  idempPtr,
		SourceModule:    &sourceMod,
		SourceID:        &sourceID,
		Lines:           lines,
		Actor:           input.Actor,
	})
	if err != nil {
		return nil, translateAccountingError(err)
	}

	return &treasury.TreasuryJournalOutput{
		JournalEntryID: entry.ID,
		EntryNumber:    entry.EntryNumber,
	}, nil
}

// ReverseTreasuryJournal membalik jurnal SYSTEM_TREASURY pada reversalDate yang eksplisit.
func (a *AccountingJournalAdapter) ReverseTreasuryJournal(ctx context.Context, journalEntryID string, reversalDate time.Time, reason string, actor string) (*treasury.TreasuryJournalOutput, error) {
	if a.port == nil {
		return nil, errors.New("journal posting port belum diinisialisasi")
	}

	var revDateStr *string
	if !reversalDate.IsZero() {
		formatted := reversalDate.Format("2006-01-02")
		revDateStr = &formatted
	}

	res, err := a.port.ReverseJournal(ctx, strings.TrimSpace(journalEntryID), journal.ReverseJournalRequest{
		Reason:       strings.TrimSpace(reason),
		ReversalDate: revDateStr,
	}, actor)
	if err != nil {
		return nil, translateAccountingError(err)
	}

	return &treasury.TreasuryJournalOutput{
		JournalEntryID: res.ID,
		EntryNumber:    res.EntryNumber,
	}, nil
}

func translateAccountingError(err error) error {
	switch {
	case errors.Is(err, fiscalperiod.ErrPeriodLocked),
		errors.Is(err, fiscalperiod.ErrPeriodClosed),
		errors.Is(err, fiscalperiod.ErrPeriodNotFound):
		return fmt.Errorf("%w: %v", treasury.ErrFiscalPeriodNotOpen, err)
	case errors.Is(err, journal.ErrFutureDateNotAllowed):
		return fmt.Errorf("%w: %v", treasury.ErrFutureDateNotAllowed, err)
	case errors.Is(err, journal.ErrInvalidReversalDate):
		return fmt.Errorf("%w: %v", treasury.ErrInvalidReversalDate, err)
	case errors.Is(err, journal.ErrBackdateReferenceRequired):
		return fmt.Errorf("%w: %v", treasury.ErrReferenceNumberRequired, err)
	default:
		return err
	}
}
