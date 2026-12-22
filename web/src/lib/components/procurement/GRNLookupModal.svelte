<script lang="ts">
  import { tick, untrack } from 'svelte';
  import {
    PackageCheck,
    Search,
    RefreshCw,
    Check,
    ChevronLeft,
    ChevronRight,
    Loader2,
  } from '@lucide/svelte';
  import { listGoodsReceipts, listSuppliers } from '$lib/api/procurement';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { formatIDR } from './utils';
  import type { GRNRecord, SupplierRecord } from '$lib/types/procurement';

  interface Props {
    isOpen: boolean;
    selectedId?: string;
    supplierId?: string;
    suppliers?: SupplierRecord[];
    onlyUninvoiced?: boolean;
    onSelect: (grn: GRNRecord) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    selectedId = '',
    supplierId = '',
    suppliers = [],
    onlyUninvoiced = true,
    onSelect,
    onClose,
  }: Props = $props();

  const LIMIT = 10;

  let search = $state('');
  let page = $state(1);
  let rows = $state<GRNRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(0);
  let isLoading = $state(false);
  let errorMsg = $state('');

  let localSuppliers = $state<SupplierRecord[]>([]);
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

  const activeSupplier = $derived(supplierId ? supplierMap.get(supplierId) : undefined);

  async function ensureLookups() {
    const needSuppliers = suppliers.length === 0 && localSuppliers.length === 0;
    if (lookupsLoaded || !needSuppliers) return;
    try {
      const supRes = await listSuppliers({ limit: 200 });
      localSuppliers = supRes.data || [];
      lookupsLoaded = true;
    } catch {
      // Abaikan kegagalan lookup tambahan; tabel tetap menampilkan ID fallback.
    }
  }

  async function fetchData(targetPage = page, q = search) {
    const seq = ++fetchSeq;
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listGoodsReceipts({
        status: 'POSTED',
        receipt_type: 'PO_RECEIPT',
        only_uninvoiced: onlyUninvoiced,
        supplier_id: supplierId || undefined,
        search: q.trim() || undefined,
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
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar GRN POSTED';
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
        page = 1;
        void ensureLookups();
        void fetchData(1, '');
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
      void fetchData(1, search);
    }, 300);
  }

  function goToPage(nextPage: number) {
    if (nextPage < 1 || (totalPages > 0 && nextPage > totalPages)) return;
    clearSearchTimer();
    page = nextPage;
    void fetchData(nextPage, search);
  }
</script>

<M3Modal
  {isOpen}
  title="Cari Goods Receipt (GRN POSTED)"
  subtitle="Pilih dokumen penerimaan barang berbasis PO yang sudah berstatus POSTED untuk difakturkan."
  size="4xl"
  icon={PackageCheck}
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
          placeholder="Cari nomor GRN atau nomor surat jalan..."
          class="w-full h-9 pl-9 pr-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>

      <button
        type="button"
        onclick={() => {
          clearSearchTimer();
          void fetchData(page, search);
        }}
        class="h-9 px-3 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
      >
        <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
        <span>Segarkan</span>
      </button>
    </div>

    {#if supplierId}
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="px-2.5 py-1 rounded-full text-[11px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
          Filter pemasok: {activeSupplier ? `${activeSupplier.code} — ${activeSupplier.name}` : supplierId}
        </span>
      </div>
    {/if}

    {#if errorMsg}
      <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs">
        {errorMsg}
      </div>
    {/if}

    <div class="overflow-auto max-h-80 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] sticky top-0">
          <tr>
            <th class="px-3 py-2.5 font-semibold">No. GRN</th>
            <th class="px-3 py-2.5 font-semibold">No. Surat Jalan</th>
            <th class="px-3 py-2.5 font-semibold">Pemasok / PBF</th>
            <th class="px-3 py-2.5 font-semibold">Tgl Terima &amp; GR-IR</th>
            <th class="px-3 py-2.5 font-semibold text-right">Total Nilai</th>
            <th class="px-3 py-2.5 font-semibold text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#if isLoading}
            <tr>
              <td colspan="6" class="px-4 py-8 text-center text-[#747775]">
                <span class="inline-flex items-center gap-2">
                  <Loader2 class="w-4 h-4 animate-spin" />
                  <span>Memuat daftar GRN POSTED...</span>
                </span>
              </td>
            </tr>
          {:else if rows.length === 0}
            <tr>
              <td colspan="6" class="px-4 py-8 text-center text-[#747775]">
                Tidak ada GRN POSTED yang cocok dengan pencarian.
              </td>
            </tr>
          {:else}
            {#each rows as grn (grn.id)}
              {@const isSelected = selectedId === grn.id}
              {@const sup = grn.supplier_id ? supplierMap.get(grn.supplier_id) : undefined}
              <tr class="hover:bg-[#f0f4f9]/70 dark:hover:bg-[#28292a]/70 {isSelected ? 'bg-[#e8f0fe]/40 dark:bg-[#0b57d0]/10' : ''}">
                <td class="px-3 py-2.5 whitespace-nowrap">
                  <div class="flex items-center gap-1.5 flex-wrap">
                    <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{grn.grn_number}</span>
                    {#if isSelected}
                      <span class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <Check class="w-3 h-3" />
                        <span>Terpilih</span>
                      </span>
                    {/if}
                  </div>
                </td>
                <td class="px-3 py-2.5 font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">
                  {grn.delivery_note_number}
                </td>
                <td class="px-3 py-2.5">
                  <div class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
                    {sup ? sup.name : (grn.supplier_id || '-')}
                  </div>
                  {#if sup?.code}
                    <div class="text-[11px] font-mono text-[#747775]">{sup.code}</div>
                  {/if}
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap">
                  <div class="font-mono">{grn.received_date}</div>
                  <div class="text-[11px] font-mono text-[#747775]">GR-IR: {grn.gr_ir_coa_code}</div>
                </td>
                <td class="px-3 py-2.5 text-right font-mono font-semibold whitespace-nowrap">
                  {formatIDR(grn.total_amount)}
                </td>
                <td class="px-3 py-2.5 text-right">
                  <M3Button
                    size="sm"
                    variant={isSelected ? 'tonal' : 'filled'}
                    onclick={() => onSelect(grn)}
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
        Halaman {totalPages > 0 ? page : 0} dari {totalPages} • Total {totalItems} GRN POSTED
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
