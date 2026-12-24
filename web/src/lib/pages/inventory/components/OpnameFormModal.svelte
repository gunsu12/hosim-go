<script lang="ts">
  import { ClipboardList, Plus, Trash2, AlertTriangle, Save } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import { createStockOpname, updateStockOpname } from '$lib/api/inventory';
  import type { OpnameRecord, OpnameType, StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    editing?: OpnameRecord | null;
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
    onSuccess: (msg: string) => void;
  }

  let { isOpen = false, editing = null, storages = [], catalogItems = [], onClose, onSuccess }: Props = $props();

  const typeOptions = [
    { value: 'STOCK_OPNAME', label: 'Stock Opname (Surplus / Defisit)' },
    { value: 'OPENING_STOCK', label: 'Input Saldo Awal Stok' },
    { value: 'EXPIRED_WRITEOFF', label: 'Penghapusan Barang Rusak / ED' },
  ];

  const stockableItems = $derived(
    catalogItems.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'),
  );
  const storageOptions = $derived(storages.map((s) => ({ value: s.id, label: s.name })));
  const itemOptions = $derived(stockableItems.map((i) => ({ value: i.id, label: `${i.code} — ${i.name}` })));

  interface RowDraft {
    item_id: string;
    batch_number: string;
    expired_date: string;
    physical_qty: string;
    unit_hna: string;
    unit_cost: string;
    notes: string;
  }

  let opnameType = $state<OpnameType>('STOCK_OPNAME');
  let storageId = $state('');
  let opnameDate = $state(new Date().toISOString().slice(0, 10));
  let contraCOA = $state('5108');
  let reason = $state('');
  let rows = $state<RowDraft[]>([]);
  let isSaving = $state(false);
  let errorMsg = $state('');

  function emptyRow(): RowDraft {
    return { item_id: '', batch_number: '', expired_date: '', physical_qty: '0', unit_hna: '0', unit_cost: '0', notes: '' };
  }

  $effect(() => {
    if (isOpen) {
      errorMsg = '';
      if (editing) {
        opnameType = editing.opname_type;
        storageId = editing.storage_id;
        opnameDate = editing.opname_date;
        contraCOA = editing.contra_coa_code;
        reason = editing.reason;
        rows = (editing.items || []).map((it) => ({
          item_id: it.item_id,
          batch_number: it.batch_number,
          expired_date: it.expired_date,
          physical_qty: String(it.physical_qty),
          unit_hna: String(it.unit_hna),
          unit_cost: String(it.unit_cost),
          notes: it.notes || '',
        }));
      } else {
        opnameType = 'STOCK_OPNAME';
        storageId = storages[0]?.id || '';
        opnameDate = new Date().toISOString().slice(0, 10);
        contraCOA = '5108';
        reason = '';
        rows = [emptyRow()];
      }
    }
  });

  function handleTypeChange() {
    if (!editing) {
      contraCOA = opnameType === 'OPENING_STOCK' ? '3109' : '5108';
    }
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (isSaving) return;
    errorMsg = '';
    if (!storageId) {
      errorMsg = 'Lokasi gudang/depo wajib dipilih.';
      return;
    }
    if (!reason.trim()) {
      errorMsg = 'Alasan penyesuaian wajib diisi.';
      return;
    }
    const validRows = rows.filter((r) => r.item_id && r.batch_number.trim() && r.expired_date);
    if (validRows.length === 0) {
      errorMsg = 'Minimal 1 baris item lengkap (item, batch, ED) wajib diisi.';
      return;
    }

    isSaving = true;
    try {
      const payload = {
        opname_type: opnameType,
        storage_id: storageId,
        opname_date: opnameDate,
        contra_coa_code: contraCOA.trim() || undefined,
        reason: reason.trim(),
        items: validRows.map((r) => ({
          item_id: r.item_id,
          batch_number: r.batch_number.trim(),
          expired_date: r.expired_date,
          physical_qty: r.physical_qty || '0',
          unit_hna: r.unit_hna || '0',
          unit_cost: r.unit_cost || '0',
          notes: r.notes.trim() || undefined,
        })),
      };
      if (editing) {
        const res = await updateStockOpname(editing.id, payload);
        onSuccess(`Draf ${res.opname_number} berhasil diperbarui.`);
      } else {
        const res = await createStockOpname(payload);
        onSuccess(`Draf ${res.opname_number} berhasil dibuat.`);
      }
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menyimpan draf opname.';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={editing ? `Ubah Draf ${editing.opname_number}` : 'Buat Dokumen Stock Opname / Penyesuaian'}
  subtitle="Mendukung Stock Opname rutin, Saldo Awal (3109), dan Write-Off ED (5108)"
  size="4xl"
  icon={ClipboardList}
  {onClose}
  onsubmit={handleSubmit}
>
  {#if errorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" /><span>{errorMsg}</span>
    </div>
  {/if}

  <div class="space-y-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
      <div>
        <label for="opn-type" class="block font-semibold mb-1">Jenis Dokumen <span class="text-rose-500">*</span></label>
        <M3Select id="opn-type" options={typeOptions} bind:value={opnameType} onchange={handleTypeChange} />
      </div>
      <div>
        <label for="opn-storage" class="block font-semibold mb-1">Gudang / Depo <span class="text-rose-500">*</span></label>
        <M3Select id="opn-storage" options={storageOptions} bind:value={storageId} />
      </div>
      <div>
        <label for="opn-date" class="block font-semibold mb-1">Tanggal <span class="text-rose-500">*</span></label>
        <input id="opn-date" type="date" required bind:value={opnameDate} class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-xs" />
      </div>
      <div>
        <CoaLookupInput
          label="Akun Lawan"
          bind:value={contraCOA}
          preferredType={opnameType === 'OPENING_STOCK' ? 'EQUITY' : 'EXPENSE'}
          placeholder={opnameType === 'OPENING_STOCK' ? '3109' : '5108'}
        />
      </div>
    </div>

    <div>
      <label for="opn-reason" class="block font-semibold mb-1">Alasan / Keterangan <span class="text-rose-500">*</span></label>
      <input id="opn-reason" type="text" required maxlength="500" bind:value={reason} placeholder="Contoh: Opname bulanan Desember 2026 / Input saldo awal go-live" class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs" />
    </div>

    <div class="space-y-2">
      <div class="flex items-center justify-between">
        <span class="font-semibold">Rincian Item & Batch (Base Unit)</span>
        <M3Button variant="tonal" size="sm" type="button" onclick={() => (rows = [...rows, emptyRow()])}>
          <Plus class="w-3.5 h-3.5" /><span>Tambah Baris</span>
        </M3Button>
      </div>

      <div class="overflow-x-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-2 py-2 min-w-[220px]">Item</th>
              <th class="px-2 py-2 min-w-[120px]">No. Batch</th>
              <th class="px-2 py-2 min-w-[130px]">Tgl ED</th>
              <th class="px-2 py-2 w-24 text-right">Qty Fisik</th>
              <th class="px-2 py-2 w-28 text-right">HNA/Base</th>
              <th class="px-2 py-2 w-28 text-right">HPP/Base</th>
              <th class="px-2 py-2 w-10"></th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each rows as r, i (i)}
              <tr>
                <td class="px-2 py-1.5">
                  <M3Select id={`opn-item-${i}`} options={itemOptions} bind:value={r.item_id} placeholder="Pilih item..." />
                </td>
                <td class="px-2 py-1.5">
                  <input type="text" maxlength="50" bind:value={r.batch_number} placeholder="BATCH-01" class="w-full h-9 px-2 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] font-mono uppercase text-xs" />
                </td>
                <td class="px-2 py-1.5">
                  <input type="date" bind:value={r.expired_date} class="w-full h-9 px-2 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-xs" />
                </td>
                <td class="px-2 py-1.5">
                  <input type="number" step="0.0001" min="0" bind:value={r.physical_qty} class="w-full h-9 px-2 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-right text-xs" />
                </td>
                <td class="px-2 py-1.5">
                  <input type="number" step="0.01" min="0" bind:value={r.unit_hna} class="w-full h-9 px-2 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-right text-xs" />
                </td>
                <td class="px-2 py-1.5">
                  <input type="number" step="0.01" min="0" bind:value={r.unit_cost} class="w-full h-9 px-2 rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-right text-xs" />
                </td>
                <td class="px-2 py-1.5 text-center">
                  {#if rows.length > 1}
                    <button type="button" class="text-rose-600 hover:bg-rose-50 p-1 rounded-lg cursor-pointer" onclick={() => (rows = rows.filter((_, idx) => idx !== i))}>
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSaving}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSaving}>
      <Save class="w-4 h-4 mr-1" /><span>{isSaving ? 'Menyimpan...' : 'Simpan Draf'}</span>
    </M3Button>
  {/snippet}
</M3Modal>
