package journal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/audit"
	"hosim-go/internal/config"
	"hosim-go/pkg/enums"
)

type mockRepository struct {
	entries         map[string]*JournalEntry
	counter         int
	saveDraftCalls  int
	createPostCalls int
}

func newMockRepository() *mockRepository {
	return &mockRepository{
		entries: make(map[string]*JournalEntry),
	}
}

func (m *mockRepository) SaveDraft(ctx context.Context, entry *JournalEntry) error {
	m.saveDraftCalls++
	m.entries[entry.ID] = entry
	return nil
}

func (m *mockRepository) UpdateDraft(ctx context.Context, entry *JournalEntry) error {
	m.entries[entry.ID] = entry
	return nil
}

func (m *mockRepository) DeleteDraft(ctx context.Context, id string, actor string) error {
	delete(m.entries, id)
	return nil
}

func (m *mockRepository) FindByID(ctx context.Context, id string) (*JournalEntry, error) {
	if e, ok := m.entries[id]; ok {
		cp := *e
		return &cp, nil
	}
	return nil, ErrJournalNotFound
}

func (m *mockRepository) FindByEntryNumber(ctx context.Context, entryNumber string) (*JournalEntry, error) {
	for _, e := range m.entries {
		if e.EntryNumber == entryNumber {
			return e, nil
		}
	}
	return nil, ErrJournalNotFound
}

func (m *mockRepository) FindByIdempotencyKey(ctx context.Context, key string) (*JournalEntry, error) {
	for _, e := range m.entries {
		if e.IdempotencyKey != nil && *e.IdempotencyKey == key {
			cp := *e
			return &cp, nil
		}
	}
	return nil, ErrJournalNotFound
}

func (m *mockRepository) FindBySourceRef(ctx context.Context, module, sourceID string) (*JournalEntry, error) {
	for _, e := range m.entries {
		if e.SourceModule != nil && e.SourceID != nil && *e.SourceModule == module && *e.SourceID == sourceID {
			cp := *e
			return &cp, nil
		}
	}
	return nil, ErrJournalNotFound
}

func (m *mockRepository) List(ctx context.Context, params ListJournalParams) ([]*JournalEntry, int64, error) {
	res := make([]*JournalEntry, 0, len(m.entries))
	for _, e := range m.entries {
		res = append(res, e)
	}
	return res, int64(len(res)), nil
}

func (m *mockRepository) PostEntry(ctx context.Context, entry *JournalEntry) error {
	if e, ok := m.entries[entry.ID]; !ok || e.Status != JournalStatusDraft {
		return ErrJournalNotDraft
	}
	m.entries[entry.ID] = entry
	return nil
}

func (m *mockRepository) CreatePostedEntry(ctx context.Context, entry *JournalEntry) error {
	m.createPostCalls++
	m.entries[entry.ID] = entry
	return nil
}

func (m *mockRepository) ReverseEntry(ctx context.Context, original *JournalEntry, reversal *JournalEntry) error {
	if orig, ok := m.entries[original.ID]; !ok || orig.Status != JournalStatusPosted {
		return ErrCannotReverseUnpostedJournal
	}
	m.entries[original.ID] = original
	m.entries[reversal.ID] = reversal
	return nil
}

func (m *mockRepository) GenerateNextEntryNumber(ctx context.Context, entryType JournalType, periodKey string) (string, error) {
	m.counter++
	cleanPeriod := strings.ReplaceAll(periodKey, "-", "")
	prefix := "JV"
	switch entryType {
	case JournalTypeOpening:
		prefix = "OPN"
	case JournalTypeClosing:
		prefix = "CLS"
	case JournalTypeReversal:
		prefix = "REV"
	case JournalTypeSystemBilling:
		prefix = "BIL"
	case JournalTypeSystemTreasury:
		prefix = "TRS"
	}
	return fmt.Sprintf("%s/%s/%05d", prefix, cleanPeriod, m.counter), nil
}

func (m *mockRepository) CheckTrialBalanceDiscrepancy(ctx context.Context) (decimal.Decimal, error) {
	return decimal.Zero, nil
}

type mockAccountVerifier struct {
	accounts map[string]*AccountSummary
}

func (m *mockAccountVerifier) ValidatePostableAccounts(ctx context.Context, accountIDs []string) (map[string]*AccountSummary, error) {
	res := make(map[string]*AccountSummary)
	for _, id := range accountIDs {
		if acc, ok := m.accounts[id]; ok {
			if !acc.IsActive || !acc.IsPostable {
				return nil, ErrAccountNotPostable
			}
			res[id] = acc
		} else {
			return nil, ErrAccountNotPostable
		}
	}
	return res, nil
}

