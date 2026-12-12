package fiscalperiod

import (
	"context"
	"errors"
	"testing"
	"time"

	"hosim-go/internal/audit"

	"github.com/shopspring/decimal"
)

type mockRepository struct {
	years   map[int]*FiscalYear
	periods map[string]*FiscalPeriod
}

func newMockRepository() *mockRepository {
	return &mockRepository{
		years:   make(map[int]*FiscalYear),
		periods: make(map[string]*FiscalPeriod),
	}
}

func (m *mockRepository) CreateFiscalYearWithPeriods(ctx context.Context, year *FiscalYear, periods []*FiscalPeriod) error {
	m.years[year.Year] = year
	for _, p := range periods {
		m.periods[p.PeriodKey] = p
	}
	return nil
}

func (m *mockRepository) CreatePeriod(ctx context.Context, period *FiscalPeriod) error {
	m.periods[period.PeriodKey] = period
	if fy, ok := m.years[period.StartDate.Year()]; ok {
		fy.Periods = append(fy.Periods, period)
	}
	return nil
}

func (m *mockRepository) FindYearByID(ctx context.Context, id string) (*FiscalYear, error) {
	for _, y := range m.years {
		if y.ID == id {
			return y, nil
		}
	}
	return nil, ErrYearNotFound
}

func (m *mockRepository) FindYearByYear(ctx context.Context, year int) (*FiscalYear, error) {
	if y, ok := m.years[year]; ok {
		return y, nil
	}
	return nil, ErrYearNotFound
}

func (m *mockRepository) ListYears(ctx context.Context) ([]*FiscalYear, error) {
	res := make([]*FiscalYear, 0, len(m.years))
	for _, y := range m.years {
		res = append(res, y)
	}
	return res, nil
}

func (m *mockRepository) UpdateYear(ctx context.Context, year *FiscalYear) error {
	m.years[year.Year] = year
	return nil
}

