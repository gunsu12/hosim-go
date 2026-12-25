<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Boxes,
    Search,
    RefreshCw,
    AlertTriangle,
    SlidersHorizontal,
    Layers,
    History,
    ShoppingCart,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listStorages,
    listBalances,
    getBalanceById,
    listMovements,
    updateThreshold,
  } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import type {
    StorageRecord,
    StockBalanceRecord,
    StockBalanceDetailRecord,
    StockMovementRecord,
    MovementType,
    DecimalValue,
  } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    onNavigate?: (navId: string) => void;
  }

  let { onNavigate }: Props = $props();

  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let balances = $state<StockBalanceRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(1);
  let page = $state(1);
  const limit = 20;

  let filterStorageId = $state('');
  let filterItemId = $state('');
  let filterLowStockOnly = $state(false);
  let itemSearch = $state('');

  let isLoading = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');
  let balancesReqSeq = 0;
  let detailReqSeq = 0;
  let movementReqSeq = 0;
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  // Detail modal (Batch FEFO & Kartu Stok Ledger)
  let detailModalOpen = $state(false);
  let detailTab = $state<'batches' | 'movements'>('batches');
  let selectedBalance = $state<StockBalanceDetailRecord | null>(null);
  let movements = $state<StockMovementRecord[]>([]);
  let movementTotal = $state(0);
  let movementFilter = $state<MovementType | ''>('');
  let isDetailLoading = $state(false);

  // Threshold modal
  let thresholdModalOpen = $state(false);
  let thresholdTarget = $state<StockBalanceRecord | null>(null);
  let minStockInput = $state('0');
  let maxStockInput = $state('0');
  let isSavingThreshold = $state(false);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((it) => [it.id, it])));

  const filteredItemOptions = $derived.by(() => {
    const q = itemSearch.trim().toLowerCase();
    if (!q) return catalogItems;
    return catalogItems.filter(
      (i) => i.code.toLowerCase().includes(q) || i.name.toLowerCase().includes(q),
    );
  });

  const lowStockCount = $derived(balances.filter((b) => b.is_low_stock).length);
  const totalReserved = $derived(
    balances.reduce((acc, b) => acc + toNum(b.reserved_quantity), 0),
  );

  function toNum(v: DecimalValue | undefined | null): number {
    if (v === undefined || v === null || v === '') return 0;
    const n = Number(v);
    return Number.isFinite(n) ? n : 0;
  }

  function fmtQty(v: DecimalValue | undefined | null): string {
    return toNum(v).toLocaleString('id-ID', { maximumFractionDigits: 4 });
  }

  function fmtIDR(v: DecimalValue | undefined | null): string {
    return new Intl.NumberFormat('id-ID', {
      style: 'currency',
      currency: 'IDR',
      maximumFractionDigits: 2,
    }).format(toNum(v));
  }

  function fmtDate(iso?: string): string {
    if (!iso) return '-';
    return iso.slice(0, 10);
  }

  function storageLabel(id: string): string {
    const s = storageMap.get(id);
    return s ? `${s.name} (${s.storage_type})` : id;
  }

  function itemLabel(id: string): string {
    const it = itemMap.get(id);
    return it ? `${it.code} — ${it.name}` : id;
  }

  async function loadLookups() {
    try {
      const [stRes, itRes] = await Promise.all([
        listStorages(),
        getItems({ limit: 500, is_active: true }),
      ]);
      storages = stRes;
      catalogItems = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat referensi gudang/item';
    }
  }

  async function fetchBalances() {
    const seq = ++balancesReqSeq;
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listBalances({
        storage_id: filterStorageId || undefined,
        item_id: filterItemId || undefined,
        is_low_stock: filterLowStockOnly ? true : undefined,
        page,
        limit,
      });
      if (seq !== balancesReqSeq) return;
      balances = res.data;
      totalItems = res.meta.total_items;
      totalPages = Math.max(1, res.meta.total_pages || 1);
    } catch (e) {
      if (seq !== balancesReqSeq) return;
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat saldo stok';
    } finally {
      if (seq === balancesReqSeq) {
        isLoading = false;
      }
    }
  }

  async function openDetail(bal: StockBalanceRecord, tab: 'batches' | 'movements' = 'batches') {
    const seq = ++detailReqSeq;
    detailTab = tab;
    detailModalOpen = true;
    isDetailLoading = true;
    movementFilter = '';
    try {
      const [detail, movRes] = await Promise.all([
        getBalanceById(bal.id),
        listMovements(bal.id, { page: 1, limit: 50 }),
      ]);
      if (seq !== detailReqSeq) return;
      selectedBalance = detail;
      movements = movRes.data;
      movementTotal = movRes.meta.total_items;
    } catch (e) {
      if (seq !== detailReqSeq) return;
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail saldo stok';
    } finally {
      if (seq === detailReqSeq) {
        isDetailLoading = false;
      }
    }
  }

  async function reloadMovements() {
    if (!selectedBalance) return;
    const seq = ++movementReqSeq;
    isDetailLoading = true;
    try {
      const movRes = await listMovements(selectedBalance.id, {
        movement_type: movementFilter || undefined,
        page: 1,
        limit: 50,
      });
      if (seq !== movementReqSeq) return;
      movements = movRes.data;
      movementTotal = movRes.meta.total_items;
    } catch (e) {
      if (seq !== movementReqSeq) return;
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat kartu stok';
    } finally {
      if (seq === movementReqSeq) {
        isDetailLoading = false;
      }
    }
  }

  function openThresholdModal(bal: StockBalanceRecord) {
    thresholdTarget = bal;
    minStockInput = String(toNum(bal.min_stock));
    maxStockInput = String(toNum(bal.max_stock));
    thresholdModalOpen = true;
  }

  async function handleSaveThreshold(e: SubmitEvent) {
    e.preventDefault();
    if (!thresholdTarget) return;
    isSavingThreshold = true;
    errorMsg = '';
    try {
      await updateThreshold(thresholdTarget.id, {
        min_stock: minStockInput || '0',
        max_stock: maxStockInput || '0',
      });
      thresholdModalOpen = false;
      successMsg = 'Batas stok minimum & maksimum berhasil diperbarui.';
      if (successTimer) clearTimeout(successTimer);
      successTimer = setTimeout(() => {
        successMsg = '';
        successTimer = null;
      }, 3500);
      await fetchBalances();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memperbarui threshold';
    } finally {
      isSavingThreshold = false;
    }
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchBalances();
    })();
    return () => {
      if (successTimer) clearTimeout(successTimer);
    };
  });
