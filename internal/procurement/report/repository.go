package report

import (
	"context"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Repository adalah port read-only query laporan pengadaan teragregasi.
type Repository interface {
	GetSummary(ctx context.Context, from, to time.Time, supplierID string) (*ProcurementSummaryResponse, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository laporan pengadaan berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) GetSummary(ctx context.Context, from, to time.Time, supplierID string) (*ProcurementSummaryResponse, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	db := database.DBFromContextOr(ctx, r.db)
	supID := strings.TrimSpace(supplierID)

	res := &ProcurementSummaryResponse{
		FromDate:            from.Format("2006-01-02"),
		ToDate:              to.Format("2006-01-02"),
		SupplierID:          supID,
		BySupplier:          []SupplierSummaryRow{},
		ByItem:              []ItemSummaryRow{},
		ReturnsByResolution: []ReturnResolutionRow{},
	}

	// 1. KPI PO Issued/Received/Closed
	var poAgg struct {
		Cnt   int64
		Total decimal.Decimal
	}
	poQ := db.Table("purchase_orders").
		Select("COUNT(*) AS cnt, COALESCE(SUM(total_amount), 0) AS total").
		Where("site_id = ? AND deleted_at IS NULL AND status IN ('ISSUED','PARTIALLY_RECEIVED','RECEIVED','CLOSED') AND order_date BETWEEN ? AND ?", siteID, from, to)
	if supID != "" {
		poQ = poQ.Where("supplier_id = ?", supID)
	}
	if err := poQ.Scan(&poAgg).Error; err != nil {
		return nil, err
	}
	res.KPI.POIssuedCount = poAgg.Cnt
	res.KPI.POIssuedTotal = poAgg.Total

	// 2. KPI GRN Posted (PO_RECEIPT, DIRECT_CASH, DONATION)
	var grnAgg struct {
		Cnt        int64
		Total      decimal.Decimal
		DirectCash decimal.Decimal
		Donation   decimal.Decimal
	}
	grnQ := db.Table("goods_receipts").
		Select(`
			COUNT(*) FILTER (WHERE receipt_type = 'PO_RECEIPT') AS cnt,
			COALESCE(SUM(total_amount) FILTER (WHERE receipt_type = 'PO_RECEIPT'), 0) AS total,
			COALESCE(SUM(total_amount) FILTER (WHERE receipt_type = 'DIRECT_CASH'), 0) AS direct_cash,
			COALESCE(SUM(total_amount) FILTER (WHERE receipt_type = 'DONATION'), 0) AS donation
		`).
		Where("site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND received_date BETWEEN ? AND ?", siteID, from, to)
	if supID != "" {
		grnQ = grnQ.Where("supplier_id = ?", supID)
	}
	if err := grnQ.Scan(&grnAgg).Error; err != nil {
		return nil, err
	}
	res.KPI.GRNPostedCount = grnAgg.Cnt
	res.KPI.GRNPostedTotal = grnAgg.Total
	res.KPI.DirectCashTotal = grnAgg.DirectCash
	res.KPI.DonationTotal = grnAgg.Donation

	// 3. KPI Retur Posted & Refunded
	var retAgg struct {
		Cnt      int64
		Total    decimal.Decimal
		Refunded decimal.Decimal
	}
	retQ := db.Table("purchase_returns").
		Select("COUNT(*) AS cnt, COALESCE(SUM(total_amount), 0) AS total, COALESCE(SUM(refunded_amount), 0) AS refunded").
		Where("site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND return_date BETWEEN ? AND ?", siteID, from, to)
	if supID != "" {
		retQ = retQ.Where("supplier_id = ?", supID)
	}
	if err := retQ.Scan(&retAgg).Error; err != nil {
		return nil, err
	}
	res.KPI.ReturnPostedCount = retAgg.Cnt
	res.KPI.ReturnPostedTotal = retAgg.Total
	res.KPI.ReturnRefundedTotal = retAgg.Refunded

	// 4. KPI Faktur Posted, Nota Kredit, & Sisa Hutang Terbuka
	var invAgg struct {
		Cnt         int64
		Total       decimal.Decimal
		CreditNote  decimal.Decimal
		OpenPayable decimal.Decimal
	}
	invQ := db.Table("purchase_invoices").
		Select(`
			COUNT(*) AS cnt,
			COALESCE(SUM(total_amount), 0) AS total,
			COALESCE(SUM(credit_note_amount), 0) AS credit_note,
			COALESCE(SUM(GREATEST(total_amount - credit_note_amount - paid_amount, 0)), 0) AS open_payable
		`).
		Where("site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND invoice_date BETWEEN ? AND ?", siteID, from, to)
	if supID != "" {
		invQ = invQ.Where("supplier_id = ?", supID)
	}
	if err := invQ.Scan(&invAgg).Error; err != nil {
		return nil, err
	}
	res.KPI.InvoicePostedCount = invAgg.Cnt
	res.KPI.InvoicePostedTotal = invAgg.Total
	res.KPI.CreditNoteAppliedTotal = invAgg.CreditNote
	res.KPI.OpenPayableTotal = invAgg.OpenPayable

	// 5. Breakdown per Pemasok
	supArgs := []any{siteID, from, to, siteID, from, to, siteID, from, to, siteID, from, to, siteID}
	supFilter := ""
	if supID != "" {
		supFilter = " AND s.id = ?"
		supArgs = append(supArgs, supID)
	}
	if err := db.Raw(`
		SELECT
			s.id AS supplier_id,
			s.code AS supplier_code,
			s.name AS supplier_name,
			COALESCE(po.cnt, 0) AS po_count,
			COALESCE(po.total, 0) AS po_total,
			COALESCE(grn.cnt, 0) AS grn_count,
			COALESCE(grn.total, 0) AS grn_total,
			COALESCE(ret.total, 0) AS return_total,
			COALESCE(inv.total, 0) AS invoice_total,
			COALESCE(inv.credit_note, 0) AS credit_note_applied,
			COALESCE(inv.open_payable, 0) AS open_payable_total
		FROM suppliers s
		LEFT JOIN (
			SELECT supplier_id, COUNT(*) AS cnt, SUM(total_amount) AS total
			FROM purchase_orders
			WHERE site_id = ? AND deleted_at IS NULL AND status IN ('ISSUED','PARTIALLY_RECEIVED','RECEIVED','CLOSED') AND order_date BETWEEN ? AND ?
			GROUP BY supplier_id
		) po ON po.supplier_id = s.id
		LEFT JOIN (
			SELECT supplier_id, COUNT(*) AS cnt, SUM(total_amount) AS total
			FROM goods_receipts
			WHERE site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND receipt_type = 'PO_RECEIPT' AND received_date BETWEEN ? AND ?
			GROUP BY supplier_id
		) grn ON grn.supplier_id = s.id
		LEFT JOIN (
			SELECT supplier_id, SUM(total_amount) AS total
			FROM purchase_returns
			WHERE site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND return_date BETWEEN ? AND ?
			GROUP BY supplier_id
		) ret ON ret.supplier_id = s.id
		LEFT JOIN (
			SELECT supplier_id, SUM(total_amount) AS total, SUM(credit_note_amount) AS credit_note,
				SUM(GREATEST(total_amount - credit_note_amount - paid_amount, 0)) AS open_payable
			FROM purchase_invoices
			WHERE site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND invoice_date BETWEEN ? AND ?
			GROUP BY supplier_id
		) inv ON inv.supplier_id = s.id
		WHERE s.site_id = ? AND s.deleted_at IS NULL
		  AND (COALESCE(po.cnt, 0) > 0 OR COALESCE(grn.cnt, 0) > 0 OR COALESCE(ret.total, 0) > 0 OR COALESCE(inv.total, 0) > 0)`+supFilter+`
		ORDER BY COALESCE(inv.total, 0) DESC, COALESCE(po.total, 0) DESC, s.name ASC
		LIMIT 200
	`, supArgs...).Scan(&res.BySupplier).Error; err != nil {
		return nil, err
	}

	// 6. Breakdown per Item (histori harga beli dari GRN POSTED)
	itemArgs := []any{siteID, siteID, siteID, from, to}
	itemFilter := ""
	if supID != "" {
		itemFilter = " AND g.supplier_id = ?"
		itemArgs = append(itemArgs, supID)
	}
	if err := db.Raw(`
		SELECT
			i.id AS item_id,
			i.code AS item_code,
			i.name AS item_name,
			COALESCE(SUM(gi.base_qty), 0) AS total_base_qty,
			COALESCE(SUM(gi.line_total), 0) AS total_amount,
			COALESCE(MIN(NULLIF(gi.base_hpp, 0)), 0) AS min_unit_price,
			COALESCE(MAX(gi.base_hpp), 0) AS max_unit_price,
			COALESCE((
				SELECT gi2.base_hpp
				FROM goods_receipt_items gi2
				JOIN goods_receipts g2 ON g2.id = gi2.goods_receipt_id
				WHERE g2.site_id = ? AND gi2.item_id = i.id AND g2.deleted_at IS NULL AND g2.status = 'POSTED' AND gi2.is_bonus = FALSE
				ORDER BY g2.received_date DESC, g2.created_at DESC
				LIMIT 1
			), 0) AS last_unit_price,
			COUNT(DISTINCT g.id) AS grn_count
		FROM goods_receipt_items gi
		JOIN goods_receipts g ON g.id = gi.goods_receipt_id
		JOIN items i ON i.id = gi.item_id AND i.site_id = ?
		WHERE g.site_id = ? AND g.deleted_at IS NULL AND g.status = 'POSTED'
		  AND g.receipt_type IN ('PO_RECEIPT','DIRECT_CASH')
		  AND gi.is_bonus = FALSE
		  AND g.received_date BETWEEN ? AND ?`+itemFilter+`
		GROUP BY i.id, i.code, i.name
		ORDER BY SUM(gi.line_total) DESC
		LIMIT 200
	`, itemArgs...).Scan(&res.ByItem).Error; err != nil {
		return nil, err
	}

	// 7. Breakdown Retur per Resolution Type
	retResArgs := []any{siteID, from, to}
	retResFilter := ""
	if supID != "" {
		retResFilter = " AND supplier_id = ?"
		retResArgs = append(retResArgs, supID)
	}
	if err := db.Raw(`
		SELECT
			resolution_type,
			COUNT(*) AS document_count,
			COALESCE(SUM(total_amount), 0) AS total_amount,
			COALESCE(SUM(
				CASE resolution_type
					WHEN 'CREDIT_NOTE' THEN applied_credit_amount
					WHEN 'REPLACEMENT' THEN replaced_amount
					WHEN 'CASH_REFUND' THEN refunded_amount
					WHEN 'GRIR_REDUCTION' THEN total_amount
					ELSE 0
				END
			), 0) AS settled_amount,
			COALESCE(SUM(
				GREATEST(
					total_amount - CASE resolution_type
						WHEN 'CREDIT_NOTE' THEN applied_credit_amount
						WHEN 'REPLACEMENT' THEN replaced_amount
						WHEN 'CASH_REFUND' THEN refunded_amount
						WHEN 'GRIR_REDUCTION' THEN total_amount
						ELSE 0
					END,
					0
				)
			), 0) AS remaining_amount
		FROM purchase_returns
		WHERE site_id = ? AND deleted_at IS NULL AND status = 'POSTED' AND return_date BETWEEN ? AND ?`+retResFilter+`
		GROUP BY resolution_type
		ORDER BY total_amount DESC
	`, retResArgs...).Scan(&res.ReturnsByResolution).Error; err != nil {
		return nil, err
	}

	return res, nil
}
