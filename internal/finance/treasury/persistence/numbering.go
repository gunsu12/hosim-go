package persistence

import (
	"context"
	"fmt"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/finance/treasury"

	"gorm.io/gorm"
)

// NumberGenerator menghasilkan nomor Payment Voucher PV/YYYYMM/00001 secara atomik via treasury_sequences.
type NumberGenerator struct {
	db *gorm.DB
}

var _ treasury.NumberGenerator = (*NumberGenerator)(nil)

// NewNumberGenerator membuat instance generator nomor dokumen treasury.
func NewNumberGenerator(db *gorm.DB) *NumberGenerator {
	return &NumberGenerator{db: db}
}

// NextPaymentNumber menghasilkan nomor urut bulanan atomik berformat PV/YYYYMM/NNNNN.
func (g *NumberGenerator) NextPaymentNumber(ctx context.Context, paymentDate time.Time) (string, error) {
	if paymentDate.IsZero() {
		paymentDate = time.Now().UTC()
	}
	periodKey := paymentDate.Format("200601")

	var nextSeq int64
	err := database.DBFromContextOr(ctx, g.db).Raw(`
		INSERT INTO treasury_sequences (prefix, period_key, last_seq, updated_at)
		VALUES ('PV', ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT (prefix, period_key) DO UPDATE
		SET last_seq = treasury_sequences.last_seq + 1,
		    updated_at = CURRENT_TIMESTAMP
		RETURNING last_seq
	`, periodKey).Scan(&nextSeq).Error
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("PV/%s/%05d", periodKey, nextSeq), nil
}
