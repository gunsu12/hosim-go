<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Truck,
    ClipboardList,
    RefreshCw,
    Eye,
    XCircle,
    CheckCircle,
    AlertTriangle,
    ArrowRight,
    Layers,
  } from '@lucide/svelte';
  import {
    listStorages,
    listBalances,
    listDistributionRequests,
    getDistributionRequestById,
    rejectDistributionRequest,
    closeDistributionRequest,
    listDistributions,
    getDistributionById,
    approveDistribution,
    deliverDistribution,
    cancelDistribution,
  } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import DistributionFormModal from './components/DistributionFormModal.svelte';
  import DistributionDetailModal from './components/DistributionDetailModal.svelte';
  import { createIdempotencyKey } from '$lib/components/procurement/utils';
  import type {
    StorageRecord,
    StockBalanceRecord,
    DistributionRequestRecord,
    DistributionRequestStatus,
    DistributionRecord,
    DistributionStatus,
  } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let activeTab = $state<'queue' | 'documents'>('queue');
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);

  let queueRequests = $state<DistributionRequestRecord[]>([]);
  let queueFilter = $state<'PROPOSED' | 'PROCESSED' | ''>('PROPOSED');
  let distributions = $state<DistributionRecord[]>([]);
  let distStatusFilter = $state<DistributionStatus | ''>('');

  let virtualBalances = $state<StockBalanceRecord[]>([]);
  let showVirtualBalances = $state(false);

  let countProposed = $state(0);
  let countReady = $state(0);
  let countInTransit = $state(0);

  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  const pendingDeliverKeys = new Map<string, string>();

  let queuePage = $state(1);
  let queueTotalPages = $state(1);
  let queueTotalItems = $state(0);
  let distPage = $state(1);
  let distTotalPages = $state(1);
  let distTotalItems = $state(0);
  const PAGE_LIMIT = 25;

  let reqDetailOpen = $state(false);
  let selectedReq = $state<DistributionRequestRecord | null>(null);
  let reqDetailErr = $state('');

  let distFormOpen = $state(false);
  let distFromRequest = $state<DistributionRequestRecord | null>(null);
  let editingDist = $state<DistributionRecord | null>(null);

  let distDetailOpen = $state(false);
  let selectedDist = $state<DistributionRecord | null>(null);
  let distDetailErr = $state('');

  let reasonModalOpen = $state(false);
  let reasonAction = $state<'reject_req' | 'close_req' | 'cancel_dist'>('reject_req');
  let reasonTargetId = $state('');
  let reasonText = $state('');

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const virtualStorage = $derived(storages.find((s) => s.storage_type === 'virtual') || null);
  const canReadBalances = $derived(auth.hasPermission('inventory:read'));
  const canManage = $derived(
    auth.hasPermission('inventory:distribution:manage') || auth.hasPermission('inventory:manage'),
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
      const [p, o, a, d] = await Promise.all([
        listDistributionRequests({ status: 'PROPOSED', limit: 1 }),
        listDistributions({ status: 'OPEN', limit: 1 }),
        listDistributions({ status: 'APPROVED', limit: 1 }),
        listDistributions({ in_transit_only: true, limit: 1 }),
      ]);
      countProposed = p.meta.total_items;
      countReady = o.meta.total_items + a.meta.total_items;
      countInTransit = d.meta.total_items;
    } catch {
      // ignore summary errors
    }
  }

  async function loadVirtualBalances() {
    if (!canReadBalances || !virtualStorage) return;
    try {
      const balRes = await listBalances({ storage_id: virtualStorage.id, page: 1, limit: 100 });
      virtualBalances = balRes.data.filter((b) => Number(b.quantity) > 0);
    } catch {
      virtualBalances = [];
    }
  }

  async function loadCurrentTab() {
    isLoading = true;
    errorMsg = '';
    try {
      if (activeTab === 'queue') {
        if (queueFilter) {
          const res = await listDistributionRequests({ status: queueFilter, page: queuePage, limit: PAGE_LIMIT });
          queueRequests = res.data;
          queueTotalPages = Math.max(1, res.meta.total_pages || 1);
          queueTotalItems = res.meta.total_items;
        } else {
          const [pRes, prRes] = await Promise.all([
            listDistributionRequests({ status: 'PROPOSED', page: queuePage, limit: PAGE_LIMIT }),
            listDistributionRequests({ status: 'PROCESSED', page: queuePage, limit: PAGE_LIMIT }),
          ]);
          queueRequests = [...pRes.data, ...prRes.data];
          queueTotalPages = Math.max(1, pRes.meta.total_pages || 1, prRes.meta.total_pages || 1);
          queueTotalItems = pRes.meta.total_items + prRes.meta.total_items;
        }
      } else {
        const res = await listDistributions({ status: distStatusFilter || undefined, page: distPage, limit: PAGE_LIMIT });
        distributions = res.data;
        distTotalPages = Math.max(1, res.meta.total_pages || 1);
        distTotalItems = res.meta.total_items;
        if (showVirtualBalances) await loadVirtualBalances();
      }
      await refreshCounts();
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data proses distribusi';
    } finally {
      isLoading = false;
    }
  }

  async function openReqDetail(r: DistributionRequestRecord) {
    reqDetailErr = '';
    try {
      selectedReq = await getDistributionRequestById(r.id);
      reqDetailOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail permintaan';
    }
  }

  async function openDistDetail(id: string) {
    distDetailErr = '';
    try {
      selectedDist = await getDistributionById(id);
      distDetailOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail distribusi';
    }
  }

  function startProcessRequest(r: DistributionRequestRecord) {
    reqDetailOpen = false;
    editingDist = null;
    distFromRequest = r;
    distFormOpen = true;
  }

  function startDirectDistribution() {
    editingDist = null;
    distFromRequest = null;
    distFormOpen = true;
  }

  function openReasonModal(action: 'reject_req' | 'close_req' | 'cancel_dist', id: string) {
    reasonAction = action;
    reasonTargetId = id;
    reasonText = '';
    reasonModalOpen = true;
  }

  async function submitReasonModal(e: SubmitEvent) {
    e.preventDefault();
    if (isProcessing || (reasonAction === 'reject_req' && !reasonText.trim())) return;
    isProcessing = true;
    errorMsg = '';
    try {
      if (reasonAction === 'reject_req') {
        const res = await rejectDistributionRequest(reasonTargetId, reasonText.trim());
        selectedReq = res;
        reqDetailOpen = false;
        showToast(`Permintaan ${res.request_number} ditolak.`);
      } else if (reasonAction === 'close_req') {
        const res = await closeDistributionRequest(reasonTargetId, reasonText.trim());
        selectedReq = res;
        reqDetailOpen = false;
        showToast(`Permintaan ${res.request_number} ditutup (CLOSED).`);
      } else {
        const res = await cancelDistribution(reasonTargetId, reasonText.trim());
        selectedDist = res;
        distDetailOpen = false;
        showToast(`Distribusi ${res.distribution_number} dibatalkan.`);
      }
      reasonModalOpen = false;
      await loadCurrentTab();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memproses aksi';
    } finally {
      isProcessing = false;
    }
  }

  async function handleApprove(d: DistributionRecord) {
    isProcessing = true;
    distDetailErr = '';
    try {
      const updated = await approveDistribution(d.id);
      selectedDist = updated;
      showToast(`Distribusi ${updated.distribution_number} disetujui (APPROVED).`);
      await loadCurrentTab();
    } catch (e) {
      distDetailErr = e instanceof Error ? e.message : 'Gagal menyetujui distribusi';
    } finally {
      isProcessing = false;
    }
  }

  async function handleDeliver(d: DistributionRecord, closeRequest: boolean) {
    const ok = await confirmDialog({
      title: 'Kirim ke Lokasi Virtual Transit',
      message: `Kirim barang ${d.distribution_number} dari ${storageName(d.from_storage_id)} ke ${storageName(d.virtual_storage_id)}? Stok gudang asal akan berkurang dan menunggu konfirmasi unit penerima.`,
      confirmText: 'Kirim Sekarang',
    });
    if (!ok) return;
    isProcessing = true;
    distDetailErr = '';
    try {
      let idemKey = pendingDeliverKeys.get(d.id);
      if (!idemKey) {
        idemKey = createIdempotencyKey(`dst-del-${d.id}`);
        pendingDeliverKeys.set(d.id, idemKey);
      }
      const updated = await deliverDistribution(d.id, {
        idempotency_key: idemKey,
        close_request: closeRequest,
      });
      pendingDeliverKeys.delete(d.id);
      selectedDist = updated;
      showToast(`Distribusi ${updated.distribution_number} dikirim (DELIVERED).`);
      await loadCurrentTab();
    } catch (e) {
      distDetailErr = e instanceof Error ? e.message : 'Gagal mengirim distribusi';
    } finally {
      isProcessing = false;
    }
  }

  async function toggleVirtualBalances() {
    showVirtualBalances = !showVirtualBalances;
    if (showVirtualBalances) await loadVirtualBalances();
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
      await loadCurrentTab();
    })();
    return () => {
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

<div class="flex flex-col gap-5 w-full">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-indigo-100 dark:bg-indigo-950/50 text-indigo-700 dark:text-indigo-300 flex items-center justify-center shrink-0">
        <Truck class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Proses Distribusi (Gudang / SBBK)
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Picking batch FEFO/manual, persetujuan, dan pengiriman stok ke lokasi virtual transit (dari permintaan atau distribusi langsung).
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <M3Button variant="outlined" size="sm" onclick={loadCurrentTab} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if canManage}
        <M3Button size="sm" onclick={startDirectDistribution}>
          <Truck class="w-4 h-4" />
          <span>Distribusi Langsung (Push)</span>
        </M3Button>
      {/if}
    </div>
  </div>

  <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
    <button type="button" class="text-left p-4 rounded-2xl bg-amber-50/70 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 cursor-pointer" onclick={() => { activeTab = 'queue'; queueFilter = 'PROPOSED'; loadCurrentTab(); }}>
      <div class="text-[11px] font-semibold text-amber-800 dark:text-amber-300">Permintaan Masuk (PROPOSED)</div>
      <div class="text-2xl font-bold text-amber-700 dark:text-amber-300 mt-1 tabular-nums">{countProposed}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-sky-50/70 dark:bg-sky-950/30 border border-sky-200 dark:border-sky-800/60 cursor-pointer" onclick={() => { activeTab = 'documents'; distStatusFilter = 'OPEN'; loadCurrentTab(); }}>
      <div class="text-[11px] font-semibold text-sky-800 dark:text-sky-300">Siap Diproses / Kirim (OPEN & APPROVED)</div>
      <div class="text-2xl font-bold text-sky-700 dark:text-sky-300 mt-1 tabular-nums">{countReady}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-indigo-50/70 dark:bg-indigo-950/30 border border-indigo-200 dark:border-indigo-800/60 cursor-pointer" onclick={() => { activeTab = 'documents'; distStatusFilter = 'DELIVERED'; loadCurrentTab(); }}>
      <div class="text-[11px] font-semibold text-indigo-800 dark:text-indigo-300">Dalam Transit Virtual (DELIVERED)</div>
      <div class="text-2xl font-bold text-indigo-700 dark:text-indigo-300 mt-1 tabular-nums">{countInTransit}</div>
    </button>
  </div>

  <div class="flex flex-wrap items-center justify-between gap-2 border-b border-[#e1e5ea] dark:border-[#353738] pb-2">
    <div class="flex flex-wrap items-center gap-2">
      <button type="button" class="px-4 h-9 rounded-full text-xs font-semibold cursor-pointer inline-flex items-center gap-1.5 {activeTab === 'queue' ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}" onclick={() => { activeTab = 'queue'; loadCurrentTab(); }}>
        <ClipboardList class="w-4 h-4" />
        <span>Antrean Permintaan Masuk ({countProposed})</span>
      </button>
      <button type="button" class="px-4 h-9 rounded-full text-xs font-semibold cursor-pointer inline-flex items-center gap-1.5 {activeTab === 'documents' ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}" onclick={() => { activeTab = 'documents'; loadCurrentTab(); }}>
        <Truck class="w-4 h-4" />
        <span>Dokumen Distribusi (SBBK)</span>
      </button>
    </div>

    {#if activeTab === 'documents' && canReadBalances}
      <M3Button variant="outlined" size="sm" onclick={toggleVirtualBalances}>
        <Layers class="w-3.5 h-3.5" />
        <span>{showVirtualBalances ? 'Sembunyikan Saldo Virtual' : 'Lihat Saldo Virtual'}</span>
      </M3Button>
    {/if}
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  {#if activeTab === 'queue'}
    <div class="flex flex-wrap items-center gap-1.5">
      {#each [['PROPOSED', 'Menunggu (Proposed)'], ['PROCESSED', 'Sedang Diproses'], ['', 'Semua Antrean']] as [val, label] (val)}
        <button type="button" class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {queueFilter === val ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}" onclick={() => { queueFilter = val as 'PROPOSED' | 'PROCESSED' | ''; queuePage = 1; loadCurrentTab(); }}>
          {label}
        </button>
      {/each}
    </div>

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
            <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Memuat antrean permintaan...</td></tr>
          {:else if queueRequests.length === 0}
            <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Tidak ada permintaan masuk pada filter ini.</td></tr>
          {:else}
            {#each queueRequests as r (r.id)}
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
                <td class="px-3.5 py-2.5"><span class="px-2 py-0.5 rounded-full text-[10px] font-bold {reqBadge[r.status]}">{r.status}</span></td>
                <td class="px-3.5 py-2.5 text-right whitespace-nowrap">
                  <div class="inline-flex items-center gap-1.5">
                    {#if canManage}
                      <M3Button size="sm" onclick={() => startProcessRequest(r)}>
                        <Truck class="w-3.5 h-3.5" />
                        <span>Proses</span>
                      </M3Button>
                    {/if}
                    <M3Button variant="tonal" size="sm" onclick={() => openReqDetail(r)}>
                      <Eye class="w-3.5 h-3.5" />
                      <span>Detail</span>
                    </M3Button>
                  </div>
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
      <div class="px-4 py-2.5 bg-[#f8fafd] dark:bg-[#28292a] border-t border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between text-[11px] text-[#747775]">
        <span>Total: <strong>{queueTotalItems}</strong> permintaan &bull; Halaman <strong>{queuePage}</strong> / {queueTotalPages}</span>
        <div class="flex items-center gap-1.5">
          <M3Button variant="outlined" size="sm" disabled={queuePage <= 1 || isLoading} onclick={() => { queuePage--; void loadCurrentTab(); }}>Sebelumnya</M3Button>
          <M3Button variant="outlined" size="sm" disabled={queuePage >= queueTotalPages || isLoading} onclick={() => { queuePage++; void loadCurrentTab(); }}>Berikutnya</M3Button>
        </div>
      </div>
    </div>
  {:else}
    {#if showVirtualBalances && canReadBalances}
      <div class="overflow-auto rounded-2xl bg-indigo-50/40 dark:bg-indigo-950/20 border border-indigo-200 dark:border-indigo-800/60">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-indigo-100/60 dark:bg-indigo-950/50 border-b border-indigo-200 dark:border-indigo-800/60">
            <tr>
              <th class="px-3.5 py-2">Item di {virtualStorage?.name || 'Lokasi Virtual Transit'}</th>
              <th class="px-3.5 py-2 text-right">Qty Dalam Perjalanan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-indigo-200/50 dark:divide-indigo-800/40">
            {#if virtualBalances.length === 0}
              <tr><td colspan="2" class="px-4 py-4 text-center text-[#747775]">Saldo virtual transit bersih (0).</td></tr>
            {:else}
              {#each virtualBalances as vb (vb.id)}
                <tr>
                  <td class="px-3.5 py-2 font-medium">{itemLabel(vb.item_id)}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-bold text-indigo-700 dark:text-indigo-300">{fmtQty(vb.quantity)}</td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      </div>
    {/if}

    <div class="flex flex-wrap items-center gap-1.5">
      {#each [['', 'Semua'], ['OPEN', 'Open'], ['APPROVED', 'Approved'], ['DELIVERED', 'Delivered (Transit)'], ['CONFIRMED', 'Confirmed'], ['REJECTED', 'Rejected'], ['CANCELLED', 'Cancelled']] as [val, label] (val)}
        <button type="button" class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {distStatusFilter === val ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}" onclick={() => { distStatusFilter = val as DistributionStatus | ''; distPage = 1; loadCurrentTab(); }}>
          {label}
        </button>
      {/each}
    </div>

    <div class="overflow-auto rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
          <tr>
            <th class="px-3.5 py-2.5">No. Distribusi</th>
            <th class="px-3.5 py-2.5">Tanggal</th>
            <th class="px-3.5 py-2.5">Rute (Asal &rarr; Tujuan)</th>
            <th class="px-3.5 py-2.5">Sumber</th>
            <th class="px-3.5 py-2.5 text-right">Baris Batch</th>
            <th class="px-3.5 py-2.5">Status</th>
            <th class="px-3.5 py-2.5 text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#if isLoading}
            <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Memuat dokumen distribusi...</td></tr>
          {:else if distributions.length === 0}
            <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Belum ada dokumen distribusi.</td></tr>
          {:else}
            {#each distributions as d (d.id)}
              <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/60">
                <td class="px-3.5 py-2.5 font-mono font-bold whitespace-nowrap">{d.distribution_number}</td>
                <td class="px-3.5 py-2.5 font-mono whitespace-nowrap">{d.distribution_date}</td>
                <td class="px-3.5 py-2.5">
                  <span class="font-medium">{storageName(d.from_storage_id)}</span>
                  <ArrowRight class="w-3 h-3 inline mx-1 text-[#747775]" />
                  <span class="font-medium">{storageName(d.to_storage_id)}</span>
                </td>
                <td class="px-3.5 py-2.5 text-[11px]">{d.distribution_request_id ? 'Permintaan Unit' : 'Langsung'}</td>
                <td class="px-3.5 py-2.5 text-right font-mono">{(d.items || []).length}</td>
                <td class="px-3.5 py-2.5 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded-full text-[10px] font-bold {distBadge[d.status]}">{d.status}</span>
                  {#if d.has_discrepancy}
                    <span class="ml-1 px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-orange-100 text-orange-800 dark:bg-orange-950/60 dark:text-orange-300">Selisih</span>
                  {/if}
                </td>
                <td class="px-3.5 py-2.5 text-right whitespace-nowrap">
                  <M3Button variant="tonal" size="sm" onclick={() => openDistDetail(d.id)}>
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
        <span>Total: <strong>{distTotalItems}</strong> dokumen &bull; Halaman <strong>{distPage}</strong> / {distTotalPages}</span>
        <div class="flex items-center gap-1.5">
          <M3Button variant="outlined" size="sm" disabled={distPage <= 1 || isLoading} onclick={() => { distPage--; void loadCurrentTab(); }}>Sebelumnya</M3Button>
          <M3Button variant="outlined" size="sm" disabled={distPage >= distTotalPages || isLoading} onclick={() => { distPage++; void loadCurrentTab(); }}>Berikutnya</M3Button>
        </div>
      </div>
    </div>
  {/if}
</div>

<M3Modal isOpen={reqDetailOpen} title={selectedReq ? `Permintaan ${selectedReq.request_number}` : 'Detail'} subtitle={selectedReq ? `Status: ${selectedReq.status} • Prioritas: ${selectedReq.priority}` : ''} size="4xl" icon={ClipboardList} onClose={() => (reqDetailOpen = false)}>
  {#if reqDetailErr}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs">{reqDetailErr}</div>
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
    </div>
  {/if}
  {#snippet footer()}
    {#if selectedReq?.status === 'PROPOSED' && canManage}
      <M3Button variant="outlined" size="sm" onclick={() => openReasonModal('reject_req', selectedReq!.id)}>
        <XCircle class="w-4 h-4 text-rose-600" />
        <span>Tolak Gudang</span>
      </M3Button>
      <M3Button size="sm" onclick={() => startProcessRequest(selectedReq!)}>
        <Truck class="w-4 h-4" />
        <span>Proses Distribusi</span>
      </M3Button>
    {:else if selectedReq?.status === 'PROCESSED' && canManage}
      <M3Button variant="outlined" size="sm" onclick={() => openReasonModal('close_req', selectedReq!.id)}>
        <CheckCircle class="w-4 h-4" />
        <span>Tutup Permintaan</span>
      </M3Button>
      <M3Button size="sm" onclick={() => startProcessRequest(selectedReq!)}>
        <Truck class="w-4 h-4" />
        <span>Kirim Lanjutan</span>
      </M3Button>
    {:else}
      <M3Button variant="text" onclick={() => (reqDetailOpen = false)}>Tutup</M3Button>
    {/if}
  {/snippet}
</M3Modal>

<DistributionFormModal
  isOpen={distFormOpen}
  fromRequest={distFromRequest}
  editing={editingDist}
  {storages}
  {catalogItems}
  onClose={() => (distFormOpen = false)}
  onSaved={(doc, mode) => {
    showToast(`Distribusi ${doc.distribution_number} berhasil ${mode === 'edit' ? 'diperbarui' : 'dibuat (OPEN)'}.`);
    activeTab = 'documents';
    void loadCurrentTab();
  }}
/>

<DistributionDetailModal
  isOpen={distDetailOpen}
  distribution={selectedDist}
  {storages}
  {catalogItems}
  {isProcessing}
  errorMsg={distDetailErr}
  onClose={() => (distDetailOpen = false)}
  onEdit={(d) => {
    distDetailOpen = false;
    distFromRequest = null;
    editingDist = d;
    distFormOpen = true;
  }}
  onApprove={handleApprove}
  onDeliver={handleDeliver}
  onOpenConfirm={() => {}}
  onCancel={(d) => openReasonModal('cancel_dist', d.id)}
/>

<M3Modal
  isOpen={reasonModalOpen}
  title={reasonAction === 'reject_req' ? 'Tolak Permintaan Distribusi' : reasonAction === 'close_req' ? 'Tutup Permintaan Distribusi' : 'Batalkan Distribusi'}
  size="md"
  icon={XCircle}
  onClose={() => (reasonModalOpen = false)}
  onsubmit={submitReasonModal}
>
  <div class="space-y-2 text-xs">
    <label for="proc-reason-input" class="block font-semibold">
      Alasan / Keterangan {#if reasonAction === 'reject_req'}<span class="text-rose-600">*</span>{/if}
    </label>
    <textarea id="proc-reason-input" rows="3" bind:value={reasonText} required={reasonAction === 'reject_req'} placeholder="Masukkan keterangan..." class="w-full px-3 py-2 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs"></textarea>
  </div>
  {#snippet footer()}
    <M3Button variant="text" type="button" onclick={() => (reasonModalOpen = false)}>Tutup</M3Button>
    <M3Button variant="filled" type="submit" disabled={isProcessing}>Konfirmasi</M3Button>
  {/snippet}
</M3Modal>

{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white text-xs font-semibold shadow-lg flex items-center gap-2">
    <CheckCircle class="w-4 h-4 shrink-0" />
    <span>{successMsg}</span>
  </div>
{/if}
