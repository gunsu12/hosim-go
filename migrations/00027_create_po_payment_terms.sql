-- +goose Up
-- =========================================================================
-- Modul: Purchase Order - Jadwal Termin Pembayaran Terstruktur
-- Menambahkan tabel purchase_order_payment_terms untuk mendukung cicilan/
-- termin pembayaran bertahap (DP, saat pengiriman, setelah faktur, atau tanggal tetap).
-- =========================================================================

CREATE TABLE IF NOT EXISTS purchase_order_payment_terms (
    id VARCHAR(36) PRIMARY KEY,
    purchase_order_id VARCHAR(36) NOT NULL REFERENCES purchase_orders(id) ON DELETE RESTRICT,
    term_sequence INTEGER NOT NULL,
    term_name VARCHAR(100) NOT NULL,
    percentage NUMERIC(5,2) NOT NULL,
    amount NUMERIC(18,2) NOT NULL DEFAULT 0,
    due_trigger VARCHAR(30) NOT NULL DEFAULT 'AFTER_INVOICE',
    due_days INTEGER NOT NULL DEFAULT 0,
    due_date DATE,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_po_payment_terms_seq CHECK (term_sequence >= 1),
    CONSTRAINT chk_po_payment_terms_pct CHECK (percentage > 0 AND percentage <= 100),
    CONSTRAINT chk_po_payment_terms_amount CHECK (amount >= 0),
    CONSTRAINT chk_po_payment_terms_trigger CHECK (
        due_trigger IN ('ON_PO_ISSUE', 'ON_DELIVERY', 'AFTER_INVOICE', 'FIXED_DATE')
    ),
    CONSTRAINT chk_po_payment_terms_due_days CHECK (due_days >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_po_payment_terms_po_seq
    ON purchase_order_payment_terms(purchase_order_id, term_sequence);
CREATE INDEX IF NOT EXISTS idx_po_payment_terms_po_id
    ON purchase_order_payment_terms(purchase_order_id);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM purchase_order_payment_terms) THEN
        RAISE EXCEPTION 'Rollback dibatalkan: masih terdapat data pada tabel purchase_order_payment_terms';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE IF EXISTS purchase_order_payment_terms;
