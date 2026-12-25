package purchaseorder

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/procurement"
	"hosim-go/internal/sitecontext"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port persistence untuk Purchase Order.
type Repository interface {
	NextNumber(ctx context.Context, date time.Time) (string, error)
	Create(ctx context.Context, po *PurchaseOrder) error
	UpdateDraft(ctx context.Context, po *PurchaseOrder) error
	UpdateStatus(ctx context.Context, po *PurchaseOrder) error
	FindByID(ctx context.Context, id string) (*PurchaseOrder, error)
	FindByIDForUpdate(ctx context.Context, id string) (*PurchaseOrder, error)
	List(ctx context.Context, params ListParams) ([]PurchaseOrder, int64, error)
	FindItemByIDForUpdate(ctx context.Context, itemID string) (*PurchaseOrderItem, error)
	UpdateItemQuantities(ctx context.Context, item *PurchaseOrderItem) error
	CountUnreceivedItems(ctx context.Context, poID string) (int64, error)
	HasActiveBySupplier(ctx context.Context, supplierID string) (bool, error)
	AggregateOpenPOQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error)
	GetOpenPOQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository PO berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) NextNumber(ctx context.Context, date time.Time) (string, error) {
	return procurement.NextDocumentNumber(ctx, r.db, "PO", date)
}

func (r *gormRepository) Create(ctx context.Context, po *PurchaseOrder) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	po.SiteID = siteID
	return r.conn(ctx).Create(po).Error
}

func (r *gormRepository) UpdateDraft(ctx context.Context, po *PurchaseOrder) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&PurchaseOrder{}).
		Where("id = ? AND site_id = ? AND status = ?", po.ID, siteID, POStatusDraft).
		Select(
			"supplier_id", "order_category", "target_storage_id",
			"order_date", "expired_date", "expected_delivery_date",
			"is_cito", "purchase_type", "product_line_id", "cost_center_id", "delivery_term",
			"reference_number", "secondary_reference_number",
			"payment_term_days", "payment_terms_note", "use_installment_terms",
			"is_tax_capitalized", "pharmacist_name", "pharmacist_sipa",
			"subtotal", "discount_amount", "tax_amount", "additional_cost_amount", "total_amount",
			"notes", "updated_at", "updated_by",
		).
		Updates(po)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrPONotDraft
	}
	if err := tx.Where("purchase_order_id = ?", po.ID).Delete(&PurchaseOrderItem{}).Error; err != nil {
		return err
	}
	if len(po.Items) > 0 {
		if err := tx.Create(&po.Items).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("purchase_order_id = ?", po.ID).Delete(&PurchaseOrderAdditionalCost{}).Error; err != nil {
		return err
	}
	if len(po.AdditionalCosts) > 0 {
		for i := range po.AdditionalCosts {
			po.AdditionalCosts[i].PurchaseOrderID = po.ID
		}
		if err := tx.Create(&po.AdditionalCosts).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("purchase_order_id = ?", po.ID).Delete(&PurchaseOrderPaymentTerm{}).Error; err != nil {
		return err
	}
	if len(po.PaymentTerms) > 0 {
		for i := range po.PaymentTerms {
			po.PaymentTerms[i].PurchaseOrderID = po.ID
		}
		if err := tx.Create(&po.PaymentTerms).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateStatus(ctx context.Context, po *PurchaseOrder) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseOrder{}).
		Where("id = ? AND site_id = ?", po.ID, siteID).
		Select(
			"status", "submitted_at", "submitted_by",
			"approved_at", "approved_by",
			"issued_at", "issued_by",
			"closed_at", "closed_by", "close_reason", "close_reason_code", "replaced_by_po_id",
			"cancelled_at", "cancelled_by", "cancel_reason",
			"updated_at", "updated_by",
		).
		Updates(po).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*PurchaseOrder, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var po PurchaseOrder
	err = r.conn(ctx).
		Preload("Items").
		Preload("AdditionalCosts").
		Preload("PaymentTerms", func(db *gorm.DB) *gorm.DB {
			return db.Order("term_sequence ASC")
		}).
		First(&po, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPONotFound
		}
		return nil, err
	}
	if err := r.hydratePRNumbers(ctx, po.Items); err != nil {
		return nil, err
	}
	return &po, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseOrder, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var po PurchaseOrder
	err = r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&po, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPONotFound
		}
		return nil, err
	}

	var items []PurchaseOrderItem
	if err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("purchase_order_id = ?", id).
		Find(&items).Error; err != nil {
		return nil, err
	}
	po.Items = items

	var addCosts []PurchaseOrderAdditionalCost
	if err := r.conn(ctx).
		Where("purchase_order_id = ?", id).
		Find(&addCosts).Error; err != nil {
		return nil, err
	}
	po.AdditionalCosts = addCosts

	var payTerms []PurchaseOrderPaymentTerm
	if err := r.conn(ctx).
		Where("purchase_order_id = ?", id).
		Order("term_sequence ASC").
		Find(&payTerms).Error; err != nil {
		return nil, err
	}
	po.PaymentTerms = payTerms

	if err := r.hydratePRNumbers(ctx, po.Items); err != nil {
		return nil, err
	}
	return &po, nil
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]PurchaseOrder, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page := params.Page
	if page <= 0 {
		page = 1
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	q := r.conn(ctx).Model(&PurchaseOrder{}).Where("site_id = ?", siteID)
	if s := strings.TrimSpace(params.Search); s != "" {
		q = q.Where(`po_number ILIKE ? ESCAPE '\'`, escapeLike(s))
	}
	if params.SupplierID != "" {
		q = q.Where("supplier_id = ?", params.SupplierID)
	}
	if params.OrderCategory != nil && params.OrderCategory.IsValid() {
		q = q.Where("order_category = ?", *params.OrderCategory)
	}
	if len(params.Statuses) > 0 {
		q = q.Where("status IN ?", params.Statuses)
	} else if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []PurchaseOrder
	if err := q.Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindItemByIDForUpdate(ctx context.Context, itemID string) (*PurchaseOrderItem, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var item PurchaseOrderItem
	err = r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND purchase_order_id IN (SELECT id FROM purchase_orders WHERE site_id = ? AND deleted_at IS NULL)", itemID, siteID).
		First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPOItemNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (r *gormRepository) UpdateItemQuantities(ctx context.Context, item *PurchaseOrderItem) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&PurchaseOrderItem{}).
		Where("id = ? AND purchase_order_id IN (SELECT id FROM purchase_orders WHERE site_id = ?)", item.ID, siteID).
		Select("received_qty", "returned_qty").
		Updates(item).Error
}

