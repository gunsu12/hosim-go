-- +goose Up
-- ========================================================
-- Modul: Finance / Treasury (AP Payment & Supplier Disbursement)
-- ========================================================

-- 1. Ekstensi tipe jurnal sistem untuk modul treasury (pembayaran hutang PBF/vendor)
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
            'SYSTEM_PROCUREMENT',
            'SYSTEM_TREASURY'
        )
    );

-- 2. Kunci akun kontrol Hutang Usaha PBF (2110) agar tidak dapat dijurnal manual (termasuk OPENING)
UPDATE chart_of_accounts
SET is_control_account = true,
    updated_at = CURRENT_TIMESTAMP
WHERE code = '2110'
  AND is_postable = true;

-- 3. Ekstensi kolom reversal pada purchase_invoice_settlements untuk dukungan VoidPayment & AP Aging historis
ALTER TABLE purchase_invoice_settlements
    ADD COLUMN IF NOT EXISTS is_reversed BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS reversal_date DATE,
    ADD COLUMN IF NOT EXISTS reversed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS reversed_by VARCHAR(50),
    ADD COLUMN IF NOT EXISTS reversal_reason TEXT,
    ADD COLUMN IF NOT EXISTS reversal_idempotency_key VARCHAR(120);

CREATE UNIQUE INDEX IF NOT EXISTS idx_pinv_settlements_rev_idempotency
    ON purchase_invoice_settlements(reversal_idempotency_key)
    WHERE reversal_idempotency_key IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_pinv_settlements_date_rev
    ON purchase_invoice_settlements(purchase_invoice_id, payment_date, is_reversed, reversal_date);

-- 4. Tabel sequence penomoran dokumen treasury atomik (format PV/YYYYMM/NNNNN)
CREATE TABLE IF NOT EXISTS treasury_sequences (
    prefix VARCHAR(20) NOT NULL,
    period_key VARCHAR(10) NOT NULL,
    last_seq BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (prefix, period_key)
);

