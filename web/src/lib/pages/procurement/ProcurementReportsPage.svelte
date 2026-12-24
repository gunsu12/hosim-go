<script lang="ts">
  import { onMount } from 'svelte';
  import { BarChart3, RefreshCw, Printer, AlertTriangle } from '@lucide/svelte';
  import { getProcurementReportSummary, listSuppliers } from '$lib/api/procurement';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import type { ProcurementReportSummary, SupplierRecord } from '$lib/types/procurement';

  const now = new Date();
  const firstDay = new Date(now.getFullYear(), now.getMonth(), 1).toISOString().slice(0, 10);
  const today = now.toISOString().slice(0, 10);

  let fromDate = $state(firstDay);
  let toDate = $state(today);
  let supplierId = $state('');
  let suppliers = $state<SupplierRecord[]>([]);
  let report = $state<ProcurementReportSummary | null>(null);
  let activeTab = $state<'supplier' | 'item' | 'returns'>('supplier');
  let isLoading = $state(false);
  let errorMsg = $state('');

  const supplierOptions = $derived([
    { value: '', label: 'Semua Pemasok / PBF' },
    ...suppliers.map((s) => ({ value: s.id, label: `${s.code} — ${s.name}` })),
  ]);

  function fmtIDR(v: string | number) {
    return new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(Number(v) || 0);
  }

  async function loadReport() {
    isLoading = true;
    errorMsg = '';
    try {
      report = await getProcurementReportSummary({
        from: fromDate,
        to: toDate,
        supplier_id: supplierId || undefined,
      });
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat laporan pengadaan';
    } finally {
      isLoading = false;
    }
  }

  onMount(async () => {
    try {
      const supRes = await listSuppliers({ limit: 200 });
      suppliers = supRes.data;
    } catch {
      // ignore
    }
    await loadReport();
  });
</script>

