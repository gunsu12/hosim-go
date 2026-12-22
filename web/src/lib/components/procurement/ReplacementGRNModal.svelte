<script lang="ts">
  import { PackagePlus, AlertTriangle, Plus, Trash2 } from '@lucide/svelte';
  import { createReplacementGRN, postGoodsReceipt } from '$lib/api/procurement';
  import { getItemById } from '$lib/api/catalog';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import { localTodayISO, createIdempotencyKey, formatIDR } from './utils';
  import type { ReturnRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    returnDoc: ReturnRecord | null;
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
    onSuccess: (msg: string) => void;
  }

  let {
    isOpen,
    returnDoc,
    storages,
    catalogItems,
    onClose,
    onSuccess,
  }: Props = $props();

  let storageId = $state('');
  let deliveryNoteNumber = $state('');
  let receivedDate = $state(localTodayISO());
  let notes = $state('');
  let autoPost = $state(true);
  let isSaving = $state(false);
  let errorMsg = $state('');
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});
  let items = $state<
    Array<{
      item_id: string;
      unit_id: string;
      received_qty: string;
      unit_price: string;
      batch_number: string;
      expired_date: string;
    }>
  >([]);

  const stockItems = $derived(
    catalogItems.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'),
  );
  const storageOptions = $derived(
    storages.map((s) => ({ value: s.id, label: s.name })),
  );
  const itemOptions = $derived(
    stockItems.map((it) => ({ value: it.id, label: `${it.code} — ${it.name}` })),
  );
  const totalEstimate = $derived(
    items.reduce((sum, row) => sum + Number(row.received_qty || 0) * Number(row.unit_price || 0), 0),
  );
  const remainingTarget = $derived(Number(returnDoc?.remaining_replacement_amount ?? returnDoc?.total_amount ?? 0));

  async function ensureUnits(itemId: string): Promise<ItemUnitRecord[]> {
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

  async function onItemChange(idx: number, nextItemId: string) {
    items[idx].item_id = nextItemId;
    const units = await ensureUnits(nextItemId);
    const preferred = units.find((u) => u.is_purchase_unit) || units.find((u) => u.is_base_unit) || units[0];
    items[idx].unit_id = preferred?.id || '';
  }

  $effect(() => {
    if (isOpen && returnDoc) {
      errorMsg = '';
      storageId = returnDoc.storage_id || storages[0]?.id || '';
      deliveryNoteNumber = '';
      receivedDate = localTodayISO();
      notes = `Pengganti retur ${returnDoc.return_number}`;
      autoPost = true;
      const srcItems = returnDoc.items || [];
      items = srcItems.map((it) => ({
        item_id: it.item_id,
        unit_id: it.unit_id || '',
        received_qty: String(Number(it.return_qty)),
        unit_price: String(
          Number(it.return_qty) > 0
            ? Math.round((Number(it.line_total || 0) / Number(it.return_qty)) * 100) / 100
            : 0,
        ),
        batch_number: '',
        expired_date: '',
      }));
      if (items.length === 0) {
        items = [{ item_id: '', unit_id: '', received_qty: '1', unit_price: '0', batch_number: '', expired_date: '' }];
      }
      void Promise.all(items.map((it) => ensureUnits(it.item_id)));
    }
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!returnDoc || isSaving) return;
    if (!storageId || !deliveryNoteNumber.trim()) {
      errorMsg = 'Gudang penerima dan nomor surat jalan wajib diisi.';
      return;
    }
    if (totalEstimate > remainingTarget + 0.01) {
      errorMsg = `Nilai barang pengganti (${formatIDR(totalEstimate)}) melebihi sisa nilai retur (${formatIDR(remainingTarget)}).`;
      return;
    }
    isSaving = true;
    errorMsg = '';
    try {
      const draft = await createReplacementGRN({
        purchase_return_id: returnDoc.id,
        storage_id: storageId,
        delivery_note_number: deliveryNoteNumber.trim(),
        received_date: receivedDate,
        notes: notes.trim() || undefined,
        items: items.map((it) => ({
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          received_qty: it.received_qty,
          unit_price: it.unit_price || '0',
          batch_number: it.batch_number.trim(),
          expired_date: it.expired_date,
        })),
      });
      if (autoPost) {
        await postGoodsReceipt(draft.id, createIdempotencyKey(`grn-rep-${draft.id}`));
        onSuccess(`Barang pengganti ${draft.grn_number} berhasil diterima & diposting.`);
      } else {
        onSuccess(`Draf GRN barang pengganti ${draft.grn_number} berhasil dibuat.`);
      }
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memproses penerimaan barang pengganti';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={returnDoc ? `Terima Barang Pengganti (${returnDoc.return_number})` : 'Terima Barang Pengganti'}
  subtitle={returnDoc ? `Sisa nilai penggantian: ${formatIDR(remainingTarget)}` : ''}
  size="3xl"
  icon={PackagePlus}
  onsubmit={handleSubmit}
  {onClose}
>
  {#if errorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
      <div>
        <M3Select id="rep-storage" label="Gudang Penerima" bind:value={storageId} options={storageOptions} required size="sm" />
      </div>
      <div>
        <label for="rep-sj" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">
          No. Surat Jalan Pengganti <span class="text-rose-500">*</span>
        </label>
        <input
          id="rep-sj"
          type="text"
          bind:value={deliveryNoteNumber}
          required
          placeholder="SJ-REPLACE-001"
          class="w-full h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] focus:bg-white dark:focus:bg-[#1e1f20] text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>
      <div>
        <label for="rep-date" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">
          Tgl Terima <span class="text-rose-500">*</span>
        </label>
        <M3DatePicker id="rep-date" bind:value={receivedDate} required />
      </div>
    </div>

    <div class="space-y-2.5">
      <div class="flex items-center justify-between">
        <span class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Baris Barang Pengganti (Batch &amp; ED Baru)</span>
        <M3Button
          variant="tonal"
          size="sm"
          onclick={() => (items = [...items, { item_id: '', unit_id: '', received_qty: '1', unit_price: '0', batch_number: '', expired_date: '' }])}
        >
          <Plus class="w-3.5 h-3.5" /><span>Tambah Baris</span>
        </M3Button>
      </div>

      {#each items as row, idx (idx)}
        {@const units = unitsByItem[row.item_id] || []}
        <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3 space-y-2.5">
          <div class="flex items-center justify-between">
            <span class="text-[11px] font-bold text-[#0b57d0] dark:text-[#a8c7fa]">Item Pengganti #{idx + 1}</span>
            {#if items.length > 1}
              <button
                type="button"
                onclick={() => (items = items.filter((_, i) => i !== idx))}
                class="text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 px-2 py-1 rounded-lg text-[11px] inline-flex items-center gap-1 cursor-pointer"
              >
                <Trash2 class="w-3.5 h-3.5" /><span>Hapus</span>
              </button>
            {/if}
          </div>
          <div class="grid grid-cols-1 sm:grid-cols-12 gap-2.5">
            <div class="sm:col-span-7">
              <M3Select
                label="Item Stok"
                value={row.item_id}
                options={itemOptions}
                searchable
                size="sm"
                onchange={(v) => onItemChange(idx, v)}
              />
            </div>
            <div class="sm:col-span-5">
              <M3Select
                label="Satuan"
                bind:value={row.unit_id}
                options={units.map((u) => ({ value: u.id, label: Number(u.conversion_factor) > 1 ? `${u.unit_name} (x${u.conversion_factor})` : u.unit_name }))}
                placeholder="Default"
                size="sm"
              />
            </div>
            <div class="sm:col-span-3">
              <label for="rep-qty-{idx}" class="block text-[11px] font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Qty *</label>
              <input id="rep-qty-{idx}" type="number" step="0.0001" min="0.0001" bind:value={row.received_qty} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
            </div>
            <div class="sm:col-span-3">
              <label for="rep-price-{idx}" class="block text-[11px] font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Nilai Satuan (Rp) *</label>
              <input id="rep-price-{idx}" type="number" step="0.01" min="0" bind:value={row.unit_price} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
            </div>
            <div class="sm:col-span-3">
              <label for="rep-batch-{idx}" class="block text-[11px] font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Batch Baru *</label>
              <input id="rep-batch-{idx}" type="text" bind:value={row.batch_number} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
            </div>
            <div class="sm:col-span-3">
              <label for="rep-ed-{idx}" class="block text-[11px] font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">ED Baru *</label>
              <M3DatePicker id="rep-ed-{idx}" bind:value={row.expired_date} required />
            </div>
          </div>
        </div>
      {/each}
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[#e1e5ea] dark:border-[#353738]">
      <label class="inline-flex items-center gap-2 text-xs text-[#444746] dark:text-[#c4c7c5] cursor-pointer">
        <button
          type="button"
          onclick={() => (autoPost = !autoPost)}
          aria-pressed={autoPost}
          class="w-4 h-4 rounded border flex items-center justify-center cursor-pointer {autoPost ? 'bg-[#0b57d0] border-[#0b57d0] text-white' : 'border-[#b0b8c4] dark:border-[#5f6368] bg-white dark:bg-[#1e1f20]'}"
        >
          {#if autoPost}<span class="text-[10px] font-bold">✓</span>{/if}
        </button>
        <span>Langsung Post GRN pengganti ke stok &amp; jurnal penutup (1139)</span>
      </label>
      <div class="text-right">
        <span class="text-[11px] text-[#747775]">Total Nilai Pengganti:</span>
        <span class="ml-1.5 font-mono font-bold {totalEstimate > remainingTarget + 0.01 ? 'text-rose-600' : 'text-[#0b57d0] dark:text-[#a8c7fa]'}">
          {formatIDR(totalEstimate)}
        </span>
      </div>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSaving}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>{isSaving ? 'Memproses...' : 'Simpan Penerimaan Pengganti'}</M3Button>
  {/snippet}
</M3Modal>
