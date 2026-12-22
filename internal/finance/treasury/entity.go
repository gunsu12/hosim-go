package treasury

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// MaxAllocationsPerPayment membatasi jumlah maksimum faktur dalam 1 Payment Voucher (PRD D5).
	MaxAllocationsPerPayment = 200
	// MaxIdempotencyKeyLength membatasi panjang maksimum kunci idempotensi (PRD D9).
	MaxIdempotencyKeyLength = 120
)

// PaymentMethod merepresentasikan metode pencairan pembayaran hutang pemasok.
type PaymentMethod string

const (
	PaymentMethodBankTransfer   PaymentMethod = "BANK_TRANSFER"
	PaymentMethodCash           PaymentMethod = "CASH"
	PaymentMethodGiroCheque     PaymentMethod = "GIRO_CHEQUE"
	PaymentMethodVirtualAccount PaymentMethod = "VIRTUAL_ACCOUNT"
)

// IsValid memeriksa apakah metode pembayaran valid.
func (m PaymentMethod) IsValid() bool {
	switch m {
	case PaymentMethodBankTransfer, PaymentMethodCash, PaymentMethodGiroCheque, PaymentMethodVirtualAccount:
		return true
	default:
		return false
	}
}

// RequiresReference mengembalikan true untuk seluruh metode non-tunai (PRD D12).
func (m PaymentMethod) RequiresReference() bool {
	return m != PaymentMethodCash
}

// PaymentStatus merepresentasikan status siklus hidup Payment Voucher.
type PaymentStatus string

const (
	PaymentStatusDraft     PaymentStatus = "DRAFT"
	PaymentStatusSubmitted PaymentStatus = "SUBMITTED"
	PaymentStatusApproved  PaymentStatus = "APPROVED"
	PaymentStatusRejected  PaymentStatus = "REJECTED"
	PaymentStatusPosted    PaymentStatus = "POSTED"
	PaymentStatusVoided    PaymentStatus = "VOIDED"
	PaymentStatusCancelled PaymentStatus = "CANCELLED"
)

// IsValid memeriksa apakah status Payment Voucher valid.
func (s PaymentStatus) IsValid() bool {
	switch s {
	case PaymentStatusDraft,
		PaymentStatusSubmitted,
		PaymentStatusApproved,
		PaymentStatusRejected,
		PaymentStatusPosted,
		PaymentStatusVoided,
		PaymentStatusCancelled:
		return true
	default:
		return false
	}
}

// WithholdingTaxType merepresentasikan jenis potongan pajak PPh pada voucher pembayaran.
type WithholdingTaxType string

const (
	WithholdingTaxPPH23 WithholdingTaxType = "PPH_23"
	WithholdingTaxPPH42 WithholdingTaxType = "PPH_4_2"
	WithholdingTaxPPH21 WithholdingTaxType = "PPH_21"
	WithholdingTaxOther WithholdingTaxType = "OTHER"
)

// IsValid memeriksa apakah jenis potongan PPh valid.
func (t WithholdingTaxType) IsValid() bool {
	switch t {
	case WithholdingTaxPPH23, WithholdingTaxPPH42, WithholdingTaxPPH21, WithholdingTaxOther:
		return true
	default:
		return false
	}
}

// APPaymentAllocation adalah baris rincian alokasi faktur dalam satu Payment Voucher.
type APPaymentAllocation struct {
	ID                string
	APPaymentID       string
	PurchaseInvoiceID string
	InvoiceNumber     string
	PayableCOACode    string
	AllocatedAmount   decimal.Decimal
	SettlementID      *string
	Notes             *string
}

// APPayment adalah aggregate root dokumen Payment Voucher pembayaran hutang pemasok.
type APPayment struct {
	ID                     string
	PaymentNumber          string
	SupplierID             string
	PaymentDate            time.Time
	PaymentMethod          PaymentMethod
	TreasuryCOACode        string
	ReferenceNumber        *string
	TotalAllocatedAmount   decimal.Decimal
	BankFeeAmount          decimal.Decimal
	BankFeeCOACode         *string
	EarlyDiscountAmount    decimal.Decimal
	EarlyDiscountCOACode   *string
	WithholdingTaxAmount   decimal.Decimal
	WithholdingTaxCOACode  *string
	WithholdingTaxType     *WithholdingTaxType
	WithholdingTaxRef      *string
	VendorTransferAmount   decimal.Decimal
	NetCashAmount          decimal.Decimal
	Notes                  *string
	Status                 PaymentStatus
	IdempotencyKey         *string
	VoidIdempotencyKey     *string
	JournalEntryID         *string
	ReversalJournalEntryID *string
	ReversalDate           *time.Time
	SubmittedAt            *time.Time
	SubmittedBy            *string
	ApprovedAt             *time.Time
	ApprovedBy             *string
	RejectedAt             *time.Time
	RejectedBy             *string
	RejectionReason        *string
	PostedAt               *time.Time
	PostedBy               *string
	VoidedAt               *time.Time
	VoidedBy               *string
	VoidReason             *string
	CancelledAt            *time.Time
	CancelledBy            *string
	CancelReason           *string
	CreatedAt              time.Time
	CreatedBy              string
	UpdatedAt              time.Time
	UpdatedBy              string
	DeletedAt              *time.Time
	DeletedBy              *string
	Allocations            []APPaymentAllocation
}

