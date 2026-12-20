<script lang="ts">
  import { tick, untrack } from 'svelte';
  import {
    ShoppingCart,
    Search,
    RefreshCw,
    Check,
    ChevronLeft,
    ChevronRight,
    Loader2,
  } from '@lucide/svelte';
  import { listPurchaseOrders, listSuppliers } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { PO_STATUS_BADGE, formatIDR } from './poHelpers';
  import type { PORecord, POStatus, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';

  interface Props {
    isOpen: boolean;
    selectedId?: string;
    suppliers?: SupplierRecord[];
    storages?: StorageRecord[];
    allowedStatuses?: POStatus[];
    onSelect: (po: PORecord) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    selectedId = '',
    suppliers = [],
    storages = [],
    allowedStatuses = ['ISSUED', 'PARTIALLY_RECEIVED'],
    onSelect,
    onClose,
  }: Props = $props();

  const LIMIT = 10;

  let search = $state('');
  let statusFilter = $state<POStatus | ''>('');
  let page = $state(1);
  let rows = $state<PORecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(0);
  let isLoading = $state(false);
  let errorMsg = $state('');

  let localSuppliers = $state<SupplierRecord[]>([]);
  let localStorages = $state<StorageRecord[]>([]);
  let lookupsLoaded = $state(false);
  let searchInputEl = $state<HTMLInputElement | null>(null);
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let fetchSeq = 0;
  let wasOpen = false;

  function clearSearchTimer() {
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
  }

  const supplierMap = $derived.by(() => {
    const src = suppliers.length > 0 ? suppliers : localSuppliers;
    return new Map(src.map((s) => [s.id, s]));
  });

  const storageMap = $derived.by(() => {
    const src = storages.length > 0 ? storages : localStorages;
    return new Map(src.map((s) => [s.id, s]));
  });

  async function ensureLookups() {
    const needSuppliers = suppliers.length === 0 && localSuppliers.length === 0;
    const needStorages = storages.length === 0 && localStorages.length === 0;
    if (lookupsLoaded || (!needSuppliers && !needStorages)) return;
    try {
      const [supRes, stList] = await Promise.all([
        needSuppliers ? listSuppliers({ limit: 200 }) : Promise.resolve(null),
        needStorages ? listStorages({ exclude_virtual: true }) : Promise.resolve(null),
      ]);
      if (supRes) localSuppliers = supRes.data || [];
      if (stList) localStorages = stList || [];
      lookupsLoaded = true;
    } catch {
      // Abaikan kegagalan lookup tambahan; tabel tetap menampilkan ID fallback.
    }
  }

  async function fetchData(
    targetPage = page,
    q = search,
    stFilter = statusFilter,
  ) {
    const seq = ++fetchSeq;
    isLoading = true;
    errorMsg = '';
    try {
      const trimmedSearch = q.trim() || undefined;

      const res = await listPurchaseOrders({
        statuses: stFilter ? [stFilter] : allowedStatuses,
        search: trimmedSearch,
        page: targetPage,
        limit: LIMIT,
      });
      if (seq !== fetchSeq) return;
      rows = res.data || [];
      totalItems = res.meta?.total_items ?? rows.length;
      totalPages = res.meta?.total_pages ?? (rows.length > 0 ? 1 : 0);
      page = res.meta?.current_page ?? targetPage;
    } catch (e) {
      if (seq !== fetchSeq) return;
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar Purchase Order';
      rows = [];
      totalItems = 0;
      totalPages = 0;
    } finally {
      if (seq === fetchSeq) {
        isLoading = false;
      }
    }
  }

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        search = '';
        statusFilter = '';
        page = 1;
        void ensureLookups();
        void fetchData(1, '', '');
        tick().then(() => searchInputEl?.focus());
      });
    } else if (!open && wasOpen) {
      clearSearchTimer();
      fetchSeq++;
    }
    wasOpen = open;
    return () => {
      clearSearchTimer();
    };
  });

  function handleSearchInput(val: string) {
    search = val;
    clearSearchTimer();
    searchTimer = setTimeout(() => {
      searchTimer = null;
      page = 1;
      void fetchData(1, search, statusFilter);
    }, 300);
  }

  function handleStatusChange(nextStatus: POStatus | '') {
    clearSearchTimer();
    statusFilter = nextStatus;
    page = 1;
    void fetchData(1, search, nextStatus);
  }

  function goToPage(nextPage: number) {
    if (nextPage < 1 || (totalPages > 0 && nextPage > totalPages)) return;
    clearSearchTimer();
    page = nextPage;
    void fetchData(nextPage, search, statusFilter);
  }
</script>

<M3Modal
  {isOpen}
  title="Cari Purchase Order (PO Siap Terima)"
  subtitle="Pilih PO berstatus ISSUED atau PARTIALLY_RECEIVED untuk memuat item penerimaan."
  size="4xl"
  icon={ShoppingCart}
  zIndexClass="z-[60]"
  closeOnBackdrop={true}
  {onClose}
