package patient

import (
	"context"
	"fmt"
	"strings"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ListParams struct {
	Page   int
	Limit  int
	Search string
}

type Repository interface {
	Create(ctx context.Context, patient *Patient) (*Patient, error)
	Update(ctx context.Context, patient *Patient) (*Patient, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*Patient, error)
	FindByNIK(ctx context.Context, nik string) (*Patient, error)
	FindByMedicalRecordNo(ctx context.Context, medicalRecordNo string) (*Patient, error)
	FindAll(ctx context.Context, params ListParams) ([]Patient, int, error)
	NextMedicalRecordNo(ctx context.Context) (string, error)
	SyncMedicalRecordSequence(ctx context.Context, manualSeq int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// Create menyimpan pasien baru dalam scope site_id aktif.
func (r *repository) Create(ctx context.Context, patient *Patient) (*Patient, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	patient.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(patient).Error; err != nil {
		return nil, err
	}
	return patient, nil
}

// Update memperbarui data pasien beserta relasi anak secara atomik dalam scope site_id aktif.
func (r *repository) Update(ctx context.Context, patient *Patient) (*Patient, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	patient.SiteID = siteID

	err = database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		// Verifikasi kepemilikan site terlebih dahulu agar update lintas site mustahil terjadi
		var exists int64
		if err := tx.Model(&Patient{}).Where("id = ? AND site_id = ?", patient.ID, siteID).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			return gorm.ErrRecordNotFound
		}

		// Simpan data pokok pasien tanpa menimpa relasi otomatis maupun site_id
		if err := tx.Omit(clause.Associations, "site_id", "created_at", "created_by").
			Where("id = ? AND site_id = ?", patient.ID, siteID).
			Save(patient).Error; err != nil {
			return err
		}

		// Jika kontak darurat diubah, hapus (soft delete) data lama lalu simpan data baru
		if patient.EmergencyContacts != nil {
			if err := tx.Where("patient_id = ?", patient.ID).Delete(&PatientEmergencyContact{}).Error; err != nil {
				return err
			}
			for i := range patient.EmergencyContacts {
				patient.EmergencyContacts[i].ID = ""
				patient.EmergencyContacts[i].PatientID = patient.ID
			}
			if len(patient.EmergencyContacts) > 0 {
				if err := tx.Create(&patient.EmergencyContacts).Error; err != nil {
					return err
				}
			}
		}

		// Jika relasi keluarga diubah, hapus (soft delete) data lama lalu simpan data baru
		if patient.Relations != nil {
			if err := tx.Where("patient_id = ?", patient.ID).Delete(&PatientRelation{}).Error; err != nil {
				return err
			}
			for i := range patient.Relations {
				patient.Relations[i].ID = ""
				patient.Relations[i].PatientID = patient.ID
			}
			if len(patient.Relations) > 0 {
				if err := tx.Create(&patient.Relations).Error; err != nil {
					return err
				}
			}
		}

		// Jika alamat diubah, hapus (soft delete) data lama lalu simpan data baru
		if patient.Addresses != nil {
			if err := tx.Where("patient_id = ?", patient.ID).Delete(&PatientAddress{}).Error; err != nil {
				return err
			}
			for i := range patient.Addresses {
				patient.Addresses[i].ID = ""
				patient.Addresses[i].PatientID = patient.ID
			}
			if len(patient.Addresses) > 0 {
				if err := tx.Create(&patient.Addresses).Error; err != nil {
					return err
				}
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}
	return patient, nil
}

// Delete melakukan soft delete pasien beserta sub-tabel anak dalam scope site_id aktif.
func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		// Update deleted_by dan soft delete pada pasien utama
		res := tx.Model(&Patient{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&Patient{}).Error; err != nil {
			return err
		}

		// Cascade soft delete ke tabel-tabel anak & catat deleted_by
		if err := tx.Model(&PatientEmergencyContact{}).Where("patient_id = ?", id).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		if err := tx.Where("patient_id = ?", id).Delete(&PatientEmergencyContact{}).Error; err != nil {
			return err
		}

		if err := tx.Model(&PatientAddress{}).Where("patient_id = ?", id).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		if err := tx.Where("patient_id = ?", id).Delete(&PatientAddress{}).Error; err != nil {
			return err
		}

		if err := tx.Model(&PatientRelation{}).Where("patient_id = ?", id).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		if err := tx.Where("patient_id = ?", id).Delete(&PatientRelation{}).Error; err != nil {
			return err
		}

		if err := tx.Model(&PatientAllergy{}).Where("patient_id = ?", id).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		if err := tx.Where("patient_id = ?", id).Delete(&PatientAllergy{}).Error; err != nil {
			return err
		}

		if err := tx.Model(&PatientDrugHistory{}).Where("patient_id = ?", id).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		if err := tx.Where("patient_id = ?", id).Delete(&PatientDrugHistory{}).Error; err != nil {
			return err
		}

		if err := tx.Model(&PatientChronicalDisease{}).Where("patient_id = ?", id).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		if err := tx.Where("patient_id = ?", id).Delete(&PatientChronicalDisease{}).Error; err != nil {
			return err
		}

		return nil
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*Patient, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var patient Patient
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Customer").
		Preload("EmergencyContacts", "is_active = ?", true).
		Preload("Relations", "is_active = ?", true).
		Preload("Allergies", "is_active = ?", true).
		Preload("Addresses", "is_active = ?", true).
		Preload("DrugHistories", "is_active = ?", true).
		Preload("ChronicalDiseases", "is_active = ?", true).
		First(&patient, "id = ? AND site_id = ?", id, siteID).Error

	if err != nil {
		return nil, err
	}
	return &patient, nil
}

func (r *repository) FindByNIK(ctx context.Context, nik string) (*Patient, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var patient Patient
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Customer").
		Preload("EmergencyContacts", "is_active = ?", true).
		Preload("Relations", "is_active = ?", true).
		Preload("Allergies", "is_active = ?", true).
		Preload("Addresses", "is_active = ?", true).
		Preload("DrugHistories", "is_active = ?", true).
		Preload("ChronicalDiseases", "is_active = ?", true).
		First(&patient, "nik = ? AND site_id = ?", nik, siteID).Error
	if err != nil {
		return nil, err
	}
	return &patient, nil
}

func (r *repository) FindByMedicalRecordNo(ctx context.Context, medicalRecordNo string) (*Patient, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var patient Patient
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Customer").
		Preload("EmergencyContacts", "is_active = ?", true).
		Preload("Relations", "is_active = ?", true).
		Preload("Allergies", "is_active = ?", true).
		Preload("Addresses", "is_active = ?", true).
		Preload("DrugHistories", "is_active = ?", true).
		Preload("ChronicalDiseases", "is_active = ?", true).
		First(&patient, "medical_record_no = ? AND site_id = ?", medicalRecordNo, siteID).Error
	if err != nil {
		return nil, err
	}
	return &patient, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]Patient, int, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var patients []Patient
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&Patient{}).Where("site_id = ?", siteID)

	if params.Search != "" {
		searchTerm := "%" + strings.TrimSpace(params.Search) + "%"
		query = query.Where(
			"(medical_record_no ILIKE ? OR full_name ILIKE ? OR nik ILIKE ? OR family_card_no ILIKE ? OR phone ILIKE ?)",
			searchTerm, searchTerm, searchTerm, searchTerm, searchTerm,
		)
	}

	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}

	offset := (params.Page - 1) * params.Limit
	err = query.
		Preload("Customer").
		Order("created_at DESC").
		Limit(params.Limit).
		Offset(offset).
		Find(&patients).Error

	if err != nil {
		return nil, 0, err
	}

	return patients, int(count), nil
}

