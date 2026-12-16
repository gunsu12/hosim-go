<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Sparkles,
    RefreshCw,
    AlertTriangle,
    CheckCircle,
    Info,
    ShoppingBag,
  } from '@lucide/svelte';
  import {
    listSuppliers,
    getSmartReorderSuggestions,
    createRequisition,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItemProductLines } from '$lib/api/catalog';
  import { getDepartments } from '$lib/api/organization';
  import { auth } from '$lib/stores/auth.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { PO_CATEGORY_LABEL } from '$lib/components/procurement/poHelpers';
  import { formatIDR, localTodayISO } from '$lib/components/procurement/utils';
  import type {
    SmartReorderItemRecord,
    SupplierRecord,
    OrderCategory,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemProductLineRecord } from '$lib/types/master/item';
  import type { DepartementRecord } from '$lib/types/master/departement';

  type ReorderDraftRow = SmartReorderItemRecord & {
    selected: boolean;
    order_qty_input: string;
  };

  let rows = $state<ReorderDraftRow[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let productLines = $state<ItemProductLineRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let departments = $state<DepartementRecord[]>([]);

  // Filter saran pengadaan ulang
  let filterStorageId = $state('');
  let filterProductLineId = $state('');
  let filterOrderCategory = $state<OrderCategory | ''>('');
  let filterSupplierId = $state('');
  let filterTarget = $state<'MIN' | 'MAKS'>('MAKS');
  let filterOnHandScope = $state<'LOCATION' | 'ALL'>('LOCATION');
  let filterShowMode = $state<'NEEDED_ONLY' | 'ALL'>('NEEDED_ONLY');
  let filterUsageDays = $state(30);

  // Header PR input
  let formDepartmentId = $state('');
  let formRequestDate = $state(localTodayISO());
  let formIsCito = $state(false);
  let formNotes = $state('Re-order otomatis berdasarkan buffer MIN/MAKS');

  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let successMsg = $state('');

  const selectedCount = $derived(
    rows.filter((r) => r.selected && Number(r.order_qty_input) > 0).length,
  );

  const allSelected = $derived(
    rows.length > 0 && rows.every((r) => r.selected),
  );

  function toggleAll() {
    const next = !allSelected;
    rows = rows.map((r) => ({ ...r, selected: next }));
  }

  async function loadLookups() {
    try {
      const [stList, plRes, supRes, depRes] = await Promise.all([
        listStorages({ exclude_virtual: true }),
        getItemProductLines({ limit: 200, is_active: true }),
        listSuppliers({ limit: 200, is_active: true }),
        getDepartments({ limit: 200 }),
      ]);
      storages = stList;
      productLines = plRes.data || [];
      suppliers = supRes.data;
      departments = depRes.data || [];
      if (!filterStorageId && storages.length > 0) filterStorageId = storages[0].id;
      if (!formDepartmentId && departments.length > 0) formDepartmentId = departments[0].id;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data referensi reorder';
    }
  }

  async function fetchSuggestions() {
    if (!filterStorageId) {
      rows = [];
      return;
    }
    isLoading = true;
    errorMsg = '';
    try {
      const list = await getSmartReorderSuggestions({
        storage_id: filterStorageId,
        product_line_id: filterProductLineId || undefined,
        order_category: filterOrderCategory || undefined,
        supplier_id: filterSupplierId || undefined,
        target: filterTarget,
        on_hand_scope: filterOnHandScope,
        show_mode: filterShowMode,
        usage_window_days: filterUsageDays || 30,
        limit: 200,
      });
      rows = list.map((item) => {
        const recQty = Number(item.recommended_qty || 0);
        return {
          ...item,
          selected: recQty > 0,
          order_qty_input: recQty > 0 ? String(recQty) : '0',
        };
      });
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal menghitung smart reorder suggestion';
    } finally {
      isLoading = false;
    }
  }

  async function processReorder(allPositive: boolean) {
    if (!formDepartmentId) {
      errorMsg = 'Pilih Departemen / Unit Pemohon terlebih dahulu.';
      return;
    }
    const chosen = rows.filter((r) =>
      allPositive ? Number(r.order_qty_input) > 0 : r.selected && Number(r.order_qty_input) > 0,
    );
    if (chosen.length === 0) {
      errorMsg = 'Tidak ada item dengan Qty Minta Beli > 0 yang dipilih.';
      return;
    }

    isProcessing = true;
    errorMsg = '';
    successMsg = '';
    try {
      const pr = await createRequisition({
        department_id: formDepartmentId,
        target_storage_id: filterStorageId || undefined,
        product_line_id: filterProductLineId || undefined,
        order_category: (filterOrderCategory || undefined) as OrderCategory | undefined,
        is_cito: formIsCito,
        request_date: formRequestDate,
        priority: formIsCito ? 'CITO' : 'NORMAL',
        notes: formNotes.trim() || 'Smart Reorder PR',
        items: chosen.map((c) => ({
          item_id: c.item_id,
          unit_id: c.unit_id,
          requested_qty: c.order_qty_input,
          estimated_unit_price: String(c.last_unit_price || '0'),
          preferred_supplier_id: c.preferred_supplier_id || undefined,
          discount_1_percent: String(c.discount_1_percent || '0'),
          discount_2_percent: String(c.discount_2_percent || '0'),
        })),
      });
      successMsg = `Draf PR ${pr.pr_number} (${chosen.length} item) berhasil dibuat dari Smart Reorder. Silakan ajukan/approve di menu Permintaan Pembelian.`;
      await fetchSuggestions();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal membuat PR dari Smart Reorder';
    } finally {
      isProcessing = false;
    }
  }

  onMount(async () => {
    await loadLookups();
    await fetchSuggestions();
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center shrink-0">
        <Sparkles class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Re-order Permintaan Pembelian</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Kalkulasi otomatis kebutuhan pembelian dari buffer MIN/MAKS, stok on-hand, open PR, dan open PO.</p>
      </div>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchSuggestions} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Refresh</span>
      </M3Button>
      {#if auth.hasPermission('procurement:requisition:write')}
        <M3Button variant="tonal" size="sm" onclick={() => processReorder(false)} disabled={isProcessing || selectedCount === 0}>
          <ShoppingBag class="w-4 h-4" />
          <span>Proses Terpilih ({selectedCount})</span>
        </M3Button>
        <M3Button size="sm" onclick={() => processReorder(true)} disabled={isProcessing || rows.length === 0}>
          <Sparkles class="w-4 h-4" />
          <span>Proses Semua Item</span>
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

  <!-- Parameter & PR Header Card -->
  <div class="bg-white dark:bg-[#1e1f20] p-4 rounded-2xl border border-[#e1e5ea] dark:border-[#353738] flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
      <div>
        <label for="ro-store" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Lokasi / Gudang Tujuan <span class="text-rose-600">*</span></label>
        <select id="ro-store" bind:value={filterStorageId} onchange={fetchSuggestions} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">-- Pilih Lokasi --</option>
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name} ({s.storage_type})</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="ro-pl" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Product Line</label>
        <select id="ro-pl" bind:value={filterProductLineId} onchange={fetchSuggestions} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Semua Product Line</option>
          {#each productLines as pl (pl.id)}
            <option value={pl.id}>{pl.code} - {pl.name}</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="ro-cat" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Jenis Pemesanan</label>
        <select id="ro-cat" bind:value={filterOrderCategory} onchange={fetchSuggestions} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Semua Jenis Pemesanan</option>
          {#each Object.entries(PO_CATEGORY_LABEL) as [val, label] (val)}
            <option value={val}>{label}</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="ro-sup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Filter Pemasok Pilihan</label>
        <select id="ro-sup" bind:value={filterSupplierId} onchange={fetchSuggestions} class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">Semua Pemasok</option>
          {#each suppliers as s (s.id)}
            <option value={s.id}>{s.code} - {s.name}</option>
          {/each}
        </select>
      </div>
    </div>

    <!-- Radio controls -->
    <div class="grid grid-cols-1 md:grid-cols-3 gap-4 pt-2 border-t border-[#e1e5ea] dark:border-[#353738]">
      <div>
        <span class="block font-semibold mb-1.5 text-[#444746] dark:text-[#c4c7c5]">Target Jumlah Diminta</span>
        <div class="flex items-center gap-4">
          <label for="ro-target-min" class="inline-flex items-center gap-1.5 cursor-pointer">
            <input id="ro-target-min" type="radio" bind:group={filterTarget} value="MIN" onchange={fetchSuggestions} />
            <span>MIN Stock</span>
          </label>
          <label for="ro-target-maks" class="inline-flex items-center gap-1.5 cursor-pointer">
            <input id="ro-target-maks" type="radio" bind:group={filterTarget} value="MAKS" onchange={fetchSuggestions} />
            <span>MAKS Stock</span>
          </label>
        </div>
      </div>

      <div>
        <span class="block font-semibold mb-1.5 text-[#444746] dark:text-[#c4c7c5]">Acuan On HAND</span>
        <div class="flex items-center gap-4">
          <label for="ro-oh-loc" class="inline-flex items-center gap-1.5 cursor-pointer">
            <input id="ro-oh-loc" type="radio" bind:group={filterOnHandScope} value="LOCATION" onchange={fetchSuggestions} />
            <span>Lokasi dipilih</span>
          </label>
          <label for="ro-oh-all" class="inline-flex items-center gap-1.5 cursor-pointer">
            <input id="ro-oh-all" type="radio" bind:group={filterOnHandScope} value="ALL" onchange={fetchSuggestions} />
            <span>Semua Lokasi</span>
          </label>
        </div>
      </div>

      <div>
        <span class="block font-semibold mb-1.5 text-[#444746] dark:text-[#c4c7c5]">Tampilkan Data</span>
        <div class="flex items-center gap-4">
          <label for="ro-show-need" class="inline-flex items-center gap-1.5 cursor-pointer">
            <input id="ro-show-need" type="radio" bind:group={filterShowMode} value="NEEDED_ONLY" onchange={fetchSuggestions} />
            <span>Perlu diminta beli</span>
          </label>
          <label for="ro-show-all" class="inline-flex items-center gap-1.5 cursor-pointer">
            <input id="ro-show-all" type="radio" bind:group={filterShowMode} value="ALL" onchange={fetchSuggestions} />
            <span>Semua item</span>
          </label>
        </div>
      </div>
    </div>

    <!-- Header PR Metadata + Formula Banner -->
    <div class="grid grid-cols-1 sm:grid-cols-4 gap-3 pt-2 border-t border-[#e1e5ea] dark:border-[#353738]">
      <div>
        <label for="ro-dept" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Departemen Pemohon PR <span class="text-rose-600">*</span></label>
        <select id="ro-dept" bind:value={formDepartmentId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
          <option value="">-- Pilih Departemen --</option>
          {#each departments as d (d.id)}
            <option value={d.id}>{d.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="ro-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal PR <span class="text-rose-600">*</span></label>
        <input id="ro-date" type="date" bind:value={formRequestDate} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
      </div>
      <div>
        <label for="ro-days" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Window Pemakaian (Hari)</label>
        <input id="ro-days" type="number" min="1" max="365" bind:value={filterUsageDays} onchange={fetchSuggestions} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
      </div>
      <div class="flex flex-col justify-end">
        <label for="ro-cito" class="inline-flex items-center gap-2 cursor-pointer font-semibold text-rose-700 dark:text-rose-300 h-9">
          <input id="ro-cito" type="checkbox" bind:checked={formIsCito} />
          <span>Tandai PR CITO (Darurat)</span>
        </label>
      </div>
    </div>

    <div class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center gap-2 text-[11px] text-[#444746] dark:text-[#c4c7c5]">
      <Info class="w-4 h-4 text-[#0b57d0] shrink-0" />
      <span><strong>*Qty Minta Beli</strong> = max(0, ({filterTarget}) - On HAND ({filterOnHandScope === 'LOCATION' ? 'Lokasi' : 'Semua'}) - Sedang Diminta (Open PR) - Sedang Dipesan (Open PO))</span>
    </div>
  </div>

  <!-- Table -->
  <div class="overflow-x-auto bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
        <tr>
          <th class="px-3 py-3 text-center">
            <label for="ro-chk-all" class="sr-only">Pilih semua baris</label>
            <input id="ro-chk-all" type="checkbox" checked={allSelected} onchange={toggleAll} />
          </th>
          <th class="px-3 py-3 font-semibold">Item</th>
          <th class="px-3 py-3 font-semibold text-right">MIN / MAKS</th>
          <th class="px-3 py-3 font-semibold text-right">Rata2/Hr</th>
          <th class="px-3 py-3 font-semibold text-right">On HAND Lokasi</th>
          <th class="px-3 py-3 font-semibold text-right">On HAND Semua</th>
          <th class="px-3 py-3 font-semibold text-right">Open PR / PO</th>
          <th class="px-3 py-3 font-semibold text-right">Rekomendasi</th>
          <th class="px-3 py-3 font-semibold text-right">*Qty Minta Beli</th>
          <th class="px-3 py-3 font-semibold">Supplier &amp; Harga Terakhir</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="10" class="px-4 py-8 text-center text-[#747775]">Menghitung reorder berdasarkan stok &amp; pemakaian...</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="10" class="px-4 py-10 text-center text-[#747775]">Tidak ada data Reorder Permintaan Pembelian pada filter ini.</td></tr>
        {:else}
          {#each rows as r, idx (r.item_id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-3 py-2.5 text-center">
                <label for="ro-chk-{idx}" class="sr-only">Pilih {r.item_name}</label>
                <input id="ro-chk-{idx}" type="checkbox" bind:checked={r.selected} />
              </td>
              <td class="px-3 py-2.5">
                <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{r.item_name}</div>
                <div class="text-[10px] font-mono text-[#747775]">{r.item_code} • {r.unit_name} (x{Number(r.conversion_factor || 1)})</div>
              </td>
              <td class="px-3 py-2.5 text-right font-mono">{Number(r.min_stock)} / {Number(r.max_stock)}</td>
              <td class="px-3 py-2.5 text-right font-mono">{Number(r.avg_daily_usage || 0).toFixed(2)}</td>
              <td class="px-3 py-2.5 text-right font-mono font-semibold text-[#0b57d0]">{Number(r.on_hand_location)}</td>
              <td class="px-3 py-2.5 text-right font-mono">{Number(r.on_hand_all)}</td>
              <td class="px-3 py-2.5 text-right font-mono">{Number(r.open_pr_qty)} / {Number(r.open_po_qty)}</td>
              <td class="px-3 py-2.5 text-right font-mono font-bold text-emerald-700 dark:text-emerald-300">{Number(r.recommended_qty)}</td>
              <td class="px-3 py-2.5 text-right">
                <label for="ro-qty-{idx}" class="sr-only">Qty minta beli {r.item_name}</label>
                <input
                  id="ro-qty-{idx}"
                  type="number"
                  min="0"
                  step="1"
                  bind:value={r.order_qty_input}
                  class="w-20 h-8 px-2 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-right font-mono font-bold"
                />
              </td>
              <td class="px-3 py-2.5">
                {#if r.preferred_supplier_name}
                  <div class="font-semibold">{r.preferred_supplier_name}</div>
                  <div class="text-[10px] font-mono text-[#747775]">{formatIDR(r.last_unit_price)} (D1 {Number(r.discount_1_percent || 0)}% / D2 {Number(r.discount_2_percent || 0)}%)</div>
                {:else}
                  <span class="text-[#747775]">- Belum diset -</span>
                {/if}
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>
