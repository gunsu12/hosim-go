export const DEFAULT_GRIR_COA = '2119';
export const DEFAULT_PAYABLE_COA = '2110';
export const DEFAULT_RETURN_CREDIT_COA = '2118';
export const DEFAULT_RETURN_REPLACEMENT_COA = '1139';
export const DEFAULT_RETURN_REFUND_COA = '1129';

export function localTodayISO(date: Date = new Date()): string {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export function createIdempotencyKey(prefix: string): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return `${prefix}-${crypto.randomUUID()}`;
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export function formatIDR(v: string | number | undefined | null): string {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    maximumFractionDigits: 2,
  }).format(Number(v || 0));
}
