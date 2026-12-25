package receipt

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

// Repository adalah port persistence untuk Goods Receipt dan Purchase Return.
type Repository interface {
	NextGRNNumber(ctx context.Context, date time.Time) (string, error)
	CreateGRN(ctx context.Context, grn *GoodsReceipt) error
	FindGRNByID(ctx context.Context, id string) (*GoodsReceipt, error)
	FindGRNByIDForUpdate(ctx context.Context, id string) (*GoodsReceipt, error)
	FindGRNByIdempotencyKey(ctx context.Context, key string) (*GoodsReceipt, error)
	ListGRNs(ctx context.Context, params ListParams) ([]GoodsReceipt, int64, error)
	UpdateGRNDraft(ctx context.Context, grn *GoodsReceipt) error
	UpdateGRNPosted(ctx context.Context, grn *GoodsReceipt) error
	UpdateGRNStatus(ctx context.Context, grn *GoodsReceipt) error
	FindGRNItemByID(ctx context.Context, id string) (*GoodsReceiptItem, error)
	FindGRNItemByIDForUpdate(ctx context.Context, id string) (*GoodsReceiptItem, error)
	UpdateGRNItemInvoicedQty(ctx context.Context, item *GoodsReceiptItem) error
	UpdateGRNItemReturnedQty(ctx context.Context, item *GoodsReceiptItem) error

	NextReturnNumber(ctx context.Context, date time.Time) (string, error)
	CreateReturn(ctx context.Context, ret *PurchaseReturn) error
	FindReturnByID(ctx context.Context, id string) (*PurchaseReturn, error)
	FindReturnByIDForUpdate(ctx context.Context, id string) (*PurchaseReturn, error)
	FindReturnByIdempotencyKey(ctx context.Context, key string) (*PurchaseReturn, error)
	ListReturns(ctx context.Context, params ListParams) ([]PurchaseReturn, int64, error)
	UpdateReturnDraft(ctx context.Context, ret *PurchaseReturn) error
	UpdateReturnPosted(ctx context.Context, ret *PurchaseReturn) error
	UpdateReturnStatus(ctx context.Context, ret *PurchaseReturn) error
	UpdateReturnCreditApplication(ctx context.Context, ret *PurchaseReturn) error
	UpdateReturnReplacementProgress(ctx context.Context, ret *PurchaseReturn) error
	UpdateReturnRefundProgress(ctx context.Context, ret *PurchaseReturn) error
	UpdateReturnCreditNoteMeta(ctx context.Context, ret *PurchaseReturn) error

	NextRefundNumber(ctx context.Context, date time.Time) (string, error)
	CreateReturnRefund(ctx context.Context, rf *PurchaseReturnRefund) error
	UpdateReturnRefundJournal(ctx context.Context, rf *PurchaseReturnRefund) error
	FindReturnRefundByIDForUpdate(ctx context.Context, id string) (*PurchaseReturnRefund, error)
	FindReturnRefundByIdempotencyKey(ctx context.Context, key string) (*PurchaseReturnRefund, error)
	FindReturnRefundByVoidIdempotencyKey(ctx context.Context, key string) (*PurchaseReturnRefund, error)
	UpdateReturnRefundVoided(ctx context.Context, rf *PurchaseReturnRefund) error
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository receipt berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) NextGRNNumber(ctx context.Context, date time.Time) (string, error) {
	return procurement.NextDocumentNumber(ctx, r.db, "GRN", date)
}

func (r *gormRepository) CreateGRN(ctx context.Context, grn *GoodsReceipt) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	grn.SiteID = siteID
	return r.conn(ctx).Create(grn).Error
}

func (r *gormRepository) FindGRNByID(ctx context.Context, id string) (*GoodsReceipt, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var grn GoodsReceipt
	err = r.conn(ctx).Preload("Items").First(&grn, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGRNNotFound
		}
		return nil, err
	}
	return &grn, nil
}

func (r *gormRepository) FindGRNByIDForUpdate(ctx context.Context, id string) (*GoodsReceipt, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var grn GoodsReceipt
	err = r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&grn, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGRNNotFound
		}
		return nil, err
	}
	var items []GoodsReceiptItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("goods_receipt_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	grn.Items = items
	return &grn, nil
}

