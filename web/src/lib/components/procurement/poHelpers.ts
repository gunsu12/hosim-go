import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';
import type {
  BudgetCategory,
  DeliveryTerm,
  OrderCategory,
  PaymentTermTrigger,
  POCloseReasonCode,
  PORecord,
  POStatus,
  PurchaseType,
} from '$lib/types/procurement';
import { formatIDR } from './utils';

export { formatIDR };

export interface POFormLineItem {
  pr_item_id?: string;
  pr_number?: string;
  item_id: string;
  unit_id: string;
  ordered_qty: string;
  is_bonus: boolean;
  supplier_item_code?: string;
  budget_category: BudgetCategory;
  unit_hna: string;
  unit_price: string;
  discount_percent: string;
  discount_2_percent: string;
  tax_percent: string;
  specifications?: string;
}

export interface POAdditionalCostDraft {
  cost_type: string;
  description: string;
  amount: string;
  coa_code?: string;
}

export interface POPaymentTermDraft {
  uid: string;
  term_name: string;
  percentage: string;
  due_trigger: PaymentTermTrigger;
  due_days: string;
  due_date: string;
  notes: string;
}

export const PAYMENT_TERM_TRIGGER_LABEL: Record<PaymentTermTrigger, string> = {
  ON_PO_ISSUE: 'Saat PO Terbit',
  ON_DELIVERY: 'Saat Barang Diterima (GRN)',
  AFTER_INVOICE: 'Setelah Faktur Diterima',
  FIXED_DATE: 'Tanggal Tertentu',
};

export const PAYMENT_TERM_TRIGGER_OPTIONS: { value: PaymentTermTrigger; label: string }[] = [
  { value: 'ON_PO_ISSUE', label: 'Saat PO Terbit' },
  { value: 'ON_DELIVERY', label: 'Saat Barang Diterima (GRN)' },
  { value: 'AFTER_INVOICE', label: 'Setelah Faktur Diterima' },
  { value: 'FIXED_DATE', label: 'Tanggal Tertentu' },
];

export function formatPaymentTermDue(term: {
  due_trigger: PaymentTermTrigger;
  due_days: number | string;
  due_date?: string;
}): string {
  if (term.due_trigger === 'FIXED_DATE') {
    return term.due_date ? `Jatuh tempo ${term.due_date}` : 'Tanggal tertentu';
  }
  const days = Number(term.due_days || 0);
  const base = PAYMENT_TERM_TRIGGER_LABEL[term.due_trigger] || term.due_trigger;
  return days > 0 ? `${base} + ${days} hari` : base;
}

export function createPaymentTermUID(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `pt-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
}

export function computePaymentTermAmounts(
  terms: { percentage: string | number }[],
  grandTotal: number,
): number[] {
  if (terms.length === 0) return [];
  const roundedTotal = Math.round((Number(grandTotal) || 0) * 100) / 100;
  let allocated = 0;
  return terms.map((t, idx) => {
    if (idx === terms.length - 1) {
      return Math.round((roundedTotal - allocated) * 100) / 100;
    }
    const pct = Number(t.percentage || 0);
    const amt = Math.round(((roundedTotal * pct) / 100) * 100) / 100;
    allocated += amt;
    return amt;
  });
}

export function createEmptyPOLine(): POFormLineItem {
  return {
    item_id: '',
    unit_id: '',
    ordered_qty: '1',
    is_bonus: false,
    budget_category: 'ROUTINE',
    unit_hna: '0',
    unit_price: '0',
    discount_percent: '0',
    discount_2_percent: '0',
    tax_percent: '11',
  };
}

export const PURCHASE_TYPE_LABEL: Record<PurchaseType, string> = {
  ROUTINE: 'Rutin',
  NON_ROUTINE: 'Non-Rutin',
  CITO: 'CITO / Darurat',
};

export const DELIVERY_TERM_LABEL: Record<DeliveryTerm, string> = {
  BUYER_WAREHOUSE: 'Gudang Pembeli (Franco RS)',
  SUPPLIER_WAREHOUSE: 'Gudang Supplier',
  CIF: 'CIF',
  FOB: 'FOB',
};

export const BUDGET_CATEGORY_LABEL: Record<BudgetCategory, string> = {
  ROUTINE: 'Rutin',
  NON_ROUTINE: 'Non-Rutin',
  EMERGENCY: 'Darurat / Emergency',
  HIBAH: 'Hibah / Program',
};

export const PO_CLOSE_REASON_OPTIONS: { value: POCloseReasonCode; label: string }[] = [
  { value: 'SUPPLIER_DELAY', label: 'Keterlambatan Pengiriman dari Supplier' },
  { value: 'OUT_OF_STOCK', label: 'Stok Supplier Kosong / Discontinue' },
  { value: 'PRICE_CHANGE', label: 'Perubahan Harga / Kontrak PBF' },
  { value: 'SUPPLIER_SWITCH', label: 'Alih Pemasok ke PBF Lain' },
  { value: 'QUALITY_ISSUE', label: 'Kendala Kualitas / Batch Ditolak' },
  { value: 'PARTIAL_CANCEL', label: 'Pembatalan Sebagian Kebutuhan' },
  { value: 'OTHER', label: 'Alasan Lainnya' },
];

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
  discount_2_percent?: string;
  tax_percent: string;
  is_bonus?: boolean;
}) {
  if (row.is_bonus) {
    return { gross: 0, disc1Amt: 0, disc2Amt: 0, discAmt: 0, net: 0, taxAmt: 0, total: 0 };
  }
  const qty = Number(row.ordered_qty || 0);
  const price = Number(row.unit_price || 0);
  const disc1Pct = Number(row.discount_percent || 0);
  const disc2Pct = Number(row.discount_2_percent || 0);
  const taxPct = Number(row.tax_percent || 0);
  const gross = qty * price;
  const disc1Amt = gross * (disc1Pct / 100);
  const afterDisc1 = gross - disc1Amt;
  const disc2Amt = afterDisc1 * (disc2Pct / 100);
  const discAmt = disc1Amt + disc2Amt;
  const net = afterDisc1 - disc2Amt;
  const taxAmt = net * (taxPct / 100);
  const total = net + taxAmt;
  return { gross, disc1Amt, disc2Amt, discAmt, net, taxAmt, total };
}

export function calcPOSummary(rows: POFormLineItem[], additionalCosts: POAdditionalCostDraft[] = []) {
  let gross = 0;
  let discount = 0;
  let tax = 0;
  let itemsTotal = 0;
  for (const row of rows) {
    const c = calcPOLine(row);
    gross += c.gross;
    discount += c.discAmt;
    tax += c.taxAmt;
    itemsTotal += c.total;
  }
  let addCost = 0;
  for (const ac of additionalCosts) {
    addCost += Number(ac.amount || 0);
  }
  const total = itemsTotal + addCost;
  return { gross, discount, tax, addCost, total };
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
