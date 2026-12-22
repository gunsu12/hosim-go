<script lang="ts">
  import { CalendarClock, Wallet, AlertTriangle, CheckCircle2, Clock } from '@lucide/svelte';
  import { getPayableSummary } from '$lib/api/finance/treasury';
  import type { PayableSummaryResponse, PrefillPaymentPayload } from '$lib/types/finance/treasury';
  import OpenPayablesTab from './components/OpenPayablesTab.svelte';
  import APAgingTab from './components/APAgingTab.svelte';
  import APPaymentFormModal from './components/APPaymentFormModal.svelte';
  import { formatCurrency } from './formatters';

  let activeTab = $state<'OPEN' | 'AGING'>('OPEN');
  let summary = $state<PayableSummaryResponse | null>(null);
  let refreshSignal = $state(0);

  let isFormOpen = $state(false);
  let prefillPayload = $state<PrefillPaymentPayload | null>(null);

  let toastMessage = $state<string | null>(null);
  let toastType = $state<'success' | 'error'>('success');

  function showToast(msg: string, type: 'success' | 'error' = 'success') {
    toastMessage = msg;
    toastType = type;
    setTimeout(() => { toastMessage = null; }, 3500);
  }

  async function loadSummary() {
    try {
      summary = await getPayableSummary();
    } catch {
      summary = null;
    }
  }

  $effect(() => {
    void refreshSignal;
    loadSummary();
  });

  function handleCreatePayment(prefill: PrefillPaymentPayload) {
    prefillPayload = prefill;
    isFormOpen = true;
  }
</script>

<div class="flex flex-col gap-5">
  <!-- Header -->
  <div>
    <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3] tracking-tight">Hutang Pemasok &amp; AP Aging</h1>
    <p class="text-xs text-[#747775] dark:text-[#9aa0a6] mt-0.5">
      Pantau saldo faktur PBF terbuka, reservasi voucher aktif, serta analisis umur hutang usaha per pemasok.
    </p>
  </div>

  <!-- 5 KPI Cards -->
  <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
    <div class="p-4 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#3c4043] flex flex-col gap-1">
      <div class="flex items-center justify-between text-xs text-[#747775] dark:text-[#9aa0a6]">
        <span>Total Hutang Terbuka</span>
        <Wallet class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa]" />
      </div>
      <div class="font-mono font-bold text-base text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(summary?.total_open_payable)}</div>
      <div class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">{summary?.open_invoice_count ?? 0} faktur aktif</div>
    </div>

    <div class="p-4 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#3c4043] flex flex-col gap-1">
      <div class="flex items-center justify-between text-xs text-[#747775] dark:text-[#9aa0a6]">
        <span>Jatuh Tempo Hari Ini</span>
        <Clock class="w-4 h-4 text-amber-600 dark:text-amber-400" />
      </div>
      <div class="font-mono font-bold text-base text-amber-700 dark:text-amber-300">{formatCurrency(summary?.due_today)}</div>
    </div>

    <div class="p-4 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#3c4043] flex flex-col gap-1">
      <div class="flex items-center justify-between text-xs text-[#747775] dark:text-[#9aa0a6]">
        <span>Jatuh Tempo 7 Hari</span>
        <CalendarClock class="w-4 h-4 text-blue-600 dark:text-blue-400" />
      </div>
      <div class="font-mono font-bold text-base text-blue-700 dark:text-blue-300">{formatCurrency(summary?.due_this_week)}</div>
    </div>

    <div class="p-4 rounded-2xl bg-rose-50/70 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900 flex flex-col gap-1">
      <div class="flex items-center justify-between text-xs text-rose-700 dark:text-rose-300">
        <span>Lewat Jatuh Tempo</span>
        <AlertTriangle class="w-4 h-4" />
      </div>
      <div class="font-mono font-bold text-base text-rose-700 dark:text-rose-300">{formatCurrency(summary?.total_overdue)}</div>
    </div>

    <div class="p-4 rounded-2xl bg-emerald-50/70 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900 flex flex-col gap-1">
      <div class="flex items-center justify-between text-xs text-emerald-700 dark:text-emerald-300">
        <span>Dibayar Bulan Ini</span>
        <CheckCircle2 class="w-4 h-4" />
      </div>
      <div class="font-mono font-bold text-base text-emerald-700 dark:text-emerald-300">{formatCurrency(summary?.total_paid_this_month)}</div>
    </div>
  </div>

  <!-- Tabs -->
  <div class="flex items-center gap-2 border-b border-[#e1e5ea] dark:border-[#3c4043]">
    <button
      type="button"
      onclick={() => activeTab = 'OPEN'}
      class="px-4 py-2.5 text-xs font-semibold border-b-2 transition-colors cursor-pointer {activeTab === 'OPEN' ? 'border-[#0b57d0] text-[#0b57d0] dark:border-[#a8c7fa] dark:text-[#a8c7fa]' : 'border-transparent text-[#747775] dark:text-[#9aa0a6] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3]'}"
    >
      Daftar Faktur Terbuka
    </button>
    <button
      type="button"
      onclick={() => activeTab = 'AGING'}
      class="px-4 py-2.5 text-xs font-semibold border-b-2 transition-colors cursor-pointer {activeTab === 'AGING' ? 'border-[#0b57d0] text-[#0b57d0] dark:border-[#a8c7fa] dark:text-[#a8c7fa]' : 'border-transparent text-[#747775] dark:text-[#9aa0a6] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3]'}"
    >
      Rekap AP Aging per Pemasok
    </button>
  </div>

  {#if activeTab === 'OPEN'}
    <OpenPayablesTab onCreatePayment={handleCreatePayment} {refreshSignal} />
  {:else}
    <APAgingTab />
  {/if}
</div>

<APPaymentFormModal
  isOpen={isFormOpen}
  mode="CREATE"
  prefill={prefillPayload}
  onClose={() => {
    isFormOpen = false;
    prefillPayload = null;
  }}
  onSuccess={(saved) => {
    refreshSignal++;
    showToast(`Draf Payment Voucher ${saved.payment_number} berhasil dibuat.`);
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
