import type { AccountType, AccountPosition } from './account';

export interface LedgerEntryRecord {
  line_id: string;
  journal_entry_id: string;
  entry_number: string;
  entry_date: string;
  fiscal_period: string;
  description: string;
  reference_number?: string;
  entry_position: 'DEBIT' | 'CREDIT';
  debit: number;
  credit: number;
  balance: number;
  memo?: string;
  created_at: string;
}

export interface LedgerAccountRecord {
  account_id: string;
  account_code: string;
  account_name: string;
  account_type: AccountType;
  position: AccountPosition;
  currency: string;
  is_treasury: boolean;
  bank_name?: string;
  start_date?: string;
  end_date?: string;
  opening_balance: number;
  total_debit: number;
  total_credit: number;
  ending_balance: number;
  entries_count: number;
  total_entries_count?: number;
  entries: LedgerEntryRecord[];
}

export interface TrialBalanceItemRecord {
  account_id: string;
  account_code: string;
  account_name: string;
  parent_code?: string;
  account_type: AccountType;
  position: AccountPosition;
  account_level: number;
  is_postable: boolean;
  opening_debit?: number;
  opening_credit?: number;
  total_debit: number;
  total_credit: number;
  debit_balance: number;
  credit_balance: number;
  net_balance: number;
}

export interface TrialBalanceResult {
  period_key?: string;
  start_date?: string;
  end_date?: string;
  total_debit_balance: number;
  total_credit_balance: number;
  is_balanced: boolean;
  discrepancy: number;
  generated_at: string;
  items: TrialBalanceItemRecord[];
}

export interface LedgerFilterDTO {
  start_date?: string;
  end_date?: string;
  fiscal_period?: string;
  department_id?: string;
}
