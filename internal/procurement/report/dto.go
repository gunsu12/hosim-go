package report

import "github.com/shopspring/decimal"

// SummaryFilter adalah filter query untuk laporan ringkasan pengadaan.
type SummaryFilter struct {
	FromDate   string
	ToDate     string
	SupplierID string
}

// SummaryKPI merangkum indikator utama siklus P2P pada rentang tanggal terpilih.
type SummaryKPI struct {
	POIssuedCount          int64           `json:"po_issued_count"`
	POIssuedTotal          decimal.Decimal `json:"po_issued_total"`
	GRNPostedCount         int64           `json:"grn_posted_count"`
	GRNPostedTotal         decimal.Decimal `json:"grn_posted_total"`
	DirectCashTotal        decimal.Decimal `json:"direct_cash_total"`
	DonationTotal          decimal.Decimal `json:"donation_total"`
	ReturnPostedCount      int64           `json:"return_posted_count"`
	ReturnPostedTotal      decimal.Decimal `json:"return_posted_total"`
	ReturnRefundedTotal    decimal.Decimal `json:"return_refunded_total"`
	InvoicePostedCount     int64           `json:"invoice_posted_count"`
	InvoicePostedTotal     decimal.Decimal `json:"invoice_posted_total"`
	CreditNoteAppliedTotal decimal.Decimal `json:"credit_note_applied_total"`
	OpenPayableTotal       decimal.Decimal `json:"open_payable_total"`
}

// SupplierSummaryRow merangkum nilai pengadaan per pemasok/PBF.
type SupplierSummaryRow struct {
	SupplierID         string          `json:"supplier_id"`
	SupplierCode       string          `json:"supplier_code"`
	SupplierName       string          `json:"supplier_name"`
	POCount            int64           `json:"po_count"`
	POTotal            decimal.Decimal `json:"po_total"`
	GRNCount           int64           `json:"grn_count"`
	GRNTotal           decimal.Decimal `json:"grn_total"`
	ReturnTotal        decimal.Decimal `json:"return_total"`
	InvoiceTotal       decimal.Decimal `json:"invoice_total"`
	CreditNoteApplied  decimal.Decimal `json:"credit_note_applied"`
	OpenPayableTotal   decimal.Decimal `json:"open_payable_total"`
}

// ItemSummaryRow merangkum volume, nilai beli, serta histori min/max/harga terakhir item dari GRN POSTED.
type ItemSummaryRow struct {
	ItemID        string          `json:"item_id"`
	ItemCode      string          `json:"item_code"`
	ItemName      string          `json:"item_name"`
	TotalBaseQty  decimal.Decimal `json:"total_base_qty"`
	TotalAmount   decimal.Decimal `json:"total_amount"`
	MinUnitPrice  decimal.Decimal `json:"min_unit_price"`
	MaxUnitPrice  decimal.Decimal `json:"max_unit_price"`
	LastUnitPrice decimal.Decimal `json:"last_unit_price"`
	GRNCount      int64           `json:"grn_count"`
}

// ReturnResolutionRow merangkum total retur pembelian berdasarkan opsi penyelesaiannya.
type ReturnResolutionRow struct {
	ResolutionType  string          `json:"resolution_type"`
	DocumentCount   int64           `json:"document_count"`
	TotalAmount     decimal.Decimal `json:"total_amount"`
	SettledAmount   decimal.Decimal `json:"settled_amount"`
	RemainingAmount decimal.Decimal `json:"remaining_amount"`
}

// ProcurementSummaryResponse adalah kontrak response lengkap endpoint laporan ringkasan pengadaan.
type ProcurementSummaryResponse struct {
	FromDate            string                `json:"from_date"`
	ToDate              string                `json:"to_date"`
	SupplierID          string                `json:"supplier_id,omitempty"`
	KPI                 SummaryKPI            `json:"kpi"`
	BySupplier          []SupplierSummaryRow  `json:"by_supplier"`
	ByItem              []ItemSummaryRow      `json:"by_item"`
	ReturnsByResolution []ReturnResolutionRow `json:"returns_by_resolution"`
}
