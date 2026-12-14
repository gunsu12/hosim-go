-- +goose Up
-- ========================================================
-- Modul: Inventory Stock Balances, Batches & Movements
-- ========================================================

CREATE TABLE IF NOT EXISTS stock_balances (
    id VARCHAR(36) PRIMARY KEY,
    storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    quantity NUMERIC(15,4) NOT NULL DEFAULT 0,
    reserved_quantity NUMERIC(15,4) NOT NULL DEFAULT 0,
    min_stock NUMERIC(15,4) NOT NULL DEFAULT 0,
    max_stock NUMERIC(15,4) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    CONSTRAINT uq_stock_balances_storage_item UNIQUE (storage_id, item_id),
    CONSTRAINT chk_stock_balances_quantity CHECK (quantity >= 0),
    CONSTRAINT chk_stock_balances_reserved CHECK (reserved_quantity >= 0 AND reserved_quantity <= quantity),
    CONSTRAINT chk_stock_balances_thresholds CHECK (min_stock >= 0 AND max_stock >= 0)
);

CREATE INDEX IF NOT EXISTS idx_stock_balances_storage_id ON stock_balances(storage_id);
CREATE INDEX IF NOT EXISTS idx_stock_balances_item_id ON stock_balances(item_id);

CREATE TABLE IF NOT EXISTS stock_batches (
    id VARCHAR(36) PRIMARY KEY,
    stock_balance_id VARCHAR(36) NOT NULL REFERENCES stock_balances(id) ON DELETE RESTRICT,
    batch_number VARCHAR(50) NOT NULL,
    expired_date DATE NOT NULL,
    quantity NUMERIC(15,4) NOT NULL DEFAULT 0,
    hna NUMERIC(18,2) NOT NULL DEFAULT 0,
    purchase_price NUMERIC(18,4) NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    CONSTRAINT uq_stock_batches_balance_batch_exp UNIQUE (stock_balance_id, batch_number, expired_date),
    CONSTRAINT chk_stock_batches_quantity CHECK (quantity >= 0),
    CONSTRAINT chk_stock_batches_prices CHECK (hna >= 0 AND purchase_price >= 0)
);

CREATE INDEX IF NOT EXISTS idx_stock_batches_fefo
    ON stock_batches(stock_balance_id, expired_date, created_at)
    WHERE is_active = TRUE AND quantity > 0;

CREATE TABLE IF NOT EXISTS stock_movements (
    id VARCHAR(36) PRIMARY KEY,
    stock_balance_id VARCHAR(36) NOT NULL REFERENCES stock_balances(id) ON DELETE RESTRICT,
    stock_batch_id VARCHAR(36) REFERENCES stock_batches(id) ON DELETE RESTRICT,
    movement_type VARCHAR(30) NOT NULL,
    quantity NUMERIC(15,4) NOT NULL,
    balance_before NUMERIC(15,4) NOT NULL,
    balance_after NUMERIC(15,4) NOT NULL,
    unit_purchase_price NUMERIC(18,4) NOT NULL DEFAULT 0,
    reference_type VARCHAR(50) NOT NULL,
    reference_id VARCHAR(36) NOT NULL,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    CONSTRAINT chk_stock_movements_type CHECK (
        movement_type IN (
            'DISPENSE',
            'PURCHASE_RECEIPT',
            'PURCHASE_RETURN',
            'TRANSFER_IN',
            'TRANSFER_OUT',
            'OPNAME_ADJUSTMENT'
        )
    ),
    CONSTRAINT chk_stock_movements_ref_type CHECK (
        reference_type IN ('DISPENSING', 'PO_RECEIPT', 'PO_RETURN', 'TRANSFER', 'OPNAME')
    ),
    CONSTRAINT chk_stock_movements_balance CHECK (balance_before >= 0 AND balance_after >= 0)
);

CREATE INDEX IF NOT EXISTS idx_stock_movements_balance_id ON stock_movements(stock_balance_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_movements_batch_id ON stock_movements(stock_batch_id) WHERE stock_batch_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_stock_movements_reference ON stock_movements(reference_type, reference_id);

CREATE TABLE IF NOT EXISTS inventory_idempotency_keys (
    idempotency_key VARCHAR(120) PRIMARY KEY,
    operation VARCHAR(30) NOT NULL,
    reference_id VARCHAR(36) NOT NULL,
    response_payload JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE IF EXISTS inventory_idempotency_keys;
DROP TABLE IF EXISTS stock_movements;
DROP TABLE IF EXISTS stock_batches;
DROP TABLE IF EXISTS stock_balances;
