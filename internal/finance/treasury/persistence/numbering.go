package persistence

import (
	"context"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/finance/treasury"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

// NumberGenerator menghasilkan nomor Payment Voucher PV/<SITE_CODE>/YYYYMM/00001 secara atomik via treasury_sequences.
type NumberGenerator struct {
	db *gorm.DB
}

var _ treasury.NumberGenerator = (*NumberGenerator)(nil)

// NewNumberGenerator membuat instance generator nomor dokumen treasury.
func NewNumberGenerator(db *gorm.DB) *NumberGenerator {
	return &NumberGenerator{db: db}
}

// NextPaymentNumber menghasilkan nomor urut bulanan atomik berformat PV/<SITE_CODE>/YYYYMM/NNNNN.
func (g *NumberGenerator) NextPaymentNumber(ctx context.Context, paymentDate time.Time) (string, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return "", err
	}
	conn := database.DBFromContextOr(ctx, g.db)
	siteCode := strings.ToUpper(strings.TrimSpace(sitecontext.SiteCodeFromContext(ctx)))
	if siteCode == "" {
		if err := conn.Table("sites").Select("code").Where("id = ? AND deleted_at IS NULL", siteID).Scan(&siteCode).Error; err != nil {
			return "", err
		}
		siteCode = strings.ToUpper(strings.TrimSpace(siteCode))
	}
	if siteCode == "" {
		return "", sitecontext.ErrSiteContextMissing
	}

	if paymentDate.IsZero() {
		paymentDate = time.Now().UTC()
	}
	periodKey := paymentDate.Format("200601")

	var nextSeq int64
	err = conn.Raw(`
		INSERT INTO treasury_sequences (site_id, prefix, period_key, last_seq, updated_at)
		VALUES (?, 'PV', ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT (site_id, prefix, period_key) DO UPDATE
		SET last_seq = treasury_sequences.last_seq + 1,
		    updated_at = CURRENT_TIMESTAMP
		RETURNING last_seq
	`, siteID, periodKey).Scan(&nextSeq).Error
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("PV/%s/%s/%05d", siteCode, periodKey, nextSeq), nil
}
