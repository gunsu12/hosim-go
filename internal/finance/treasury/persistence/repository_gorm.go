package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/finance/treasury"
	"hosim-go/internal/sitecontext"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository mengimplementasikan APPaymentRepository dan PendingAllocationReader berbasis GORM PostgreSQL.
type Repository struct {
	db *gorm.DB
}

var (
	_ treasury.APPaymentRepository     = (*Repository)(nil)
	_ treasury.PendingAllocationReader = (*Repository)(nil)
)

// NewRepository membuat instance repository persistence treasury.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isIdempotencyUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return strings.Contains(strings.ToLower(pgErr.ConstraintName), "idempotency")
	}
	return false
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// Create menyimpan header ap_payments dan baris ap_payment_allocations.
func (r *Repository) Create(ctx context.Context, payment *treasury.APPayment) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	rec := toRecord(payment)
	rec.SiteID = siteID
	if err := r.conn(ctx).Create(&rec).Error; err != nil {
		if isUniqueViolation(err) {
			if isIdempotencyUniqueViolation(err) {
				return treasury.ErrDuplicateIdempotencyKey
			}
			return treasury.ErrConcurrentModification
		}
		return err
	}
	return nil
}

// FindByID memuat Payment Voucher beserta alokasinya.
func (r *Repository) FindByID(ctx context.Context, id string) (*treasury.APPayment, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rec APPaymentRecord
	err = r.conn(ctx).
		Preload("Allocations", func(db *gorm.DB) *gorm.DB {
			return db.Order("invoice_number ASC")
		}).
		First(&rec, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, treasury.ErrPaymentNotFound
		}
		return nil, err
	}
	dom := toDomain(&rec)
	return &dom, nil
}

// FindByIDForUpdate mengunci baris ap_payments dan alokasinya dengan SELECT ... FOR UPDATE.
func (r *Repository) FindByIDForUpdate(ctx context.Context, id string) (*treasury.APPayment, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	tx := r.conn(ctx)
	var rec APPaymentRecord
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&rec, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, treasury.ErrPaymentNotFound
		}
		return nil, err
	}
	var allocs []APPaymentAllocationRecord
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("ap_payment_id = ?", id).
		Order("purchase_invoice_id ASC").
		Find(&allocs).Error; err != nil {
		return nil, err
	}
	rec.Allocations = allocs
	dom := toDomain(&rec)
	return &dom, nil
}

// FindByIdempotencyKey mencari Payment Voucher aktif berdasarkan idempotency_key posting.
func (r *Repository) FindByIdempotencyKey(ctx context.Context, key string) (*treasury.APPayment, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rec APPaymentRecord
	err = r.conn(ctx).
		Preload("Allocations", func(db *gorm.DB) *gorm.DB {
			return db.Order("invoice_number ASC")
		}).
		Where("site_id = ? AND idempotency_key = ?", siteID, key).
		First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, treasury.ErrPaymentNotFound
		}
		return nil, err
	}
	dom := toDomain(&rec)
	return &dom, nil
}

// FindByVoidIdempotencyKey mencari Payment Voucher aktif berdasarkan void_idempotency_key pembatalan.
func (r *Repository) FindByVoidIdempotencyKey(ctx context.Context, key string) (*treasury.APPayment, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rec APPaymentRecord
	err = r.conn(ctx).
		Preload("Allocations", func(db *gorm.DB) *gorm.DB {
			return db.Order("invoice_number ASC")
		}).
		Where("site_id = ? AND void_idempotency_key = ?", siteID, key).
		First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, treasury.ErrPaymentNotFound
		}
		return nil, err
	}
	dom := toDomain(&rec)
	return &dom, nil
}

