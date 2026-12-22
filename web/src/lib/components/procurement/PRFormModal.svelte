<script lang="ts">
  import {
    AlertTriangle,
    Check,
    ClipboardList,
    Pencil,
    Plus,
    Trash2,
    X
  } from '@lucide/svelte';
  import { createRequisition, updateRequisition } from '$lib/api/procurement';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import QuickPicksItemModal from '$lib/components/procurement/QuickPicksItemModal.svelte';
  import { PO_CATEGORY_LABEL } from '$lib/components/procurement/poHelpers';
  import {
    createEmptyPRLine,
    type PRFormLine,
    type PRFormSeed
  } from '$lib/components/procurement/prHelpers';
  import { formatIDR } from '$lib/components/procurement/utils';
  import type {
    OrderCategory,
    PRPriority,
    SupplierRecord
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { DepartementRecord } from '$lib/types/master/departement';
  import type {
    ItemProductLineRecord,
    ItemSummaryRecord,
    ItemUnitRecord
  } from '$lib/types/master/item';

  interface Props {
    seed: PRFormSeed;
    departments: DepartementRecord[];
    storages: StorageRecord[];
    productLines: ItemProductLineRecord[];
    suppliers: SupplierRecord[];
    catalogItems: ItemSummaryRecord[];
    itemsByProductLine: Record<string, ItemSummaryRecord[]>;
    loadingProductLineItems: boolean;
    unitsByItem: Record<string, ItemUnitRecord[]>;
    itemMap: Map<string, ItemSummaryRecord>;
    supplierMap: Map<string, SupplierRecord>;
    ensureItemUnits: (itemId: string) => Promise<ItemUnitRecord[]>;
    ensureUnitsForItems: (itemIds: string[]) => Promise<void>;
    ensureItemsForProductLine: (productLineId: string) => Promise<void>;
    getBaseUnitName: (itemId: string) => string;
    onSaved: (message: string) => void | Promise<void>;
    onClose: () => void;
  }

  let {
    seed,
    departments,
    storages,
    productLines,
    suppliers,
    catalogItems,
    itemsByProductLine,
    loadingProductLineItems,
    unitsByItem,
    itemMap,
    supplierMap,
    ensureItemUnits,
    ensureUnitsForItems,
    ensureItemsForProductLine,
    getBaseUnitName,
    onSaved,
    onClose
  }: Props = $props();

  // Initialize from seed once (component is mounted via {#if formModalOpen})
  const getInitial = () => seed;
  const init = getInitial();

  let editingId = $state<string | null>(init.editingId);
  let formDeptId = $state(init.department_id);
  let formStorageId = $state(init.target_storage_id);
  let formProductLineId = $state(init.product_line_id);
  let formOrderCategory = $state<OrderCategory | ''>(init.order_category);
  let formIsCito = $state(init.is_cito);
  let formReqDate = $state(init.request_date);
  let formNeededDate = $state(init.needed_by_date);
  let formPriority = $state<PRPriority>(init.priority);
  let formNotes = $state(init.notes);
  let formItems = $state<PRFormLine[]>(init.items.map((it) => ({ ...it })));

  let quickPicksOpen = $state(false);
  let isSaving = $state(false);
  let formErrorMsg = $state('');

  // Conditional Add / Edit Item Line Panel
  let lineEditorOpen = $state(false);
  let editingLineIdx = $state<number | null>(null);
  let lineDraft = $state<PRFormLine>(createEmptyPRLine());
  let lineEditorError = $state('');

  const productLineMap = $derived(
    new Map(productLines.map((pl) => [pl.id, pl]))
  );
  const selectedProductLine = $derived(
    formProductLineId ? productLineMap.get(formProductLineId) : undefined
  );
  const purchasableItems = $derived(
    catalogItems.filter((i) => i.item_type !== 'TARIFF')
  );
  const filteredPurchasableItems = $derived.by(() => {
    if (!formProductLineId) return purchasableItems;
    const fetched = itemsByProductLine[formProductLineId];
    if (fetched) {
      return fetched.filter((i) => i.item_type !== 'TARIFF');
    }
    return purchasableItems.filter(
      (i) => (i.product_line?.id || i.product_line_id || '') === formProductLineId
    );
  });

  const estimatedTotal = $derived.by(() => {
    let total = 0;
    for (const row of formItems) {
      total +=
        Number(row.requested_qty || 0) * Number(row.estimated_unit_price || 0);
    }
    return total;
  });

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
      lineDraft.item_id = '';
      lineDraft.unit_id = '';
    }
  }

  function closeLineEditor() {
    lineEditorOpen = false;
    editingLineIdx = null;
    lineDraft = createEmptyPRLine();
    lineEditorError = '';
  }

  function openAddLine() {
    lineEditorError = '';
    editingLineIdx = null;
    lineDraft = createEmptyPRLine();
    lineEditorOpen = true;
  }

  async function openEditLine(idx: number) {
    const row = formItems[idx];
    if (!row) return;
    lineEditorError = '';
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
    lineDraft.unit_id = defaultUnit?.id || '';
  }

  function saveLineEditor() {
    lineEditorError = '';
    if (!lineDraft.item_id) {
      lineEditorError = 'Item katalog wajib dipilih.';
      return;
    }
    const qty = Number(lineDraft.requested_qty);
    if (!Number.isFinite(qty) || qty <= 0) {
      lineEditorError = 'Jumlah diminta (Qty) harus lebih dari 0.';
      return;
    }
    const price = Number(lineDraft.estimated_unit_price || 0);
    if (!Number.isFinite(price) || price < 0) {
      lineEditorError = 'Estimasi harga satuan tidak boleh negatif.';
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
      lineEditorError = 'Diskon harus berada di antara 0% sampai 100%.';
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
      row.unit_id = defaultUnit?.id || '';
      return row;
    });
    if (added.length > 0) {
      formItems = [...formItems, ...added];
    }
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    formErrorMsg = '';
    if (lineEditorOpen) {
      formErrorMsg =
        'Selesaikan atau batalkan panel tambah/edit item terlebih dahulu sebelum menyimpan draf PR.';
      return;
    }
    if (formItems.length === 0) {
      formErrorMsg = 'Minimal harus ada 1 item dalam daftar usulan PR.';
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
          estimated_unit_price: it.estimated_unit_price || '0',
          preferred_supplier_id: it.preferred_supplier_id || undefined,
          discount_1_percent: it.discount_1_percent || '0',
          discount_2_percent: it.discount_2_percent || '0',
          specifications: it.specifications.trim() || undefined,
          notes: it.notes.trim() || undefined
        }))
      };
      if (editingId) {
        await updateRequisition(editingId, payload);
        await onSaved('Draf PR berhasil diperbarui.');
      } else {
        await createRequisition(payload);
        await onSaved('Draf PR baru berhasil dibuat.');
      }
    } catch (err) {
      formErrorMsg = err instanceof Error ? err.message : 'Gagal menyimpan PR';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  isOpen={true}
  title={editingId ? 'Ubah Draf PR' : 'Buat Draf PR Baru'}
  size="4xl"
  icon={ClipboardList}
  closeOnEscape={!quickPicksOpen}
  onsubmit={handleSave}
  {onClose}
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
        <M3DatePicker
          id="pr-date"
          bind:value={formReqDate}
          required
          placeholder="Pilih tanggal usulan"
        />
      </div>
      <div>
        <label
          for="pr-needed-date"
          class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]"
        >
          Tanggal Dibutuhkan (Opsional)
        </label>
        <M3DatePicker
          id="pr-needed-date"
          bind:value={formNeededDate}
          placeholder="Pilih tanggal dibutuhkan"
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
          (u) => u.id === lineDraft.unit_id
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
                  : 'Tambah Item Baru'}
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
                        ? `${u.unit_name} (1 ${u.unit_name} = ${Number(u.conversion_factor).toLocaleString('id-ID')} ${draftBaseUnit})`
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
                  Setara {(draftQtyNum * draftConv).toLocaleString('id-ID')}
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
                  ? 'Simpan Perubahan'
                  : 'Tambahkan Item'}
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
                        {selectedItem?.name || row.item_id || '-'}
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
                      {qtyNum.toLocaleString('id-ID')}
                      <span
                        class="font-sans font-normal text-[#444746] dark:text-[#c4c7c5]"
                      >
                        {unitLabel}
                      </span>
                    </div>
                    {#if conv > 1 && qtyNum > 0}
                      <div class="text-[11px] text-[#747775]">
                        = {(qtyNum * conv).toLocaleString('id-ID')}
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
                        Disc {disc1}%{disc2 > 0 ? ` + ${disc2}%` : ''}
                      </div>
                    {/if}
                  </td>
                  <td
                    class="px-3 py-2.5 max-w-[180px] truncate"
                    title={prefSupplier
                      ? `${prefSupplier.code} — ${prefSupplier.name}`
                      : ''}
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
    <M3Button variant="text" onclick={onClose}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>
      {isSaving ? 'Menyimpan...' : 'Simpan Draf PR'}
    </M3Button>
  {/snippet}
</M3Modal>

<QuickPicksItemModal
  isOpen={quickPicksOpen}
  catalogItems={filteredPurchasableItems}
  existingItemIds={formItems.map((r) => r.item_id).filter(Boolean)}
  onConfirm={handleQuickPicksConfirm}
  onClose={() => (quickPicksOpen = false)}
/>