type mockFiscalPeriodGuard struct {
	status fiscalperiod.PeriodStatus
}

func (m *mockFiscalPeriodGuard) ValidateDateForPosting(ctx context.Context, entryDate time.Time) (*fiscalperiod.ActivePeriodInfo, error) {
	if m.status == fiscalperiod.PeriodStatusLocked {
		return nil, fiscalperiod.ErrPeriodLocked
	}
	if m.status == fiscalperiod.PeriodStatusClosed {
		return nil, fiscalperiod.ErrPeriodClosed
	}
	pKey := entryDate.Format("2006-01")
	return &fiscalperiod.ActivePeriodInfo{
		PeriodID:  "fp-" + pKey,
		PeriodKey: pKey,
		Name:      "Periode " + pKey,
		Status:    m.status,
	}, nil
}

func TestService_CreateDraftAndPost(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()

	accVerifier := &mockAccountVerifier{
		accounts: map[string]*AccountSummary{
			"acc-cash": {ID: "acc-cash", Code: "1111", Name: "Kas Kasir", IsActive: true, IsPostable: true},
			"acc-rev":  {ID: "acc-rev", Code: "4110", Name: "Pendapatan Rawat Jalan", IsActive: true, IsPostable: true},
		},
	}
	periodGuard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}

	svc := NewService(repo, accVerifier, periodGuard)

	// 1. Buat draf jurnal
	today := time.Now().In(config.BusinessLocation("Asia/Jakarta")).Format("2006-01-02")
	refNum := "REF-202610-001"
	req := CreateJournalRequest{
		EntryDate:       today,
		EntryType:       JournalTypeGeneral,
		Description:     "Penerimaan kasir rawat jalan",
		ReferenceNumber: &refNum,
		Lines: []JournalLineInput{
			{
				AccountID:     "acc-cash",
				EntryPosition: EntryPositionDebit,
				Amount:        decimal.NewFromInt(300000),
			},
			{
				AccountID:     "acc-rev",
				EntryPosition: EntryPositionCredit,
				Amount:        decimal.NewFromInt(300000),
			},
		},
	}

	created, err := svc.CreateDraft(ctx, req, "user-kasir")
	if err != nil {
		t.Fatalf("unexpected error creating draft: %v", err)
	}

	if created.Status != JournalStatusDraft {
		t.Errorf("expected status DRAFT, got %s", created.Status)
	}
	if created.TotalDebit != 300000 || created.TotalCredit != 300000 {
		t.Errorf("expected totals 300000, got debit=%f, credit=%f", created.TotalDebit, created.TotalCredit)
	}

	// 2. Post jurnal
	posted, err := svc.PostJournal(ctx, created.ID, "user-supervisor")
	if err != nil {
		t.Fatalf("unexpected error posting journal: %v", err)
	}

	if posted.Status != JournalStatusPosted {
		t.Errorf("expected status POSTED, got %s", posted.Status)
	}
	if posted.PostedBy == nil || *posted.PostedBy != "user-supervisor" {
		t.Errorf("expected posted_by user-supervisor")
	}

	// 3. Reverse jurnal
	revReq := ReverseJournalRequest{
		Reason: "Kuitansi salah ketik",
	}
	reversed, err := svc.ReverseJournal(ctx, created.ID, revReq, "user-manager")
	if err != nil {
		t.Fatalf("unexpected error reversing journal: %v", err)
	}

	if reversed.Status != JournalStatusPosted {
		t.Errorf("expected reversal status POSTED, got %s", reversed.Status)
	}
	if reversed.EntryType != JournalTypeReversal {
		t.Errorf("expected reversal type REVERSAL, got %s", reversed.EntryType)
	}

	// Pastikan original status sekarang REVERSED
	orig, _ := svc.GetJournal(ctx, created.ID)
	if orig.Status != JournalStatusReversed {
		t.Errorf("expected original status REVERSED, got %s", orig.Status)
	}
}

