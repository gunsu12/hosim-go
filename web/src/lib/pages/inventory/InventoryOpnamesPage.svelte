<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ClipboardList,
    Plus,
    RefreshCw,
    Eye,
    Pencil,
    CheckCircle2,
    XCircle,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listStorages,
    listStockOpnames,
    getStockOpnameById,
    postStockOpname,
    cancelStockOpname,
  } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import OpnameFormModal from './components/OpnameFormModal.svelte';
  import { createIdempotencyKey } from '$lib/components/procurement/utils';
  import type { OpnameRecord, OpnameStatus, StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let docs = $state<OpnameRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let filterStatus = $state<OpnameStatus | ''>('');
  let page = $state(1);
  let totalItems = $state(0);
  let totalPages = $state(1);
  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let detailErr = $state('');
  let successMsg = $state('');
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  let formOpen = $state(false);
  let editing = $state<OpnameRecord | null>(null);
  let detailOpen = $state(false);
  let selected = $state<OpnameRecord | null>(null);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i.name])));

  const statusBadge: Record<OpnameStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    POSTED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    CANCELLED: 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300',
  };

  function showToast(msg: string) {
    successMsg = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { successMsg = ''; }, 3500);
  }

  function formatIDR(v: string | number) {
    return new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(Number(v) || 0);
  }

  async function fetchDocs() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listStockOpnames({ status: filterStatus || undefined, page, limit: 20 });
      docs = res.data;
      totalItems = res.meta?.total_items ?? docs.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar stock opname';
    } finally {
      isLoading = false;
    }
  }

  async function openDetail(d: OpnameRecord) {
    detailErr = '';
    try {
      selected = await getStockOpnameById(d.id);
      detailOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail opname';
    }
  }

  async function handlePost() {
    if (!selected || isProcessing) return;
    const ok = await confirmDialog({
      title: 'Posting Stock Opname',
      message: `Posting ${selected.opname_number} (${selected.opname_type})? Stok batch akan disesuaikan dan jurnal SYSTEM_INVENTORY otomatis diterbitkan.`,
      confirmText: 'Post Sekarang',
    });
    if (!ok) return;
    isProcessing = true;
    detailErr = '';
    try {
      selected = await postStockOpname(selected.id, createIdempotencyKey(`opn-${selected.id}`));
      showToast(`Dokumen ${selected.opname_number} berhasil diposting.`);
      await fetchDocs();
    } catch (e) {
      detailErr = e instanceof Error ? e.message : 'Gagal memposting stock opname';
    } finally {
      isProcessing = false;
    }
  }

  async function handleCancel() {
    if (!selected || isProcessing) return;
    const ok = await confirmDialog({
      title: 'Batalkan Draf Opname',
      message: `Batalkan draf ${selected.opname_number}?`,
      variant: 'danger',
      confirmText: 'Ya, Batalkan',
    });
    if (!ok) return;
    isProcessing = true;
    detailErr = '';
    try {
      selected = await cancelStockOpname(selected.id, 'Dibatalkan operator');
      showToast(`Draf ${selected.opname_number} dibatalkan.`);
      await fetchDocs();
    } catch (e) {
      detailErr = e instanceof Error ? e.message : 'Gagal membatalkan draf';
    } finally {
      isProcessing = false;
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
      // ignore
    }
    await fetchDocs();
  });
</script>

