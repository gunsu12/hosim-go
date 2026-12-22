package adapter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/finance/treasury"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/invoice"
	"hosim-go/internal/procurement/supplier"
)

// SupplierAdapter mengadaptasi supplier.Reader menjadi treasury.SupplierReader.
type SupplierAdapter struct {
	reader supplier.Reader
}

var _ treasury.SupplierReader = (*SupplierAdapter)(nil)

// NewSupplierAdapter membuat adapter pembaca informasi pemasok.
func NewSupplierAdapter(reader supplier.Reader) *SupplierAdapter {
	return &SupplierAdapter{reader: reader}
}

// GetSupplierInfo memuat data pemasok dari modul procurement.
func (a *SupplierAdapter) GetSupplierInfo(ctx context.Context, supplierID string) (*treasury.SupplierInfo, error) {
	if a.reader == nil {
		return nil, errors.New("supplier reader belum diinisialisasi")
	}
	sup, err := a.reader.GetSupplierInfo(ctx, strings.TrimSpace(supplierID))
	if err != nil {
		if errors.Is(err, supplier.ErrSupplierNotFound) {
			return nil, fmt.Errorf("%w: %s", treasury.ErrSupplierNotFound, supplierID)
		}
		return nil, err
	}
	return &treasury.SupplierInfo{
		ID:       sup.ID,
		Code:     sup.Code,
		Name:     sup.Name,
		IsActive: sup.IsActive,
	}, nil
}

// GetSuppliersByIDs memuat beberapa data pemasok sekaligus dalam satu query batch bila tersedia.
func (a *SupplierAdapter) GetSuppliersByIDs(ctx context.Context, supplierIDs []string) (map[string]*treasury.SupplierInfo, error) {
	if a.reader == nil {
		return nil, errors.New("supplier reader belum diinisialisasi")
	}
	out := make(map[string]*treasury.SupplierInfo, len(supplierIDs))
	if br, ok := a.reader.(supplier.BatchReader); ok {
		resMap, err := br.GetSuppliersByIDs(ctx, supplierIDs)
		if err != nil {
			return nil, err
		}
		for id, sup := range resMap {
			out[id] = &treasury.SupplierInfo{
				ID:       sup.ID,
				Code:     sup.Code,
				Name:     sup.Name,
				IsActive: sup.IsActive,
			}
		}
		return out, nil
	}
	for _, id := range supplierIDs {
		cleanID := strings.TrimSpace(id)
		if cleanID == "" {
			continue
		}
		if _, exists := out[cleanID]; exists {
			continue
		}
		info, err := a.GetSupplierInfo(ctx, cleanID)
		if err != nil {
			if errors.Is(err, treasury.ErrSupplierNotFound) {
				continue
			}
			return nil, err
		}
		out[cleanID] = info
	}
	return out, nil
}

// PayableInvoiceAdapter mengadaptasi procurement.PayableInvoiceReader menjadi treasury.PayableInvoiceReader.
type PayableInvoiceAdapter struct {
	reader procurement.PayableInvoiceReader
}

var _ treasury.PayableInvoiceReader = (*PayableInvoiceAdapter)(nil)

// NewPayableInvoiceAdapter membuat adapter pembaca faktur hutang & AP Aging.
func NewPayableInvoiceAdapter(reader procurement.PayableInvoiceReader) *PayableInvoiceAdapter {
	return &PayableInvoiceAdapter{reader: reader}
}

// GetPayableSummary mengambil ringkasan satu faktur hutang pembelian.
func (a *PayableInvoiceAdapter) GetPayableSummary(ctx context.Context, invoiceID string) (*treasury.PayableInvoiceInfo, error) {
	if a.reader == nil {
		return nil, errors.New("payable invoice reader belum diinisialisasi")
	}
	res, err := a.reader.GetPayableSummary(ctx, strings.TrimSpace(invoiceID))
	if err != nil {
		return nil, translateProcurementError(err)
	}
	return &treasury.PayableInvoiceInfo{
		InvoiceID:        res.InvoiceID,
		InvoiceNumber:    res.InvoiceNumber,
		SupplierID:       res.SupplierID,
		SupplierCode:     res.SupplierCode,
		SupplierName:     res.SupplierName,
		PayableCOACode:   res.PayableCOACode,
		InvoiceDate:      res.InvoiceDate,
		DueDate:          res.DueDate,
		TotalAmount:      res.TotalAmount,
		CreditNoteAmount: res.CreditNoteAmount,
		PaidAmount:       res.PaidAmount,
		RemainingAmount:  res.RemainingAmount,
		InvoiceStatus:    res.InvoiceStatus,
		PaymentStatus:    string(res.PaymentStatus),
	}, nil
}

