<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Undo2,
    Plus,
    Trash2,
    RefreshCw,
    Eye,
    Pencil,
    CheckCircle2,
    XCircle,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
    Search,
    X,
    PackagePlus,
    Save,
    Printer,
    Banknote,
  } from '@lucide/svelte';
  import {
    listPurchaseReturns,
    getPurchaseReturnById,
    createPurchaseReturn,
    updatePurchaseReturn,
    updateReturnCreditNote,
    postPurchaseReturn,
    cancelPurchaseReturn,
    getGoodsReceiptById,
    listSuppliers,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems, getItemById } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import GRNLookupModal from '$lib/components/procurement/GRNLookupModal.svelte';
  import SupplierLookupModal from '$lib/components/procurement/SupplierLookupModal.svelte';
  import ReplacementGRNModal from '$lib/components/procurement/ReplacementGRNModal.svelte';
  import ReturnPrintModal from '$lib/components/procurement/ReturnPrintModal.svelte';
  import ReturnRefundModal from '$lib/components/procurement/ReturnRefundModal.svelte';
  import {
    localTodayISO,
    createIdempotencyKey,
    DEFAULT_GRIR_COA,
    DEFAULT_RETURN_CREDIT_COA,
    DEFAULT_RETURN_REPLACEMENT_COA,
    DEFAULT_RETURN_REFUND_COA,
    formatIDR as fmtIDR,
  } from '$lib/components/procurement/utils';
  import type {
    ReturnRecord,
    ReturnResolutionType,
    ReturnSettlementStatus,
    ReceiptDocStatus,
    GRNRecord,
    SupplierRecord,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

  const resolutionMeta: Record<
    ReturnResolutionType,
    { label: string; badge: string; defaultCOA: string; coaType: 'LIABILITY' | 'ASSET'; hint: string }
  > = {
    CREDIT_NOTE: {
      label: 'Nota Kredit (AP)',
      badge: 'bg-indigo-100 text-indigo-800 dark:bg-indigo-950/60 dark:text-indigo-300',
      defaultCOA: DEFAULT_RETURN_CREDIT_COA,
      coaType: 'LIABILITY',
      hint: 'Saldo Nota Kredit ditampung di akun kontrol 2118 dan dapat dipotongkan langsung saat pembuatan Faktur Pembelian (AP).',
    },
    REPLACEMENT: {
      label: 'Barang Pengganti',
      badge: 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300',
      defaultCOA: DEFAULT_RETURN_REPLACEMENT_COA,
      coaType: 'ASSET',
      hint: 'Tukar guling batch baru tanpa mengubah hutang AP. Nilai stok ditampung di 1139 sampai barang pengganti diterima.',
    },
    GRIR_REDUCTION: {
      label: 'Kurangi GRN Pra-Faktur',
      badge: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
      defaultCOA: DEFAULT_GRIR_COA,
      coaType: 'LIABILITY',
      hint: 'Langsung mendebit GR-IR (2119) dan mengurangi sisa qty GRN yang belum difakturkan (jika PBF mengganti faktur fisik).',
    },
    CASH_REFUND: {
      label: 'Refund Dana',
      badge: 'bg-teal-100 text-teal-800 dark:bg-teal-950/60 dark:text-teal-300',
      defaultCOA: DEFAULT_RETURN_REFUND_COA,
      coaType: 'ASSET',
      hint: 'Menimbulkan Piutang Refund Pemasok (1129) untuk pembelian tunai atau faktur yang sudah lunas.',
    },
  };

  const resolutionOptions = (Object.keys(resolutionMeta) as ReturnResolutionType[]).map((k) => ({
    value: k,
    label: resolutionMeta[k].label,
    description: resolutionMeta[k].hint,
  }));

  const settlementBadge: Record<ReturnSettlementStatus, string> = {
    PENDING: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    OPEN: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    PARTIALLY_APPLIED: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    APPLIED: 'bg-blue-100 text-blue-800 dark:bg-blue-950/60 dark:text-blue-300',
    AWAITING_REPLACEMENT: 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300',
    PARTIALLY_REPLACED: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    REPLACED: 'bg-blue-100 text-blue-800 dark:bg-blue-950/60 dark:text-blue-300',
    AWAITING_REFUND: 'bg-teal-100 text-teal-800 dark:bg-teal-950/60 dark:text-teal-300',
    REFUNDED: 'bg-blue-100 text-blue-800 dark:bg-blue-950/60 dark:text-blue-300',
    SETTLED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    CANCELLED: 'bg-slate-200 text-slate-600 dark:bg-slate-800 dark:text-slate-400',
  };

  const settlementLabel: Record<ReturnSettlementStatus, string> = {
    PENDING: 'Menunggu Post',
    OPEN: 'Saldo CN Terbuka',
    PARTIALLY_APPLIED: 'CN Dipakai Sebagian',
    APPLIED: 'CN Lunas Terpakai',
    AWAITING_REPLACEMENT: 'Menunggu Pengganti',
    PARTIALLY_REPLACED: 'Diganti Sebagian',
    REPLACED: 'Selesai Diganti',
    AWAITING_REFUND: 'Menunggu Refund',
    REFUNDED: 'Refund Diterima',
    SETTLED: 'Selesai (GR-IR)',
    CANCELLED: 'Dibatalkan',
  };

  const statusBadge: Record<ReceiptDocStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    POSTED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    CANCELLED: 'bg-slate-200 text-slate-600 dark:bg-slate-800 dark:text-slate-400',
  };

  let returns = $state<ReturnRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});

  let search = $state('');
  let filterStatus = $state('');
  let filterResolution = $state('');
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

  // Create / Edit Modal state
  let createOpen = $state(false);
  let editingReturn = $state<ReturnRecord | null>(null);
  let formSupplierId = $state('');
  let selectedSupplier = $state<SupplierRecord | null>(null);
  let formStorageId = $state('');
  let formReturnDate = $state(localTodayISO());
  let formReason = $state('');
  let formResolutionType = $state<ReturnResolutionType>('CREDIT_NOTE');
  let formVendorCN = $state('');
  let formTaxReturnNo = $state('');
  let formCreditCOA = $state(DEFAULT_RETURN_CREDIT_COA);
  let selectedGRN = $state<GRNRecord | null>(null);
  let supplierLookupOpen = $state(false);
  let grnLookupOpen = $state(false);
  let formItems = $state<
    Array<{
      grn_item_id: string;
      item_id: string;
      unit_id: string;
      return_qty: string;
      tax_percent: string;
      batch_number: string;
      expired_date: string;
    }>
  >([]);

  // Detail & sub-actions
  let detailOpen = $state(false);
  let selectedReturn = $state<ReturnRecord | null>(null);
  let editCNNo = $state('');
  let editTaxRetNo = $state('');
  let replacementOpen = $state(false);
  let printOpen = $state(false);
  let refundOpen = $state(false);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s.name])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const stockItems = $derived(catalogItems.filter((i) => i.item_type === 'MEDICATION' || i.item_type === 'GENERAL'));
  const storageOptions = $derived(storages.map((s) => ({ value: s.id, label: s.name })));
  const itemOptions = $derived(stockItems.map((i) => ({ value: i.id, label: `${i.code} — ${i.name}` })));
  const activeResMeta = $derived(resolutionMeta[formResolutionType]);
  const canEditReturn = $derived(
    auth.hasPermission('procurement:return:update') || auth.hasPermission('procurement:return:create'),
  );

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

  async function onLineItemChange(idx: number, nextItemId: string) {
    const row = formItems[idx];
    row.item_id = nextItemId;
    const units = await ensureUnits(nextItemId);
    const defaultUnit = units.find((u) => u.is_purchase_unit) || units.find((u) => u.is_base_unit) || units[0];
    row.unit_id = defaultUnit?.id || '';
  }

  function onResolutionChange(next: string) {
    const r = next as ReturnResolutionType;
    formResolutionType = r;
    if (r === 'GRIR_REDUCTION' && selectedGRN?.gr_ir_coa_code) {
      formCreditCOA = selectedGRN.gr_ir_coa_code;
    } else {
      formCreditCOA = resolutionMeta[r].defaultCOA;
    }
    if (r === 'REPLACEMENT') {
      for (const it of formItems) it.tax_percent = '0';
    }
  }

  function handleSelectSupplier(sup: SupplierRecord) {
    supplierLookupOpen = false;
    if (formSupplierId !== sup.id) {
      selectedGRN = null;
    }
    formSupplierId = sup.id;
    selectedSupplier = sup;
  }

  async function handleSelectGRN(grn: GRNRecord) {
    grnLookupOpen = false;
    createErrorMsg = '';
    try {
      const fullGRN = await getGoodsReceiptById(grn.id);
      selectedGRN = fullGRN;
      if (fullGRN.supplier_id) {
        formSupplierId = fullGRN.supplier_id;
        selectedSupplier = suppliers.find((s) => s.id === fullGRN.supplier_id) || selectedSupplier;
      }
      if (fullGRN.storage_id) formStorageId = fullGRN.storage_id;
      if (formResolutionType === 'GRIR_REDUCTION' && fullGRN.gr_ir_coa_code) {
        formCreditCOA = fullGRN.gr_ir_coa_code;
      }
      const stockRows = (fullGRN.items || []).filter(
        (it) => it.item_type === 'MEDICATION' || it.item_type === 'GENERAL',
      );
      if (stockRows.length > 0) {
        formItems = stockRows.map((it) => {
          const net = Number(it.line_total || 0) - Number(it.tax_amount || 0);
          const inferredTax =
            formResolutionType !== 'REPLACEMENT' && !fullGRN.is_tax_capitalized && net > 0 && Number(it.tax_amount || 0) > 0
              ? String(Math.round((Number(it.tax_amount) / net) * 10000) / 100)
              : '0';
          const remPhys = Math.max(0, Number(it.received_qty) - Number(it.returned_qty || 0));
          return {
            grn_item_id: it.id,
            item_id: it.item_id,
            unit_id: it.unit_id,
            return_qty: remPhys > 0 ? String(remPhys) : '1',
            tax_percent: inferredTax,
            batch_number: it.batch_number || '',
            expired_date: it.expired_date || '',
          };
        });
        void Promise.all(formItems.map((it) => ensureUnits(it.item_id)));
      }
    } catch (err) {
      createErrorMsg = err instanceof Error ? err.message : 'Gagal memuat rincian GRN';
    }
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
        status: (filterStatus || undefined) as ReceiptDocStatus | undefined,
        resolution_type: (filterResolution || undefined) as ReturnResolutionType | undefined,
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
    editingReturn = null;
    createErrorMsg = '';
    formSupplierId = suppliers[0]?.id || '';
    selectedSupplier = suppliers[0] || null;
    formStorageId = storages[0]?.id || '';
    formReturnDate = localTodayISO();
    formReason = '';
    formResolutionType = 'CREDIT_NOTE';
    formVendorCN = '';
    formTaxReturnNo = '';
    formCreditCOA = DEFAULT_RETURN_CREDIT_COA;
    selectedGRN = null;
    formItems = [
      { grn_item_id: '', item_id: '', unit_id: '', return_qty: '1', tax_percent: '0', batch_number: '', expired_date: '' },
    ];
    createOpen = true;
  }

  async function hydrateEditReturn(full: ReturnRecord) {
    editingReturn = full;
    createErrorMsg = '';
    formSupplierId = full.supplier_id;
    selectedSupplier = suppliers.find((s) => s.id === full.supplier_id) || null;
    formStorageId = full.storage_id;
    formReturnDate = full.return_date;
    formReason = full.reason || '';
    formResolutionType = (full.resolution_type || 'CREDIT_NOTE') as ReturnResolutionType;
    formVendorCN = full.vendor_credit_note_number || '';
    formTaxReturnNo = full.tax_return_note_number || '';
    formCreditCOA = full.credit_coa_code || resolutionMeta[formResolutionType].defaultCOA;
    selectedGRN = null;
    if (full.goods_receipt_id) {
      try {
        selectedGRN = await getGoodsReceiptById(full.goods_receipt_id);
      } catch {
        selectedGRN = null;
      }
    }
    formItems = (full.items || []).map((it) => ({
      grn_item_id: it.grn_item_id || '',
      item_id: it.item_id,
      unit_id: it.unit_id || '',
      return_qty: String(Number(it.return_qty)),
      tax_percent: String(Number(it.tax_percent || 0)),
      batch_number: it.batch_number || '',
      expired_date: it.expired_date || '',
    }));
    if (formItems.length === 0) {
      formItems = [
        { grn_item_id: '', item_id: '', unit_id: '', return_qty: '1', tax_percent: '0', batch_number: '', expired_date: '' },
      ];
    }
    void Promise.all(formItems.map((it) => ensureUnits(it.item_id)));
    createOpen = true;
  }

  async function openEditFromRow(r: ReturnRecord) {
    errorMsg = '';
    try {
      const full = await getPurchaseReturnById(r.id);
      await hydrateEditReturn(full);
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail retur untuk diedit';
    }
  }

  async function openEditFromDetail() {
    if (!selectedReturn) return;
    detailOpen = false;
    await hydrateEditReturn(selectedReturn);
  }

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    if (!formSupplierId) {
      createErrorMsg = 'Pemasok wajib dipilih.';
      return;
    }
    isSaving = true;
    createErrorMsg = '';
    try {
      const payload = {
        supplier_id: formSupplierId,
        goods_receipt_id: selectedGRN?.id || undefined,
        storage_id: formStorageId,
        return_date: formReturnDate,
        reason: formReason.trim(),
        resolution_type: formResolutionType,
        vendor_credit_note_number: formVendorCN.trim() || undefined,
        tax_return_note_number: formTaxReturnNo.trim() || undefined,
        credit_coa_code: formCreditCOA.trim() || activeResMeta.defaultCOA,
        items: formItems.map((it) => ({
          grn_item_id: it.grn_item_id || undefined,
          item_id: it.item_id,
          unit_id: it.unit_id || undefined,
          return_qty: it.return_qty,
          tax_percent: formResolutionType === 'REPLACEMENT' ? '0' : it.tax_percent || '0',
          batch_number: it.batch_number.trim(),
          expired_date: it.expired_date,
        })),
      };
      if (editingReturn) {
        const updated = await updatePurchaseReturn(editingReturn.id, payload);
        showSuccess(`Draf retur ${updated.return_number} berhasil diperbarui.`);
      } else {
        await createPurchaseReturn(payload);
        showSuccess('Draf retur pembelian berhasil dibuat.');
      }
      createOpen = false;
      editingReturn = null;
      await fetchReturns();
    } catch (err) {
      createErrorMsg = err instanceof Error ? err.message : (editingReturn ? 'Gagal memperbarui draf retur' : 'Gagal membuat draf retur');
    } finally {
      isSaving = false;
    }
  }

  async function openDetail(r: ReturnRecord) {
    detailErrorMsg = '';
    errorMsg = '';
    try {
      const full = await getPurchaseReturnById(r.id);
      selectedReturn = full;
      editCNNo = full.vendor_credit_note_number || '';
      editTaxRetNo = full.tax_return_note_number || '';
      detailOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail retur pembelian';
    }
  }

  async function handleSaveCNMeta() {
    if (!selectedReturn || isProcessing) return;
    detailErrorMsg = '';
    isProcessing = true;
    try {
      selectedReturn = await updateReturnCreditNote(selectedReturn.id, {
        vendor_credit_note_number: editCNNo.trim() || undefined,
        tax_return_note_number: editTaxRetNo.trim() || undefined,
      });
      showSuccess('Nomor Nota Kredit / Nota Retur Pajak berhasil diperbarui.');
      await fetchReturns();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal memperbarui nomor Nota Kredit';
    } finally {
      isProcessing = false;
    }
  }

  async function handlePostReturn() {
    if (!selectedReturn || isProcessing) return;
    const retId = selectedReturn.id;
    const meta = resolutionMeta[selectedReturn.resolution_type || 'CREDIT_NOTE'];
    const ok = await confirmDialog({
      title: 'Post Retur Pembelian',
      message: `Post retur ${selectedReturn.return_number} (${meta.label})? Stok batch akan dipotong dan jurnal pembalik ke akun ${selectedReturn.credit_coa_code} akan diposting.`,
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

  async function handleReplacementSuccess(msg: string) {
    showSuccess(msg);
    if (selectedReturn) {
      try {
        selectedReturn = await getPurchaseReturnById(selectedReturn.id);
      } catch {
        // ignore refresh error
      }
    }
    await fetchReturns();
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

<div class="flex flex-col gap-4">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-orange-100 dark:bg-orange-950/50 text-orange-700 dark:text-orange-300 flex items-center justify-center shrink-0">
        <Undo2 class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Retur Pembelian ke Pemasok (PBF)</h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Kelola Nota Kredit pengurang AP, Barang Pengganti (tukar guling), pengurangan GRN pra-faktur, &amp; Refund per batch.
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

  <!-- Single-Row Filter Bar -->
  <div class="p-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex flex-wrap items-center gap-2.5">
    <input
      type="text"
      bind:value={search}
      onkeydown={(e) => {
        if (e.key === 'Enter') {
          page = 1;
          fetchReturns();
        }
      }}
      placeholder="Cari No. Retur / No. Nota Kredit (Enter)..."
      class="h-9 px-3 flex-1 min-w-[200px] rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
    />
    <div class="w-full sm:w-48">
      <M3Select
        size="sm"
        bind:value={filterResolution}
        options={[
          { value: '', label: 'Semua Penyelesaian' },
          ...resolutionOptions.map((o) => ({ value: o.value, label: o.label })),
        ]}
        onchange={() => {
          page = 1;
          fetchReturns();
        }}
      />
    </div>
    <div class="w-full sm:w-40">
      <M3Select
        size="sm"
        bind:value={filterStatus}
        options={[
          { value: '', label: 'Semua Status' },
          { value: 'DRAFT', label: 'DRAFT' },
          { value: 'POSTED', label: 'POSTED' },
          { value: 'CANCELLED', label: 'CANCELLED' },
        ]}
        onchange={() => {
          page = 1;
          fetchReturns();
        }}
      />
    </div>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div tabindex="0" role="region" aria-label="Daftar Retur Pembelian" class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
        <tr>
          <th class="px-4 py-3 font-semibold">No. Retur / CN</th>
          <th class="px-4 py-3 font-semibold">Pemasok</th>
          <th class="px-4 py-3 font-semibold">Tgl</th>
          <th class="px-4 py-3 font-semibold">Penyelesaian</th>
          <th class="px-4 py-3 font-semibold text-right">Nilai Retur</th>
          <th class="px-4 py-3 font-semibold">Status Dok.</th>
          <th class="px-4 py-3 font-semibold">Penyelesaian AP</th>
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
            {@const resType = (r.resolution_type || 'CREDIT_NOTE') as ReturnResolutionType}
            {@const sStatus = (r.settlement_status || 'PENDING') as ReturnSettlementStatus}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3">
                <div class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{r.return_number}</div>
                {#if r.vendor_credit_note_number}
                  <div class="text-[11px] font-mono text-[#747775]">CN: {r.vendor_credit_note_number}</div>
                {/if}
              </td>
              <td class="px-4 py-3">
                <div class="text-[#1f1f1f] dark:text-[#e3e3e3]">{supplierMap.get(r.supplier_id) || r.supplier_id}</div>
                <div class="text-[11px] text-[#747775] truncate max-w-[180px]">{storageMap.get(r.storage_id) || r.storage_id} • {r.reason}</div>
              </td>
              <td class="px-4 py-3 font-mono whitespace-nowrap">{r.return_date}</td>
              <td class="px-4 py-3">
                <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold whitespace-nowrap {resolutionMeta[resType].badge}">
                  {resolutionMeta[resType].label}
                </span>
              </td>
              <td class="px-4 py-3 text-right font-mono">
                <div class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(r.total_amount)}</div>
                {#if r.status === 'DRAFT' && Number(r.total_amount) > 0}
                  <div class="text-[11px] text-[#747775]">Estimasi</div>
                {:else if resType === 'CREDIT_NOTE' && r.status === 'POSTED'}
                  <div class="text-[11px] text-emerald-700 dark:text-emerald-400">Sisa CN: {fmtIDR(r.remaining_credit_amount)}</div>
                {:else if resType === 'REPLACEMENT' && r.status === 'POSTED'}
                  <div class="text-[11px] text-sky-700 dark:text-sky-400">Sisa: {fmtIDR(r.remaining_replacement_amount)}</div>
                {/if}
              </td>
              <td class="px-4 py-3"><span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[r.status]}">{r.status}</span></td>
              <td class="px-4 py-3">
                <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold whitespace-nowrap {settlementBadge[sStatus]}">
                  {settlementLabel[sStatus]}
                </span>
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1.5">
                  {#if r.status === 'DRAFT' && canEditReturn}
                    <button type="button" onclick={() => openEditFromRow(r)} class="px-2.5 py-1 rounded-lg bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-300 hover:bg-amber-100 font-semibold cursor-pointer inline-flex items-center gap-1">
                      <Pencil class="w-3.5 h-3.5" /><span>Edit</span>
                    </button>
                  {/if}
                  <button type="button" onclick={() => openDetail(r)} class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] font-semibold cursor-pointer inline-flex items-center gap-1">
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} retur)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchReturns(); }}>
        <ChevronLeft class="w-4 h-4" /><span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchReturns(); }}>
        <span>Berikutnya</span><ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Floating Toasts (no layout shift) -->
{#if successMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-emerald-600 text-white shadow-lg text-xs font-semibold flex items-center gap-2">
    <CheckCircle class="w-4 h-4 shrink-0" /><span>{successMsg}</span>
  </div>
{/if}
{#if errorMsg}
  <div class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl bg-rose-600 text-white shadow-lg text-xs font-semibold flex items-center gap-2">
    <AlertTriangle class="w-4 h-4 shrink-0" /><span>{errorMsg}</span>
    <button type="button" onclick={() => (errorMsg = '')} aria-label="Tutup pesan error" class="ml-1 opacity-80 hover:opacity-100 cursor-pointer"><X class="w-3.5 h-3.5" /></button>
  </div>
{/if}

<!-- Modal Create / Edit Return -->
<M3Modal
  isOpen={createOpen}
  title={editingReturn ? `Ubah Draf Retur ${editingReturn.return_number}` : 'Buat Draf Retur Pembelian'}
  subtitle={editingReturn ? 'Perbarui pemasok, opsi penyelesaian, akun kliring, No. CN, atau rincian batch item draf.' : 'Pilih opsi penyelesaian (Nota Kredit AP, Barang Pengganti, GR-IR, atau Refund).'}
  size="4xl"
  icon={Undo2}
  closeOnEscape={!supplierLookupOpen && !grnLookupOpen}
  onsubmit={handleCreate}
  onClose={() => {
    createOpen = false;
    editingReturn = null;
  }}
>
  {#if createErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" /><span>{createErrorMsg}</span>
    </div>
  {/if}
  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
      <div>
        <label for="ret-sup-btn" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">Pemasok <span class="text-rose-500">*</span></label>
        <button
          id="ret-sup-btn"
          type="button"
          onclick={() => (supplierLookupOpen = true)}
          class="w-full h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer"
        >
          <span class="truncate text-[#1f1f1f] dark:text-[#e3e3e3]">
            {#if selectedSupplier}{selectedSupplier.code} — {selectedSupplier.name}{:else}Pilih pemasok...{/if}
          </span>
          <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
        </button>
      </div>
      <div>
        <M3Select id="ret-store" label="Gudang Asal" bind:value={formStorageId} options={storageOptions} required size="sm" />
      </div>
      <div>
        <label for="ret-date" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">Tanggal Retur <span class="text-rose-500">*</span></label>
        <M3DatePicker id="ret-date" bind:value={formReturnDate} required placeholder="Pilih tanggal retur" />
      </div>

      <div>
        <M3Select
          id="ret-resolution"
          label="Opsi Penyelesaian"
          value={formResolutionType}
          options={resolutionOptions}
          required
          size="sm"
          onchange={onResolutionChange}
        />
      </div>
      <div>
        <label for="ret-grn-btn" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">Referensi GRN (Opsional)</label>
        <div class="flex items-center gap-1.5">
          <button
            id="ret-grn-btn"
            type="button"
            onclick={() => (grnLookupOpen = true)}
            class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer"
          >
            <span class="truncate {selectedGRN ? 'font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]' : 'text-[#747775]'}">
              {selectedGRN ? selectedGRN.grn_number : 'Pilih GRN POSTED...'}
            </span>
            <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
          </button>
          {#if selectedGRN}
            <button
              type="button"
              onclick={() => (selectedGRN = null)}
              aria-label="Hapus referensi GRN"
              class="h-9 w-9 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          {/if}
        </div>
      </div>
      <div>
        <CoaLookupInput
          id="ret-coa"
          label={activeResMeta.coaType === 'LIABILITY' ? 'Akun Debit (Liabilitas/Kliring)' : 'Akun Debit (Aset/Kliring)'}
          bind:value={formCreditCOA}
          preferredType={activeResMeta.coaType}
          required
        />
      </div>

      {#if formResolutionType === 'CREDIT_NOTE'}
        <div>
          <label for="ret-cn" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">No. Nota Kredit PBF</label>
          <input id="ret-cn" type="text" bind:value={formVendorCN} placeholder="Opsional (dapat diisi menyusul)" class="w-full h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
        </div>
        <div>
          <label for="ret-nr" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">No. Nota Retur PPN</label>
          <input id="ret-nr" type="text" bind:value={formTaxReturnNo} placeholder="Opsional (e-Faktur)" class="w-full h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
        </div>
      {/if}

      <div class="{formResolutionType === 'CREDIT_NOTE' ? '' : 'sm:col-span-3'}">
        <label for="ret-reason" class="block font-semibold mb-1 text-[#1f1f1f] dark:text-[#e3e3e3]">Alasan Retur <span class="text-rose-500">*</span></label>
        <input id="ret-reason" type="text" bind:value={formReason} required placeholder="Misal: Kemasan penyok / mendekati ED" class="w-full h-9 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
    </div>

    <div class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[11px] text-[#444746] dark:text-[#c4c7c5]">
      <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{activeResMeta.label}:</strong> {activeResMeta.hint}
    </div>

    <div class="space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">Baris Item &amp; Batch ({formItems.length})</span>
        <M3Button
          variant="tonal"
          size="sm"
          onclick={() => (formItems = [...formItems, { grn_item_id: '', item_id: '', unit_id: '', return_qty: '1', tax_percent: '0', batch_number: '', expired_date: '' }])}
        >
          <Plus class="w-3.5 h-3.5" /><span>Tambah Baris</span>
        </M3Button>
      </div>

      {#each formItems as row, idx (idx)}
        {@const units = unitsByItem[row.item_id] || []}
        <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3 space-y-2.5">
          <div class="flex items-center justify-between pb-2 border-b border-[#e1e5ea] dark:border-[#353738]">
            <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa]">
              Item #{idx + 1} {row.grn_item_id ? '(Linked GRN)' : ''}
            </span>
            {#if formItems.length > 1}
              <button
                type="button"
                onclick={() => (formItems = formItems.filter((_, i) => i !== idx))}
                class="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] font-semibold text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/40 cursor-pointer"
              >
                <Trash2 class="w-3.5 h-3.5" /><span>Hapus</span>
              </button>
            {/if}
          </div>
          <div class="grid grid-cols-1 sm:grid-cols-12 gap-2.5">
            <div class="sm:col-span-7">
              <M3Select
                label="Item Stok"
                value={row.item_id}
                options={itemOptions}
                searchable
                required
                size="sm"
                onchange={(v) => onLineItemChange(idx, v)}
              />
            </div>
            <div class="sm:col-span-5">
              <M3Select
                label="Satuan Retur"
                bind:value={row.unit_id}
                options={units.map((u) => ({
                  value: u.id,
                  label: Number(u.conversion_factor) > 1 ? `${u.unit_name} (1 = ${u.conversion_factor} base)` : u.unit_name,
                }))}
                placeholder="Default"
                size="sm"
              />
            </div>
            <div class="sm:col-span-3">
              <label for="ret-qty-{idx}" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">Qty Retur *</label>
              <input id="ret-qty-{idx}" type="number" step="0.0001" min="0.0001" bind:value={row.return_qty} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
            </div>
            <div class="sm:col-span-2">
              <label for="ret-tax-{idx}" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">PPN (%)</label>
              <input id="ret-tax-{idx}" type="number" step="0.01" min="0" max="100" bind:value={row.tax_percent} disabled={formResolutionType === 'REPLACEMENT'} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-[#1f1f1f] dark:text-[#e3e3e3] disabled:opacity-50" />
            </div>
            <div class="sm:col-span-4">
              <label for="ret-batch-{idx}" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">Nomor Batch *</label>
              <input id="ret-batch-{idx}" type="text" bind:value={row.batch_number} required placeholder="Sesuai kemasan" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-[#1f1f1f] dark:text-[#e3e3e3]" />
            </div>
            <div class="sm:col-span-3">
              <label for="ret-ed-{idx}" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">Tgl ED *</label>
              <M3DatePicker id="ret-ed-{idx}" bind:value={row.expired_date} required placeholder="Pilih ED" />
            </div>
          </div>
        </div>
      {/each}
    </div>
  </div>

  {#snippet footer()}
    <M3Button
      variant="text"
      onclick={() => {
        createOpen = false;
        editingReturn = null;
      }}
    >
      Batal
    </M3Button>
    <M3Button type="submit" disabled={isSaving}>
      {isSaving ? 'Menyimpan...' : (editingReturn ? 'Simpan Perubahan Draf' : 'Simpan Draf Retur')}
    </M3Button>
  {/snippet}
</M3Modal>

<SupplierLookupModal
  isOpen={supplierLookupOpen}
  selectedId={formSupplierId}
  onSelect={handleSelectSupplier}
  onClose={() => (supplierLookupOpen = false)}
/>

<GRNLookupModal
  isOpen={grnLookupOpen}
  selectedId={selectedGRN?.id || ''}
  supplierId={formSupplierId}
  onlyUninvoiced={false}
  {suppliers}
  onSelect={handleSelectGRN}
  onClose={() => (grnLookupOpen = false)}
/>

<!-- Modal Detail Return -->
<M3Modal
  isOpen={detailOpen}
  title={selectedReturn ? `Detail Retur ${selectedReturn.return_number}` : 'Detail Retur'}
  subtitle={selectedReturn ? `${resolutionMeta[selectedReturn.resolution_type || 'CREDIT_NOTE'].label} • ${selectedReturn.status} • ${settlementLabel[selectedReturn.settlement_status || 'PENDING']}` : ''}
  size="4xl"
  icon={Undo2}
  onClose={() => (detailOpen = false)}
>
  {#if detailErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" /><span>{detailErrorMsg}</span>
    </div>
  {/if}
  {#if selectedReturn}
    {@const rType = (selectedReturn.resolution_type || 'CREDIT_NOTE') as ReturnResolutionType}
    <div class="flex flex-col gap-4 text-xs">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div><span class="text-[#747775]">Pemasok:</span><div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{supplierMap.get(selectedReturn.supplier_id) || selectedReturn.supplier_id}</div></div>
        <div><span class="text-[#747775]">Akun Kliring:</span><div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{selectedReturn.credit_coa_code}</div></div>
        <div><span class="text-[#747775]">DPP / PPN:</span><div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(selectedReturn.subtotal ?? selectedReturn.total_amount)} / {fmtIDR(selectedReturn.tax_amount ?? 0)}</div></div>
        <div>
          <span class="text-[#747775]">Total Retur{#if selectedReturn.status === 'DRAFT' && Number(selectedReturn.total_amount) > 0} (Estimasi){/if}:</span>
          <div class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{fmtIDR(selectedReturn.total_amount)}</div>
          {#if rType === 'CREDIT_NOTE' && selectedReturn.status === 'POSTED'}
            <div class="text-[11px] text-emerald-700 dark:text-emerald-400">Terpakai: {fmtIDR(selectedReturn.applied_credit_amount ?? 0)} • Sisa: {fmtIDR(selectedReturn.remaining_credit_amount ?? 0)}</div>
          {:else if rType === 'REPLACEMENT' && selectedReturn.status === 'POSTED'}
            <div class="text-[11px] text-sky-700 dark:text-sky-400">Diganti: {fmtIDR(selectedReturn.replaced_amount ?? 0)} • Sisa: {fmtIDR(selectedReturn.remaining_replacement_amount ?? 0)}</div>
          {:else if rType === 'CASH_REFUND' && selectedReturn.status === 'POSTED'}
            <div class="text-[11px] text-amber-700 dark:text-amber-400">Refund: {fmtIDR(selectedReturn.refunded_amount ?? 0)} • Sisa: {fmtIDR(selectedReturn.remaining_refund_amount ?? 0)}</div>
          {/if}
        </div>
      </div>

      {#if rType === 'CREDIT_NOTE' && selectedReturn.status !== 'CANCELLED'}
        {@const cnMetaLocked = Number(selectedReturn.applied_credit_amount || 0) > 0 || selectedReturn.settlement_status === 'PARTIALLY_APPLIED' || selectedReturn.settlement_status === 'APPLIED'}
        {#if cnMetaLocked}
          <div class="p-3 rounded-xl bg-slate-50 dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex flex-col gap-2">
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div>
                <div class="text-[11px] text-[#747775]">No. Nota Kredit PBF</div>
                <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{selectedReturn.vendor_credit_note_number || '-'}</div>
              </div>
              <div>
                <div class="text-[11px] text-[#747775]">No. Nota Retur PPN</div>
                <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{selectedReturn.tax_return_note_number || '-'}</div>
              </div>
            </div>
            <div class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">
              Nomor Nota Kredit / Nota Retur PPN dikunci karena sudah dialokasikan ke Faktur Pembelian (AP).
            </div>
          </div>
        {:else}
          <div class="p-3 rounded-xl bg-indigo-50/70 dark:bg-indigo-950/30 border border-indigo-200 dark:border-indigo-900 grid grid-cols-1 sm:grid-cols-12 gap-2.5 items-end">
            <div class="sm:col-span-5">
              <label for="det-cn" class="block text-[11px] font-semibold mb-1 text-indigo-900 dark:text-indigo-200">No. Nota Kredit PBF</label>
              <input id="det-cn" type="text" maxlength="100" bind:value={editCNNo} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-indigo-200 dark:border-indigo-800 font-mono" />
            </div>
            <div class="sm:col-span-5">
              <label for="det-nr" class="block text-[11px] font-semibold mb-1 text-indigo-900 dark:text-indigo-200">No. Nota Retur PPN</label>
              <input id="det-nr" type="text" maxlength="100" bind:value={editTaxRetNo} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-indigo-200 dark:border-indigo-800 font-mono" />
            </div>
            <div class="sm:col-span-2">
              {#if auth.hasPermission('procurement:return:update') || auth.hasPermission('procurement:return:create') || auth.hasPermission('procurement:return:post')}
                <M3Button variant="tonal" size="sm" disabled={isProcessing} onclick={handleSaveCNMeta}>
                  <Save class="w-3.5 h-3.5" /><span>Simpan</span>
                </M3Button>
              {/if}
            </div>
          </div>
        {/if}
      {/if}

      <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3 py-2">Item</th>
              <th class="px-3 py-2">Batch / ED</th>
              <th class="px-3 py-2 text-right">Qty Retur (Base)</th>
              <th class="px-3 py-2 text-right">HPP Snapshot{#if selectedReturn.status === 'DRAFT'} (Est.){/if}</th>
              <th class="px-3 py-2 text-right">PPN</th>
              <th class="px-3 py-2 text-right">Total Baris</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each selectedReturn.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2">{itemMap.get(it.item_id)?.name || it.item_id}</td>
                <td class="px-3 py-2 font-mono">{it.batch_number} ({it.expired_date})</td>
                <td class="px-3 py-2 text-right font-mono">{Number(it.return_qty)} {it.unit_name} ({Number(it.base_qty)})</td>
                <td class="px-3 py-2 text-right font-mono">{fmtIDR(it.unit_hpp_snapshot)}</td>
                <td class="px-3 py-2 text-right font-mono">{fmtIDR(it.tax_amount ?? 0)} ({Number(it.tax_percent ?? 0)}%)</td>
                <td class="px-3 py-2 text-right font-mono font-semibold">{fmtIDR(it.line_total)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedReturn}
      <M3Button variant="outlined" size="sm" onclick={() => (printOpen = true)}>
        <Printer class="w-4 h-4" /><span>Cetak Nota Retur</span>
      </M3Button>
    {/if}
    {#if selectedReturn && selectedReturn.status === 'DRAFT'}
      {#if auth.hasPermission('procurement:return:cancel')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={handleCancelReturn}><XCircle class="w-4 h-4 text-rose-600" /><span>Batalkan</span></M3Button>
      {/if}
      {#if canEditReturn}
        <M3Button variant="tonal" size="sm" disabled={isProcessing} onclick={openEditFromDetail}><Pencil class="w-4 h-4" /><span>Ubah Draf</span></M3Button>
      {/if}
      {#if auth.hasPermission('procurement:return:post')}
        <M3Button size="sm" disabled={isProcessing} onclick={handlePostReturn}><CheckCircle2 class="w-4 h-4" /><span>{isProcessing ? 'Memproses...' : 'Post Retur'}</span></M3Button>
      {/if}
    {:else if selectedReturn && selectedReturn.status === 'POSTED' && selectedReturn.resolution_type === 'REPLACEMENT' && (selectedReturn.settlement_status === 'AWAITING_REPLACEMENT' || selectedReturn.settlement_status === 'PARTIALLY_REPLACED') && auth.hasPermission('procurement:receipt:create')}
      <M3Button size="sm" onclick={() => (replacementOpen = true)}>
        <PackagePlus class="w-4 h-4" /><span>Terima Barang Pengganti</span>
      </M3Button>
    {:else if selectedReturn && selectedReturn.status === 'POSTED' && selectedReturn.resolution_type === 'CASH_REFUND' && (auth.hasPermission('procurement:return:refund') || auth.hasPermission('procurement:return:post'))}
      <M3Button size="sm" onclick={() => (refundOpen = true)}>
        <Banknote class="w-4 h-4" /><span>{selectedReturn.settlement_status === 'REFUNDED' ? 'Riwayat Refund' : 'Terima Refund'}</span>
      </M3Button>
    {/if}
  {/snippet}
</M3Modal>

<ReplacementGRNModal
  isOpen={replacementOpen}
  returnDoc={selectedReturn}
  {storages}
  {catalogItems}
  onClose={() => (replacementOpen = false)}
  onSuccess={handleReplacementSuccess}
/>

<ReturnPrintModal
  isOpen={printOpen}
  returnDoc={selectedReturn}
  supplierName={selectedReturn ? (supplierMap.get(selectedReturn.supplier_id) || selectedReturn.supplier_id) : ''}
  storageName={selectedReturn ? (storageMap.get(selectedReturn.storage_id) || selectedReturn.storage_id) : ''}
  {catalogItems}
  onClose={() => (printOpen = false)}
/>

<ReturnRefundModal
  isOpen={refundOpen}
  returnDoc={selectedReturn}
  onClose={() => (refundOpen = false)}
  onSuccess={async (msg) => {
    showSuccess(msg);
    if (selectedReturn) {
      selectedReturn = await getPurchaseReturnById(selectedReturn.id);
    }
    await fetchReturns();
  }}
/>
