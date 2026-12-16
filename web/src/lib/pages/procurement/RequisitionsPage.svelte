<script lang="ts">
  import { onMount } from "svelte";
  import {
    ClipboardList,
    Plus,
    Trash2,
    RefreshCw,
    Eye,
    Pencil,
    Send,
    CheckCircle2,
    XCircle,
    AlertTriangle,
    CheckCircle,
    Sparkles,
    ChevronLeft,
    ChevronRight,
    Check,
    X,
  } from "@lucide/svelte";
  import {
    listRequisitions,
    getRequisitionById,
    createRequisition,
    updateRequisition,
    getLowStockSuggestions,
    submitRequisition,
    approveRequisition,
    rejectRequisition,
    cancelRequisition,
    listSuppliers,
  } from "$lib/api/procurement";
  import { listStorages } from "$lib/api/inventory";
  import { getDepartments } from "$lib/api/organization";
  import { getItems, getItemById, getItemProductLines } from "$lib/api/catalog";
  import { auth } from "$lib/stores/auth.svelte";
  import { confirmDialog } from "$lib/stores/confirm.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import QuickPicksItemModal from "$lib/components/procurement/QuickPicksItemModal.svelte";
  import { PO_CATEGORY_LABEL } from "$lib/components/procurement/poHelpers";
  import { localTodayISO, formatIDR } from "$lib/components/procurement/utils";
  import type {
    OrderCategory,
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

  interface PRFormLine {
    item_id: string;
    unit_id: string;
    requested_qty: string;
    estimated_unit_price: string;
    preferred_supplier_id: string;
    discount_1_percent: string;
    discount_2_percent: string;
    specifications: string;
    notes: string;
  }

  function createEmptyPRLine(): PRFormLine {
    return {
      item_id: "",
      unit_id: "",
      requested_qty: "1",
      estimated_unit_price: "0",
      preferred_supplier_id: "",
      discount_1_percent: "0",
      discount_2_percent: "0",
      specifications: "",
      notes: "",
    };
  }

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
  let isSaving = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state("");
  let formErrorMsg = $state("");
  let detailErrorMsg = $state("");
  let successMsg = $state("");
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  // Form Modal
  let formModalOpen = $state(false);
  let quickPicksOpen = $state(false);
  let editingId = $state<string | null>(null);
  let formDeptId = $state("");
  let formStorageId = $state("");
  let formProductLineId = $state("");
  let formOrderCategory = $state<OrderCategory | "">("");
  let formIsCito = $state(false);
  let formReqDate = $state(localTodayISO());
  let formNeededDate = $state("");
  let formPriority = $state<PRPriority>("NORMAL");
  let formNotes = $state("");
  let formItems = $state<PRFormLine[]>([]);

  // Conditional Add / Edit Item Line Panel inside PR Form Modal
  let lineEditorOpen = $state(false);
  let editingLineIdx = $state<number | null>(null);
  let lineDraft = $state<PRFormLine>(createEmptyPRLine());
  let lineEditorError = $state("");

  // Detail Modal
  let detailModalOpen = $state(false);
  let selectedPR = $state<PRRecord | null>(null);
  let actionReason = $state("");
  let actionMode = $state<"reject" | "cancel" | null>(null);

  // Low-Stock Suggestions Modal
  let suggestModalOpen = $state(false);
  let suggestions = $state<LowStockSuggestionRecord[]>([]);
  let loadingSuggestions = $state(false);

  const deptMap = $derived(new Map(departments.map((d) => [d.id, d.name])));
  const productLineMap = $derived(
    new Map(productLines.map((pl) => [pl.id, pl])),
  );
  const selectedProductLine = $derived(
    formProductLineId ? productLineMap.get(formProductLineId) : undefined,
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
  const purchasableItems = $derived(
    catalogItems.filter((i) => i.item_type !== "TARIFF"),
  );
  const filteredPurchasableItems = $derived.by(() => {
    if (!formProductLineId) return purchasableItems;
    const fetched = itemsByProductLine[formProductLineId];
    if (fetched) {
      return fetched.filter((i) => i.item_type !== "TARIFF");
    }
    return purchasableItems.filter(
      (i) => (i.product_line?.id || i.product_line_id || "") === formProductLineId,
    );
  });

  function getBaseUnitName(itemId: string): string {
    const cat = itemMap.get(itemId);
    const fromSummary = cat?.base_unit?.unit_name || cat?.base_unit_name;
    if (fromSummary) return fromSummary;
    const fromUnits = unitsByItem[itemId]?.find(
      (u) => u.is_base_unit,
    )?.unit_name;
    return fromUnits || "satuan dasar";
  }

  const estimatedTotal = $derived.by(() => {
    let total = 0;
    for (const row of formItems) {
      total +=
        Number(row.requested_qty || 0) * Number(row.estimated_unit_price || 0);
    }
    return total;
  });

  const selectedPREstimatedTotal = $derived.by(() => {
    if (!selectedPR?.items) return 0;
    let total = 0;
    for (const it of selectedPR.items) {
      total +=
        Number(it.requested_qty || 0) * Number(it.estimated_unit_price || 0);
    }
    return total;
  });

  const statusBadge: Record<PRStatus, string> = {
    DRAFT: "bg-slate-100 text-slate-700",
    SUBMITTED: "bg-amber-100 text-amber-800",
    APPROVED: "bg-blue-100 text-blue-800",
    REJECTED: "bg-rose-100 text-rose-800",
    CONVERTED: "bg-emerald-100 text-emerald-800",
    CANCELLED: "bg-slate-200 text-slate-600",
  };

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

  async function ensureItemsForProductLine(productLineId: string): Promise<void> {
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

  async function onProductLineChange() {
    const targetPlId = formProductLineId;
    if (targetPlId) {
      await ensureItemsForProductLine(targetPlId);
    }
    if (
      lineEditorOpen &&
      lineDraft.item_id &&
      formProductLineId &&
      !filteredPurchasableItems.some((it) => it.id === lineDraft.item_id)
    ) {
      lineDraft.item_id = "";
      lineDraft.unit_id = "";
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

  function closeLineEditor() {
    lineEditorOpen = false;
    editingLineIdx = null;
    lineDraft = createEmptyPRLine();
    lineEditorError = "";
  }

  function closeFormModal() {
    formModalOpen = false;
    closeLineEditor();
  }

  function openAddLine() {
    lineEditorError = "";
    editingLineIdx = null;
    lineDraft = createEmptyPRLine();
    lineEditorOpen = true;
  }

  async function openEditLine(idx: number) {
    const row = formItems[idx];
    if (!row) return;
    lineEditorError = "";
    editingLineIdx = idx;
    lineDraft = { ...row };
    lineEditorOpen = true;
    if (row.item_id) {
      await ensureItemUnits(row.item_id);
    }
  }

  async function onDraftItemChange() {
    const units = await ensureItemUnits(lineDraft.item_id);
    const defaultUnit =
      units.find((u) => u.is_purchase_unit) ||
      units.find((u) => u.is_base_unit) ||
      units[0];
    lineDraft.unit_id = defaultUnit?.id || "";
  }

  function saveLineEditor() {
    lineEditorError = "";
    if (!lineDraft.item_id) {
      lineEditorError = "Item katalog wajib dipilih.";
      return;
    }
    const qty = Number(lineDraft.requested_qty);
    if (!Number.isFinite(qty) || qty <= 0) {
      lineEditorError = "Jumlah diminta (Qty) harus lebih dari 0.";
      return;
    }
    const price = Number(lineDraft.estimated_unit_price || 0);
    if (!Number.isFinite(price) || price < 0) {
      lineEditorError = "Estimasi harga satuan tidak boleh negatif.";
      return;
    }
    const d1 = Number(lineDraft.discount_1_percent || 0);
    const d2 = Number(lineDraft.discount_2_percent || 0);
    if (
      !Number.isFinite(d1) ||
      d1 < 0 ||
      d1 > 100 ||
      !Number.isFinite(d2) ||
      d2 < 0 ||
      d2 > 100
    ) {
      lineEditorError = "Diskon harus berada di antara 0% sampai 100%.";
      return;
    }
    const saved: PRFormLine = { ...lineDraft };
    if (editingLineIdx !== null) {
      formItems = formItems.map((it, i) => (i === editingLineIdx ? saved : it));
    } else {
      formItems = [...formItems, saved];
    }
    closeLineEditor();
  }

  function removeLine(idx: number) {
    if (editingLineIdx === idx) {
      closeLineEditor();
    } else if (editingLineIdx !== null && idx < editingLineIdx) {
      editingLineIdx -= 1;
    }
    formItems = formItems.filter((_, i) => i !== idx);
  }

  function openCreate() {
    formErrorMsg = "";
    editingId = null;
    formDeptId = departments[0]?.id || "";
    formStorageId = storages[0]?.id || "";
    formProductLineId = "";
    formOrderCategory = "";
    formIsCito = false;
    formReqDate = localTodayISO();
    formNeededDate = "";
    formPriority = "NORMAL";
    formNotes = "";
    formItems = [];
    closeLineEditor();
    formModalOpen = true;
  }

  async function openEdit(pr: PRRecord) {
    formErrorMsg = "";
    errorMsg = "";
    try {
      const full = await getRequisitionById(pr.id);
      editingId = full.id;
      formDeptId = full.department_id;
      formStorageId = full.target_storage_id || "";
      formProductLineId = full.product_line_id || "";
      formOrderCategory = full.order_category || "";
      formIsCito = Boolean(full.is_cito);
      formReqDate = full.request_date;
      formNeededDate = full.needed_by_date || "";
      formPriority = full.priority;
      formNotes = full.notes || "";
      formItems = (full.items || []).map((it) => ({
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
        ensureUnitsForItems(formItems.map((row) => row.item_id)),
        formProductLineId
          ? ensureItemsForProductLine(formProductLineId)
          : Promise.resolve(),
      ]);
      closeLineEditor();
      formModalOpen = true;
    } catch (err) {
      errorMsg =
        err instanceof Error
          ? err.message
          : "Gagal memuat draf PR untuk diubah";
    }
  }

  async function handleQuickPicksConfirm(picked: ItemSummaryRecord[]) {
    if (picked.length === 0) return;
    await ensureUnitsForItems(picked.map((item) => item.id));
    const added: PRFormLine[] = picked.map((item) => {
      const units = unitsByItem[item.id] || [];
      const defaultUnit =
        units.find((u) => u.is_purchase_unit) ||
        units.find((u) => u.is_base_unit) ||
        units[0];
      const row = createEmptyPRLine();
      row.item_id = item.id;
      row.unit_id = defaultUnit?.id || "";
      return row;
    });
    if (added.length > 0) {
      formItems = [...formItems, ...added];
    }
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    formErrorMsg = "";
    if (lineEditorOpen) {
      formErrorMsg =
        "Selesaikan atau batalkan panel tambah/edit item terlebih dahulu sebelum menyimpan draf PR.";
      return;
    }
    if (formItems.length === 0) {
      formErrorMsg = "Minimal harus ada 1 item dalam daftar usulan PR.";
      return;
    }
    isSaving = true;
    try {
      const payload = {
        department_id: formDeptId,
        target_storage_id: formStorageId || undefined,
        product_line_id: formProductLineId || undefined,
        order_category: formOrderCategory || undefined,
        is_cito: formIsCito,
        request_date: formReqDate,
        needed_by_date: formNeededDate || undefined,
        priority: formPriority,
        notes: formNotes.trim() || undefined,
        items: formItems.map((it) => ({
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          requested_qty: it.requested_qty,
          estimated_unit_price: it.estimated_unit_price || "0",
          preferred_supplier_id: it.preferred_supplier_id || undefined,
          discount_1_percent: it.discount_1_percent || "0",
          discount_2_percent: it.discount_2_percent || "0",
          specifications: it.specifications.trim() || undefined,
          notes: it.notes.trim() || undefined,
        })),
      };
      if (editingId) {
        await updateRequisition(editingId, payload);
        showSuccess("Draf PR berhasil diperbarui.");
      } else {
        await createRequisition(payload);
        showSuccess("Draf PR baru berhasil dibuat.");
      }
      closeFormModal();
      await fetchPRs();
    } catch (err) {
      formErrorMsg = err instanceof Error ? err.message : "Gagal menyimpan PR";
    } finally {
      isSaving = false;
    }
  }

  async function openDetail(pr: PRRecord) {
    actionMode = null;
    actionReason = "";
    detailErrorMsg = "";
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

  async function runWorkflowAction(
    action: "submit" | "approve" | "reject" | "cancel",
  ) {
    if (!selectedPR || isProcessing) return;
    detailErrorMsg = "";
    if (action === "reject" && !actionReason.trim()) {
      detailErrorMsg = "Alasan penolakan wajib diisi.";
      return;
    }
    if (action === "approve") {
      const ok = await confirmDialog({
        title: "Setujui PR",
        message: `Setujui usulan ${selectedPR.pr_number}?`,
        confirmText: "Setujui",
      });
      if (!ok) return;
    }
    isProcessing = true;
    try {
      if (action === "submit") {
        selectedPR = await submitRequisition(selectedPR.id);
        showSuccess("PR berhasil diajukan untuk persetujuan.");
      } else if (action === "approve") {
        selectedPR = await approveRequisition(selectedPR.id);
        showSuccess("PR berhasil disetujui.");
      } else if (action === "reject") {
        selectedPR = await rejectRequisition(
          selectedPR.id,
          actionReason.trim(),
        );
        actionMode = null;
        showSuccess("PR berhasil ditolak.");
      } else if (action === "cancel") {
        selectedPR = await cancelRequisition(
          selectedPR.id,
          actionReason.trim(),
        );
        actionMode = null;
        showSuccess("PR berhasil dibatalkan.");
      }
      await fetchPRs();
    } catch (err) {
      detailErrorMsg =
        err instanceof Error ? err.message : "Gagal memproses aksi PR";
    } finally {
      isProcessing = false;
    }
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
    formErrorMsg = "";
    editingId = null;
    formDeptId = departments[0]?.id || "";
    formStorageId = suggestions[0].storage_id || storages[0]?.id || "";
    formProductLineId = "";
    formOrderCategory = "";
    formIsCito = false;
    formReqDate = localTodayISO();
    formNeededDate = "";
    formPriority = "URGENT";
    formNotes = "Usulan otomatis dari stok menipis di bawah min_stock";
    await ensureUnitsForItems(suggestions.map((s) => s.item_id));
    formItems = suggestions.map((s) => {
      const units = unitsByItem[s.item_id] || [];
      const baseUnit = units.find((u) => u.is_base_unit) || units[0];
      const row = createEmptyPRLine();
      row.item_id = s.item_id;
      row.unit_id = baseUnit?.id || "";
      row.requested_qty = String(Math.max(1, Number(s.suggested_qty || 1)));
      row.notes = `Stok tersedia ${Number(s.available_quantity)} < Min ${Number(s.min_stock)}`;
      return row;
    });
    closeLineEditor();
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
                  class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[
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

<!-- Modal Form PR -->
<M3Modal
  isOpen={formModalOpen}
  title={editingId ? "Ubah Draf PR" : "Buat Draf PR Baru"}
  size="4xl"
  icon={ClipboardList}
  closeOnEscape={!quickPicksOpen}
  onsubmit={handleSave}
  onClose={closeFormModal}
>
  {#if formErrorMsg}
    <div
      class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
    >
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{formErrorMsg}</span>
    </div>
  {/if}
  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
      <div>
        <label
          for="pr-dept"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Departemen <span class="text-rose-600">*</span>
        </label>
        <select
          id="pr-dept"
          bind:value={formDeptId}
          required
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        >
          <option value="">-- Pilih Departemen --</option>
          {#each departments as d (d.id)}
            <option value={d.id}>{d.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label
          for="pr-storage"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Target Gudang
        </label>
        <select
          id="pr-storage"
          bind:value={formStorageId}
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        >
          <option value="">-- Opsional --</option>
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label
          for="pr-prio"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Prioritas
        </label>
        <select
          id="pr-prio"
          bind:value={formPriority}
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        >
          <option value="NORMAL">NORMAL</option>
          <option value="URGENT">URGENT</option>
          <option value="CITO">CITO</option>
        </select>
      </div>
      <div>
        <label
          for="pr-date"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Tanggal Usulan <span class="text-rose-600">*</span>
        </label>
        <input
          id="pr-date"
          type="date"
          bind:value={formReqDate}
          required
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>
      <div>
        <label
          for="pr-needed-date"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Tanggal Dibutuhkan (Opsional)
        </label>
        <input
          id="pr-needed-date"
          type="date"
          bind:value={formNeededDate}
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>
      <div>
        <label
          for="pr-product-line"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Product Line
        </label>
        <select
          id="pr-product-line"
          bind:value={formProductLineId}
          onchange={onProductLineChange}
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
        >
          <option value="">-- Opsional --</option>
          {#each productLines as pl (pl.id)}
            <option value={pl.id}>{pl.code} — {pl.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label
          for="pr-order-cat"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Jenis Pemesanan
        </label>
        <select
          id="pr-order-cat"
          bind:value={formOrderCategory}
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
        >
          <option value="">-- Otomatis per Item --</option>
          {#each Object.entries(PO_CATEGORY_LABEL) as [k, lbl]}
            <option value={k}>{lbl}</option>
          {/each}
        </select>
      </div>
      <div class="flex flex-col justify-end">
        <label
          class="h-9 px-3 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 inline-flex items-center gap-2 cursor-pointer"
        >
          <input type="checkbox" bind:checked={formIsCito} />
          <span class="font-bold text-rose-700 dark:text-rose-300">
            Tandai CITO
          </span>
        </label>
      </div>
    </div>

    <div>
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div>
          <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Daftar Item Usulan ({formItems.length} item)
          </span>
          <p class="text-[11px] text-[#747775] mt-0.5">
            Klik <strong>Tambah Item</strong> atau ikon <strong>Edit</strong> pada
            baris tabel untuk membuka panel input item.
          </p>
        </div>
        <div class="flex items-center gap-2">
          <M3Button
            variant="outlined"
            size="sm"
            onclick={() => (quickPicksOpen = true)}
          >
            <span>Quick Picks</span>
          </M3Button>
          <M3Button variant="tonal" size="sm" onclick={openAddLine}>
            <Plus class="w-3.5 h-3.5" />
            <span>Tambah Item</span>
          </M3Button>
        </div>
      </div>

      {#if lineEditorOpen}
        {@const draftUnits = unitsByItem[lineDraft.item_id] || []}
        {@const draftSelectedItem = lineDraft.item_id
          ? itemMap.get(lineDraft.item_id)
          : undefined}
        {@const draftBaseUnit = getBaseUnitName(lineDraft.item_id)}
        {@const draftSelectedUnit = draftUnits.find(
          (u) => u.id === lineDraft.unit_id,
        )}
        {@const draftConv = Number(draftSelectedUnit?.conversion_factor || 1)}
        {@const draftQtyNum = Number(lineDraft.requested_qty || 0)}
        {@const draftSubtotal =
          draftQtyNum * Number(lineDraft.estimated_unit_price || 0)}

        <div
          class="mb-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#0b57d0]/30 dark:border-[#a8c7fa]/30 p-3.5 space-y-3 shadow-xs"
        >
          <div
            class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]"
          >
            <div class="flex items-center gap-2">
              <span
                class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]"
              >
                {editingLineIdx !== null
                  ? `Edit Item #${editingLineIdx + 1}`
                  : "Tambah Item Baru"}
              </span>
              {#if draftSelectedItem?.item_type}
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                >
                  {draftSelectedItem.item_type}
                </span>
              {/if}
            </div>

            <div class="flex items-center gap-3">
              <span class="text-[11px] text-[#747775]">
                Subtotal: <strong
                  class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]"
                >
                  {formatIDR(draftSubtotal)}
                </strong>
              </span>
              <button
                type="button"
                aria-label="Tutup panel item"
                onclick={closeLineEditor}
                class="p-1 rounded-lg text-[#747775] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3] hover:bg-[#e1e5ea]/60 dark:hover:bg-[#353738] cursor-pointer"
              >
                <X class="w-4 h-4" />
              </button>
            </div>
          </div>

          {#if lineEditorError}
            <div
              class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
            >
              <AlertTriangle class="w-4 h-4 shrink-0" />
              <span>{lineEditorError}</span>
            </div>
          {/if}

          <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
            <div class="sm:col-span-7">
              <label
                for="pr-draft-item"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Item Katalog <span class="text-rose-600">*</span>
                {#if selectedProductLine}
                  <span class="font-normal text-[#0b57d0] dark:text-[#a8c7fa] ml-1">
                    (Filter: {selectedProductLine.code} — {selectedProductLine.name})
                  </span>
                {/if}
              </label>
              <select
                id="pr-draft-item"
                bind:value={lineDraft.item_id}
                onchange={onDraftItemChange}
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                <option value="">
                  {#if loadingProductLineItems}
                    -- Memuat item Product Line... --
                  {:else if formProductLineId && filteredPurchasableItems.length === 0}
                    -- Tidak ada item pada Product Line ini --
                  {:else}
                    -- Pilih Item --
                  {/if}
                </option>
                {#if lineDraft.item_id && !filteredPurchasableItems.some((it) => it.id === lineDraft.item_id)}
                  {@const fallbackItem = itemMap.get(lineDraft.item_id)}
                  <option value={lineDraft.item_id}>
                    {fallbackItem
                      ? `${fallbackItem.code} — ${fallbackItem.name} (di luar Product Line terpilih)`
                      : lineDraft.item_id}
                  </option>
                {/if}
                {#each filteredPurchasableItems as it (it.id)}
                  <option value={it.id}>{it.code} — {it.name}</option>
                {/each}
              </select>
            </div>
            <div class="sm:col-span-5">
              <label
                for="pr-draft-unit"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Satuan Pembelian
              </label>
              <select
                id="pr-draft-unit"
                bind:value={lineDraft.unit_id}
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                {#if draftUnits.length === 0}
                  <option value="">Default</option>
                {:else}
                  {#each draftUnits as u (u.id)}
                    <option value={u.id}>
                      {Number(u.conversion_factor) > 1
                        ? `${u.unit_name} (1 ${u.unit_name} = ${Number(u.conversion_factor).toLocaleString("id-ID")} ${draftBaseUnit})`
                        : u.unit_name}
                    </option>
                  {/each}
                {/if}
              </select>
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
            <div class="sm:col-span-3">
              <label
                for="pr-draft-qty"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Jumlah Diminta (Qty) <span class="text-rose-600">*</span>
              </label>
              <input
                id="pr-draft-qty"
                type="number"
                step="0.0001"
                min="0.0001"
                bind:value={lineDraft.requested_qty}
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
              />
              {#if draftConv > 1 && draftQtyNum > 0}
                <p class="text-[11px] text-[#747775] mt-1">
                  Setara {(draftQtyNum * draftConv).toLocaleString("id-ID")}
                  {draftBaseUnit}
                </p>
              {/if}
            </div>
            <div class="sm:col-span-4">
              <label
                for="pr-draft-price"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Estimasi Harga Satuan (Rp)
              </label>
              <input
                id="pr-draft-price"
                type="number"
                step="0.01"
                min="0"
                bind:value={lineDraft.estimated_unit_price}
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
              />
            </div>
            <div class="sm:col-span-5">
              <label
                for="pr-draft-notes"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Catatan Baris (Opsional)
              </label>
              <input
                id="pr-draft-notes"
                type="text"
                bind:value={lineDraft.notes}
                placeholder="Misal: kebutuhan ruangan"
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
              />
            </div>
          </div>

          <div class="grid grid-cols-2 sm:grid-cols-12 gap-3 pt-1">
            <div class="sm:col-span-4">
              <label
                for="pr-draft-sup"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Supplier Preferensi
              </label>
              <select
                id="pr-draft-sup"
                bind:value={lineDraft.preferred_supplier_id}
                class="w-full h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
              >
                <option value="">-- Otomatis / Kosong --</option>
                {#each suppliers as sup (sup.id)}
                  <option value={sup.id}>{sup.code} — {sup.name}</option>
                {/each}
              </select>
            </div>
            <div class="sm:col-span-2">
              <label
                for="pr-draft-d1"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Disc 1 (%)
              </label>
              <input
                id="pr-draft-d1"
                type="number"
                min="0"
                max="100"
                step="0.01"
                bind:value={lineDraft.discount_1_percent}
                class="w-full h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono"
              />
            </div>
            <div class="sm:col-span-2">
              <label
                for="pr-draft-d2"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Disc 2 (%)
              </label>
              <input
                id="pr-draft-d2"
                type="number"
                min="0"
                max="100"
                step="0.01"
                bind:value={lineDraft.discount_2_percent}
                class="w-full h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono"
              />
            </div>
            <div class="sm:col-span-4">
              <label
                for="pr-draft-spec"
                class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
              >
                Spesifikasi
              </label>
              <input
                id="pr-draft-spec"
                type="text"
                bind:value={lineDraft.specifications}
                placeholder="Merk / spek khusus..."
                class="w-full h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
              />
            </div>
          </div>

          <div
            class="flex items-center justify-end gap-2 pt-2.5 border-t border-[#e1e5ea] dark:border-[#353738]"
          >
            <M3Button variant="text" size="sm" onclick={closeLineEditor}>
              Batal
            </M3Button>
            <M3Button size="sm" onclick={saveLineEditor}>
              <Check class="w-3.5 h-3.5" />
              <span>
                {editingLineIdx !== null
                  ? "Simpan Perubahan"
                  : "Tambahkan Item"}
              </span>
            </M3Button>
          </div>
        </div>
      {/if}

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div
        tabindex="0"
        role="region"
        aria-label="Tabel Daftar Item Usulan PR"
        class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-72 bg-white dark:bg-[#1e1f20]"
      >
        <table class="w-full text-xs text-left border-collapse">
          <thead
            class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]"
          >
            <tr>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold whitespace-nowrap w-10"
              >
                #
              </th>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold whitespace-nowrap"
              >
                Item Katalog
              </th>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold whitespace-nowrap"
              >
                Qty &amp; Satuan
              </th>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold text-right whitespace-nowrap"
              >
                Est. Harga &amp; Disc
              </th>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold whitespace-nowrap"
              >
                Supplier Preferensi
              </th>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold text-right whitespace-nowrap"
              >
                Subtotal
              </th>
              <th
                scope="col"
                class="px-3 py-2.5 font-semibold text-right whitespace-nowrap"
              >
                Aksi
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
            {#if formItems.length === 0}
              <tr>
                <td colspan="7" class="px-4 py-8 text-center text-[#747775]">
                  Belum ada item usulan. Klik <strong>Tambah Item</strong> atau
                  <strong>Quick Picks</strong> untuk menambahkan.
                </td>
              </tr>
            {:else}
              {#each formItems as row, idx (idx)}
                {@const units = unitsByItem[row.item_id] || []}
                {@const selectedItem = row.item_id
                  ? itemMap.get(row.item_id)
                  : undefined}
                {@const baseUnit = getBaseUnitName(row.item_id)}
                {@const selectedUnit = units.find((u) => u.id === row.unit_id)}
                {@const unitLabel = selectedUnit?.unit_name || baseUnit}
                {@const conv = Number(selectedUnit?.conversion_factor || 1)}
                {@const qtyNum = Number(row.requested_qty || 0)}
                {@const priceNum = Number(row.estimated_unit_price || 0)}
                {@const disc1 = Number(row.discount_1_percent || 0)}
                {@const disc2 = Number(row.discount_2_percent || 0)}
                {@const lineSubtotal = qtyNum * priceNum}
                {@const prefSupplier = row.preferred_supplier_id
                  ? supplierMap.get(row.preferred_supplier_id)
                  : undefined}

                <tr
                  class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70 {editingLineIdx ===
                  idx
                    ? 'bg-[#e8f0fe]/50 dark:bg-[#0b57d0]/15'
                    : ''}"
                >
                  <td
                    class="px-3 py-2.5 font-mono text-[#747775] whitespace-nowrap"
                  >
                    {idx + 1}
                  </td>
                  <td class="px-3 py-2.5 min-w-[200px]">
                    <div class="flex items-center gap-1.5 flex-wrap">
                      {#if selectedItem?.code}
                        <span
                          class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]"
                        >
                          {selectedItem.code}
                        </span>
                      {/if}
                      <span
                        class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]"
                      >
                        {selectedItem?.name || row.item_id || "-"}
                      </span>
                      {#if selectedItem?.item_type}
                        <span
                          class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                        >
                          {selectedItem.item_type}
                        </span>
                      {/if}
                    </div>
                    {#if row.specifications}
                      <div class="text-[11px] text-[#747775] mt-0.5">
                        Spek: {row.specifications}
                      </div>
                    {/if}
                    {#if row.notes}
                      <div class="text-[11px] text-[#747775] mt-0.5">
                        Catatan: {row.notes}
                      </div>
                    {/if}
                  </td>
                  <td class="px-3 py-2.5 whitespace-nowrap">
                    <div
                      class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
                    >
                      {qtyNum.toLocaleString("id-ID")}
                      <span
                        class="font-sans font-normal text-[#444746] dark:text-[#c4c7c5]"
                      >
                        {unitLabel}
                      </span>
                    </div>
                    {#if conv > 1 && qtyNum > 0}
                      <div class="text-[11px] text-[#747775]">
                        = {(qtyNum * conv).toLocaleString("id-ID")}
                        {baseUnit}
                      </div>
                    {/if}
                  </td>
                  <td class="px-3 py-2.5 text-right whitespace-nowrap">
                    <div class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">
                      {formatIDR(priceNum)}
                    </div>
                    {#if disc1 > 0 || disc2 > 0}
                      <div
                        class="text-[11px] text-amber-700 dark:text-amber-300 font-mono"
                      >
                        Disc {disc1}%{disc2 > 0 ? ` + ${disc2}%` : ""}
                      </div>
                    {/if}
                  </td>
                  <td
                    class="px-3 py-2.5 max-w-[180px] truncate"
                    title={prefSupplier
                      ? `${prefSupplier.code} — ${prefSupplier.name}`
                      : ""}
                  >
                    {#if prefSupplier}
                      <span class="font-mono text-[11px] text-[#747775]">
                        {prefSupplier.code}
                      </span>
                      <span class="ml-1">{prefSupplier.name}</span>
                    {:else}
                      <span class="text-[#747775]">-</span>
                    {/if}
                  </td>
                  <td
                    class="px-3 py-2.5 text-right font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap"
                  >
                    {formatIDR(lineSubtotal)}
                  </td>
                  <td class="px-3 py-2.5 text-right whitespace-nowrap">
                    <div class="inline-flex items-center gap-1">
                      <button
                        type="button"
                        aria-label="Edit item #{idx + 1}"
                        onclick={() => openEditLine(idx)}
                        class="p-1.5 rounded-lg border border-[#e1e5ea] dark:border-[#353738] text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#e8f0fe] dark:hover:bg-[#0b57d0]/20 cursor-pointer"
                      >
                        <Pencil class="w-3.5 h-3.5" />
                      </button>
                      <button
                        type="button"
                        aria-label="Hapus item #{idx + 1}"
                        onclick={() => removeLine(idx)}
                        class="p-1.5 rounded-lg border border-rose-200/80 dark:border-rose-900/60 text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 cursor-pointer"
                      >
                        <Trash2 class="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      </div>

      <div
        class="flex flex-wrap items-center justify-between gap-3 mt-3 pt-3 border-t border-[#e1e5ea] dark:border-[#353738]"
      >
        <M3Button variant="outlined" size="sm" onclick={openAddLine}>
          <Plus class="w-3.5 h-3.5" />
          <span>Tambah Item</span>
        </M3Button>
        <div class="text-right">
          <div class="text-[11px] text-[#747775]">Total Estimasi Usulan PR</div>
          <div
            class="text-sm font-bold font-mono text-[#0b57d0] dark:text-[#a8c7fa]"
          >
            {formatIDR(estimatedTotal)}
          </div>
        </div>
      </div>
    </div>

    <div>
      <label for="pr-notes" class="block font-semibold mb-1">Catatan</label>
      <textarea
        id="pr-notes"
        rows="2"
        bind:value={formNotes}
        class="w-full p-2.5 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      ></textarea>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={closeFormModal}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>
      {isSaving ? "Menyimpan..." : "Simpan Draf PR"}
    </M3Button>
  {/snippet}
</M3Modal>

<!-- Modal Detail & Workflow PR -->
<M3Modal
  isOpen={detailModalOpen}
  title={selectedPR ? `Detail PR ${selectedPR.pr_number}` : "Detail PR"}
  subtitle={selectedPR
    ? `Status: ${selectedPR.status} • Prioritas: ${selectedPR.priority}${selectedPR.is_cito ? " • CITO" : ""}`
    : ""}
  size="4xl"
  icon={ClipboardList}
  onClose={() => (detailModalOpen = false)}
>
  {#if detailErrorMsg}
    <div
      class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
    >
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{detailErrorMsg}</span>
    </div>
  {/if}
  {#if selectedPR}
    {@const selectedPL = selectedPR.product_line_id
      ? productLineMap.get(selectedPR.product_line_id)
      : undefined}
    <div class="flex flex-col gap-4 text-xs">
      <div
        class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3 p-3.5 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      >
        <div>
          <span class="text-[#747775]">Departemen:</span>
          <div class="font-semibold">
            {deptMap.get(selectedPR.department_id) || selectedPR.department_id}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Target Gudang:</span>
          <div class="font-semibold">
            {selectedPR.target_storage_id
              ? storageMap.get(selectedPR.target_storage_id) ||
                selectedPR.target_storage_id
              : "-"}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Product Line:</span>
          <div class="font-semibold">
            {selectedPL
              ? `${selectedPL.code} — ${selectedPL.name}`
              : selectedPR.product_line_id || "-"}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Jenis Pemesanan:</span>
          <div class="font-semibold">
            {selectedPR.order_category
              ? PO_CATEGORY_LABEL[selectedPR.order_category] ||
                selectedPR.order_category
              : "Otomatis per Item"}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Tanggal Usulan:</span>
          <div class="font-mono font-semibold">{selectedPR.request_date}</div>
        </div>
        <div>
          <span class="text-[#747775]">Tanggal Dibutuhkan:</span>
          <div class="font-mono font-semibold">
            {selectedPR.needed_by_date || "-"}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Prioritas:</span>
          <div class="flex items-center gap-1.5 font-semibold">
            <span>{selectedPR.priority}</span>
            {#if selectedPR.is_cito}
              <span
                class="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300"
              >
                CITO
              </span>
            {/if}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Status:</span>
          <div class="mt-0.5">
            <span
              class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[
                selectedPR.status
              ]}"
            >
              {selectedPR.status}
            </span>
          </div>
        </div>
      </div>

      {#if selectedPR.notes}
        <div
          class="p-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
        >
          <div class="text-[11px] text-[#747775] font-semibold mb-1">
            Catatan PR
          </div>
          <div class="text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-pre-wrap">
            {selectedPR.notes}
          </div>
        </div>
      {/if}

      {#if selectedPR.rejection_reason}
        <div
          class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300"
        >
          <span class="font-semibold">Alasan Penolakan:</span>
          {selectedPR.rejection_reason}
        </div>
      {/if}

      {#if selectedPR.cancel_reason}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 text-amber-900 dark:text-amber-200"
        >
          <span class="font-semibold">Alasan Pembatalan:</span>
          {selectedPR.cancel_reason}
        </div>
      {/if}

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div
        tabindex="0"
        role="region"
        aria-label="Daftar Item Detail PR"
        class="overflow-auto max-h-80 rounded-xl border border-[#e1e5ea] dark:border-[#353738] bg-white dark:bg-[#1e1f20]"
      >
        <table class="w-full text-xs text-left border-collapse">
          <thead
            class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]"
          >
            <tr>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Item
              </th>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Satuan Order
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Diminta
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Sudah Jadi PO
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Sisa
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Est. Harga &amp; Disc
              </th>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Supplier Preferensi
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Subtotal
              </th>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Status Item
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each selectedPR.items || [] as it (it.id)}
              {@const conv = Number(it.conversion_factor || 1)}
              {@const reqQty = Number(it.requested_qty || 0)}
              {@const ordQty = Number(it.ordered_qty || 0)}
              {@const remQty = Number(it.remaining_qty || 0)}
              {@const priceNum = Number(it.estimated_unit_price || 0)}
              {@const disc1 = Number(it.discount_1_percent || 0)}
              {@const disc2 = Number(it.discount_2_percent || 0)}
              {@const lineSubtotal = reqQty * priceNum}
              {@const catItem = itemMap.get(it.item_id)}
              {@const prefSupplier = it.preferred_supplier_id
                ? supplierMap.get(it.preferred_supplier_id)
                : undefined}
              {@const baseUnit = getBaseUnitName(it.item_id)}
              <tr>
                <td class="px-3 py-2 font-medium min-w-[180px]">
                  <div class="flex items-center gap-1.5 flex-wrap">
                    {#if catItem?.code}
                      <span
                        class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]"
                      >
                        {catItem.code}
                      </span>
                    {/if}
                    <span>{catItem?.name || it.item_id}</span>
                    {#if catItem?.item_type}
                      <span
                        class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                      >
                        {catItem.item_type}
                      </span>
                    {/if}
                  </div>
                  {#if it.specifications}
                    <div class="text-[11px] text-[#747775]">
                      Spek: {it.specifications}
                    </div>
                  {/if}
                  {#if it.notes}
                    <div class="text-[11px] text-[#747775]">
                      Catatan: {it.notes}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <div class="font-medium">{it.unit_name}</div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      1 {it.unit_name} = {conv.toLocaleString("id-ID")}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {reqQty.toLocaleString("id-ID")}
                    <span class="font-sans text-[#747775]">{it.unit_name}</span>
                  </div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      = {(reqQty * conv).toLocaleString("id-ID")}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {ordQty.toLocaleString("id-ID")}
                    <span class="font-sans text-[#747775]">{it.unit_name}</span>
                  </div>
                  {#if conv > 1 && ordQty > 0}
                    <div class="text-[11px] text-[#747775]">
                      = {(ordQty * conv).toLocaleString("id-ID")}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div class="font-bold text-[#0b57d0] dark:text-[#a8c7fa]">
                    {remQty.toLocaleString("id-ID")}
                    <span class="font-sans font-semibold">{it.unit_name}</span>
                  </div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      = {(remQty * conv).toLocaleString("id-ID")}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right whitespace-nowrap">
                  <div class="font-mono">{formatIDR(priceNum)}</div>
                  {#if disc1 > 0 || disc2 > 0}
                    <div
                      class="text-[11px] text-amber-700 dark:text-amber-300 font-mono"
                    >
                      Disc {disc1}%{disc2 > 0 ? ` + ${disc2}%` : ""}
                    </div>
                  {/if}
                </td>
                <td
                  class="px-3 py-2 max-w-[160px] truncate"
                  title={prefSupplier
                    ? `${prefSupplier.code} — ${prefSupplier.name}`
                    : it.preferred_supplier_id || ""}
                >
                  {#if prefSupplier}
                    <span class="font-mono text-[11px] text-[#747775]">
                      {prefSupplier.code}
                    </span>
                    <span class="ml-1">{prefSupplier.name}</span>
                  {:else if it.preferred_supplier_id}
                    <span class="font-mono text-[11px]">
                      {it.preferred_supplier_id}
                    </span>
                  {:else}
                    <span class="text-[#747775]">-</span>
                  {/if}
                </td>
                <td
                  class="px-3 py-2 text-right font-mono font-semibold whitespace-nowrap"
                >
                  {formatIDR(lineSubtotal)}
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <span
                    class="badge badge-xs {it.item_status === 'REJECTED'
                      ? 'badge-error'
                      : it.item_status === 'APPROVED'
                        ? 'badge-info'
                        : it.item_status === 'CONVERTED' ||
                            it.item_status === 'CLOSED'
                          ? 'badge-success'
                          : 'badge-ghost'}"
                  >
                    {it.item_status}
                  </span>
                  {#if it.rejection_reason}
                    <div class="text-[10px] text-rose-600 mt-0.5">
                      {it.rejection_reason}
                    </div>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
          <tfoot
            class="bg-[#f8fafd] dark:bg-[#28292a] border-t border-[#e1e5ea] dark:border-[#353738]"
          >
            <tr>
              <td
                colspan="7"
                class="px-3 py-2.5 text-right font-semibold text-[#444746] dark:text-[#c4c7c5]"
              >
                Total Estimasi Usulan PR
              </td>
              <td
                class="px-3 py-2.5 text-right font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap"
              >
                {formatIDR(selectedPREstimatedTotal)}
              </td>
              <td></td>
            </tr>
          </tfoot>
        </table>
      </div>

      <!-- Informasi Audit -->
      <div
        class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-1 text-[11px]"
      >
        <div class="flex justify-between">
          <span>Dibuat Oleh</span><span class="font-medium">
            {selectedPR.created_by} ({new Date(
              selectedPR.created_at,
            ).toLocaleString("id-ID")})
          </span>
        </div>
        {#if selectedPR.submitted_by}
          <div class="flex justify-between">
            <span>Diajukan Oleh</span><span class="font-medium">
              {selectedPR.submitted_by} ({selectedPR.submitted_at
                ? new Date(selectedPR.submitted_at).toLocaleString("id-ID")
                : "-"})
            </span>
          </div>
        {/if}
        {#if selectedPR.approved_by}
          <div class="flex justify-between">
            <span>Disetujui Oleh</span><span class="font-medium">
              {selectedPR.approved_by} ({selectedPR.approved_at
                ? new Date(selectedPR.approved_at).toLocaleString("id-ID")
                : "-"})
            </span>
          </div>
        {/if}
        {#if selectedPR.rejected_by}
          <div class="flex justify-between text-rose-700 dark:text-rose-300">
            <span>Ditolak Oleh</span><span class="font-medium">
              {selectedPR.rejected_by} ({selectedPR.rejected_at
                ? new Date(selectedPR.rejected_at).toLocaleString("id-ID")
                : "-"})
            </span>
          </div>
        {/if}
        {#if selectedPR.cancelled_by}
          <div class="flex justify-between text-amber-700 dark:text-amber-300">
            <span>Dibatalkan Oleh</span><span class="font-medium">
              {selectedPR.cancelled_by} ({selectedPR.cancelled_at
                ? new Date(selectedPR.cancelled_at).toLocaleString("id-ID")
                : "-"})
            </span>
          </div>
        {/if}
        <div class="flex justify-between">
          <span>Terakhir Diubah</span><span class="font-medium">
            {selectedPR.updated_by || selectedPR.created_by} ({new Date(
              selectedPR.updated_at,
            ).toLocaleString("id-ID")})
          </span>
        </div>
      </div>

      {#if actionMode}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 flex flex-col gap-2"
        >
          <label for="pr-reason" class="font-semibold">
            {actionMode === "reject"
              ? "Alasan Penolakan PR (Wajib)"
              : "Alasan Pembatalan PR"}
          </label>
          <input
            id="pr-reason"
            type="text"
            bind:value={actionReason}
            class="h-9 px-3 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea]"
          />
          <div class="flex justify-end gap-2">
            <M3Button
              variant="text"
              size="sm"
              disabled={isProcessing}
              onclick={() => (actionMode = null)}
            >
              Batal
            </M3Button>
            <M3Button
              size="sm"
              disabled={isProcessing}
              onclick={() => runWorkflowAction(actionMode!)}
            >
              {isProcessing ? "Memproses..." : "Konfirmasi"}
            </M3Button>
          </div>
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedPR}
      {#if selectedPR.status === "DRAFT" && auth.hasPermission("procurement:requisition:submit")}
        <M3Button
          size="sm"
          disabled={isProcessing}
          onclick={() => runWorkflowAction("submit")}
        >
          <Send class="w-4 h-4" /><span>Ajukan (Submit)</span>
        </M3Button>
      {/if}
      {#if selectedPR.status === "SUBMITTED" && auth.hasPermission("procurement:requisition:approve")}
        <M3Button
          variant="outlined"
          size="sm"
          disabled={isProcessing}
          onclick={() => (actionMode = "reject")}
        >
          <XCircle class="w-4 h-4 text-rose-600" /><span>Tolak</span>
        </M3Button>
        <M3Button
          size="sm"
          disabled={isProcessing}
          onclick={() => runWorkflowAction("approve")}
        >
          <CheckCircle2 class="w-4 h-4" /><span>Setujui</span>
        </M3Button>
      {/if}
      {#if (selectedPR.status === "DRAFT" || selectedPR.status === "APPROVED") && auth.hasPermission("procurement:requisition:cancel")}
        <M3Button
          variant="outlined"
          size="sm"
          disabled={isProcessing}
          onclick={() => (actionMode = "cancel")}
        >
          Batalkan PR
        </M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>

<!-- Modal Saran Stok Menipis -->
<M3Modal
  isOpen={suggestModalOpen}
  title="Saran Pengadaan dari Stok Menipis"
  size="3xl"
  icon={Sparkles}
  onClose={() => (suggestModalOpen = false)}
>
  {#if loadingSuggestions}
    <p class="text-xs text-[#747775] py-6 text-center">
      Membaca saldo stok menipis dari inventory...
    </p>
  {:else if suggestions.length === 0}
    <p class="text-xs text-[#747775] py-6 text-center">
      Semua item berada di atas batas min_stock.
    </p>
  {:else}
    <div
      class="overflow-auto max-h-80 rounded-xl border border-[#e1e5ea] dark:border-[#353738]"
    >
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea]">
          <tr>
            <th class="px-3 py-2">Gudang</th>
            <th class="px-3 py-2">Item</th>
            <th class="px-3 py-2 text-right">Tersedia</th>
            <th class="px-3 py-2 text-right">Min Stock</th>
            <th class="px-3 py-2 text-right">Saran Order</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60">
          {#each suggestions as s (s.storage_id + s.item_id)}
            <tr>
              <td class="px-3 py-2">
                {storageMap.get(s.storage_id) || s.storage_id}
              </td>
              <td class="px-3 py-2">
                {itemMap.get(s.item_id)?.name || s.item_id}
              </td>
              <td class="px-3 py-2 text-right font-mono">
                {Number(s.available_quantity)}
              </td>
              <td class="px-3 py-2 text-right font-mono">
                {Number(s.min_stock)}
              </td>
              <td
                class="px-3 py-2 text-right font-mono font-bold text-[#0b57d0]"
              >
                {Number(s.suggested_qty)}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (suggestModalOpen = false)}>
      Tutup
    </M3Button>
    {#if suggestions.length > 0 && auth.hasPermission("procurement:requisition:create")}
      <M3Button onclick={importSuggestionsToDraft}>
        Buat Draf PR dari Saran Ini
      </M3Button>
    {/if}
  {/snippet}
</M3Modal>

<QuickPicksItemModal
  isOpen={quickPicksOpen}
  catalogItems={filteredPurchasableItems}
  existingItemIds={formItems.map((r) => r.item_id).filter(Boolean)}
  onConfirm={handleQuickPicksConfirm}
  onClose={() => (quickPicksOpen = false)}
/>