// GetPayableSummariesByIDs mengambil ringkasan beberapa faktur hutang pembelian dalam satu batch.
func (a *PayableInvoiceAdapter) GetPayableSummariesByIDs(ctx context.Context, invoiceIDs []string) (map[string]*treasury.PayableInvoiceInfo, error) {
	if a.reader == nil {
		return nil, errors.New("payable invoice reader belum diinisialisasi")
	}
	resMap, err := a.reader.GetPayableSummariesByIDs(ctx, invoiceIDs)
	if err != nil {
		return nil, translateProcurementError(err)
	}
	out := make(map[string]*treasury.PayableInvoiceInfo, len(resMap))
	for id, res := range resMap {
		out[id] = &treasury.PayableInvoiceInfo{
			InvoiceID:        res.InvoiceID,
			InvoiceNumber:    res.InvoiceNumber,
			SupplierID:       res.SupplierID,
			SupplierCode:     res.SupplierCode,
			SupplierName:     res.SupplierName,
			PayableCOACode:   res.PayableCOACode,
			InvoiceDate:      res.InvoiceDate,
			DueDate:          res.DueDate,
			TotalAmount:      res.TotalAmount,
			CreditNoteAmount: res.CreditNoteAmount,
			PaidAmount:       res.PaidAmount,
			RemainingAmount:  res.RemainingAmount,
			InvoiceStatus:    res.InvoiceStatus,
			PaymentStatus:    string(res.PaymentStatus),
		}
	}
	return out, nil
}

// LockPayablesForReservation mengunci baris faktur pada modul procurement untuk mencegah race pending allocation.
func (a *PayableInvoiceAdapter) LockPayablesForReservation(ctx context.Context, invoiceIDs []string) error {
	if a.reader == nil {
		return errors.New("payable invoice reader belum diinisialisasi")
	}
	if err := a.reader.LockPayablesForReservation(ctx, invoiceIDs); err != nil {
		return translateProcurementError(err)
	}
	return nil
}

// ListUnpaidPayables mengambil daftar faktur POSTED belum lunas.
func (a *PayableInvoiceAdapter) ListUnpaidPayables(ctx context.Context, filter treasury.PayableListFilter) ([]treasury.PayableInvoiceInfo, int64, error) {
	if a.reader == nil {
		return nil, 0, errors.New("payable invoice reader belum diinisialisasi")
	}
	rows, total, err := a.reader.ListUnpaidPayables(ctx, procurement.PayableListFilter{
		SupplierID:  filter.SupplierID,
		DueBefore:   filter.DueBefore,
		OnlyOverdue: filter.OnlyOverdue,
		Page:        filter.Page,
		Limit:       filter.Limit,
	})
	if err != nil {
		return nil, 0, translateProcurementError(err)
	}
	out := make([]treasury.PayableInvoiceInfo, len(rows))
	for i, r := range rows {
		out[i] = treasury.PayableInvoiceInfo{
			InvoiceID:        r.InvoiceID,
			InvoiceNumber:    r.InvoiceNumber,
			SupplierID:       r.SupplierID,
			SupplierCode:     r.SupplierCode,
			SupplierName:     r.SupplierName,
			PayableCOACode:   r.PayableCOACode,
			InvoiceDate:      r.InvoiceDate,
			DueDate:          r.DueDate,
			TotalAmount:      r.TotalAmount,
			CreditNoteAmount: r.CreditNoteAmount,
			PaidAmount:       r.PaidAmount,
			RemainingAmount:  r.RemainingAmount,
			InvoiceStatus:    r.InvoiceStatus,
			PaymentStatus:    string(r.PaymentStatus),
		}
	}
	return out, total, nil
}

// GetPayableAging mengambil agregasi umur hutang per pemasok berdasarkan as_of_date.
func (a *PayableInvoiceAdapter) GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]treasury.PayableAgingRow, error) {
	if a.reader == nil {
		return nil, errors.New("payable invoice reader belum diinisialisasi")
	}
	rows, err := a.reader.GetPayableAging(ctx, asOfDate, supplierID)
	if err != nil {
		return nil, translateProcurementError(err)
	}
	out := make([]treasury.PayableAgingRow, len(rows))
	for i, r := range rows {
		out[i] = treasury.PayableAgingRow{
			SupplierID:   r.SupplierID,
			SupplierCode: r.SupplierCode,
			SupplierName: r.SupplierName,
			InvoiceCount: r.InvoiceCount,
			NotYetDue:    r.NotYetDue,
			Days1To30:    r.Days1To30,
			Days31To60:   r.Days31To60,
			Days61To90:   r.Days61To90,
			Over90Days:   r.Over90Days,
			TotalAmount:  r.TotalAmount,
		}
	}
	return out, nil
}

