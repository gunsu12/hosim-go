<script lang="ts">
  import { onMount } from 'svelte';
  import {
    ClipboardList,
    Plus,
    Trash2,
    RefreshCw,
    Eye,
    Pencil,
    Send,
    CheckCircle2,
    XCircle,
    AlertTriangle,
    CheckCircle,
    Sparkles,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listRequisitions,
    getRequisitionById,
    createRequisition,
    updateRequisition,
    getLowStockSuggestions,
    submitRequisition,
    approveRequisition,
    rejectRequisition,
    cancelRequisition,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getDepartments } from '$lib/api/organization';
  import { getItems, getItemById } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import { localTodayISO, formatIDR } from '$lib/components/procurement/utils';
  import type {
    PRRecord,
    PRStatus,
    PRPriority,
    LowStockSuggestionRecord,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { DepartementRecord } from '$lib/types/master/departement';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

  let list = $state<PRRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(1);
  let page = $state(1);
  const limit = 20;

  let search = $state('');
  let filterStatus = $state<PRStatus | ''>('');
  let filterPriority = $state<PRPriority | ''>('');

  let departments = $state<DepartementRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});

  let isLoading = $state(false);
  let isSaving = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let formErrorMsg = $state('');
  let detailErrorMsg = $state('');
  let successMsg = $state('');
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  // Form Modal
  let formModalOpen = $state(false);
  let editingId = $state<string | null>(null);
  let formDeptId = $state('');
  let formStorageId = $state('');
  let formReqDate = $state(localTodayISO());
  let formNeededDate = $state('');
  let formPriority = $state<PRPriority>('NORMAL');
  let formNotes = $state('');
  let formItems = $state<Array<{ item_id: string; unit_id: string; requested_qty: string; estimated_unit_price: string; notes: string }>>([]);

  // Detail Modal
  let detailModalOpen = $state(false);
  let selectedPR = $state<PRRecord | null>(null);
  let actionReason = $state('');
  let actionMode = $state<'reject' | 'cancel' | null>(null);

  // Low-Stock Suggestions Modal
  let suggestModalOpen = $state(false);
  let suggestions = $state<LowStockSuggestionRecord[]>([]);
  let loadingSuggestions = $state(false);

  const deptMap = $derived(new Map(departments.map((d) => [d.id, d.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const purchasableItems = $derived(catalogItems.filter((i) => i.item_type !== 'TARIFF'));

  function getBaseUnitName(itemId: string): string {
    const cat = itemMap.get(itemId);
    const fromSummary = cat?.base_unit?.unit_name || cat?.base_unit_name;
    if (fromSummary) return fromSummary;
    const fromUnits = unitsByItem[itemId]?.find((u) => u.is_base_unit)?.unit_name;
    return fromUnits || 'satuan dasar';
  }

  const estimatedTotal = $derived.by(() => {
    let total = 0;
    for (const row of formItems) {
      total += Number(row.requested_qty || 0) * Number(row.estimated_unit_price || 0);
    }
    return total;
  });

  const statusBadge: Record<PRStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700',
    SUBMITTED: 'bg-amber-100 text-amber-800',
    APPROVED: 'bg-blue-100 text-blue-800',
    REJECTED: 'bg-rose-100 text-rose-800',
    CONVERTED: 'bg-emerald-100 text-emerald-800',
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

  async function ensureItemUnits(itemId: string): Promise<ItemUnitRecord[]> {
    if (!itemId) return [];
    if (unitsByItem[itemId]) return unitsByItem[itemId];
    try {
      const detail = await getItemById(itemId);
      unitsByItem = { ...unitsByItem, [itemId]: detail.units || [] };
      return detail.units || [];
    } catch {
      return [];
    }
  }

  async function loadLookups() {
    try {
      const [deptRes, stList, itRes] = await Promise.all([
        getDepartments({ limit: 200 }),
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500, is_active: true }),
      ]);
      departments = deptRes.data || [];
      storages = stList;
      catalogItems = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data referensi PR';
    }
  }

  async function fetchPRs() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listRequisitions({
        search: search.trim() || undefined,
        status: filterStatus || undefined,
        priority: filterPriority || undefined,
        page,
        limit,
      });
      list = res.data;
      totalItems = res.meta.total_items;
      totalPages = Math.max(1, res.meta.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar PR';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    formErrorMsg = '';
    editingId = null;
    formDeptId = departments[0]?.id || '';
    formStorageId = storages[0]?.id || '';
    formReqDate = localTodayISO();
    formNeededDate = '';
    formPriority = 'NORMAL';
    formNotes = '';
    formItems = [{ item_id: '', unit_id: '', requested_qty: '1', estimated_unit_price: '0', notes: '' }];
    formModalOpen = true;
  }

  async function openEdit(pr: PRRecord) {
    formErrorMsg = '';
    errorMsg = '';
    try {
      const full = await getRequisitionById(pr.id);
      editingId = full.id;
      formDeptId = full.department_id;
      formStorageId = full.target_storage_id || '';
      formReqDate = full.request_date;
      formNeededDate = full.needed_by_date || '';
      formPriority = full.priority;
      formNotes = full.notes || '';
      formItems = (full.items || []).map((it) => ({
        item_id: it.item_id,
        unit_id: it.unit_id,
        requested_qty: String(Number(it.requested_qty)),
        estimated_unit_price: String(Number(it.estimated_unit_price)),
        notes: it.notes || '',
      }));
      for (const row of formItems) {
        await ensureItemUnits(row.item_id);
      }
      formModalOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat draf PR untuk diubah';
    }
  }

  async function onLineItemChange(idx: number) {
    const row = formItems[idx];
    const units = await ensureItemUnits(row.item_id);
    const defaultUnit = units.find((u) => u.is_purchase_unit) || units.find((u) => u.is_base_unit) || units[0];
    row.unit_id = defaultUnit?.id || '';
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    isSaving = true;
    formErrorMsg = '';
    try {
      const payload = {
        department_id: formDeptId,
        target_storage_id: formStorageId || undefined,
        request_date: formReqDate,
        needed_by_date: formNeededDate || undefined,
        priority: formPriority,
        notes: formNotes.trim() || undefined,
        items: formItems.map((it) => ({
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          requested_qty: it.requested_qty,
          estimated_unit_price: it.estimated_unit_price || '0',
          notes: it.notes.trim() || undefined,
        })),
      };
      if (editingId) {
        await updateRequisition(editingId, payload);
        showSuccess('Draf PR berhasil diperbarui.');
      } else {
        await createRequisition(payload);
        showSuccess('Draf PR baru berhasil dibuat.');
      }
      formModalOpen = false;
      await fetchPRs();
    } catch (err) {
      formErrorMsg = err instanceof Error ? err.message : 'Gagal menyimpan PR';
    } finally {
      isSaving = false;
    }
  }

  async function openDetail(pr: PRRecord) {
    actionMode = null;
    actionReason = '';
    detailErrorMsg = '';
    try {
      const full = await getRequisitionById(pr.id);
      selectedPR = full;
      for (const it of full.items || []) {
        const cat = itemMap.get(it.item_id);
        if (!cat?.base_unit?.unit_name && !cat?.base_unit_name) {
          await ensureItemUnits(it.item_id);
        }
      }
      detailModalOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail PR';
    }
  }

  async function runWorkflowAction(action: 'submit' | 'approve' | 'reject' | 'cancel') {
    if (!selectedPR || isProcessing) return;
    detailErrorMsg = '';
    if (action === 'reject' && !actionReason.trim()) {
      detailErrorMsg = 'Alasan penolakan wajib diisi.';
      return;
    }
    if (action === 'approve') {
      const ok = await confirmDialog({ title: 'Setujui PR', message: `Setujui usulan ${selectedPR.pr_number}?`, confirmText: 'Setujui' });
      if (!ok) return;
    }
    isProcessing = true;
    try {
      if (action === 'submit') {
        selectedPR = await submitRequisition(selectedPR.id);
        showSuccess('PR berhasil diajukan untuk persetujuan.');
      } else if (action === 'approve') {
        selectedPR = await approveRequisition(selectedPR.id);
        showSuccess('PR berhasil disetujui.');
      } else if (action === 'reject') {
        selectedPR = await rejectRequisition(selectedPR.id, actionReason.trim());
        actionMode = null;
        showSuccess('PR berhasil ditolak.');
      } else if (action === 'cancel') {
        selectedPR = await cancelRequisition(selectedPR.id, actionReason.trim());
        actionMode = null;
        showSuccess('PR berhasil dibatalkan.');
      }
      await fetchPRs();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal memproses aksi PR';
    } finally {
      isProcessing = false;
    }
  }

  async function openSuggestions() {
    suggestModalOpen = true;
    loadingSuggestions = true;
    try {
      const res = await getLowStockSuggestions({ limit: 50 });
      suggestions = res.data;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat saran stok menipis';
    } finally {
      loadingSuggestions = false;
    }
  }

  async function importSuggestionsToDraft() {
    if (suggestions.length === 0) return;
    formErrorMsg = '';
    editingId = null;
    formDeptId = departments[0]?.id || '';
    formStorageId = suggestions[0].storage_id || storages[0]?.id || '';
    formReqDate = localTodayISO();
    formNeededDate = '';
    formPriority = 'URGENT';
    formNotes = 'Usulan otomatis dari stok menipis di bawah min_stock';
    formItems = [];
    for (const s of suggestions) {
      const units = await ensureItemUnits(s.item_id);
      const baseUnit = units.find((u) => u.is_base_unit) || units[0];
      formItems.push({
        item_id: s.item_id,
        unit_id: baseUnit?.id || '',
        requested_qty: String(Math.max(1, Number(s.suggested_qty || 1))),
        estimated_unit_price: '0',
        notes: `Stok tersedia ${Number(s.available_quantity)} < Min ${Number(s.min_stock)}`,
      });
    }
    suggestModalOpen = false;
    formModalOpen = true;
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchPRs();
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
        <ClipboardList class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Usulan Pengadaan (Purchase Requisition)</h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Permintaan barang dari unit/depo, saran otomatis dari stok menipis, hingga persetujuan konversi ke PO.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <M3Button variant="tonal" size="sm" onclick={openSuggestions}>
        <Sparkles class="w-4 h-4" />
        <span>Saran Stok Menipis</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" onclick={fetchPRs} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission('procurement:requisition:create')}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Buat Draf PR</span>
        </M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}
    <div class="p-3 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-3 gap-3">
    <input
      type="text"
      bind:value={search}
      onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchPRs(); } }}
      placeholder="Cari nomor PR (Enter)..."
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    />
    <select bind:value={filterStatus} onchange={() => { page = 1; fetchPRs(); }} class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs">
      <option value="">Semua Status</option>
      <option value="DRAFT">DRAFT</option>
      <option value="SUBMITTED">SUBMITTED</option>
      <option value="APPROVED">APPROVED</option>
      <option value="CONVERTED">CONVERTED</option>
      <option value="REJECTED">REJECTED</option>
      <option value="CANCELLED">CANCELLED</option>
    </select>
    <select bind:value={filterPriority} onchange={() => { page = 1; fetchPRs(); }} class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs">
      <option value="">Semua Prioritas</option>
      <option value="NORMAL">NORMAL</option>
      <option value="URGENT">URGENT</option>
      <option value="CITO">CITO</option>
    </select>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div tabindex="0" role="region" aria-label="Daftar Purchase Requisition" class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
        <tr>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">No. PR</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Departemen Pengusul</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Tgl Usulan</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Prioritas</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Status</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="6" class="px-4 py-8 text-center text-[#747775]">Memuat daftar PR...</td></tr>
        {:else if list.length === 0}
          <tr><td colspan="6" class="px-4 py-10 text-center text-[#747775]">Belum ada Purchase Requisition. ({totalItems} total)</td></tr>
        {:else}
          {#each list as pr (pr.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">{pr.pr_number}</td>
              <td class="px-4 py-3">{deptMap.get(pr.department_id) || pr.department_id}</td>
              <td class="px-4 py-3 font-mono whitespace-nowrap">{pr.request_date}</td>
              <td class="px-4 py-3 font-semibold whitespace-nowrap">{pr.priority}</td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[pr.status]}">{pr.status}</span>
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  <button type="button" onclick={() => openDetail(pr)} class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1">
                    <Eye class="w-3.5 h-3.5" />
                    <span>Detail</span>
                  </button>
                  {#if pr.status === 'DRAFT' && auth.hasPermission('procurement:requisition:update')}
                    <button type="button" onclick={() => openEdit(pr)} class="px-2 py-1 rounded-lg border border-[#e1e5ea] hover:bg-[#f0f4f9] cursor-pointer inline-flex items-center gap-1">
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} PR)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchPRs(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchPRs(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Form PR -->
<M3Modal isOpen={formModalOpen} title={editingId ? 'Ubah Draf PR' : 'Buat Draf PR Baru'} size="4xl" icon={ClipboardList} onsubmit={handleSave} onClose={() => (formModalOpen = false)}>
  {#if formErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{formErrorMsg}</span>
    </div>
  {/if}
  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
      <div>
        <label for="pr-dept" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Departemen <span class="text-rose-600">*</span></label>
        <select id="pr-dept" bind:value={formDeptId} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          <option value="">-- Pilih Departemen --</option>
          {#each departments as d (d.id)}
            <option value={d.id}>{d.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="pr-storage" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Target Gudang</label>
        <select id="pr-storage" bind:value={formStorageId} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          <option value="">-- Opsional --</option>
          {#each storages as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label for="pr-prio" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Prioritas</label>
        <select id="pr-prio" bind:value={formPriority} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]">
          <option value="NORMAL">NORMAL</option>
          <option value="URGENT">URGENT</option>
          <option value="CITO">CITO</option>
        </select>
      </div>
      <div>
        <label for="pr-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Usulan <span class="text-rose-600">*</span></label>
        <input id="pr-date" type="date" bind:value={formReqDate} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div>
        <label for="pr-needed-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tanggal Dibutuhkan (Opsional)</label>
        <input id="pr-needed-date" type="date" bind:value={formNeededDate} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
    </div>

    <div>
      <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div>
          <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">Daftar Item Usulan ({formItems.length} baris)</span>
          <p class="text-[11px] text-[#747775] mt-0.5">Pilih item, satuan pembelian, jumlah yang diminta, dan estimasi harga satuan.</p>
        </div>
        <M3Button variant="tonal" size="sm" onclick={() => (formItems = [...formItems, { item_id: '', unit_id: '', requested_qty: '1', estimated_unit_price: '0', notes: '' }])}>
          <Plus class="w-3.5 h-3.5" />
          <span>Tambah Baris</span>
        </M3Button>
      </div>

      <div class="space-y-3">
        {#each formItems as row, idx (idx)}
          {@const units = unitsByItem[row.item_id] || []}
          {@const selectedItem = row.item_id ? itemMap.get(row.item_id) : undefined}
          {@const baseUnit = getBaseUnitName(row.item_id)}
          {@const selectedUnit = units.find((u) => u.id === row.unit_id)}
          {@const conv = Number(selectedUnit?.conversion_factor || 1)}
          {@const qtyNum = Number(row.requested_qty || 0)}
          {@const lineSubtotal = qtyNum * Number(row.estimated_unit_price || 0)}

          <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3.5 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
              <div class="flex items-center gap-2">
                <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
                  Item #{idx + 1}
                </span>
                {#if selectedItem?.item_type}
                  <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]">
                    {selectedItem.item_type}
                  </span>
                {/if}
              </div>

              <div class="flex items-center gap-3">
                <span class="text-[11px] text-[#747775]">
                  Subtotal: <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(lineSubtotal)}</strong>
                </span>
                {#if formItems.length > 1}
                  <button
                    type="button"
                    aria-label="Hapus item #{idx + 1}"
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
                <label for="pr-item-{idx}-item" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Item Katalog <span class="text-rose-600">*</span>
                </label>
                <select
                  id="pr-item-{idx}-item"
                  bind:value={row.item_id}
                  onchange={() => onLineItemChange(idx)}
                  required
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                >
                  <option value="">-- Pilih Item --</option>
                  {#each purchasableItems as it (it.id)}
                    <option value={it.id}>{it.code} — {it.name}</option>
                  {/each}
                </select>
              </div>
              <div class="sm:col-span-5">
                <label for="pr-item-{idx}-unit" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Satuan Pembelian
                </label>
                <select
                  id="pr-item-{idx}-unit"
                  bind:value={row.unit_id}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                >
                  {#if units.length === 0}
                    <option value="">Default</option>
                  {:else}
                    {#each units as u (u.id)}
                      <option value={u.id}>
                        {Number(u.conversion_factor) > 1
                          ? `${u.unit_name} (1 ${u.unit_name} = ${Number(u.conversion_factor).toLocaleString('id-ID')} ${baseUnit})`
                          : u.unit_name}
                      </option>
                    {/each}
                  {/if}
                </select>
              </div>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
              <div class="sm:col-span-3">
                <label for="pr-item-{idx}-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Jumlah Diminta (Qty) <span class="text-rose-600">*</span>
                </label>
                <input
                  id="pr-item-{idx}-qty"
                  type="number"
                  step="0.0001"
                  min="0.0001"
                  bind:value={row.requested_qty}
                  required
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                />
                {#if conv > 1 && qtyNum > 0}
                  <p class="text-[11px] text-[#747775] mt-1">
                    Setara {(qtyNum * conv).toLocaleString('id-ID')} {baseUnit}
                  </p>
                {/if}
              </div>
              <div class="sm:col-span-4">
                <label for="pr-item-{idx}-price" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Estimasi Harga Satuan (Rp)
                </label>
                <input
                  id="pr-item-{idx}-price"
                  type="number"
                  step="0.01"
                  min="0"
                  bind:value={row.estimated_unit_price}
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                />
              </div>
              <div class="sm:col-span-5">
                <label for="pr-item-{idx}-notes" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                  Catatan Baris (Opsional)
                </label>
                <input
                  id="pr-item-{idx}-notes"
                  type="text"
                  bind:value={row.notes}
                  placeholder="Misal: merek preferensi / kebutuhan ruangan"
                  class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                />
              </div>
            </div>
          </div>
        {/each}
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3 mt-3 pt-3 border-t border-[#e1e5ea] dark:border-[#353738]">
        <M3Button variant="outlined" size="sm" onclick={() => (formItems = [...formItems, { item_id: '', unit_id: '', requested_qty: '1', estimated_unit_price: '0', notes: '' }])}>
          <Plus class="w-3.5 h-3.5" />
          <span>Tambah Baris Item</span>
        </M3Button>
        <div class="text-right">
          <div class="text-[11px] text-[#747775]">Total Estimasi Usulan PR</div>
          <div class="text-sm font-bold font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{formatIDR(estimatedTotal)}</div>
        </div>
      </div>
    </div>

    <div>
      <label for="pr-notes" class="block font-semibold mb-1">Catatan</label>
      <textarea id="pr-notes" rows="2" bind:value={formNotes} class="w-full p-2.5 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"></textarea>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (formModalOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>{isSaving ? 'Menyimpan...' : 'Simpan Draf PR'}</M3Button>
  {/snippet}
</M3Modal>

<!-- Modal Detail & Workflow PR -->
<M3Modal
  isOpen={detailModalOpen}
  title={selectedPR ? `Detail PR ${selectedPR.pr_number}` : 'Detail PR'}
  subtitle={selectedPR ? `Status: ${selectedPR.status} • Prioritas: ${selectedPR.priority}` : ''}
  size="3xl"
  icon={ClipboardList}
  onClose={() => (detailModalOpen = false)}
>
  {#if detailErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{detailErrorMsg}</span>
    </div>
  {/if}
  {#if selectedPR}
    <div class="flex flex-col gap-4 text-xs">
      <div class="grid grid-cols-2 sm:grid-cols-3 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div><span class="text-[#747775]">Departemen:</span> <div class="font-semibold">{deptMap.get(selectedPR.department_id) || selectedPR.department_id}</div></div>
        <div><span class="text-[#747775]">Tanggal:</span> <div class="font-mono font-semibold">{selectedPR.request_date}</div></div>
        <div><span class="text-[#747775]">Target Gudang:</span> <div class="font-semibold">{selectedPR.target_storage_id ? (storageMap.get(selectedPR.target_storage_id) || selectedPR.target_storage_id) : '-'}</div></div>
      </div>

      <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3 py-2 font-semibold">Item</th>
              <th class="px-3 py-2 font-semibold">Satuan Order</th>
              <th class="px-3 py-2 font-semibold text-right">Diminta</th>
              <th class="px-3 py-2 font-semibold text-right">Sudah Jadi PO</th>
              <th class="px-3 py-2 font-semibold text-right">Sisa</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each selectedPR.items || [] as it (it.id)}
              {@const conv = Number(it.conversion_factor || 1)}
              {@const reqQty = Number(it.requested_qty || 0)}
              {@const ordQty = Number(it.ordered_qty || 0)}
              {@const remQty = Number(it.remaining_qty || 0)}
              {@const baseUnit = getBaseUnitName(it.item_id)}
              <tr>
                <td class="px-3 py-2 font-medium">{itemMap.get(it.item_id)?.name || it.item_id}</td>
                <td class="px-3 py-2">
                  <div class="font-medium">{it.unit_name}</div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">1 {it.unit_name} = {conv.toLocaleString('id-ID')} {baseUnit}</div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono">
                  <div>{reqQty.toLocaleString('id-ID')} <span class="font-sans text-[#747775]">{it.unit_name}</span></div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">= {(reqQty * conv).toLocaleString('id-ID')} {baseUnit}</div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono">
                  <div>{ordQty.toLocaleString('id-ID')} <span class="font-sans text-[#747775]">{it.unit_name}</span></div>
                  {#if conv > 1 && ordQty > 0}
                    <div class="text-[11px] text-[#747775]">= {(ordQty * conv).toLocaleString('id-ID')} {baseUnit}</div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono">
                  <div class="font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{remQty.toLocaleString('id-ID')} <span class="font-sans font-semibold">{it.unit_name}</span></div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">= {(remQty * conv).toLocaleString('id-ID')} {baseUnit}</div>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      {#if actionMode}
        <div class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 flex flex-col gap-2">
          <label for="pr-reason" class="font-semibold">
            {actionMode === 'reject' ? 'Alasan Penolakan PR (Wajib)' : 'Alasan Pembatalan PR'}
          </label>
          <input id="pr-reason" type="text" bind:value={actionReason} class="h-9 px-3 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea]" />
          <div class="flex justify-end gap-2">
            <M3Button variant="text" size="sm" disabled={isProcessing} onclick={() => (actionMode = null)}>Batal</M3Button>
            <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflowAction(actionMode!)}>{isProcessing ? 'Memproses...' : 'Konfirmasi'}</M3Button>
          </div>
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedPR}
      {#if selectedPR.status === 'DRAFT' && auth.hasPermission('procurement:requisition:submit')}
        <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflowAction('submit')}><Send class="w-4 h-4" /><span>Ajukan (Submit)</span></M3Button>
      {/if}
      {#if selectedPR.status === 'SUBMITTED' && auth.hasPermission('procurement:requisition:approve')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => (actionMode = 'reject')}><XCircle class="w-4 h-4 text-rose-600" /><span>Tolak</span></M3Button>
        <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflowAction('approve')}><CheckCircle2 class="w-4 h-4" /><span>Setujui</span></M3Button>
      {/if}
      {#if (selectedPR.status === 'DRAFT' || selectedPR.status === 'APPROVED') && auth.hasPermission('procurement:requisition:cancel')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => (actionMode = 'cancel')}>Batalkan PR</M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>

<!-- Modal Saran Stok Menipis -->
<M3Modal isOpen={suggestModalOpen} title="Saran Pengadaan dari Stok Menipis" size="3xl" icon={Sparkles} onClose={() => (suggestModalOpen = false)}>
  {#if loadingSuggestions}
    <p class="text-xs text-[#747775] py-6 text-center">Membaca saldo stok menipis dari inventory...</p>
  {:else if suggestions.length === 0}
    <p class="text-xs text-[#747775] py-6 text-center">Semua item berada di atas batas min_stock.</p>
  {:else}
    <div class="overflow-auto max-h-80 rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea]">
          <tr>
            <th class="px-3 py-2">Gudang</th>
            <th class="px-3 py-2">Item</th>
            <th class="px-3 py-2 text-right">Tersedia</th>
            <th class="px-3 py-2 text-right">Min Stock</th>
            <th class="px-3 py-2 text-right">Saran Order</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60">
          {#each suggestions as s (s.storage_id + s.item_id)}
            <tr>
              <td class="px-3 py-2">{storageMap.get(s.storage_id) || s.storage_id}</td>
              <td class="px-3 py-2">{itemMap.get(s.item_id)?.name || s.item_id}</td>
              <td class="px-3 py-2 text-right font-mono">{Number(s.available_quantity)}</td>
              <td class="px-3 py-2 text-right font-mono">{Number(s.min_stock)}</td>
              <td class="px-3 py-2 text-right font-mono font-bold text-[#0b57d0]">{Number(s.suggested_qty)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (suggestModalOpen = false)}>Tutup</M3Button>
    {#if suggestions.length > 0 && auth.hasPermission('procurement:requisition:create')}
      <M3Button onclick={importSuggestionsToDraft}>Buat Draf PR dari Saran Ini</M3Button>
    {/if}
  {/snippet}
</M3Modal>