func TestService_PostSystemJournal_Port(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()

	accVerifier := &mockAccountVerifier{
		accounts: map[string]*AccountSummary{
			"acc-piutang": {ID: "acc-piutang", Code: "1121", Name: "Piutang Pasien", IsActive: true, IsPostable: true},
			"acc-rev-rs":  {ID: "acc-rev-rs", Code: "4101", Name: "Pendapatan RS", IsActive: true, IsPostable: true},
			"acc-rev-dr":  {ID: "acc-rev-dr", Code: "2120", Name: "Hutang Jasa Dokter", IsActive: true, IsPostable: true},
		},
	}
	periodGuard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}

	svc := NewService(repo, accVerifier, periodGuard)

	refNum := "BILL-202610-0012"
	cmd := PostSystemJournalCommand{
		EntryDate:       time.Now().In(config.BusinessLocation("Asia/Jakarta")),
		EntryType:       JournalTypeSystemBilling,
		Description:     "Charge tindakan IGD pasien Tn. Budi",
		ReferenceNumber: &refNum,
		Lines: []SystemJournalLine{
			{
				AccountID:     "acc-piutang",
				EntryPosition: EntryPositionDebit,
				Amount:        decimal.NewFromInt(500000),
			},
			{
				AccountID:     "acc-rev-rs",
				EntryPosition: EntryPositionCredit,
				Amount:        decimal.NewFromInt(200000),
			},
			{
				AccountID:     "acc-rev-dr",
				EntryPosition: EntryPositionCredit,
				Amount:        decimal.NewFromInt(300000),
			},
		},
		Actor: "SYSTEM_BILLING",
	}

	postedEntry, err := svc.PostSystemJournal(ctx, cmd)
	if err != nil {
		t.Fatalf("unexpected error posting system journal: %v", err)
	}

	if postedEntry.Status != JournalStatusPosted {
		t.Errorf("expected status POSTED, got %s", postedEntry.Status)
	}
	if len(postedEntry.Lines) != 3 {
		t.Errorf("expected 3 lines, got %d", len(postedEntry.Lines))
	}
}

func TestService_BackdateValidation(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()

	accVerifier := &mockAccountVerifier{
		accounts: map[string]*AccountSummary{
			"acc-cash": {ID: "acc-cash", Code: "1111", Name: "Kas Kasir", IsActive: true, IsPostable: true},
			"acc-rev":  {ID: "acc-rev", Code: "4110", Name: "Pendapatan Rawat Jalan", IsActive: true, IsPostable: true},
		},
	}
	periodGuard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}
	svc := NewService(repo, accVerifier, periodGuard)

	pastDate := time.Now().In(config.BusinessLocation("Asia/Jakarta")).AddDate(0, 0, -3).Format("2006-01-02")

	// 1. Coba input backdate tanpa reference_number -> harus gagal
	reqWithoutRef := CreateJournalRequest{
		EntryDate:   pastDate,
		EntryType:   JournalTypeGeneral,
		Description: "Beli ATK 3 hari lalu tanpa nota",
		Lines: []JournalLineInput{
			{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(100000)},
			{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(100000)},
		},
	}
	_, err := svc.CreateDraft(ctx, reqWithoutRef, "user-tester")
	if !errors.Is(err, ErrBackdateReferenceRequired) {
		t.Fatalf("expected ErrBackdateReferenceRequired, got %v", err)
	}

	// 2. Input backdate dengan reference_number -> harus sukses
	ref := "NOTA-ATK-001"
	reqWithRef := reqWithoutRef
	reqWithRef.ReferenceNumber = &ref

	draft, err := svc.CreateDraft(ctx, reqWithRef, "user-tester")
	if err != nil {
		t.Fatalf("unexpected error creating backdate draft with reference: %v", err)
	}
	if draft.ReferenceNumber == nil || *draft.ReferenceNumber != ref {
		t.Errorf("expected reference number %s, got %v", ref, draft.ReferenceNumber)
	}

	// 3. Update draft mengubah ke tanggal backdate tetapi menghapus referensi -> harus ditolak
	emptyRef := "   "
	updateReq := UpdateJournalRequest{
		ReferenceNumber: &emptyRef,
	}
	_, err = svc.UpdateDraft(ctx, draft.ID, updateReq, "user-tester")
	if !errors.Is(err, ErrBackdateReferenceRequired) {
		t.Fatalf("expected ErrBackdateReferenceRequired on update without ref, got %v", err)
	}
}

