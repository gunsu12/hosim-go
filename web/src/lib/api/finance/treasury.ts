import { authFetch } from '../client';
import type {
  OpenPayableRecord,
  OpenPayablesFilter,
  PayableAgingResponse,
  PayableSummaryResponse,
  APPaymentRecord,
  APPaymentListFilter,
  CreateAPPaymentDTO,
  UpdateAPPaymentDTO,
  PaginationMeta,
  TreasuryPaginatedResult,
} from '../../types/finance/treasury';

function defaultMeta(len: number, page = 1, limit = 20): PaginationMeta {
  return {
    current_page: page,
    per_page: limit,
    total_items: len,
    total_pages: len > 0 ? 1 : 0,
  };
}

export async function listOpenPayables(
  params?: OpenPayablesFilter,
): Promise<TreasuryPaginatedResult<OpenPayableRecord>> {
  const q = new URLSearchParams();
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.due_before) q.set('due_before', params.due_before);
  if (params?.only_overdue) q.set('only_overdue', 'true');
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<OpenPayableRecord[]>(`/finance/payables/open${qs}`);
  const data = Array.isArray(res.data) ? res.data : [];
  return {
    data,
    meta: res.meta || defaultMeta(data.length, params?.page, params?.limit),
  };
}

export async function getPayableAging(params?: {
  as_of_date?: string;
  supplier_id?: string;
}): Promise<PayableAgingResponse> {
  const q = new URLSearchParams();
  if (params?.as_of_date) q.set('as_of_date', params.as_of_date);
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<PayableAgingResponse>(`/finance/payables/aging${qs}`);
  return res.data;
}

export async function getPayableSummary(asOfDate?: string): Promise<PayableSummaryResponse> {
  const qs = asOfDate ? `?as_of_date=${encodeURIComponent(asOfDate)}` : '';
  const res = await authFetch<PayableSummaryResponse>(`/finance/payables/summary${qs}`);
  return res.data;
}

export async function listAPPayments(
  params?: APPaymentListFilter,
): Promise<TreasuryPaginatedResult<APPaymentRecord>> {
  const q = new URLSearchParams();
  if (params?.supplier_id) q.set('supplier_id', params.supplier_id);
  if (params?.status) q.set('status', params.status);
  if (params?.payment_method) q.set('payment_method', params.payment_method);
  if (params?.start_date) q.set('start_date', params.start_date);
  if (params?.end_date) q.set('end_date', params.end_date);
  if (params?.search) q.set('search', params.search);
  if (params?.page) q.set('page', String(params.page));
  if (params?.limit) q.set('limit', String(params.limit));
  const qs = q.toString() ? `?${q.toString()}` : '';
  const res = await authFetch<APPaymentRecord[]>(`/finance/ap-payments${qs}`);
  const data = Array.isArray(res.data) ? res.data : [];
  return {
    data,
    meta: res.meta || defaultMeta(data.length, params?.page, params?.limit),
  };
}

export async function getAPPaymentById(id: string): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}`);
  return res.data;
}

export async function createAPPayment(payload: CreateAPPaymentDTO): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>('/finance/ap-payments', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function updateAPPayment(id: string, payload: UpdateAPPaymentDTO): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function submitAPPayment(id: string): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/submit`, {
    method: 'POST',
  });
  return res.data;
}

export async function approveAPPayment(id: string): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/approve`, {
    method: 'POST',
  });
  return res.data;
}

export async function rejectAPPayment(id: string, reason: string): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/reject`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
  return res.data;
}

export async function returnAPPayment(id: string, reason: string): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/return`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
  return res.data;
}

export async function postAPPayment(
  id: string,
  payload: { idempotency_key: string; reference_number?: string | null },
): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/post`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function voidAPPayment(
  id: string,
  payload: { reason: string; idempotency_key: string; reversal_date?: string | null },
): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/void`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function cancelAPPayment(id: string, reason?: string): Promise<APPaymentRecord> {
  const res = await authFetch<APPaymentRecord>(`/finance/ap-payments/${encodeURIComponent(id)}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ reason: reason || '' }),
  });
  return res.data;
}

export function generateIdempotencyKey(prefix: string): string {
  const rnd = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  return `${prefix}-${rnd}`.slice(0, 120);
}