// NextMedicalRecordNo menaikkan sequence atomik per site_id dan mengembalikan No. RM 8 digit.
func (r *repository) NextMedicalRecordNo(ctx context.Context) (string, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return "", err
	}

	var seq int64
	err = database.DBFromContextOr(ctx, r.db).Raw(`
		INSERT INTO patient_mrn_sequences (site_id, last_seq, updated_at)
		VALUES (?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT (site_id) DO UPDATE
		SET last_seq = patient_mrn_sequences.last_seq + 1,
		    updated_at = CURRENT_TIMESTAMP
		RETURNING last_seq
	`, siteID).Scan(&seq).Error
	if err != nil {
		return "", err
	}
	if seq > 99999999 {
		return "", ErrMaxMedicalRecordExceeded
	}
	return fmt.Sprintf("%08d", seq), nil
}

// SyncMedicalRecordSequence memastikan counter sequence tidak tertinggal dari MRN manual yang diimpor.
func (r *repository) SyncMedicalRecordSequence(ctx context.Context, manualSeq int64) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	if manualSeq <= 0 {
		return nil
	}
	return database.DBFromContextOr(ctx, r.db).Exec(`
		INSERT INTO patient_mrn_sequences (site_id, last_seq, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (site_id) DO UPDATE
		SET last_seq = GREATEST(patient_mrn_sequences.last_seq, EXCLUDED.last_seq),
		    updated_at = CURRENT_TIMESTAMP
	`, siteID, manualSeq).Error
}
