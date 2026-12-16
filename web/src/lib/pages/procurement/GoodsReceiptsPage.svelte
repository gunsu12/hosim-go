<script lang="ts">
  import { onMount } from 'svelte';
  import {
    PackageCheck,
    Plus,
    RefreshCw,
    Eye,
    CheckCircle2,
    XCircle,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listGoodsReceipts,
    getGoodsReceiptById,
    createGoodsReceipt,
    postGoodsReceipt,
    cancelGoodsReceipt,
    listPurchaseOrders,
    getPurchaseOrderById,
    listSuppliers,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import {
    localTodayISO,
    createIdempotencyKey,
    DEFAULT_GRIR_COA,
    formatIDR as fmtIDR,
  } from '$lib/components/procurement/utils';
  import type { GRNRecord, ReceiptDocStatus, PORecord, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let grns = $state<GRNRecord[]>([]);
  let receivablePOs = $state<PORecord[]>([]);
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
  let isSaving = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let createErrorMsg = $state('');
  let detailErrorMsg = $state('');
  let successMsg = $state('');
  let successTimer: ReturnType<typeof setTimeout> | null = null;
  let postIdemKeys: Record<string, string> = {};

  // Create Modal
  let createOpen = $state(false);
  let formPOId = $state('');
  let formStorageId = $state('');
  let formDeliveryNote = $state('');
  let formReceivedDate = $state(localTodayISO());
  let formGRIRCOA = $state(DEFAULT_GRIR_COA);
  let formNotes = $state('');
  let formLines = $state<
    Array<{
      include: boolean;
      po_item_id: string;
      item_id: string;
      item_type: string;
      unit_name: string;
      remaining_qty: number;
      received_qty: string;
      batch_number: string;
      expired_date: string;
      serial_number: string;
    }>
  >([]);

  // Detail Modal
  let detailOpen = $state(false);
  let selectedGRN = $state<GRNRecord | null>(null);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s.name])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const includedCount = $derived(formLines.filter((l) => l.include).length);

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
      const [supRes, stList, itRes, issuedPOs, partPOs] = await Promise.all([
        listSuppliers({ limit: 200 }),
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500 }),
        listPurchaseOrders({ status: 'ISSUED', limit: 100 }),
        listPurchaseOrders({ status: 'PARTIALLY_RECEIVED', limit: 100 }),
      ]);
      suppliers = supRes.data;
      storages = stList;
      catalogItems = itRes.data || [];
      receivablePOs = [...issuedPOs.data, ...partPOs.data];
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
    createErrorMsg = '';
    formPOId = '';
    formStorageId = storages[0]?.id || '';
    formDeliveryNote = '';
    formReceivedDate = localTodayISO();
    formGRIRCOA = DEFAULT_GRIR_COA;
    formNotes = '';
    formLines = [];
    createOpen = true;
  }

  async function onSelectPO() {
    if (!formPOId) {
      formLines = [];
      return;
    }
    createErrorMsg = '';
    try {
      const po = await getPurchaseOrderById(formPOId);
      if (po.target_storage_id) formStorageId = po.target_storage_id;
      formLines = (po.items || [])
        .filter((it) => Number(it.remaining_qty) > 0)
        .map((it) => {
          const cat = itemMap.get(it.item_id);
          return {
            include: true,
            po_item_id: it.id,
            item_id: it.item_id,
            item_type: cat?.item_type || 'MEDICATION',
            unit_name: it.unit_name,
            remaining_qty: Number(it.remaining_qty),
            received_qty: String(Number(it.remaining_qty)),
            batch_number: '',
            expired_date: '',
            serial_number: '',
          };
        });
    } catch (err) {
      formLines = [];
      createErrorMsg = err instanceof Error ? err.message : 'Gagal memuat item Purchase Order';
    }
  }

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    const chosen = formLines.filter((l) => l.include && Number(l.received_qty) > 0);
    if (chosen.length === 0) {
      createErrorMsg = 'Pilih minimal 1 baris barang yang diterima.';
      return;
    }
    isSaving = true;
    createErrorMsg = '';
    try {
      await createGoodsReceipt({
        purchase_order_id: formPOId,
        storage_id: formStorageId || undefined,
        delivery_note_number: formDeliveryNote.trim(),
        received_date: formReceivedDate,
        gr_ir_coa_code: formGRIRCOA.trim() || DEFAULT_GRIR_COA,
        notes: formNotes.trim() || undefined,
        items: chosen.map((l) => ({
          po_item_id: l.po_item_id,
          received_qty: l.received_qty,
          batch_number: l.batch_number.trim() || undefined,
          expired_date: l.expired_date || undefined,
          serial_number: l.serial_number.trim() || undefined,
        })),
      });
      createOpen = false;
      showSuccess('Draf GRN berhasil dibuat. Silakan tinjau dan klik Post GRN untuk masuk stok & jurnal.');
      await fetchGRNs();
    } catch (err) {
      createErrorMsg = err instanceof Error ? err.message : 'Gagal membuat draf GRN';
    } finally {
      isSaving = false;
    }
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
      await Promise.all([fetchGRNs(), loadLookups()]);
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
              <td class="px-4 py-3 text-right">
                <button type="button" onclick={() => openDetail(g)} class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1">
                  <Eye class="w-3.5 h-3.5" /><span>Detail</span>
                </button>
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

