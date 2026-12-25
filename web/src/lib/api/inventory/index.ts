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
  ExpiringBatchRecord,
  ExpiringBatchListParams,
  StockBatchRecord,
  OpnameRecord,
  CreateOpnameDTO,
  OpnameListParams,
  TransferRequestRecord,
  CreateTransferRequestDTO,
  TransferRequestListParams,
  DistributionRequestRecord,
  CreateDistributionRequestDTO,
  UpdateDistributionRequestDTO,
  DistributionRequestListParams,
  AvailableBatchRecord,
  DistributionRecord,
  CreateDistributionDTO,
  UpdateDistributionDTO,
  DeliverDistributionDTO,
  ConfirmDistributionDTO,
  RejectDistributionDTO,
  DistributionListParams,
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

// ==================== Near-Expiry & Batch Status ====================
export async function listExpiringBatches(
  params?: ExpiringBatchListParams,
): Promise<InventoryPaginatedResult<ExpiringBatchRecord>> {
  const q = new URLSearchParams();
  if (params?.storage_id) q.set('storage_id', params.storage_id);
  if (params?.days !== undefined) q.set('days', String(params.days));
  if (params?.include_expired !== undefined) q.set('include_expired', String(params.include_expired));
  if (params?.only_active !== undefined) q.set('only_active', String(params.only_active));
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<ExpiringBatchRecord[]>(`/inventory/batches/expiring${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function updateBatchStatus(
  batchId: string,
  payload: { is_active: boolean; reason: string },
): Promise<StockBatchRecord> {
  const res = await authFetch<StockBatchRecord>(
    `/inventory/batches/${encodeURIComponent(batchId)}/status`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

// ==================== Stock Opnames / Opening / Write-Off ====================
export async function listStockOpnames(
  params?: OpnameListParams,
): Promise<InventoryPaginatedResult<OpnameRecord>> {
  const q = new URLSearchParams();
  if (params?.storage_id) q.set('storage_id', params.storage_id);
  if (params?.opname_type) q.set('opname_type', params.opname_type);
  if (params?.status) q.set('status', params.status);
  if (params?.search) q.set('search', params.search);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<OpnameRecord[]>(`/inventory/opnames${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getStockOpnameById(id: string): Promise<OpnameRecord> {
  const res = await authFetch<OpnameRecord>(`/inventory/opnames/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createStockOpname(payload: CreateOpnameDTO): Promise<OpnameRecord> {
  const res = await authFetch<OpnameRecord>('/inventory/opnames', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateStockOpname(id: string, payload: CreateOpnameDTO): Promise<OpnameRecord> {
  const res = await authFetch<OpnameRecord>(`/inventory/opnames/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function postStockOpname(id: string, idempotencyKey: string): Promise<OpnameRecord> {
  const res = await authFetch<OpnameRecord>(`/inventory/opnames/${encodeURIComponent(id)}/post`, {
    method: 'POST',
    body: JSON.stringify({ idempotency_key: idempotencyKey }),
  });
  return res.data;
}

export async function cancelStockOpname(id: string, reason?: string): Promise<OpnameRecord> {
  const res = await authFetch<OpnameRecord>(`/inventory/opnames/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason: reason || '' }),
  });
  return res.data;
}

// ==================== Stock Transfer Requests ====================
export async function listTransferRequests(
  params?: TransferRequestListParams,
): Promise<InventoryPaginatedResult<TransferRequestRecord>> {
  const q = new URLSearchParams();
  if (params?.from_storage_id) q.set('from_storage_id', params.from_storage_id);
  if (params?.to_storage_id) q.set('to_storage_id', params.to_storage_id);
  if (params?.status) q.set('status', params.status);
  if (params?.search) q.set('search', params.search);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<TransferRequestRecord[]>(`/inventory/transfer-requests${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getTransferRequestById(id: string): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>(
    `/inventory/transfer-requests/${encodeURIComponent(id)}`,
  );
  return res.data;
}

export async function createTransferRequest(
  payload: CreateTransferRequestDTO,
): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>('/inventory/transfer-requests', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function submitTransferRequest(id: string): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>(
    `/inventory/transfer-requests/${encodeURIComponent(id)}/submit`,
    { method: 'POST' },
  );
  return res.data;
}

export async function approveTransferRequest(
  id: string,
  items?: Array<{ id: string; approved_qty: number | string }>,
): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>(
    `/inventory/transfer-requests/${encodeURIComponent(id)}/approve`,
    {
      method: 'POST',
      body: JSON.stringify({ items: items || [] }),
    },
  );
  return res.data;
}

export async function rejectTransferRequest(
  id: string,
  reason: string,
): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>(
    `/inventory/transfer-requests/${encodeURIComponent(id)}/reject`,
    {
      method: 'POST',
      body: JSON.stringify({ reason }),
    },
  );
  return res.data;
}

export async function fulfillTransferRequest(
  id: string,
  idempotencyKey: string,
): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>(
    `/inventory/transfer-requests/${encodeURIComponent(id)}/fulfill`,
    {
      method: 'POST',
      body: JSON.stringify({ idempotency_key: idempotencyKey }),
    },
  );
  return res.data;
}

export async function cancelTransferRequest(
  id: string,
  reason?: string,
): Promise<TransferRequestRecord> {
  const res = await authFetch<TransferRequestRecord>(
    `/inventory/transfer-requests/${encodeURIComponent(id)}/cancel`,
    {
      method: 'POST',
      body: JSON.stringify({ reason: reason || '' }),
    },
  );
  return res.data;
}

// ==================== Distribution Requests (DRQ) ====================
export async function listDistributionRequests(
  params?: DistributionRequestListParams,
): Promise<InventoryPaginatedResult<DistributionRequestRecord>> {
  const q = new URLSearchParams();
  if (params?.from_storage_id) q.set('from_storage_id', params.from_storage_id);
  if (params?.to_storage_id) q.set('to_storage_id', params.to_storage_id);
  if (params?.status) q.set('status', params.status);
  if (params?.priority) q.set('priority', params.priority);
  if (params?.search) q.set('search', params.search);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<DistributionRequestRecord[]>(`/inventory/distribution-requests${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getDistributionRequestById(id: string): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>(
    `/inventory/distribution-requests/${encodeURIComponent(id)}`,
  );
  return res.data;
}

export async function createDistributionRequest(
  payload: CreateDistributionRequestDTO,
): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>('/inventory/distribution-requests', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateDistributionRequest(
  id: string,
  payload: UpdateDistributionRequestDTO,
): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>(
    `/inventory/distribution-requests/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function proposeDistributionRequest(id: string): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>(
    `/inventory/distribution-requests/${encodeURIComponent(id)}/propose`,
    { method: 'POST' },
  );
  return res.data;
}

export async function rejectDistributionRequest(
  id: string,
  reason: string,
): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>(
    `/inventory/distribution-requests/${encodeURIComponent(id)}/reject`,
    {
      method: 'POST',
      body: JSON.stringify({ reason }),
    },
  );
  return res.data;
}

export async function closeDistributionRequest(
  id: string,
  reason?: string,
): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>(
    `/inventory/distribution-requests/${encodeURIComponent(id)}/close`,
    {
      method: 'POST',
      body: JSON.stringify({ reason: reason || '' }),
    },
  );
  return res.data;
}

export async function cancelDistributionRequest(
  id: string,
  reason?: string,
): Promise<DistributionRequestRecord> {
  const res = await authFetch<DistributionRequestRecord>(
    `/inventory/distribution-requests/${encodeURIComponent(id)}/cancel`,
    {
      method: 'POST',
      body: JSON.stringify({ reason: reason || '' }),
    },
  );
  return res.data;
}

// ==================== Stock Distributions (DST / Virtual Transit) ====================
export async function listAvailableBatches(
  storageId: string,
  itemId: string,
): Promise<AvailableBatchRecord[]> {
  const q = new URLSearchParams({ storage_id: storageId, item_id: itemId });
  const res = await authFetch<AvailableBatchRecord[]>(
    `/inventory/distributions/available-batches?${q.toString()}`,
  );
  return res.data || [];
}

export async function listDistributions(
  params?: DistributionListParams,
): Promise<InventoryPaginatedResult<DistributionRecord>> {
  const q = new URLSearchParams();
  if (params?.distribution_request_id) q.set('distribution_request_id', params.distribution_request_id);
  if (params?.from_storage_id) q.set('from_storage_id', params.from_storage_id);
  if (params?.to_storage_id) q.set('to_storage_id', params.to_storage_id);
  if (params?.status) q.set('status', params.status);
  if (params?.in_transit_only) q.set('in_transit_only', 'true');
  if (params?.search) q.set('search', params.search);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<DistributionRecord[]>(`/inventory/distributions${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getDistributionById(id: string): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}`,
  );
  return res.data;
}

export async function createDistribution(
  payload: CreateDistributionDTO,
): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>('/inventory/distributions', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateDistribution(
  id: string,
  payload: UpdateDistributionDTO,
): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}`,
    {
      method: 'PUT',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function approveDistribution(id: string): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}/approve`,
    { method: 'POST' },
  );
  return res.data;
}

export async function deliverDistribution(
  id: string,
  payload: DeliverDistributionDTO,
): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}/deliver`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function confirmDistribution(
  id: string,
  payload: ConfirmDistributionDTO,
): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}/confirm`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function rejectDistribution(
  id: string,
  payload: RejectDistributionDTO,
): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}/reject`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function cancelDistribution(
  id: string,
  reason?: string,
): Promise<DistributionRecord> {
  const res = await authFetch<DistributionRecord>(
    `/inventory/distributions/${encodeURIComponent(id)}/cancel`,
    {
      method: 'POST',
      body: JSON.stringify({ reason: reason || '' }),
    },
  );
  return res.data;
}