// ValidatePrecision2 menolak nilai nominal yang memiliki lebih dari 2 angka di belakang koma (PRD D5).
func ValidatePrecision2(amount decimal.Decimal) error {
	if !amount.Equal(amount.Round(2)) {
		return ErrInvalidAmountPrecision
	}
	return nil
}

// RecalculateAndValidateAmounts menghitung ulang total_allocated_amount, vendor_transfer_amount,
// dan net_cash_amount sekaligus menegakkan seluruh invariant nominal, presisi, dan alokasi (PRD D5, D6).
func (p *APPayment) RecalculateAndValidateAmounts() error {
	if !p.PaymentMethod.IsValid() {
		return ErrInvalidPaymentMethod
	}
	if strings.TrimSpace(p.TreasuryCOACode) == "" {
		return ErrInvalidTreasuryAccount
	}
	if len(p.Allocations) == 0 {
		return ErrEmptyAllocations
	}
	if len(p.Allocations) > MaxAllocationsPerPayment {
		return ErrTooManyAllocations
	}

	if err := validateOptionalMaxLen(p.ReferenceNumber, maxReferenceLength); err != nil {
		return err
	}
	if err := validateOptionalMaxLen(p.WithholdingTaxRef, maxReferenceLength); err != nil {
		return err
	}
	if err := validateOptionalMaxLen(p.Notes, maxNotesLength); err != nil {
		return err
	}

	seen := make(map[string]struct{}, len(p.Allocations))
	totalAlloc := decimal.Zero
	for i := range p.Allocations {
		al := &p.Allocations[i]
		if err := validateOptionalMaxLen(al.Notes, maxAllocationNotesLength); err != nil {
			return err
		}
		invID := strings.TrimSpace(al.PurchaseInvoiceID)
		if invID == "" {
			return ErrInvoiceNotFound
		}
		if _, dup := seen[invID]; dup {
			return ErrDuplicateInvoiceAllocation
		}
		seen[invID] = struct{}{}
		al.PurchaseInvoiceID = invID

		if !al.AllocatedAmount.IsPositive() {
			return ErrInvalidAmount
		}
		if err := ValidatePrecision2(al.AllocatedAmount); err != nil {
			return err
		}
		totalAlloc = totalAlloc.Add(al.AllocatedAmount.Round(2))
	}

	if p.BankFeeAmount.IsNegative() || p.EarlyDiscountAmount.IsNegative() || p.WithholdingTaxAmount.IsNegative() {
		return ErrInvalidAmount
	}
	for _, amt := range []decimal.Decimal{p.BankFeeAmount, p.EarlyDiscountAmount, p.WithholdingTaxAmount} {
		if err := ValidatePrecision2(amt); err != nil {
			return err
		}
	}

	p.BankFeeAmount = p.BankFeeAmount.Round(2)
	p.EarlyDiscountAmount = p.EarlyDiscountAmount.Round(2)
	p.WithholdingTaxAmount = p.WithholdingTaxAmount.Round(2)

	if p.BankFeeAmount.IsPositive() {
		if p.BankFeeCOACode == nil || strings.TrimSpace(*p.BankFeeCOACode) == "" {
			return fmt.Errorf("%w: bank_fee_coa_code wajib diisi jika bank_fee_amount > 0", ErrInvalidAdjustmentAccount)
		}
	} else {
		p.BankFeeCOACode = nil
	}

	if p.EarlyDiscountAmount.IsPositive() {
		if p.EarlyDiscountCOACode == nil || strings.TrimSpace(*p.EarlyDiscountCOACode) == "" {
			return fmt.Errorf("%w: early_discount_coa_code wajib diisi jika early_discount_amount > 0", ErrInvalidAdjustmentAccount)
		}
	} else {
		p.EarlyDiscountCOACode = nil
	}

	if p.WithholdingTaxAmount.IsPositive() {
		if p.WithholdingTaxCOACode == nil || strings.TrimSpace(*p.WithholdingTaxCOACode) == "" {
			return fmt.Errorf("%w: withholding_tax_coa_code wajib diisi jika withholding_tax_amount > 0", ErrInvalidAdjustmentAccount)
		}
		if p.WithholdingTaxType != nil && strings.TrimSpace(string(*p.WithholdingTaxType)) != "" {
			if !p.WithholdingTaxType.IsValid() {
				return ErrInvalidWithholdingTaxType
			}
		} else {
			p.WithholdingTaxType = nil
		}
	} else {
		p.WithholdingTaxCOACode = nil
		p.WithholdingTaxType = nil
		p.WithholdingTaxRef = nil
	}

	vendorTransfer := totalAlloc.Sub(p.EarlyDiscountAmount).Sub(p.WithholdingTaxAmount).Round(2)
	if !vendorTransfer.IsPositive() {
		return ErrInvalidPaymentAdjustment
	}

	netCash := vendorTransfer.Add(p.BankFeeAmount).Round(2)
	if !netCash.IsPositive() {
		return ErrInvalidAmount
	}

	p.TotalAllocatedAmount = totalAlloc.Round(2)
	p.VendorTransferAmount = vendorTransfer
	p.NetCashAmount = netCash
	return nil
}

