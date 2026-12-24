<script lang="ts">
  import { onMount } from 'svelte';
  import {
    CalendarClock,
    RefreshCw,
    ShieldAlert,
    ShieldCheck,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
    Undo2,
  } from '@lucide/svelte';
  import { listStorages, listExpiringBatches, updateBatchStatus } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import type { ExpiringBatchRecord, StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    onNavigate?: (navId: string) => void;
  }

  let { onNavigate }: Props = $props();

  let batches = $state<ExpiringBatchRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);

  let filterStorageId = $state('');
  let filterDays = $state(90);
  let filterOnlyActive = $state(true);
  let page = $state(1);
  let totalItems = $state(0);
  let totalPages = $state(1);
  const limit = 20;

  let isLoading = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  // Quarantine modal
  let statusModalOpen = $state(false);
  let targetBatch = $state<ExpiringBatchRecord | null>(null);
  let targetNextActive = $state(false);
  let statusReason = $state('');
  let statusError = $state('');
  let isSavingStatus = $state(false);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));

  const storageOptions = $derived([
    { value: '', label: 'Semua Gudang & Depo' },
    ...storages.map((s) => ({ value: s.id, label: s.name })),
  ]);

  const expiryTabs = [
    { days: 30, label: 'Kritis (<= 30 hr)' },
    { days: 90, label: 'Waspada (<= 90 hr)' },
    { days: 180, label: 'Pantau (<= 180 hr)' },
    { days: 365, label: '1 Tahun' },
  ];

  const statusBadge: Record<string, string> = {
    EXPIRED: 'bg-rose-100 text-rose-800 dark:bg-rose-950/60 dark:text-rose-300',
    CRITICAL_30D: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    WARNING_90D: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-950/60 dark:text-yellow-300',
    SAFE: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
  };

  function showToast(msg: string) {
    successMsg = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      successMsg = '';
    }, 3500);
  }

  function formatIDR(v: string | number) {
    return new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(Number(v) || 0);
  }

  async function fetchBatches() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listExpiringBatches({
        storage_id: filterStorageId || undefined,
        days: filterDays,
        include_expired: true,
        only_active: filterOnlyActive,
        page,
        limit,
      });
      batches = res.data;
      totalItems = res.meta?.total_items ?? batches.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar batch kedaluwarsa';
    } finally {
      isLoading = false;
    }
  }

  function openStatusModal(b: ExpiringBatchRecord) {
    targetBatch = b;
    targetNextActive = !b.is_active;
    statusReason = '';
    statusError = '';
    statusModalOpen = true;
  }

  async function handleSubmitStatus(e: SubmitEvent) {
    e.preventDefault();
    if (!targetBatch || isSavingStatus) return;
    if (!statusReason.trim()) {
      statusError = 'Alasan wajib diisi.';
      return;
    }
    isSavingStatus = true;
    statusError = '';
    try {
      await updateBatchStatus(targetBatch.batch_id, {
        is_active: targetNextActive,
        reason: statusReason.trim(),
      });
      showToast(
        targetNextActive
          ? `Batch ${targetBatch.batch_number} diaktifkan kembali.`
          : `Batch ${targetBatch.batch_number} berhasil dikarantina.`,
      );
      statusModalOpen = false;
      await fetchBatches();
    } catch (err) {
      statusError = err instanceof Error ? err.message : 'Gagal memperbarui status batch.';
    } finally {
      isSavingStatus = false;
    }
  }

  onMount(async () => {
    try {
      const [st, it] = await Promise.all([
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500 }),
      ]);
      storages = st;
      catalogItems = it.data || [];
    } catch {
      // ignore lookup errors
    }
    await fetchBatches();
  });
</script>

