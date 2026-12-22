<script lang="ts">
  import { RefreshCw, AlertTriangle } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import SupplierLookupInput from '$lib/components/SupplierLookupInput.svelte';
  import { getPayableAging } from '$lib/api/finance/treasury';
  import type { PayableAgingRow } from '$lib/types/finance/treasury';
  import { formatCurrency, todayISO, toNum } from '../formatters';

  let asOfDate = $state(todayISO());
  let supplierFilter = $state('');
  let rows = $state<PayableAgingRow[]>([]);
  let isLoading = $state(false);
  let errorMessage = $state('');

  const totals = $derived.by(() => {
    return rows.reduce(
      (acc, r) => ({
        count: acc.count + (r.invoice_count || 0),
        notYetDue: acc.notYetDue + toNum(r.not_yet_due),
        d1to30: acc.d1to30 + toNum(r.days_1_to_30),
        d31to60: acc.d31to60 + toNum(r.days_31_to_60),
        d61to90: acc.d61to90 + toNum(r.days_61_to_90),
        over90: acc.over90 + toNum(r.over_90_days),
        total: acc.total + toNum(r.total_amount),
      }),
      { count: 0, notYetDue: 0, d1to30: 0, d31to60: 0, d61to90: 0, over90: 0, total: 0 }
    );
  });

  async function loadAging() {
    isLoading = true;
    errorMessage = '';
    try {
      const res = await getPayableAging({
        as_of_date: asOfDate || undefined,
        supplier_id: supplierFilter || undefined,
      });
      rows = res.rows || [];
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal memuat laporan umur hutang (AP Aging).';
    } finally {
      isLoading = false;
    }
  }

  $effect(() => {
    void asOfDate;
    void supplierFilter;
    loadAging();
  });
</script>

<div class="flex flex-col gap-3">
  <div class="flex flex-wrap items-center gap-2">
    <div class="flex items-center gap-2">
      <label for="aging-as-of" class="text-xs font-semibold text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">Posisi Per Tanggal:</label>
      <input
        id="aging-as-of"
        type="date"
        bind:value={asOfDate}
        class="h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden"
      />
    </div>
    <div class="w-full sm:w-72">
      <SupplierLookupInput
        placeholder="Filter pemasok / PBF..."
        bind:value={supplierFilter}
      />
    </div>
    <M3Button variant="tonal" size="sm" onclick={() => loadAging()} disabled={isLoading}>
      <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
      Muat Ulang
    </M3Button>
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
            <th class="px-4 py-3 text-left font-semibold">Pemasok / PBF</th>
            <th class="px-3 py-3 text-center font-semibold">Jml Faktur</th>
            <th class="px-3 py-3 text-right font-semibold">Belum Jatuh Tempo</th>
            <th class="px-3 py-3 text-right font-semibold">1–30 Hari</th>
            <th class="px-3 py-3 text-right font-semibold">31–60 Hari</th>
            <th class="px-3 py-3 text-right font-semibold">61–90 Hari</th>
            <th class="px-3 py-3 text-right font-semibold">&gt; 90 Hari</th>
            <th class="px-4 py-3 text-right font-semibold">Total Hutang</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
          {#if isLoading}
            <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775] dark:text-[#9aa0a6]">Menghitung umur hutang...</td></tr>
          {:else if rows.length === 0}
            <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775] dark:text-[#9aa0a6]">Tidak ada saldo hutang terbuka pada posisi tanggal ini.</td></tr>
          {:else}
            {#each rows as r (r.supplier_id)}
              <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/50">
                <td class="px-4 py-3">
                  <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{r.supplier_name}</div>
                  <div class="text-[10px] font-mono text-[#747775] dark:text-[#9aa0a6]">{r.supplier_code}</div>
                </td>
                <td class="px-3 py-3 text-center font-mono text-[#444746] dark:text-[#c4c7c5]">{r.invoice_count}</td>
                <td class="px-3 py-3 text-right font-mono text-emerald-700 dark:text-emerald-300 whitespace-nowrap">{formatCurrency(r.not_yet_due)}</td>
                <td class="px-3 py-3 text-right font-mono text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">{formatCurrency(r.days_1_to_30)}</td>
                <td class="px-3 py-3 text-right font-mono text-amber-700 dark:text-amber-300 whitespace-nowrap">{formatCurrency(r.days_31_to_60)}</td>
                <td class="px-3 py-3 text-right font-mono text-orange-700 dark:text-orange-300 whitespace-nowrap">{formatCurrency(r.days_61_to_90)}</td>
                <td class="px-3 py-3 text-right font-mono text-rose-700 dark:text-rose-300 whitespace-nowrap">{formatCurrency(r.over_90_days)}</td>
                <td class="px-4 py-3 text-right font-mono font-bold text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">{formatCurrency(r.total_amount)}</td>
              </tr>
            {/each}
          {/if}
        </tbody>
        {#if rows.length > 0}
          <tfoot class="bg-[#f0f4f9] dark:bg-[#28292a] font-bold border-t-2 border-[#e1e5ea] dark:border-[#3c4043]">
            <tr>
              <td class="px-4 py-3 text-[#1f1f1f] dark:text-[#e3e3e3]">TOTAL</td>
              <td class="px-3 py-3 text-center font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{totals.count}</td>
              <td class="px-3 py-3 text-right font-mono text-emerald-700 dark:text-emerald-300 whitespace-nowrap">{formatCurrency(totals.notYetDue)}</td>
              <td class="px-3 py-3 text-right font-mono text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">{formatCurrency(totals.d1to30)}</td>
              <td class="px-3 py-3 text-right font-mono text-amber-700 dark:text-amber-300 whitespace-nowrap">{formatCurrency(totals.d31to60)}</td>
              <td class="px-3 py-3 text-right font-mono text-orange-700 dark:text-orange-300 whitespace-nowrap">{formatCurrency(totals.d61to90)}</td>
              <td class="px-3 py-3 text-right font-mono text-rose-700 dark:text-rose-300 whitespace-nowrap">{formatCurrency(totals.over90)}</td>
              <td class="px-4 py-3 text-right font-mono text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">{formatCurrency(totals.total)}</td>
            </tr>
          </tfoot>
        {/if}
      </table>
    </div>
  </div>
</div>
