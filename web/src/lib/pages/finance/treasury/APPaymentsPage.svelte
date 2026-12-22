<script lang="ts">
  import { onMount } from 'svelte';
  import { Plus, Search, RefreshCw, AlertTriangle } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import SupplierLookupInput from '$lib/components/SupplierLookupInput.svelte';
  import { auth } from '$lib/stores/auth.svelte';
  import { listAPPayments, submitAPPayment } from '$lib/api/finance/treasury';
  import type { APPaymentRecord, PaymentStatus, PaymentMethod } from '$lib/types/finance/treasury';
  import APPaymentTable from './components/APPaymentTable.svelte';
  import APPaymentFormModal from './components/APPaymentFormModal.svelte';
  import APPaymentDetailModal from './components/APPaymentDetailModal.svelte';
  import APPaymentApproveModal from './components/APPaymentApproveModal.svelte';
  import APPaymentRejectReturnModal from './components/APPaymentRejectReturnModal.svelte';
  import APPaymentPostModal from './components/APPaymentPostModal.svelte';
  import APPaymentVoidModal from './components/APPaymentVoidModal.svelte';
  import APPaymentCancelModal from './components/APPaymentCancelModal.svelte';
  import { PAYMENT_METHOD_OPTIONS } from './formatters';

  const statusPills: { value: '' | PaymentStatus; label: string }[] = [
    { value: '', label: 'Semua' },
    { value: 'DRAFT', label: 'Draft' },
    { value: 'SUBMITTED', label: 'Diajukan' },
    { value: 'APPROVED', label: 'Disetujui' },
    { value: 'POSTED', label: 'Posted' },
    { value: 'VOIDED', label: 'Voided' },
    { value: 'REJECTED', label: 'Ditolak' },
    { value: 'CANCELLED', label: 'Dibatalkan' },
  ];

  let items = $state<APPaymentRecord[]>([]);
  let totalItems = $state(0);
  let page = $state(1);
  let limit = $state(20);
  let isLoading = $state(false);
  let errorMessage = $state('');

  let searchQuery = $state('');
  let statusFilter = $state<'' | PaymentStatus>('');
  let methodFilter = $state('');
  let supplierFilter = $state('');

  // Modal states (One Dialog per Intent)
  let isFormOpen = $state(false);
  let formMode = $state<'CREATE' | 'EDIT'>('CREATE');
  let selectedPayment = $state<APPaymentRecord | null>(null);

  let isDetailOpen = $state(false);
  let isApproveOpen = $state(false);
  let isRejectReturnOpen = $state(false);
  let rejectReturnMode = $state<'REJECT' | 'RETURN'>('RETURN');
  let isPostOpen = $state(false);
  let isVoidOpen = $state(false);
  let isCancelOpen = $state(false);

  let toastMessage = $state<string | null>(null);
  let toastType = $state<'success' | 'error'>('success');

  const totalPages = $derived(Math.max(1, Math.ceil(totalItems / limit)));

  function showToast(msg: string, type: 'success' | 'error' = 'success') {
    toastMessage = msg;
    toastType = type;
    setTimeout(() => { toastMessage = null; }, 3500);
  }

  async function loadData() {
    isLoading = true;
    errorMessage = '';
    try {
      const res = await listAPPayments({
        search: searchQuery.trim() || undefined,
        status: statusFilter || undefined,
        payment_method: (methodFilter || undefined) as PaymentMethod | undefined,
        supplier_id: supplierFilter || undefined,
        page,
        limit,
      });
      items = res.data;
      totalItems = res.meta.total_items;
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal memuat daftar payment voucher.';
    } finally {
      isLoading = false;
    }
  }

  onMount(() => {
    loadData();
  });

  async function handleSubmitAction(p: APPaymentRecord) {
    try {
      await submitAPPayment(p.id);
      showToast(`Voucher ${p.payment_number} diajukan untuk persetujuan.`);
      loadData();
    } catch (err: any) {
      showToast(err?.message || 'Gagal mengajukan payment voucher.', 'error');
    }
  }
</script>

