<script lang="ts">
  import { onMount } from 'svelte';
  import {
    PackageCheck,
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
    Printer,
  } from '@lucide/svelte';
  import {
    listGoodsReceipts,
    getGoodsReceiptById,
    postGoodsReceipt,
    cancelGoodsReceipt,
    listSuppliers,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import GRNFormModal from '$lib/components/procurement/GRNFormModal.svelte';
  import GRNPrintModal from '$lib/components/procurement/GRNPrintModal.svelte';
  import {
    createIdempotencyKey,
    formatIDR as fmtIDR,
  } from '$lib/components/procurement/utils';
  import type { GRNRecord, ReceiptDocStatus, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let grns = $state<GRNRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);

  let search = $state('');
  let filterStatus = $state<ReceiptDocStatus | ''>('');
  let page = $state(1);
  let totalItems = $state(0);
  let totalPages = $state(1);
  const limit = 20;

  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let detailErrorMsg = $state('');
  let successMsg = $state('');
  let successTimer: ReturnType<typeof setTimeout> | null = null;
  let postIdemKeys: Record<string, string> = {};

  // Create / Edit Modal
  let createOpen = $state(false);
  let editingGRN = $state<GRNRecord | null>(null);

  const canEditGRN = $derived(
    auth.hasPermission('procurement:receipt:update') || auth.hasPermission('procurement:receipt:create')
  );

  // Detail Modal
  let detailOpen = $state(false);
  let selectedGRN = $state<GRNRecord | null>(null);
  let printOpen = $state(false);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s.name])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));

  const statusBadge: Record<ReceiptDocStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700',
    POSTED: 'bg-emerald-100 text-emerald-800',
    CANCELLED: 'bg-slate-200 text-slate-600',
  };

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
        listSuppliers({ limit: 200 }),
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500 }),
      ]);
      suppliers = supRes.data;
      storages = stList;
      catalogItems = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data referensi GRN';
    }
  }

  async function fetchGRNs() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listGoodsReceipts({
        search: search.trim() || undefined,
        receipt_type: 'PO_RECEIPT',
        status: filterStatus || undefined,
        page,
        limit,
      });
      grns = res.data;
      totalItems = res.meta?.total_items ?? grns.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar GRN';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    editingGRN = null;
    createOpen = true;
  }

  async function openEditFromRow(g: GRNRecord) {
    errorMsg = '';
    try {
      editingGRN = await getGoodsReceiptById(g.id);
      createOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail GRN untuk diedit';
    }
  }

  function openEditFromDetail() {
    if (!selectedGRN) return;
    editingGRN = selectedGRN;
    detailOpen = false;
    createOpen = true;
  }

  async function handleGRNSaved(message: string) {
    createOpen = false;
    editingGRN = null;
    showSuccess(message);
    await fetchGRNs();
  }

  async function openDetail(g: GRNRecord) {
    detailErrorMsg = '';
    errorMsg = '';
    try {
      selectedGRN = await getGoodsReceiptById(g.id);
      detailOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail GRN';
    }
  }

  async function handlePostGRN() {
    if (!selectedGRN || isProcessing) return;
    const grnId = selectedGRN.id;
    const ok = await confirmDialog({
      title: 'Sahkan & Post GRN',
      message: `Post GRN ${selectedGRN.grn_number}? Stok inventory bertambah dan jurnal GR-IR otomatis dicatat di Buku Besar.`,
      confirmText: 'Post GRN',
    });
    if (!ok) return;

    detailErrorMsg = '';
    isProcessing = true;
    if (!postIdemKeys[grnId]) {
      postIdemKeys[grnId] = createIdempotencyKey(`grn-${grnId}`);
    }
    try {
      selectedGRN = await postGoodsReceipt(grnId, postIdemKeys[grnId]);
      delete postIdemKeys[grnId];
      showSuccess('GRN berhasil di-post ke stok inventory dan jurnal akuntansi.');
      await fetchGRNs();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal memposting GRN';
    } finally {
      isProcessing = false;
    }
  }

  async function handleCancelGRN() {
    if (!selectedGRN || isProcessing) return;
    const ok = await confirmDialog({
      title: 'Batalkan Draf GRN',
      message: `Batalkan draf GRN ${selectedGRN.grn_number}?`,
      variant: 'danger',
      confirmText: 'Batalkan',
    });
    if (!ok) return;
    detailErrorMsg = '';
    isProcessing = true;
    try {
      selectedGRN = await cancelGoodsReceipt(selectedGRN.id, 'Dibatalkan operator');
      delete postIdemKeys[selectedGRN.id];
      showSuccess('Draf GRN dibatalkan.');
      await fetchGRNs();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal membatalkan GRN';
    } finally {
      isProcessing = false;
    }
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchGRNs();
    })();
    return () => {
      if (successTimer) clearTimeout(successTimer);
    };
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-orange-100 dark:bg-orange-950/50 text-orange-700 dark:text-orange-300 flex items-center justify-center shrink-0">
        <PackageCheck class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Penerimaan Barang (Goods Receipt / GRN)</h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Terima barang fisik/BAST dari PO berstatus ISSUED, catat batch & kedaluwarsa, serta post atomik ke stok & jurnal GR-IR.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchGRNs} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission('procurement:receipt:create')}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Buat Draf GRN</span>
        </M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}
    <div class="p-3 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 text-emerald-800 text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0" /><span>{successMsg}</span>
    </div>
  {/if}
  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 text-rose-800 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" /><span>{errorMsg}</span>
    </div>
  {/if}

  <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-2 gap-3">
    <input type="text" bind:value={search} onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchGRNs(); } }} placeholder="Cari No. GRN / No. Surat Jalan (Enter)..." class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs" />
    <select bind:value={filterStatus} onchange={() => { page = 1; fetchGRNs(); }} class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs">
      <option value="">Semua Status</option>
      <option value="DRAFT">DRAFT</option>
      <option value="POSTED">POSTED</option>
      <option value="CANCELLED">CANCELLED</option>
    </select>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div tabindex="0" role="region" aria-label="Daftar Goods Receipt" class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea]">
        <tr>
          <th class="px-4 py-3 font-semibold">No. GRN</th>
          <th class="px-4 py-3 font-semibold">No. Surat Jalan</th>
          <th class="px-4 py-3 font-semibold">Pemasok</th>
          <th class="px-4 py-3 font-semibold">Gudang</th>
          <th class="px-4 py-3 font-semibold">Tgl Terima</th>
          <th class="px-4 py-3 font-semibold text-right">Total Nilai</th>
          <th class="px-4 py-3 font-semibold">Status</th>
          <th class="px-4 py-3 font-semibold text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat daftar GRN...</td></tr>
        {:else if grns.length === 0}
          <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775]">Belum ada Goods Receipt.</td></tr>
        {:else}
          {#each grns as g (g.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0]">{g.grn_number}</td>
              <td class="px-4 py-3 font-mono">{g.delivery_note_number}</td>
              <td class="px-4 py-3">{g.supplier_id ? (supplierMap.get(g.supplier_id) || g.supplier_id) : (g.donor_name || 'Tanpa PBF')}</td>
              <td class="px-4 py-3">{g.storage_id ? (storageMap.get(g.storage_id) || g.storage_id) : '-'}</td>
              <td class="px-4 py-3 font-mono">{g.received_date}</td>
              <td class="px-4 py-3 text-right font-mono font-bold">{fmtIDR(g.total_amount)}</td>
              <td class="px-4 py-3"><span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[g.status]}">{g.status}</span></td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  {#if g.status === 'DRAFT' && canEditGRN}
                    <button type="button" onclick={() => openEditFromRow(g)} class="px-2.5 py-1 rounded-lg bg-amber-50 text-amber-700 hover:bg-amber-100 font-semibold cursor-pointer inline-flex items-center gap-1">
                      <Pencil class="w-3.5 h-3.5" /><span>Edit</span>
                    </button>
                  {/if}
                  <button type="button" onclick={() => openDetail(g)} class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1">
                    <Eye class="w-3.5 h-3.5" /><span>Detail</span>
                  </button>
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} GRN)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchGRNs(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchGRNs(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Create / Edit GRN -->
<GRNFormModal
  isOpen={createOpen}
  {editingGRN}
  {suppliers}
  {storages}
  {catalogItems}
  onSaved={handleGRNSaved}
  onClose={() => {
    createOpen = false;
    editingGRN = null;
  }}
/>

<!-- Modal Detail GRN -->
<M3Modal
  isOpen={detailOpen}
  title={selectedGRN ? `Detail GRN ${selectedGRN.grn_number}` : 'Detail GRN'}
  subtitle={selectedGRN ? `SJ: ${selectedGRN.delivery_note_number} • Status: ${selectedGRN.status}` : ''}
  size="4xl"
  icon={PackageCheck}
  onClose={() => (detailOpen = false)}
>
  {#if detailErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{detailErrorMsg}</span>
    </div>
  {/if}
  {#if selectedGRN}
    <div class="flex flex-col gap-4 text-xs">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea]">
        <div><span class="text-[#747775]">Pemasok / Sumber:</span><div class="font-semibold">{selectedGRN.supplier_id ? (supplierMap.get(selectedGRN.supplier_id) || selectedGRN.supplier_id) : (selectedGRN.donor_name || 'Tanpa PBF')}</div></div>
        <div><span class="text-[#747775]">Tgl Terima:</span><div class="font-mono font-semibold">{selectedGRN.received_date}</div></div>
        <div><span class="text-[#747775]">Akun GR-IR:</span><div class="font-mono font-semibold">{selectedGRN.gr_ir_coa_code}</div></div>
        <div><span class="text-[#747775]">Ref Jurnal:</span><div class="font-mono">{selectedGRN.journal_entry_id || '-'}</div></div>
      </div>

      <div class="overflow-auto rounded-xl border border-[#e1e5ea]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] border-b border-[#e1e5ea]">
            <tr>
              <th class="px-3 py-2">Item</th>
              <th class="px-3 py-2">Batch / ED</th>
              <th class="px-3 py-2 text-right">Diterima (Base)</th>
              <th class="px-3 py-2 text-right">HPP / Base</th>
              <th class="px-3 py-2 text-right">Total</th>
              <th class="px-3 py-2">Ref Mutasi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60">
            {#each selectedGRN.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2">{itemMap.get(it.item_id)?.name || it.item_id}</td>
                <td class="px-3 py-2 font-mono">{it.batch_number ? `${it.batch_number} (${it.expired_date || '-'})` : (it.serial_number || '-')}</td>
                <td class="px-3 py-2 text-right font-mono">{Number(it.received_qty)} {it.unit_name} ({Number(it.base_qty)})</td>
                <td class="px-3 py-2 text-right font-mono">{fmtIDR(it.base_hpp)}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold">{fmtIDR(it.line_total)}</td>
                <td class="px-3 py-2 font-mono text-[10px]">{it.stock_movement_id || (it.item_type === 'ASSET' ? 'Non-Stok (BAST)' : '-')}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedGRN}
      <M3Button variant="outlined" size="sm" onclick={() => (printOpen = true)}><Printer class="w-4 h-4" /><span>Cetak BAST</span></M3Button>
    {/if}
    {#if selectedGRN && selectedGRN.status === 'DRAFT'}
      {#if auth.hasPermission('procurement:receipt:cancel')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={handleCancelGRN}><XCircle class="w-4 h-4 text-rose-600" /><span>Batalkan</span></M3Button>
      {/if}
      {#if canEditGRN}
        <M3Button variant="tonal" size="sm" disabled={isProcessing} onclick={openEditFromDetail}><Pencil class="w-4 h-4" /><span>Ubah Draf</span></M3Button>
      {/if}
      {#if auth.hasPermission('procurement:receipt:post')}
        <M3Button size="sm" disabled={isProcessing} onclick={handlePostGRN}><CheckCircle2 class="w-4 h-4" /><span>{isProcessing ? 'Memproses...' : 'Post GRN ke Stok & Jurnal'}</span></M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>

<GRNPrintModal
  isOpen={printOpen}
  grn={selectedGRN}
  supplierName={selectedGRN?.supplier_id ? (supplierMap.get(selectedGRN.supplier_id) || selectedGRN.supplier_id) : (selectedGRN?.donor_name || '')}
  storageName={selectedGRN?.storage_id ? (storageMap.get(selectedGRN.storage_id) || selectedGRN.storage_id) : ''}
  {catalogItems}
  onClose={() => (printOpen = false)}
/>
