package journal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *repository) runTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if tx := database.GetTxFromContext(ctx); tx != nil {
		return fn(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(fn)
}

func (r *repository) SaveDraft(ctx context.Context, entry *JournalEntry) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	entry.SiteID = siteID
	return r.conn(ctx).Create(entry).Error
}

func (r *repository) UpdateDraft(ctx context.Context, entry *JournalEntry) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	entry.SiteID = siteID
	return r.runTx(ctx, func(tx *gorm.DB) error {
		// 1. Verifikasi status harus DRAFT dengan row-level lock (FOR UPDATE)
		var existing JournalEntry
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, "id = ? AND site_id = ?", entry.ID, siteID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrJournalNotFound
			}
			return err
		}
		if existing.Status != JournalStatusDraft {
			return ErrJournalNotDraft
		}

		// 2. Hapus baris lama
		if err := tx.Where("journal_entry_id = ?", entry.ID).Delete(&JournalEntryLine{}).Error; err != nil {
			return err
		}

		// 3. Simpan baris baru
		if len(entry.Lines) > 0 {
			if err := tx.Create(&entry.Lines).Error; err != nil {
				return err
			}
		}

		// 4. Update header tanpa menyentuh asosiasi
		return tx.Omit(clause.Associations).Save(entry).Error
	})
}

func (r *repository) DeleteDraft(ctx context.Context, id string, actor string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.runTx(ctx, func(tx *gorm.DB) error {
		// 1. Verifikasi status harus DRAFT dengan row-level lock (FOR UPDATE)
		var existing JournalEntry
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrJournalNotFound
			}
			return err
		}
		if existing.Status != JournalStatusDraft {
			return ErrJournalNotDraft
		}

		// 2. Bersihkan baris rincian draf secara fisik agar tidak meninggalkan orphan rows
		if err := tx.Where("journal_entry_id = ?", id).Delete(&JournalEntryLine{}).Error; err != nil {
			return err
		}

		// 3. Tandai soft-delete secara atomik pada header
		now := time.Now().UTC()
		return tx.Model(&JournalEntry{}).
			Where("id = ? AND site_id = ? AND status = ?", id, siteID, JournalStatusDraft).
			Updates(map[string]any{
				"deleted_at": gorm.DeletedAt{Time: now, Valid: true},
				"deleted_by": actor,
				"updated_at": now,
				"updated_by": actor,
			}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*JournalEntry, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var entry JournalEntry
	err = r.conn(ctx).
		Preload("Lines", func(db *gorm.DB) *gorm.DB {
			return db.Order("line_number ASC")
		}).
		First(&entry, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrJournalNotFound
		}
		return nil, err
	}
	return &entry, nil
}

func (r *repository) FindByEntryNumber(ctx context.Context, entryNumber string) (*JournalEntry, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var entry JournalEntry
	err = r.conn(ctx).
		Preload("Lines", func(db *gorm.DB) *gorm.DB {
			return db.Order("line_number ASC")
		}).
		First(&entry, "entry_number = ? AND site_id = ?", entryNumber, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrJournalNotFound
		}
		return nil, err
	}
	return &entry, nil
}

func (r *repository) FindByIdempotencyKey(ctx context.Context, key string) (*JournalEntry, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var entry JournalEntry
	err = r.conn(ctx).
		Preload("Lines", func(db *gorm.DB) *gorm.DB {
			return db.Order("line_number ASC")
		}).
		First(&entry, "idempotency_key = ? AND site_id = ?", key, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrJournalNotFound
		}
		return nil, err
	}
	return &entry, nil
}

func (r *repository) FindBySourceRef(ctx context.Context, module, sourceID string) (*JournalEntry, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var entry JournalEntry
	err = r.conn(ctx).
		Preload("Lines", func(db *gorm.DB) *gorm.DB {
			return db.Order("line_number ASC")
		}).
		First(&entry, "source_module = ? AND source_id = ? AND site_id = ?", module, sourceID, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrJournalNotFound
		}
		return nil, err
	}
	return &entry, nil
}

