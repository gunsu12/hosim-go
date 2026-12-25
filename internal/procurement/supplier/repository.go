package supplier

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port persistence untuk master supplier & katalog harga supplier item.
type Repository interface {
	Create(ctx context.Context, s *Supplier) error
	Update(ctx context.Context, s *Supplier) error
	SoftDelete(ctx context.Context, id, actor string) error
	FindByID(ctx context.Context, id string) (*Supplier, error)
	FindByIDs(ctx context.Context, ids []string) ([]Supplier, error)
	FindByIDForUpdate(ctx context.Context, id string) (*Supplier, error)
	FindByCode(ctx context.Context, code string) (*Supplier, error)
	List(ctx context.Context, params ListParams) ([]Supplier, int64, error)

	CreateSupplierItem(ctx context.Context, si *SupplierItem) error
	UpdateSupplierItem(ctx context.Context, si *SupplierItem) error
	SoftDeleteSupplierItem(ctx context.Context, id, actor string) error
	FindSupplierItemByID(ctx context.Context, id string) (*SupplierItem, error)
	FindSupplierItemBySupplierAndItem(ctx context.Context, supplierID, itemID string) (*SupplierItem, error)
	ClearPreferredByItemExcept(ctx context.Context, itemID, exceptID, actor string) error
	ListSupplierItems(ctx context.Context, params SupplierItemListParams) ([]SupplierItemResponse, int64, error)
	FindBestQuotesByItems(ctx context.Context, itemIDs []string, supplierID *string) (map[string]SupplierItemQuote, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository supplier berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) Create(ctx context.Context, s *Supplier) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	s.SiteID = siteID
	return r.conn(ctx).Create(s).Error
}

func (r *gormRepository) Update(ctx context.Context, s *Supplier) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	s.SiteID = siteID
	res := r.conn(ctx).
		Model(&Supplier{}).
		Where("id = ? AND site_id = ?", s.ID, siteID).
		Select(
			"code", "name", "supplier_type", "npwp",
			"pbf_license_number", "pbf_license_expiry", "is_pkp",
			"payment_term_days", "payable_coa_code", "phone", "email",
			"address", "bank_name", "bank_account_number", "bank_account_holder",
			"is_active", "updated_at", "updated_by",
		).
		Updates(s)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSupplierNotFound
	}
	return nil
}

