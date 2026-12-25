<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ClipboardList,
    Plus,
    RefreshCw,
    Eye,
    Send,
    Pencil,
    XCircle,
    CheckCircle,
    AlertTriangle,
    ArrowRight,
  } from '@lucide/svelte';
  import {
    listStorages,
    listDistributionRequests,
    getDistributionRequestById,
    proposeDistributionRequest,
    cancelDistributionRequest,
    getDistributionById,
  } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import DistributionRequestFormModal from './components/DistributionRequestFormModal.svelte';
  import DistributionDetailModal from './components/DistributionDetailModal.svelte';
  import type {
    StorageRecord,
    DistributionRequestRecord,
    DistributionRequestStatus,
    DistributionRecord,
    DistributionStatus,
  } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let requests = $state<DistributionRequestRecord[]>([]);
  let statusFilter = $state<DistributionRequestStatus | ''>('');
  let search = $state('');

  let countOpen = $state(0);
  let countProposed = $state(0);
  let countProcessed = $state(0);
  let countClosed = $state(0);

  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  let page = $state(1);
  let totalPages = $state(1);
  let totalItems = $state(0);
  const PAGE_LIMIT = 25;

  let formOpen = $state(false);
  let editingReq = $state<DistributionRequestRecord | null>(null);
  let detailOpen = $state(false);
  let selectedReq = $state<DistributionRequestRecord | null>(null);
  let detailErr = $state('');

  let cancelModalOpen = $state(false);
  let cancelReason = $state('');
  let cancelTargetId = $state('');

  let distViewOpen = $state(false);
  let viewedDist = $state<DistributionRecord | null>(null);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const canRequest = $derived(
    auth.hasPermission('inventory:distribution:request') || auth.hasPermission('inventory:manage'),
  );

  const storageName = (id: string) => storageMap.get(id)?.name || id;
  const itemLabel = (id: string) => {
    const it = itemMap.get(id);
    return it ? `${it.code} — ${it.name}` : id;
  };
  const fmtQty = (v: string | number | undefined) =>
    Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });

  const reqBadge: Record<DistributionRequestStatus, string> = {
    OPEN: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    PROPOSED: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    PROCESSED: 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300',
    CLOSED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    REJECTED: 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300',
    CANCELLED: 'bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300',
  };

  const distBadge: Record<DistributionStatus, string> = {
    OPEN: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    APPROVED: 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300',
    DELIVERED: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    CONFIRMED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    REJECTED: 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300',
    CANCELLED: 'bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300',
  };

  function showToast(msg: string) {
    successMsg = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { successMsg = ''; }, 3500);
  }

  async function refreshCounts() {
    try {
      const [o, p, pr, c] = await Promise.all([
        listDistributionRequests({ status: 'OPEN', limit: 1 }),
        listDistributionRequests({ status: 'PROPOSED', limit: 1 }),
        listDistributionRequests({ status: 'PROCESSED', limit: 1 }),
        listDistributionRequests({ status: 'CLOSED', limit: 1 }),
      ]);
      countOpen = o.meta.total_items;
      countProposed = p.meta.total_items;
      countProcessed = pr.meta.total_items;
      countClosed = c.meta.total_items;
    } catch {
      // ignore summary errors
    }
  }

  async function fetchRequests() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listDistributionRequests({
        status: statusFilter || undefined,
        search: search.trim() || undefined,
        page,
        limit: PAGE_LIMIT,
      });
      requests = res.data;
      totalPages = Math.max(1, res.meta.total_pages || 1);
      totalItems = res.meta.total_items;
      await refreshCounts();
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar permintaan distribusi';
    } finally {
      isLoading = false;
    }
  }

  async function openDetail(r: DistributionRequestRecord) {
    detailErr = '';
    try {
      selectedReq = await getDistributionRequestById(r.id);
      detailOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail permintaan distribusi';
    }
  }

  async function handlePropose(r: DistributionRequestRecord) {
    const ok = await confirmDialog({
      title: 'Ajukan Permintaan Distribusi',
      message: `Ajukan ${r.request_number} ke ${storageName(r.from_storage_id)} untuk diproses gudang?`,
      confirmText: 'Ajukan Sekarang',
    });
    if (!ok) return;
    isProcessing = true;
    detailErr = '';
    try {
      const updated = await proposeDistributionRequest(r.id);
      selectedReq = updated;
      showToast(`Permintaan ${updated.request_number} diajukan (PROPOSED).`);
      await fetchRequests();
    } catch (e) {
      detailErr = e instanceof Error ? e.message : 'Gagal mengajukan permintaan';
    } finally {
      isProcessing = false;
    }
  }

  async function submitCancel(e: SubmitEvent) {
    e.preventDefault();
    if (!cancelTargetId || isProcessing) return;
    isProcessing = true;
    detailErr = '';
    try {
      const res = await cancelDistributionRequest(cancelTargetId, cancelReason.trim());
      selectedReq = res;
      cancelModalOpen = false;
      showToast(`Permintaan ${res.request_number} dibatalkan.`);
      await fetchRequests();
    } catch (err) {
      detailErr = err instanceof Error ? err.message : 'Gagal membatalkan permintaan';
    } finally {
      isProcessing = false;
    }
  }

  async function openReadonlyDist(id: string) {
    try {
      viewedDist = await getDistributionById(id);
      detailOpen = false;
      distViewOpen = true;
    } catch (e) {
      detailErr = e instanceof Error ? e.message : 'Gagal memuat dokumen distribusi';
    }
  }

  onMount(() => {
    void (async () => {
      try {
        const [stList, itRes] = await Promise.all([
          listStorages(),
          getItems({ limit: 500, is_active: true }),
        ]);
        storages = stList;
        catalogItems = itRes.data || [];
      } catch (e) {
        errorMsg = e instanceof Error ? e.message : 'Gagal memuat referensi gudang/item';
      }
      await fetchRequests();
    })();
    return () => {
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

<div class="flex flex-col gap-5 w-full">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-sky-100 dark:bg-sky-950/50 text-sky-700 dark:text-sky-300 flex items-center justify-center shrink-0">
        <ClipboardList class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Permintaan Distribusi (DRQ)
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Unit peminta membuat draf dan mengajukan kebutuhan stok ke gudang (OPEN &rarr; PROPOSED &rarr; PROCESSED &rarr; CLOSED).
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <M3Button variant="outlined" size="sm" onclick={fetchRequests} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if canRequest}
        <M3Button size="sm" onclick={() => { editingReq = null; formOpen = true; }}>
          <Plus class="w-4 h-4" />
          <span>Permintaan Baru</span>
        </M3Button>
      {/if}
    </div>
  </div>

  <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
    <button type="button" class="text-left p-4 rounded-2xl bg-slate-50 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-700 cursor-pointer" onclick={() => { statusFilter = 'OPEN'; fetchRequests(); }}>
      <div class="text-[11px] font-semibold text-slate-600 dark:text-slate-300">Draft (OPEN)</div>
      <div class="text-2xl font-bold text-slate-800 dark:text-slate-100 mt-1 tabular-nums">{countOpen}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-amber-50/70 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 cursor-pointer" onclick={() => { statusFilter = 'PROPOSED'; fetchRequests(); }}>
      <div class="text-[11px] font-semibold text-amber-800 dark:text-amber-300">Diajukan (PROPOSED)</div>
      <div class="text-2xl font-bold text-amber-700 dark:text-amber-300 mt-1 tabular-nums">{countProposed}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-sky-50/70 dark:bg-sky-950/30 border border-sky-200 dark:border-sky-800/60 cursor-pointer" onclick={() => { statusFilter = 'PROCESSED'; fetchRequests(); }}>
      <div class="text-[11px] font-semibold text-sky-800 dark:text-sky-300">Diproses (PROCESSED)</div>
      <div class="text-2xl font-bold text-sky-700 dark:text-sky-300 mt-1 tabular-nums">{countProcessed}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-emerald-50/70 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-800/60 cursor-pointer" onclick={() => { statusFilter = 'CLOSED'; fetchRequests(); }}>
      <div class="text-[11px] font-semibold text-emerald-800 dark:text-emerald-300">Selesai (CLOSED)</div>
      <div class="text-2xl font-bold text-emerald-700 dark:text-emerald-300 mt-1 tabular-nums">{countClosed}</div>
    </button>
  </div>

  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex flex-wrap items-center gap-1.5">
      {#each [['', 'Semua'], ['OPEN', 'Open'], ['PROPOSED', 'Proposed'], ['PROCESSED', 'Processed'], ['CLOSED', 'Closed'], ['REJECTED', 'Rejected'], ['CANCELLED', 'Cancelled']] as [val, label] (val)}
        <button
          type="button"
          class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {statusFilter === val ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
          onclick={() => { statusFilter = val as DistributionRequestStatus | ''; page = 1; fetchRequests(); }}
        >
          {label}
        </button>
      {/each}
    </div>
    <input
      type="text"
      bind:value={search}
      onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchRequests(); } }}
      placeholder="Cari nomor permintaan / catatan..."
      aria-label="Cari permintaan distribusi"
      class="h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs w-64"
    />
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="overflow-auto rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
        <tr>
          <th class="px-3.5 py-2.5">No. Permintaan</th>
          <th class="px-3.5 py-2.5">Tanggal</th>
          <th class="px-3.5 py-2.5">Gudang Asal &rarr; Unit Tujuan</th>
          <th class="px-3.5 py-2.5">Prioritas</th>
          <th class="px-3.5 py-2.5 text-right">Item</th>
          <th class="px-3.5 py-2.5">Status</th>
          <th class="px-3.5 py-2.5 text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Memuat permintaan distribusi...</td></tr>
        {:else if requests.length === 0}
          <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Belum ada permintaan distribusi.</td></tr>
        {:else}
          {#each requests as r (r.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/60">
              <td class="px-3.5 py-2.5 font-mono font-bold whitespace-nowrap">{r.request_number}</td>
              <td class="px-3.5 py-2.5 font-mono whitespace-nowrap">{r.request_date}</td>
              <td class="px-3.5 py-2.5">
                <span class="font-medium">{storageName(r.from_storage_id)}</span>
                <ArrowRight class="w-3 h-3 inline mx-1 text-[#747775]" />
                <span class="font-medium">{storageName(r.to_storage_id)}</span>
              </td>
              <td class="px-3.5 py-2.5 font-semibold">{r.priority}</td>
              <td class="px-3.5 py-2.5 text-right font-mono">{(r.items || []).length}</td>
              <td class="px-3.5 py-2.5">
                <span class="px-2 py-0.5 rounded-full text-[10px] font-bold {reqBadge[r.status]}">{r.status}</span>
              </td>
              <td class="px-3.5 py-2.5 text-right whitespace-nowrap">
                <M3Button variant="tonal" size="sm" onclick={() => openDetail(r)}>
                  <Eye class="w-3.5 h-3.5" />
                  <span>Detail</span>
                </M3Button>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
    <div class="px-4 py-2.5 bg-[#f8fafd] dark:bg-[#28292a] border-t border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between text-[11px] text-[#747775]">
      <span>Total: <strong>{totalItems}</strong> permintaan &bull; Halaman <strong>{page}</strong> / {totalPages}</span>
      <div class="flex items-center gap-1.5">
        <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page--; void fetchRequests(); }}>Sebelumnya</M3Button>
        <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page++; void fetchRequests(); }}>Berikutnya</M3Button>
      </div>
    </div>
  </div>
