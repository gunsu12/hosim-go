import { authFetch } from '../client';
import type { InventoryPaginationMeta } from '../../types/inventory';
import type {
  SupplierRecord,
  CreateSupplierDTO,
  UpdateSupplierDTO,
  SupplierListParams,
  SupplierItemRecord,
  UpsertSupplierItemDTO,
  SupplierItemListParams,
  PRRecord,
  CreatePRDTO,
  UpdatePRDTO,
  ApprovePRDTO,
  SmartReorderQueryParams,
  SmartReorderItemRecord,
  WorkbenchPRItemParams,
  WorkbenchPRItemRecord,
  LowStockSuggestionRecord,
  PRListParams,
  PORecord,
  CreatePODTO,
  UpdatePODTO,
  CreatePOFromWorkbenchDTO,
  CreatePOFromWorkbenchResponse,
  CloseAndNewPODTO,
  CloseAndNewPOResponse,
  POListParams,
  GRNRecord,
  CreateGRNDTO,
  UpdateGRNDTO,
  CreateDirectCashGRNDTO,
  CreateDonationGRNDTO,
  CreateReplacementGRNDTO,
  ReturnRecord,
  ReturnRefundRecord,
  RecordReturnRefundDTO,
  VoidReturnRefundDTO,
  CreateReturnDTO,
  UpdateReturnDTO,
  UpdateReturnCreditNoteDTO,
  ReceiptListParams,
  InvoiceRecord,
  CreateInvoiceDTO,
  InvoiceListParams,
  ProcurementPaginatedResult,
  ProcurementReportSummary,
} from '../../types/procurement';

function defaultMeta(len: number, page = 1, limit = 20): InventoryPaginationMeta {
  return {
    current_page: page,
    per_page: limit,
    total_items: len,
    total_pages: len > 0 ? 1 : 0,
  };
}

