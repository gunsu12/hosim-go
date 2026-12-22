<script lang="ts">
  import { onMount } from 'svelte';
  import { Search, ChevronDown, Check, X, Loader2, BookOpen } from '@lucide/svelte';
  import { getPostableAccounts, getTreasuryAccounts } from '../api/accounting';
  import type { AccountRecord, AccountType } from '../types/accounting/account';

  // Module-level shared cache for postable & treasury accounts
  let accountsCache: AccountRecord[] | null = null;
  let fetchPromise: Promise<AccountRecord[]> | null = null;
  let treasuryCache: AccountRecord[] | null = null;
  let fetchTreasuryPromise: Promise<AccountRecord[]> | null = null;

  async function loadAccounts(onlyTreasury: boolean): Promise<AccountRecord[]> {
    if (onlyTreasury) {
      if (treasuryCache) return treasuryCache;
      if (!fetchTreasuryPromise) {
        fetchTreasuryPromise = getTreasuryAccounts()
          .then((data) => {
            treasuryCache = data || [];
            return treasuryCache;
          })
          .catch((err) => {
            console.error('Failed to load treasury accounts:', err);
            return [];
          })
          .finally(() => {
            fetchTreasuryPromise = null;
          });
      }
      return fetchTreasuryPromise;
    }

    if (accountsCache) return accountsCache;
    if (!fetchPromise) {
      fetchPromise = getPostableAccounts()
        .then((data) => {
          accountsCache = data || [];
          return accountsCache;
        })
        .catch((err) => {
          console.error('Failed to load postable accounts:', err);
          return [];
        })
        .finally(() => {
          fetchPromise = null;
        });
    }
    return fetchPromise;
  }

  interface Props {
    value?: string;
    label?: string;
    id?: string;
    placeholder?: string;
    required?: boolean;
    disabled?: boolean;
    preferredType?: AccountType | 'ALL';
    onlyTreasury?: boolean;
    helperText?: string;
    allowManual?: boolean;
    onChange?: (code: string, account?: AccountRecord) => void;
  }

  let {
    value = $bindable(''),
    label = '',
    id = '',
    placeholder = 'Pilih atau cari kode/nama akun COA...',
    required = false,
    disabled = false,
    preferredType = 'ALL',
    onlyTreasury = false,
    helperText = '',
    allowManual = true,
    onChange
  }: Props = $props();

  let accounts = $state<AccountRecord[]>([]);
  let isLoading = $state(false);
  let isOpen = $state(false);
  let searchQuery = $state('');
  let activeTypeFilter = $state<AccountType | 'ALL'>('ALL');
  let containerEl: HTMLElement | null = $state(null);
  let searchInputEl: HTMLInputElement | null = $state(null);

  const accountTypeConfig: Record<AccountType, { label: string; badgeBg: string; badgeText: string }> = {
    ASSET: {
      label: 'Aset',
      badgeBg: 'bg-blue-50 border-blue-200 text-blue-700',
      badgeText: 'text-blue-700'
    },
    LIABILITY: {
      label: 'Liabilitas',
      badgeBg: 'bg-amber-50 border-amber-200 text-amber-700',
      badgeText: 'text-amber-700'
    },
    EQUITY: {
      label: 'Ekuitas',
      badgeBg: 'bg-purple-50 border-purple-200 text-purple-700',
      badgeText: 'text-purple-700'
    },
    REVENUE: {
      label: 'Pendapatan',
      badgeBg: 'bg-emerald-50 border-emerald-200 text-emerald-700',
      badgeText: 'text-emerald-700'
    },
    EXPENSE: {
      label: 'Beban/HPP',
      badgeBg: 'bg-rose-50 border-rose-200 text-rose-700',
      badgeText: 'text-rose-700'
    }
  };

  onMount(() => {
    if (onlyTreasury) {
      activeTypeFilter = 'ASSET';
    } else if (preferredType && preferredType !== 'ALL') {
      activeTypeFilter = preferredType;
    }

    isLoading = true;
    loadAccounts(onlyTreasury).then((data) => {
      accounts = data;
      isLoading = false;
    });

    function handleDocumentClick(event: MouseEvent) {
      if (isOpen && containerEl && !containerEl.contains(event.target as Node)) {
        isOpen = false;
      }
    }

    document.addEventListener('click', handleDocumentClick);
    return () => {
      document.removeEventListener('click', handleDocumentClick);
    };
  });

  // Find currently selected account object
  let selectedAccount = $derived(
    value ? accounts.find((a) => a.code.toLowerCase() === value.trim().toLowerCase()) : null
  );

  // Filter accounts based on query and type filter
  let filteredAccounts = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    return accounts.filter((acc) => {
      // Type filter
      if (activeTypeFilter !== 'ALL' && acc.type !== activeTypeFilter) {
        return false;
      }
      // Query filter (matches code, name, or description)
      if (q) {
        const matchCode = acc.code.toLowerCase().includes(q);
        const matchName = acc.name.toLowerCase().includes(q);
        return matchCode || matchName;
      }
      return true;
    });
  });

  function toggleOpen() {
    if (disabled) return;
    isOpen = !isOpen;
    if (isOpen) {
      searchQuery = '';
      setTimeout(() => searchInputEl?.focus(), 50);
    }
  }

  function handleSelect(acc: AccountRecord) {
    value = acc.code;
    isOpen = false;
    searchQuery = '';
    onChange?.(acc.code, acc);
  }

  function handleClear(e: MouseEvent) {
    e.stopPropagation();
    value = '';
    searchQuery = '';
    onChange?.('', undefined);
  }

  function handleManualApply() {
    const trimmed = searchQuery.trim();
    if (trimmed) {
      value = trimmed;
      isOpen = false;
      onChange?.(trimmed, undefined);
    }
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape' && isOpen) {
      e.preventDefault();
      e.stopPropagation();
      isOpen = false;
    } else if (e.key === 'Enter' && isOpen) {
      e.preventDefault();
      if (filteredAccounts.length > 0) {
        handleSelect(filteredAccounts[0]);
      } else if (allowManual && searchQuery.trim()) {
        handleManualApply();
      }
    }
  }
