-- +goose Up
-- ========================================================
-- Modul: Procurement (Procure-to-Pay) & Ekstensi Jurnal
-- ========================================================

-- 1. Ekstensi tipe jurnal sistem untuk modul pengadaan
ALTER TABLE journal_entries
    DROP CONSTRAINT IF EXISTS chk_journal_entries_type,
    ADD CONSTRAINT chk_journal_entries_type CHECK (
        entry_type IN (
            'OPENING',
            'GENERAL',
            'ADJUSTMENT',
            'CLOSING',
            'REVERSAL',
            'SYSTEM_BILLING',
            'SYSTEM_CASHIER',
            'SYSTEM_INVENTORY',
            'SYSTEM_PROCUREMENT'
        )
    );

-- 2. Tabel sequence penomoran dokumen pengadaan atomik
CREATE TABLE IF NOT EXISTS procurement_sequences (
    prefix VARCHAR(20) NOT NULL,
    period_key VARCHAR(10) NOT NULL,
    last_seq BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (prefix, period_key)
);

-- 3. Master Suppliers (PBF & Vendor)
CREATE TABLE IF NOT EXISTS suppliers (
    id VARCHAR(36) PRIMARY KEY,
    code VARCHAR(50) NOT NULL,
    name VARCHAR(200) NOT NULL,
    supplier_type VARCHAR(30) NOT NULL,
    npwp VARCHAR(30),
    pbf_license_number VARCHAR(100),
    pbf_license_expiry DATE,
    is_pkp BOOLEAN NOT NULL DEFAULT FALSE,
    payment_term_days INTEGER NOT NULL DEFAULT 30,
    payable_coa_code VARCHAR(50) NOT NULL,
    phone VARCHAR(50),
    email VARCHAR(150),
    address TEXT,
    bank_name VARCHAR(100),
    bank_account_number VARCHAR(50),
    bank_account_holder VARCHAR(150),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_suppliers_type CHECK (supplier_type IN ('PBF_FARMASI', 'ALKES', 'UMUM', 'JASA')),
    CONSTRAINT chk_suppliers_term CHECK (payment_term_days >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_suppliers_code ON suppliers(code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_suppliers_type ON suppliers(supplier_type);
CREATE INDEX IF NOT EXISTS idx_suppliers_is_active ON suppliers(is_active);
CREATE INDEX IF NOT EXISTS idx_suppliers_deleted_at ON suppliers(deleted_at);

-- 4. Purchase Requisitions (PR)
CREATE TABLE IF NOT EXISTS purchase_requisitions (
    id VARCHAR(36) PRIMARY KEY,
    pr_number VARCHAR(50) NOT NULL,
    department_id VARCHAR(36) NOT NULL REFERENCES departements(id) ON DELETE RESTRICT,
    target_storage_id VARCHAR(36) REFERENCES storages(id) ON DELETE RESTRICT,
    request_date DATE NOT NULL,
    needed_by_date DATE,
    priority VARCHAR(20) NOT NULL DEFAULT 'NORMAL',
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    notes TEXT,
    submitted_at TIMESTAMPTZ,
    submitted_by VARCHAR(50),
    approved_at TIMESTAMPTZ,
    approved_by VARCHAR(50),
    rejected_at TIMESTAMPTZ,
    rejected_by VARCHAR(50),
    rejection_reason TEXT,
    cancelled_at TIMESTAMPTZ,
    cancelled_by VARCHAR(50),
    cancel_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_pr_priority CHECK (priority IN ('NORMAL', 'URGENT', 'CITO')),
    CONSTRAINT chk_pr_status CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED', 'CONVERTED', 'CANCELLED'))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_requisitions_number ON purchase_requisitions(pr_number) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_requisitions_dept ON purchase_requisitions(department_id);
CREATE INDEX IF NOT EXISTS idx_purchase_requisitions_status ON purchase_requisitions(status);
CREATE INDEX IF NOT EXISTS idx_purchase_requisitions_deleted_at ON purchase_requisitions(deleted_at);

CREATE TABLE IF NOT EXISTS purchase_requisition_items (
    id VARCHAR(36) PRIMARY KEY,
    purchase_requisition_id VARCHAR(36) NOT NULL REFERENCES purchase_requisitions(id) ON DELETE CASCADE,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    unit_id VARCHAR(36) NOT NULL REFERENCES item_units(id) ON DELETE RESTRICT,
    unit_name VARCHAR(50) NOT NULL,
    conversion_factor NUMERIC(15,4) NOT NULL,
    requested_qty NUMERIC(15,4) NOT NULL,
    ordered_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    estimated_unit_price NUMERIC(18,2) NOT NULL DEFAULT 0,
    notes TEXT,
    CONSTRAINT chk_pr_items_conv CHECK (conversion_factor > 0),
    CONSTRAINT chk_pr_items_qty CHECK (requested_qty > 0 AND ordered_qty >= 0 AND ordered_qty <= requested_qty),
    CONSTRAINT chk_pr_items_price CHECK (estimated_unit_price >= 0)
);

CREATE INDEX IF NOT EXISTS idx_pr_items_pr_id ON purchase_requisition_items(purchase_requisition_id);
CREATE INDEX IF NOT EXISTS idx_pr_items_item_id ON purchase_requisition_items(item_id);

-- 5. Purchase Orders / Surat Pesanan (PO)
CREATE TABLE IF NOT EXISTS purchase_orders (
    id VARCHAR(36) PRIMARY KEY,
    po_number VARCHAR(50) NOT NULL,
    supplier_id VARCHAR(36) NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    order_category VARCHAR(30) NOT NULL,
    target_storage_id VARCHAR(36) REFERENCES storages(id) ON DELETE RESTRICT,
    order_date DATE NOT NULL,
    expected_delivery_date DATE,
    payment_term_days INTEGER NOT NULL DEFAULT 30,
    is_tax_capitalized BOOLEAN NOT NULL DEFAULT FALSE,
    pharmacist_name VARCHAR(150),
    pharmacist_sipa VARCHAR(100),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT',
    subtotal NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    submitted_at TIMESTAMPTZ,
    submitted_by VARCHAR(50),
    approved_at TIMESTAMPTZ,
    approved_by VARCHAR(50),
    issued_at TIMESTAMPTZ,
    issued_by VARCHAR(50),
    closed_at TIMESTAMPTZ,
    closed_by VARCHAR(50),
    close_reason TEXT,
    cancelled_at TIMESTAMPTZ,
    cancelled_by VARCHAR(50),
    cancel_reason TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_po_category CHECK (order_category IN ('REGULAR', 'NARCOTIC', 'PSYCHOTROPIC', 'PRECURSOR', 'OOT', 'ASSET', 'NON_MEDICAL')),
    CONSTRAINT chk_po_status CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'ISSUED', 'PARTIALLY_RECEIVED', 'RECEIVED', 'CLOSED', 'CANCELLED')),
    CONSTRAINT chk_po_amounts CHECK (subtotal >= 0 AND discount_amount >= 0 AND tax_amount >= 0 AND total_amount >= 0),
    CONSTRAINT chk_po_term CHECK (payment_term_days >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_orders_number ON purchase_orders(po_number) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_orders_supplier ON purchase_orders(supplier_id);
CREATE INDEX IF NOT EXISTS idx_purchase_orders_status ON purchase_orders(status);
CREATE INDEX IF NOT EXISTS idx_purchase_orders_deleted_at ON purchase_orders(deleted_at);

CREATE TABLE IF NOT EXISTS purchase_order_items (
    id VARCHAR(36) PRIMARY KEY,
    purchase_order_id VARCHAR(36) NOT NULL REFERENCES purchase_orders(id) ON DELETE RESTRICT,
    pr_item_id VARCHAR(36) REFERENCES purchase_requisition_items(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    unit_id VARCHAR(36) NOT NULL REFERENCES item_units(id) ON DELETE RESTRICT,
    unit_name VARCHAR(50) NOT NULL,
    conversion_factor NUMERIC(15,4) NOT NULL,
    ordered_qty NUMERIC(15,4) NOT NULL,
    received_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    returned_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    unit_hna NUMERIC(18,2) NOT NULL DEFAULT 0,
    unit_price NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    tax_percent NUMERIC(5,2) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    line_total NUMERIC(18,2) NOT NULL DEFAULT 0,
    CONSTRAINT chk_po_items_conv CHECK (conversion_factor > 0),
    CONSTRAINT chk_po_items_qty CHECK (ordered_qty > 0 AND received_qty >= 0 AND received_qty <= ordered_qty AND returned_qty >= 0),
    CONSTRAINT chk_po_items_prices CHECK (unit_hna >= 0 AND unit_price >= 0 AND discount_percent >= 0 AND discount_amount >= 0 AND tax_percent >= 0 AND tax_amount >= 0 AND line_total >= 0)
);

CREATE INDEX IF NOT EXISTS idx_po_items_po_id ON purchase_order_items(purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_po_items_pr_item_id ON purchase_order_items(pr_item_id) WHERE pr_item_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_po_items_item_id ON purchase_order_items(item_id);

-- 6. Goods Receipts (GRN)
CREATE TABLE IF NOT EXISTS goods_receipts (
    id VARCHAR(36) PRIMARY KEY,
    grn_number VARCHAR(50) NOT NULL,
    purchase_order_id VARCHAR(36) NOT NULL REFERENCES purchase_orders(id) ON DELETE RESTRICT,
    supplier_id VARCHAR(36) NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    storage_id VARCHAR(36) REFERENCES storages(id) ON DELETE RESTRICT,
    delivery_note_number VARCHAR(100) NOT NULL,
    received_date DATE NOT NULL,
    is_tax_capitalized BOOLEAN NOT NULL DEFAULT FALSE,
    gr_ir_coa_code VARCHAR(50) NOT NULL,
    subtotal NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    idempotency_key VARCHAR(120),
    journal_entry_id VARCHAR(36),
    posted_at TIMESTAMPTZ,
    posted_by VARCHAR(50),
    cancelled_at TIMESTAMPTZ,
    cancelled_by VARCHAR(50),
    cancel_reason TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_grn_status CHECK (status IN ('DRAFT', 'POSTED', 'CANCELLED')),
    CONSTRAINT chk_grn_amounts CHECK (subtotal >= 0 AND discount_amount >= 0 AND tax_amount >= 0 AND total_amount >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_goods_receipts_number ON goods_receipts(grn_number) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_goods_receipts_idempotency ON goods_receipts(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_goods_receipts_po_id ON goods_receipts(purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_goods_receipts_supplier_id ON goods_receipts(supplier_id);
CREATE INDEX IF NOT EXISTS idx_goods_receipts_status ON goods_receipts(status);

CREATE TABLE IF NOT EXISTS goods_receipt_items (
    id VARCHAR(36) PRIMARY KEY,
    goods_receipt_id VARCHAR(36) NOT NULL REFERENCES goods_receipts(id) ON DELETE RESTRICT,
    po_item_id VARCHAR(36) NOT NULL REFERENCES purchase_order_items(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    item_type VARCHAR(20) NOT NULL,
    unit_id VARCHAR(36) NOT NULL REFERENCES item_units(id) ON DELETE RESTRICT,
    unit_name VARCHAR(50) NOT NULL,
    conversion_factor NUMERIC(15,4) NOT NULL,
    received_qty NUMERIC(15,4) NOT NULL,
    invoiced_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    base_qty NUMERIC(15,4) NOT NULL,
    batch_number VARCHAR(50),
    expired_date DATE,
    unit_hna NUMERIC(18,2) NOT NULL DEFAULT 0,
    unit_price NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    line_total NUMERIC(18,2) NOT NULL DEFAULT 0,
    base_hpp NUMERIC(18,4) NOT NULL DEFAULT 0,
    stock_batch_id VARCHAR(36),
    stock_movement_id VARCHAR(36),
    serial_number VARCHAR(100),
    CONSTRAINT chk_grn_items_conv CHECK (conversion_factor > 0),
    CONSTRAINT chk_grn_items_qty CHECK (received_qty > 0 AND base_qty > 0 AND invoiced_qty >= 0 AND invoiced_qty <= received_qty),
    CONSTRAINT chk_grn_items_prices CHECK (unit_hna >= 0 AND unit_price >= 0 AND discount_amount >= 0 AND tax_amount >= 0 AND line_total >= 0 AND base_hpp >= 0)
);

CREATE INDEX IF NOT EXISTS idx_grn_items_grn_id ON goods_receipt_items(goods_receipt_id);
CREATE INDEX IF NOT EXISTS idx_grn_items_po_item_id ON goods_receipt_items(po_item_id);

-- 7. Purchase Returns (Retur Pembelian ke PBF)
CREATE TABLE IF NOT EXISTS purchase_returns (
    id VARCHAR(36) PRIMARY KEY,
    return_number VARCHAR(50) NOT NULL,
    supplier_id VARCHAR(36) NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    goods_receipt_id VARCHAR(36) REFERENCES goods_receipts(id) ON DELETE RESTRICT,
    storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    return_date DATE NOT NULL,
    reason TEXT NOT NULL,
    credit_coa_code VARCHAR(50) NOT NULL,
    total_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    idempotency_key VARCHAR(120),
    journal_entry_id VARCHAR(36),
    posted_at TIMESTAMPTZ,
    posted_by VARCHAR(50),
    cancelled_at TIMESTAMPTZ,
    cancelled_by VARCHAR(50),
    cancel_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_pr_ret_status CHECK (status IN ('DRAFT', 'POSTED', 'CANCELLED')),
    CONSTRAINT chk_pr_ret_total CHECK (total_amount >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_returns_number ON purchase_returns(return_number) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_returns_idempotency ON purchase_returns(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_returns_supplier_id ON purchase_returns(supplier_id);
CREATE INDEX IF NOT EXISTS idx_purchase_returns_status ON purchase_returns(status);

CREATE TABLE IF NOT EXISTS purchase_return_items (
    id VARCHAR(36) PRIMARY KEY,
    purchase_return_id VARCHAR(36) NOT NULL REFERENCES purchase_returns(id) ON DELETE RESTRICT,
    grn_item_id VARCHAR(36) REFERENCES goods_receipt_items(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    unit_id VARCHAR(36) NOT NULL REFERENCES item_units(id) ON DELETE RESTRICT,
    unit_name VARCHAR(50) NOT NULL,
    conversion_factor NUMERIC(15,4) NOT NULL,
    return_qty NUMERIC(15,4) NOT NULL,
    base_qty NUMERIC(15,4) NOT NULL,
    batch_number VARCHAR(50) NOT NULL,
    expired_date DATE NOT NULL,
    unit_hpp_snapshot NUMERIC(18,4) NOT NULL DEFAULT 0,
    line_total NUMERIC(18,2) NOT NULL DEFAULT 0,
    stock_batch_id VARCHAR(36),
    stock_movement_id VARCHAR(36),
    CONSTRAINT chk_pr_ret_items_conv CHECK (conversion_factor > 0),
    CONSTRAINT chk_pr_ret_items_qty CHECK (return_qty > 0 AND base_qty > 0),
    CONSTRAINT chk_pr_ret_items_amounts CHECK (unit_hpp_snapshot >= 0 AND line_total >= 0)
);

CREATE INDEX IF NOT EXISTS idx_pr_ret_items_ret_id ON purchase_return_items(purchase_return_id);

-- 8. Purchase Invoices (Faktur PBF / 3-Way Matching / AP)
CREATE TABLE IF NOT EXISTS purchase_invoices (
    id VARCHAR(36) PRIMARY KEY,
    invoice_number VARCHAR(50) NOT NULL,
    vendor_invoice_number VARCHAR(100) NOT NULL,
    tax_invoice_number VARCHAR(100),
    supplier_id VARCHAR(36) NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    invoice_date DATE NOT NULL,
    due_date DATE NOT NULL,
    payable_coa_code VARCHAR(50) NOT NULL,
    gr_ir_coa_code VARCHAR(50) NOT NULL,
    subtotal NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    paid_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    payment_status VARCHAR(20) NOT NULL DEFAULT 'UNPAID',
    idempotency_key VARCHAR(120),
    journal_entry_id VARCHAR(36),
    matched_at TIMESTAMPTZ,
    matched_by VARCHAR(50),
    posted_at TIMESTAMPTZ,
    posted_by VARCHAR(50),
    voided_at TIMESTAMPTZ,
    voided_by VARCHAR(50),
    void_reason TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_pinv_status CHECK (status IN ('DRAFT', 'MATCHED', 'POSTED', 'VOIDED')),
    CONSTRAINT chk_pinv_pay_status CHECK (payment_status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'VOIDED')),
    CONSTRAINT chk_pinv_amounts CHECK (subtotal >= 0 AND discount_amount >= 0 AND tax_amount >= 0 AND total_amount >= 0 AND paid_amount >= 0 AND paid_amount <= total_amount)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_number ON purchase_invoices(invoice_number) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_vendor_no ON purchase_invoices(supplier_id, vendor_invoice_number) WHERE status <> 'VOIDED' AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_idempotency ON purchase_invoices(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_supplier_id ON purchase_invoices(supplier_id);
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_status ON purchase_invoices(status, payment_status);
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_due_date ON purchase_invoices(due_date) WHERE payment_status IN ('UNPAID', 'PARTIALLY_PAID');

CREATE TABLE IF NOT EXISTS purchase_invoice_items (
    id VARCHAR(36) PRIMARY KEY,
    purchase_invoice_id VARCHAR(36) NOT NULL REFERENCES purchase_invoices(id) ON DELETE RESTRICT,
    po_item_id VARCHAR(36) NOT NULL REFERENCES purchase_order_items(id) ON DELETE RESTRICT,
    grn_item_id VARCHAR(36) NOT NULL REFERENCES goods_receipt_items(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    invoiced_qty NUMERIC(15,4) NOT NULL,
    unit_price NUMERIC(18,2) NOT NULL DEFAULT 0,
    discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    line_total NUMERIC(18,2) NOT NULL DEFAULT 0,
    grn_matched_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    variance_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    CONSTRAINT chk_pinv_items_qty CHECK (invoiced_qty > 0),
    CONSTRAINT chk_pinv_items_amounts CHECK (unit_price >= 0 AND discount_amount >= 0 AND tax_amount >= 0 AND line_total >= 0 AND grn_matched_amount >= 0)
);

CREATE INDEX IF NOT EXISTS idx_pinv_items_inv_id ON purchase_invoice_items(purchase_invoice_id);
CREATE INDEX IF NOT EXISTS idx_pinv_items_grn_item_id ON purchase_invoice_items(grn_item_id);

-- 9. Purchase Invoice Settlements (Idempotency Pelunasan AP dari Finance/Treasury)
CREATE TABLE IF NOT EXISTS purchase_invoice_settlements (
    id VARCHAR(36) PRIMARY KEY,
    purchase_invoice_id VARCHAR(36) NOT NULL REFERENCES purchase_invoices(id) ON DELETE RESTRICT,
    payment_ref_id VARCHAR(100) NOT NULL,
    payment_date DATE NOT NULL,
    amount NUMERIC(18,2) NOT NULL,
    idempotency_key VARCHAR(120) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    CONSTRAINT chk_pinv_settlements_amount CHECK (amount > 0)
);

CREATE INDEX IF NOT EXISTS idx_pinv_settlements_inv_id ON purchase_invoice_settlements(purchase_invoice_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM journal_entries WHERE entry_type = 'SYSTEM_PROCUREMENT') THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat jurnal bertipe SYSTEM_PROCUREMENT di tabel journal_entries';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS purchase_invoice_settlements;
DROP TABLE IF EXISTS purchase_invoice_items;
DROP TABLE IF EXISTS purchase_invoices;
DROP TABLE IF EXISTS purchase_return_items;
DROP TABLE IF EXISTS purchase_returns;
DROP TABLE IF EXISTS goods_receipt_items;
DROP TABLE IF EXISTS goods_receipts;
DROP TABLE IF EXISTS purchase_order_items;
DROP TABLE IF EXISTS purchase_orders;
DROP TABLE IF EXISTS purchase_requisition_items;
DROP TABLE IF EXISTS purchase_requisitions;
DROP TABLE IF EXISTS suppliers;
DROP TABLE IF EXISTS procurement_sequences;

ALTER TABLE journal_entries
    DROP CONSTRAINT IF EXISTS chk_journal_entries_type,
    ADD CONSTRAINT chk_journal_entries_type CHECK (
        entry_type IN (
            'OPENING',
            'GENERAL',
            'ADJUSTMENT',
            'CLOSING',
            'REVERSAL',
            'SYSTEM_BILLING',
            'SYSTEM_CASHIER',
            'SYSTEM_INVENTORY'
        )
    );
