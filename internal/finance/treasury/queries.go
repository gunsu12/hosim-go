package treasury

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// OpenPayableItem adalah read model faktur hutang terbuka beserta reservasi voucher aktif.
type OpenPayableItem struct {
	InvoiceID              string
	InvoiceNumber          string
	SupplierID             string
	SupplierCode           string
	SupplierName           string
	PayableCOACode         string
	InvoiceDate            time.Time
	DueDate                time.Time
	TotalAmount            decimal.Decimal
	CreditNoteAmount       decimal.Decimal
	PaidAmount             decimal.Decimal
	RemainingAmount        decimal.Decimal
	PendingAllocatedAmount decimal.Decimal
	AvailableToAllocate    decimal.Decimal
	PaymentStatus          string
}

// PayableSummaryResult adalah ringkasan KPI hutang terbuka & total pembayaran bulan berjalan.
type PayableSummaryResult struct {
	AsOfDate           time.Time
	TotalOpenPayable   decimal.Decimal
	DueToday           decimal.Decimal
	DueThisWeek        decimal.Decimal
	TotalOverdue       decimal.Decimal
	OpenInvoiceCount   int64
	TotalPaidThisMonth decimal.Decimal
}

// QueryService menangani query read-only terpaginasi/teragregasi untuk Treasury & AP Aging.
type QueryService struct {
	repo          APPaymentRepository
	pendingReader PendingAllocationReader
	suppliers     SupplierReader
	payables      PayableInvoiceReader
	accounts      AccountVerifier
	cfg           UseCaseConfig
}

// NewQueryService membuat instance QueryService treasury.
func NewQueryService(
	repo APPaymentRepository,
	pendingReader PendingAllocationReader,
	suppliers SupplierReader,
	payables PayableInvoiceReader,
	accounts AccountVerifier,
	opts ...Option,
) *QueryService {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &QueryService{
		repo:          repo,
		pendingReader: pendingReader,
		suppliers:     suppliers,
		payables:      payables,
		accounts:      accounts,
		cfg:           cfg,
	}
}

// ListOpenPayables mengambil daftar faktur POSTED belum lunas beserta pending_allocated_amount dan available_to_allocate.
func (q *QueryService) ListOpenPayables(ctx context.Context, filter PayableListFilter) ([]OpenPayableItem, int64, error) {
	rows, total, err := q.payables.ListUnpaidPayables(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return []OpenPayableItem{}, total, nil
	}

	invIDs := make([]string, len(rows))
	for i, r := range rows {
		invIDs[i] = r.InvoiceID
	}

	pendingMap := make(map[string]decimal.Decimal)
	if q.pendingReader != nil {
		pendingMap, err = q.pendingReader.GetPendingAllocatedAmounts(ctx, invIDs, "")
		if err != nil {
			return nil, 0, err
		}
	}

	out := make([]OpenPayableItem, len(rows))
	for i, r := range rows {
		pending := pendingMap[r.InvoiceID].Round(2)
		avail := r.RemainingAmount.Sub(pending).Round(2)
		if avail.IsNegative() {
			avail = decimal.Zero
		}
		out[i] = OpenPayableItem{
			InvoiceID:              r.InvoiceID,
			InvoiceNumber:          r.InvoiceNumber,
			SupplierID:             r.SupplierID,
			SupplierCode:           r.SupplierCode,
			SupplierName:           r.SupplierName,
			PayableCOACode:         r.PayableCOACode,
			InvoiceDate:            r.InvoiceDate,
			DueDate:                r.DueDate,
			TotalAmount:            r.TotalAmount,
			CreditNoteAmount:       r.CreditNoteAmount,
			PaidAmount:             r.PaidAmount,
			RemainingAmount:        r.RemainingAmount,
			PendingAllocatedAmount: pending,
			AvailableToAllocate:    avail,
			PaymentStatus:          r.PaymentStatus,
		}
	}
	return out, total, nil
}

// GetPayableAging mengembalikan rekap umur hutang per pemasok berdasarkan as_of_date.
func (q *QueryService) GetPayableAging(ctx context.Context, asOfDate *time.Time, supplierID *string) ([]PayableAgingRow, time.Time, error) {
	target := businessToday(q.cfg)
	if asOfDate != nil && !asOfDate.IsZero() {
		target = normalizeDate(*asOfDate)
	}
	rows, err := q.payables.GetPayableAging(ctx, target, supplierID)
	if err != nil {
		return nil, target, err
	}
	return rows, target, nil
}