// CanBeApprovedBy menegakkan Segregation of Duties antara maker dan checker saat enforceMakerChecker aktif.
// Tidak ada pengecualian untuk actor "SYSTEM" ketika flag aktif (PRD D7).
func (p *APPayment) CanBeApprovedBy(actor string, enforceMakerChecker bool) error {
	if p.Status != PaymentStatusSubmitted {
		return ErrInvalidTransition
	}
	if !enforceMakerChecker {
		return nil
	}
	normActor := strings.TrimSpace(actor)
	if normActor == "" {
		return ErrPaymentMakerCheckerViolation
	}
	if strings.EqualFold(p.CreatedBy, normActor) || strings.EqualFold(p.UpdatedBy, normActor) {
		return ErrPaymentMakerCheckerViolation
	}
	if p.SubmittedBy != nil && strings.EqualFold(*p.SubmittedBy, normActor) {
		return ErrPaymentMakerCheckerViolation
	}
	return nil
}

// CanBeVoidedBy menegakkan Segregation of Duties antara Poster dan Voider saat enforceMakerChecker aktif.
// Tidak ada pengecualian untuk actor "SYSTEM" ketika flag aktif (PRD D7).
func (p *APPayment) CanBeVoidedBy(actor string, enforceMakerChecker bool) error {
	if p.Status != PaymentStatusPosted {
		return ErrInvalidTransition
	}
	if !enforceMakerChecker {
		return nil
	}
	normActor := strings.TrimSpace(actor)
	if normActor == "" {
		return ErrPaymentVoiderCannotBePoster
	}
	if p.PostedBy != nil && strings.EqualFold(*p.PostedBy, normActor) {
		return ErrPaymentVoiderCannotBePoster
	}
	return nil
}