>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center gap-2">
      <div class="relative flex-1 min-w-[220px]">
        <Search class="w-4 h-4 text-[#747775] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
        <input
          bind:this={searchInputEl}
          type="text"
          value={search}
          oninput={(e) => handleSearchInput((e.currentTarget as HTMLInputElement).value)}
          placeholder="Cari nomor PO (contoh: PO-2026...)..."
          class="w-full h-9 pl-9 pr-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>

      <button
        type="button"
        onclick={() => {
          clearSearchTimer();
          void fetchData(page, search, statusFilter);
        }}
        class="h-9 px-3 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
      >
        <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
        <span>Segarkan</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <span class="text-[11px] font-semibold text-[#747775] mr-1">Status PO:</span>
      <button
        type="button"
        onclick={() => handleStatusChange('')}
        class="px-2.5 py-1 rounded-full text-[11px] font-semibold border transition-colors cursor-pointer {statusFilter === ''
          ? 'bg-[#0b57d0] text-white border-[#0b57d0]'
          : 'bg-white dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738]'}"
      >
        Semua
      </button>
      {#each allowedStatuses as st (st)}
        <button
          type="button"
          onclick={() => handleStatusChange(st)}
          class="px-2.5 py-1 rounded-full text-[11px] font-semibold border transition-colors cursor-pointer {statusFilter === st
            ? 'bg-[#0b57d0] text-white border-[#0b57d0]'
            : 'bg-white dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738]'}"
        >
          {st}
        </button>
      {/each}
    </div>

    {#if errorMsg}
      <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs">
        {errorMsg}
      </div>
    {/if}

    <div class="overflow-auto max-h-80 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] sticky top-0">
          <tr>
            <th class="px-3 py-2.5 font-semibold">No. PO</th>
            <th class="px-3 py-2.5 font-semibold">Pemasok / PBF</th>
            <th class="px-3 py-2.5 font-semibold">Tgl Order &amp; Gudang</th>
            <th class="px-3 py-2.5 font-semibold">Status</th>
            <th class="px-3 py-2.5 font-semibold text-right">Total</th>
            <th class="px-3 py-2.5 font-semibold text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#if isLoading}
            <tr>
              <td colspan="6" class="px-4 py-8 text-center text-[#747775]">
                <span class="inline-flex items-center gap-2">
                  <Loader2 class="w-4 h-4 animate-spin" />
                  <span>Memuat daftar Purchase Order...</span>
                </span>
              </td>
            </tr>
          {:else if rows.length === 0}
            <tr>
              <td colspan="6" class="px-4 py-8 text-center text-[#747775]">
                Tidak ada Purchase Order siap terima yang cocok dengan pencarian.
              </td>
            </tr>
          {:else}
            {#each rows as po (po.id)}
              {@const isSelected = selectedId === po.id}
              {@const sup = supplierMap.get(po.supplier_id)}
              {@const storage = po.target_storage_id ? storageMap.get(po.target_storage_id) : undefined}
              <tr class="hover:bg-[#f0f4f9]/70 dark:hover:bg-[#28292a]/70 {isSelected ? 'bg-[#e8f0fe]/40 dark:bg-[#0b57d0]/10' : ''}">
                <td class="px-3 py-2.5">
                  <div class="flex items-center gap-1.5 flex-wrap">
                    <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{po.po_number}</span>
                    {#if po.is_cito}
                      <span class="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-rose-100 text-rose-800 dark:bg-rose-950/60 dark:text-rose-300">
                        CITO
                      </span>
                    {/if}
                    {#if isSelected}
                      <span class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <Check class="w-3 h-3" />
                        <span>Terpilih</span>
                      </span>
                    {/if}
                  </div>
                  {#if po.notes}
                    <div class="text-[11px] text-[#747775] truncate max-w-[200px] mt-0.5">{po.notes}</div>
                  {/if}
                </td>
                <td class="px-3 py-2.5">
                  <div class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
                    {sup ? sup.name : po.supplier_id}
                  </div>
                  <div class="text-[11px] text-[#747775]">
                    {sup?.code ? `${sup.code} • ` : ''}{po.order_category}
                  </div>
                </td>
                <td class="px-3 py-2.5">
                  <div class="font-mono whitespace-nowrap">{po.order_date}</div>
                  <div class="text-[11px] text-[#747775] truncate max-w-[180px]">
                    Gudang: {storage ? storage.name : (po.target_storage_id || '-')}
                  </div>
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {PO_STATUS_BADGE[po.status] || 'bg-slate-100 text-slate-700'}">
                    {po.status}
                  </span>
                </td>
                <td class="px-3 py-2.5 text-right font-mono font-semibold whitespace-nowrap">
                  {formatIDR(po.total_amount)}
                </td>
                <td class="px-3 py-2.5 text-right">
                  <M3Button
                    size="sm"
                    variant={isSelected ? 'tonal' : 'filled'}
                    onclick={() => onSelect(po)}
                  >
                    <span>{isSelected ? 'Terpilih' : 'Pilih'}</span>
                  </M3Button>
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
  </div>

  {#snippet footer()}
    <div class="w-full flex flex-wrap items-center justify-between gap-2">
      <div class="text-[11px] text-[#747775]">
        Halaman {totalPages > 0 ? page : 0} dari {totalPages} • Total {totalItems} PO siap terima
      </div>
      <div class="flex items-center gap-2">
        <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => goToPage(page - 1)}>
          <ChevronLeft class="w-3.5 h-3.5" />
          <span>Sebelumnya</span>
        </M3Button>
        <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => goToPage(page + 1)}>
          <span>Berikutnya</span>
          <ChevronRight class="w-3.5 h-3.5" />
        </M3Button>
        <M3Button variant="text" size="sm" onclick={onClose}>Tutup</M3Button>
      </div>
    </div>
  {/snippet}
</M3Modal>
