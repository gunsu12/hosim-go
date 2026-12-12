package report

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hosim-go/internal/middleware"
	"hosim-go/pkg/enums"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type fakeJournalLine struct {
	accountID    string
	position     string
	amount       float64
	departmentID string
}

type fakeJournal struct {
	entryDate    time.Time
	fiscalPeriod string
	entryType    string
	status       string
	deleted      bool
	lines        []fakeJournalLine
}

type fakeReportRepo struct {
	accounts         []AccountMetaRow
	journals         []fakeJournal
	err              error
	overrideBalances []AccountBalanceRow
}

func (f *fakeReportRepo) GetAccountsByTypes(ctx context.Context, types []enums.AccountType) ([]AccountMetaRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	if len(types) == 0 {
		return append([]AccountMetaRow(nil), f.accounts...), nil
	}
	allowed := make(map[enums.AccountType]struct{}, len(types))
	for _, t := range types {
		allowed[t] = struct{}{}
	}
	var out []AccountMetaRow
	for _, acc := range f.accounts {
		if _, ok := allowed[acc.Type]; ok {
			out = append(out, acc)
		}
	}
	return out, nil
}

func (f *fakeReportRepo) GetAccountBalancesByTypes(ctx context.Context, types []string, asOfDate *time.Time, fiscalPeriod *string, departmentID *string) ([]AccountBalanceRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	if f.overrideBalances != nil {
		return f.filterRowsByTypes(f.overrideBalances, types), nil
	}
	return f.aggregateJournals(types, nil, asOfDate, fiscalPeriod, false, false, departmentID), nil
}

func (f *fakeReportRepo) GetPeriodBalancesByTypes(ctx context.Context, types []string, startDate, endDate *time.Time, fiscalPeriod *string, excludeClosing bool, departmentID *string) ([]AccountBalanceRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.aggregateJournals(types, startDate, endDate, fiscalPeriod, excludeClosing, false, departmentID), nil
}

func (f *fakeReportRepo) GetClosingEquityTransfers(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string) ([]AccountBalanceRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	metaMap := make(map[string]AccountMetaRow, len(f.accounts))
	for _, a := range f.accounts {
		metaMap[a.ID] = a
	}
	agg := make(map[string]*AccountBalanceRow)
	for _, j := range f.journals {
		if j.deleted || (j.status != "POSTED" && j.status != "REVERSED") || j.entryType != "CLOSING" {
			continue
		}
		if startDate != nil && j.entryDate.Before(*startDate) {
			continue
		}
		if endDate != nil && j.entryDate.After(*endDate) {
			continue
		}
		if fiscalPeriod != nil && *fiscalPeriod != "" && j.fiscalPeriod != *fiscalPeriod {
			continue
		}
		for _, l := range j.lines {
			acc := metaMap[l.accountID]
			if acc.Type != enums.AccountTypeEquity {
				continue
			}
			row, ok := agg[acc.ID]
			if !ok {
				row = &AccountBalanceRow{
					AccountID:        acc.ID,
					AccountCode:      acc.Code,
					AccountName:      acc.Name,
					AccountType:      acc.Type,
					Position:         acc.Position,
					ReportCategory:   acc.ReportCategory,
					CashFlowActivity: acc.CashFlowActivity,
				}
				agg[acc.ID] = row
			}
			amt := decimal.NewFromFloat(l.amount)
			if l.position == "DEBIT" {
				row.TotalDebit = row.TotalDebit.Add(amt)
			} else {
				row.TotalCredit = row.TotalCredit.Add(amt)
			}
		}
	}
	out := make([]AccountBalanceRow, 0, len(agg))
	for _, r := range agg {
		out = append(out, *r)
	}
	return out, nil
}

func (f *fakeReportRepo) GetCashVoucherLines(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string, departmentID *string) ([]CashVoucherLineRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}

	metaMap := make(map[string]AccountMetaRow, len(f.accounts))
	for _, a := range f.accounts {
		metaMap[a.ID] = a
	}

	var out []CashVoucherLineRow
	for idx, j := range f.journals {
		if j.deleted || (j.status != "POSTED" && j.status != "REVERSED") || j.entryType == "CLOSING" {
			continue
		}
		if startDate != nil && j.entryDate.Before(*startDate) {
			continue
		}
		if endDate != nil && j.entryDate.After(*endDate) {
			continue
		}
		if fiscalPeriod != nil && *fiscalPeriod != "" && j.fiscalPeriod != *fiscalPeriod {
			continue
		}

		hasTreasury := false
		for _, l := range j.lines {
			if metaMap[l.accountID].IsTreasuryAccount {
				hasTreasury = true
				break
			}
		}
		if !hasTreasury {
			continue
		}

		vID := fmt.Sprintf("voucher-%d", idx+1)
		for _, l := range j.lines {
			if departmentID != nil && *departmentID != "" && l.departmentID != *departmentID {
				continue
			}
			acc := metaMap[l.accountID]
			out = append(out, CashVoucherLineRow{
				JournalEntryID:    vID,
				AccountID:         acc.ID,
				AccountCode:       acc.Code,
				AccountName:       acc.Name,
				AccountType:       acc.Type,
				Position:          acc.Position,
				ReportCategory:    acc.ReportCategory,
				CashFlowActivity:  acc.CashFlowActivity,
				IsTreasuryAccount: acc.IsTreasuryAccount,
				EntryPosition:     l.position,
				Amount:            decimal.NewFromFloat(l.amount),
			})
		}
	}
	return out, nil
}

func (f *fakeReportRepo) GetTreasuryBalances(ctx context.Context, asOfDate *time.Time, exclusive bool) ([]AccountBalanceRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}

	metaMap := make(map[string]AccountMetaRow, len(f.accounts))
	for _, a := range f.accounts {
		metaMap[a.ID] = a
	}

	agg := make(map[string]*AccountBalanceRow)
	for _, j := range f.journals {
		if j.deleted || (j.status != "POSTED" && j.status != "REVERSED") {
			continue
		}
		if asOfDate != nil {
			if exclusive {
				if !j.entryDate.Before(*asOfDate) {
					continue
				}
			} else {
				if j.entryDate.After(*asOfDate) {
					continue
				}
			}
		}
		for _, l := range j.lines {
			acc := metaMap[l.accountID]
			if !acc.IsTreasuryAccount {
				continue
			}
			row, ok := agg[acc.ID]
			if !ok {
				row = &AccountBalanceRow{
					AccountID:        acc.ID,
					AccountCode:      acc.Code,
					AccountName:      acc.Name,
					AccountType:      acc.Type,
					Position:         acc.Position,
					ReportCategory:   acc.ReportCategory,
					CashFlowActivity: acc.CashFlowActivity,
				}
				agg[acc.ID] = row
			}
			amt := decimal.NewFromFloat(l.amount)
			if l.position == "DEBIT" {
				row.TotalDebit = row.TotalDebit.Add(amt)
			} else {
				row.TotalCredit = row.TotalCredit.Add(amt)
			}
		}
	}

	out := make([]AccountBalanceRow, 0, len(agg))
	for _, r := range agg {
		out = append(out, *r)
	}
	return out, nil
}

