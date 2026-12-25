export type StorageType = 'central' | 'depo' | 'virtual' | 'cabinet';

export interface StorageRecord {
  id: string;
  departement_id?: string;
  name: string;
  storage_type: StorageType;
  location: string;
}

export type MovementType =
  | 'DISPENSE'
  | 'PURCHASE_RECEIPT'
  | 'DIRECT_PURCHASE'
  | 'DONATION_RECEIPT'
  | 'RETURN_REPLACEMENT'
  | 'PURCHASE_RETURN'
  | 'TRANSFER_IN'
  | 'TRANSFER_OUT'
  | 'OPNAME_ADJUSTMENT'
  | 'OPENING_STOCK'
  | 'EXPIRED_WRITEOFF'
  | 'DISTRIBUTION_OUT'
  | 'DISTRIBUTION_TRANSIT_IN'
  | 'DISTRIBUTION_TRANSIT_OUT'
  | 'DISTRIBUTION_IN'
  | 'DISTRIBUTION_RETURN_IN';

export type ReferenceType =
  | 'DISPENSING'
  | 'PO_RECEIPT'
  | 'DIRECT_PURCHASE'
  | 'DONATION_RECEIPT'
  | 'RETURN_REPLACEMENT'
  | 'PO_RETURN'
  | 'TRANSFER'
  | 'TRANSFER_REQUEST'
  | 'OPNAME'
  | 'OPENING_STOCK'
  | 'ADJUSTMENT'
  | 'DISTRIBUTION';

export type DecimalValue = string | number;

export interface StockBalanceRecord {
  id: string;
  storage_id: string;
  item_id: string;
  quantity: DecimalValue;
  reserved_quantity: DecimalValue;
  available_quantity: DecimalValue;
  min_stock: DecimalValue;
  max_stock: DecimalValue;
  is_low_stock: boolean;
  updated_at: string;
}

export interface StockBatchRecord {
  id: string;
  stock_balance_id: string;
  batch_number: string;
  expired_date: string;
  quantity: DecimalValue;
  hna: DecimalValue;
  purchase_price: DecimalValue;
  is_active: boolean;
}

export interface StockBalanceDetailRecord extends StockBalanceRecord {
  batches: StockBatchRecord[];
}

export interface StockMovementRecord {
  id: string;
  stock_balance_id: string;
  stock_batch_id?: string;
  movement_type: MovementType;
  quantity: DecimalValue;
  balance_before: DecimalValue;
  balance_after: DecimalValue;
  unit_purchase_price: DecimalValue;
  reference_type: ReferenceType;
  reference_id: string;
  notes?: string;
  created_at: string;
  created_by: string;
}

export interface UpdateThresholdDTO {
  min_stock: DecimalValue;
  max_stock: DecimalValue;
}

export interface TransferStockDTO {
  from_storage_id: string;
  to_storage_id: string;
  item_id: string;
  quantity: DecimalValue;
  reference_id?: string;
  idempotency_key: string;
  notes?: string;
}

export interface TransferStockResult {
  from_storage_id: string;
  to_storage_id: string;
  item_id: string;
  quantity: DecimalValue;
  from_balance_before: DecimalValue;
  from_balance_after: DecimalValue;
  to_balance_before: DecimalValue;
  to_balance_after: DecimalValue;
}

export interface BalanceListParams {
  storage_id?: string;
  item_id?: string;
  is_low_stock?: boolean;
  page?: number;
  limit?: number;
}

export interface MovementListParams {
  movement_type?: MovementType;
  page?: number;
  limit?: number;
}

export interface InventoryPaginationMeta {
  current_page: number;
  per_page: number;
  total_items: number;
  total_pages: number;
}

export interface InventoryPaginatedResult<T> {
  data: T[];
  meta: InventoryPaginationMeta;
}

export interface ItemStockIntelligence {
  item_id: string;
  storage_id: string;
  on_hand_location: DecimalValue;
  on_hand_all: DecimalValue;
  reserved_location: DecimalValue;
  available_location: DecimalValue;
  min_stock: DecimalValue;
  max_stock: DecimalValue;
  avg_daily_usage: DecimalValue;
}

// ==================== Near-Expiry & Batch Status ====================
export type ExpiryStatus = 'EXPIRED' | 'CRITICAL_30D' | 'WARNING_90D' | 'SAFE';