<div class="flex flex-col gap-4">
  <!-- Header -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3] tracking-tight">Payment Voucher (AP Payment)</h1>
      <p class="text-xs text-[#747775] dark:text-[#9aa0a6] mt-0.5">
        Pengajuan, persetujuan maker-checker, posting jurnal <span class="font-mono">SYSTEM_TREASURY</span>, dan void pembayaran hutang pemasok.
      </p>
    </div>
    {#if auth.hasPermission('finance:payment:create')}
      <M3Button
        variant="filled"
        onclick={() => {
          formMode = 'CREATE';
          selectedPayment = null;
          isFormOpen = true;
        }}
      >
        <Plus class="w-4 h-4" />
        Buat Payment Voucher
      </M3Button>
    {/if}
  </div>

  <!-- Status Pills -->
  <div class="flex items-center gap-1.5 overflow-x-auto pb-1">
    {#each statusPills as pill (pill.value)}
      <button
        type="button"
        onclick={() => { statusFilter = pill.value; page = 1; loadData(); }}
        class="px-3 py-1.5 rounded-full text-xs font-semibold shrink-0 transition-colors cursor-pointer {statusFilter === pill.value
          ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#041e49]'
          : 'bg-[#f0f4f9] text-[#444746] hover:bg-[#e1e5ea] dark:bg-[#28292a] dark:text-[#c4c7c5] dark:hover:bg-[#3c4043]'}"
      >
        {pill.label}
      </button>
    {/each}
  </div>

  <!-- Single-Row Filter Bar -->
  <div class="flex flex-wrap items-center gap-2">
    <div class="relative flex-1 min-w-[200px]">
      <Search class="w-4 h-4 text-[#747775] dark:text-[#9aa0a6] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
      <input
        type="text"
        bind:value={searchQuery}
        onkeydown={(e) => { if (e.key === 'Enter') { page = 1; loadData(); } }}
        placeholder="Cari nomor PV atau referensi..."
        class="w-full h-10 pl-9 pr-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden"
      />
    </div>
    <div class="w-full sm:w-60">
      <SupplierLookupInput
        placeholder="Semua pemasok..."
        bind:value={supplierFilter}
        onChange={() => { page = 1; loadData(); }}
      />
    </div>
    <div class="w-full sm:w-44">
      <M3Select
        size="sm"
        options={[{ value: '', label: 'Semua Metode' }, ...PAYMENT_METHOD_OPTIONS]}
        bind:value={methodFilter}
        onchange={() => { page = 1; loadData(); }}
      />
    </div>
    <M3Button variant="tonal" size="sm" onclick={() => { page = 1; loadData(); }} disabled={isLoading}>
      <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
      Muat Ulang
    </M3Button>
    <span class="text-xs text-[#747775] dark:text-[#9aa0a6] ml-auto">{totalItems} voucher</span>
  </div>

  {#if errorMessage}
    <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMessage}</span>
    </div>
  {/if}

  <APPaymentTable
    {items}
    {isLoading}
    onView={(p) => { selectedPayment = p; isDetailOpen = true; }}
    onEdit={(p) => { formMode = 'EDIT'; selectedPayment = p; isFormOpen = true; }}
    onSubmit={handleSubmitAction}
    onApprove={(p) => { selectedPayment = p; isApproveOpen = true; }}
    onReject={(p) => { selectedPayment = p; rejectReturnMode = 'REJECT'; isRejectReturnOpen = true; }}
    onReturn={(p) => { selectedPayment = p; rejectReturnMode = 'RETURN'; isRejectReturnOpen = true; }}
    onPost={(p) => { selectedPayment = p; isPostOpen = true; }}
    onVoid={(p) => { selectedPayment = p; isVoidOpen = true; }}
    onCancel={(p) => { selectedPayment = p; isCancelOpen = true; }}
  />

  {#if totalPages > 1}
    <div class="flex items-center justify-between text-xs text-[#747775] dark:text-[#9aa0a6]">
      <span>Halaman {page} dari {totalPages}</span>
      <div class="flex gap-1.5">
        <M3Button variant="outlined" size="sm" disabled={page <= 1} onclick={() => { page--; loadData(); }}>Sebelumnya</M3Button>
        <M3Button variant="outlined" size="sm" disabled={page >= totalPages} onclick={() => { page++; loadData(); }}>Berikutnya</M3Button>
      </div>
    </div>
  {/if}
</div>

<!-- One Dialog per Intent -->
<APPaymentFormModal
  isOpen={isFormOpen}
  mode={formMode}
  payment={selectedPayment}
  onClose={() => { isFormOpen = false; }}
  onSuccess={(saved, m) => {
    showToast(m === 'EDIT' ? `Draf ${saved.payment_number} diperbarui.` : `Draf ${saved.payment_number} berhasil dibuat.`);
    loadData();
  }}
/>

<APPaymentDetailModal
  isOpen={isDetailOpen}
  payment={selectedPayment}
  onClose={() => { isDetailOpen = false; }}
/>

<APPaymentApproveModal
  isOpen={isApproveOpen}
  payment={selectedPayment}
  onClose={() => { isApproveOpen = false; }}
  onSuccess={(updated) => {
    showToast(`Voucher ${updated.payment_number} disetujui.`);
    loadData();
  }}
/>

<APPaymentRejectReturnModal
  isOpen={isRejectReturnOpen}
  mode={rejectReturnMode}
  payment={selectedPayment}
  onClose={() => { isRejectReturnOpen = false; }}
  onSuccess={(updated, m) => {
    showToast(m === 'REJECT' ? `Voucher ${updated.payment_number} ditolak.` : `Voucher ${updated.payment_number} dikembalikan ke Draft.`);
    loadData();
  }}
/>

<APPaymentPostModal
  isOpen={isPostOpen}
  payment={selectedPayment}
  onClose={() => { isPostOpen = false; }}
  onSuccess={(updated) => {
    showToast(`Pembayaran ${updated.payment_number} berhasil diposting.`);
    loadData();
  }}
/>

<APPaymentVoidModal
  isOpen={isVoidOpen}
  payment={selectedPayment}
  onClose={() => { isVoidOpen = false; }}
  onSuccess={(updated) => {
    showToast(`Pembayaran ${updated.payment_number} berhasil di-void.`);
    loadData();
  }}
/>

<APPaymentCancelModal
  isOpen={isCancelOpen}
  payment={selectedPayment}
  onClose={() => { isCancelOpen = false; }}
  onSuccess={(_, wasDraft) => {
    showToast(wasDraft ? 'Draf payment voucher berhasil dihapus.' : 'Payment voucher berhasil dibatalkan.');
    loadData();
  }}
/>

{#if toastMessage}
  <div
    class="fixed bottom-6 right-6 z-50 px-4 py-3 rounded-2xl shadow-lg text-xs font-semibold flex items-center gap-2 border {toastType === 'success'
      ? 'bg-[#e6f4ea] border-[#ceead6] text-[#137333] dark:bg-emerald-950 dark:border-emerald-800 dark:text-emerald-200'
      : 'bg-rose-50 border-rose-200 text-rose-700 dark:bg-rose-950 dark:border-rose-800 dark:text-rose-200'}"
  >
    {toastMessage}
  </div>
{/if}
