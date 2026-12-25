package procurement_test

import (
	"sort"
	"sync"
	"testing"

	"hosim-go/internal/inventory"
	"hosim-go/internal/procurement/invoice"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/receipt"
	"hosim-go/internal/procurement/requisition"
	"hosim-go/internal/procurement/supplier"

	"gorm.io/gorm/schema"
)

func TestGORMColumnNamesMatchMigrations(t *testing.T) {
	tests := []struct {
		name        string
		model       any
		wantTable   string
		wantColumns []string
	}{
		// Migration 00020: inventory
		{
			name:      "inventory.StockBalance",
			model:     &inventory.StockBalance{},
			wantTable: "stock_balances",
			wantColumns: []string{
				"id", "site_id", "storage_id", "item_id", "quantity", "reserved_quantity",
				"min_stock", "max_stock", "created_at", "created_by", "updated_at", "updated_by",
			},
		},
		{
			name:      "inventory.StockBatch",
			model:     &inventory.StockBatch{},
			wantTable: "stock_batches",
			wantColumns: []string{
				"id", "stock_balance_id", "batch_number", "expired_date", "quantity",
				"hna", "purchase_price", "is_active", "created_at", "created_by", "updated_at", "updated_by",
			},
		},
		{
			name:      "inventory.StockMovement",
			model:     &inventory.StockMovement{},
			wantTable: "stock_movements",
			wantColumns: []string{
				"id", "stock_balance_id", "stock_batch_id", "movement_type", "quantity",
				"balance_before", "balance_after", "unit_purchase_price", "reference_type",
				"reference_id", "notes", "created_at", "created_by",
			},
		},
		{
			name:      "inventory.InventoryIdempotencyKey",
			model:     &inventory.InventoryIdempotencyKey{},
			wantTable: "inventory_idempotency_keys",
			wantColumns: []string{
				"site_id", "idempotency_key", "operation", "reference_id", "response_payload", "created_at",
			},
		},
		{
			name:      "inventory.StockOpname",
			model:     &inventory.StockOpname{},
			wantTable: "stock_opnames",
			wantColumns: []string{
				"id", "site_id", "opname_number", "opname_type", "storage_id", "opname_date",
				"contra_coa_code", "reason", "total_variance_value", "status",
				"idempotency_key", "journal_entry_id", "posted_at", "posted_by",
				"cancelled_at", "cancelled_by", "cancel_reason",
				"created_at", "created_by", "updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "inventory.StockOpnameItem",
			model:     &inventory.StockOpnameItem{},
			wantTable: "stock_opname_items",
			wantColumns: []string{
				"id", "stock_opname_id", "item_id", "batch_number", "expired_date",
				"system_qty", "physical_qty", "variance_qty", "unit_hna", "unit_cost",
				"variance_value", "stock_balance_id", "stock_batch_id", "stock_movement_id", "notes",
			},
		},
		{
			name:      "inventory.StockTransferRequest",
			model:     &inventory.StockTransferRequest{},
			wantTable: "stock_transfer_requests",
			wantColumns: []string{
				"id", "site_id", "request_number", "from_storage_id", "to_storage_id", "request_date",
				"priority", "status", "notes", "idempotency_key",
				"submitted_at", "submitted_by", "approved_at", "approved_by",
				"fulfilled_at", "fulfilled_by", "rejected_at", "rejected_by", "rejection_reason",
				"cancelled_at", "cancelled_by", "cancel_reason",
				"created_at", "created_by", "updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "inventory.DistributionRequest",
			model:     &inventory.DistributionRequest{},
			wantTable: "distribution_requests",
			wantColumns: []string{
				"id", "site_id", "request_number", "from_storage_id", "to_storage_id", "request_date",
				"priority", "status", "notes", "proposed_at", "proposed_by",
				"processed_at", "processed_by", "closed_at", "closed_by", "close_reason",
				"rejected_at", "rejected_by", "rejection_reason",
				"cancelled_at", "cancelled_by", "cancel_reason",
				"created_at", "created_by", "updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "inventory.StockDistribution",
			model:     &inventory.StockDistribution{},
			wantTable: "stock_distributions",
			wantColumns: []string{
				"id", "site_id", "distribution_number", "distribution_request_id",
				"from_storage_id", "virtual_storage_id", "to_storage_id", "distribution_date",
				"status", "has_discrepancy", "notes",
				"deliver_idempotency_key", "confirm_idempotency_key",
				"approved_at", "approved_by", "delivered_at", "delivered_by",
				"confirmed_at", "confirmed_by", "confirmation_notes",
				"rejected_at", "rejected_by", "rejection_reason",
				"cancelled_at", "cancelled_by", "cancel_reason",
				"created_at", "created_by", "updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "inventory.StockTransferRequestItem",
			model:     &inventory.StockTransferRequestItem{},
			wantTable: "stock_transfer_request_items",
			wantColumns: []string{
				"id", "transfer_request_id", "item_id", "requested_qty",
				"approved_qty", "fulfilled_qty", "notes",
			},
		},

		// Migration 00021: procurement
		{
			name:      "supplier.Supplier",
			model:     &supplier.Supplier{},
			wantTable: "suppliers",
			wantColumns: []string{
				"id", "site_id", "code", "name", "supplier_type", "npwp", "pbf_license_number",
				"pbf_license_expiry", "is_pkp", "payment_term_days", "payable_coa_code",
				"phone", "email", "address", "bank_name", "bank_account_number",
				"bank_account_holder", "is_active", "created_at", "created_by",
				"updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "supplier.SupplierItem",
			model:     &supplier.SupplierItem{},
			wantTable: "supplier_items",
			wantColumns: []string{
				"id", "site_id", "supplier_id", "item_id", "unit_id", "supplier_item_code",
				"supplier_item_name", "unit_price", "discount_1_percent", "discount_2_percent",
				"lead_time_days", "min_order_qty", "is_preferred", "is_active",
				"last_quoted_date", "notes", "created_at", "created_by", "updated_at",
				"updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "requisition.PurchaseRequisition",
			model:     &requisition.PurchaseRequisition{},
			wantTable: "purchase_requisitions",
			wantColumns: []string{
				"id", "site_id", "pr_number", "department_id", "target_storage_id",
				"product_line_id", "order_category", "is_cito",
				"request_date", "needed_by_date", "priority", "status", "notes",
				"submitted_at", "submitted_by", "approved_at", "approved_by",
				"rejected_at", "rejected_by", "rejection_reason",
				"cancelled_at", "cancelled_by", "cancel_reason", "created_at", "created_by",
				"updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "requisition.PurchaseRequisitionItem",
			model:     &requisition.PurchaseRequisitionItem{},
			wantTable: "purchase_requisition_items",
			wantColumns: []string{
				"id", "purchase_requisition_id", "item_id", "unit_id", "unit_name",
				"conversion_factor", "requested_qty", "ordered_qty", "estimated_unit_price",
				"item_status", "rejection_reason", "preferred_supplier_id",
				"discount_1_percent", "discount_2_percent", "specifications", "notes",
			},
		},
		{
			name:      "purchaseorder.PurchaseOrder",
			model:     &purchaseorder.PurchaseOrder{},
			wantTable: "purchase_orders",
			wantColumns: []string{
				"id", "site_id", "po_number", "supplier_id", "order_category", "target_storage_id",
				"order_date", "expired_date", "expected_delivery_date", "is_cito",
				"purchase_type", "product_line_id", "cost_center_id", "delivery_term",
				"reference_number", "secondary_reference_number", "payment_term_days",
				"payment_terms_note", "use_installment_terms", "is_tax_capitalized",
				"pharmacist_name", "pharmacist_sipa", "status", "subtotal", "discount_amount",
				"tax_amount", "additional_cost_amount", "total_amount",
				"submitted_at", "submitted_by", "approved_at", "approved_by",
				"issued_at", "issued_by", "closed_at", "closed_by", "close_reason",
				"close_reason_code", "replaced_by_po_id", "replaces_po_id",
				"cancelled_at", "cancelled_by", "cancel_reason", "notes", "created_at",
				"created_by", "updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "purchaseorder.PurchaseOrderItem",
			model:     &purchaseorder.PurchaseOrderItem{},
			wantTable: "purchase_order_items",
			wantColumns: []string{
				"id", "purchase_order_id", "pr_item_id", "item_id", "unit_id", "unit_name",
				"conversion_factor", "ordered_qty", "received_qty", "returned_qty",
				"is_bonus", "supplier_item_code", "budget_category",
				"unit_hna", "unit_price", "discount_percent", "discount_amount",
				"discount_2_percent", "discount_2_amount", "tax_percent", "tax_amount",
				"line_total", "specifications",
			},
		},
		{
			name:      "purchaseorder.PurchaseOrderAdditionalCost",
			model:     &purchaseorder.PurchaseOrderAdditionalCost{},
			wantTable: "purchase_order_additional_costs",
			wantColumns: []string{
				"id", "purchase_order_id", "cost_type", "description", "amount", "coa_code", "created_at",
			},
		},
		{
			name:      "purchaseorder.PurchaseOrderPaymentTerm",
			model:     &purchaseorder.PurchaseOrderPaymentTerm{},
			wantTable: "purchase_order_payment_terms",
			wantColumns: []string{
				"id", "purchase_order_id", "term_sequence", "term_name", "percentage",
				"amount", "due_trigger", "due_days", "due_date", "notes", "created_at",
			},
		},
		{
			name:      "receipt.GoodsReceipt",
			model:     &receipt.GoodsReceipt{},
			wantTable: "goods_receipts",
			wantColumns: []string{
				"id", "site_id", "grn_number", "receipt_type", "purchase_order_id", "purchase_return_id", "supplier_id", "donor_name",
				"storage_id", "delivery_note_number", "received_date", "is_tax_capitalized",
				"gr_ir_coa_code", "cash_coa_code", "donation_coa_code",
				"subtotal", "discount_amount", "tax_amount", "additional_cost_amount", "total_amount", "status",
				"idempotency_key", "journal_entry_id", "posted_at", "posted_by",
				"cancelled_at", "cancelled_by", "cancel_reason", "notes", "created_at",
				"created_by", "updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "receipt.GoodsReceiptItem",
			model:     &receipt.GoodsReceiptItem{},
			wantTable: "goods_receipt_items",
			wantColumns: []string{
				"id", "goods_receipt_id", "po_item_id", "item_id", "item_type", "unit_id",
				"unit_name", "conversion_factor", "received_qty", "invoiced_qty", "returned_qty", "returned_grir_qty", "base_qty",
				"batch_number", "expired_date", "is_bonus", "unit_hna", "unit_price",
				"discount_amount", "discount_2_amount", "tax_amount", "line_total", "base_hpp",
				"stock_batch_id", "stock_movement_id", "serial_number",
			},
		},
		{
			name:      "receipt.PurchaseReturn",
			model:     &receipt.PurchaseReturn{},
			wantTable: "purchase_returns",
			wantColumns: []string{
				"id", "site_id", "return_number", "supplier_id", "goods_receipt_id", "storage_id",
				"return_date", "reason", "resolution_type", "settlement_status",
				"vendor_credit_note_number", "tax_return_note_number", "credit_coa_code",
				"subtotal", "tax_amount", "total_amount", "applied_credit_amount", "replaced_amount", "refunded_amount", "status",
				"idempotency_key", "journal_entry_id", "posted_at", "posted_by",
				"cancelled_at", "cancelled_by", "cancel_reason", "created_at", "created_by",
				"updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "receipt.PurchaseReturnItem",
			model:     &receipt.PurchaseReturnItem{},
			wantTable: "purchase_return_items",
			wantColumns: []string{
				"id", "purchase_return_id", "grn_item_id", "item_id", "unit_id", "unit_name",
				"conversion_factor", "return_qty", "base_qty", "batch_number", "expired_date",
				"unit_hpp_snapshot", "tax_percent", "tax_amount", "line_total", "stock_batch_id", "stock_movement_id",
			},
		},
		{
			name:      "receipt.PurchaseReturnRefund",
			model:     &receipt.PurchaseReturnRefund{},
			wantTable: "purchase_return_refunds",
			wantColumns: []string{
				"id", "site_id", "purchase_return_id", "refund_number", "refund_date", "payment_method",
				"treasury_coa_code", "reference_number", "amount", "notes", "status",
				"idempotency_key", "void_idempotency_key", "journal_entry_id", "reversal_journal_entry_id",
				"voided_at", "voided_by", "void_reason", "created_at", "created_by",
				"updated_at", "updated_by", "deleted_at",
			},
		},
		{
			name:      "invoice.PurchaseInvoice",
			model:     &invoice.PurchaseInvoice{},
			wantTable: "purchase_invoices",
			wantColumns: []string{
				"id", "site_id", "invoice_number", "vendor_invoice_number", "tax_invoice_number",
				"supplier_id", "invoice_date", "due_date", "payable_coa_code", "gr_ir_coa_code",
				"subtotal", "discount_amount", "tax_amount", "additional_cost_amount", "total_amount", "credit_note_amount", "paid_amount",
				"status", "payment_status", "idempotency_key", "journal_entry_id",
				"matched_at", "matched_by", "posted_at", "posted_by", "voided_at",
				"voided_by", "void_reason", "notes", "created_at", "created_by",
				"updated_at", "updated_by", "deleted_at", "deleted_by",
			},
		},
		{
			name:      "invoice.PurchaseInvoiceCreditAllocation",
			model:     &invoice.PurchaseInvoiceCreditAllocation{},
			wantTable: "purchase_invoice_credit_allocations",
			wantColumns: []string{
				"id", "purchase_invoice_id", "purchase_return_id", "return_number",
				"vendor_credit_note_number", "credit_coa_code", "allocated_amount", "created_at",
			},
		},
		{
			name:      "invoice.PurchaseInvoiceItem",
			model:     &invoice.PurchaseInvoiceItem{},
			wantTable: "purchase_invoice_items",
			wantColumns: []string{
				"id", "purchase_invoice_id", "po_item_id", "grn_item_id", "item_id",
				"invoiced_qty", "unit_price", "discount_amount", "tax_amount", "line_total",
				"grn_matched_amount", "variance_amount",
			},
		},
		{
			name:      "invoice.PurchaseInvoiceSettlement",
			model:     &invoice.PurchaseInvoiceSettlement{},
			wantTable: "purchase_invoice_settlements",
			wantColumns: []string{
				"id", "site_id", "purchase_invoice_id", "payment_ref_id", "payment_date", "amount",
				"idempotency_key", "is_reversed", "reversal_date", "reversed_at",
				"reversed_by", "reversal_reason", "reversal_idempotency_key",
				"created_at", "created_by",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := schema.Parse(tc.model, &sync.Map{}, schema.NamingStrategy{})
			if err != nil {
				t.Fatalf("schema.Parse(%s) failed: %v", tc.name, err)
			}
			if parsed.Table != tc.wantTable {
				t.Fatalf("table = %q, want %q", parsed.Table, tc.wantTable)
			}

			gotSet := make(map[string]bool, len(parsed.DBNames))
			for _, col := range parsed.DBNames {
				gotSet[col] = true
			}
			wantSet := make(map[string]bool, len(tc.wantColumns))
			for _, col := range tc.wantColumns {
				wantSet[col] = true
			}

			var missing, extra []string
			for _, col := range tc.wantColumns {
				if !gotSet[col] {
					missing = append(missing, col)
				}
			}
			for _, col := range parsed.DBNames {
				if !wantSet[col] {
					extra = append(extra, col)
				}
			}
			sort.Strings(missing)
			sort.Strings(extra)

			if len(missing) > 0 || len(extra) > 0 {
				t.Fatalf("column mismatch for %s (%s): missing=%v extra=%v", tc.name, parsed.Table, missing, extra)
			}
		})
	}
}