// ==========================================
// 1. SUPPLIERS
// ==========================================
export async function listSuppliers(
  params?: SupplierListParams,
): Promise<ProcurementPaginatedResult<SupplierRecord>> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.supplier_type) q.set('supplier_type', params.supplier_type);
  if (params?.is_active !== undefined) q.set('is_active', String(params.is_active));
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<SupplierRecord[]>(`/procurement/suppliers${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getSupplierById(id: string): Promise<SupplierRecord> {
  const res = await authFetch<SupplierRecord>(`/procurement/suppliers/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createSupplier(payload: CreateSupplierDTO): Promise<SupplierRecord> {
  const res = await authFetch<SupplierRecord>('/procurement/suppliers', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateSupplier(id: string, payload: UpdateSupplierDTO): Promise<SupplierRecord> {
  const res = await authFetch<SupplierRecord>(`/procurement/suppliers/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function deleteSupplier(id: string): Promise<void> {
  await authFetch<null>(`/procurement/suppliers/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

// ==========================================
// 1B. SUPPLIER ITEMS (KATALOG HARGA PBF)
// ==========================================
export async function listSupplierItems(
  params?: SupplierItemListParams,
): Promise<ProcurementPaginatedResult<SupplierItemRecord>> {
  const q = new URLSearchParams();
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.item_id) q.set('item_id', params.item_id);
  if (params?.is_preferred !== undefined) q.set('is_preferred', String(params.is_preferred));
  if (params?.is_active !== undefined) q.set('is_active', String(params.is_active));
  if (params?.search) q.set('search', params.search);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<SupplierItemRecord[]>(`/procurement/supplier-items${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function createSupplierItem(payload: UpsertSupplierItemDTO): Promise<SupplierItemRecord> {
  const res = await authFetch<SupplierItemRecord>('/procurement/supplier-items', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateSupplierItem(id: string, payload: UpsertSupplierItemDTO): Promise<SupplierItemRecord> {
  const res = await authFetch<SupplierItemRecord>(`/procurement/supplier-items/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function deleteSupplierItem(id: string): Promise<void> {
  await authFetch<null>(`/procurement/supplier-items/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

// ==========================================
// 2. PURCHASE REQUISITIONS (PR)
// ==========================================
export async function listRequisitions(
  params?: PRListParams,
): Promise<ProcurementPaginatedResult<PRRecord>> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.department_id) q.set('department_id', params.department_id);
  if (params?.product_line_id) q.set('product_line_id', params.product_line_id);
  if (params?.order_category) q.set('order_category', params.order_category);
  if (params?.status) q.set('status', params.status);
  if (params?.priority) q.set('priority', params.priority);
  if (params?.is_cito !== undefined) q.set('is_cito', String(params.is_cito));
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<PRRecord[]>(`/procurement/requisitions${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getLowStockSuggestions(params?: {
  storage_id?: string;
  page?: number;
  limit?: number;
}): Promise<ProcurementPaginatedResult<LowStockSuggestionRecord>> {
  const q = new URLSearchParams();
  if (params?.storage_id) q.set('storage_id', params.storage_id);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<LowStockSuggestionRecord[]>(
    `/procurement/requisitions/low-stock-suggestions${qs}`,
  );
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getRequisitionById(id: string): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(`/procurement/requisitions/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createRequisition(payload: CreatePRDTO): Promise<PRRecord> {
  const res = await authFetch<PRRecord>('/procurement/requisitions', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateRequisition(id: string, payload: UpdatePRDTO): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(`/procurement/requisitions/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function submitRequisition(id: string): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(`/procurement/requisitions/${encodeURIComponent(id)}/submit`, {
    method: 'POST',
  });
  return res.data;
}

export async function approveRequisition(id: string, payload?: ApprovePRDTO): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(`/procurement/requisitions/${encodeURIComponent(id)}/approve`, {
    method: 'POST',
    body: payload ? JSON.stringify(payload) : undefined,
  });
  return res.data;
}

export async function getSmartReorderSuggestions(
  params?: SmartReorderQueryParams,
): Promise<SmartReorderItemRecord[]> {
  const q = new URLSearchParams();
  if (params?.storage_id) q.set('storage_id', params.storage_id);
  if (params?.product_line_id) q.set('product_line_id', params.product_line_id);
  if (params?.order_category) q.set('order_category', params.order_category);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.target) q.set('target', params.target);
  if (params?.on_hand_scope) q.set('on_hand_scope', params.on_hand_scope);
  if (params?.show_mode) q.set('show_mode', params.show_mode);
  if (params?.usage_window_days) q.set('usage_window_days', String(params.usage_window_days));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<SmartReorderItemRecord[]>(`/procurement/requisitions/reorder-suggestions${qs}`);
  return res.data || [];
}

export async function listApprovedPRItems(
  params?: WorkbenchPRItemParams,
): Promise<ProcurementPaginatedResult<WorkbenchPRItemRecord>> {
  const q = new URLSearchParams();
  if (params?.storage_id) q.set('storage_id', params.storage_id);
  if (params?.product_line_id) q.set('product_line_id', params.product_line_id);
  if (params?.order_category) q.set('order_category', params.order_category);
  if (params?.pr_number) q.set('pr_number', params.pr_number);
  if (params?.sort_by_on_hand !== undefined) q.set('sort_by_on_hand', String(params.sort_by_on_hand));
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<WorkbenchPRItemRecord[]>(`/procurement/requisitions/approved-items${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function closeRequisitionItem(prId: string, itemId: string, reason?: string): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(
    `/procurement/requisitions/${encodeURIComponent(prId)}/items/${encodeURIComponent(itemId)}/close`,
    {
      method: 'POST',
      body: JSON.stringify({ reason: reason || '' }),
    },
  );
  return res.data;
}

export async function rejectRequisition(id: string, reason: string): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(`/procurement/requisitions/${encodeURIComponent(id)}/reject`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
  return res.data;
}

export async function cancelRequisition(id: string, reason?: string): Promise<PRRecord> {
  const res = await authFetch<PRRecord>(`/procurement/requisitions/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason: reason || '' }),
  });
  return res.data;
}

// ==========================================
// 3. PURCHASE ORDERS (PO / SURAT PESANAN)
// ==========================================
export async function listPurchaseOrders(
  params?: POListParams,
): Promise<ProcurementPaginatedResult<PORecord>> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.order_category) q.set('order_category', params.order_category);
  if (params?.statuses && params.statuses.length > 0) {
    q.set('status', params.statuses.join(','));
  } else if (params?.status) {
    q.set('status', params.status);
  }
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<PORecord[]>(`/procurement/purchase-orders${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getPurchaseOrderById(id: string): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createPurchaseOrder(payload: CreatePODTO): Promise<PORecord> {
  const res = await authFetch<PORecord>('/procurement/purchase-orders', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updatePurchaseOrder(id: string, payload: UpdatePODTO): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function submitPurchaseOrder(id: string): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}/submit`, {
    method: 'POST',
  });
  return res.data;
}

export async function approvePurchaseOrder(id: string): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}/approve`, {
    method: 'POST',
  });
  return res.data;
}

export async function issuePurchaseOrder(id: string): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}/issue`, {
    method: 'POST',
  });
  return res.data;
}

