package inventory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

// NextDocumentNumber menghasilkan nomor dokumen berurutan atomik per site, prefix, dan periode YYYYMM
// menggunakan tabel inventory_sequences (<PREFIX>/<SITE_CODE>/<YYYYMM>/<00001>).
func NextDocumentNumber(ctx context.Context, db *gorm.DB, prefix string, date time.Time) (string, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return "", err
	}
	conn := database.DBFromContextOr(ctx, db)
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

	cleanPrefix := strings.ToUpper(strings.TrimSpace(prefix))
	if cleanPrefix == "" {
		cleanPrefix = "INV"
	}
	if date.IsZero() {
		date = time.Now().UTC()
	}
	periodKey := date.Format("200601")

	var nextSeq int64
	err = conn.Raw(`
		INSERT INTO inventory_sequences (site_id, prefix, period_key, last_seq, updated_at)
		VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT (site_id, prefix, period_key) DO UPDATE
		SET last_seq = inventory_sequences.last_seq + 1,
		    updated_at = CURRENT_TIMESTAMP
		RETURNING last_seq
	`, siteID, cleanPrefix, periodKey).Scan(&nextSeq).Error
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s/%s/%05d", cleanPrefix, siteCode, periodKey, nextSeq), nil
}