func (r *gormRepository) CountUnreceivedItems(ctx context.Context, poID string) (int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	err = r.conn(ctx).
		Model(&PurchaseOrderItem{}).
		Where("purchase_order_id = ? AND purchase_order_id IN (SELECT id FROM purchase_orders WHERE site_id = ?) AND received_qty < ordered_qty", poID, siteID).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) HasActiveBySupplier(ctx context.Context, supplierID string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = r.conn(ctx).
		Model(&PurchaseOrder{}).
		Where("site_id = ? AND supplier_id = ? AND status NOT IN ?", siteID, supplierID, []POStatus{POStatusClosed, POStatusCancelled}).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *gormRepository) AggregateOpenPOQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	out := make(map[string]decimal.Decimal, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	type qtyRow struct {
		ItemID  string
		OpenQty decimal.Decimal
	}
	q := r.conn(ctx).
		Table("purchase_order_items poi").
		Select("poi.item_id, COALESCE(SUM(GREATEST(poi.ordered_qty - poi.received_qty, 0) * poi.conversion_factor), 0) AS open_qty").
		Joins("JOIN purchase_orders po ON po.id = poi.purchase_order_id AND po.deleted_at IS NULL").
		Where("po.site_id = ? AND poi.item_id IN ? AND po.status IN ?",
			siteID,
			itemIDs,
			[]POStatus{POStatusDraft, POStatusSubmitted, POStatusApproved, POStatusIssued, POStatusPartiallyReceived},
		)
	if storageID != nil && strings.TrimSpace(*storageID) != "" {
		q = q.Where("po.target_storage_id = ?", strings.TrimSpace(*storageID))
	}
	var rows []qtyRow
	if err := q.Group("poi.item_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ItemID] = row.OpenQty
	}
	return out, nil
}

func (r *gormRepository) GetOpenPOQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	return r.AggregateOpenPOQtyByItems(ctx, itemIDs, storageID)
}

func (r *gormRepository) hydratePRNumbers(ctx context.Context, items []PurchaseOrderItem) error {
	if len(items) == 0 {
		return nil
	}
	idSet := make(map[string]struct{}, len(items))
	ids := make([]string, 0, len(items))
	for i := range items {
		if items[i].PRItemID == nil {
			continue
		}
		id := strings.TrimSpace(*items[i].PRItemID)
		if id == "" {
			continue
		}
		if _, exists := idSet[id]; !exists {
			idSet[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	type prRefRow struct {
		PRItemID string `gorm:"column:pr_item_id"`
		PRNumber string `gorm:"column:pr_number"`
	}
	siteID := sitecontext.SiteIDFromContext(ctx)
	var refs []prRefRow
	q := r.conn(ctx).
		Table("purchase_requisition_items pri").
		Select("pri.id AS pr_item_id, pr.pr_number AS pr_number").
		Joins("JOIN purchase_requisitions pr ON pr.id = pri.purchase_requisition_id AND pr.deleted_at IS NULL").
		Where("pri.id IN ?", ids)
	if siteID != "" {
		q = q.Where("pr.site_id = ?", siteID)
	}
	if err := q.Scan(&refs).Error; err != nil {
		return err
	}

	byPRItemID := make(map[string]string, len(refs))
	for _, ref := range refs {
		if strings.TrimSpace(ref.PRNumber) != "" {
			byPRItemID[ref.PRItemID] = ref.PRNumber
		}
	}
	for i := range items {
		if items[i].PRItemID == nil {
			continue
		}
		if num, ok := byPRItemID[strings.TrimSpace(*items[i].PRItemID)]; ok {
			n := num
			items[i].PRNumber = &n
		}
	}
	return nil
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(s)) + "%"
}
