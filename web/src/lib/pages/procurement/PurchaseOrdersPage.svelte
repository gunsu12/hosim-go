<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ShoppingCart,
    Plus,
    RefreshCw,
    Eye,
    Pencil,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import { listPurchaseOrders, listSuppliers } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import POFormModal from '$lib/components/procurement/POFormModal.svelte';
  import PODetailModal from '$lib/components/procurement/PODetailModal.svelte';
  import { PO_STATUS_BADGE, formatIDR } from '$lib/components/procurement/poHelpers';
  import type {
    PORecord,
    POStatus,
    OrderCategory,
    SupplierRecord,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let orders = $state<PORecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);

  let search = $state('');
  let filterStatus = $state<POStatus | ''>('');
  let filterCategory = $state<OrderCategory | ''>('');
  let page = $state(1);
  let totalItems = $state(0);
  let totalPages = $state(1);
  const limit = 20;
  let isLoading = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  let formModalOpen = $state(false);
  let editingPOId = $state<string | null>(null);

  let detailModalOpen = $state(false);
  let detailPOId = $state<string | null>(null);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));

  function showSuccess(msg: string) {
    successMsg = msg;
    if (successTimer) clearTimeout(successTimer);
    successTimer = setTimeout(() => {
      successMsg = '';
      successTimer = null;
    }, 3500);
  }

  async function loadLookups() {
    try {
      const [supRes, stList, itRes] = await Promise.all([
        listSuppliers({ limit: 200, is_active: true }),
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500, is_active: true }),
      ]);
      suppliers = supRes.data;
      storages = stList;
      catalogItems = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data referensi PO';
    }
  }

  async function fetchPOs() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listPurchaseOrders({
        search: search.trim() || undefined,
        status: filterStatus || undefined,
        order_category: filterCategory || undefined,
        page,
        limit,
      });
      orders = res.data;
      totalItems = res.meta?.total_items ?? orders.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar PO';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    errorMsg = '';
    editingPOId = null;
    formModalOpen = true;
  }

  function openEdit(po: PORecord) {
    errorMsg = '';
    editingPOId = po.id;
    formModalOpen = true;
  }

  function openDetail(po: PORecord) {
    errorMsg = '';
    detailPOId = po.id;
    detailModalOpen = true;
  }

  async function handleFormSaved(msg: string) {
    formModalOpen = false;
    showSuccess(msg);
    await Promise.all([fetchPOs(), loadLookups()]);
  }

  async function handleDetailChanged(msg: string) {
    showSuccess(msg);
    await fetchPOs();
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchPOs();
    })();
    return () => {
      if (successTimer) clearTimeout(successTimer);
    };
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div
        class="w-11 h-11 rounded-2xl bg-orange-100 dark:bg-orange-950/50 text-orange-700 dark:text-orange-300 flex items-center justify-center shrink-0"
      >
        <ShoppingCart class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Purchase Order &amp; Surat Pesanan (PO)
        </h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Pemesanan ke PBF/vendor dengan validasi kategori SP Narkotika/Psikotropika/Prekursor dan identitas Apoteker SIPA.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchPOs} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission('procurement:po:create')}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Buat PO / SP</span>
        </M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}
    <div
      class="p-3 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2"
    >
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  {#if errorMsg}
    <div
      class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
    >
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div
    class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-3 gap-3"
  >
    <input
      type="text"
      bind:value={search}
      onkeydown={(e) => {
        if (e.key === 'Enter') {
          page = 1;
          fetchPOs();
        }
      }}
      placeholder="Cari nomor PO (Enter)..."
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    />
    <select
      bind:value={filterCategory}
      onchange={() => {
        page = 1;
        fetchPOs();
      }}
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    >
      <option value="">Semua Kategori SP</option>
      <option value="REGULAR">REGULAR (Obat/BMHP)</option>
      <option value="NARCOTIC">NARCOTIC (SP Narkotika)</option>
      <option value="PSYCHOTROPIC">PSYCHOTROPIC (SP Psikotropika)</option>
      <option value="PRECURSOR">PRECURSOR (SP Prekursor)</option>
      <option value="OOT">OOT</option>
      <option value="ASSET">ASSET (Alkes/Modal)</option>
      <option value="NON_MEDICAL">NON_MEDICAL</option>
    </select>
    <select
      bind:value={filterStatus}
      onchange={() => {
        page = 1;
        fetchPOs();
      }}
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    >
      <option value="">Semua Status</option>
      <option value="DRAFT">DRAFT</option>
      <option value="SUBMITTED">SUBMITTED</option>
      <option value="APPROVED">APPROVED</option>
      <option value="ISSUED">ISSUED</option>
      <option value="PARTIALLY_RECEIVED">PARTIALLY_RECEIVED</option>
      <option value="RECEIVED">RECEIVED</option>
      <option value="CLOSED">CLOSED</option>
      <option value="CANCELLED">CANCELLED</option>
    </select>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    tabindex="0"
    role="region"
    aria-label="Daftar Purchase Order"
    class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]"
  >
    <table class="w-full text-xs text-left border-collapse">
      <thead
        class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]"
      >
        <tr>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">No. PO / SP</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Pemasok</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Kategori</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Tgl Order</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Total Nilai</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Status</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr>
            <td colspan="7" class="px-4 py-8 text-center text-[#747775]">
              Memuat daftar PO...
            </td>
          </tr>
        {:else if orders.length === 0}
          <tr>
            <td colspan="7" class="px-4 py-10 text-center text-[#747775]">
              Belum ada Purchase Order.
            </td>
          </tr>
        {:else}
          {#each orders as po (po.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">
                {po.po_number}
              </td>
              <td class="px-4 py-3">
                {supplierMap.get(po.supplier_id)?.name || po.supplier_id}
              </td>
              <td class="px-4 py-3 font-semibold whitespace-nowrap">
                {po.order_category}
              </td>
              <td class="px-4 py-3 font-mono whitespace-nowrap">{po.order_date}</td>
              <td class="px-4 py-3 text-right font-mono font-bold tabular-nums whitespace-nowrap">
                {formatIDR(po.total_amount)}
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span
                  class="px-2 py-0.5 rounded-full text-[11px] font-semibold {PO_STATUS_BADGE[
                    po.status
                  ]}"
                >
                  {po.status}
                </span>
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button
                    type="button"
                    onclick={() => openDetail(po)}
                    class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1"
                  >
                    <Eye class="w-3.5 h-3.5" />
                    <span>Detail</span>
                  </button>
                  {#if po.status === 'DRAFT' && auth.hasPermission('procurement:po:update')}
                    <button
                      type="button"
                      onclick={() => openEdit(po)}
                      aria-label="Ubah Draf PO {po.po_number}"
                      class="px-2 py-1 rounded-lg border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#28292a] cursor-pointer"
                    >
                      <Pencil class="w-3.5 h-3.5" />
                    </button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <!-- Pagination -->
  <div class="flex items-center justify-between text-xs text-[#444746] dark:text-[#c4c7c5]">
    <span>Halaman {page} dari {totalPages} (Total {totalItems} PO)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchPOs(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchPOs(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<POFormModal
  isOpen={formModalOpen}
  {editingPOId}
  {suppliers}
  {storages}
  {catalogItems}
  onSaved={handleFormSaved}
  onClose={() => (formModalOpen = false)}
/>

<PODetailModal
  isOpen={detailModalOpen}
  poId={detailPOId}
  {suppliers}
  {storages}
  {catalogItems}
  onChanged={handleDetailChanged}
  onClose={() => (detailModalOpen = false)}
/>