func TestService_UpdateDraftFiscalPeriodChange(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()

	accVerifier := &mockAccountVerifier{
		accounts: map[string]*AccountSummary{
			"acc-cash": {ID: "acc-cash", Code: "1111", Name: "Kas Kasir", IsActive: true, IsPostable: true},
			"acc-rev":  {ID: "acc-rev", Code: "4110", Name: "Pendapatan Rawat Jalan", IsActive: true, IsPostable: true},
		},
	}
	periodGuard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}
	svc := NewService(repo, accVerifier, periodGuard)

	nowBiz := time.Now().In(config.BusinessLocation("Asia/Jakarta"))
	todayStr := nowBiz.Format("2006-01-02")
	todayPrefix := "JV/" + nowBiz.Format("200601") + "/"

	// Buat draf untuk hari ini
	req := CreateJournalRequest{
		EntryDate:   todayStr,
		EntryType:   JournalTypeGeneral,
		Description: "Draf jurnal periode berjalan",
		Lines: []JournalLineInput{
			{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(50000)},
			{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(50000)},
		},
	}
	draft, err := svc.CreateDraft(ctx, req, "user-tester")
	if err != nil {
		t.Fatalf("failed to create draft: %v", err)
	}
	if !strings.HasPrefix(draft.EntryNumber, todayPrefix) {
		t.Errorf("expected EntryNumber prefix %s, got %s", todayPrefix, draft.EntryNumber)
	}

	// Update draf di-backdate ke bulan sebelumnya
	prevMonth := time.Date(nowBiz.Year(), nowBiz.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 14)
	backdate := prevMonth.Format("2006-01-02")
	expectedPeriod := prevMonth.Format("2006-01")
	expectedPrefix := "JV/" + prevMonth.Format("200601") + "/"
	ref := "BA-REVISI"
	updateReq := UpdateJournalRequest{
		EntryDate:       &backdate,
		ReferenceNumber: &ref,
	}
	updated, err := svc.UpdateDraft(ctx, draft.ID, updateReq, "user-tester")
	if err != nil {
		t.Fatalf("failed to update draft: %v", err)
	}

	// Pastikan periode dan nomor voucher otomatis disesuaikan ke periode baru
	if updated.FiscalPeriod != expectedPeriod {
		t.Errorf("expected fiscal period %s, got %s", expectedPeriod, updated.FiscalPeriod)
	}
	if !strings.HasPrefix(updated.EntryNumber, expectedPrefix) {
		t.Errorf("expected regenerated EntryNumber prefix %s, got %s", expectedPrefix, updated.EntryNumber)
	}
}

func TestBulkPostJournals(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()
	accountVerifier := &mockAccountVerifier{
		accounts: map[string]*AccountSummary{
			"acc-cash": {ID: "acc-cash", Code: "1111", Name: "Kas Kasir", IsActive: true, IsPostable: true},
			"acc-rev":  {ID: "acc-rev", Code: "4110", Name: "Pendapatan Rawat Jalan", IsActive: true, IsPostable: true},
		},
	}
	fiscalGuard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}

	svc := NewService(repo, accountVerifier, fiscalGuard)
	todayStr := time.Now().In(config.BusinessLocation("Asia/Jakarta")).Format("2006-01-02")

	// Buat 2 draf jurnal
	req1 := CreateJournalRequest{
		EntryDate:   todayStr,
		EntryType:   JournalTypeGeneral,
		Description: "Draf 1",
		Lines: []JournalLineInput{
			{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(100000)},
			{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(100000)},
		},
	}
	draft1, err := svc.CreateDraft(ctx, req1, "user-tester")
	if err != nil {
		t.Fatalf("failed to create draft 1: %v", err)
	}

	req2 := CreateJournalRequest{
		EntryDate:   todayStr,
		EntryType:   JournalTypeGeneral,
		Description: "Draf 2",
		Lines: []JournalLineInput{
			{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(200000)},
			{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(200000)},
		},
	}
	draft2, err := svc.CreateDraft(ctx, req2, "user-tester")
	if err != nil {
		t.Fatalf("failed to create draft 2: %v", err)
	}

	// 1. Test empty IDs
	_, err = svc.BulkPostJournals(ctx, []string{}, "user-supervisor")
	if err == nil {
		t.Errorf("expected error when posting empty IDs, got nil")
	}

	// Test exceeding batch limit
	excessiveIDs := make([]string, MaxBulkPostBatchSize+1)
	for i := 0; i <= MaxBulkPostBatchSize; i++ {
		excessiveIDs[i] = fmt.Sprintf("id-%d", i)
	}
	_, err = svc.BulkPostJournals(ctx, excessiveIDs, "user-supervisor")
	if err == nil {
		t.Errorf("expected error when exceeding MaxBulkPostBatchSize, got nil")
	}

	// 2. Test bulk posting 2 valid + 1 invalid ID
	res, err := svc.BulkPostJournals(ctx, []string{draft1.ID, draft2.ID, "non-existent-id"}, "user-supervisor")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.TotalRequested != 3 {
		t.Errorf("expected TotalRequested 3, got %d", res.TotalRequested)
	}
	if res.SuccessCount != 2 {
		t.Errorf("expected SuccessCount 2, got %d", res.SuccessCount)
	}
	if res.FailedCount != 1 {
		t.Errorf("expected FailedCount 1, got %d", res.FailedCount)
	}
	if len(res.Errors) != 1 || res.Errors["non-existent-id"] == "" {
		t.Errorf("expected error for non-existent-id, got %v", res.Errors)
	}

	// Pastikan status di repo berubah menjadi POSTED
	j1, _ := repo.FindByID(ctx, draft1.ID)
	if j1.Status != JournalStatusPosted {
		t.Errorf("expected draft1 status POSTED, got %s", j1.Status)
	}
	j2, _ := repo.FindByID(ctx, draft2.ID)
	if j2.Status != JournalStatusPosted {
		t.Errorf("expected draft2 status POSTED, got %s", j2.Status)
	}
}

