<script lang="ts">
  import { onMount, tick } from 'svelte';
  import {
    FileSpreadsheet,
    TrendingUp,
    Scale,
    ArrowRightLeft,
    Landmark,
    RefreshCw,
    Download,
    Printer,
    AlertCircle,
    CheckCircle2,
    X,
  } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select, { type SelectOption } from '$lib/components/m3/M3Select.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import {
    listFiscalPeriods,
    getIncomeStatement,
    getBalanceSheet,
    getCashFlow,
    getEquityChanges,
  } from '$lib/api/accounting';
  import type { FiscalPeriodRecord } from '$lib/types/accounting/fiscalPeriod';
  import type {
    ReportTabId,
    ReportFilterDTO,
    IncomeStatementResponse,
    BalanceSheetResponse,
    CashFlowResponse,
    EquityChangesResponse,
  } from '$lib/types/accounting/report';
  import IncomeStatementTab from './components/IncomeStatementTab.svelte';
  import BalanceSheetTab from './components/BalanceSheetTab.svelte';
  import CashFlowTab from './components/CashFlowTab.svelte';
  import EquityChangesTab from './components/EquityChangesTab.svelte';
  import {
    exportIncomeStatementCSV,
    exportBalanceSheetCSV,
    exportCashFlowCSV,
    exportEquityChangesCSV,
    formatDateID,
  } from './reportUtils';

  interface Props {
    onBackToLauncher?: () => void;
  }

  let { onBackToLauncher }: Props = $props();

  const TABS: { id: ReportTabId; label: string; icon: any }[] = [
    { id: 'income-statement', label: 'Laba Rugi', icon: TrendingUp },
    { id: 'balance-sheet', label: 'Neraca', icon: Scale },
    { id: 'cash-flow', label: 'Arus Kas', icon: ArrowRightLeft },
    { id: 'equity-changes', label: 'Perubahan Ekuitas', icon: Landmark },
  ];

  const MODE_OPTIONS: SelectOption[] = [
    { value: 'period', label: 'Periode Fiskal' },
    { value: 'custom', label: 'Rentang Tanggal' },
    { value: 'all', label: 'Semua Waktu' },
  ];

  const LEVEL_OPTIONS: SelectOption[] = [
    { value: '2', label: 'Level 2 • Ringkas', badge: 'L2' },
    { value: '3', label: 'Level 3 • Sub-Kelompok', badge: 'L3' },
    { value: '4', label: 'Level 4 • Detail', badge: 'L4' },
    { value: '5', label: 'Level 5 • Sangat Rinci', badge: 'L5' },
  ];

  let activeTab = $state<ReportTabId>('income-statement');
  let tabButtonRefs = $state<(HTMLButtonElement | null)[]>([]);

  // Filter states
  let timeMode = $state<'period' | 'custom' | 'all'>('period');
  let fiscalPeriods = $state<FiscalPeriodRecord[]>([]);
  let selectedPeriodKey = $state<string>('');
  let startDate = $state<string>('');
  let endDate = $state<string>('');
  let levelStr = $state<string>('4');
  let comparePeriod = $state<string>('');

  // Data states per tab
  let incomeStatement = $state<IncomeStatementResponse | null>(null);
  let balanceSheet = $state<BalanceSheetResponse | null>(null);
  let cashFlow = $state<CashFlowResponse | null>(null);
  let equityChanges = $state<EquityChangesResponse | null>(null);

  let isLoading = $state<boolean>(false);
  let errorMessage = $state<string | null>(null);
  let requestSeq = 0;

  // Floating toast state
  let toast = $state<{ type: 'success' | 'error'; message: string } | null>(null);
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  function showToast(type: 'success' | 'error', message: string) {
    toast = { type, message };
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      toast = null;
    }, 3500);
  }

  let periodOptions = $derived<SelectOption[]>(
    fiscalPeriods.map((p) => ({
      value: p.period_key,
      label: `${p.name} (${p.period_key})`,
      badge: p.status,
    }))
  );

  let compareOptions = $derived<SelectOption[]>([
    { value: '', label: 'Tanpa Pembanding' },
    ...fiscalPeriods
      .filter((p) => timeMode !== 'period' || p.period_key !== selectedPeriodKey)
      .map((p) => ({
        value: p.period_key,
        label: `vs ${p.name}`,
        badge: p.period_key,
      })),
  ]);

  let showLevelControl = $derived(
    activeTab === 'income-statement' || activeTab === 'balance-sheet'
  );

  let hasActiveData = $derived.by(() => {
    switch (activeTab) {
      case 'income-statement':
        return incomeStatement !== null;
      case 'balance-sheet':
        return balanceSheet !== null;
      case 'cash-flow':
        return cashFlow !== null;
      case 'equity-changes':
        return equityChanges !== null;
    }
  });

  let activePeriodLabel = $derived.by(() => {
    if (timeMode === 'period' && selectedPeriodKey) {
      const p = fiscalPeriods.find((f) => f.period_key === selectedPeriodKey);
      return p ? `${p.name} (${p.period_key})` : selectedPeriodKey;
    }
    if (timeMode === 'custom') {
      if (startDate && endDate) return `${formatDateID(startDate)} – ${formatDateID(endDate)}`;
      if (startDate) return `Sejak ${formatDateID(startDate)}`;
      if (endDate) return `Hingga ${formatDateID(endDate)}`;
      return 'Rentang Kustom';
    }
    return 'Seluruh Periode Akuntansi';
  });

  function buildFilterDTO(): ReportFilterDTO {
    const dto: ReportFilterDTO = {
      level: parseInt(levelStr, 10) || 4,
    };
    if (timeMode === 'period' && selectedPeriodKey) {
      dto.fiscal_period = selectedPeriodKey;
    } else if (timeMode === 'custom') {
      if (startDate) dto.start_date = startDate;
      if (endDate) dto.end_date = endDate;
    }
    if (comparePeriod) {
      dto.compare_period = comparePeriod;
    }
    return dto;
  }

  function invalidateCachedReports() {
    incomeStatement = null;
    balanceSheet = null;
    cashFlow = null;
    equityChanges = null;
  }

  async function loadActiveReport(forceRefresh = true) {
    if (timeMode === 'custom' && startDate && endDate && startDate > endDate) {
      errorMessage = 'Tanggal awal tidak boleh lebih besar dari tanggal akhir.';
      showToast('error', errorMessage);
      return;
    }

    if (!forceRefresh && hasActiveData) {
      return;
    }

    const seq = ++requestSeq;
    isLoading = true;
    errorMessage = null;
    const filter = buildFilterDTO();

    try {
      switch (activeTab) {
        case 'income-statement': {
          const data = await getIncomeStatement(filter);
          if (seq !== requestSeq) return;
          incomeStatement = data;
          break;
        }
        case 'balance-sheet': {
          const data = await getBalanceSheet(filter);
          if (seq !== requestSeq) return;
          balanceSheet = data;
          break;
        }
        case 'cash-flow': {
          const data = await getCashFlow(filter);
          if (seq !== requestSeq) return;
          cashFlow = data;
          break;
        }
        case 'equity-changes': {
          const data = await getEquityChanges(filter);
          if (seq !== requestSeq) return;
          equityChanges = data;
          break;
        }
      }
    } catch (err: any) {
      if (seq !== requestSeq) return;
      errorMessage = err?.message || 'Gagal memuat laporan keuangan';
      showToast('error', errorMessage || 'Gagal memuat laporan keuangan');
    } finally {
      if (seq === requestSeq) {
        isLoading = false;
      }
    }
  }

  async function selectTab(tabId: ReportTabId, index: number) {
    activeTab = tabId;
    await tick();
    tabButtonRefs[index]?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    await loadActiveReport(false);
  }

  function handleTabKeydown(e: KeyboardEvent, index: number) {
    let nextIdx: number | null = null;
    if (e.key === 'ArrowRight') nextIdx = (index + 1) % TABS.length;
    else if (e.key === 'ArrowLeft') nextIdx = (index - 1 + TABS.length) % TABS.length;
    else if (e.key === 'Home') nextIdx = 0;
    else if (e.key === 'End') nextIdx = TABS.length - 1;

    if (nextIdx !== null) {
      e.preventDefault();
      const targetBtn = tabButtonRefs[nextIdx];
      targetBtn?.focus();
      targetBtn?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  }

  function handleFilterChanged() {
    invalidateCachedReports();
    loadActiveReport(true);
  }

  function handleTimeModeChange(val: string) {
    const mode = val as 'period' | 'custom' | 'all';
    timeMode = mode;
    if (mode === 'period') {
      if (!selectedPeriodKey && fiscalPeriods.length > 0) {
        selectedPeriodKey = fiscalPeriods[0].period_key;
      }
      handleFilterChanged();
    } else if (mode === 'all') {
      handleFilterChanged();
    }
  }

  function handleExportCSV() {
    try {
      if (activeTab === 'income-statement' && incomeStatement) {
        exportIncomeStatementCSV(incomeStatement);
      } else if (activeTab === 'balance-sheet' && balanceSheet) {
        exportBalanceSheetCSV(balanceSheet);
      } else if (activeTab === 'cash-flow' && cashFlow) {
        exportCashFlowCSV(cashFlow);
      } else if (activeTab === 'equity-changes' && equityChanges) {
        exportEquityChangesCSV(equityChanges);
      } else {
        showToast('error', 'Data laporan belum tersedia untuk diekspor.');
        return;
      }
      showToast('success', 'Laporan berhasil diekspor ke file CSV.');
    } catch {
      showToast('error', 'Gagal mengekspor laporan ke CSV.');
    }
  }

  function handlePrint() {
    window.print();
  }

  onMount(async () => {
    try {
      const periods = await listFiscalPeriods();
      fiscalPeriods = periods || [];
      if (fiscalPeriods.length > 0) {
        const now = new Date();
        const currentKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
        const picked =
          fiscalPeriods.find((p) => p.period_key === currentKey) ||
          fiscalPeriods.find((p) => p.status === 'OPEN') ||
          fiscalPeriods[0];
        if (picked) {
          selectedPeriodKey = picked.period_key;
        }
      } else {
        timeMode = 'all';
      }
    } catch {
      timeMode = 'all';
    }
    await loadActiveReport(true);
  });
</script>

<div class="w-full min-w-0 space-y-5">
  <!-- Print-only Official Report Header -->
  <div class="hidden print:block border-b border-black pb-3 mb-4">
    <h1 class="text-lg font-bold">
      HOSIM-GO • {TABS.find((t) => t.id === activeTab)?.label || 'Laporan Keuangan'}
    </h1>
    <p class="text-xs">
      Periode: {activePeriodLabel} • Dicetak pada {new Date().toLocaleString('id-ID')}
    </p>
  </div>

  <!-- Top Header -->
  <div class="flex flex-col lg:flex-row lg:items-center justify-between gap-4 print:hidden">
    <div class="flex items-center gap-3 min-w-0">
      <div class="w-10 h-10 rounded-xl bg-[#d3e3fd] text-[#041e49] dark:bg-[#0842a0] dark:text-[#d3e3fd] flex items-center justify-center shrink-0 shadow-xs">
        <FileSpreadsheet class="w-5 h-5" />
      </div>
      <div class="min-w-0">
        <h1 class="text-2xl font-bold text-on-surface tracking-tight truncate">
          Laporan Keuangan
        </h1>
        <p class="text-xs sm:text-sm text-on-surface-variant truncate">
          Laba Rugi, Neraca Posisi Keuangan, Arus Kas, dan Perubahan Ekuitas (SAK / Permenkes RI)
        </p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2 shrink-0">
      <M3Button
        variant="outlined"
        size="sm"
        disabled={!hasActiveData || isLoading}
        onclick={handleExportCSV}
      >
        <Download class="w-3.5 h-3.5" />
        <span>Ekspor CSV</span>
      </M3Button>

      <M3Button
        variant="outlined"
        size="sm"
        disabled={!hasActiveData || isLoading}
        onclick={handlePrint}
      >
        <Printer class="w-3.5 h-3.5" />
        <span>Cetak / PDF</span>
      </M3Button>

      <M3Button
        variant="tonal"
        size="sm"
        disabled={isLoading}
        onclick={() => loadActiveReport(true)}
      >
        <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
    </div>
  </div>

  <!-- Accessible Single-Row Tab Bar + Compact Single-Row Filter Bar -->
  <div class="space-y-3 print:hidden">
    <div
      role="tablist"
      aria-label="Jenis Laporan Keuangan"
      class="flex flex-nowrap items-center gap-1 overflow-x-auto border-b border-outline-variant scroll-smooth"
    >
      {#each TABS as tab, idx (tab.id)}
        {@const selected = activeTab === tab.id}
        <button
          bind:this={tabButtonRefs[idx]}
          type="button"
          id="report-tab-{tab.id}"
          role="tab"
          aria-selected={selected}
          tabindex={selected ? 0 : -1}
          onclick={() => selectTab(tab.id, idx)}
          onkeydown={(e) => handleTabKeydown(e, idx)}
          class="report-tab relative flex-none inline-flex items-center gap-2 px-4 py-2.5 text-xs sm:text-sm font-semibold whitespace-nowrap cursor-pointer transition-colors focus:outline-hidden focus-visible:ring-2 focus-visible:ring-[#0b57d0] dark:focus-visible:ring-[#a8c7fa] rounded-t-xl {selected
            ? 'text-[#0b57d0] dark:text-[#a8c7fa]'
            : 'text-on-surface-variant hover:text-on-surface hover:bg-surface-container-low'}"
        >
          <tab.icon class="w-4 h-4 shrink-0" />
          <span>{tab.label}</span>
        </button>
      {/each}
    </div>

    <!-- Single-Row Filter Bar -->
    <div class="p-3 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-wrap items-center gap-2.5">
      <div class="w-full sm:w-40">
        <M3Select
          value={timeMode}
          options={MODE_OPTIONS}
          placeholder="Mode Rentang"
          onchange={handleTimeModeChange}
        />
      </div>

      {#if timeMode === 'period'}
        <div class="w-full sm:w-64">
          <M3Select
            bind:value={selectedPeriodKey}
            options={periodOptions}
            placeholder={fiscalPeriods.length === 0 ? 'Belum ada periode fiskal' : 'Pilih periode fiskal...'}
            disabled={fiscalPeriods.length === 0}
            searchable={fiscalPeriods.length > 6}
            onchange={() => handleFilterChanged()}
          />
        </div>
      {:else if timeMode === 'custom'}
        <div class="w-full sm:w-40">
          <M3DatePicker bind:value={startDate} placeholder="Dari tanggal" inputClass="h-10!" />
        </div>
        <div class="w-full sm:w-40">
          <M3DatePicker bind:value={endDate} placeholder="Sampai tanggal" inputClass="h-10!" />
        </div>
        <M3Button variant="filled" size="sm" class="h-10!" onclick={() => handleFilterChanged()}>
          Terapkan
        </M3Button>
      {:else}
        <div class="h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] flex items-center text-xs font-medium text-on-surface-variant">
          Seluruh histori jurnal berstatus POSTED
        </div>
      {/if}

      {#if showLevelControl}
        <div class="w-full sm:w-48">
          <M3Select
            bind:value={levelStr}
            options={LEVEL_OPTIONS}
            placeholder="Kedalaman COA"
            onchange={() => handleFilterChanged()}
          />
        </div>
      {/if}

      <div class="w-full sm:w-52 sm:ml-auto">
        <M3Select
          bind:value={comparePeriod}
          options={compareOptions}
          placeholder="Periode Pembanding"
          searchable={compareOptions.length > 6}
          onchange={() => handleFilterChanged()}
        />
      </div>
    </div>
  </div>

  <!-- Tab Panels -->
  <div
    role="tabpanel"
    aria-labelledby="report-tab-{activeTab}"
    tabindex={0}
    class="focus:outline-hidden"
  >
    {#if isLoading}
      <div class="space-y-4 animate-pulse" aria-busy="true" aria-label="Memuat laporan keuangan">
        <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
          {#each [1, 2, 3, 4] as _}
            <div class="h-28 rounded-2xl bg-surface-container border border-outline-variant"></div>
          {/each}
        </div>
        <div class="h-80 rounded-2xl bg-surface-container border border-outline-variant"></div>
      </div>
    {:else if errorMessage && !hasActiveData}
      <div class="p-6 rounded-2xl bg-rose-50/70 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800/60 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div class="flex items-start gap-3 text-rose-800 dark:text-rose-200">
          <AlertCircle class="w-5 h-5 shrink-0 mt-0.5" />
          <div>
            <p class="text-sm font-bold">Gagal Memuat Laporan</p>
            <p class="text-xs opacity-90">{errorMessage}</p>
          </div>
        </div>
        <M3Button variant="outlined" size="sm" onclick={() => loadActiveReport(true)}>
          Coba Lagi
        </M3Button>
      </div>
    {:else if activeTab === 'income-statement' && incomeStatement}
      <IncomeStatementTab data={incomeStatement} />
    {:else if activeTab === 'balance-sheet' && balanceSheet}
      <BalanceSheetTab data={balanceSheet} />
    {:else if activeTab === 'cash-flow' && cashFlow}
      <CashFlowTab data={cashFlow} />
    {:else if activeTab === 'equity-changes' && equityChanges}
      <EquityChangesTab data={equityChanges} />
    {/if}
  </div>
</div>

<!-- Floating Toast Feedback -->
{#if toast}
  <div
    role="status"
    aria-live="polite"
    class="fixed bottom-6 right-6 z-50 max-w-sm px-4 py-3 rounded-2xl shadow-xl border flex items-center gap-2.5 text-xs font-semibold print:hidden {toast.type === 'success'
      ? 'bg-emerald-50 border-emerald-200 text-emerald-900 dark:bg-emerald-950 dark:border-emerald-800 dark:text-emerald-100'
      : 'bg-rose-50 border-rose-200 text-rose-900 dark:bg-rose-950 dark:border-rose-800 dark:text-rose-100'}"
  >
    {#if toast.type === 'success'}
      <CheckCircle2 class="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
    {:else}
      <AlertCircle class="w-4 h-4 text-rose-600 dark:text-rose-400 shrink-0" />
    {/if}
    <span class="flex-1">{toast.message}</span>
    <button
      type="button"
      onclick={() => (toast = null)}
      aria-label="Tutup notifikasi"
      class="p-1 rounded-full hover:bg-black/5 dark:hover:bg-white/10 cursor-pointer"
    >
      <X class="w-3.5 h-3.5" />
    </button>
  </div>
{/if}

<style>
  /* Shape indicator for selected tab (WCAG 1.4.1 & forced-colors compatible) */
  .report-tab[aria-selected='true']::after {
    content: '';
    position: absolute;
    inset: auto 0 0;
    border-block-end: 3px solid currentColor;
    border-radius: 3px 3px 0 0;
  }
</style>
