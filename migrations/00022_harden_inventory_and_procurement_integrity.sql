-- +goose Up
-- ========================================================
-- Modul: Hardening Integritas Inventory & Procurement
-- ========================================================

-- 1. Isolasi idempotency_key inventory per operation
ALTER TABLE inventory_idempotency_keys
    DROP CONSTRAINT IF EXISTS inventory_idempotency_keys_pkey,
    ADD CONSTRAINT inventory_idempotency_keys_pkey PRIMARY KEY (operation, idempotency_key);

-- 2. CHECK constraint tambahan pada stock_balances dan purchase_order_items
ALTER TABLE stock_balances
    DROP CONSTRAINT IF EXISTS chk_stock_balances_max_ge_min,
    ADD CONSTRAINT chk_stock_balances_max_ge_min CHECK (max_stock = 0 OR max_stock >= min_stock);

ALTER TABLE purchase_order_items
    DROP CONSTRAINT IF EXISTS chk_po_items_qty,
    ADD CONSTRAINT chk_po_items_qty CHECK (
        ordered_qty > 0
        AND received_qty >= 0
        AND received_qty <= ordered_qty
        AND returned_qty >= 0
        AND returned_qty <= received_qty
    );

-- 3. Foreign keys referensi jurnal akuntansi & mutasi/batch stok (ON DELETE RESTRICT)
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_goods_receipts_journal_entry') THEN
        ALTER TABLE goods_receipts
            ADD CONSTRAINT fk_goods_receipts_journal_entry
            FOREIGN KEY (journal_entry_id) REFERENCES journal_entries(id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_returns_journal_entry') THEN
        ALTER TABLE purchase_returns
            ADD CONSTRAINT fk_purchase_returns_journal_entry
            FOREIGN KEY (journal_entry_id) REFERENCES journal_entries(id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_invoices_journal_entry') THEN
        ALTER TABLE purchase_invoices
            ADD CONSTRAINT fk_purchase_invoices_journal_entry
            FOREIGN KEY (journal_entry_id) REFERENCES journal_entries(id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_grn_items_stock_batch') THEN
        ALTER TABLE goods_receipt_items
            ADD CONSTRAINT fk_grn_items_stock_batch
            FOREIGN KEY (stock_batch_id) REFERENCES stock_batches(id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_grn_items_stock_movement') THEN
        ALTER TABLE goods_receipt_items
            ADD CONSTRAINT fk_grn_items_stock_movement
            FOREIGN KEY (stock_movement_id) REFERENCES stock_movements(id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_pr_ret_items_stock_batch') THEN
        ALTER TABLE purchase_return_items
            ADD CONSTRAINT fk_pr_ret_items_stock_batch
            FOREIGN KEY (stock_batch_id) REFERENCES stock_batches(id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_pr_ret_items_stock_movement') THEN
        ALTER TABLE purchase_return_items
            ADD CONSTRAINT fk_pr_ret_items_stock_movement
            FOREIGN KEY (stock_movement_id) REFERENCES stock_movements(id) ON DELETE RESTRICT;
    END IF;
END $$;
-- +goose StatementEnd

-- 4. Indeks soft-delete & foreign key yang terlewat
CREATE INDEX IF NOT EXISTS idx_goods_receipts_deleted_at ON goods_receipts(deleted_at);
CREATE INDEX IF NOT EXISTS idx_purchase_returns_deleted_at ON purchase_returns(deleted_at);
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_deleted_at ON purchase_invoices(deleted_at);

DROP INDEX IF EXISTS idx_purchase_invoices_due_date;
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_due_date
    ON purchase_invoices(due_date)
    WHERE payment_status IN ('UNPAID', 'PARTIALLY_PAID') AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_grn_items_item_id ON goods_receipt_items(item_id);
CREATE INDEX IF NOT EXISTS idx_purchase_returns_grn_id
    ON purchase_returns(goods_receipt_id)
    WHERE goods_receipt_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_pr_ret_items_grn_item_id
    ON purchase_return_items(grn_item_id)
    WHERE grn_item_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_pr_ret_items_item_id ON purchase_return_items(item_id);
CREATE INDEX IF NOT EXISTS idx_pinv_items_po_item_id ON purchase_invoice_items(po_item_id);
CREATE INDEX IF NOT EXISTS idx_pinv_items_item_id ON purchase_invoice_items(item_id);

-- +goose Down
DROP INDEX IF EXISTS idx_pinv_items_item_id;
DROP INDEX IF EXISTS idx_pinv_items_po_item_id;
DROP INDEX IF EXISTS idx_pr_ret_items_item_id;
DROP INDEX IF EXISTS idx_pr_ret_items_grn_item_id;
DROP INDEX IF EXISTS idx_purchase_returns_grn_id;
DROP INDEX IF EXISTS idx_grn_items_item_id;

DROP INDEX IF EXISTS idx_purchase_invoices_due_date;
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_due_date
    ON purchase_invoices(due_date)
    WHERE payment_status IN ('UNPAID', 'PARTIALLY_PAID');

DROP INDEX IF EXISTS idx_purchase_invoices_deleted_at;
DROP INDEX IF EXISTS idx_purchase_returns_deleted_at;
DROP INDEX IF EXISTS idx_goods_receipts_deleted_at;

ALTER TABLE purchase_return_items
    DROP CONSTRAINT IF EXISTS fk_pr_ret_items_stock_movement,
    DROP CONSTRAINT IF EXISTS fk_pr_ret_items_stock_batch;
ALTER TABLE goods_receipt_items
    DROP CONSTRAINT IF EXISTS fk_grn_items_stock_movement,
    DROP CONSTRAINT IF EXISTS fk_grn_items_stock_batch;
ALTER TABLE purchase_invoices DROP CONSTRAINT IF EXISTS fk_purchase_invoices_journal_entry;
ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS fk_purchase_returns_journal_entry;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS fk_goods_receipts_journal_entry;

ALTER TABLE purchase_order_items
    DROP CONSTRAINT IF EXISTS chk_po_items_qty,
    ADD CONSTRAINT chk_po_items_qty CHECK (
        ordered_qty > 0
        AND received_qty >= 0
        AND received_qty <= ordered_qty
        AND returned_qty >= 0
    );

ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS chk_stock_balances_max_ge_min;

ALTER TABLE inventory_idempotency_keys
    DROP CONSTRAINT IF EXISTS inventory_idempotency_keys_pkey,
    ADD CONSTRAINT inventory_idempotency_keys_pkey PRIMARY KEY (idempotency_key);
