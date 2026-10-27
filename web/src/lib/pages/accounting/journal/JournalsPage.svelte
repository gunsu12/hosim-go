<script lang="ts">
  import { onMount } from "svelte";
  import {
    Plus,
    Search,
    RefreshCw,
    Filter,
    Calendar,
    FileText,
    MoreVertical,
    CheckCircle2,
    RotateCcw,
    FileEdit,
    Trash2,
    Eye,
    Send,
    AlertCircle,
    X,
    ChevronLeft,
    ChevronRight,
    Sparkles,
  } from "@lucide/svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3ConfirmDialog from "$lib/components/m3/M3ConfirmDialog.svelte";
  import { auth } from "$lib/stores/auth.svelte";
  import {
    listJournals,
    getJournalById,
    createDraftJournal,
    updateDraftJournal,
    deleteDraftJournal,
    postJournalToGL,
    reversePostedJournal,
    bulkPostJournalsToGL,
  } from "$lib/api/accounting";
  import type {
    JournalRecord,
    JournalStatus,
    JournalType,
    CreateJournalDTO,
    UpdateJournalDTO,
  } from "$lib/types/accounting/journal";

  import JournalStatusBadge from "./components/JournalStatusBadge.svelte";
  import JournalTypeBadge from "./components/JournalTypeBadge.svelte";
  import JournalStatsCards from "./components/JournalStatsCards.svelte";
  import JournalDetailModal from "./components/JournalDetailModal.svelte";
  import JournalFormModal from "./components/JournalFormModal.svelte";
  import JournalReverseModal from "./components/JournalReverseModal.svelte";

  // State
  let journals = $state<JournalRecord[]>([]);
  let totalRecords = $state(0);
  let currentPage = $state(1);
  let pageSize = $state(10);
  let isLoading = $state(false);
  let errorMessage = $state<string | null>(null);
  let toastMessage = $state<string | null>(null);

  // Filters State
  let searchQuery = $state("");
  let selectedStatus = $state<string>("ALL"); // 'ALL' | 'DRAFT' | 'POSTED' | 'REVERSED'
  let selectedType = $state<string>("ALL");
  let startDate = $state("");
  let endDate = $state("");
  let fiscalPeriodFilter = $state("");

  // Modals & Action State
  let detailModalOpen = $state(false);
  let formModalOpen = $state(false);
  let formModalMode = $state<"create" | "edit">("create");
  let reverseModalOpen = $state(false);
  let targetJournal = $state<JournalRecord | null>(null);
  let isSubmitting = $state(false);

  // Confirmation Dialogs State
  let showDeleteConfirm = $state(false);
  let journalToDelete = $state<JournalRecord | null>(null);
  let showPostConfirm = $state(false);
  let journalToPost = $state<JournalRecord | null>(null);

  // Row Action Dropdown Menu
  let activeMenuId = $state<string | null>(null);

  // Bulk Selection & Action State
  let selectedJournalIds = $state<string[]>([]);
  let showBulkPostConfirm = $state(false);
  let bulkPostTargetIds = $state<string[]>([]);

  // Permissions
  const canRead = $derived(
    auth.hasPermission("accounting:journal:read") ||
      auth.hasPermission("accounting:read"),
  );
  const canCreate = $derived(auth.hasPermission("accounting:journal:create"));
  const canUpdate = $derived(auth.hasPermission("accounting:journal:update"));
  const canDelete = $derived(auth.hasPermission("accounting:journal:delete"));
  const canPost = $derived(auth.hasPermission("accounting:journal:post"));
  const canReverse = $derived(auth.hasPermission("accounting:journal:reverse"));

  // Stats Counters
  let draftCount = $state(0);
  let postedCount = $state(0);
  let reversedCount = $state(0);

  // Derived helpers for batch selection
  const draftJournalsOnPage = $derived(
    journals.filter((j) => j.status === "DRAFT"),
  );
  const isAllDraftsSelected = $derived(
    draftJournalsOnPage.length > 0 &&
      draftJournalsOnPage.every((j) => selectedJournalIds.includes(j.id)),
  );
  const isSomeDraftsSelected = $derived(
    draftJournalsOnPage.some((j) => selectedJournalIds.includes(j.id)) &&
      !isAllDraftsSelected,
  );

  onMount(async () => {
    await fetchJournals();
    await updateStatsSummary();
  });

  async function fetchJournals() {
    isLoading = true;
    errorMessage = null;
    try {
      const res = await listJournals({
        page: currentPage,
        limit: pageSize,
        search: searchQuery.trim() || undefined,
        status:
          selectedStatus !== "ALL"
            ? (selectedStatus as JournalStatus)
            : undefined,
        entry_type:
          selectedType !== "ALL" ? (selectedType as JournalType) : undefined,
        start_date: startDate || undefined,
        end_date: endDate || undefined,
        fiscal_period: fiscalPeriodFilter.trim() || undefined,
      });
      journals = res.items;
      totalRecords = res.total;
    } catch (err: any) {
      errorMessage = err?.message || "Gagal memuat daftar voucher jurnal";
    } finally {
      isLoading = false;
    }
  }

  async function updateStatsSummary() {
    try {
      // Ambil snapshot status untuk cards
      const [allDrafts, allPosted, allReversed] = await Promise.all([
        listJournals({ status: "DRAFT", limit: 1 }),
        listJournals({ status: "POSTED", limit: 1 }),
        listJournals({ status: "REVERSED", limit: 1 }),
      ]);
      draftCount = allDrafts.total;
      postedCount = allPosted.total;
      reversedCount = allReversed.total;
    } catch {
      // Ignore background stats failure
    }
  }

  function showToast(msg: string) {
    toastMessage = msg;
    setTimeout(() => {
      toastMessage = null;
    }, 4500);
  }

  function handleSearchSubmit(e?: SubmitEvent) {
    e?.preventDefault();
    currentPage = 1;
    fetchJournals();
  }

  function handleStatusCardSelect(status: string) {
    selectedStatus = status;
    currentPage = 1;
    fetchJournals();
  }

  function handleResetFilters() {
    searchQuery = "";
    selectedStatus = "ALL";
    selectedType = "ALL";
    startDate = "";
    endDate = "";
    fiscalPeriodFilter = "";
    currentPage = 1;
    fetchJournals();
  }

  // Row Action Handlers
  async function handleOpenDetail(item: JournalRecord) {
    activeMenuId = null;
    try {
      // Fetch full voucher with lines
      const detailed = await getJournalById(item.id);
      targetJournal = detailed;
      detailModalOpen = true;
    } catch (err: any) {
      targetJournal = item;
      detailModalOpen = true;
    }
  }

  function handleOpenCreate() {
    targetJournal = null;
    formModalMode = "create";
    formModalOpen = true;
  }

  async function handleOpenEdit(item: JournalRecord) {
    activeMenuId = null;
    detailModalOpen = false;
    try {
      const detailed = await getJournalById(item.id);
      targetJournal = detailed;
      formModalMode = "edit";
      formModalOpen = true;
    } catch (err: any) {
      targetJournal = item;
      formModalMode = "edit";
      formModalOpen = true;
    }
  }

  async function handleFormSubmit(
    payload: CreateJournalDTO | UpdateJournalDTO,
  ) {
    isSubmitting = true;
    errorMessage = null;
    try {
      if (formModalMode === "create") {
        const res = await createDraftJournal(payload as CreateJournalDTO);
        showToast(`Draf jurnal ${res.entry_number} berhasil dibuat`);
      } else if (targetJournal) {
        const res = await updateDraftJournal(
          targetJournal.id,
          payload as UpdateJournalDTO,
        );
        showToast(`Draf jurnal ${res.entry_number} berhasil diperbarui`);
      }
      formModalOpen = false;
      await fetchJournals();
      await updateStatsSummary();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal menyimpan draf jurnal";
      throw err;
    } finally {
      isSubmitting = false;
    }
  }

  function handleTriggerPost(item: JournalRecord) {
    activeMenuId = null;
    detailModalOpen = false;
    journalToPost = item;
    showPostConfirm = true;
  }

  async function handleConfirmPost() {
    if (!journalToPost) return;
    isSubmitting = true;
    errorMessage = null;
    try {
      const res = await postJournalToGL(journalToPost.id);
      showToast(
        `Jurnal ${res.entry_number} berhasil disahkan (POSTED) ke Buku Besar`,
      );
      showPostConfirm = false;
      journalToPost = null;
      await fetchJournals();
      await updateStatsSummary();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal mengesahkan jurnal ke Buku Besar";
    } finally {
      isSubmitting = false;
    }
  }

  function handleTriggerReverse(item: JournalRecord) {
    activeMenuId = null;
    detailModalOpen = false;
    targetJournal = item;
    reverseModalOpen = true;
  }

  async function handleConfirmReverse(reason: string) {
    if (!targetJournal) return;
    isSubmitting = true;
    errorMessage = null;
    try {
      const res = await reversePostedJournal(targetJournal.id, { reason });
      showToast(
        `Jurnal ${targetJournal.entry_number} berhasil dibatalkan dengan Jurnal Pembalik ${res.entry_number}`,
      );
      reverseModalOpen = false;
      targetJournal = null;
      await fetchJournals();
      await updateStatsSummary();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal membatalkan jurnal";
      throw err;
    } finally {
      isSubmitting = false;
    }
  }

  function handleTriggerDelete(item: JournalRecord) {
    activeMenuId = null;
    detailModalOpen = false;
    journalToDelete = item;
    showDeleteConfirm = true;
  }

  async function handleConfirmDelete() {
    if (!journalToDelete) return;
    isSubmitting = true;
    errorMessage = null;
    try {
      await deleteDraftJournal(journalToDelete.id);
      showToast(`Draf jurnal ${journalToDelete.entry_number} berhasil dihapus`);
      showDeleteConfirm = false;
      journalToDelete = null;
      await fetchJournals();
      await updateStatsSummary();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal menghapus draf jurnal";
    } finally {
      isSubmitting = false;
    }
  }

  // Bulk selection & Posting All handlers
  function toggleSelectAllOnPage() {
    if (isAllDraftsSelected) {
      const pageDraftIds = draftJournalsOnPage.map((j) => j.id);
      selectedJournalIds = selectedJournalIds.filter(
        (id) => !pageDraftIds.includes(id),
      );
    } else {
      const pageDraftIds = draftJournalsOnPage.map((j) => j.id);
      selectedJournalIds = Array.from(
        new Set([...selectedJournalIds, ...pageDraftIds]),
      );
    }
  }

  function toggleSelectJournal(id: string) {
    if (selectedJournalIds.includes(id)) {
      selectedJournalIds = selectedJournalIds.filter((item) => item !== id);
    } else {
      selectedJournalIds = [...selectedJournalIds, id];
    }
  }

  function clearSelection() {
    selectedJournalIds = [];
  }

  function handleTriggerBulkPostSelected() {
    if (selectedJournalIds.length === 0) return;
    bulkPostTargetIds = [...selectedJournalIds];
    showBulkPostConfirm = true;
  }

  function handleTriggerPostAllDrafts() {
    if (selectedJournalIds.length > 0) {
      handleTriggerBulkPostSelected();
      return;
    }
    const pageDraftIds = draftJournalsOnPage.map((j) => j.id);
    if (pageDraftIds.length === 0) {
      showToast("Tidak ada draf voucher jurnal pada halaman ini untuk diposting.");
      return;
    }
    bulkPostTargetIds = pageDraftIds;
    showBulkPostConfirm = true;
  }

  async function handleConfirmBulkPost() {
    if (bulkPostTargetIds.length === 0) return;
    isSubmitting = true;
    errorMessage = null;
    try {
      const res = await bulkPostJournalsToGL(bulkPostTargetIds);
      if (res.failed_count > 0 && res.success_count > 0) {
        showToast(
          `${res.success_count} voucher jurnal berhasil disahkan, ${res.failed_count} gagal diposting.`,
        );
      } else if (res.success_count > 0) {
        showToast(
          `${res.success_count} voucher jurnal berhasil disahkan (POSTED) ke Buku Besar`,
        );
      } else {
        errorMessage = "Semua voucher jurnal yang dipilih gagal diposting ke Buku Besar.";
      }
      showBulkPostConfirm = false;
      selectedJournalIds = selectedJournalIds.filter(
        (id) => !res.success_ids.includes(id),
      );
      bulkPostTargetIds = [];
      await fetchJournals();
      await updateStatsSummary();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal melakukan posting masal ke Buku Besar";
    } finally {
      isSubmitting = false;
    }
  }

  function formatCurrency(val: number): string {
    return new Intl.NumberFormat("id-ID", {
      style: "currency",
      currency: "IDR",
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(val);
  }

  function formatDate(dStr?: string): string {
    if (!dStr) return "-";
    try {
      const d = new Date(dStr);
      return d.toLocaleDateString("id-ID", {
        day: "2-digit",
        month: "short",
        year: "numeric",
      });
    } catch {
      return dStr;
    }
  }

  const totalPages = $derived(Math.max(1, Math.ceil(totalRecords / pageSize)));
</script>

<!-- Dismiss row action dropdown on outer click -->
<svelte:window
  onclick={(e) => {
    const target = e.target as HTMLElement;
    if (!target.closest(".row-action-menu")) {
      activeMenuId = null;
    }
  }}
/>

<div class="space-y-5">
  <!-- Toast Alert -->
  {#if toastMessage}
    <div
      class="p-3.5 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-200 flex items-center justify-between shadow-xs animate-in fade-in duration-200"
    >
      <div class="flex items-center gap-2 text-xs font-semibold">
        <CheckCircle2 class="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
        <span>{toastMessage}</span>
      </div>
      <button
        type="button"
        onclick={() => (toastMessage = null)}
        class="text-emerald-600 hover:text-emerald-800"
      >
        <X class="w-4 h-4" />
      </button>
    </div>
  {/if}

  <!-- Error Alert -->
  {#if errorMessage}
    <div
      class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-200 flex items-center justify-between shadow-xs"
    >
      <div class="flex items-center gap-2 text-xs font-medium">
        <AlertCircle
          class="w-4 h-4 text-rose-600 dark:text-rose-400 shrink-0"
        />
        <span>{errorMessage}</span>
      </div>
      <button
        type="button"
        onclick={() => (errorMessage = null)}
        class="text-rose-600 hover:text-rose-800"
      >
        <X class="w-4 h-4" />
      </button>
    </div>
  {/if}

  <!-- Header Section -->
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
    <div>
      <div class="flex items-center gap-2">
        <h1
          class="text-xl sm:text-2xl font-bold tracking-tight text-on-surface"
        >
          Jurnal Transaksi (General Journal)
        </h1>
      </div>
      <p class="text-xs text-on-surface-variant mt-1 leading-relaxed">
        Pencatatan voucher jurnal umum berimbang (debit = kredit), jurnal
        penyesuaian, pengesahan ke Buku Besar, dan jurnal pembalik.
      </p>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <M3Button
        variant="outlined"
        size="sm"
        onclick={() => {
          fetchJournals();
          updateStatsSummary();
        }}
        disabled={isLoading}
      >
        <RefreshCw class="w-4 h-4 mr-1.5 {isLoading ? 'animate-spin' : ''}" />
        Segarkan
      </M3Button>

      {#if canPost && draftCount > 0}
        <M3Button
          variant="tonal"
          size="sm"
          onclick={handleTriggerPostAllDrafts}
          disabled={isLoading || isSubmitting}
          title="Posting draf voucher jurnal ke Buku Besar"
        >
          <Send class="w-4 h-4 mr-1.5 text-emerald-600 dark:text-emerald-400" />
          Posting Semua Draf ({selectedJournalIds.length > 0 ? selectedJournalIds.length : (draftJournalsOnPage.length > 0 ? `${draftJournalsOnPage.length} di hal ini` : draftCount)})
        </M3Button>
      {/if}

      {#if canCreate}
        <M3Button variant="filled" size="sm" onclick={handleOpenCreate}>
          <Plus class="w-4 h-4 mr-1.5" />
          Buat Draf Jurnal
        </M3Button>
      {/if}
    </div>
  </div>

  <!-- Summary Stats Cards -->
  <JournalStatsCards
    total={totalRecords}
    {draftCount}
    {postedCount}
    {reversedCount}
    {selectedStatus}
    onSelectStatus={handleStatusCardSelect}
  />

  <!-- Filter & Search Bar Card -->
  <div
    class="p-4 rounded-2xl bg-surface-container-low border border-outline-variant/60 shadow-xs space-y-3"
  >
    <form
      onsubmit={handleSearchSubmit}
      class="flex flex-col lg:flex-row items-stretch lg:items-center gap-3"
    >
      <!-- Search Input -->
      <div class="relative flex-1">
        <Search
          class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-on-surface-variant/60"
        />
        <input
          type="text"
          bind:value={searchQuery}
          placeholder="Cari nomor voucher, keterangan transaksi, nomor referensi..."
          class="w-full text-xs pl-9 pr-3 py-2 rounded-xl bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface placeholder:text-on-surface-variant/50 transition-colors"
        />
        {#if searchQuery}
          <button
            type="button"
            onclick={() => {
              searchQuery = "";
              handleSearchSubmit();
            }}
            class="absolute right-2.5 top-1/2 -translate-y-1/2 text-on-surface-variant/50 hover:text-on-surface"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        {/if}
      </div>

      <!-- Filters Group -->
      <div class="flex flex-wrap items-center gap-2">
        <!-- Status Filter -->
        <select
          bind:value={selectedStatus}
          onchange={() => {
            currentPage = 1;
            fetchJournals();
          }}
          class="text-xs px-2.5 py-2 rounded-xl bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface font-medium"
        >
          <option value="ALL">Semua Status</option>
          <option value="DRAFT">Draf (DRAFT)</option>
          <option value="POSTED">Buku Besar (POSTED)</option>
          <option value="REVERSED">Dibatalkan (REVERSED)</option>
        </select>

        <!-- Entry Type Filter -->
        <select
          bind:value={selectedType}
          onchange={() => {
            currentPage = 1;
            fetchJournals();
          }}
          class="text-xs px-2.5 py-2 rounded-xl bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface font-medium"
        >
          <option value="ALL">Semua Tipe Jurnal</option>
          <option value="GENERAL">Umum (GENERAL)</option>
          <option value="ADJUSTMENT">Penyesuaian (ADJUSTMENT)</option>
          <option value="CLOSING">Penutup (CLOSING)</option>
          <option value="REVERSAL">Pembalik (REVERSAL)</option>
          <option value="SYSTEM_BILLING">Sys Billing</option>
          <option value="SYSTEM_CASHIER">Sys Kasir</option>
          <option value="SYSTEM_INVENTORY">Sys Logistik</option>
        </select>

        <!-- Date Range Filter -->
        <div class="flex items-center gap-1.5 text-xs">
          <input
            type="date"
            bind:value={startDate}
            title="Tanggal Mulai"
            onchange={() => {
              currentPage = 1;
              fetchJournals();
            }}
            class="text-xs px-2.5 py-1.5 rounded-xl bg-surface border border-outline-variant focus:border-primary outline-none text-on-surface"
          />
          <span class="text-on-surface-variant font-mono">-</span>
          <input
            type="date"
            bind:value={endDate}
            title="Tanggal Akhir"
            onchange={() => {
              currentPage = 1;
              fetchJournals();
            }}
            class="text-xs px-2.5 py-1.5 rounded-xl bg-surface border border-outline-variant focus:border-primary outline-none text-on-surface"
          />
        </div>

        <!-- Filter Submit Button -->
        <M3Button variant="tonal" size="sm" type="submit" disabled={isLoading}>
          Cari
        </M3Button>

        <!-- Reset Button -->
        {#if searchQuery || selectedStatus !== "ALL" || selectedType !== "ALL" || startDate || endDate || fiscalPeriodFilter}
          <button
            type="button"
            onclick={handleResetFilters}
            class="p-2 text-xs text-on-surface-variant hover:text-rose-600 rounded-xl hover:bg-surface transition-colors"
            title="Reset semua filter"
          >
            <X class="w-4 h-4" />
          </button>
        {/if}
      </div>
    </form>
  </div>

  <!-- Floating/Inline Bulk Selection Bar -->
  {#if selectedJournalIds.length > 0}
    <div
      class="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-3 px-4 py-3 rounded-2xl bg-primary/10 border border-primary/20 text-xs shadow-xs animate-in fade-in duration-200"
    >
      <div class="flex items-center gap-2">
        <CheckCircle2 class="w-4 h-4 text-primary shrink-0" />
        <span class="font-semibold text-on-surface">
          {selectedJournalIds.length} draf jurnal dipilih
        </span>
        <button
          type="button"
          onclick={clearSelection}
          class="text-xs text-on-surface-variant hover:text-primary underline ml-2 cursor-pointer"
        >
          Batalkan pilihan
        </button>
      </div>

      <div class="flex items-center gap-2 w-full sm:w-auto justify-end">
        {#if canPost}
          <M3Button
            variant="filled"
            size="sm"
            onclick={handleTriggerBulkPostSelected}
            disabled={isSubmitting}
          >
            <Send class="w-3.5 h-3.5 mr-1.5" />
            Posting {selectedJournalIds.length} Voucher ke GL
          </M3Button>
        {/if}
      </div>
    </div>
  {/if}

  <!-- Table Container -->
  <div
    class="rounded-2xl border border-outline-variant/70 bg-surface shadow-xs overflow-hidden"
  >
    <div class="overflow-x-auto">
      <table class="w-full text-left text-xs border-collapse">
        <thead
          class="bg-surface-container font-semibold text-on-surface-variant border-b border-outline-variant/70"
        >
          <tr>
            <th class="py-3 px-3 w-10 text-center">
              <input
                type="checkbox"
                class="rounded border-outline-variant text-primary focus:ring-primary h-4 w-4 cursor-pointer disabled:opacity-30 disabled:cursor-not-allowed"
                checked={isAllDraftsSelected}
                indeterminate={isSomeDraftsSelected}
                onchange={toggleSelectAllOnPage}
                disabled={draftJournalsOnPage.length === 0 || !canPost}
                title={draftJournalsOnPage.length === 0 ? "Tidak ada draf di halaman ini" : "Pilih semua draf di halaman ini"}
              />
            </th>
            <th class="py-3 px-3.5 w-36">No. Voucher</th>
            <th class="py-3 px-3 w-28">Tanggal</th>
            <th class="py-3 px-3 w-28">Periode</th>
            <th class="py-3 px-3 w-28">Tipe</th>
            <th class="py-3 px-3">Keterangan / Referensi</th>
            <th class="py-3 px-3 text-right w-36">Total Nilai</th>
            <th class="py-3 px-3 text-center w-28">Status</th>
            <th class="py-3 px-3.5 text-center w-28">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-outline-variant/40">
          {#if isLoading}
            <tr>
              <td colspan="9" class="py-12 text-center text-on-surface-variant">
                <RefreshCw
                  class="w-6 h-6 animate-spin mx-auto text-primary mb-2"
                />
                <span class="text-xs font-medium"
                  >Memuat data jurnal transaksi...</span
                >
              </td>
            </tr>
          {:else if journals.length === 0}
            <tr>
              <td colspan="9" class="py-12 text-center text-on-surface-variant">
                <FileText
                  class="w-8 h-8 mx-auto text-on-surface-variant/40 mb-2"
                />
                <p class="font-semibold text-sm text-on-surface">
                  Tidak ada voucher jurnal ditemukan
                </p>
                <p class="text-xs text-on-surface-variant/70 mt-0.5">
                  Gunakan tombol "+ Buat Draf Jurnal" untuk mencatat transaksi
                  akuntansi baru.
                </p>
              </td>
            </tr>
          {:else}
            {#each journals as item (item.id)}
              <tr class="hover:bg-surface-container-low transition-colors {selectedJournalIds.includes(item.id) ? 'bg-primary/5' : ''}">
                <!-- Checkbox -->
                <td class="py-3 px-3 text-center">
                  <input
                    type="checkbox"
                    class="rounded border-outline-variant text-primary focus:ring-primary h-4 w-4 cursor-pointer disabled:opacity-25 disabled:cursor-not-allowed"
                    checked={selectedJournalIds.includes(item.id)}
                    disabled={item.status !== "DRAFT" || !canPost}
                    onchange={() => toggleSelectJournal(item.id)}
                    title={item.status !== "DRAFT" ? "Hanya draf yang dapat diposting" : "Pilih voucher ini untuk diposting"}
                  />
                </td>

                <!-- No Voucher -->
                <td class="py-3 px-3.5 font-mono font-bold text-primary">
                  <button
                    type="button"
                    onclick={() => handleOpenDetail(item)}
                    class="hover:underline text-left"
                    title="Lihat rincian voucher"
                  >
                    {item.entry_number}
                  </button>
                </td>

                <!-- Tanggal -->
                <td class="py-3 px-3 font-medium text-on-surface">
                  {formatDate(item.entry_date)}
                </td>

                <!-- Periode Fiskal -->
                <td class="py-3 px-3 font-mono text-on-surface-variant">
                  {item.fiscal_period}
                </td>

                <!-- Tipe Jurnal -->
                <td class="py-3 px-3">
                  <JournalTypeBadge type={item.entry_type} />
                </td>

                <!-- Keterangan & Referensi -->
                <td class="py-3 px-3">
                  <div
                    class="font-medium text-on-surface line-clamp-1"
                    title={item.description}
                  >
                    {item.description}
                  </div>
                  {#if item.reference_number}
                    <div
                      class="text-[11px] text-on-surface-variant/80 font-mono mt-0.5"
                    >
                      Ref: {item.reference_number}
                    </div>
                  {/if}
                </td>

                <!-- Total Nilai -->
                <td
                  class="py-3 px-3 text-right font-mono font-bold text-on-surface"
                >
                  {formatCurrency(item.total_debit)}
                </td>

                <!-- Status -->
                <td class="py-3 px-3 text-center">
                  <JournalStatusBadge status={item.status} />
                </td>

                <!-- Aksi Menu -->
                <td class="py-3 px-3.5 text-center relative row-action-menu">
                  <div class="flex items-center justify-center gap-1">
                    <button
                      type="button"
                      onclick={() => handleOpenDetail(item)}
                      title="Lihat Detail"
                      class="p-1.5 rounded-lg text-on-surface-variant hover:text-primary hover:bg-surface-container transition-colors"
                    >
                      <Eye class="w-4 h-4" />
                    </button>

                    <!-- Dropdown Trigger -->
                    <button
                      type="button"
                      onclick={() =>
                        (activeMenuId =
                          activeMenuId === item.id ? null : item.id)}
                      class="p-1.5 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-colors"
                      title="Menu Aksi"
                    >
                      <MoreVertical class="w-4 h-4" />
                    </button>
                  </div>

                  <!-- Dropdown Menu -->
                  {#if activeMenuId === item.id}
                    <div
                      class="absolute right-3 top-10 z-20 w-44 py-1 rounded-xl bg-surface-container-high border border-outline-variant shadow-lg text-left animate-in fade-in zoom-in-95 duration-150"
                    >
                      <!-- Lihat Detail -->
                      <button
                        type="button"
                        onclick={() => handleOpenDetail(item)}
                        class="w-full flex items-center gap-2 px-3 py-2 text-xs text-on-surface hover:bg-surface-container transition-colors"
                      >
                        <Eye class="w-3.5 h-3.5 text-primary" />
                        <span>Rincian Voucher</span>
                      </button>

                      {#if item.status === "DRAFT"}
                        <!-- Edit Draf -->
                        {#if canUpdate}
                          <button
                            type="button"
                            onclick={() => handleOpenEdit(item)}
                            class="w-full flex items-center gap-2 px-3 py-2 text-xs text-on-surface hover:bg-surface-container transition-colors"
                          >
                            <FileEdit
                              class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400"
                            />
                            <span>Edit Draf</span>
                          </button>
                        {/if}

                        <!-- Sahkan ke GL (Posting) -->
                        {#if canPost}
                          <button
                            type="button"
                            onclick={() => handleTriggerPost(item)}
                            class="w-full flex items-center gap-2 px-3 py-2 text-xs text-emerald-600 dark:text-emerald-400 hover:bg-emerald-500/10 font-medium transition-colors"
                          >
                            <Send class="w-3.5 h-3.5" />
                            <span>Posting ke GL</span>
                          </button>
                        {/if}

                        <!-- Hapus Draf -->
                        {#if canDelete}
                          <div
                            class="border-t border-outline-variant/40 my-1"
                          ></div>
                          <button
                            type="button"
                            onclick={() => handleTriggerDelete(item)}
                            class="w-full flex items-center gap-2 px-3 py-2 text-xs text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 transition-colors"
                          >
                            <Trash2 class="w-3.5 h-3.5" />
                            <span>Hapus Draf</span>
                          </button>
                        {/if}
                      {:else if item.status === "POSTED"}
                        <!-- Batalkan Jurnal (Reverse) -->
                        {#if canReverse}
                          <div
                            class="border-t border-outline-variant/40 my-1"
                          ></div>
                          <button
                            type="button"
                            onclick={() => handleTriggerReverse(item)}
                            class="w-full flex items-center gap-2 px-3 py-2 text-xs text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 font-medium transition-colors"
                          >
                            <RotateCcw class="w-3.5 h-3.5" />
                            <span>Batalkan (Reverse)</span>
                          </button>
                        {/if}
                      {/if}
                    </div>
                  {/if}
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>

    <!-- Pagination Footer -->
    <div
      class="flex flex-col sm:flex-row items-center justify-between gap-3 p-3.5 bg-surface-container-low border-t border-outline-variant/60 text-xs"
    >
      <div class="text-on-surface-variant">
        Menampilkan <strong
          >{journals.length ? (currentPage - 1) * pageSize + 1 : 0}</strong
        >
        -
        <strong>{Math.min(currentPage * pageSize, totalRecords)}</strong> dari
        <strong>{totalRecords}</strong> voucher jurnal
      </div>

      <div class="flex items-center gap-2">
        <select
          bind:value={pageSize}
          onchange={() => {
            currentPage = 1;
            fetchJournals();
          }}
          class="text-xs px-2 py-1 rounded-lg bg-surface border border-outline-variant outline-none text-on-surface font-medium"
        >
          <option value={10}>10 per hal</option>
          <option value={20}>20 per hal</option>
          <option value={50}>50 per hal</option>
        </select>

        <div class="flex items-center gap-1">
          <button
            type="button"
            onclick={() => {
              if (currentPage > 1) {
                currentPage--;
                fetchJournals();
              }
            }}
            disabled={currentPage <= 1 || isLoading}
            class="p-1.5 rounded-lg border border-outline-variant bg-surface text-on-surface hover:bg-surface-container disabled:opacity-40 transition-colors"
            title="Halaman Sebelumnya"
          >
            <ChevronLeft class="w-4 h-4" />
          </button>

          <span class="px-2 font-mono font-medium text-on-surface">
            {currentPage} / {totalPages}
          </span>

          <button
            type="button"
            onclick={() => {
              if (currentPage < totalPages) {
                currentPage++;
                fetchJournals();
              }
            }}
            disabled={currentPage >= totalPages || isLoading}
            class="p-1.5 rounded-lg border border-outline-variant bg-surface text-on-surface hover:bg-surface-container disabled:opacity-40 transition-colors"
            title="Halaman Selanjutnya"
          >
            <ChevronRight class="w-4 h-4" />
          </button>
        </div>
      </div>
    </div>
  </div>
</div>

<!-- Modal: Rincian Voucher Jurnal -->
<JournalDetailModal
  isOpen={detailModalOpen}
  journal={targetJournal}
  {canUpdate}
  {canPost}
  {canReverse}
  {canDelete}
  onClose={() => {
    detailModalOpen = false;
    targetJournal = null;
  }}
  onEdit={(j) => handleOpenEdit(j)}
  onPost={(j) => handleTriggerPost(j)}
  onReverse={(j) => handleTriggerReverse(j)}
  onDelete={(j) => handleTriggerDelete(j)}
/>

<!-- Modal: Buat / Edit Draf Jurnal -->
<JournalFormModal
  isOpen={formModalOpen}
  mode={formModalMode}
  journal={targetJournal}
  {isSubmitting}
  onClose={() => {
    formModalOpen = false;
    targetJournal = null;
  }}
  onSubmit={handleFormSubmit}
/>

<!-- Modal: Reversal Jurnal POSTED -->
<JournalReverseModal
  isOpen={reverseModalOpen}
  journal={targetJournal}
  {isSubmitting}
  onClose={() => {
    reverseModalOpen = false;
    targetJournal = null;
  }}
  onConfirm={handleConfirmReverse}
/>

<!-- Dialog Konfirmasi: Posting ke GL -->
<M3ConfirmDialog
  isOpen={showPostConfirm}
  title="Konfirmasi Posting ke Buku Besar"
  message={`Apakah Anda yakin ingin mengesahkan (Posting) voucher jurnal ${journalToPost?.entry_number || ""} ke Buku Besar? Transaksi yang telah diposting tidak dapat diubah lagi.`}
  confirmText="Ya, Posting ke GL"
  cancelText="Batal"
  variant="primary"
  onConfirm={handleConfirmPost}
  onCancel={() => {
    showPostConfirm = false;
    journalToPost = null;
  }}
/>

<!-- Dialog Konfirmasi: Hapus Draf -->
<M3ConfirmDialog
  isOpen={showDeleteConfirm}
  title="Konfirmasi Hapus Draf Jurnal"
  message={`Apakah Anda yakin ingin menghapus draf voucher jurnal ${journalToDelete?.entry_number || ""}? Tindakan ini bersifat permanen.`}
  confirmText="Hapus Draf"
  cancelText="Batal"
  variant="danger"
  onConfirm={handleConfirmDelete}
  onCancel={() => {
    showDeleteConfirm = false;
    journalToDelete = null;
  }}
/>

<!-- Dialog Konfirmasi: Posting Masal ke GL -->
<M3ConfirmDialog
  isOpen={showBulkPostConfirm}
  title="Konfirmasi Posting Masal ke Buku Besar"
  message={`Apakah Anda yakin ingin mengesahkan (Posting) ${bulkPostTargetIds.length} voucher jurnal draf ke Buku Besar (GL)? Transaksi yang telah diposting tidak dapat diubah lagi.`}
  confirmText={`Ya, Posting ${bulkPostTargetIds.length} Jurnal`}
  cancelText="Batal"
  variant="primary"
  onConfirm={handleConfirmBulkPost}
  onCancel={() => {
    showBulkPostConfirm = false;
    bulkPostTargetIds = [];
  }}
/>