type mockJournalAuditWriter struct {
	entries []audit.AuditEntry
}

func (m *mockJournalAuditWriter) Write(ctx context.Context, entry audit.AuditEntry) error {
	m.entries = append(m.entries, entry)
	return nil
}

func TestService_HardeningControls(t *testing.T) {
	ctx := context.Background()
	today := time.Now().In(config.BusinessLocation("Asia/Jakarta"))
	todayStr := today.Format("2006-01-02")
	yesterdayStr := today.AddDate(0, 0, -1).Format("2006-01-02")
	tomorrowStr := today.AddDate(0, 0, 1).Format("2006-01-02")

	t.Run("precision, manual entry type, control account, future date, and maker-checker", func(t *testing.T) {
		repo := newMockRepository()
		auditW := &mockJournalAuditWriter{}
		accVerifier := &mockAccountVerifier{
			accounts: map[string]*AccountSummary{
				"acc-cash": {ID: "acc-cash", Code: "1111", Name: "Kas", IsActive: true, IsPostable: true},
				"acc-ctrl": {ID: "acc-ctrl", Code: "1121", Name: "Piutang Kontrol", IsActive: true, IsPostable: true, IsControlAccount: true},
				"acc-rev":  {ID: "acc-rev", Code: "4101", Name: "Pendapatan", IsActive: true, IsPostable: true},
			},
		}
		guard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}
		svc := NewService(repo, accVerifier, guard, WithMakerChecker(true), WithAuditWriter(auditW))

		// 1. Tolak > 2 angka desimal
		_, err := svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: todayStr, EntryType: JournalTypeGeneral, Description: "Test presisi",
			Lines: []JournalLineInput{
				{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.RequireFromString("100.004")},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.RequireFromString("100.004")},
			},
		}, "maker-1")
		if !errors.Is(err, ErrInvalidAmountPrecision) {
			t.Fatalf("expected ErrInvalidAmountPrecision, got %v", err)
		}

		// 2. Tolak EntryType sistem pada CreateDraft
		_, err = svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: todayStr, EntryType: JournalTypeSystemBilling, Description: "Test tipe sistem",
			Lines: []JournalLineInput{
				{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(1000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(1000)},
			},
		}, "maker-1")
		if !errors.Is(err, ErrManualEntryTypeNotAllowed) {
			t.Fatalf("expected ErrManualEntryTypeNotAllowed, got %v", err)
		}

		// 3. Tolak future date
		_, err = svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: tomorrowStr, EntryType: JournalTypeGeneral, Description: "Test masa depan",
			Lines: []JournalLineInput{
				{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(1000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(1000)},
			},
		}, "maker-1")
		if !errors.Is(err, ErrFutureDateNotAllowed) {
			t.Fatalf("expected ErrFutureDateNotAllowed, got %v", err)
		}

		// 4. Tolak control account pada jurnal manual
		_, err = svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: todayStr, EntryType: JournalTypeGeneral, Description: "Test kontrol",
			Lines: []JournalLineInput{
				{AccountID: "acc-ctrl", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(1000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(1000)},
			},
		}, "maker-1")
		if !errors.Is(err, ErrControlAccountManualPostingNotAllowed) {
			t.Fatalf("expected ErrControlAccountManualPostingNotAllowed, got %v", err)
		}

		// 5. Izinkan OPENING dan tegakkan Maker-Checker
		opening, err := svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: todayStr, EntryType: JournalTypeOpening, Description: "Saldo awal kas",
			Lines: []JournalLineInput{
				{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(500000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(500000)},
			},
		}, "maker-1")
		if err != nil {
			t.Fatalf("expected OPENING draft created, got %v", err)
		}
		if !strings.HasPrefix(opening.EntryNumber, "OPN/") {
			t.Errorf("expected OPN/ prefix, got %s", opening.EntryNumber)
		}

		if _, err := svc.PostJournal(ctx, opening.ID, "maker-1"); !errors.Is(err, ErrMakerCheckerViolation) {
			t.Fatalf("expected ErrMakerCheckerViolation for same actor, got %v", err)
		}
		if _, err := svc.PostJournal(ctx, opening.ID, "checker-2"); err != nil {
			t.Fatalf("expected checker-2 able to post, got %v", err)
		}
		if len(auditW.entries) < 2 {
			t.Errorf("expected audit entries for create & post, got %d", len(auditW.entries))
		}
	})

	t.Run("system journal idempotency and control account allowed", func(t *testing.T) {
		repo := newMockRepository()
		accVerifier := &mockAccountVerifier{
			accounts: map[string]*AccountSummary{
				"acc-ctrl": {ID: "acc-ctrl", Code: "1121", Name: "Piutang Kontrol", IsActive: true, IsPostable: true, IsControlAccount: true},
				"acc-rev":  {ID: "acc-rev", Code: "4101", Name: "Pendapatan", IsActive: true, IsPostable: true},
			},
		}
		guard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}
		svc := NewService(repo, accVerifier, guard)

		idemKey := "BILL-IDEM-001"
		ref := "INV-001"
		cmd := PostSystemJournalCommand{
			EntryDate:       today,
			EntryType:       JournalTypeSystemBilling,
			Description:     "Posting otomatis billing",
			ReferenceNumber: &ref,
			IdempotencyKey:  &idemKey,
			Lines: []SystemJournalLine{
				{AccountID: "acc-ctrl", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(250000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(250000)},
			},
			Actor: "SYSTEM_BILLING",
		}
		first, err := svc.PostSystemJournal(ctx, cmd)
		if err != nil {
			t.Fatalf("unexpected error first system post: %v", err)
		}
		second, err := svc.PostSystemJournal(ctx, cmd)
		if err != nil {
			t.Fatalf("unexpected error retry system post: %v", err)
		}
		if first.ID != second.ID || repo.createPostCalls != 1 {
			t.Errorf("expected idempotent return of same entry (%s vs %s), calls=%d", first.ID, second.ID, repo.createPostCalls)
		}
	})

	t.Run("reversal rules: custom date, date ordering, and no double reversal", func(t *testing.T) {
		repo := newMockRepository()
		accVerifier := &mockAccountVerifier{
			accounts: map[string]*AccountSummary{
				"acc-cash": {ID: "acc-cash", Code: "1111", Name: "Kas", IsActive: true, IsPostable: true},
				"acc-rev":  {ID: "acc-rev", Code: "4101", Name: "Pendapatan", IsActive: true, IsPostable: true},
			},
		}
		guard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}
		svc := NewService(repo, accVerifier, guard)

		ref := "REF-01"
		d, err := svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: todayStr, EntryType: JournalTypeGeneral, Description: "Transaksi hari ini", ReferenceNumber: &ref,
			Lines: []JournalLineInput{
				{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(10000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(10000)},
			},
		}, "maker-1")
		if err != nil {
			t.Fatalf("create draft failed: %v", err)
		}
		if _, err := svc.PostJournal(ctx, d.ID, "checker-2"); err != nil {
			t.Fatalf("post failed: %v", err)
		}

		// Reversal date sebelum entry date harus ditolak
		if _, err := svc.ReverseJournal(ctx, d.ID, ReverseJournalRequest{Reason: "Salah", ReversalDate: &yesterdayStr}, "mgr"); !errors.Is(err, ErrInvalidReversalDate) {
			t.Fatalf("expected ErrInvalidReversalDate, got %v", err)
		}

		// Reversal valid dengan tanggal sama
		rev, err := svc.ReverseJournal(ctx, d.ID, ReverseJournalRequest{Reason: "Koreksi", ReversalDate: &todayStr}, "mgr")
		if err != nil {
			t.Fatalf("reverse failed: %v", err)
		}
		if rev.EntryDate != todayStr {
			t.Errorf("expected reversal date %s, got %s", todayStr, rev.EntryDate)
		}

		// Tidak boleh me-reverse voucher REVERSAL
		if _, err := svc.ReverseJournal(ctx, rev.ID, ReverseJournalRequest{Reason: "Balik balik"}, "mgr"); !errors.Is(err, ErrCannotReverseReversalJournal) {
			t.Fatalf("expected ErrCannotReverseReversalJournal, got %v", err)
		}

		// UpdateDraft / DeleteDraft ditolak saat periode sudah CLOSED
		d2, _ := svc.CreateDraft(ctx, CreateJournalRequest{
			EntryDate: todayStr, EntryType: JournalTypeGeneral, Description: "Draft 2",
			Lines: []JournalLineInput{
				{AccountID: "acc-cash", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(10000)},
				{AccountID: "acc-rev", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(10000)},
			},
		}, "maker-1")
		guard.status = fiscalperiod.PeriodStatusClosed
		newDesc := "Ubah saat tutup"
		if _, err := svc.UpdateDraft(ctx, d2.ID, UpdateJournalRequest{Description: &newDesc}, "maker-1"); !errors.Is(err, fiscalperiod.ErrPeriodClosed) {
			t.Fatalf("expected ErrPeriodClosed on UpdateDraft, got %v", err)
		}
		if err := svc.DeleteDraft(ctx, d2.ID, "maker-1"); !errors.Is(err, fiscalperiod.ErrPeriodClosed) {
			t.Fatalf("expected ErrPeriodClosed on DeleteDraft, got %v", err)
		}
	})
}