export async function closePurchaseOrder(id: string, reason: string): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}/close`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
  return res.data;
}

export async function cancelPurchaseOrder(id: string, reason?: string): Promise<PORecord> {
  const res = await authFetch<PORecord>(`/procurement/purchase-orders/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason: reason || '' }),
  });
  return res.data;
}

export async function getOpenPOQty(params: {
  item_ids: string[];
  storage_id?: string;
}): Promise<Record<string, string | number>> {
  if (!params.item_ids.length) return {};
  const q = new URLSearchParams();
  q.set('item_ids', params.item_ids.join(','));
  if (params.storage_id) q.set('storage_id', params.storage_id);
  const res = await authFetch<Record<string, string | number>>(`/procurement/purchase-orders/open-qty?${q.toString()}`);
  return res.data || {};
}

export async function createPOsFromWorkbench(
  payload: CreatePOFromWorkbenchDTO,
): Promise<CreatePOFromWorkbenchResponse> {
  const res = await authFetch<CreatePOFromWorkbenchResponse>('/procurement/purchase-orders/from-pr-workbench', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function closeAndNewPurchaseOrder(
  id: string,
  payload: CloseAndNewPODTO,
): Promise<CloseAndNewPOResponse> {
  const res = await authFetch<CloseAndNewPOResponse>(
    `/procurement/purchase-orders/${encodeURIComponent(id)}/close-and-new`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

// ==========================================
// 4. GOODS RECEIPTS (GRN)
// ==========================================
export async function listGoodsReceipts(
  params?: ReceiptListParams,
): Promise<ProcurementPaginatedResult<GRNRecord>> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.receipt_type) q.set('receipt_type', params.receipt_type);
  if (params?.status) q.set('status', params.status);
  if (params?.only_uninvoiced) q.set('only_uninvoiced', 'true');
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<GRNRecord[]>(`/procurement/goods-receipts${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getGoodsReceiptById(id: string): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>(`/procurement/goods-receipts/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createGoodsReceipt(payload: CreateGRNDTO): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>('/procurement/goods-receipts', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateGoodsReceipt(id: string, payload: UpdateGRNDTO): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>(`/procurement/goods-receipts/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function createDirectCashGRN(payload: CreateDirectCashGRNDTO): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>('/procurement/goods-receipts/direct-cash', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function createDonationGRN(payload: CreateDonationGRNDTO): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>('/procurement/goods-receipts/donation', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function createReplacementGRN(payload: CreateReplacementGRNDTO): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>('/procurement/goods-receipts/return-replacement', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function postGoodsReceipt(id: string, idempotencyKey: string): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>(`/procurement/goods-receipts/${encodeURIComponent(id)}/post`, {
    method: 'POST',
    body: JSON.stringify({ idempotency_key: idempotencyKey }),
  });
  return res.data;
}

export async function cancelGoodsReceipt(id: string, reason?: string): Promise<GRNRecord> {
  const res = await authFetch<GRNRecord>(`/procurement/goods-receipts/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason: reason || '' }),
  });
  return res.data;
}

// ==========================================
// 5. PURCHASE RETURNS
// ==========================================
export async function listPurchaseReturns(
  params?: ReceiptListParams,
): Promise<ProcurementPaginatedResult<ReturnRecord>> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.resolution_type) q.set('resolution_type', params.resolution_type);
  if (params?.settlement_status) q.set('settlement_status', params.settlement_status);
  if (params?.status) q.set('status', params.status);
  if (params?.only_open_credit_notes) q.set('only_open_credit_notes', 'true');
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<ReturnRecord[]>(`/procurement/returns${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function updateReturnCreditNote(
  id: string,
  payload: UpdateReturnCreditNoteDTO,
): Promise<ReturnRecord> {
  const res = await authFetch<ReturnRecord>(`/procurement/returns/${encodeURIComponent(id)}/credit-note`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function getPurchaseReturnById(id: string): Promise<ReturnRecord> {
  const res = await authFetch<ReturnRecord>(`/procurement/returns/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createPurchaseReturn(payload: CreateReturnDTO): Promise<ReturnRecord> {
  const res = await authFetch<ReturnRecord>('/procurement/returns', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updatePurchaseReturn(id: string, payload: UpdateReturnDTO): Promise<ReturnRecord> {
  const res = await authFetch<ReturnRecord>(`/procurement/returns/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function postPurchaseReturn(id: string, idempotencyKey: string): Promise<ReturnRecord> {
  const res = await authFetch<ReturnRecord>(`/procurement/returns/${encodeURIComponent(id)}/post`, {
    method: 'POST',
    body: JSON.stringify({ idempotency_key: idempotencyKey }),
  });
  return res.data;
}

export async function cancelPurchaseReturn(id: string, reason?: string): Promise<ReturnRecord> {
  const res = await authFetch<ReturnRecord>(`/procurement/returns/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason: reason || '' }),
  });
  return res.data;
}