func (r *gormRepository) FindGRNByIdempotencyKey(ctx context.Context, key string) (*GoodsReceipt, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var grn GoodsReceipt
	err = r.conn(ctx).Preload("Items").Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&grn).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGRNNotFound
		}
		return nil, err
	}
	return &grn, nil
}

func (r *gormRepository) ListGRNs(ctx context.Context, params ListParams) ([]GoodsReceipt, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normPage(params.Page, params.Limit)
	q := r.conn(ctx).Model(&GoodsReceipt{}).Where("site_id = ?", siteID)
	if s := strings.TrimSpace(params.Search); s != "" {
		like := escapeLike(s)
		q = q.Where(`grn_number ILIKE ? ESCAPE '\' OR delivery_note_number ILIKE ? ESCAPE '\'`, like, like)
	}
	if params.SupplierID != "" {
		q = q.Where("supplier_id = ?", params.SupplierID)
	}
	if params.ReceiptType != nil && params.ReceiptType.IsValid() {
		q = q.Where("receipt_type = ?", *params.ReceiptType)
	}
	if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}
	if params.OnlyUninvoiced {
		q = q.Where("EXISTS (SELECT 1 FROM goods_receipt_items gri WHERE gri.goods_receipt_id = goods_receipts.id AND gri.received_qty > (gri.invoiced_qty + gri.returned_grir_qty))")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []GoodsReceipt
	if err := q.Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateGRNDraft(ctx context.Context, grn *GoodsReceipt) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&GoodsReceipt{}).
		Where("id = ? AND site_id = ? AND status = ?", grn.ID, siteID, DocStatusDraft).
		Updates(map[string]any{
			"storage_id":           grn.StorageID,
			"delivery_note_number": grn.DeliveryNoteNumber,
			"received_date":        grn.ReceivedDate,
			"gr_ir_coa_code":       grn.GRIRCOACode,
			"subtotal":             grn.Subtotal,
			"discount_amount":      grn.DiscountAmount,
			"tax_amount":           grn.TaxAmount,
			"total_amount":         grn.TotalAmount,
			"notes":                grn.Notes,
			"updated_at":           grn.UpdatedAt,
			"updated_by":           grn.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrGRNInvalidTransition
	}
	if err := tx.Where("goods_receipt_id = ?", grn.ID).Delete(&GoodsReceiptItem{}).Error; err != nil {
		return err
	}
	if len(grn.Items) > 0 {
		for i := range grn.Items {
			grn.Items[i].GoodsReceiptID = grn.ID
		}
		if err := tx.Create(&grn.Items).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateGRNPosted(ctx context.Context, grn *GoodsReceipt) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&GoodsReceipt{}).
		Where("id = ? AND site_id = ? AND status = ?", grn.ID, siteID, DocStatusDraft).
		Select("status", "idempotency_key", "journal_entry_id", "posted_at", "posted_by", "updated_at", "updated_by").
		Updates(grn)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrGRNInvalidTransition
	}
	for i := range grn.Items {
		it := &grn.Items[i]
		if err := tx.Model(&GoodsReceiptItem{}).
			Where("id = ? AND goods_receipt_id = ?", it.ID, grn.ID).
			Select("stock_batch_id", "stock_movement_id").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateGRNStatus(ctx context.Context, grn *GoodsReceipt) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&GoodsReceipt{}).
		Where("id = ? AND site_id = ?", grn.ID, siteID).
		Select("status", "cancelled_at", "cancelled_by", "cancel_reason", "updated_at", "updated_by").
		Updates(grn).Error
}

func (r *gormRepository) FindGRNItemByID(ctx context.Context, id string) (*GoodsReceiptItem, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var item GoodsReceiptItem
	err = r.conn(ctx).
		Where("id = ? AND goods_receipt_id IN (SELECT id FROM goods_receipts WHERE site_id = ? AND deleted_at IS NULL)", id, siteID).
		First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGRNItemNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (r *gormRepository) FindGRNItemByIDForUpdate(ctx context.Context, id string) (*GoodsReceiptItem, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var item GoodsReceiptItem
	err = r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND goods_receipt_id IN (SELECT id FROM goods_receipts WHERE site_id = ? AND deleted_at IS NULL)", id, siteID).
		First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGRNItemNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (r *gormRepository) UpdateGRNItemInvoicedQty(ctx context.Context, item *GoodsReceiptItem) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&GoodsReceiptItem{}).
		Where("id = ? AND goods_receipt_id IN (SELECT id FROM goods_receipts WHERE site_id = ?)", item.ID, siteID).
		Update("invoiced_qty", item.InvoicedQty).Error
}