func (f *fakeReportRepo) aggregateJournals(types []string, startDate, endDate *time.Time, fiscalPeriod *string, excludeClosing bool, exclusiveEnd bool, departmentID *string) []AccountBalanceRow {
	metaMap := make(map[string]AccountMetaRow, len(f.accounts))
	for _, a := range f.accounts {
		metaMap[a.ID] = a
	}
	allowedTypes := make(map[string]struct{}, len(types))
	for _, t := range types {
		allowedTypes[t] = struct{}{}
	}

	agg := make(map[string]*AccountBalanceRow)
	for _, j := range f.journals {
		if j.deleted || (j.status != "POSTED" && j.status != "REVERSED") {
			continue
		}
		if excludeClosing && j.entryType == "CLOSING" {
			continue
		}
		if startDate != nil && j.entryDate.Before(*startDate) {
			continue
		}
		if endDate != nil {
			if exclusiveEnd {
				if !j.entryDate.Before(*endDate) {
					continue
				}
			} else {
				if j.entryDate.After(*endDate) {
					continue
				}
			}
		}
		if fiscalPeriod != nil && *fiscalPeriod != "" && j.fiscalPeriod != *fiscalPeriod {
			continue
		}

		for _, l := range j.lines {
			if departmentID != nil && *departmentID != "" && l.departmentID != *departmentID {
				continue
			}
			acc := metaMap[l.accountID]
			if len(allowedTypes) > 0 {
				if _, ok := allowedTypes[string(acc.Type)]; !ok {
					continue
				}
			}
			row, ok := agg[acc.ID]
			if !ok {
				row = &AccountBalanceRow{
					AccountID:        acc.ID,
					AccountCode:      acc.Code,
					AccountName:      acc.Name,
					AccountType:      acc.Type,
					Position:         acc.Position,
					ReportCategory:   acc.ReportCategory,
					CashFlowActivity: acc.CashFlowActivity,
				}
				agg[acc.ID] = row
			}
			amt := decimal.NewFromFloat(l.amount)
			if l.position == "DEBIT" {
				row.TotalDebit = row.TotalDebit.Add(amt)
			} else {
				row.TotalCredit = row.TotalCredit.Add(amt)
			}
		}
	}

	out := make([]AccountBalanceRow, 0, len(agg))
	for _, r := range agg {
		out = append(out, *r)
	}
	return out
}

func (f *fakeReportRepo) filterRowsByTypes(rows []AccountBalanceRow, types []string) []AccountBalanceRow {
	if len(types) == 0 {
		return rows
	}
	allowed := make(map[string]struct{}, len(types))
	for _, t := range types {
		allowed[t] = struct{}{}
	}
	var out []AccountBalanceRow
	for _, r := range rows {
		if _, ok := allowed[string(r.AccountType)]; ok {
			out = append(out, r)
		}
	}
	return out
}

func strP(s string) *string {
	return &s
}

