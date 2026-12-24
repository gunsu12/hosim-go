<script lang="ts">
  import { untrack } from "svelte";
  import {
    ShoppingCart,
    Plus,
    Trash2,
    Search,
    X,
    Check,
    Pencil,
    AlertTriangle,
    Loader2,
    FileText,
    Truck,
    Wallet,
    SlidersHorizontal,
    ChevronDown,
    CalendarClock,
  } from "@lucide/svelte";
  import {
    getPurchaseOrderById,
    createPurchaseOrder,
    updatePurchaseOrder,
    getSupplierById,
    getRequisitionById,
    getOpenPOQty,
  } from "$lib/api/procurement";
  import { getStockIntelligence } from "$lib/api/inventory";
  import { getItemById, getItemProductLines, getItems } from "$lib/api/catalog";
  import { getDepartments } from "$lib/api/organization";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import M3DatePicker from "$lib/components/m3/M3DatePicker.svelte";
  import PRLookupModal from "./PRLookupModal.svelte";
  import SupplierLookupModal from "./SupplierLookupModal.svelte";
  import StorageLookupModal from "./StorageLookupModal.svelte";
  import QuickPicksItemModal from "./QuickPicksItemModal.svelte";
  import POPaymentTermsModal from "./POPaymentTermsModal.svelte";
  import {
    type POFormLineItem,
    type POAdditionalCostDraft,
    type POPaymentTermDraft,
    createEmptyPOLine,
    createPaymentTermUID,
    formatIDR,
    calcPOLine,
    calcPOSummary,
    getBaseUnitName,
    PURCHASE_TYPE_LABEL,
    DELIVERY_TERM_LABEL,
    BUDGET_CATEGORY_LABEL,
  } from "./poHelpers";
  import { localTodayISO } from "./utils";
  import type {
    DeliveryTerm,
    OrderCategory,
    PurchaseType,
    SupplierRecord,
    PRRecord,
  } from "$lib/types/procurement";
  import type {
    ItemStockIntelligence,
    StorageRecord,
  } from "$lib/types/inventory";
  import type {
    ItemProductLineRecord,
    ItemSummaryRecord,
    ItemUnitRecord,
  } from "$lib/types/master/item";
  import type { DepartementRecord } from "$lib/types/master/departement";

  interface Props {
    isOpen: boolean;
    editingPOId: string | null;
    suppliers: SupplierRecord[];
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onSaved: (message: string) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    editingPOId = null,
    suppliers = [],
    storages = [],
    catalogItems = [],
    onSaved,
    onClose,
  }: Props = $props();

  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});
  let isLoadingForm = $state(false);
  let isSaving = $state(false);
  let isImportingPR = $state(false);
  let errorMsg = $state("");

  let editingPONumber = $state("");
  let formSupplierId = $state("");
  let formCategory = $state<OrderCategory>("REGULAR");
  let formStorageId = $state("");
  let formOrderDate = $state(localTodayISO());
  let formExpiredDate = $state("");
  let formExpDate = $state("");
  let formIsCito = $state(false);
  let formPurchaseType = $state<PurchaseType>("ROUTINE");
  let formProductLineId = $state("");
  let formCostCenterId = $state("");
  let formDeliveryTerm = $state<DeliveryTerm>("BUYER_WAREHOUSE");
  let formRefNumber = $state("");
  let formSecondaryRefNumber = $state("");
  let formTermDays = $state(30);
  let formPaymentTermsNote = $state("");
  let formUseInstallment = $state(false);
  let formTaxCapitalized = $state(false);
  let formPharmacistName = $state("");
  let formPharmacistSIPA = $state("");
  let formNotes = $state("");

  let selectedPRRefs = $state<Array<{ id: string; pr_number: string }>>([]);
  let selectedSupplier = $state<SupplierRecord | null>(null);
  let selectedStorage = $state<StorageRecord | null>(null);
  let formItems = $state<POFormLineItem[]>([]);
  let formAdditionalCosts = $state<POAdditionalCostDraft[]>([]);
  let formPaymentTerms = $state<POPaymentTermDraft[]>([]);

  let itemsByProductLine = $state<Record<string, ItemSummaryRecord[]>>({});
  let loadingProductLineItems = $state(false);

  // Conditional Add / Edit Item Line Panel inside PO Form Modal
  let lineEditorOpen = $state(false);
  let editingLineIdx = $state<number | null>(null);
  let lineDraft = $state<POFormLineItem>(createEmptyPOLine());
  let lineEditorError = $state("");

  let productLines = $state<ItemProductLineRecord[]>([]);
  let departments = $state<DepartementRecord[]>([]);
  let productLinesLoaded = false;
  let departmentsLoaded = false;
  let wasOpen = false;
  let lastEditingId: string | null = null;
  let stockIntelByItem = $state<Record<string, ItemStockIntelligence>>({});
  let openPOQtyByItem = $state<Record<string, string | number>>({});

  let prLookupOpen = $state(false);
  let supplierLookupOpen = $state(false);
  let storageLookupOpen = $state(false);
  let quickPicksOpen = $state(false);
  let paymentTermsModalOpen = $state(false);
  let showExtraSection = $state(false);

  const hasExtraInfo = $derived(
    Boolean(
      formCostCenterId || formRefNumber.trim() || formSecondaryRefNumber.trim(),
    ),
  );

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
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
      (i) =>
        (i.product_line?.id || i.product_line_id || "") === formProductLineId,
    );
  });
  const needsPharmacist = $derived(
    formCategory === "NARCOTIC" ||
      formCategory === "PSYCHOTROPIC" ||
      formCategory === "PRECURSOR",
  );
  const prLinkedItemCount = $derived(
    formItems.filter((r) => Boolean(r.pr_item_id)).length,
  );
  const formPRNumbers = $derived.by(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const ref of selectedPRRefs) {
      const n = ref.pr_number.trim();
      if (n && !seen.has(n)) {
        seen.add(n);
        list.push(n);
      }
    }
    for (const row of formItems) {
      const n = row.pr_number?.trim();
      if (n && !seen.has(n)) {
        seen.add(n);
        list.push(n);
      }
    }
    return list;
  });
  const estimatedSummary = $derived(
    calcPOSummary(formItems, formAdditionalCosts),
  );

  async function ensureMasterLookups() {
    if (!productLinesLoaded) {
      productLinesLoaded = true;
      try {
        const res = await getItemProductLines({ is_active: true, limit: 100 });
        productLines = res.data || [];
      } catch {
        productLinesLoaded = false;
        productLines = [];
      }
    }
    if (!departmentsLoaded) {
      departmentsLoaded = true;
      try {
        const res = await getDepartments({ limit: 100 });
        departments = res.data || [];
      } catch {
        departmentsLoaded = false;
        departments = [];
      }
    }
  }

  async function refreshLineIntelligence(itemIds?: string[]) {
    const defaultIds = [
      ...formItems.map((r) => r.item_id),
      ...(lineEditorOpen && lineDraft.item_id ? [lineDraft.item_id] : []),
    ];
    const ids = Array.from(new Set((itemIds || defaultIds).filter(Boolean)));
    if (ids.length === 0) return;
    try {
      const [intel, openMap] = await Promise.all([
        getStockIntelligence({
          storage_id: formStorageId || undefined,
          item_ids: ids,
        }),
        getOpenPOQty({ storage_id: formStorageId || undefined, item_ids: ids }),
      ]);
      stockIntelByItem = { ...stockIntelByItem, ...intel };
      openPOQtyByItem = { ...openPOQtyByItem, ...openMap };
    } catch {
      // Abaikan kegagalan intel non-kritis agar input PO tidak terblokir
    }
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

  function closeLineEditor() {
    lineEditorOpen = false;
    editingLineIdx = null;
    lineDraft = createEmptyPOLine();
    lineEditorError = "";
  }

  function handleCloseModal() {
    closeLineEditor();
    onClose();
  }

  function openAddLine() {
    lineEditorError = "";
    editingLineIdx = null;
    lineDraft = createEmptyPOLine();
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
      await Promise.all([
        ensureItemUnits(row.item_id),
        refreshLineIntelligence([row.item_id]),
      ]);
    }
  }

  async function onDraftItemChange() {
    const units = await ensureItemUnits(lineDraft.item_id);
    const defaultUnit =
      units.find((u) => u.is_purchase_unit) ||
      units.find((u) => u.is_base_unit) ||
      units[0];
    lineDraft.unit_id = defaultUnit?.id || "";
    if (lineDraft.item_id) {
      await refreshLineIntelligence([lineDraft.item_id]);
    }
  }

  function saveLineEditor() {
    lineEditorError = "";
    if (!lineDraft.item_id) {
      lineEditorError = "Item katalog wajib dipilih.";
      return;
    }
    const qty = Number(lineDraft.ordered_qty);
    if (!Number.isFinite(qty) || qty <= 0) {
      lineEditorError = "Qty order harus lebih dari 0.";
      return;
    }
    if (!lineDraft.is_bonus) {
      const price = Number(lineDraft.unit_price);
      if (!Number.isFinite(price) || price < 0) {
        lineEditorError = "HNA / Harga beli satuan tidak boleh negatif.";
        return;
      }
      const d1 = Number(lineDraft.discount_percent || 0);
      const d2 = Number(lineDraft.discount_2_percent || 0);
      const tax = Number(lineDraft.tax_percent || 0);
      if (
        !Number.isFinite(d1) ||
        d1 < 0 ||
        d1 > 100 ||
        !Number.isFinite(d2) ||
        d2 < 0 ||
        d2 > 100 ||
        !Number.isFinite(tax) ||
        tax < 0 ||
        tax > 100
      ) {
        lineEditorError =
          "Diskon dan PPN harus berada di antara 0% sampai 100%.";
        return;
      }
    }
    const saved: POFormLineItem = {
      ...lineDraft,
      unit_hna: lineDraft.is_bonus ? "0" : lineDraft.unit_price || "0",
    };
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

  function resetForm() {
    errorMsg = "";
    isLoadingForm = false;
    editingPONumber = "";
    selectedPRRefs = [];
    formSupplierId = "";
    selectedSupplier = null;
    formCategory = "REGULAR";
    formStorageId = "";
    selectedStorage = null;
    formOrderDate = localTodayISO();
    formExpiredDate = "";
    formExpDate = "";
    formIsCito = false;
    formPurchaseType = "ROUTINE";
    formProductLineId = "";
    formCostCenterId = "";
    formDeliveryTerm = "BUYER_WAREHOUSE";
    formRefNumber = "";
    formSecondaryRefNumber = "";
    formTermDays = 30;
    formPaymentTermsNote = "";
    formUseInstallment = false;
    formTaxCapitalized = false;
    formPharmacistName = "";
    formPharmacistSIPA = "";
    formNotes = "";
    formItems = [];
    formAdditionalCosts = [];
    formPaymentTerms = [];
    stockIntelByItem = {};
    openPOQtyByItem = {};
    closeLineEditor();
    prLookupOpen = false;
    supplierLookupOpen = false;
    storageLookupOpen = false;
    quickPicksOpen = false;
    paymentTermsModalOpen = false;
    showExtraSection = false;
  }

  $effect(() => {
    const open = isOpen;
    const targetId = editingPOId;
    if (!open) {
      wasOpen = false;
      lastEditingId = null;
      return;
    }
    if (wasOpen && targetId === lastEditingId) {
      return;
    }
    wasOpen = true;
    lastEditingId = targetId;

    let cancelled = false;

    untrack(() => {
      void ensureMasterLookups();

      if (!targetId) {
        resetForm();
        return;
      }

      errorMsg = "";
      isLoadingForm = true;
      prLookupOpen = false;
      supplierLookupOpen = false;
      storageLookupOpen = false;
      paymentTermsModalOpen = false;

      (async () => {
        try {
          const full = await getPurchaseOrderById(targetId);
          if (cancelled) return;

          editingPONumber = full.po_number;
          selectedPRRefs = [];
          formSupplierId = full.supplier_id;
          selectedSupplier = supplierMap.get(full.supplier_id) ?? null;
          if (!selectedSupplier && full.supplier_id) {
            try {
              const sup = await getSupplierById(full.supplier_id);
              if (!cancelled) selectedSupplier = sup;
            } catch {
              if (!cancelled) selectedSupplier = null;
            }
          }
          if (cancelled) return;

          formCategory = full.order_category;
          formStorageId = full.target_storage_id || "";
          selectedStorage = full.target_storage_id
            ? (storageMap.get(full.target_storage_id) ?? null)
            : null;
          formOrderDate = full.order_date;
          formExpiredDate = full.expired_date || "";
          formExpDate = full.expected_delivery_date || "";
          formIsCito = Boolean(full.is_cito);
          formPurchaseType = full.purchase_type || "ROUTINE";
          formProductLineId = full.product_line_id || "";
          formCostCenterId = full.cost_center_id || "";
          formDeliveryTerm = full.delivery_term || "BUYER_WAREHOUSE";
          formRefNumber = full.reference_number || "";
          formSecondaryRefNumber = full.secondary_reference_number || "";
          showExtraSection = Boolean(
            formCostCenterId ||
              formRefNumber.trim() ||
              formSecondaryRefNumber.trim(),
          );
          formTermDays = full.payment_term_days;
          formPaymentTermsNote = full.payment_terms_note || "";
          formUseInstallment = Boolean(full.use_installment_terms);
          formPaymentTerms = (full.payment_terms || []).map((pt) => ({
            uid: createPaymentTermUID(),
            term_name: pt.term_name,
            percentage: String(Number(pt.percentage)),
            due_trigger: pt.due_trigger,
            due_days: String(pt.due_days ?? 0),
            due_date: pt.due_date || "",
            notes: pt.notes || "",
          }));
          formTaxCapitalized = full.is_tax_capitalized;
          formPharmacistName = full.pharmacist_name || "";
          formPharmacistSIPA = full.pharmacist_sipa || "";
          formNotes = full.notes || "";
          formAdditionalCosts = (full.additional_costs || []).map((ac) => ({
            cost_type: ac.cost_type,
            description: ac.description,
            amount: String(Number(ac.amount)),
            coa_code: ac.coa_code || "",
          }));
          formItems = (full.items || []).map((it) => ({
            pr_item_id: it.pr_item_id,
            pr_number: it.pr_number,
            item_id: it.item_id,
            unit_id: it.unit_id,
            ordered_qty: String(Number(it.ordered_qty)),
            is_bonus: Boolean(it.is_bonus),
            supplier_item_code: it.supplier_item_code || "",
            budget_category: it.budget_category || "ROUTINE",
            unit_hna: String(Number(it.unit_hna)),
            unit_price: String(Number(it.unit_price)),
            discount_percent: String(Number(it.discount_percent)),
            discount_2_percent: String(Number(it.discount_2_percent || 0)),
            tax_percent: String(Number(it.tax_percent)),
            specifications: it.specifications || "",
          }));
          await Promise.all([
            ensureUnitsForItems(formItems.map((row) => row.item_id)),
            formProductLineId
              ? ensureItemsForProductLine(formProductLineId)
              : Promise.resolve(),
          ]);
          if (cancelled) return;
          closeLineEditor();
          await refreshLineIntelligence();
        } catch (err) {
          if (!cancelled) {
            errorMsg =
              err instanceof Error ? err.message : "Gagal memuat draf PO";
          }
        } finally {
          if (!cancelled) {
            isLoadingForm = false;
          }
        }
      })();
    });

    return () => {
      cancelled = true;
    };
  });

  async function handleSelectPR(pr: PRRecord) {
    prLookupOpen = false;
    isImportingPR = true;
    errorMsg = "";
    try {
      const fullPR = await getRequisitionById(pr.id);
      const remaining = (fullPR.items || []).filter(
        (it) => Number(it.remaining_qty) > 0,
      );
      if (remaining.length === 0) {
        errorMsg = `PR ${fullPR.pr_number} sudah tidak memiliki sisa qty untuk dibuatkan PO.`;
        return;
      }

      if (!formStorageId && fullPR.target_storage_id) {
        formStorageId = fullPR.target_storage_id;
        selectedStorage = storageMap.get(fullPR.target_storage_id) ?? null;
      }

      if (!formProductLineId && fullPR.product_line_id) {
        formProductLineId = fullPR.product_line_id;
        await ensureItemsForProductLine(formProductLineId);
      }

      if (!selectedPRRefs.some((r) => r.id === fullPR.id)) {
        selectedPRRefs = [
          ...selectedPRRefs,
          { id: fullPR.id, pr_number: fullPR.pr_number },
        ];
      }

      const existingPRItemIds = new Set(
        formItems
          .map((r) => r.pr_item_id)
          .filter((id): id is string => Boolean(id)),
      );

      const newItemsToImport = remaining.filter(
        (it) => !existingPRItemIds.has(it.id),
      );
      await ensureUnitsForItems(newItemsToImport.map((it) => it.item_id));
      const newRows: POFormLineItem[] = newItemsToImport.map((it) => ({
        pr_item_id: it.id,
        pr_number: fullPR.pr_number,
        item_id: it.item_id,
        unit_id: it.unit_id,
        ordered_qty: String(Number(it.remaining_qty)),
        is_bonus: false,
        budget_category: "ROUTINE",
        unit_hna: String(Number(it.estimated_unit_price)),
        unit_price: String(Number(it.estimated_unit_price)),
        discount_percent: String(Number(it.discount_1_percent || 0)),
        discount_2_percent: String(Number(it.discount_2_percent || 0)),
        tax_percent: "11",
        specifications: it.specifications || "",
      }));

      if (newRows.length > 0) {
        formItems = [...formItems, ...newRows];
        await refreshLineIntelligence(newRows.map((r) => r.item_id));
      }
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : "Gagal mengimpor baris PR";
    } finally {
      isImportingPR = false;
    }
  }

  function clearPRReferences() {
    selectedPRRefs = [];
    closeLineEditor();
    formItems = formItems.filter((r) => !r.pr_item_id);
  }

  function handleSelectSupplier(s: SupplierRecord) {
    formSupplierId = s.id;
    selectedSupplier = s;
    formTermDays = s.payment_term_days;
    supplierLookupOpen = false;
    if (errorMsg === "Pemasok / PBF wajib dipilih terlebih dahulu.") {
      errorMsg = "";
    }
  }

  function handleSelectStorage(st: StorageRecord) {
    formStorageId = st.id;
    selectedStorage = st;
    storageLookupOpen = false;
    refreshLineIntelligence();
  }

  function clearStorageSelection() {
    formStorageId = "";
    selectedStorage = null;
    refreshLineIntelligence();
  }

  async function handleQuickPicksConfirm(picked: ItemSummaryRecord[]) {
    if (picked.length === 0) return;
    await ensureUnitsForItems(picked.map((item) => item.id));
    const added: POFormLineItem[] = picked.map((item) => {
      const units = unitsByItem[item.id] || [];
      const defaultUnit =
        units.find((u) => u.is_purchase_unit) ||
        units.find((u) => u.is_base_unit) ||
        units[0];
      const row = createEmptyPOLine();
      row.item_id = item.id;
      row.unit_id = defaultUnit?.id || "";
      return row;
    });
    if (added.length > 0) {
      formItems = [...formItems, ...added];
      await refreshLineIntelligence(added.map((r) => r.item_id));
    }
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    if (!formSupplierId) {
      errorMsg = "Pemasok / PBF wajib dipilih terlebih dahulu.";
      return;
    }
    if (lineEditorOpen) {
      errorMsg =
        "Selesaikan atau batalkan panel tambah/edit item terlebih dahulu sebelum menyimpan draf PO.";
      return;
    }
    if (formItems.length === 0) {
      errorMsg = "Minimal harus ada 1 item dalam daftar pesanan PO.";
      return;
    }
    if (formUseInstallment && formPaymentTerms.length > 0) {
      if (formPaymentTerms.length < 2) {
        errorMsg = "Jadwal termin pembayaran minimal harus terdiri dari 2 tahap.";
        return;
      }
      const pctSum =
        Math.round(
          formPaymentTerms.reduce((s, t) => s + (Number(t.percentage) || 0), 0) * 100,
        ) / 100;
      if (Math.abs(pctSum - 100) >= 0.001) {
        errorMsg = `Total persentase jadwal termin harus tepat 100% (saat ini ${pctSum.toFixed(2)}%).`;
        return;
      }
      for (let i = 0; i < formPaymentTerms.length; i++) {
        const pt = formPaymentTerms[i];
        if (!pt.term_name.trim()) {
          errorMsg = `Nama termin #${i + 1} wajib diisi.`;
          return;
        }
        if ((Number(pt.percentage) || 0) <= 0) {
          errorMsg = `Persentase termin #${i + 1} harus lebih besar dari 0%.`;
          return;
        }
        if (pt.due_trigger === "FIXED_DATE" && !pt.due_date) {
          errorMsg = `Tanggal jatuh tempo wajib diisi untuk termin #${i + 1} bertipe Tanggal Tertentu.`;
          return;
        }
      }
    }
    isSaving = true;
    errorMsg = "";
    try {
      const payload = {
        supplier_id: formSupplierId,
        order_category: formCategory,
        target_storage_id: formStorageId || undefined,
        order_date: formOrderDate,
        expired_date: formExpiredDate || undefined,
        expected_delivery_date: formExpDate || undefined,
        is_cito: formIsCito,
        purchase_type: formPurchaseType,
        product_line_id: formProductLineId || undefined,
        cost_center_id: formCostCenterId || undefined,
        delivery_term: formDeliveryTerm,
        reference_number: formRefNumber.trim() || undefined,
        secondary_reference_number: formSecondaryRefNumber.trim() || undefined,
        payment_term_days: Number(formTermDays),
        payment_terms_note: formPaymentTermsNote.trim() || undefined,
        use_installment_terms: formUseInstallment,
        payment_terms: formUseInstallment
          ? formPaymentTerms.map((pt) => ({
              term_name: pt.term_name.trim(),
              percentage: pt.percentage || "0",
              due_trigger: pt.due_trigger,
              due_days:
                pt.due_trigger === "FIXED_DATE" ? 0 : Math.max(0, Number(pt.due_days || 0)),
              due_date:
                pt.due_trigger === "FIXED_DATE" && pt.due_date ? pt.due_date : undefined,
              notes: pt.notes.trim() || undefined,
            }))
          : undefined,
        is_tax_capitalized: formTaxCapitalized,
        pharmacist_name: formPharmacistName.trim() || undefined,
        pharmacist_sipa: formPharmacistSIPA.trim() || undefined,
        notes: formNotes.trim() || undefined,
        items: formItems.map((it) => ({
          pr_item_id: it.pr_item_id || undefined,
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          ordered_qty: it.ordered_qty,
          is_bonus: it.is_bonus,
          supplier_item_code: it.supplier_item_code?.trim() || undefined,
          budget_category: it.budget_category || "ROUTINE",
          unit_hna: it.is_bonus ? "0" : it.unit_price || "0",
          unit_price: it.is_bonus ? "0" : it.unit_price || "0",
          discount_percent: it.is_bonus ? "0" : it.discount_percent || "0",
          discount_2_percent: it.is_bonus ? "0" : it.discount_2_percent || "0",
          tax_percent: it.is_bonus ? "0" : it.tax_percent || "0",
          specifications: it.specifications?.trim() || undefined,
        })),
        additional_costs: formAdditionalCosts
          .filter((ac) => ac.cost_type.trim() && ac.description.trim())
          .map((ac) => ({
            cost_type: ac.cost_type.trim(),
            description: ac.description.trim(),
            amount: ac.amount || "0",
            coa_code: ac.coa_code?.trim() || undefined,
          })),
      };
      if (editingPOId) {
        await updatePurchaseOrder(editingPOId, payload);
        onSaved("Draf PO berhasil diperbarui.");
      } else {
        await createPurchaseOrder(payload);
        onSaved("Draf PO / Surat Pesanan baru berhasil dibuat.");
      }
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : "Gagal menyimpan PO";
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={editingPOId
    ? "Ubah Draf PO / Surat Pesanan"
    : "Buat Purchase Order / SP"}
  size="4xl"
  icon={ShoppingCart}
  closeOnEscape={!prLookupOpen &&
    !supplierLookupOpen &&
    !storageLookupOpen &&
    !quickPicksOpen}
  onsubmit={handleSave}
  onClose={handleCloseModal}
>
  <div class="flex flex-col gap-4 text-xs">
    {#if errorMsg}
      <div
        class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
      >
        <AlertTriangle class="w-4 h-4 shrink-0" />
        <span>{errorMsg}</span>
      </div>
    {/if}

    {#if isLoadingForm}
      <div class="py-12 flex items-center justify-center gap-2 text-[#747775]">
        <Loader2 class="w-4 h-4 animate-spin" />
        <span>Memuat draf Purchase Order...</span>
      </div>
    {:else}
      <!-- SECTION 1: IDENTITAS & PEMASOK -->
      <div
        class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] space-y-3.5"
      >
        <div
          class="flex items-center gap-2 pb-2 border-b border-[#e1e5ea] dark:border-[#353738]"
        >
          <FileText class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa]" />
          <span
            class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3] uppercase tracking-wider text-[11px]"
          >
            1. Identitas &amp; Pemasok
          </span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          <!-- Kode PO -->
          <div>
            <label
              for="po-code"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Kode PO
            </label>
            <div
              id="po-code"
              class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between gap-2"
            >
              <span
                class="font-mono font-semibold truncate {editingPONumber
                  ? 'text-[#0b57d0] dark:text-[#a8c7fa]'
                  : 'text-[#747775]'}"
              >
                {editingPONumber || "Otomatis saat disimpan"}
              </span>
              <span
                class="px-2 py-0.5 rounded-full text-[10px] font-bold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5] shrink-0"
              >
                {editingPOId ? "DRAF" : "DRAF BARU"}
              </span>
            </div>
          </div>

          <!-- Kode PR (Lookup Modal) -->
          <div>
            <label
              for="po-pr-lookup"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Kode PR (Referensi)
            </label>
            <div class="flex items-center gap-1.5">
              <button
                id="po-pr-lookup"
                type="button"
                onclick={() => (prLookupOpen = true)}
                disabled={isImportingPR}
                class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors disabled:opacity-60"
              >
                <span
                  class="truncate font-mono {formPRNumbers.length > 0 ||
                  prLinkedItemCount > 0
                    ? 'font-semibold text-[#0b57d0] dark:text-[#a8c7fa]'
                    : 'text-[#747775]'}"
                >
                  {#if isImportingPR}
                    Memuat item PR...
                  {:else if formPRNumbers.length > 0}
                    {formPRNumbers.join(", ")}
                  {:else if prLinkedItemCount > 0}
                    {prLinkedItemCount} baris dari PR
                  {:else}
                    Opsional — cari PR disetujui...
                  {/if}
                </span>
                <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
              </button>
              {#if formPRNumbers.length > 0 || prLinkedItemCount > 0}
                <button
                  type="button"
                  onclick={clearPRReferences}
                  title="Hapus referensi PR"
                  aria-label="Hapus referensi PR"
                  class="h-9 w-9 shrink-0 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
                >
                  <X class="w-3.5 h-3.5" />
                </button>
              {/if}
            </div>
          </div>

          <!-- Pemasok / PBF (Lookup Modal) -->
          <div>
            <label
              for="po-sup-lookup"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Pemasok / PBF <span class="text-rose-600">*</span>
            </label>
            <button
              id="po-sup-lookup"
              type="button"
              onclick={() => (supplierLookupOpen = true)}
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors"
            >
              <span
                class="truncate {selectedSupplier
                  ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]'
                  : 'text-[#747775]'}"
              >
                {#if selectedSupplier}
                  <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">
                    {selectedSupplier.code}
                  </span>
                  — {selectedSupplier.name}
                {:else if formSupplierId}
                  {formSupplierId}
                {:else}
                  Wajib pilih pemasok / PBF...
                {/if}
              </span>
              <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
            </button>
            {#if selectedSupplier}
              <p class="text-[11px] text-[#747775] mt-1 truncate">
                Tipe: {selectedSupplier.supplier_type}{selectedSupplier.pbf_license_number
                  ? ` • Izin: ${selectedSupplier.pbf_license_number}`
                  : ""}
              </p>
            {/if}
          </div>

          <!-- Kategori Surat Pesanan -->
          <div>
            <label
              for="po-cat"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Kategori Surat Pesanan <span class="text-rose-600">*</span>
            </label>
            <select
              id="po-cat"
              bind:value={formCategory}
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
            >
              <option value="REGULAR">REGULAR (Obat/BMHP)</option>
              <option value="NARCOTIC">NARCOTIC (SP Narkotika)</option>
              <option value="PSYCHOTROPIC">PSYCHOTROPIC (SP Psikotropika)</option>
              <option value="PRECURSOR">PRECURSOR (SP Prekursor)</option>
              <option value="OOT">OOT</option>
              <option value="ASSET">ASSET (Alkes/Modal)</option>
              <option value="NON_MEDICAL">NON_MEDICAL</option>
            </select>
          </div>

          <!-- Jenis Pembelian + CITO -->
          <div>
            <label
              for="po-purchase-type"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Jenis Pembelian
            </label>
            <div class="flex items-center gap-2">
              <select
                id="po-purchase-type"
                bind:value={formPurchaseType}
                class="flex-1 h-9 px-2.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                {#each Object.entries(PURCHASE_TYPE_LABEL) as [k, label]}
                  <option value={k}>{label}</option>
                {/each}
              </select>
              <label
                class="h-9 px-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 inline-flex items-center gap-1.5 cursor-pointer shrink-0"
              >
                <input type="checkbox" bind:checked={formIsCito} />
                <span class="font-bold text-rose-700 dark:text-rose-300">
                  CITO
                </span>
              </label>
            </div>
          </div>

          <!-- Product Line -->
          <div>
            <label
              for="po-product-line"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Product Line
            </label>
            <select
              id="po-product-line"
              bind:value={formProductLineId}
              onchange={onProductLineChange}
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
            >
              <option value="">-- Semua Lini Produk --</option>
              {#each productLines as pl (pl.id)}
                <option value={pl.id}>{pl.code} — {pl.name}</option>
              {/each}
            </select>
          </div>
        </div>

        {#if needsPharmacist}
          <div
            class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 grid grid-cols-1 sm:grid-cols-2 gap-3"
          >
            <div>
              <label for="po-apt" class="block font-semibold mb-1">
                Nama Apoteker Penanggung Jawab (Wajib saat Submit)
              </label>
              <input
                id="po-apt"
                type="text"
                bind:value={formPharmacistName}
                placeholder="apt. Nama Apoteker, S.Farm"
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-amber-300 dark:border-amber-700"
              />
            </div>
            <div>
              <label for="po-sipa" class="block font-semibold mb-1">
                Nomor SIPA Apoteker
              </label>
              <input
                id="po-sipa"
                type="text"
                bind:value={formPharmacistSIPA}
                placeholder="503/SIPA/2026/..."
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-amber-300 dark:border-amber-700"
              />
            </div>
          </div>
        {/if}
      </div>

      <!-- SECTION 2: JADWAL & PENGIRIMAN -->
      <div
        class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] space-y-3.5"
      >
        <div
          class="flex items-center gap-2 pb-2 border-b border-[#e1e5ea] dark:border-[#353738]"
        >
          <Truck class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa]" />
          <span
            class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3] uppercase tracking-wider text-[11px]"
          >
            2. Jadwal &amp; Pengiriman
          </span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <!-- Tanggal Order -->
          <div>
            <label
              for="po-date"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Tanggal Order <span class="text-rose-600">*</span>
            </label>
            <M3DatePicker
              id="po-date"
              bind:value={formOrderDate}
              required
              placeholder="Pilih tanggal order"
            />
          </div>

          <!-- Estimasi Tgl Kirim -->
          <div>
            <label
              for="po-exp-date"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Estimasi Tgl Kirim (Opsional)
            </label>
            <M3DatePicker
              id="po-exp-date"
              bind:value={formExpDate}
              placeholder="Pilih estimasi tgl kirim"
            />
          </div>

          <!-- Tgl Expired PO -->
          <div>
            <label
              for="po-expired-date"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Tgl Expired PO
            </label>
            <M3DatePicker
              id="po-expired-date"
              bind:value={formExpiredDate}
              placeholder="Pilih tgl expired PO"
            />
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <!-- Gudang / Lokasi (Lookup Modal) -->
          <div>
            <label
              for="po-store-lookup"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Gudang / Lokasi Tujuan
            </label>
            <div class="flex items-center gap-1.5">
              <button
                id="po-store-lookup"
                type="button"
                onclick={() => (storageLookupOpen = true)}
                class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors"
              >
                <span
                  class="truncate {selectedStorage
                    ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]'
                    : 'text-[#747775]'}"
                >
                  {#if selectedStorage}
                    {selectedStorage.name}
                  {:else if formStorageId}
                    {storageMap.get(formStorageId)?.name || formStorageId}
                  {:else}
                    Opsional (khusus aset)...
                  {/if}
                </span>
                <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
              </button>
              {#if formStorageId}
                <button
                  type="button"
                  onclick={clearStorageSelection}
                  title="Kosongkan gudang tujuan"
                  aria-label="Kosongkan gudang tujuan"
                  class="h-9 w-9 shrink-0 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
                >
                  <X class="w-3.5 h-3.5" />
                </button>
              {/if}
            </div>
            {#if selectedStorage}
              <p class="text-[11px] text-[#747775] mt-1 truncate">
                Tipe: {selectedStorage.storage_type}{selectedStorage.location
                  ? ` • ${selectedStorage.location}`
                  : ""}
              </p>
            {/if}
          </div>

          <!-- Tipe Franco / Penyerahan -->
          <div>
            <label
              for="po-delivery-term"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Tipe Franco / Penyerahan
            </label>
            <select
              id="po-delivery-term"
              bind:value={formDeliveryTerm}
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
            >
              {#each Object.entries(DELIVERY_TERM_LABEL) as [k, label]}
                <option value={k}>{label}</option>
              {/each}
            </select>
          </div>
        </div>
      </div>

      <!-- SECTION 3: PEMBAYARAN, PAJAK & BIAYA TAMBAHAN -->
      <div
        class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] space-y-3.5"
      >
        <div
          class="flex items-center gap-2 pb-2 border-b border-[#e1e5ea] dark:border-[#353738]"
        >
          <Wallet class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa]" />
          <span
            class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3] uppercase tracking-wider text-[11px]"
          >
            3. Pembayaran, Pajak &amp; Biaya Tambahan
          </span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
          <!-- Termin (Hari) -->
          <div class="sm:col-span-3">
            <label
              for="po-term"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Termin (Hari)
            </label>
            <input
              id="po-term"
              type="number"
              min="0"
              bind:value={formTermDays}
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
            />
            <p class="text-[11px] text-[#747775] mt-1">
              0 = Tunai / COD; otomatis dari PBF.
            </p>
          </div>

          <!-- Syarat Pembayaran -->
          <div class="sm:col-span-9">
            <label
              for="po-payment-note"
              class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
            >
              Syarat Pembayaran
            </label>
            <input
              id="po-payment-note"
              type="text"
              bind:value={formPaymentTermsNote}
              placeholder="Misal: Transfer Giro 30 hari setelah faktur diterima..."
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
            />
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div
            class="min-h-9 px-3 py-1.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] flex flex-wrap items-center justify-between gap-2"
          >
            <label class="inline-flex items-center gap-2 cursor-pointer">
              <input
                type="checkbox"
                bind:checked={formUseInstallment}
                onchange={() => {
                  if (formUseInstallment && formPaymentTerms.length === 0) {
                    formPaymentTerms = [
                      {
                        uid: createPaymentTermUID(),
                        term_name: "Termin 1 (DP)",
                        percentage: "50",
                        due_trigger: "ON_PO_ISSUE",
                        due_days: "0",
                        due_date: "",
                        notes: "",
                      },
                      {
                        uid: createPaymentTermUID(),
                        term_name: "Termin 2 (Pelunasan)",
                        percentage: "50",
                        due_trigger: "AFTER_INVOICE",
                        due_days: String(Math.max(0, Number(formTermDays || 30))),
                        due_date: "",
                        notes: "",
                      },
                    ];
                  }
                }}
              />
              <span class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
                Gunakan Termin Pembayaran
              </span>
            </label>
            {#if formUseInstallment}
              <div class="flex items-center gap-1.5">
                <span
                  class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0842a0]/50 dark:text-[#a8c7fa] whitespace-nowrap"
                >
                  {formPaymentTerms.length} tahap
                </span>
                <button
                  type="button"
                  onclick={() => (paymentTermsModalOpen = true)}
                  class="h-7 px-2.5 rounded-lg border border-[#e1e5ea] dark:border-[#353738] bg-[#f8fafd] dark:bg-[#28292a] hover:bg-[#e8f0fe] dark:hover:bg-[#0842a0]/40 text-[11px] font-semibold text-[#0b57d0] dark:text-[#a8c7fa] inline-flex items-center gap-1 cursor-pointer transition-colors whitespace-nowrap"
                >
                  <CalendarClock class="w-3.5 h-3.5" />
                  <span>Atur Termin</span>
                </button>
              </div>
            {/if}
          </div>
          <label
            class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] inline-flex items-center gap-2 cursor-pointer"
          >
            <input type="checkbox" bind:checked={formTaxCapitalized} />
            <span class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
              Kapitalisasi PPN ke HPP
            </span>
          </label>
        </div>

        <!-- Tambah Biaya Non-Item (Ongkir, Asuransi, Materai) -->
        <div
          class="pt-3 border-t border-[#e1e5ea] dark:border-[#353738] space-y-2"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              Biaya Tambahan Non-Item ({formAdditionalCosts.length})
            </span>
            <button
              type="button"
              class="h-7 px-2.5 rounded-lg border border-[#e1e5ea] dark:border-[#353738] bg-white dark:bg-[#1e1f20] hover:bg-[#e9eef6] dark:hover:bg-[#353738] text-[11px] font-semibold text-[#0b57d0] dark:text-[#a8c7fa] inline-flex items-center gap-1 cursor-pointer transition-colors"
              onclick={() =>
                (formAdditionalCosts = [
                  ...formAdditionalCosts,
                  {
                    cost_type: "ONGKIR",
                    description: "Ongkos Kirim",
                    amount: "0",
                    coa_code: "",
                  },
                ])}
            >
              <Plus class="w-3 h-3" />
              <span>Tambah Biaya</span>
            </button>
          </div>
          {#if formAdditionalCosts.length === 0}
            <p class="text-[11px] text-[#747775]">
              Belum ada biaya tambahan (Ongkos Kirim, Asuransi, Materai).
            </p>
          {:else}
            {#each formAdditionalCosts as ac, acIdx (acIdx)}
              <div class="grid grid-cols-1 sm:grid-cols-12 gap-2 items-center">
                <select
                  bind:value={ac.cost_type}
                  aria-label="Jenis biaya #{acIdx + 1}"
                  class="sm:col-span-3 h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
                >
                  <option value="ONGKIR">Ongkos Kirim</option>
                  <option value="ASURANSI">Asuransi</option>
                  <option value="MATERAI">Materai / Admin</option>
                  <option value="LAINNYA">Biaya Lainnya</option>
                </select>
                <input
                  type="text"
                  bind:value={ac.description}
                  placeholder="Deskripsi biaya"
                  aria-label="Deskripsi biaya #{acIdx + 1}"
                  class="sm:col-span-5 h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
                />
                <input
                  type="number"
                  min="0"
                  step="0.01"
                  bind:value={ac.amount}
                  placeholder="Nominal"
                  aria-label="Nominal biaya #{acIdx + 1}"
                  class="sm:col-span-3 h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right"
                />
                <button
                  type="button"
                  class="sm:col-span-1 h-8 px-2 rounded-lg text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/30 font-semibold text-[11px] text-center cursor-pointer"
                  onclick={() =>
                    (formAdditionalCosts = formAdditionalCosts.filter(
                      (_, i) => i !== acIdx,
                    ))}
                >
                  Hapus
                </button>
              </div>
            {/each}
          {/if}
        </div>
      </div>

      <!-- SECTION 4: KLASIFIKASI & REFERENSI TAMBAHAN (OPSIONAL, COLLAPSIBLE) -->
      <div
        class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] overflow-hidden"
      >
        <button
          type="button"
          onclick={() => (showExtraSection = !showExtraSection)}
          aria-expanded={showExtraSection}
          class="w-full px-4 py-3 flex items-center justify-between gap-2 hover:bg-[#f0f4f9] dark:hover:bg-[#353738]/60 transition-colors cursor-pointer text-left"
        >
          <div class="flex items-center gap-2 min-w-0">
            <SlidersHorizontal
              class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0"
            />
            <span
              class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3] uppercase tracking-wider text-[11px]"
            >
              4. Klasifikasi &amp; Referensi Tambahan (Opsional)
            </span>
            {#if !showExtraSection && hasExtraInfo}
              <span
                class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/25 dark:text-[#a8c7fa]"
              >
                Terisi
              </span>
            {/if}
          </div>
          <ChevronDown
            class="w-4 h-4 text-[#747775] shrink-0 transition-transform duration-150 {showExtraSection
              ? 'rotate-180'
              : ''}"
          />
        </button>

        {#if showExtraSection}
          <div
            class="px-4 pb-4 pt-3 border-t border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 sm:grid-cols-2 gap-3"
          >
            <div>
              <label
                for="po-cost-center"
                class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
              >
                Revenue / Cost Center
              </label>
              <select
                id="po-cost-center"
                bind:value={formCostCenterId}
                class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                <option value="">-- Opsional --</option>
                {#each departments as dept (dept.id)}
                  <option value={dept.id}>{dept.code} — {dept.name}</option>
                {/each}
              </select>
            </div>

            <div>
              <label
                for="po-ref-no"
                class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
              >
                No. Referensi &amp; Lainnya
              </label>
              <div class="grid grid-cols-2 gap-1.5">
                <input
                  id="po-ref-no"
                  type="text"
                  bind:value={formRefNumber}
                  placeholder="No. Ref 1"
                  class="w-full h-9 px-2.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
                />
                <input
                  id="po-ref-no-2"
                  type="text"
                  bind:value={formSecondaryRefNumber}
                  placeholder="No. Ref 2"
                  aria-label="No Referensi Lainnya"
                  class="w-full h-9 px-2.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
                />
              </div>
            </div>
          </div>
        {/if}
      </div>

      <div>
        <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
          <div>
            <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
              Baris Item Pesanan ({formItems.length} item)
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
          {@const draftBaseUnit = getBaseUnitName(
            lineDraft.item_id,
            itemMap,
            unitsByItem,
          )}
          {@const draftSelectedUnit = draftUnits.find(
            (u) => u.id === lineDraft.unit_id,
          )}
          {@const draftConv = Number(draftSelectedUnit?.conversion_factor || 1)}
          {@const draftQtyNum = Number(lineDraft.ordered_qty || 0)}
          {@const draftCalc = calcPOLine(lineDraft)}

          <div
            class="mb-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#0b57d0]/30 dark:border-[#a8c7fa]/30 p-3.5 space-y-3 shadow-xs"
          >
            <div
              class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]"
            >
              <div class="flex items-center gap-2 flex-wrap">
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]"
                >
                  {editingLineIdx !== null
                    ? `Edit Item #${editingLineIdx + 1}`
                    : "Tambah Item Baru"}
                </span>
                {#if lineDraft.pr_item_id}
                  <span
                    class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-300"
                  >
                    {lineDraft.pr_number
                      ? `PR: ${lineDraft.pr_number}`
                      : "Dari PR"}
                  </span>
                {/if}
                {#if draftSelectedItem?.item_type}
                  <span
                    class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                  >
                    {draftSelectedItem.item_type}
                  </span>
                {/if}
                {#if lineDraft.item_id}
                  {@const intel = stockIntelByItem[lineDraft.item_id]}
                  {@const openQty = openPOQtyByItem[lineDraft.item_id] || 0}
                  <span
                    class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-mono bg-sky-50 text-sky-800 border border-sky-200 dark:bg-sky-950/40 dark:text-sky-300"
                  >
                    Stok: {Number(intel?.on_hand_location || 0).toLocaleString(
                      "id-ID",
                    )} | On Order: {Number(openQty).toLocaleString("id-ID")}
                    {draftBaseUnit}
                  </span>
                {/if}
                <label
                  class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full bg-emerald-50 border border-emerald-200 dark:bg-emerald-950/40 dark:border-emerald-800 cursor-pointer text-[11px] font-semibold text-emerald-800 dark:text-emerald-300"
                >
                  <input type="checkbox" bind:checked={lineDraft.is_bonus} />
                  <span>Bonus (Free Goods)</span>
                </label>
              </div>

              <div class="flex items-center gap-3">
                <div class="text-right">
                  <span class="text-[11px] text-[#747775]">
                    Total Baris: <strong
                      class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]"
                    >
                      {formatIDR(draftCalc.total)}
                    </strong>
                  </span>
                  {#if draftCalc.discAmt > 0 || draftCalc.taxAmt > 0}
                    <div class="text-[10px] text-[#747775] font-mono">
                      DPP {formatIDR(draftCalc.net)}{draftCalc.discAmt > 0
                        ? ` • Disc -${formatIDR(draftCalc.discAmt)}`
                        : ""}{draftCalc.taxAmt > 0
                        ? ` • PPN +${formatIDR(draftCalc.taxAmt)}`
                        : ""}
                    </div>
                  {/if}
                </div>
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
                  for="po-draft-item"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Item Katalog <span class="text-rose-600">*</span>
                  {#if selectedProductLine}
                    <span
                      class="font-normal text-[#0b57d0] dark:text-[#a8c7fa] ml-1"
                    >
                      (Filter: {selectedProductLine.code} — {selectedProductLine.name})
                    </span>
                  {/if}
                </label>
                <select
                  id="po-draft-item"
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
                  for="po-draft-unit"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Satuan Order
                </label>
                <select
                  id="po-draft-unit"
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

            <div class="grid grid-cols-2 sm:grid-cols-12 gap-3">
              <div class="sm:col-span-2">
                <label
                  for="po-draft-qty"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Qty Order <span class="text-rose-600">*</span>
                </label>
                <input
                  id="po-draft-qty"
                  type="number"
                  step="0.0001"
                  min="0.0001"
                  bind:value={lineDraft.ordered_qty}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                />
                {#if draftConv > 1 && draftQtyNum > 0}
                  <p class="text-[11px] text-[#747775] mt-1">
                    = {(draftQtyNum * draftConv).toLocaleString("id-ID")}
                    {draftBaseUnit}
                  </p>
                {/if}
              </div>
              <div class="sm:col-span-4">
                <label
                  for="po-draft-price"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  HNA / Harga Beli (Rp) <span class="text-rose-600">*</span>
                </label>
                <input
                  id="po-draft-price"
                  type="number"
                  step="0.01"
                  min="0"
                  disabled={lineDraft.is_bonus}
                  bind:value={lineDraft.unit_price}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                />
              </div>
              <div class="sm:col-span-2">
                <label
                  for="po-draft-disc"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Disc 1 (%)
                </label>
                <input
                  id="po-draft-disc"
                  type="number"
                  step="0.01"
                  min="0"
                  max="100"
                  disabled={lineDraft.is_bonus}
                  bind:value={lineDraft.discount_percent}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                />
              </div>
              <div class="sm:col-span-2">
                <label
                  for="po-draft-disc2"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Disc 2 (%)
                </label>
                <input
                  id="po-draft-disc2"
                  type="number"
                  step="0.01"
                  min="0"
                  max="100"
                  disabled={lineDraft.is_bonus}
                  bind:value={lineDraft.discount_2_percent}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                />
              </div>
              <div class="sm:col-span-2">
                <label
                  for="po-draft-tax"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  PPN (%)
                </label>
                <input
                  id="po-draft-tax"
                  type="number"
                  step="0.01"
                  min="0"
                  max="100"
                  disabled={lineDraft.is_bonus}
                  bind:value={lineDraft.tax_percent}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                />
              </div>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-12 gap-3 pt-1">
              <div class="sm:col-span-3">
                <label
                  for="po-draft-budget"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Kategori Budget
                </label>
                <select
                  id="po-draft-budget"
                  bind:value={lineDraft.budget_category}
                  class="w-full h-8 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
                >
                  {#each Object.entries(BUDGET_CATEGORY_LABEL) as [k, lbl]}
                    <option value={k}>{lbl}</option>
                  {/each}
                </select>
              </div>
              <div class="sm:col-span-9">
                <label
                  for="po-draft-spec"
                  class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                >
                  Spesifikasi Tambahan Item (Opsional)
                </label>
                <input
                  id="po-draft-spec"
                  type="text"
                  bind:value={lineDraft.specifications}
                  placeholder="Merk, kemasan khusus, suhu penyimpanan, dll..."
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
          aria-label="Tabel Baris Item Pesanan PO"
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
                  HNA / Harga Beli
                </th>
                <th
                  scope="col"
                  class="px-3 py-2.5 font-semibold text-right whitespace-nowrap"
                >
                  Disc &amp; PPN
                </th>
                <th
                  scope="col"
                  class="px-3 py-2.5 font-semibold text-right whitespace-nowrap"
                >
                  Total Baris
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
                    Belum ada item pesanan. Klik <strong>Tambah Item</strong>,
                    <strong>Quick Picks</strong>, atau pilih
                    <strong>Kode PR</strong> untuk memuat item.
                  </td>
                </tr>
              {:else}
                {#each formItems as row, idx (idx)}
                  {@const units = unitsByItem[row.item_id] || []}
                  {@const selectedItem = row.item_id
                    ? itemMap.get(row.item_id)
                    : undefined}
                  {@const baseUnit = getBaseUnitName(
                    row.item_id,
                    itemMap,
                    unitsByItem,
                  )}
                  {@const selectedUnit = units.find(
                    (u) => u.id === row.unit_id,
                  )}
                  {@const unitLabel = selectedUnit?.unit_name || baseUnit}
                  {@const conv = Number(selectedUnit?.conversion_factor || 1)}
                  {@const qtyNum = Number(row.ordered_qty || 0)}
                  {@const disc1 = Number(row.discount_percent || 0)}
                  {@const disc2 = Number(row.discount_2_percent || 0)}
                  {@const taxPct = Number(row.tax_percent || 0)}
                  {@const lineCalc = calcPOLine(row)}
                  {@const intel = row.item_id
                    ? stockIntelByItem[row.item_id]
                    : undefined}
                  {@const openQty = row.item_id
                    ? openPOQtyByItem[row.item_id] || 0
                    : 0}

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
                    <td class="px-3 py-2.5 min-w-[210px]">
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
                        {#if row.pr_item_id}
                          <span
                            class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300"
                          >
                            {row.pr_number ? `PR: ${row.pr_number}` : "Dari PR"}
                          </span>
                        {/if}
                        {#if row.is_bonus}
                          <span
                            class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300"
                          >
                            BONUS
                          </span>
                        {/if}
                        {#if row.budget_category && row.budget_category !== "ROUTINE"}
                          <span
                            class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-indigo-100 text-indigo-800 dark:bg-indigo-950/60 dark:text-indigo-300"
                          >
                            {BUDGET_CATEGORY_LABEL[row.budget_category] ||
                              row.budget_category}
                          </span>
                        {/if}
                      </div>
                      {#if row.item_id && (intel || Number(openQty) > 0)}
                        <div
                          class="text-[11px] font-mono text-sky-700 dark:text-sky-300 mt-0.5"
                        >
                          Stok: {Number(
                            intel?.on_hand_location || 0,
                          ).toLocaleString("id-ID")} | On Order: {Number(
                            openQty,
                          ).toLocaleString("id-ID")}
                          {baseUnit}
                        </div>
                      {/if}
                      {#if row.specifications}
                        <div class="text-[11px] text-[#747775] mt-0.5">
                          Spek: {row.specifications}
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
                    <td
                      class="px-3 py-2.5 text-right font-mono whitespace-nowrap"
                    >
                      <div class="text-[#1f1f1f] dark:text-[#e3e3e3]">
                        {row.is_bonus
                          ? "BONUS (Rp 0)"
                          : formatIDR(row.unit_price)}
                      </div>
                    </td>
                    <td
                      class="px-3 py-2.5 text-right font-mono whitespace-nowrap"
                    >
                      {#if !row.is_bonus && (disc1 > 0 || disc2 > 0 || lineCalc.discAmt > 0)}
                        <div class="text-rose-600 dark:text-rose-400">
                          Disc {disc1}%{disc2 > 0 ? `+${disc2}%` : ""}
                          {#if lineCalc.discAmt > 0}
                            <span class="block text-[11px]">
                              -{formatIDR(lineCalc.discAmt)}
                            </span>
                          {/if}
                        </div>
                      {/if}
                      {#if !row.is_bonus && (taxPct > 0 || lineCalc.taxAmt > 0)}
                        <div class="text-[11px] text-[#747775]">
                          PPN {taxPct}%{lineCalc.taxAmt > 0
                            ? ` (+${formatIDR(lineCalc.taxAmt)})`
                            : ""}
                        </div>
                      {/if}
                      {#if row.is_bonus || (disc1 === 0 && disc2 === 0 && lineCalc.discAmt === 0 && taxPct === 0 && lineCalc.taxAmt === 0)}
                        <span class="text-[#747775]">-</span>
                      {/if}
                    </td>
                    <td
                      class="px-3 py-2.5 text-right font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap"
                    >
                      {formatIDR(lineCalc.total)}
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
          <div class="grid grid-cols-2 sm:grid-cols-5 gap-4 text-right">
            <div>
              <div class="text-[11px] text-[#747775]">Subtotal</div>
              <div
                class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                {formatIDR(estimatedSummary.gross)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">Diskon (1+2)</div>
              <div
                class="font-mono font-semibold text-rose-600 dark:text-rose-400"
              >
                -{formatIDR(estimatedSummary.discount)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">PPN</div>
              <div
                class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                {formatIDR(estimatedSummary.tax)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">Biaya Tambahan</div>
              <div
                class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                {formatIDR(estimatedSummary.addCost)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">Estimasi Total PO</div>
              <div
                class="text-sm font-bold font-mono text-[#0b57d0] dark:text-[#a8c7fa]"
              >
                {formatIDR(estimatedSummary.total)}
              </div>
            </div>
          </div>
        </div>
      </div>

      <div>
        <label
          for="po-notes"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Catatan PO (Opsional)
        </label>
        <textarea
          id="po-notes"
          rows="2"
          bind:value={formNotes}
          placeholder="Catatan pengiriman atau instruksi khusus untuk pemasok..."
          class="w-full p-2.5 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        ></textarea>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={handleCloseModal} disabled={isSaving}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving || isLoadingForm}>
      {isSaving ? "Menyimpan..." : "Simpan Draf PO"}
    </M3Button>
  {/snippet}
</M3Modal>

<PRLookupModal
  isOpen={prLookupOpen}
  selectedIds={selectedPRRefs.map((r) => r.id)}
  onSelect={handleSelectPR}
  onClose={() => (prLookupOpen = false)}
/>

<SupplierLookupModal
  isOpen={supplierLookupOpen}
  selectedId={formSupplierId}
  onSelect={handleSelectSupplier}
  onClose={() => (supplierLookupOpen = false)}
/>

<StorageLookupModal
  isOpen={storageLookupOpen}
  selectedId={formStorageId}
  onSelect={handleSelectStorage}
  onClose={() => (storageLookupOpen = false)}
/>

<QuickPicksItemModal
  isOpen={quickPicksOpen}
  catalogItems={filteredPurchasableItems}
  existingItemIds={formItems.map((r) => r.item_id).filter(Boolean)}
  onConfirm={handleQuickPicksConfirm}
  onClose={() => (quickPicksOpen = false)}
/>

<POPaymentTermsModal
  isOpen={paymentTermsModalOpen}
  terms={formPaymentTerms}
  grandTotal={estimatedSummary.total}
  defaultTermDays={Number(formTermDays || 30)}
  onApply={(next) => {
    formPaymentTerms = next;
  }}
  onClose={() => (paymentTermsModalOpen = false)}
/>