func (r *gormRepository) UpdateGRNItemReturnedQty(ctx context.Context, item *GoodsReceiptItem) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&GoodsReceiptItem{}).
		Where("id = ? AND goods_receipt_id IN (SELECT id FROM goods_receipts WHERE site_id = ?)", item.ID, siteID).
		Select("returned_qty", "returned_grir_qty").
		Updates(item).Error
}

func (r *gormRepository) NextReturnNumber(ctx context.Context, date time.Time) (string, error) {
	return procurement.NextDocumentNumber(ctx, r.db, "RET", date)
}

func (r *gormRepository) CreateReturn(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	ret.SiteID = siteID
	return r.conn(ctx).Create(ret).Error
}

func (r *gormRepository) FindReturnByID(ctx context.Context, id string) (*PurchaseReturn, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var ret PurchaseReturn
	err = r.conn(ctx).
		Preload("Items").
		Preload("Refunds", func(db *gorm.DB) *gorm.DB {
			return db.Where("site_id = ?", siteID).Order("created_at ASC")
		}).
		First(&ret, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrReturnNotFound
		}
		return nil, err
	}
	return &ret, nil
}

func (r *gormRepository) FindReturnByIDForUpdate(ctx context.Context, id string) (*PurchaseReturn, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var ret PurchaseReturn
	err = r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&ret, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrReturnNotFound
		}
		return nil, err
	}
	var items []PurchaseReturnItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("purchase_return_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	ret.Items = items
	return &ret, nil
}

func (r *gormRepository) FindReturnByIdempotencyKey(ctx context.Context, key string) (*PurchaseReturn, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var ret PurchaseReturn
	err = r.conn(ctx).Preload("Items").Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&ret).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrReturnNotFound
		}
		return nil, err
	}
	return &ret, nil
}