// BuildJournalLines membentuk baris jurnal otomatis SYSTEM_TREASURY yang seimbang
// dengan agregasi Debit Hutang Usaha per payable_coa_code (PRD §2.1 & D5).
func (p *APPayment) BuildJournalLines(accountIDByCode map[string]string) ([]TreasuryJournalLine, error) {
	if err := p.RecalculateAndValidateAmounts(); err != nil {
		return nil, err
	}

	apByCOA := make(map[string]decimal.Decimal)
	for _, al := range p.Allocations {
		code := strings.TrimSpace(al.PayableCOACode)
		apByCOA[code] = apByCOA[code].Add(al.AllocatedAmount.Round(2))
	}
	apCodes := make([]string, 0, len(apByCOA))
	for code := range apByCOA {
		apCodes = append(apCodes, code)
	}
	sort.Strings(apCodes)

	lines := make([]TreasuryJournalLine, 0, len(apCodes)+4)
	totalDebit := decimal.Zero
	totalCredit := decimal.Zero

	// Debit: Hutang Usaha diagregasi per payable_coa_code
	for _, code := range apCodes {
		accID, ok := accountIDByCode[code]
		if !ok || strings.TrimSpace(accID) == "" {
			return nil, fmt.Errorf("%w: akun hutang '%s' tidak ditemukan", ErrInvalidAdjustmentAccount, code)
		}
		amt := apByCOA[code].Round(2)
		memo := fmt.Sprintf("Pelunasan hutang %s (%s)", code, p.PaymentNumber)
		lines = append(lines, TreasuryJournalLine{
			AccountID:     accID,
			EntryPosition: JournalPositionDebit,
			Amount:        amt,
			Memo:          &memo,
		})
		totalDebit = totalDebit.Add(amt)
	}

	// Debit opsional: Beban administrasi bank
	if p.BankFeeAmount.IsPositive() && p.BankFeeCOACode != nil {
		code := strings.TrimSpace(*p.BankFeeCOACode)
		accID, ok := accountIDByCode[code]
		if !ok || strings.TrimSpace(accID) == "" {
			return nil, fmt.Errorf("%w: akun biaya bank '%s' tidak ditemukan", ErrInvalidAdjustmentAccount, code)
		}
		memo := fmt.Sprintf("Biaya admin bank %s", p.PaymentNumber)
		lines = append(lines, TreasuryJournalLine{
			AccountID:     accID,
			EntryPosition: JournalPositionDebit,
			Amount:        p.BankFeeAmount,
			Memo:          &memo,
		})
		totalDebit = totalDebit.Add(p.BankFeeAmount)
	}

	// Kredit: Kas/Bank sumber dana
	treasuryCode := strings.TrimSpace(p.TreasuryCOACode)
	treasuryAccID, ok := accountIDByCode[treasuryCode]
	if !ok || strings.TrimSpace(treasuryAccID) == "" {
		return nil, fmt.Errorf("%w: akun kas/bank '%s' tidak ditemukan", ErrInvalidTreasuryAccount, treasuryCode)
	}
	cashMemo := fmt.Sprintf("Pengeluaran kas/bank %s", p.PaymentNumber)
	lines = append(lines, TreasuryJournalLine{
		AccountID:     treasuryAccID,
		EntryPosition: JournalPositionCredit,
		Amount:        p.NetCashAmount,
		Memo:          &cashMemo,
	})
	totalCredit = totalCredit.Add(p.NetCashAmount)

	// Kredit opsional: Diskon pelunasan cepat
	if p.EarlyDiscountAmount.IsPositive() && p.EarlyDiscountCOACode != nil {
		code := strings.TrimSpace(*p.EarlyDiscountCOACode)
		accID, ok := accountIDByCode[code]
		if !ok || strings.TrimSpace(accID) == "" {
			return nil, fmt.Errorf("%w: akun diskon pelunasan '%s' tidak ditemukan", ErrInvalidAdjustmentAccount, code)
		}
		memo := fmt.Sprintf("Diskon pelunasan cepat %s", p.PaymentNumber)
		lines = append(lines, TreasuryJournalLine{
			AccountID:     accID,
			EntryPosition: JournalPositionCredit,
			Amount:        p.EarlyDiscountAmount,
			Memo:          &memo,
		})
		totalCredit = totalCredit.Add(p.EarlyDiscountAmount)
	}

	// Kredit opsional: Potongan pajak PPh
	if p.WithholdingTaxAmount.IsPositive() && p.WithholdingTaxCOACode != nil {
		code := strings.TrimSpace(*p.WithholdingTaxCOACode)
		accID, ok := accountIDByCode[code]
		if !ok || strings.TrimSpace(accID) == "" {
			return nil, fmt.Errorf("%w: akun potongan PPh '%s' tidak ditemukan", ErrInvalidAdjustmentAccount, code)
		}
		memo := fmt.Sprintf("Potongan PPh %s", p.PaymentNumber)
		if p.WithholdingTaxType != nil && *p.WithholdingTaxType != "" {
			memo = fmt.Sprintf("Potongan %s %s", *p.WithholdingTaxType, p.PaymentNumber)
		}
		lines = append(lines, TreasuryJournalLine{
			AccountID:     accID,
			EntryPosition: JournalPositionCredit,
			Amount:        p.WithholdingTaxAmount,
			Memo:          &memo,
		})
		totalCredit = totalCredit.Add(p.WithholdingTaxAmount)
	}

	if !totalDebit.Equal(totalCredit) {
		return nil, fmt.Errorf("%w: debit=%s kredit=%s", ErrInvalidPaymentAdjustment, totalDebit.StringFixed(2), totalCredit.StringFixed(2))
	}

	return lines, nil
}
