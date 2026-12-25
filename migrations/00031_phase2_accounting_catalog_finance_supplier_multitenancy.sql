-- +goose Up
-- =========================================================================
-- Multi-Site Fase 2: Isolasi Akuntansi, Katalog Item, Tarif, & Supplier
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

    -- 1. Expand + Backfill + Tighten site_id pada 14 tabel Fase 2
    ALTER TABLE chart_of_accounts ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE chart_of_accounts SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE chart_of_accounts ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE fiscal_years ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE fiscal_years SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE fiscal_years ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE fiscal_periods ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE fiscal_periods SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE fiscal_periods ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE journal_entries ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE journal_entries SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE journal_entries ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE journal_sequences ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE journal_sequences SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE journal_sequences ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE item_categories ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE item_categories SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE item_categories ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE item_product_lines ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE item_product_lines SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE item_product_lines ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE items ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE items SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE items ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE tariff_classes ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE tariff_classes SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE tariff_classes ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE tariff_components ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE tariff_components SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE tariff_components ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE tariff_price_plans ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE tariff_price_plans SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE tariff_price_plans ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE price_schemas ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE price_schemas SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE price_schemas ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE suppliers ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE suppliers SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE suppliers ALTER COLUMN site_id SET NOT NULL;

    ALTER TABLE supplier_items ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
    UPDATE supplier_items SET site_id = v_default_site_id WHERE site_id IS NULL;
    ALTER TABLE supplier_items ALTER COLUMN site_id SET NOT NULL;
END $$;
-- +goose StatementEnd

-- 2. Index site_id untuk performa query ter-scope
CREATE INDEX IF NOT EXISTS idx_chart_of_accounts_site_id ON chart_of_accounts(site_id);
CREATE INDEX IF NOT EXISTS idx_fiscal_years_site_id ON fiscal_years(site_id);
CREATE INDEX IF NOT EXISTS idx_fiscal_periods_site_id ON fiscal_periods(site_id);
CREATE INDEX IF NOT EXISTS idx_journal_entries_site_id ON journal_entries(site_id);
CREATE INDEX IF NOT EXISTS idx_item_categories_site_id ON item_categories(site_id);
CREATE INDEX IF NOT EXISTS idx_item_product_lines_site_id ON item_product_lines(site_id);
CREATE INDEX IF NOT EXISTS idx_items_site_id ON items(site_id);
CREATE INDEX IF NOT EXISTS idx_tariff_classes_site_id ON tariff_classes(site_id);
CREATE INDEX IF NOT EXISTS idx_tariff_components_site_id ON tariff_components(site_id);
CREATE INDEX IF NOT EXISTS idx_tariff_price_plans_site_id ON tariff_price_plans(site_id);
CREATE INDEX IF NOT EXISTS idx_price_schemas_site_id ON price_schemas(site_id);
CREATE INDEX IF NOT EXISTS idx_suppliers_site_id ON suppliers(site_id);
CREATE INDEX IF NOT EXISTS idx_supplier_items_site_id ON supplier_items(site_id);

-- 3. Update PK journal_sequences menjadi (site_id, prefix, period_key)
ALTER TABLE journal_sequences DROP CONSTRAINT IF EXISTS journal_sequences_pkey;
ALTER TABLE journal_sequences ADD CONSTRAINT journal_sequences_pkey PRIMARY KEY (site_id, prefix, period_key);

-- 4. Ganti UNIQUE constraints/indexes global menjadi komposit (site_id, ...)
-- chart_of_accounts
DROP INDEX IF EXISTS idx_chart_of_accounts_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_chart_of_accounts_site_code
    ON chart_of_accounts(site_id, code) WHERE deleted_at IS NULL;

-- fiscal_years (hapus inline UNIQUE constraint & index global)
ALTER TABLE fiscal_years DROP CONSTRAINT IF EXISTS fiscal_years_year_key;
DROP INDEX IF EXISTS idx_fiscal_years_year;
CREATE UNIQUE INDEX IF NOT EXISTS idx_fiscal_years_site_year
    ON fiscal_years(site_id, year);

-- fiscal_periods (hapus inline UNIQUE constraint & index global)
ALTER TABLE fiscal_periods DROP CONSTRAINT IF EXISTS fiscal_periods_period_key_key;
DROP INDEX IF EXISTS idx_fiscal_periods_period_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_fiscal_periods_site_period_key
    ON fiscal_periods(site_id, period_key);

