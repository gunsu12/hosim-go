export type ReportTabId =
  | 'income-statement'
  | 'balance-sheet'
  | 'cash-flow'
  | 'equity-changes';

export interface ReportFilterDTO {
  fiscal_period?: string;
  start_date?: string;
  end_date?: string;
  level?: number;
  compare_period?: string;
  department_id?: string;
}

export interface ReportAccountLine {
  code: string;
  name: string;
  account_level: number;
  is_contra?: boolean;
  amount: number;
}

export interface ReportSection {
  code: string;
  name: string;
  total: number;
  accounts: ReportAccountLine[];
}

export interface ComparisonMetric {
  current: number;
  previous: number;
  variance: number;
  variance_pct: number;
}

export interface IncomeStatementRevenues {
  sections: ReportSection[];
  total_revenue: number;
}

export interface IncomeStatementCOGS {
  accounts: ReportAccountLine[];
  total_cogs: number;
}

export interface IncomeStatementOperatingExpenses {
  sections: ReportSection[];
  total_expenses: number;
}

export interface IncomeStatementNonOperating {
  income: number;
  expense: number;
  net: number;
  income_accounts: ReportAccountLine[];
  expense_accounts: ReportAccountLine[];
}

export interface IncomeStatementComparison {
  period_key: string;
  start_date: string;
  end_date: string;
  total_revenue: ComparisonMetric;
  total_cogs: ComparisonMetric;
  gross_profit: ComparisonMetric;
  total_expenses: ComparisonMetric;
  operating_income: ComparisonMetric;
  net_income: ComparisonMetric;
}

export interface IncomeStatementResponse {
  period_key?: string;
  start_date?: string;
  end_date?: string;
  currency: string;
  level: number;
  revenues: IncomeStatementRevenues;
  cogs: IncomeStatementCOGS;
  gross_profit: number;
  operating_expenses: IncomeStatementOperatingExpenses;
  operating_income: number;
  non_operating: IncomeStatementNonOperating;
  net_income: number;
  comparison?: IncomeStatementComparison;
  generated_at: string;
}

export interface BalanceSheetGroup {
  accounts: ReportAccountLine[];
  total: number;
}

export interface BalanceSheetAssets {
  current_assets: BalanceSheetGroup;
  fixed_assets: BalanceSheetGroup;
  total_assets: number;
}

export interface BalanceSheetLiabilities {
  short_term: BalanceSheetGroup;
  long_term: BalanceSheetGroup;
  total_liabilities: number;
}

export interface BalanceSheetEquity {
  accounts: ReportAccountLine[];
  current_earnings: number;
  total_equity: number;
}

export interface BalanceSheetComparison {
  period_key: string;
  as_of_date: string;
  total_assets: ComparisonMetric;
  total_liabilities: ComparisonMetric;
  total_equity: ComparisonMetric;
}

export interface BalanceSheetResponse {
  as_of_date: string;
  period_key?: string;
  currency: string;
  level: number;
  assets: BalanceSheetAssets;
  liabilities: BalanceSheetLiabilities;
  equity: BalanceSheetEquity;
  total_liabilities_and_equity: number;
  is_balanced: boolean;
  discrepancy: number;
  comparison?: BalanceSheetComparison;
  generated_at: string;
}

export interface CashFlowActivitySection {
  items: ReportAccountLine[];
  inflow: number;
  outflow: number;
  net: number;
}

export interface TreasuryAccountSummary {
  code: string;
  name: string;
  opening_balance: number;
  net_change: number;
  ending_balance: number;
}

export interface CashFlowComparison {
  period_key: string;
  start_date: string;
  end_date: string;
  operating_net: ComparisonMetric;
  investing_net: ComparisonMetric;
  financing_net: ComparisonMetric;
  net_cash_change: ComparisonMetric;
  ending_cash_balance: ComparisonMetric;
}

export interface CashFlowResponse {
  period_key?: string;
  start_date?: string;
  end_date?: string;
  currency: string;
  operating: CashFlowActivitySection;
  investing: CashFlowActivitySection;
  financing: CashFlowActivitySection;
  opening_cash_balance: number;
  net_cash_change: number;
  ending_cash_balance: number;
  actual_ending_cash: number;
  is_reconciled: boolean;
  discrepancy: number;
  treasury_accounts: TreasuryAccountSummary[];
  comparison?: CashFlowComparison;
  generated_at: string;
}

export interface EquityAccountChangeItem {
  code: string;
  name: string;
  opening_balance: number;
  additions: number;
  deductions: number;
  ending_balance: number;
}

export interface EquityChangesComparison {
  period_key: string;
  start_date: string;
  end_date: string;
  opening_equity: ComparisonMetric;
  net_income: ComparisonMetric;
  ending_equity: ComparisonMetric;
}

export interface EquityChangesResponse {
  period_key?: string;
  start_date?: string;
  end_date?: string;
  currency: string;
  opening_equity: number;
  capital_additions: number;
  net_income: number;
  drawings_or_dividends: number;
  ending_equity: number;
  balance_sheet_equity: number;
  is_reconciled: boolean;
  discrepancy: number;
  items: EquityAccountChangeItem[];
  comparison?: EquityChangesComparison;
  generated_at: string;
}
