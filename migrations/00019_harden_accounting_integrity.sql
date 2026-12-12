-- +goose Up
-- ========================================================
-- Migration: Hardening Integritas & Standar Akuntansi
-- ========================================================

-- 1. Hardening Chart of Accounts (COA)
ALTER TABLE chart_of_accounts
    ADD COLUMN IF NOT EXISTS report_category VARCHAR(40),
    ADD COLUMN IF NOT EXISTS cash_flow_activity VARCHAR(20),
    ADD COLUMN IF NOT EXISTS is_control_account BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE chart_of_accounts
    DROP CONSTRAINT IF EXISTS chk_coa_report_category,
    ADD CONSTRAINT chk_coa_report_category CHECK (
        report_category IS NULL OR report_category IN (
            'CURRENT_ASSET',
            'FIXED_ASSET',
            'OTHER_ASSET',
            'SHORT_TERM_LIABILITY',
            'LONG_TERM_LIABILITY',
            'PAID_IN_CAPITAL',
            'RETAINED_EARNINGS',
            'DRAWINGS_DIVIDENDS',
            'OTHER_EQUITY',
            'OPERATING_REVENUE',
            'NON_OPERATING_REVENUE',
            'COGS',
            'OPERATING_EXPENSE',
            'NON_OPERATING_EXPENSE'
        )
    );

ALTER TABLE chart_of_accounts
    DROP CONSTRAINT IF EXISTS chk_coa_cash_flow_activity,
    ADD CONSTRAINT chk_coa_cash_flow_activity CHECK (
        cash_flow_activity IS NULL OR cash_flow_activity IN ('OPERATING', 'INVESTING', 'FINANCING')
    );

-- Backfill idempoten report_category berdasarkan type, prefix code, dan position
UPDATE chart_of_accounts
SET report_category = CASE
    WHEN type = 'ASSET' AND code LIKE '11%' THEN 'CURRENT_ASSET'
    WHEN type = 'ASSET' THEN 'FIXED_ASSET'
    WHEN type = 'LIABILITY' AND substring(code FROM 1 FOR 2) ~ '^2[2-9]$' THEN 'LONG_TERM_LIABILITY'
    WHEN type = 'LIABILITY' THEN 'SHORT_TERM_LIABILITY'
    WHEN type = 'EQUITY' AND code LIKE '32%' THEN 'RETAINED_EARNINGS'
    WHEN type = 'EQUITY' AND position = 'DEBIT' THEN 'DRAWINGS_DIVIDENDS'
    WHEN type = 'EQUITY' THEN 'PAID_IN_CAPITAL'
    WHEN type = 'REVENUE' AND code LIKE '6%' THEN 'NON_OPERATING_REVENUE'
    WHEN type = 'REVENUE' THEN 'OPERATING_REVENUE'
    WHEN type = 'EXPENSE' AND code LIKE '51%' THEN 'COGS'
    WHEN type = 'EXPENSE' AND code LIKE '7%' THEN 'NON_OPERATING_EXPENSE'
    WHEN type = 'EXPENSE' THEN 'OPERATING_EXPENSE'
    ELSE NULL
END
WHERE report_category IS NULL;

-- Backfill idempoten cash_flow_activity berdasarkan report_category & type
UPDATE chart_of_accounts
SET cash_flow_activity = CASE
    WHEN report_category IN ('FIXED_ASSET', 'OTHER_ASSET') THEN 'INVESTING'
    WHEN report_category IN ('LONG_TERM_LIABILITY', 'PAID_IN_CAPITAL', 'RETAINED_EARNINGS', 'DRAWINGS_DIVIDENDS', 'OTHER_EQUITY') THEN 'FINANCING'
    WHEN type = 'EQUITY' THEN 'FINANCING'
    ELSE 'OPERATING'
END
WHERE cash_flow_activity IS NULL;

-- 2. Hardening Journal Entries & Lines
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

ALTER TABLE journal_entries
    ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(120),
    ADD COLUMN IF NOT EXISTS source_module VARCHAR(50),
    ADD COLUMN IF NOT EXISTS source_id VARCHAR(100);

CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_idempotency_key
    ON journal_entries(idempotency_key)
    WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_source_ref
    ON journal_entries(source_module, source_id)
    WHERE source_module IS NOT NULL AND source_id IS NOT NULL AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_reversed_entry_id
    ON journal_entries(reversed_entry_id)
    WHERE reversed_entry_id IS NOT NULL AND deleted_at IS NULL;

ALTER TABLE journal_entries
    DROP CONSTRAINT IF EXISTS chk_journal_entries_posted_balanced,
    ADD CONSTRAINT chk_journal_entries_posted_balanced CHECK (
        status = 'DRAFT' OR total_debit = total_credit
    );

CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entry_lines_entry_line_no
    ON journal_entry_lines(journal_entry_id, line_number);

CREATE INDEX IF NOT EXISTS idx_journal_entry_lines_department_id
    ON journal_entry_lines(department_id)
    WHERE department_id IS NOT NULL;

-- 3. Tabel Sequence Penomoran Voucher Atomik
CREATE TABLE IF NOT EXISTS journal_sequences (
    prefix VARCHAR(20) NOT NULL,
    period_key VARCHAR(10) NOT NULL,
    last_seq BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (prefix, period_key)
);

-- Backfill sequence dari nomor voucher yang sudah ada (idempoten)
INSERT INTO journal_sequences (prefix, period_key, last_seq, updated_at)
SELECT
    split_part(entry_number, '/', 1) AS prefix,
    split_part(entry_number, '/', 2) AS period_key,
    MAX(CAST(split_part(entry_number, '/', 3) AS BIGINT)) AS last_seq,
    CURRENT_TIMESTAMP
FROM journal_entries
WHERE entry_number ~ '^[^/]+/[^/]+/[0-9]+$'
GROUP BY split_part(entry_number, '/', 1), split_part(entry_number, '/', 2)
ON CONFLICT (prefix, period_key) DO UPDATE
SET last_seq = GREATEST(journal_sequences.last_seq, EXCLUDED.last_seq),
    updated_at = CURRENT_TIMESTAMP;

-- 4. Hardening Fiscal Years & Fiscal Periods (Year-End Closing & Period 13)
ALTER TABLE fiscal_years
    ADD COLUMN IF NOT EXISTS closing_journal_id VARCHAR(36) REFERENCES journal_entries(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS retained_earnings_account_id VARCHAR(36) REFERENCES chart_of_accounts(id) ON DELETE RESTRICT;

ALTER TABLE fiscal_periods
    ADD COLUMN IF NOT EXISTS is_adjustment_period BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE fiscal_periods
    DROP COLUMN IF EXISTS is_adjustment_period;

ALTER TABLE fiscal_years
    DROP COLUMN IF EXISTS retained_earnings_account_id,
    DROP COLUMN IF EXISTS closing_journal_id;

DROP TABLE IF EXISTS journal_sequences;

DROP INDEX IF EXISTS idx_journal_entry_lines_department_id;
DROP INDEX IF EXISTS idx_journal_entry_lines_entry_line_no;

ALTER TABLE journal_entries
    DROP CONSTRAINT IF EXISTS chk_journal_entries_posted_balanced;

DROP INDEX IF EXISTS idx_journal_entries_reversed_entry_id;
DROP INDEX IF EXISTS idx_journal_entries_source_ref;
DROP INDEX IF EXISTS idx_journal_entries_idempotency_key;

ALTER TABLE journal_entries
    DROP COLUMN IF EXISTS source_id,
    DROP COLUMN IF EXISTS source_module,
    DROP COLUMN IF EXISTS idempotency_key;

ALTER TABLE journal_entries
    DROP CONSTRAINT IF EXISTS chk_journal_entries_type,
    ADD CONSTRAINT chk_journal_entries_type CHECK (
        entry_type IN (
            'GENERAL',
            'ADJUSTMENT',
            'CLOSING',
            'REVERSAL',
            'SYSTEM_BILLING',
            'SYSTEM_CASHIER',
            'SYSTEM_INVENTORY'
        )
    );

ALTER TABLE chart_of_accounts
    DROP CONSTRAINT IF EXISTS chk_coa_cash_flow_activity,
    DROP CONSTRAINT IF EXISTS chk_coa_report_category,
    DROP COLUMN IF EXISTS is_control_account,
    DROP COLUMN IF EXISTS cash_flow_activity,
    DROP COLUMN IF EXISTS report_category;