export interface ExpiringBatchRecord {
  batch_id: string;
  stock_balance_id: string;
  storage_id: string;
  item_id: string;
  batch_number: string;
  expired_date: string;
  days_until_expiry: number;
  expiry_status: ExpiryStatus;
  quantity: DecimalValue;
  hna: DecimalValue;
  purchase_price: DecimalValue;
  stock_value: DecimalValue;
  is_active: boolean;
}

export interface ExpiringBatchListParams {
  storage_id?: string;
  days?: number;
  include_expired?: boolean;
  only_active?: boolean;
  page?: number;
  limit?: number;
}

// ==================== Stock Opname / Opening / Write-Off ====================
export type OpnameType = 'STOCK_OPNAME' | 'OPENING_STOCK' | 'EXPIRED_WRITEOFF';
export type OpnameStatus = 'DRAFT' | 'POSTED' | 'CANCELLED';

export interface OpnameItemRecord {
  id: string;
  item_id: string;
  batch_number: string;
  expired_date: string;
  system_qty: DecimalValue;
  physical_qty: DecimalValue;
  variance_qty: DecimalValue;
  unit_hna: DecimalValue;
  unit_cost: DecimalValue;
  variance_value: DecimalValue;
  stock_balance_id?: string;
  stock_batch_id?: string;
  stock_movement_id?: string;
  notes?: string;
}

export interface OpnameRecord {
  id: string;
  opname_number: string;
  opname_type: OpnameType;
  storage_id: string;
  opname_date: string;
  contra_coa_code: string;
  reason: string;
  total_variance_value: DecimalValue;
  status: OpnameStatus;
  journal_entry_id?: string;
  posted_at?: string;
  posted_by?: string;
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  items?: OpnameItemRecord[];
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by: string;
}

export interface OpnameItemInputDTO {
  item_id: string;
  batch_number: string;
  expired_date: string;
  physical_qty: DecimalValue;
  unit_hna?: DecimalValue;
  unit_cost?: DecimalValue;
  notes?: string;
}

export interface CreateOpnameDTO {
  opname_type: OpnameType;
  storage_id: string;
  opname_date: string;
  contra_coa_code?: string;
  reason: string;
  items: OpnameItemInputDTO[];
}

export interface OpnameListParams {
  storage_id?: string;
  opname_type?: OpnameType;
  status?: OpnameStatus;
  search?: string;
  page?: number;
  limit?: number;
}

// ==================== Stock Transfer Requests ====================
export type TransferRequestPriority = 'NORMAL' | 'URGENT' | 'CITO';
export type TransferRequestStatus =
  | 'DRAFT'
  | 'SUBMITTED'
  | 'APPROVED'
  | 'FULFILLED'
  | 'REJECTED'
  | 'CANCELLED';

export interface TransferRequestItemRecord {
  id: string;
  item_id: string;
  requested_qty: DecimalValue;
  approved_qty: DecimalValue;
  fulfilled_qty: DecimalValue;
  notes?: string;
}

export interface TransferRequestRecord {
  id: string;
  request_number: string;
  from_storage_id: string;
  to_storage_id: string;
  request_date: string;
  priority: TransferRequestPriority;
  status: TransferRequestStatus;
  notes?: string;
  submitted_at?: string;
  submitted_by?: string;
  approved_at?: string;
  approved_by?: string;
  fulfilled_at?: string;
  fulfilled_by?: string;
  rejected_at?: string;
  rejected_by?: string;
  rejection_reason?: string;
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  items?: TransferRequestItemRecord[];
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by: string;
}

export interface CreateTransferRequestDTO {
  from_storage_id: string;
  to_storage_id: string;
  request_date: string;
  priority?: TransferRequestPriority;
  notes?: string;
  items: Array<{
    item_id: string;
    requested_qty: DecimalValue;
    notes?: string;
  }>;
}

export interface TransferRequestListParams {
  from_storage_id?: string;
  to_storage_id?: string;
  status?: TransferRequestStatus;
  search?: string;
  page?: number;
  limit?: number;
}

// ==================== Distribution Requests (DRQ) & Stock Distributions (DST) ====================
export type DistributionRequestStatus =
  | 'OPEN'
  | 'PROPOSED'
  | 'PROCESSED'
  | 'CLOSED'
  | 'REJECTED'
  | 'CANCELLED';

export type DistributionStatus =
  | 'OPEN'
  | 'APPROVED'
  | 'DELIVERED'
  | 'CONFIRMED'
  | 'REJECTED'
  | 'CANCELLED';

