import { listBalances } from '$lib/api/inventory';
import type { StockBalanceRecord } from '$lib/types/inventory';
import type { ItemProductLineRecord, ItemSummaryRecord } from '$lib/types/master/item';

export type ItemLocationScope = 'all' | 'from' | 'to';

export interface DistributionPickRow {
  item_id: string;
  batch_key: string; // "" = auto-FEFO, else `${batch_number}|${expired_date}`
  batch_number: string;
  expired_date: string;
  dispatched_qty: string;
  notes: string;
}

export const LOCATION_SCOPE_OPTIONS: Array<{ value: ItemLocationScope; label: string }> = [
  { value: 'all', label: 'Semua Item Katalog' },
  { value: 'from', label: 'Item di Lokasi Asal (Tersedia > 0)' },
  { value: 'to', label: 'Item di Lokasi Tujuan (Terdaftar)' },
];

export function createEmptyPickRow(): DistributionPickRow {
  return {
    item_id: '',
    batch_key: '',
    batch_number: '',
    expired_date: '',
    dispatched_qty: '1',
    notes: '',
  };
}

export function fmtDistQty(v: string | number | undefined): string {
  return Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });
}

export function buildProductLineOptions(
  productLines: ItemProductLineRecord[],
  fallbackItems: ItemSummaryRecord[],
): Array<{ value: string; label: string }> {
  const map = new Map<string, { code: string; name: string }>();
  for (const pl of productLines) {
    map.set(pl.id, { code: pl.code, name: pl.name });
  }
  if (map.size === 0) {
    for (const it of fallbackItems) {
      const id = it.product_line_id || it.product_line?.id;
      if (id && !map.has(id)) {
        map.set(id, {
          code: it.product_line?.code || '',
          name: it.product_line?.name || id,
        });
      }
    }
  }
  const sorted = Array.from(map.entries())
    .map(([value, info]) => ({
      value,
      label: info.code ? `${info.code} — ${info.name}` : info.name,
    }))
    .sort((a, b) => a.label.localeCompare(b.label, 'id'));
  return [{ value: '', label: 'Semua Lini Produk' }, ...sorted];
}

export async function fetchAllStorageBalances(storageId: string): Promise<StockBalanceRecord[]> {
  const collected: StockBalanceRecord[] = [];
  let page = 1;
  let totalPages = 1;
  const maxPages = 10;
  do {
    const res = await listBalances({ storage_id: storageId, page, limit: 100 });
    collected.push(...(res.data || []));
    totalPages = Math.min(maxPages, Math.max(1, res.meta?.total_pages || 1));
    page++;
  } while (page <= totalPages);
  return collected;
}

export function filterStockableByScopeAndProductLine(
  items: ItemSummaryRecord[],
  selectedProductLineId: string,
  scope: ItemLocationScope,
  hasTargetStorage: boolean,
  scopeBalanceMap: Map<string, StockBalanceRecord>,
): ItemSummaryRecord[] {
  let list = items;
  if (selectedProductLineId) {
    list = list.filter(
      (i) => (i.product_line_id || i.product_line?.id) === selectedProductLineId,
    );
  }
  if (scope === 'from' && hasTargetStorage) {
    list = list.filter((i) => {
      const b = scopeBalanceMap.get(i.id);
      return Boolean(b && Number(b.available_quantity) > 0);
    });
  } else if (scope === 'to' && hasTargetStorage) {
    list = list.filter((i) => scopeBalanceMap.has(i.id));
  }
  return list;
}
