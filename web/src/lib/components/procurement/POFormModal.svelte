<script lang="ts">
  import {
    ShoppingCart,
    Plus,
    Trash2,
    Search,
    X,
    AlertTriangle,
    Loader2,
  } from '@lucide/svelte';
  import {
    getPurchaseOrderById,
    createPurchaseOrder,
    updatePurchaseOrder,
    getSupplierById,
    getRequisitionById,
  } from '$lib/api/procurement';
  import { getItemById } from '$lib/api/catalog';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import PRLookupModal from './PRLookupModal.svelte';
  import SupplierLookupModal from './SupplierLookupModal.svelte';
  import StorageLookupModal from './StorageLookupModal.svelte';
  import {
    type POFormLineItem,
    createEmptyPOLine,
    formatIDR,
    calcPOLine,
    calcPOSummary,
    getBaseUnitName,
  } from './poHelpers';
  import { localTodayISO } from './utils';
  import type {
    OrderCategory,
    SupplierRecord,
    PRRecord,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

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
  let errorMsg = $state('');

  let editingPONumber = $state('');
  let formSupplierId = $state('');
  let formCategory = $state<OrderCategory>('REGULAR');
  let formStorageId = $state('');
  let formOrderDate = $state(localTodayISO());
  let formExpDate = $state('');
  let formTermDays = $state(30);
  let formTaxCapitalized = $state(false);
  let formPharmacistName = $state('');
  let formPharmacistSIPA = $state('');
  let formNotes = $state('');

  let selectedPRRefs = $state<Array<{ id: string; pr_number: string }>>([]);
  let selectedSupplier = $state<SupplierRecord | null>(null);
  let selectedStorage = $state<StorageRecord | null>(null);
  let formItems = $state<POFormLineItem[]>([createEmptyPOLine()]);

  let prLookupOpen = $state(false);
  let supplierLookupOpen = $state(false);
  let storageLookupOpen = $state(false);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const purchasableItems = $derived(
    catalogItems.filter((i) => i.item_type !== 'TARIFF'),
  );
  const needsPharmacist = $derived(
    formCategory === 'NARCOTIC' ||
      formCategory === 'PSYCHOTROPIC' ||
      formCategory === 'PRECURSOR',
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
  const estimatedSummary = $derived(calcPOSummary(formItems));

  async function ensureItemUnits(itemId: string): Promise<ItemUnitRecord[]> {
    if (!itemId) return [];
    if (unitsByItem[itemId]) return unitsByItem[itemId];
    try {
      const detail = await getItemById(itemId);
      unitsByItem = { ...unitsByItem, [itemId]: detail.units || [] };
      return detail.units || [];
    } catch {
      return [];
    }
  }

  function resetForm() {
    errorMsg = '';
    isLoadingForm = false;
    editingPONumber = '';
    selectedPRRefs = [];
    formSupplierId = '';
    selectedSupplier = null;
    formCategory = 'REGULAR';
    formStorageId = '';
    selectedStorage = null;
    formOrderDate = localTodayISO();
    formExpDate = '';
    formTermDays = 30;
    formTaxCapitalized = false;
    formPharmacistName = '';
    formPharmacistSIPA = '';
    formNotes = '';
    formItems = [createEmptyPOLine()];
    prLookupOpen = false;
    supplierLookupOpen = false;
    storageLookupOpen = false;
  }

  $effect(() => {
    const open = isOpen;
    const targetId = editingPOId;
    if (!open) return;

    if (!targetId) {
      resetForm();
      return;
    }

    let cancelled = false;
    errorMsg = '';
    isLoadingForm = true;
    prLookupOpen = false;
    supplierLookupOpen = false;
    storageLookupOpen = false;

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
        formStorageId = full.target_storage_id || '';
        selectedStorage = full.target_storage_id
          ? (storageMap.get(full.target_storage_id) ?? null)
          : null;
        formOrderDate = full.order_date;
        formExpDate = full.expected_delivery_date || '';
        formTermDays = full.payment_term_days;
        formTaxCapitalized = full.is_tax_capitalized;
        formPharmacistName = full.pharmacist_name || '';
        formPharmacistSIPA = full.pharmacist_sipa || '';
        formNotes = full.notes || '';
        formItems = (full.items || []).map((it) => ({
          pr_item_id: it.pr_item_id,
          pr_number: it.pr_number,
          item_id: it.item_id,
          unit_id: it.unit_id,
          ordered_qty: String(Number(it.ordered_qty)),
          unit_hna: String(Number(it.unit_hna)),
          unit_price: String(Number(it.unit_price)),
          discount_percent: String(Number(it.discount_percent)),
          tax_percent: String(Number(it.tax_percent)),
        }));
        if (formItems.length === 0) {
          formItems = [createEmptyPOLine()];
        }
        for (const row of formItems) {
          if (cancelled) return;
          await ensureItemUnits(row.item_id);
        }
      } catch (err) {
        if (!cancelled) {
          errorMsg = err instanceof Error ? err.message : 'Gagal memuat draf PO';
        }
      } finally {
        if (!cancelled) {
          isLoadingForm = false;
        }
      }
    })();

    return () => {
      cancelled = true;
    };
  });

  async function handleSelectPR(pr: PRRecord) {
    prLookupOpen = false;
    isImportingPR = true;
    errorMsg = '';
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

      const newRows: POFormLineItem[] = [];
      for (const it of remaining) {
        if (existingPRItemIds.has(it.id)) continue;
        await ensureItemUnits(it.item_id);
        newRows.push({
          pr_item_id: it.id,
          pr_number: fullPR.pr_number,
          item_id: it.item_id,
          unit_id: it.unit_id,
          ordered_qty: String(Number(it.remaining_qty)),
          unit_hna: String(Number(it.estimated_unit_price)),
          unit_price: String(Number(it.estimated_unit_price)),
          discount_percent: '0',
          tax_percent: '11',
        });
      }

      if (newRows.length > 0) {
        if (formItems.every((r) => !r.item_id)) {
          formItems = newRows;
        } else {
          formItems = [...formItems, ...newRows];
        }
      }
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal mengimpor baris PR';
    } finally {
      isImportingPR = false;
    }
  }

  function clearPRReferences() {
    selectedPRRefs = [];
    const manualRows = formItems.filter((r) => !r.pr_item_id);
    formItems = manualRows.length > 0 ? manualRows : [createEmptyPOLine()];
  }

  function handleSelectSupplier(s: SupplierRecord) {
    formSupplierId = s.id;
    selectedSupplier = s;
    formTermDays = s.payment_term_days;
    supplierLookupOpen = false;
    if (errorMsg === 'Pemasok / PBF wajib dipilih terlebih dahulu.') {
      errorMsg = '';
    }
  }

  function handleSelectStorage(st: StorageRecord) {
    formStorageId = st.id;
    selectedStorage = st;
    storageLookupOpen = false;
  }

  function clearStorageSelection() {
    formStorageId = '';
    selectedStorage = null;
  }

  async function onLineItemChange(idx: number) {
    const row = formItems[idx];
    const units = await ensureItemUnits(row.item_id);
    const defaultUnit =
      units.find((u) => u.is_purchase_unit) ||
      units.find((u) => u.is_base_unit) ||
      units[0];
    row.unit_id = defaultUnit?.id || '';
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    if (!formSupplierId) {
      errorMsg = 'Pemasok / PBF wajib dipilih terlebih dahulu.';
      return;
    }
    isSaving = true;
    errorMsg = '';
    try {
      const payload = {
        supplier_id: formSupplierId,
        order_category: formCategory,
        target_storage_id: formStorageId || undefined,
        order_date: formOrderDate,
        expected_delivery_date: formExpDate || undefined,
        payment_term_days: Number(formTermDays),
        is_tax_capitalized: formTaxCapitalized,
        pharmacist_name: formPharmacistName.trim() || undefined,
        pharmacist_sipa: formPharmacistSIPA.trim() || undefined,
        notes: formNotes.trim() || undefined,
        items: formItems.map((it) => ({
          pr_item_id: it.pr_item_id || undefined,
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          ordered_qty: it.ordered_qty,
          unit_hna: it.unit_hna || '0',
          unit_price: it.unit_price || '0',
          discount_percent: it.discount_percent || '0',
          tax_percent: it.tax_percent || '0',
        })),
      };
      if (editingPOId) {
        await updatePurchaseOrder(editingPOId, payload);
        onSaved('Draf PO berhasil diperbarui.');
      } else {
        await createPurchaseOrder(payload);
        onSaved('Draf PO / Surat Pesanan baru berhasil dibuat.');
      }
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menyimpan PO';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={editingPOId ? 'Ubah Draf PO / Surat Pesanan' : 'Buat Purchase Order / SP'}
  size="4xl"
  icon={ShoppingCart}
  closeOnEscape={!prLookupOpen && !supplierLookupOpen && !storageLookupOpen}
  onsubmit={handleSave}
  {onClose}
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
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        <!-- 1. Kode PO -->
        <div>
          <label
            for="po-code"
            class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
          >
            Kode PO
          </label>
          <div
            id="po-code"
            class="h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between gap-2"
          >
            <span
              class="font-mono font-semibold truncate {editingPONumber
                ? 'text-[#0b57d0] dark:text-[#a8c7fa]'
                : 'text-[#747775]'}"
            >
              {editingPONumber || 'Otomatis saat disimpan'}
            </span>
            <span
              class="px-2 py-0.5 rounded-full text-[10px] font-bold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5] shrink-0"
            >
              {editingPOId ? 'DRAF' : 'DRAF BARU'}
            </span>
          </div>
        </div>

        <!-- 2. Kode PR (Lookup Modal) -->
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
              class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors disabled:opacity-60"
            >
              <span
                class="truncate font-mono {formPRNumbers.length > 0 || prLinkedItemCount > 0
                  ? 'font-semibold text-[#0b57d0] dark:text-[#a8c7fa]'
                  : 'text-[#747775]'}"
              >
                {#if isImportingPR}
                  Memuat item PR...
                {:else if formPRNumbers.length > 0}
                  {formPRNumbers.join(', ')}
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
                class="h-9 w-9 shrink-0 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
              >
                <X class="w-3.5 h-3.5" />
              </button>
            {/if}
          </div>
          <p class="text-[11px] text-[#747775] mt-1">
            Pilih 1 atau beberapa PR APPROVED untuk memuat item otomatis.
          </p>
        </div>

        <!-- 3. Pemasok / PBF (Lookup Modal) -->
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
            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors"
          >
            <span
              class="truncate {selectedSupplier
                ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]'
                : 'text-[#747775]'}"
            >
              {#if selectedSupplier}
                <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]"
                  >{selectedSupplier.code}</span
                > — {selectedSupplier.name}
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
                : ''}
            </p>
          {/if}
        </div>

        <!-- 4. Gudang / Lokasi (Lookup Modal) -->
        <div>
          <label
            for="po-store-lookup"
            class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
          >
            Gudang / Lokasi
          </label>
          <div class="flex items-center gap-1.5">
            <button
              id="po-store-lookup"
              type="button"
              onclick={() => (storageLookupOpen = true)}
              class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors"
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
                class="h-9 w-9 shrink-0 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
              >
                <X class="w-3.5 h-3.5" />
              </button>
            {/if}
          </div>
          {#if selectedStorage}
            <p class="text-[11px] text-[#747775] mt-1 truncate">
              Tipe: {selectedStorage.storage_type}{selectedStorage.location
                ? ` • ${selectedStorage.location}`
                : ''}
            </p>
          {/if}
        </div>

        <!-- 5. Tanggal Order -->
        <div>
          <label
            for="po-date"
            class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
          >
            Tanggal Order <span class="text-rose-600">*</span>
          </label>
          <input
            id="po-date"
            type="date"
            bind:value={formOrderDate}
            required
            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
          />
        </div>

        <!-- 6. Termin (Hari) -->
        <div>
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
            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
          />
          <p class="text-[11px] text-[#747775] mt-1">
            0 hari = Tunai / COD; otomatis mengikuti master PBF.
          </p>
        </div>

        <!-- 7. Kategori Surat Pesanan -->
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
            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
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

        <!-- 8. Estimasi Tgl Kirim -->
        <div>
          <label
            for="po-exp-date"
            class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
          >
            Estimasi Tgl Kirim (Opsional)
          </label>
          <input
            id="po-exp-date"
            type="date"
            bind:value={formExpDate}
            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
          />
        </div>

        <!-- 9. Kapitalisasi PPN -->
        <div class="flex flex-col justify-end">
          <label
            class="h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] inline-flex items-center gap-2 cursor-pointer"
          >
            <input type="checkbox" bind:checked={formTaxCapitalized} />
            <span class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]"
              >Kapitalisasi PPN ke HPP</span
            >
          </label>
        </div>
      </div>

      {#if needsPharmacist}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 grid grid-cols-1 sm:grid-cols-2 gap-3"
        >
          <div>
            <label for="po-apt" class="block font-semibold mb-1"
              >Nama Apoteker Penanggung Jawab (Wajib saat Submit)</label
            >
            <input
              id="po-apt"
              type="text"
              bind:value={formPharmacistName}
              placeholder="apt. Nama Apoteker, S.Farm"
              class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-amber-300 dark:border-amber-700"
            />
          </div>
          <div>
            <label for="po-sipa" class="block font-semibold mb-1"
              >Nomor SIPA Apoteker</label
            >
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

      <div>
        <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
          <div>
            <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]"
              >Baris Item Pesanan ({formItems.length} baris)</span
            >
            <p class="text-[11px] text-[#747775] mt-0.5">
              Lengkapi item, satuan order, qty, harga beli, HNA, diskon, dan PPN per baris.
            </p>
          </div>
          <M3Button
            variant="tonal"
            size="sm"
            onclick={() => (formItems = [...formItems, createEmptyPOLine()])}
          >
            <Plus class="w-3.5 h-3.5" />
            <span>Tambah Item</span>
          </M3Button>
        </div>

        <div class="space-y-3">
          {#each formItems as row, idx (idx)}
            {@const units = unitsByItem[row.item_id] || []}
            {@const selectedItem = row.item_id ? itemMap.get(row.item_id) : undefined}
            {@const baseUnit = getBaseUnitName(row.item_id, itemMap, unitsByItem)}
            {@const selectedUnit = units.find((u) => u.id === row.unit_id)}
            {@const conv = Number(selectedUnit?.conversion_factor || 1)}
            {@const qtyNum = Number(row.ordered_qty || 0)}
            {@const lineCalc = calcPOLine(row)}

            <div
              class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3.5 space-y-3"
            >
              <div
                class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]"
              >
                <div class="flex items-center gap-2">
                  <span
                    class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]"
                  >
                    Item #{idx + 1}
                  </span>
                  {#if row.pr_item_id}
                    <span
                      class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-300"
                    >
                      {row.pr_number ? `PR: ${row.pr_number}` : 'Dari PR'}
                    </span>
                  {/if}
                  {#if selectedItem?.item_type}
                    <span
                      class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                    >
                      {selectedItem.item_type}
                    </span>
                  {/if}
                </div>

                <div class="flex items-center gap-3">
                  <div class="text-right">
                    <span class="text-[11px] text-[#747775]">
                      Total Baris: <strong
                        class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]"
                        >{formatIDR(lineCalc.total)}</strong
                      >
                    </span>
                    {#if lineCalc.discAmt > 0 || lineCalc.taxAmt > 0}
                      <div class="text-[10px] text-[#747775] font-mono">
                        DPP {formatIDR(lineCalc.net)}{lineCalc.discAmt > 0
                          ? ` • Disc -${formatIDR(lineCalc.discAmt)}`
                          : ''}{lineCalc.taxAmt > 0
                          ? ` • PPN +${formatIDR(lineCalc.taxAmt)}`
                          : ''}
                      </div>
                    {/if}
                  </div>
                  {#if formItems.length > 1}
                    <button
                      type="button"
                      aria-label="Hapus item #{idx + 1}"
                      onclick={() =>
                        (formItems = formItems.filter((_, i) => i !== idx))}
                      class="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] font-semibold text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 cursor-pointer"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                      <span>Hapus</span>
                    </button>
                  {/if}
                </div>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
                <div class="sm:col-span-7">
                  <label
                    for="po-item-{idx}-item"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Item Katalog <span class="text-rose-600">*</span>
                  </label>
                  <select
                    id="po-item-{idx}-item"
                    bind:value={row.item_id}
                    onchange={() => onLineItemChange(idx)}
                    required
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                  >
                    <option value="">-- Pilih Item --</option>
                    {#each purchasableItems as it (it.id)}
                      <option value={it.id}>{it.code} — {it.name}</option>
                    {/each}
                  </select>
                </div>
                <div class="sm:col-span-5">
                  <label
                    for="po-item-{idx}-unit"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Satuan Order
                  </label>
                  <select
                    id="po-item-{idx}-unit"
                    bind:value={row.unit_id}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                  >
                    {#if units.length === 0}
                      <option value="">Default</option>
                    {:else}
                      {#each units as u (u.id)}
                        <option value={u.id}>
                          {Number(u.conversion_factor) > 1
                            ? `${u.unit_name} (1 ${u.unit_name} = ${Number(u.conversion_factor).toLocaleString('id-ID')} ${baseUnit})`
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
                    for="po-item-{idx}-qty"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Qty Order <span class="text-rose-600">*</span>
                  </label>
                  <input
                    id="po-item-{idx}-qty"
                    type="number"
                    step="0.0001"
                    min="0.0001"
                    bind:value={row.ordered_qty}
                    required
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  />
                  {#if conv > 1 && qtyNum > 0}
                    <p class="text-[11px] text-[#747775] mt-1">
                      = {(qtyNum * conv).toLocaleString('id-ID')} {baseUnit}
                    </p>
                  {/if}
                </div>
                <div class="sm:col-span-3">
                  <label
                    for="po-item-{idx}-price"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Harga Beli Satuan (Rp) <span class="text-rose-600">*</span>
                  </label>
                  <input
                    id="po-item-{idx}-price"
                    type="number"
                    step="0.01"
                    min="0"
                    bind:value={row.unit_price}
                    required
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  />
                </div>
                <div class="sm:col-span-3">
                  <label
                    for="po-item-{idx}-hna"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    HNA Satuan (Rp)
                  </label>
                  <input
                    id="po-item-{idx}-hna"
                    type="number"
                    step="0.01"
                    min="0"
                    bind:value={row.unit_hna}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  />
                </div>
                <div class="sm:col-span-2">
                  <label
                    for="po-item-{idx}-disc"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Diskon (%)
                  </label>
                  <input
                    id="po-item-{idx}-disc"
                    type="number"
                    step="0.01"
                    min="0"
                    max="100"
                    bind:value={row.discount_percent}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  />
                </div>
                <div class="sm:col-span-2">
                  <label
                    for="po-item-{idx}-tax"
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    PPN (%)
                  </label>
                  <input
                    id="po-item-{idx}-tax"
                    type="number"
                    step="0.01"
                    min="0"
                    max="100"
                    bind:value={row.tax_percent}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  />
                </div>
              </div>
            </div>
          {/each}
        </div>

        <div
          class="flex flex-wrap items-center justify-between gap-3 mt-3 pt-3 border-t border-[#e1e5ea] dark:border-[#353738]"
        >
          <M3Button
            variant="outlined"
            size="sm"
            onclick={() => (formItems = [...formItems, createEmptyPOLine()])}
          >
            <Plus class="w-3.5 h-3.5" />
            <span>Tambah Baris Item</span>
          </M3Button>
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 text-right">
            <div>
              <div class="text-[11px] text-[#747775]">Subtotal</div>
              <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                {formatIDR(estimatedSummary.gross)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">Diskon</div>
              <div class="font-mono font-semibold text-rose-600 dark:text-rose-400">
                -{formatIDR(estimatedSummary.discount)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">PPN</div>
              <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                {formatIDR(estimatedSummary.tax)}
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
          >Catatan PO (Opsional)</label
        >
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
    <M3Button variant="text" onclick={onClose}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving || isLoadingForm}>
      {isSaving ? 'Menyimpan...' : 'Simpan Draf PO'}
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
