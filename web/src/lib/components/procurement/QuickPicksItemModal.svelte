<script lang="ts">
  import { PackagePlus, Search, CheckSquare, Square } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { ItemSummaryRecord, ItemType } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    catalogItems: ItemSummaryRecord[];
    existingItemIds?: string[];
    onConfirm: (items: ItemSummaryRecord[]) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    catalogItems = [],
    existingItemIds = [],
    onConfirm,
    onClose,
  }: Props = $props();

  let search = $state('');
  let filterType = $state<'' | ItemType>('');
  let selectedIds = $state<Set<string>>(new Set());

  $effect(() => {
    if (isOpen) {
      search = '';
      filterType = '';
      selectedIds = new Set();
    }
  });

  const existingSet = $derived(new Set(existingItemIds));

  const filteredItems = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return catalogItems
      .filter((it) => it.is_active && it.item_type !== 'TARIFF')
      .filter((it) => (filterType ? it.item_type === filterType : true))
      .filter(
        (it) =>
          !q ||
          it.code.toLowerCase().includes(q) ||
          it.name.toLowerCase().includes(q) ||
          (it.product_line?.name || '').toLowerCase().includes(q),
      );
  });

  const selectedList = $derived(catalogItems.filter((it) => selectedIds.has(it.id)));

  function toggleItem(id: string) {
    const next = new Set(selectedIds);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    selectedIds = next;
  }

  function selectAllVisible() {
    const next = new Set(selectedIds);
    for (const it of filteredItems) next.add(it.id);
    selectedIds = next;
  }

  function clearSelection() {
    selectedIds = new Set();
  }

  function handleConfirm() {
    if (selectedList.length === 0) return;
    onConfirm(selectedList);
    onClose();
  }
</script>

<M3Modal
  {isOpen}
  title="Quick Picks — Tambah Item Kolektif"
  subtitle="Centang beberapa item katalog sekaligus untuk dimasukkan ke daftar pengadaan"
  size="3xl"
  icon={PackagePlus}
  zIndexClass="z-[70]"
  {onClose}
>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-3">
      <div class="relative flex-1 min-w-[220px]">
        <Search class="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
        <input
          type="text"
          bind:value={search}
          placeholder="Cari kode atau nama item / lini produk..."
          class="input input-bordered input-sm w-full pl-9"
          aria-label="Cari item quick picks"
        />
      </div>

      <select
        bind:value={filterType}
        class="select select-bordered select-sm"
        aria-label="Filter tipe item"
      >
        <option value="">Semua Tipe Item</option>
        <option value="MEDICATION">Obat / Alkes Farmasi</option>
        <option value="GENERAL">Umum / BMHP Non-Obat</option>
        <option value="ASSET">Aset / Alat Medis</option>
      </select>

      <button type="button" class="btn btn-outline btn-xs" onclick={selectAllVisible}>
        Pilih Semua Hasil ({filteredItems.length})
      </button>
      <button type="button" class="btn btn-ghost btn-xs" onclick={clearSelection}>
        Bersihkan
      </button>
    </div>

    <div class="max-h-[420px] overflow-y-auto border border-slate-200 dark:border-slate-700 rounded-xl divide-y divide-slate-100 dark:divide-slate-800">
      {#if filteredItems.length === 0}
        <div class="p-8 text-center text-sm text-slate-500">
          Tidak ada item katalog yang cocok dengan filter.
        </div>
      {:else}
        {#each filteredItems as it (it.id)}
          {@const checked = selectedIds.has(it.id)}
          {@const alreadyInList = existingSet.has(it.id)}
          <label
            class="flex items-center justify-between gap-3 px-4 py-2.5 cursor-pointer hover:bg-slate-50 dark:hover:bg-slate-800/60 transition-colors"
          >
            <div class="flex items-center gap-3 min-w-0">
              <input
                type="checkbox"
                class="checkbox checkbox-sm checkbox-primary"
                {checked}
                onchange={() => toggleItem(it.id)}
              />
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="font-mono text-xs font-semibold text-primary">{it.code}</span>
                  <span class="text-sm font-medium text-slate-800 dark:text-slate-100 truncate">
                    {it.name}
                  </span>
                </div>
                <div class="text-xs text-slate-500 flex items-center gap-2">
                  <span>{it.item_type}</span>
                  {#if it.product_line?.name}
                    <span>• {it.product_line.name}</span>
                  {/if}
                  {#if it.base_unit_name || it.base_unit?.unit_name}
                    <span>• Satuan dasar: {it.base_unit?.unit_name || it.base_unit_name}</span>
                  {/if}
                </div>
              </div>
            </div>
            <div class="flex items-center gap-2 shrink-0">
              {#if alreadyInList}
                <span class="badge badge-ghost badge-xs">Sudah di daftar</span>
              {/if}
              {#if checked}
                <CheckSquare class="w-4 h-4 text-primary" />
              {:else}
                <Square class="w-4 h-4 text-slate-300" />
              {/if}
            </div>
          </label>
        {/each}
      {/if}
    </div>
  </div>

  {#snippet footer()}
    <div class="flex items-center justify-between w-full">
      <span class="text-sm text-slate-600 dark:text-slate-300">
        Terpilih: <strong>{selectedList.length}</strong> item
      </span>
      <div class="flex items-center gap-2">
        <M3Button variant="outlined" onclick={onClose}>Batal</M3Button>
        <M3Button
          variant="filled"
          disabled={selectedList.length === 0}
          onclick={handleConfirm}
        >
          Tambahkan ({selectedList.length}) Item
        </M3Button>
      </div>
    </div>
  {/snippet}
</M3Modal>
