-- +goose Up
-- =========================================================================
-- Tambah flag eksplisit is_virtual_storage pada tabel storages
-- untuk memvalidasi dan melindungi lokasi virtual agar tidak dapat dihapus
-- maupun diubah menjadi tipe non-virtual.
-- =========================================================================

ALTER TABLE storages
    ADD COLUMN IF NOT EXISTS is_virtual_storage BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE storages
SET is_virtual_storage = TRUE
WHERE type = 'virtual' AND is_virtual_storage = FALSE;

ALTER TABLE storages
    DROP CONSTRAINT IF EXISTS chk_storages_virtual_flag,
    ADD CONSTRAINT chk_storages_virtual_flag CHECK (
        (type = 'virtual' AND is_virtual_storage = TRUE)
        OR (type <> 'virtual' AND is_virtual_storage = FALSE)
    );

CREATE INDEX IF NOT EXISTS idx_storages_is_virtual_storage
    ON storages(is_virtual_storage)
    WHERE is_virtual_storage = TRUE AND deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_storages_is_virtual_storage;
ALTER TABLE storages DROP CONSTRAINT IF EXISTS chk_storages_virtual_flag;
ALTER TABLE storages DROP COLUMN IF EXISTS is_virtual_storage;