func buildHospitalCOA() []AccountMetaRow {
	return []AccountMetaRow{
		// Level 1 Roots
		{ID: "1000", Code: "1000", Name: "ASET", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 1, IsPostable: false},
		{ID: "2000", Code: "2000", Name: "LIABILITAS", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, AccountLevel: 1, IsPostable: false},
		{ID: "3000", Code: "3000", Name: "EKUITAS", Type: enums.AccountTypeEquity, Position: enums.AccountPositionCredit, AccountLevel: 1, IsPostable: false},
		{ID: "4000", Code: "4000", Name: "PENDAPATAN OPERASIONAL", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 1, IsPostable: false},
		{ID: "5000", Code: "5000", Name: "BEBAN OPERASIONAL", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, AccountLevel: 1, IsPostable: false},

		// Level 2 Assets
		{ID: "1100", ParentID: strP("1000"), ParentCode: strP("1000"), Code: "1100", Name: "ASET LANCAR", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: false},
		{ID: "1200", ParentID: strP("1000"), ParentCode: strP("1000"), Code: "1200", Name: "ASET TETAP", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: false},

		// Level 3 Current Assets
		{ID: "1110", ParentID: strP("1100"), ParentCode: strP("1100"), Code: "1110", Name: "Kas dan Setara Kas", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 3, IsPostable: false},
		{ID: "1120", ParentID: strP("1100"), ParentCode: strP("1100"), Code: "1120", Name: "Piutang Pelayanan", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 3, IsPostable: false},
		{ID: "1130", ParentID: strP("1100"), ParentCode: strP("1100"), Code: "1130", Name: "Persediaan", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 3, IsPostable: false},

		// Level 4 Current Assets
		{ID: "1111", ParentID: strP("1110"), ParentCode: strP("1110"), Code: "1111", Name: "Kas Kasir Utama", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 4, IsPostable: true, IsTreasuryAccount: true},
		{ID: "1113", ParentID: strP("1110"), ParentCode: strP("1110"), Code: "1113", Name: "Bank Mandiri Operasional", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 4, IsPostable: true, IsTreasuryAccount: true},
		{ID: "1121", ParentID: strP("1120"), ParentCode: strP("1120"), Code: "1121", Name: "Piutang Pasien Umum", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 4, IsPostable: true},
		{ID: "1122", ParentID: strP("1120"), ParentCode: strP("1120"), Code: "1122", Name: "Piutang BPJS Kesehatan", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 4, IsPostable: true},
		{ID: "1131", ParentID: strP("1130"), ParentCode: strP("1130"), Code: "1131", Name: "Persediaan Obat Farmasi", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 4, IsPostable: true},

		// Level 3 Fixed Assets (including Contra Account 1219)
		{ID: "1210", ParentID: strP("1200"), ParentCode: strP("1200"), Code: "1210", Name: "Peralatan Medis & Lab", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, AccountLevel: 3, IsPostable: true},
		{ID: "1219", ParentID: strP("1200"), ParentCode: strP("1200"), Code: "1219", Name: "Akumulasi Penyusutan Alat Medis", Type: enums.AccountTypeAsset, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},

		// Liabilities
		{ID: "2100", ParentID: strP("2000"), ParentCode: strP("2000"), Code: "2100", Name: "LIABILITAS JANGKA PENDEK", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: false},
		{ID: "2110", ParentID: strP("2100"), ParentCode: strP("2100"), Code: "2110", Name: "Hutang Usaha Pembelian Obat PBF", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},
		{ID: "2120", ParentID: strP("2100"), ParentCode: strP("2100"), Code: "2120", Name: "Hutang Jasa Medis Dokter", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},
		{ID: "2200", ParentID: strP("2000"), ParentCode: strP("2000"), Code: "2200", Name: "LIABILITAS JANGKA PANJANG", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: false},
		{ID: "2210", ParentID: strP("2200"), ParentCode: strP("2200"), Code: "2210", Name: "Hutang Investasi Bank", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},

		// Equity
		{ID: "3100", ParentID: strP("3000"), ParentCode: strP("3000"), Code: "3100", Name: "Modal Disetor", Type: enums.AccountTypeEquity, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: true},
		{ID: "3200", ParentID: strP("3000"), ParentCode: strP("3000"), Code: "3200", Name: "Saldo Laba Ditahan", Type: enums.AccountTypeEquity, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: true},
		{ID: "3300", ParentID: strP("3000"), ParentCode: strP("3000"), Code: "3300", Name: "Prive / Distribusi Surplus", Type: enums.AccountTypeEquity, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: true},

		// Revenues
		{ID: "4100", ParentID: strP("4000"), ParentCode: strP("4000"), Code: "4100", Name: "Pendapatan Pelayanan Medis", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: false},
		{ID: "4101", ParentID: strP("4100"), ParentCode: strP("4100"), Code: "4101", Name: "Pendapatan Jasa Sarana & Kamar RS", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},
		{ID: "4102", ParentID: strP("4100"), ParentCode: strP("4100"), Code: "4102", Name: "Pendapatan Jasa Medis Dokter", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},
		{ID: "4104", ParentID: strP("4100"), ParentCode: strP("4100"), Code: "4104", Name: "Pendapatan Lab & Radiologi", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},
		{ID: "4199", ParentID: strP("4100"), ParentCode: strP("4100"), Code: "4199", Name: "Diskon / Retur Pelayanan", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionDebit, AccountLevel: 3, IsPostable: true},
		{ID: "4200", ParentID: strP("4000"), ParentCode: strP("4000"), Code: "4200", Name: "Pendapatan Farmasi & BMHP", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: false},
		{ID: "4201", ParentID: strP("4200"), ParentCode: strP("4200"), Code: "4201", Name: "Penjualan Obat Rawat Jalan", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},
		{ID: "4202", ParentID: strP("4200"), ParentCode: strP("4200"), Code: "4202", Name: "Penjualan Obat Rawat Inap", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 3, IsPostable: true},

		// Expenses
		{ID: "5100", ParentID: strP("5000"), ParentCode: strP("5000"), Code: "5100", Name: "HPP Obat & BMHP", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: true},
		{ID: "5200", ParentID: strP("5000"), ParentCode: strP("5000"), Code: "5200", Name: "Beban Jasa Dokter & Paramedis", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: true},
		{ID: "5300", ParentID: strP("5000"), ParentCode: strP("5000"), Code: "5300", Name: "Beban Gaji Karyawan", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: true},
		{ID: "5400", ParentID: strP("5000"), ParentCode: strP("5000"), Code: "5400", Name: "Beban Operasional & Pemeliharaan RS", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: true},

		// Non-Operating
		{ID: "6100", Code: "6100", Name: "Pendapatan Jasa Giro & Bunga Bank", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, AccountLevel: 2, IsPostable: true},
		{ID: "7100", Code: "7100", Name: "Beban Administrasi Bank & Pajak", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, AccountLevel: 2, IsPostable: true},
	}
}

func buildBalancedPRDScenarioJournals() []fakeJournal {
	oct01 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	oct15 := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	oct31 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)

	return []fakeJournal{
		// 1. Opening Capital + Fixed Assets + Cash + Inventory + Retained Earnings + Liabilities
		{
			entryDate:    oct01,
			fiscalPeriod: "2026-10",
			entryType:    "GENERAL",
			status:       "POSTED",
			lines: []fakeJournalLine{
				{accountID: "1113", position: "DEBIT", amount: 197000000},
				{accountID: "1121", position: "DEBIT", amount: 280000000},
				{accountID: "1122", position: "DEBIT", amount: 400000000},
				{accountID: "1131", position: "DEBIT", amount: 220000000},
				{accountID: "1210", position: "DEBIT", amount: 1500000000},
				{accountID: "1219", position: "CREDIT", amount: 300000000},
				{accountID: "2110", position: "CREDIT", amount: 210000000},
				{accountID: "2120", position: "CREDIT", amount: 87000000},
				{accountID: "3100", position: "CREDIT", amount: 1800000000},
				{accountID: "3200", position: "CREDIT", amount: 200000000},
			},
		},
		// 2. Revenues (Total 1,300M) received in cash/bank
		{
			entryDate:    oct15,
			fiscalPeriod: "2026-10",
			entryType:    "SYSTEM_BILLING",
			status:       "POSTED",
			lines: []fakeJournalLine{
				{accountID: "1111", position: "DEBIT", amount: 550000000},
				{accountID: "1113", position: "DEBIT", amount: 750000000},
				{accountID: "4101", position: "CREDIT", amount: 300000000},
				{accountID: "4102", position: "CREDIT", amount: 350000000},
				{accountID: "4104", position: "CREDIT", amount: 200000000},
				{accountID: "4201", position: "CREDIT", amount: 250000000},
				{accountID: "4202", position: "CREDIT", amount: 200000000},
			},
		},
		// 3. COGS (320M) + Operating Expenses (730M) + Non-Op Net (+3M) -> Net Cash Change leaves Kas+Bank = 450M
		//    Net Income = 1,300M - 320M - 730M + 5M - 2M = 253M
		{
			entryDate:    oct31,
			fiscalPeriod: "2026-10",
			entryType:    "GENERAL",
			status:       "POSTED",
			lines: []fakeJournalLine{
				{accountID: "5100", position: "DEBIT", amount: 320000000},
				{accountID: "5200", position: "DEBIT", amount: 400000000},
				{accountID: "5300", position: "DEBIT", amount: 250000000},
				{accountID: "5400", position: "DEBIT", amount: 80000000},
				{accountID: "7100", position: "DEBIT", amount: 2000000},
				{accountID: "1113", position: "DEBIT", amount: 5000000},
				{accountID: "6100", position: "CREDIT", amount: 5000000},
				{accountID: "1113", position: "CREDIT", amount: 1052000000},
			},
		},
		// 4. DRAFT & DELETED & REVERSED + Counter-Reversal pair (must not affect final amounts)
		{
			entryDate:    oct15,
			fiscalPeriod: "2026-10",
			entryType:    "GENERAL",
			status:       "DRAFT",
			lines: []fakeJournalLine{
				{accountID: "5300", position: "DEBIT", amount: 999999},
				{accountID: "1111", position: "CREDIT", amount: 999999},
			},
		},
		{
			entryDate:    oct15,
			fiscalPeriod: "2026-10",
			entryType:    "GENERAL",
			status:       "POSTED",
			deleted:      true,
			lines: []fakeJournalLine{
				{accountID: "5300", position: "DEBIT", amount: 888888},
				{accountID: "1111", position: "CREDIT", amount: 888888},
			},
		},
		{
			entryDate:    oct15,
			fiscalPeriod: "2026-10",
			entryType:    "GENERAL",
			status:       "REVERSED",
			lines: []fakeJournalLine{
				{accountID: "5400", position: "DEBIT", amount: 12000000},
				{accountID: "1113", position: "CREDIT", amount: 12000000},
			},
		},
		{
			entryDate:    oct15,
			fiscalPeriod: "2026-10",
			entryType:    "REVERSAL",
			status:       "POSTED",
			lines: []fakeJournalLine{
				{accountID: "1113", position: "DEBIT", amount: 12000000},
				{accountID: "5400", position: "CREDIT", amount: 12000000},
			},
		},
	}
}

