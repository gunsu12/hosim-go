import type { PRPriority, PRStatus, OrderCategory } from '$lib/types/procurement';

export interface PRFormLine {
  item_id: string;
  unit_id: string;
  requested_qty: string;
  estimated_unit_price: string;
  preferred_supplier_id: string;
  discount_1_percent: string;
  discount_2_percent: string;
  specifications: string;
  notes: string;
}

export interface PRFormSeed {
  editingId: string | null;
  department_id: string;
  target_storage_id: string;
  product_line_id: string;
  order_category: OrderCategory | '';
  is_cito: boolean;
  request_date: string;
  needed_by_date: string;
  priority: PRPriority;
  notes: string;
  items: PRFormLine[];
}

export function createEmptyPRLine(): PRFormLine {
  return {
    item_id: '',
    unit_id: '',
    requested_qty: '1',
    estimated_unit_price: '0',
    preferred_supplier_id: '',
    discount_1_percent: '0',
    discount_2_percent: '0',
    specifications: '',
    notes: ''
  };
}

export const PR_STATUS_BADGE: Record<PRStatus, string> = {
  DRAFT: 'bg-slate-100 text-slate-700',
  SUBMITTED: 'bg-amber-100 text-amber-800',
  APPROVED: 'bg-blue-100 text-blue-800',
  REJECTED: 'bg-rose-100 text-rose-800',
  CONVERTED: 'bg-emerald-100 text-emerald-800',
  CANCELLED: 'bg-slate-200 text-slate-600'
};
