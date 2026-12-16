<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Tag,
    Plus,
    Search,
    Pencil,
    Trash2,
    RefreshCw,
    AlertTriangle,
    CheckCircle,
    Star,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listSuppliers,
    listSupplierItems,
    createSupplierItem,
    updateSupplierItem,
    deleteSupplierItem,
  } from '$lib/api/procurement';
  import { getItems, getItemById } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import { formatIDR, localTodayISO } from '$lib/components/procurement/utils';
  import type {
    SupplierRecord,
    SupplierItemRecord,
    UpsertSupplierItemDTO,
  } from '$lib/types/procurement';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

  let rows = $state<SupplierItemRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(1);
  let page = $state(1);
  const limit = 20;

  let search = $state('');
  let filterSupplierId = $state('');
  let filterPreferred = $state<'' | 'true'>('');
  let filterActive = $state<'' | 'true' | 'false'>('');

  let isLoading = $state(false);
  let isSaving = $state(false);
  let deletingId = $state<string | null>(null);
  let errorMsg = $state('');
  let modalErrorMsg = $state('');
  let successMsg = $state('');
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  // Create / Edit Modal
  let modalOpen = $state(false);
  let editingId = $state<string | null>(null);
  let formSupplierId = $state('');
  let formItemId = $state('');
  let formItemSearch = $state('');
  let formUnits = $state<ItemUnitRecord[]>([]);
  let formUnitId = $state('');
  let formSupplierItemCode = $state('');
  let formSupplierItemName = $state('');
  let formUnitPrice = $state('0');
  let formDisc1 = $state('0');
  let formDisc2 = $state('0');
  let formLeadTime = $state(2);
  let formMinOrderQty = $state('1');
  let formLastQuotedDate = $state(localTodayISO());
  let formIsPreferred = $state(false);
  let formIsActive = $state(true);
  let formNotes = $state('');

  const filteredModalItems = $derived(
    catalogItems
      .filter((it) => {
        const q = formItemSearch.trim().toLowerCase();
        if (!q) return true;
        return (
          it.name.toLowerCase().includes(q) ||
          it.code.toLowerCase().includes(q)
        );
      })
      .slice(0, 80),
  );

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((it) => [it.id, it])));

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
      const [supRes, itemRes] = await Promise.all([
        listSuppliers({ limit: 300, is_active: true }),
        getItems({ limit: 500, is_active: true }),
      ]);
      suppliers = supRes.data;
      catalogItems = itemRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data master pemasok & item';
    }
  }

  async function fetchSupplierItems() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listSupplierItems({
        search: search.trim() || undefined,
        supplier_id: filterSupplierId || undefined,
        is_preferred: filterPreferred === 'true' ? true : undefined,
        is_active:
          filterActive === '' ? undefined : filterActive === 'true',
        page,
        limit,
      });
      rows = res.data;
      totalItems = res.meta?.total_items ?? rows.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat katalog harga PBF';
    } finally {
      isLoading = false;
    }
  }

  async function loadUnitsForItem(itemId: string, preferredUnitId?: string) {
    if (!itemId) {
      formUnits = [];
      formUnitId = '';
      return;
    }
    try {
      const detail = await getItemById(itemId);
      formUnits = detail.units || [];
      if (preferredUnitId && formUnits.some((u) => u.id === preferredUnitId)) {
        formUnitId = preferredUnitId;
      } else {
        const def = formUnits.find((u) => u.is_base_unit) || formUnits[0];
        formUnitId = def?.id || '';
      }
    } catch {
      formUnits = [];
      formUnitId = '';
    }
  }

  async function openCreate() {
    modalErrorMsg = '';
    editingId = null;
    formSupplierId = filterSupplierId || suppliers[0]?.id || '';
    formItemSearch = '';
    formItemId = catalogItems[0]?.id || '';
    formSupplierItemCode = '';
    formSupplierItemName = '';
    formUnitPrice = '0';
    formDisc1 = '0';
    formDisc2 = '0';
    formLeadTime = 2;
    formMinOrderQty = '1';
    formLastQuotedDate = localTodayISO();
    formIsPreferred = false;
    formIsActive = true;
    formNotes = '';
    modalOpen = true;
    if (formItemId) await loadUnitsForItem(formItemId);
  }

  async function openEdit(row: SupplierItemRecord) {
    modalErrorMsg = '';
    editingId = row.id;
    formSupplierId = row.supplier_id;
    formItemSearch = '';
    formItemId = row.item_id;
    formSupplierItemCode = row.supplier_item_code || '';
    formSupplierItemName = row.supplier_item_name || '';
    formUnitPrice = String(Number(row.unit_price || 0));
    formDisc1 = String(Number(row.discount_1_percent || 0));
    formDisc2 = String(Number(row.discount_2_percent || 0));
    formLeadTime = row.lead_time_days ?? 2;
    formMinOrderQty = String(Number(row.min_order_qty || 1));
    formLastQuotedDate = row.last_quoted_date || localTodayISO();
    formIsPreferred = row.is_preferred;
    formIsActive = row.is_active;
    formNotes = row.notes || '';
    modalOpen = true;
    await loadUnitsForItem(row.item_id, row.unit_id);
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    if (!formSupplierId || !formItemId) {
      modalErrorMsg = 'Pemasok dan Item RS wajib dipilih.';
      return;
    }
    if (Number(formUnitPrice) < 0) {
      modalErrorMsg = 'Harga beli satuan tidak boleh negatif.';
      return;
    }
    isSaving = true;
    modalErrorMsg = '';
    const payload: UpsertSupplierItemDTO = {
      supplier_id: formSupplierId,
      item_id: formItemId,
      unit_id: formUnitId || undefined,
      supplier_item_code: formSupplierItemCode.trim() || undefined,
      supplier_item_name: formSupplierItemName.trim() || undefined,
      unit_price: String(formUnitPrice || '0'),
      discount_1_percent: String(formDisc1 || '0'),
      discount_2_percent: String(formDisc2 || '0'),
      lead_time_days: Number(formLeadTime || 0),
      min_order_qty: String(formMinOrderQty || '1'),
      is_preferred: formIsPreferred,
      is_active: formIsActive,
      last_quoted_date: formLastQuotedDate || undefined,
      notes: formNotes.trim() || undefined,
    };
    try {
      if (editingId) {
        await updateSupplierItem(editingId, payload);
        showSuccess('Katalog harga PBF berhasil diperbarui.');
      } else {
        await createSupplierItem(payload);
        showSuccess('Katalog harga PBF berhasil ditambahkan.');
      }
      modalOpen = false;
      await fetchSupplierItems();
    } catch (err) {
      modalErrorMsg = err instanceof Error ? err.message : 'Gagal menyimpan katalog harga PBF';
    } finally {
      isSaving = false;
    }
  }

  async function handleDelete(row: SupplierItemRecord) {
    const label = `${row.item_name || itemMap.get(row.item_id)?.name || row.item_id} (${row.supplier_name || supplierMap.get(row.supplier_id)?.name || row.supplier_id})`;
    const ok = await confirmDialog({
      title: 'Hapus Item Pemasok',
      message: `Hapus harga kontrak ${label} dari katalog pemasok?`,
      confirmText: 'Hapus',
      variant: 'danger',
    });
    if (!ok) return;
    deletingId = row.id;
    try {
      await deleteSupplierItem(row.id);
      showSuccess('Item pemasok berhasil dihapus.');
      await fetchSupplierItems();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menghapus item pemasok';
    } finally {
      deletingId = null;
    }
  }

  onMount(async () => {
    await loadLookups();
    await fetchSupplierItems();
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center shrink-0">
        <Tag class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Katalog Harga &amp; Item Pemasok (PBF)</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Daftar harga kontrak, kode katalog PBF, diskon bertingkat, lead time, dan pemasok utama (preferred).</p>
      </div>
    </div>
    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchSupplierItems} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Refresh</span>
      </M3Button>
      {#if auth.hasPermission('procurement:supplier:write')}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Tambah Harga PBF</span>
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
  <div class="grid grid-cols-1 sm:grid-cols-4 gap-3 bg-white dark:bg-[#1e1f20] p-4 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <div class="relative">
      <label for="si-search" class="sr-only">Cari item atau kode supplier</label>
      <Search class="w-4 h-4 text-[#747775] absolute left-3 top-2.5" />
      <input
        id="si-search"
        type="text"
        bind:value={search}
        onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchSupplierItems(); } }}
        placeholder="Cari kode/nama item atau SKU PBF..."
        class="w-full h-9 pl-9 pr-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
      />
    </div>
    <div>
      <label for="si-sup" class="sr-only">Filter Pemasok</label>
      <select
        id="si-sup"
        bind:value={filterSupplierId}
        onchange={() => { page = 1; fetchSupplierItems(); }}
        class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
      >
        <option value="">Semua Pemasok / PBF</option>
        {#each suppliers as s (s.id)}
          <option value={s.id}>{s.code} - {s.name}</option>
        {/each}
      </select>
    </div>
    <div>
      <label for="si-pref" class="sr-only">Filter Preferred</label>
      <select
        id="si-pref"
        bind:value={filterPreferred}
        onchange={() => { page = 1; fetchSupplierItems(); }}
        class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
      >
        <option value="">Semua Prioritas</option>
        <option value="true">Hanya Pemasok Utama (Preferred)</option>
      </select>
    </div>
    <div class="flex gap-2">
      <label for="si-active" class="sr-only">Filter Status Aktif</label>
      <select
        id="si-active"
        bind:value={filterActive}
        onchange={() => { page = 1; fetchSupplierItems(); }}
        class="flex-1 h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
      >
        <option value="">Semua Status</option>
        <option value="true">Aktif</option>
        <option value="false">Nonaktif</option>
      </select>
      <M3Button variant="tonal" size="sm" onclick={() => { page = 1; fetchSupplierItems(); }}>Cari</M3Button>
    </div>
  </div>

  <!-- Table -->
  <div class="overflow-x-auto bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
        <tr>
          <th class="px-4 py-3 font-semibold">Item RS</th>
          <th class="px-4 py-3 font-semibold">Pemasok / PBF</th>
          <th class="px-4 py-3 font-semibold">SKU &amp; Nama Supplier</th>
          <th class="px-4 py-3 font-semibold text-right">Harga Beli</th>
          <th class="px-4 py-3 font-semibold text-right">Disc 1 / 2</th>
          <th class="px-4 py-3 font-semibold text-center">Lead Time</th>
          <th class="px-4 py-3 font-semibold text-center">Status</th>
          <th class="px-4 py-3 font-semibold text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat katalog harga pemasok...</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775]">Belum ada data katalog harga PBF.</td></tr>
        {:else}
          {#each rows as r (r.id)}
            {@const sup = supplierMap.get(r.supplier_id)}
            {@const it = itemMap.get(r.item_id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3">
                <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{r.item_name || it?.name || r.item_id}</div>
                <div class="text-[11px] font-mono text-[#747775]">{r.item_code || it?.code || ''}</div>
              </td>
              <td class="px-4 py-3">
                <div class="font-semibold">{r.supplier_name || sup?.name || r.supplier_id}</div>
                <div class="text-[11px] font-mono text-[#747775]">{r.supplier_code || sup?.code || ''}</div>
              </td>
              <td class="px-4 py-3">
                <div class="font-mono">{r.supplier_item_code || '-'}</div>
                <div class="text-[11px] text-[#747775]">{r.supplier_item_name || '-'}</div>
              </td>
              <td class="px-4 py-3 text-right font-mono font-bold">{formatIDR(r.unit_price)}</td>
              <td class="px-4 py-3 text-right font-mono">
                {Number(r.discount_1_percent || 0)}% / {Number(r.discount_2_percent || 0)}%
              </td>
              <td class="px-4 py-3 text-center font-mono">{r.lead_time_days} hr (MOQ {Number(r.min_order_qty || 1)})</td>
              <td class="px-4 py-3 text-center">
                <div class="flex flex-wrap items-center justify-center gap-1">
                  {#if r.is_preferred}
                    <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-bold bg-amber-100 text-amber-800">
                      <Star class="w-3 h-3" /> Utama
                    </span>
                  {/if}
                  <span class="px-2 py-0.5 rounded-full text-[10px] font-semibold {r.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-200 text-slate-600'}">
                    {r.is_active ? 'Aktif' : 'Nonaktif'}
                  </span>
                </div>
              </td>
              <td class="px-4 py-3 text-right">
                {#if auth.hasPermission('procurement:supplier:write')}
                  <div class="inline-flex items-center gap-1.5">
                    <button
                      type="button"
                      onclick={() => openEdit(r)}
                      class="p-1.5 rounded-lg bg-[#e8f0fe] text-[#0b57d0] cursor-pointer hover:bg-[#d2e3fc]"
                      aria-label="Edit item supplier"
                    >
                      <Pencil class="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      disabled={deletingId === r.id}
                      onclick={() => handleDelete(r)}
                      class="p-1.5 rounded-lg bg-rose-50 text-rose-700 cursor-pointer hover:bg-rose-100 disabled:opacity-50"
                      aria-label="Hapus item supplier"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                  </div>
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} entri)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchSupplierItems(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchSupplierItems(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Create / Edit Modal -->
<M3Modal
  isOpen={modalOpen}
  title={editingId ? 'Edit Katalog Harga PBF' : 'Tambah Katalog Harga PBF'}
  size="3xl"
  icon={Tag}
  onsubmit={handleSave}
  onClose={() => (modalOpen = false)}
>
  {#if modalErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{modalErrorMsg}</span>
    </div>
  {/if}

  <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
    <div>
      <label for="f-si-sup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Pemasok / PBF <span class="text-rose-600">*</span></label>
      <select id="f-si-sup" bind:value={formSupplierId} required disabled={!!editingId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <option value="">-- Pilih Pemasok --</option>
        {#each suppliers as s (s.id)}
          <option value={s.id}>{s.code} - {s.name}</option>
        {/each}
      </select>
    </div>

    <div>
      <label for="f-si-item-filter" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Cari Item RS</label>
      <input
        id="f-si-item-filter"
        type="text"
        bind:value={formItemSearch}
        disabled={!!editingId}
        placeholder="Ketik kode/nama item untuk menyaring..."
        class="w-full h-9 px-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      />
    </div>

    <div class="sm:col-span-2">
      <label for="f-si-item" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Item Katalog RS <span class="text-rose-600">*</span></label>
      <select
        id="f-si-item"
        bind:value={formItemId}
        required
        disabled={!!editingId}
        onchange={() => loadUnitsForItem(formItemId)}
        class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      >
        <option value="">-- Pilih Item --</option>
        {#each filteredModalItems as it (it.id)}
          <option value={it.id}>{it.code} - {it.name}</option>
        {/each}
      </select>
    </div>

    <div>
      <label for="f-si-unit" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Satuan Beli PBF</label>
      <select id="f-si-unit" bind:value={formUnitId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <option value="">Default / Base Unit</option>
        {#each formUnits as u (u.id)}
          <option value={u.id}>{u.unit_name} (x{Number(u.conversion_factor)})</option>
        {/each}
      </select>
    </div>

    <div>
      <label for="f-si-price" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Harga Satuan (Rp) <span class="text-rose-600">*</span></label>
      <input id="f-si-price" type="number" step="0.01" min="0" bind:value={formUnitPrice} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
    </div>

    <div>
      <label for="f-si-code" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Kode Item di Supplier (SKU PBF)</label>
      <input id="f-si-code" type="text" bind:value={formSupplierItemCode} placeholder="Mis. PBF-00123" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
    </div>

    <div>
      <label for="f-si-name" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Nama Item di Supplier</label>
      <input id="f-si-name" type="text" bind:value={formSupplierItemName} placeholder="Nama barang versi faktur supplier" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>

    <div>
      <label for="f-si-d1" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Diskon 1 (%)</label>
      <input id="f-si-d1" type="number" step="0.01" min="0" max="100" bind:value={formDisc1} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
    </div>

    <div>
      <label for="f-si-d2" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Diskon 2 (%)</label>
      <input id="f-si-d2" type="number" step="0.01" min="0" max="100" bind:value={formDisc2} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
    </div>

    <div>
      <label for="f-si-lt" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Lead Time (Hari)</label>
      <input id="f-si-lt" type="number" min="0" bind:value={formLeadTime} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
    </div>

    <div>
      <label for="f-si-moq" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Minimum Order Qty (MOQ)</label>
      <input id="f-si-moq" type="number" step="0.01" min="0" bind:value={formMinOrderQty} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono" />
    </div>

    <div>
      <label for="f-si-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Penawaran Terakhir</label>
      <input id="f-si-date" type="date" bind:value={formLastQuotedDate} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>

    <div class="flex flex-col justify-end gap-2 pb-1">
      <label for="f-si-pref" class="inline-flex items-center gap-2 cursor-pointer font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
        <input id="f-si-pref" type="checkbox" bind:checked={formIsPreferred} class="rounded border-[#e1e5ea]" />
        <span>Jadikan Pemasok Utama (Preferred)</span>
      </label>
      <label for="f-si-act" class="inline-flex items-center gap-2 cursor-pointer text-[#444746] dark:text-[#c4c7c5]">
        <input id="f-si-act" type="checkbox" bind:checked={formIsActive} class="rounded border-[#e1e5ea]" />
        <span>Katalog Aktif</span>
      </label>
    </div>

    <div class="sm:col-span-2">
      <label for="f-si-notes" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Catatan Kontrak</label>
      <input id="f-si-notes" type="text" bind:value={formNotes} placeholder="Nomor SP/e-Katalog atau syarat khusus" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (modalOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>{isSaving ? 'Menyimpan...' : 'Simpan Harga PBF'}</M3Button>
  {/snippet}
</M3Modal>