func TestGetIncomeStatement_PRDScenarioAndComparison(t *testing.T) {
	ctx := context.Background()
	journals := buildBalancedPRDScenarioJournals()
	// Add September comparative period
	sep15 := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	journals = append(journals, fakeJournal{
		entryDate:    sep15,
		fiscalPeriod: "2026-09",
		entryType:    "GENERAL",
		status:       "POSTED",
		lines: []fakeJournalLine{
			{accountID: "1113", position: "DEBIT", amount: 1000000000},
			{accountID: "4101", position: "CREDIT", amount: 1000000000},
		},
	})
	journals = append(journals, fakeJournal{
		entryDate:    sep15,
		fiscalPeriod: "2026-09",
		entryType:    "GENERAL",
		status:       "POSTED",
		lines: []fakeJournalLine{
			{accountID: "5100", position: "DEBIT", amount: 250000000},
			{accountID: "5200", position: "DEBIT", amount: 550000000},
			{accountID: "1113", position: "CREDIT", amount: 800000000},
		},
	})

	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: journals,
	}
	svc := NewService(repo)

	fp := "2026-10"
	cp := "2026-09"
	res, err := svc.GetIncomeStatement(ctx, ReportFilterParams{
		FiscalPeriod:  &fp,
		ComparePeriod: &cp,
		Level:         4,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Revenues.TotalRevenue != 1300000000 {
		t.Errorf("expected TotalRevenue 1300000000, got %f", res.Revenues.TotalRevenue)
	}
	if res.COGS.TotalCOGS != 320000000 {
		t.Errorf("expected TotalCOGS 320000000, got %f", res.COGS.TotalCOGS)
	}
	if res.GrossProfit != 980000000 {
		t.Errorf("expected GrossProfit 980000000, got %f", res.GrossProfit)
	}
	if res.OperatingExpenses.TotalExpenses != 730000000 {
		t.Errorf("expected TotalExpenses 730000000, got %f", res.OperatingExpenses.TotalExpenses)
	}
	if res.OperatingIncome != 250000000 {
		t.Errorf("expected OperatingIncome 250000000, got %f", res.OperatingIncome)
	}
	if res.NonOperating.Income != 5000000 || res.NonOperating.Expense != 2000000 || res.NonOperating.Net != 3000000 {
		t.Errorf("unexpected NonOperating: %+v", res.NonOperating)
	}
	if res.NetIncome != 253000000 {
		t.Errorf("expected NetIncome 253000000, got %f", res.NetIncome)
	}

	if res.Comparison == nil {
		t.Fatalf("expected comparison to be populated")
	}
	if res.Comparison.TotalRevenue.Previous != 1000000000 {
		t.Errorf("expected prev revenue 1000000000, got %f", res.Comparison.TotalRevenue.Previous)
	}
	if res.Comparison.TotalRevenue.Variance != 300000000 || res.Comparison.TotalRevenue.VariancePct != 30 {
		t.Errorf("unexpected revenue variance: %+v", res.Comparison.TotalRevenue)
	}
	if res.Comparison.NetIncome.Previous != 200000000 {
		t.Errorf("expected prev net income 200000000, got %f", res.Comparison.NetIncome.Previous)
	}
}

func TestGetIncomeStatement_ContraRevenueAndLevelRollup(t *testing.T) {
	ctx := context.Background()
	oct10 := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)

	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: []fakeJournal{
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1111", position: "DEBIT", amount: 900000},
					{accountID: "4199", position: "DEBIT", amount: 100000}, // Contra revenue
					{accountID: "4101", position: "CREDIT", amount: 1000000},
				},
			},
		},
	}

	svc := NewService(repo)
	fp := "2026-10"

	resL3, err := svc.GetIncomeStatement(ctx, ReportFilterParams{FiscalPeriod: &fp, Level: 3})
	if err != nil {
		t.Fatalf("unexpected error L3: %v", err)
	}
	if resL3.Revenues.TotalRevenue != 900000 {
		t.Errorf("expected Net Revenue 900000 after contra discount, got %f", resL3.Revenues.TotalRevenue)
	}
	if len(resL3.Revenues.Sections) != 1 || len(resL3.Revenues.Sections[0].Accounts) != 2 {
		t.Fatalf("expected 1 section with 2 level-3 lines, got %+v", resL3.Revenues.Sections)
	}

	resL2, err := svc.GetIncomeStatement(ctx, ReportFilterParams{FiscalPeriod: &fp, Level: 2})
	if err != nil {
		t.Fatalf("unexpected error L2: %v", err)
	}
	if resL2.Revenues.TotalRevenue != 900000 {
		t.Errorf("expected L2 TotalRevenue 900000, got %f", resL2.Revenues.TotalRevenue)
	}
	if len(resL2.Revenues.Sections) != 1 || resL2.Revenues.Sections[0].Code != "4100" || len(resL2.Revenues.Sections[0].Accounts) != 1 {
		t.Fatalf("expected rolled-up L2 section 4100, got %+v", resL2.Revenues.Sections)
	}
}

