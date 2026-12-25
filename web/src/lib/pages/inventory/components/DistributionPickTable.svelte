<script lang="ts">
  import { Pencil, Sparkles, Trash2 } from '@lucide/svelte';
  import type { ItemSummaryRecord } from '$lib/types/master/item';
  import { fmtDistQty, type DistributionPickRow } from './distributionHelpers';

  interface Props {
    rows: DistributionPickRow[];
    editingLineIdx: number | null;
    itemMap: Map<string, ItemSummaryRecord>;
    getAvailableBalance: (itemId: string) => string | null;
    isLoadingBatch: (itemId: string) => boolean;
    onEditRow: (idx: number) => void;
    onRemoveRow: (idx: number) => void;
  }

  let {
    rows = [],
    editingLineIdx = null,
    itemMap,
    getAvailableBalance,
    isLoadingBatch,
    onEditRow,
    onRemoveRow,
  }: Props = $props();
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  tabindex="0"
  role="region"
  aria-label="Tabel Daftar Item Distribusi"
  class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-72 bg-white dark:bg-[#1e1f20]"
>
  <table class="w-full text-xs text-left border-collapse">
    <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
      <tr>
        <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap w-10">#</th>
        <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">Item Katalog</th>
        <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">Batch &amp; ED</th>
        <th scope="col" class="px-3 py-2.5 font-semibold text-right whitespace-nowrap">Stok Asal</th>
        <th scope="col" class="px-3 py-2.5 font-semibold text-right whitespace-nowrap">Qty Kirim</th>
        <th scope="col" class="px-3 py-2.5 font-semibold text-right whitespace-nowrap">Aksi</th>
      </tr>
    </thead>
    <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
      {#if rows.length === 0}
        <tr>
          <td colspan="6" class="px-4 py-8 text-center text-[#747775]">
            Belum ada item distribusi. Klik <strong>Tambah Item</strong> atau <strong>Quick Picks</strong> untuk menambahkan.
          </td>
        </tr>
      {:else}
        {#each rows as row, idx (row.item_id + '-' + row.batch_key + '-' + idx)}
          {@const selectedItem = itemMap.get(row.item_id)}
          {@const baseUnit = selectedItem?.base_unit?.unit_name || selectedItem?.base_unit_name || 'Base'}
          {@const avail = row.item_id ? getAvailableBalance(row.item_id) : null}
          <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70 {editingLineIdx === idx ? 'bg-[#e8f0fe]/50 dark:bg-[#0b57d0]/15' : ''}">
            <td class="px-3 py-2.5 font-mono text-[#747775] whitespace-nowrap">{idx + 1}</td>
            <td class="px-3 py-2.5 min-w-[210px]">
              <div class="flex items-center gap-1.5 flex-wrap">
                {#if selectedItem?.code}
                  <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{selectedItem.code}</span>
                {/if}
                <span class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
                  {selectedItem?.name || row.item_id}
                </span>
                {#if selectedItem?.product_line?.name}
                  <span class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                    {selectedItem.product_line.name}
                  </span>
                {/if}
              </div>
              {#if row.notes}
                <div class="text-[11px] text-[#747775] mt-0.5">Catatan: {row.notes}</div>
              {/if}
            </td>
            <td class="px-3 py-2.5 whitespace-nowrap">
              {#if row.batch_number}
                <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{row.batch_number}</div>
                <div class="text-[10px] font-mono text-[#747775]">ED: {row.expired_date}</div>
              {:else}
                <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/25 dark:text-[#a8c7fa]">
                  <Sparkles class="w-3 h-3" />
                  Auto FEFO
                </span>
              {/if}
            </td>
            <td class="px-3 py-2.5 text-right font-mono whitespace-nowrap text-[#444746] dark:text-[#c4c7c5]">
              {#if isLoadingBatch(row.item_id)}
                ...
              {:else if avail !== null}
                {avail}
              {:else}
                -
              {/if}
            </td>
            <td class="px-3 py-2.5 text-right whitespace-nowrap font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              {fmtDistQty(row.dispatched_qty)}
              <span class="font-sans font-normal text-[#444746] dark:text-[#c4c7c5] ml-1">{baseUnit}</span>
            </td>
            <td class="px-3 py-2.5 text-right whitespace-nowrap">
              <div class="inline-flex items-center gap-1">
                <button
                  type="button"
                  class="p-1.5 rounded-lg text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#e8f0fe] dark:hover:bg-[#0b57d0]/20 cursor-pointer"
                  aria-label="Edit picking baris {idx + 1}"
                  onclick={() => onEditRow(idx)}
                >
                  <Pencil class="w-3.5 h-3.5" />
                </button>
                <button
                  type="button"
                  class="p-1.5 rounded-lg text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/50 cursor-pointer"
                  aria-label="Hapus baris {idx + 1}"
                  onclick={() => onRemoveRow(idx)}
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </div>
            </td>
          </tr>
        {/each}
      {/if}
    </tbody>
  </table>
</div>
