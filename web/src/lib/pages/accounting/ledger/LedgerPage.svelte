<script lang="ts">
  import { onMount } from "svelte";
  import {
    BookOpen,
    Scale,
    Search,
    RefreshCw,
    Calendar,
    ArrowUpRight,
    ArrowDownLeft,
    Wallet,
    CheckCircle2,
    AlertCircle,
    Building2,
    Filter,
    ChevronDown,
    FileSpreadsheet,
    Layers,
  } from "@lucide/svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import {
    getAccounts,
    getPostableAccounts,
    getAccountLedger,
    getTrialBalance,
    listFiscalPeriods,
  } from "$lib/api/accounting";
  import type { AccountRecord } from "$lib/types/accounting/account";
  import type { FiscalPeriodRecord } from "$lib/types/accounting/fiscalPeriod";
  import type {
    LedgerAccountRecord,
    TrialBalanceResult,
    TrialBalanceItemRecord,
  } from "$lib/types/accounting/ledger";

  let { onBackToLauncher }: { onBackToLauncher?: () => void } = $props();

  // Navigation tab: 'ledger' | 'trial_balance'
  let activeTab = $state<"ledger" | "trial_balance">("ledger");

  // Shared state
  let accounts = $state<AccountRecord[]>([]);
  let isLoadingAccounts = $state(false);
  let isLoadingData = $state(false);
  let errorMessage = $state<string | null>(null);

  // Time Range Filter Mode: 'period' | 'custom' | 'all'
  let timeFilterMode = $state<"period" | "custom" | "all">("period");
  let fiscalPeriods = $state<FiscalPeriodRecord[]>([]);
  let isLoadingPeriods = $state(false);
  let selectedPeriodKey = $state<string>("");

  // Filters
  let selectedAccountId = $state<string>("");
  let accountSearchQuery = $state<string>("");
  let startDate = $state<string>("");
  let endDate = $state<string>("");
  let fiscalPeriod = $state<string>("");

  // Ledger state
  let ledgerData = $state<LedgerAccountRecord | null>(null);

  // Trial Balance state
  let trialBalanceData = $state<TrialBalanceResult | null>(null);
  let trialBalanceSearch = $state<string>("");
  let selectedTypeFilter = $state<string>("ALL");

  // Formatter uang rupiah
  function formatIDR(val: number | undefined | null): string {
    if (val === undefined || val === null || isNaN(val)) return "Rp 0";
    return new Intl.NumberFormat("id-ID", {
      style: "currency",
      currency: "IDR",
      minimumFractionDigits: 0,
      maximumFractionDigits: 2,
    }).format(val);
  }

  // Filter accounts list for dropdown search
  let filteredAccounts = $derived(
    accounts.filter((a) => {
      if (!accountSearchQuery) return true;
      const q = accountSearchQuery.toLowerCase();
      return (
        a.code.toLowerCase().includes(q) ||
        a.name.toLowerCase().includes(q) ||
        (a.bank_name && a.bank_name.toLowerCase().includes(q))
      );
    }),
  );

  // Filter trial balance items
  let filteredTrialBalanceItems = $derived(
    trialBalanceData?.items.filter((item: TrialBalanceItemRecord) => {
      // Type filter
      if (
        selectedTypeFilter !== "ALL" &&
        item.account_type !== selectedTypeFilter
      ) {
        return false;
      }
      // Search query
      if (trialBalanceSearch) {
        const q = trialBalanceSearch.toLowerCase();
        return (
          item.account_code.toLowerCase().includes(q) ||
          item.account_name.toLowerCase().includes(q)
        );
      }
      return true;
    }) || [],
  );

  // Menentukan akun default secara dinamis dan generik (tanpa hardcode kode akun tertentu)
  function findDefaultAccount(list: AccountRecord[]): AccountRecord | undefined {
    // 1. Cek riwayat akun yang terakhir dibuka pengguna di browser (user continuity)
    try {
      const lastId = localStorage.getItem("hosim_ledger_last_account_id");
      if (lastId) {
        const saved = list.find((a) => a.id === lastId && a.is_postable);
        if (saved) return saved;
      }
    } catch (e) {}

    // 2. Prioritaskan akun Kas / Bank (Treasury) pertama yang siap digunakan transaksi
    const treasury = list.find(
      (a) => (a.is_treasury_account || (a as any).is_treasury) && a.is_postable,
    );
    if (treasury) return treasury;

    // 3. Prioritaskan akun Aset postable pertama
    const asset = list.find((a) => a.type === "ASSET" && a.is_postable);
    if (asset) return asset;

    // 4. Fallback ke akun transaksi (postable) apa pun yang pertama terdaftar
    return list.find((a) => a.is_postable);
  }

  function handleAccountChange() {
    if (selectedAccountId) {
      try {
        localStorage.setItem("hosim_ledger_last_account_id", selectedAccountId);
      } catch (e) {}
    }
    loadLedger();
  }

  async function loadInitialAccounts() {
    isLoadingAccounts = true;
    errorMessage = null;
    try {
      const res: any = await getAccounts({ limit: 100, is_active: true });
      let list: AccountRecord[] = Array.isArray(res) ? res : res?.items || [];

      // Fallback: jika list kosong, ambil akun postable langsung
      if (!list || list.length === 0) {
        const postables = await getPostableAccounts();
        if (Array.isArray(postables) && postables.length > 0) {
          list = postables;
        }
      }

      accounts = list;

      // Pilih default akun secara dinamis
      const defaultAcc = findDefaultAccount(accounts);
      if (defaultAcc) {
        selectedAccountId = defaultAcc.id;
      }

      if (selectedAccountId) {
        await loadLedger();
      }
    } catch (err: any) {
      console.error("Gagal memuat daftar bagan akun:", err);
      try {
        const postables = await getPostableAccounts();
        if (Array.isArray(postables) && postables.length > 0) {
          accounts = postables;
          const defaultAcc = findDefaultAccount(postables);
          if (defaultAcc) {
            selectedAccountId = defaultAcc.id;
            await loadLedger();
          }
          return;
        }
      } catch (fallbackErr) {
        console.error("Fallback getPostableAccounts juga gagal:", fallbackErr);
      }
      errorMessage = err?.message || "Gagal memuat daftar bagan akun";
    } finally {
      isLoadingAccounts = false;
    }
  }

  async function loadLedger() {
    if (!selectedAccountId) return;
    isLoadingData = true;
    errorMessage = null;
    try {
      const data = await getAccountLedger(selectedAccountId, {
        start_date: startDate || undefined,
        end_date: endDate || undefined,
        fiscal_period: fiscalPeriod || undefined,
      });
      ledgerData = data;
    } catch (err: any) {
      errorMessage = err?.message || "Gagal memuat data buku besar akun";
    } finally {
      isLoadingData = false;
    }
  }

  async function loadTrialBalance() {
    isLoadingData = true;
    errorMessage = null;
    try {
      const data = await getTrialBalance({
        start_date: startDate || undefined,
        end_date: endDate || undefined,
        fiscal_period: fiscalPeriod || undefined,
      });
      trialBalanceData = data;
    } catch (err: any) {
      errorMessage = err?.message || "Gagal memuat neraca saldo";
    } finally {
      isLoadingData = false;
    }
  }

  async function handleTabChange(tab: "ledger" | "trial_balance") {
    activeTab = tab;
    if (tab === "ledger") {
      if (!ledgerData && selectedAccountId) {
        await loadLedger();
      }
    } else {
      if (!trialBalanceData) {
        await loadTrialBalance();
      }
    }
  }

  // Label deskripsi periode yang sedang aktif difilter
  let activePeriodDisplay = $derived.by(() => {
    if (timeFilterMode === "period") {
      const p = fiscalPeriods.find((item) => item.period_key === selectedPeriodKey);
      return p ? `${p.name} (${p.period_key})` : selectedPeriodKey || "Periode Fiskal";
    }
    if (timeFilterMode === "custom") {
      if (startDate && endDate) return `${startDate} s/d ${endDate}`;
      if (startDate) return `Sejak ${startDate}`;
      if (endDate) return `Hingga ${endDate}`;
      return "Rentang Kustom";
    }
    return "Sepanjang Waktu";
  });

  async function loadInitialFiscalPeriods() {
    isLoadingPeriods = true;
    try {
      const list = await listFiscalPeriods();
      fiscalPeriods = list || [];

      if (fiscalPeriods.length > 0) {
        const now = new Date();
        const currentMonthKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;

        const matchedCurrent = fiscalPeriods.find((p) => p.period_key === currentMonthKey);
        const openPeriod = fiscalPeriods.find((p) => p.status === "OPEN");
        const defaultPeriod = matchedCurrent || openPeriod || fiscalPeriods[0];

        if (defaultPeriod) {
          selectedPeriodKey = defaultPeriod.period_key;
          fiscalPeriod = defaultPeriod.period_key;
          startDate = defaultPeriod.start_date;
          endDate = defaultPeriod.end_date;
        }
      }
    } catch (err) {
      console.error("Gagal memuat daftar periode fiskal:", err);
    } finally {
      isLoadingPeriods = false;
    }
  }

  function handleTimeFilterModeChange(newMode: "period" | "custom" | "all") {
    timeFilterMode = newMode;
    if (newMode === "period") {
      const p = fiscalPeriods.find((item) => item.period_key === selectedPeriodKey);
      if (p) {
        fiscalPeriod = p.period_key;
        startDate = p.start_date;
        endDate = p.end_date;
      } else if (fiscalPeriods.length > 0) {
        selectedPeriodKey = fiscalPeriods[0].period_key;
        fiscalPeriod = fiscalPeriods[0].period_key;
        startDate = fiscalPeriods[0].start_date;
        endDate = fiscalPeriods[0].end_date;
      }
      handleFilterSubmit();
    } else if (newMode === "all") {
      fiscalPeriod = "";
      startDate = "";
      endDate = "";
      handleFilterSubmit();
    }
    // jika 'custom', pertahankan tanggal yang ada agar user bisa atur lalu klik Terapkan
  }

  function handleFiscalPeriodChange(e: Event) {
    selectedPeriodKey = (e.target as HTMLSelectElement).value;
    const p = fiscalPeriods.find((item) => item.period_key === selectedPeriodKey);
    if (p) {
      fiscalPeriod = p.period_key;
      startDate = p.start_date;
      endDate = p.end_date;
    }
    handleFilterSubmit();
  }

  function handleFilterSubmit(e?: Event) {
    if (e) e.preventDefault();

    if (timeFilterMode === "period") {
      const p = fiscalPeriods.find((item) => item.period_key === selectedPeriodKey);
      if (p) {
        fiscalPeriod = p.period_key;
        startDate = p.start_date;
        endDate = p.end_date;
      }
    } else if (timeFilterMode === "all") {
      fiscalPeriod = "";
      startDate = "";
      endDate = "";
    } else if (timeFilterMode === "custom") {
      fiscalPeriod = "";
    }

    if (activeTab === "ledger") {
      loadLedger();
    } else {
      loadTrialBalance();
    }
  }

  function resetFilters() {
    timeFilterMode = "period";
    if (fiscalPeriods.length > 0) {
      const now = new Date();
      const currentMonthKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
      const defaultPeriod =
        fiscalPeriods.find((p) => p.period_key === currentMonthKey) ||
        fiscalPeriods.find((p) => p.status === "OPEN") ||
        fiscalPeriods[0];
      if (defaultPeriod) {
        selectedPeriodKey = defaultPeriod.period_key;
        fiscalPeriod = defaultPeriod.period_key;
        startDate = defaultPeriod.start_date;
        endDate = defaultPeriod.end_date;
      }
    } else {
      fiscalPeriod = "";
      startDate = "";
      endDate = "";
    }
    handleFilterSubmit();
  }

  onMount(async () => {
    await loadInitialFiscalPeriods();
    await loadInitialAccounts();
  });
