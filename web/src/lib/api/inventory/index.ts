import { authFetch } from '../client';
import type {
  StorageRecord,
  StockBalanceRecord,
  StockBalanceDetailRecord,
  StockMovementRecord,
  UpdateThresholdDTO,
  TransferStockDTO,
  TransferStockResult,
  BalanceListParams,
  MovementListParams,
  InventoryPaginatedResult,
  InventoryPaginationMeta,
  ItemStockIntelligence,
} from '../../types/inventory';

function defaultMeta(len: number, page = 1, limit = 20): InventoryPaginationMeta {
  return {
    current_page: page,
    per_page: limit,
    total_items: len,
    total_pages: len > 0 ? 1 : 0,
  };
}

export async function listStorages(params?: {
  exclude_virtual?: boolean;
  search?: string;
}): Promise<StorageRecord[]> {
  const q = new URLSearchParams();
  if (params?.exclude_virtual) q.set('exclude_virtual', 'true');
  if (params?.search) q.set('search', params.search);
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<StorageRecord[]>(`/storages${qs}`);
  return res.data || [];
}

export async function listBalances(
  params?: BalanceListParams,
): Promise<InventoryPaginatedResult<StockBalanceRecord>> {
  const q = new URLSearchParams();
  if (params?.storage_id) q.set('storage_id', params.storage_id);
  if (params?.item_id) q.set('item_id', params.item_id);
  if (params?.is_low_stock !== undefined) q.set('is_low_stock', String(params.is_low_stock));
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<StockBalanceRecord[]>(`/inventory/balances${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getBalanceById(id: string): Promise<StockBalanceDetailRecord> {
  const res = await authFetch<StockBalanceDetailRecord>(`/inventory/balances/${encodeURIComponent(id)}`);
  return res.data;
}

export async function listMovements(
  balanceId: string,
  params?: MovementListParams,
): Promise<InventoryPaginatedResult<StockMovementRecord>> {
  const q = new URLSearchParams();
  if (params?.movement_type) q.set('movement_type', params.movement_type);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<StockMovementRecord[]>(
    `/inventory/balances/${encodeURIComponent(balanceId)}/movements${qs}`,
  );
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function updateThreshold(
  balanceId: string,
  payload: UpdateThresholdDTO,
): Promise<StockBalanceRecord> {
  const res = await authFetch<StockBalanceRecord>(
    `/inventory/balances/${encodeURIComponent(balanceId)}/threshold`,
    {
      method: 'PUT',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function transferStock(payload: TransferStockDTO): Promise<TransferStockResult> {
  const res = await authFetch<TransferStockResult>('/inventory/transfers', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function getStockIntelligence(params: {
  storage_id?: string;
  item_ids: string[];
  usage_window_days?: number;
}): Promise<Record<string, ItemStockIntelligence>> {
  if (!params.item_ids.length) return {};
  const q = new URLSearchParams();
  if (params.storage_id) q.set('storage_id', params.storage_id);
  q.set('item_ids', params.item_ids.join(','));
  if (params.usage_window_days) q.set('usage_window_days', String(params.usage_window_days));
  const res = await authFetch<Record<string, ItemStockIntelligence>>(
    `/inventory/stock-intelligence?${q.toString()}`,
  );
  return res.data || {};
}
