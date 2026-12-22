<script lang="ts">
  import { Receipt, RefreshCw, AlertTriangle } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import SupplierLookupInput from '$lib/components/SupplierLookupInput.svelte';
  import { auth } from '$lib/stores/auth.svelte';
  import { listOpenPayables } from '$lib/api/finance/treasury';
  import type { OpenPayableRecord, PrefillPaymentPayload } from '$lib/types/finance/treasury';
  import { formatCurrency, formatDate, todayISO, toNum } from '../formatters';

  interface Props {
    onCreatePayment: (prefill: PrefillPaymentPayload) => void;
    refreshSignal?: number;
  }

  let { onCreatePayment, refreshSignal = 0 }: Props = $props();

  let items = $state<OpenPayableRecord[]>([]);
  let totalItems = $state(0);
  let page = $state(1);
  let limit = $state(20);
  let isLoading = $state(false);
  let errorMessage = $state('');

  let supplierFilter = $state('');
  let overdueFilter = $state('ALL');
  let selectedIds = $state<string[]>([]);

  const selectedRecords = $derived(items.filter((i) => selectedIds.includes(i.invoice_id)));
  const selectedSupplierId = $derived(selectedRecords.length > 0 ? selectedRecords[0].supplier_id : null);
  const selectedTotal = $derived(
    selectedRecords.reduce((s, r) => s + toNum(r.available_to_allocate), 0)
  );
  const totalPages = $derived(Math.max(1, Math.ceil(totalItems / limit)));

  async function loadData() {
    isLoading = true;
    errorMessage = '';
    try {
      const res = await listOpenPayables({
        supplier_id: supplierFilter || undefined,
        only_overdue: overdueFilter === 'OVERDUE',
        page,
        limit,
      });
      items = res.data;
      totalItems = res.meta.total_items;
      // Bersihkan pilihan yang tidak lagi muncul
      const visible = new Set(items.map((i) => i.invoice_id));
      selectedIds = selectedIds.filter((id) => visible.has(id));
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal memuat daftar faktur hutang terbuka.';
    } finally {
      isLoading = false;
    }
  }

  $effect(() => {
    void refreshSignal;
    void supplierFilter;
    void overdueFilter;
    void page;
    void limit;
    loadData();
  });

  function toggleRow(rec: OpenPayableRecord) {
    if (selectedIds.includes(rec.invoice_id)) {
      selectedIds = selectedIds.filter((id) => id !== rec.invoice_id);
      return;
    }
    if (selectedSupplierId && selectedSupplierId !== rec.supplier_id) {
      // Hanya izinkan 1 pemasok per Payment Voucher
      selectedIds = [rec.invoice_id];
      return;
    }
    selectedIds = [...selectedIds, rec.invoice_id];
  }

  function handleQuickCreate() {
    if (!selectedSupplierId || selectedRecords.length === 0) return;
    onCreatePayment({ supplierId: selectedSupplierId, invoices: selectedRecords });
  }
</script>

