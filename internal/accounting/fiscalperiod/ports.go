package fiscalperiod

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// ActivePeriodInfo membawa informasi periode aktif hasil resolusi tanggal.
type ActivePeriodInfo struct {
	PeriodID  string       `json:"period_id"`
	PeriodKey string       `json:"period_key"`
	Name      string       `json:"name"`
	Status    PeriodStatus `json:"status"`
}

// FiscalPeriodGuard adalah port read-only yang diekspos ke modul lain (khususnya journal)
// untuk memvalidasi tanggal transaksi apakah diizinkan untuk posting.
type FiscalPeriodGuard interface {
	// ValidateDateForPosting memeriksa apakah entryDate berada pada periode berstatus OPEN.
	// Jika periode LOCKED atau CLOSED, atau belum terdaftar, mengembalikan error yang sesuai.
	ValidateDateForPosting(ctx context.Context, entryDate time.Time) (*ActivePeriodInfo, error)
}

// PeriodClosingGuard adalah outbound port untuk memastikan prasyarat penutupan periode dan tahun buku terpenuhi.
type PeriodClosingGuard interface {
	CountDraftEntriesInPeriod(ctx context.Context, periodID string) (int64, error)
	CountDraftEntriesInYear(ctx context.Context, startDate, endDate time.Time) (int64, error)
	CheckPeriodTrialBalanceDiscrepancy(ctx context.Context, periodID string) (decimal.Decimal, error)
}

// YearEndClosingRequest membawa parameter pembentukan jurnal penutup akhir tahun.
type YearEndClosingRequest struct {
	Year                      int
	StartDate                 time.Time
	EndDate                   time.Time
	ClosingPeriodID           string
	ClosingPeriodKey          string
	RetainedEarningsAccountID *string
	Actor                     string
}

// YearEndClosingResult memuat hasil eksekusi jurnal penutup akhir tahun.
type YearEndClosingResult struct {
	ClosingJournalID          *string
	RetainedEarningsAccountID string
	NetIncome                 decimal.Decimal
}

// YearClosingExecutor adalah outbound port untuk mengeksekusi jurnal penutup (CLOSING) akun nominal ke Laba Ditahan.
type YearClosingExecutor interface {
	ExecuteYearEndClosing(ctx context.Context, req YearEndClosingRequest) (*YearEndClosingResult, error)
}

// Repository adalah abstraksi penyimpanan data tahun dan periode fiskal.
type Repository interface {
	CreateFiscalYearWithPeriods(ctx context.Context, year *FiscalYear, periods []*FiscalPeriod) error
	CreatePeriod(ctx context.Context, period *FiscalPeriod) error
	FindYearByID(ctx context.Context, id string) (*FiscalYear, error)
	FindYearByYear(ctx context.Context, year int) (*FiscalYear, error)
	ListYears(ctx context.Context) ([]*FiscalYear, error)
	UpdateYear(ctx context.Context, year *FiscalYear) error

	FindPeriodByID(ctx context.Context, id string) (*FiscalPeriod, error)
	FindPeriodByKey(ctx context.Context, key string) (*FiscalPeriod, error)
	FindPeriodByDate(ctx context.Context, date time.Time) (*FiscalPeriod, error)
	ListPeriodsByYearID(ctx context.Context, yearID string) ([]*FiscalPeriod, error)
	ListPeriods(ctx context.Context, year *int, status *string) ([]*FiscalPeriod, error)
	UpdatePeriod(ctx context.Context, period *FiscalPeriod) error
}