</script>

<div class="relative w-full text-xs" bind:this={containerEl}>
  {#if label}
    <label for={id} class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
      {label}
      {#if required}<span class="text-rose-500">*</span>{/if}
    </label>
  {/if}

  <!-- Trigger Box -->
  <div
    role="button"
    tabindex={disabled ? -1 : 0}
    onclick={toggleOpen}
    onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggleOpen(); } }}
    class="w-full min-h-[40px] px-3 py-1.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent flex items-center justify-between gap-2 cursor-pointer transition-colors hover:border-[#b0b8c4] dark:hover:border-[#444746] focus:outline-hidden focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] {disabled ? 'opacity-60 cursor-not-allowed' : ''} {isOpen ? 'border-[#0b57d0] dark:border-[#a8c7fa] bg-white dark:bg-[#1e1f20] ring-1 ring-[#0b57d0]/20' : ''}"
  >
    <div class="flex items-center gap-2 flex-1 min-w-0">
      {#if selectedAccount}
        <span class="font-mono font-bold text-xs text-[#0b57d0] dark:text-[#a8c7fa] shrink-0">
          {selectedAccount.code}
        </span>
        <span class="text-xs text-[#1f1f1f] dark:text-[#e3e3e3] truncate font-medium">
          {selectedAccount.name}
        </span>
        {@const cfg = accountTypeConfig[selectedAccount.type]}
        {#if cfg && !onlyTreasury}
          <span class="px-1.5 py-0.2 rounded text-[10px] font-semibold border {cfg.badgeBg} shrink-0">
            {cfg.label}
          </span>
        {/if}
      {:else if value}
        <span class="font-mono font-bold text-xs text-[#1f1f1f] dark:text-[#e3e3e3]">
          {value}
        </span>
        <span class="text-[11px] text-[#747775] dark:text-[#9aa0a6] italic shrink-0">
          (Kode manual)
        </span>
      {:else}
        <span class="text-[#747775] dark:text-[#9aa0a6] text-xs">
          {placeholder}
        </span>
      {/if}
    </div>

    <div class="flex items-center gap-1 shrink-0 text-[#747775]">
      {#if isLoading}
        <Loader2 class="w-3.5 h-3.5 animate-spin text-[#0b57d0]" />
      {:else if value && !disabled}
        <button
          type="button"
          onclick={handleClear}
          title="Hapus pilihan"
          class="p-0.5 rounded-full hover:bg-[#e1e5ea] text-[#747775] hover:text-[#c5221f] transition-colors"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      {/if}
      <ChevronDown class="w-4 h-4 transition-transform duration-150 {isOpen ? 'rotate-180 text-[#0b57d0]' : ''}" />
    </div>
  </div>

  {#if helperText}
    <p class="text-[11px] text-[#747775] mt-1">{helperText}</p>
  {/if}

  <!-- Dropdown Popover -->
  {#if isOpen}
    <div
      class="absolute left-0 right-0 top-full mt-1.5 z-50 bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] shadow-xl p-2.5 flex flex-col gap-2 max-h-[340px] animate-in fade-in zoom-in-95 duration-100"
    >
      <!-- Search Input -->
      <div class="relative flex items-center">
        <Search class="w-3.5 h-3.5 text-[#747775] dark:text-[#9aa0a6] absolute left-2.5 pointer-events-none" />
        <input
          bind:this={searchInputEl}
          type="text"
          bind:value={searchQuery}
          onkeydown={handleKeyDown}
          placeholder={onlyTreasury ? 'Cari akun kas / bank...' : 'Cari nomor akun atau nama akun...'}
          class="w-full h-8 pl-8 pr-7 rounded-lg bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#3c4043] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] focus:bg-white dark:focus:bg-[#1e1f20] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:outline-hidden"
        />
        {#if searchQuery}
          <button
            type="button"
            onclick={() => searchQuery = ''}
            class="absolute right-2 text-[#747775] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3]"
          >
            <X class="w-3 h-3" />
          </button>
        {/if}
      </div>

      <!-- Quick Type Filter Chips -->
      {#if !onlyTreasury}
      <div class="flex items-center gap-1 overflow-x-auto pb-1 text-[11px] no-scrollbar">
        <button
          type="button"
          onclick={() => activeTypeFilter = 'ALL'}
          class="px-2 py-0.5 rounded-full font-semibold transition-colors shrink-0 {activeTypeFilter === 'ALL' ? 'bg-[#0b57d0] text-white' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e1e5ea] dark:hover:bg-[#3c4043]'}"
        >
          Semua ({accounts.length})
        </button>
        {#each Object.entries(accountTypeConfig) as [typeKey, typeCfg]}
          {@const count = accounts.filter(a => a.type === typeKey).length}
          <button
            type="button"
            onclick={() => activeTypeFilter = typeKey as AccountType}
            class="px-2 py-0.5 rounded-full font-medium transition-colors shrink-0 {activeTypeFilter === typeKey ? 'bg-[#0b57d0] text-white' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e1e5ea] dark:hover:bg-[#3c4043]'}"
          >
            {typeCfg.label} ({count})
          </button>
        {/each}
      </div>
      {/if}

      <!-- Accounts List -->
      <div class="overflow-y-auto max-h-[200px] flex flex-col gap-0.5 divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
        {#if filteredAccounts.length === 0}
          <div class="p-3 text-center text-[#747775] dark:text-[#9aa0a6] flex flex-col items-center gap-1.5">
            <BookOpen class="w-5 h-5 text-[#b0b8c4]" />
            <span class="text-xs font-medium">{onlyTreasury ? 'Tidak ada akun kas/bank aktif' : 'Tidak ada akun COA yang cocok'}</span>
            {#if allowManual && searchQuery.trim()}
              <button
                type="button"
                onclick={handleManualApply}
                class="mt-1 px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold text-xs hover:bg-[#d3e3fd]"
              >
                Gunakan "{searchQuery.trim()}" sebagai kode akun
              </button>
            {/if}
          </div>
        {:else}
          {#each filteredAccounts as acc (acc.id)}
            {@const isSelected = value.toLowerCase() === acc.code.toLowerCase()}
            {@const typeCfg = accountTypeConfig[acc.type]}
            <button
              type="button"
              onclick={() => handleSelect(acc)}
              class="w-full text-left p-2 rounded-xl flex items-center justify-between gap-2 transition-colors hover:bg-[#f0f4f9] dark:hover:bg-[#28292a] cursor-pointer {isSelected ? 'bg-[#e8f0fe]/70 dark:bg-[#0842a0]/30 text-[#0b57d0] dark:text-[#a8c7fa]' : 'text-[#1f1f1f] dark:text-[#e3e3e3]'}"
            >
              <div class="flex flex-col min-w-0">
                <div class="flex items-center gap-2">
                  <span class="font-mono font-bold text-xs text-[#0b57d0] dark:text-[#a8c7fa]">{acc.code}</span>
                  {#if typeCfg && !onlyTreasury}
                    <span class="px-1.5 py-0.2 rounded text-[10px] font-semibold border {typeCfg.badgeBg}">
                      {typeCfg.label}
                    </span>
                  {/if}
                  {#if acc.bank_name}
                    <span class="text-[10px] text-[#747775] dark:text-[#9aa0a6]">
                      {acc.bank_name}{acc.bank_account_number ? ` · ${acc.bank_account_number}` : ''}
                    </span>
                  {:else}
                    <span class="text-[10px] text-[#747775] dark:text-[#9aa0a6]">
                      {acc.position === 'DEBIT' ? 'D' : 'K'}
                    </span>
                  {/if}
                </div>
                <span class="text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] truncate mt-0.5">{acc.name}</span>
              </div>

              {#if isSelected}
                <Check class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
              {/if}
            </button>
          {/each}
        {/if}
      </div>
    </div>
  {/if}
</div>