func TestGetBalanceSheet_PRDScenarioContraAndLevels(t *testing.T) {
	ctx := context.Background()
	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: buildBalancedPRDScenarioJournals(),
	}
	svc := NewService(repo)
	fp := "2026-10"

	bs, err := svc.GetBalanceSheet(ctx, ReportFilterParams{FiscalPeriod: &fp, Level: 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if bs.AsOfDate != "2026-10-31" {
		t.Errorf("expected AsOfDate 2026-10-31, got %s", bs.AsOfDate)
	}
	if bs.Assets.CurrentAssets.Total != 1350000000 {
		t.Errorf("expected CurrentAssets 1350000000, got %f", bs.Assets.CurrentAssets.Total)
	}
	// Fixed assets: 1,500M - 300M contra = 1,200M
	if bs.Assets.FixedAssets.Total != 1200000000 {
		t.Errorf("expected FixedAssets 1200000000, got %f", bs.Assets.FixedAssets.Total)
	}
	if bs.Assets.TotalAssets != 2550000000 {
		t.Errorf("expected TotalAssets 2550000000, got %f", bs.Assets.TotalAssets)
	}
	if bs.Liabilities.TotalLiabilities != 297000000 {
		t.Errorf("expected TotalLiabilities 297000000, got %f", bs.Liabilities.TotalLiabilities)
	}
	if bs.Equity.CurrentEarnings != 253000000 {
		t.Errorf("expected CurrentEarnings 253000000, got %f", bs.Equity.CurrentEarnings)
	}
	if bs.Equity.TotalEquity != 2253000000 {
		t.Errorf("expected TotalEquity 2253000000, got %f", bs.Equity.TotalEquity)
	}
	if bs.TotalLiabilitiesAndEquity != 2550000000 {
		t.Errorf("expected TotalLiabilitiesAndEquity 2550000000, got %f", bs.TotalLiabilitiesAndEquity)
	}
	if !bs.IsBalanced || bs.Discrepancy != 0 {
		t.Errorf("expected balanced balance sheet, got isBalanced=%v discrepancy=%f", bs.IsBalanced, bs.Discrepancy)
	}

	// Verify contra account 1219 is negative
	var foundContra bool
	for _, acc := range bs.Assets.FixedAssets.Accounts {
		if acc.Code == "1219" {
			foundContra = true
			if acc.Amount != -300000000 || !acc.IsContra {
				t.Errorf("expected 1219 amount -300000000 & IsContra=true, got %+v", acc)
			}
		}
	}
	if !foundContra {
		t.Errorf("expected contra account 1219 in FixedAssets")
	}

	// Verify Level 2 rollup preserves totals & balance
	bsL2, err := svc.GetBalanceSheet(ctx, ReportFilterParams{FiscalPeriod: &fp, Level: 2})
	if err != nil {
		t.Fatalf("unexpected error L2: %v", err)
	}
	if bsL2.Assets.TotalAssets != bs.Assets.TotalAssets || !bsL2.IsBalanced {
		t.Errorf("expected identical total assets & balanced at level 2")
	}
	if len(bsL2.Assets.CurrentAssets.Accounts) != 1 || bsL2.Assets.CurrentAssets.Accounts[0].Code != "1100" {
		t.Errorf("expected rolled up 1100 at level 2, got %+v", bsL2.Assets.CurrentAssets.Accounts)
	}
}

func TestGetBalanceSheet_ImbalanceDetectedAndNetLoss(t *testing.T) {
	ctx := context.Background()

	// Test 1: Imbalance detection
	repoImbalanced := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		overrideBalances: []AccountBalanceRow{
			{AccountID: "1111", AccountCode: "1111", AccountName: "Kas", AccountType: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, TotalDebit: decimal.NewFromInt(500000)},
			{AccountID: "3100", AccountCode: "3100", AccountName: "Modal", AccountType: enums.AccountTypeEquity, Position: enums.AccountPositionCredit, TotalCredit: decimal.NewFromInt(450000)},
		},
	}
	svcImbalanced := NewService(repoImbalanced)
	bsImb, err := svcImbalanced.GetBalanceSheet(ctx, ReportFilterParams{Level: 4})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bsImb.IsBalanced || bsImb.Discrepancy != 50000 {
		t.Errorf("expected imbalanced discrepancy 50000, got isBalanced=%v discrepancy=%f", bsImb.IsBalanced, bsImb.Discrepancy)
	}

	// Test 2: Net loss + deactivated historical account still balances
	metas := buildHospitalCOA()
	metas = append(metas, AccountMetaRow{
		ID:           "5499",
		ParentID:     strP("5000"),
		ParentCode:   strP("5000"),
		Code:         "5499",
		Name:         "Beban Operasional Lama (Nonaktif)",
		Type:         enums.AccountTypeExpense,
		Position:     enums.AccountPositionDebit,
		AccountLevel: 2,
		IsPostable:   true,
	})
	oct05 := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	repoLoss := &fakeReportRepo{
		accounts: metas,
		journals: []fakeJournal{
			{
				entryDate:    oct05,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1111", position: "DEBIT", amount: 1000000},
					{accountID: "3100", position: "CREDIT", amount: 1000000},
				},
			},
			{
				entryDate:    oct05,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "5499", position: "DEBIT", amount: 250000},
					{accountID: "1111", position: "CREDIT", amount: 250000},
				},
			},
		},
	}
	svcLoss := NewService(repoLoss)
	bsLoss, err := svcLoss.GetBalanceSheet(ctx, ReportFilterParams{Level: 4})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bsLoss.Equity.CurrentEarnings != -250000 {
		t.Errorf("expected CurrentEarnings -250000, got %f", bsLoss.Equity.CurrentEarnings)
	}
	if !bsLoss.IsBalanced || bsLoss.Assets.TotalAssets != 750000 || bsLoss.Equity.TotalEquity != 750000 {
		t.Errorf("expected balanced sheet at 750000, got assets=%f equity=%f balanced=%v", bsLoss.Assets.TotalAssets, bsLoss.Equity.TotalEquity, bsLoss.IsBalanced)
	}
}

