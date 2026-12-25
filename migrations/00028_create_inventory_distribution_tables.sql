-- +goose Up
-- =========================================================================
-- Modul: Inventory Distribution (Permintaan Distribusi, SBBK, Transit Virtual, & Konfirmasi)
-- 1. Seed idempoten Lokasi Virtual Transit Distribusi pada tabel storages
-- 2. Perluasan CHECK constraint stock_movements untuk mutasi distribusi & transit virtual
-- 3. Tabel distribution_requests & distribution_request_items (DRQ/YYYYMM/00001)
-- 4. Tabel stock_distributions & stock_distribution_items (DST/YYYYMM/00001)
-- =========================================================================

-- 1. Seed lokasi virtual transit default jika belum ada storage bertipe virtual aktif
INSERT INTO storages (
    id, departement_id, name, type, capacity, storage_parent_id, location,
    created_at, updated_at, created_by, updated_by
)
SELECT
    '01a10000-0000-7000-8000-000000009901',
    NULL,
    'Lokasi Virtual Transit Distribusi',
    'virtual',
    0,
    NULL,
    'Virtual In-Transit (Distribusi Antar-Gudang & Unit)',
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP,
    'migration-00028',
    'migration-00028'
WHERE NOT EXISTS (
    SELECT 1 FROM storages WHERE type = 'virtual' AND deleted_at IS NULL
);

-- 2. Perluasan constraint stock_movements untuk mutasi distribusi antar-gudang via virtual transit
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
            'EXPIRED_WRITEOFF',
            'DISTRIBUTION_OUT',
            'DISTRIBUTION_TRANSIT_IN',
            'DISTRIBUTION_TRANSIT_OUT',
            'DISTRIBUTION_IN',
            'DISTRIBUTION_RETURN_IN'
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
            'ADJUSTMENT',
            'DISTRIBUTION'
        )
    );