export async function recordReturnRefund(
  returnId: string,
  payload: RecordReturnRefundDTO,
): Promise<ReturnRefundRecord> {
  const res = await authFetch<ReturnRefundRecord>(
    `/procurement/returns/${encodeURIComponent(returnId)}/refunds`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function voidReturnRefund(
  returnId: string,
  refundId: string,
  payload: VoidReturnRefundDTO,
): Promise<ReturnRefundRecord> {
  const res = await authFetch<ReturnRefundRecord>(
    `/procurement/returns/${encodeURIComponent(returnId)}/refunds/${encodeURIComponent(refundId)}/void`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function getProcurementReportSummary(params?: {
  from?: string;
  to?: string;
  supplier_id?: string;
}): Promise<ProcurementReportSummary> {
  const q = new URLSearchParams();
  if (params?.from) q.set('from', params.from);
  if (params?.to) q.set('to', params.to);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<ProcurementReportSummary>(`/procurement/reports/summary${qs}`);
  return res.data;
}

// ==========================================
// 6. PURCHASE INVOICES (3-WAY MATCHING & AP)
// ==========================================
export async function listPurchaseInvoices(
  params?: InvoiceListParams,
): Promise<ProcurementPaginatedResult<InvoiceRecord>> {
  const q = new URLSearchParams();
  if (params?.search) q.set('search', params.search);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.status) q.set('status', params.status);
  if (params?.payment_status) q.set('payment_status', params.payment_status);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<InvoiceRecord[]>(`/procurement/invoices${qs}`);
  return {
    data: res.data || [],
    meta: res.meta || defaultMeta(res.data?.length || 0, params?.page, params?.limit),
  };
}

export async function getPurchaseInvoiceById(id: string): Promise<InvoiceRecord> {
  const res = await authFetch<InvoiceRecord>(`/procurement/invoices/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createPurchaseInvoice(payload: CreateInvoiceDTO): Promise<InvoiceRecord> {
  const res = await authFetch<InvoiceRecord>('/procurement/invoices', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function matchPurchaseInvoice(id: string): Promise<InvoiceRecord> {
  const res = await authFetch<InvoiceRecord>(`/procurement/invoices/${encodeURIComponent(id)}/match`, {
    method: 'POST',
  });
  return res.data;
}

export async function postPurchaseInvoice(id: string, idempotencyKey: string): Promise<InvoiceRecord> {
  const res = await authFetch<InvoiceRecord>(`/procurement/invoices/${encodeURIComponent(id)}/post`, {
    method: 'POST',
    body: JSON.stringify({ idempotency_key: idempotencyKey }),
  });
  return res.data;
}

export async function voidPurchaseInvoice(id: string, reason: string): Promise<InvoiceRecord> {
  const res = await authFetch<InvoiceRecord>(`/procurement/invoices/${encodeURIComponent(id)}/void`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
  return res.data;
}
