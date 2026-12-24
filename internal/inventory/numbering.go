package inventory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/database"

	"gorm.io/gorm"
)

// NextDocumentNumber menghasilkan nomor dokumen berurutan atomik per prefix dan periode YYYYMM
// menggunakan tabel inventory_sequences (OPN/YYYYMM/00001, TRF/YYYYMM/00001).
func NextDocumentNumber(ctx context.Context, db *gorm.DB, prefix string, date time.Time) (string, error) {
	cleanPrefix := strings.ToUpper(strings.TrimSpace(prefix))
	if cleanPrefix == "" {
		cleanPrefix = "INV"
	}
	if date.IsZero() {
		date = time.Now().UTC()
	}
	periodKey := date.Format("200601")

	var nextSeq int64
	err := database.DBFromContextOr(ctx, db).Raw(`
		INSERT INTO inventory_sequences (prefix, period_key, last_seq, updated_at)
		VALUES (?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT (prefix, period_key) DO UPDATE
		SET last_seq = inventory_sequences.last_seq + 1,
		    updated_at = CURRENT_TIMESTAMP
		RETURNING last_seq
	`, cleanPrefix, periodKey).Scan(&nextSeq).Error
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s/%05d", cleanPrefix, periodKey, nextSeq), nil
}
