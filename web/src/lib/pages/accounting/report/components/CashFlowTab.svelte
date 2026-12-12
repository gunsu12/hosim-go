<script lang="ts">
  import { CheckCircle2, AlertTriangle, Wallet, ArrowRightLeft, TrendingUp, Building2 } from '@lucide/svelte';
  import type { CashFlowResponse } from '$lib/types/accounting/report';
  import {
    formatAccountingIDR,
    formatDateID,
    formatVariancePct,
  } from '../reportUtils';
  import ComparisonBadge from './ComparisonBadge.svelte';

  interface Props {
    data: CashFlowResponse;
  }

  let { data }: Props = $props();
</script>

<div class="space-y-5">
  <!-- Cash Reconciliation Banner -->
  <div class="p-4 rounded-2xl border flex flex-col sm:flex-row sm:items-center justify-between gap-3 {data.is_reconciled
    ? 'bg-emerald-50/70 border-emerald-200 text-emerald-900 dark:bg-emerald-950/30 dark:border-emerald-800/60 dark:text-emerald-200'
    : 'bg-rose-50/80 border-rose-200 text-rose-900 dark:bg-rose-950/40 dark:border-rose-800/70 dark:text-rose-200'}"
  >
    <div class="flex items-start sm:items-center gap-3">
      {#if data.is_reconciled}
        <CheckCircle2 class="w-5 h-5 text-emerald-600 dark:text-emerald-400 shrink-0 mt-0.5 sm:mt-0" />
        <div>
          <p class="text-sm font-bold">Arus Kas Terekonsiliasi dengan Akun Kas &amp; Bank</p>
          <p class="text-xs opacity-85">
            Kas Awal + Perubahan Kas Bersih cocok 100% dengan saldo aktual akun treasury ({formatAccountingIDR(data.actual_ending_cash)}).
          </p>
        </div>
      {:else}
        <AlertTriangle class="w-5 h-5 text-rose-600 dark:text-rose-400 shrink-0 mt-0.5 sm:mt-0" />
        <div>
          <p class="text-sm font-bold">Selisih Rekonsiliasi Arus Kas Terdeteksi</p>
          <p class="text-xs opacity-90">
            Kas Akhir terhitung <strong class="font-mono">{formatAccountingIDR(data.ending_cash_balance)}</strong>
            vs saldo aktual treasury <strong class="font-mono">{formatAccountingIDR(data.actual_ending_cash)}</strong>
            (Selisih: <strong class="font-mono">{formatAccountingIDR(data.discrepancy)}</strong>).
          </p>
        </div>
      {/if}
    </div>
    <span class="px-3 py-1 rounded-full text-xs font-mono font-bold self-start sm:self-auto {data.is_reconciled
      ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/60 dark:text-emerald-200'
      : 'bg-rose-100 text-rose-800 dark:bg-rose-900/60 dark:text-rose-200'}"
    >
      Selisih: {formatAccountingIDR(data.discrepancy)}
    </span>
  </div>

  <!-- KPI Summary -->
  <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Kas Awal Periode</span>
        <Wallet class="w-4 h-4 text-on-surface-variant shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.opening_cash_balance)}
      </div>
      <span class="text-xs text-on-surface-variant">Saldo gabungan akun treasury</span>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Arus Kas Operasi (Neto)</span>
        <ArrowRightLeft class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums {data.operating.net >= 0 ? 'text-on-surface' : 'text-rose-600 dark:text-rose-400'}">
        {formatAccountingIDR(data.operating.net)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Masuk: <span class="font-mono">{formatAccountingIDR(data.operating.inflow)}</span></span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.operating_net} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Perubahan Kas Bersih</span>
        <TrendingUp class="w-4 h-4 {data.net_cash_change >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'} shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums {data.net_cash_change >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}">
        {formatAccountingIDR(data.net_cash_change)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Operasi + Investasi + Pendanaan</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.net_cash_change} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-[#e8f0fe]/60 dark:bg-[#0842a0]/30 border border-[#d3e3fd] dark:border-[#0b57d0]/40 shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-[#041e49] dark:text-[#d3e3fd]">Kas Akhir Periode</span>
        <Building2 class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-extrabold font-mono tabular-nums text-[#041e49] dark:text-[#d3e3fd]">
        {formatAccountingIDR(data.ending_cash_balance)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-[#0b57d0] dark:text-[#a8c7fa]">
        <span>{data.treasury_accounts.length} akun kas/bank</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.ending_cash_balance} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>
  </div>

  <!-- Cash Flow Activities Table -->
  <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
    <div class="px-5 py-3.5 border-b border-outline-variant bg-surface-container-low">
      <h2 id="cf-table-title" class="text-sm font-bold text-on-surface">
        Laporan Arus Kas (Statement of Cash Flows)
      </h2>
      <p class="text-xs text-on-surface-variant">
        {#if data.start_date && data.end_date}
          Periode {formatDateID(data.start_date)} – {formatDateID(data.end_date)}
        {:else if data.period_key}
          Periode Fiskal {data.period_key}
        {:else}
          Seluruh Periode Akuntansi
        {/if}
        • Metode Langsung Pergerakan Akun Treasury ({data.currency})
      </p>
    </div>

    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div tabindex="0" role="region" aria-labelledby="cf-table-title" class="overflow-x-auto max-h-[600px]">
      <table class="w-full border-separate border-spacing-0 text-left text-xs">
        <caption class="sr-only">Rincian Arus Kas per Aktivitas</caption>
        <thead class="sticky top-0 z-10 bg-surface-container text-on-surface-variant">
          <tr>
            <th scope="col" class="py-3 px-4 font-semibold uppercase tracking-wider border-b border-outline-variant w-28">Kode</th>
            <th scope="col" class="py-3 px-4 font-semibold uppercase tracking-wider border-b border-outline-variant">Aktivitas &amp; Akun Lawan</th>
            <th scope="col" class="py-3 px-4 font-semibold uppercase tracking-wider border-b border-outline-variant text-right w-48">Arus Kas ({data.currency})</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-outline-variant/60 text-on-surface">
          {#each [
            { title: '1. Aktivitas Operasi (Operating Activities)', sec: data.operating },
            { title: '2. Aktivitas Investasi (Investing Activities)', sec: data.investing },
            { title: '3. Aktivitas Pendanaan (Financing Activities)', sec: data.financing },
          ] as group}
            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2.5 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                {group.title}
              </td>
            </tr>
            {#if group.sec.items.length === 0}
              <tr>
                <td colspan="3" class="py-3 px-6 text-on-surface-variant italic">
                  Tidak ada mutasi kas pada kelompok aktivitas ini.
                </td>
              </tr>
            {:else}
              {#each group.sec.items as item}
                <tr class="hover:bg-surface-container-low/60">
                  <td class="py-2 px-4 font-mono text-on-surface-variant">{item.code}</td>
                  <td class="py-2 px-4">{item.name}</td>
                  <td class="py-2 px-4 text-right font-mono tabular-nums {item.amount >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}">
                    {formatAccountingIDR(item.amount)}
                  </td>
                </tr>
              {/each}
            {/if}
            <tr class="bg-surface-container font-bold">
              <td colspan="2" class="py-2.5 px-4">
                Arus Kas Neto {group.title.replace(/^\d+\.\s*/, '')}
              </td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">
                {formatAccountingIDR(group.sec.net)}
              </td>
            </tr>
          {/each}

          <!-- Reconciliation Rows -->
          <tr class="bg-surface-container-low font-semibold">
            <td colspan="2" class="py-2.5 px-4">Kenaikan / (Penurunan) Kas Bersih</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(data.net_cash_change)}</td>
          </tr>
          <tr class="bg-surface-container-low font-semibold">
            <td colspan="2" class="py-2.5 px-4">Saldo Kas &amp; Setara Kas Awal Periode</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(data.opening_cash_balance)}</td>
          </tr>
          <tr class="bg-[#e8f0fe]/80 dark:bg-[#0842a0]/40 font-extrabold text-[#041e49] dark:text-[#d3e3fd]">
            <td colspan="2" class="py-3.5 px-4 uppercase tracking-wide text-sm">Saldo Kas &amp; Setara Kas Akhir Periode</td>
            <td class="py-3.5 px-4 text-right font-mono tabular-nums text-base">
              {formatAccountingIDR(data.ending_cash_balance)}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <!-- Treasury Accounts Breakdown -->
  <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
    <div class="px-5 py-3 border-b border-outline-variant bg-surface-container-low">
      <h3 id="cf-treasury-title" class="text-xs font-bold uppercase tracking-wider text-on-surface">
        Rincian Saldo per Akun Kas &amp; Bank (Treasury)
      </h3>
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div tabindex="0" role="region" aria-labelledby="cf-treasury-title" class="overflow-x-auto">
      <table class="w-full text-xs text-left border-separate border-spacing-0">
        <caption class="sr-only">Rincian Saldo Akun Treasury</caption>
        <thead class="bg-surface-container text-on-surface-variant">
          <tr>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant w-28">Kode</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Akun Kas / Bank</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Saldo Awal</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Mutasi Bersih</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Saldo Akhir</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-outline-variant/60 text-on-surface">
          {#if data.treasury_accounts.length === 0}
            <tr>
              <td colspan="5" class="py-4 px-6 text-on-surface-variant italic">Belum ada akun treasury terdaftar.</td>
            </tr>
          {:else}
            {#each data.treasury_accounts as acc}
              <tr class="hover:bg-surface-container-low/50">
                <td class="py-2.5 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                <td class="py-2.5 px-4 font-medium">{acc.name}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(acc.opening_balance)}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums {acc.net_change >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}">
                  {formatAccountingIDR(acc.net_change)}
                </td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums font-bold">{formatAccountingIDR(acc.ending_balance)}</td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
  </div>

  <!-- Comparison Table -->
  {#if data.comparison}
    {@const comp = data.comparison}
    <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
      <div class="px-5 py-3 border-b border-outline-variant bg-surface-container-low">
        <h3 id="cf-comp-title" class="text-xs font-bold uppercase tracking-wider text-on-surface">
          Komparasi Arus Kas ({data.period_key || 'Berjalan'} vs {comp.period_key})
        </h3>
      </div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div tabindex="0" role="region" aria-labelledby="cf-comp-title" class="overflow-x-auto">
        <table class="w-full text-xs text-left border-separate border-spacing-0">
          <thead class="bg-surface-container text-on-surface-variant">
            <tr>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Pos Arus Kas</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Berjalan</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">{comp.period_key}</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Selisih (Rp)</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Perubahan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-outline-variant/60">
            {#each [
              { label: 'Arus Kas Operasi Neto', m: comp.operating_net },
              { label: 'Arus Kas Investasi Neto', m: comp.investing_net },
              { label: 'Arus Kas Pendanaan Neto', m: comp.financing_net },
              { label: 'Perubahan Kas Bersih', m: comp.net_cash_change },
              { label: 'Kas Akhir Periode', m: comp.ending_cash_balance },
            ] as row}
              <tr class="hover:bg-surface-container-low/50">
                <td class="py-2.5 px-4 font-medium text-on-surface">{row.label}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(row.m.current)}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface-variant">{formatAccountingIDR(row.m.previous)}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(row.m.variance)}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums font-semibold">{formatVariancePct(row.m.variance_pct)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>
