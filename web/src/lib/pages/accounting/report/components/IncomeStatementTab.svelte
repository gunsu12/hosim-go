<script lang="ts">
  import { TrendingUp, Layers, Scale, Wallet } from '@lucide/svelte';
  import type { IncomeStatementResponse } from '$lib/types/accounting/report';
  import {
    formatAccountingIDR,
    formatPercent,
    formatVariancePct,
    formatDateID,
  } from '../reportUtils';
  import ComparisonBadge from './ComparisonBadge.svelte';

  interface Props {
    data: IncomeStatementResponse;
  }

  let { data }: Props = $props();

  let grossMargin = $derived(
    data.revenues.total_revenue > 0
      ? (data.gross_profit / data.revenues.total_revenue) * 100
      : 0
  );

  let netMargin = $derived(
    data.revenues.total_revenue > 0
      ? (data.net_income / data.revenues.total_revenue) * 100
      : 0
  );
</script>

<div class="space-y-5">
  <!-- KPI Summary Row -->
  <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">
          Total Pendapatan
        </span>
        <TrendingUp class="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.revenues.total_revenue)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Pendapatan operasional bersih</span>
        {#if data.comparison}
          <ComparisonBadge
            metric={data.comparison.total_revenue}
            comparePeriod={data.comparison.period_key}
          />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">
          Laba Kotor
        </span>
        <Layers class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.gross_profit)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Margin Kotor: <strong class="font-mono text-on-surface">{formatPercent(grossMargin)}</strong></span>
        {#if data.comparison}
          <ComparisonBadge
            metric={data.comparison.gross_profit}
            comparePeriod={data.comparison.period_key}
          />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">
          Laba Operasional (EBIT)
        </span>
        <Scale class="w-4 h-4 text-amber-600 dark:text-amber-400 shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.operating_income)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Total Beban: <span class="font-mono">{formatAccountingIDR(data.operating_expenses.total_expenses)}</span></span>
        {#if data.comparison}
          <ComparisonBadge
            metric={data.comparison.operating_income}
            comparePeriod={data.comparison.period_key}
          />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl border shadow-xs flex flex-col justify-between gap-2 {data.net_income >= 0
      ? 'bg-emerald-50/70 border-emerald-200 dark:bg-emerald-950/30 dark:border-emerald-800/60'
      : 'bg-rose-50/70 border-rose-200 dark:bg-rose-950/30 dark:border-rose-800/60'}"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider {data.net_income >= 0
          ? 'text-emerald-800 dark:text-emerald-300'
          : 'text-rose-800 dark:text-rose-300'}"
        >
          {data.net_income >= 0 ? 'Laba Bersih' : 'Rugi Bersih'}
        </span>
        <Wallet class="w-4 h-4 {data.net_income >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'} shrink-0" />
      </div>
      <div class="text-xl font-extrabold font-mono tabular-nums {data.net_income >= 0
        ? 'text-emerald-900 dark:text-emerald-200'
        : 'text-rose-900 dark:text-rose-200'}"
      >
        {formatAccountingIDR(data.net_income)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs {data.net_income >= 0
        ? 'text-emerald-700 dark:text-emerald-300/90'
        : 'text-rose-700 dark:text-rose-300/90'}"
      >
        <span>Net Margin: <strong class="font-mono">{formatPercent(netMargin)}</strong></span>
        {#if data.comparison}
          <ComparisonBadge
            metric={data.comparison.net_income}
            comparePeriod={data.comparison.period_key}
          />
        {/if}
      </div>
    </div>
  </div>

  <!-- Main Income Statement Table -->
  <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
    <div class="px-5 py-3.5 border-b border-outline-variant bg-surface-container-low flex flex-wrap items-center justify-between gap-2">
      <div>
        <h2 id="is-table-title" class="text-sm font-bold text-on-surface">
          Laporan Laba Rugi (Statement of Profit and Loss)
        </h2>
        <p class="text-xs text-on-surface-variant">
          {#if data.start_date && data.end_date}
            Periode {formatDateID(data.start_date)} – {formatDateID(data.end_date)}
          {:else if data.period_key}
            Periode Fiskal {data.period_key}
          {:else}
            Seluruh Periode Akuntansi
          {/if}
          • Kedalaman Level {data.level} • Mata Uang {data.currency}
        </p>
      </div>
      {#if data.comparison}
        <span class="text-xs px-2.5 py-1 rounded-full bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0842a0]/40 dark:text-[#a8c7fa] font-medium">
          Pembanding: {data.comparison.period_key}
        </span>
      {/if}
    </div>

    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div tabindex="0" role="region" aria-labelledby="is-table-title" class="overflow-x-auto max-h-[680px]">
      <table class="w-full border-separate border-spacing-0 text-left text-xs">
        <caption class="sr-only">Rincian Laporan Laba Rugi</caption>
        <thead class="sticky top-0 z-10 bg-surface-container text-on-surface-variant">
          <tr>
            <th scope="col" class="py-3 px-4 font-semibold uppercase tracking-wider border-b border-outline-variant w-28">
              Kode
            </th>
            <th scope="col" class="py-3 px-4 font-semibold uppercase tracking-wider border-b border-outline-variant">
              Pos / Nama Akun
            </th>
            <th scope="col" class="py-3 px-4 font-semibold uppercase tracking-wider border-b border-outline-variant text-right w-48">
              Saldo ({data.currency})
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-outline-variant/60 text-on-surface">
          <!-- A. PENDAPATAN OPERASIONAL -->
          <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
            <td colspan="3" class="py-2.5 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
              A. Pendapatan Operasional
            </td>
          </tr>
          {#if data.revenues.sections.length === 0}
            <tr>
              <td colspan="3" class="py-4 px-6 text-on-surface-variant italic">
                Belum ada mutasi pendapatan operasional pada periode ini.
              </td>
            </tr>
          {:else}
            {#each data.revenues.sections as sec}
              <tr class="bg-surface-container-low/50">
                <td class="py-2.5 px-4 font-mono font-bold text-on-surface">{sec.code}</td>
                <td class="py-2.5 px-4 font-semibold text-on-surface">{sec.name}</td>
                <td class="py-2.5 px-4 text-right font-mono font-semibold tabular-nums text-on-surface">
                  {formatAccountingIDR(sec.total)}
                </td>
              </tr>
              {#each sec.accounts as acc}
                {#if acc.code !== sec.code || sec.accounts.length > 1}
                  <tr class="hover:bg-surface-container-low/60 transition-colors">
                    <td class="py-2 px-4 pl-8 font-mono text-on-surface-variant">{acc.code}</td>
                    <td class="py-2 px-4 pl-8 text-on-surface flex items-center gap-2">
                      <span>{acc.name}</span>
                      {#if acc.is_contra}
                        <span class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                          KONTRA
                        </span>
                      {/if}
                    </td>
                    <td class="py-2 px-4 text-right font-mono tabular-nums {acc.amount < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-on-surface'}">
                      {formatAccountingIDR(acc.amount)}
                    </td>
                  </tr>
                {/if}
              {/each}
            {/each}
          {/if}
          <tr class="bg-surface-container font-bold">
            <td colspan="2" class="py-2.5 px-4 text-on-surface">TOTAL PENDAPATAN OPERASIONAL</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface">
              {formatAccountingIDR(data.revenues.total_revenue)}
            </td>
          </tr>

          <!-- B. HARGA POKOK PENJUALAN (HPP) -->
          <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
            <td colspan="3" class="py-2.5 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
              B. Harga Pokok Penjualan (HPP)
            </td>
          </tr>
          {#if data.cogs.accounts.length === 0}
            <tr>
              <td colspan="3" class="py-3 px-6 text-on-surface-variant italic">
                Tidak ada beban HPP pada periode ini.
              </td>
            </tr>
          {:else}
            {#each data.cogs.accounts as acc}
              <tr class="hover:bg-surface-container-low/60 transition-colors">
                <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                <td class="py-2 px-4 text-on-surface">{acc.name}</td>
                <td class="py-2 px-4 text-right font-mono tabular-nums text-on-surface">
                  {formatAccountingIDR(acc.amount)}
                </td>
              </tr>
            {/each}
          {/if}
          <tr class="bg-surface-container font-bold">
            <td colspan="2" class="py-2.5 px-4 text-on-surface">TOTAL HARGA POKOK PENJUALAN (HPP)</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface">
              {formatAccountingIDR(data.cogs.total_cogs)}
            </td>
          </tr>

          <!-- LABA KOTOR -->
          <tr class="bg-[#e8f0fe]/70 dark:bg-[#0842a0]/30 font-bold text-[#041e49] dark:text-[#d3e3fd]">
            <td colspan="2" class="py-3 px-4 uppercase tracking-wide">Laba Kotor (Gross Profit)</td>
            <td class="py-3 px-4 text-right font-mono tabular-nums text-sm">
              {formatAccountingIDR(data.gross_profit)}
            </td>
          </tr>

          <!-- C. BEBAN OPERASIONAL -->
          <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
            <td colspan="3" class="py-2.5 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
              C. Beban Operasional
            </td>
          </tr>
          {#if data.operating_expenses.sections.length === 0}
            <tr>
              <td colspan="3" class="py-4 px-6 text-on-surface-variant italic">
                Belum ada beban operasional pada periode ini.
              </td>
            </tr>
          {:else}
            {#each data.operating_expenses.sections as sec}
              <tr class="bg-surface-container-low/50">
                <td class="py-2.5 px-4 font-mono font-bold text-on-surface">{sec.code}</td>
                <td class="py-2.5 px-4 font-semibold text-on-surface">{sec.name}</td>
                <td class="py-2.5 px-4 text-right font-mono font-semibold tabular-nums text-on-surface">
                  {formatAccountingIDR(sec.total)}
                </td>
              </tr>
              {#each sec.accounts as acc}
                {#if acc.code !== sec.code || sec.accounts.length > 1}
                  <tr class="hover:bg-surface-container-low/60 transition-colors">
                    <td class="py-2 px-4 pl-8 font-mono text-on-surface-variant">{acc.code}</td>
                    <td class="py-2 px-4 pl-8 text-on-surface">{acc.name}</td>
                    <td class="py-2 px-4 text-right font-mono tabular-nums text-on-surface">
                      {formatAccountingIDR(acc.amount)}
                    </td>
                  </tr>
                {/if}
              {/each}
            {/each}
          {/if}
          <tr class="bg-surface-container font-bold">
            <td colspan="2" class="py-2.5 px-4 text-on-surface">TOTAL BEBAN OPERASIONAL</td>
            <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface">
              {formatAccountingIDR(data.operating_expenses.total_expenses)}
            </td>
          </tr>

          <!-- LABA OPERASIONAL -->
          <tr class="bg-[#e8f0fe]/70 dark:bg-[#0842a0]/30 font-bold text-[#041e49] dark:text-[#d3e3fd]">
            <td colspan="2" class="py-3 px-4 uppercase tracking-wide">Laba Operasional (EBIT)</td>
            <td class="py-3 px-4 text-right font-mono tabular-nums text-sm">
              {formatAccountingIDR(data.operating_income)}
            </td>
          </tr>

          <!-- D. PENDAPATAN & BEBAN NON-OPERASIONAL -->
          {#if data.non_operating.income_accounts.length > 0 || data.non_operating.expense_accounts.length > 0}
            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2.5 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                D. Pendapatan &amp; Beban Non-Operasional
              </td>
            </tr>
            {#each data.non_operating.income_accounts as acc}
              <tr class="hover:bg-surface-container-low/60 transition-colors">
                <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                <td class="py-2 px-4 text-on-surface">{acc.name}</td>
                <td class="py-2 px-4 text-right font-mono tabular-nums text-emerald-700 dark:text-emerald-400">
                  {formatAccountingIDR(acc.amount)}
                </td>
              </tr>
            {/each}
            {#each data.non_operating.expense_accounts as acc}
              <tr class="hover:bg-surface-container-low/60 transition-colors">
                <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                <td class="py-2 px-4 text-on-surface">{acc.name}</td>
                <td class="py-2 px-4 text-right font-mono tabular-nums text-rose-600 dark:text-rose-400">
                  {formatAccountingIDR(-acc.amount)}
                </td>
              </tr>
            {/each}
            <tr class="bg-surface-container font-bold">
              <td colspan="2" class="py-2.5 px-4 text-on-surface">TOTAL NON-OPERASIONAL NETTO</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface">
                {formatAccountingIDR(data.non_operating.net)}
              </td>
            </tr>
          {/if}

          <!-- LABA BERSIH -->
          <tr class="font-extrabold {data.net_income >= 0
            ? 'bg-emerald-100/80 text-emerald-950 dark:bg-emerald-950/60 dark:text-emerald-200'
            : 'bg-rose-100/80 text-rose-950 dark:bg-rose-950/60 dark:text-rose-200'}"
          >
            <td colspan="2" class="py-3.5 px-4 uppercase tracking-wide text-sm">
              {data.net_income >= 0 ? 'Laba Bersih (Net Income)' : 'Rugi Bersih (Net Loss)'}
            </td>
            <td class="py-3.5 px-4 text-right font-mono tabular-nums text-base">
              {formatAccountingIDR(data.net_income)}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <!-- Comparison Table -->
  {#if data.comparison}
    {@const comp = data.comparison}
    <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
      <div class="px-5 py-3 border-b border-outline-variant bg-surface-container-low">
        <h3 id="is-comp-title" class="text-xs font-bold uppercase tracking-wider text-on-surface">
          Analisis Komparasi Periode ({data.period_key || 'Berjalan'} vs {comp.period_key})
        </h3>
      </div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div tabindex="0" role="region" aria-labelledby="is-comp-title" class="overflow-x-auto">
        <table class="w-full text-xs text-left border-separate border-spacing-0">
          <thead class="bg-surface-container text-on-surface-variant">
            <tr>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Pos Kinerja</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Periode Berjalan</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Periode {comp.period_key}</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Selisih (Rp)</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Perubahan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-outline-variant/60">
            {#each [
              { label: 'Pendapatan Operasional', m: comp.total_revenue },
              { label: 'Harga Pokok Penjualan (HPP)', m: comp.total_cogs },
              { label: 'Laba Kotor', m: comp.gross_profit },
              { label: 'Beban Operasional', m: comp.total_expenses },
              { label: 'Laba Operasional (EBIT)', m: comp.operating_income },
              { label: 'Laba / (Rugi) Bersih', m: comp.net_income },
            ] as row}
              <tr class="hover:bg-surface-container-low/50">
                <td class="py-2.5 px-4 font-medium text-on-surface">{row.label}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface">{formatAccountingIDR(row.m.current)}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface-variant">{formatAccountingIDR(row.m.previous)}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums {row.m.variance >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-600 dark:text-rose-400'}">
                  {formatAccountingIDR(row.m.variance)}
                </td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums font-semibold">
                  {formatVariancePct(row.m.variance_pct)}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>
