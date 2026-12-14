<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Undo2,
    Plus,
    Trash2,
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
    listPurchaseReturns,
    getPurchaseReturnById,
    createPurchaseReturn,
    postPurchaseReturn,
    cancelPurchaseReturn,
    listSuppliers,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems, getItemById } from '$lib/api/catalog';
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
  import type { ReturnRecord, ReceiptDocStatus, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

  let returns = $state<ReturnRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});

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

  let createOpen = $state(false);
  let formSupplierId = $state('');
  let formStorageId = $state('');
  let formReturnDate = $state(localTodayISO());
  let formReason = $state('');
  let formCreditCOA = $state(DEFAULT_GRIR_COA);
  let formItems = $state<Array<{ item_id: string; unit_id: string; return_qty: string; batch_number: string; expired_date: string }>>([]);

  let detailOpen = $state(false);
  let selectedReturn = $state<ReturnRecord | null>(null);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s.name])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const stockItems = $derived(catalogItems.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'));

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

  async function ensureUnits(itemId: string): Promise<ItemUnitRecord[]> {
    if (!itemId) return [];
    if (unitsByItem[itemId]) return unitsByItem[itemId];
    try {
      const d = await getItemById(itemId);
      unitsByItem = { ...unitsByItem, [itemId]: d.units || [] };
      return d.units || [];
    } catch {
      return [];
    }
  }

  async function onLineItemChange(idx: number) {
    const row = formItems[idx];
    const units = await ensureUnits(row.item_id);
    const defaultUnit = units.find((u) => u.is_purchase_unit) || units.find((u) => u.is_base_unit) || units[0];
    row.unit_id = defaultUnit?.id || '';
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
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data referensi retur pembelian';
    }
  }

  async function fetchReturns() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listPurchaseReturns({
        search: search.trim() || undefined,
        status: filterStatus || undefined,
        page,
        limit,
      });
      returns = res.data;
      totalItems = res.meta?.total_items ?? returns.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar retur pembelian';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    createErrorMsg = '';
    formSupplierId = suppliers[0]?.id || '';
    formStorageId = storages[0]?.id || '';
    formReturnDate = localTodayISO();
    formReason = '';
    formCreditCOA = DEFAULT_GRIR_COA;
    formItems = [{ item_id: '', unit_id: '', return_qty: '1', batch_number: '', expired_date: '' }];
    createOpen = true;
  }

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    isSaving = true;
    createErrorMsg = '';
    try {
      await createPurchaseReturn({
        supplier_id: formSupplierId,
        storage_id: formStorageId,
        return_date: formReturnDate,
        reason: formReason.trim(),
        credit_coa_code: formCreditCOA.trim() || DEFAULT_GRIR_COA,
        items: formItems.map((it) => ({
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          return_qty: it.return_qty,
          batch_number: it.batch_number.trim(),
          expired_date: it.expired_date,
        })),
      });
      createOpen = false;
      showSuccess('Draf retur pembelian berhasil dibuat.');
      await fetchReturns();
    } catch (err) {
      createErrorMsg = err instanceof Error ? err.message : 'Gagal membuat draf retur';
    } finally {
      isSaving = false;
    }
  }

  async function openDetail(r: ReturnRecord) {
    detailErrorMsg = '';
    errorMsg = '';
    try {
      selectedReturn = await getPurchaseReturnById(r.id);
      detailOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail retur pembelian';
    }
  }

  async function handlePostReturn() {
    if (!selectedReturn || isProcessing) return;
    const retId = selectedReturn.id;
    const ok = await confirmDialog({
      title: 'Post Retur Pembelian',
      message: `Post retur ${selectedReturn.return_number}? Stok batch akan dipotong dan jurnal pembalik persediaan akan diposting.`,
      confirmText: 'Post Retur',
    });
    if (!ok) return;

    detailErrorMsg = '';
    isProcessing = true;
    if (!postIdemKeys[retId]) {
      postIdemKeys[retId] = createIdempotencyKey(`ret-${retId}`);
    }
    try {
      selectedReturn = await postPurchaseReturn(retId, postIdemKeys[retId]);
      delete postIdemKeys[retId];
      showSuccess('Retur pembelian berhasil diposting.');
      await fetchReturns();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal memposting retur';
    } finally {
      isProcessing = false;
    }
  }

  async function handleCancelReturn() {
    if (!selectedReturn || isProcessing) return;
    const ok = await confirmDialog({
      title: 'Batalkan Draf Retur',
      message: `Batalkan draf retur ${selectedReturn.return_number}?`,
      variant: 'danger',
      confirmText: 'Batalkan',
    });
    if (!ok) return;

    detailErrorMsg = '';
    isProcessing = true;
    try {
      selectedReturn = await cancelPurchaseReturn(selectedReturn.id, 'Dibatalkan operator');
      delete postIdemKeys[selectedReturn.id];
      showSuccess('Draf retur dibatalkan.');
      await fetchReturns();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal membatalkan retur';
    } finally {
      isProcessing = false;
    }
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchReturns();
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
        <Undo2 class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Retur Pembelian ke Pemasok (PBF)</h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Pengembalian barang rusak/ED/recall per batch ke PBF dengan validasi stok bebas & jurnal pembalik HPP otomatis.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchReturns} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" /><span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission('procurement:return:create')}
        <M3Button size="sm" onclick={openCreate}><Plus class="w-4 h-4" /><span>Buat Retur</span></M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}<div class="p-3 rounded-2xl bg-emerald-50 border border-emerald-200 text-emerald-800 text-xs flex items-center gap-2"><CheckCircle class="w-4 h-4" /><span>{successMsg}</span></div>{/if}
  {#if errorMsg}<div class="p-3 rounded-2xl bg-rose-50 border border-rose-200 text-rose-800 text-xs flex items-center gap-2"><AlertTriangle class="w-4 h-4" /><span>{errorMsg}</span></div>{/if}

  <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-2 gap-3">
    <input type="text" bind:value={search} onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchReturns(); } }} placeholder="Cari nomor retur (Enter)..." class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs" />
    <select bind:value={filterStatus} onchange={() => { page = 1; fetchReturns(); }} class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs">
      <option value="">Semua Status</option>
      <option value="DRAFT">DRAFT</option>
      <option value="POSTED">POSTED</option>
      <option value="CANCELLED">CANCELLED</option>
    </select>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div tabindex="0" role="region" aria-label="Daftar Retur Pembelian" class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea]">
        <tr>
          <th class="px-4 py-3 font-semibold">No. Retur</th>
          <th class="px-4 py-3 font-semibold">Pemasok</th>
          <th class="px-4 py-3 font-semibold">Gudang Asal</th>
          <th class="px-4 py-3 font-semibold">Tgl Retur</th>
          <th class="px-4 py-3 font-semibold">Alasan</th>
          <th class="px-4 py-3 font-semibold text-right">Nilai Retur</th>
          <th class="px-4 py-3 font-semibold">Status</th>
          <th class="px-4 py-3 font-semibold text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat daftar retur...</td></tr>
        {:else if returns.length === 0}
          <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775]">Belum ada retur pembelian.</td></tr>
        {:else}
          {#each returns as r (r.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0]">{r.return_number}</td>
              <td class="px-4 py-3">{supplierMap.get(r.supplier_id) || r.supplier_id}</td>
              <td class="px-4 py-3">{storageMap.get(r.storage_id) || r.storage_id}</td>
              <td class="px-4 py-3 font-mono">{r.return_date}</td>
              <td class="px-4 py-3 truncate max-w-[200px]">{r.reason}</td>
              <td class="px-4 py-3 text-right font-mono font-bold">{fmtIDR(r.total_amount)}</td>
              <td class="px-4 py-3"><span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[r.status]}">{r.status}</span></td>
              <td class="px-4 py-3 text-right">
                <button type="button" onclick={() => openDetail(r)} class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1">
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} retur)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchReturns(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchReturns(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Create Return -->
<M3Modal isOpen={createOpen} title="Buat Draf Retur Pembelian" size="4xl" icon={Undo2} onsubmit={handleCreate} onClose={() => (createOpen = false)}>
  {#if createErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{createErrorMsg}</span>
    </div>
  {/if}
  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
      <div>
        <label for="ret-sup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Pemasok <span class="text-rose-600">*</span></label>
        <select id="ret-sup" bind:value={formSupplierId} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          {#each suppliers as s (s.id)}<option value={s.id}>{s.code} — {s.name}</option>{/each}
        </select>
      </div>
      <div>
        <label for="ret-store" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Gudang Asal <span class="text-rose-600">*</span></label>
        <select id="ret-store" bind:value={formStorageId} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          {#each storages as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select>
      </div>
      <div>
        <label for="ret-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Retur <span class="text-rose-600">*</span></label>
        <input id="ret-date" type="date" bind:value={formReturnDate} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div class="sm:col-span-2">
        <label for="ret-reason" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Alasan Retur <span class="text-rose-600">*</span></label>
        <input id="ret-reason" type="text" bind:value={formReason} required placeholder="Misal: Kemasan penyok / mendekati ED" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div>
        <CoaLookupInput id="ret-coa" label="Akun Debit (GR-IR / AP)" bind:value={formCreditCOA} preferredType="LIABILITY" required />
      </div>
    </div>

    <div>
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div>
          <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">Baris Item &amp; Batch yang Diretur ({formItems.length} baris)</span>
          <p class="text-[11px] text-[#747775] mt-0.5">Pilih item stok serta nomor batch dan ED fisik yang akan dikembalikan ke pemasok.</p>
        </div>
        <M3Button variant="tonal" size="sm" onclick={() => (formItems = [...formItems, { item_id: '', unit_id: '', return_qty: '1', batch_number: '', expired_date: '' }])}>
          <Plus class="w-3.5 h-3.5" />
          <span>Tambah Baris</span>
        </M3Button>
      </div>

      <div class="space-y-3">
        {#each formItems as row, idx (idx)}
          {@const units = unitsByItem[row.item_id] || []}
          {@const selectedItem = row.item_id ? itemMap.get(row.item_id) : undefined}
          {@const selectedUnit = units.find((u) => u.id === row.unit_id)}
          {@const conv = Number(selectedUnit?.conversion_factor || 1)}
          {@const qtyNum = Number(row.return_qty || 0)}

          <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3.5 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
              <div class="flex items-center gap-2">
                <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
                  Item Retur #{idx + 1}
                </span>
                {#if selectedItem?.item_type}
                  <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                    {selectedItem.item_type}
                  </span>
                {/if}
              </div>

              <div class="flex items-center gap-3">
                {#if conv > 1 && qtyNum > 0}
                  <span class="text-[11px] text-[#747775]">
                    Setara <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{(qtyNum * conv).toLocaleString('id-ID')}</strong> satuan dasar
                  </span>
                {/if}
                {#if formItems.length > 1}
                  <button
                    type="button"
                    aria-label="Hapus item retur #{idx + 1}"
                    onclick={() => (formItems = formItems.filter((_, i) => i !== idx))}
                    class="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] font-semibold text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 cursor-pointer"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                    <span>Hapus</span>
                  </button>
                {/if}
              </div>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
              <div class="sm:col-span-7">
                <label for="ret-item-{idx}-item" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Item Stok <span class="text-rose-600">*</span>
                </label>
                <select
                  id="ret-item-{idx}-item"
                  bind:value={row.item_id}
                  onchange={() => onLineItemChange(idx)}
                  required
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                >
                  <option value="">-- Item Stok --</option>
                  {#each stockItems as it (it.id)}<option value={it.id}>{it.code} — {it.name}</option>{/each}
                </select>
              </div>
              <div class="sm:col-span-5">
                <label for="ret-item-{idx}-unit" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Satuan Retur
                </label>
                <select
                  id="ret-item-{idx}-unit"
                  bind:value={row.unit_id}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                >
                  {#if units.length === 0}
                    <option value="">Default</option>
                  {:else}
                    {#each units as u (u.id)}
                      <option value={u.id}>
                        {Number(u.conversion_factor) > 1
                          ? `${u.unit_name} (1 ${u.unit_name} = ${u.conversion_factor} satuan dasar)`
                          : u.unit_name}
                      </option>
                    {/each}
                  {/if}
                </select>
              </div>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
              <div class="sm:col-span-4">
                <label for="ret-item-{idx}-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Qty Retur <span class="text-rose-600">*</span>
                </label>
                <input
                  id="ret-item-{idx}-qty"
                  type="number"
                  step="0.0001"
                  min="0.0001"
                  bind:value={row.return_qty}
                  required
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                />
              </div>
              <div class="sm:col-span-4">
                <label for="ret-item-{idx}-batch" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Nomor Batch <span class="text-rose-600">*</span>
                </label>
                <input
                  id="ret-item-{idx}-batch"
                  type="text"
                  bind:value={row.batch_number}
                  required
                  placeholder="Sesuai label kemasan"
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                />
              </div>
              <div class="sm:col-span-4">
                <label for="ret-item-{idx}-ed" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Tanggal Kedaluwarsa (ED) <span class="text-rose-600">*</span>
                </label>
                <input
                  id="ret-item-{idx}-ed"
                  type="date"
                  bind:value={row.expired_date}
                  required
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                />
              </div>
            </div>
          </div>
        {/each}
      </div>

      <div class="mt-3 pt-3 border-t border-[#e1e5ea] dark:border-[#353738]">
        <M3Button variant="outlined" size="sm" onclick={() => (formItems = [...formItems, { item_id: '', unit_id: '', return_qty: '1', batch_number: '', expired_date: '' }])}>
          <Plus class="w-3.5 h-3.5" />
          <span>Tambah Baris Item</span>
        </M3Button>
      </div>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (createOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>{isSaving ? 'Menyimpan...' : 'Simpan Draf Retur'}</M3Button>
  {/snippet}
</M3Modal>

<!-- Modal Detail Return -->
<M3Modal isOpen={detailOpen} title={selectedReturn ? `Detail Retur ${selectedReturn.return_number}` : 'Detail Retur'} subtitle={selectedReturn ? `Status: ${selectedReturn.status} • Alasan: ${selectedReturn.reason}` : ''} size="3xl" icon={Undo2} onClose={() => (detailOpen = false)}>
  {#if detailErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{detailErrorMsg}</span>
    </div>
  {/if}
  {#if selectedReturn}
    <div class="overflow-auto rounded-xl border border-[#e1e5ea]">
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] border-b border-[#e1e5ea]">
          <tr>
            <th class="px-3 py-2">Item</th>
            <th class="px-3 py-2">Batch / ED</th>
            <th class="px-3 py-2 text-right">Qty Retur (Base)</th>
            <th class="px-3 py-2 text-right">HPP Snapshot</th>
            <th class="px-3 py-2 text-right">Nilai Retur</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60">
          {#each selectedReturn.items || [] as it (it.id)}
            <tr>
              <td class="px-3 py-2">{itemMap.get(it.item_id)?.name || it.item_id}</td>
              <td class="px-3 py-2 font-mono">{it.batch_number} ({it.expired_date})</td>
              <td class="px-3 py-2 text-right font-mono">{Number(it.return_qty)} {it.unit_name} ({Number(it.base_qty)})</td>
              <td class="px-3 py-2 text-right font-mono">{fmtIDR(it.unit_hpp_snapshot)}</td>
              <td class="px-3 py-2 text-right font-mono font-semibold">{fmtIDR(it.line_total)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedReturn && selectedReturn.status === 'DRAFT'}
      {#if auth.hasPermission('procurement:return:cancel')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={handleCancelReturn}><XCircle class="w-4 h-4 text-rose-600" /><span>Batalkan</span></M3Button>
      {/if}
      {#if auth.hasPermission('procurement:return:post')}
        <M3Button size="sm" disabled={isProcessing} onclick={handlePostReturn}><CheckCircle2 class="w-4 h-4" /><span>{isProcessing ? 'Memproses...' : 'Post Retur'}</span></M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>
