<script lang="ts">
  import { onMount } from 'svelte';
  import { ArrowLeftRight, CheckCircle, AlertTriangle } from '@lucide/svelte';
  import { listStorages, transferStock } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Card from '$lib/components/m3/M3Card.svelte';
  import TransferRequestsTab from './components/TransferRequestsTab.svelte';
  import { createIdempotencyKey } from '$lib/components/procurement/utils';
  import type { StorageRecord, TransferStockResult } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let storages = $state<StorageRecord[]>([]);
  let items = $state<ItemSummaryRecord[]>([]);
  let activeTab = $state<'direct' | 'requests'>('direct');

  let fromStorageId = $state('');
  let toStorageId = $state('');
  let itemId = $state('');
  let quantity = $state('');
  let notes = $state('');
  let isSubmitting = $state(false);
  let errorMsg = $state('');
  let lastResult = $state<TransferStockResult | null>(null);
  let pendingIdemKey = '';
  let lastPayloadSig = '';

  const receivableItems = $derived(
    items.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'),
  );

  function fmtQty(v: string | number | undefined): string {
    return Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });
  }

  function storageName(id: string): string {
    return storages.find((s) => s.id === id)?.name || id;
  }

  onMount(async () => {
    try {
      const [stList, itRes] = await Promise.all([
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500, is_active: true }),
      ]);
      storages = stList;
      items = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat referensi gudang/item';
    }
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    errorMsg = '';
    lastResult = null;

    if (!fromStorageId || !toStorageId || !itemId || !quantity) {
      errorMsg = 'Gudang asal, gudang tujuan, item, dan kuantitas wajib diisi.';
      return;
    }
    if (fromStorageId === toStorageId) {
      errorMsg = 'Gudang asal dan gudang tujuan tidak boleh sama.';
      return;
    }
    if (Number(quantity) <= 0) {
      errorMsg = 'Kuantitas transfer harus lebih besar dari nol.';
      return;
    }

    isSubmitting = true;
    const sig = JSON.stringify({
      fromStorageId,
      toStorageId,
      itemId,
      quantity,
      notes: notes.trim(),
    });
    if (!pendingIdemKey || sig !== lastPayloadSig) {
      pendingIdemKey = createIdempotencyKey('trf');
      lastPayloadSig = sig;
    }
    try {
      lastResult = await transferStock({
        from_storage_id: fromStorageId,
        to_storage_id: toStorageId,
        item_id: itemId,
        quantity,
        idempotency_key: pendingIdemKey,
        notes: notes.trim() || undefined,
      });
      pendingIdemKey = '';
      lastPayloadSig = '';
      quantity = '';
      notes = '';
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memproses mutasi stok';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<div class="flex flex-col gap-5 w-full max-w-6xl">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-amber-100 dark:bg-amber-950/50 text-amber-700 dark:text-amber-300 flex items-center justify-center shrink-0">
        <ArrowLeftRight class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Mutasi Stok Antar-Depo (FEFO)
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Distribusi stok dari gudang utama ke depo pelayanan secara langsung atau melalui permintaan & persetujuan.
        </p>
      </div>
    </div>
    <div class="flex items-center gap-1.5">
      <button
        type="button"
        class="px-3.5 h-9 rounded-full text-xs font-semibold cursor-pointer {activeTab === 'direct' ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        onclick={() => (activeTab = 'direct')}
      >
        Transfer Langsung
      </button>
      <button
        type="button"
        class="px-3.5 h-9 rounded-full text-xs font-semibold cursor-pointer {activeTab === 'requests' ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        onclick={() => (activeTab = 'requests')}
      >
        Permintaan Mutasi Depo
      </button>
    </div>
  </div>

  {#if activeTab === 'requests'}
    <TransferRequestsTab {storages} catalogItems={items} />
  {:else}

  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  {#if lastResult}
    <div class="p-4 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-900 dark:text-emerald-200 text-xs flex flex-col gap-2">
      <div class="flex items-center gap-2 font-bold">
        <CheckCircle class="w-4 h-4 text-emerald-600" />
        <span>Mutasi stok sebesar {fmtQty(lastResult.quantity)} base unit berhasil diproses!</span>
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-[11px]">
        <div class="p-2.5 rounded-xl bg-white/80 dark:bg-[#1e1f20]/80 border border-emerald-200/70">
          <div class="font-semibold">Asal: {storageName(lastResult.from_storage_id)}</div>
          <div class="font-mono mt-0.5">
            Saldo: {fmtQty(lastResult.from_balance_before)} → <strong>{fmtQty(lastResult.from_balance_after)}</strong>
          </div>
        </div>
        <div class="p-2.5 rounded-xl bg-white/80 dark:bg-[#1e1f20]/80 border border-emerald-200/70">
          <div class="font-semibold">Tujuan: {storageName(lastResult.to_storage_id)}</div>
          <div class="font-mono mt-0.5">
            Saldo: {fmtQty(lastResult.to_balance_before)} → <strong>{fmtQty(lastResult.to_balance_after)}</strong>
          </div>
        </div>
      </div>
    </div>
  {/if}

  <M3Card class="p-5">
    <form onsubmit={handleSubmit} class="flex flex-col gap-4 text-xs">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label for="trf-from" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
            Gudang / Depo Asal <span class="text-rose-600">*</span>
          </label>
          <select
            id="trf-from"
            bind:value={fromStorageId}
            required
            class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
          >
            <option value="">-- Pilih Gudang Asal --</option>
            {#each storages as st (st.id)}
              <option value={st.id}>{st.name} ({st.storage_type})</option>
            {/each}
          </select>
        </div>

        <div>
          <label for="trf-to" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
            Gudang / Depo Tujuan <span class="text-rose-600">*</span>
          </label>
          <select
            id="trf-to"
            bind:value={toStorageId}
            required
            class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
          >
            <option value="">-- Pilih Gudang Tujuan --</option>
            {#each storages as st (st.id)}
              <option value={st.id}>{st.name} ({st.storage_type})</option>
            {/each}
          </select>
        </div>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div class="sm:col-span-2">
          <label for="trf-item" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
            Item Obat / BMHP <span class="text-rose-600">*</span>
          </label>
          <select
            id="trf-item"
            bind:value={itemId}
            required
            class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
          >
            <option value="">-- Pilih Item Katalog --</option>
            {#each receivableItems as it (it.id)}
              <option value={it.id}>{it.code} — {it.name} ({it.base_unit?.unit_name || 'Base'})</option>
            {/each}
          </select>
        </div>

        <div>
          <label for="trf-qty" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
            Kuantitas (Base Unit) <span class="text-rose-600">*</span>
          </label>
          <input
            id="trf-qty"
            type="number"
            step="0.0001"
            min="0.0001"
            bind:value={quantity}
            required
            placeholder="0"
            class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono"
          />
        </div>
      </div>

      <div>
        <label for="trf-notes" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Catatan Mutasi
        </label>
        <input
          id="trf-notes"
          type="text"
          bind:value={notes}
          placeholder="Misal: Permintaan rutin depo IGD shift pagi"
          class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
        />
      </div>

      <div class="flex justify-end pt-2">
        <M3Button type="submit" disabled={isSubmitting}>
          <ArrowLeftRight class="w-4 h-4" />
          <span>{isSubmitting ? 'Memproses...' : 'Eksekusi Transfer Stok'}</span>
        </M3Button>
      </div>
    </form>
  </M3Card>
  {/if}
</div>
