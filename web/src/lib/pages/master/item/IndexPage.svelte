<script lang="ts">
  import { onMount } from "svelte";
  import {
    Search,
    Plus,
    RefreshCw,
    Pill,
    Package,
    Stethoscope,
    Receipt,
    Tag,
    Layers,
    Boxes,
    CheckCircle2,
    AlertCircle,
    X,
  } from "@lucide/svelte";
  import M3Button from "../../../components/m3/M3Button.svelte";
  import M3Select from "../../../components/m3/M3Select.svelte";
  import {
    getItems,
    deleteItem,
    getItemCategories,
    getItemProductLines,
  } from "../../../api/catalog";
  import type {
    ItemSummaryRecord,
    ItemCategoryRecord,
    ItemProductLineRecord,
    ItemType,
  } from "../../../types/master/item";

  // Sub-components
  import ItemTable from "./components/ItemTable.svelte";
  import ItemDetailModal from "./components/ItemDetailModal.svelte";
  import ItemFormModal from "./components/ItemFormModal.svelte";
  import ItemDeleteModal from "./components/ItemDeleteModal.svelte";
  import ItemCategoryTab from "./components/ItemCategoryTab.svelte";
  import ItemProductLineTab from "./components/ItemProductLineTab.svelte";

  // ==========================================
  // STATE MANAGEMENT
  // ==========================================

  type PageTab = ItemType | "ALL" | "CATEGORIES" | "PRODUCT_LINES";

  let activeTab = $state<PageTab>("ALL");
  const isCatalogTab = $derived(
    activeTab !== "CATEGORIES" && activeTab !== "PRODUCT_LINES",
  );
  const activeTabButtonId = $derived(`item-tab-${activeTab.toLowerCase()}`);
  let searchQuery = $state("");
  let filterCategoryId = $state<string>("");
  let filterProductLineId = $state<string>("");
  let filterStatus = $state<"ALL" | "ACTIVE" | "INACTIVE">("ALL");

  let items = $state<ItemSummaryRecord[]>([]);
  let categories = $state<ItemCategoryRecord[]>([]);
  let productLines = $state<ItemProductLineRecord[]>([]);

  // Pagination
  let currentPage = $state(1);
  let pageSize = $state(15);
  let totalItems = $state(0);
  let totalPages = $state(1);

  // Loading & Feedback
  let isLoading = $state(false);
  let isRefLoading = $state(false);
  let isActionLoading = $state(false);
  let successMessage = $state<string | null>(null);
  let errorMessage = $state<string | null>(null);

  // Modal States
  let showDetailModal = $state(false);
  let selectedDetailItem = $state<ItemSummaryRecord | null>(null);

  let showFormModal = $state(false);
  let formMode = $state<"CREATE" | "EDIT">("CREATE");
  let formTargetType = $state<ItemType>("MEDICATION");
  let selectedEditItem = $state<ItemSummaryRecord | null>(null);

  let showDeleteModal = $state(false);
  let itemToDelete = $state<ItemSummaryRecord | null>(null);

  // Filter options
  let categoryFilterOptions = $derived([
    { value: "", label: "Semua Kategori" },
    ...categories.map((c) => ({
      value: c.id,
      label: `[${c.item_type}] ${c.name}`,
    })),
  ]);

  let productLineFilterOptions = $derived([
    { value: "", label: "Semua Lini Produk" },
    ...productLines.map((pl) => ({
      value: pl.id,
      label: pl.name,
    })),
  ]);

  const statusFilterOptions = [
    { value: "ALL", label: "Semua Status" },
    { value: "ACTIVE", label: "Aktif Saja" },
    { value: "INACTIVE", label: "Nonaktif" },
  ];

  // ==========================================
  // DERIVED & HELPERS
  // ==========================================

  function showToast(msg: string, isError = false) {
    if (isError) {
      errorMessage = msg;
      setTimeout(() => (errorMessage = null), 5000);
    } else {
      successMessage = msg;
      setTimeout(() => (successMessage = null), 4000);
    }
  }

  // ==========================================
  // DATA FETCHING
  // ==========================================

  async function loadItems() {
    isLoading = true;
    try {
      const typeParam =
        activeTab !== "ALL" && isCatalogTab ? activeTab : undefined;
      const res = await getItems({
        page: currentPage,
        limit: pageSize,
        search: searchQuery || undefined,
        item_type: typeParam,
        category_id: filterCategoryId || undefined,
        product_line_id: filterProductLineId || undefined,
        is_active:
          filterStatus === "ALL" ? undefined : filterStatus === "ACTIVE",
      });

      items = res.data;
      totalItems = res.meta.total_items;
      totalPages = res.meta.total_pages;
    } catch (err: any) {
      showToast(err.message || "Gagal memuat katalog item", true);
    } finally {
      isLoading = false;
    }
  }

  async function loadReferences() {
    isRefLoading = true;
    try {
      const [catRes, plRes] = await Promise.all([
        getItemCategories({ limit: 100 }),
        getItemProductLines({ limit: 100 }),
      ]);
      categories = catRes.data;
      productLines = plRes.data;
    } catch (err: any) {
      console.error("Gagal memuat data referensi kategori & lini produk", err);
    } finally {
      isRefLoading = false;
    }
  }

  function handleRefresh() {
    if (isCatalogTab) {
      loadItems();
    } else {
      loadReferences();
    }
  }

  onMount(() => {
    loadReferences();
    loadItems();
  });

  // Re-fetch when switching between catalog tabs
  $effect(() => {
    if (isCatalogTab && activeTab) {
      currentPage = 1;
      loadItems();
    }
  });

  // ==========================================
  // MODAL TRIGGER HANDLERS
  // ==========================================

  function handleOpenDetail(item: ItemSummaryRecord) {
    selectedDetailItem = item;
    showDetailModal = true;
  }

  function handleOpenCreate(type?: ItemType) {
    formMode = "CREATE";
    selectedEditItem = null;
    formTargetType =
      type ||
      (activeTab !== "ALL" && isCatalogTab ? activeTab : "MEDICATION");
    showFormModal = true;
  }

  function handleOpenEdit(item: ItemSummaryRecord) {
    formMode = "EDIT";
    selectedEditItem = item;
    formTargetType = item.item_type;
    showFormModal = true;
  }

  function handleOpenDelete(item: ItemSummaryRecord) {
    itemToDelete = item;
    showDeleteModal = true;
  }

  async function handleConfirmDelete(item: ItemSummaryRecord) {
    isActionLoading = true;
    try {
      await deleteItem(item.id);
      showToast(`Item ${item.name} (${item.code}) berhasil dihapus`);
      showDeleteModal = false;
      itemToDelete = null;
      loadItems();
    } catch (err: any) {
      showToast(err.message || "Gagal menghapus item katalog", true);
    } finally {
      isActionLoading = false;
    }
  }
