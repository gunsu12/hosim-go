export type PaymentMethod = 'BANK_TRANSFER' | 'CASH' | 'GIRO_CHEQUE' | 'VIRTUAL_ACCOUNT';

export type PaymentStatus =
  | 'DRAFT'
  | 'SUBMITTED'
  | 'APPROVED'
  | 'REJECTED'
  | 'POSTED'
  | 'VOIDED'
  | 'CANCELLED';

export type WithholdingTaxType = 'PPH_23' | 'PPH_4_2' | 'PPH_21' | 'OTHER';

export interface PaginationMeta {
  current_page: number;
  per_page: number;
  total_items: number;
  total_pages: number;
}

export interface TreasuryPaginatedResult<T> {
  data: T[];
  meta: PaginationMeta;
}

export interface OpenPayableRecord {
  invoice_id: string;
  invoice_number: string;
  supplier_id: string;
  supplier_code: string;
  supplier_name: string;
  payable_coa_code: string;
  invoice_date: string;
  due_date: string;
  total_amount: string | number;
  credit_note_amount?: string | number;
  paid_amount: string | number;
  remaining_amount: string | number;
  pending_allocated_amount: string | number;
  available_to_allocate: string | number;
  payment_status: string;
}

export interface OpenPayablesFilter {
  supplier_id?: string;
  due_before?: string;
  only_overdue?: boolean;
  page?: number;
  limit?: number;
}

export interface PayableAgingRow {
  supplier_id: string;
  supplier_code: string;
  supplier_name: string;
  invoice_count: number;
  not_yet_due: string | number;
  days_1_to_30: string | number;
  days_31_to_60: string | number;
  days_61_to_90: string | number;
  over_90_days: string | number;
  total_amount: string | number;
}

export interface PayableAgingResponse {
  as_of_date: string;
  rows: PayableAgingRow[];
}

export interface PayableSummaryResponse {
  as_of_date: string;
  total_open_payable: string | number;
  due_today: string | number;
  due_this_week: string | number;
  total_overdue: string | number;
  open_invoice_count: number;
  total_paid_this_month: string | number;
}

export interface APPaymentAllocationRecord {
  id: string;
  purchase_invoice_id: string;
  invoice_number: string;
  payable_coa_code: string;
  allocated_amount: string | number;
  settlement_id?: string | null;
  notes?: string | null;
}

export interface APPaymentRecord {
  id: string;
  payment_number: string;
  supplier_id: string;
  supplier_code?: string;
  supplier_name?: string;
  payment_date: string;
  payment_method: PaymentMethod;
  treasury_coa_code: string;
  treasury_coa_name?: string;
  reference_number?: string | null;
  total_allocated_amount: string | number;
  bank_fee_amount: string | number;
  bank_fee_coa_code?: string | null;
  early_discount_amount: string | number;
  early_discount_coa_code?: string | null;
  withholding_tax_amount: string | number;
  withholding_tax_coa_code?: string | null;
  withholding_tax_type?: WithholdingTaxType | null;
  withholding_tax_ref?: string | null;
  vendor_transfer_amount: string | number;
  net_cash_amount: string | number;
  notes?: string | null;
  status: PaymentStatus;
  journal_entry_id?: string | null;
  reversal_journal_entry_id?: string | null;
  reversal_date?: string | null;
  submitted_at?: string | null;
  submitted_by?: string | null;
  approved_at?: string | null;
  approved_by?: string | null;
  rejected_at?: string | null;
  rejected_by?: string | null;
  rejection_reason?: string | null;
  posted_at?: string | null;
  posted_by?: string | null;
  voided_at?: string | null;
  voided_by?: string | null;
  void_reason?: string | null;
  cancelled_at?: string | null;
  cancelled_by?: string | null;
  cancel_reason?: string | null;
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by: string;
  allocations: APPaymentAllocationRecord[];
}

export interface APPaymentAllocationInput {
  purchase_invoice_id: string;
  allocated_amount: string | number;
  notes?: string | null;
}

export interface CreateAPPaymentDTO {
  supplier_id: string;
  payment_date: string;
  payment_method: PaymentMethod;
  treasury_coa_code: string;
  reference_number?: string | null;
  bank_fee_amount?: string | number;
  bank_fee_coa_code?: string | null;
  early_discount_amount?: string | number;
  early_discount_coa_code?: string | null;
  withholding_tax_amount?: string | number;
  withholding_tax_coa_code?: string | null;
  withholding_tax_type?: WithholdingTaxType | null;
  withholding_tax_ref?: string | null;
  notes?: string | null;
  allocations: APPaymentAllocationInput[];
}

export interface UpdateAPPaymentDTO {
  payment_date: string;
  payment_method: PaymentMethod;
  treasury_coa_code: string;
  reference_number?: string | null;
  bank_fee_amount?: string | number;
  bank_fee_coa_code?: string | null;
  early_discount_amount?: string | number;
  early_discount_coa_code?: string | null;
  withholding_tax_amount?: string | number;
  withholding_tax_coa_code?: string | null;
  withholding_tax_type?: WithholdingTaxType | null;
  withholding_tax_ref?: string | null;
  notes?: string | null;
  allocations: APPaymentAllocationInput[];
}

export interface APPaymentListFilter {
  supplier_id?: string;
  status?: PaymentStatus;
  payment_method?: PaymentMethod;
  start_date?: string;
  end_date?: string;
  search?: string;
  page?: number;
  limit?: number;
}

export interface PrefillPaymentPayload {
  supplierId: string;
  invoices: OpenPayableRecord[];
}