func (r *gormRepository) ListReturns(ctx context.Context, params ListParams) ([]PurchaseReturn, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normPage(params.Page, params.Limit)
	q := r.conn(ctx).Model(&PurchaseReturn{}).Where("site_id = ?", siteID)
	if s := strings.TrimSpace(params.Search); s != "" {
		like := escapeLike(s)
		q = q.Where(`return_number ILIKE ? ESCAPE '\' OR vendor_credit_note_number ILIKE ? ESCAPE '\'`, like, like)
	}
	if params.SupplierID != "" {
		q = q.Where("supplier_id = ?", params.SupplierID)
	}
	if params.ResolutionType != nil && params.ResolutionType.IsValid() {
		q = q.Where("resolution_type = ?", *params.ResolutionType)
	}
	if params.SettlementStatus != nil && params.SettlementStatus.IsValid() {
		q = q.Where("settlement_status = ?", *params.SettlementStatus)
	}
	if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}
	if params.OnlyOpenCreditNotes {
		q = q.Where("status = ? AND resolution_type = ? AND total_amount > applied_credit_amount", DocStatusPosted, ReturnResolutionCreditNote)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []PurchaseReturn
	if err := q.Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateReturnDraft(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ? AND status = ?", ret.ID, siteID, DocStatusDraft).
		Updates(map[string]any{
			"supplier_id":               ret.SupplierID,
			"goods_receipt_id":          ret.GoodsReceiptID,
			"storage_id":                ret.StorageID,
			"return_date":               ret.ReturnDate,
			"reason":                    ret.Reason,
			"resolution_type":           ret.ResolutionType,
			"vendor_credit_note_number": ret.VendorCreditNoteNumber,
			"tax_return_note_number":    ret.TaxReturnNoteNumber,
			"credit_coa_code":           ret.CreditCOACode,
			"subtotal":                  ret.Subtotal,
			"tax_amount":                ret.TaxAmount,
			"total_amount":              ret.TotalAmount,
			"updated_at":                ret.UpdatedAt,
			"updated_by":                ret.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrReturnInvalidTransition
	}
	if err := tx.Where("purchase_return_id = ?", ret.ID).Delete(&PurchaseReturnItem{}).Error; err != nil {
		return err
	}
	if len(ret.Items) > 0 {
		for i := range ret.Items {
			ret.Items[i].PurchaseReturnID = ret.ID
		}
		if err := tx.Create(&ret.Items).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateReturnPosted(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ? AND status = ?", ret.ID, siteID, DocStatusDraft).
		Select("status", "settlement_status", "subtotal", "tax_amount", "total_amount", "idempotency_key", "journal_entry_id", "posted_at", "posted_by", "updated_at", "updated_by").
		Updates(ret)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrReturnInvalidTransition
	}
	for i := range ret.Items {
		it := &ret.Items[i]
		if err := tx.Model(&PurchaseReturnItem{}).
			Where("id = ? AND purchase_return_id = ?", it.ID, ret.ID).
			Select("unit_hpp_snapshot", "tax_amount", "line_total", "stock_batch_id", "stock_movement_id").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateReturnStatus(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ?", ret.ID, siteID).
		Select("status", "settlement_status", "cancelled_at", "cancelled_by", "cancel_reason", "updated_at", "updated_by").
		Updates(ret).Error
}

func (r *gormRepository) UpdateReturnCreditApplication(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ?", ret.ID, siteID).
		Select("applied_credit_amount", "settlement_status", "updated_at", "updated_by").
		Updates(ret).Error
}

func (r *gormRepository) UpdateReturnReplacementProgress(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ?", ret.ID, siteID).
		Select("replaced_amount", "settlement_status", "updated_at", "updated_by").
		Updates(ret).Error
}

func (r *gormRepository) UpdateReturnRefundProgress(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ?", ret.ID, siteID).
		Select("refunded_amount", "settlement_status", "updated_at", "updated_by").
		Updates(ret).Error
}

func (r *gormRepository) NextRefundNumber(ctx context.Context, date time.Time) (string, error) {
	return procurement.NextDocumentNumber(ctx, r.db, "RRF", date)
}

func (r *gormRepository) CreateReturnRefund(ctx context.Context, rf *PurchaseReturnRefund) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	rf.SiteID = siteID
	return r.conn(ctx).Create(rf).Error
}

func (r *gormRepository) UpdateReturnRefundJournal(ctx context.Context, rf *PurchaseReturnRefund) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturnRefund{}).
		Where("id = ? AND site_id = ?", rf.ID, siteID).
		Select("journal_entry_id").
		Updates(rf).Error
}

func (r *gormRepository) FindReturnRefundByIDForUpdate(ctx context.Context, id string) (*PurchaseReturnRefund, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rf PurchaseReturnRefund
	err = r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&rf, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRefundNotFound
		}
		return nil, err
	}
	return &rf, nil
}

func (r *gormRepository) FindReturnRefundByIdempotencyKey(ctx context.Context, key string) (*PurchaseReturnRefund, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rf PurchaseReturnRefund
	err = r.conn(ctx).Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&rf).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRefundNotFound
		}
		return nil, err
	}
	return &rf, nil
}

func (r *gormRepository) FindReturnRefundByVoidIdempotencyKey(ctx context.Context, key string) (*PurchaseReturnRefund, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rf PurchaseReturnRefund
	err = r.conn(ctx).Where("site_id = ? AND void_idempotency_key = ?", siteID, key).First(&rf).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRefundNotFound
		}
		return nil, err
	}
	return &rf, nil
}

func (r *gormRepository) UpdateReturnRefundVoided(ctx context.Context, rf *PurchaseReturnRefund) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturnRefund{}).
		Where("id = ? AND site_id = ? AND status = ?", rf.ID, siteID, RefundStatusPosted).
		Select("status", "void_idempotency_key", "reversal_journal_entry_id", "voided_at", "voided_by", "void_reason", "updated_at", "updated_by").
		Updates(rf).Error
}

func (r *gormRepository) UpdateReturnCreditNoteMeta(ctx context.Context, ret *PurchaseReturn) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseReturn{}).
		Where("id = ? AND site_id = ?", ret.ID, siteID).
		Select("vendor_credit_note_number", "tax_return_note_number", "updated_at", "updated_by").
		Updates(ret).Error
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