func TestGetCashFlow_ReconciledAcrossActivities(t *testing.T) {
	ctx := context.Background()
	sep20 := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	oct05 := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	oct10 := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	oct20 := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)

	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: []fakeJournal{
			// Opening cash in Sep: 500M from Modal 3100
			{
				entryDate:    sep20,
				fiscalPeriod: "2026-09",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1113", position: "DEBIT", amount: 500000000},
					{accountID: "3100", position: "CREDIT", amount: 500000000},
				},
			},
			// Operating inflow +300M, outflow -120M => Net Operating +180M
			{
				entryDate:    oct05,
				fiscalPeriod: "2026-10",
				entryType:    "SYSTEM_BILLING",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1111", position: "DEBIT", amount: 300000000},
					{accountID: "4101", position: "CREDIT", amount: 300000000},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "5300", position: "DEBIT", amount: 120000000},
					{accountID: "1113", position: "CREDIT", amount: 120000000},
				},
			},
			// Investing outflow: buy medical equipment 1210 for 200M => Net Investing -200M
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1210", position: "DEBIT", amount: 200000000},
					{accountID: "1113", position: "CREDIT", amount: 200000000},
				},
			},
			// Financing inflow: long-term loan 2210 for 150M => Net Financing +150M
			{
				entryDate:    oct20,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1113", position: "DEBIT", amount: 150000000},
					{accountID: "2210", position: "CREDIT", amount: 150000000},
				},
			},
			// Internal treasury transfer (Kasir 1111 -> Bank 1113): net cash change 0
			{
				entryDate:    oct20,
				fiscalPeriod: "2026-10",
				entryType:    "SYSTEM_CASHIER",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1113", position: "DEBIT", amount: 100000000},
					{accountID: "1111", position: "CREDIT", amount: 100000000},
				},
			},
		},
	}

	svc := NewService(repo)
	fp := "2026-10"
	cp := "2026-09"
	cf, err := svc.GetCashFlow(ctx, ReportFilterParams{FiscalPeriod: &fp, ComparePeriod: &cp})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cf.OpeningCashBalance != 500000000 {
		t.Errorf("expected OpeningCashBalance 500000000, got %f", cf.OpeningCashBalance)
	}
	if cf.Operating.Inflow != 300000000 || cf.Operating.Outflow != 120000000 || cf.Operating.Net != 180000000 {
		t.Errorf("unexpected Operating cash flow: %+v", cf.Operating)
	}
	if cf.Investing.Outflow != 200000000 || cf.Investing.Net != -200000000 {
		t.Errorf("unexpected Investing cash flow: %+v", cf.Investing)
	}
	if cf.Financing.Inflow != 150000000 || cf.Financing.Net != 150000000 {
		t.Errorf("unexpected Financing cash flow: %+v", cf.Financing)
	}
	if cf.NetCashChange != 130000000 {
		t.Errorf("expected NetCashChange 130000000, got %f", cf.NetCashChange)
	}
	if cf.EndingCashBalance != 630000000 || cf.ActualEndingCash != 630000000 {
		t.Errorf("expected EndingCash 630000000, got calc=%f actual=%f", cf.EndingCashBalance, cf.ActualEndingCash)
	}
	if !cf.IsReconciled || cf.Discrepancy != 0 {
		t.Errorf("expected cash flow reconciled, got isReconciled=%v discrepancy=%f", cf.IsReconciled, cf.Discrepancy)
	}
	if cf.Comparison == nil || cf.Comparison.FinancingNet.Previous != 500000000 {
		t.Errorf("expected comparison financing prev 500000000, got %+v", cf.Comparison)
	}
}

func TestGetEquityChanges_MultiPeriodAndYearEndClosing(t *testing.T) {
	ctx := context.Background()
	sep15 := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	oct10 := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	oct31 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)

	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: []fakeJournal{
			// Sep: Modal 1,000M + Sep Revenue 150M - Sep Expense 50M => Opening Equity Oct = 1,100M
			{
				entryDate:    sep15,
				fiscalPeriod: "2026-09",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1113", position: "DEBIT", amount: 1100000000},
					{accountID: "5300", position: "DEBIT", amount: 50000000},
					{accountID: "3100", position: "CREDIT", amount: 1000000000},
					{accountID: "4101", position: "CREDIT", amount: 150000000},
				},
			},
			// Oct: Capital addition 200M, Revenue 300M, Expense 120M (Net Income 180M), Prive/Contra Equity 30M
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1113", position: "DEBIT", amount: 200000000},
					{accountID: "3100", position: "CREDIT", amount: 200000000},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1113", position: "DEBIT", amount: 300000000},
					{accountID: "4101", position: "CREDIT", amount: 300000000},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "5300", position: "DEBIT", amount: 120000000},
					{accountID: "1113", position: "CREDIT", amount: 120000000},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "3300", position: "DEBIT", amount: 30000000},
					{accountID: "1113", position: "CREDIT", amount: 30000000},
				},
			},
			// Oct 31 CLOSING entry moving net earnings (100M + 180M = 280M) to Retained Earnings 3200
			{
				entryDate:    oct31,
				fiscalPeriod: "2026-10",
				entryType:    "CLOSING",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "4101", position: "DEBIT", amount: 450000000},
					{accountID: "5300", position: "CREDIT", amount: 170000000},
					{accountID: "3200", position: "CREDIT", amount: 280000000},
				},
			},
		},
	}

	svc := NewService(repo)
	fp := "2026-10"
	eq, err := svc.GetEquityChanges(ctx, ReportFilterParams{FiscalPeriod: &fp})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Opening: 1,100M | Additions: +200M | NetIncome: +180M | Drawings: -30M => Ending: 1,450M
	if eq.OpeningEquity != 1100000000 {
		t.Errorf("expected OpeningEquity 1100000000, got %f", eq.OpeningEquity)
	}
	if eq.CapitalAdditions != 200000000 {
		t.Errorf("expected CapitalAdditions 200000000, got %f", eq.CapitalAdditions)
	}
	if eq.NetIncome != 180000000 {
		t.Errorf("expected NetIncome 180000000 (excluding CLOSING), got %f", eq.NetIncome)
	}
	if eq.DrawingsOrDividends != 30000000 {
		t.Errorf("expected DrawingsOrDividends 30000000, got %f", eq.DrawingsOrDividends)
	}
	if eq.EndingEquity != 1450000000 || eq.BalanceSheetEquity != 1450000000 {
		t.Errorf("expected EndingEquity & BalanceSheetEquity 1450000000, got ending=%f bs=%f", eq.EndingEquity, eq.BalanceSheetEquity)
	}
	if !eq.IsReconciled || eq.Discrepancy != 0 {
		t.Errorf("expected reconciled equity changes, got isReconciled=%v discrepancy=%f", eq.IsReconciled, eq.Discrepancy)
	}

	// Verify Balance Sheet at 2026-10-31 also matches 1,450M and has CurrentEarnings == 0 after closing
	bs, err := svc.GetBalanceSheet(ctx, ReportFilterParams{FiscalPeriod: &fp})
	if err != nil {
		t.Fatalf("unexpected error BS: %v", err)
	}
	if !bs.IsBalanced || bs.Equity.TotalEquity != 1450000000 || bs.Equity.CurrentEarnings != 0 {
		t.Errorf("expected BS TotalEquity 1450000000 & CurrentEarnings 0 after closing, got %+v", bs.Equity)
	}

	// Verify Equity Changes Items match Balance Sheet post-closing:
	// 3200 Retained Earnings = 280M, SYS_CURRENT_EARNINGS = 0
	itemMap := make(map[string]EquityAccountChangeItem)
	for _, it := range eq.Items {
		itemMap[it.Code] = it
	}
	if itemMap["3200"].EndingBalance != 280000000 {
		t.Errorf("expected 3200 Retained Earnings ending balance 280000000 post-closing, got %+v", itemMap["3200"])
	}
	if itemMap[SystemCurrentEarningsCode].EndingBalance != 0 {
		t.Errorf("expected SYS_CURRENT_EARNINGS ending balance 0 post-closing, got %+v", itemMap[SystemCurrentEarningsCode])
	}
}

