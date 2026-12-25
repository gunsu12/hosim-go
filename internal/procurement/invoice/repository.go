package invoice

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/procurement"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port persistence untuk Purchase Invoice dan settlement pelunasan hutang.
type Repository interface {
	NextNumber(ctx context.Context, date time.Time) (string, error)
	Create(ctx context.Context, inv *PurchaseInvoice) error
	FindByID(ctx context.Context, id string) (*PurchaseInvoice, error)
	FindByIDs(ctx context.Context, ids []string) ([]PurchaseInvoice, error)
	FindByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoice, error)
	LockByIDsForUpdate(ctx context.Context, ids []string) error
	FindByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoice, error)
	ExistsVendorInvoiceNumber(ctx context.Context, supplierID, vendorInvoiceNo string) (bool, error)
	List(ctx context.Context, params ListParams) ([]PurchaseInvoice, int64, error)
	ListUnpaid(ctx context.Context, filter procurement.PayableListFilter) ([]PurchaseInvoice, int64, error)
	UpdateMatch(ctx context.Context, inv *PurchaseInvoice) error
	UpdatePosted(ctx context.Context, inv *PurchaseInvoice) error
	UpdateVoided(ctx context.Context, inv *PurchaseInvoice) error
	UpdatePayment(ctx context.Context, inv *PurchaseInvoice) error

	FindSettlementByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoiceSettlement, error)
	FindSettlementByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoiceSettlement, error)
	FindSettlementByReversalIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoiceSettlement, error)
	CreateSettlement(ctx context.Context, s *PurchaseInvoiceSettlement) error
	MarkSettlementReversed(ctx context.Context, s *PurchaseInvoiceSettlement) error

	GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]procurement.PayableAgingRow, error)
	GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*procurement.PayableKPI, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository invoice berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) NextNumber(ctx context.Context, date time.Time) (string, error) {
	return procurement.NextDocumentNumber(ctx, r.db, "PINV", date)
}

