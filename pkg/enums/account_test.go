package enums

import "testing"

func TestAccountType_IsValid(t *testing.T) {
	validTypes := []AccountType{
		AccountTypeAsset,
		AccountTypeLiability,
		AccountTypeEquity,
		AccountTypeRevenue,
		AccountTypeExpense,
	}

	for _, vt := range validTypes {
		if !vt.IsValid() {
			t.Errorf("expected %s to be valid", vt)
		}
		if vt.String() != string(vt) {
			t.Errorf("expected string %s, got %s", vt, vt.String())
		}
	}

	invalid := AccountType("INVALID")
	if invalid.IsValid() {
		t.Errorf("expected INVALID to be invalid")
	}
}

func TestAccountPosition_IsValid(t *testing.T) {
	if !AccountPositionDebit.IsValid() {
		t.Errorf("expected DEBIT to be valid")
	}
	if !AccountPositionCredit.IsValid() {
		t.Errorf("expected CREDIT to be valid")
	}

	invalid := AccountPosition("SIDE")
	if invalid.IsValid() {
		t.Errorf("expected SIDE to be invalid")
	}
}

func TestDefaultPositionForAccountType(t *testing.T) {
	if DefaultPositionForAccountType(AccountTypeAsset) != AccountPositionDebit {
		t.Errorf("expected ASSET to default to DEBIT")
	}
	if DefaultPositionForAccountType(AccountTypeExpense) != AccountPositionDebit {
		t.Errorf("expected EXPENSE to default to DEBIT")
	}
	if DefaultPositionForAccountType(AccountTypeLiability) != AccountPositionCredit {
		t.Errorf("expected LIABILITY to default to CREDIT")
	}
	if DefaultPositionForAccountType(AccountTypeEquity) != AccountPositionCredit {
		t.Errorf("expected EQUITY to default to CREDIT")
	}
	if DefaultPositionForAccountType(AccountTypeRevenue) != AccountPositionCredit {
		t.Errorf("expected REVENUE to default to CREDIT")
	}
}

func TestAccountReportCategoryAndCashFlow(t *testing.T) {
	if !ReportCategoryCurrentAsset.IsValid() || !ReportCategoryCOGS.IsValid() {
		t.Errorf("expected standard report categories to be valid")
	}
	if AccountReportCategory("UNKNOWN").IsValid() {
		t.Errorf("expected UNKNOWN report category to be invalid")
	}
	if !ReportCategoryCurrentAsset.IsCompatibleWithAccountType(AccountTypeAsset) {
		t.Errorf("expected CURRENT_ASSET compatible with ASSET")
	}
	if ReportCategoryCurrentAsset.IsCompatibleWithAccountType(AccountTypeExpense) {
		t.Errorf("expected CURRENT_ASSET incompatible with EXPENSE")
	}

	if DefaultReportCategory(AccountTypeAsset, "1111", AccountPositionDebit) != ReportCategoryCurrentAsset {
		t.Errorf("expected 1111 to default to CURRENT_ASSET")
	}
	if DefaultReportCategory(AccountTypeAsset, "1210", AccountPositionDebit) != ReportCategoryFixedAsset {
		t.Errorf("expected 1210 to default to FIXED_ASSET")
	}
	if DefaultReportCategory(AccountTypeEquity, "3200", AccountPositionCredit) != ReportCategoryRetainedEarnings {
		t.Errorf("expected 3200 to default to RETAINED_EARNINGS")
	}
	if DefaultReportCategory(AccountTypeEquity, "3300", AccountPositionDebit) != ReportCategoryDrawingsDividends {
		t.Errorf("expected debit equity 3300 to default to DRAWINGS_DIVIDENDS")
	}

	if DefaultCashFlowActivity(AccountTypeAsset, ReportCategoryFixedAsset) != CashFlowActivityInvesting {
		t.Errorf("expected FIXED_ASSET to default to INVESTING")
	}
	if DefaultCashFlowActivity(AccountTypeLiability, ReportCategoryLongTermLiability) != CashFlowActivityFinancing {
		t.Errorf("expected LONG_TERM_LIABILITY to default to FINANCING")
	}
	if DefaultCashFlowActivity(AccountTypeRevenue, ReportCategoryOperatingRevenue) != CashFlowActivityOperating {
		t.Errorf("expected OPERATING_REVENUE to default to OPERATING")
	}
}
