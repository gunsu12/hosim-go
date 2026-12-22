// Journal Types for HOSIM Accounting Domain
// Matches backend definitions in internal/accounting/journal/dto.go & entity.go

export type JournalStatus = 'DRAFT' | 'POSTED' | 'REVERSED';

export type JournalType =
  | 'OPENING'
  | 'GENERAL'
  | 'ADJUSTMENT'
  | 'CLOSING'
  | 'REVERSAL'
  | 'SYSTEM_BILLING'
  | 'SYSTEM_CASHIER'
  | 'SYSTEM_INVENTORY'
  | 'SYSTEM_PROCUREMENT'
  | 'SYSTEM_TREASURY';

export type EntryPosition = 'DEBIT' | 'CREDIT';

export interface JournalLineInput {
  account_id: string;
  entry_position: EntryPosition;
  amount: number;
  memo?: string | null;
  department_id?: string | null;
}

export interface CreateJournalDTO {
  entry_date: string; // YYYY-MM-DD
  entry_type: JournalType;
  description: string;
  reference_number?: string | null;
  lines: JournalLineInput[];
}

export interface UpdateJournalDTO {
  entry_date?: string;
  description?: string;
  reference_number?: string | null;
  lines?: JournalLineInput[];
}

export interface ReverseJournalDTO {
  reason: string;
  reversal_date?: string;
}

export interface JournalLineRecord {
  id: string;
  line_number: number;
  account_id: string;
  account_code: string;
  account_name: string;
  entry_position: EntryPosition;
  amount: number;
  memo?: string | null;
  department_id?: string | null;
  created_at: string;
}

export interface JournalRecord {
  id: string;
  entry_number: string;
  entry_date: string;
  fiscal_period_id: string;
  fiscal_period: string;
  entry_type: JournalType;
  status: JournalStatus;
  description: string;
  reference_number?: string | null;
  total_debit: number;
  total_credit: number;
  lines_count: number;
  reversed_entry_id?: string | null;
  reversal_reason?: string | null;
  posted_at?: string | null;
  posted_by?: string | null;
  reversed_at?: string | null;
  reversed_by?: string | null;
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by: string;
  lines?: JournalLineRecord[];
}

export interface JournalListParams {
  page?: number;
  limit?: number;
  search?: string;
  start_date?: string;
  end_date?: string;
  fiscal_period?: string;
  status?: JournalStatus;
  entry_type?: JournalType;
}

export interface JournalListResult {
  items: JournalRecord[];
  total: number;
  page: number;
  limit: number;
}

export interface BulkPostJournalsDTO {
  journal_ids: string[];
}

export interface BulkPostJournalsResult {
  total_requested: number;
  success_count: number;
  failed_count: number;
  success_ids: string[];
  errors?: Record<string, string>;
}

