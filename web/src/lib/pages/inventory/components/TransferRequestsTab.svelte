<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Plus,
    RefreshCw,
    Eye,
    Send,
    CheckCircle2,
    XCircle,
    Truck,
    Trash2,
    AlertTriangle,
    CheckCircle,
  } from '@lucide/svelte';
  import {
    listTransferRequests,
    getTransferRequestById,
    createTransferRequest,
    submitTransferRequest,
    approveTransferRequest,
    rejectTransferRequest,
    fulfillTransferRequest,
    cancelTransferRequest,
  } from '$lib/api/inventory';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import { createIdempotencyKey } from '$lib/components/procurement/utils';
  import type {
    TransferRequestRecord,
    TransferRequestStatus,
    TransferRequestPriority,
    StorageRecord,
  } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
  }

  let { storages = [], catalogItems = [] }: Props = $props();

  let requests = $state<TransferRequestRecord[]>([]);
  let filterStatus = $state<TransferRequestStatus | ''>('');
  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let detailErr = $state('');
  let successMsg = $state('');
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  let createOpen = $state(false);
  let fromStorageId = $state('');
  let toStorageId = $state('');
  let requestDate = $state(new Date().toISOString().slice(0, 10));
  let priority = $state<TransferRequestPriority>('NORMAL');
  let notes = $state('');
  let rows = $state<Array<{ item_id: string; requested_qty: string; notes: string }>>([]);
  let createErr = $state('');

  let detailOpen = $state(false);
  let selected = $state<TransferRequestRecord | null>(null);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i.name])));
  const storageOptions = $derived(storages.map((s) => ({ value: s.id, label: s.name })));
  const itemOptions = $derived(
    catalogItems
      .filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL')
      .map((i) => ({ value: i.id, label: `${i.code} — ${i.name}` })),
  );
  const priorityOptions = [
    { value: 'NORMAL', label: 'Normal' },
    { value: 'URGENT', label: 'Urgent' },
    { value: 'CITO', label: 'CITO' },
  ];

  const badgeClass: Record<TransferRequestStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    SUBMITTED: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    APPROVED: 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300',
    FULFILLED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    REJECTED: 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300',
    CANCELLED: 'bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300',
  };

  function showToast(msg: string) {
    successMsg = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { successMsg = ''; }, 3500);
  }

  async function fetchRequests() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listTransferRequests({ status: filterStatus || undefined, page: 1, limit: 50 });
      requests = res.data;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat permintaan mutasi depo';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    createErr = '';
    fromStorageId = storages[0]?.id || '';
    toStorageId = storages[1]?.id || '';
    requestDate = new Date().toISOString().slice(0, 10);
    priority = 'NORMAL';
    notes = '';
    rows = [{ item_id: '', requested_qty: '1', notes: '' }];
    createOpen = true;
  }

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    if (isProcessing) return;
    createErr = '';
    if (!fromStorageId || !toStorageId || fromStorageId === toStorageId) {
      createErr = 'Lokasi asal dan tujuan wajib diisi dan tidak boleh sama.';
      return;
    }
    const valid = rows.filter((r) => r.item_id && Number(r.requested_qty) > 0);
    if (valid.length === 0) {
      createErr = 'Minimal 1 item dengan kuantitas > 0 wajib diisi.';
      return;
    }
    isProcessing = true;
    try {
      const doc = await createTransferRequest({
        from_storage_id: fromStorageId,
        to_storage_id: toStorageId,
        request_date: requestDate,
        priority,
        notes: notes.trim() || undefined,
        items: valid.map((r) => ({ item_id: r.item_id, requested_qty: r.requested_qty, notes: r.notes.trim() || undefined })),
      });
      createOpen = false;
      showToast(`Permintaan mutasi ${doc.request_number} berhasil dibuat.`);
      await fetchRequests();
    } catch (err) {
      createErr = err instanceof Error ? err.message : 'Gagal membuat permintaan mutasi';
    } finally {
      isProcessing = false;
    }
  }

  async function openDetail(r: TransferRequestRecord) {
    detailErr = '';
    try {
      selected = await getTransferRequestById(r.id);
      detailOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail permintaan';
    }
  }

  async function runAction(action: 'submit' | 'approve' | 'reject' | 'fulfill' | 'cancel') {
    if (!selected || isProcessing) return;
    if (action === 'fulfill') {
      const ok = await confirmDialog({
        title: 'Penuhi Permintaan Mutasi',
        message: `Kirim stok FEFO untuk ${selected.request_number} dari ${storageMap.get(selected.from_storage_id) || selected.from_storage_id} ke ${storageMap.get(selected.to_storage_id) || selected.to_storage_id}?`,
        confirmText: 'Kirim Stok',
      });
      if (!ok) return;
    }
    isProcessing = true;
    detailErr = '';
    try {
      if (action === 'submit') selected = await submitTransferRequest(selected.id);
      else if (action === 'approve') selected = await approveTransferRequest(selected.id);
      else if (action === 'reject') selected = await rejectTransferRequest(selected.id, 'Ditolak oleh kepala gudang');
      else if (action === 'fulfill') selected = await fulfillTransferRequest(selected.id, createIdempotencyKey(`trf-${selected.id}`));
      else if (action === 'cancel') selected = await cancelTransferRequest(selected.id, 'Dibatalkan operator');
      showToast(`Status ${selected.request_number} diperbarui menjadi ${selected.status}.`);
      await fetchRequests();
    } catch (e) {
      detailErr = e instanceof Error ? e.message : 'Gagal memproses aksi mutasi';
    } finally {
      isProcessing = false;
    }
  }

  onMount(() => { fetchRequests(); });
