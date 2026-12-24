<script lang="ts">
  import { tick, untrack } from 'svelte';
  import {
    Building2,
    Search,
    RefreshCw,
    Check,
    ChevronLeft,
    ChevronRight,
    Loader2,
  } from '@lucide/svelte';
  import { listSuppliers } from '$lib/api/procurement';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { SupplierRecord, SupplierType } from '$lib/types/procurement';

  interface Props {
    isOpen: boolean;
    selectedId?: string;
    onSelect: (supplier: SupplierRecord) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    selectedId = '',
    onSelect,
    onClose,
  }: Props = $props();

  const LIMIT = 10;

  let search = $state('');
  let supplierType = $state<SupplierType | ''>('');
  let page = $state(1);
  let rows = $state<SupplierRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(0);
  let isLoading = $state(false);
  let errorMsg = $state('');

  let searchInputEl = $state<HTMLInputElement | null>(null);
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let fetchSeq = 0;
  let wasOpen = false;

  const typeBadge: Record<SupplierType, string> = {
    PBF_FARMASI: 'bg-blue-100 text-blue-800 dark:bg-blue-950/60 dark:text-blue-300',
    ALKES: 'bg-indigo-100 text-indigo-800 dark:bg-indigo-950/60 dark:text-indigo-300',
    UMUM: 'bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]',
    JASA: 'bg-purple-100 text-purple-800 dark:bg-purple-950/60 dark:text-purple-300',
  };

  async function fetchData(targetPage = page, q = search, st = supplierType) {
    const seq = ++fetchSeq;
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listSuppliers({
        is_active: true,
        search: q.trim() || undefined,
        supplier_type: st || undefined,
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
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar pemasok / PBF';
      rows = [];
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
        supplierType = '';
        page = 1;
        void fetchData(1, '', '');
        tick().then(() => searchInputEl?.focus());
      });
    } else if (!open && wasOpen) {
      if (searchTimer) {
        clearTimeout(searchTimer);
        searchTimer = null;
      }
      fetchSeq++;
    }
    wasOpen = open;
    return () => {
      if (searchTimer) {
        clearTimeout(searchTimer);
        searchTimer = null;
      }
    };
  });

  function handleSearchInput(val: string) {
    search = val;
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      page = 1;
      void fetchData(1, search, supplierType);
    }, 300);
  }

  function handleTypeChange(nextType: SupplierType | '') {
    supplierType = nextType;
    page = 1;
    void fetchData(1, search, nextType);
  }

  function goToPage(nextPage: number) {
    if (nextPage < 1 || (totalPages > 0 && nextPage > totalPages)) return;
    page = nextPage;
    void fetchData(nextPage, search, supplierType);
  }
</script>

<M3Modal
  {isOpen}
  title="Cari Pemasok / PBF"
  subtitle="Pilih pemasok aktif untuk Purchase Order. Termin pembayaran otomatis disesuaikan."
  size="3xl"
  icon={Building2}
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
          placeholder="Cari kode atau nama pemasok / PBF..."
          class="w-full h-9 pl-9 pr-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>

      <button
        type="button"
        onclick={() => fetchData(page, search, supplierType)}
        class="h-9 px-3 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
      >
        <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
        <span>Segarkan</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <span class="text-[11px] font-semibold text-[#747775] mr-1">Tipe:</span>
      {#each [
        { val: '', label: 'Semua' },
        { val: 'PBF_FARMASI', label: 'PBF Farmasi' },
        { val: 'ALKES', label: 'Alkes' },
        { val: 'UMUM', label: 'Umum' },
        { val: 'JASA', label: 'Jasa' },
      ] as opt (opt.label)}
        <button
          type="button"
          onclick={() => handleTypeChange(opt.val as SupplierType | '')}
          class="px-2.5 py-1 rounded-full text-[11px] font-semibold border transition-colors cursor-pointer {supplierType === opt.val
            ? 'bg-[#0b57d0] text-white border-[#0b57d0]'
            : 'bg-white dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738]'}"
        >
          {opt.label}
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
            <th class="px-3 py-2.5 font-semibold">Kode &amp; Nama PBF</th>
            <th class="px-3 py-2.5 font-semibold">Tipe</th>
            <th class="px-3 py-2.5 font-semibold">Izin PBF / NPWP</th>
            <th class="px-3 py-2.5 font-semibold text-right">Termin</th>
            <th class="px-3 py-2.5 font-semibold text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#if isLoading}
            <tr>
              <td colspan="5" class="px-4 py-8 text-center text-[#747775]">
                <span class="inline-flex items-center gap-2">
                  <Loader2 class="w-4 h-4 animate-spin" />
                  <span>Memuat daftar pemasok / PBF...</span>
                </span>
              </td>
            </tr>
          {:else if rows.length === 0}
            <tr>
              <td colspan="5" class="px-4 py-8 text-center text-[#747775]">
                Tidak ada pemasok aktif yang cocok dengan pencarian.
              </td>
            </tr>
          {:else}
            {#each rows as s (s.id)}
              {@const isSelected = selectedId === s.id}
              <tr class="hover:bg-[#f0f4f9]/70 dark:hover:bg-[#28292a]/70 {isSelected ? 'bg-[#e8f0fe]/40 dark:bg-[#0b57d0]/10' : ''}">
                <td class="px-3 py-2.5">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{s.code}</span>
                    <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{s.name}</span>
                    {#if isSelected}
                      <span class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <Check class="w-3 h-3" />
                        <span>Terpilih</span>
                      </span>
                    {/if}
                  </div>
                  {#if s.address}
                    <div class="text-[11px] text-[#747775] truncate max-w-[260px]">{s.address}</div>
                  {/if}
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {typeBadge[s.supplier_type]}">
                    {s.supplier_type}
                  </span>
                </td>
                <td class="px-3 py-2.5 font-mono text-[11px] text-[#444746] dark:text-[#c4c7c5]">
                  <div>{s.pbf_license_number || '-'}</div>
                  <div class="text-[#747775]">{s.npwp || '-'}</div>
                </td>
                <td class="px-3 py-2.5 text-right font-mono whitespace-nowrap">
                  {s.payment_term_days} hari
                </td>
                <td class="px-3 py-2.5 text-right">
                  <M3Button
                    size="sm"
                    variant={isSelected ? 'tonal' : 'filled'}
                    onclick={() => onSelect(s)}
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
        Halaman {totalPages > 0 ? page : 0} dari {totalPages} • Total {totalItems} pemasok aktif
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