// UpdateDraft memperbarui header draf dan mengganti seluruh baris alokasi secara kondisional (status = DRAFT).
func (r *Repository) UpdateDraft(ctx context.Context, payment *treasury.APPayment) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	rec := toRecord(payment)

	res := tx.Model(&APPaymentRecord{}).
		Where("id = ? AND site_id = ? AND status = ?", rec.ID, siteID, string(treasury.PaymentStatusDraft)).
		Updates(map[string]any{
			"payment_date":             rec.PaymentDate,
			"payment_method":           rec.PaymentMethod,
			"treasury_coa_code":        rec.TreasuryCOACode,
			"reference_number":         rec.ReferenceNumber,
			"total_allocated_amount":   rec.TotalAllocatedAmount,
			"bank_fee_amount":          rec.BankFeeAmount,
			"bank_fee_coa_code":        rec.BankFeeCOACode,
			"early_discount_amount":    rec.EarlyDiscountAmount,
			"early_discount_coa_code":  rec.EarlyDiscountCOACode,
			"withholding_tax_amount":   rec.WithholdingTaxAmount,
			"withholding_tax_coa_code": rec.WithholdingTaxCOACode,
			"withholding_tax_type":     rec.WithholdingTaxType,
			"withholding_tax_ref":      rec.WithholdingTaxRef,
			"vendor_transfer_amount":   rec.VendorTransferAmount,
			"net_cash_amount":          rec.NetCashAmount,
			"notes":                    rec.Notes,
			"updated_at":               rec.UpdatedAt,
			"updated_by":               rec.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return treasury.ErrConcurrentModification
	}

	if err := tx.Where("ap_payment_id = ?", rec.ID).Delete(&APPaymentAllocationRecord{}).Error; err != nil {
		return err
	}
	if len(rec.Allocations) > 0 {
		if err := tx.Create(&rec.Allocations).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpdateStatus memperbarui status dan metadata transisi secara kondisional (WHERE id = ? AND status = expectedStatus).
func (r *Repository) UpdateStatus(ctx context.Context, payment *treasury.APPayment, expectedStatus treasury.PaymentStatus) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	rec := toRecord(payment)
	res := r.conn(ctx).
		Model(&APPaymentRecord{}).
		Where("id = ? AND site_id = ? AND status = ?", rec.ID, siteID, string(expectedStatus)).
		Updates(map[string]any{
			"status":           rec.Status,
			"submitted_at":     rec.SubmittedAt,
			"submitted_by":     rec.SubmittedBy,
			"approved_at":      rec.ApprovedAt,
			"approved_by":      rec.ApprovedBy,
			"rejected_at":      rec.RejectedAt,
			"rejected_by":      rec.RejectedBy,
			"rejection_reason": rec.RejectionReason,
			"cancelled_at":     rec.CancelledAt,
			"cancelled_by":     rec.CancelledBy,
			"cancel_reason":    rec.CancelReason,
			"updated_at":       rec.UpdatedAt,
			"updated_by":       rec.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return treasury.ErrConcurrentModification
	}
	return nil
}

// UpdatePosted menyimpan status POSTED, journal_entry_id, reference_number, dan settlement_id tiap alokasi.
func (r *Repository) UpdatePosted(ctx context.Context, payment *treasury.APPayment) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	rec := toRecord(payment)

	res := tx.Model(&APPaymentRecord{}).
		Where("id = ? AND site_id = ? AND status = ?", rec.ID, siteID, string(treasury.PaymentStatusApproved)).
		Updates(map[string]any{
			"status":           string(treasury.PaymentStatusPosted),
			"reference_number": rec.ReferenceNumber,
			"idempotency_key":  rec.IdempotencyKey,
			"journal_entry_id": rec.JournalEntryID,
			"posted_at":        rec.PostedAt,
			"posted_by":        rec.PostedBy,
			"updated_at":       rec.UpdatedAt,
			"updated_by":       rec.UpdatedBy,
		})
	if res.Error != nil {
		if isUniqueViolation(res.Error) {
			return treasury.ErrDuplicateIdempotencyKey
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return treasury.ErrConcurrentModification
	}

	for _, al := range rec.Allocations {
		if al.SettlementID == nil {
			continue
		}
		if err := tx.Model(&APPaymentAllocationRecord{}).
			Where("id = ? AND ap_payment_id = ?", al.ID, rec.ID).
			Update("settlement_id", al.SettlementID).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpdateVoided menyimpan status VOIDED, reversal_journal_entry_id, reversal_date, dan void_idempotency_key.
func (r *Repository) UpdateVoided(ctx context.Context, payment *treasury.APPayment) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	rec := toRecord(payment)
	res := r.conn(ctx).
		Model(&APPaymentRecord{}).
		Where("id = ? AND site_id = ? AND status = ?", rec.ID, siteID, string(treasury.PaymentStatusPosted)).
		Updates(map[string]any{
			"status":                    string(treasury.PaymentStatusVoided),
			"void_idempotency_key":      rec.VoidIdempotencyKey,
			"reversal_journal_entry_id": rec.ReversalJournalEntryID,
			"reversal_date":             rec.ReversalDate,
			"voided_at":                 rec.VoidedAt,
			"voided_by":                 rec.VoidedBy,
			"void_reason":               rec.VoidReason,
			"updated_at":                rec.UpdatedAt,
			"updated_by":                rec.UpdatedBy,
		})
	if res.Error != nil {
		if isUniqueViolation(res.Error) {
			return treasury.ErrDuplicateIdempotencyKey
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return treasury.ErrConcurrentModification
	}
	return nil
}

// SoftDeleteDraft menghapus baris alokasi draf secara eksplisit dan menandai soft delete header dalam transaksi.
func (r *Repository) SoftDeleteDraft(ctx context.Context, id string, reason *string, actor string, now time.Time) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&APPaymentRecord{}).
		Where("id = ? AND site_id = ? AND status = ?", id, siteID, string(treasury.PaymentStatusDraft)).
		Updates(map[string]any{
			"status":        string(treasury.PaymentStatusCancelled),
			"cancelled_at":  now,
			"cancelled_by":  actor,
			"cancel_reason": reason,
			"deleted_at":    gorm.DeletedAt{Time: now, Valid: true},
			"deleted_by":    actor,
			"updated_at":    now,
			"updated_by":    actor,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return treasury.ErrConcurrentModification
	}
	return tx.Where("ap_payment_id = ?", id).Delete(&APPaymentAllocationRecord{}).Error
}

// List mengembalikan daftar Payment Voucher terpaginasi dengan filter eksplisit.
func (r *Repository) List(ctx context.Context, filter treasury.ListPaymentsFilter) ([]treasury.APPayment, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normPage(filter.Page, filter.Limit)
	q := r.conn(ctx).Model(&APPaymentRecord{}).Where("site_id = ?", siteID)

	if supID := strings.TrimSpace(filter.SupplierID); supID != "" {
		q = q.Where("supplier_id = ?", supID)
	}
	if filter.Status != nil && filter.Status.IsValid() {
		q = q.Where("status = ?", string(*filter.Status))
	}
	if filter.PaymentMethod != nil && filter.PaymentMethod.IsValid() {
		q = q.Where("payment_method = ?", string(*filter.PaymentMethod))
	}
	if filter.StartDate != nil && !filter.StartDate.IsZero() {
		q = q.Where("payment_date >= ?", filter.StartDate.Format("2006-01-02"))
	}
	if filter.EndDate != nil && !filter.EndDate.IsZero() {
		q = q.Where("payment_date <= ?", filter.EndDate.Format("2006-01-02"))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		like := "%" + escapeLike(s) + "%"
		q = q.Where(`payment_number ILIKE ? ESCAPE '\' OR reference_number ILIKE ? ESCAPE '\'`, like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var recs []APPaymentRecord
	if err := q.Preload("Allocations", func(db *gorm.DB) *gorm.DB {
		return db.Order("invoice_number ASC")
	}).Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&recs).Error; err != nil {
		return nil, 0, err
	}

	out := make([]treasury.APPayment, len(recs))
	for i := range recs {
		out[i] = toDomain(&recs[i])
	}
	return out, total, nil
}

// SumPostedNetCashByMonth menjumlahkan net_cash_amount dari ap_payments berstatus POSTED pada bulan tertentu.
func (r *Repository) SumPostedNetCashByMonth(ctx context.Context, year int, month time.Month) (decimal.Decimal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return decimal.Zero, err
	}
	start := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	var sum decimal.Decimal
	err = r.conn(ctx).Raw(`
		SELECT COALESCE(SUM(net_cash_amount), 0)
		FROM ap_payments
		WHERE site_id = ?
		  AND deleted_at IS NULL
		  AND status = 'POSTED'
		  AND payment_date >= ?::date
		  AND payment_date < ?::date
	`, siteID, start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&sum).Error
	if err != nil {
		return decimal.Zero, err
	}
	return sum, nil
}

// GetPendingAllocatedAmounts menghitung total allocated_amount per faktur pada voucher aktif lain
// berstatus SUBMITTED atau APPROVED (PRD D5 Pending Allocation Guard).
func (r *Repository) GetPendingAllocatedAmounts(ctx context.Context, invoiceIDs []string, excludePaymentID string) (map[string]decimal.Decimal, error) {
	result := make(map[string]decimal.Decimal)
	if len(invoiceIDs) == 0 {
		return result, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}

	type pendingRow struct {
		PurchaseInvoiceID string
		PendingAmount     decimal.Decimal
	}
	q := r.conn(ctx).
		Table("ap_payment_allocations AS apa").
		Select("apa.purchase_invoice_id, COALESCE(SUM(apa.allocated_amount), 0) AS pending_amount").
		Joins("JOIN ap_payments ap ON ap.id = apa.ap_payment_id").
		Where("ap.site_id = ?", siteID).
		Where("ap.deleted_at IS NULL").
		Where("ap.status IN ?", []string{string(treasury.PaymentStatusSubmitted), string(treasury.PaymentStatusApproved)}).
		Where("apa.purchase_invoice_id IN ?", invoiceIDs)

	if excl := strings.TrimSpace(excludePaymentID); excl != "" {
		q = q.Where("ap.id <> ?", excl)
	}

	var rows []pendingRow
	if err := q.Group("apa.purchase_invoice_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("gagal menghitung pending allocation: %w", err)
	}
	for _, row := range rows {
		result[row.PurchaseInvoiceID] = row.PendingAmount
	}
	return result, nil
}

func normPage(page, limit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}
