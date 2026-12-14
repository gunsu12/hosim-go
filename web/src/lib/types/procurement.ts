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

// ==========================================
// 2. PURCHASE REQUISITION (PR)
// ==========================================
export type PRStatus = 'DRAFT' | 'SUBMITTED' | 'APPROVED' | 'REJECTED' | 'CONVERTED' | 'CANCELLED';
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
  notes?: string;
}

export interface PRRecord {
  id: string;
  pr_number: string;
  department_id: string;
  target_storage_id?: string;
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
}

export interface PRItemInputDTO {
  item_id: string;
  unit_id?: string;
  requested_qty: DecimalValue;
  estimated_unit_price?: DecimalValue;
  notes?: string;
}

export interface CreatePRDTO {
  department_id: string;
  target_storage_id?: string;
  request_date: string;
  needed_by_date?: string;
  priority?: PRPriority;
  notes?: string;
  items: PRItemInputDTO[];
}

export type UpdatePRDTO = CreatePRDTO;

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
  status?: PRStatus;
  priority?: PRPriority;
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
  unit_hna: DecimalValue;
  unit_price: DecimalValue;
  discount_percent: DecimalValue;
  discount_amount: DecimalValue;
  tax_percent: DecimalValue;
  tax_amount: DecimalValue;
  line_total: DecimalValue;
}

export interface PORecord {
  id: string;
  po_number: string;
  pr_numbers?: string[];
  supplier_id: string;
  order_category: OrderCategory;
  target_storage_id?: string;
  order_date: string;
  expected_delivery_date?: string;
  payment_term_days: number;
  is_tax_capitalized: boolean;
  pharmacist_name?: string;
  pharmacist_sipa?: string;
  status: POStatus;
  subtotal: DecimalValue;
  discount_amount: DecimalValue;
  tax_amount: DecimalValue;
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
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  notes?: string;
  items?: POItemRecord[];
  created_at: string;
  created_by: string;
  updated_at: string;
}

export interface POItemInputDTO {
  pr_item_id?: string;
  item_id: string;
  unit_id?: string;
  ordered_qty: DecimalValue;
  unit_hna?: DecimalValue;
  unit_price: DecimalValue;
  discount_percent?: DecimalValue;
  discount_amount?: DecimalValue;
  tax_percent?: DecimalValue;
}

export interface CreatePODTO {
  supplier_id: string;
  order_category: OrderCategory;
  target_storage_id?: string;
  order_date: string;
  expected_delivery_date?: string;
  payment_term_days?: number;
  is_tax_capitalized: boolean;
  pharmacist_name?: string;
  pharmacist_sipa?: string;
  notes?: string;
  items: POItemInputDTO[];
}

export type UpdatePODTO = CreatePODTO;

export interface POListParams {
  search?: string;
  supplier_id?: string;
  order_category?: OrderCategory;
  status?: POStatus;
  page?: number;
  limit?: number;
}

// ==========================================
// 4. GOODS RECEIPT (GRN) & PURCHASE RETURN
// ==========================================
export type ReceiptDocStatus = 'DRAFT' | 'POSTED' | 'CANCELLED';

export interface GRNItemRecord {
  id: string;
  po_item_id: string;
  item_id: string;
  item_type: string;
  unit_id: string;
  unit_name: string;
  conversion_factor: DecimalValue;
  received_qty: DecimalValue;
  invoiced_qty: DecimalValue;
  base_qty: DecimalValue;
  batch_number?: string;
  expired_date?: string;
  unit_hna: DecimalValue;
  unit_price: DecimalValue;
  discount_amount: DecimalValue;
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
  purchase_order_id: string;
  supplier_id: string;
  storage_id?: string;
  delivery_note_number: string;
  received_date: string;
  is_tax_capitalized: boolean;
  gr_ir_coa_code: string;
  subtotal: DecimalValue;
  discount_amount: DecimalValue;
  tax_amount: DecimalValue;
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
  line_total: DecimalValue;
  stock_batch_id?: string;
  stock_movement_id?: string;
}

export interface ReturnRecord {
  id: string;
  return_number: string;
  supplier_id: string;
  goods_receipt_id?: string;
  storage_id: string;
  return_date: string;
  reason: string;
  credit_coa_code: string;
  total_amount: DecimalValue;
  status: ReceiptDocStatus;
  journal_entry_id?: string;
  posted_at?: string;
  posted_by?: string;
  items?: ReturnItemRecord[];
  created_at: string;
  created_by: string;
}

export interface ReturnItemInputDTO {
  grn_item_id?: string;
  item_id: string;
  unit_id?: string;
  return_qty: DecimalValue;
  batch_number: string;
  expired_date: string;
}

export interface CreateReturnDTO {
  supplier_id: string;
  goods_receipt_id?: string;
  storage_id: string;
  return_date: string;
  reason: string;
  credit_coa_code?: string;
  items: ReturnItemInputDTO[];
}

export interface ReceiptListParams {
  search?: string;
  supplier_id?: string;
  status?: ReceiptDocStatus;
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
  total_amount: DecimalValue;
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
  notes?: string;
  items: InvoiceItemInputDTO[];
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