func (m *mockRepository) FindPeriodByID(ctx context.Context, id string) (*FiscalPeriod, error) {
	for _, p := range m.periods {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, ErrPeriodNotFound
}

func (m *mockRepository) FindPeriodByKey(ctx context.Context, key string) (*FiscalPeriod, error) {
	if p, ok := m.periods[key]; ok {
		return p, nil
	}
	return nil, ErrPeriodNotFound
}

func (m *mockRepository) FindPeriodByDate(ctx context.Context, date time.Time) (*FiscalPeriod, error) {
	dateOnly := date.Format("2006-01-02")
	for _, p := range m.periods {
		if p.IsAdjustmentPeriod {
			continue
		}
		pStart := p.StartDate.Format("2006-01-02")
		pEnd := p.EndDate.Format("2006-01-02")
		if dateOnly >= pStart && dateOnly <= pEnd {
			return p, nil
		}
	}
	return nil, ErrPeriodNotFound
}

func (m *mockRepository) ListPeriodsByYearID(ctx context.Context, yearID string) ([]*FiscalPeriod, error) {
	res := make([]*FiscalPeriod, 0)
	for _, p := range m.periods {
		if p.FiscalYearID == yearID {
			res = append(res, p)
		}
	}
	return res, nil
}

func (m *mockRepository) ListPeriods(ctx context.Context, year *int, status *string) ([]*FiscalPeriod, error) {
	res := make([]*FiscalPeriod, 0)
	for _, p := range m.periods {
		if status != nil && string(p.Status) != *status {
			continue
		}
		res = append(res, p)
	}
	return res, nil
}

func (m *mockRepository) UpdatePeriod(ctx context.Context, period *FiscalPeriod) error {
	m.periods[period.PeriodKey] = period
	return nil
}

func TestService_CreateFiscalYear(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()
	svc := NewService(repo)

	// 1. Sukses buat tahun 2026
	req := CreateFiscalYearRequest{Year: 2026}
	resp, err := svc.CreateFiscalYear(ctx, req, "admin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Year != 2026 {
		t.Errorf("expected year 2026, got %d", resp.Year)
	}
	if len(resp.Periods) != 12 {
		t.Errorf("expected 12 periods, got %d", len(resp.Periods))
	}

	// 2. Duplikasi tahun harus gagal
	_, err = svc.CreateFiscalYear(ctx, req, "admin")
	if err != ErrYearAlreadyExists {
		t.Errorf("expected ErrYearAlreadyExists, got %v", err)
	}
}

func TestService_ValidateDateForPosting_Guard(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()
	svc := NewService(repo)

	// Buat tahun 2026
	_, _ = svc.CreateFiscalYear(ctx, CreateFiscalYearRequest{Year: 2026}, "admin")

	// 1. Tanggal di periode OPEN (misal 15 Oktober 2026) -> Harus lolos
	octDate := time.Date(2026, time.October, 15, 10, 0, 0, 0, time.UTC)
	info, err := svc.ValidateDateForPosting(ctx, octDate)
	if err != nil {
		t.Fatalf("expected valid date, got error: %v", err)
	}
	if info.PeriodKey != "2026-10" {
		t.Errorf("expected 2026-10, got %s", info.PeriodKey)
	}

	// 2. Kunci periode Oktober (LOCKED) -> Harus mengembalikan ErrPeriodLocked
	octPeriod, _ := repo.FindPeriodByKey(ctx, "2026-10")
	_, err = svc.LockFiscalPeriod(ctx, octPeriod.ID, nil, "manager")
	if err != nil {
		t.Fatalf("lock error: %v", err)
	}

	info, err = svc.ValidateDateForPosting(ctx, octDate)
	if err != ErrPeriodLocked {
		t.Errorf("expected ErrPeriodLocked, got %v", err)
	}
	if info == nil || info.Status != PeriodStatusLocked {
		t.Errorf("expected info status LOCKED")
	}

	// 3. Tutup periode Januari s/d Oktober secara berurutan -> Oktober menjadi CLOSED, lalu cek ErrPeriodClosed
	for m := 1; m <= 9; m++ {
		pKey := time.Date(2026, time.Month(m), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
		p, _ := repo.FindPeriodByKey(ctx, pKey)
		if _, err := svc.CloseFiscalPeriod(ctx, p.ID, nil, "director"); err != nil {
			t.Fatalf("close %s error: %v", pKey, err)
		}
	}
	_, err = svc.CloseFiscalPeriod(ctx, octPeriod.ID, nil, "director")
	if err != nil {
		t.Fatalf("close error: %v", err)
	}

	info, err = svc.ValidateDateForPosting(ctx, octDate)
	if err != ErrPeriodClosed {
		t.Errorf("expected ErrPeriodClosed, got %v", err)
	}

	// 4. Tanggal di tahun 2027 (belum dibuat kalendernya) -> Harus ErrPeriodNotFound
	year2027Date := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	_, err = svc.ValidateDateForPosting(ctx, year2027Date)
	if err != ErrPeriodNotFound {
		t.Errorf("expected ErrPeriodNotFound, got %v", err)
	}
}

type mockClosingGuard struct {
	periodDrafts int64
	yearDrafts   int64
	discrepancy  decimal.Decimal
}

func (m *mockClosingGuard) CountDraftEntriesInPeriod(ctx context.Context, periodID string) (int64, error) {
	return m.periodDrafts, nil
}
func (m *mockClosingGuard) CountDraftEntriesInYear(ctx context.Context, startDate, endDate time.Time) (int64, error) {
	return m.yearDrafts, nil
}
func (m *mockClosingGuard) CheckPeriodTrialBalanceDiscrepancy(ctx context.Context, periodID string) (decimal.Decimal, error) {
	return m.discrepancy, nil
}

type mockYearCloser struct {
	called bool
	req    YearEndClosingRequest
}

func (m *mockYearCloser) ExecuteYearEndClosing(ctx context.Context, req YearEndClosingRequest) (*YearEndClosingResult, error) {
	m.called = true
	m.req = req
	jID := "closing-journal-2026"
	return &YearEndClosingResult{
		ClosingJournalID:          &jID,
		RetainedEarningsAccountID: "acc-3200",
		NetIncome:                 decimal.NewFromInt(5000000),
	}, nil
}

type mockFPAuditWriter struct {
	entries []audit.AuditEntry
}

func (m *mockFPAuditWriter) Write(ctx context.Context, entry audit.AuditEntry) error {
	m.entries = append(m.entries, entry)
	return nil
}

func TestService_ClosePeriodPrerequisitesAndYearEndClosing(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()
	guard := &mockClosingGuard{}
	closer := &mockYearCloser{}
	auditW := &mockFPAuditWriter{}

	svc := NewService(
		repo,
		WithClosingGuard(guard),
		WithYearClosingExecutor(closer),
		WithAuditWriter(auditW),
	)

	fyResp, err := svc.CreateFiscalYear(ctx, CreateFiscalYearRequest{Year: 2026}, "admin")
	if err != nil {
		t.Fatalf("failed create year: %v", err)
	}

	// 1. Gagal tutup Februari jika Januari masih OPEN
	feb, _ := repo.FindPeriodByKey(ctx, "2026-02")
	if _, err := svc.CloseFiscalPeriod(ctx, feb.ID, nil, "director"); !errors.Is(err, ErrPreviousPeriodNotClosed) {
		t.Fatalf("expected ErrPreviousPeriodNotClosed, got %v", err)
	}

	// 2. Gagal tutup Januari jika masih ada DRAFT jurnal
	jan, _ := repo.FindPeriodByKey(ctx, "2026-01")
	guard.periodDrafts = 2
	if _, err := svc.CloseFiscalPeriod(ctx, jan.ID, nil, "director"); !errors.Is(err, ErrPeriodHasDraftJournals) {
		t.Fatalf("expected ErrPeriodHasDraftJournals, got %v", err)
	}
	guard.periodDrafts = 0

	// 3. Gagal tutup Januari jika neraca saldo periode tidak seimbang
	guard.discrepancy = decimal.NewFromInt(100)
	if _, err := svc.CloseFiscalPeriod(ctx, jan.ID, nil, "director"); !errors.Is(err, ErrPeriodUnbalanced) {
		t.Fatalf("expected ErrPeriodUnbalanced, got %v", err)
	}
	guard.discrepancy = decimal.Zero

	// 4. Tutup seluruh 12 periode secara berurutan
	for m := 1; m <= 12; m++ {
		pKey := fyResp.Periods[m-1].PeriodKey
		p, _ := repo.FindPeriodByKey(ctx, pKey)
		if _, err := svc.CloseFiscalPeriod(ctx, p.ID, nil, "director"); err != nil {
			t.Fatalf("failed to close %s: %v", pKey, err)
		}
	}

	// 5. Tutup tahun buku -> membuat & menutup Periode 13, mengeksekusi YearClosingExecutor, menyimpan ClosingJournalID
	closedFY, err := svc.CloseFiscalYear(ctx, fyResp.ID, nil, "director")
	if err != nil {
		t.Fatalf("failed to close fiscal year: %v", err)
	}
	if !closer.called || closer.req.ClosingPeriodKey != "2026-13" {
		t.Errorf("expected YearClosingExecutor called with period 2026-13, got called=%v key=%s", closer.called, closer.req.ClosingPeriodKey)
	}
	if !closedFY.IsClosed || closedFY.ClosingJournalID == nil || *closedFY.ClosingJournalID != "closing-journal-2026" {
		t.Errorf("expected closed year with closing_journal_id, got %+v", closedFY)
	}
	p13, err := repo.FindPeriodByKey(ctx, "2026-13")
	if err != nil || p13.Status != PeriodStatusClosed || !p13.IsAdjustmentPeriod {
		t.Errorf("expected adjustment period 2026-13 CLOSED, got %+v err=%v", p13, err)
	}
	if len(auditW.entries) == 0 {
		t.Errorf("expected audit entries recorded for fiscal year/period actions")
	}
}
