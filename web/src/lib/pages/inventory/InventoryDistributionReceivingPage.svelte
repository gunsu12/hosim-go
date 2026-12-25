<script lang="ts">
  import { onMount } from 'svelte';
  import {
    PackageCheck,
    RefreshCw,
    Eye,
    CheckCircle,
    AlertTriangle,
    ArrowRight,
    Layers,
  } from '@lucide/svelte';
  import {
    listStorages,
    listBalances,
    listDistributions,
    getDistributionById,
  } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import DistributionDetailModal from './components/DistributionDetailModal.svelte';
  import DistributionConfirmModal from './components/DistributionConfirmModal.svelte';
  import type {
    StorageRecord,
    StockBalanceRecord,
    DistributionRecord,
    DistributionStatus,
  } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let distributions = $state<DistributionRecord[]>([]);
  let statusFilter = $state<'DELIVERED' | 'CONFIRMED' | 'REJECTED'>('DELIVERED');
  let toStorageFilter = $state('');

  let virtualBalances = $state<StockBalanceRecord[]>([]);
  let showVirtualBalances = $state(false);

  let countWaiting = $state(0);
  let countConfirmed = $state(0);
  let countRejected = $state(0);

  let isLoading = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  let page = $state(1);
  let totalPages = $state(1);
  let totalItems = $state(0);
  const PAGE_LIMIT = 25;

  let detailOpen = $state(false);
  let selectedDist = $state<DistributionRecord | null>(null);
  let confirmOpen = $state(false);
  let confirmTarget = $state<DistributionRecord | null>(null);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const virtualStorage = $derived(storages.find((s) => s.storage_type === 'virtual') || null);
  const canReadBalances = $derived(auth.hasPermission('inventory:read'));
  const canConfirm = $derived(
    auth.hasPermission('inventory:distribution:confirm') || auth.hasPermission('inventory:manage'),
  );

  const destOptions = $derived([
    { value: '', label: 'Semua Unit / Depo Tujuan' },
    ...storages
      .filter((s) => s.storage_type !== 'virtual')
      .map((s) => ({ value: s.id, label: `${s.name} (${s.storage_type})` })),
  ]);

  const storageName = (id: string) => storageMap.get(id)?.name || id;
  const itemLabel = (id: string) => {
    const it = itemMap.get(id);
    return it ? `${it.code} — ${it.name}` : id;
  };
  const fmtQty = (v: string | number | undefined) =>
    Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });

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
    toastTimer = setTimeout(() => { successMsg = ''; }, 3800);
  }

  async function refreshCounts() {
    try {
      const [w, c, r] = await Promise.all([
        listDistributions({ status: 'DELIVERED', to_storage_id: toStorageFilter || undefined, limit: 1 }),
        listDistributions({ status: 'CONFIRMED', to_storage_id: toStorageFilter || undefined, limit: 1 }),
        listDistributions({ status: 'REJECTED', to_storage_id: toStorageFilter || undefined, limit: 1 }),
      ]);
      countWaiting = w.meta.total_items;
      countConfirmed = c.meta.total_items;
      countRejected = r.meta.total_items;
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

  async function fetchList() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listDistributions({
        status: statusFilter,
        to_storage_id: toStorageFilter || undefined,
        page,
        limit: PAGE_LIMIT,
      });
      distributions = res.data;
      totalPages = Math.max(1, res.meta.total_pages || 1);
      totalItems = res.meta.total_items;
      if (showVirtualBalances) await loadVirtualBalances();
      await refreshCounts();
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar penerimaan distribusi';
    } finally {
      isLoading = false;
    }
  }

  async function openDetail(id: string) {
    try {
      selectedDist = await getDistributionById(id);
      detailOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail distribusi';
    }
  }

  async function openConfirm(d: DistributionRecord) {
    try {
      confirmTarget = d.items?.length ? d : await getDistributionById(d.id);
      detailOpen = false;
      confirmOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat item distribusi';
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
      await fetchList();
    })();
    return () => {
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

<div class="flex flex-col gap-5 w-full">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-emerald-100 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300 flex items-center justify-center shrink-0">
        <PackageCheck class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Konfirmasi Penerimaan Distribusi
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Konfirmasi penerimaan barang dari lokasi virtual transit ke unit tujuan (penuh, parsial dengan pengembalian selisih, atau tolak semua).
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      {#if canReadBalances}
        <M3Button variant="outlined" size="sm" onclick={toggleVirtualBalances}>
          <Layers class="w-3.5 h-3.5" />
          <span>{showVirtualBalances ? 'Sembunyikan Saldo Virtual' : 'Saldo Virtual Transit'}</span>
        </M3Button>
      {/if}
      <M3Button variant="outlined" size="sm" onclick={fetchList} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
    </div>
  </div>

  <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
    <button type="button" class="text-left p-4 rounded-2xl bg-amber-50/70 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 cursor-pointer" onclick={() => { statusFilter = 'DELIVERED'; fetchList(); }}>
      <div class="text-[11px] font-semibold text-amber-800 dark:text-amber-300">Menunggu Konfirmasi (Transit Virtual)</div>
      <div class="text-2xl font-bold text-amber-700 dark:text-amber-300 mt-1 tabular-nums">{countWaiting}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-emerald-50/70 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-800/60 cursor-pointer" onclick={() => { statusFilter = 'CONFIRMED'; fetchList(); }}>
      <div class="text-[11px] font-semibold text-emerald-800 dark:text-emerald-300">Sudah Dikonfirmasi (CONFIRMED)</div>
      <div class="text-2xl font-bold text-emerald-700 dark:text-emerald-300 mt-1 tabular-nums">{countConfirmed}</div>
    </button>
    <button type="button" class="text-left p-4 rounded-2xl bg-rose-50/70 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800/60 cursor-pointer" onclick={() => { statusFilter = 'REJECTED'; fetchList(); }}>
      <div class="text-[11px] font-semibold text-rose-800 dark:text-rose-300">Ditolak / Dikembalikan (REJECTED)</div>
      <div class="text-2xl font-bold text-rose-700 dark:text-rose-300 mt-1 tabular-nums">{countRejected}</div>
    </button>
  </div>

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

  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex flex-wrap items-center gap-1.5">
      {#each [['DELIVERED', 'Menunggu Konfirmasi'], ['CONFIRMED', 'Dikonfirmasi'], ['REJECTED', 'Ditolak']] as [val, label] (val)}
        <button type="button" class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {statusFilter === val ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}" onclick={() => { statusFilter = val as 'DELIVERED' | 'CONFIRMED' | 'REJECTED'; page = 1; fetchList(); }}>
          {label}
        </button>
      {/each}
    </div>
    <div class="w-72">
      <M3Select id="rcv-dest-filter" options={destOptions} bind:value={toStorageFilter} searchable onchange={() => { page = 1; void fetchList(); }} />
    </div>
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
          <th class="px-3.5 py-2.5">No. Distribusi</th>
          <th class="px-3.5 py-2.5">Waktu Kirim</th>
          <th class="px-3.5 py-2.5">Gudang Asal &rarr; Unit Tujuan</th>
          <th class="px-3.5 py-2.5 text-right">Baris Batch</th>
          <th class="px-3.5 py-2.5">Status</th>
          <th class="px-3.5 py-2.5 text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="6" class="px-4 py-8 text-center text-[#747775]">Memuat data penerimaan...</td></tr>
        {:else if distributions.length === 0}
          <tr><td colspan="6" class="px-4 py-8 text-center text-[#747775]">Tidak ada data distribusi pada status ini.</td></tr>
        {:else}
          {#each distributions as d (d.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/60">
              <td class="px-3.5 py-2.5 font-mono font-bold whitespace-nowrap">{d.distribution_number}</td>
              <td class="px-3.5 py-2.5 font-mono whitespace-nowrap">{d.delivered_at ? d.delivered_at.slice(0, 16).replace('T', ' ') : d.distribution_date}</td>
              <td class="px-3.5 py-2.5">
                <span class="font-medium">{storageName(d.from_storage_id)}</span>
                <ArrowRight class="w-3 h-3 inline mx-1 text-[#747775]" />
                <span class="font-bold text-indigo-700 dark:text-indigo-300">{storageName(d.to_storage_id)}</span>
              </td>
              <td class="px-3.5 py-2.5 text-right font-mono">{(d.items || []).length}</td>
              <td class="px-3.5 py-2.5 whitespace-nowrap">
                <span class="px-2 py-0.5 rounded-full text-[10px] font-bold {distBadge[d.status]}">{d.status}</span>
                {#if d.has_discrepancy}
                  <span class="ml-1 px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-orange-100 text-orange-800 dark:bg-orange-950/60 dark:text-orange-300">Selisih</span>
                {/if}
              </td>
              <td class="px-3.5 py-2.5 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <M3Button variant="outlined" size="sm" onclick={() => openDetail(d.id)}>
                    <Eye class="w-3.5 h-3.5" />
                    <span>Detail</span>
                  </M3Button>
                  {#if d.status === 'DELIVERED' && canConfirm}
                    <M3Button size="sm" onclick={() => openConfirm(d)}>
                      <PackageCheck class="w-3.5 h-3.5" />
                      <span>Konfirmasi</span>
                    </M3Button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
    <div class="px-4 py-2.5 bg-[#f8fafd] dark:bg-[#28292a] border-t border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between text-[11px] text-[#747775]">
      <span>Total: <strong>{totalItems}</strong> dokumen &bull; Halaman <strong>{page}</strong> / {totalPages}</span>
      <div class="flex items-center gap-1.5">
        <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page--; void fetchList(); }}>Sebelumnya</M3Button>
        <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page++; void fetchList(); }}>Berikutnya</M3Button>
      </div>
    </div>
  </div>
</div>

<DistributionDetailModal
  isOpen={detailOpen}
  distribution={selectedDist}
  {storages}
  {catalogItems}
  onClose={() => (detailOpen = false)}
  onEdit={() => {}}
  onApprove={() => {}}
  onDeliver={() => {}}
  onOpenConfirm={(d) => void openConfirm(d)}
  onCancel={() => {}}
/>

<DistributionConfirmModal
  isOpen={confirmOpen}
  distribution={confirmTarget}
  {storages}
  {catalogItems}
  onClose={() => (confirmOpen = false)}
  onResolved={(doc, mode) => {
    showToast(
      mode === 'confirm'
        ? `Distribusi ${doc.distribution_number} berhasil dikonfirmasi${doc.has_discrepancy ? ' (selisih dikembalikan ke gudang asal)' : ''}.`
        : `Distribusi ${doc.distribution_number} ditolak dan dikembalikan ke gudang asal.`,
    );
    void fetchList();
  }}
/>

{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white text-xs font-semibold shadow-lg flex items-center gap-2">
    <CheckCircle class="w-4 h-4 shrink-0" />
    <span>{successMsg}</span>
  </div>
{/if}