type mockNominalReader struct {
	rows []NominalAccountBalance
}

func (m *mockNominalReader) GetNominalBalancesForYear(ctx context.Context, startDate, endDate time.Time) ([]NominalAccountBalance, error) {
	return m.rows, nil
}

type mockClosingAccountRepo struct {
	account.Repository
	reAcc *account.ChartOfAccount
}

func (m *mockClosingAccountRepo) FindRetainedEarningsAccount(ctx context.Context) (*account.ChartOfAccount, error) {
	if m.reAcc == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return m.reAcc, nil
}

func TestYearClosingAdapter_ProfitAndLoss(t *testing.T) {
	ctx := context.Background()
	reAcc := &account.ChartOfAccount{
		ID: "acc-3200", Code: "3200", Name: "Saldo Laba Ditahan",
		Type: enums.AccountTypeEquity, Position: enums.AccountPositionCredit, IsActive: true, IsPostable: true,
	}

	t.Run("net profit closes revenue and expense into retained earnings credit", func(t *testing.T) {
		jRepo := newMockRepository()
		auditW := &mockJournalAuditWriter{}
		reader := &mockNominalReader{
			rows: []NominalAccountBalance{
				{AccountID: "acc-4101", AccountCode: "4101", AccountName: "Pendapatan", AccountType: "REVENUE", TotalCredit: decimal.NewFromInt(5000000)},
				{AccountID: "acc-5100", AccountCode: "5100", AccountName: "Beban", AccountType: "EXPENSE", TotalDebit: decimal.NewFromInt(3000000)},
			},
		}
		adapter := NewYearClosingAdapterWithReader(reader, &mockClosingAccountRepo{reAcc: reAcc}, jRepo, auditW)
		res, err := adapter.ExecuteYearEndClosing(ctx, fiscalperiod.YearEndClosingRequest{
			Year:             2026,
			StartDate:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:          time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			ClosingPeriodID:  "fp-2026-13",
			ClosingPeriodKey: "2026-13",
			Actor:            "director",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.ClosingJournalID == nil || !res.NetIncome.Equal(decimal.NewFromInt(2000000)) {
			t.Fatalf("expected NetIncome 2000000 and journal ID, got %+v", res)
		}
		entry, _ := jRepo.FindByID(ctx, *res.ClosingJournalID)
		if entry.EntryType != JournalTypeClosing || !entry.TotalDebit.Equal(decimal.NewFromInt(5000000)) || !entry.TotalCredit.Equal(decimal.NewFromInt(5000000)) {
			t.Errorf("expected balanced CLOSING entry 5000000, got %+v", entry)
		}
	})

	t.Run("net loss closes revenue and expense into retained earnings debit", func(t *testing.T) {
		jRepo := newMockRepository()
		reader := &mockNominalReader{
			rows: []NominalAccountBalance{
				{AccountID: "acc-4101", AccountCode: "4101", AccountName: "Pendapatan", AccountType: "REVENUE", TotalCredit: decimal.NewFromInt(1000000)},
				{AccountID: "acc-5100", AccountCode: "5100", AccountName: "Beban", AccountType: "EXPENSE", TotalDebit: decimal.NewFromInt(1500000)},
			},
		}
		adapter := NewYearClosingAdapterWithReader(reader, &mockClosingAccountRepo{reAcc: reAcc}, jRepo, nil)
		res, err := adapter.ExecuteYearEndClosing(ctx, fiscalperiod.YearEndClosingRequest{
			Year:             2026,
			StartDate:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:          time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			ClosingPeriodID:  "fp-2026-13",
			ClosingPeriodKey: "2026-13",
			Actor:            "director",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.NetIncome.Equal(decimal.NewFromInt(-500000)) {
			t.Fatalf("expected NetIncome -500000, got %s", res.NetIncome)
		}
	})
}

func TestSystemTreasuryPrefixAndControlAccount2110(t *testing.T) {
	if got := entryNumberPrefix(JournalTypeSystemTreasury); got != "TRS" {
		t.Fatalf("expected prefix TRS for SYSTEM_TREASURY, got %q", got)
	}
	if !JournalTypeSystemTreasury.IsValid() {
		t.Fatalf("expected JournalTypeSystemTreasury to be valid")
	}
	if JournalTypeSystemTreasury.IsManualAllowed() {
		t.Fatalf("expected JournalTypeSystemTreasury NOT to be allowed for manual posting")
	}

	ctx := context.Background()
	repo := newMockRepository()
	accVerifier := &mockAccountVerifier{
		accounts: map[string]*AccountSummary{
			"acc-2110": {ID: "acc-2110", Code: "2110", Name: "Hutang Usaha / Pembelian Obat PBF", IsActive: true, IsPostable: true, IsControlAccount: true},
			"acc-1113": {ID: "acc-1113", Code: "1113", Name: "Bank Mandiri Operasional", IsActive: true, IsPostable: true, IsControlAccount: false},
		},
	}
	periodGuard := &mockFiscalPeriodGuard{status: fiscalperiod.PeriodStatusOpen}
	svc := NewService(repo, accVerifier, periodGuard)

	// 1. Manual CreateDraft with SYSTEM_TREASURY rejected
	today := time.Now().Format("2006-01-02")
	_, err := svc.CreateDraft(ctx, CreateJournalRequest{
		EntryDate:   today,
		EntryType:   JournalTypeSystemTreasury,
		Description: "Manual treasury attempt",
		Lines: []JournalLineInput{
			{AccountID: "acc-2110", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(1000)},
			{AccountID: "acc-1113", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(1000)},
		},
	}, "staff")
	if !errors.Is(err, ErrManualEntryTypeNotAllowed) {
		t.Fatalf("expected ErrManualEntryTypeNotAllowed, got %v", err)
	}

	// 2. Manual OPENING entry to control account 2110 rejected
	_, err = svc.CreateDraft(ctx, CreateJournalRequest{
		EntryDate:   today,
		EntryType:   JournalTypeOpening,
		Description: "Opening balance to 2110",
		Lines: []JournalLineInput{
			{AccountID: "acc-1113", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(1000)},
			{AccountID: "acc-2110", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(1000)},
		},
	}, "staff")
	if !errors.Is(err, ErrControlAccountManualPostingNotAllowed) {
		t.Fatalf("expected ErrControlAccountManualPostingNotAllowed for OPENING on 2110, got %v", err)
	}

	// 3. PostSystemJournal with SYSTEM_TREASURY succeeds and produces TRS/ prefix
	ref := "PV/202612/00001"
	key := "pv-jrn:test-1"
	entry, err := svc.PostSystemJournal(ctx, PostSystemJournalCommand{
		EntryDate:       time.Now(),
		EntryType:       JournalTypeSystemTreasury,
		Description:     "Pembayaran hutang PBF",
		ReferenceNumber: &ref,
		IdempotencyKey:  &key,
		Lines: []SystemJournalLine{
			{AccountID: "acc-2110", EntryPosition: EntryPositionDebit, Amount: decimal.NewFromInt(100000)},
			{AccountID: "acc-1113", EntryPosition: EntryPositionCredit, Amount: decimal.NewFromInt(100000)},
		},
		Actor: "treasury-user",
	})
	if err != nil {
		t.Fatalf("PostSystemJournal SYSTEM_TREASURY failed: %v", err)
	}
	if !strings.HasPrefix(entry.EntryNumber, "TRS/") {
		t.Fatalf("expected TRS/ entry number prefix, got %q", entry.EntryNumber)
	}
}