func (r *gormRepository) SoftDelete(ctx context.Context, id, actor string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return r.conn(ctx).
		Model(&Supplier{}).
		Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
		Updates(map[string]any{
			"deleted_at": gorm.DeletedAt{Time: now, Valid: true},
			"deleted_by": actor,
			"updated_at": now,
			"updated_by": actor,
		}).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*Supplier, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var s Supplier
	err = r.conn(ctx).First(&s, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByIDs(ctx context.Context, ids []string) ([]Supplier, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Supplier
	if err := r.conn(ctx).Where("site_id = ? AND id IN ?", siteID, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*Supplier, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var s Supplier
	err = r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByCode(ctx context.Context, code string) (*Supplier, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var s Supplier
	err = r.conn(ctx).First(&s, "code = ? AND site_id = ?", code, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]Supplier, int64, error) {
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

	q := r.conn(ctx).Model(&Supplier{}).Where("site_id = ?", siteID)
	if search := strings.TrimSpace(params.Search); search != "" {
		like := "%" + search + "%"
		q = q.Where("(code ILIKE ? OR name ILIKE ?)", like, like)
	}
	if params.SupplierType != nil && params.SupplierType.IsValid() {
		q = q.Where("supplier_type = ?", *params.SupplierType)
	}
	if params.IsActive != nil {
		q = q.Where("is_active = ?", *params.IsActive)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []Supplier
	if err := q.Order("name ASC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) CreateSupplierItem(ctx context.Context, si *SupplierItem) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	si.SiteID = siteID
	return r.conn(ctx).Create(si).Error
}

func (r *gormRepository) UpdateSupplierItem(ctx context.Context, si *SupplierItem) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	si.SiteID = siteID
	res := r.conn(ctx).
		Model(&SupplierItem{}).
		Where("id = ? AND site_id = ?", si.ID, siteID).
		Select(
			"supplier_id", "item_id", "unit_id", "supplier_item_code", "supplier_item_name",
			"unit_price", "discount_1_percent", "discount_2_percent",
			"lead_time_days", "min_order_qty", "is_preferred", "is_active",
			"last_quoted_date", "notes", "updated_at", "updated_by",
		).
		Updates(si)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSupplierItemNotFound
	}
	return nil
}

func (r *gormRepository) SoftDeleteSupplierItem(ctx context.Context, id, actor string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return r.conn(ctx).
		Model(&SupplierItem{}).
		Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
		Updates(map[string]any{
			"deleted_at": gorm.DeletedAt{Time: now, Valid: true},
			"deleted_by": actor,
			"updated_at": now,
			"updated_by": actor,
		}).Error
}

func (r *gormRepository) FindSupplierItemByID(ctx context.Context, id string) (*SupplierItem, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var si SupplierItem
	if err := r.conn(ctx).First(&si, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierItemNotFound
		}
		return nil, err
	}
	return &si, nil
}

func (r *gormRepository) FindSupplierItemBySupplierAndItem(ctx context.Context, supplierID, itemID string) (*SupplierItem, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var si SupplierItem
	if err := r.conn(ctx).First(&si, "site_id = ? AND supplier_id = ? AND item_id = ?", siteID, supplierID, itemID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierItemNotFound
		}
		return nil, err
	}
	return &si, nil
}

func (r *gormRepository) ClearPreferredByItemExcept(ctx context.Context, itemID, exceptID, actor string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&SupplierItem{}).
		Where("site_id = ? AND item_id = ? AND id <> ? AND is_preferred = TRUE AND deleted_at IS NULL", siteID, itemID, exceptID).
		Updates(map[string]any{
			"is_preferred": false,
			"updated_at":   time.Now().UTC(),
			"updated_by":   actor,
		}).Error
}

func (r *gormRepository) ListSupplierItems(ctx context.Context, params SupplierItemListParams) ([]SupplierItemResponse, int64, error) {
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

	base := r.conn(ctx).
		Table("supplier_items si").
		Joins("JOIN suppliers s ON s.id = si.supplier_id AND s.site_id = ? AND s.deleted_at IS NULL", siteID).
		Joins("JOIN items i ON i.id = si.item_id AND i.site_id = ? AND i.deleted_at IS NULL", siteID).
		Where("si.site_id = ? AND si.deleted_at IS NULL", siteID)

	if sid := strings.TrimSpace(params.SupplierID); sid != "" {
		base = base.Where("si.supplier_id = ?", sid)
	}
	if iid := strings.TrimSpace(params.ItemID); iid != "" {
		base = base.Where("si.item_id = ?", iid)
	}
	if params.IsPreferred != nil {
		base = base.Where("si.is_preferred = ?", *params.IsPreferred)
	}
	if params.IsActive != nil {
		base = base.Where("si.is_active = ?", *params.IsActive)
	}
	if search := strings.TrimSpace(params.Search); search != "" {
		like := "%" + search + "%"
		base = base.Where(
			"(s.code ILIKE ? OR s.name ILIKE ? OR i.code ILIKE ? OR i.name ILIKE ? OR COALESCE(si.supplier_item_code, '') ILIKE ?)",
			like, like, like, like, like,
		)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []struct {
		SupplierItem
		SupplierCode string
		SupplierName string
		ItemCode     string
		ItemName     string
	}
	err = base.
		Select("si.*, s.code AS supplier_code, s.name AS supplier_name, i.code AS item_code, i.name AS item_name").
		Order("si.is_preferred DESC, s.name ASC, i.name ASC").
		Offset((page - 1) * limit).
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	out := make([]SupplierItemResponse, len(rows))
	for i := range rows {
		res := ToSupplierItemResponse(&rows[i].SupplierItem)
		res.SupplierCode = rows[i].SupplierCode
		res.SupplierName = rows[i].SupplierName
		res.ItemCode = rows[i].ItemCode
		res.ItemName = rows[i].ItemName
		out[i] = res
	}
	return out, total, nil
}

func (r *gormRepository) FindBestQuotesByItems(ctx context.Context, itemIDs []string, supplierID *string) (map[string]SupplierItemQuote, error) {
	out := make(map[string]SupplierItemQuote)
	if len(itemIDs) == 0 {
		return out, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	q := r.conn(ctx).
		Table("supplier_items si").
		Select(
			"si.id AS supplier_item_id, si.supplier_id, s.code AS supplier_code, s.name AS supplier_name, "+
				"si.item_id, si.unit_id, si.supplier_item_code, si.supplier_item_name, "+
				"si.unit_price, si.discount_1_percent, si.discount_2_percent, si.lead_time_days, si.min_order_qty, si.is_preferred",
		).
		Joins("JOIN suppliers s ON s.id = si.supplier_id AND s.site_id = ? AND s.deleted_at IS NULL AND s.is_active = TRUE", siteID).
		Where("si.site_id = ? AND si.item_id IN ? AND si.is_active = TRUE AND si.deleted_at IS NULL", siteID, itemIDs)
	if supplierID != nil && strings.TrimSpace(*supplierID) != "" {
		q = q.Where("si.supplier_id = ?", strings.TrimSpace(*supplierID))
	}

	var rows []SupplierItemQuote
	if err := q.Order("si.is_preferred DESC, si.unit_price ASC, si.updated_at DESC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if _, exists := out[row.ItemID]; !exists {
			out[row.ItemID] = row
		}
	}
	return out, nil
}
