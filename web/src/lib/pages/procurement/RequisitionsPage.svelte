<script lang="ts">
  import { onMount } from "svelte";
  import {
    ClipboardList,
    Plus,
    RefreshCw,
    Eye,
    Pencil,
    AlertTriangle,
    CheckCircle,
    Sparkles,
    ChevronLeft,
    ChevronRight,
  } from "@lucide/svelte";
  import {
    listRequisitions,
    getRequisitionById,
    getLowStockSuggestions,
    listSuppliers,
  } from "$lib/api/procurement";
  import { listStorages } from "$lib/api/inventory";
  import { getDepartments } from "$lib/api/organization";
  import { getItems, getItemById, getItemProductLines } from "$lib/api/catalog";
  import { auth } from "$lib/stores/auth.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import PRFormModal from "$lib/components/procurement/PRFormModal.svelte";
  import PRDetailModal from "$lib/components/procurement/PRDetailModal.svelte";
  import PRLowStockSuggestionsModal from "$lib/components/procurement/PRLowStockSuggestionsModal.svelte";
  import {
    createEmptyPRLine,
    PR_STATUS_BADGE,
    type PRFormSeed,
  } from "$lib/components/procurement/prHelpers";
  import { localTodayISO } from "$lib/components/procurement/utils";
  import type {
    PRRecord,
    PRStatus,
    PRPriority,
    LowStockSuggestionRecord,
    SupplierRecord,
  } from "$lib/types/procurement";
  import type { StorageRecord } from "$lib/types/inventory";
  import type { DepartementRecord } from "$lib/types/master/departement";
  import type {
    ItemProductLineRecord,
    ItemSummaryRecord,
    ItemUnitRecord,
  } from "$lib/types/master/item";

  let list = $state<PRRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(1);
  let page = $state(1);
  const limit = 20;

  let search = $state("");
  let filterStatus = $state<PRStatus | "">("");
  let filterPriority = $state<PRPriority | "">("");

  let departments = $state<DepartementRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let productLines = $state<ItemProductLineRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let itemsByProductLine = $state<Record<string, ItemSummaryRecord[]>>({});
  let loadingProductLineItems = $state(false);
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});

  let isLoading = $state(false);
  let errorMsg = $state("");
  let successMsg = $state("");
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  // Form Modal
  let formModalOpen = $state(false);
  let formSeed = $state<PRFormSeed | null>(null);

  // Detail Modal
  let detailModalOpen = $state(false);
  let selectedPR = $state<PRRecord | null>(null);

  // Low-Stock Suggestions Modal
  let suggestModalOpen = $state(false);
  let suggestions = $state<LowStockSuggestionRecord[]>([]);
  let loadingSuggestions = $state(false);

  const deptMap = $derived(new Map(departments.map((d) => [d.id, d.name])));
  const productLineMap = $derived(
    new Map(productLines.map((pl) => [pl.id, pl])),
  );
  const itemMap = $derived.by(() => {
    const map = new Map<string, ItemSummaryRecord>();
    for (const item of catalogItems) map.set(item.id, item);
    for (const group of Object.values(itemsByProductLine)) {
      for (const item of group) map.set(item.id, item);
    }
    return map;
  });
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));

  function getBaseUnitName(itemId: string): string {
    const cat = itemMap.get(itemId);
    const fromSummary = cat?.base_unit?.unit_name || cat?.base_unit_name;
    if (fromSummary) return fromSummary;
    const fromUnits = unitsByItem[itemId]?.find(
      (u) => u.is_base_unit,
    )?.unit_name;
    return fromUnits || "satuan dasar";
  }

  function showSuccess(msg: string) {
    successMsg = msg;
    if (successTimer) clearTimeout(successTimer);
    successTimer = setTimeout(() => {
      successMsg = "";
      successTimer = null;
    }, 3500);
  }

  async function ensureItemUnits(itemId: string): Promise<ItemUnitRecord[]> {
    if (!itemId) return [];
    if (unitsByItem[itemId]) return unitsByItem[itemId];
    try {
      const detail = await getItemById(itemId);
      const units = detail.units || [];
      unitsByItem[itemId] = units;
      return units;
    } catch {
      return [];
    }
  }

  async function ensureUnitsForItems(itemIds: string[]): Promise<void> {
    const uniqueIds = [...new Set(itemIds.filter(Boolean))];
    await Promise.all(uniqueIds.map((id) => ensureItemUnits(id)));
  }

  async function ensureItemsForProductLine(
    productLineId: string,
  ): Promise<void> {
    if (!productLineId || itemsByProductLine[productLineId]) return;
    loadingProductLineItems = true;
    try {
      const res = await getItems({
        limit: 500,
        is_active: true,
        product_line_id: productLineId,
      });
      itemsByProductLine[productLineId] = res.data || [];
    } catch {
      // Fallback to client-side filtering of catalogItems
    } finally {
      loadingProductLineItems = false;
    }
  }

  async function loadLookups() {
    try {
      const [deptRes, stList, itRes, plRes, supRes] = await Promise.all([
        getDepartments({ limit: 200 }),
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500, is_active: true }),
        getItemProductLines({ limit: 100, is_active: true }),
        listSuppliers({ limit: 200, is_active: true }),
      ]);
      departments = deptRes.data || [];
      storages = stList;
      catalogItems = itRes.data || [];
      productLines = plRes.data || [];
      suppliers = supRes.data || [];
    } catch (e) {
      errorMsg =
        e instanceof Error ? e.message : "Gagal memuat data referensi PR";
    }
  }

  async function fetchPRs() {
    isLoading = true;
    errorMsg = "";
    try {
      const res = await listRequisitions({
        search: search.trim() || undefined,
        status: filterStatus || undefined,
        priority: filterPriority || undefined,
        page,
        limit,
      });
      list = res.data;
      totalItems = res.meta.total_items;
      totalPages = Math.max(1, res.meta.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Gagal memuat daftar PR";
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    formSeed = {
      editingId: null,
      department_id: departments[0]?.id || "",
      target_storage_id: storages[0]?.id || "",
      product_line_id: "",
      order_category: "",
      is_cito: false,
      request_date: localTodayISO(),
      needed_by_date: "",
      priority: "NORMAL",
      notes: "",
      items: [],
    };
    formModalOpen = true;
  }

  async function openEdit(pr: PRRecord) {
    errorMsg = "";
    try {
      const full = await getRequisitionById(pr.id);
      const items = (full.items || []).map((it) => ({
        item_id: it.item_id,
        unit_id: it.unit_id,
        requested_qty: String(Number(it.requested_qty)),
        estimated_unit_price: String(Number(it.estimated_unit_price)),
        preferred_supplier_id: it.preferred_supplier_id || "",
        discount_1_percent: String(Number(it.discount_1_percent || 0)),
        discount_2_percent: String(Number(it.discount_2_percent || 0)),
        specifications: it.specifications || "",
        notes: it.notes || "",
      }));
      await Promise.all([
        ensureUnitsForItems(items.map((row) => row.item_id)),
        full.product_line_id
          ? ensureItemsForProductLine(full.product_line_id)
          : Promise.resolve(),
      ]);
      formSeed = {
        editingId: full.id,
        department_id: full.department_id,
        target_storage_id: full.target_storage_id || "",
        product_line_id: full.product_line_id || "",
        order_category: full.order_category || "",
        is_cito: Boolean(full.is_cito),
        request_date: full.request_date,
        needed_by_date: full.needed_by_date || "",
        priority: full.priority,
        notes: full.notes || "",
        items,
      };
      formModalOpen = true;
    } catch (err) {
      errorMsg =
        err instanceof Error
          ? err.message
          : "Gagal memuat draf PR untuk diubah";
    }
  }

  async function handleFormSaved(message: string) {
    formModalOpen = false;
    formSeed = null;
    showSuccess(message);
    await fetchPRs();
  }

  function closeFormModal() {
    formModalOpen = false;
    formSeed = null;
  }

  async function openDetail(pr: PRRecord) {
    errorMsg = "";
    try {
      const full = await getRequisitionById(pr.id);
      selectedPR = full;
      const missingUnitItemIds = (full.items || [])
        .filter((it) => {
          const cat = itemMap.get(it.item_id);
          return !cat?.base_unit?.unit_name && !cat?.base_unit_name;
        })
        .map((it) => it.item_id);
      await Promise.all([
        ensureUnitsForItems(missingUnitItemIds),
        full.product_line_id
          ? ensureItemsForProductLine(full.product_line_id)
          : Promise.resolve(),
      ]);
      detailModalOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : "Gagal memuat detail PR";
    }
  }

  async function handleDetailUpdated(updated: PRRecord, message: string) {
    selectedPR = updated;
    showSuccess(message);
    await fetchPRs();
  }

  async function openSuggestions() {
    suggestModalOpen = true;
    loadingSuggestions = true;
    try {
      const res = await getLowStockSuggestions({ limit: 50 });
      suggestions = res.data;
    } catch (e) {
      errorMsg =
        e instanceof Error ? e.message : "Gagal memuat saran stok menipis";
    } finally {
      loadingSuggestions = false;
    }
  }

  async function importSuggestionsToDraft() {
    if (suggestions.length === 0) return;
    await ensureUnitsForItems(suggestions.map((s) => s.item_id));
    const items = suggestions.map((s) => {
      const units = unitsByItem[s.item_id] || [];
      const baseUnit = units.find((u) => u.is_base_unit) || units[0];
      const row = createEmptyPRLine();
      row.item_id = s.item_id;
      row.unit_id = baseUnit?.id || "";
      row.requested_qty = String(Math.max(1, Number(s.suggested_qty || 1)));
      row.notes = `Stok tersedia ${Number(s.available_quantity)} < Min ${Number(s.min_stock)}`;
      return row;
    });
    formSeed = {
      editingId: null,
      department_id: departments[0]?.id || "",
      target_storage_id: suggestions[0].storage_id || storages[0]?.id || "",
      product_line_id: "",
      order_category: "",
      is_cito: false,
      request_date: localTodayISO(),
      needed_by_date: "",
      priority: "URGENT",
      notes: "Usulan otomatis dari stok menipis di bawah min_stock",
      items,
    };
    suggestModalOpen = false;
    formModalOpen = true;
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchPRs();
    })();
    return () => {
      if (successTimer) clearTimeout(successTimer);
    };
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div
        class="w-11 h-11 rounded-2xl bg-orange-100 dark:bg-orange-950/50 text-orange-700 dark:text-orange-300 flex items-center justify-center shrink-0"
      >
        <ClipboardList class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Usulan Pengadaan (Purchase Requisition)
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Permintaan barang dari unit/depo, saran otomatis dari stok menipis,
          hingga persetujuan konversi ke PO.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <M3Button variant="tonal" size="sm" onclick={openSuggestions}>
        <Sparkles class="w-4 h-4" />
        <span>Saran Stok Menipis</span>
      </M3Button>
      <M3Button
        variant="outlined"
        size="sm"
        onclick={fetchPRs}
        disabled={isLoading}
      >
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission("procurement:requisition:create")}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Buat Draf PR</span>
        </M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}
    <div
      class="p-3 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2"
    >
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  {#if errorMsg}
    <div
      class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
    >
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div
    class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-3 gap-3"
  >
    <input
      type="text"
      bind:value={search}
      onkeydown={(e) => {
        if (e.key === "Enter") {
          page = 1;
          fetchPRs();
        }
      }}
      placeholder="Cari nomor PR (Enter)..."
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    />
    <select
      bind:value={filterStatus}
      onchange={() => {
        page = 1;
        fetchPRs();
      }}
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    >
      <option value="">Semua Status</option>
      <option value="DRAFT">DRAFT</option>
      <option value="SUBMITTED">SUBMITTED</option>
      <option value="APPROVED">APPROVED</option>
      <option value="CONVERTED">CONVERTED</option>
      <option value="REJECTED">REJECTED</option>
      <option value="CANCELLED">CANCELLED</option>
    </select>
    <select
      bind:value={filterPriority}
      onchange={() => {
        page = 1;
        fetchPRs();
      }}
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    >
      <option value="">Semua Prioritas</option>
      <option value="NORMAL">NORMAL</option>
      <option value="URGENT">URGENT</option>
      <option value="CITO">CITO</option>
    </select>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    tabindex="0"
    role="region"
    aria-label="Daftar Purchase Requisition"
    class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]"
  >
    <table class="w-full text-xs text-left border-collapse">
      <thead
        class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]"
      >
        <tr>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">No. PR</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">
            Departemen Pengusul
          </th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Tgl Usulan</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Prioritas</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Status</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">
            Aksi
          </th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr>
            <td colspan="6" class="px-4 py-8 text-center text-[#747775]">
              Memuat daftar PR...
            </td>
          </tr>
        {:else if list.length === 0}
          <tr>
            <td colspan="6" class="px-4 py-10 text-center text-[#747775]">
              Belum ada Purchase Requisition. ({totalItems} total)
            </td>
          </tr>
        {:else}
          {#each list as pr (pr.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td
                class="px-4 py-3 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap"
              >
                {pr.pr_number}
              </td>
              <td class="px-4 py-3">
                {deptMap.get(pr.department_id) || pr.department_id}
              </td>
              <td class="px-4 py-3 font-mono whitespace-nowrap">
                {pr.request_date}
              </td>
              <td class="px-4 py-3 font-semibold whitespace-nowrap">
                {pr.priority}
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span
                  class="px-2 py-0.5 rounded-full text-[11px] font-semibold {PR_STATUS_BADGE[
                    pr.status
                  ]}"
                >
                  {pr.status}
                </span>
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button
                    type="button"
                    onclick={() => openDetail(pr)}
                    class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1"
                  >
                    <Eye class="w-3.5 h-3.5" />
                    <span>Detail</span>
                  </button>
                  {#if pr.status === "DRAFT" && auth.hasPermission("procurement:requisition:update")}
                    <button
                      type="button"
                      onclick={() => openEdit(pr)}
                      class="px-2 py-1 rounded-lg border border-[#e1e5ea] hover:bg-[#f0f4f9] cursor-pointer inline-flex items-center gap-1"
                    >
                      <Pencil class="w-3.5 h-3.5" />
                    </button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <!-- Pagination -->
  <div
    class="flex items-center justify-between text-xs text-[#444746] dark:text-[#c4c7c5]"
  >
    <span>Halaman {page} dari {totalPages} (Total {totalItems} PR)</span>
    <div class="flex items-center gap-1.5">
      <M3Button
        variant="outlined"
        size="sm"
        disabled={page <= 1 || isLoading}
        onclick={() => {
          page = Math.max(1, page - 1);
          fetchPRs();
        }}
      >
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button
        variant="outlined"
        size="sm"
        disabled={page >= totalPages || isLoading}
        onclick={() => {
          page = Math.min(totalPages, page + 1);
          fetchPRs();
        }}
      >
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

{#if formModalOpen && formSeed}
  <PRFormModal
    seed={formSeed}
    {departments}
    {storages}
    {productLines}
    {suppliers}
    {catalogItems}
    {itemsByProductLine}
    {loadingProductLineItems}
    {unitsByItem}
    {itemMap}
    {supplierMap}
    {ensureItemUnits}
    {ensureUnitsForItems}
    {ensureItemsForProductLine}
    {getBaseUnitName}
    onSaved={handleFormSaved}
    onClose={closeFormModal}
  />
{/if}

<PRDetailModal
  isOpen={detailModalOpen}
  pr={selectedPR}
  {deptMap}
  {storageMap}
  {productLineMap}
  {itemMap}
  {supplierMap}
  {getBaseUnitName}
  onUpdated={handleDetailUpdated}
  onClose={() => (detailModalOpen = false)}
/>

<PRLowStockSuggestionsModal
  isOpen={suggestModalOpen}
  {suggestions}
  loading={loadingSuggestions}
  {storageMap}
  {itemMap}
  onImport={importSuggestionsToDraft}
  onClose={() => (suggestModalOpen = false)}
/>
