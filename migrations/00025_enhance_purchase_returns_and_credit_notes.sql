-- +goose Up
-- ========================================================
-- Modul: Purchase Return Multi-Resolution & AP Credit Note
-- (CREDIT_NOTE, REPLACEMENT, GRIR_REDUCTION, CASH_REFUND)
-- ========================================================

-- 1. Seed akun COA kliring retur secara idempoten (jika belum ada)
INSERT INTO chart_of_accounts (
    id, parent_id, parent_code, code, name, description,
    type, position, report_category, cash_flow_activity,
    account_level, is_postable, is_treasury_account, is_control_account,
    currency, is_active, created_at, created_by, updated_at, updated_by
)
SELECT
    '01a10000-0000-7000-8000-000000002118',
    p.id,
    p.code,
    '2118',
    'Nota Kredit / Klaim Retur PBF',
    'Akun kontrol kontra-liabilitas penampung Nota Kredit (Credit Note) retur pembelian sebelum dialokasikan ke Faktur Pembelian (AP)',
    'LIABILITY',
    'DEBIT',
    'SHORT_TERM_LIABILITY',
    'OPERATING',
    COALESCE(p.account_level, 2) + 1,
    TRUE,
    FALSE,
    TRUE,
    'IDR',
    TRUE,
    CURRENT_TIMESTAMP,
    'migration-00025',
    CURRENT_TIMESTAMP,
    'migration-00025'
FROM chart_of_accounts p
WHERE p.code = '2100'
  AND p.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM chart_of_accounts c WHERE c.code = '2118' AND c.deleted_at IS NULL
  );

INSERT INTO chart_of_accounts (
    id, parent_id, parent_code, code, name, description,
    type, position, report_category, cash_flow_activity,
    account_level, is_postable, is_treasury_account, is_control_account,
    currency, is_active, created_at, created_by, updated_at, updated_by
)
SELECT
    '01a10000-0000-7000-8000-000000001139',
    p.id,
    p.code,
    '1139',
    'Persediaan Dalam Retur / Menunggu Barang Pengganti',
    'Akun kontrol sementara nilai barang yang diretur ke PBF dengan skema tukar guling (menunggu penerimaan barang pengganti)',
    'ASSET',
    'DEBIT',
    'CURRENT_ASSET',
    'OPERATING',
    COALESCE(p.account_level, 3) + 1,
    TRUE,
    FALSE,
    TRUE,
    'IDR',
    TRUE,
    CURRENT_TIMESTAMP,
    'migration-00025',
    CURRENT_TIMESTAMP,
    'migration-00025'
FROM chart_of_accounts p
WHERE p.code = '1130'
  AND p.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM chart_of_accounts c WHERE c.code = '1139' AND c.deleted_at IS NULL
  );

INSERT INTO chart_of_accounts (
    id, parent_id, parent_code, code, name, description,
    type, position, report_category, cash_flow_activity,
    account_level, is_postable, is_treasury_account, is_control_account,
    currency, is_active, created_at, created_by, updated_at, updated_by
)
SELECT
    '01a10000-0000-7000-8000-000000001129',
    p.id,
    p.code,
    '1129',
    'Piutang Retur / Refund Pemasok',
    'Akun piutang klaim pengembalian dana tunai/transfer dari pemasok atas retur pembelian',
    'ASSET',
    'DEBIT',
    'CURRENT_ASSET',
    'OPERATING',
    COALESCE(p.account_level, 2) + 1,
    TRUE,
    FALSE,
    FALSE,
    'IDR',
    TRUE,
    CURRENT_TIMESTAMP,
    'migration-00025',
    CURRENT_TIMESTAMP,
    'migration-00025'
FROM chart_of_accounts p
WHERE p.code = '1100'
  AND p.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM chart_of_accounts c WHERE c.code = '1129' AND c.deleted_at IS NULL
  );