</div>

<DistributionRequestFormModal
  isOpen={formOpen}
  editing={editingReq}
  {storages}
  {catalogItems}
  onClose={() => (formOpen = false)}
  onSaved={(doc, mode) => {
    showToast(`Permintaan ${doc.request_number} berhasil ${mode === 'edit' ? 'diperbarui' : 'dibuat'}.`);
    void fetchRequests();
  }}
/>

<M3Modal
  isOpen={detailOpen}
  title={selectedReq ? `Permintaan ${selectedReq.request_number}` : 'Detail Permintaan'}
  subtitle={selectedReq ? `Status: ${selectedReq.status} • Prioritas: ${selectedReq.priority}` : ''}
  size="4xl"
  icon={ClipboardList}
  onClose={() => (detailOpen = false)}
>
  {#if detailErr}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs">{detailErr}</div>
  {/if}
  {#if selectedReq}
    <div class="space-y-4 text-xs">
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div><span class="text-[#747775]">Gudang Asal</span><div class="font-semibold mt-0.5">{storageName(selectedReq.from_storage_id)}</div></div>
        <div><span class="text-[#747775]">Unit Tujuan</span><div class="font-semibold mt-0.5">{storageName(selectedReq.to_storage_id)}</div></div>
        <div><span class="text-[#747775]">Tanggal</span><div class="font-mono font-semibold mt-0.5">{selectedReq.request_date}</div></div>
      </div>

      {#if selectedReq.notes}
        <div class="text-[#444746] dark:text-[#c4c7c5]"><strong>Catatan:</strong> {selectedReq.notes}</div>
      {/if}
      {#if selectedReq.rejection_reason}
        <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300">
          <strong>Alasan Penolakan Gudang:</strong> {selectedReq.rejection_reason}
        </div>
      {/if}

      <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3 py-2">Item</th>
              <th class="px-3 py-2 text-right">Diminta</th>
              <th class="px-3 py-2 text-right">Dikirim</th>
              <th class="px-3 py-2 text-right">Dikonfirmasi</th>
              <th class="px-3 py-2 text-right">Sisa</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each selectedReq.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2 font-medium">{itemLabel(it.item_id)}</td>
                <td class="px-3 py-2 text-right font-mono">{fmtQty(it.requested_qty)}</td>
                <td class="px-3 py-2 text-right font-mono text-sky-700 dark:text-sky-300 font-semibold">{fmtQty(it.delivered_qty)}</td>
                <td class="px-3 py-2 text-right font-mono text-emerald-700 dark:text-emerald-300 font-semibold">{fmtQty(it.confirmed_qty)}</td>
                <td class="px-3 py-2 text-right font-mono">{fmtQty(it.remaining_qty)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      {#if selectedReq.distributions && selectedReq.distributions.length > 0}
        <div class="space-y-1.5">
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">Progres Dokumen Pengiriman (SBBK)</div>
          <div class="flex flex-wrap gap-2">
            {#each selectedReq.distributions as ds (ds.id)}
              <button
                type="button"
                class="px-3 py-1.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-xs font-mono cursor-pointer inline-flex items-center gap-2"
                onclick={() => void openReadonlyDist(ds.id)}
              >
                <span class="font-bold">{ds.distribution_number}</span>
                <span class="px-1.5 py-0.5 rounded-full text-[10px] font-bold {distBadge[ds.status]}">{ds.status}</span>
              </button>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  {/if}
  {#snippet footer()}
    {#if selectedReq?.status === 'OPEN' && canRequest}
      <M3Button variant="outlined" size="sm" onclick={() => { cancelTargetId = selectedReq!.id; cancelReason = ''; cancelModalOpen = true; }}>
        <XCircle class="w-4 h-4 text-rose-600" />
        <span>Batalkan</span>
      </M3Button>
      <M3Button variant="tonal" size="sm" onclick={() => { editingReq = selectedReq; detailOpen = false; formOpen = true; }}>
        <Pencil class="w-4 h-4" />
        <span>Edit</span>
      </M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={() => handlePropose(selectedReq!)}>
        <Send class="w-4 h-4" />
        <span>Ajukan (PROPOSED)</span>
      </M3Button>
    {:else if selectedReq?.status === 'PROPOSED' && canRequest}
      <M3Button variant="outlined" size="sm" onclick={() => { cancelTargetId = selectedReq!.id; cancelReason = ''; cancelModalOpen = true; }}>
        <XCircle class="w-4 h-4 text-rose-600" />
        <span>Batalkan</span>
      </M3Button>
      <M3Button variant="text" onclick={() => (detailOpen = false)}>Tutup</M3Button>
    {:else}
      <M3Button variant="text" onclick={() => (detailOpen = false)}>Tutup</M3Button>
    {/if}
  {/snippet}
</M3Modal>

<DistributionDetailModal
  isOpen={distViewOpen}
  distribution={viewedDist}
  {storages}
  {catalogItems}
  onClose={() => (distViewOpen = false)}
  onEdit={() => {}}
  onApprove={() => {}}
  onDeliver={() => {}}
  onOpenConfirm={() => {}}
  onCancel={() => {}}
/>

<M3Modal
  isOpen={cancelModalOpen}
  title="Batalkan Permintaan Distribusi"
  size="md"
  icon={XCircle}
  onClose={() => (cancelModalOpen = false)}
  onsubmit={submitCancel}
>
  <div class="space-y-2 text-xs">
    <label for="drq-cancel-reason" class="block font-semibold">Alasan Pembatalan</label>
    <textarea id="drq-cancel-reason" rows="3" bind:value={cancelReason} placeholder="Opsional..." class="w-full px-3 py-2 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs"></textarea>
  </div>
  {#snippet footer()}
    <M3Button variant="text" type="button" onclick={() => (cancelModalOpen = false)}>Tutup</M3Button>
    <M3Button variant="filled" type="submit" disabled={isProcessing}>Konfirmasi Batal</M3Button>
  {/snippet}
</M3Modal>

{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white text-xs font-semibold shadow-lg flex items-center gap-2">
    <CheckCircle class="w-4 h-4 shrink-0" />
    <span>{successMsg}</span>
  </div>
{/if}
