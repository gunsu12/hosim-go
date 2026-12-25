-- +goose Up
-- =========================================================================
-- Multi-Site Fase 3: Isolasi Inventory, Procurement, Treasury & Penomoran
-- Pola: Expand -> Deterministic Backfill -> Contract / Tighten
-- =========================================================================

-- +goose StatementBegin
DO $$
DECLARE
    v_default_site_id VARCHAR(36);
BEGIN
    SELECT id INTO v_default_site_id
    FROM sites
    WHERE is_default = TRUE AND deleted_at IS NULL
    ORDER BY created_at ASC
    LIMIT 1;

    IF v_default_site_id IS NULL THEN
        RAISE EXCEPTION 'Site default belum tersedia; jalankan migrasi 00030 terlebih dahulu';
    END IF;

    -- 1. Expand + Backfill + Tighten site_id pada 17 tabel Fase 3
    ALTER TABLE stock_balances ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE stock_balances SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE stock_balances ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE inventory_idempotency_keys ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE inventory_idempotency_keys SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE inventory_idempotency_keys ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE stock_opnames ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE stock_opnames SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE stock_opnames ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE stock_transfer_requests ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE stock_transfer_requests SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE stock_transfer_requests ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE distribution_requests ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE distribution_requests SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE distribution_requests ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE stock_distributions ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE stock_distributions SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE stock_distributions ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE inventory_sequences ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE inventory_sequences SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE inventory_sequences ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE purchase_requisitions ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE purchase_requisitions SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE purchase_requisitions ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE purchase_orders ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE purchase_orders SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE purchase_orders ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE goods_receipts ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE goods_receipts SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE goods_receipts ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE purchase_returns ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE purchase_returns SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE purchase_returns ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE purchase_return_refunds ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE purchase_return_refunds SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE purchase_return_refunds ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE purchase_invoices ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE purchase_invoices SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE purchase_invoices ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE purchase_invoice_settlements ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE purchase_invoice_settlements SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE purchase_invoice_settlements ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE procurement_sequences ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE procurement_sequences SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE procurement_sequences ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE ap_payments ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE ap_payments SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE ap_payments ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE treasury_sequences ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE treasury_sequences SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE treasury_sequences ALTER COLUMN site_id SET NOT NULL;
END $$;
-- +goose StatementEnd

-- 2. Index site_id untuk performa query ter-scope (14 tabel non-sequence)
CREATE INDEX IF NOT EXISTS idx_stock_balances_site_id ON stock_balances(site_id);
CREATE INDEX IF NOT EXISTS idx_inventory_idempotency_keys_site_id ON inventory_idempotency_keys(site_id);
CREATE INDEX IF NOT EXISTS idx_stock_opnames_site_id ON stock_opnames(site_id);
CREATE INDEX IF NOT EXISTS idx_stock_transfer_requests_site_id ON stock_transfer_requests(site_id);
CREATE INDEX IF NOT EXISTS idx_distribution_requests_site_id ON distribution_requests(site_id);
CREATE INDEX IF NOT EXISTS idx_stock_distributions_site_id ON stock_distributions(site_id);
CREATE INDEX IF NOT EXISTS idx_purchase_requisitions_site_id ON purchase_requisitions(site_id);
CREATE INDEX IF NOT EXISTS idx_purchase_orders_site_id ON purchase_orders(site_id);
CREATE INDEX IF NOT EXISTS idx_goods_receipts_site_id ON goods_receipts(site_id);
CREATE INDEX IF NOT EXISTS idx_purchase_returns_site_id ON purchase_returns(site_id);
CREATE INDEX IF NOT EXISTS idx_purchase_return_refunds_site_id ON purchase_return_refunds(site_id);
CREATE INDEX IF NOT EXISTS idx_purchase_invoices_site_id ON purchase_invoices(site_id);
CREATE INDEX IF NOT EXISTS idx_purchase_invoice_settlements_site_id ON purchase_invoice_settlements(site_id);
CREATE INDEX IF NOT EXISTS idx_ap_payments_site_id ON ap_payments(site_id);

-- 3. Update PK 3 tabel sequence menjadi (site_id, prefix, period_key)
ALTER TABLE inventory_sequences DROP CONSTRAINT IF EXISTS inventory_sequences_pkey;
ALTER TABLE inventory_sequences ADD CONSTRAINT inventory_sequences_pkey PRIMARY KEY (site_id, prefix, period_key);

