<script lang="ts">
  import { CheckCircle2, AlertTriangle, Wallet, PlusCircle, TrendingUp, Scale } from '@lucide/svelte';
  import type { EquityChangesResponse } from '$lib/types/accounting/report';
  import {
    formatAccountingIDR,
    formatDateID,
    formatVariancePct,
  } from '../reportUtils';
  import ComparisonBadge from './ComparisonBadge.svelte';

  interface Props {
    data: EquityChangesResponse;
  }

  let { data }: Props = $props();
</script>

<div class="space-y-5">
  <!-- Equity Reconciliation Banner -->
  <div class="p-4 rounded-2xl border flex flex-col sm:flex-row sm:items-center justify-between gap-3 {data.is_reconciled
    ? 'bg-emerald-50/70 border-emerald-200 text-emerald-900 dark:bg-emerald-950/30 dark:border-emerald-800/60 dark:text-emerald-200'
    : 'bg-rose-50/80 border-rose-200 text-rose-900 dark:bg-rose-950/40 dark:border-rose-800/70 dark:text-rose-200'}"
  >
    <div class="flex items-start sm:items-center gap-3">
      {#if data.is_reconciled}
        <CheckCircle2 class="w-5 h-5 text-emerald-600 dark:text-emerald-400 shrink-0 mt-0.5 sm:mt-0" />
        <div>
          <p class="text-sm font-bold">Ekuitas Akhir Terekonsiliasi dengan Neraca</p>
          <p class="text-xs opacity-85">
            Saldo Akhir Ekuitas ({formatAccountingIDR(data.ending_equity)}) sama persis dengan Total Ekuitas pada Neraca ({formatAccountingIDR(data.balance_sheet_equity)}).
          </p>
        </div>
      {:else}
        <AlertTriangle class="w-5 h-5 text-rose-600 dark:text-rose-400 shrink-0 mt-0.5 sm:mt-0" />
        <div>
          <p class="text-sm font-bold">Selisih Rekonsiliasi Ekuitas Terdeteksi</p>
          <p class="text-xs opacity-90">
            Ekuitas Akhir <strong class="font-mono">{formatAccountingIDR(data.ending_equity)}</strong>
            vs Ekuitas Neraca <strong class="font-mono">{formatAccountingIDR(data.balance_sheet_equity)}</strong>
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

  <!-- KPI Cards -->
  <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Saldo Awal Ekuitas</span>
        <Wallet class="w-4 h-4 text-on-surface-variant shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.opening_equity)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Modal + laba ditahan awal</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.opening_equity} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Tambahan Modal</span>
        <PlusCircle class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.capital_additions)}
      </div>
      <span class="text-xs text-on-surface-variant">
        Prive / Dividen: <span class="font-mono text-rose-600 dark:text-rose-400">{formatAccountingIDR(data.drawings_or_dividends)}</span>
      </span>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Laba / (Rugi) Periode</span>
        <TrendingUp class="w-4 h-4 {data.net_income >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'} shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums {data.net_income >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}">
        {formatAccountingIDR(data.net_income)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Dari Laporan Laba Rugi</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.net_income} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-[#e8f0fe]/60 dark:bg-[#0842a0]/30 border border-[#d3e3fd] dark:border-[#0b57d0]/40 shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-[#041e49] dark:text-[#d3e3fd]">Saldo Akhir Ekuitas</span>
        <Scale class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-extrabold font-mono tabular-nums text-[#041e49] dark:text-[#d3e3fd]">
        {formatAccountingIDR(data.ending_equity)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-[#0b57d0] dark:text-[#a8c7fa]">
        <span>Cocok dengan Neraca</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.ending_equity} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>
  </div>

  <!-- Equity Waterfall Summary -->
  <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
    <div class="px-5 py-3.5 border-b border-outline-variant bg-surface-container-low">
      <h2 id="eq-summary-title" class="text-sm font-bold text-on-surface">
        Ringkasan Laporan Perubahan Ekuitas
      </h2>
      <p class="text-xs text-on-surface-variant">
        {#if data.start_date && data.end_date}
          Periode {formatDateID(data.start_date)} – {formatDateID(data.end_date)}
        {:else if data.period_key}
          Periode Fiskal {data.period_key}
        {:else}
          Seluruh Periode Akuntansi
        {/if}
        • Mata Uang {data.currency}
      </p>
    </div>

    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div tabindex="0" role="region" aria-labelledby="eq-summary-title" class="overflow-x-auto">
      <table class="w-full text-xs text-left border-separate border-spacing-0">
        <caption class="sr-only">Ringkasan Pergerakan Ekuitas</caption>
        <thead class="bg-surface-container text-on-surface-variant">
          <tr>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Komponen Pergerakan</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right w-48">Nominal ({data.currency})</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-outline-variant/60 text-on-surface">
          <tr class="hover:bg-surface-container-low/50">
            <td class="py-2.5 px-4 font-medium">Saldo Awal Ekuitas (Per Awal Periode)</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums font-semibold">{formatAccountingIDR(data.opening_equity)}</td>
          </tr>
          <tr class="hover:bg-surface-container-low/50">
            <td class="py-2.5 px-4">Ditambah: Tambahan Setoran Modal Pemilik / Yayasan</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums text-emerald-700 dark:text-emerald-400">
              {formatAccountingIDR(data.capital_additions)}
            </td>
          </tr>
          <tr class="hover:bg-surface-container-low/50">
            <td class="py-2.5 px-4">Ditambah / (Dikurangi): Laba / (Rugi) Bersih Periode Berjalan</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums {data.net_income >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}">
              {formatAccountingIDR(data.net_income)}
            </td>
          </tr>
          <tr class="hover:bg-surface-container-low/50">
            <td class="py-2.5 px-4">Dikurangi: Prive / Dividen / Distribusi Surplus</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums text-rose-600 dark:text-rose-400">
              {formatAccountingIDR(-data.drawings_or_dividends)}
            </td>
          </tr>
          <tr class="bg-[#e8f0fe]/80 dark:bg-[#0842a0]/40 font-extrabold text-[#041e49] dark:text-[#d3e3fd]">
            <td class="py-3.5 px-4 uppercase tracking-wide text-sm">Saldo Akhir Ekuitas</td>
            <td class="py-3.5 px-4 text-right font-mono tabular-nums text-base">
              {formatAccountingIDR(data.ending_equity)}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <!-- Per-Account Equity Breakdown -->
  <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
    <div class="px-5 py-3 border-b border-outline-variant bg-surface-container-low">
      <h3 id="eq-detail-title" class="text-xs font-bold uppercase tracking-wider text-on-surface">
        Rincian Mutasi per Akun Ekuitas
      </h3>
    </div>

    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div tabindex="0" role="region" aria-labelledby="eq-detail-title" class="overflow-x-auto">
      <table class="w-full text-xs text-left border-separate border-spacing-0">
        <caption class="sr-only">Rincian per Komponen Ekuitas</caption>
        <thead class="bg-surface-container text-on-surface-variant">
          <tr>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant w-28">Kode</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Komponen Ekuitas</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Saldo Awal</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Penambahan</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Pengurangan</th>
            <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Saldo Akhir</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-outline-variant/60 text-on-surface">
          {#each data.items as item}
            {@const isSys = item.code === 'SYS_CURRENT_EARNINGS'}
            <tr class="{isSys ? 'bg-indigo-50/50 dark:bg-indigo-950/30 font-semibold' : 'hover:bg-surface-container-low/50'}">
              <td class="py-2.5 px-4 font-mono {isSys ? 'text-[#0b57d0] dark:text-[#a8c7fa]' : 'text-on-surface-variant'}">
                {isSys ? 'SYS' : item.code}
              </td>
              <td class="py-2.5 px-4 flex items-center gap-2">
                <span>{item.name}</span>
                {#if isSys}
                  <span class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-[#d3e3fd] text-[#041e49] dark:bg-[#0842a0] dark:text-[#d3e3fd]">
                    LABA BERJALAN
                  </span>
                {/if}
              </td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(item.opening_balance)}</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums text-emerald-700 dark:text-emerald-400">
                {formatAccountingIDR(item.additions)}
              </td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums text-rose-600 dark:text-rose-400">
                {formatAccountingIDR(item.deductions)}
              </td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums font-bold">{formatAccountingIDR(item.ending_balance)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <!-- Comparison Table -->
  {#if data.comparison}
    {@const comp = data.comparison}
    <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
      <div class="px-5 py-3 border-b border-outline-variant bg-surface-container-low">
        <h3 id="eq-comp-title" class="text-xs font-bold uppercase tracking-wider text-on-surface">
          Komparasi Perubahan Ekuitas ({data.period_key || 'Berjalan'} vs {comp.period_key})
        </h3>
      </div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div tabindex="0" role="region" aria-labelledby="eq-comp-title" class="overflow-x-auto">
        <table class="w-full text-xs text-left border-separate border-spacing-0">
          <thead class="bg-surface-container text-on-surface-variant">
            <tr>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Pos Ekuitas</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Berjalan</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">{comp.period_key}</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Selisih (Rp)</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Perubahan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-outline-variant/60">
            {#each [
              { label: 'Saldo Awal Ekuitas', m: comp.opening_equity },
              { label: 'Laba / (Rugi) Bersih', m: comp.net_income },
              { label: 'Saldo Akhir Ekuitas', m: comp.ending_equity },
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