func (r *gormRepository) Create(ctx context.Context, inv *PurchaseInvoice) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	inv.SiteID = siteID
	return r.conn(ctx).Create(inv).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*PurchaseInvoice, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var inv PurchaseInvoice
	err = r.conn(ctx).Preload("Items").Preload("CreditAllocations").First(&inv, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (r *gormRepository) FindByIDs(ctx context.Context, ids []string) ([]PurchaseInvoice, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rows []PurchaseInvoice
	if err := r.conn(ctx).Where("site_id = ? AND id IN ?", siteID, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *gormRepository) LockByIDsForUpdate(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	var lockedIDs []string
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("site_id = ? AND id IN ?", siteID, ids).
		Order("id ASC").
		Pluck("id", &lockedIDs).Error
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoice, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var inv PurchaseInvoice
	err = r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inv, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	var items []PurchaseInvoiceItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("purchase_invoice_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	var credits []PurchaseInvoiceCreditAllocation
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("purchase_invoice_id = ?", id).Find(&credits).Error; err != nil {
		return nil, err
	}
	inv.Items = items
	inv.CreditAllocations = credits
	return &inv, nil
}

func (r *gormRepository) FindByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoice, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var inv PurchaseInvoice
	err = r.conn(ctx).Preload("Items").Preload("CreditAllocations").Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&inv).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (r *gormRepository) ExistsVendorInvoiceNumber(ctx context.Context, supplierID, vendorInvoiceNo string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("site_id = ? AND supplier_id = ? AND vendor_invoice_number = ? AND status <> ?", siteID, supplierID, vendorInvoiceNo, InvoiceStatusVoided).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]PurchaseInvoice, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normPage(params.Page, params.Limit)
	q := r.conn(ctx).Model(&PurchaseInvoice{}).Where("site_id = ?", siteID)
	if s := strings.TrimSpace(params.Search); s != "" {
		like := escapeLike(s)
		q = q.Where(`invoice_number ILIKE ? ESCAPE '\' OR vendor_invoice_number ILIKE ? ESCAPE '\'`, like, like)
	}
	if params.SupplierID != "" {
		q = q.Where("supplier_id = ?", params.SupplierID)
	}
	if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}
	if params.PaymentStatus != nil && *params.PaymentStatus != "" {
		q = q.Where("payment_status = ?", *params.PaymentStatus)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []PurchaseInvoice
	if err := q.Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) ListUnpaid(ctx context.Context, filter procurement.PayableListFilter) ([]PurchaseInvoice, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normPage(filter.Page, filter.Limit)
	q := r.conn(ctx).Model(&PurchaseInvoice{}).
		Where("site_id = ? AND status = ? AND payment_status IN ?", siteID, InvoiceStatusPosted, []procurement.PayablePaymentStatus{
			procurement.PayablePaymentStatusUnpaid,
			procurement.PayablePaymentStatusPartiallyPaid,
		})
	if filter.SupplierID != nil && strings.TrimSpace(*filter.SupplierID) != "" {
		q = q.Where("supplier_id = ?", strings.TrimSpace(*filter.SupplierID))
	}
	if filter.DueBefore != nil {
		q = q.Where("due_date <= ?", filter.DueBefore.Format("2006-01-02"))
	}
	if filter.OnlyOverdue {
		q = q.Where("due_date < CURRENT_DATE")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []PurchaseInvoice
	if err := q.Order("due_date ASC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateMatch(ctx context.Context, inv *PurchaseInvoice) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&PurchaseInvoice{}).
		Where("id = ? AND site_id = ? AND status = ?", inv.ID, siteID, InvoiceStatusDraft).
		Select("status", "matched_at", "matched_by", "updated_at", "updated_by").
		Updates(inv)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrInvoiceInvalidTransition
	}
	for i := range inv.Items {
		it := &inv.Items[i]
		if err := tx.Model(&PurchaseInvoiceItem{}).
			Where("id = ? AND purchase_invoice_id = ?", it.ID, inv.ID).
			Select("grn_matched_amount", "variance_amount").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdatePosted(ctx context.Context, inv *PurchaseInvoice) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("id = ? AND site_id = ?", inv.ID, siteID).
		Select("status", "payment_status", "idempotency_key", "journal_entry_id", "posted_at", "posted_by", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) UpdateVoided(ctx context.Context, inv *PurchaseInvoice) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("id = ? AND site_id = ?", inv.ID, siteID).
		Select("status", "payment_status", "voided_at", "voided_by", "void_reason", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) UpdatePayment(ctx context.Context, inv *PurchaseInvoice) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("id = ? AND site_id = ?", inv.ID, siteID).
		Select("paid_amount", "payment_status", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) FindSettlementByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoiceSettlement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var s PurchaseInvoiceSettlement
	err = r.conn(ctx).Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindSettlementByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoiceSettlement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var s PurchaseInvoiceSettlement
	err = r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, procurement.ErrPayableSettlementNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindSettlementByReversalIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoiceSettlement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var s PurchaseInvoiceSettlement
	err = r.conn(ctx).Where("site_id = ? AND reversal_idempotency_key = ?", siteID, key).First(&s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) CreateSettlement(ctx context.Context, s *PurchaseInvoiceSettlement) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	s.SiteID = siteID
	return r.conn(ctx).Create(s).Error
}

func (r *gormRepository) MarkSettlementReversed(ctx context.Context, s *PurchaseInvoiceSettlement) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	res := r.conn(ctx).
		Model(&PurchaseInvoiceSettlement{}).
		Where("id = ? AND site_id = ? AND is_reversed = ?", s.ID, siteID, false).
		Updates(map[string]any{
			"is_reversed":              true,
			"reversal_date":            s.ReversalDate,
			"reversed_at":              s.ReversedAt,
			"reversed_by":              s.ReversedBy,
			"reversal_reason":          s.ReversalReason,
			"reversal_idempotency_key": s.ReversalIdempotencyKey,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return procurement.ErrPayableSettlementAlreadyReversed
	}
	return nil
}

func (r *gormRepository) GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]procurement.PayableAgingRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	asOf := asOfDate.Format("2006-01-02")
	var args []any
	args = append(args, asOf, asOf, siteID, asOf)

	supplierFilter := ""
	if supplierID != nil && strings.TrimSpace(*supplierID) != "" {
		supplierFilter = "AND pi.supplier_id = ?"
		args = append(args, strings.TrimSpace(*supplierID))
	}

	// Parameter posisi untuk DATEDIFF/CASE:
	// ?1 = asOf (settled payment_date <= asOf)
	// ?2 = asOf (reversal_date > asOf)
	// ?3 = siteID
	// ?4 = asOf (invoice_date <= asOf)
	// ?5 (opsional) = supplierID
	// ?6.. = asOf pada perhitungan bucket umur hutang
	query := `
		WITH open_inv AS (
			SELECT
				pi.id,
				pi.supplier_id,
				s.code AS supplier_code,
				s.name AS supplier_name,
				pi.due_date,
				(pi.total_amount - pi.credit_note_amount - COALESCE(SUM(
					CASE
						WHEN st.id IS NOT NULL
						 AND st.payment_date <= ?::date
						 AND (st.is_reversed = FALSE OR (st.reversal_date IS NOT NULL AND st.reversal_date > ?::date))
						THEN st.amount
						ELSE 0
					END
				), 0)) AS open_amount
			FROM purchase_invoices pi
			JOIN suppliers s ON s.id = pi.supplier_id AND s.site_id = pi.site_id
			LEFT JOIN purchase_invoice_settlements st ON st.purchase_invoice_id = pi.id AND st.site_id = pi.site_id
			WHERE pi.deleted_at IS NULL
			  AND pi.site_id = ?
			  AND pi.status = 'POSTED'
			  AND pi.invoice_date <= ?::date
			  ` + supplierFilter + `
			GROUP BY pi.id, pi.supplier_id, s.code, s.name, pi.due_date, pi.total_amount, pi.credit_note_amount
		)
		SELECT
			supplier_id,
			supplier_code,
			supplier_name,
			COUNT(*) AS invoice_count,
			COALESCE(SUM(CASE WHEN due_date >= ?::date THEN open_amount ELSE 0 END), 0) AS not_yet_due,
			COALESCE(SUM(CASE WHEN (?::date - due_date) BETWEEN 1 AND 30 THEN open_amount ELSE 0 END), 0) AS days_1_to_30,
			COALESCE(SUM(CASE WHEN (?::date - due_date) BETWEEN 31 AND 60 THEN open_amount ELSE 0 END), 0) AS days_31_to_60,
			COALESCE(SUM(CASE WHEN (?::date - due_date) BETWEEN 61 AND 90 THEN open_amount ELSE 0 END), 0) AS days_61_to_90,
			COALESCE(SUM(CASE WHEN (?::date - due_date) > 90 THEN open_amount ELSE 0 END), 0) AS over_90_days,
			COALESCE(SUM(open_amount), 0) AS total_amount
		FROM open_inv
		WHERE open_amount > 0
		GROUP BY supplier_id, supplier_code, supplier_name
		ORDER BY total_amount DESC, supplier_name ASC
		LIMIT 1000
	`
	args = append(args, asOf, asOf, asOf, asOf, asOf)

	var rows []procurement.PayableAgingRow
	if err := r.conn(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *gormRepository) GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*procurement.PayableKPI, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	asOf := asOfDate.Format("2006-01-02")
	weekEnd := asOfDate.AddDate(0, 0, 7).Format("2006-01-02")

	query := `
		WITH open_inv AS (
			SELECT
				pi.id,
				pi.due_date,
				(pi.total_amount - pi.credit_note_amount - COALESCE(SUM(
					CASE
						WHEN st.id IS NOT NULL
						 AND st.payment_date <= ?::date
						 AND (st.is_reversed = FALSE OR (st.reversal_date IS NOT NULL AND st.reversal_date > ?::date))
						THEN st.amount
						ELSE 0
					END
				), 0)) AS open_amount
			FROM purchase_invoices pi
			LEFT JOIN purchase_invoice_settlements st ON st.purchase_invoice_id = pi.id AND st.site_id = pi.site_id
			WHERE pi.deleted_at IS NULL
			  AND pi.site_id = ?
			  AND pi.status = 'POSTED'
			  AND pi.invoice_date <= ?::date
			GROUP BY pi.id, pi.due_date, pi.total_amount, pi.credit_note_amount
		)
		SELECT
			COALESCE(SUM(open_amount), 0) AS total_open_payable,
			COALESCE(SUM(CASE WHEN due_date = ?::date THEN open_amount ELSE 0 END), 0) AS due_today,
			COALESCE(SUM(CASE WHEN due_date >= ?::date AND due_date <= ?::date THEN open_amount ELSE 0 END), 0) AS due_this_week,
			COALESCE(SUM(CASE WHEN due_date < ?::date THEN open_amount ELSE 0 END), 0) AS total_overdue,
			COUNT(*) AS open_invoice_count
		FROM open_inv
		WHERE open_amount > 0
	`

	var kpi procurement.PayableKPI
	if err := r.conn(ctx).Raw(query, asOf, asOf, siteID, asOf, asOf, asOf, weekEnd, asOf).Scan(&kpi).Error; err != nil {
		return nil, err
	}
	return &kpi, nil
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

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(s)) + "%"
}