func TestService_FilterValidationErrors(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&fakeReportRepo{accounts: buildHospitalCOA()})

	badPeriod := "2026/10"
	if _, err := svc.GetIncomeStatement(ctx, ReportFilterParams{FiscalPeriod: &badPeriod}); !errors.Is(err, ErrInvalidFiscalPeriod) {
		t.Errorf("expected ErrInvalidFiscalPeriod, got %v", err)
	}

	badComp := "invalid"
	if _, err := svc.GetBalanceSheet(ctx, ReportFilterParams{ComparePeriod: &badComp}); !errors.Is(err, ErrInvalidFiscalPeriod) {
		t.Errorf("expected ErrInvalidFiscalPeriod for compare_period, got %v", err)
	}

	if _, err := svc.GetIncomeStatement(ctx, ReportFilterParams{Level: -1}); !errors.Is(err, ErrInvalidLevel) {
		t.Errorf("expected ErrInvalidLevel for -1, got %v", err)
	}
	if _, err := svc.GetIncomeStatement(ctx, ReportFilterParams{Level: 6}); !errors.Is(err, ErrInvalidLevel) {
		t.Errorf("expected ErrInvalidLevel for 6, got %v", err)
	}

	s := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	e := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	if _, err := svc.GetCashFlow(ctx, ReportFilterParams{StartDate: &s, EndDate: &e}); !errors.Is(err, ErrInvalidDateRange) {
		t.Errorf("expected ErrInvalidDateRange, got %v", err)
	}
}

func setupReportRouter(svc ReportService, role string, perms []string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	v1.Use(func(c *gin.Context) {
		c.Set(middleware.ContextUserID, "user-1")
		c.Set(middleware.ContextUsername, "akuntan")
		c.Set(middleware.ContextUserRole, role)
		c.Set(middleware.ContextUserPermissions, perms)
		c.Next()
	})
	NewHandler(svc).RegisterRoutes(v1)
	return r
}

func TestHandler_PermissionsAndEndpoints(t *testing.T) {
	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: buildBalancedPRDScenarioJournals(),
	}
	svc := NewService(repo)

	// 1. Forbidden without accounting:read
	rForbidden := setupReportRouter(svc, "STAFF", []string{"patient:read"})
	for _, path := range []string{
		"/api/v1/accounting/reports/income-statement",
		"/api/v1/accounting/reports/balance-sheet",
		"/api/v1/accounting/reports/cash-flow",
		"/api/v1/accounting/reports/equity-changes",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		rForbidden.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403 for %s without permission, got %d", path, rec.Code)
		}
	}

	// 2. Allowed with accounting:read
	rAllowed := setupReportRouter(svc, "AKUNTAN", []string{"accounting:read"})
	for _, path := range []string{
		"/api/v1/accounting/reports/income-statement?fiscal_period=2026-10&level=4",
		"/api/v1/accounting/reports/balance-sheet?fiscal_period=2026-10&level=3",
		"/api/v1/accounting/reports/cash-flow?fiscal_period=2026-10",
		"/api/v1/accounting/reports/equity-changes?fiscal_period=2026-10",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		rAllowed.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200 for %s, got %d: %s", path, rec.Code, rec.Body.String())
			continue
		}
		var body struct {
			Success bool            `json:"success"`
			Data    json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !body.Success || len(body.Data) == 0 {
			t.Errorf("unexpected response envelope for %s: %s", path, rec.Body.String())
		}
	}

	// 3. Query validation returns 400
	badPaths := []string{
		"/api/v1/accounting/reports/income-statement?start_date=bad",
		"/api/v1/accounting/reports/balance-sheet?end_date=2026-99-99",
		"/api/v1/accounting/reports/cash-flow?level=abc",
		"/api/v1/accounting/reports/equity-changes?level=9",
	}
	for _, path := range badPaths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		rAllowed.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for %s, got %d", path, rec.Code)
		}
	}
}