<!-- Modal Create GRN -->
<M3Modal isOpen={createOpen} title="Buat Draf Penerimaan Barang (GRN)" size="4xl" icon={PackageCheck} onsubmit={handleCreate} onClose={() => (createOpen = false)}>
  {#if createErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{createErrorMsg}</span>
    </div>
  {/if}
  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <div>
        <label for="grn-po" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Purchase Order (ISSUED / PARTIAL) <span class="text-rose-600">*</span></label>
        <select id="grn-po" bind:value={formPOId} onchange={onSelectPO} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          <option value="">-- Pilih PO --</option>
          {#each receivablePOs as po (po.id)}
            <option value={po.id}>{po.po_number} — {supplierMap.get(po.supplier_id) || po.supplier_id} ({po.status})</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="grn-store" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Gudang Penerima (Non-Virtual)</label>
        <select id="grn-store" bind:value={formStorageId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          <option value="">-- Pilih Gudang --</option>
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name} ({s.storage_type})</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="grn-sj" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">No. Surat Jalan PBF <span class="text-rose-600">*</span></label>
        <input id="grn-sj" type="text" bind:value={formDeliveryNote} required placeholder="SJ/PBF/..." class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div>
        <label for="grn-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Terima <span class="text-rose-600">*</span></label>
        <input id="grn-date" type="date" bind:value={formReceivedDate} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div class="sm:col-span-2">
        <CoaLookupInput id="grn-coa" label="Akun Penampung GR-IR" bind:value={formGRIRCOA} preferredType="LIABILITY" required helperText="Default standar RS: 2119 (Hutang Penerimaan Barang Belum Difakturkan)." />
      </div>
    </div>

    {#if formLines.length > 0}
      <div>
        <div class="mb-3">
          <div class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Baris Item Diterima ({includedCount} dari {formLines.length} item dipilih)
          </div>
          <p class="text-[11px] text-[#747775] mt-0.5">
            Centang item yang diterima fisik. Nomor Batch &amp; Tanggal Kedaluwarsa wajib diisi untuk Obat/BMHP.
          </p>
        </div>

        <div class="space-y-3">
          {#each formLines as line, idx (line.po_item_id)}
            <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3.5 space-y-3 transition-opacity {!line.include ? 'opacity-60' : ''}">
              <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
                <label for="grn-line-{idx}-inc" class="inline-flex items-center gap-2.5 cursor-pointer min-w-0">
                  <input id="grn-line-{idx}-inc" type="checkbox" bind:checked={line.include} class="rounded border-[#e1e5ea] dark:border-[#353738]" />
                  <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
                    {itemMap.get(line.item_id)?.name || line.item_id}
                  </span>
                  <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                    {line.item_type}
                  </span>
                </label>
                <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
                  Sisa PO: {line.remaining_qty} {line.unit_name}
                </span>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
                <div class="sm:col-span-4">
                  <label for="grn-line-{idx}-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                    Qty Diterima ({line.unit_name}) <span class="text-rose-600">*</span>
                  </label>
                  <input
                    id="grn-line-{idx}-qty"
                    type="number"
                    step="0.0001"
                    min="0.0001"
                    max={line.remaining_qty}
                    bind:value={line.received_qty}
                    required={line.include}
                    disabled={!line.include}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                  />
                  <p class="text-[11px] text-[#747775] mt-1">
                    Maksimal sisa PO: {line.remaining_qty} {line.unit_name}
                  </p>
                </div>

                {#if line.item_type === 'ASSET'}
                  <div class="sm:col-span-8">
                    <label for="grn-line-{idx}-sn" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                      Nomor Seri / Serial Number Aset (Opsional)
                    </label>
                    <input
                      id="grn-line-{idx}-sn"
                      type="text"
                      bind:value={line.serial_number}
                      disabled={!line.include}
                      placeholder="Masukkan serial number aset jika ada"
                      class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] disabled:opacity-50"
                    />
                  </div>
                {:else}
                  <div class="sm:col-span-4">
                    <label for="grn-line-{idx}-batch" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                      Nomor Batch Pabrikan <span class="text-rose-600">*</span>
                    </label>
                    <input
                      id="grn-line-{idx}-batch"
                      type="text"
                      bind:value={line.batch_number}
                      required={line.include}
                      disabled={!line.include}
                      placeholder="Misal: B202601A"
                      class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                    />
                  </div>
                  <div class="sm:col-span-4">
                    <label for="grn-line-{idx}-ed" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                      Tanggal Kedaluwarsa (ED) <span class="text-rose-600">*</span>
                    </label>
                    <input
                      id="grn-line-{idx}-ed"
                      type="date"
                      bind:value={line.expired_date}
                      required={line.include}
                      disabled={!line.include}
                      class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] disabled:opacity-50"
                    />
                  </div>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (createOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving || formLines.length === 0}>{isSaving ? 'Menyimpan...' : 'Simpan Draf GRN'}</M3Button>
  {/snippet}
</M3Modal>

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
    {#if selectedGRN && selectedGRN.status === 'DRAFT'}
      {#if auth.hasPermission('procurement:receipt:cancel')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={handleCancelGRN}><XCircle class="w-4 h-4 text-rose-600" /><span>Batalkan</span></M3Button>
      {/if}
      {#if auth.hasPermission('procurement:receipt:post')}
        <M3Button size="sm" disabled={isProcessing} onclick={handlePostGRN}><CheckCircle2 class="w-4 h-4" /><span>{isProcessing ? 'Memproses...' : 'Post GRN ke Stok & Jurnal'}</span></M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>
