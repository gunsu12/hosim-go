package persistence_test

import (
	"sort"
	"sync"
	"testing"

	"hosim-go/internal/finance/treasury/persistence"

	"gorm.io/gorm/schema"
)

func TestGORMColumnNamesMatchMigration00024(t *testing.T) {
	tests := []struct {
		name        string
		model       any
		wantTable   string
		wantColumns []string
	}{
		{
			name:      "APPaymentRecord",
			model:     &persistence.APPaymentRecord{},
			wantTable: "ap_payments",
			wantColumns: []string{
				"id", "site_id", "payment_number", "supplier_id", "payment_date", "payment_method",
				"treasury_coa_code", "reference_number", "total_allocated_amount",
				"bank_fee_amount", "bank_fee_coa_code",
				"early_discount_amount", "early_discount_coa_code",
				"withholding_tax_amount", "withholding_tax_coa_code",
				"withholding_tax_type", "withholding_tax_ref",
				"vendor_transfer_amount", "net_cash_amount", "notes", "status",
				"idempotency_key", "void_idempotency_key",
				"journal_entry_id", "reversal_journal_entry_id", "reversal_date",
				"submitted_at", "submitted_by", "approved_at", "approved_by",
				"rejected_at", "rejected_by", "rejection_reason",
				"posted_at", "posted_by", "voided_at", "voided_by", "void_reason",
				"cancelled_at", "cancelled_by", "cancel_reason",
				"created_at", "created_by", "updated_at", "updated_by",
				"deleted_at", "deleted_by",
			},
		},
		{
			name:      "APPaymentAllocationRecord",
			model:     &persistence.APPaymentAllocationRecord{},
			wantTable: "ap_payment_allocations",
			wantColumns: []string{
				"id", "ap_payment_id", "purchase_invoice_id", "invoice_number",
				"payable_coa_code", "allocated_amount", "settlement_id", "notes",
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
