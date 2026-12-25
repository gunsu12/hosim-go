<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { PackagePlus, Search, Check, CheckSquare, Square, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import type { StockBalanceRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    mode?: 'single' | 'multi';
    items: ItemSummaryRecord[];
    selectedId?: string;
    existingItemIds?: string[];
    allowDuplicateSelection?: boolean;
    productLineOptions: Array<{ value: string; label: string }>;
    selectedProductLineId?: string;
    itemLocationScope?: 'all' | 'from' | 'to';
    fromStorageName?: string;
    toStorageName?: string;
    scopeBalanceMap: Map<string, StockBalanceRecord>;
    isLoadingBalances?: boolean;
    onSelectSingle?: (item: ItemSummaryRecord) => void;
    onConfirmMulti?: (items: ItemSummaryRecord[]) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    mode = 'single',
    items = [],
    selectedId = '',
    existingItemIds = [],
    allowDuplicateSelection = false,
    productLineOptions = [],
    selectedProductLineId = $bindable(''),
    itemLocationScope = $bindable<'all' | 'from' | 'to'>('all'),
    fromStorageName = '',
    toStorageName = '',
    scopeBalanceMap,
    isLoadingBalances = false,
    onSelectSingle,
    onConfirmMulti,
    onClose,
  }: Props = $props();

  let search = $state('');
  let selectedIds = $state<Set<string>>(new Set());
  let searchInputEl = $state<HTMLInputElement | null>(null);
  let wasOpen = false;

  const locationScopeOptions = $derived([
    { value: 'all', label: 'Semua Item Katalog' },
    {
      value: 'from',
      label: fromStorageName
        ? `Lokasi Asal: ${fromStorageName} (Tersedia > 0)`
        : 'Item di Lokasi Asal (Tersedia > 0)',
    },
    {
      value: 'to',
      label: toStorageName
        ? `Lokasi Tujuan: ${toStorageName} (Terdaftar)`
        : 'Item di Lokasi Tujuan (Terdaftar)',
    },
  ]);

  const existingSet = $derived(new Set(existingItemIds));

  function fmtQty(v: string | number | undefined): string {
    return Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });
  }

  const filteredItems = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return items
      .filter((it) =>
        selectedProductLineId
          ? (it.product_line_id || it.product_line?.id) === selectedProductLineId
          : true,
      )
      .filter((it) => {
        if (itemLocationScope === 'from') {
          const b = scopeBalanceMap.get(it.id);
          return Boolean(b && Number(b.available_quantity) > 0);
        }
        if (itemLocationScope === 'to') {
          return scopeBalanceMap.has(it.id);
        }
        return true;
      })
      .filter(
        (it) =>
          !q ||
          it.code.toLowerCase().includes(q) ||
          it.name.toLowerCase().includes(q) ||
          (it.generic_name || '').toLowerCase().includes(q) ||
          (it.product_line?.name || '').toLowerCase().includes(q),
      );
  });

  const selectableVisible = $derived(
    filteredItems.filter((it) => !existingSet.has(it.id)),
  );
  const selectedList = $derived(items.filter((it) => selectedIds.has(it.id)));

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        search = '';
        selectedIds = new Set();
        tick().then(() => searchInputEl?.focus());
      });
    }
    wasOpen = open;
  });

  function handleItemClick(it: ItemSummaryRecord) {
    const alreadyExists = existingSet.has(it.id);
    if (mode === 'single') {
      if (alreadyExists && it.id !== selectedId && !allowDuplicateSelection) return;
      onSelectSingle?.(it);
      onClose();
      return;
    }
    if (alreadyExists) return;
    const next = new Set(selectedIds);
    if (next.has(it.id)) next.delete(it.id);
    else next.add(it.id);
    selectedIds = next;
  }

  function selectAllVisible() {
    const next = new Set(selectedIds);
    for (const it of selectableVisible) next.add(it.id);
    selectedIds = next;
  }

  function clearSelection() {
    selectedIds = new Set();
  }

  function handleConfirmMulti() {
    if (selectedList.length === 0) return;
    onConfirmMulti?.(selectedList);
    onClose();
  }
</script>

<M3Modal
  {isOpen}
  title={mode === 'multi' ? 'Quick Picks — Pilih Beberapa Item' : 'Pilih Item Permintaan Distribusi'}
  subtitle={mode === 'multi'
    ? 'Centang beberapa item sekaligus berdasarkan filter lokasi & lini produk'
    : 'Cari dan pilih item obat/BMHP untuk dimasukkan ke baris permintaan'}
  size="3xl"
  icon={PackagePlus}
  zIndexClass="z-[70]"
  closeOnBackdrop={true}
  {onClose}