ALTER TABLE procurement_sequences DROP CONSTRAINT IF EXISTS procurement_sequences_pkey;
ALTER TABLE procurement_sequences ADD CONSTRAINT procurement_sequences_pkey PRIMARY KEY (site_id, prefix, period_key);

ALTER TABLE treasury_sequences DROP CONSTRAINT IF EXISTS treasury_sequences_pkey;
ALTER TABLE treasury_sequences ADD CONSTRAINT treasury_sequences_pkey PRIMARY KEY (site_id, prefix, period_key);

-- 4. Ganti seluruh UNIQUE constraint/index global menjadi komposit (site_id, ...)
-- stock_balances
ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS uq_stock_balances_storage_item;
ALTER TABLE stock_balances ADD CONSTRAINT uq_stock_balances_site_storage_item UNIQUE (site_id, storage_id, item_id);

-- inventory_idempotency_keys
ALTER TABLE inventory_idempotency_keys DROP CONSTRAINT IF EXISTS inventory_idempotency_keys_pkey;
ALTER TABLE inventory_idempotency_keys ADD CONSTRAINT inventory_idempotency_keys_pkey PRIMARY KEY (site_id, operation, idempotency_key);

-- stock_opnames
DROP INDEX IF EXISTS idx_stock_opnames_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_opnames_site_number
    ON stock_opnames(site_id, opname_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_stock_opnames_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_opnames_site_idem
    ON stock_opnames(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- stock_transfer_requests
DROP INDEX IF EXISTS idx_str_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_str_site_number
    ON stock_transfer_requests(site_id, request_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_str_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_str_site_idem
    ON stock_transfer_requests(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- distribution_requests
DROP INDEX IF EXISTS idx_drq_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_drq_site_number
    ON distribution_requests(site_id, request_number) WHERE deleted_at IS NULL;

-- stock_distributions
DROP INDEX IF EXISTS idx_sdist_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_site_number
    ON stock_distributions(site_id, distribution_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_sdist_deliver_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_site_deliver_idem
    ON stock_distributions(site_id, deliver_idempotency_key) WHERE deliver_idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_sdist_confirm_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_site_confirm_idem
    ON stock_distributions(site_id, confirm_idempotency_key) WHERE confirm_idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- purchase_requisitions
DROP INDEX IF EXISTS idx_purchase_requisitions_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_requisitions_site_number
    ON purchase_requisitions(site_id, pr_number) WHERE deleted_at IS NULL;

-- purchase_orders
DROP INDEX IF EXISTS idx_purchase_orders_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_orders_site_number
    ON purchase_orders(site_id, po_number) WHERE deleted_at IS NULL;

-- goods_receipts
DROP INDEX IF EXISTS idx_goods_receipts_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_goods_receipts_site_number
    ON goods_receipts(site_id, grn_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_goods_receipts_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_goods_receipts_site_idempotency
    ON goods_receipts(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- purchase_returns
DROP INDEX IF EXISTS idx_purchase_returns_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_returns_site_number
    ON purchase_returns(site_id, return_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_returns_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_returns_site_idempotency
    ON purchase_returns(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- purchase_return_refunds
DROP INDEX IF EXISTS idx_pr_ret_refunds_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_site_number
    ON purchase_return_refunds(site_id, refund_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_pr_ret_refunds_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_site_idem
    ON purchase_return_refunds(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

DROP INDEX IF EXISTS idx_pr_ret_refunds_void_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_site_void_idem
    ON purchase_return_refunds(site_id, void_idempotency_key) WHERE void_idempotency_key IS NOT NULL;

-- purchase_invoices
DROP INDEX IF EXISTS idx_purchase_invoices_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_site_number
    ON purchase_invoices(site_id, invoice_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_invoices_vendor_no;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_site_vendor_no
    ON purchase_invoices(site_id, supplier_id, vendor_invoice_number) WHERE status <> 'VOIDED' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_invoices_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_site_idempotency
    ON purchase_invoices(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- purchase_invoice_settlements
ALTER TABLE purchase_invoice_settlements DROP CONSTRAINT IF EXISTS purchase_invoice_settlements_idempotency_key_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pinv_settlements_site_idempotency
    ON purchase_invoice_settlements(site_id, idempotency_key);

DROP INDEX IF EXISTS idx_pinv_settlements_rev_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pinv_settlements_site_rev_idempotency
    ON purchase_invoice_settlements(site_id, reversal_idempotency_key) WHERE reversal_idempotency_key IS NOT NULL;

-- ap_payments
DROP INDEX IF EXISTS idx_ap_payments_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_site_number
    ON ap_payments(site_id, payment_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_ap_payments_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_site_idempotency
    ON ap_payments(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_ap_payments_void_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_site_void_idempotency
    ON ap_payments(site_id, void_idempotency_key) WHERE void_idempotency_key IS NOT NULL AND deleted_at IS NULL;

-- 5. Parent UNIQUE (site_id, id) & Composite Foreign Keys (seluruhnya ON DELETE RESTRICT)
ALTER TABLE distribution_requests ADD CONSTRAINT uq_distribution_requests_site_id UNIQUE (site_id, id);
ALTER TABLE purchase_orders ADD CONSTRAINT uq_purchase_orders_site_id UNIQUE (site_id, id);
ALTER TABLE goods_receipts ADD CONSTRAINT uq_goods_receipts_site_id UNIQUE (site_id, id);
ALTER TABLE purchase_returns ADD CONSTRAINT uq_purchase_returns_site_id UNIQUE (site_id, id);
ALTER TABLE purchase_invoices ADD CONSTRAINT uq_purchase_invoices_site_id UNIQUE (site_id, id);

ALTER TABLE stock_balances
    ADD CONSTRAINT fk_stock_balances_site_storage
    FOREIGN KEY (site_id, storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_balances
    ADD CONSTRAINT fk_stock_balances_site_item
    FOREIGN KEY (site_id, item_id) REFERENCES items(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_opnames
    ADD CONSTRAINT fk_stock_opnames_site_storage
    FOREIGN KEY (site_id, storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_opnames
    ADD CONSTRAINT fk_stock_opnames_site_journal
    FOREIGN KEY (site_id, journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_transfer_requests
    ADD CONSTRAINT fk_str_site_from_storage
    FOREIGN KEY (site_id, from_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_transfer_requests
    ADD CONSTRAINT fk_str_site_to_storage
    FOREIGN KEY (site_id, to_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE distribution_requests
    ADD CONSTRAINT fk_drq_site_from_storage
    FOREIGN KEY (site_id, from_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE distribution_requests
    ADD CONSTRAINT fk_drq_site_to_storage
    FOREIGN KEY (site_id, to_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_distributions
    ADD CONSTRAINT fk_sdist_site_request
    FOREIGN KEY (site_id, distribution_request_id) REFERENCES distribution_requests(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_distributions
    ADD CONSTRAINT fk_sdist_site_from_storage
    FOREIGN KEY (site_id, from_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_distributions
    ADD CONSTRAINT fk_sdist_site_virtual_storage
    FOREIGN KEY (site_id, virtual_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE stock_distributions
    ADD CONSTRAINT fk_sdist_site_to_storage
    FOREIGN KEY (site_id, to_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_requisitions
    ADD CONSTRAINT fk_pr_site_department
    FOREIGN KEY (site_id, department_id) REFERENCES departements(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_requisitions
    ADD CONSTRAINT fk_pr_site_target_storage
    FOREIGN KEY (site_id, target_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_requisitions
    ADD CONSTRAINT fk_pr_site_product_line
    FOREIGN KEY (site_id, product_line_id) REFERENCES item_product_lines(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_orders
    ADD CONSTRAINT fk_po_site_supplier
    FOREIGN KEY (site_id, supplier_id) REFERENCES suppliers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_orders
    ADD CONSTRAINT fk_po_site_target_storage
    FOREIGN KEY (site_id, target_storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_orders
    ADD CONSTRAINT fk_po_site_product_line
    FOREIGN KEY (site_id, product_line_id) REFERENCES item_product_lines(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_orders
    ADD CONSTRAINT fk_po_site_replaced_by
    FOREIGN KEY (site_id, replaced_by_po_id) REFERENCES purchase_orders(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_orders
    ADD CONSTRAINT fk_po_site_replaces
    FOREIGN KEY (site_id, replaces_po_id) REFERENCES purchase_orders(site_id, id) ON DELETE RESTRICT;

ALTER TABLE goods_receipts
    ADD CONSTRAINT fk_grn_site_po
    FOREIGN KEY (site_id, purchase_order_id) REFERENCES purchase_orders(site_id, id) ON DELETE RESTRICT;

ALTER TABLE goods_receipts
    ADD CONSTRAINT fk_grn_site_return
    FOREIGN KEY (site_id, purchase_return_id) REFERENCES purchase_returns(site_id, id) ON DELETE RESTRICT;

ALTER TABLE goods_receipts
    ADD CONSTRAINT fk_grn_site_supplier
    FOREIGN KEY (site_id, supplier_id) REFERENCES suppliers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE goods_receipts
    ADD CONSTRAINT fk_grn_site_storage
    FOREIGN KEY (site_id, storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE goods_receipts
    ADD CONSTRAINT fk_grn_site_journal
    FOREIGN KEY (site_id, journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_returns
    ADD CONSTRAINT fk_ret_site_supplier
    FOREIGN KEY (site_id, supplier_id) REFERENCES suppliers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_returns
    ADD CONSTRAINT fk_ret_site_grn
    FOREIGN KEY (site_id, goods_receipt_id) REFERENCES goods_receipts(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_returns
    ADD CONSTRAINT fk_ret_site_storage
    FOREIGN KEY (site_id, storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_returns
    ADD CONSTRAINT fk_ret_site_journal
    FOREIGN KEY (site_id, journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_return_refunds
    ADD CONSTRAINT fk_rrf_site_return
    FOREIGN KEY (site_id, purchase_return_id) REFERENCES purchase_returns(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_return_refunds
    ADD CONSTRAINT fk_rrf_site_journal
    FOREIGN KEY (site_id, journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_return_refunds
    ADD CONSTRAINT fk_rrf_site_reversal_journal
    FOREIGN KEY (site_id, reversal_journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_invoices
    ADD CONSTRAINT fk_pinv_site_supplier
    FOREIGN KEY (site_id, supplier_id) REFERENCES suppliers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_invoices
    ADD CONSTRAINT fk_pinv_site_journal
    FOREIGN KEY (site_id, journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE purchase_invoice_settlements
    ADD CONSTRAINT fk_pinv_settlements_site_invoice
    FOREIGN KEY (site_id, purchase_invoice_id) REFERENCES purchase_invoices(site_id, id) ON DELETE RESTRICT;

ALTER TABLE ap_payments
    ADD CONSTRAINT fk_ap_payments_site_supplier
    FOREIGN KEY (site_id, supplier_id) REFERENCES suppliers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE ap_payments
    ADD CONSTRAINT fk_ap_payments_site_journal
    FOREIGN KEY (site_id, journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE ap_payments
    ADD CONSTRAINT fk_ap_payments_site_reversal_journal
    FOREIGN KEY (site_id, reversal_journal_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;


-- +goose Down
-- 1. Hapus composite FKs
ALTER TABLE ap_payments DROP CONSTRAINT IF EXISTS fk_ap_payments_site_reversal_journal;
ALTER TABLE ap_payments DROP CONSTRAINT IF EXISTS fk_ap_payments_site_journal;
ALTER TABLE ap_payments DROP CONSTRAINT IF EXISTS fk_ap_payments_site_supplier;
ALTER TABLE purchase_invoice_settlements DROP CONSTRAINT IF EXISTS fk_pinv_settlements_site_invoice;
ALTER TABLE purchase_invoices DROP CONSTRAINT IF EXISTS fk_pinv_site_journal;
ALTER TABLE purchase_invoices DROP CONSTRAINT IF EXISTS fk_pinv_site_supplier;
ALTER TABLE purchase_return_refunds DROP CONSTRAINT IF EXISTS fk_rrf_site_reversal_journal;
ALTER TABLE purchase_return_refunds DROP CONSTRAINT IF EXISTS fk_rrf_site_journal;
ALTER TABLE purchase_return_refunds DROP CONSTRAINT IF EXISTS fk_rrf_site_return;
ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS fk_ret_site_journal;
ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS fk_ret_site_storage;
ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS fk_ret_site_grn;
ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS fk_ret_site_supplier;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS fk_grn_site_journal;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS fk_grn_site_storage;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS fk_grn_site_supplier;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS fk_grn_site_return;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS fk_grn_site_po;
ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_po_site_replaces;
ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_po_site_replaced_by;
ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_po_site_product_line;
ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_po_site_target_storage;
ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_po_site_supplier;
ALTER TABLE purchase_requisitions DROP CONSTRAINT IF EXISTS fk_pr_site_product_line;
ALTER TABLE purchase_requisitions DROP CONSTRAINT IF EXISTS fk_pr_site_target_storage;
ALTER TABLE purchase_requisitions DROP CONSTRAINT IF EXISTS fk_pr_site_department;
ALTER TABLE stock_distributions DROP CONSTRAINT IF EXISTS fk_sdist_site_to_storage;
ALTER TABLE stock_distributions DROP CONSTRAINT IF EXISTS fk_sdist_site_virtual_storage;
ALTER TABLE stock_distributions DROP CONSTRAINT IF EXISTS fk_sdist_site_from_storage;
ALTER TABLE stock_distributions DROP CONSTRAINT IF EXISTS fk_sdist_site_request;
ALTER TABLE distribution_requests DROP CONSTRAINT IF EXISTS fk_drq_site_to_storage;
ALTER TABLE distribution_requests DROP CONSTRAINT IF EXISTS fk_drq_site_from_storage;
ALTER TABLE stock_transfer_requests DROP CONSTRAINT IF EXISTS fk_str_site_to_storage;
ALTER TABLE stock_transfer_requests DROP CONSTRAINT IF EXISTS fk_str_site_from_storage;
ALTER TABLE stock_opnames DROP CONSTRAINT IF EXISTS fk_stock_opnames_site_journal;
ALTER TABLE stock_opnames DROP CONSTRAINT IF EXISTS fk_stock_opnames_site_storage;
ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS fk_stock_balances_site_item;
ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS fk_stock_balances_site_storage;

-- 2. Hapus parent UNIQUE (site_id, id)
ALTER TABLE purchase_invoices DROP CONSTRAINT IF EXISTS uq_purchase_invoices_site_id;
ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS uq_purchase_returns_site_id;
ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS uq_goods_receipts_site_id;
ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS uq_purchase_orders_site_id;
ALTER TABLE distribution_requests DROP CONSTRAINT IF EXISTS uq_distribution_requests_site_id;

-- 3. Kembalikan UNIQUE constraints/indexes global
DROP INDEX IF EXISTS idx_ap_payments_site_void_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_void_idempotency
    ON ap_payments(void_idempotency_key) WHERE void_idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_ap_payments_site_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_idempotency
    ON ap_payments(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_ap_payments_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_number
    ON ap_payments(payment_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_pinv_settlements_site_rev_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pinv_settlements_rev_idempotency
    ON purchase_invoice_settlements(reversal_idempotency_key) WHERE reversal_idempotency_key IS NOT NULL;

DROP INDEX IF EXISTS idx_pinv_settlements_site_idempotency;
ALTER TABLE purchase_invoice_settlements ADD CONSTRAINT purchase_invoice_settlements_idempotency_key_key UNIQUE (idempotency_key);

DROP INDEX IF EXISTS idx_purchase_invoices_site_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_idempotency
    ON purchase_invoices(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_invoices_site_vendor_no;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_vendor_no
    ON purchase_invoices(supplier_id, vendor_invoice_number) WHERE status <> 'VOIDED' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_invoices_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_invoices_number
    ON purchase_invoices(invoice_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_pr_ret_refunds_site_void_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_void_idem
    ON purchase_return_refunds(void_idempotency_key) WHERE void_idempotency_key IS NOT NULL;

DROP INDEX IF EXISTS idx_pr_ret_refunds_site_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_idem
    ON purchase_return_refunds(idempotency_key) WHERE idempotency_key IS NOT NULL;

DROP INDEX IF EXISTS idx_pr_ret_refunds_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pr_ret_refunds_number
    ON purchase_return_refunds(refund_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_returns_site_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_returns_idempotency
    ON purchase_returns(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_returns_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_returns_number
    ON purchase_returns(return_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_goods_receipts_site_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS idx_goods_receipts_idempotency
    ON goods_receipts(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_goods_receipts_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_goods_receipts_number
    ON goods_receipts(grn_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_orders_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_orders_number
    ON purchase_orders(po_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_purchase_requisitions_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_requisitions_number
    ON purchase_requisitions(pr_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_sdist_site_confirm_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_confirm_idem
    ON stock_distributions(confirm_idempotency_key) WHERE confirm_idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_sdist_site_deliver_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_deliver_idem
    ON stock_distributions(deliver_idempotency_key) WHERE deliver_idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_sdist_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_sdist_number
    ON stock_distributions(distribution_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_drq_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_drq_number
    ON distribution_requests(request_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_str_site_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_str_idem
    ON stock_transfer_requests(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_str_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_str_number
    ON stock_transfer_requests(request_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_stock_opnames_site_idem;
CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_opnames_idem
    ON stock_opnames(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_stock_opnames_site_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_opnames_number
    ON stock_opnames(opname_number) WHERE deleted_at IS NULL;

ALTER TABLE inventory_idempotency_keys DROP CONSTRAINT IF EXISTS inventory_idempotency_keys_pkey;
ALTER TABLE inventory_idempotency_keys ADD CONSTRAINT inventory_idempotency_keys_pkey PRIMARY KEY (operation, idempotency_key);

ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS uq_stock_balances_site_storage_item;
ALTER TABLE stock_balances ADD CONSTRAINT uq_stock_balances_storage_item UNIQUE (storage_id, item_id);

-- 4. Kembalikan PK 3 tabel sequence
ALTER TABLE treasury_sequences DROP CONSTRAINT IF EXISTS treasury_sequences_pkey;
ALTER TABLE treasury_sequences ADD CONSTRAINT treasury_sequences_pkey PRIMARY KEY (prefix, period_key);

ALTER TABLE procurement_sequences DROP CONSTRAINT IF EXISTS procurement_sequences_pkey;
ALTER TABLE procurement_sequences ADD CONSTRAINT procurement_sequences_pkey PRIMARY KEY (prefix, period_key);

ALTER TABLE inventory_sequences DROP CONSTRAINT IF EXISTS inventory_sequences_pkey;
ALTER TABLE inventory_sequences ADD CONSTRAINT inventory_sequences_pkey PRIMARY KEY (prefix, period_key);

-- 5. Hapus index & kolom site_id pada 17 tabel
DROP INDEX IF EXISTS idx_ap_payments_site_id;
DROP INDEX IF EXISTS idx_purchase_invoice_settlements_site_id;
DROP INDEX IF EXISTS idx_purchase_invoices_site_id;
DROP INDEX IF EXISTS idx_purchase_return_refunds_site_id;
DROP INDEX IF EXISTS idx_purchase_returns_site_id;
DROP INDEX IF EXISTS idx_goods_receipts_site_id;
DROP INDEX IF EXISTS idx_purchase_orders_site_id;
DROP INDEX IF EXISTS idx_purchase_requisitions_site_id;
DROP INDEX IF EXISTS idx_stock_distributions_site_id;
DROP INDEX IF EXISTS idx_distribution_requests_site_id;
DROP INDEX IF EXISTS idx_stock_transfer_requests_site_id;
DROP INDEX IF EXISTS idx_stock_opnames_site_id;
DROP INDEX IF EXISTS idx_inventory_idempotency_keys_site_id;
DROP INDEX IF EXISTS idx_stock_balances_site_id;

ALTER TABLE treasury_sequences DROP COLUMN IF EXISTS site_id;
ALTER TABLE ap_payments DROP COLUMN IF EXISTS site_id;
ALTER TABLE procurement_sequences DROP COLUMN IF EXISTS site_id;
ALTER TABLE purchase_invoice_settlements DROP COLUMN IF EXISTS site_id;
ALTER TABLE purchase_invoices DROP COLUMN IF EXISTS site_id;
ALTER TABLE purchase_return_refunds DROP COLUMN IF EXISTS site_id;
ALTER TABLE purchase_returns DROP COLUMN IF EXISTS site_id;
ALTER TABLE goods_receipts DROP COLUMN IF EXISTS site_id;
ALTER TABLE purchase_orders DROP COLUMN IF EXISTS site_id;
ALTER TABLE purchase_requisitions DROP COLUMN IF EXISTS site_id;
ALTER TABLE inventory_sequences DROP COLUMN IF EXISTS site_id;
ALTER TABLE stock_distributions DROP COLUMN IF EXISTS site_id;
ALTER TABLE distribution_requests DROP COLUMN IF EXISTS site_id;
ALTER TABLE stock_transfer_requests DROP COLUMN IF EXISTS site_id;
ALTER TABLE stock_opnames DROP COLUMN IF EXISTS site_id;
ALTER TABLE inventory_idempotency_keys DROP COLUMN IF EXISTS site_id;
ALTER TABLE stock_balances DROP COLUMN IF EXISTS site_id;