func (r *repository) List(ctx context.Context, params ListJournalParams) ([]*JournalEntry, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	query := r.conn(ctx).Model(&JournalEntry{}).Where("site_id = ?", siteID)

	if params.StartDate != nil {
		dateStr := params.StartDate.Format("2006-01-02")
		query = query.Where("entry_date >= ?", dateStr)
	}
	if params.EndDate != nil {
		dateStr := params.EndDate.Format("2006-01-02")
		query = query.Where("entry_date <= ?", dateStr)
	}
	if params.FiscalPeriod != nil && *params.FiscalPeriod != "" {
		query = query.Where("fiscal_period = ?", *params.FiscalPeriod)
	}
	if params.Status != nil && *params.Status != "" {
		query = query.Where("status = ?", *params.Status)
	}
	if params.EntryType != nil && *params.EntryType != "" {
		query = query.Where("entry_type = ?", *params.EntryType)
	}
	if params.Search != "" {
		s := "%" + strings.ToLower(params.Search) + "%"
		query = query.Where("LOWER(entry_number) LIKE ? OR LOWER(description) LIKE ? OR LOWER(reference_number) LIKE ?", s, s, s)
	}

	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := params.Page
	if page <= 0 {
		page = 1
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 10
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	var entries []*JournalEntry
	err = query.
		Preload("Lines", func(db *gorm.DB) *gorm.DB {
			return db.Order("line_number ASC")
		}).
		Order("entry_date DESC, entry_number DESC").
		Offset(offset).
		Limit(limit).
		Find(&entries).Error
	if err != nil {
		return nil, 0, err
	}

	return entries, total, nil
}

func verifyVoucherBalanceInTx(tx *gorm.DB, journalEntryID string) error {
	var discrepancy decimal.Decimal
	err := tx.Raw(`
		SELECT COALESCE(ROUND(SUM(CASE WHEN entry_position = 'DEBIT' THEN amount ELSE -amount END), 4), 0)
		FROM journal_entry_lines
		WHERE journal_entry_id = ?
	`, journalEntryID).Scan(&discrepancy).Error
	if err != nil {
		return err
	}
	if !discrepancy.IsZero() {
		return fmt.Errorf("%w: selisih voucher = %s", ErrTrialBalanceCorrupted, discrepancy.StringFixed(4))
	}
	return nil
}

func (r *repository) PostEntry(ctx context.Context, entry *JournalEntry) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.runTx(ctx, func(tx *gorm.DB) error {
		// 1. Kunci baris periode fiskal dengan FOR SHARE untuk mencegah TOCTOU race saat penutupan periode
		var periodStatus string
		if err := tx.Table("fiscal_periods").
			Clauses(clause.Locking{Strength: "SHARE"}).
			Select("status").
			Where("id = ? AND site_id = ?", entry.FiscalPeriodID, siteID).
			Scan(&periodStatus).Error; err != nil {
			return err
		}
		if periodStatus != "OPEN" {
			return fmt.Errorf("transaksi dibatalkan: periode fiskal %s tidak berstatus OPEN (status saat ini: %s)", entry.FiscalPeriod, periodStatus)
		}

		// 2. Simpan perubahan status menjadi POSTED secara atomik bersyarat
		res := tx.Model(&JournalEntry{}).
			Where("id = ? AND site_id = ? AND status = ?", entry.ID, siteID, JournalStatusDraft).
			Updates(map[string]any{
				"status":     JournalStatusPosted,
				"posted_at":  entry.PostedAt,
				"posted_by":  entry.PostedBy,
				"updated_at": entry.UpdatedAt,
				"updated_by": entry.UpdatedBy,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrJournalNotDraft
		}

		// 3. Verifikasi keseimbangan debit-kredit O(1) per-voucher di database
		return verifyVoucherBalanceInTx(tx, entry.ID)
	})
}

func (r *repository) CreatePostedEntry(ctx context.Context, entry *JournalEntry) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	entry.SiteID = siteID
	return r.runTx(ctx, func(tx *gorm.DB) error {
		// 1. Kunci baris periode fiskal dengan FOR SHARE di dalam transaksi ini
		var periodStatus string
		if err := tx.Table("fiscal_periods").
			Clauses(clause.Locking{Strength: "SHARE"}).
			Select("status").
			Where("id = ? AND site_id = ?", entry.FiscalPeriodID, siteID).
			Scan(&periodStatus).Error; err != nil {
			return err
		}
		if periodStatus != "OPEN" {
			return fmt.Errorf("transaksi dibatalkan: periode fiskal %s tidak berstatus OPEN (status saat ini: %s)", entry.FiscalPeriod, periodStatus)
		}

		// 2. Simpan voucher beserta baris rinciannya
		if err := tx.Create(entry).Error; err != nil {
			return err
		}

		// 3. Verifikasi keseimbangan debit-kredit O(1) per-voucher di database
		return verifyVoucherBalanceInTx(tx, entry.ID)
	})
}

