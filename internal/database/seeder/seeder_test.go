package seeder

import (
	"testing"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/catalog/item"
	"hosim-go/pkg/enums"
)

func TestCatalogDefaultCOACodesExistAndPostableInDefaultCOA(t *testing.T) {
	coaByCode := make(map[string]account.SeedCOAItem, len(account.DefaultHospitalCOA))
	for _, acc := range account.DefaultHospitalCOA {
		coaByCode[acc.Code] = acc
	}

	assertCOA := func(owner, field string, code *string, wantType enums.AccountType) {
		t.Helper()
		if code == nil {
			return
		}
		acc, ok := coaByCode[*code]
		if !ok {
			t.Errorf("%s.%s references missing COA code %q", owner, field, *code)
			return
		}
		if !acc.IsPostable {
			t.Errorf("%s.%s references non-postable COA code %q", owner, field, *code)
		}
		if acc.Type != wantType {
			t.Errorf("%s.%s COA %q has type %s, want %s", owner, field, *code, acc.Type, wantType)
		}
	}

	for _, cat := range item.DefaultItemCategories {
		assertCOA(cat.Code, "IncomeCOACode", cat.IncomeCOACode, enums.AccountTypeRevenue)
		assertCOA(cat.Code, "DiscountCOACode", cat.DiscountCOACode, enums.AccountTypeRevenue)
		assertCOA(cat.Code, "SalesTaxCOACode", cat.SalesTaxCOACode, enums.AccountTypeLiability)
	}

	for _, pl := range item.DefaultItemProductLines {
		assertCOA(pl.Code, "InventoryCOACode", pl.InventoryCOACode, enums.AccountTypeAsset)
		assertCOA(pl.Code, "CogsCOACode", pl.CogsCOACode, enums.AccountTypeExpense)
		assertCOA(pl.Code, "PurchaseDiscountCOACode", pl.PurchaseDiscountCOACode, enums.AccountTypeExpense)
		assertCOA(pl.Code, "PurchaseTaxCOACode", pl.PurchaseTaxCOACode, enums.AccountTypeAsset)
		assertCOA(pl.Code, "AssetCOACode", pl.AssetCOACode, enums.AccountTypeAsset)
		assertCOA(pl.Code, "AssetAccumulationCOACode", pl.AssetAccumulationCOACode, enums.AccountTypeAsset)
		assertCOA(pl.Code, "AssetDepreciationExpenseCOACode", pl.AssetDepreciationExpenseCOACode, enums.AccountTypeExpense)
	}
}
