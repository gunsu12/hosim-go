<script lang="ts">
  import { untrack } from 'svelte';
  import { AlertTriangle, PackagePlus, Plus, Sparkles, Truck } from '@lucide/svelte';
  import {
    createDistribution,
    updateDistribution,
    listAvailableBatches,
  } from '$lib/api/inventory';
  import { getItemProductLines } from '$lib/api/catalog';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import DistributionItemLookupModal from './DistributionItemLookupModal.svelte';
  import DistributionPickLineEditor from './DistributionPickLineEditor.svelte';
  import DistributionPickTable from './DistributionPickTable.svelte';
  import {
    LOCATION_SCOPE_OPTIONS,
    buildProductLineOptions,
    createEmptyPickRow,
    fetchAllStorageBalances,
    filterStockableByScopeAndProductLine,
    fmtDistQty,
    type DistributionPickRow,
    type ItemLocationScope,
  } from './distributionHelpers';
  import type {
    AvailableBatchRecord,
    DistributionRecord,
    DistributionRequestRecord,
    StockBalanceRecord,
    StorageRecord,
  } from '$lib/types/inventory';
  import type { ItemProductLineRecord, ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    /** Diisi jika membuat distribusi dari Permintaan Distribusi (DRQ). */
    fromRequest?: DistributionRequestRecord | null;
    /** Diisi jika mengedit dokumen distribusi berstatus OPEN (picking/batch edit). */
    editing?: DistributionRecord | null;
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
    onSaved: (doc: DistributionRecord, mode: 'create' | 'edit') => void;
  }

  let {
    isOpen = false,
    fromRequest = null,
    editing = null,
    storages = [],
    catalogItems = [],
    onClose,
    onSaved,
  }: Props = $props();

  let fromStorageId = $state('');
  let toStorageId = $state('');
  let distributionDate = $state('');
  let notes = $state('');
  let rows = $state<DistributionPickRow[]>([]);

  let productLines = $state<ItemProductLineRecord[]>([]);
  let productLinesLoaded = false;
  let selectedProductLineId = $state('');
  let itemLocationScope = $state<ItemLocationScope>('from');
  let balanceCache = $state<Record<string, StockBalanceRecord[]>>({});
  let isLoadingScopeBalances = $state(false);
  let batchCache = $state<Record<string, AvailableBatchRecord[]>>({});
  let loadingBatchFor = $state<Record<string, boolean>>({});

  let lineEditorOpen = $state(false);
  let editingLineIdx = $state<number | null>(null);
  let lineDraft = $state<DistributionPickRow>(createEmptyPickRow());
  let lineEditorError = $state('');

  let itemLookupOpen = $state(false);
  let itemLookupMode = $state<'single' | 'multi'>('single');

  let isSaving = $state(false);
  let errorMsg = $state('');
  let wasOpen = false;

  const isFromRequest = $derived(Boolean(fromRequest || editing?.distribution_request_id));
  const storageOptions = $derived(
    storages
      .filter((s) => s.storage_type !== 'virtual')
      .map((s) => ({ value: s.id, label: `${s.name} (${s.storage_type})` })),
  );
  const stockableItems = $derived(
    catalogItems.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'),
  );
  const candidateItems = $derived.by(() => {
    if (!fromRequest) return stockableItems;
    const allowed = new Set(
      (fromRequest.items || [])
        .filter((it) => Number(it.remaining_qty) > 0)
        .map((it) => it.item_id),
    );
    return stockableItems.filter((i) => allowed.has(i.id));
  });
  const itemMap = $derived(new Map(stockableItems.map((i) => [i.id, i])));
  const fromStorageName = $derived(storages.find((s) => s.id === fromStorageId)?.name || '');
  const toStorageName = $derived(storages.find((s) => s.id === toStorageId)?.name || '');
  const productLineOptions = $derived(buildProductLineOptions(productLines, candidateItems));

  const scopeBalanceMap = $derived.by(() => {
    const map = new Map<string, StockBalanceRecord>();
    const targetId =
      itemLocationScope === 'from' ? fromStorageId : itemLocationScope === 'to' ? toStorageId : '';
    if (!targetId) return map;
    for (const b of balanceCache[targetId] || []) map.set(b.item_id, b);
    return map;
  });

  const filteredCandidateItems = $derived(
    filterStockableByScopeAndProductLine(
      candidateItems,
      selectedProductLineId,
      itemLocationScope,
      Boolean(itemLocationScope === 'from' ? fromStorageId : toStorageId),
      scopeBalanceMap,
    ),
  );

  const draftSelectedItem = $derived(lineDraft.item_id ? itemMap.get(lineDraft.item_id) : undefined);
  const draftBalance = $derived(
    lineDraft.item_id && itemLocationScope !== 'all' ? scopeBalanceMap.get(lineDraft.item_id) : undefined,
  );
  const draftRequestRemaining = $derived.by(() => {
    if (!fromRequest || !lineDraft.item_id) return null;
    const ri = fromRequest.items?.find((x) => x.item_id === lineDraft.item_id);
    return ri ? Number(ri.remaining_qty) : null;
  });
  const existingItemIdsForLookup = $derived(
    itemLookupMode === 'single' && editingLineIdx !== null
      ? rows.filter((_, idx) => idx !== editingLineIdx).map((r) => r.item_id)
      : rows.map((r) => r.item_id),
  );

  const cacheKey = (storageId: string, itemId: string) => `${storageId}|${itemId}`;
  const isLoadingBatchForItem = (itemId: string) => Boolean(loadingBatchFor[cacheKey(fromStorageId, itemId)]);

  function getAvailableBalance(itemId: string): string | null {
    const list = batchCache[cacheKey(fromStorageId, itemId)];
    if (!list) return null;
    return list.length === 0 ? '0' : fmtDistQty(list[0].available_balance_qty);
  }

  function getBatchOptions(itemId: string) {
    const list = batchCache[cacheKey(fromStorageId, itemId)] || [];
    return [
      { value: '', label: 'Auto FEFO (ED terdekat otomatis)' },
      ...list.map((b) => ({
        value: `${b.batch_number}|${b.expired_date}`,
        label: `${b.batch_number} • ED ${b.expired_date} (Sisa: ${fmtDistQty(b.quantity)})`,
      })),
    ];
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

  async function ensureScopeBalancesLoaded(storageId: string) {
    if (!storageId || balanceCache[storageId]) return;
    isLoadingScopeBalances = true;
    try {
      const list = await fetchAllStorageBalances(storageId);
      balanceCache = { ...balanceCache, [storageId]: list };
    } catch {
      balanceCache = { ...balanceCache, [storageId]: [] };
    } finally {
      isLoadingScopeBalances = false;
    }
  }

  async function ensureBatchesLoaded(storageId: string, itemId: string) {
    if (!storageId || !itemId) return;
    const key = cacheKey(storageId, itemId);
    if (batchCache[key] || loadingBatchFor[key]) return;
    loadingBatchFor = { ...loadingBatchFor, [key]: true };
    try {
      const list = await listAvailableBatches(storageId, itemId);
      batchCache = { ...batchCache, [key]: list };
    } catch {
      batchCache = { ...batchCache, [key]: [] };
    } finally {
      const next = { ...loadingBatchFor };
      delete next[key];
      loadingBatchFor = next;
    }
  }

  // Modal init guarded with wasOpen + untrack (AGENTS.md §5.1)
  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMsg = '';
        selectedProductLineId = '';
        balanceCache = {};
        batchCache = {};
        lineEditorOpen = false;
        editingLineIdx = null;
        lineDraft = createEmptyPickRow();
        lineEditorError = '';
        itemLookupOpen = false;
        void ensureProductLinesLoaded();

        if (editing) {
          itemLocationScope = 'all';
          fromStorageId = editing.from_storage_id;
          toStorageId = editing.to_storage_id;
          distributionDate = editing.distribution_date;
          notes = editing.notes || '';
          rows = (editing.items || []).map((it) => ({
            item_id: it.item_id,
            batch_key: `${it.batch_number}|${it.expired_date}`,
            batch_number: it.batch_number,
            expired_date: it.expired_date,
            dispatched_qty: String(Number(it.dispatched_qty)),
            notes: it.notes || '',
          }));
          rows.forEach((r) => void ensureBatchesLoaded(editing.from_storage_id, r.item_id));
        } else if (fromRequest) {
          itemLocationScope = 'all';
          fromStorageId = fromRequest.from_storage_id;
          toStorageId = fromRequest.to_storage_id;
          distributionDate = new Date().toISOString().slice(0, 10);
          notes = `Pemenuhan permintaan ${fromRequest.request_number}`;
          rows = (fromRequest.items || [])
            .filter((it) => Number(it.remaining_qty) > 0)
            .map((it) => ({
              item_id: it.item_id,
              batch_key: '',
              batch_number: '',
              expired_date: '',
              dispatched_qty: String(Number(it.remaining_qty)),
              notes: it.notes || '',
            }));
          rows.forEach((r) => void ensureBatchesLoaded(fromRequest.from_storage_id, r.item_id));
        } else {
          itemLocationScope = 'from';
          const nonVirtual = storages.filter((s) => s.storage_type !== 'virtual');
          fromStorageId = nonVirtual.find((s) => s.storage_type === 'central')?.id || nonVirtual[0]?.id || '';
          toStorageId = nonVirtual.find((s) => s.id !== fromStorageId)?.id || '';
          distributionDate = new Date().toISOString().slice(0, 10);
          notes = '';
          rows = [];
        }
      });
    }
    wasOpen = open;
  });

  // Reactive scope balance loading with untrack (AGENTS.md §5.1)
  $effect(() => {
    if (!isOpen) return;
    const scope = itemLocationScope;
    const targetId = scope === 'from' ? fromStorageId : scope === 'to' ? toStorageId : '';
    if (!targetId) return;
    untrack(() => {
      void ensureScopeBalancesLoaded(targetId);
    });
  });

  function closeLineEditor() {
    lineEditorOpen = false;
    editingLineIdx = null;
    lineDraft = createEmptyPickRow();
    lineEditorError = '';
  }

  function toggleAddLine() {
    lineEditorError = '';
    if (lineEditorOpen && editingLineIdx === null) {
      closeLineEditor();
      return;
    }
    editingLineIdx = null;
    lineDraft = createEmptyPickRow();
    lineEditorOpen = true;
  }

  function openEditLine(idx: number) {
    const row = rows[idx];
    if (!row) return;
    lineEditorError = '';
    editingLineIdx = idx;
    lineDraft = { ...row };
    lineEditorOpen = true;
    if (row.item_id && fromStorageId) void ensureBatchesLoaded(fromStorageId, row.item_id);
  }

  function handleDraftBatchChange(val: string) {
    if (!val) {
      lineDraft = { ...lineDraft, batch_key: '', batch_number: '', expired_date: '' };
    } else {
      const [bn, exp] = val.split('|');
      lineDraft = { ...lineDraft, batch_key: val, batch_number: bn || '', expired_date: exp || '' };
    }
  }

  function handleSelectSingleItem(item: ItemSummaryRecord) {
    const defaultQty =
      fromRequest?.items?.find((x) => x.item_id === item.id)?.remaining_qty ?? lineDraft.dispatched_qty;
    lineDraft = {
      ...lineDraft,
      item_id: item.id,
      batch_key: '',
      batch_number: '',
      expired_date: '',
      dispatched_qty: String(Number(defaultQty || 1)),
    };
    lineEditorError = '';
    if (fromStorageId) void ensureBatchesLoaded(fromStorageId, item.id);
  }

  function handleConfirmMultiItems(picked: ItemSummaryRecord[]) {
    const existingSet = new Set(rows.map((r) => r.item_id));
    const added: DistributionPickRow[] = [];
    for (const it of picked) {
      if (existingSet.has(it.id)) continue;
      const reqRem = fromRequest?.items?.find((x) => x.item_id === it.id)?.remaining_qty;
      added.push({
        ...createEmptyPickRow(),
        item_id: it.id,
        dispatched_qty: reqRem ? String(Number(reqRem)) : '1',
      });
      if (fromStorageId) void ensureBatchesLoaded(fromStorageId, it.id);
    }
    if (added.length > 0) rows = [...rows, ...added];
  }

  function saveLineEditor() {
    lineEditorError = '';
    if (!lineDraft.item_id) {
      lineEditorError = 'Item katalog wajib dipilih.';
      return;
    }
    const qty = Number(lineDraft.dispatched_qty);
    if (!Number.isFinite(qty) || qty <= 0) {
      lineEditorError = 'Kuantitas kirim (Qty) harus lebih besar dari nol.';
      return;
    }
    const isDuplicate = rows.some(
      (r, idx) =>
        idx !== editingLineIdx &&
        r.item_id === lineDraft.item_id &&
        r.batch_key === lineDraft.batch_key,
    );
    if (isDuplicate) {
      lineEditorError = lineDraft.batch_key
        ? `Kombinasi item dan batch ${lineDraft.batch_number} sudah ada di daftar.`
        : 'Item dengan mode Auto FEFO sudah ada di daftar. Pilih batch spesifik jika ingin split batch.';
      return;
    }
    const saved: DistributionPickRow = { ...lineDraft, notes: lineDraft.notes.trim() };
    rows =
      editingLineIdx !== null
        ? rows.map((r, i) => (i === editingLineIdx ? saved : r))
        : [...rows, saved];
    closeLineEditor();
  }

  function removeRow(idx: number) {
    if (editingLineIdx === idx) closeLineEditor();
    else if (editingLineIdx !== null && idx < editingLineIdx) editingLineIdx -= 1;
    rows = rows.filter((_, i) => i !== idx);
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (isSaving) return;
    errorMsg = '';
    if (lineEditorOpen) {
      errorMsg = 'Selesaikan atau batalkan panel tambah/edit picking terlebih dahulu sebelum menyimpan.';
      return;
    }
    if (!fromStorageId || !toStorageId || fromStorageId === toStorageId) {
      errorMsg = 'Gudang asal dan tujuan wajib diisi serta tidak boleh sama.';
      return;
    }
    const valid = rows.filter((r) => r.item_id && Number(r.dispatched_qty) > 0);
    if (valid.length === 0) {
      errorMsg = 'Minimal 1 item dengan kuantitas kirim lebih dari nol wajib ditambahkan.';
      return;
    }
    isSaving = true;
    try {
      const itemsPayload = valid.map((r) => ({
        item_id: r.item_id,
        batch_number: r.batch_number || undefined,
        expired_date: r.expired_date || undefined,
        dispatched_qty: r.dispatched_qty,
        notes: r.notes.trim() || undefined,
      }));
      const doc = editing
        ? await updateDistribution(editing.id, {
            distribution_date: distributionDate,
            notes: notes.trim() || undefined,
            items: itemsPayload,
          })
        : await createDistribution({
            distribution_request_id: fromRequest?.id,
            from_storage_id: fromStorageId,
            to_storage_id: toStorageId,
            distribution_date: distributionDate,
            notes: notes.trim() || undefined,
            items: itemsPayload,
          });
      onSaved(doc, editing ? 'edit' : 'create');
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menyimpan dokumen distribusi';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={editing ? `Edit Picking ${editing.distribution_number}` : fromRequest ? `Proses Distribusi — ${fromRequest.request_number}` : 'Distribusi Langsung (Push Gudang)'}
  subtitle="Stok akan dialokasikan dari gudang asal (FEFO otomatis atau pilih batch manual) lalu masuk ke lokasi virtual transit saat dikirim."
  size="4xl"
  icon={Truck}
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
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
      <div>
        <label for="dst-from" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Gudang Asal <span class="text-rose-600">*</span>
        </label>
        {#if isFromRequest || editing}
          <div class="h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] flex items-center font-semibold">
            {fromStorageName || fromStorageId}
          </div>
        {:else}
          <M3Select
            id="dst-from"
            options={storageOptions}
            bind:value={fromStorageId}
            searchable
            onchange={(val) => {
              batchCache = {};
              rows.forEach((r) => { if (r.item_id) void ensureBatchesLoaded(val, r.item_id); });
              if (lineDraft.item_id) {
                lineDraft = { ...lineDraft, batch_key: '', batch_number: '', expired_date: '' };
                void ensureBatchesLoaded(val, lineDraft.item_id);
              }
            }}
          />
        {/if}
      </div>
      <div>
        <label for="dst-to" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Depo / Gudang / Unit Tujuan <span class="text-rose-600">*</span>
        </label>
        {#if isFromRequest || editing}
          <div class="h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] flex items-center font-semibold">
            {toStorageName || toStorageId}
          </div>
        {:else}
          <M3Select id="dst-to" options={storageOptions} bind:value={toStorageId} searchable />
        {/if}
      </div>
      <div>
        <label for="dst-date" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Tanggal Distribusi <span class="text-rose-600">*</span>
        </label>
        <M3DatePicker id="dst-date" bind:value={distributionDate} required />
      </div>
    </div>

    <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
      <div class="sm:col-span-4">
        <label for="dst-item-scope" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Filter Item per Lokasi
        </label>
        <M3Select id="dst-item-scope" size="sm" options={LOCATION_SCOPE_OPTIONS} bind:value={itemLocationScope} />
      </div>
      <div class="sm:col-span-4">
        <label for="dst-product-line" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Filter Lini Produk
        </label>
        <M3Select id="dst-product-line" size="sm" options={productLineOptions} bind:value={selectedProductLineId} searchable placeholder="Semua Lini Produk" />
      </div>
      <div class="sm:col-span-4">
        <label for="dst-notes" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Catatan Pengiriman
        </label>
        <input id="dst-notes" type="text" bind:value={notes} placeholder="Keterangan pengiriman / picking gudang" class="w-full h-8 px-3 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] focus:bg-white dark:focus:bg-[#1e1f20] focus:outline-hidden text-xs" />
      </div>
    </div>

    <div>
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div>
          <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Daftar Item Distribusi ({rows.length} baris)
          </span>
          <p class="text-[11px] text-[#747775] dark:text-[#9aa0a6] mt-0.5 flex flex-wrap items-center gap-1.5">
            <Sparkles class="w-3.5 h-3.5 text-[#0b57d0] dark:text-[#a8c7fa] inline" />
            <span>Biarkan batch <strong>Auto FEFO</strong> untuk ED terdekat otomatis.</span>
            <span>&bull; {isLoadingScopeBalances ? 'Memuat item lokasi...' : `${filteredCandidateItems.length} pilihan sesuai filter`}</span>
          </p>
        </div>
        <div class="flex items-center gap-2">
          <M3Button variant="outlined" size="sm" type="button" onclick={() => { itemLookupMode = 'multi'; itemLookupOpen = true; }}>
            <PackagePlus class="w-3.5 h-3.5" />
            <span>Quick Picks</span>
          </M3Button>
          <M3Button variant="tonal" size="sm" type="button" onclick={toggleAddLine}>
            <Plus class="w-3.5 h-3.5" />
            <span>{lineEditorOpen && editingLineIdx === null ? 'Tutup Form Item' : 'Tambah Item'}</span>
          </M3Button>
        </div>
      </div>

      {#if lineEditorOpen}
        <DistributionPickLineEditor
          {editingLineIdx}
          bind:draft={lineDraft}
          selectedItem={draftSelectedItem}
          {draftBalance}
          {itemLocationScope}
          requestRemaining={draftRequestRemaining}
          batchOptions={getBatchOptions(lineDraft.item_id)}
          availableBalanceLabel={lineDraft.item_id ? getAvailableBalance(lineDraft.item_id) : null}
          isLoadingBatch={isLoadingBatchForItem(lineDraft.item_id)}
          errorMsg={lineEditorError}
          onOpenItemLookup={() => { itemLookupMode = 'single'; itemLookupOpen = true; }}
          onBatchChange={handleDraftBatchChange}
          onSave={saveLineEditor}
          onCancel={closeLineEditor}
        />
      {/if}

      <DistributionPickTable
        {rows}
        {editingLineIdx}
        {itemMap}
        {getAvailableBalance}
        isLoadingBatch={isLoadingBatchForItem}
        onEditRow={openEditLine}
        onRemoveRow={removeRow}
      />
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" type="button" onclick={onClose}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSaving}>
      {isSaving ? 'Menyimpan...' : editing ? 'Simpan Picking' : 'Simpan Draft Distribusi (OPEN)'}
    </M3Button>
  {/snippet}
</M3Modal>

<DistributionItemLookupModal
  isOpen={itemLookupOpen}
  mode={itemLookupMode}
  items={candidateItems}
  selectedId={lineDraft.item_id}
  existingItemIds={existingItemIdsForLookup}
  allowDuplicateSelection={true}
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