</script>

<div class="flex flex-col gap-5">
  <!-- Header -->
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-amber-100 dark:bg-amber-950/50 text-amber-700 dark:text-amber-300 flex items-center justify-center shrink-0">
        <Boxes class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Saldo Stok & Batch FEFO
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Monitoring stok fisik, alokasi terbooking, tanggal kedaluwarsa (FEFO), dan buku besar kartu stok per depo.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      {#if auth.hasPermission('procurement:requisition:create') && onNavigate}
        <M3Button
          variant="tonal"
          size="sm"
          onclick={() => onNavigate?.('procurement-requisitions')}
        >
          <ShoppingCart class="w-4 h-4" />
          <span>Buat Usulan PR</span>
        </M3Button>
      {/if}
      <M3Button variant="outlined" size="sm" onclick={fetchBalances} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
    </div>
  </div>

  <!-- Summary Cards -->
  <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
    <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
      <div class="text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5]">Total SKU Saldo (Terfilter)</div>
      <div class="text-2xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3] mt-1 tabular-nums">{totalItems}</div>
    </div>
    <div class="p-4 rounded-2xl bg-amber-50/70 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60">
      <div class="text-[11px] font-semibold text-amber-800 dark:text-amber-300">Peringatan Stok Menipis (Halaman Ini)</div>
      <div class="text-2xl font-bold text-amber-700 dark:text-amber-300 mt-1 tabular-nums">{lowStockCount}</div>
    </div>
    <div class="p-4 rounded-2xl bg-blue-50/70 dark:bg-blue-950/30 border border-blue-200 dark:border-blue-800/60">
      <div class="text-[11px] font-semibold text-blue-800 dark:text-blue-300">Total Kuantitas Terbooking</div>
      <div class="text-2xl font-bold text-[#0b57d0] dark:text-[#a8c7fa] mt-1 tabular-nums">{fmtQty(totalReserved)}</div>
    </div>
  </div>

  {#if successMsg}
    <div class="p-3 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <!-- Filter Bar -->
  <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-4 gap-3 items-end">
    <div>
      <label for="inv-filter-storage" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
        Gudang / Depo
      </label>
      <select
        id="inv-filter-storage"
        bind:value={filterStorageId}
        onchange={() => { page = 1; fetchBalances(); }}
        class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
      >
        <option value="">Semua Gudang & Depo</option>
        {#each storages as st (st.id)}
          <option value={st.id}>{st.name} ({st.storage_type})</option>
        {/each}
      </select>
    </div>

    <div>
      <label for="inv-filter-item-search" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
        Cari Item Katalog
      </label>
      <div class="relative flex items-center">
        <Search class="w-3.5 h-3.5 text-[#747775] absolute left-3 pointer-events-none" />
        <input
          id="inv-filter-item-search"
          type="text"
          bind:value={itemSearch}
          placeholder="Filter kode / nama item..."
          class="w-full h-9 pl-8 pr-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
        />
      </div>
    </div>

    <div>
      <label for="inv-filter-item" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
        Item Spesifik
      </label>
      <select
        id="inv-filter-item"
        bind:value={filterItemId}
        onchange={() => { page = 1; fetchBalances(); }}
        class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
      >
        <option value="">Semua Item ({filteredItemOptions.length})</option>
        {#each filteredItemOptions as it (it.id)}
          <option value={it.id}>{it.code} — {it.name}</option>
        {/each}
      </select>
    </div>

    <div class="flex items-center justify-between gap-2 h-9">
      <label class="inline-flex items-center gap-2 text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] cursor-pointer select-none">
        <input
          type="checkbox"
          bind:checked={filterLowStockOnly}
          onchange={() => { page = 1; fetchBalances(); }}
          class="rounded border-[#747775] text-[#0b57d0]"
        />
        <span>Hanya Stok Menipis</span>
      </label>
    </div>
  </div>

  <!-- Responsive Accessible Table -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    tabindex="0"
    role="region"
    aria-label="Tabel saldo stok persediaan"
    class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]"
  >
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
        <tr>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Gudang / Depo</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Item (Base Unit)</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Fisik</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Terbooking</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Tersedia</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Min / Max</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Status</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr>
            <td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat data saldo stok...</td>
          </tr>
        {:else if balances.length === 0}
          <tr>
            <td colspan="8" class="px-4 py-10 text-center text-[#747775]">
              Belum ada data saldo stok. Penerimaan barang melalui GRN di modul Pengadaan akan otomatis membentuk saldo stok.
            </td>
          </tr>
        {:else}
          {#each balances as bal (bal.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70 transition-colors">
              <td class="px-4 py-3 font-medium text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">
                {storageLabel(bal.storage_id)}
                {#if storageMap.get(bal.storage_id)?.storage_type === 'virtual'}
                  <span class="ml-1.5 px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-indigo-100 text-indigo-800 dark:bg-indigo-950/60 dark:text-indigo-300">
                    Transit Virtual
                  </span>
                {/if}
              </td>
              <td class="px-4 py-3 text-[#1f1f1f] dark:text-[#e3e3e3]">
                {itemLabel(bal.item_id)}
              </td>
              <td class="px-4 py-3 text-right font-mono tabular-nums whitespace-nowrap">
                {fmtQty(bal.quantity)}
              </td>
              <td class="px-4 py-3 text-right font-mono tabular-nums text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">
                {fmtQty(bal.reserved_quantity)}
              </td>
              <td class="px-4 py-3 text-right font-mono font-bold tabular-nums text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">
                {fmtQty(bal.available_quantity)}
              </td>
              <td class="px-4 py-3 text-right font-mono tabular-nums text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">
                {fmtQty(bal.min_stock)} / {fmtQty(bal.max_stock)}
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                {#if bal.is_low_stock}
                  <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                    <AlertTriangle class="w-3 h-3" />
                    Menipis
                  </span>
                {:else}
                  <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                    Aman
                  </span>
                {/if}
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button
                    type="button"
                    onclick={() => openDetail(bal, 'batches')}
                    class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] dark:bg-[#0b57d0]/25 text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#d3e3fd] font-semibold cursor-pointer inline-flex items-center gap-1"
                  >
                    <Layers class="w-3.5 h-3.5" />
                    <span>Batch & Kartu</span>
                  </button>
                  {#if auth.hasPermission('inventory:manage')}
                    <button
                      type="button"
                      onclick={() => openThresholdModal(bal)}
                      class="px-2.5 py-1 rounded-lg border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] font-medium cursor-pointer inline-flex items-center gap-1"
                    >
                      <SlidersHorizontal class="w-3.5 h-3.5" />
                      <span>Min/Max</span>
                    </button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <!-- Pagination -->
  <div class="flex items-center justify-between text-xs text-[#444746] dark:text-[#c4c7c5]">
    <span>Halaman {page} dari {totalPages} (Total {totalItems} baris)</span>
    <div class="flex items-center gap-1.5">
      <M3Button
        variant="outlined"
        size="sm"
        disabled={page <= 1}
        onclick={() => { page = Math.max(1, page - 1); fetchBalances(); }}
      >
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button
        variant="outlined"
        size="sm"
        disabled={page >= totalPages}
        onclick={() => { page = Math.min(totalPages, page + 1); fetchBalances(); }}
      >
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Detail Batch FEFO & Kartu Stok -->
<M3Modal
  isOpen={detailModalOpen}
  title={selectedBalance ? `Detail Stok — ${itemLabel(selectedBalance.item_id)}` : 'Detail Stok'}
  subtitle={selectedBalance ? `Lokasi: ${storageLabel(selectedBalance.storage_id)}` : ''}
  size="4xl"
  icon={Layers}
  onClose={() => (detailModalOpen = false)}
>
  {#if selectedBalance}
    <div class="flex flex-col gap-4">
      <div class="grid grid-cols-3 gap-3 text-xs">
        <div class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <div class="text-[#747775]">Fisik</div>
          <div class="text-base font-bold font-mono tabular-nums mt-0.5">{fmtQty(selectedBalance.quantity)}</div>
        </div>
        <div class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <div class="text-[#747775]">Terbooking</div>
          <div class="text-base font-bold font-mono tabular-nums mt-0.5">{fmtQty(selectedBalance.reserved_quantity)}</div>
        </div>
        <div class="p-3 rounded-xl bg-[#e8f0fe] dark:bg-[#0b57d0]/20 border border-[#d3e3fd] dark:border-[#0b57d0]/40">
          <div class="text-[#0b57d0] dark:text-[#a8c7fa]">Tersedia Bebas</div>
          <div class="text-base font-bold font-mono tabular-nums text-[#0b57d0] dark:text-[#a8c7fa] mt-0.5">{fmtQty(selectedBalance.available_quantity)}</div>
        </div>
      </div>

      <div class="flex items-center gap-2 border-b border-[#e1e5ea] dark:border-[#353738] pb-2">
        <button
          type="button"
          onclick={() => (detailTab = 'batches')}
          class="px-3 py-1.5 rounded-full text-xs font-semibold cursor-pointer inline-flex items-center gap-1.5 {detailTab === 'batches' ? 'bg-[#0b57d0] text-white' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        >
          <Layers class="w-3.5 h-3.5" />
          <span>Batch Aktif FEFO ({selectedBalance.batches?.length || 0})</span>
        </button>
        <button
          type="button"
          onclick={() => (detailTab = 'movements')}
          class="px-3 py-1.5 rounded-full text-xs font-semibold cursor-pointer inline-flex items-center gap-1.5 {detailTab === 'movements' ? 'bg-[#0b57d0] text-white' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        >
          <History class="w-3.5 h-3.5" />
          <span>Kartu Stok Ledger ({movementTotal})</span>
        </button>
      </div>

      {#if detailTab === 'batches'}
        <div class="overflow-auto max-h-72 rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
          <table class="w-full text-xs text-left border-collapse">
            <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
              <tr>
                <th class="px-3 py-2 font-semibold">No. Batch</th>
                <th class="px-3 py-2 font-semibold">Tanggal ED</th>
                <th class="px-3 py-2 font-semibold text-right">Sisa Qty</th>
                <th class="px-3 py-2 font-semibold text-right">HNA / Base</th>
                <th class="px-3 py-2 font-semibold text-right">HPP / Base</th>
                <th class="px-3 py-2 font-semibold">Status</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
              {#if !selectedBalance.batches || selectedBalance.batches.length === 0}
                <tr>
                  <td colspan="6" class="px-3 py-6 text-center text-[#747775]">Tidak ada batch aktif bersaldo &gt; 0.</td>
                </tr>
              {:else}
                {#each selectedBalance.batches as b (b.id)}
                  <tr>
                    <td class="px-3 py-2 font-mono font-semibold">{b.batch_number}</td>
                    <td class="px-3 py-2 font-mono">{fmtDate(b.expired_date)}</td>
                    <td class="px-3 py-2 text-right font-mono tabular-nums">{fmtQty(b.quantity)}</td>
                    <td class="px-3 py-2 text-right font-mono tabular-nums">{fmtIDR(b.hna)}</td>
                    <td class="px-3 py-2 text-right font-mono tabular-nums">{fmtIDR(b.purchase_price)}</td>
                    <td class="px-3 py-2">
                      <span class="px-2 py-0.5 rounded-full text-[10px] font-semibold {b.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-rose-100 text-rose-800'}">
                        {b.is_active ? 'Aktif' : 'Karantina'}
                      </span>
                    </td>
                  </tr>
                {/each}
              {/if}
            </tbody>
          </table>
        </div>
      {:else}
        <div class="flex items-center justify-between gap-2">
          <select
            bind:value={movementFilter}
            onchange={reloadMovements}
            class="h-8 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs"
          >
            <option value="">Semua Jenis Mutasi</option>
            <option value="PURCHASE_RECEIPT">Penerimaan Pengadaan</option>
            <option value="PURCHASE_RETURN">Retur Pembelian</option>
            <option value="TRANSFER_IN">Transfer Masuk</option>
            <option value="TRANSFER_OUT">Transfer Keluar</option>
            <option value="DISTRIBUTION_OUT">Distribusi Keluar (ke Transit)</option>
            <option value="DISTRIBUTION_TRANSIT_IN">Masuk Transit Virtual</option>
            <option value="DISTRIBUTION_TRANSIT_OUT">Keluar Transit Virtual</option>
            <option value="DISTRIBUTION_IN">Distribusi Diterima (Masuk Unit)</option>
            <option value="DISTRIBUTION_RETURN_IN">Pengembalian Selisih/Tolak Distribusi</option>
            <option value="DISPENSE">Dispensing Pasien</option>
            <option value="OPNAME_ADJUSTMENT">Stok Opname</option>
          </select>
        </div>
        <div class="overflow-auto max-h-72 rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
          <table class="w-full text-xs text-left border-collapse">
            <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
              <tr>
                <th class="px-3 py-2 font-semibold">Waktu</th>
                <th class="px-3 py-2 font-semibold">Tipe Mutasi</th>
                <th class="px-3 py-2 font-semibold text-right">Mutasi</th>
                <th class="px-3 py-2 font-semibold text-right">Sebelum → Sesudah</th>
                <th class="px-3 py-2 font-semibold">Referensi</th>
                <th class="px-3 py-2 font-semibold">Petugas</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
              {#if isDetailLoading}
                <tr><td colspan="6" class="px-3 py-6 text-center text-[#747775]">Memuat kartu stok...</td></tr>
              {:else if movements.length === 0}
                <tr><td colspan="6" class="px-3 py-6 text-center text-[#747775]">Belum ada riwayat mutasi.</td></tr>
              {:else}
                {#each movements as m (m.id)}
                  {@const qtyNum = toNum(m.quantity)}
                  <tr>
                    <td class="px-3 py-2 font-mono whitespace-nowrap">{m.created_at.slice(0, 16).replace('T', ' ')}</td>
                    <td class="px-3 py-2 font-semibold">{m.movement_type}</td>
                    <td class="px-3 py-2 text-right font-mono font-bold tabular-nums {qtyNum >= 0 ? 'text-emerald-700' : 'text-rose-700'}">
                      {qtyNum >= 0 ? `+${fmtQty(m.quantity)}` : fmtQty(m.quantity)}
                    </td>
                    <td class="px-3 py-2 text-right font-mono tabular-nums whitespace-nowrap">
                      {fmtQty(m.balance_before)} → {fmtQty(m.balance_after)}
                    </td>
                    <td class="px-3 py-2 text-[#444746] dark:text-[#c4c7c5]">
                      <span class="font-semibold">{m.reference_type}</span>
                      {#if m.notes}
                        <div class="text-[11px] text-[#747775]">{m.notes}</div>
                      {/if}
                    </td>
                    <td class="px-3 py-2">{m.created_by}</td>
                  </tr>
                {/each}
              {/if}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {/if}
</M3Modal>

<!-- Modal Atur Min/Max Stock -->
<M3Modal
  isOpen={thresholdModalOpen}
  title="Atur Batas Stok Minimum & Maksimum"
  subtitle={thresholdTarget ? `${storageLabel(thresholdTarget.storage_id)} • ${itemLabel(thresholdTarget.item_id)}` : ''}
  size="md"
  icon={SlidersHorizontal}
  onsubmit={handleSaveThreshold}
  onClose={() => (thresholdModalOpen = false)}
>
  <div class="flex flex-col gap-3">
    <div>
      <label for="min-stock-input" class="block font-semibold mb-1">Stok Minimum (Reorder Point)</label>
      <input
        id="min-stock-input"
        type="number"
        step="0.0001"
        min="0"
        bind:value={minStockInput}
        required
        class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      />
    </div>
    <div>
      <label for="max-stock-input" class="block font-semibold mb-1">Kapasitas Maksimum (0 = tanpa batas)</label>
      <input
        id="max-stock-input"
        type="number"
        step="0.0001"
        min="0"
        bind:value={maxStockInput}
        required
        class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      />
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (thresholdModalOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSavingThreshold}>
      {isSavingThreshold ? 'Menyimpan...' : 'Simpan Batas Stok'}
    </M3Button>
  {/snippet}
</M3Modal>