// GetPayableSummary menggabungkan KPI hutang terbuka dari procurement dan total pembayaran POSTED bulan berjalan.
func (q *QueryService) GetPayableSummary(ctx context.Context, asOfDate *time.Time) (*PayableSummaryResult, error) {
	target := businessToday(q.cfg)
	if asOfDate != nil && !asOfDate.IsZero() {
		target = normalizeDate(*asOfDate)
	}
	kpi, err := q.payables.GetPayableSummaryKPI(ctx, target)
	if err != nil {
		return nil, err
	}
	paidThisMonth, err := q.repo.SumPostedNetCashByMonth(ctx, target.Year(), target.Month())
	if err != nil {
		return nil, err
	}
	return &PayableSummaryResult{
		AsOfDate:           target,
		TotalOpenPayable:   kpi.TotalOpenPayable.Round(2),
		DueToday:           kpi.DueToday.Round(2),
		DueThisWeek:        kpi.DueThisWeek.Round(2),
		TotalOverdue:       kpi.TotalOverdue.Round(2),
		OpenInvoiceCount:   kpi.OpenInvoiceCount,
		TotalPaidThisMonth: paidThisMonth.Round(2),
	}, nil
}

// ListAPPayments mengembalikan daftar Payment Voucher terpaginasi dengan pengayaan batch nama supplier & akun kas/bank.
func (q *QueryService) ListAPPayments(ctx context.Context, filter ListPaymentsFilter) ([]APPaymentResult, int64, error) {
	rows, total, err := q.repo.List(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return []APPaymentResult{}, total, nil
	}

	supIDs := make([]string, 0, len(rows))
	coaCodes := make([]string, 0, len(rows))
	for i := range rows {
		if rows[i].SupplierID != "" {
			supIDs = append(supIDs, rows[i].SupplierID)
		}
		if rows[i].TreasuryCOACode != "" {
			coaCodes = append(coaCodes, rows[i].TreasuryCOACode)
		}
	}

	supCache := make(map[string]*SupplierInfo)
	if q.suppliers != nil && len(supIDs) > 0 {
		fetched, sErr := q.suppliers.GetSuppliersByIDs(ctx, supIDs)
		if sErr != nil {
			if !errors.Is(sErr, ErrSupplierNotFound) {
				slog.WarnContext(ctx, "gagal memperkaya metadata pemasok untuk daftar payment voucher", "error", sErr)
			}
		} else {
			supCache = fetched
		}
	}

	coaCache := make(map[string]string)
	if q.accounts != nil && len(coaCodes) > 0 {
		fetched, aErr := q.accounts.ResolvePostableAccountsByCodes(ctx, coaCodes)
		if aErr != nil {
			if !errors.Is(aErr, ErrAccountNotFound) {
				slog.WarnContext(ctx, "gagal memperkaya metadata akun kas/bank untuk daftar payment voucher", "error", aErr)
			}
		} else {
			for code, acc := range fetched {
				if acc != nil {
					coaCache[code] = acc.Name
				}
			}
		}
	}

	out := make([]APPaymentResult, len(rows))
	for i := range rows {
		res := toResult(&rows[i])
		if sup := supCache[res.SupplierID]; sup != nil {
			res.SupplierCode = sup.Code
			res.SupplierName = sup.Name
		}
		res.TreasuryCOAName = coaCache[res.TreasuryCOACode]
		out[i] = res
	}
	return out, total, nil
}

// GetAPPayment mengembalikan detail lengkap satu Payment Voucher.
func (q *QueryService) GetAPPayment(ctx context.Context, id string) (*APPaymentResult, error) {
	p, err := q.repo.FindByID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	res := toResult(p)
	q.enrichMetadata(ctx, &res, make(map[string]*SupplierInfo), make(map[string]string))
	return &res, nil
}

func (q *QueryService) enrichMetadata(ctx context.Context, res *APPaymentResult, supCache map[string]*SupplierInfo, coaCache map[string]string) {
	if q.suppliers != nil && res.SupplierID != "" {
		sup, ok := supCache[res.SupplierID]
		if !ok {
			fetched, err := q.suppliers.GetSupplierInfo(ctx, res.SupplierID)
			if err != nil {
				if !errors.Is(err, ErrSupplierNotFound) {
					slog.WarnContext(ctx, "gagal memperkaya metadata pemasok", "supplier_id", res.SupplierID, "error", err)
				}
			} else {
				sup = fetched
				supCache[res.SupplierID] = fetched
			}
		}
		if sup != nil {
			res.SupplierCode = sup.Code
			res.SupplierName = sup.Name
		}
	}
	if q.accounts != nil && res.TreasuryCOACode != "" {
		name, ok := coaCache[res.TreasuryCOACode]
		if !ok {
			acc, err := q.accounts.ResolvePostableAccountByCode(ctx, res.TreasuryCOACode)
			if err != nil {
				if !errors.Is(err, ErrAccountNotFound) {
					slog.WarnContext(ctx, "gagal memperkaya metadata akun kas/bank", "coa_code", res.TreasuryCOACode, "error", err)
				}
			} else {
				name = acc.Name
				coaCache[res.TreasuryCOACode] = name
			}
		}
		res.TreasuryCOAName = name
	}
}
