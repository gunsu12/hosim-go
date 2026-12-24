-- +goose Up
-- =========================================================================
-- Modul: Maturasi P2P & Operasional Gudang (Inventory Ops)
-- 1. Akun COA 5108 (Selisih & Penyesuaian Persediaan) & 3109 (Saldo Awal Persediaan)
-- 2. Settlement CASH_REFUND (1129) pada Purchase Return + tabel purchase_return_refunds
-- 3. Inventory sequences, Stock Opname / Opening Stock / Expired Write-Off
-- 4. Permintaan Mutasi Depo (stock_transfer_requests & items)
-- =========================================================================

-- 1. Seed akun COA baru secara idempoten (jika belum ada)
INSERT INTO chart_of_accounts (
    id, parent_id, parent_code, code, name, description,
    type, position, report_category, cash_flow_activity,
    account_level, is_postable, is_treasury_account, is_control_account,
    currency, is_active, created_at, created_by, updated_at, updated_by
)
SELECT
    '01a10000-0000-7000-8000-000000005108',
    p.id,
    p.code,
    '5108',
    'Selisih & Penyesuaian Persediaan',
    'Beban/pendapatan penyesuaian selisih stock opname dan penghapusan barang rusak/kedaluwarsa',
    'EXPENSE',
    'DEBIT',
    'OPERATING_EXPENSE',
    'OPERATING',
    COALESCE(p.account_level, 1) + 1,
    TRUE,
    FALSE,
    FALSE,
    'IDR',
    TRUE,
    CURRENT_TIMESTAMP,
    'migration-00026',
    CURRENT_TIMESTAMP,
    'migration-00026'
FROM chart_of_accounts p
WHERE p.code = '5000'
  AND p.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM chart_of_accounts c WHERE c.code = '5108' AND c.deleted_at IS NULL
  );

INSERT INTO chart_of_accounts (
    id, parent_id, parent_code, code, name, description,
    type, position, report_category, cash_flow_activity,
    account_level, is_postable, is_treasury_account, is_control_account,
    currency, is_active, created_at, created_by, updated_at, updated_by
)
SELECT
    '01a10000-0000-7000-8000-000000003109',
    p.id,
    p.code,
    '3109',
    'Saldo Awal / Penyeimbang Persediaan',
    'Akun penyeimbang ekuitas untuk pencatatan saldo awal fisik persediaan gudang dan depo',
    'EQUITY',
    'CREDIT',
    'OTHER_EQUITY',
    'FINANCING',
    COALESCE(p.account_level, 1) + 1,
    TRUE,
    FALSE,
    FALSE,
    'IDR',
    TRUE,
    CURRENT_TIMESTAMP,
    'migration-00026',
    CURRENT_TIMESTAMP,
    'migration-00026'
FROM chart_of_accounts p
WHERE p.code = '3000'
  AND p.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM chart_of_accounts c WHERE c.code = '3109' AND c.deleted_at IS NULL
  );

-- 2. Ekstensi purchase_returns untuk settlement CASH_REFUND (1129)
ALTER TABLE purchase_returns
    ADD COLUMN IF NOT EXISTS refunded_amount NUMERIC(18,2) NOT NULL DEFAULT 0;

ALTER TABLE purchase_returns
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
            'PARTIALLY_REFUNDED',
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
        AND refunded_amount >= 0
        AND refunded_amount <= total_amount
    );