-- 2. Ekstensi CHECK constraint stock_movements untuk RETURN_REPLACEMENT
ALTER TABLE stock_movements
    DROP CONSTRAINT IF EXISTS chk_stock_movements_type,
    ADD CONSTRAINT chk_stock_movements_type CHECK (
        movement_type IN (
            'DISPENSE',
            'PURCHASE_RECEIPT',
            'DIRECT_PURCHASE',
            'DONATION_RECEIPT',
            'RETURN_REPLACEMENT',
            'PURCHASE_RETURN',
            'TRANSFER_IN',
            'TRANSFER_OUT',
            'OPNAME_ADJUSTMENT'
        )
    ),
    DROP CONSTRAINT IF EXISTS chk_stock_movements_ref_type,
    ADD CONSTRAINT chk_stock_movements_ref_type CHECK (
        reference_type IN (
            'DISPENSING',
            'PO_RECEIPT',
            'DIRECT_PURCHASE',
            'DONATION_RECEIPT',
            'RETURN_REPLACEMENT',
            'PO_RETURN',
            'TRANSFER',
            'OPNAME'
        )
    );

-- 3. Ekstensi goods_receipts untuk penerimaan barang pengganti (RETURN_REPLACEMENT)
ALTER TABLE goods_receipts
    ADD COLUMN IF NOT EXISTS purchase_return_id VARCHAR(36) REFERENCES purchase_returns(id) ON DELETE RESTRICT;

ALTER TABLE goods_receipts
    DROP CONSTRAINT IF EXISTS chk_grn_receipt_type,
    ADD CONSTRAINT chk_grn_receipt_type CHECK (
        receipt_type IN ('PO_RECEIPT', 'DIRECT_CASH', 'DONATION', 'RETURN_REPLACEMENT')
    ),
    DROP CONSTRAINT IF EXISTS chk_grn_type_refs,
    ADD CONSTRAINT chk_grn_type_refs CHECK (
        (receipt_type = 'PO_RECEIPT' AND purchase_order_id IS NOT NULL AND supplier_id IS NOT NULL AND purchase_return_id IS NULL)
        OR (receipt_type = 'DIRECT_CASH' AND purchase_order_id IS NULL AND purchase_return_id IS NULL)
        OR (receipt_type = 'DONATION' AND purchase_order_id IS NULL AND purchase_return_id IS NULL)
        OR (receipt_type = 'RETURN_REPLACEMENT' AND purchase_order_id IS NULL AND purchase_return_id IS NOT NULL AND supplier_id IS NOT NULL)
    );

CREATE INDEX IF NOT EXISTS idx_goods_receipts_purchase_return_id
    ON goods_receipts(purchase_return_id)
    WHERE purchase_return_id IS NOT NULL;

-- 4. Ekstensi goods_receipt_items untuk pelacakan retur & anti double-deduction
ALTER TABLE goods_receipt_items
    ADD COLUMN IF NOT EXISTS returned_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS returned_grir_qty NUMERIC(15,4) NOT NULL DEFAULT 0;

ALTER TABLE goods_receipt_items
    DROP CONSTRAINT IF EXISTS chk_grn_items_qty,
    ADD CONSTRAINT chk_grn_items_qty CHECK (
        received_qty > 0
        AND base_qty > 0
        AND invoiced_qty >= 0
        AND returned_qty >= 0
        AND returned_qty <= received_qty
        AND returned_grir_qty >= 0
        AND returned_grir_qty <= returned_qty
        AND (invoiced_qty + returned_grir_qty) <= received_qty
    );