// GetPayableSummaryKPI mengambil KPI hutang usaha terbuka pada as_of_date.
func (a *PayableInvoiceAdapter) GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*treasury.PayableKPI, error) {
	if a.reader == nil {
		return nil, errors.New("payable invoice reader belum diinisialisasi")
	}
	kpi, err := a.reader.GetPayableSummaryKPI(ctx, asOfDate)
	if err != nil {
		return nil, translateProcurementError(err)
	}
	return &treasury.PayableKPI{
		TotalOpenPayable: kpi.TotalOpenPayable,
		DueToday:         kpi.DueToday,
		DueThisWeek:      kpi.DueThisWeek,
		TotalOverdue:     kpi.TotalOverdue,
		OpenInvoiceCount: kpi.OpenInvoiceCount,
	}, nil
}

// PayableSettlementAdapter mengadaptasi procurement.PayableSettlementPort menjadi treasury.PayableSettlementPort.
type PayableSettlementAdapter struct {
	port procurement.PayableSettlementPort
}

var _ treasury.PayableSettlementPort = (*PayableSettlementAdapter)(nil)

// NewPayableSettlementAdapter membuat adapter pelunasan dan pembalikan pelunasan faktur pembelian.
func NewPayableSettlementAdapter(port procurement.PayableSettlementPort) *PayableSettlementAdapter {
	return &PayableSettlementAdapter{port: port}
}

// RecordPaymentSettlement meneruskan perintah pelunasan faktur ke modul procurement.
func (a *PayableSettlementAdapter) RecordPaymentSettlement(ctx context.Context, cmd treasury.RecordSettlementCommand) (*treasury.SettlementResult, error) {
	if a.port == nil {
		return nil, errors.New("payable settlement port belum diinisialisasi")
	}
	res, err := a.port.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      cmd.InvoiceID,
		PaymentRefID:   cmd.PaymentRefID,
		PaymentDate:    cmd.PaymentDate,
		Amount:         cmd.Amount,
		IdempotencyKey: cmd.IdempotencyKey,
		Actor:          cmd.Actor,
	})
	if err != nil {
		return nil, translateProcurementError(err)
	}
	return &treasury.SettlementResult{
		SettlementID:    res.SettlementID,
		InvoiceID:       res.InvoiceID,
		PaidAmount:      res.PaidAmount,
		RemainingAmount: res.RemainingAmount,
		PaymentStatus:   string(res.PaymentStatus),
	}, nil
}

// ReversePaymentSettlement meneruskan perintah reversal pelunasan faktur ke modul procurement.
func (a *PayableSettlementAdapter) ReversePaymentSettlement(ctx context.Context, cmd treasury.ReverseSettlementCommand) (*treasury.SettlementResult, error) {
	if a.port == nil {
		return nil, errors.New("payable settlement port belum diinisialisasi")
	}
	res, err := a.port.ReversePaymentSettlement(ctx, procurement.ReversePayableSettlementCommand{
		InvoiceID:      cmd.InvoiceID,
		SettlementID:   cmd.SettlementID,
		ReversalDate:   cmd.ReversalDate,
		Reason:         cmd.Reason,
		IdempotencyKey: cmd.IdempotencyKey,
		Actor:          cmd.Actor,
	})
	if err != nil {
		return nil, translateProcurementError(err)
	}
	return &treasury.SettlementResult{
		SettlementID:    res.SettlementID,
		InvoiceID:       res.InvoiceID,
		PaidAmount:      res.PaidAmount,
		RemainingAmount: res.RemainingAmount,
		PaymentStatus:   string(res.PaymentStatus),
	}, nil
}

func translateProcurementError(err error) error {
	switch {
	case errors.Is(err, procurement.ErrPayableInvoiceNotFound),
		errors.Is(err, invoice.ErrInvoiceNotFound):
		return fmt.Errorf("%w: %v", treasury.ErrInvoiceNotFound, err)
	case errors.Is(err, procurement.ErrPayableInvoiceNotPayable),
		errors.Is(err, invoice.ErrInvoiceNotPayable):
		return fmt.Errorf("%w: %v", treasury.ErrInvoiceNotPayable, err)
	case errors.Is(err, procurement.ErrSettlementExceedsBalance):
		return fmt.Errorf("%w: %v", treasury.ErrSettlementExceedsBalance, err)
	case errors.Is(err, procurement.ErrDuplicateIdempotencyKey):
		return fmt.Errorf("%w: %v", treasury.ErrDuplicateIdempotencyKey, err)
	case errors.Is(err, procurement.ErrPayableSettlementAlreadyReversed),
		errors.Is(err, procurement.ErrPayableSettlementNotFound):
		return fmt.Errorf("%w: %v", treasury.ErrInvalidTransition, err)
	default:
		return err
	}
}
