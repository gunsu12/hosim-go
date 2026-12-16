-- +goose Up
-- ========================================================
-- Modul: Procurement & Inventory Operational Enhancements
-- (Smart Reorder, PR Approval Queue & Workbench, Supplier Pricelist,
--  Tiered Discounts, Bonus Stock, Additional Costs, Close & New PO,
--  Direct Cash Purchase, Donation/Hibah Receipt)
-- ========================================================

-- 1. Ekstensi tipe movement & reference stock_movements untuk Donasi & Pembelian Tunai
ALTER TABLE stock_movements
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
    ),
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
    );

-- 2. Master Supplier Item Pricelist (Katalog Harga PBF & Supplier)
CREATE TABLE IF NOT EXISTS supplier_items (
    id VARCHAR(36) PRIMARY KEY,
    supplier_id VARCHAR(36) NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    unit_id VARCHAR(36) REFERENCES item_units(id) ON DELETE RESTRICT,
    supplier_item_code VARCHAR(100),
    supplier_item_name VARCHAR(200),
    unit_price NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_1_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    discount_2_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    lead_time_days INTEGER NOT NULL DEFAULT 3,
    min_order_qty NUMERIC(15,4) NOT NULL DEFAULT 1,
    is_preferred BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_quoted_date DATE,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_supplier_items_price CHECK (unit_price >= 0),
    CONSTRAINT chk_supplier_items_disc CHECK (
        discount_1_percent >= 0 AND discount_1_percent <= 100
        AND discount_2_percent >= 0 AND discount_2_percent <= 100
    ),
    CONSTRAINT chk_supplier_items_lead_qty CHECK (lead_time_days >= 0 AND min_order_qty > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_supplier_items_supplier_item
    ON supplier_items(supplier_id, item_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_supplier_items_item_id ON supplier_items(item_id);
CREATE INDEX IF NOT EXISTS idx_supplier_items_preferred
    ON supplier_items(item_id, is_preferred) WHERE is_preferred = TRUE AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_supplier_items_deleted_at ON supplier_items(deleted_at);

-- 3. Ekstensi Purchase Requisitions & PR Items
ALTER TABLE purchase_requisitions
    ADD COLUMN IF NOT EXISTS product_line_id VARCHAR(36) REFERENCES item_product_lines(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS order_category VARCHAR(30),
    ADD COLUMN IF NOT EXISTS is_cito BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE purchase_requisitions
    DROP CONSTRAINT IF EXISTS chk_pr_order_category,
    ADD CONSTRAINT chk_pr_order_category CHECK (
        order_category IS NULL OR order_category IN (
            'REGULAR', 'NARCOTIC', 'PSYCHOTROPIC', 'PRECURSOR', 'OOT', 'ASSET', 'NON_MEDICAL'
        )
    );

CREATE INDEX IF NOT EXISTS idx_purchase_requisitions_product_line
    ON purchase_requisitions(product_line_id) WHERE product_line_id IS NOT NULL;

ALTER TABLE purchase_requisition_items
    ADD COLUMN IF NOT EXISTS item_status VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    ADD COLUMN IF NOT EXISTS rejection_reason TEXT,
    ADD COLUMN IF NOT EXISTS preferred_supplier_id VARCHAR(36) REFERENCES suppliers(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS discount_1_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS discount_2_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS specifications TEXT;

ALTER TABLE purchase_requisition_items
    DROP CONSTRAINT IF EXISTS chk_pr_items_status,
    ADD CONSTRAINT chk_pr_items_status CHECK (
        item_status IN ('PENDING', 'APPROVED', 'REJECTED', 'CONVERTED', 'CLOSED')
    ),
    DROP CONSTRAINT IF EXISTS chk_pr_items_disc,
    ADD CONSTRAINT chk_pr_items_disc CHECK (
        discount_1_percent >= 0 AND discount_1_percent <= 100
        AND discount_2_percent >= 0 AND discount_2_percent <= 100
    );

CREATE INDEX IF NOT EXISTS idx_pr_items_status ON purchase_requisition_items(item_status);
CREATE INDEX IF NOT EXISTS idx_pr_items_preferred_supplier
    ON purchase_requisition_items(preferred_supplier_id) WHERE preferred_supplier_id IS NOT NULL;

-- 4. Ekstensi Purchase Orders, PO Items & Additional Costs
ALTER TABLE purchase_orders
    ADD COLUMN IF NOT EXISTS expired_date DATE,
    ADD COLUMN IF NOT EXISTS is_cito BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS purchase_type VARCHAR(20) NOT NULL DEFAULT 'ROUTINE',
    ADD COLUMN IF NOT EXISTS product_line_id VARCHAR(36) REFERENCES item_product_lines(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS cost_center_id VARCHAR(36),
    ADD COLUMN IF NOT EXISTS delivery_term VARCHAR(30) NOT NULL DEFAULT 'BUYER_WAREHOUSE',
    ADD COLUMN IF NOT EXISTS reference_number VARCHAR(100),
    ADD COLUMN IF NOT EXISTS secondary_reference_number VARCHAR(100),
    ADD COLUMN IF NOT EXISTS payment_terms_note TEXT,
    ADD COLUMN IF NOT EXISTS use_installment_terms BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS additional_cost_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS close_reason_code VARCHAR(50),
    ADD COLUMN IF NOT EXISTS replaced_by_po_id VARCHAR(36) REFERENCES purchase_orders(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS replaces_po_id VARCHAR(36) REFERENCES purchase_orders(id) ON DELETE SET NULL;

ALTER TABLE purchase_orders
    DROP CONSTRAINT IF EXISTS chk_po_purchase_type,
    ADD CONSTRAINT chk_po_purchase_type CHECK (purchase_type IN ('ROUTINE', 'NON_ROUTINE', 'CITO')),
    DROP CONSTRAINT IF EXISTS chk_po_delivery_term,
    ADD CONSTRAINT chk_po_delivery_term CHECK (
        delivery_term IN ('BUYER_WAREHOUSE', 'SUPPLIER_WAREHOUSE', 'CIF', 'FOB')
    ),
    DROP CONSTRAINT IF EXISTS chk_po_additional_cost,
    ADD CONSTRAINT chk_po_additional_cost CHECK (additional_cost_amount >= 0);

CREATE INDEX IF NOT EXISTS idx_purchase_orders_product_line
    ON purchase_orders(product_line_id) WHERE product_line_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_orders_cost_center
    ON purchase_orders(cost_center_id) WHERE cost_center_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_orders_replaced_by
    ON purchase_orders(replaced_by_po_id) WHERE replaced_by_po_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_orders_replaces
    ON purchase_orders(replaces_po_id) WHERE replaces_po_id IS NOT NULL;

ALTER TABLE purchase_order_items
    ADD COLUMN IF NOT EXISTS is_bonus BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS supplier_item_code VARCHAR(100),
    ADD COLUMN IF NOT EXISTS budget_category VARCHAR(30) NOT NULL DEFAULT 'ROUTINE',
    ADD COLUMN IF NOT EXISTS discount_2_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS discount_2_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS specifications TEXT;

ALTER TABLE purchase_order_items
    DROP CONSTRAINT IF EXISTS chk_po_items_budget_cat,
    ADD CONSTRAINT chk_po_items_budget_cat CHECK (
        budget_category IN ('ROUTINE', 'NON_ROUTINE', 'EMERGENCY', 'HIBAH')
    ),
    DROP CONSTRAINT IF EXISTS chk_po_items_disc2,
    ADD CONSTRAINT chk_po_items_disc2 CHECK (
        discount_2_percent >= 0 AND discount_2_percent <= 100 AND discount_2_amount >= 0
    );

CREATE TABLE IF NOT EXISTS purchase_order_additional_costs (
    id VARCHAR(36) PRIMARY KEY,
    purchase_order_id VARCHAR(36) NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    cost_type VARCHAR(50) NOT NULL,
    description VARCHAR(255) NOT NULL,
    amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    coa_code VARCHAR(50),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_po_add_costs_amount CHECK (amount >= 0)
);

CREATE INDEX IF NOT EXISTS idx_po_additional_costs_po_id
    ON purchase_order_additional_costs(purchase_order_id);

-- 5. Ekstensi Goods Receipts (PO_RECEIPT, DIRECT_CASH, DONATION) & GRN Items
ALTER TABLE goods_receipts
    ALTER COLUMN purchase_order_id DROP NOT NULL,
    ALTER COLUMN supplier_id DROP NOT NULL;

ALTER TABLE goods_receipts
    ADD COLUMN IF NOT EXISTS receipt_type VARCHAR(30) NOT NULL DEFAULT 'PO_RECEIPT',
    ADD COLUMN IF NOT EXISTS donor_name VARCHAR(200),
    ADD COLUMN IF NOT EXISTS cash_coa_code VARCHAR(50),
    ADD COLUMN IF NOT EXISTS donation_coa_code VARCHAR(50),
    ADD COLUMN IF NOT EXISTS additional_cost_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

ALTER TABLE goods_receipts
    DROP CONSTRAINT IF EXISTS chk_grn_receipt_type,
    ADD CONSTRAINT chk_grn_receipt_type CHECK (
        receipt_type IN ('PO_RECEIPT', 'DIRECT_CASH', 'DONATION')
    ),
    DROP CONSTRAINT IF EXISTS chk_grn_additional_cost,
    ADD CONSTRAINT chk_grn_additional_cost CHECK (additional_cost_amount >= 0),
    DROP CONSTRAINT IF EXISTS chk_grn_type_refs,
    ADD CONSTRAINT chk_grn_type_refs CHECK (
        (receipt_type = 'PO_RECEIPT' AND purchase_order_id IS NOT NULL AND supplier_id IS NOT NULL)
        OR (receipt_type = 'DIRECT_CASH' AND purchase_order_id IS NULL)
        OR (receipt_type = 'DONATION' AND purchase_order_id IS NULL)
    );

CREATE INDEX IF NOT EXISTS idx_goods_receipts_receipt_type ON goods_receipts(receipt_type);

ALTER TABLE goods_receipt_items
    ALTER COLUMN po_item_id DROP NOT NULL;

ALTER TABLE goods_receipt_items
    ADD COLUMN IF NOT EXISTS is_bonus BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS discount_2_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

ALTER TABLE goods_receipt_items
    DROP CONSTRAINT IF EXISTS chk_grn_items_disc2,
    ADD CONSTRAINT chk_grn_items_disc2 CHECK (discount_2_amount >= 0);

-- 6. Ekstensi Purchase Invoices (Biaya Tambahan Faktur)
ALTER TABLE purchase_invoices
    ADD COLUMN IF NOT EXISTS additional_cost_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

ALTER TABLE purchase_invoices
    DROP CONSTRAINT IF EXISTS chk_pinv_additional_cost,
    ADD CONSTRAINT chk_pinv_additional_cost CHECK (additional_cost_amount >= 0);

-- +goose Down
-- Catatan: Rollback menghapus kolom/tabel baru; data DIRECT_CASH/DONATION/BONUS yang terlanjur ada harus dibersihkan sebelum restore NOT NULL.

ALTER TABLE purchase_invoices
    DROP CONSTRAINT IF EXISTS chk_pinv_additional_cost,
    DROP COLUMN IF EXISTS additional_cost_amount;

ALTER TABLE goods_receipt_items
    DROP CONSTRAINT IF EXISTS chk_grn_items_disc2,
    DROP COLUMN IF EXISTS discount_2_amount,
    DROP COLUMN IF EXISTS is_bonus;

DROP INDEX IF EXISTS idx_goods_receipts_receipt_type;
ALTER TABLE goods_receipts
    DROP CONSTRAINT IF EXISTS chk_grn_type_refs,
    DROP CONSTRAINT IF EXISTS chk_grn_additional_cost,
    DROP CONSTRAINT IF EXISTS chk_grn_receipt_type,
    DROP COLUMN IF EXISTS additional_cost_amount,
    DROP COLUMN IF EXISTS donation_coa_code,
    DROP COLUMN IF EXISTS cash_coa_code,
    DROP COLUMN IF EXISTS donor_name,
    DROP COLUMN IF EXISTS receipt_type;

DROP TABLE IF EXISTS purchase_order_additional_costs;

ALTER TABLE purchase_order_items
    DROP CONSTRAINT IF EXISTS chk_po_items_disc2,
    DROP CONSTRAINT IF EXISTS chk_po_items_budget_cat,
    DROP COLUMN IF EXISTS specifications,
    DROP COLUMN IF EXISTS discount_2_amount,
    DROP COLUMN IF EXISTS discount_2_percent,
    DROP COLUMN IF EXISTS budget_category,
    DROP COLUMN IF EXISTS supplier_item_code,
    DROP COLUMN IF EXISTS is_bonus;

DROP INDEX IF EXISTS idx_purchase_orders_replaces;
DROP INDEX IF EXISTS idx_purchase_orders_replaced_by;
DROP INDEX IF EXISTS idx_purchase_orders_cost_center;
DROP INDEX IF EXISTS idx_purchase_orders_product_line;
ALTER TABLE purchase_orders
    DROP CONSTRAINT IF EXISTS chk_po_additional_cost,
    DROP CONSTRAINT IF EXISTS chk_po_delivery_term,
    DROP CONSTRAINT IF EXISTS chk_po_purchase_type,
    DROP COLUMN IF EXISTS replaces_po_id,
    DROP COLUMN IF EXISTS replaced_by_po_id,
    DROP COLUMN IF EXISTS close_reason_code,
    DROP COLUMN IF EXISTS additional_cost_amount,
    DROP COLUMN IF EXISTS use_installment_terms,
    DROP COLUMN IF EXISTS payment_terms_note,
    DROP COLUMN IF EXISTS secondary_reference_number,
    DROP COLUMN IF EXISTS reference_number,
    DROP COLUMN IF EXISTS delivery_term,
    DROP COLUMN IF EXISTS cost_center_id,
    DROP COLUMN IF EXISTS product_line_id,
    DROP COLUMN IF EXISTS purchase_type,
    DROP COLUMN IF EXISTS is_cito,
    DROP COLUMN IF EXISTS expired_date;

DROP INDEX IF EXISTS idx_pr_items_preferred_supplier;
DROP INDEX IF EXISTS idx_pr_items_status;
ALTER TABLE purchase_requisition_items
    DROP CONSTRAINT IF EXISTS chk_pr_items_disc,
    DROP CONSTRAINT IF EXISTS chk_pr_items_status,
    DROP COLUMN IF EXISTS specifications,
    DROP COLUMN IF EXISTS discount_2_percent,
    DROP COLUMN IF EXISTS discount_1_percent,
    DROP COLUMN IF EXISTS preferred_supplier_id,
    DROP COLUMN IF EXISTS rejection_reason,
    DROP COLUMN IF EXISTS item_status;

DROP INDEX IF EXISTS idx_purchase_requisitions_product_line;
ALTER TABLE purchase_requisitions
    DROP CONSTRAINT IF EXISTS chk_pr_order_category,
    DROP COLUMN IF EXISTS is_cito,
    DROP COLUMN IF EXISTS order_category,
    DROP COLUMN IF EXISTS product_line_id;

DROP TABLE IF EXISTS supplier_items;

ALTER TABLE stock_movements
    DROP CONSTRAINT IF EXISTS chk_stock_movements_ref_type,
    ADD CONSTRAINT chk_stock_movements_ref_type CHECK (
        reference_type IN ('DISPENSING', 'PO_RECEIPT', 'PO_RETURN', 'TRANSFER', 'OPNAME')
    ),
    DROP CONSTRAINT IF EXISTS chk_stock_movements_type,
    ADD CONSTRAINT chk_stock_movements_type CHECK (
        movement_type IN (
            'DISPENSE',
            'PURCHASE_RECEIPT',
            'PURCHASE_RETURN',
            'TRANSFER_IN',
            'TRANSFER_OUT',
            'OPNAME_ADJUSTMENT'
        )
    );