<div class="w-full h-full flex flex-col gap-4 p-4 sm:p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-10 h-10 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/30 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center">
        <ClipboardList class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Stock Opname, Saldo Awal & Write-Off</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Penyesuaian stok fisik dengan jurnal otomatis SYSTEM_INVENTORY</p>
      </div>
    </div>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchDocs} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
      </M3Button>
      {#if auth.hasPermission('inventory:opname:manage') || auth.hasPermission('inventory:manage')}
        <M3Button size="sm" onclick={() => { editing = null; formOpen = true; }}>
          <Plus class="w-4 h-4" /><span>Buat Dokumen</span>
        </M3Button>
      {/if}
    </div>
  </div>

  <div class="flex flex-wrap items-center gap-1.5">
    {#each [['', 'Semua'], ['DRAFT', 'Draft'], ['POSTED', 'Posted'], ['CANCELLED', 'Batal']] as [val, label] (val)}
      <button
        type="button"
        class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {filterStatus === val ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        onclick={() => { filterStatus = val as OpnameStatus | ''; page = 1; fetchDocs(); }}
      >
        {label}
      </button>
    {/each}
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4" /><span>{errorMsg}</span>
    </div>
  {/if}

  <div class="flex-1 overflow-auto rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
        <tr>
          <th class="px-3.5 py-2.5">Nomor</th>
          <th class="px-3.5 py-2.5">Jenis</th>
          <th class="px-3.5 py-2.5">Gudang</th>
          <th class="px-3.5 py-2.5">Tanggal</th>
          <th class="px-3.5 py-2.5">Akun Lawan</th>
          <th class="px-3.5 py-2.5 text-right">Nilai Selisih</th>
          <th class="px-3.5 py-2.5">Status</th>
          <th class="px-3.5 py-2.5 text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat data...</td></tr>
        {:else if docs.length === 0}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Belum ada dokumen stock opname.</td></tr>
        {:else}
          {#each docs as d (d.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/60">
              <td class="px-3.5 py-2.5 font-mono font-bold">{d.opname_number}</td>
              <td class="px-3.5 py-2.5">{d.opname_type}</td>
              <td class="px-3.5 py-2.5">{storageMap.get(d.storage_id) || d.storage_id}</td>
              <td class="px-3.5 py-2.5 font-mono">{d.opname_date}</td>
              <td class="px-3.5 py-2.5 font-mono">{d.contra_coa_code}</td>
              <td class="px-3.5 py-2.5 text-right font-mono font-semibold">{formatIDR(d.total_variance_value)}</td>
              <td class="px-3.5 py-2.5">
                <span class="px-2 py-0.5 rounded-full text-[10px] font-bold {statusBadge[d.status]}">{d.status}</span>
              </td>
              <td class="px-3.5 py-2.5 text-right">
                <M3Button variant="tonal" size="sm" onclick={() => openDetail(d)}>
                  <Eye class="w-3.5 h-3.5" /><span>Detail</span>
                </M3Button>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <div class="flex items-center justify-between text-xs text-[#747775]">
    <span>Total {totalItems} dokumen</span>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" disabled={page <= 1} onclick={() => { page--; fetchDocs(); }}><ChevronLeft class="w-4 h-4" /></M3Button>
      <span class="font-mono">{page} / {totalPages}</span>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages} onclick={() => { page++; fetchDocs(); }}><ChevronRight class="w-4 h-4" /></M3Button>
    </div>
  </div>
</div>

<OpnameFormModal
  isOpen={formOpen}
  {editing}
  {storages}
  {catalogItems}
  onClose={() => { formOpen = false; editing = null; }}
  onSuccess={async (msg) => { showToast(msg); await fetchDocs(); }}
/>

<M3Modal
  isOpen={detailOpen}
  title={selected ? `Detail ${selected.opname_number}` : 'Detail Opname'}
  subtitle={selected ? `${selected.opname_type} • ${selected.status}` : ''}
  size="4xl"
  icon={ClipboardList}
  onClose={() => (detailOpen = false)}
>
  {#if detailErr}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs">{detailErr}</div>
  {/if}
  {#if selected}
    <div class="space-y-4 text-xs">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div><span class="text-[#747775]">Gudang</span><div class="font-semibold">{storageMap.get(selected.storage_id) || selected.storage_id}</div></div>
        <div><span class="text-[#747775]">Tanggal</span><div class="font-mono font-semibold">{selected.opname_date}</div></div>
        <div><span class="text-[#747775]">Akun Lawan</span><div class="font-mono font-semibold">{selected.contra_coa_code}</div></div>
        <div><span class="text-[#747775]">Total Selisih</span><div class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{formatIDR(selected.total_variance_value)}</div></div>
      </div>
      <div class="text-xs"><span class="text-[#747775]">Alasan:</span> {selected.reason}</div>
      {#if selected.journal_entry_id}
        <div class="text-xs"><span class="text-[#747775]">Ref. Jurnal:</span> <span class="font-mono">{selected.journal_entry_id}</span></div>
      {/if}
      <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3 py-2">Item</th>
              <th class="px-3 py-2">Batch / ED</th>
              <th class="px-3 py-2 text-right">Sistem</th>
              <th class="px-3 py-2 text-right">Fisik</th>
              <th class="px-3 py-2 text-right">Selisih</th>
              <th class="px-3 py-2 text-right">Nilai Selisih</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each selected.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2">{itemMap.get(it.item_id) || it.item_id}</td>
                <td class="px-3 py-2 font-mono">{it.batch_number} ({it.expired_date})</td>
                <td class="px-3 py-2 text-right font-mono">{Number(it.system_qty)}</td>
                <td class="px-3 py-2 text-right font-mono">{Number(it.physical_qty)}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold {Number(it.variance_qty) < 0 ? 'text-rose-600' : 'text-emerald-600'}">{Number(it.variance_qty)}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold">{formatIDR(it.variance_value)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
  {#snippet footer()}
    {#if selected && selected.status === 'DRAFT' && (auth.hasPermission('inventory:opname:manage') || auth.hasPermission('inventory:manage'))}
      <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={handleCancel}><XCircle class="w-4 h-4 text-rose-600" /><span>Batalkan</span></M3Button>
      <M3Button variant="tonal" size="sm" disabled={isProcessing} onclick={() => { editing = selected; detailOpen = false; formOpen = true; }}><Pencil class="w-4 h-4" /><span>Ubah Draf</span></M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={handlePost}><CheckCircle2 class="w-4 h-4" /><span>{isProcessing ? 'Memproses...' : 'Post Opname'}</span></M3Button>
    {/if}
  {/snippet}
</M3Modal>

{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white text-xs font-semibold shadow-lg flex items-center gap-2">
    <CheckCircle class="w-4 h-4" /><span>{successMsg}</span>
  </div>
{/if}