-- 3. Tabel distribution_requests (permintaan distribusi dari unit/depo ke gudang)
CREATE TABLE IF NOT EXISTS distribution_requests (
    id VARCHAR(36) PRIMARY KEY,
    request_number VARCHAR(50) NOT NULL,
    from_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    to_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    request_date DATE NOT NULL,
    priority VARCHAR(20) NOT NULL DEFAULT 'NORMAL',
    status VARCHAR(20) NOT NULL DEFAULT 'OPEN',
    notes TEXT,
    proposed_at TIMESTAMPTZ,
    proposed_by VARCHAR(50),
    processed_at TIMESTAMPTZ,
    processed_by VARCHAR(50),
    closed_at TIMESTAMPTZ,
    closed_by VARCHAR(50),
    close_reason TEXT,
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
    CONSTRAINT chk_drq_storages_diff CHECK (from_storage_id <> to_storage_id),
    CONSTRAINT chk_drq_priority CHECK (priority IN ('NORMAL', 'URGENT', 'CITO')),
    CONSTRAINT chk_drq_status CHECK (
        status IN ('OPEN', 'PROPOSED', 'PROCESSED', 'CLOSED', 'REJECTED', 'CANCELLED')
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_drq_number
    ON distribution_requests(request_number)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_drq_status_date
    ON distribution_requests(status, request_date DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_drq_storages
    ON distribution_requests(from_storage_id, to_storage_id)
    WHERE deleted_at IS NULL;

-- 4. Tabel distribution_request_items
CREATE TABLE IF NOT EXISTS distribution_request_items (
    id VARCHAR(36) PRIMARY KEY,
    distribution_request_id VARCHAR(36) NOT NULL REFERENCES distribution_requests(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    requested_qty NUMERIC(15,4) NOT NULL,
    delivered_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    confirmed_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    notes TEXT,
    CONSTRAINT chk_drq_items_qty CHECK (
        requested_qty > 0
        AND delivered_qty >= 0
        AND confirmed_qty >= 0
        AND confirmed_qty <= delivered_qty
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_drq_items_req_item
    ON distribution_request_items(distribution_request_id, item_id);
CREATE INDEX IF NOT EXISTS idx_drq_items_request_id
    ON distribution_request_items(distribution_request_id);

-- 5. Tabel stock_distributions (dokumen distribusi / SBBK dengan transit virtual)
CREATE TABLE IF NOT EXISTS stock_distributions (
    id VARCHAR(36) PRIMARY KEY,
    distribution_number VARCHAR(50) NOT NULL,
    distribution_request_id VARCHAR(36) REFERENCES distribution_requests(id) ON DELETE RESTRICT,
    from_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    virtual_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    to_storage_id VARCHAR(36) NOT NULL REFERENCES storages(id) ON DELETE RESTRICT,
    distribution_date DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'OPEN',
    has_discrepancy BOOLEAN NOT NULL DEFAULT FALSE,
    notes TEXT,
    deliver_idempotency_key VARCHAR(120),
    confirm_idempotency_key VARCHAR(120),
    approved_at TIMESTAMPTZ,
    approved_by VARCHAR(50),
    delivered_at TIMESTAMPTZ,
    delivered_by VARCHAR(50),
    confirmed_at TIMESTAMPTZ,
    confirmed_by VARCHAR(50),
    confirmation_notes TEXT,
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
    CONSTRAINT chk_sdist_storages_diff CHECK (
        from_storage_id <> to_storage_id
        AND from_storage_id <> virtual_storage_id
        AND to_storage_id <> virtual_storage_id
    ),
    CONSTRAINT chk_sdist_status CHECK (
        status IN ('OPEN', 'APPROVED', 'DELIVERED', 'CONFIRMED', 'REJECTED', 'CANCELLED')
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_number
    ON stock_distributions(distribution_number)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_deliver_idem
    ON stock_distributions(deliver_idempotency_key)
    WHERE deliver_idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_confirm_idem
    ON stock_distributions(confirm_idempotency_key)
    WHERE confirm_idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sdist_request_id
    ON stock_distributions(distribution_request_id)
    WHERE distribution_request_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sdist_status_date
    ON stock_distributions(status, distribution_date DESC)
    WHERE deleted_at IS NULL;

-- 6. Tabel stock_distribution_items (alokasi exact batch yang melewati lokasi virtual)
CREATE TABLE IF NOT EXISTS stock_distribution_items (
    id VARCHAR(36) PRIMARY KEY,
    distribution_id VARCHAR(36) NOT NULL REFERENCES stock_distributions(id) ON DELETE RESTRICT,
    item_id VARCHAR(36) NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    batch_number VARCHAR(50) NOT NULL,
    expired_date DATE NOT NULL,
    dispatched_qty NUMERIC(15,4) NOT NULL,
    received_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    returned_qty NUMERIC(15,4) NOT NULL DEFAULT 0,
    unit_hna NUMERIC(18,2) NOT NULL DEFAULT 0,
    unit_cost NUMERIC(18,4) NOT NULL DEFAULT 0,
    source_batch_id VARCHAR(36) REFERENCES stock_batches(id) ON DELETE RESTRICT,
    virtual_batch_id VARCHAR(36) REFERENCES stock_batches(id) ON DELETE RESTRICT,
    destination_batch_id VARCHAR(36) REFERENCES stock_batches(id) ON DELETE RESTRICT,
    notes TEXT,
    receipt_notes TEXT,
    CONSTRAINT chk_sdist_items_qty CHECK (
        dispatched_qty > 0
        AND received_qty >= 0
        AND returned_qty >= 0
        AND (received_qty + returned_qty) <= dispatched_qty
    ),
    CONSTRAINT chk_sdist_items_price CHECK (unit_hna >= 0 AND unit_cost >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_sdist_items_dist_item_batch
    ON stock_distribution_items(distribution_id, item_id, batch_number, expired_date);
CREATE INDEX IF NOT EXISTS idx_sdist_items_dist_id
    ON stock_distribution_items(distribution_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM stock_distributions) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat data pada tabel stock_distributions';
    END IF;
    IF EXISTS (SELECT 1 FROM distribution_requests) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat data pada tabel distribution_requests';
    END IF;
    IF EXISTS (
        SELECT 1 FROM stock_movements
        WHERE movement_type IN (
            'DISTRIBUTION_OUT',
            'DISTRIBUTION_TRANSIT_IN',
            'DISTRIBUTION_TRANSIT_OUT',
            'DISTRIBUTION_IN',
            'DISTRIBUTION_RETURN_IN'
        )
        OR reference_type = 'DISTRIBUTION'
    ) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat mutasi stok distribusi pada stock_movements';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS stock_distribution_items;
DROP TABLE IF EXISTS stock_distributions;
DROP TABLE IF EXISTS distribution_request_items;
DROP TABLE IF EXISTS distribution_requests;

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
            'TRANSFER_REQUEST',
            'OPNAME',
            'OPENING_STOCK',
            'ADJUSTMENT'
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
            'OPNAME_ADJUSTMENT',
            'OPENING_STOCK',
            'EXPIRED_WRITEOFF'
        )
    );

DELETE FROM storages
WHERE created_by = 'migration-00028'
  AND id = '01a10000-0000-7000-8000-000000009901'
  AND NOT EXISTS (
      SELECT 1 FROM stock_balances WHERE storage_id = '01a10000-0000-7000-8000-000000009901'
  );