-- 5. Header Payment Voucher (AP Payments)
CREATE TABLE IF NOT EXISTS ap_payments (
    id VARCHAR(36) PRIMARY KEY,
    payment_number VARCHAR(50) NOT NULL,
    supplier_id VARCHAR(36) NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
    payment_date DATE NOT NULL,
    payment_method VARCHAR(30) NOT NULL,
    treasury_coa_code VARCHAR(50) NOT NULL,
    reference_number VARCHAR(100),
    total_allocated_amount NUMERIC(18,2) NOT NULL,
    bank_fee_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    bank_fee_coa_code VARCHAR(50),
    early_discount_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    early_discount_coa_code VARCHAR(50),
    withholding_tax_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    withholding_tax_coa_code VARCHAR(50),
    withholding_tax_type VARCHAR(30),
    withholding_tax_ref VARCHAR(100),
    vendor_transfer_amount NUMERIC(18,2) NOT NULL,
    net_cash_amount NUMERIC(18,2) NOT NULL,
    notes TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
    idempotency_key VARCHAR(120),
    void_idempotency_key VARCHAR(120),
    journal_entry_id VARCHAR(36) REFERENCES journal_entries(id) ON DELETE RESTRICT,
    reversal_journal_entry_id VARCHAR(36) REFERENCES journal_entries(id) ON DELETE RESTRICT,
    reversal_date DATE,
    submitted_at TIMESTAMPTZ,
    submitted_by VARCHAR(50),
    approved_at TIMESTAMPTZ,
    approved_by VARCHAR(50),
    rejected_at TIMESTAMPTZ,
    rejected_by VARCHAR(50),
    rejection_reason TEXT,
    posted_at TIMESTAMPTZ,
    posted_by VARCHAR(50),
    voided_at TIMESTAMPTZ,
    voided_by VARCHAR(50),
    void_reason TEXT,
    cancelled_at TIMESTAMPTZ,
    cancelled_by VARCHAR(50),
    cancel_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by VARCHAR(50) NOT NULL DEFAULT 'SYSTEM',
    deleted_at TIMESTAMPTZ,
    deleted_by VARCHAR(50),
    CONSTRAINT chk_ap_payments_method CHECK (payment_method IN ('BANK_TRANSFER', 'CASH', 'GIRO_CHEQUE', 'VIRTUAL_ACCOUNT')),
    CONSTRAINT chk_ap_payments_status CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED', 'POSTED', 'VOIDED', 'CANCELLED')),
    CONSTRAINT chk_ap_payments_amounts CHECK (
        total_allocated_amount > 0
        AND bank_fee_amount >= 0
        AND early_discount_amount >= 0
        AND withholding_tax_amount >= 0
    ),
    CONSTRAINT chk_ap_payments_vendor_transfer CHECK (
        vendor_transfer_amount = total_allocated_amount - early_discount_amount - withholding_tax_amount
        AND vendor_transfer_amount > 0
    ),
    CONSTRAINT chk_ap_payments_net_cash CHECK (
        net_cash_amount = vendor_transfer_amount + bank_fee_amount
        AND net_cash_amount > 0
    ),
    CONSTRAINT chk_ap_payments_bank_fee_coa CHECK (bank_fee_amount = 0 OR bank_fee_coa_code IS NOT NULL),
    CONSTRAINT chk_ap_payments_early_discount_coa CHECK (early_discount_amount = 0 OR early_discount_coa_code IS NOT NULL),
    CONSTRAINT chk_ap_payments_wht_coa CHECK (withholding_tax_amount = 0 OR withholding_tax_coa_code IS NOT NULL),
    CONSTRAINT chk_ap_payments_wht_type CHECK (withholding_tax_type IS NULL OR withholding_tax_type IN ('PPH_23', 'PPH_4_2', 'PPH_21', 'OTHER'))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_number ON ap_payments(payment_number) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_idempotency ON ap_payments(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payments_void_idempotency ON ap_payments(void_idempotency_key) WHERE void_idempotency_key IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_ap_payments_supplier_status ON ap_payments(supplier_id, status, payment_date);
CREATE INDEX IF NOT EXISTS idx_ap_payments_deleted_at ON ap_payments(deleted_at);
CREATE INDEX IF NOT EXISTS idx_ap_payments_journal_entry_id ON ap_payments(journal_entry_id) WHERE journal_entry_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_ap_payments_reversal_journal_entry_id ON ap_payments(reversal_journal_entry_id) WHERE reversal_journal_entry_id IS NOT NULL;

-- 6. Rincian Alokasi Faktur per Payment Voucher (1..200 baris)
CREATE TABLE IF NOT EXISTS ap_payment_allocations (
    id VARCHAR(36) PRIMARY KEY,
    ap_payment_id VARCHAR(36) NOT NULL REFERENCES ap_payments(id) ON DELETE RESTRICT,
    purchase_invoice_id VARCHAR(36) NOT NULL REFERENCES purchase_invoices(id) ON DELETE RESTRICT,
    invoice_number VARCHAR(50) NOT NULL,
    payable_coa_code VARCHAR(50) NOT NULL,
    allocated_amount NUMERIC(18,2) NOT NULL,
    settlement_id VARCHAR(36) REFERENCES purchase_invoice_settlements(id) ON DELETE RESTRICT,
    notes TEXT,
    CONSTRAINT chk_ap_payment_allocations_amount CHECK (allocated_amount > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_payment_allocations_pair ON ap_payment_allocations(ap_payment_id, purchase_invoice_id);
CREATE INDEX IF NOT EXISTS idx_ap_payment_allocations_invoice ON ap_payment_allocations(purchase_invoice_id);
CREATE INDEX IF NOT EXISTS idx_ap_payment_allocations_settlement ON ap_payment_allocations(settlement_id) WHERE settlement_id IS NOT NULL;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM journal_entries WHERE entry_type = 'SYSTEM_TREASURY') THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat jurnal bertipe SYSTEM_TREASURY di tabel journal_entries';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS ap_payment_allocations;
DROP TABLE IF EXISTS ap_payments;
DROP TABLE IF EXISTS treasury_sequences;

DROP INDEX IF EXISTS idx_pinv_settlements_date_rev;
DROP INDEX IF EXISTS idx_pinv_settlements_rev_idempotency;

ALTER TABLE purchase_invoice_settlements
    DROP COLUMN IF EXISTS reversal_idempotency_key,
    DROP COLUMN IF EXISTS reversal_reason,
    DROP COLUMN IF EXISTS reversed_by,
    DROP COLUMN IF EXISTS reversed_at,
    DROP COLUMN IF EXISTS reversal_date,
    DROP COLUMN IF EXISTS is_reversed;

UPDATE chart_of_accounts
SET is_control_account = false,
    updated_at = CURRENT_TIMESTAMP
WHERE code = '2110'
  AND is_postable = true;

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
