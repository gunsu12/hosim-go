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
  | 'PURCHASE_RETURN'
  | 'TRANSFER_IN'
  | 'TRANSFER_OUT'
  | 'OPNAME_ADJUSTMENT';

export type ReferenceType =
  | 'DISPENSING'
  | 'PO_RECEIPT'
  | 'DIRECT_PURCHASE'
  | 'DONATION_RECEIPT'
  | 'PO_RETURN'
  | 'TRANSFER'
  | 'OPNAME';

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
