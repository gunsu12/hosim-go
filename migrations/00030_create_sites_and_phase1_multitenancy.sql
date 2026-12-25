-- +goose Up
-- =========================================================================
-- Multi-Site Fase 1: Pondasi Site, Isolasi User, Audit, MRN Sequence,
-- Organisasi, Pasien & Tenaga Medis (Kepatuhan UU PDP)
-- Pola: Expand -> Deterministic Backfill -> Contract / Tighten
-- =========================================================================

-- 1. Buat tabel sites
CREATE TABLE IF NOT EXISTS sites (
    id                  VARCHAR(36)  PRIMARY KEY,
    code                VARCHAR(4)   NOT NULL,
    name                VARCHAR(150) NOT NULL,
    site_type           VARCHAR(20)  NOT NULL,
    hospital_class      VARCHAR(20)  NOT NULL,
    kemenkes_code       VARCHAR(30),
    bpjs_ppk_code       VARCHAR(30),
    ihs_organization_id VARCHAR(100),
    npwp                VARCHAR(30),
    address             TEXT,
    city                VARCHAR(100),
    province            VARCHAR(100),
    phone               VARCHAR(30),
    email               VARCHAR(120),
    timezone            VARCHAR(50)  NOT NULL DEFAULT 'Asia/Jakarta',
    is_default          BOOLEAN      NOT NULL DEFAULT FALSE,
    is_active           BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at          TIMESTAMPTZ,
    created_by          VARCHAR(50)  NOT NULL DEFAULT 'SYSTEM',
    updated_by          VARCHAR(50)  NOT NULL DEFAULT 'SYSTEM',
    deleted_by          VARCHAR(50),
    CONSTRAINT chk_sites_code_format CHECK (code ~ '^[A-Z0-9]{4}$'),
    CONSTRAINT chk_sites_type CHECK (site_type IN ('RSU', 'RSIA', 'RSK', 'KLINIK')),
    CONSTRAINT chk_sites_hospital_class CHECK (hospital_class IN ('A', 'B', 'C', 'D', 'NON_KELAS'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_sites_code_active
    ON sites(code) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_sites_single_default
    ON sites(is_default) WHERE is_default = TRUE AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sites_is_active ON sites(is_active);
CREATE INDEX IF NOT EXISTS idx_sites_deleted_at ON sites(deleted_at);

-- Seed 1 Default Site (RS01) secara idempoten
INSERT INTO sites (
    id, code, name, site_type, hospital_class, timezone,
    is_default, is_active, created_by, updated_by
)
SELECT
    '01900000-0000-7000-8000-000000000001',
    'RS01',
    'Rumah Sakit Utama (Default)',
    'RSU',
    'C',
    'Asia/Jakarta',
    TRUE,
    TRUE,
    'MIGRATION',
    'MIGRATION'
WHERE NOT EXISTS (
    SELECT 1 FROM sites WHERE is_default = TRUE AND deleted_at IS NULL
);

-- 2. Tambah kolom site_id & scope_version pada users, site_id pada audit_logs, dan tabel patient_mrn_sequences
ALTER TABLE users ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS scope_version INT NOT NULL DEFAULT 1;
UPDATE users
SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1)
WHERE site_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_site_id ON users(site_id);

ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
CREATE INDEX IF NOT EXISTS idx_audit_logs_site_created ON audit_logs(site_id, created_at DESC);

CREATE TABLE IF NOT EXISTS patient_mrn_sequences (
    site_id    VARCHAR(36) PRIMARY KEY REFERENCES sites(id) ON DELETE RESTRICT,
    last_seq   BIGINT      NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO patient_mrn_sequences (site_id, last_seq, updated_at)
SELECT
    s.id,
    COALESCE(
        (SELECT MAX(CAST(p.medical_record_no AS BIGINT))
         FROM patients p
         WHERE p.medical_record_no ~ '^[0-9]{8}$'),
        0
    ),
    CURRENT_TIMESTAMP
FROM sites s
WHERE s.is_default = TRUE AND s.deleted_at IS NULL
ON CONFLICT (site_id) DO NOTHING;

-- 3. Expand + Backfill + Tighten site_id pada seluruh 9 tabel Fase 1
-- departements
ALTER TABLE departements ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE departements SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE departements ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_departements_site_id ON departements(site_id);

-- service_units
ALTER TABLE service_units ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE service_units SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE service_units ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_service_units_site_id ON service_units(site_id);

-- rooms
ALTER TABLE rooms ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE rooms SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE rooms ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_rooms_site_id ON rooms(site_id);

-- storages
ALTER TABLE storages ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE storages SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE storages ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_storages_site_id ON storages(site_id);

-- referals
ALTER TABLE referals ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE referals SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE referals ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_referals_site_id ON referals(site_id);

-- customer_types
ALTER TABLE customer_types ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE customer_types SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE customer_types ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_customer_types_site_id ON customer_types(site_id);

-- customers
ALTER TABLE customers ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE customers SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE customers ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_customers_site_id ON customers(site_id);

-- patients
ALTER TABLE patients ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE patients SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE patients ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_patients_site_id ON patients(site_id);

-- practitioners
ALTER TABLE practitioners ADD COLUMN IF NOT EXISTS site_id VARCHAR(36) REFERENCES sites(id) ON DELETE RESTRICT;
UPDATE practitioners SET site_id = (SELECT id FROM sites WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1) WHERE site_id IS NULL;
ALTER TABLE practitioners ALTER COLUMN site_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_practitioners_site_id ON practitioners(site_id);

-- 4. Ganti UNIQUE INDEX global menjadi komposit (site_id, ...)
DROP INDEX IF EXISTS idx_departements_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_departements_code ON departements(site_id, code);

DROP INDEX IF EXISTS idx_service_units_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_service_units_code ON service_units(site_id, code);

DROP INDEX IF EXISTS idx_rooms_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_rooms_code ON rooms(site_id, code);

DROP INDEX IF EXISTS idx_referals_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_referals_code ON referals(site_id, code);

DROP INDEX IF EXISTS idx_customer_types_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_customer_types_code ON customer_types(site_id, code);

DROP INDEX IF EXISTS idx_customers_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_customers_code ON customers(site_id, code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_patients_mrn;
CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_mrn ON patients(site_id, medical_record_no);

DROP INDEX IF EXISTS idx_patients_nik;
CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_nik ON patients(site_id, nik)
    WHERE nik IS NOT NULL AND nik != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_patients_ihs;
CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_ihs ON patients(site_id, ihs_patient_id)
    WHERE ihs_patient_id IS NOT NULL AND ihs_patient_id != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_practitioners_nik;
CREATE UNIQUE INDEX IF NOT EXISTS idx_practitioners_nik ON practitioners(site_id, nik)
    WHERE nik IS NOT NULL AND nik != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_practitioners_nip;
CREATE UNIQUE INDEX IF NOT EXISTS idx_practitioners_nip ON practitioners(site_id, nip)
    WHERE nip IS NOT NULL AND nip != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_practitioners_ihs;
CREATE UNIQUE INDEX IF NOT EXISTS idx_practitioners_ihs ON practitioners(site_id, ihs_practitioner_id)
    WHERE ihs_practitioner_id IS NOT NULL AND ihs_practitioner_id != '' AND deleted_at IS NULL;

-- Maksimal 1 lokasi virtual transit aktif per site_id
DROP INDEX IF EXISTS idx_storages_is_virtual_storage;
CREATE UNIQUE INDEX IF NOT EXISTS uq_storages_virtual_per_site
    ON storages(site_id) WHERE is_virtual_storage = TRUE AND deleted_at IS NULL;

-- 5. Parent UNIQUE (site_id, id) & Composite Foreign Keys (site_id, id)
ALTER TABLE departements
    DROP CONSTRAINT IF EXISTS uq_departements_site_id,
    ADD CONSTRAINT uq_departements_site_id UNIQUE (site_id, id);

ALTER TABLE storages
    DROP CONSTRAINT IF EXISTS uq_storages_site_id,
    ADD CONSTRAINT uq_storages_site_id UNIQUE (site_id, id);

ALTER TABLE service_units
    DROP CONSTRAINT IF EXISTS uq_service_units_site_id,
    ADD CONSTRAINT uq_service_units_site_id UNIQUE (site_id, id);

ALTER TABLE customer_types
    DROP CONSTRAINT IF EXISTS uq_customer_types_site_id,
    ADD CONSTRAINT uq_customer_types_site_id UNIQUE (site_id, id);

ALTER TABLE customers
    DROP CONSTRAINT IF EXISTS uq_customers_site_id,
    ADD CONSTRAINT uq_customers_site_id UNIQUE (site_id, id);

-- Composite FKs menggunakan ON DELETE RESTRICT karena site_id NOT NULL (nullable child columns lolos MATCH SIMPLE)
ALTER TABLE storages
    DROP CONSTRAINT IF EXISTS fk_storages_site_departement,
    ADD CONSTRAINT fk_storages_site_departement
        FOREIGN KEY (site_id, departement_id) REFERENCES departements(site_id, id) ON DELETE RESTRICT;

ALTER TABLE storages
    DROP CONSTRAINT IF EXISTS fk_storages_site_parent,
    ADD CONSTRAINT fk_storages_site_parent
        FOREIGN KEY (site_id, storage_parent_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE service_units
    DROP CONSTRAINT IF EXISTS fk_service_units_site_departement,
    ADD CONSTRAINT fk_service_units_site_departement
        FOREIGN KEY (site_id, departement_id) REFERENCES departements(site_id, id) ON DELETE RESTRICT;

ALTER TABLE service_units
    DROP CONSTRAINT IF EXISTS fk_service_units_site_storage,
    ADD CONSTRAINT fk_service_units_site_storage
        FOREIGN KEY (site_id, storage_id) REFERENCES storages(site_id, id) ON DELETE RESTRICT;

ALTER TABLE rooms
    DROP CONSTRAINT IF EXISTS fk_rooms_site_service_unit,
    ADD CONSTRAINT fk_rooms_site_service_unit
        FOREIGN KEY (site_id, service_unit_id) REFERENCES service_units(site_id, id) ON DELETE RESTRICT;

ALTER TABLE customers
    DROP CONSTRAINT IF EXISTS fk_customers_site_customer_type,
    ADD CONSTRAINT fk_customers_site_customer_type
        FOREIGN KEY (site_id, customer_type_id) REFERENCES customer_types(site_id, id) ON DELETE RESTRICT;

ALTER TABLE patients
    DROP CONSTRAINT IF EXISTS fk_patients_site_customer,
    ADD CONSTRAINT fk_patients_site_customer
        FOREIGN KEY (site_id, customer_id) REFERENCES customers(site_id, id) ON DELETE RESTRICT;

-- +goose Down
-- Hapus Composite Foreign Keys
ALTER TABLE patients DROP CONSTRAINT IF EXISTS fk_patients_site_customer;
ALTER TABLE customers DROP CONSTRAINT IF EXISTS fk_customers_site_customer_type;
ALTER TABLE rooms DROP CONSTRAINT IF EXISTS fk_rooms_site_service_unit;
ALTER TABLE service_units DROP CONSTRAINT IF EXISTS fk_service_units_site_storage;
ALTER TABLE service_units DROP CONSTRAINT IF EXISTS fk_service_units_site_departement;
ALTER TABLE storages DROP CONSTRAINT IF EXISTS fk_storages_site_parent;
ALTER TABLE storages DROP CONSTRAINT IF EXISTS fk_storages_site_departement;

-- Hapus Parent UNIQUE (site_id, id)
ALTER TABLE customers DROP CONSTRAINT IF EXISTS uq_customers_site_id;
ALTER TABLE customer_types DROP CONSTRAINT IF EXISTS uq_customer_types_site_id;
ALTER TABLE service_units DROP CONSTRAINT IF EXISTS uq_service_units_site_id;
ALTER TABLE storages DROP CONSTRAINT IF EXISTS uq_storages_site_id;
ALTER TABLE departements DROP CONSTRAINT IF EXISTS uq_departements_site_id;

-- Kembalikan UNIQUE INDEX global semula
DROP INDEX IF EXISTS uq_storages_virtual_per_site;
CREATE INDEX IF NOT EXISTS idx_storages_is_virtual_storage
    ON storages(is_virtual_storage)
    WHERE is_virtual_storage = TRUE AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_practitioners_ihs;
CREATE UNIQUE INDEX IF NOT EXISTS idx_practitioners_ihs ON practitioners(ihs_practitioner_id)
    WHERE ihs_practitioner_id IS NOT NULL AND ihs_practitioner_id != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_practitioners_nip;
CREATE UNIQUE INDEX IF NOT EXISTS idx_practitioners_nip ON practitioners(nip)
    WHERE nip IS NOT NULL AND nip != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_practitioners_nik;
CREATE UNIQUE INDEX IF NOT EXISTS idx_practitioners_nik ON practitioners(nik)
    WHERE nik IS NOT NULL AND nik != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_patients_ihs;
CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_ihs ON patients(ihs_patient_id)
    WHERE ihs_patient_id IS NOT NULL AND ihs_patient_id != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_patients_nik;
CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_nik ON patients(nik)
    WHERE nik IS NOT NULL AND nik != '' AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_patients_mrn;
CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_mrn ON patients(medical_record_no);

DROP INDEX IF EXISTS idx_customers_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_customers_code ON customers(code) WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_customer_types_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_customer_types_code ON customer_types(code);

DROP INDEX IF EXISTS idx_referals_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_referals_code ON referals(code);

DROP INDEX IF EXISTS idx_rooms_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_rooms_code ON rooms(code);

DROP INDEX IF EXISTS idx_service_units_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_service_units_code ON service_units(code);

DROP INDEX IF EXISTS idx_departements_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_departements_code ON departements(code);

-- Hapus kolom site_id pada 9 tabel Fase 1
DROP INDEX IF EXISTS idx_practitioners_site_id;
ALTER TABLE practitioners DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_patients_site_id;
ALTER TABLE patients DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_customers_site_id;
ALTER TABLE customers DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_customer_types_site_id;
ALTER TABLE customer_types DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_referals_site_id;
ALTER TABLE referals DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_storages_site_id;
ALTER TABLE storages DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_rooms_site_id;
ALTER TABLE rooms DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_service_units_site_id;
ALTER TABLE service_units DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_departements_site_id;
ALTER TABLE departements DROP COLUMN IF EXISTS site_id;

-- Hapus patient_mrn_sequences, audit_logs.site_id, users.site_id/scope_version
DROP TABLE IF EXISTS patient_mrn_sequences;

DROP INDEX IF EXISTS idx_audit_logs_site_created;
ALTER TABLE audit_logs DROP COLUMN IF EXISTS site_id;

DROP INDEX IF EXISTS idx_users_site_id;
ALTER TABLE users DROP COLUMN IF EXISTS scope_version;
ALTER TABLE users DROP COLUMN IF EXISTS site_id;

-- Hapus tabel sites
DROP INDEX IF EXISTS idx_sites_deleted_at;
DROP INDEX IF EXISTS idx_sites_is_active;
DROP INDEX IF EXISTS uq_sites_single_default;
DROP INDEX IF EXISTS uq_sites_code_active;
DROP TABLE IF EXISTS sites;
