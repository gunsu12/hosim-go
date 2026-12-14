import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';
import type { OrderCategory, PORecord, POStatus } from '$lib/types/procurement';
import { formatIDR } from './utils';

export { formatIDR };

export interface POFormLineItem {
  pr_item_id?: string;
  pr_number?: string;
  item_id: string;
  unit_id: string;
  ordered_qty: string;
  unit_hna: string;
  unit_price: string;
  discount_percent: string;
  tax_percent: string;
}

export function createEmptyPOLine(): POFormLineItem {
  return {
    item_id: '',
    unit_id: '',
    ordered_qty: '1',
    unit_hna: '0',
    unit_price: '0',
    discount_percent: '0',
    tax_percent: '11',
  };
}

export const PO_STATUS_BADGE: Record<POStatus, string> = {
  DRAFT: 'bg-slate-100 text-slate-700',
  SUBMITTED: 'bg-amber-100 text-amber-800',
  APPROVED: 'bg-indigo-100 text-indigo-800',
  ISSUED: 'bg-blue-100 text-blue-800',
  PARTIALLY_RECEIVED: 'bg-cyan-100 text-cyan-800',
  RECEIVED: 'bg-emerald-100 text-emerald-800',
  CLOSED: 'bg-emerald-200 text-emerald-900',
  CANCELLED: 'bg-slate-200 text-slate-600',
};

export const PO_CATEGORY_LABEL: Record<OrderCategory, string> = {
  REGULAR: 'REGULAR (Obat/BMHP)',
  NARCOTIC: 'NARCOTIC (SP Narkotika)',
  PSYCHOTROPIC: 'PSYCHOTROPIC (SP Psikotropika)',
  PRECURSOR: 'PRECURSOR (SP Prekursor)',
  OOT: 'OOT',
  ASSET: 'ASSET (Alkes/Modal)',
  NON_MEDICAL: 'NON_MEDICAL',
};

export function calcPOLine(row: {
  ordered_qty: string;
  unit_price: string;
  discount_percent: string;
  tax_percent: string;
}) {
  const qty = Number(row.ordered_qty || 0);
  const price = Number(row.unit_price || 0);
  const discPct = Number(row.discount_percent || 0);
  const taxPct = Number(row.tax_percent || 0);
  const gross = qty * price;
  const discAmt = gross * (discPct / 100);
  const net = gross - discAmt;
  const taxAmt = net * (taxPct / 100);
  const total = net + taxAmt;
  return { gross, discAmt, net, taxAmt, total };
}

export function calcPOSummary(rows: POFormLineItem[]) {
  let gross = 0;
  let discount = 0;
  let tax = 0;
  let total = 0;
  for (const row of rows) {
    const c = calcPOLine(row);
    gross += c.gross;
    discount += c.discAmt;
    tax += c.taxAmt;
    total += c.total;
  }
  return { gross, discount, tax, total };
}

export function getBaseUnitName(
  itemId: string,
  itemMap: Map<string, ItemSummaryRecord>,
  unitsByItem: Record<string, ItemUnitRecord[]>,
): string {
  const cat = itemMap.get(itemId);
  const fromSummary = cat?.base_unit?.unit_name || cat?.base_unit_name;
  if (fromSummary) return fromSummary;
  const fromUnits = unitsByItem[itemId]?.find((u) => u.is_base_unit)?.unit_name;
  return fromUnits || 'satuan dasar';
}

export function extractPOPRNumbers(po: PORecord | null | undefined): string[] {
  if (!po) return [];
  const seen = new Set<string>();
  const result: string[] = [];
  for (const num of po.pr_numbers || []) {
    const trimmed = num.trim();
    if (trimmed && !seen.has(trimmed)) {
      seen.add(trimmed);
      result.push(trimmed);
    }
  }
  for (const it of po.items || []) {
    const trimmed = it.pr_number?.trim();
    if (trimmed && !seen.has(trimmed)) {
      seen.add(trimmed);
      result.push(trimmed);
    }
  }
  return result;
}