</script>

<div class="flex flex-col gap-5">
  <!-- Toast Feedback Alerts -->
  {#if successMessage}
    <div
      class="p-3.5 rounded-2xl bg-[#e6f4ea] dark:bg-emerald-950/40 border border-[#ceead6] dark:border-emerald-800 text-[#137333] dark:text-emerald-300 flex items-center justify-between shadow-xs animate-in fade-in duration-200"
    >
      <div class="flex items-center gap-2 text-xs font-semibold">
        <CheckCircle2 class="w-4 h-4 text-[#137333] dark:text-emerald-400" />
        <span>{successMessage}</span>
      </div>
      <button
        onclick={() => (successMessage = null)}
        type="button"
        class="text-[#137333] dark:text-emerald-400 hover:opacity-75 cursor-pointer"
      >
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  {/if}

  {#if errorMessage}
    <div
      class="p-3.5 rounded-2xl bg-[#fce8e6] dark:bg-rose-950/40 border border-[#fad2cf] dark:border-rose-800 text-[#c5221f] dark:text-rose-300 flex items-center justify-between shadow-xs animate-in fade-in duration-200"
    >
      <div class="flex items-center gap-2 text-xs font-semibold">
        <AlertCircle class="w-4 h-4 text-[#c5221f] dark:text-rose-400" />
        <span>{errorMessage}</span>
      </div>
      <button
        onclick={() => (errorMessage = null)}
        type="button"
        class="text-[#c5221f] dark:text-rose-400 hover:opacity-75 cursor-pointer"
      >
        <X class="w-3.5 h-3.5" />
      </button>
    </div>
  {/if}

  <!-- Header Domain -->
  <div class="flex flex-wrap items-center justify-between gap-4">
    <div>
      <div class="flex items-center gap-2.5">
        <div
          class="w-9 h-9 rounded-2xl bg-[#0b57d0]/10 dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-blue-400 flex items-center justify-center font-bold"
        >
          <Boxes class="w-5 h-5" />
        </div>
        <div>
          <h2 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3] tracking-tight">
            Master Katalog Item & Tarif
          </h2>
        </div>
      </div>
      <p class="text-xs text-[#444746] dark:text-[#c4c7c5] mt-1.5 max-w-3xl">
        Katalog universal sentral untuk seluruh obat farmasi, BMHP habis pakai,
        aset modal alkes, serta tarif jasa medis RS dengan integrasi
        multi-satuan (UOM) dan pemetaan bagan akun (COA).
      </p>
    </div>

    <!-- Top Action Buttons -->
    <div class="flex items-center gap-2 flex-wrap">
      <button
        onclick={handleRefresh}
        disabled={isCatalogTab ? isLoading : isRefLoading}
        type="button"
        class="h-10 px-3.5 rounded-xl border border-[#e1e5ea] dark:border-[#444746] bg-white dark:bg-[#1e1f20] text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f8fafd] dark:hover:bg-[#282a2c] text-xs font-medium flex items-center gap-1.5 transition-colors disabled:opacity-50 cursor-pointer shadow-xs"
        title="Muat ulang data"
      >
        <RefreshCw
          class="w-3.5 h-3.5 {(isCatalogTab ? isLoading : isRefLoading) ? 'animate-spin text-[#0b57d0] dark:text-blue-400' : ''}"
        />
        <span>Refresh</span>
      </button>

      <M3Button variant="tonal" onclick={() => handleOpenCreate("MEDICATION")}>
        <Plus class="w-4 h-4" />
        <span>Obat</span>
      </M3Button>

      <M3Button variant="filled" onclick={() => handleOpenCreate()}>
        <Plus class="w-4 h-4" />
        <span>Tambah Item</span>
      </M3Button>
    </div>
  </div>

  <!-- Navigation Category Tabs -->
  <div
    class="flex items-center justify-between border-b border-[#e1e5ea] dark:border-[#444746] gap-2 overflow-x-auto"
  >
    <div
      role="tablist"
      aria-label="Navigasi katalog item dan master referensi"
      class="flex items-center gap-1 pb-0.5 shrink-0"
    >
      <button
        id="item-tab-all"
        type="button"
        role="tab"
        aria-selected={activeTab === "ALL"}
        onclick={() => (activeTab = "ALL")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'ALL'
          ? 'text-[#0b57d0] dark:text-blue-400 bg-[#0b57d0]/8 dark:bg-[#0b57d0]/15'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        Semua Item ({totalItems})
      </button>

      <button
        id="item-tab-medication"
        type="button"
        role="tab"
        aria-selected={activeTab === "MEDICATION"}
        onclick={() => (activeTab = "MEDICATION")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors flex items-center gap-1.5 whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'MEDICATION'
          ? 'text-emerald-700 dark:text-emerald-400 bg-emerald-50 dark:bg-emerald-950/35'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        <Pill class="w-3.5 h-3.5" />
        <span>Obat-Obatan</span>
      </button>

      <button
        id="item-tab-general"
        type="button"
        role="tab"
        aria-selected={activeTab === "GENERAL"}
        onclick={() => (activeTab = "GENERAL")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors flex items-center gap-1.5 whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'GENERAL'
          ? 'text-amber-700 dark:text-amber-400 bg-amber-50 dark:bg-amber-950/35'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        <Package class="w-3.5 h-3.5" />
        <span>BMHP & Umum</span>
      </button>

      <button
        id="item-tab-asset"
        type="button"
        role="tab"
        aria-selected={activeTab === "ASSET"}
        onclick={() => (activeTab = "ASSET")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors flex items-center gap-1.5 whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'ASSET'
          ? 'text-indigo-700 dark:text-indigo-400 bg-indigo-50 dark:bg-indigo-950/35'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        <Stethoscope class="w-3.5 h-3.5" />
        <span>Aset & Alkes</span>
      </button>

      <button
        id="item-tab-tariff"
        type="button"
        role="tab"
        aria-selected={activeTab === "TARIFF"}
        onclick={() => (activeTab = "TARIFF")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors flex items-center gap-1.5 whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'TARIFF'
          ? 'text-blue-700 dark:text-blue-400 bg-blue-50 dark:bg-blue-950/35'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        <Receipt class="w-3.5 h-3.5" />
        <span>Tarif Layanan</span>
      </button>

      <span
        aria-hidden="true"
        class="w-px h-5 bg-[#e1e5ea] dark:bg-[#444746] mx-1.5 shrink-0"
      ></span>

      <button
        id="item-tab-categories"
        type="button"
        role="tab"
        aria-selected={activeTab === "CATEGORIES"}
        onclick={() => (activeTab = "CATEGORIES")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors flex items-center gap-1.5 whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'CATEGORIES'
          ? 'text-purple-700 dark:text-purple-400 bg-purple-50 dark:bg-purple-950/35'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        <Tag class="w-3.5 h-3.5" />
        <span>Kategori Item</span>
        <span
          class="px-1.5 py-0.5 rounded-full text-[10px] font-mono leading-none {activeTab ===
          'CATEGORIES'
            ? 'bg-purple-600/15 text-purple-800 dark:text-purple-300'
            : 'bg-[#e9eef6] dark:bg-[#2b2b2b] text-[#444746] dark:text-[#c4c7c5]'}"
        >
          {categories.length}
        </span>
      </button>

      <button
        id="item-tab-product_lines"
        type="button"
        role="tab"
        aria-selected={activeTab === "PRODUCT_LINES"}
        onclick={() => (activeTab = "PRODUCT_LINES")}
        class="item-page-tab relative px-3.5 py-2 text-xs font-medium rounded-t-xl transition-colors flex items-center gap-1.5 whitespace-nowrap shrink-0 cursor-pointer {activeTab ===
        'PRODUCT_LINES'
          ? 'text-teal-700 dark:text-teal-400 bg-teal-50 dark:bg-teal-950/35'
          : 'text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#282a2c]'}"
      >
        <Layers class="w-3.5 h-3.5" />
        <span>Lini Produk</span>
        <span
          class="px-1.5 py-0.5 rounded-full text-[10px] font-mono leading-none {activeTab ===
          'PRODUCT_LINES'
            ? 'bg-teal-600/15 text-teal-800 dark:text-teal-300'
            : 'bg-[#e9eef6] dark:bg-[#2b2b2b] text-[#444746] dark:text-[#c4c7c5]'}"
        >
          {productLines.length}
        </span>
      </button>
    </div>

    {#if isCatalogTab}
      <div class="text-xs text-[#747775] dark:text-[#c4c7c5] shrink-0 font-mono pb-1">
        Halaman {currentPage} dari {totalPages}
      </div>
    {/if}
  </div>

  <!-- TAB VIEW 1: ITEM CATALOG TABLE -->
  {#if isCatalogTab}
    <div role="tabpanel" aria-labelledby={activeTabButtonId} class="flex flex-col gap-5">
      <!-- Search and Filter Bar -->
      <div
        class="flex flex-wrap items-center justify-between gap-3 bg-[#f8fafd] dark:bg-[#1e1f20] p-3 rounded-2xl border border-[#e1e5ea] dark:border-[#444746]"
      >
        <div class="flex-1 min-w-[240px] relative">
          <Search
            class="w-4 h-4 text-[#747775] dark:text-[#c4c7c5] absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none"
          />
          <input
            type="text"
            bind:value={searchQuery}
            onkeydown={(e) => e.key === "Enter" && loadItems()}
            placeholder="Cari kode SKU/KFA, nama item, atau nama generik (tekan Enter)..."
            class="w-full h-10 pl-10 pr-4 rounded-xl bg-white dark:bg-[#2b2b2b] border border-[#e1e5ea] dark:border-[#444746] focus:border-[#0b57d0] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-none transition-all shadow-2xs"
          />
        </div>

        <div class="flex items-center gap-2 flex-wrap">
          <!-- Filter Kategori -->
          <div class="w-48">
            <M3Select
              bind:value={filterCategoryId}
              options={categoryFilterOptions}
              onchange={loadItems}
              placeholder="Semua Kategori"
            />
          </div>

          <!-- Filter Lini Produk -->
          <div class="w-48">
            <M3Select
              bind:value={filterProductLineId}
              options={productLineFilterOptions}
              onchange={loadItems}
              placeholder="Semua Lini Produk"
            />
          </div>

          <!-- Filter Status -->
          <div class="w-36">
            <M3Select
              bind:value={filterStatus}
              options={statusFilterOptions}
              onchange={loadItems}
              placeholder="Semua Status"
            />
          </div>
        </div>
      </div>

      <!-- Data Table Subcomponent -->
      <ItemTable
        {items}
        {isLoading}
        {currentPage}
        {totalPages}
        {totalItems}
        onPageChange={(p) => {
          currentPage = p;
          loadItems();
        }}
        onViewDetail={handleOpenDetail}
        onEdit={handleOpenEdit}
        onDelete={handleOpenDelete}
        onCreate={() => handleOpenCreate()}
      />
    </div>

    <!-- TAB VIEW 2: MASTER KATEGORI ITEM -->
  {:else if activeTab === "CATEGORIES"}
    <div role="tabpanel" aria-labelledby="item-tab-categories">
      <ItemCategoryTab
        {categories}
        onRefresh={loadReferences}
        {showToast}
      />
    </div>

    <!-- TAB VIEW 3: MASTER LINI PRODUK PERSEDIAAN -->
  {:else}
    <div role="tabpanel" aria-labelledby="item-tab-product_lines">
      <ItemProductLineTab
        {productLines}
        onRefresh={loadReferences}
        {showToast}
      />
    </div>
  {/if}
</div>

<!-- ======================================================== -->
<!-- MODAL KOMPONEN                                           -->
<!-- ======================================================== -->

<!-- 1. Modal Rincian Item (Detail Modal) -->
<ItemDetailModal
  isOpen={showDetailModal}
  itemSummary={selectedDetailItem}
  onClose={() => (showDetailModal = false)}
  onEdit={(item) => {
    showDetailModal = false;
    handleOpenEdit(item);
  }}
  {showToast}
/>

<!-- 2. Modal Form Tambah / Edit Item -->
<ItemFormModal
  isOpen={showFormModal}
  mode={formMode}
  initialItem={selectedEditItem}
  initialType={formTargetType}
  {categories}
  {productLines}
  onClose={() => (showFormModal = false)}
  onSaved={() => {
    showFormModal = false;
    loadItems();
  }}
  {showToast}
/>

<!-- 3. Modal Konfirmasi Hapus -->
<ItemDeleteModal
  isOpen={showDeleteModal}
  item={itemToDelete}
  isLoading={isActionLoading}
  onClose={() => (showDeleteModal = false)}
  onConfirm={handleConfirmDelete}
/>

<style>
  .item-page-tab[aria-selected="true"]::after {
    content: "";
    position: absolute;
    inset: auto 0 0;
    border-block-end: 2.5px solid currentColor;
    border-radius: 999px;
  }
</style>
