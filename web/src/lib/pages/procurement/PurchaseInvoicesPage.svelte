<script lang="ts">
  import { onMount } from 'svelte';
  import {
    FileSpreadsheet,
    Plus,
    RefreshCw,
    Eye,
    GitCompare,
    CheckCircle2,
    XCircle,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
    Search,
    X,
    Loader2,
  } from '@lucide/svelte';
  import {
    listPurchaseInvoices,
    getPurchaseInvoiceById,
    createPurchaseInvoice,
    matchPurchaseInvoice,
    postPurchaseInvoice,
    voidPurchaseInvoice,
    getGoodsReceiptById,
    listSuppliers,
  } from '$lib/api/procurement';
  import { getItems } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import GRNLookupModal from '$lib/components/procurement/GRNLookupModal.svelte';
  import SupplierLookupModal from '$lib/components/procurement/SupplierLookupModal.svelte';
  import {
    localTodayISO,
    createIdempotencyKey,
    DEFAULT_GRIR_COA,
    formatIDR as fmtIDR,
  } from '$lib/components/procurement/utils';
  import type {
    InvoiceRecord,
    InvoiceStatus,
    PayablePaymentStatus,
    GRNRecord,
    SupplierRecord,
  } from '$lib/types/procurement';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  let invoices = $state<InvoiceRecord[]>([]);
  let suppliers = $state<SupplierRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);

  let search = $state('');
  let filterStatus = $state<InvoiceStatus | ''>('');
  let filterPayStatus = $state<PayablePaymentStatus | ''>('');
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
  let formSupplierId = $state('');
  let selectedSupplier = $state<SupplierRecord | null>(null);
  let formVendorInvNo = $state('');
  let formTaxInvNo = $state('');
  let formInvDate = $state(localTodayISO());
  let formDueDate = $state('');
  let formGRIRCOA = $state(DEFAULT_GRIR_COA);
  let selectedGRNId = $state('');
  let selectedGRN = $state<GRNRecord | null>(null);
  let grnLookupOpen = $state(false);
  let supplierLookupOpen = $state(false);
  let isLoadingGRNItems = $state(false);
  let grnLoadSeq = 0;
  let formLines = $state<
    Array<{
      include: boolean;
      grn_item_id: string;
      item_id: string;
      unit_name: string;
      remaining_qty: number;
      invoiced_qty: string;
      unit_price: string;
      discount_amount: string;
      tax_amount: string;
    }>
  >([]);

  // Detail Modal
  let detailOpen = $state(false);
  let selectedInv = $state<InvoiceRecord | null>(null);
  let voidMode = $state(false);
  let voidReason = $state('');

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s.name])));
  const supplierByIdMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i.name])));

  const invoiceSummary = $derived.by(() => {
    let count = 0;
    let gross = 0;
    let discount = 0;
    let tax = 0;
    let total = 0;
    for (const line of formLines) {
      if (!line.include) continue;
      count += 1;
      const g = Number(line.invoiced_qty || 0) * Number(line.unit_price || 0);
      const d = Number(line.discount_amount || 0);
      const t = Number(line.tax_amount || 0);
      gross += g;
      discount += d;
      tax += t;
      total += g - d + t;
    }
    return { count, gross, discount, tax, total };
  });

  const statusBadge: Record<InvoiceStatus, string> = {
    DRAFT: 'bg-slate-100 text-slate-700',
    MATCHED: 'bg-blue-100 text-blue-800',
    POSTED: 'bg-emerald-100 text-emerald-800',
    VOIDED: 'bg-rose-100 text-rose-800',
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
      const [supRes, itRes] = await Promise.all([
        listSuppliers({ limit: 200 }),
        getItems({ limit: 500 }),
      ]);
      suppliers = supRes.data;
      catalogItems = itRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat data referensi faktur';
    }
  }

  async function fetchInvoices() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listPurchaseInvoices({
        search: search.trim() || undefined,
        status: filterStatus || undefined,
        payment_status: filterPayStatus || undefined,
        page,
        limit,
      });
      invoices = res.data;
      totalItems = res.meta?.total_items ?? invoices.length;
      totalPages = Math.max(1, res.meta?.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar faktur';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    grnLoadSeq++;
    createErrorMsg = '';
    formSupplierId = '';
    selectedSupplier = null;
    formVendorInvNo = '';
    formTaxInvNo = '';
    formInvDate = localTodayISO();
    formDueDate = '';
    formGRIRCOA = DEFAULT_GRIR_COA;
    selectedGRNId = '';
    selectedGRN = null;
    grnLookupOpen = false;
    supplierLookupOpen = false;
    isLoadingGRNItems = false;
    formLines = [];
    createOpen = true;
  }

  function closeCreateModal() {
    grnLoadSeq++;
    isLoadingGRNItems = false;
    grnLookupOpen = false;
    supplierLookupOpen = false;
    createOpen = false;
  }

  function handleSelectSupplier(sup: SupplierRecord) {
    supplierLookupOpen = false;
    if (formSupplierId !== sup.id) {
      grnLoadSeq++;
      isLoadingGRNItems = false;
      selectedGRNId = '';
      selectedGRN = null;
      formLines = [];
    }
    formSupplierId = sup.id;
    selectedSupplier = sup;
  }

  function clearSupplierSelection() {
    grnLoadSeq++;
    isLoadingGRNItems = false;
    formSupplierId = '';
    selectedSupplier = null;
    selectedGRNId = '';
    selectedGRN = null;
    formLines = [];
  }

  async function handleSelectGRN(grn: GRNRecord) {
    grnLookupOpen = false;
    selectedGRNId = grn.id;
    selectedGRN = grn;
    createErrorMsg = '';
    isLoadingGRNItems = true;
    const seq = ++grnLoadSeq;
    try {
      const fullGRN = await getGoodsReceiptById(grn.id);
      if (seq !== grnLoadSeq) return;
      selectedGRN = fullGRN;
      if (fullGRN.supplier_id) {
        formSupplierId = fullGRN.supplier_id;
        selectedSupplier = supplierByIdMap.get(fullGRN.supplier_id) ?? selectedSupplier;
      }
      formGRIRCOA = fullGRN.gr_ir_coa_code || DEFAULT_GRIR_COA;
      formLines = (fullGRN.items || [])
        .filter((it) => Number(it.received_qty) - Number(it.invoiced_qty) > 0)
        .map((it) => {
          const rem = Number(it.received_qty) - Number(it.invoiced_qty);
          return {
            include: true,
            grn_item_id: it.id,
            item_id: it.item_id,
            unit_name: it.unit_name,
            remaining_qty: rem,
            invoiced_qty: String(rem),
            unit_price: String(Number(it.unit_price)),
            discount_amount: String(Number(it.discount_amount)),
            tax_amount: String(Number(it.tax_amount)),
          };
        });
      if (formLines.length === 0) {
        createErrorMsg = `GRN ${fullGRN.grn_number} tidak memiliki sisa item yang belum difakturkan.`;
      }
    } catch (err) {
      if (seq !== grnLoadSeq) return;
      formLines = [];
      createErrorMsg = err instanceof Error ? err.message : 'Gagal memuat baris item GRN';
    } finally {
      if (seq === grnLoadSeq) {
        isLoadingGRNItems = false;
      }
    }
  }

  function clearGRNSelection() {
    grnLoadSeq++;
    isLoadingGRNItems = false;
    selectedGRNId = '';
    selectedGRN = null;
    formLines = [];
  }

  async function handleCreate(e: SubmitEvent) {
    e.preventDefault();
    if (!formSupplierId) {
      createErrorMsg = 'Pemasok / PBF wajib dipilih.';
      return;
    }
    if (!selectedGRNId) {
      createErrorMsg = 'Dokumen GRN POSTED wajib dipilih.';
      return;
    }
    const chosen = formLines.filter((l) => l.include && Number(l.invoiced_qty) > 0);
    if (chosen.length === 0) {
      createErrorMsg = 'Pilih minimal 1 baris GRN yang difakturkan.';
      return;
    }
    isSaving = true;
    createErrorMsg = '';
    try {
      await createPurchaseInvoice({
        vendor_invoice_number: formVendorInvNo.trim(),
        tax_invoice_number: formTaxInvNo.trim() || undefined,
        supplier_id: formSupplierId,
        invoice_date: formInvDate,
        due_date: formDueDate || undefined,
        gr_ir_coa_code: formGRIRCOA.trim() || DEFAULT_GRIR_COA,
        items: chosen.map((l) => ({
          grn_item_id: l.grn_item_id,
          invoiced_qty: l.invoiced_qty,
          unit_price: l.unit_price,
          discount_amount: l.discount_amount || '0',
          tax_amount: l.tax_amount || '0',
        })),
      });
      createOpen = false;
      showSuccess('Draf faktur pembelian berhasil dibuat.');
      await fetchInvoices();
    } catch (err) {
      createErrorMsg = err instanceof Error ? err.message : 'Gagal membuat draf faktur';
    } finally {
      isSaving = false;
    }
  }

  async function openDetail(inv: InvoiceRecord) {
    voidMode = false;
    voidReason = '';
    detailErrorMsg = '';
    errorMsg = '';
    try {
      selectedInv = await getPurchaseInvoiceById(inv.id);
      detailOpen = true;
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail faktur';
    }
  }

  async function handleMatch() {
    if (!selectedInv || isProcessing) return;
    detailErrorMsg = '';
    isProcessing = true;
    try {
      selectedInv = await matchPurchaseInvoice(selectedInv.id);
      showSuccess('3-Way Matching berhasil! Faktur siap diposting ke Hutang Usaha.');
      await fetchInvoices();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal verifikasi 3-way matching';
    } finally {
      isProcessing = false;
    }
  }

  async function handlePost() {
    if (!selectedInv || isProcessing) return;
    const invId = selectedInv.id;
    const ok = await confirmDialog({
      title: 'Post Faktur & Akui Hutang PBF',
      message: `Post faktur ${selectedInv.invoice_number} (No. Vendor: ${selectedInv.vendor_invoice_number}) sebesar ${fmtIDR(selectedInv.total_amount)} ke akun ${selectedInv.payable_coa_code}?`,
      confirmText: 'Post Faktur',
    });
    if (!ok) return;

    detailErrorMsg = '';
    isProcessing = true;
    if (!postIdemKeys[invId]) {
      postIdemKeys[invId] = createIdempotencyKey(`pinv-${invId}`);
    }
    try {
      selectedInv = await postPurchaseInvoice(invId, postIdemKeys[invId]);
      delete postIdemKeys[invId];
      showSuccess('Faktur berhasil diposting; kliring GR-IR dan pengakuan Hutang Usaha tercatat.');
      await fetchInvoices();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal memposting faktur';
    } finally {
      isProcessing = false;
    }
  }

  async function handleVoid() {
    if (!selectedInv || isProcessing) return;
    if (!voidReason.trim()) {
      detailErrorMsg = 'Alasan void faktur wajib diisi.';
      return;
    }
    detailErrorMsg = '';
    isProcessing = true;
    try {
      selectedInv = await voidPurchaseInvoice(selectedInv.id, voidReason.trim());
      delete postIdemKeys[selectedInv.id];
      voidMode = false;
      showSuccess('Faktur berhasil di-void.');
      await fetchInvoices();
    } catch (err) {
      detailErrorMsg = err instanceof Error ? err.message : 'Gagal void faktur';
    } finally {
      isProcessing = false;
    }
  }

  onMount(() => {
    void (async () => {
      await loadLookups();
      await fetchInvoices();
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
        <FileSpreadsheet class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Faktur Pembelian & 3-Way Matching (AP)</h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Verifikasi kecocokan PO vs GRN vs Faktur PBF, kliring akun GR-IR (2119), dan pengakuan Hutang Usaha (2110).
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchInvoices} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" /><span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission('procurement:invoice:create')}
        <M3Button size="sm" onclick={openCreate}><Plus class="w-4 h-4" /><span>Buat Faktur</span></M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}<div class="p-3 rounded-2xl bg-emerald-50 border border-emerald-200 text-emerald-800 text-xs flex items-center gap-2"><CheckCircle class="w-4 h-4" /><span>{successMsg}</span></div>{/if}
  {#if errorMsg}<div class="p-3 rounded-2xl bg-rose-50 border border-rose-200 text-rose-800 text-xs flex items-center gap-2"><AlertTriangle class="w-4 h-4" /><span>{errorMsg}</span></div>{/if}

  <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-3 gap-3">
    <input type="text" bind:value={search} onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchInvoices(); } }} placeholder="Cari No. Faktur / No. Vendor (Enter)..." class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs" />
    <select bind:value={filterStatus} onchange={() => { page = 1; fetchInvoices(); }} class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs">
      <option value="">Semua Status Dokumen</option>
      <option value="DRAFT">DRAFT</option>
      <option value="MATCHED">MATCHED</option>
      <option value="POSTED">POSTED</option>
      <option value="VOIDED">VOIDED</option>
    </select>
    <select bind:value={filterPayStatus} onchange={() => { page = 1; fetchInvoices(); }} class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] text-xs">
      <option value="">Semua Status Pembayaran</option>
      <option value="UNPAID">UNPAID</option>
      <option value="PARTIALLY_PAID">PARTIALLY_PAID</option>
      <option value="PAID">PAID</option>
      <option value="VOIDED">VOIDED</option>
    </select>
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div tabindex="0" role="region" aria-label="Daftar Faktur Pembelian" class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea]">
        <tr>
          <th class="px-4 py-3 font-semibold">No. Internal</th>
          <th class="px-4 py-3 font-semibold">No. Faktur PBF</th>
          <th class="px-4 py-3 font-semibold">Pemasok</th>
          <th class="px-4 py-3 font-semibold">Jatuh Tempo</th>
          <th class="px-4 py-3 font-semibold text-right">Total / Sisa Hutang</th>
          <th class="px-4 py-3 font-semibold">Status</th>
          <th class="px-4 py-3 font-semibold">Bayar</th>
          <th class="px-4 py-3 font-semibold text-right">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat faktur...</td></tr>
        {:else if invoices.length === 0}
          <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775]">Belum ada faktur pembelian.</td></tr>
        {:else}
          {#each invoices as inv (inv.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0]">{inv.invoice_number}</td>
              <td class="px-4 py-3 font-mono">{inv.vendor_invoice_number}</td>
              <td class="px-4 py-3">{supplierMap.get(inv.supplier_id) || inv.supplier_id}</td>
              <td class="px-4 py-3 font-mono">{inv.due_date}</td>
              <td class="px-4 py-3 text-right font-mono">
                <div class="font-bold">{fmtIDR(inv.total_amount)}</div>
                <div class="text-[11px] text-[#747775]">Sisa: {fmtIDR(inv.remaining_amount)}</div>
              </td>
              <td class="px-4 py-3"><span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {statusBadge[inv.status]}">{inv.status}</span></td>
              <td class="px-4 py-3 font-semibold text-[11px]">{inv.payment_status}</td>
              <td class="px-4 py-3 text-right">
                <button type="button" onclick={() => openDetail(inv)} class="px-2.5 py-1 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1">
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
    <span>Halaman {page} dari {totalPages} (Total {totalItems} faktur)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => { page = Math.max(1, page - 1); fetchInvoices(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => { page = Math.min(totalPages, page + 1); fetchInvoices(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Create Invoice -->
<M3Modal
  isOpen={createOpen}
  title="Buat Draf Faktur Pembelian (dari GRN Posted)"
  size="4xl"
  icon={FileSpreadsheet}
  closeOnEscape={!grnLookupOpen && !supplierLookupOpen}
  onsubmit={handleCreate}
  onClose={closeCreateModal}
>
  {#if createErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{createErrorMsg}</span>
    </div>
  {/if}
  <div class="flex flex-col gap-4 text-xs">
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
      <div>
        <label for="inv-sup-lookup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
          Pemasok <span class="text-rose-600">*</span>
        </label>
        <div class="flex items-center gap-1.5">
          <button
            id="inv-sup-lookup"
            type="button"
            onclick={() => (supplierLookupOpen = true)}
            class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors"
          >
            <span class="truncate {selectedSupplier || formSupplierId ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]' : 'text-[#747775]'}">
              {#if selectedSupplier}
                <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{selectedSupplier.code}</span>
                — {selectedSupplier.name}
              {:else if formSupplierId}
                {supplierMap.get(formSupplierId) || formSupplierId}
              {:else}
                Pilih pemasok...
              {/if}
            </span>
            <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
          </button>
          {#if formSupplierId}
            <button
              type="button"
              onclick={clearSupplierSelection}
              title="Kosongkan pemasok"
              aria-label="Kosongkan pemasok"
              class="h-9 w-9 shrink-0 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          {/if}
        </div>
      </div>
      <div class="sm:col-span-2">
        <label for="inv-grn-lookup" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
          Ambil Baris dari GRN POSTED <span class="text-rose-600">*</span>
        </label>
        <div class="flex items-center gap-1.5">
          <button
            id="inv-grn-lookup"
            type="button"
            onclick={() => (grnLookupOpen = true)}
            disabled={isLoadingGRNItems}
            class="flex-1 min-w-0 h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] text-left flex items-center justify-between gap-2 cursor-pointer transition-colors disabled:opacity-60"
          >
            <span class="truncate {selectedGRN ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]' : 'text-[#747775]'}">
              {#if isLoadingGRNItems}
                Memuat baris item GRN...
              {:else if selectedGRN}
                <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{selectedGRN.grn_number}</span>
                — SJ: {selectedGRN.delivery_note_number}
              {:else if selectedGRNId}
                {selectedGRNId}
              {:else}
                Cari &amp; pilih GRN POSTED...
              {/if}
            </span>
            <Search class="w-3.5 h-3.5 text-[#747775] shrink-0" />
          </button>
          {#if selectedGRNId && !isLoadingGRNItems}
            <button
              type="button"
              onclick={clearGRNSelection}
              title="Kosongkan pilihan GRN"
              aria-label="Kosongkan pilihan GRN"
              class="h-9 w-9 shrink-0 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-rose-50 dark:hover:bg-rose-950/40 text-[#747775] hover:text-rose-600 inline-flex items-center justify-center cursor-pointer"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          {/if}
        </div>
        {#if selectedGRN}
          <p class="text-[11px] text-[#747775] mt-1 truncate">
            Tgl: {selectedGRN.received_date} • GR-IR: {selectedGRN.gr_ir_coa_code} • Total: {fmtIDR(selectedGRN.total_amount)}
          </p>
        {/if}
      </div>
      <div>
        <label for="inv-vno" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">No. Faktur Vendor <span class="text-rose-600">*</span></label>
        <input id="inv-vno" type="text" bind:value={formVendorInvNo} required class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div>
        <label for="inv-taxno" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">No. Seri e-Faktur Pajak</label>
        <input id="inv-taxno" type="text" bind:value={formTaxInvNo} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]" />
      </div>
      <div>
        <label for="inv-date" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Tgl Faktur <span class="text-rose-600">*</span></label>
        <M3DatePicker id="inv-date" bind:value={formInvDate} required placeholder="Pilih tgl faktur" />
      </div>
      <div>
        <label for="inv-due" class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">Jatuh Tempo (opsional)</label>
        <M3DatePicker id="inv-due" bind:value={formDueDate} placeholder="Pilih tgl jatuh tempo" />
      </div>
      <div class="sm:col-span-2">
        <CoaLookupInput id="inv-grir" label="Akun Kliring GR-IR" bind:value={formGRIRCOA} preferredType="LIABILITY" required />
      </div>
    </div>

    {#if isLoadingGRNItems}
      <div class="py-8 flex items-center justify-center gap-2 text-[#747775]">
        <Loader2 class="w-4 h-4 animate-spin" />
        <span>Memuat baris item GRN...</span>
      </div>
    {:else if formLines.length > 0}
      <div>
        <div class="mb-3">
          <div class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Baris Item yang Difakturkan ({invoiceSummary.count} dari {formLines.length} item dipilih)
          </div>
          <p class="text-[11px] text-[#747775] mt-0.5">
            Sesuaikan qty, harga satuan, diskon (Rp), dan PPN (Rp) sesuai faktur fisik vendor untuk 3-Way Match.
          </p>
        </div>

        <div class="space-y-3">
          {#each formLines as line, idx (line.grn_item_id)}
            {@const lineGross = Number(line.invoiced_qty || 0) * Number(line.unit_price || 0)}
            {@const lineTotal = lineGross - Number(line.discount_amount || 0) + Number(line.tax_amount || 0)}

            <div class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3.5 space-y-3 transition-opacity {!line.include ? 'opacity-60' : ''}">
              <div class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]">
                <label for="inv-line-{idx}-inc" class="inline-flex items-center gap-2.5 cursor-pointer min-w-0">
                  <input id="inv-line-{idx}-inc" type="checkbox" bind:checked={line.include} class="rounded border-[#e1e5ea] dark:border-[#353738]" />
                  <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
                    {itemMap.get(line.item_id) || line.item_id}
                  </span>
                  <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]">
                    Sisa GRN: {line.remaining_qty} {line.unit_name}
                  </span>
                </label>

                <span class="text-[11px] text-[#747775]">
                  Total Baris: <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(lineTotal)}</strong>
                </span>
              </div>

              <div class="grid grid-cols-2 sm:grid-cols-12 gap-3">
                <div class="sm:col-span-3">
                  <label for="inv-line-{idx}-qty" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                    Qty Difakturkan <span class="text-rose-600">*</span>
                  </label>
                  <input
                    id="inv-line-{idx}-qty"
                    type="number"
                    step="0.0001"
                    min="0.0001"
                    max={line.remaining_qty}
                    bind:value={line.invoiced_qty}
                    required={line.include}
                    disabled={!line.include}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                  />
                  <p class="text-[11px] text-[#747775] mt-1">
                    Maks: {line.remaining_qty} {line.unit_name}
                  </p>
                </div>
                <div class="sm:col-span-3">
                  <label for="inv-line-{idx}-price" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                    Harga Satuan (Rp) <span class="text-rose-600">*</span>
                  </label>
                  <input
                    id="inv-line-{idx}-price"
                    type="number"
                    step="0.01"
                    min="0"
                    bind:value={line.unit_price}
                    required={line.include}
                    disabled={!line.include}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                  />
                </div>
                <div class="sm:col-span-3">
                  <label for="inv-line-{idx}-disc" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                    Diskon Baris (Rp)
                  </label>
                  <input
                    id="inv-line-{idx}-disc"
                    type="number"
                    step="0.01"
                    min="0"
                    bind:value={line.discount_amount}
                    disabled={!line.include}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                  />
                </div>
                <div class="sm:col-span-3">
                  <label for="inv-line-{idx}-tax" class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
                    PPN Baris (Rp)
                  </label>
                  <input
                    id="inv-line-{idx}-tax"
                    type="number"
                    step="0.01"
                    min="0"
                    bind:value={line.tax_amount}
                    disabled={!line.include}
                    class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono disabled:opacity-50"
                  />
                </div>
              </div>
            </div>
          {/each}
        </div>

        <div class="flex flex-wrap items-center justify-end gap-4 mt-3 pt-3 border-t border-[#e1e5ea] dark:border-[#353738] text-right">
          <div>
            <div class="text-[11px] text-[#747775]">Subtotal</div>
            <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(invoiceSummary.gross)}</div>
          </div>
          <div>
            <div class="text-[11px] text-[#747775]">Total Diskon</div>
            <div class="font-mono font-semibold text-rose-600 dark:text-rose-400">-{fmtIDR(invoiceSummary.discount)}</div>
          </div>
          <div>
            <div class="text-[11px] text-[#747775]">Total PPN</div>
            <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(invoiceSummary.tax)}</div>
          </div>
          <div>
            <div class="text-[11px] text-[#747775]">Estimasi Total Faktur</div>
            <div class="text-sm font-bold font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{fmtIDR(invoiceSummary.total)}</div>
          </div>
        </div>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={closeCreateModal}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving || isLoadingGRNItems || formLines.length === 0}>{isSaving ? 'Menyimpan...' : 'Simpan Draf Faktur'}</M3Button>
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
  selectedId={selectedGRNId}
  supplierId={formSupplierId}
  {suppliers}
  onSelect={handleSelectGRN}
  onClose={() => (grnLookupOpen = false)}
/>

<!-- Modal Detail & 3-Way Match -->
<M3Modal
  isOpen={detailOpen}
  title={selectedInv ? `Faktur ${selectedInv.invoice_number}` : 'Detail Faktur'}
  subtitle={selectedInv ? `Vendor Inv: ${selectedInv.vendor_invoice_number} • Status: ${selectedInv.status} (${selectedInv.payment_status})` : ''}
  size="4xl"
  icon={FileSpreadsheet}
  onClose={() => (detailOpen = false)}
>
  {#if detailErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{detailErrorMsg}</span>
    </div>
  {/if}
  {#if selectedInv}
    <div class="flex flex-col gap-4 text-xs">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea]">
        <div><span class="text-[#747775]">Pemasok:</span><div class="font-semibold">{supplierMap.get(selectedInv.supplier_id) || selectedInv.supplier_id}</div></div>
        <div><span class="text-[#747775]">Jatuh Tempo:</span><div class="font-mono font-semibold">{selectedInv.due_date}</div></div>
        <div><span class="text-[#747775]">COA AP / GR-IR:</span><div class="font-mono font-semibold">{selectedInv.payable_coa_code} / {selectedInv.gr_ir_coa_code}</div></div>
        <div><span class="text-[#747775]">Sisa Hutang:</span><div class="font-mono font-bold text-[#0b57d0]">{fmtIDR(selectedInv.remaining_amount)}</div></div>
      </div>

      <div class="overflow-auto rounded-xl border border-[#e1e5ea]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] border-b border-[#e1e5ea]">
            <tr>
              <th class="px-3 py-2">Item</th>
              <th class="px-3 py-2 text-right">Qty</th>
              <th class="px-3 py-2 text-right">GRN Matched</th>
              <th class="px-3 py-2 text-right">Tagihan Faktur</th>
              <th class="px-3 py-2 text-right">Selisih (Variance)</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60">
            {#each selectedInv.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2">{itemMap.get(it.item_id) || it.item_id}</td>
                <td class="px-3 py-2 text-right font-mono">{Number(it.invoiced_qty)}</td>
                <td class="px-3 py-2 text-right font-mono">{fmtIDR(it.grn_matched_amount)}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold">{fmtIDR(it.line_total)}</td>
                <td class="px-3 py-2 text-right font-mono font-bold {Number(it.variance_amount) === 0 ? 'text-emerald-700' : 'text-amber-700'}">
                  {fmtIDR(it.variance_amount)}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      {#if voidMode}
        <div class="p-3 rounded-xl bg-rose-50 border border-rose-200 flex flex-col gap-2">
          <label for="inv-void-reason" class="font-semibold">Alasan Pembatalan Faktur (Void)</label>
          <input id="inv-void-reason" type="text" bind:value={voidReason} class="h-9 px-3 rounded-lg bg-white border border-rose-200" />
          <div class="flex justify-end gap-2">
            <M3Button variant="text" size="sm" disabled={isProcessing} onclick={() => (voidMode = false)}>Batal</M3Button>
            <M3Button size="sm" disabled={isProcessing} onclick={handleVoid}>{isProcessing ? 'Memproses...' : 'Konfirmasi Void'}</M3Button>
          </div>
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedInv}
      {#if selectedInv.status === 'DRAFT' && auth.hasPermission('procurement:invoice:match')}
        <M3Button size="sm" disabled={isProcessing} onclick={handleMatch}><GitCompare class="w-4 h-4" /><span>Verifikasi 3-Way Match</span></M3Button>
      {/if}
      {#if selectedInv.status === 'MATCHED' && auth.hasPermission('procurement:invoice:post')}
        <M3Button size="sm" disabled={isProcessing} onclick={handlePost}><CheckCircle2 class="w-4 h-4" /><span>{isProcessing ? 'Memproses...' : 'Post Faktur & Akui Hutang'}</span></M3Button>
      {/if}
      {#if selectedInv.status !== 'VOIDED' && Number(selectedInv.paid_amount) === 0 && auth.hasPermission('procurement:invoice:void')}
        <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => (voidMode = true)}><XCircle class="w-4 h-4 text-rose-600" /><span>Void Faktur</span></M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>
