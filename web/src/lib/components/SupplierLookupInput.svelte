<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import { Building2, Search, ChevronDown, Check, X, Loader2 } from '@lucide/svelte';
  import { listSuppliers, getSupplierById } from '../api/procurement';
  import type { SupplierRecord } from '../types/procurement';

  interface Props {
    value?: string;
    label?: string;
    id?: string;
    placeholder?: string;
    required?: boolean;
    disabled?: boolean;
    allowClear?: boolean;
    onlyActive?: boolean;
    helperText?: string;
    onChange?: (id: string, supplier?: SupplierRecord | null) => void;
  }

  let {
    value = $bindable(''),
    label = '',
    id = '',
    placeholder = 'Cari kode atau nama pemasok / PBF...',
    required = false,
    disabled = false,
    allowClear = true,
    onlyActive = true,
    helperText = '',
    onChange
  }: Props = $props();

  const PAGE_SIZE = 20;

  let isOpen = $state(false);
  let searchQuery = $state('');
  let containerEl: HTMLElement | null = $state(null);
  let searchInputEl: HTMLInputElement | null = $state(null);

  let items = $state<SupplierRecord[]>([]);
  let totalItems = $state(0);
  let currentPage = $state(1);
  let isLoading = $state(false);
  let isLoadingMore = $state(false);
  let selectedSupplier = $state<SupplierRecord | null>(null);
  let debounceTimer: ReturnType<typeof setTimeout> | null = null;

  let hasMore = $derived(items.length < totalItems);

  $effect(() => {
    if (value && (!selectedSupplier || selectedSupplier.id !== value)) {
      resolveInitialSupplier(value);
    } else if (!value) {
      selectedSupplier = null;
    }
  });

  async function resolveInitialSupplier(targetId: string) {
    const found = items.find((s) => s.id === targetId);
    if (found) {
      selectedSupplier = found;
      return;
    }
    try {
      selectedSupplier = await getSupplierById(targetId);
    } catch {
      selectedSupplier = null;
    }
  }

  async function fetchSuppliers(page: number, query: string, append = false) {
    if (append) {
      isLoadingMore = true;
    } else {
      isLoading = true;
    }
    try {
      const res = await listSuppliers({
        search: query.trim() || undefined,
        is_active: onlyActive ? true : undefined,
        page,
        limit: PAGE_SIZE
      });
      const loaded = res.data || [];
      totalItems = res.meta?.total_items ?? loaded.length;
      currentPage = page;
      if (append) {
        const seen = new Set(items.map((i) => i.id));
        items = [...items, ...loaded.filter((i) => !seen.has(i.id))];
      } else {
        items = loaded;
      }
    } catch (err) {
      console.error('Failed to load suppliers:', err);
    } finally {
      isLoading = false;
      isLoadingMore = false;
    }
  }

  function handleSearchInput() {
    if (debounceTimer) clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => {
      fetchSuppliers(1, searchQuery, false);
    }, 300);
  }

  function toggleOpen() {
    if (disabled) return;
    isOpen = !isOpen;
    if (isOpen) {
      searchQuery = '';
      fetchSuppliers(1, '', false);
      setTimeout(() => searchInputEl?.focus(), 40);
    }
  }

  function handleSelect(sup: SupplierRecord) {
    value = sup.id;
    selectedSupplier = sup;
    isOpen = false;
    searchQuery = '';
    onChange?.(sup.id, sup);
  }

  function handleClear(e: MouseEvent) {
    e.stopPropagation();
    value = '';
    selectedSupplier = null;
    searchQuery = '';
    onChange?.('', null);
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape' && isOpen) {
      e.preventDefault();
      e.stopPropagation();
      isOpen = false;
    }
  }

  onMount(() => {
    function handleDocumentClick(e: MouseEvent) {
      if (isOpen && containerEl && !containerEl.contains(e.target as Node)) {
        isOpen = false;
      }
    }
    document.addEventListener('click', handleDocumentClick);
    return () => {
      document.removeEventListener('click', handleDocumentClick);
    };
  });

  onDestroy(() => {
    if (debounceTimer) clearTimeout(debounceTimer);
  });
</script>

