<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Banknote,
    Plus,
    Search,
    RefreshCw,
    Eye,
    CheckCircle,
    AlertTriangle,
    Trash2,
    XCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listSuppliers,
    listGoodsReceipts,
    getGoodsReceiptById,
    createDirectCashGRN,
    postGoodsReceipt,
    cancelGoodsReceipt,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems, getItemById } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import {
    createIdempotencyKey,
    formatIDR,
    localTodayISO,
  } from '$lib/components/procurement/utils';
  import type {
    GRNRecord,
    SupplierRecord,
    ReceiptDocStatus,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

  type DirectCashLine = {
    item_id: string;
    units: ItemUnitRecord[];
    unit_id: string;
    received_qty: string;
    unit_price: string;
    discount_amount: string;
    discount_2_amount: string;
    tax_percent: string;
    is_bonus: boolean;
    batch_number: string;
    expired_date: string;
    serial_number: string;
  };

  let rows = $state<GRNRecord[]>([]);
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

  // Create Modal
  let createOpen = $state(false);
  let formStorageId = $state('');
  let formSupplierId = $state('');
  let formDeliveryNote = $state('');
  let formReceivedDate = $state(localTodayISO());
  let formCashCOA = $state('1112');
  let formAdditionalCost = $state('0');
  let formIsTaxCap = $state(true);
  let formNotes = $state('');
  let formLines = $state<DirectCashLine[]>([]);

  // Detail Modal
  let detailOpen = $state(false);
  let selectedGRN = $state<GRNRecord | null>(null);
  let postIdempotencyKey = $state('');

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));

  const statusBadge: Record<ReceiptDocStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700',
    POSTED: 'bg-emerald-100 text-emerald-800',
    CANCELLED: 'bg-slate-200 text-slate-600',
  };

  const estimatedTotal = $derived.by(() => {
    let sum = Number(formAdditionalCost || 0);
    for (const l of formLines) {
      if (l.is_bonus) continue;
      const gross = Number(l.received_qty || 0) * Number(l.unit_price || 0);
      const net = Math.max(0, gross - Number(l.discount_amount || 0) - Number(l.discount_2_amount || 0));
      const tax = net * (Number(l.tax_percent || 0) / 100);
      sum += net + tax;
    }
    return sum;
  });

  async function loadLookups() {
    try {
      const [supRes, stList, itRes] = await Promise.all([
        listSuppliers({ limit: 200 }),
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500, is_active: true }),
      ]);
      suppliers = supRes.data;
      storages = stList;
      catalogItems = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat referensi pembelian tunai';
    }
  }

  async function fetchDirectCashGRNs() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listGoodsReceipts({
        search: search.trim() || undefined,
        receipt_type: 'DIRECT_CASH',
        status: filterStatus || undefined,
        page,
        limit,
      });
      rows = res.data;
      totalItems = res.meta?.total_items ?? rows.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar pembelian tunai';
    } finally {
      isLoading = false;
    }
  }

  function newEmptyLine(): DirectCashLine {
    return {
      item_id: catalogItems[0]?.id || '',
      units: [],
      unit_id: '',
      received_qty: '1',
      unit_price: '0',
      discount_amount: '0',
      discount_2_amount: '0',
      tax_percent: '11',
      is_bonus: false,
      batch_number: '',
      expired_date: '',
      serial_number: '',
    };
  }

  async function loadLineUnits(idx: number) {
    const line = formLines[idx];
    if (!line?.item_id) return;
    try {
      const detail = await getItemById(line.item_id);
      const units = detail.units || [];
      const def = units.find((u) => u.is_base_unit) || units[0];
      formLines[idx] = { ...line, units, unit_id: def?.id || '' };
    } catch {
      formLines[idx] = { ...line, units: [], unit_id: '' };
    }
  }

  async function openCreate() {
    createErrorMsg = '';
    formStorageId = storages[0]?.id || '';
    formSupplierId = '';
    formDeliveryNote = '';
    formReceivedDate = localTodayISO();
    formCashCOA = '1112';
    formAdditionalCost = '0';
    formIsTaxCap = true;
    formNotes = '';
    formLines = [newEmptyLine()];
    createOpen = true;
    if (formLines[0].item_id) await loadLineUnits(0);
  }

  async function addLine() {
    const idx = formLines.length;
    formLines = [...formLines, newEmptyLine()];
    if (formLines[idx].item_id) await loadLineUnits(idx);
  }

  function removeLine(idx: number) {
    formLines = formLines.filter((_, i) => i !== idx);
  }

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    if (!formStorageId || !formDeliveryNote.trim() || formLines.length === 0) {
      createErrorMsg = 'Gudang tujuan, nomor nota/bon, dan minimal 1 item wajib diisi.';
      return;
    }
    if (formLines.some((l) => !l.item_id || Number(l.received_qty) <= 0)) {
      createErrorMsg = 'Setiap baris wajib memilih item dan qty > 0.';
      return;
    }

    isSaving = true;
    createErrorMsg = '';
    try {
      await createDirectCashGRN({
        storage_id: formStorageId,
        supplier_id: formSupplierId || undefined,
        delivery_note_number: formDeliveryNote.trim(),
        received_date: formReceivedDate,
        cash_coa_code: formCashCOA.trim() || '1112',
        additional_cost_amount: formAdditionalCost || '0',
        is_tax_capitalized: formIsTaxCap,
        notes: formNotes.trim() || undefined,
        items: formLines.map((l) => ({
          item_id: l.item_id,
          unit_id: l.unit_id || undefined,
          received_qty: l.received_qty,
          unit_price: l.is_bonus ? '0' : (l.unit_price || '0'),
          discount_amount: l.is_bonus ? '0' : (l.discount_amount || '0'),
          discount_2_amount: l.is_bonus ? '0' : (l.discount_2_amount || '0'),
          tax_percent: l.is_bonus ? '0' : (l.tax_percent || '0'),
          is_bonus: l.is_bonus,
          batch_number: l.batch_number.trim() || undefined,
          expired_date: l.expired_date || undefined,
          serial_number: l.serial_number.trim() || undefined,
        })),
      });
      createOpen = false;
      successMsg = 'Draf pembelian tunai berhasil dibuat. Buka detail untuk mem-posting ke stok & jurnal Kas.';
      await fetchDirectCashGRNs();
    } catch (err) {
      createErrorMsg = err instanceof Error ? err.message : 'Gagal membuat draf pembelian tunai';
    } finally {
      isSaving = false;
    }
  }

  async function openDetail(g: GRNRecord) {
    detailErrorMsg = '';
    postIdempotencyKey = createIdempotencyKey('grn-direct');
    try {
      selectedGRN = await getGoodsReceiptById(g.id);
      detailOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail pembelian tunai';
    }
  }

  async function handlePostGRN() {
    if (!selectedGRN) return;
    isProcessing = true;
    detailErrorMsg = '';
    try {
      selectedGRN = await postGoodsReceipt(selectedGRN.id, postIdempotencyKey || createIdempotencyKey('grn-direct'));
      successMsg = `Pembelian Tunai ${selectedGRN.grn_number} berhasil diposting (Stok masuk FEFO & Jurnal Kredit Kas ${selectedGRN.cash_coa_code || '1112'}).`;
      await fetchDirectCashGRNs();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal mem-posting pembelian tunai';
    } finally {
      isProcessing = false;
    }
  }

  async function handleCancelGRN() {
    if (!selectedGRN) return;
    const ok = await confirmDialog({
      title: 'Batalkan Draf Pembelian Tunai',
      message: `Batalkan draf ${selectedGRN.grn_number}?`,
      confirmText: 'Batalkan',
      variant: 'danger',
    });
    if (!ok) return;
    isProcessing = true;
    detailErrorMsg = '';
    try {
      selectedGRN = await cancelGoodsReceipt(selectedGRN.id, 'Dibatalkan oleh user');
      successMsg = `Draf ${selectedGRN.grn_number} dibatalkan.`;
      await fetchDirectCashGRNs();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal membatalkan draf';
    } finally {
      isProcessing = false;
    }
  }

  onMount(async () => {
    await loadLookups();
    await fetchDirectCashGRNs();
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center shrink-0">
        <Banknote class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Pembelian Tunai (Direct Cash)</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Pembelian cito/tunai tanpa PO: langsung masuk stok FEFO dan mengkredit akun Kas/Bank (bukan AP faktur).</p>
      </div>
    </div>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchDirectCashGRNs} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Refresh</span>
      </M3Button>
      {#if auth.hasPermission('procurement:receipt:write')}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Input Pembelian Tunai</span>
        </M3Button>
      {/if}
    </div>
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}
  {#if successMsg}
    <div class="p-3 rounded-xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  <!-- Filters -->
  <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 bg-white dark:bg-[#1e1f20] p-4 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <div class="relative sm:col-span-2">
      <label for="dc-search" class="sr-only">Cari nomor GRN atau nota</label>
      <Search class="w-4 h-4 text-[#747775] absolute left-3 top-2.5" />
      <input
        id="dc-search"
        type="text"
        bind:value={search}
        onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchDirectCashGRNs(); } }}
        placeholder="Cari No. Dokumen / No. Bon / Nota..."
        class="w-full h-9 pl-9 pr-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs"
      />
    </div>
    <div class="flex gap-2">
      <label for="dc-status" class="sr-only">Filter Status</label>
      <select id="dc-status" bind:value={filterStatus} onchange={() => { page = 1; fetchDirectCashGRNs(); }} class="flex-1 h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs">
        <option value="">Semua Status</option>
        <option value="DRAFT">DRAFT</option>
        <option value="POSTED">POSTED</option>
        <option value="CANCELLED">CANCELLED</option>
      </select>
      <M3Button variant="tonal" size="sm" onclick={() => { page = 1; fetchDirectCashGRNs(); }}>Cari</M3Button>
    </div>
  </div>

  <!-- Table -->
  <div class="overflow-x-auto bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
        <tr>
          <th class="px-4 py-3 font-semibold">No. Dokumen</th>
          <th class="px-4 py-3 font-semibold">No. Nota / Struk</th>
          <th class="px-4 py-3 font-semibold">Gudang Penerima</th>
          <th class="px-4 py-3 font-semibold">COA Kas</th>
          <th class="px-4 py-3 font-semibold">Tanggal</th>
          <th class="px-4 py-3 font-semibold text-right">Total</th>
          <th class="px-4 py-3 font-semibold">Status</th>
          <th class="px-4 py-3 font-semibold text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat daftar pembelian tunai...</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775]">Belum ada transaksi pembelian tunai.</td></tr>
        {:else}
          {#each rows as g (g.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0]">{g.grn_number}</td>
              <td class="px-4 py-3 font-mono">{g.delivery_note_number}</td>
              <td class="px-4 py-3">{g.storage_id ? (storageMap.get(g.storage_id) || g.storage_id) : '-'}</td>
              <td class="px-4 py-3 font-mono">{g.cash_coa_code || '1112'}</td>
              <td class="px-4 py-3 font-mono">{g.received_date}</td>
              <td class="px-4 py-3 text-right font-mono font-bold">{formatIDR(g.total_amount)}</td>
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} dokumen)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchDirectCashGRNs(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchDirectCashGRNs(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Create Direct Cash -->
<M3Modal isOpen={createOpen} title="Input Pembelian Tunai (Tanpa PO)" size="4xl" icon={Banknote} onsubmit={handleCreate} onClose={() => (createOpen = false)}>
  {#if createErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{createErrorMsg}</span>
    </div>
  {/if}

  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
      <div>
        <label for="f-dc-store" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Gudang Penerima <span class="text-rose-600">*</span></label>
        <select id="f-dc-store" bind:value={formStorageId} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name} ({s.storage_type})</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="f-dc-nota" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">No. Nota / Bon / Kwitansi <span class="text-rose-600">*</span></label>
        <input id="f-dc-nota" type="text" bind:value={formDeliveryNote} required placeholder="NOTA/TUNAI/..." class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
      </div>
      <div>
        <label for="f-dc-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Beli <span class="text-rose-600">*</span></label>
        <input id="f-dc-date" type="date" bind:value={formReceivedDate} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
      </div>
      <div>
        <label for="f-dc-sup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Toko / Apotek / PBF (Opsional)</label>
        <select id="f-dc-sup" bind:value={formSupplierId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">-- Beli Bebas / Non-Kontrak --</option>
          {#each suppliers as s (s.id)}
            <option value={s.id}>{s.code} - {s.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <CoaLookupInput id="f-dc-coa" label="Akun Kas / Bank Keluar" bind:value={formCashCOA} preferredType="ASSET" required helperText="Default Kas Kecil / Operasional: 1112." />
      </div>
      <div>
        <label for="f-dc-cost" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Biaya Tambahan / Ongkir (Rp)</label>
        <input id="f-dc-cost" type="number" min="0" step="0.01" bind:value={formAdditionalCost} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2">
      <label for="f-dc-taxcap" class="inline-flex items-center gap-2 cursor-pointer font-semibold">
        <input id="f-dc-taxcap" type="checkbox" bind:checked={formIsTaxCap} />
        <span>Kapitalisasi PPN ke dalam HPP Stok</span>
      </label>
      <M3Button variant="tonal" size="sm" onclick={addLine}>
        <Plus class="w-4 h-4" />
        <span>Tambah Item</span>
      </M3Button>
    </div>

    <div class="space-y-2.5 max-h-80 overflow-y-auto pr-1">
      {#each formLines as l, idx (idx)}
        <div class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 sm:grid-cols-6 gap-2.5 items-end">
          <div class="sm:col-span-2">
            <label for="dc-it-{idx}" class="block font-semibold mb-1">Item <span class="text-rose-600">*</span></label>
            <select id="dc-it-{idx}" bind:value={l.item_id} onchange={() => loadLineUnits(idx)} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
              {#each catalogItems as it (it.id)}
                <option value={it.id}>{it.code} - {it.name}</option>
              {/each}
            </select>
          </div>
          <div>
            <label for="dc-un-{idx}" class="block font-semibold mb-1">Satuan</label>
            <select id="dc-un-{idx}" bind:value={l.unit_id} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
              {#each l.units as u (u.id)}
                <option value={u.id}>{u.unit_name} (x{Number(u.conversion_factor)})</option>
              {/each}
            </select>
          </div>
          <div>
            <label for="dc-qty-{idx}" class="block font-semibold mb-1">Qty</label>
            <input id="dc-qty-{idx}" type="number" min="0.01" step="0.01" bind:value={l.received_qty} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right" />
          </div>
          <div>
            <label for="dc-prc-{idx}" class="block font-semibold mb-1">Harga/Satuan</label>
            <input id="dc-prc-{idx}" type="number" min="0" step="0.01" disabled={l.is_bonus} bind:value={l.unit_price} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right disabled:opacity-50" />
          </div>
          <div class="flex items-center justify-between gap-2 h-8">
            <label for="dc-bon-{idx}" class="inline-flex items-center gap-1 cursor-pointer font-semibold text-amber-700">
              <input id="dc-bon-{idx}" type="checkbox" bind:checked={l.is_bonus} />
              <span>Bonus</span>
            </label>
            <button type="button" onclick={() => removeLine(idx)} class="p-1.5 rounded-lg text-rose-700 hover:bg-rose-50" aria-label="Hapus baris">
              <Trash2 class="w-3.5 h-3.5" />
            </button>
          </div>
          <div>
            <label for="dc-bat-{idx}" class="block font-semibold mb-1">No. Batch</label>
            <input id="dc-bat-{idx}" type="text" bind:value={l.batch_number} placeholder="Wajib utk Obat/BMHP" class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
          </div>
          <div>
            <label for="dc-ed-{idx}" class="block font-semibold mb-1">Expired Date</label>
            <input id="dc-ed-{idx}" type="date" bind:value={l.expired_date} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]" />
          </div>
          <div>
            <label for="dc-d1-{idx}" class="block font-semibold mb-1">Diskon 1 (Rp)</label>
            <input id="dc-d1-{idx}" type="number" min="0" step="0.01" disabled={l.is_bonus} bind:value={l.discount_amount} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right" />
          </div>
          <div>
            <label for="dc-d2-{idx}" class="block font-semibold mb-1">Diskon 2 (Rp)</label>
            <input id="dc-d2-{idx}" type="number" min="0" step="0.01" disabled={l.is_bonus} bind:value={l.discount_2_amount} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right" />
          </div>
          <div>
            <label for="dc-tax-{idx}" class="block font-semibold mb-1">PPN (%)</label>
            <input id="dc-tax-{idx}" type="number" min="0" max="100" step="0.1" disabled={l.is_bonus} bind:value={l.tax_percent} class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right" />
          </div>
          <div>
            <label for="dc-sn-{idx}" class="block font-semibold mb-1">Serial Number</label>
            <input id="dc-sn-{idx}" type="text" bind:value={l.serial_number} placeholder="Opsional aset" class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
          </div>
        </div>
      {/each}
    </div>

    <div class="flex items-center justify-between pt-2 border-t border-[#e1e5ea] dark:border-[#353738]">
      <div class="flex-1 mr-4">
        <label for="f-dc-notes" class="sr-only">Catatan</label>
        <input id="f-dc-notes" type="text" bind:value={formNotes} placeholder="Catatan pembelian tunai..." class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
      </div>
      <div class="text-right">
        <span class="text-[#747775]">Estimasi Total Keluar Kas:</span>
        <div class="text-base font-bold font-mono text-[#0b57d0]">{formatIDR(estimatedTotal)}</div>
      </div>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (createOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>{isSaving ? 'Menyimpan...' : 'Simpan Draf Pembelian Tunai'}</M3Button>
  {/snippet}
</M3Modal>

<!-- Detail Modal -->
<M3Modal
  isOpen={detailOpen}
  title={selectedGRN ? `Detail Pembelian Tunai ${selectedGRN.grn_number}` : 'Detail Pembelian Tunai'}
  subtitle={selectedGRN ? `Nota: ${selectedGRN.delivery_note_number} • Status: ${selectedGRN.status}` : ''}
  size="4xl"
  icon={Banknote}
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
        <div><span class="text-[#747775]">Pemasok:</span><div class="font-semibold">{selectedGRN.supplier_id ? (supplierMap.get(selectedGRN.supplier_id) || selectedGRN.supplier_id) : 'Beli Bebas / Tunai'}</div></div>
        <div><span class="text-[#747775]">Gudang:</span><div class="font-semibold">{selectedGRN.storage_id ? (storageMap.get(selectedGRN.storage_id) || selectedGRN.storage_id) : '-'}</div></div>
        <div><span class="text-[#747775]">Akun Kas Kredit:</span><div class="font-mono font-semibold">{selectedGRN.cash_coa_code || '1112'}</div></div>
        <div><span class="text-[#747775]">Total Tunai:</span><div class="font-mono font-bold text-[#0b57d0]">{formatIDR(selectedGRN.total_amount)}</div></div>
      </div>

      <div class="overflow-auto rounded-xl border border-[#e1e5ea]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] border-b border-[#e1e5ea]">
            <tr>
              <th class="px-3 py-2">Item</th>
              <th class="px-3 py-2">Batch / ED</th>
              <th class="px-3 py-2 text-right">Diterima</th>
              <th class="px-3 py-2 text-right">HPP / Base</th>
              <th class="px-3 py-2 text-right">Total</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60">
            {#each selectedGRN.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2">
                  {itemMap.get(it.item_id)?.name || it.item_id}
                  {#if it.is_bonus}
                    <span class="ml-1 px-1.5 py-0.5 rounded bg-amber-100 text-amber-800 text-[10px] font-bold">BONUS</span>
                  {/if}
                </td>
                <td class="px-3 py-2 font-mono">{it.batch_number ? `${it.batch_number} (${it.expired_date || '-'})` : (it.serial_number || '-')}</td>
                <td class="px-3 py-2 text-right font-mono">{Number(it.received_qty)} {it.unit_name} ({Number(it.base_qty)})</td>
                <td class="px-3 py-2 text-right font-mono">{formatIDR(it.base_hpp)}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold">{formatIDR(it.line_total)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (detailOpen = false)}>Tutup</M3Button>
    {#if selectedGRN?.status === 'DRAFT'}
      {#if auth.hasPermission('procurement:receipt:write')}
        <M3Button variant="outlined" onclick={handleCancelGRN} disabled={isProcessing}>
          <XCircle class="w-4 h-4" />
          <span>Batalkan</span>
        </M3Button>
      {/if}
      {#if auth.hasPermission('procurement:receipt:post')}
        <M3Button onclick={handlePostGRN} disabled={isProcessing}>
          <CheckCircle class="w-4 h-4" />
          <span>{isProcessing ? 'Mem-posting...' : 'Post Masuk Stok & Jurnal Kas'}</span>
        </M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>