func (r *repository) ReverseEntry(ctx context.Context, original *JournalEntry, reversal *JournalEntry) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	reversal.SiteID = siteID
	return r.runTx(ctx, func(tx *gorm.DB) error {
		// 1. Kunci baris periode reversal dengan FOR SHARE di dalam transaksi ini
		var periodStatus string
		if err := tx.Table("fiscal_periods").
			Clauses(clause.Locking{Strength: "SHARE"}).
			Select("status").
			Where("id = ? AND site_id = ?", reversal.FiscalPeriodID, siteID).
			Scan(&periodStatus).Error; err != nil {
			return err
		}
		if periodStatus != "OPEN" {
			return fmt.Errorf("transaksi dibatalkan: periode fiskal %s tidak berstatus OPEN (status saat ini: %s)", reversal.FiscalPeriod, periodStatus)
		}

		// 2. Update status dan audit metadata jurnal asal menjadi REVERSED secara atomik bersyarat
		res := tx.Model(&JournalEntry{}).
			Where("id = ? AND site_id = ? AND status = ?", original.ID, siteID, JournalStatusPosted).
			Updates(map[string]any{
				"status":          JournalStatusReversed,
				"reversed_at":     original.ReversedAt,
				"reversed_by":     original.ReversedBy,
				"reversal_reason": original.ReversalReason,
				"updated_at":      original.UpdatedAt,
				"updated_by":      original.UpdatedBy,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrCannotReverseUnpostedJournal
		}

		// 3. Simpan voucher reversal beserta baris rinciannya
		if err := tx.Create(reversal).Error; err != nil {
			return err
		}

		// 4. Verifikasi keseimbangan debit-kredit O(1) per-voucher di database
		return verifyVoucherBalanceInTx(tx, reversal.ID)
	})
}

func entryNumberPrefix(entryType JournalType) string {
	switch entryType {
	case JournalTypeOpening:
		return "OPN"
	case JournalTypeGeneral:
		return "JV"
	case JournalTypeAdjustment:
		return "ADJ"
	case JournalTypeClosing:
		return "CLS"
	case JournalTypeReversal:
		return "REV"
	case JournalTypeSystemBilling:
		return "BIL"
	case JournalTypeSystemCashier:
		return "CSH"
	case JournalTypeSystemInventory:
		return "INV"
	case JournalTypeSystemProcurement:
		return "PRC"
	case JournalTypeSystemTreasury:
		return "TRS"
	default:
		return "JV"
	}
}

func (r *repository) GenerateNextEntryNumber(ctx context.Context, entryType JournalType, periodKey string) (string, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return "", err
	}
	prefix := entryNumberPrefix(entryType)

	cleanPeriod := strings.ReplaceAll(periodKey, "-", "")

	var nextSeq int64
	err = r.conn(ctx).Raw(`
		INSERT INTO journal_sequences (site_id, prefix, period_key, last_seq, updated_at)
		VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT (site_id, prefix, period_key) DO UPDATE
		SET last_seq = journal_sequences.last_seq + 1,
		    updated_at = CURRENT_TIMESTAMP
		RETURNING last_seq
	`, siteID, prefix, cleanPeriod).Scan(&nextSeq).Error
	if err != nil {
		return "", err
	}

	siteCode := strings.ToUpper(strings.TrimSpace(sitecontext.SiteCodeFromContext(ctx)))
	if siteCode == "" {
		if err := r.conn(ctx).Table("sites").Select("code").Where("id = ? AND deleted_at IS NULL", siteID).Scan(&siteCode).Error; err != nil {
			return "", err
		}
		siteCode = strings.ToUpper(strings.TrimSpace(siteCode))
	}
	if siteCode == "" {
		return "", sitecontext.ErrSiteContextMissing
	}
	return fmt.Sprintf("%s/%s/%s/%05d", prefix, siteCode, cleanPeriod, nextSeq), nil
}

func (r *repository) CheckTrialBalanceDiscrepancy(ctx context.Context) (decimal.Decimal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return decimal.Zero, err
	}
	var discrepancy decimal.Decimal
	err = r.conn(ctx).Raw(`
		SELECT COALESCE(ROUND(SUM(CASE WHEN jel.entry_position = 'DEBIT' THEN jel.amount ELSE -jel.amount END), 4), 0)
		FROM journal_entry_lines jel
		JOIN journal_entries je ON je.id = jel.journal_entry_id
		WHERE je.site_id = ? AND je.status IN ('POSTED', 'REVERSED') AND je.deleted_at IS NULL
	`, siteID).Scan(&discrepancy).Error
	if err != nil {
		return decimal.Zero, err
	}
	return discrepancy, nil
}