>
  <div class="space-y-3 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-12 gap-2.5 items-end">
      <div class="sm:col-span-5">
        <label for="drq-lookup-search" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Cari Item
        </label>
        <div class="relative">
          <Search class="w-4 h-4 text-[#747775] dark:text-[#8e918f] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            bind:this={searchInputEl}
            id="drq-lookup-search"
            type="text"
            bind:value={search}
            placeholder="Kode, nama item, generik, lini produk..."
            class="w-full h-9 pl-9 pr-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
          />
        </div>
      </div>

      <div class="sm:col-span-4">
        <label for="drq-lookup-scope" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Filter Lokasi
        </label>
        <M3Select
          id="drq-lookup-scope"
          size="sm"
          options={locationScopeOptions}
          bind:value={itemLocationScope}
        />
      </div>

      <div class="sm:col-span-3">
        <label for="drq-lookup-pl" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Lini Produk
        </label>
        <M3Select
          id="drq-lookup-pl"
          size="sm"
          options={productLineOptions}
          bind:value={selectedProductLineId}
          searchable
          placeholder="Semua Lini Produk"
        />
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[#747775] dark:text-[#9aa0a6]">
      <div class="flex items-center gap-1.5">
        {#if isLoadingBalances}
          <Loader2 class="w-3.5 h-3.5 animate-spin" />
          <span>Memuat data stok lokasi...</span>
        {:else}
          <span>Menampilkan <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{filteredItems.length}</strong> item cocok</span>
        {/if}
      </div>
      {#if mode === 'multi'}
        <div class="flex items-center gap-1.5">
          <M3Button variant="outlined" size="sm" type="button" onclick={selectAllVisible} disabled={selectableVisible.length === 0}>
            Pilih Semua ({selectableVisible.length})
          </M3Button>
          <M3Button variant="text" size="sm" type="button" onclick={clearSelection} disabled={selectedIds.size === 0}>
            Bersihkan
          </M3Button>
        </div>
      {/if}
    </div>

    <div class="max-h-[400px] overflow-y-auto border border-[#e1e5ea] dark:border-[#353738] rounded-2xl divide-y divide-[#e1e5ea]/70 dark:divide-[#353738] bg-white dark:bg-[#1e1f20]">
      {#if isLoadingBalances && itemLocationScope !== 'all'}
        <div class="p-8 text-center text-xs text-[#747775] flex items-center justify-center gap-2">
          <Loader2 class="w-4 h-4 animate-spin" />
          <span>Memuat daftar item berdasarkan stok lokasi...</span>
        </div>
      {:else if filteredItems.length === 0}
        <div class="p-8 text-center text-xs text-[#747775] dark:text-[#8e918f]">
          Tidak ada item yang cocok dengan filter pencarian / lokasi / lini produk.
        </div>
      {:else}
        {#each filteredItems as it (it.id)}
          {@const isSelectedSingle = mode === 'single' && it.id === selectedId}
          {@const isCheckedMulti = mode === 'multi' && selectedIds.has(it.id)}
          {@const alreadyInList = existingSet.has(it.id)}
          {@const disabled = alreadyInList && !isSelectedSingle && !(mode === 'single' && allowDuplicateSelection)}
          {@const bal = itemLocationScope !== 'all' ? scopeBalanceMap.get(it.id) : undefined}
          <button
            type="button"
            {disabled}
            onclick={() => handleItemClick(it)}
            class="w-full text-left flex items-center justify-between gap-3 px-4 py-2.5 transition-colors {disabled
              ? 'opacity-60 cursor-not-allowed bg-[#f8fafd] dark:bg-[#28292a]/40'
              : isSelectedSingle || isCheckedMulti
                ? 'bg-[#e8f0fe]/70 dark:bg-[#0842a0]/30 cursor-pointer'
                : 'hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70 cursor-pointer'}"
          >
            <div class="flex items-center gap-3 min-w-0">
              {#if mode === 'multi'}
                {#if isCheckedMulti}
                  <CheckSquare class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
                {:else}
                  <Square class="w-4 h-4 text-[#747775]/60 dark:text-[#8e918f]/60 shrink-0" />
                {/if}
              {:else if isSelectedSingle}
                <Check class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
              {/if}
              <div class="min-w-0">
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="font-mono text-xs font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{it.code}</span>
                  <span class="text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">{it.name}</span>
                </div>
                <div class="text-[11px] text-[#747775] dark:text-[#8e918f] flex items-center gap-1.5 flex-wrap mt-0.5">
                  <span>{it.item_type}</span>
                  {#if it.product_line?.name}
                    <span>&bull; {it.product_line.name}</span>
                  {/if}
                  {#if it.base_unit?.unit_name || it.base_unit_name}
                    <span>&bull; Satuan: {it.base_unit?.unit_name || it.base_unit_name}</span>
                  {/if}
                </div>
              </div>
            </div>

            <div class="flex items-center gap-2 shrink-0">
              {#if bal && itemLocationScope === 'from'}
                <span class="px-2 py-0.5 rounded-full text-[10px] font-mono font-bold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                  Tersedia: {fmtQty(bal.available_quantity)}
                </span>
              {:else if bal && itemLocationScope === 'to'}
                <span class="px-2 py-0.5 rounded-full text-[10px] font-mono font-bold {Number(bal.quantity) > 0 ? 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300' : 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300'}">
                  Stok tujuan: {fmtQty(bal.quantity)}
                </span>
              {/if}
              {#if alreadyInList}
                <span class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]">
                  Sudah di daftar
                </span>
              {/if}
            </div>
          </button>
        {/each}
      {/if}
    </div>
  </div>

  {#snippet footer()}
    {#if mode === 'multi'}
      <div class="flex items-center justify-between w-full">
        <span class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Terpilih: <strong>{selectedList.length}</strong> item
        </span>
        <div class="flex items-center gap-2">
          <M3Button variant="outlined" type="button" onclick={onClose}>Batal</M3Button>
          <M3Button variant="filled" type="button" disabled={selectedList.length === 0} onclick={handleConfirmMulti}>
            Tambahkan ({selectedList.length}) Item
          </M3Button>
        </div>
      </div>
    {:else}
      <M3Button variant="outlined" type="button" onclick={onClose}>Tutup</M3Button>
    {/if}
  {/snippet}
</M3Modal>