</script>

<div class="flex flex-col gap-3">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex flex-wrap items-center gap-1.5">
      {#each [['', 'Semua'], ['DRAFT', 'Draft'], ['SUBMITTED', 'Diajukan'], ['APPROVED', 'Disetujui'], ['FULFILLED', 'Dipenuhi'], ['REJECTED', 'Ditolak']] as [val, label] (val)}
        <button
          type="button"
          class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {filterStatus === val ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
          onclick={() => { filterStatus = val as TransferRequestStatus | ''; fetchRequests(); }}
        >
          {label}
        </button>
      {/each}
    </div>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchRequests} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
      </M3Button>
      {#if auth.hasPermission('inventory:transfer_request:create') || auth.hasPermission('inventory:manage')}
        <M3Button size="sm" onclick={openCreate}><Plus class="w-4 h-4" /><span>Buat Permintaan</span></M3Button>
      {/if}
    </div>
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4" /><span>{errorMsg}</span>
    </div>
  {/if}

  <div class="overflow-auto rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
        <tr>
          <th class="px-3.5 py-2.5">No. Request</th>
          <th class="px-3.5 py-2.5">Tanggal</th>
          <th class="px-3.5 py-2.5">Dari -> Ke</th>
          <th class="px-3.5 py-2.5">Prioritas</th>
          <th class="px-3.5 py-2.5">Jml Item</th>
          <th class="px-3.5 py-2.5">Status</th>
          <th class="px-3.5 py-2.5 text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Memuat permintaan...</td></tr>
        {:else if requests.length === 0}
          <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Belum ada permintaan mutasi depo.</td></tr>
        {:else}
          {#each requests as r (r.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/60">
              <td class="px-3.5 py-2.5 font-mono font-bold">{r.request_number}</td>
              <td class="px-3.5 py-2.5 font-mono">{r.request_date}</td>
              <td class="px-3.5 py-2.5">{storageMap.get(r.from_storage_id) || r.from_storage_id} -> {storageMap.get(r.to_storage_id) || r.to_storage_id}</td>
              <td class="px-3.5 py-2.5 font-semibold">{r.priority}</td>
              <td class="px-3.5 py-2.5 font-mono">{(r.items || []).length}</td>
              <td class="px-3.5 py-2.5"><span class="px-2 py-0.5 rounded-full text-[10px] font-bold {badgeClass[r.status]}">{r.status}</span></td>
              <td class="px-3.5 py-2.5 text-right">
                <M3Button variant="tonal" size="sm" onclick={() => openDetail(r)}><Eye class="w-3.5 h-3.5" /><span>Detail</span></M3Button>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>

<M3Modal isOpen={createOpen} title="Buat Permintaan Mutasi Depo" size="3xl" icon={Truck} onClose={() => (createOpen = false)} onsubmit={handleCreate}>
  {#if createErr}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs">{createErr}</div>
  {/if}
  <div class="space-y-3 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
      <div>
        <label for="tr-from" class="block font-semibold mb-1">Dari Gudang</label>
        <M3Select id="tr-from" options={storageOptions} bind:value={fromStorageId} />
      </div>
      <div>
        <label for="tr-to" class="block font-semibold mb-1">Ke Depo</label>
        <M3Select id="tr-to" options={storageOptions} bind:value={toStorageId} />
      </div>
      <div>
        <label for="tr-date" class="block font-semibold mb-1">Tanggal</label>
        <input id="tr-date" type="date" bind:value={requestDate} class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-xs" />
      </div>
      <div>
        <label for="tr-prio" class="block font-semibold mb-1">Prioritas</label>
        <M3Select id="tr-prio" options={priorityOptions} bind:value={priority} />
      </div>
    </div>
    <div>
      <label for="tr-notes" class="block font-semibold mb-1">Catatan</label>
      <input id="tr-notes" type="text" bind:value={notes} placeholder="Keterangan kebutuhan depo" class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs" />
    </div>
    <div class="flex justify-between items-center">
      <span class="font-semibold">Item Diminta</span>
      <M3Button variant="tonal" size="sm" type="button" onclick={() => (rows = [...rows, { item_id: '', requested_qty: '1', notes: '' }])}><Plus class="w-3.5 h-3.5" /><span>Baris</span></M3Button>
    </div>
    <div class="space-y-2">
      {#each rows as r, i (i)}
        <div class="grid grid-cols-12 gap-2 items-center">
          <div class="col-span-7"><M3Select id={`tr-it-${i}`} options={itemOptions} bind:value={r.item_id} placeholder="Pilih item..." /></div>
          <div class="col-span-3"><input type="number" step="0.0001" min="0.0001" bind:value={r.requested_qty} class="w-full h-10 px-2 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] font-mono text-right text-xs" /></div>
          <div class="col-span-2 text-right">
            {#if rows.length > 1}
              <button type="button" class="text-rose-600 p-2 rounded-lg hover:bg-rose-50 cursor-pointer" onclick={() => (rows = rows.filter((_, idx) => idx !== i))}><Trash2 class="w-4 h-4" /></button>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  </div>
  {#snippet footer()}
    <M3Button variant="text" onclick={() => (createOpen = false)}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isProcessing}>{isProcessing ? 'Menyimpan...' : 'Simpan Draf'}</M3Button>
  {/snippet}
</M3Modal>

<M3Modal isOpen={detailOpen} title={selected ? `Permintaan ${selected.request_number}` : 'Detail'} subtitle={selected ? `Status: ${selected.status}` : ''} size="3xl" icon={Truck} onClose={() => (detailOpen = false)}>
  {#if detailErr}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs">{detailErr}</div>
  {/if}
  {#if selected}
    <div class="space-y-3 text-xs">
      <div class="grid grid-cols-3 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a]">
        <div><span class="text-[#747775]">Asal</span><div class="font-semibold">{storageMap.get(selected.from_storage_id) || selected.from_storage_id}</div></div>
        <div><span class="text-[#747775]">Tujuan</span><div class="font-semibold">{storageMap.get(selected.to_storage_id) || selected.to_storage_id}</div></div>
        <div><span class="text-[#747775]">Prioritas</span><div class="font-semibold">{selected.priority}</div></div>
      </div>
      <table class="w-full text-xs border-collapse border border-[#e1e5ea] dark:border-[#353738]">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a]">
          <tr>
            <th class="px-3 py-2 text-left">Item</th>
            <th class="px-3 py-2 text-right">Diminta</th>
            <th class="px-3 py-2 text-right">Disetujui</th>
            <th class="px-3 py-2 text-right">Dipenuhi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#each selected.items || [] as it (it.id)}
            <tr>
              <td class="px-3 py-2">{itemMap.get(it.item_id) || it.item_id}</td>
              <td class="px-3 py-2 text-right font-mono">{Number(it.requested_qty)}</td>
              <td class="px-3 py-2 text-right font-mono">{Number(it.approved_qty)}</td>
              <td class="px-3 py-2 text-right font-mono font-semibold">{Number(it.fulfilled_qty)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#snippet footer()}
    {#if selected?.status === 'DRAFT'}
      <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => runAction('cancel')}><XCircle class="w-4 h-4 text-rose-600" /><span>Batal</span></M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={() => runAction('submit')}><Send class="w-4 h-4" /><span>Ajukan</span></M3Button>
    {:else if selected?.status === 'SUBMITTED'}
      <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => runAction('reject')}><XCircle class="w-4 h-4 text-rose-600" /><span>Tolak</span></M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={() => runAction('approve')}><CheckCircle2 class="w-4 h-4" /><span>Setujui</span></M3Button>
    {:else if selected?.status === 'APPROVED'}
      <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => runAction('cancel')}><XCircle class="w-4 h-4 text-rose-600" /><span>Batal</span></M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={() => runAction('fulfill')}><Truck class="w-4 h-4" /><span>Penuhi (Kirim FEFO)</span></M3Button>
    {/if}
  {/snippet}
</M3Modal>

{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white text-xs font-semibold shadow-lg flex items-center gap-2">
    <CheckCircle class="w-4 h-4" /><span>{successMsg}</span>
  </div>
{/if}
