import type { DecimalValue, InventoryPaginationMeta } from './inventory';

// ==========================================
// 1. SUPPLIER / PBF
// ==========================================
export type SupplierType = 'PBF_FARMASI' | 'ALKES' | 'UMUM' | 'JASA';

export interface SupplierRecord {
  id: string;
  code: string;
  name: string;
  supplier_type: SupplierType;
  npwp?: string;
  pbf_license_number?: string;
  pbf_license_expiry?: string;
  is_pkp: boolean;
  payment_term_days: number;
  payable_coa_code: string;
  phone?: string;
  email?: string;
  address?: string;
  bank_name?: string;
  bank_account_number?: string;
  bank_account_holder?: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateSupplierDTO {
  code: string;
  name: string;
  supplier_type: SupplierType;
  npwp?: string;
  pbf_license_number?: string;
  pbf_license_expiry?: string;
  is_pkp: boolean;
  payment_term_days?: number;
  payable_coa_code?: string;
  phone?: string;
  email?: string;
  address?: string;
  bank_name?: string;
  bank_account_number?: string;
  bank_account_holder?: string;
  is_active?: boolean;
}

export type UpdateSupplierDTO = CreateSupplierDTO;

export interface SupplierListParams {
  search?: string;
  supplier_type?: SupplierType;
  is_active?: boolean;
  page?: number;
  limit?: number;
}

export interface SupplierItemRecord {
  id: string;
  supplier_id: string;
  supplier_code?: string;
  supplier_name?: string;
  item_id: string;
  item_code?: string;
  item_name?: string;
  unit_id?: string;
  supplier_item_code?: string;
  supplier_item_name?: string;
  unit_price: DecimalValue;
  discount_1_percent: DecimalValue;
  discount_2_percent: DecimalValue;
  lead_time_days: number;
  min_order_qty: DecimalValue;
  is_preferred: boolean;
  is_active: boolean;
  last_quoted_date?: string;
  notes?: string;
  created_at: string;
  updated_at: string;
}

export interface UpsertSupplierItemDTO {
  supplier_id: string;
  item_id: string;
  unit_id?: string;
  supplier_item_code?: string;
  supplier_item_name?: string;
  unit_price: DecimalValue;
  discount_1_percent?: DecimalValue;
  discount_2_percent?: DecimalValue;
  lead_time_days?: number;
  min_order_qty?: DecimalValue;
  is_preferred?: boolean;
  is_active?: boolean;
  last_quoted_date?: string;
  notes?: string;
}

export interface SupplierItemListParams {
  supplier_id?: string;
  item_id?: string;
  is_preferred?: boolean;
  is_active?: boolean;
  search?: string;
  page?: number;
  limit?: number;
}

// ==========================================
// 2. PURCHASE REQUISITION (PR)
// ==========================================
export type PRStatus = 'DRAFT' | 'SUBMITTED' | 'APPROVED' | 'REJECTED' | 'CONVERTED' | 'CANCELLED';
export type PRItemStatus = 'PENDING' | 'APPROVED' | 'REJECTED' | 'CONVERTED' | 'CLOSED';
export type PRPriority = 'NORMAL' | 'URGENT' | 'CITO';

export interface PRItemRecord {
  id: string;
  item_id: string;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  requested_qty: DecimalValue;
  ordered_qty: DecimalValue;
  remaining_qty: DecimalValue;
  estimated_unit_price: DecimalValue;
  item_status: PRItemStatus;
  rejection_reason?: string;
  preferred_supplier_id?: string;
  discount_1_percent: DecimalValue;
  discount_2_percent: DecimalValue;
  specifications?: string;
  notes?: string;
}

export interface PRRecord {
  id: string;
  pr_number: string;
  department_id: string;
  target_storage_id?: string;
  product_line_id?: string;
  order_category?: OrderCategory;
  is_cito: boolean;
  request_date: string;
  needed_by_date?: string;
  priority: PRPriority;
  status: PRStatus;
  notes?: string;
  submitted_at?: string;
  submitted_by?: string;
  approved_at?: string;
  approved_by?: string;
  rejected_at?: string;
  rejected_by?: string;
  rejection_reason?: string;
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  items?: PRItemRecord[];
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by?: string;
}

export interface PRItemInputDTO {
  item_id: string;
  unit_id?: string;
  requested_qty: DecimalValue;
  estimated_unit_price?: DecimalValue;
  preferred_supplier_id?: string;
  discount_1_percent?: DecimalValue;
  discount_2_percent?: DecimalValue;
  specifications?: string;
  notes?: string;
}

export interface CreatePRDTO {
  department_id: string;
  target_storage_id?: string;
  product_line_id?: string;
  order_category?: OrderCategory;
  is_cito?: boolean;
  request_date: string;
  needed_by_date?: string;
  priority?: PRPriority;
  notes?: string;
  items: PRItemInputDTO[];
}

export type UpdatePRDTO = CreatePRDTO;

export interface PRItemDecisionDTO {
  pr_item_id: string;
  approved: boolean;
  rejection_reason?: string;
}

export interface ApprovePRDTO {
  items?: PRItemDecisionDTO[];
}

export interface SmartReorderQueryParams {
  storage_id?: string;
  product_line_id?: string;
  order_category?: string;
  supplier_id?: string;
  target?: 'MIN' | 'MAKS';
  on_hand_scope?: 'LOCATION' | 'ALL';
  show_mode?: 'NEEDED_ONLY' | 'ALL';
  usage_window_days?: number;
  limit?: number;
}

export interface SmartReorderItemRecord {
  storage_id: string;
  item_id: string;
  item_code: string;
  item_name: string;
  product_line_id?: string;
  product_line_name?: string;
  order_category: OrderCategory;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  min_stock: DecimalValue;
  max_stock: DecimalValue;
  avg_daily_usage: DecimalValue;
  on_hand_location: DecimalValue;
  on_hand_all: DecimalValue;
  open_pr_qty: DecimalValue;
  open_po_qty: DecimalValue;
  recommended_qty: DecimalValue;
  suggested_order_qty: DecimalValue;
  preferred_supplier_id?: string;
  preferred_supplier_code?: string;
  preferred_supplier_name?: string;
  last_unit_price: DecimalValue;
  discount_1_percent: DecimalValue;
  discount_2_percent: DecimalValue;
}

export interface WorkbenchPRItemParams {
  storage_id?: string;
  product_line_id?: string;
  order_category?: string;
  pr_number?: string;
  sort_by_on_hand?: boolean;
  page?: number;
  limit?: number;
}

export interface WorkbenchPRItemRecord {
  pr_item_id: string;
  pr_id: string;
  pr_number: string;
  department_id: string;
  target_storage_id?: string;
  product_line_id?: string;
  pr_is_cito: boolean;
  item_id: string;
  item_code: string;
  item_name: string;
  order_category: OrderCategory;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  requested_qty: DecimalValue;
  ordered_qty: DecimalValue;
  remaining_qty: DecimalValue;
  estimated_unit_price: DecimalValue;
  discount_1_percent: DecimalValue;
  discount_2_percent: DecimalValue;
  preferred_supplier_id?: string;
  preferred_supplier_code?: string;
  preferred_supplier_name?: string;
  specifications?: string;
  on_hand_location: DecimalValue;
  on_hand_all: DecimalValue;
  open_po_qty: DecimalValue;
  min_stock: DecimalValue;
  max_stock: DecimalValue;
}

export interface LowStockSuggestionRecord {
  storage_id: string;
  item_id: string;
  physical_quantity: DecimalValue;
  reserved_quantity: DecimalValue;
  available_quantity: DecimalValue;
  min_stock: DecimalValue;
  max_stock: DecimalValue;
  suggested_qty: DecimalValue;
}

export interface PRListParams {
  search?: string;
  department_id?: string;
  product_line_id?: string;
  order_category?: OrderCategory;
  status?: PRStatus;
  priority?: PRPriority;
  is_cito?: boolean;
  page?: number;
  limit?: number;
}

// ==========================================
// 3. PURCHASE ORDER / SURAT PESANAN (PO)
// ==========================================
export type OrderCategory =
  | 'REGULAR'
  | 'NARCOTIC'
  | 'PSYCHOTROPIC'
  | 'PRECURSOR'
  | 'OOT'
  | 'ASSET'
  | 'NON_MEDICAL';

export type POStatus =
  | 'DRAFT'
  | 'SUBMITTED'
  | 'APPROVED'
  | 'ISSUED'
  | 'PARTIALLY_RECEIVED'
  | 'RECEIVED'
  | 'CLOSED'
  | 'CANCELLED';

export type PurchaseType = 'ROUTINE' | 'NON_ROUTINE' | 'CITO';
export type DeliveryTerm = 'BUYER_WAREHOUSE' | 'SUPPLIER_WAREHOUSE' | 'CIF' | 'FOB';
export type BudgetCategory = 'ROUTINE' | 'NON_ROUTINE' | 'EMERGENCY' | 'HIBAH';
export type POCloseReasonCode =
  | 'SUPPLIER_DELAY'
  | 'OUT_OF_STOCK'
  | 'PRICE_CHANGE'
  | 'SUPPLIER_SWITCH'
  | 'QUALITY_ISSUE'
  | 'PARTIAL_CANCEL'
  | 'OTHER';

export interface POAdditionalCostRecord {
  id: string;
  cost_type: string;
  description: string;
  amount: DecimalValue;
  coa_code?: string;
}

export interface POAdditionalCostInputDTO {
  cost_type: string;
  description: string;
  amount: DecimalValue;
  coa_code?: string;
}

export interface POItemRecord {
  id: string;
  pr_item_id?: string;
  pr_number?: string;
  item_id: string;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  ordered_qty: DecimalValue;
  received_qty: DecimalValue;
  remaining_qty: DecimalValue;
  returned_qty: DecimalValue;
  is_bonus: boolean;
  supplier_item_code?: string;
  budget_category: BudgetCategory;
  unit_hna: DecimalValue;
  unit_price: DecimalValue;
  discount_percent: DecimalValue;
  discount_amount: DecimalValue;
  discount_2_percent: DecimalValue;
  discount_2_amount: DecimalValue;
  tax_percent: DecimalValue;
  tax_amount: DecimalValue;
  line_total: DecimalValue;
  specifications?: string;
}

export type PaymentTermTrigger =
  | 'ON_PO_ISSUE'
  | 'ON_DELIVERY'
  | 'AFTER_INVOICE'
  | 'FIXED_DATE';

export interface POPaymentTermRecord {
  id: string;
  term_sequence: number;
  term_name: string;
  percentage: DecimalValue;
  amount: DecimalValue;
  due_trigger: PaymentTermTrigger;
  due_days: number;
  due_date?: string;
  notes?: string;
}

export interface POPaymentTermInputDTO {
  term_name: string;
  percentage: DecimalValue;
  due_trigger: PaymentTermTrigger;
  due_days: number;
  due_date?: string;
  notes?: string;
}

export interface PORecord {
  id: string;
  po_number: string;
  pr_numbers?: string[];
  supplier_id: string;
  order_category: OrderCategory;
  target_storage_id?: string;
  order_date: string;
  expired_date?: string;
  expected_delivery_date?: string;
  is_cito: boolean;
  purchase_type: PurchaseType;
  product_line_id?: string;
  cost_center_id?: string;
  delivery_term: DeliveryTerm;
  reference_number?: string;
  secondary_reference_number?: string;
  payment_term_days: number;
  payment_terms_note?: string;
  use_installment_terms: boolean;
  is_tax_capitalized: boolean;
  pharmacist_name?: string;
  pharmacist_sipa?: string;
  status: POStatus;
  subtotal: DecimalValue;
  discount_amount: DecimalValue;
  tax_amount: DecimalValue;
  additional_cost_amount: DecimalValue;
  total_amount: DecimalValue;
  submitted_at?: string;
  submitted_by?: string;
  approved_at?: string;
  approved_by?: string;
  issued_at?: string;
  issued_by?: string;
  closed_at?: string;
  closed_by?: string;
  close_reason?: string;
  close_reason_code?: POCloseReasonCode;
  replaced_by_po_id?: string;
  replaces_po_id?: string;
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  notes?: string;
  items?: POItemRecord[];
  additional_costs?: POAdditionalCostRecord[];
  payment_terms?: POPaymentTermRecord[];
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by?: string;
}

export interface POItemInputDTO {
  pr_item_id?: string;
  item_id: string;
  unit_id?: string;
  ordered_qty: DecimalValue;
  is_bonus?: boolean;
  supplier_item_code?: string;
  budget_category?: BudgetCategory;
  unit_hna?: DecimalValue;
  unit_price: DecimalValue;
  discount_percent?: DecimalValue;
  discount_amount?: DecimalValue;
  discount_2_percent?: DecimalValue;
  discount_2_amount?: DecimalValue;
  tax_percent?: DecimalValue;
  specifications?: string;
}

export interface CreatePODTO {
  supplier_id: string;
  order_category: OrderCategory;
  target_storage_id?: string;
  order_date: string;
  expired_date?: string;
  expected_delivery_date?: string;
  is_cito?: boolean;
  purchase_type?: PurchaseType;
  product_line_id?: string;
  cost_center_id?: string;
  delivery_term?: DeliveryTerm;
  reference_number?: string;
  secondary_reference_number?: string;
  payment_term_days?: number;
  payment_terms_note?: string;
  use_installment_terms?: boolean;
  is_tax_capitalized: boolean;
  pharmacist_name?: string;
  pharmacist_sipa?: string;
  notes?: string;
  items: POItemInputDTO[];
  additional_costs?: POAdditionalCostInputDTO[];
  payment_terms?: POPaymentTermInputDTO[];
}

export type UpdatePODTO = CreatePODTO;

export interface WorkbenchConvertItemDTO {
  pr_item_id: string;
  supplier_id: string;
  order_qty: DecimalValue;
  unit_price: DecimalValue;
  discount_1_percent?: DecimalValue;
  discount_2_percent?: DecimalValue;
  tax_percent?: DecimalValue;
  is_bonus?: boolean;
  specifications?: string;
}

export interface CreatePOFromWorkbenchDTO {
  target_storage_id?: string;
  order_date: string;
  expected_delivery_date?: string;
  purchase_type?: PurchaseType;
  is_cito?: boolean;
  delivery_term?: DeliveryTerm;
  notes?: string;
  items: WorkbenchConvertItemDTO[];
}

export interface CreatePOFromWorkbenchResponse {
  created_pos: PORecord[];
  group_count: number;
}

export interface CloseAndNewPODTO {
  close_reason_code: POCloseReasonCode;
  close_reason: string;
  new_supplier_id?: string;
  use_latest_price?: boolean;
  order_date?: string;
  notes?: string;
}

export interface CloseAndNewPOResponse {
  closed_po: PORecord;
  new_po: PORecord;
}

export interface POListParams {
  search?: string;
  supplier_id?: string;
  order_category?: OrderCategory;
  status?: POStatus;
  statuses?: POStatus[];
  page?: number;
  limit?: number;
}

// ==========================================
// 4. GOODS RECEIPT (GRN) & PURCHASE RETURN
// ==========================================
export type ReceiptDocStatus = 'DRAFT' | 'POSTED' | 'CANCELLED';
export type ReceiptType = 'PO_RECEIPT' | 'DIRECT_CASH' | 'DONATION' | 'RETURN_REPLACEMENT';
export type ReturnResolutionType = 'CREDIT_NOTE' | 'REPLACEMENT' | 'GRIR_REDUCTION' | 'CASH_REFUND';
export type ReturnSettlementStatus =
  | 'PENDING'
  | 'OPEN'
  | 'PARTIALLY_APPLIED'
  | 'APPLIED'
  | 'AWAITING_REPLACEMENT'
  | 'PARTIALLY_REPLACED'
  | 'REPLACED'
  | 'AWAITING_REFUND'
  | 'PARTIALLY_REFUNDED'
  | 'REFUNDED'
  | 'SETTLED'
  | 'CANCELLED';

export interface GRNItemRecord {
  id: string;
  po_item_id?: string;
  item_id: string;
  item_type: string;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  received_qty: DecimalValue;
  invoiced_qty: DecimalValue;
  returned_qty?: DecimalValue;
  returned_grir_qty?: DecimalValue;
  base_qty: DecimalValue;
  batch_number?: string;
  expired_date?: string;
  is_bonus: boolean;
  unit_hna: DecimalValue;
  unit_price: DecimalValue;
  discount_amount: DecimalValue;
  discount_2_amount: DecimalValue;
  tax_amount: DecimalValue;
  line_total: DecimalValue;
  base_hpp: DecimalValue;
  stock_batch_id?: string;
  stock_movement_id?: string;
  serial_number?: string;
}

export interface GRNRecord {
  id: string;
  grn_number: string;
  receipt_type: ReceiptType;
  purchase_order_id?: string;
  purchase_return_id?: string;
  supplier_id?: string;
  donor_name?: string;
  storage_id?: string;
  delivery_note_number: string;
  received_date: string;
  is_tax_capitalized: boolean;
  gr_ir_coa_code: string;
  cash_coa_code?: string;
  donation_coa_code?: string;
  subtotal: DecimalValue;
  discount_amount: DecimalValue;
  tax_amount: DecimalValue;
  additional_cost_amount: DecimalValue;
  total_amount: DecimalValue;
  status: ReceiptDocStatus;
  journal_entry_id?: string;
  posted_at?: string;
  posted_by?: string;
  notes?: string;
  items?: GRNItemRecord[];
  created_at: string;
  created_by: string;
}

export interface DirectReceiptItemInputDTO {
  item_id: string;
  unit_id?: string;
  received_qty: DecimalValue;
  unit_hna?: DecimalValue;
  unit_price?: DecimalValue;
  discount_amount?: DecimalValue;
  discount_2_amount?: DecimalValue;
  tax_percent?: DecimalValue;
  is_bonus?: boolean;
  batch_number?: string;
  expired_date?: string;
  serial_number?: string;
}

export interface CreateDirectCashGRNDTO {
  supplier_id?: string;
  storage_id: string;
  delivery_note_number: string;
  received_date: string;
  is_tax_capitalized?: boolean;
  cash_coa_code?: string;
  additional_cost_amount?: DecimalValue;
  notes?: string;
  items: DirectReceiptItemInputDTO[];
}

export interface CreateDonationGRNDTO {
  donor_name: string;
  supplier_id?: string;
  storage_id: string;
  delivery_note_number: string;
  received_date: string;
  donation_coa_code?: string;
  notes?: string;
  items: DirectReceiptItemInputDTO[];
}

export interface CreateReplacementGRNDTO {
  purchase_return_id: string;
  storage_id: string;
  delivery_note_number: string;
  received_date: string;
  notes?: string;
  items: DirectReceiptItemInputDTO[];
}

export interface GRNItemInputDTO {
  po_item_id: string;
  received_qty: DecimalValue;
  batch_number?: string;
  expired_date?: string;
  serial_number?: string;
}

export interface CreateGRNDTO {
  purchase_order_id: string;
  storage_id?: string;
  delivery_note_number: string;
  received_date: string;
  gr_ir_coa_code?: string;
  notes?: string;
  items: GRNItemInputDTO[];
}

export interface UpdateGRNDTO {
  storage_id?: string;
  delivery_note_number: string;
  received_date: string;
  gr_ir_coa_code?: string;
  notes?: string;
  items: GRNItemInputDTO[];
}

export interface ReturnItemRecord {
  id: string;
  grn_item_id?: string;
  item_id: string;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  return_qty: DecimalValue;
  base_qty: DecimalValue;
  batch_number: string;
  expired_date: string;
  unit_hpp_snapshot: DecimalValue;
  tax_percent?: DecimalValue;
  tax_amount?: DecimalValue;
  line_total: DecimalValue;
  stock_batch_id?: string;
  stock_movement_id?: string;
}

export interface ReturnRefundRecord {
  id: string;
  purchase_return_id: string;
  refund_number: string;
  refund_date: string;
  payment_method: 'BANK_TRANSFER' | 'CASH' | 'GIRO_CHEQUE' | 'VIRTUAL_ACCOUNT';
  treasury_coa_code: string;
  reference_number?: string;
  amount: DecimalValue;
  notes?: string;
  status: 'POSTED' | 'VOIDED';
  journal_entry_id?: string;
  reversal_journal_entry_id?: string;
  voided_at?: string;
  voided_by?: string;
  void_reason?: string;
  created_at: string;
  created_by: string;
}

export interface RecordReturnRefundDTO {
  refund_date: string;
  payment_method: 'BANK_TRANSFER' | 'CASH' | 'GIRO_CHEQUE' | 'VIRTUAL_ACCOUNT';
  treasury_coa_code: string;
  reference_number?: string;
  amount: DecimalValue;
  notes?: string;
  idempotency_key: string;
}

export interface VoidReturnRefundDTO {
  reason: string;
  idempotency_key: string;
}

export interface ReturnRecord {
  id: string;
  return_number: string;
  supplier_id: string;
  goods_receipt_id?: string;
  storage_id: string;
  return_date: string;
  reason: string;
  resolution_type: ReturnResolutionType;
  settlement_status: ReturnSettlementStatus;
  vendor_credit_note_number?: string;
  tax_return_note_number?: string;
  credit_coa_code: string;
  subtotal?: DecimalValue;
  tax_amount?: DecimalValue;
  total_amount: DecimalValue;
  applied_credit_amount?: DecimalValue;
  remaining_credit_amount?: DecimalValue;
  replaced_amount?: DecimalValue;
  remaining_replacement_amount?: DecimalValue;
  refunded_amount?: DecimalValue;
  remaining_refund_amount?: DecimalValue;
  status: ReceiptDocStatus;
  journal_entry_id?: string;
  posted_at?: string;
  posted_by?: string;
  items?: ReturnItemRecord[];
  refunds?: ReturnRefundRecord[];
  created_at: string;
  created_by: string;
}

export interface ProcurementSummaryKPI {
  po_issued_count: number;
  po_issued_total: DecimalValue;
  grn_posted_count: number;
  grn_posted_total: DecimalValue;
  direct_cash_total: DecimalValue;
  donation_total: DecimalValue;
  return_posted_count: number;
  return_posted_total: DecimalValue;
  return_refunded_total: DecimalValue;
  invoice_posted_count: number;
  invoice_posted_total: DecimalValue;
  credit_note_applied_total: DecimalValue;
  open_payable_total: DecimalValue;
}

export interface ProcurementSupplierSummaryRow {
  supplier_id: string;
  supplier_code: string;
  supplier_name: string;
  po_count: number;
  po_total: DecimalValue;
  grn_count: number;
  grn_total: DecimalValue;
  return_total: DecimalValue;
  invoice_total: DecimalValue;
  credit_note_applied: DecimalValue;
  open_payable_total: DecimalValue;
}

export interface ProcurementItemSummaryRow {
  item_id: string;
  item_code: string;
  item_name: string;
  total_base_qty: DecimalValue;
  total_amount: DecimalValue;
  min_unit_price: DecimalValue;
  max_unit_price: DecimalValue;
  last_unit_price: DecimalValue;
  grn_count: number;
}

export interface ProcurementReturnResolutionRow {
  resolution_type: ReturnResolutionType;
  document_count: number;
  total_amount: DecimalValue;
  settled_amount: DecimalValue;
  remaining_amount: DecimalValue;
}

export interface ProcurementReportSummary {
  from_date: string;
  to_date: string;
  supplier_id?: string;
  kpi: ProcurementSummaryKPI;
  by_supplier: ProcurementSupplierSummaryRow[];
  by_item: ProcurementItemSummaryRow[];
  returns_by_resolution: ProcurementReturnResolutionRow[];
}

export interface ReturnItemInputDTO {
  grn_item_id?: string;
  item_id: string;
  unit_id?: string;
  return_qty: DecimalValue;
  tax_percent?: DecimalValue;
  batch_number: string;
  expired_date: string;
}

export interface CreateReturnDTO {
  supplier_id: string;
  goods_receipt_id?: string;
  storage_id: string;
  return_date: string;
  reason: string;
  resolution_type?: ReturnResolutionType;
  vendor_credit_note_number?: string;
  tax_return_note_number?: string;
  credit_coa_code?: string;
  items: ReturnItemInputDTO[];
}

export type UpdateReturnDTO = CreateReturnDTO;

export interface UpdateReturnCreditNoteDTO {
  vendor_credit_note_number?: string;
  tax_return_note_number?: string;
}

export interface ReceiptListParams {
  search?: string;
  supplier_id?: string;
  receipt_type?: ReceiptType;
  resolution_type?: ReturnResolutionType;
  settlement_status?: ReturnSettlementStatus;
  status?: ReceiptDocStatus;
  only_uninvoiced?: boolean;
  only_open_credit_notes?: boolean;
  page?: number;
  limit?: number;
}

// ==========================================
// 5. PURCHASE INVOICE (3-WAY MATCHING & AP)
// ==========================================
export type InvoiceStatus = 'DRAFT' | 'MATCHED' | 'POSTED' | 'VOIDED';
export type PayablePaymentStatus = 'UNPAID' | 'PARTIALLY_PAID' | 'PAID' | 'VOIDED';

export interface InvoiceItemRecord {
  id: string;
  po_item_id: string;
  grn_item_id: string;
  item_id: string;
  invoiced_qty: DecimalValue;
  unit_price: DecimalValue;
  discount_amount: DecimalValue;
  tax_amount: DecimalValue;
  line_total: DecimalValue;
  grn_matched_amount: DecimalValue;
  variance_amount: DecimalValue;
}

export interface InvoiceCreditAllocationRecord {
  id: string;
  purchase_return_id: string;
  return_number: string;
  vendor_credit_note_number?: string;
  credit_coa_code: string;
  allocated_amount: DecimalValue;
}

export interface InvoiceCreditAllocationInputDTO {
  purchase_return_id: string;
  allocated_amount: DecimalValue;
}

export interface InvoiceRecord {
  id: string;
  invoice_number: string;
  vendor_invoice_number: string;
  tax_invoice_number?: string;
  supplier_id: string;
  invoice_date: string;
  due_date: string;
  payable_coa_code: string;
  gr_ir_coa_code: string;
  subtotal: DecimalValue;
  discount_amount: DecimalValue;
  tax_amount: DecimalValue;
  additional_cost_amount?: DecimalValue;
  total_amount: DecimalValue;
  credit_note_amount?: DecimalValue;
  net_payable_amount?: DecimalValue;
  paid_amount: DecimalValue;
  remaining_amount: DecimalValue;
  status: InvoiceStatus;
  payment_status: PayablePaymentStatus;
  journal_entry_id?: string;
  matched_at?: string;
  matched_by?: string;
  posted_at?: string;
  posted_by?: string;
  voided_at?: string;
  voided_by?: string;
  void_reason?: string;
  notes?: string;
  items?: InvoiceItemRecord[];
  credit_allocations?: InvoiceCreditAllocationRecord[];
  created_at: string;
  created_by: string;
}

export interface InvoiceItemInputDTO {
  grn_item_id: string;
  invoiced_qty: DecimalValue;
  unit_price: DecimalValue;
  discount_amount?: DecimalValue;
  tax_amount?: DecimalValue;
}

export interface CreateInvoiceDTO {
  vendor_invoice_number: string;
  tax_invoice_number?: string;
  supplier_id: string;
  invoice_date: string;
  due_date?: string;
  gr_ir_coa_code?: string;
  additional_cost_amount?: DecimalValue;
  notes?: string;
  items: InvoiceItemInputDTO[];
  credit_allocations?: InvoiceCreditAllocationInputDTO[];
}

export interface InvoiceListParams {
  search?: string;
  supplier_id?: string;
  status?: InvoiceStatus;
  payment_status?: PayablePaymentStatus;
  page?: number;
  limit?: number;
}

export type ProcurementPaginatedResult<T> = {
  data: T[];
  meta: InventoryPaginationMeta;
};