-- journal_entries
DROP INDEX IF EXISTS idx_journal_entries_entry_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_site_entry_number
    ON journal_entries(site_id, entry_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_journal_entries_idempotency_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_site_idempotency_key
    ON journal_entries(site_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_journal_entries_source_ref;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_site_source_ref
    ON journal_entries(site_id, source_module, source_id) WHERE source_module IS NOT NULL AND source_id IS NOT NULL AND deleted_at IS NULL;

-- item_categories
DROP INDEX IF EXISTS idx_item_categories_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_item_categories_site_code
    ON item_categories(site_id, code) WHERE deleted_at IS NULL;

-- item_product_lines
DROP INDEX IF EXISTS idx_item_product_lines_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_item_product_lines_site_code
    ON item_product_lines(site_id, code) WHERE deleted_at IS NULL;

-- items
DROP INDEX IF EXISTS idx_items_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_items_site_code
    ON items(site_id, code) WHERE deleted_at IS NULL;

-- tariff_classes
ALTER TABLE tariff_classes DROP CONSTRAINT IF EXISTS tariff_classes_code_key;
DROP INDEX IF EXISTS idx_tariff_classes_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_classes_site_code
    ON tariff_classes(site_id, code) WHERE deleted_at IS NULL;

-- tariff_components
ALTER TABLE tariff_components DROP CONSTRAINT IF EXISTS tariff_components_code_key;
DROP INDEX IF EXISTS idx_tariff_components_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_components_site_code
    ON tariff_components(site_id, code) WHERE deleted_at IS NULL;

-- tariff_price_plans
DROP INDEX IF EXISTS idx_tariff_price_plans_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_price_plans_site_code
    ON tariff_price_plans(site_id, code) WHERE deleted_at IS NULL;

-- price_schemas (tidak memiliki deleted_at)
ALTER TABLE price_schemas DROP CONSTRAINT IF EXISTS price_schemas_code_key;
DROP INDEX IF EXISTS idx_price_schemas_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_price_schemas_site_code
    ON price_schemas(site_id, code);

-- suppliers
DROP INDEX IF EXISTS idx_suppliers_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_suppliers_site_code
    ON suppliers(site_id, code) WHERE deleted_at IS NULL;

-- supplier_items
DROP INDEX IF EXISTS uq_supplier_items_supplier_item;
CREATE UNIQUE INDEX IF NOT EXISTS uq_supplier_items_site_supplier_item
    ON supplier_items(site_id, supplier_id, item_id) WHERE deleted_at IS NULL;

-- 5. Parent UNIQUE (site_id, id) & Composite Foreign Keys (seluruhnya ON DELETE RESTRICT)
ALTER TABLE chart_of_accounts ADD CONSTRAINT uq_chart_of_accounts_site_id UNIQUE (site_id, id);
ALTER TABLE fiscal_years ADD CONSTRAINT uq_fiscal_years_site_id UNIQUE (site_id, id);
ALTER TABLE fiscal_periods ADD CONSTRAINT uq_fiscal_periods_site_id UNIQUE (site_id, id);
ALTER TABLE journal_entries ADD CONSTRAINT uq_journal_entries_site_id UNIQUE (site_id, id);
ALTER TABLE item_categories ADD CONSTRAINT uq_item_categories_site_id UNIQUE (site_id, id);
ALTER TABLE item_product_lines ADD CONSTRAINT uq_item_product_lines_site_id UNIQUE (site_id, id);
ALTER TABLE items ADD CONSTRAINT uq_items_site_id UNIQUE (site_id, id);
ALTER TABLE tariff_classes ADD CONSTRAINT uq_tariff_classes_site_id UNIQUE (site_id, id);
ALTER TABLE tariff_components ADD CONSTRAINT uq_tariff_components_site_id UNIQUE (site_id, id);
ALTER TABLE tariff_price_plans ADD CONSTRAINT uq_tariff_price_plans_site_id UNIQUE (site_id, id);
ALTER TABLE suppliers ADD CONSTRAINT uq_suppliers_site_id UNIQUE (site_id, id);

ALTER TABLE chart_of_accounts
    ADD CONSTRAINT fk_chart_of_accounts_site_parent
    FOREIGN KEY (site_id, parent_id) REFERENCES chart_of_accounts(site_id, id) ON DELETE RESTRICT;

ALTER TABLE fiscal_years
    ADD CONSTRAINT fk_fiscal_years_site_retained_earnings
    FOREIGN KEY (site_id, retained_earnings_account_id) REFERENCES chart_of_accounts(site_id, id) ON DELETE RESTRICT;

ALTER TABLE fiscal_years
    ADD CONSTRAINT fk_fiscal_years_site_closing_journal
    FOREIGN KEY (site_id, closing_journal_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE fiscal_periods
    ADD CONSTRAINT fk_fiscal_periods_site_year
    FOREIGN KEY (site_id, fiscal_year_id) REFERENCES fiscal_years(site_id, id) ON DELETE RESTRICT;

ALTER TABLE journal_entries
    ADD CONSTRAINT fk_journal_entries_site_period
    FOREIGN KEY (site_id, fiscal_period_id) REFERENCES fiscal_periods(site_id, id) ON DELETE RESTRICT;

ALTER TABLE journal_entries
    ADD CONSTRAINT fk_journal_entries_site_reversed
    FOREIGN KEY (site_id, reversed_entry_id) REFERENCES journal_entries(site_id, id) ON DELETE RESTRICT;

ALTER TABLE items
    ADD CONSTRAINT fk_items_site_category
    FOREIGN KEY (site_id, category_id) REFERENCES item_categories(site_id, id) ON DELETE RESTRICT;

ALTER TABLE items
    ADD CONSTRAINT fk_items_site_product_line
    FOREIGN KEY (site_id, product_line_id) REFERENCES item_product_lines(site_id, id) ON DELETE RESTRICT;

ALTER TABLE tariff_price_plans
    ADD CONSTRAINT fk_tariff_price_plans_site_customer
    FOREIGN KEY (site_id, customer_id) REFERENCES customers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE price_schemas
    ADD CONSTRAINT fk_price_schemas_site_base_plan
    FOREIGN KEY (site_id, base_price_plan_id) REFERENCES tariff_price_plans(site_id, id) ON DELETE RESTRICT;

ALTER TABLE supplier_items
    ADD CONSTRAINT fk_supplier_items_site_supplier
    FOREIGN KEY (site_id, supplier_id) REFERENCES suppliers(site_id, id) ON DELETE RESTRICT;

ALTER TABLE supplier_items
    ADD CONSTRAINT fk_supplier_items_site_item
    FOREIGN KEY (site_id, item_id) REFERENCES items(site_id, id) ON DELETE RESTRICT;


-- +goose Down
-- 1. Hapus composite FKs
ALTER TABLE supplier_items DROP CONSTRAINT IF EXISTS fk_supplier_items_site_item;
ALTER TABLE supplier_items DROP CONSTRAINT IF EXISTS fk_supplier_items_site_supplier;
ALTER TABLE price_schemas DROP CONSTRAINT IF EXISTS fk_price_schemas_site_base_plan;
ALTER TABLE tariff_price_plans DROP CONSTRAINT IF EXISTS fk_tariff_price_plans_site_customer;
ALTER TABLE items DROP CONSTRAINT IF EXISTS fk_items_site_product_line;
ALTER TABLE items DROP CONSTRAINT IF EXISTS fk_items_site_category;
ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS fk_journal_entries_site_reversed;
ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS fk_journal_entries_site_period;
ALTER TABLE fiscal_periods DROP CONSTRAINT IF EXISTS fk_fiscal_periods_site_year;
ALTER TABLE fiscal_years DROP CONSTRAINT IF EXISTS fk_fiscal_years_site_closing_journal;
ALTER TABLE fiscal_years DROP CONSTRAINT IF EXISTS fk_fiscal_years_site_retained_earnings;
ALTER TABLE chart_of_accounts DROP CONSTRAINT IF EXISTS fk_chart_of_accounts_site_parent;

-- 2. Hapus parent UNIQUE (site_id, id)
ALTER TABLE suppliers DROP CONSTRAINT IF EXISTS uq_suppliers_site_id;
ALTER TABLE tariff_price_plans DROP CONSTRAINT IF EXISTS uq_tariff_price_plans_site_id;
ALTER TABLE tariff_components DROP CONSTRAINT IF EXISTS uq_tariff_components_site_id;
ALTER TABLE tariff_classes DROP CONSTRAINT IF EXISTS uq_tariff_classes_site_id;
ALTER TABLE items DROP CONSTRAINT IF EXISTS uq_items_site_id;
ALTER TABLE item_product_lines DROP CONSTRAINT IF EXISTS uq_item_product_lines_site_id;
ALTER TABLE item_categories DROP CONSTRAINT IF EXISTS uq_item_categories_site_id;
ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS uq_journal_entries_site_id;
ALTER TABLE fiscal_periods DROP CONSTRAINT IF EXISTS uq_fiscal_periods_site_id;
ALTER TABLE fiscal_years DROP CONSTRAINT IF EXISTS uq_fiscal_years_site_id;
ALTER TABLE chart_of_accounts DROP CONSTRAINT IF EXISTS uq_chart_of_accounts_site_id;

-- 3. Kembalikan UNIQUE indexes/constraints global
DROP INDEX IF EXISTS uq_supplier_items_site_supplier_item;
CREATE UNIQUE INDEX IF NOT EXISTS uq_supplier_items_supplier_item
    ON supplier_items(supplier_id, item_id) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_suppliers_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_suppliers_code
    ON suppliers(code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_price_schemas_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_price_schemas_code
    ON price_schemas(code);

DROP INDEX IF EXISTS idx_tariff_price_plans_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_price_plans_code
    ON tariff_price_plans(code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_tariff_components_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_components_code
    ON tariff_components(code);

DROP INDEX IF EXISTS idx_tariff_classes_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_tariff_classes_code
    ON tariff_classes(code);

DROP INDEX IF EXISTS idx_items_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_items_code
    ON items(code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_item_product_lines_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_item_product_lines_code
    ON item_product_lines(code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_item_categories_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_item_categories_code
    ON item_categories(code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_journal_entries_site_source_ref;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_source_ref
    ON journal_entries(source_module, source_id) WHERE source_module IS NOT NULL AND source_id IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_journal_entries_site_idempotency_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_idempotency_key
    ON journal_entries(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_journal_entries_site_entry_number;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_entry_number
    ON journal_entries(entry_number) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_fiscal_periods_site_period_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_fiscal_periods_period_key
    ON fiscal_periods(period_key);
ALTER TABLE fiscal_periods ADD CONSTRAINT fiscal_periods_period_key_key UNIQUE (period_key);

DROP INDEX IF EXISTS idx_fiscal_years_site_year;
CREATE UNIQUE INDEX IF NOT EXISTS idx_fiscal_years_year
    ON fiscal_years(year);
ALTER TABLE fiscal_years ADD CONSTRAINT fiscal_years_year_key UNIQUE (year);

DROP INDEX IF EXISTS idx_chart_of_accounts_site_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_chart_of_accounts_code
    ON chart_of_accounts(code) WHERE deleted_at IS NULL;

-- 4. Kembalikan PK journal_sequences
ALTER TABLE journal_sequences DROP CONSTRAINT IF EXISTS journal_sequences_pkey;
ALTER TABLE journal_sequences ADD CONSTRAINT journal_sequences_pkey PRIMARY KEY (prefix, period_key);

-- 5. Hapus index & kolom site_id pada 14 tabel
DROP INDEX IF EXISTS idx_supplier_items_site_id;
DROP INDEX IF EXISTS idx_suppliers_site_id;
DROP INDEX IF EXISTS idx_price_schemas_site_id;
DROP INDEX IF EXISTS idx_tariff_price_plans_site_id;
DROP INDEX IF EXISTS idx_tariff_components_site_id;
DROP INDEX IF EXISTS idx_tariff_classes_site_id;
DROP INDEX IF EXISTS idx_items_site_id;
DROP INDEX IF EXISTS idx_item_product_lines_site_id;
DROP INDEX IF EXISTS idx_item_categories_site_id;
DROP INDEX IF EXISTS idx_journal_entries_site_id;
DROP INDEX IF EXISTS idx_fiscal_periods_site_id;
DROP INDEX IF EXISTS idx_fiscal_years_site_id;
DROP INDEX IF EXISTS idx_chart_of_accounts_site_id;

ALTER TABLE supplier_items DROP COLUMN IF EXISTS site_id;
ALTER TABLE suppliers DROP COLUMN IF EXISTS site_id;
ALTER TABLE price_schemas DROP COLUMN IF EXISTS site_id;
ALTER TABLE tariff_price_plans DROP COLUMN IF EXISTS site_id;
ALTER TABLE tariff_components DROP COLUMN IF EXISTS site_id;
ALTER TABLE tariff_classes DROP COLUMN IF EXISTS site_id;
ALTER TABLE items DROP COLUMN IF EXISTS site_id;
ALTER TABLE item_product_lines DROP COLUMN IF EXISTS site_id;
ALTER TABLE item_categories DROP COLUMN IF EXISTS site_id;
ALTER TABLE journal_sequences DROP COLUMN IF EXISTS site_id;
ALTER TABLE journal_entries DROP COLUMN IF EXISTS site_id;
ALTER TABLE fiscal_periods DROP COLUMN IF EXISTS site_id;
ALTER TABLE fiscal_years DROP COLUMN IF EXISTS site_id;
ALTER TABLE chart_of_accounts DROP COLUMN IF EXISTS site_id;