export interface DistributionRequestItemRecord {
  id: string;
  item_id: string;
  requested_qty: DecimalValue;
  delivered_qty: DecimalValue;
  confirmed_qty: DecimalValue;
  remaining_qty: DecimalValue;
  notes?: string;
}

export interface DistributionRequestSummaryRef {
  id: string;
  distribution_number: string;
  distribution_date: string;
  status: DistributionStatus;
  has_discrepancy: boolean;
}

export interface DistributionRequestRecord {
  id: string;
  request_number: string;
  from_storage_id: string;
  to_storage_id: string;
  request_date: string;
  priority: TransferRequestPriority;
  status: DistributionRequestStatus;
  notes?: string;
  proposed_at?: string;
  proposed_by?: string;
  processed_at?: string;
  processed_by?: string;
  closed_at?: string;
  closed_by?: string;
  close_reason?: string;
  rejected_at?: string;
  rejected_by?: string;
  rejection_reason?: string;
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  items?: DistributionRequestItemRecord[];
  distributions?: DistributionRequestSummaryRef[];
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by: string;
}

export interface CreateDistributionRequestDTO {
  from_storage_id: string;
  to_storage_id: string;
  request_date: string;
  priority?: TransferRequestPriority;
  notes?: string;
  items: Array<{
    item_id: string;
    requested_qty: DecimalValue;
    notes?: string;
  }>;
}

export type UpdateDistributionRequestDTO = CreateDistributionRequestDTO;

export interface DistributionRequestListParams {
  from_storage_id?: string;
  to_storage_id?: string;
  status?: DistributionRequestStatus;
  priority?: TransferRequestPriority;
  search?: string;
  page?: number;
  limit?: number;
}

export interface AvailableBatchRecord {
  batch_id: string;
  stock_balance_id: string;
  storage_id: string;
  item_id: string;
  batch_number: string;
  expired_date: string;
  quantity: DecimalValue;
  available_balance_qty: DecimalValue;
  hna?: DecimalValue;
  purchase_price?: DecimalValue;
  is_active: boolean;
}

export interface DistributionItemRecord {
  id: string;
  item_id: string;
  batch_number: string;
  expired_date: string;
  dispatched_qty: DecimalValue;
  received_qty: DecimalValue;
  returned_qty: DecimalValue;
  unit_hna?: DecimalValue;
  unit_cost?: DecimalValue;
  source_batch_id?: string;
  virtual_batch_id?: string;
  destination_batch_id?: string;
  notes?: string;
  receipt_notes?: string;
}

export interface DistributionRecord {
  id: string;
  distribution_number: string;
  distribution_request_id?: string;
  from_storage_id: string;
  virtual_storage_id: string;
  to_storage_id: string;
  distribution_date: string;
  status: DistributionStatus;
  has_discrepancy: boolean;
  notes?: string;
  approved_at?: string;
  approved_by?: string;
  delivered_at?: string;
  delivered_by?: string;
  confirmed_at?: string;
  confirmed_by?: string;
  confirmation_notes?: string;
  rejected_at?: string;
  rejected_by?: string;
  rejection_reason?: string;
  cancelled_at?: string;
  cancelled_by?: string;
  cancel_reason?: string;
  items?: DistributionItemRecord[];
  created_at: string;
  created_by: string;
  updated_at: string;
  updated_by: string;
}

export interface DistributionItemInputDTO {
  item_id: string;
  batch_number?: string;
  expired_date?: string;
  dispatched_qty: DecimalValue;
  notes?: string;
}

export interface CreateDistributionDTO {
  distribution_request_id?: string;
  from_storage_id?: string;
  to_storage_id?: string;
  distribution_date: string;
  notes?: string;
  items?: DistributionItemInputDTO[];
}

export interface UpdateDistributionDTO {
  distribution_date: string;
  notes?: string;
  items: DistributionItemInputDTO[];
}

export interface DeliverDistributionDTO {
  idempotency_key: string;
  close_request?: boolean;
}

export interface ConfirmDistributionDTO {
  idempotency_key: string;
  notes?: string;
  items?: Array<{
    id: string;
    received_qty: DecimalValue;
    notes?: string;
  }>;
}

export interface RejectDistributionDTO {
  idempotency_key: string;
  reason: string;
}

export interface DistributionListParams {
  distribution_request_id?: string;
  from_storage_id?: string;
  to_storage_id?: string;
  status?: DistributionStatus;
  in_transit_only?: boolean;
  search?: string;
  page?: number;
  limit?: number;
}
