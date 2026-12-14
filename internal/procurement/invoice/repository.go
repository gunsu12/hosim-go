package invoice

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/procurement"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port persistence untuk Purchase Invoice dan settlement pelunasan hutang.
type Repository interface {
	NextNumber(ctx context.Context, date time.Time) (string, error)
	Create(ctx context.Context, inv *PurchaseInvoice) error
	FindByID(ctx context.Context, id string) (*PurchaseInvoice, error)
	FindByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoice, error)
	FindByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoice, error)
	ExistsVendorInvoiceNumber(ctx context.Context, supplierID, vendorInvoiceNo string) (bool, error)
	List(ctx context.Context, params ListParams) ([]PurchaseInvoice, int64, error)
	ListUnpaid(ctx context.Context, filter procurement.PayableListFilter) ([]PurchaseInvoice, int64, error)
	UpdateMatch(ctx context.Context, inv *PurchaseInvoice) error
	UpdatePosted(ctx context.Context, inv *PurchaseInvoice) error
	UpdateVoided(ctx context.Context, inv *PurchaseInvoice) error
	UpdatePayment(ctx context.Context, inv *PurchaseInvoice) error

	FindSettlementByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoiceSettlement, error)
	CreateSettlement(ctx context.Context, s *PurchaseInvoiceSettlement) error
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
	return r.conn(ctx).Create(inv).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*PurchaseInvoice, error) {
	var inv PurchaseInvoice
	err := r.conn(ctx).Preload("Items").First(&inv, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoice, error) {
	var inv PurchaseInvoice
	err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&inv, "id = ?", id).Error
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
	inv.Items = items
	return &inv, nil
}

func (r *gormRepository) FindByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoice, error) {
	var inv PurchaseInvoice
	err := r.conn(ctx).Preload("Items").Where("idempotency_key = ?", key).First(&inv).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	return &inv, nil
}

func (r *gormRepository) ExistsVendorInvoiceNumber(ctx context.Context, supplierID, vendorInvoiceNo string) (bool, error) {
	var count int64
	err := r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("supplier_id = ? AND vendor_invoice_number = ? AND status <> ?", supplierID, vendorInvoiceNo, InvoiceStatusVoided).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]PurchaseInvoice, int64, error) {
	page, limit := normPage(params.Page, params.Limit)
	q := r.conn(ctx).Model(&PurchaseInvoice{})
	if s := strings.TrimSpace(params.Search); s != "" {
		like := "%" + s + "%"
		q = q.Where("invoice_number ILIKE ? OR vendor_invoice_number ILIKE ?", like, like)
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
	page, limit := normPage(filter.Page, filter.Limit)
	q := r.conn(ctx).Model(&PurchaseInvoice{}).
		Where("status = ? AND payment_status IN ?", InvoiceStatusPosted, []procurement.PayablePaymentStatus{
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
	tx := r.conn(ctx)
	for i := range inv.Items {
		it := &inv.Items[i]
		if err := tx.Model(&PurchaseInvoiceItem{}).
			Where("id = ?", it.ID).
			Select("grn_matched_amount", "variance_amount").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return tx.Model(&PurchaseInvoice{}).
		Where("id = ?", inv.ID).
		Select("status", "matched_at", "matched_by", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) UpdatePosted(ctx context.Context, inv *PurchaseInvoice) error {
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("id = ?", inv.ID).
		Select("status", "payment_status", "idempotency_key", "journal_entry_id", "posted_at", "posted_by", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) UpdateVoided(ctx context.Context, inv *PurchaseInvoice) error {
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("id = ?", inv.ID).
		Select("status", "payment_status", "voided_at", "voided_by", "void_reason", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) UpdatePayment(ctx context.Context, inv *PurchaseInvoice) error {
	return r.conn(ctx).
		Model(&PurchaseInvoice{}).
		Where("id = ?", inv.ID).
		Select("paid_amount", "payment_status", "updated_at", "updated_by").
		Updates(inv).Error
}

func (r *gormRepository) FindSettlementByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoiceSettlement, error) {
	var s PurchaseInvoiceSettlement
	err := r.conn(ctx).Where("idempotency_key = ?", key).First(&s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) CreateSettlement(ctx context.Context, s *PurchaseInvoiceSettlement) error {
	return r.conn(ctx).Create(s).Error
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