<div class="flex flex-col gap-3">
  <!-- Single-Row Filter Bar -->
  <div class="flex flex-wrap items-center gap-2">
    <div class="w-full sm:w-72">
      <SupplierLookupInput
        placeholder="Filter pemasok / PBF..."
        bind:value={supplierFilter}
        onChange={() => { page = 1; }}
      />
    </div>
    <div class="w-full sm:w-44">
      <M3Select
        size="sm"
        options={[
          { value: 'ALL', label: 'Semua Jatuh Tempo' },
          { value: 'OVERDUE', label: 'Lewat Jatuh Tempo' },
        ]}
        bind:value={overdueFilter}
        onchange={() => { page = 1; }}
      />
    </div>
    <M3Button variant="tonal" size="sm" onclick={() => loadData()} disabled={isLoading}>
      <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
      Muat Ulang
    </M3Button>

    <div class="ml-auto flex items-center gap-2 text-xs text-[#747775] dark:text-[#9aa0a6]">
      <span>{totalItems} faktur terbuka</span>
      {#if selectedRecords.length > 0 && auth.hasPermission('finance:payment:create')}
        <M3Button variant="filled" size="sm" onclick={handleQuickCreate}>
          <Receipt class="w-3.5 h-3.5" />
          Buat Pembayaran ({selectedRecords.length} · {formatCurrency(selectedTotal)})
        </M3Button>
      {/if}
    </div>
  </div>

  {#if errorMessage}
    <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMessage}</span>
    </div>
  {/if}

  <div class="rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] overflow-hidden bg-white dark:bg-[#1e1f20]">
    <div class="overflow-x-auto">
      <table class="w-full text-xs">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] border-b border-[#e1e5ea] dark:border-[#3c4043]">
          <tr>
            <th class="px-3 py-3 text-left w-10"></th>
            <th class="px-3 py-3 text-left font-semibold">No. Faktur</th>
            <th class="px-3 py-3 text-left font-semibold">Pemasok / PBF</th>
            <th class="px-3 py-3 text-left font-semibold">Tgl Faktur</th>
            <th class="px-3 py-3 text-left font-semibold">Jatuh Tempo</th>
            <th class="px-3 py-3 text-right font-semibold">Total Faktur</th>
            <th class="px-3 py-3 text-right font-semibold">Sisa Hutang</th>
            <th class="px-3 py-3 text-right font-semibold">Sedang Diajukan/Disetujui</th>
            <th class="px-3 py-3 text-right font-semibold">Sisa Tersedia</th>
            <th class="px-3 py-3 text-center font-semibold">Status</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
          {#if isLoading}
            <tr><td colspan="10" class="px-4 py-10 text-center text-[#747775] dark:text-[#9aa0a6]">Memuat daftar hutang terbuka...</td></tr>
          {:else if items.length === 0}
            <tr><td colspan="10" class="px-4 py-10 text-center text-[#747775] dark:text-[#9aa0a6]">Tidak ada faktur hutang terbuka.</td></tr>
          {:else}
            {#each items as rec (rec.invoice_id)}
              {@const isChecked = selectedIds.includes(rec.invoice_id)}
              {@const isOverdue = rec.due_date < todayISO()}
              {@const hasPending = toNum(rec.pending_allocated_amount) > 0}
              <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/50 transition-colors {isChecked ? 'bg-[#e8f0fe]/40 dark:bg-[#0842a0]/20' : ''}">
                <td class="px-3 py-2.5">
                  <button
                    type="button"
                    onclick={() => toggleRow(rec)}
                    disabled={toNum(rec.available_to_allocate) <= 0}
                    class="w-5 h-5 rounded-md border flex items-center justify-center cursor-pointer transition-colors disabled:opacity-30 {isChecked ? 'bg-[#0b57d0] border-[#0b57d0] text-white' : 'border-[#b0b8c4] dark:border-[#5f6368] bg-white dark:bg-[#1e1f20]'}"
                    aria-label="Pilih faktur {rec.invoice_number}"
                  >
                    {#if isChecked}<span class="text-[11px] font-bold">✓</span>{/if}
                  </button>
                </td>
                <td class="px-3 py-2.5 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">{rec.invoice_number}</td>
                <td class="px-3 py-2.5">
                  <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{rec.supplier_name}</div>
                  <div class="text-[10px] font-mono text-[#747775] dark:text-[#9aa0a6]">{rec.supplier_code} · COA {rec.payable_coa_code}</div>
                </td>
                <td class="px-3 py-2.5 text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">{formatDate(rec.invoice_date)}</td>
                <td class="px-3 py-2.5 whitespace-nowrap {isOverdue ? 'text-rose-600 dark:text-rose-400 font-bold' : 'text-[#444746] dark:text-[#c4c7c5]'}">
                  {formatDate(rec.due_date)}
                  {#if isOverdue}<span class="ml-1 text-[10px] px-1.5 py-0.2 rounded bg-rose-100 dark:bg-rose-950/60">Overdue</span>{/if}
                </td>
                <td class="px-3 py-2.5 text-right font-mono text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">
                  <div>{formatCurrency(rec.total_amount)}</div>
                  {#if toNum(rec.credit_note_amount) > 0}
                    <div class="text-[10px] text-emerald-700 dark:text-emerald-400 font-semibold">
                      CN: -{formatCurrency(rec.credit_note_amount)}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2.5 text-right font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">{formatCurrency(rec.remaining_amount)}</td>
                <td class="px-3 py-2.5 text-right font-mono whitespace-nowrap {hasPending ? 'text-amber-600 dark:text-amber-400 font-semibold' : 'text-[#747775] dark:text-[#9aa0a6]'}">
                  {formatCurrency(rec.pending_allocated_amount)}
                </td>
                <td class="px-3 py-2.5 text-right font-mono font-bold text-emerald-700 dark:text-emerald-300 whitespace-nowrap">{formatCurrency(rec.available_to_allocate)}</td>
                <td class="px-3 py-2.5 text-center whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded-full text-[10px] font-semibold border {rec.payment_status === 'PARTIALLY_PAID' ? 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800/60' : 'bg-slate-100 text-slate-700 border-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:border-slate-700'}">
                    {rec.payment_status === 'PARTIALLY_PAID' ? 'Sebagian' : 'Belum Lunas'}
                  </span>
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
  </div>

  {#if totalPages > 1}
    <div class="flex items-center justify-between text-xs text-[#747775] dark:text-[#9aa0a6]">
      <span>Halaman {page} dari {totalPages}</span>
      <div class="flex gap-1.5">
        <M3Button variant="outlined" size="sm" disabled={page <= 1} onclick={() => { page--; }}>Sebelumnya</M3Button>
        <M3Button variant="outlined" size="sm" disabled={page >= totalPages} onclick={() => { page++; }}>Berikutnya</M3Button>
      </div>
    </div>
  {/if}
</div>