func TestHandler_ContextAndErrorSanitization(t *testing.T) {
	// Internal DB error must not leak internal SQL strings
	svcErr := NewService(&fakeReportRepo{err: errors.New("pq: relation chart_of_accounts_secret failed")})
	r := setupReportRouter(svcErr, "ADMIN", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/accounting/reports/balance-sheet", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if body := rec.Body.String(); body == "" || containsAny(body, "pq:", "chart_of_accounts_secret") {
		t.Errorf("internal error leaked in HTTP response: %s", body)
	}

	// DeadlineExceeded maps to 504
	svcTimeout := NewService(&fakeReportRepo{err: context.DeadlineExceeded})
	rTimeout := setupReportRouter(svcTimeout, "ADMIN", nil)
	reqT := httptest.NewRequest(http.MethodGet, "/api/v1/accounting/reports/income-statement", nil)
	recT := httptest.NewRecorder()
	rTimeout.ServeHTTP(recT, reqT)
	if recT.Code != http.StatusGatewayTimeout {
		t.Errorf("expected 504 for DeadlineExceeded, got %d", recT.Code)
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 && indexOf(s, sub) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestGetCashFlow_CompoundEntriesAndReversals(t *testing.T) {
	ctx := context.Background()
	oct10 := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)

	repo := &fakeReportRepo{
		accounts: buildHospitalCOA(),
		journals: []fakeJournal{
			// 1. Beli Alat Medis 100M (DP Bank 30M + Hutang 70M) -> Investing Outflow = 30M, Operating = 0
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1210", position: "DEBIT", amount: 100000000},
					{accountID: "1113", position: "CREDIT", amount: 30000000},
					{accountID: "2110", position: "CREDIT", amount: 70000000},
				},
			},
			// 2. Billing Pasien 1M (Kas 200k + Piutang BPJS 800k) -> Operating Inflow = 200k, Outflow = 0
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "SYSTEM_BILLING",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1111", position: "DEBIT", amount: 200000},
					{accountID: "1122", position: "DEBIT", amount: 800000},
					{accountID: "4101", position: "CREDIT", amount: 1000000},
				},
			},
			// 3. Jurnal majemuk yang di-reverse (storno) -> harus saling menolkan
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "REVERSED",
				lines: []fakeJournalLine{
					{accountID: "1210", position: "DEBIT", amount: 50000000},
					{accountID: "1113", position: "CREDIT", amount: 20000000},
					{accountID: "2110", position: "CREDIT", amount: 30000000},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "REVERSAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "1210", position: "CREDIT", amount: 50000000},
					{accountID: "1113", position: "DEBIT", amount: 20000000},
					{accountID: "2110", position: "DEBIT", amount: 30000000},
				},
			},
		},
	}

	svc := NewService(repo)
	fp := "2026-10"
	cf, err := svc.GetCashFlow(ctx, ReportFilterParams{FiscalPeriod: &fp})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cf.Investing.Outflow != 30000000 || cf.Investing.Inflow != 0 || cf.Investing.Net != -30000000 {
		t.Errorf("expected Investing Outflow 30M Net -30M, got %+v", cf.Investing)
	}
	if cf.Operating.Inflow != 200000 || cf.Operating.Outflow != 0 || cf.Operating.Net != 200000 {
		t.Errorf("expected Operating Inflow 200k Outflow 0 Net +200k, got %+v", cf.Operating)
	}
	if cf.NetCashChange != -29800000 || cf.ActualEndingCash != -29800000 || !cf.IsReconciled {
		t.Errorf("expected reconciled NetCashChange -29800000, got net=%f actual=%f reconciled=%v", cf.NetCashChange, cf.ActualEndingCash, cf.IsReconciled)
	}
}

func TestReports_ExplicitCOAClassificationAndDepartmentFilter(t *testing.T) {
	ctx := context.Background()
	oct10 := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)

	// Kode akun non-standar (berformat dash) yang hanya bisa diklasifikasikan lewat ReportCategory & CashFlowActivity eksplisit
	customCOA := []AccountMetaRow{
		{ID: "c-cash", Code: "A-01", Name: "Kas Custom", Type: enums.AccountTypeAsset, Position: enums.AccountPositionDebit, ReportCategory: enums.ReportCategoryCurrentAsset, CashFlowActivity: enums.CashFlowActivityOperating, AccountLevel: 2, IsPostable: true, IsTreasuryAccount: true},
		{ID: "c-debt", Code: "L-99", Name: "Utang Bank Jangka Panjang", Type: enums.AccountTypeLiability, Position: enums.AccountPositionCredit, ReportCategory: enums.ReportCategoryLongTermLiability, CashFlowActivity: enums.CashFlowActivityFinancing, AccountLevel: 2, IsPostable: true},
		{ID: "c-rev", Code: "R-01", Name: "Pendapatan Poli", Type: enums.AccountTypeRevenue, Position: enums.AccountPositionCredit, ReportCategory: enums.ReportCategoryOperatingRevenue, CashFlowActivity: enums.CashFlowActivityOperating, AccountLevel: 2, IsPostable: true},
		{ID: "c-cogs", Code: "E-99", Name: "HPP Obat Custom", Type: enums.AccountTypeExpense, Position: enums.AccountPositionDebit, ReportCategory: enums.ReportCategoryCOGS, CashFlowActivity: enums.CashFlowActivityOperating, AccountLevel: 2, IsPostable: true},
	}

	repo := &fakeReportRepo{
		accounts: customCOA,
		journals: []fakeJournal{
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "c-cash", position: "DEBIT", amount: 5000000, departmentID: "dept-igd"},
					{accountID: "c-debt", position: "CREDIT", amount: 5000000, departmentID: "dept-igd"},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "c-cash", position: "DEBIT", amount: 1000000, departmentID: "dept-igd"},
					{accountID: "c-rev", position: "CREDIT", amount: 1000000, departmentID: "dept-igd"},
				},
			},
			{
				entryDate:    oct10,
				fiscalPeriod: "2026-10",
				entryType:    "GENERAL",
				status:       "POSTED",
				lines: []fakeJournalLine{
					{accountID: "c-cogs", position: "DEBIT", amount: 400000, departmentID: "dept-farmasi"},
					{accountID: "c-cash", position: "CREDIT", amount: 400000, departmentID: "dept-farmasi"},
				},
			},
		},
	}

	svc := NewService(repo)
	fp := "2026-10"

	// 1. Neraca harus mengenali A-01 sebagai CurrentAsset dan L-99 sebagai LongTermLiability
	bs, err := svc.GetBalanceSheet(ctx, ReportFilterParams{FiscalPeriod: &fp})
	if err != nil {
		t.Fatalf("unexpected error BS: %v", err)
	}
	if bs.Assets.CurrentAssets.Total != 5600000 || bs.Liabilities.LongTerm.Total != 5000000 || !bs.IsBalanced {
		t.Errorf("expected explicit classification on BS (CA=5.6M, LTL=5M), got %+v / %+v", bs.Assets, bs.Liabilities)
	}

	// 2. Laba Rugi tanpa filter departemen mengenali E-99 sebagai COGS (GrossProfit = 600k)
	isAll, err := svc.GetIncomeStatement(ctx, ReportFilterParams{FiscalPeriod: &fp})
	if err != nil {
		t.Fatalf("unexpected error IS: %v", err)
	}
	if isAll.COGS.TotalCOGS != 400000 || isAll.GrossProfit != 600000 {
		t.Errorf("expected COGS 400k and GrossProfit 600k, got COGS=%f GP=%f", isAll.COGS.TotalCOGS, isAll.GrossProfit)
	}

	// 3. Laba Rugi terfilter department_id = dept-igd -> hanya pendapatan IGD (1M), COGS 0
	deptIGD := "dept-igd"
	isDept, err := svc.GetIncomeStatement(ctx, ReportFilterParams{FiscalPeriod: &fp, DepartmentID: &deptIGD})
	if err != nil {
		t.Fatalf("unexpected error IS dept: %v", err)
	}
	if isDept.Revenues.TotalRevenue != 1000000 || isDept.COGS.TotalCOGS != 0 || isDept.NetIncome != 1000000 {
		t.Errorf("expected dept-igd NetIncome 1M COGS 0, got %+v", isDept)
	}
}
