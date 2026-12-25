<script lang="ts">
  import { untrack } from 'svelte';
  import {
    Plus,
    Trash2,
    ClipboardList,
    AlertTriangle,
    Pencil,
    Check,
    X,
    Search,
    PackagePlus,
  } from '@lucide/svelte';
  import {
    createDistributionRequest,
    updateDistributionRequest,
    listBalances,
  } from '$lib/api/inventory';
  import { getItemProductLines } from '$lib/api/catalog';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import DistributionItemLookupModal from './DistributionItemLookupModal.svelte';
  import type {
    DistributionRequestRecord,
    StockBalanceRecord,
    StorageRecord,
    TransferRequestPriority,
  } from '$lib/types/inventory';
  import type { ItemProductLineRecord, ItemSummaryRecord } from '$lib/types/master/item';

  interface FormRow {
    item_id: string;
    requested_qty: string;
    notes: string;
  }

  interface Props {
    isOpen: boolean;
    editing?: DistributionRequestRecord | null;
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
    onSaved: (doc: DistributionRequestRecord, mode: 'create' | 'edit') => void;
  }

  let {
    isOpen = false,
    editing = null,
    storages = [],
    catalogItems = [],
    onClose,
    onSaved,
  }: Props = $props();

  let fromStorageId = $state('');
  let toStorageId = $state('');
  let requestDate = $state('');
  let priority = $state<TransferRequestPriority>('NORMAL');
  let notes = $state('');
  let productLines = $state<ItemProductLineRecord[]>([]);
  let productLinesLoaded = false;
  let wasOpen = false;
  let selectedProductLineId = $state('');
  let itemLocationScope = $state<'all' | 'from' | 'to'>('all');
  let balanceCache = $state<Record<string, StockBalanceRecord[]>>({});
  let isLoadingScopeBalances = $state(false);

  let rows = $state<FormRow[]>([]);
  let isSaving = $state(false);
  let errorMsg = $state('');

  // Toggleable Add / Edit Item Panel (matching PRFormModal / POFormModal)
  let lineEditorOpen = $state(false);
  let editingLineIdx = $state<number | null>(null);
  let lineDraft = $state<FormRow>({ item_id: '', requested_qty: '1', notes: '' });
  let lineEditorError = $state('');

  // Item Pickup Modal
  let itemLookupOpen = $state(false);
  let itemLookupMode = $state<'single' | 'multi'>('single');

  const locationScopeOptions = [
    { value: 'all', label: 'Semua Item Katalog' },
    { value: 'from', label: 'Item di Lokasi Asal (Tersedia > 0)' },
    { value: 'to', label: 'Item di Lokasi Tujuan (Terdaftar)' },
  ];

  const priorityOptions = [
    { value: 'NORMAL', label: 'Normal' },
    { value: 'URGENT', label: 'Urgent' },
    { value: 'CITO', label: 'CITO' },
  ];

  const storageOptions = $derived(
    storages
      .filter((s) => s.storage_type !== 'virtual')
      .map((s) => ({ value: s.id, label: `${s.name} (${s.storage_type})` })),
  );

  const stockableItems = $derived(
    catalogItems.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'),
  );

  const itemMap = $derived(new Map(stockableItems.map((i) => [i.id, i])));

  const fromStorageName = $derived(storages.find((s) => s.id === fromStorageId)?.name || '');
  const toStorageName = $derived(storages.find((s) => s.id === toStorageId)?.name || '');

  const productLineOptions = $derived.by(() => {
    const map = new Map<string, { code: string; name: string }>();
    for (const pl of productLines) {
      map.set(pl.id, { code: pl.code, name: pl.name });
    }
    if (map.size === 0) {
      for (const it of stockableItems) {
        const id = it.product_line_id || it.product_line?.id;
        if (id && !map.has(id)) {
          map.set(id, {
            code: it.product_line?.code || '',
            name: it.product_line?.name || id,
          });
        }
      }
    }
    const sorted = Array.from(map.entries())
      .map(([value, info]) => ({
        value,
        label: info.code ? `${info.code} — ${info.name}` : info.name,
      }))
      .sort((a, b) => a.label.localeCompare(b.label, 'id'));
    return [{ value: '', label: 'Semua Lini Produk' }, ...sorted];
  });

  const scopeBalanceMap = $derived.by(() => {
    const map = new Map<string, StockBalanceRecord>();
    const targetStorageId =
      itemLocationScope === 'from' ? fromStorageId : itemLocationScope === 'to' ? toStorageId : '';
    if (!targetStorageId) return map;
    for (const b of balanceCache[targetStorageId] || []) {
      map.set(b.item_id, b);
    }
    return map;
  });

  const filteredStockableItems = $derived.by(() => {
    let list = stockableItems;
    if (selectedProductLineId) {
      list = list.filter(
        (i) => (i.product_line_id || i.product_line?.id) === selectedProductLineId,
      );
    }
    if (itemLocationScope === 'from' && fromStorageId) {
      list = list.filter((i) => {
        const b = scopeBalanceMap.get(i.id);
        return Boolean(b && Number(b.available_quantity) > 0);
      });
    } else if (itemLocationScope === 'to' && toStorageId) {
      list = list.filter((i) => scopeBalanceMap.has(i.id));
    }
    return list;
  });

  const existingItemIdsForLookup = $derived.by(() => {
    if (itemLookupMode === 'single' && editingLineIdx !== null) {
      return rows.filter((_, idx) => idx !== editingLineIdx).map((r) => r.item_id);
    }
    return rows.map((r) => r.item_id);
  });

  const draftSelectedItem = $derived(
    lineDraft.item_id ? itemMap.get(lineDraft.item_id) : undefined,
  );
  const draftBalance = $derived(
    lineDraft.item_id && itemLocationScope !== 'all'
      ? scopeBalanceMap.get(lineDraft.item_id)
      : undefined,
  );

  function fmtQty(v: string | number | undefined): string {
    return Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });
  }

  async function ensureProductLinesLoaded() {
    if (productLinesLoaded) return;
    productLinesLoaded = true;
    try {
      const res = await getItemProductLines({ limit: 200, is_active: true });
      productLines = res.data || [];
    } catch {
      productLines = [];
    }
  }

  async function fetchAllBalancesForStorage(storageId: string) {
    if (!storageId || balanceCache[storageId]) return;
    isLoadingScopeBalances = true;
    try {
      const collected: StockBalanceRecord[] = [];
      let page = 1;
      let totalPages = 1;
      const maxPages = 10;
      do {
        const res = await listBalances({ storage_id: storageId, page, limit: 100 });
        collected.push(...(res.data || []));
        totalPages = Math.min(maxPages, Math.max(1, res.meta?.total_pages || 1));
        page++;
      } while (page <= totalPages);
      balanceCache = { ...balanceCache, [storageId]: collected };
    } catch {
      balanceCache = { ...balanceCache, [storageId]: [] };
    } finally {
      isLoadingScopeBalances = false;
    }
  }

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMsg = '';
        selectedProductLineId = '';
        itemLocationScope = 'all';
        balanceCache = {};
        lineEditorOpen = false;
        editingLineIdx = null;
        lineDraft = { item_id: '', requested_qty: '1', notes: '' };
        lineEditorError = '';
        itemLookupOpen = false;
        void ensureProductLinesLoaded();

        if (editing) {
          fromStorageId = editing.from_storage_id;
          toStorageId = editing.to_storage_id;
          requestDate = editing.request_date;
          priority = editing.priority;
          notes = editing.notes || '';
          rows = (editing.items || []).map((it) => ({
            item_id: it.item_id,
            requested_qty: String(Number(it.requested_qty)),
            notes: it.notes || '',
          }));
        } else {
          const nonVirtual = storages.filter((s) => s.storage_type !== 'virtual');
          fromStorageId = nonVirtual.find((s) => s.storage_type === 'central')?.id || nonVirtual[0]?.id || '';
          toStorageId = nonVirtual.find((s) => s.id !== fromStorageId)?.id || '';
          requestDate = new Date().toISOString().slice(0, 10);
          priority = 'NORMAL';
          notes = '';
          rows = [];
        }
      });
    }
    wasOpen = open;
  });

  $effect(() => {
    if (!isOpen) return;
    const scope = itemLocationScope;
    const targetStorageId = scope === 'from' ? fromStorageId : scope === 'to' ? toStorageId : '';
    if (!targetStorageId) return;
    untrack(() => {
      void fetchAllBalancesForStorage(targetStorageId);
    });
  });

  function toggleAddLine() {
    lineEditorError = '';
    if (lineEditorOpen && editingLineIdx === null) {
      closeLineEditor();
      return;
    }
    editingLineIdx = null;
    lineDraft = { item_id: '', requested_qty: '1', notes: '' };
    lineEditorOpen = true;
  }

  function openEditLine(idx: number) {
    const row = rows[idx];
    if (!row) return;
    lineEditorError = '';
    editingLineIdx = idx;
    lineDraft = { ...row };
    lineEditorOpen = true;
  }

  function closeLineEditor() {
    lineEditorOpen = false;
    editingLineIdx = null;
    lineDraft = { item_id: '', requested_qty: '1', notes: '' };
    lineEditorError = '';
  }

  function openSingleLookup() {
    itemLookupMode = 'single';
    itemLookupOpen = true;
  }

  function openQuickPicks() {
    itemLookupMode = 'multi';
    itemLookupOpen = true;
  }

  function handleSelectSingleItem(item: ItemSummaryRecord) {
    lineDraft = { ...lineDraft, item_id: item.id };
    lineEditorError = '';
  }

  function handleConfirmMultiItems(picked: ItemSummaryRecord[]) {
    const existingSet = new Set(rows.map((r) => r.item_id));
    const added: FormRow[] = picked
      .filter((it) => !existingSet.has(it.id))
      .map((it) => ({
        item_id: it.id,
        requested_qty: '1',
        notes: '',
      }));
    if (added.length > 0) {
      rows = [...rows, ...added];
    }
  }

  function saveLineEditor() {
    lineEditorError = '';
    if (!lineDraft.item_id) {
      lineEditorError = 'Item katalog wajib dipilih.';
      return;
    }
    const qty = Number(lineDraft.requested_qty);
    if (!Number.isFinite(qty) || qty <= 0) {
      lineEditorError = 'Jumlah diminta (Qty) harus lebih besar dari nol.';
      return;
    }
    const isDuplicate = rows.some(
      (r, idx) => r.item_id === lineDraft.item_id && idx !== editingLineIdx,
    );
    if (isDuplicate) {
      lineEditorError = 'Item ini sudah ada dalam daftar permintaan.';
      return;
    }
    const saved: FormRow = {
      item_id: lineDraft.item_id,
      requested_qty: lineDraft.requested_qty,
      notes: lineDraft.notes.trim(),
    };
    if (editingLineIdx !== null) {
      rows = rows.map((r, i) => (i === editingLineIdx ? saved : r));
    } else {
      rows = [...rows, saved];
    }
    closeLineEditor();
  }

  function removeRow(idx: number) {
    if (editingLineIdx === idx) {
      closeLineEditor();
    } else if (editingLineIdx !== null && idx < editingLineIdx) {
      editingLineIdx -= 1;
    }
    rows = rows.filter((_, i) => i !== idx);
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (isSaving) return;
    errorMsg = '';

    if (lineEditorOpen) {
      errorMsg = 'Selesaikan atau batalkan panel tambah/edit item terlebih dahulu sebelum menyimpan.';
      return;
    }
    if (!fromStorageId || !toStorageId) {
      errorMsg = 'Gudang asal dan lokasi tujuan wajib dipilih.';
      return;
    }
    if (fromStorageId === toStorageId) {
      errorMsg = 'Gudang asal dan lokasi tujuan tidak boleh sama.';
      return;
    }
    if (!requestDate) {
      errorMsg = 'Tanggal permintaan wajib diisi.';
      return;
    }
    const valid = rows.filter((r) => r.item_id && Number(r.requested_qty) > 0);
    if (valid.length === 0) {
      errorMsg = 'Minimal 1 item dengan kuantitas lebih dari nol wajib ditambahkan.';
      return;
    }
    const ids = valid.map((r) => r.item_id);
    if (new Set(ids).size !== ids.length) {
      errorMsg = 'Item tidak boleh duplikat dalam satu permintaan distribusi.';
      return;
    }

    isSaving = true;
    try {
      const payload = {
        from_storage_id: fromStorageId,
        to_storage_id: toStorageId,
        request_date: requestDate,
        priority,
        notes: notes.trim() || undefined,
        items: valid.map((r) => ({
          item_id: r.item_id,
          requested_qty: r.requested_qty,
          notes: r.notes.trim() || undefined,
        })),
      };
      if (editing) {
        const doc = await updateDistributionRequest(editing.id, payload);
        onSaved(doc, 'edit');
      } else {
        const doc = await createDistributionRequest(payload);
        onSaved(doc, 'create');
      }
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menyimpan permintaan distribusi';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={editing ? `Edit Permintaan ${editing.request_number}` : 'Buat Permintaan Distribusi'}
  subtitle="Ajukan kebutuhan stok dari unit/depo/gudang tujuan ke gudang penyedia."
  size="4xl"
  icon={ClipboardList}
  closeOnEscape={!itemLookupOpen}
  {onClose}
  onsubmit={handleSubmit}
>
  {#if errorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="flex flex-col gap-4 text-xs">
    <!-- Header Metadata -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
      <div>
        <label for="drq-from" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Gudang Asal (Penyedia) <span class="text-rose-600">*</span>
        </label>
        <M3Select id="drq-from" options={storageOptions} bind:value={fromStorageId} searchable placeholder="Pilih gudang..." />
      </div>
      <div>
        <label for="drq-to" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Unit / Depo Tujuan <span class="text-rose-600">*</span>
        </label>
        <M3Select id="drq-to" options={storageOptions} bind:value={toStorageId} searchable placeholder="Pilih tujuan..." />
      </div>
      <div>
        <label for="drq-date" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Tanggal <span class="text-rose-600">*</span>
        </label>
        <M3DatePicker id="drq-date" bind:value={requestDate} required />
      </div>
      <div>
        <label for="drq-prio" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Prioritas
        </label>
        <M3Select id="drq-prio" options={priorityOptions} bind:value={priority} />
      </div>
    </div>

    <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
      <div class="sm:col-span-4">
        <label for="drq-item-scope" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Filter Item per Lokasi
        </label>
        <M3Select id="drq-item-scope" size="sm" options={locationScopeOptions} bind:value={itemLocationScope} />
      </div>
      <div class="sm:col-span-4">
        <label for="drq-product-line" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Filter Lini Produk
        </label>
        <M3Select
          id="drq-product-line"
          size="sm"
          options={productLineOptions}
          bind:value={selectedProductLineId}
          searchable
          placeholder="Semua Lini Produk"
        />
      </div>
      <div class="sm:col-span-4">
        <label for="drq-notes" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Catatan Permintaan
        </label>
        <input
          id="drq-notes"
          type="text"
          bind:value={notes}
          placeholder="Misal: Permintaan rutin poli shift pagi"
          class="w-full h-8 px-3 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] focus:bg-white dark:focus:bg-[#1e1f20] focus:outline-hidden text-xs"
        />
      </div>
    </div>

    <!-- Section Header + Toggle Buttons -->
    <div>
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div>
          <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Daftar Item Diminta ({rows.length} item)
          </span>
          <p class="text-[11px] text-[#747775] dark:text-[#9aa0a6] mt-0.5">
            Klik <strong>Tambah Item</strong> atau ikon <strong>Edit</strong> pada baris tabel untuk membuka panel input item.
            {#if isLoadingScopeBalances}
              <span class="ml-1">Memuat item lokasi...</span>
            {:else}
              <span class="ml-1">&bull; <strong>{filteredStockableItems.length}</strong> pilihan sesuai filter</span>
            {/if}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <M3Button variant="outlined" size="sm" type="button" onclick={openQuickPicks}>
            <PackagePlus class="w-3.5 h-3.5" />
            <span>Quick Picks</span>
          </M3Button>
          <M3Button variant="tonal" size="sm" type="button" onclick={toggleAddLine}>
            <Plus class="w-3.5 h-3.5" />
            <span>{lineEditorOpen && editingLineIdx === null ? 'Tutup Form Item' : 'Tambah Item'}</span>
          </M3Button>
        </div>
      </div>

      <!-- Toggleable Add / Edit Item Panel -->
      {#if lineEditorOpen}
        <div class="mb-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#0b57d0]/30 dark:border-[#a8c7fa]/30 p-3.5 space-y-3 shadow-xs">
          <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
            <div class="flex items-center gap-2">
              <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
                {editingLineIdx !== null ? `Edit Item #${editingLineIdx + 1}` : 'Tambah Item Baru'}
              </span>
              {#if draftSelectedItem?.item_type}
                <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                  {draftSelectedItem.item_type}
                </span>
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

          {#if lineEditorError}
            <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
              <AlertTriangle class="w-4 h-4 shrink-0" />
              <span>{lineEditorError}</span>
            </div>
          {/if}

          <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
            <!-- M3 Trigger Box -> Modal Pickup Item -->
            <div class="sm:col-span-6">
              <label for="drq-draft-item-trigger" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                Item Katalog <span class="text-rose-600">*</span>
              </label>
              <button
                type="button"
                id="drq-draft-item-trigger"
                onclick={openSingleLookup}
                class="w-full h-10 px-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] dark:hover:border-[#a8c7fa] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:ring-2 focus:ring-[#0b57d0]/20 dark:focus:ring-[#a8c7fa]/20 text-xs font-semibold text-left flex items-center justify-between gap-2 cursor-pointer transition-all"
              >
                <div class="flex items-center gap-2 min-w-0 flex-1">
                  {#if draftSelectedItem}
                    <span class="px-2 py-0.5 rounded-md text-[10px] font-mono font-semibold bg-[#e8f0fe] dark:bg-[#1e2738] text-[#0b57d0] dark:text-[#a8c7fa] shrink-0">
                      {draftSelectedItem.code}
                    </span>
                    <span class="text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
                      {draftSelectedItem.name}
                    </span>
                    {#if draftBalance}
                      <span class="px-1.5 py-0.5 rounded-md text-[10px] font-mono font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 shrink-0">
                        {itemLocationScope === 'from'
                          ? `Asal: ${fmtQty(draftBalance.available_quantity)}`
                          : `Tujuan: ${fmtQty(draftBalance.quantity)}`}
                      </span>
                    {/if}
                  {:else}
                    <span class="text-[#747775] dark:text-[#8e918f] font-normal truncate">
                      Klik untuk cari &amp; pilih item...
                    </span>
                  {/if}
                </div>
                <Search class="w-4 h-4 text-[#747775] dark:text-[#8e918f] shrink-0" />
              </button>
            </div>

            <div class="sm:col-span-2">
              <label for="drq-draft-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                Qty Diminta <span class="text-rose-600">*</span>
              </label>
              <input
                id="drq-draft-qty"
                type="number"
                step="0.0001"
                min="0.0001"
                bind:value={lineDraft.requested_qty}
                class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono text-right"
              />
              {#if draftSelectedItem?.base_unit?.unit_name || draftSelectedItem?.base_unit_name}
                <p class="text-[11px] text-[#747775] mt-1">
                  Satuan: {draftSelectedItem.base_unit?.unit_name || draftSelectedItem.base_unit_name}
                </p>
              {/if}
            </div>

            <div class="sm:col-span-4">
              <label for="drq-draft-notes" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                Catatan Baris (Opsional)
              </label>
              <input
                id="drq-draft-notes"
                type="text"
                bind:value={lineDraft.notes}
                placeholder="Misal: kebutuhan ruangan"
                class="w-full h-10 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
              />
            </div>
          </div>

          <div class="flex items-center justify-end gap-2 pt-2.5 border-t border-[#e1e5ea] dark:border-[#353738]">
            <M3Button variant="text" size="sm" type="button" onclick={closeLineEditor}>
              Batal
            </M3Button>
            <M3Button size="sm" type="button" onclick={saveLineEditor}>
              <Check class="w-3.5 h-3.5" />
              <span>{editingLineIdx !== null ? 'Simpan Perubahan' : 'Tambahkan Item'}</span>
            </M3Button>
          </div>
        </div>
      {/if}

      <!-- Summary Table -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div
        tabindex="0"
        role="region"
        aria-label="Tabel Daftar Item Permintaan Distribusi"
        class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-72 bg-white dark:bg-[#1e1f20]"
      >
        <table class="w-full text-xs text-left border-collapse">
          <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap w-10">#</th>
              <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">Item Katalog</th>
              <th scope="col" class="px-3 py-2.5 font-semibold text-right whitespace-nowrap">Qty Diminta</th>
              <th scope="col" class="px-3 py-2.5 font-semibold text-right whitespace-nowrap">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
            {#if rows.length === 0}
              <tr>
                <td colspan="4" class="px-4 py-8 text-center text-[#747775]">
                  Belum ada item diminta. Klik <strong>Tambah Item</strong> atau <strong>Quick Picks</strong> untuk menambahkan.
                </td>
              </tr>
            {:else}
              {#each rows as row, idx (row.item_id + '-' + idx)}
                {@const selectedItem = itemMap.get(row.item_id)}
                {@const baseUnit = selectedItem?.base_unit?.unit_name || selectedItem?.base_unit_name || 'Base'}
                <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70 {editingLineIdx === idx ? 'bg-[#e8f0fe]/50 dark:bg-[#0b57d0]/15' : ''}">
                  <td class="px-3 py-2.5 font-mono text-[#747775] whitespace-nowrap">{idx + 1}</td>
                  <td class="px-3 py-2.5 min-w-[240px]">
                    <div class="flex items-center gap-1.5 flex-wrap">
                      {#if selectedItem?.code}
                        <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{selectedItem.code}</span>
                      {/if}
                      <span class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
                        {selectedItem?.name || row.item_id}
                      </span>
                      {#if selectedItem?.product_line?.name}
                        <span class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                          {selectedItem.product_line.name}
                        </span>
                      {/if}
                    </div>
                    {#if row.notes}
                      <div class="text-[11px] text-[#747775] mt-0.5">Catatan: {row.notes}</div>
                    {/if}
                  </td>
                  <td class="px-3 py-2.5 text-right whitespace-nowrap font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                    {fmtQty(row.requested_qty)}
                    <span class="font-sans font-normal text-[#444746] dark:text-[#c4c7c5] ml-1">{baseUnit}</span>
                  </td>
                  <td class="px-3 py-2.5 text-right whitespace-nowrap">
                    <div class="inline-flex items-center gap-1">
                      <button
                        type="button"
                        class="p-1.5 rounded-lg text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#e8f0fe] dark:hover:bg-[#0b57d0]/20 cursor-pointer"
                        aria-label="Edit item baris {idx + 1}"
                        onclick={() => openEditLine(idx)}
                      >
                        <Pencil class="w-3.5 h-3.5" />
                      </button>
                      <button
                        type="button"
                        class="p-1.5 rounded-lg text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/50 cursor-pointer"
                        aria-label="Hapus item baris {idx + 1}"
                        onclick={() => removeRow(idx)}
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
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" type="button" onclick={onClose}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSaving}>
      {isSaving ? 'Menyimpan...' : editing ? 'Simpan Perubahan' : 'Simpan Draft (OPEN)'}
    </M3Button>
  {/snippet}
</M3Modal>

<DistributionItemLookupModal
  isOpen={itemLookupOpen}
  mode={itemLookupMode}
  items={stockableItems}
  selectedId={lineDraft.item_id}
  existingItemIds={existingItemIdsForLookup}
  {productLineOptions}
  bind:selectedProductLineId
  bind:itemLocationScope
  {fromStorageName}
  {toStorageName}
  {scopeBalanceMap}
  isLoadingBalances={isLoadingScopeBalances}
  onSelectSingle={handleSelectSingleItem}
  onConfirmMulti={handleConfirmMultiItems}
  onClose={() => (itemLookupOpen = false)}
/>
