<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Layers,
    RefreshCw,
    AlertTriangle,
    CheckCircle,
    ArrowRightCircle,
    XCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listSuppliers,
    listApprovedPRItems,
    closeRequisitionItem,
    createPOsFromWorkbench,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItemProductLines } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import {
    PO_CATEGORY_LABEL,
    PURCHASE_TYPE_LABEL,
    DELIVERY_TERM_LABEL,
  } from '$lib/components/procurement/poHelpers';
  import { formatIDR, localTodayISO } from '$lib/components/procurement/utils';
  import type {
    WorkbenchPRItemRecord,
    SupplierRecord,
    OrderCategory,
    PurchaseType,
    DeliveryTerm,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemProductLineRecord } from '$lib/types/master/item';

  type WorkbenchDraftRow = WorkbenchPRItemRecord & {
    selected: boolean;
    supplier_id: string;
    order_qty: string;
    unit_price: string;
    discount_1_percent: string;
    discount_2_percent: string;
    tax_percent: string;
  };

  let rows = $state<WorkbenchDraftRow[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let productLines = $state<ItemProductLineRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);

  let page = $state(1);
  let totalItems = $state(0);
  let totalPages = $state(1);
  const limit = 50;

  // Filter Daftar Permintaan Pembelian
  let filterStorageId = $state('');
  let filterProductLineId = $state('');
  let filterOrderCategory = $state<OrderCategory | ''>('');
  let filterPRNumber = $state('');
  let sortByOnHand = $state(true);

  // PO Creation header
  let formTargetStorageId = $state('');
  let formOrderDate = $state(localTodayISO());
  let formExpectedDeliveryDate = $state('');
  let formPurchaseType = $state<PurchaseType>('ROUTINE');
  let formDeliveryTerm = $state<DeliveryTerm>('BUYER_WAREHOUSE');
  let formIsCito = $state(false);
  let formNotes = $state('');

  let isLoading = $state(false);
  let isProcessing = $state(false);
  let closingItemId = $state<string | null>(null);
  let errorMsg = $state('');
  let successMsg = $state('');

  const selectedRows = $derived(
    rows.filter((r) => r.selected && Number(r.order_qty) > 0),
  );

  const estimatedPOGroupCount = $derived.by(() => {
    const groups = new Set<string>();
    for (const r of selectedRows) {
      if (r.supplier_id) {
        groups.add(`${r.supplier_id}__${r.order_category || 'REGULAR'}`);
      }
    }
    return groups.size;
  });

  const allSelected = $derived(
    rows.length > 0 && rows.every((r) => r.selected),
  );

  function toggleAll() {
    const next = !allSelected;
    rows = rows.map((r) => ({ ...r, selected: next }));
  }

  async function loadLookups() {
    try {
      const [stList, plRes, supRes] = await Promise.all([
        listStorages({ exclude_virtual: true }),
        getItemProductLines({ limit: 200, is_active: true }),
        listSuppliers({ limit: 300, is_active: true }),
      ]);
      storages = stList;
      productLines = plRes.data || [];
      suppliers = supRes.data;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat referensi workbench';
    }
  }

  async function fetchItems() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listApprovedPRItems({
        storage_id: filterStorageId || undefined,
        product_line_id: filterProductLineId || undefined,
        order_category: filterOrderCategory || undefined,
        pr_number: filterPRNumber.trim() || undefined,
        sort_by_on_hand: sortByOnHand,
        page,
        limit,
      });
      const defaultSupId = suppliers[0]?.id || '';
      rows = (res.data || []).map((it) => ({
        ...it,
        selected: false,
        supplier_id: it.preferred_supplier_id || defaultSupId,
        order_qty: String(Number(it.remaining_qty || 0)),
        unit_price: String(Number(it.estimated_unit_price || 0)),
        discount_1_percent: String(Number(it.discount_1_percent || 0)),
        discount_2_percent: String(Number(it.discount_2_percent || 0)),
        tax_percent: '11',
      }));
      totalItems = res.meta?.total_items ?? rows.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar item PR disetujui';
    } finally {
      isLoading = false;
    }
  }

  async function handleProcessToPO() {
    if (selectedRows.length === 0) {
      errorMsg = 'Centang minimal 1 item PR yang akan dijadikan PO.';
      return;
    }
    if (selectedRows.some((r) => !r.supplier_id)) {
      errorMsg = 'Semua item yang dipilih wajib memiliki Supplier / PBF.';
      return;
    }
    if (selectedRows.some((r) => Number(r.order_qty) > Number(r.remaining_qty))) {
      errorMsg = 'Qty Pesan tidak boleh melebihi Sisa Qty PR (Remaining).';
      return;
    }

    isProcessing = true;
    errorMsg = '';
    successMsg = '';
    try {
      const resp = await createPOsFromWorkbench({
        target_storage_id: formTargetStorageId || filterStorageId || undefined,
        order_date: formOrderDate,
        expected_delivery_date: formExpectedDeliveryDate || undefined,
        purchase_type: formPurchaseType,
        is_cito: formIsCito,
        delivery_term: formDeliveryTerm,
        notes: formNotes.trim() || undefined,
        items: selectedRows.map((r) => ({
          pr_item_id: r.pr_item_id,
          supplier_id: r.supplier_id,
          order_qty: r.order_qty,
          unit_price: r.unit_price || '0',
          discount_1_percent: r.discount_1_percent || '0',
          discount_2_percent: r.discount_2_percent || '0',
          tax_percent: r.tax_percent || '0',
          specifications: r.specifications || undefined,
        })),
      });
      const nums = (resp.created_pos || []).map((p) => p.po_number).join(', ');
      successMsg = `Berhasil membuat ${resp.group_count} draf PO otomatis terkelompok by Supplier x Jenis Pemesanan: ${nums}.`;
      await fetchItems();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal mengonversi item PR menjadi PO';
    } finally {
      isProcessing = false;
    }
  }

  async function handleClosePRItem(row: WorkbenchDraftRow) {
    const ok = await confirmDialog({
      title: 'Tutup Sisa Item PR',
      message: `Tutup sisa permintaan ${row.item_name} dari ${row.pr_number}? Baris ini tidak akan muncul lagi di antrean konversi PO.`,
      confirmText: 'Tutup Baris PR',
      variant: 'danger',
    });
    if (!ok) return;
    closingItemId = row.pr_item_id;
    errorMsg = '';
    try {
      await closeRequisitionItem(row.pr_id, row.pr_item_id, 'Ditutup dari Daftar Permintaan Pembelian');
      successMsg = `Item ${row.item_name} (${row.pr_number}) telah ditutup.`;
      await fetchItems();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menutup item PR';
    } finally {
      closingItemId = null;
    }
  }

  onMount(async () => {
    await loadLookups();
    await fetchItems();
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center shrink-0">
        <Layers class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Daftar Permintaan Pembelian (PR to PO)</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Pilih item PR disetujui lintas nomor PR, tentukan PBF &amp; harga, lalu pecah otomatis menjadi draf PO.</p>
      </div>
    </div>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchItems} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Refresh</span>
      </M3Button>
      {#if auth.hasPermission('procurement:po:write')}
        <M3Button size="sm" onclick={handleProcessToPO} disabled={isProcessing || selectedRows.length === 0}>
          <ArrowRightCircle class="w-4 h-4" />
          <span>{isProcessing ? 'Memproses...' : `Proses ke PO (${selectedRows.length} item → ${estimatedPOGroupCount} PO)`}</span>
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

  <!-- Filter & PO Defaults -->
  <div class="bg-white dark:bg-[#1e1f20] p-4 rounded-2xl border border-[#e1e5ea] dark:border-[#353738] flex flex-col gap-3 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
      <div>
        <label for="wb-store" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Filter Lokasi PR</label>
        <select id="wb-store" bind:value={filterStorageId} onchange={() => { page = 1; fetchItems(); }} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Semua Lokasi</option>
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="wb-pl" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Product Line</label>
        <select id="wb-pl" bind:value={filterProductLineId} onchange={() => { page = 1; fetchItems(); }} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Semua Product Line</option>
          {#each productLines as pl (pl.id)}
            <option value={pl.id}>{pl.code} - {pl.name}</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="wb-cat" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Jenis Pemesanan</label>
        <select id="wb-cat" bind:value={filterOrderCategory} onchange={() => { page = 1; fetchItems(); }} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Semua Jenis</option>
          {#each Object.entries(PO_CATEGORY_LABEL) as [val, label] (val)}
            <option value={val}>{label}</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="wb-pr" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">No. Permintaan</label>
        <input
          id="wb-pr"
          type="text"
          bind:value={filterPRNumber}
          onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchItems(); } }}
          placeholder="PR/202612/..."
          class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
        />
      </div>

      <div class="flex flex-col justify-end">
        <label for="wb-sort" class="inline-flex items-center gap-2 cursor-pointer h-9 font-semibold">
          <input id="wb-sort" type="checkbox" bind:checked={sortByOnHand} onchange={() => { page = 1; fetchItems(); }} />
          <span>Urutkan On HAND Terkecil</span>
        </label>
      </div>
    </div>

    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 pt-2 border-t border-[#e1e5ea] dark:border-[#353738]">
      <div>
        <label for="wb-tstore" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Gudang Penerima PO</label>
        <select id="wb-tstore" bind:value={formTargetStorageId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Ikuti Lokasi PR</option>
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="wb-odate" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Pesan PO <span class="text-rose-600">*</span></label>
        <input id="wb-odate" type="date" bind:value={formOrderDate} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
      </div>
      <div>
        <label for="wb-edate" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tgl Dibutuhkan / Kirim</label>
        <input id="wb-edate" type="date" bind:value={formExpectedDeliveryDate} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
      </div>
      <div>
        <label for="wb-ptype" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Jenis Pembelian</label>
        <select id="wb-ptype" bind:value={formPurchaseType} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          {#each Object.entries(PURCHASE_TYPE_LABEL) as [val, label] (val)}
            <option value={val}>{label}</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="wb-dterm" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tipe Franko</label>
        <select id="wb-dterm" bind:value={formDeliveryTerm} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          {#each Object.entries(DELIVERY_TERM_LABEL) as [val, label] (val)}
            <option value={val}>{label}</option>
          {/each}
        </select>
      </div>
    </div>
  </div>

  <!-- Workbench Table -->
  <div class="overflow-x-auto bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
        <tr>
          <th class="px-3 py-3 text-center">
            <label for="wb-chk-all" class="sr-only">Pilih semua</label>
            <input id="wb-chk-all" type="checkbox" checked={allSelected} onchange={toggleAll} />
          </th>
          <th class="px-3 py-3 font-semibold">Item &amp; PR</th>
          <th class="px-3 py-3 font-semibold text-right">Sisa PR</th>
          <th class="px-3 py-3 font-semibold text-right">Pesan</th>
          <th class="px-3 py-3 font-semibold text-right">Harga Satuan</th>
          <th class="px-3 py-3 font-semibold text-right">D1% / D2% / PPN%</th>
          <th class="px-3 py-3 font-semibold">Supplier / PBF</th>
          <th class="px-3 py-3 font-semibold text-right">On HAND (Lok/All/PO)</th>
          <th class="px-3 py-3 font-semibold text-right">MIN / MAKS</th>
          <th class="px-3 py-3 font-semibold text-right">Tutup</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="10" class="px-4 py-8 text-center text-[#747775]">Memuat item PR disetujui...</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="10" class="px-4 py-10 text-center text-[#747775]">Belum ada item PR berstatus APPROVED yang siap diproses ke PO.</td></tr>
        {:else}
          {#each rows as r, idx (r.pr_item_id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-3 py-2.5 text-center">
                <label for="wb-chk-{idx}" class="sr-only">Pilih {r.item_name}</label>
                <input id="wb-chk-{idx}" type="checkbox" bind:checked={r.selected} />
              </td>
              <td class="px-3 py-2.5 min-w-44">
                <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{r.item_name}</div>
                <div class="text-[10px] font-mono text-[#747775]">
                  <span class="text-[#0b57d0] font-bold">{r.pr_number}</span> • {r.item_code} • {PO_CATEGORY_LABEL[r.order_category] || r.order_category}
                  {#if r.pr_is_cito}
                    <span class="ml-1 px-1 rounded bg-rose-100 text-rose-800 font-bold">CITO</span>
                  {/if}
                </div>
              </td>
              <td class="px-3 py-2.5 text-right font-mono">
                {Number(r.remaining_qty)} {r.unit_name}
                <div class="text-[10px] text-[#747775]">x{Number(r.conversion_factor || 1)}</div>
              </td>
              <td class="px-3 py-2.5 text-right">
                <label for="wb-qty-{idx}" class="sr-only">Qty pesan {r.item_name}</label>
                <input
                  id="wb-qty-{idx}"
                  type="number"
                  min="0"
                  max={Number(r.remaining_qty)}
                  step="0.01"
                  bind:value={r.order_qty}
                  class="w-20 h-8 px-2 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-right font-mono font-bold"
                />
              </td>
              <td class="px-3 py-2.5 text-right">
                <label for="wb-prc-{idx}" class="sr-only">Harga satuan {r.item_name}</label>
                <input
                  id="wb-prc-{idx}"
                  type="number"
                  min="0"
                  step="0.01"
                  bind:value={r.unit_price}
                  class="w-24 h-8 px-2 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-right font-mono"
                />
              </td>
              <td class="px-3 py-2.5 text-right">
                <div class="inline-flex items-center gap-1">
                  <label for="wb-d1-{idx}" class="sr-only">Diskon 1%</label>
                  <input id="wb-d1-{idx}" type="number" min="0" max="100" step="0.1" bind:value={r.discount_1_percent} class="w-12 h-8 px-1 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-right font-mono" />
                  <label for="wb-d2-{idx}" class="sr-only">Diskon 2%</label>
                  <input id="wb-d2-{idx}" type="number" min="0" max="100" step="0.1" bind:value={r.discount_2_percent} class="w-12 h-8 px-1 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-right font-mono" />
                  <label for="wb-tax-{idx}" class="sr-only">PPN %</label>
                  <input id="wb-tax-{idx}" type="number" min="0" max="100" step="0.1" bind:value={r.tax_percent} class="w-12 h-8 px-1 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-right font-mono" />
                </div>
              </td>
              <td class="px-3 py-2.5 min-w-44">
                <label for="wb-sup-{idx}" class="sr-only">Supplier {r.item_name}</label>
                <select
                  id="wb-sup-{idx}"
                  bind:value={r.supplier_id}
                  class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs"
                >
                  <option value="">-- Pilih PBF --</option>
                  {#each suppliers as s (s.id)}
                    <option value={s.id}>{s.code} - {s.name}</option>
                  {/each}
                </select>
              </td>
              <td class="px-3 py-2.5 text-right font-mono">
                <span class="font-bold text-[#0b57d0]">{Number(r.on_hand_location)}</span> / {Number(r.on_hand_all)} / {Number(r.open_po_qty)}
              </td>
              <td class="px-3 py-2.5 text-right font-mono">{Number(r.min_stock)} / {Number(r.max_stock)}</td>
              <td class="px-3 py-2.5 text-right">
                {#if auth.hasPermission('procurement:requisition:write')}
                  <button
                    type="button"
                    disabled={closingItemId === r.pr_item_id}
                    onclick={() => handleClosePRItem(r)}
                    class="p-1.5 rounded-lg bg-rose-50 text-rose-700 cursor-pointer hover:bg-rose-100 disabled:opacity-50"
                    title="Tutup sisa baris PR ini"
                    aria-label="Tutup baris PR"
                  >
                    <XCircle class="w-3.5 h-3.5" />
                  </button>
                {/if}
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <!-- Pagination -->
  <div class="flex items-center justify-between text-xs text-[#444746] dark:text-[#c4c7c5]">
    <span>Halaman {page} dari {totalPages} (Total {totalItems} item siap PO)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchItems(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchItems(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>
