<script lang="ts">
  import { PackagePlus, Search, CheckSquare, Square } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import type { ItemSummaryRecord, ItemType } from '$lib/types/master/item';

  const typeOptions = [
    { value: '', label: 'Semua Tipe Item' },
    { value: 'MEDICATION', label: 'Obat / Alkes Farmasi' },
    { value: 'GENERAL', label: 'Umum / BMHP Non-Obat' },
    { value: 'ASSET', label: 'Aset / Alat Medis' },
  ];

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
    <div class="flex flex-wrap items-center gap-2.5">
      <div class="relative flex-1 min-w-[220px]">
        <Search class="w-4 h-4 text-[#747775] dark:text-[#8e918f] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
        <input
          type="text"
          bind:value={search}
          placeholder="Cari kode atau nama item / lini produk..."
          class="w-full h-9 pl-9 pr-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] focus:outline-hidden transition-all"
          aria-label="Cari item quick picks"
        />
      </div>

      <div class="w-48">
        <M3Select
          id="quick-picks-type"
          options={typeOptions}
          bind:value={filterType}
        />
      </div>

      <M3Button variant="outlined" size="sm" type="button" onclick={selectAllVisible}>
        Pilih Semua ({filteredItems.length})
      </M3Button>
      <M3Button variant="text" size="sm" type="button" onclick={clearSelection}>
        Bersihkan
      </M3Button>
    </div>

    <div class="max-h-[420px] overflow-y-auto border border-[#e1e5ea] dark:border-[#353738] rounded-2xl divide-y divide-[#e1e5ea]/70 dark:divide-[#353738] bg-white dark:bg-[#1e1f20]">
      {#if filteredItems.length === 0}
        <div class="p-8 text-center text-xs text-[#747775] dark:text-[#8e918f]">
          Tidak ada item katalog yang cocok dengan filter.
        </div>
      {:else}
        {#each filteredItems as it (it.id)}
          {@const checked = selectedIds.has(it.id)}
          {@const alreadyInList = existingSet.has(it.id)}
          <button
            type="button"
            onclick={() => toggleItem(it.id)}
            class="w-full text-left flex items-center justify-between gap-3 px-4 py-2.5 cursor-pointer transition-colors {checked ? 'bg-[#e8f0fe]/70 dark:bg-[#0842a0]/30' : 'hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70'}"
          >
            <div class="flex items-center gap-3 min-w-0">
              {#if checked}
                <CheckSquare class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
              {:else}
                <Square class="w-4 h-4 text-[#747775]/60 dark:text-[#8e918f]/60 shrink-0" />
              {/if}
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="font-mono text-xs font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{it.code}</span>
                  <span class="text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
                    {it.name}
                  </span>
                </div>
                <div class="text-[11px] text-[#747775] dark:text-[#8e918f] flex items-center gap-2">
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