</script>

<div class="w-full min-w-0 space-y-6">
  <!-- Top Header Banner -->
  <div
    class="flex flex-col md:flex-row md:items-center justify-between gap-4 pb-4 border-b border-surface-container-high"
  >
    <div>
      <div class="flex items-center gap-3">
        <div
          class="w-10 h-10 rounded-xl bg-indigo-100 text-indigo-700 flex items-center justify-center font-bold shadow-sm"
        >
          <BookOpen class="w-5 h-5" />
        </div>
        <div>
          <h1 class="text-2xl font-bold text-on-surface tracking-tight">
            Buku Besar & Neraca Saldo
          </h1>
          <p class="text-sm text-on-surface-variant">
            Pusat penelusuran mutasi akun akuntansi, saldo berjalan, dan
            keseimbangan neraca keuangan keluarga.
          </p>
        </div>
      </div>
    </div>

    <!-- Tab Selector Buttons -->
    <div
      class="flex items-center gap-2 bg-surface-container p-1 rounded-xl border border-outline-variant"
    >
      <button
        type="button"
        onclick={() => handleTabChange("ledger")}
        class="flex items-center gap-2 px-4 py-2 text-sm font-medium rounded-lg transition-all {activeTab ===
        'ledger'
          ? 'bg-surface shadow-sm text-indigo-700 font-semibold'
          : 'text-on-surface-variant hover:text-on-surface'}"
      >
        <BookOpen class="w-4 h-4" />
        Buku Besar (General Ledger)
      </button>

      <button
        type="button"
        onclick={() => handleTabChange("trial_balance")}
        class="flex items-center gap-2 px-4 py-2 text-sm font-medium rounded-lg transition-all {activeTab ===
        'trial_balance'
          ? 'bg-surface shadow-sm text-indigo-700 font-semibold'
          : 'text-on-surface-variant hover:text-on-surface'}"
      >
        <Scale class="w-4 h-4" />
        Neraca Saldo (Trial Balance)
      </button>
    </div>
  </div>

  <!-- Alert Message -->
  {#if errorMessage}
    <div
      class="p-4 rounded-xl bg-error-container text-on-error-container flex items-center gap-3 border border-error/20"
    >
      <AlertCircle class="w-5 h-5 flex-shrink-0" />
      <p class="text-sm">{errorMessage}</p>
    </div>
  {/if}

  <!-- TAB 1: BUKU BESAR (GENERAL LEDGER) -->
  {#if activeTab === "ledger"}
    <!-- Control Bar & Filters -->
    <div
      class="bg-surface p-5 rounded-2xl border border-outline-variant shadow-sm space-y-4"
    >
      <form
        onsubmit={handleFilterSubmit}
        class="grid grid-cols-1 md:grid-cols-12 gap-3 items-end"
      >
        <!-- Account Dropdown Picker (md:col-span-4) -->
        <div class="md:col-span-4 space-y-1">
          <div class="flex items-center justify-between">
            <label
              for="account-select"
              class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant flex items-center gap-1.5"
            >
              <BookOpen class="w-3.5 h-3.5 text-indigo-600" />
              <span>Pilih Akun Buku Besar</span>
            </label>
            <span class="text-[11px] text-indigo-700 font-medium"
              >{accounts.length} akun terdaftar</span
            >
          </div>
          <div class="relative">
            <select
              id="account-select"
              bind:value={selectedAccountId}
              onchange={handleAccountChange}
              disabled={isLoadingAccounts}
              class="w-full bg-surface-container border border-outline-variant rounded-xl px-3.5 py-2.5 text-sm text-on-surface font-medium focus:ring-2 focus:ring-indigo-500 focus:outline-none transition appearance-none disabled:opacity-60 pr-8"
            >
              {#if isLoadingAccounts}
                <option value="" disabled selected>Memuat daftar akun...</option
                >
              {:else if accounts.length === 0}
                <option value="" disabled selected
                  >Tidak ada akun ditemukan (Periksa koneksi)</option
                >
              {:else}
                <option value="" disabled selected={!selectedAccountId}>
                  -- Pilih Akun ({accounts.length} Akun Tersedia) --
                </option>
                {#each ["ASSET", "LIABILITY", "EQUITY", "REVENUE", "EXPENSE"] as typeGroup}
                  {@const typeAccounts = accounts.filter(
                    (a) => a.type?.toUpperCase() === typeGroup,
                  )}
                  {#if typeAccounts.length > 0}
                    <optgroup
                      label="─── {typeGroup} ({typeAccounts.length} Akun) ───"
                    >
                      {#each typeAccounts as acc}
                        <option value={acc.id} disabled={!acc.is_postable}>
                          {acc.code} — {acc.name}
                          {!acc.is_postable ? " [HEADER]" : ""}
                          {acc.bank_name ? `(${acc.bank_name})` : ""}
                        </option>
                      {/each}
                    </optgroup>
                  {/if}
                {/each}
                {@const otherAccounts = accounts.filter(
                  (a) =>
                    ![
                      "ASSET",
                      "LIABILITY",
                      "EQUITY",
                      "REVENUE",
                      "EXPENSE",
                    ].includes(a.type?.toUpperCase()),
                  )}
                {#if otherAccounts.length > 0}
                  <optgroup
                    label="─── LAINNYA ({otherAccounts.length} Akun) ───"
                  >
                    {#each otherAccounts as acc}
                      <option value={acc.id} disabled={!acc.is_postable}>
                        {acc.code} — {acc.name}
                        {!acc.is_postable ? " [HEADER]" : ""}
                      </option>
                    {/each}
                  </optgroup>
                {/if}
              {/if}
            </select>
            <ChevronDown
              class="w-4 h-4 absolute right-3 top-3 text-on-surface-variant pointer-events-none"
            />
          </div>
        </div>

        <!-- Mode Rentang Waktu (md:col-span-2) -->
        <div class="md:col-span-2 space-y-1">
          <label
            for="filter-mode-select"
            class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant flex items-center gap-1.5"
          >
            <Calendar class="w-3.5 h-3.5 text-indigo-600" />
            <span>Tipe Rentang</span>
          </label>
          <div class="relative">
            <select
              id="filter-mode-select"
              value={timeFilterMode}
              onchange={(e) =>
                handleTimeFilterModeChange(
                  (e.target as HTMLSelectElement).value as any,
                )}
              class="w-full bg-surface-container border border-outline-variant rounded-xl px-3 py-2.5 text-sm text-on-surface font-medium focus:ring-2 focus:ring-indigo-500 focus:outline-none transition appearance-none pr-8"
            >
              <option value="period">Periode Fiskal</option>
              <option value="custom">Custom Range</option>
              <option value="all">Semua Waktu</option>
            </select>
            <ChevronDown
              class="w-4 h-4 absolute right-3 top-3 text-on-surface-variant pointer-events-none"
            />
          </div>
        </div>

        <!-- Dynamic Control (md:col-span-4) -->
        {#if timeFilterMode === "period"}
          <div class="md:col-span-4 space-y-1">
            <div class="flex items-center justify-between">
              <label
                for="period-select"
                class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant"
              >
                Pilihan Periode Fiskal
              </label>
              {#if fiscalPeriods.length > 0}
                <span class="text-[11px] text-slate-500 font-medium">
                  {fiscalPeriods.length} Periode
                </span>
              {/if}
            </div>
            <div class="relative">
              <select
                id="period-select"
                value={selectedPeriodKey}
                onchange={handleFiscalPeriodChange}
                disabled={isLoadingPeriods || fiscalPeriods.length === 0}
                class="w-full bg-surface-container border border-outline-variant rounded-xl px-3.5 py-2.5 text-sm text-on-surface font-medium focus:ring-2 focus:ring-indigo-500 focus:outline-none transition appearance-none disabled:opacity-60 pr-8"
              >
                {#if isLoadingPeriods}
                  <option value="" disabled selected>Memuat periode...</option>
                {:else if fiscalPeriods.length === 0}
                  <option value="" disabled selected
                    >Tidak ada periode fiskal</option
                  >
                {:else}
                  {#each fiscalPeriods as p}
                    <option value={p.period_key}>
                      {p.name} ({p.period_key}) {p.status === "OPEN"
                        ? "• Buka"
                        : p.status === "LOCKED"
                          ? "🔒 Kunci"
                          : "✓ Tutup"}
                    </option>
                  {/each}
                {/if}
              </select>
              <ChevronDown
                class="w-4 h-4 absolute right-3 top-3 text-on-surface-variant pointer-events-none"
              />
            </div>
          </div>
        {:else if timeFilterMode === "custom"}
          <div class="md:col-span-4 grid grid-cols-2 gap-2">
            <div class="space-y-1">
              <label
                for="start-date"
                class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant block truncate"
              >
                Dari Tanggal
              </label>
              <input
                id="start-date"
                type="date"
                bind:value={startDate}
                class="w-full bg-surface-container border border-outline-variant rounded-xl px-2.5 py-2 text-sm text-on-surface focus:ring-2 focus:ring-indigo-500 focus:outline-none transition"
              />
            </div>
            <div class="space-y-1">
              <label
                for="end-date"
                class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant block truncate"
              >
                Sampai Tanggal
              </label>
              <input
                id="end-date"
                type="date"
                bind:value={endDate}
                class="w-full bg-surface-container border border-outline-variant rounded-xl px-2.5 py-2 text-sm text-on-surface focus:ring-2 focus:ring-indigo-500 focus:outline-none transition"
              />
            </div>
          </div>
        {:else}
          <div class="md:col-span-4 space-y-1">
            <span
              class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant block"
              >Cakupan Mutasi</span
            >
            <div
              class="flex items-center h-[42px] px-3.5 bg-surface-container rounded-xl border border-outline-variant text-xs text-on-surface-variant"
            >
              <span class="truncate font-medium text-slate-600"
                >Seluruh riwayat sejak saldo awal (tanpa batas tanggal)</span
              >
            </div>
          </div>
        {/if}

        <!-- Actions (md:col-span-2) -->
        <div class="md:col-span-2 flex items-center gap-2">
          <button
            type="submit"
            disabled={isLoadingData}
            class="flex-1 bg-indigo-600 hover:bg-indigo-700 text-white font-medium px-4 py-2.5 rounded-xl transition shadow-sm flex items-center justify-center gap-2 text-sm disabled:opacity-50"
          >
            {#if isLoadingData}
              <RefreshCw class="w-4 h-4 animate-spin" />
            {:else}
              <Filter class="w-4 h-4" />
            {/if}
            <span>Terapkan</span>
          </button>

          <button
            type="button"
            onclick={resetFilters}
            class="px-3 py-2.5 rounded-xl border border-outline-variant text-on-surface-variant hover:bg-surface-container transition text-sm"
            title="Reset ke Periode Aktif"
          >
            <RefreshCw class="w-4 h-4" />
          </button>
        </div>
      </form>
    </div>

    <!-- Active Account Details & KPI Cards -->
    {#if ledgerData}
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <!-- Saldo Awal -->
        <div
          class="bg-surface p-4 rounded-2xl border border-outline-variant shadow-sm flex flex-col justify-between"
        >
          <div
            class="flex items-center justify-between text-on-surface-variant mb-1"
          >
            <span class="text-xs font-semibold uppercase tracking-wider"
              >Saldo Awal</span
            >
            <Wallet class="w-4 h-4 text-slate-400" />
          </div>
          <div class="text-xl font-bold text-on-surface">
            {formatIDR(ledgerData.opening_balance)}
          </div>
          <p class="text-xs text-on-surface-variant mt-1">
            Saldo sebelum periode filter
          </p>
        </div>

        <!-- Total Debit -->
        <div
          class="bg-surface p-4 rounded-2xl border border-outline-variant shadow-sm flex flex-col justify-between"
        >
          <div
            class="flex items-center justify-between text-on-surface-variant mb-1"
          >
            <span
              class="text-xs font-semibold uppercase tracking-wider text-emerald-700"
              >Total Mutasi Debit</span
            >
            <ArrowUpRight class="w-4 h-4 text-emerald-600" />
          </div>
          <div class="text-xl font-bold text-emerald-700">
            {formatIDR(ledgerData.total_debit)}
          </div>
          <p class="text-xs text-on-surface-variant mt-1">
            Akumulasi mutasi posisi Debit
          </p>
        </div>

        <!-- Total Kredit -->
        <div
          class="bg-surface p-4 rounded-2xl border border-outline-variant shadow-sm flex flex-col justify-between"
        >
          <div
            class="flex items-center justify-between text-on-surface-variant mb-1"
          >
            <span
              class="text-xs font-semibold uppercase tracking-wider text-amber-700"
              >Total Mutasi Kredit</span
            >
            <ArrowDownLeft class="w-4 h-4 text-amber-600" />
          </div>
          <div class="text-xl font-bold text-amber-700">
            {formatIDR(ledgerData.total_credit)}
          </div>
          <p class="text-xs text-on-surface-variant mt-1">
            Akumulasi mutasi posisi Kredit
          </p>
        </div>

        <!-- Saldo Akhir -->
        <div
          class="bg-indigo-50/50 p-4 rounded-2xl border border-indigo-200 shadow-sm flex flex-col justify-between"
        >
          <div class="flex items-center justify-between text-indigo-900 mb-1">
            <span class="text-xs font-semibold uppercase tracking-wider"
              >Saldo Akhir</span
            >
            <span
              class="text-xs px-2 py-0.5 rounded-full bg-indigo-100 text-indigo-800 font-semibold"
            >
              {ledgerData.position}
            </span>
          </div>
          <div class="text-2xl font-black text-indigo-900">
            {formatIDR(ledgerData.ending_balance)}
          </div>
          <p class="text-xs text-indigo-700 mt-1">
            Posisi saldo berjalan per saat ini
          </p>
        </div>
      </div>

      <!-- Ledger Transactions Table -->
      <div
        class="w-full max-w-full bg-surface rounded-2xl border border-outline-variant shadow-sm overflow-hidden"
      >
        <div
          class="p-4 border-b border-surface-container-high flex flex-col sm:flex-row items-start sm:items-center justify-between gap-3 bg-surface-container-low"
        >
          <div>
            <h2 class="font-bold text-on-surface flex items-center gap-2">
              <span
                >Buku Besar: <strong class="text-indigo-700"
                  >{ledgerData.account_code} - {ledgerData.account_name}</strong
                ></span
              >
              {#if ledgerData.is_treasury}
                <span
                  class="text-xs bg-emerald-100 text-emerald-800 px-2 py-0.5 rounded-full font-medium flex items-center gap-1"
                >
                  <Building2 class="w-3 h-3" />
                  {ledgerData.bank_name || "Bank Operasional"}
                </span>
              {/if}
            </h2>
            <p class="text-xs text-on-surface-variant mt-0.5">
              Klasifikasi: <span class="font-medium text-on-surface"
                >{ledgerData.account_type}</span
              >
              | Saldo Normal:
              <span class="font-medium text-on-surface"
                >{ledgerData.position}</span
              >
            </p>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <span
              class="text-xs text-indigo-700 bg-indigo-50 px-3 py-1.5 rounded-xl border border-indigo-200 flex items-center gap-1.5 font-medium"
            >
              <Calendar class="w-3.5 h-3.5" />
              <span>{activePeriodDisplay}</span>
            </span>
            <div
              class="text-xs text-on-surface-variant bg-surface px-3 py-1.5 rounded-xl border border-outline-variant"
            >
              Menampilkan <strong>{ledgerData.entries_count}</strong> mutasi voucher
            </div>
          </div>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-sm">
            <thead
              class="bg-surface-container text-xs font-semibold uppercase tracking-wider text-on-surface-variant border-b border-outline-variant"
            >
              <tr>
                <th class="py-3 px-4">Tanggal</th>
                <th class="py-3 px-4">No. Voucher</th>
                <th class="py-3 px-4">Uraian / Deskripsi</th>
                <th class="py-3 px-4">No. Ref</th>
                <th class="py-3 px-4 text-right">Debit</th>
                <th class="py-3 px-4 text-right">Kredit</th>
                <th class="py-3 px-4 text-right">Saldo Berjalan</th>
                <th class="py-3 px-4">Memo / Catatan</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-surface-container-high">
              <!-- Baris Saldo Awal -->
              <tr
                class="bg-surface-container-lowest font-medium text-on-surface-variant"
              >
                <td class="py-3 px-4 text-xs">-</td>
                <td class="py-3 px-4 text-xs font-mono">-</td>
                <td class="py-3 px-4 italic font-semibold text-on-surface"
                  >Saldo Awal Sebelum Periode</td
                >
                <td class="py-3 px-4 text-xs">-</td>
                <td class="py-3 px-4 text-right">-</td>
                <td class="py-3 px-4 text-right">-</td>
                <td class="py-3 px-4 text-right font-bold text-on-surface"
                  >{formatIDR(ledgerData.opening_balance)}</td
                >
                <td class="py-3 px-4 text-xs text-on-surface-variant"
                  >Carry forward balance</td
                >
              </tr>

              {#if ledgerData.entries.length === 0}
                <tr>
                  <td
                    colspan="8"
                    class="text-center py-8 text-on-surface-variant text-sm"
                  >
                    Belum ada mutasi transaksi pada periode yang dipilih.
                  </td>
                </tr>
              {:else}
                {#each ledgerData.entries as entry}
                  <tr class="hover:bg-surface-container-low transition">
                    <td
                      class="py-3 px-4 text-xs font-sans tabular-nums whitespace-nowrap"
                      >{entry.entry_date}</td
                    >
                    <td
                      class="py-3 px-4 font-sans tabular-nums font-semibold text-indigo-700 whitespace-nowrap"
                      >{entry.entry_number}</td
                    >
                    <td class="py-3 px-4 max-w-xs font-medium text-on-surface"
                      >{entry.description}</td
                    >
                    <td
                      class="py-3 px-4 text-xs text-on-surface-variant whitespace-nowrap"
                      >{entry.reference_number || "-"}</td
                    >
                    <td
                      class="py-3 px-4 text-right font-medium {entry.debit > 0
                        ? 'text-emerald-700'
                        : 'text-slate-400'}"
                    >
                      {entry.debit > 0 ? formatIDR(entry.debit) : "-"}
                    </td>
                    <td
                      class="py-3 px-4 text-right font-medium {entry.credit > 0
                        ? 'text-amber-700'
                        : 'text-slate-400'}"
                    >
                      {entry.credit > 0 ? formatIDR(entry.credit) : "-"}
                    </td>
                    <td
                      class="py-3 px-4 text-right font-bold text-indigo-950 bg-indigo-50/20 whitespace-nowrap"
                    >
                      {formatIDR(entry.balance)}
                    </td>
                    <td class="py-3 px-4 text-xs text-on-surface-variant italic"
                      >{entry.memo || "-"}</td
                    >
                  </tr>
                {/each}
              {/if}
            </tbody>
            <tfoot
              class="bg-surface-container font-semibold text-sm border-t border-outline-variant"
            >
              <tr>
                <td
                  colspan="4"
                  class="py-3 px-4 text-right uppercase tracking-wider text-xs font-bold text-on-surface-variant"
                >
                  Total Mutasi & Saldo Akhir:
                </td>
                <td class="py-3 px-4 text-right text-emerald-800 font-bold"
                  >{formatIDR(ledgerData.total_debit)}</td
                >
                <td class="py-3 px-4 text-right text-amber-800 font-bold"
                  >{formatIDR(ledgerData.total_credit)}</td
                >
                <td
                  class="py-3 px-4 text-right text-indigo-900 font-extrabold text-base bg-indigo-100/50"
                  >{formatIDR(ledgerData.ending_balance)}</td
                >
                <td></td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    {/if}

    <!-- TAB 2: NERACA SALDO (TRIAL BALANCE) -->
  {:else if activeTab === "trial_balance"}
    <!-- Trial Balance Status Banner -->
    {#if trialBalanceData}
      <div
        class="p-5 rounded-2xl border shadow-sm flex flex-col md:flex-row items-start md:items-center justify-between gap-4 {trialBalanceData.is_balanced
          ? 'bg-emerald-50/60 border-emerald-200'
          : 'bg-red-50/60 border-red-200'}"
      >
        <div class="flex items-center gap-3">
          {#if trialBalanceData.is_balanced}
            <div
              class="w-10 h-10 rounded-xl bg-emerald-100 text-emerald-700 flex items-center justify-center font-bold"
            >
              <CheckCircle2 class="w-6 h-6" />
            </div>
            <div>
              <div class="flex items-center gap-2">
                <h2 class="text-lg font-bold text-emerald-950">
                  Neraca Saldo SEIMBANG (Balanced)
                </h2>
                <span
                  class="text-xs bg-emerald-200 text-emerald-800 px-2 py-0.5 rounded-full font-bold"
                  >Balance OK</span
                >
                <span
                  class="text-xs bg-indigo-100 text-indigo-800 px-2.5 py-0.5 rounded-full font-semibold flex items-center gap-1"
                >
                  <Calendar class="w-3 h-3" />
                  {activePeriodDisplay}
                </span>
              </div>
              <p class="text-xs text-emerald-800 mt-0.5">
                Total Debit dan Total Kredit bernilai sama persis. Tidak
                ditemukan selisih pada pembukuan.
              </p>
            </div>
          {:else}
            <div
              class="w-10 h-10 rounded-xl bg-red-100 text-red-700 flex items-center justify-center font-bold"
            >
              <AlertCircle class="w-6 h-6" />
            </div>
            <div>
              <h2 class="text-lg font-bold text-red-950">
                Neraca Saldo TIDAK SEIMBANG
              </h2>
              <p class="text-xs text-red-800 mt-0.5">
                Ditemukan selisih transaksi sebesar <strong
                  >{formatIDR(trialBalanceData.discrepancy)}</strong
                >.
              </p>
            </div>
          {/if}
        </div>

        <div
          class="flex items-center gap-4 bg-white/80 px-4 py-2.5 rounded-xl border border-outline-variant/60 shadow-sm"
        >
          <div>
            <span
              class="text-xs text-on-surface-variant uppercase tracking-wider block font-semibold"
              >Total Debit</span
            >
            <span class="text-base font-bold text-emerald-800"
              >{formatIDR(trialBalanceData.total_debit_balance)}</span
            >
          </div>
          <div class="h-8 w-px bg-outline-variant"></div>
          <div>
            <span
              class="text-xs text-on-surface-variant uppercase tracking-wider block font-semibold"
              >Total Kredit</span
            >
            <span class="text-base font-bold text-amber-800"
              >{formatIDR(trialBalanceData.total_credit_balance)}</span
            >
          </div>
        </div>
      </div>
    {/if}

    <!-- Filter & Search for Trial Balance -->
    <div
      class="bg-surface p-4 rounded-2xl border border-outline-variant shadow-sm flex flex-col sm:flex-row items-center justify-between gap-3"
    >
      <div class="relative flex-1 w-full sm:w-auto">
        <Search
          class="w-4 h-4 absolute left-3.5 top-3 text-on-surface-variant"
        />
        <input
          type="text"
          bind:value={trialBalanceSearch}
          placeholder="Cari kode akun atau nama akun..."
          class="w-full bg-surface-container border border-outline-variant rounded-xl pl-10 pr-4 py-2 text-sm text-on-surface focus:ring-2 focus:ring-indigo-500 focus:outline-none"
        />
      </div>

      <!-- Classification Selector -->
      <div class="flex items-center gap-2 overflow-x-auto w-full sm:w-auto">
        {#each ["ALL", "ASSET", "LIABILITY", "EQUITY", "REVENUE", "EXPENSE"] as cat}
          <button
            type="button"
            onclick={() => (selectedTypeFilter = cat)}
            class="px-3 py-1.5 rounded-xl text-xs font-semibold whitespace-nowrap transition {selectedTypeFilter ===
            cat
              ? 'bg-indigo-600 text-white shadow-sm'
              : 'bg-surface-container text-on-surface-variant hover:bg-surface-container-high'}"
          >
            {cat}
          </button>
        {/each}

        <button
          type="button"
          onclick={loadTrialBalance}
          disabled={isLoadingData}
          class="p-2 rounded-xl border border-outline-variant text-on-surface-variant hover:bg-surface-container transition"
          title="Muat Ulang Neraca Saldo"
        >
          <RefreshCw class="w-4 h-4 {isLoadingData ? 'animate-spin' : ''}" />
        </button>
      </div>
    </div>

    <!-- Trial Balance Table -->
    <div
      class="w-full max-w-full bg-surface rounded-2xl border border-outline-variant shadow-sm overflow-hidden"
    >
      <div class="overflow-x-auto w-full">
        <table class="w-full text-left text-sm">
          <thead
            class="bg-surface-container text-xs font-semibold uppercase tracking-wider text-on-surface-variant border-b border-outline-variant"
          >
            <tr>
              <th class="py-3 px-4">Kode</th>
              <th class="py-3 px-4">Nama Akun</th>
              <th class="py-3 px-4">Tipe</th>
              <th class="py-3 px-4 text-center">Posisi</th>
              <th class="py-3 px-4 text-right">Mutasi Debit</th>
              <th class="py-3 px-4 text-right">Mutasi Kredit</th>
              <th class="py-3 px-4 text-right text-emerald-800"
                >Saldo Akhir (Debit)</th
              >
              <th class="py-3 px-4 text-right text-amber-800"
                >Saldo Akhir (Kredit)</th
              >
            </tr>
          </thead>
          <tbody class="divide-y divide-surface-container-high">
            {#if filteredTrialBalanceItems.length === 0}
              <tr>
                <td
                  colspan="8"
                  class="text-center py-8 text-on-surface-variant text-sm"
                >
                  {isLoadingData
                    ? "Sedang menghitung neraca saldo..."
                    : "Tidak ada data akun yang sesuai filter."}
                </td>
              </tr>
            {:else}
              {#each filteredTrialBalanceItems as item}
                <tr
                  class="hover:bg-surface-container-low transition {item.is_postable
                    ? ''
                    : 'bg-surface-container-lowest font-semibold'}"
                >
                  <td
                    class="py-2.5 px-4 font-sans tabular-nums font-semibold {item.is_postable
                      ? 'text-on-surface'
                      : 'text-indigo-800 font-bold'}"
                  >
                    {item.account_code}
                  </td>
                  <td
                    class="py-2.5 px-4 font-medium {item.is_postable
                      ? 'text-on-surface'
                      : 'text-indigo-950 font-bold'}"
                  >
                    <span
                      style="margin-left: {(item.account_level - 1) * 12}px"
                    >
                      {item.account_name}
                    </span>
                  </td>
                  <td class="py-2.5 px-4 text-xs">
                    <span
                      class="px-2 py-0.5 rounded-full font-medium {item.account_type ===
                      'ASSET'
                        ? 'bg-blue-50 text-blue-700'
                        : item.account_type === 'LIABILITY'
                          ? 'bg-amber-50 text-amber-700'
                          : item.account_type === 'EQUITY'
                            ? 'bg-purple-50 text-purple-700'
                            : item.account_type === 'REVENUE'
                              ? 'bg-emerald-50 text-emerald-700'
                              : 'bg-rose-50 text-rose-700'}"
                    >
                      {item.account_type}
                    </span>
                  </td>
                  <td
                    class="py-2.5 px-4 text-center text-xs font-semibold text-on-surface-variant"
                  >
                    {item.position}
                  </td>
                  <td
                    class="py-2.5 px-4 text-right font-sans tabular-nums text-xs {item.total_debit >
                    0
                      ? 'text-on-surface font-semibold'
                      : 'text-slate-400'}"
                  >
                    {item.total_debit > 0 ? formatIDR(item.total_debit) : "-"}
                  </td>
                  <td
                    class="py-2.5 px-4 text-right font-sans tabular-nums text-xs {item.total_credit >
                    0
                      ? 'text-on-surface font-semibold'
                      : 'text-slate-400'}"
                  >
                    {item.total_credit > 0 ? formatIDR(item.total_credit) : "-"}
                  </td>
                  <td
                    class="py-2.5 px-4 text-right font-sans tabular-nums text-sm {item.debit_balance >
                    0
                      ? 'text-emerald-700 font-bold'
                      : 'text-slate-400'}"
                  >
                    {item.debit_balance > 0
                      ? formatIDR(item.debit_balance)
                      : "-"}
                  </td>
                  <td
                    class="py-2.5 px-4 text-right font-sans tabular-nums text-sm {item.credit_balance >
                    0
                      ? 'text-amber-700 font-bold'
                      : 'text-slate-400'}"
                  >
                    {item.credit_balance > 0
                      ? formatIDR(item.credit_balance)
                      : "-"}
                  </td>
                </tr>
              {/each}
            {/if}
          </tbody>
          {#if trialBalanceData}
            <tfoot
              class="bg-surface-container font-bold text-sm border-t-2 border-outline-variant"
            >
              <tr>
                <td
                  colspan="6"
                  class="py-3 px-4 text-right uppercase tracking-wider text-xs text-on-surface-variant"
                >
                  Total Neraca Saldo (Balanced):
                </td>
                <td
                  class="py-3 px-4 text-right text-emerald-800 text-base font-extrabold bg-emerald-50"
                >
                  {formatIDR(trialBalanceData.total_debit_balance)}
                </td>
                <td
                  class="py-3 px-4 text-right text-amber-800 text-base font-extrabold bg-amber-50"
                >
                  {formatIDR(trialBalanceData.total_credit_balance)}
                </td>
              </tr>
            </tfoot>
          {/if}
        </table>
      </div>
    </div>
  {/if}
</div>