<div class="w-full h-full flex flex-col gap-4 p-4 sm:p-6">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-10 h-10 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/30 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center">
        <BarChart3 class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Laporan Ringkasan Pengadaan (P2P)</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Rekap PO, GRN, Tunai Langsung, Donasi, Retur, Nota Kredit, dan Hutang PBF</p>
      </div>
    </div>
    <div class="flex items-center gap-2 print:hidden">
      <M3Button variant="outlined" size="sm" onclick={() => window.print()}>
        <Printer class="w-4 h-4" /><span>Cetak</span>
      </M3Button>
    </div>
  </div>

  <!-- Single-Row Filter Bar -->
  <div class="flex flex-wrap items-center gap-2 print:hidden">
    <input type="date" bind:value={fromDate} class="h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs font-mono" />
    <span class="text-xs text-[#747775]">s/d</span>
    <input type="date" bind:value={toDate} class="h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs font-mono" />
    <div class="w-64">
      <M3Select id="rep-sup" options={supplierOptions} bind:value={supplierId} />
    </div>
    <M3Button size="sm" onclick={loadReport} disabled={isLoading}>
      <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" /><span>Tampilkan</span>
    </M3Button>
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4" /><span>{errorMsg}</span>
    </div>
  {/if}

  {#if report}
    <!-- KPI Cards -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
      <div class="p-3.5 rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
        <div class="text-[11px] text-[#747775]">PO Terbit ({report.kpi.po_issued_count})</div>
        <div class="text-base font-bold font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{fmtIDR(report.kpi.po_issued_total)}</div>
      </div>
      <div class="p-3.5 rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
        <div class="text-[11px] text-[#747775]">GRN PO ({report.kpi.grn_posted_count}) / Tunai</div>
        <div class="text-base font-bold font-mono text-emerald-700 dark:text-emerald-400">{fmtIDR(report.kpi.grn_posted_total)}</div>
        <div class="text-[10px] text-[#747775] font-mono">Tunai: {fmtIDR(report.kpi.direct_cash_total)} • Hibah: {fmtIDR(report.kpi.donation_total)}</div>
      </div>
      <div class="p-3.5 rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
        <div class="text-[11px] text-[#747775]">Retur ({report.kpi.return_posted_count}) / Refund</div>
        <div class="text-base font-bold font-mono text-amber-700 dark:text-amber-400">{fmtIDR(report.kpi.return_posted_total)}</div>
        <div class="text-[10px] text-[#747775] font-mono">Refund diterima: {fmtIDR(report.kpi.return_refunded_total)}</div>
      </div>
      <div class="p-3.5 rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
        <div class="text-[11px] text-[#747775]">Faktur ({report.kpi.invoice_posted_count}) / Sisa AP</div>
        <div class="text-base font-bold font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{fmtIDR(report.kpi.invoice_posted_total)}</div>
        <div class="text-[10px] text-[#747775] font-mono">Sisa Hutang: {fmtIDR(report.kpi.open_payable_total)}</div>
      </div>
    </div>

    <!-- Tabs -->
    <div class="flex items-center gap-1.5 print:hidden">
      {#each [['supplier', `Rekap Pemasok (${report.by_supplier.length})`], ['item', `Rekap Item & Harga (${report.by_item.length})`], ['returns', `Penyelesaian Retur (${report.returns_by_resolution.length})`]] as [key, label] (key)}
        <button
          type="button"
          class="px-3.5 h-8 rounded-full text-xs font-semibold cursor-pointer {activeTab === key ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f]' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
          onclick={() => (activeTab = key as 'supplier' | 'item' | 'returns')}
        >
          {label}
        </button>
      {/each}
    </div>

    <div class="flex-1 overflow-auto rounded-2xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]">
      {#if activeTab === 'supplier'}
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3.5 py-2.5">Pemasok</th>
              <th class="px-3.5 py-2.5 text-right">PO</th>
              <th class="px-3.5 py-2.5 text-right">GRN</th>
              <th class="px-3.5 py-2.5 text-right">Retur</th>
              <th class="px-3.5 py-2.5 text-right">Faktur</th>
              <th class="px-3.5 py-2.5 text-right">Nota Kredit</th>
              <th class="px-3.5 py-2.5 text-right">Sisa AP</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#if report.by_supplier.length === 0}
              <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Tidak ada transaksi pemasok pada periode ini.</td></tr>
            {:else}
              {#each report.by_supplier as s (s.supplier_id)}
                <tr>
                  <td class="px-3.5 py-2"><div class="font-semibold">{s.supplier_name}</div><div class="font-mono text-[10px] text-[#747775]">{s.supplier_code}</div></td>
                  <td class="px-3.5 py-2 text-right font-mono">{fmtIDR(s.po_total)} ({s.po_count})</td>
                  <td class="px-3.5 py-2 text-right font-mono">{fmtIDR(s.grn_total)} ({s.grn_count})</td>
                  <td class="px-3.5 py-2 text-right font-mono">{fmtIDR(s.return_total)}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-semibold">{fmtIDR(s.invoice_total)}</td>
                  <td class="px-3.5 py-2 text-right font-mono text-emerald-700 dark:text-emerald-400">{fmtIDR(s.credit_note_applied)}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{fmtIDR(s.open_payable_total)}</td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      {:else if activeTab === 'item'}
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3.5 py-2.5">Item</th>
              <th class="px-3.5 py-2.5 text-right">Qty (Base)</th>
              <th class="px-3.5 py-2.5 text-right">Total Beli</th>
              <th class="px-3.5 py-2.5 text-right">HPP Min</th>
              <th class="px-3.5 py-2.5 text-right">HPP Max</th>
              <th class="px-3.5 py-2.5 text-right">HPP Terakhir</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#if report.by_item.length === 0}
              <tr><td colspan="6" class="px-4 py-8 text-center text-[#747775]">Tidak ada penerimaan item pada periode ini.</td></tr>
            {:else}
              {#each report.by_item as it (it.item_id)}
                <tr>
                  <td class="px-3.5 py-2"><div class="font-semibold">{it.item_name}</div><div class="font-mono text-[10px] text-[#747775]">{it.item_code}</div></td>
                  <td class="px-3.5 py-2 text-right font-mono">{Number(it.total_base_qty)}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-semibold">{fmtIDR(it.total_amount)}</td>
                  <td class="px-3.5 py-2 text-right font-mono">{fmtIDR(it.min_unit_price)}</td>
                  <td class="px-3.5 py-2 text-right font-mono">{fmtIDR(it.max_unit_price)}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{fmtIDR(it.last_unit_price)}</td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      {:else}
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3.5 py-2.5">Mekanisme Penyelesaian</th>
              <th class="px-3.5 py-2.5 text-right">Jml Dokumen</th>
              <th class="px-3.5 py-2.5 text-right">Total Retur</th>
              <th class="px-3.5 py-2.5 text-right">Sudah Diselesaikan</th>
              <th class="px-3.5 py-2.5 text-right">Sisa Terbuka</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#if report.returns_by_resolution.length === 0}
              <tr><td colspan="5" class="px-4 py-8 text-center text-[#747775]">Tidak ada retur pembelian pada periode ini.</td></tr>
            {:else}
              {#each report.returns_by_resolution as rr (rr.resolution_type)}
                <tr>
                  <td class="px-3.5 py-2 font-semibold">{rr.resolution_type}</td>
                  <td class="px-3.5 py-2 text-right font-mono">{rr.document_count}</td>
                  <td class="px-3.5 py-2 text-right font-mono">{fmtIDR(rr.total_amount)}</td>
                  <td class="px-3.5 py-2 text-right font-mono text-emerald-700 dark:text-emerald-400">{fmtIDR(rr.settled_amount)}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-bold text-amber-700 dark:text-amber-400">{fmtIDR(rr.remaining_amount)}</td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      {/if}
    </div>
  {/if}
</div>