-- 5. Ekstensi purchase_returns untuk multi-resolution & saldo Nota Kredit / Pengganti
ALTER TABLE purchase_returns
    ADD COLUMN IF NOT EXISTS resolution_type VARCHAR(30) NOT NULL DEFAULT 'CREDIT_NOTE',
    ADD COLUMN IF NOT EXISTS settlement_status VARCHAR(30) NOT NULL DEFAULT 'PENDING',
    ADD COLUMN IF NOT EXISTS vendor_credit_note_number VARCHAR(100),
    ADD COLUMN IF NOT EXISTS tax_return_note_number VARCHAR(100),
    ADD COLUMN IF NOT EXISTS subtotal NUMERIC(18,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS applied_credit_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS replaced_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

UPDATE purchase_returns
SET subtotal = total_amount,
    settlement_status = CASE
        WHEN status = 'POSTED' THEN 'SETTLED'
        WHEN status = 'CANCELLED' THEN 'CANCELLED'
        ELSE 'PENDING'
    END
WHERE subtotal = 0 AND total_amount > 0;

UPDATE purchase_returns
SET settlement_status = 'CANCELLED'
WHERE status = 'CANCELLED' AND settlement_status = 'PENDING';

ALTER TABLE purchase_returns
    DROP CONSTRAINT IF EXISTS chk_pr_ret_resolution_type,
    ADD CONSTRAINT chk_pr_ret_resolution_type CHECK (
        resolution_type IN ('CREDIT_NOTE', 'REPLACEMENT', 'GRIR_REDUCTION', 'CASH_REFUND')
    ),
    DROP CONSTRAINT IF EXISTS chk_pr_ret_settlement_status,
    ADD CONSTRAINT chk_pr_ret_settlement_status CHECK (
        settlement_status IN (
            'PENDING',
            'OPEN',
            'PARTIALLY_APPLIED',
            'APPLIED',
            'AWAITING_REPLACEMENT',
            'PARTIALLY_REPLACED',
            'REPLACED',
            'AWAITING_REFUND',
            'REFUNDED',
            'SETTLED',
            'CANCELLED'
        )
    ),
    DROP CONSTRAINT IF EXISTS chk_pr_ret_total,
    ADD CONSTRAINT chk_pr_ret_total CHECK (
        subtotal >= 0
        AND tax_amount >= 0
        AND total_amount >= 0
        AND applied_credit_amount >= 0
        AND applied_credit_amount <= total_amount
        AND replaced_amount >= 0
        AND replaced_amount <= total_amount
    );

CREATE INDEX IF NOT EXISTS idx_purchase_returns_open_credit
    ON purchase_returns(supplier_id, status, resolution_type, settlement_status)
    WHERE deleted_at IS NULL;

-- 6. Ekstensi purchase_return_items untuk koreksi PPN Masukan (Nota Retur Pajak)
ALTER TABLE purchase_return_items
    ADD COLUMN IF NOT EXISTS tax_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

ALTER TABLE purchase_return_items
    DROP CONSTRAINT IF EXISTS chk_pr_ret_items_amounts,
    ADD CONSTRAINT chk_pr_ret_items_amounts CHECK (
        unit_hpp_snapshot >= 0
        AND tax_percent >= 0
        AND tax_percent <= 100
        AND tax_amount >= 0
        AND line_total >= 0
    );

-- 7. Ekstensi purchase_invoices & tabel alokasi Nota Kredit (M:N)
ALTER TABLE purchase_invoices
    ADD COLUMN IF NOT EXISTS credit_note_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

ALTER TABLE purchase_invoices
    DROP CONSTRAINT IF EXISTS chk_pinv_amounts,
    ADD CONSTRAINT chk_pinv_amounts CHECK (
        subtotal >= 0
        AND discount_amount >= 0
        AND tax_amount >= 0
        AND total_amount >= 0
        AND credit_note_amount >= 0
        AND credit_note_amount <= total_amount
        AND paid_amount >= 0
        AND (paid_amount + credit_note_amount) <= total_amount
    );

CREATE TABLE IF NOT EXISTS purchase_invoice_credit_allocations (
    id VARCHAR(36) PRIMARY KEY,
    purchase_invoice_id VARCHAR(36) NOT NULL REFERENCES purchase_invoices(id) ON DELETE RESTRICT,
    purchase_return_id VARCHAR(36) NOT NULL REFERENCES purchase_returns(id) ON DELETE RESTRICT,
    return_number VARCHAR(50) NOT NULL,
    vendor_credit_note_number VARCHAR(100),
    credit_coa_code VARCHAR(50) NOT NULL,
    allocated_amount NUMERIC(18,2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_pinv_credit_alloc_amount CHECK (allocated_amount > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_pinv_credit_alloc_pair
    ON purchase_invoice_credit_allocations(purchase_invoice_id, purchase_return_id);
CREATE INDEX IF NOT EXISTS idx_pinv_credit_alloc_return_id
    ON purchase_invoice_credit_allocations(purchase_return_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM stock_movements WHERE movement_type = 'RETURN_REPLACEMENT' OR reference_type = 'RETURN_REPLACEMENT') THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat mutasi stok bertipe RETURN_REPLACEMENT';
    END IF;
    IF EXISTS (SELECT 1 FROM purchase_invoice_credit_allocations) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat alokasi Nota Kredit pada tabel purchase_invoice_credit_allocations';
    END IF;
    IF EXISTS (SELECT 1 FROM goods_receipts WHERE receipt_type = 'RETURN_REPLACEMENT') THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat dokumen goods_receipts bertipe RETURN_REPLACEMENT';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS purchase_invoice_credit_allocations;

ALTER TABLE purchase_invoices
    DROP CONSTRAINT IF EXISTS chk_pinv_amounts,
    ADD CONSTRAINT chk_pinv_amounts CHECK (
        subtotal >= 0 AND discount_amount >= 0 AND tax_amount >= 0 AND total_amount >= 0 AND paid_amount >= 0 AND paid_amount <= total_amount
    ),
    DROP COLUMN IF EXISTS credit_note_amount;

ALTER TABLE purchase_return_items
    DROP CONSTRAINT IF EXISTS chk_pr_ret_items_amounts,
    ADD CONSTRAINT chk_pr_ret_items_amounts CHECK (unit_hpp_snapshot >= 0 AND line_total >= 0),
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS tax_percent;

DROP INDEX IF EXISTS idx_purchase_returns_open_credit;
ALTER TABLE purchase_returns
    DROP CONSTRAINT IF EXISTS chk_pr_ret_total,
    ADD CONSTRAINT chk_pr_ret_total CHECK (total_amount >= 0),
    DROP CONSTRAINT IF EXISTS chk_pr_ret_settlement_status,
    DROP CONSTRAINT IF EXISTS chk_pr_ret_resolution_type,
    DROP COLUMN IF EXISTS replaced_amount,
    DROP COLUMN IF EXISTS applied_credit_amount,
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS subtotal,
    DROP COLUMN IF EXISTS tax_return_note_number,
    DROP COLUMN IF EXISTS vendor_credit_note_number,
    DROP COLUMN IF EXISTS settlement_status,
    DROP COLUMN IF EXISTS resolution_type;

ALTER TABLE goods_receipt_items
    DROP CONSTRAINT IF EXISTS chk_grn_items_qty,
    ADD CONSTRAINT chk_grn_items_qty CHECK (
        received_qty > 0 AND base_qty > 0 AND invoiced_qty >= 0 AND invoiced_qty <= received_qty
    ),
    DROP COLUMN IF EXISTS returned_grir_qty,
    DROP COLUMN IF EXISTS returned_qty;

DROP INDEX IF EXISTS idx_goods_receipts_purchase_return_id;
ALTER TABLE goods_receipts
    DROP CONSTRAINT IF EXISTS chk_grn_type_refs,
    ADD CONSTRAINT chk_grn_type_refs CHECK (
        (receipt_type = 'PO_RECEIPT' AND purchase_order_id IS NOT NULL AND supplier_id IS NOT NULL)
        OR (receipt_type = 'DIRECT_CASH' AND purchase_order_id IS NULL)
        OR (receipt_type = 'DONATION' AND purchase_order_id IS NULL)
    ),
    DROP CONSTRAINT IF EXISTS chk_grn_receipt_type,
    ADD CONSTRAINT chk_grn_receipt_type CHECK (
        receipt_type IN ('PO_RECEIPT', 'DIRECT_CASH', 'DONATION')
    ),
    DROP COLUMN IF EXISTS purchase_return_id;

ALTER TABLE stock_movements
    DROP CONSTRAINT IF EXISTS chk_stock_movements_ref_type,
    ADD CONSTRAINT chk_stock_movements_ref_type CHECK (
        reference_type IN (
            'DISPENSING',
            'PO_RECEIPT',
            'DIRECT_PURCHASE',
            'DONATION_RECEIPT',
            'PO_RETURN',
            'TRANSFER',
            'OPNAME'
        )
    ),
    DROP CONSTRAINT IF EXISTS chk_stock_movements_type,
    ADD CONSTRAINT chk_stock_movements_type CHECK (
        movement_type IN (
            'DISPENSE',
            'PURCHASE_RECEIPT',
            'DIRECT_PURCHASE',
            'DONATION_RECEIPT',
            'PURCHASE_RETURN',
            'TRANSFER_IN',
            'TRANSFER_OUT',
            'OPNAME_ADJUSTMENT'
        )
    );

DELETE FROM chart_of_accounts
WHERE created_by = 'migration-00025'
  AND code IN ('2118', '1139', '1129');
