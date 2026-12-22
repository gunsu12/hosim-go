<script lang="ts">
  import {
    PackageCheck,
    Search,
    X,
    AlertTriangle,
    Loader2,
    Plus,
    Trash2,
  } from '@lucide/svelte';
  import {
    createGoodsReceipt,
    updateGoodsReceipt,
    getPurchaseOrderById,
  } from '$lib/api/procurement';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import POLookupModal from './POLookupModal.svelte';
  import StorageLookupModal from './StorageLookupModal.svelte';
  import {
    localTodayISO,
    DEFAULT_GRIR_COA,
    formatIDR as fmtIDR,
  } from './utils';
  import type { GRNItemRecord, GRNRecord, PORecord, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface GRNBatchSplit {
    key: string;
    received_qty: string;
    batch_number: string;
    expired_date: string;
    serial_number: string;
  }

  interface GRNFormLine {
    include: boolean;
    po_item_id: string;
    item_id: string;
    item_type: string;
    unit_name: string;
    ordered_qty: number;
    po_received_qty: number;
    remaining_qty: number;
    batches: GRNBatchSplit[];
  }

  interface Props {
    isOpen: boolean;
    editingGRN?: GRNRecord | null;
    suppliers?: SupplierRecord[];
    storages?: StorageRecord[];
    catalogItems?: ItemSummaryRecord[];
    onSaved: (message: string, saved?: GRNRecord) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    editingGRN = null,
    suppliers = [],
    storages = [],
    catalogItems = [],
    onSaved,
    onClose,
  }: Props = $props();

  const isEditMode = $derived(Boolean(editingGRN));

  let formPOId = $state('');
  let selectedPO = $state<PORecord | null>(null);
  let formStorageId = $state('');
  let selectedStorage = $state<StorageRecord | null>(null);
  let formDeliveryNote = $state('');
  let formReceivedDate = $state(localTodayISO());
  let formGRIRCOA = $state(DEFAULT_GRIR_COA);
  let formNotes = $state('');
  let formLines = $state<GRNFormLine[]>([]);

  let poLookupOpen = $state(false);
  let storageLookupOpen = $state(false);
  let isLoadingPOItems = $state(false);
  let isSaving = $state(false);
  let errorMsg = $state('');

  let poLoadSeq = 0;
  let batchKeySeq = 0;
  let wasOpen = false;

  function nextBatchKey(): string {
    batchKeySeq += 1;
    return `b-${batchKeySeq}`;
  }

  function roundQty(n: number): number {
    return Math.round(n * 10000) / 10000;
  }

  function lineTotalQty(line: GRNFormLine): number {
    let sum = 0;
    for (const b of line.batches) {
      const q = Number(b.received_qty);
      if (Number.isFinite(q) && q > 0) sum += q;
    }
    return roundQty(sum);
  }

  function addBatchRow(lineIdx: number) {
    const line = formLines[lineIdx];
    if (!line || line.item_type === 'ASSET') return;
    const rem = roundQty(Math.max(0, line.remaining_qty - lineTotalQty(line)));
    line.batches = [
      ...line.batches,
      {
        key: nextBatchKey(),
        received_qty: rem > 0 ? String(rem) : '',
        batch_number: '',
        expired_date: '',
        serial_number: '',
      },
    ];
  }

  function removeBatchRow(lineIdx: number, batchKey: string) {
    const line = formLines[lineIdx];
    if (!line || line.batches.length <= 1) return;
    line.batches = line.batches.filter((b) => b.key !== batchKey);
  }

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const includedCount = $derived(formLines.filter((l) => l.include).length);

  function resetForm() {
    poLoadSeq++;
    errorMsg = '';
    isLoadingPOItems = false;
    isSaving = false;
    formPOId = '';
    selectedPO = null;
    const defaultStorage = storages[0] ?? null;
    formStorageId = defaultStorage?.id || '';
    selectedStorage = defaultStorage;
    formDeliveryNote = '';
    formReceivedDate = localTodayISO();
    formGRIRCOA = DEFAULT_GRIR_COA;
    formNotes = '';
    formLines = [];
    poLookupOpen = false;
    storageLookupOpen = false;
  }

  async function hydrateEditForm(grn: GRNRecord) {
    poLoadSeq++;
    const seq = poLoadSeq;
    errorMsg = '';
    isSaving = false;
    poLookupOpen = false;
    storageLookupOpen = false;
    formPOId = grn.purchase_order_id || '';
    selectedPO = null;
    formStorageId = grn.storage_id || '';
    selectedStorage = formStorageId ? (storageMap.get(formStorageId) ?? null) : null;
    formDeliveryNote = grn.delivery_note_number || '';
    formReceivedDate = grn.received_date || localTodayISO();
    formGRIRCOA = grn.gr_ir_coa_code || DEFAULT_GRIR_COA;
    formNotes = grn.notes || '';
    formLines = [];

    if (!grn.purchase_order_id) {
      errorMsg = 'Draf GRN ini tidak memiliki referensi Purchase Order.';
      return;
    }

    isLoadingPOItems = true;
    try {
      const fullPO = await getPurchaseOrderById(grn.purchase_order_id);
      if (seq !== poLoadSeq) return;
      selectedPO = fullPO;
      const existingByPOItem = new Map<string, GRNItemRecord[]>();
      for (const it of grn.items || []) {
        if (!it.po_item_id) continue;
        const list = existingByPOItem.get(it.po_item_id) ?? [];
        list.push(it);
        existingByPOItem.set(it.po_item_id, list);
      }
      const nextLines: GRNFormLine[] = [];
      for (const poIt of fullPO.items || []) {
        const exList = existingByPOItem.get(poIt.id) ?? [];
        const rem = Number(poIt.remaining_qty);
        if (exList.length === 0 && rem <= 0) continue;
        const cat = itemMap.get(poIt.item_id);
        const firstEx = exList[0];
        nextLines.push({
          include: exList.length > 0,
          po_item_id: poIt.id,
          item_id: poIt.item_id,
          item_type: firstEx?.item_type || cat?.item_type || 'MEDICATION',
          unit_name: firstEx?.unit_name || poIt.unit_name,
          ordered_qty: Number(poIt.ordered_qty),
          po_received_qty: Number(poIt.received_qty || 0),
          remaining_qty: rem,
          batches:
            exList.length > 0
              ? exList.map((ex) => ({
                  key: nextBatchKey(),
                  received_qty: String(Number(ex.received_qty)),
                  batch_number: ex.batch_number || '',
                  expired_date: ex.expired_date || '',
                  serial_number: ex.serial_number || '',
                }))
              : [
                  {
                    key: nextBatchKey(),
                    received_qty: String(rem),
                    batch_number: '',
                    expired_date: '',
                    serial_number: '',
                  },
                ],
        });
      }
      formLines = nextLines;
    } catch (err) {
      if (seq !== poLoadSeq) return;
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat item Purchase Order untuk diedit';
    } finally {
      if (seq === poLoadSeq) {
        isLoadingPOItems = false;
      }
    }
  }

  $effect(() => {
    if (isOpen && !wasOpen) {
      if (editingGRN) {
        void hydrateEditForm(editingGRN);
      } else {
        resetForm();
      }
    }
    wasOpen = isOpen;
  });

  function handleCloseModal() {
    poLoadSeq++;
    isLoadingPOItems = false;
    poLookupOpen = false;
    storageLookupOpen = false;
    onClose();
  }

  async function handleSelectPO(po: PORecord) {
    poLookupOpen = false;
    formPOId = po.id;
    selectedPO = po;
    errorMsg = '';
    isLoadingPOItems = true;
    const seq = ++poLoadSeq;
    try {
      const fullPO = await getPurchaseOrderById(po.id);
      if (seq !== poLoadSeq) return;
      selectedPO = fullPO;
      if (fullPO.target_storage_id) {
        formStorageId = fullPO.target_storage_id;
        selectedStorage = storageMap.get(fullPO.target_storage_id) ?? null;
      }
      const nextLines = (fullPO.items || [])
        .filter((it) => Number(it.remaining_qty) > 0)
        .map((it) => {
          const cat = itemMap.get(it.item_id);
          return {
            include: true,
            po_item_id: it.id,
            item_id: it.item_id,
            item_type: cat?.item_type || 'MEDICATION',
            unit_name: it.unit_name,
            ordered_qty: Number(it.ordered_qty),
            po_received_qty: Number(it.received_qty || 0),
            remaining_qty: Number(it.remaining_qty),
            batches: [
              {
                key: nextBatchKey(),
                received_qty: String(Number(it.remaining_qty)),
                batch_number: '',
                expired_date: '',
                serial_number: '',
              },
            ],
          };
        });
      formLines = nextLines;
      if (nextLines.length === 0) {
        errorMsg = `PO ${fullPO.po_number} tidak memiliki sisa item yang belum diterima.`;
      }
    } catch (err) {
      if (seq !== poLoadSeq) return;
      formLines = [];
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat item Purchase Order';
    } finally {
      if (seq === poLoadSeq) {
        isLoadingPOItems = false;
      }
    }
  }

  function clearPOSelection() {
    poLoadSeq++;
    isLoadingPOItems = false;
    formPOId = '';
    selectedPO = null;
    formLines = [];
    if (errorMsg) errorMsg = '';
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

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    if (!formPOId) {
      errorMsg = 'Purchase Order (ISSUED / PARTIALLY_RECEIVED) wajib dipilih.';
      return;
    }
    if (!formDeliveryNote.trim()) {
      errorMsg = 'No. Surat Jalan PBF wajib diisi.';
      return;
    }
    if (!formReceivedDate) {
      errorMsg = 'Tanggal terima wajib diisi.';
      return;
    }
    const chosen = formLines.filter((l) => l.include);
    if (chosen.length === 0) {
      errorMsg = 'Pilih minimal 1 baris barang yang diterima.';
      return;
    }
    const payloadItems: Array<{
      po_item_id: string;
      received_qty: string;
      batch_number?: string;
      expired_date?: string;
      serial_number?: string;
    }> = [];
    for (const line of chosen) {
      const itemLabel = itemMap.get(line.item_id)?.name || line.item_id;
      let totalQty = 0;
      const seenBatchKeys = new Set<string>();
      for (let bIdx = 0; bIdx < line.batches.length; bIdx++) {
        const b = line.batches[bIdx];
        const qty = Number(b.received_qty);
        if (!Number.isFinite(qty) || qty <= 0) {
          errorMsg = `Qty diterima untuk "${itemLabel}" (Batch #${bIdx + 1}) harus lebih dari 0.`;
          return;
        }
        totalQty += qty;
        if (line.item_type !== 'ASSET') {
          const batchNo = b.batch_number.trim();
          if (!batchNo) {
            errorMsg = `Nomor batch pabrikan wajib diisi untuk "${itemLabel}" (Batch #${bIdx + 1}).`;
            return;
          }
          if (!b.expired_date) {
            errorMsg = `Tanggal kedaluwarsa (ED) wajib diisi untuk "${itemLabel}" (Batch #${bIdx + 1}).`;
            return;
          }
          const dupKey = `${batchNo.toLowerCase()}||${b.expired_date}`;
          if (seenBatchKeys.has(dupKey)) {
            errorMsg = `Duplikasi Batch "${batchNo}" & ED "${b.expired_date}" pada item "${itemLabel}".`;
            return;
          }
          seenBatchKeys.add(dupKey);
        }
        payloadItems.push({
          po_item_id: line.po_item_id,
          received_qty: b.received_qty,
          batch_number: b.batch_number.trim() || undefined,
          expired_date: b.expired_date || undefined,
          serial_number: b.serial_number.trim() || undefined,
        });
      }
      if (roundQty(totalQty) > line.remaining_qty + 1e-6) {
        errorMsg = `Total qty diterima untuk "${itemLabel}" (${roundQty(totalQty)} ${line.unit_name}) melebihi sisa PO (${line.remaining_qty} ${line.unit_name}).`;
        return;
      }
    }
    if (payloadItems.length > 200) {
      errorMsg = 'Maksimal 200 baris item/batch per dokumen GRN.';
      return;
    }
    isSaving = true;
    errorMsg = '';
    try {
      const commonPayload = {
        storage_id: formStorageId || undefined,
        delivery_note_number: formDeliveryNote.trim(),
        received_date: formReceivedDate,
        gr_ir_coa_code: formGRIRCOA.trim() || DEFAULT_GRIR_COA,
        notes: formNotes.trim() || undefined,
        items: payloadItems,
      };
      if (editingGRN) {
        const updated = await updateGoodsReceipt(editingGRN.id, commonPayload);
        onSaved(`Draf GRN ${updated.grn_number} berhasil diperbarui.`, updated);
      } else {
        const created = await createGoodsReceipt({
          purchase_order_id: formPOId,
          ...commonPayload,
        });
        onSaved('Draf GRN berhasil dibuat. Silakan tinjau dan klik Post GRN untuk masuk stok & jurnal.', created);
      }
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : (editingGRN ? 'Gagal memperbarui draf GRN' : 'Gagal membuat draf GRN');
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={editingGRN ? `Ubah Draf GRN ${editingGRN.grn_number}` : 'Buat Draf Penerimaan Barang (GRN)'}
  subtitle={editingGRN ? 'Perbarui akun GR-IR, gudang, surat jalan, tanggal, atau rincian batch item draf.' : 'Pilih PO siap terima, verifikasi qty & batch/ED, lalu simpan draf GRN.'}
  size="4xl"
  icon={PackageCheck}
  closeOnEscape={!poLookupOpen && !storageLookupOpen}
  onsubmit={handleCreate}
  onClose={handleCloseModal}
>
  {#if errorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <!-- 1. Purchase Order (Lookup Modal) -->
      <div>
        <label for="grn-po-lookup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
          Purchase Order (ISSUED / PARTIAL) <span class="text-rose-600">*</span>
        </label>
        <div class="flex items-center gap-1.5">
          <button
            id="grn-po-lookup"
            type="button"
            onclick={() => (poLookupOpen = true)}
            disabled={isEditMode || isLoadingPOItems}
            class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
          >
            <span class="truncate {selectedPO ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]' : 'text-[#747775]'}">
              {#if isLoadingPOItems}
                Memuat item PO...
              {:else if selectedPO}
                <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{selectedPO.po_number}</span>
                — {supplierMap.get(selectedPO.supplier_id)?.name || selectedPO.supplier_id}
              {:else if formPOId}
                {formPOId}
              {:else}
                Cari &amp; pilih PO siap terima...
              {/if}
            </span>
            <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
          </button>
          {#if formPOId && !isEditMode && !isLoadingPOItems}
            <button
              type="button"
              onclick={clearPOSelection}
              title="Kosongkan pilihan PO"
              aria-label="Kosongkan pilihan PO"
              class="h-9 w-9 shrink-0 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          {/if}
        </div>
        {#if selectedPO}
          <p class="text-[11px] text-[#747775] mt-1 truncate">
            {selectedPO.status} • Tgl: {selectedPO.order_date} • Total: {fmtIDR(selectedPO.total_amount)}
          </p>
        {/if}
      </div>

      <!-- 2. Gudang Penerima (Lookup Modal) -->
      <div>
        <label for="grn-store-lookup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
          Gudang Penerima (Non-Virtual)
        </label>
        <div class="flex items-center gap-1.5">
          <button
            id="grn-store-lookup"
            type="button"
            onclick={() => (storageLookupOpen = true)}
            class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors"
          >
            <span class="truncate {selectedStorage || formStorageId ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]' : 'text-[#747775]'}">
              {#if selectedStorage}
                {selectedStorage.name}
              {:else if formStorageId}
                {storageMap.get(formStorageId)?.name || formStorageId}
              {:else}
                Cari &amp; pilih gudang penerima...
              {/if}
            </span>
            <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
          </button>
          {#if formStorageId}
            <button
              type="button"
              onclick={clearStorageSelection}
              title="Kosongkan gudang penerima"
              aria-label="Kosongkan gudang penerima"
              class="h-9 w-9 shrink-0 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          {/if}
        </div>
        {#if selectedStorage || (formStorageId && storageMap.get(formStorageId))}
          {@const st = selectedStorage || storageMap.get(formStorageId)}
          {#if st}
            <p class="text-[11px] text-[#747775] mt-1 truncate">
              Tipe: {st.storage_type}{st.location ? ` • ${st.location}` : ''}
            </p>
          {/if}
        {/if}
      </div>

      <!-- 3. No. Surat Jalan PBF -->
      <div>
        <label for="grn-sj" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
          No. Surat Jalan PBF <span class="text-rose-600">*</span>
        </label>
        <input
          id="grn-sj"
          type="text"
          bind:value={formDeliveryNote}
          required
          placeholder="SJ/PBF/..."
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>

      <!-- 4. Tanggal Terima -->
      <div>
        <label for="grn-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
          Tanggal Terima <span class="text-rose-600">*</span>
        </label>
        <M3DatePicker
          id="grn-date"
          bind:value={formReceivedDate}
          required
          placeholder="Pilih tanggal terima"
        />
      </div>

      <!-- 5. Akun Penampung GR-IR -->
      <div class="sm:col-span-2">
        <CoaLookupInput
          id="grn-coa"
          label="Akun Penampung GR-IR"
          bind:value={formGRIRCOA}
          preferredType="LIABILITY"
          allowManual={false}
          required
          helperText="Default standar RS: 2119 (Hutang Penerimaan Barang Belum Difakturkan)."
        />
      </div>
    </div>

    {#if isLoadingPOItems}
      <div class="py-8 flex items-center justify-center gap-2 text-[#747775]">
        <Loader2 class="w-4 h-4 animate-spin" />
        <span>Memuat daftar item Purchase Order...</span>
      </div>
    {:else if formLines.length > 0}
      <div>
        <div class="mb-3">
          <div class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Baris Item Diterima ({includedCount} dari {formLines.length} item dipilih)
          </div>
          <p class="text-[11px] text-[#747775] mt-0.5">
            Centang item yang diterima fisik. Nomor Batch &amp; Tanggal Kedaluwarsa wajib diisi untuk Obat/BMHP.
          </p>
        </div>

        <div class="space-y-3">
          {#each formLines as line, idx (line.po_item_id)}
            {@const totalInput = lineTotalQty(line)}
            {@const isOver = totalInput > line.remaining_qty + 1e-6}
            {@const isExact = line.include && Math.abs(totalInput - line.remaining_qty) <= 1e-6}
            <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border {isOver && line.include ? 'border-rose-400 dark:border-rose-700' : 'border-[#e1e5ea] dark:border-[#353738]'} p-3.5 space-y-3 transition-opacity {!line.include ? 'opacity-60' : ''}">
              <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
                <label for="grn-line-{idx}-inc" class="inline-flex items-center gap-2.5 cursor-pointer min-w-0">
                  <input id="grn-line-{idx}-inc" type="checkbox" bind:checked={line.include} class="rounded border-[#e1e5ea] dark:border-[#353738]" />
                  <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
                    {itemMap.get(line.item_id)?.name || line.item_id}
                  </span>
                  <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                    {line.item_type}
                  </span>
                </label>
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#e3e3e3]">
                    Qty PO: {line.ordered_qty} {line.unit_name}
                  </span>
                  {#if line.po_received_qty > 0}
                    <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-50 text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300">
                      Sudah Diterima: {line.po_received_qty} {line.unit_name}
                    </span>
                  {/if}
                  <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
                    Sisa PO: {line.remaining_qty} {line.unit_name}
                  </span>
                  {#if line.include}
                    <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold font-mono {isOver ? 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300' : isExact ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300' : 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300'}">
                      Total Input: {totalInput} / {line.remaining_qty}
                    </span>
                  {/if}
                </div>
              </div>

              <div class="space-y-2.5">
                {#each line.batches as batch, bIdx (batch.key)}
                  <div class="{line.batches.length > 1 ? 'p-2.5 rounded-xl bg-white/70 dark:bg-[#1e1f20]/60 border border-[#e1e5ea]/80 dark:border-[#353738]' : ''} space-y-2">
                    {#if line.item_type !== 'ASSET' && line.batches.length > 1}
                      <div class="flex items-center justify-between">
                        <span class="text-[11px] font-bold text-[#0b57d0] dark:text-[#a8c7fa]">Batch #{bIdx + 1}</span>
                        <button
                          type="button"
                          disabled={!line.include}
                          onclick={() => removeBatchRow(idx, batch.key)}
                          class="inline-flex items-center gap-1 px-2 py-0.5 rounded-lg text-[11px] font-semibold text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 cursor-pointer disabled:opacity-40"
                        >
                          <Trash2 class="w-3 h-3" /><span>Hapus</span>
                        </button>
                      </div>
                    {/if}

                    <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
                      <div class="sm:col-span-4">
                        <label for="grn-line-{idx}-b-{bIdx}-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                          Qty Diterima ({line.unit_name}) <span class="text-rose-600">*</span>
                        </label>
                        <input
                          id="grn-line-{idx}-b-{bIdx}-qty"
                          type="number"
                          step="0.0001"
                          min="0.0001"
                          max={line.remaining_qty}
                          bind:value={batch.received_qty}
                          required={line.include}
                          disabled={!line.include}
                          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                        />
                      </div>

                      {#if line.item_type === 'ASSET'}
                        <div class="sm:col-span-8">
                          <label for="grn-line-{idx}-b-{bIdx}-sn" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                            Nomor Seri / Serial Number Aset (Opsional)
                          </label>
                          <input
                            id="grn-line-{idx}-b-{bIdx}-sn"
                            type="text"
                            bind:value={batch.serial_number}
                            disabled={!line.include}
                            placeholder="Masukkan serial number aset jika ada"
                            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] disabled:opacity-50"
                          />
                        </div>
                      {:else}
                        <div class="sm:col-span-4">
                          <label for="grn-line-{idx}-b-{bIdx}-batch" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                            Nomor Batch Pabrikan <span class="text-rose-600">*</span>
                          </label>
                          <input
                            id="grn-line-{idx}-b-{bIdx}-batch"
                            type="text"
                            bind:value={batch.batch_number}
                            required={line.include}
                            disabled={!line.include}
                            placeholder="Misal: B202601A"
                            class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                          />
                        </div>
                        <div class="sm:col-span-4">
                          <label for="grn-line-{idx}-b-{bIdx}-ed" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                            Tanggal Kedaluwarsa (ED) <span class="text-rose-600">*</span>
                          </label>
                          <M3DatePicker
                            id="grn-line-{idx}-b-{bIdx}-ed"
                            bind:value={batch.expired_date}
                            required={line.include}
                            disabled={!line.include}
                            placeholder="Pilih tgl ED"
                          />
                        </div>
                      {/if}
                    </div>
                  </div>
                {/each}
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                <p class="text-[11px] {isOver && line.include ? 'text-rose-600 dark:text-rose-400 font-semibold' : 'text-[#747775]'}">
                  Qty PO: {line.ordered_qty} • Sisa PO: {line.remaining_qty} {line.unit_name}{#if isOver && line.include} — Melebihi sisa PO!{/if}
                </p>
                {#if line.item_type !== 'ASSET'}
                  <M3Button variant="tonal" size="sm" disabled={!line.include} onclick={() => addBatchRow(idx)}>
                    <Plus class="w-3.5 h-3.5" />
                    <span>Tambah Batch</span>
                  </M3Button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <div>
      <label for="grn-notes" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
        Catatan GRN (Opsional)
      </label>
      <textarea
        id="grn-notes"
        rows="2"
        bind:value={formNotes}
        placeholder="Catatan kondisi barang, suhu pengiriman, atau keterangan BAST..."
        class="w-full p-2.5 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
      ></textarea>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={handleCloseModal} disabled={isSaving}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving || isLoadingPOItems || formLines.length === 0}>
      {isSaving ? 'Menyimpan...' : (isEditMode ? 'Simpan Perubahan Draf' : 'Simpan Draf GRN')}
    </M3Button>
  {/snippet}
</M3Modal>

<POLookupModal
  isOpen={poLookupOpen}
  selectedId={formPOId}
  {suppliers}
  {storages}
  onSelect={handleSelectPO}
  onClose={() => (poLookupOpen = false)}
/>

<StorageLookupModal
  isOpen={storageLookupOpen}
  selectedId={formStorageId}
  excludeVirtual={true}
  onSelect={handleSelectStorage}
  onClose={() => (storageLookupOpen = false)}
/>