<div class="relative w-full text-xs" bind:this={containerEl}>
  {#if label}
    <label for={id} class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
      {label}
      {#if required}<span class="text-rose-500">*</span>{/if}
    </label>
  {/if}

  <div
    role="button"
    tabindex={disabled ? -1 : 0}
    onclick={toggleOpen}
    onkeydown={(e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        toggleOpen();
      }
    }}
    class="w-full min-h-[40px] px-3 py-1.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent flex items-center justify-between gap-2 cursor-pointer transition-colors hover:border-[#b0b8c4] dark:hover:border-[#444746] focus:outline-hidden focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] {disabled ? 'opacity-60 cursor-not-allowed' : ''} {isOpen ? 'border-[#0b57d0] dark:border-[#a8c7fa] bg-white dark:bg-[#1e1f20] ring-1 ring-[#0b57d0]/20' : ''}"
  >
    <div class="flex items-center gap-2 flex-1 min-w-0">
      <Building2 class="w-3.5 h-3.5 text-[#747775] dark:text-[#9aa0a6] shrink-0" />
      {#if selectedSupplier}
        <span class="font-mono font-bold text-xs text-[#0b57d0] dark:text-[#a8c7fa] shrink-0">
          {selectedSupplier.code}
        </span>
        <span class="text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
          {selectedSupplier.name}
        </span>
      {:else}
        <span class="text-[#747775] dark:text-[#9aa0a6] text-xs truncate">
          {placeholder}
        </span>
      {/if}
    </div>

    <div class="flex items-center gap-1 shrink-0 text-[#747775] dark:text-[#9aa0a6]">
      {#if isLoading}
        <Loader2 class="w-3.5 h-3.5 animate-spin text-[#0b57d0] dark:text-[#a8c7fa]" />
      {:else if value && allowClear && !disabled}
        <button
          type="button"
          onclick={handleClear}
          title="Hapus pilihan pemasok"
          class="p-0.5 rounded-full hover:bg-[#e1e5ea] dark:hover:bg-[#3c4043] text-[#747775] hover:text-rose-600 transition-colors"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      {/if}
      <ChevronDown class="w-4 h-4 transition-transform duration-150 {isOpen ? 'rotate-180 text-[#0b57d0] dark:text-[#a8c7fa]' : ''}" />
    </div>
  </div>

  {#if helperText}
    <p class="text-[11px] text-[#747775] dark:text-[#9aa0a6] mt-1">{helperText}</p>
  {/if}

  {#if isOpen}
    <div
      class="absolute left-0 right-0 top-full mt-1.5 z-50 bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] shadow-xl p-2.5 flex flex-col gap-2 max-h-[320px]"
    >
      <div class="relative flex items-center">
        <Search class="w-3.5 h-3.5 text-[#747775] dark:text-[#9aa0a6] absolute left-2.5 pointer-events-none" />
        <input
          bind:this={searchInputEl}
          type="text"
          bind:value={searchQuery}
          oninput={handleSearchInput}
          onkeydown={handleKeyDown}
          placeholder="Ketik kode atau nama pemasok..."
          class="w-full h-8 pl-8 pr-7 rounded-lg bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#3c4043] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] focus:bg-white dark:focus:bg-[#1e1f20] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:outline-hidden"
        />
        {#if searchQuery}
          <button
            type="button"
            onclick={() => {
              searchQuery = '';
              fetchSuppliers(1, '', false);
            }}
            class="absolute right-2 text-[#747775] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3]"
          >
            <X class="w-3 h-3" />
          </button>
        {/if}
      </div>

      <div class="overflow-y-auto max-h-[210px] flex flex-col gap-0.5 divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
        {#if isLoading && items.length === 0}
          <div class="p-4 flex items-center justify-center gap-2 text-[#747775] dark:text-[#9aa0a6]">
            <Loader2 class="w-4 h-4 animate-spin text-[#0b57d0]" />
            <span>Mencari pemasok...</span>
          </div>
        {:else if items.length === 0}
          <div class="p-4 text-center text-[#747775] dark:text-[#9aa0a6]">
            Tidak ada pemasok yang cocok
          </div>
        {:else}
          {#each items as sup (sup.id)}
            {@const isSelected = value === sup.id}
            <button
              type="button"
              onclick={() => handleSelect(sup)}
              class="w-full text-left p-2 rounded-xl flex items-center justify-between gap-2 transition-colors hover:bg-[#f0f4f9] dark:hover:bg-[#28292a] cursor-pointer {isSelected ? 'bg-[#e8f0fe]/70 dark:bg-[#0842a0]/30' : ''}"
            >
              <div class="flex flex-col min-w-0">
                <div class="flex items-center gap-2">
                  <span class="font-mono font-bold text-xs text-[#0b57d0] dark:text-[#a8c7fa]">{sup.code}</span>
                  <span class="px-1.5 py-0.2 rounded text-[10px] font-semibold bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300">
                    {sup.supplier_type}
                  </span>
                </div>
                <span class="text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] truncate mt-0.5">{sup.name}</span>
              </div>
              {#if isSelected}
                <Check class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
              {/if}
            </button>
          {/each}
          {#if hasMore}
            <button
              type="button"
              onclick={() => fetchSuppliers(currentPage + 1, searchQuery, true)}
              disabled={isLoadingMore}
              class="w-full py-2 text-center text-xs font-semibold text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#f0f4f9] dark:hover:bg-[#28292a] rounded-xl transition-colors"
            >
              {isLoadingMore ? 'Memuat lebih banyak...' : 'Muat lebih banyak pemasok'}
            </button>
          {/if}
        {/if}
      </div>
    </div>
  {/if}
</div>