<div class="w-full h-full flex flex-col gap-4 p-4 sm:p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-10 h-10 rounded-2xl bg-amber-100 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 flex items-center justify-center">
        <CalendarClock class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Monitoring Near-Expiry & Karantina Batch</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Pantau obat/BMHP mendekati atau melewati kedaluwarsa sebelum retur PBF atau write-off</p>
      </div>
    </div>
    <div class="flex items-center gap-2">
      {#if onNavigate}
        <M3Button variant="tonal" size="sm" onclick={() => onNavigate('procurement-returns')}>
          <Undo2 class="w-4 h-4" /><span>Retur PBF</span>
        </M3Button>
        <M3Button variant="outlined" size="sm" onclick={() => onNavigate('inventory-opnames')}>
          <span>Stock Opname / Write-Off</span>
        </M3Button>
      {/if}
    </div>
  </div>

  <!-- Filter Pills + Single-Row Bar -->
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex flex-wrap items-center gap-1.5">
      {#each expiryTabs as tab (tab.days)}
        <button
          type="button"
          class="px-3 h-8 rounded-full text-xs font-semibold transition-all cursor-pointer {filterDays === tab.days ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
          onclick={() => { filterDays = tab.days; page = 1; fetchBatches(); }}
        >
          {tab.label}
        </button>
      {/each}
      <button
        type="button"
        class="px-3 h-8 rounded-full text-xs font-semibold transition-all cursor-pointer {!filterOnlyActive ? 'bg-slate-800 text-white dark:bg-slate-200 dark:text-slate-900' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        onclick={() => { filterOnlyActive = !filterOnlyActive; page = 1; fetchBatches(); }}
      >
        {filterOnlyActive ? 'Hanya Batch Aktif' : 'Termasuk Karantina'}
      </button>
    </div>

    <div class="flex items-center gap-2">
      <div class="w-56">
        <M3Select
          id="exp-storage"
          options={storageOptions}
          bind:value={filterStorageId}
          onchange={() => { page = 1; fetchBatches(); }}
        />
      </div>
      <M3Button variant="outlined" size="sm" onclick={fetchBatches} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
      </M3Button>
    </div>
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" /><span>{errorMsg}</span>
    </div>
  {/if}

  <div class="flex-1 overflow-auto rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5] sticky top-0">
        <tr>
          <th class="px-3.5 py-2.5">Item</th>
          <th class="px-3.5 py-2.5">Lokasi</th>
          <th class="px-3.5 py-2.5">Batch</th>
          <th class="px-3.5 py-2.5">ED (Sisa Hari)</th>
          <th class="px-3.5 py-2.5">Status ED</th>
          <th class="px-3.5 py-2.5 text-right">Qty</th>
          <th class="px-3.5 py-2.5 text-right">Nilai Stok</th>
          <th class="px-3.5 py-2.5">Aktif</th>
          <th class="px-3.5 py-2.5 text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="9" class="px-4 py-8 text-center text-[#747775]">Memuat daftar batch...</td></tr>
        {:else if batches.length === 0}
          <tr><td colspan="9" class="px-4 py-8 text-center text-[#747775]">Tidak ada batch mendekati kedaluwarsa pada rentang ini.</td></tr>
        {:else}
          {#each batches as b (b.batch_id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/60">
              <td class="px-3.5 py-2.5">
                <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{itemMap.get(b.item_id)?.name || b.item_id}</div>
                <div class="font-mono text-[10px] text-[#747775]">{itemMap.get(b.item_id)?.code || ''}</div>
              </td>
              <td class="px-3.5 py-2.5">{storageMap.get(b.storage_id) || b.storage_id}</td>
              <td class="px-3.5 py-2.5 font-mono font-semibold">{b.batch_number}</td>
              <td class="px-3.5 py-2.5 font-mono">
                {b.expired_date}
                <span class="text-[10px] text-[#747775]">({b.days_until_expiry < 0 ? `Lewat ${Math.abs(b.days_until_expiry)} hr` : `${b.days_until_expiry} hr`})</span>
              </td>
              <td class="px-3.5 py-2.5">
                <span class="px-2 py-0.5 rounded-full text-[10px] font-bold {statusBadge[b.expiry_status] || statusBadge.SAFE}">
                  {b.expiry_status}
                </span>
              </td>
              <td class="px-3.5 py-2.5 text-right font-mono">{Number(b.quantity)}</td>
              <td class="px-3.5 py-2.5 text-right font-mono font-semibold">{formatIDR(b.stock_value)}</td>
              <td class="px-3.5 py-2.5">
                {#if b.is_active}
                  <span class="px-2 py-0.5 rounded-full text-[10px] font-bold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">AKTIF</span>
                {:else}
                  <span class="px-2 py-0.5 rounded-full text-[10px] font-bold bg-slate-200 text-slate-700 dark:bg-slate-700 dark:text-slate-200">KARANTINA</span>
                {/if}
              </td>
              <td class="px-3.5 py-2.5 text-right">
                {#if auth.hasPermission('inventory:manage')}
                  <M3Button variant="tonal" size="sm" onclick={() => openStatusModal(b)}>
                    {#if b.is_active}
                      <ShieldAlert class="w-3.5 h-3.5 text-amber-600" /><span>Karantina</span>
                    {:else}
                      <ShieldCheck class="w-3.5 h-3.5 text-emerald-600" /><span>Aktifkan</span>
                    {/if}
                  </M3Button>
                {/if}
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <div class="flex items-center justify-between text-xs text-[#747775]">
    <span>Total {totalItems} batch</span>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" disabled={page <= 1} onclick={() => { page--; fetchBatches(); }}>
        <ChevronLeft class="w-4 h-4" />
      </M3Button>
      <span class="font-mono">{page} / {totalPages}</span>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages} onclick={() => { page++; fetchBatches(); }}>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<M3Modal
  isOpen={statusModalOpen}
  title={targetNextActive ? 'Aktifkan Kembali Batch' : 'Karantina Batch Stok'}
  subtitle={targetBatch ? `Batch ${targetBatch.batch_number} • ED ${targetBatch.expired_date}` : ''}
  size="md"
  icon={targetNextActive ? ShieldCheck : ShieldAlert}
  onClose={() => (statusModalOpen = false)}
  onsubmit={handleSubmitStatus}
>
  {#if statusError}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs">{statusError}</div>
  {/if}
  <div>
    <label for="batch-reason" class="block text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">Alasan <span class="text-rose-500">*</span></label>
    <textarea id="batch-reason" rows="3" required bind:value={statusReason} placeholder="Contoh: Obat mendekati ED, dipisahkan untuk retur PBF" class="w-full p-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs"></textarea>
  </div>
  {#snippet footer()}
    <M3Button variant="text" onclick={() => (statusModalOpen = false)} disabled={isSavingStatus}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSavingStatus}>{isSavingStatus ? 'Menyimpan...' : 'Simpan'}</M3Button>
  {/snippet}
</M3Modal>

{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white text-xs font-semibold shadow-lg flex items-center gap-2">
    <CheckCircle class="w-4 h-4" /><span>{successMsg}</span>
  </div>
{/if}
