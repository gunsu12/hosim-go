<script lang="ts">
  import { AlertTriangle, Check, Search, X } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import type { StockBalanceRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';
  import {
    fmtDistQty,
    type DistributionPickRow,
    type ItemLocationScope,
  } from './distributionHelpers';

  interface Props {
    editingLineIdx: number | null;
    draft: DistributionPickRow;
    selectedItem?: ItemSummaryRecord;
    draftBalance?: StockBalanceRecord;
    itemLocationScope: ItemLocationScope;
    requestRemaining?: number | null;
    batchOptions: Array<{ value: string; label: string }>;
    availableBalanceLabel: string | null;
    isLoadingBatch: boolean;
    errorMsg: string;
    onOpenItemLookup: () => void;
    onBatchChange: (val: string) => void;
    onSave: () => void;
    onCancel: () => void;
  }

  let {
    editingLineIdx = null,
    draft = $bindable(),
    selectedItem,
    draftBalance,
    itemLocationScope = 'all',
    requestRemaining = null,
    batchOptions = [],
    availableBalanceLabel = null,
    isLoadingBatch = false,
    errorMsg = '',
    onOpenItemLookup,
    onBatchChange,
    onSave,
    onCancel,
  }: Props = $props();
</script>

<div class="mb-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#0b57d0]/30 dark:border-[#a8c7fa]/30 p-3.5 space-y-3 shadow-xs">
  <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
    <div class="flex items-center gap-2">
      <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
        {editingLineIdx !== null ? `Edit Baris #${editingLineIdx + 1}` : 'Tambah Baris Picking'}
      </span>
      {#if selectedItem?.item_type}
        <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
          {selectedItem.item_type}
        </span>
      {/if}
    </div>
    <button
      type="button"
      aria-label="Tutup panel picking"
      onclick={onCancel}
      class="p-1 rounded-lg text-[#747775] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3] hover:bg-[#e1e5ea]/60 dark:hover:bg-[#353738] cursor-pointer"
    >
      <X class="w-4 h-4" />
    </button>
  </div>

  {#if errorMsg}
    <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
    <div class="sm:col-span-5">
      <label for="dst-draft-item-trigger" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
        Item Katalog <span class="text-rose-600">*</span>
      </label>
      <button
        type="button"
        id="dst-draft-item-trigger"
        onclick={onOpenItemLookup}
        class="w-full h-10 px-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] dark:hover:border-[#a8c7fa] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:ring-2 focus:ring-[#0b57d0]/20 dark:focus:ring-[#a8c7fa]/20 text-xs font-semibold text-left flex items-center justify-between gap-2 cursor-pointer transition-all"
      >
        <div class="flex items-center gap-2 min-w-0 flex-1">
          {#if selectedItem}
            <span class="px-2 py-0.5 rounded-md text-[10px] font-mono font-semibold bg-[#e8f0fe] dark:bg-[#1e2738] text-[#0b57d0] dark:text-[#a8c7fa] shrink-0">
              {selectedItem.code}
            </span>
            <span class="text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
              {selectedItem.name}
            </span>
            {#if draftBalance}
              <span class="px-1.5 py-0.5 rounded-md text-[10px] font-mono font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 shrink-0">
                {itemLocationScope === 'from'
                  ? `Asal: ${fmtDistQty(draftBalance.available_quantity)}`
                  : `Tujuan: ${fmtDistQty(draftBalance.quantity)}`}
              </span>
            {/if}
          {:else}
            <span class="text-[#747775] dark:text-[#8e918f] font-normal truncate">
              Klik untuk cari &amp; pilih item...
            </span>
          {/if}
        </div>
        <Search class="w-4 h-4 text-[#747775] dark:text-[#8e918f] shrink-0" />
      </button>
    </div>

    <div class="sm:col-span-5">
      <label for="dst-draft-batch" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
        Pilih Batch &amp; ED
      </label>
      <M3Select
        id="dst-draft-batch"
        options={batchOptions}
        value={draft.batch_key}
        disabled={!draft.item_id}
        placeholder="Auto FEFO"
        onchange={onBatchChange}
      />
      {#if draft.item_id}
        <p class="text-[11px] text-[#747775] dark:text-[#9aa0a6] mt-1">
          {#if isLoadingBatch}
            Memuat batch tersedia...
          {:else if availableBalanceLabel !== null}
            Stok bebas gudang asal: <strong class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{availableBalanceLabel}</strong>
          {/if}
        </p>
      {/if}
    </div>

    <div class="sm:col-span-2">
      <label for="dst-draft-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
        Qty Kirim <span class="text-rose-600">*</span>
      </label>
      <input
        id="dst-draft-qty"
        type="number"
        step="0.0001"
        min="0.0001"
        bind:value={draft.dispatched_qty}
        class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono text-right"
      />
      {#if selectedItem?.base_unit?.unit_name || selectedItem?.base_unit_name}
        <p class="text-[11px] text-[#747775] mt-1">
          Satuan: {selectedItem.base_unit?.unit_name || selectedItem.base_unit_name}
          {#if requestRemaining !== null}
            &bull; Sisa PR: {fmtDistQty(requestRemaining)}
          {/if}
        </p>
      {/if}
    </div>
  </div>

  <div>
    <label for="dst-draft-notes" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
      Catatan Baris (Opsional)
    </label>
    <input
      id="dst-draft-notes"
      type="text"
      bind:value={draft.notes}
      placeholder="Catatan picking / instruksi penyimpanan..."
      class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
    />
  </div>

  <div class="flex items-center justify-end gap-2 pt-2.5 border-t border-[#e1e5ea] dark:border-[#353738]">
    <M3Button variant="text" size="sm" type="button" onclick={onCancel}>
      Batal
    </M3Button>
    <M3Button size="sm" type="button" onclick={onSave}>
      <Check class="w-3.5 h-3.5" />
      <span>{editingLineIdx !== null ? 'Simpan Perubahan' : 'Tambahkan Baris'}</span>
    </M3Button>
  </div>
</div>