CREATE TABLE IF NOT EXISTS purchase_return_refunds (
    id VARCHAR(36) PRIMARY KEY,
    purchase_return_id VARCHAR(36) NOT NULL REFERENCES purchase_returns(id) ON DELETE RESTRICT,
    refund_number VARCHAR(50) NOT NULL,
    refund_date DATE NOT NULL,
    payment_method VARCHAR(30) NOT NULL,
    treasury_coa_code VARCHAR(50) NOT NULL,
    reference_number VARCHAR(100),
    amount NUMERIC(18,2) NOT NULL,
    notes TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'POSTED',
    idempotency_key VARCHAR(120),
    void_idempotency_key VARCHAR(120),
    journal_entry_id VARCHAR(36) REFERENCES journal_entries(id) ON DELETE RESTRICT,
    reversal_journal_entry_id VARCHAR(36) REFERENCES journal_entries(id) ON DELETE RESTRICT,
    voided_at TIMESTAMPTZ,
    voided_by VARCHAR(50),
    void_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_pr_ret_refunds_method CHECK (
        payment_method IN ('BANK_TRANSFER', 'CASH', 'GIRO_CHEQUE', 'VIRTUAL_ACCOUNT')
    ),
    CONSTRAINT chk_pr_ret_refunds_amount CHECK (amount > 0),
    CONSTRAINT chk_pr_ret_refunds_status CHECK (status IN ('POSTED', 'VOIDED'))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_number
    ON purchase_return_refunds(refund_number)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_pr_ret_refunds_return_id
    ON purchase_return_refunds(purchase_return_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_idem
    ON purchase_return_refunds(idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_void_idem
    ON purchase_return_refunds(void_idempotency_key)
    WHERE void_idempotency_key IS NOT NULL;

-- 3. Perluasan constraint stock_movements untuk OPENING_STOCK, EXPIRED_WRITEOFF, ADJUSTMENT, TRANSFER_REQUEST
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
            'OPNAME_ADJUSTMENT',
            'OPENING_STOCK',
            'EXPIRED_WRITEOFF'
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
            'TRANSFER_REQUEST',
            'OPNAME',
            'OPENING_STOCK',
            'ADJUSTMENT'
        )
    );

-- 4. Tabel inventory_sequences untuk penomoran dokumen gudang atomik (OPN, TRF)
CREATE TABLE IF NOT EXISTS inventory_sequences (
    prefix VARCHAR(20) NOT NULL,
    period_key VARCHAR(10) NOT NULL,
    last_seq BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (prefix, period_key)
);

-- 5. Tabel stock_opnames & stock_opname_items (STOCK_OPNAME, OPENING_STOCK, EXPIRED_WRITEOFF)
CREATE TABLE IF NOT EXISTS stock_opnames (
    id VARCHAR(36) PRIMARY KEY,
    opname_number VARCHAR(50) NOT NULL,
    opname_type VARCHAR(30) NOT NULL DEFAULT 'STOCK_OPNAME',
    storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    opname_date DATE NOT NULL,
    contra_coa_code VARCHAR(50) NOT NULL,
    reason TEXT NOT NULL,
    total_variance_value NUMERIC(18,2) NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    idempotency_key VARCHAR(120),
    journal_entry_id VARCHAR(36) REFERENCES journal_entries(id) ON DELETE RESTRICT,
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
    CONSTRAINT chk_stock_opnames_type CHECK (
        opname_type IN ('STOCK_OPNAME', 'OPENING_STOCK', 'EXPIRED_WRITEOFF')
    ),
    CONSTRAINT chk_stock_opnames_status CHECK (
        status IN ('DRAFT', 'POSTED', 'CANCELLED')
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_opnames_number
    ON stock_opnames(opname_number)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_opnames_idem
    ON stock_opnames(idempotency_key)
    WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_stock_opnames_storage_status
    ON stock_opnames(storage_id, status, opname_date DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS stock_opname_items (
    id VARCHAR(36) PRIMARY KEY,
    stock_opname_id VARCHAR(36) NOT NULL REFERENCES stock_opnames(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    batch_number VARCHAR(50) NOT NULL,
    expired_date DATE NOT NULL,
    system_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    physical_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    variance_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    unit_hna NUMERIC(18,2) NOT NULL DEFAULT 0,
    unit_cost NUMERIC(18,4) NOT NULL DEFAULT 0,
    variance_value NUMERIC(18,2) NOT NULL DEFAULT 0,
    stock_balance_id VARCHAR(36) REFERENCES stock_balances(id) ON DELETE RESTRICT,
    stock_batch_id VARCHAR(36) REFERENCES stock_batches(id) ON DELETE RESTRICT,
    stock_movement_id VARCHAR(36) REFERENCES stock_movements(id) ON DELETE RESTRICT,
    notes TEXT,
    CONSTRAINT chk_stock_opname_items_qty CHECK (system_qty >= 0 AND physical_qty >= 0),
    CONSTRAINT chk_stock_opname_items_price CHECK (unit_hna >= 0 AND unit_cost >= 0)
);

CREATE INDEX IF NOT EXISTS idx_stock_opname_items_opname_id
    ON stock_opname_items(stock_opname_id);

-- 6. Tabel stock_transfer_requests & stock_transfer_request_items
CREATE TABLE IF NOT EXISTS stock_transfer_requests (
    id VARCHAR(36) PRIMARY KEY,
    request_number VARCHAR(50) NOT NULL,
    from_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    to_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    request_date DATE NOT NULL,
    priority VARCHAR(20) NOT NULL DEFAULT 'NORMAL',
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    notes TEXT,
    idempotency_key VARCHAR(120),
    submitted_at TIMESTAMPTZ,
    submitted_by VARCHAR(50),
    approved_at TIMESTAMPTZ,
    approved_by VARCHAR(50),
    fulfilled_at TIMESTAMPTZ,
    fulfilled_by VARCHAR(50),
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
    CONSTRAINT chk_str_storages_diff CHECK (from_storage_id <> to_storage_id),
    CONSTRAINT chk_str_priority CHECK (priority IN ('NORMAL', 'URGENT', 'CITO')),
    CONSTRAINT chk_str_status CHECK (
        status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'FULFILLED', 'REJECTED', 'CANCELLED')
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_str_number
    ON stock_transfer_requests(request_number)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_str_idem
    ON stock_transfer_requests(idempotency_key)
    WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_str_status_date
    ON stock_transfer_requests(status, request_date DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS stock_transfer_request_items (
    id VARCHAR(36) PRIMARY KEY,
    transfer_request_id VARCHAR(36) NOT NULL REFERENCES stock_transfer_requests(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    requested_qty NUMERIC(15,4) NOT NULL,
    approved_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    fulfilled_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    notes TEXT,
    CONSTRAINT chk_str_items_qty CHECK (requested_qty > 0 AND approved_qty >= 0 AND fulfilled_qty >= 0)
);

CREATE INDEX IF NOT EXISTS idx_str_items_request_id
    ON stock_transfer_request_items(transfer_request_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM purchase_return_refunds) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat data pada tabel purchase_return_refunds';
    END IF;
    IF EXISTS (SELECT 1 FROM stock_opnames) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat data pada tabel stock_opnames';
    END IF;
    IF EXISTS (SELECT 1 FROM stock_transfer_requests) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat data pada tabel stock_transfer_requests';
    END IF;
    IF EXISTS (
        SELECT 1 FROM stock_movements
        WHERE movement_type IN ('OPENING_STOCK', 'EXPIRED_WRITEOFF')
           OR reference_type IN ('OPENING_STOCK', 'ADJUSTMENT', 'TRANSFER_REQUEST')
    ) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat mutasi stok OPENING_STOCK, EXPIRED_WRITEOFF, ADJUSTMENT, atau TRANSFER_REQUEST';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS stock_transfer_request_items;
DROP TABLE IF EXISTS stock_transfer_requests;
DROP TABLE IF EXISTS stock_opname_items;
DROP TABLE IF EXISTS stock_opnames;
DROP TABLE IF EXISTS inventory_sequences;

ALTER TABLE stock_movements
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
    ),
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
    );

DROP TABLE IF EXISTS purchase_return_refunds;

ALTER TABLE purchase_returns
    DROP CONSTRAINT IF EXISTS chk_pr_ret_total,
    ADD CONSTRAINT chk_pr_ret_total CHECK (
        subtotal >= 0
        AND tax_amount >= 0
        AND total_amount >= 0
        AND applied_credit_amount >= 0
        AND applied_credit_amount <= total_amount
        AND replaced_amount >= 0
        AND replaced_amount <= total_amount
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
    DROP COLUMN IF EXISTS refunded_amount;

DELETE FROM chart_of_accounts
WHERE created_by = 'migration-00026'
  AND code IN ('5108', '3109');
