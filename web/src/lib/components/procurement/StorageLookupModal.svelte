<script lang="ts">
  import { tick, untrack } from 'svelte';
  import {
    Warehouse,
    Search,
    RefreshCw,
    Check,
    Loader2,
  } from '@lucide/svelte';
  import { listStorages } from '$lib/api/inventory';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { StorageRecord, StorageType } from '$lib/types/inventory';

  interface Props {
    isOpen: boolean;
    selectedId?: string;
    excludeVirtual?: boolean;
    onSelect: (storage: StorageRecord) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    selectedId = '',
    excludeVirtual = true,
    onSelect,
    onClose,
  }: Props = $props();

  let search = $state('');
  let typeFilter = $state<StorageType | ''>('');
  let rows = $state<StorageRecord[]>([]);
  let isLoading = $state(false);
  let errorMsg = $state('');

  let searchInputEl = $state<HTMLInputElement | null>(null);
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let fetchSeq = 0;
  let wasOpen = false;

  const filteredRows = $derived(
    typeFilter ? rows.filter((st) => st.storage_type === typeFilter) : rows,
  );

  const typeBadge: Record<StorageType, string> = {
    central: 'bg-blue-100 text-blue-800 dark:bg-blue-950/60 dark:text-blue-300',
    depo: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    cabinet: 'bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]',
    virtual: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
  };

  async function fetchData(q = search) {
    const seq = ++fetchSeq;
    isLoading = true;
    errorMsg = '';
    try {
      const fetched = await listStorages({
        exclude_virtual: excludeVirtual,
        search: q.trim() || undefined,
      });
      if (seq !== fetchSeq) return;
      rows = fetched;
    } catch (e) {
      if (seq !== fetchSeq) return;
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar gudang & depo';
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
        typeFilter = '';
        void fetchData('');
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
      void fetchData(search);
    }, 300);
  }
</script>

<M3Modal
  {isOpen}
  title="Cari Gudang / Lokasi Tujuan"
  subtitle="Pilih gudang utama, depo farmasi, atau storage unit tujuan pengiriman."
  size="3xl"
  icon={Warehouse}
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
          placeholder="Cari nama gudang, depo, atau lokasi..."
          class="w-full h-9 pl-9 pr-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>

      <button
        type="button"
        onclick={() => fetchData(search)}
        class="h-9 px-3 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
      >
        <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
        <span>Segarkan</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <span class="text-[11px] font-semibold text-[#747775] mr-1">Tipe Lokasi:</span>
      {#each [
        { val: '', label: 'Semua' },
        { val: 'central', label: 'Gudang Utama (central)' },
        { val: 'depo', label: 'Depo (depo)' },
        { val: 'cabinet', label: 'Unit / Lemari (cabinet)' },
      ] as opt (opt.label)}
        <button
          type="button"
          onclick={() => (typeFilter = opt.val as StorageType | '')}
          class="px-2.5 py-1 rounded-full text-[11px] font-semibold border transition-colors cursor-pointer {typeFilter === opt.val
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
            <th class="px-3 py-2.5 font-semibold">Nama Gudang / Depo</th>
            <th class="px-3 py-2.5 font-semibold">Tipe</th>
            <th class="px-3 py-2.5 font-semibold">Lokasi Fisik</th>
            <th class="px-3 py-2.5 font-semibold text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#if isLoading}
            <tr>
              <td colspan="4" class="px-4 py-8 text-center text-[#747775]">
                <span class="inline-flex items-center gap-2">
                  <Loader2 class="w-4 h-4 animate-spin" />
                  <span>Memuat daftar gudang &amp; depo...</span>
                </span>
              </td>
            </tr>
          {:else if filteredRows.length === 0}
            <tr>
              <td colspan="4" class="px-4 py-8 text-center text-[#747775]">
                Tidak ada lokasi gudang atau depo yang cocok.
              </td>
            </tr>
          {:else}
            {#each filteredRows as st (st.id)}
              {@const isSelected = selectedId === st.id}
              <tr class="hover:bg-[#f0f4f9]/70 dark:hover:bg-[#28292a]/70 {isSelected ? 'bg-[#e8f0fe]/40 dark:bg-[#0b57d0]/10' : ''}">
                <td class="px-3 py-2.5">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{st.name}</span>
                    {#if isSelected}
                      <span class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <Check class="w-3 h-3" />
                        <span>Terpilih</span>
                      </span>
                    {/if}
                  </div>
                </td>
                <td class="px-3 py-2.5 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {typeBadge[st.storage_type]}">
                    {st.storage_type}
                  </span>
                </td>
                <td class="px-3 py-2.5 text-[#444746] dark:text-[#c4c7c5]">
                  {st.location || '-'}
                </td>
                <td class="px-3 py-2.5 text-right">
                  <M3Button
                    size="sm"
                    variant={isSelected ? 'tonal' : 'filled'}
                    onclick={() => onSelect(st)}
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
        Menampilkan {filteredRows.length} lokasi
      </div>
      <M3Button variant="text" size="sm" onclick={onClose}>Tutup</M3Button>
    </div>
  {/snippet}
</M3Modal>
