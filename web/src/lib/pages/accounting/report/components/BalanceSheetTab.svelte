<script lang="ts">
  import { CheckCircle2, AlertTriangle, Landmark, Scale, Wallet, Sparkles } from '@lucide/svelte';
  import type { BalanceSheetResponse } from '$lib/types/accounting/report';
  import {
    formatAccountingIDR,
    formatDateID,
    formatVariancePct,
  } from '../reportUtils';
  import ComparisonBadge from './ComparisonBadge.svelte';

  interface Props {
    data: BalanceSheetResponse;
  }

  let { data }: Props = $props();
</script>

<div class="space-y-5">
  <!-- Equilibrium Sanity Banner -->
  <div class="p-4 rounded-2xl border flex flex-col sm:flex-row sm:items-center justify-between gap-3 {data.is_balanced
    ? 'bg-emerald-50/70 border-emerald-200 text-emerald-900 dark:bg-emerald-950/30 dark:border-emerald-800/60 dark:text-emerald-200'
    : 'bg-rose-50/80 border-rose-200 text-rose-900 dark:bg-rose-950/40 dark:border-rose-800/70 dark:text-rose-200'}"
  >
    <div class="flex items-start sm:items-center gap-3">
      {#if data.is_balanced}
        <CheckCircle2 class="w-5 h-5 text-emerald-600 dark:text-emerald-400 shrink-0 mt-0.5 sm:mt-0" />
        <div>
          <p class="text-sm font-bold">Neraca Seimbang (Aset = Liabilitas + Ekuitas)</p>
          <p class="text-xs opacity-85">
            Posisi per {formatDateID(data.as_of_date)} • Laba berjalan otomatis terinjeksi ke kelompok Ekuitas.
          </p>
        </div>
      {:else}
        <AlertTriangle class="w-5 h-5 text-rose-600 dark:text-rose-400 shrink-0 mt-0.5 sm:mt-0" />
        <div>
          <p class="text-sm font-bold">Ketidakseimbangan Neraca Terdeteksi</p>
          <p class="text-xs opacity-90">
            Selisih antara Total Aset dengan Liabilitas + Ekuitas sebesar
            <strong class="font-mono">{formatAccountingIDR(data.discrepancy)}</strong>. Periksa kembali entri buku besar.
          </p>
        </div>
      {/if}
    </div>
    <span class="px-3 py-1 rounded-full text-xs font-mono font-bold self-start sm:self-auto {data.is_balanced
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
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Total Aset</span>
        <Landmark class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.assets.total_assets)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Lancar + Tetap Neto</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.total_assets} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Total Liabilitas</span>
        <Scale class="w-4 h-4 text-amber-600 dark:text-amber-400 shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.liabilities.total_liabilities)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Jangka Pendek &amp; Panjang</span>
        {#if data.comparison}
          <ComparisonBadge
            metric={data.comparison.total_liabilities}
            invertTrend={true}
            comparePeriod={data.comparison.period_key}
          />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-on-surface-variant">Total Ekuitas</span>
        <Wallet class="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
      </div>
      <div class="text-xl font-bold font-mono tabular-nums text-on-surface">
        {formatAccountingIDR(data.equity.total_equity)}
      </div>
      <div class="flex items-center justify-between gap-2 text-xs text-on-surface-variant">
        <span>Modal + Laba Ditahan + Berjalan</span>
        {#if data.comparison}
          <ComparisonBadge metric={data.comparison.total_equity} comparePeriod={data.comparison.period_key} />
        {/if}
      </div>
    </div>

    <div class="p-4 rounded-2xl bg-[#e8f0fe]/60 dark:bg-[#0842a0]/30 border border-[#d3e3fd] dark:border-[#0b57d0]/40 shadow-xs flex flex-col justify-between gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-xs font-semibold uppercase tracking-wider text-[#041e49] dark:text-[#d3e3fd]">
          Laba / (Rugi) Berjalan
        </span>
        <Sparkles class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa] shrink-0" />
      </div>
      <div class="text-xl font-extrabold font-mono tabular-nums text-[#041e49] dark:text-[#d3e3fd]">
        {formatAccountingIDR(data.equity.current_earnings)}
      </div>
      <p class="text-xs text-[#0b57d0] dark:text-[#a8c7fa]">
        Injeksi otomatis sebelum tutup buku
      </p>
    </div>
  </div>

  <!-- 2-Column Side-by-Side Balance Sheet -->
  <div class="grid grid-cols-1 xl:grid-cols-2 gap-5 items-start">
    <!-- LEFT: ASET -->
    <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
      <div class="px-5 py-3.5 border-b border-outline-variant bg-surface-container-low flex items-center justify-between">
        <h2 id="bs-assets-title" class="text-sm font-bold text-on-surface">ASET (AKTIVA)</h2>
        <span class="text-xs font-mono text-on-surface-variant">Level {data.level}</span>
      </div>

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div tabindex="0" role="region" aria-labelledby="bs-assets-title" class="overflow-x-auto">
        <table class="w-full border-separate border-spacing-0 text-left text-xs">
          <caption class="sr-only">Daftar Aset pada Laporan Neraca</caption>
          <thead class="bg-surface-container text-on-surface-variant">
            <tr>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant w-24">Kode</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Akun Aset</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right w-40">Saldo</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-outline-variant/60 text-on-surface">
            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                1100 • Aset Lancar
              </td>
            </tr>
            {#if data.assets.current_assets.accounts.length === 0}
              <tr>
                <td colspan="3" class="py-3 px-6 text-on-surface-variant italic">Tidak ada saldo aset lancar.</td>
              </tr>
            {:else}
              {#each data.assets.current_assets.accounts as acc}
                <tr class="hover:bg-surface-container-low/60">
                  <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                  <td class="py-2 px-4">{acc.name}</td>
                  <td class="py-2 px-4 text-right font-mono tabular-nums {acc.amount < 0 ? 'text-rose-600 dark:text-rose-400' : ''}">
                    {formatAccountingIDR(acc.amount)}
                  </td>
                </tr>
              {/each}
            {/if}
            <tr class="bg-surface-container-low font-bold">
              <td colspan="2" class="py-2.5 px-4">Subtotal Aset Lancar</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">
                {formatAccountingIDR(data.assets.current_assets.total)}
              </td>
            </tr>

            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                1200 • Aset Tetap &amp; Tidak Lancar
              </td>
            </tr>
            {#if data.assets.fixed_assets.accounts.length === 0}
              <tr>
                <td colspan="3" class="py-3 px-6 text-on-surface-variant italic">Tidak ada saldo aset tetap.</td>
              </tr>
            {:else}
              {#each data.assets.fixed_assets.accounts as acc}
                <tr class="hover:bg-surface-container-low/60">
                  <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                  <td class="py-2 px-4 flex items-center gap-2">
                    <span>{acc.name}</span>
                    {#if acc.is_contra}
                      <span class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                        KONTRA
                      </span>
                    {/if}
                  </td>
                  <td class="py-2 px-4 text-right font-mono tabular-nums {acc.amount < 0 ? 'text-rose-600 dark:text-rose-400' : ''}">
                    {formatAccountingIDR(acc.amount)}
                  </td>
                </tr>
              {/each}
            {/if}
            <tr class="bg-surface-container-low font-bold">
              <td colspan="2" class="py-2.5 px-4">Subtotal Aset Tetap (Neto)</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">
                {formatAccountingIDR(data.assets.fixed_assets.total)}
              </td>
            </tr>

            <tr class="bg-[#e8f0fe]/80 dark:bg-[#0842a0]/40 font-extrabold text-[#041e49] dark:text-[#d3e3fd]">
              <td colspan="2" class="py-3 px-4 uppercase tracking-wide text-sm">TOTAL ASET</td>
              <td class="py-3 px-4 text-right font-mono tabular-nums text-sm">
                {formatAccountingIDR(data.assets.total_assets)}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- RIGHT: LIABILITAS & EKUITAS -->
    <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
      <div class="px-5 py-3.5 border-b border-outline-variant bg-surface-container-low flex items-center justify-between">
        <h2 id="bs-liab-title" class="text-sm font-bold text-on-surface">LIABILITAS &amp; EKUITAS (PASIVA)</h2>
        <span class="text-xs font-mono text-on-surface-variant">Per {formatDateID(data.as_of_date)}</span>
      </div>

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div tabindex="0" role="region" aria-labelledby="bs-liab-title" class="overflow-x-auto">
        <table class="w-full border-separate border-spacing-0 text-left text-xs">
          <caption class="sr-only">Daftar Liabilitas dan Ekuitas pada Laporan Neraca</caption>
          <thead class="bg-surface-container text-on-surface-variant">
            <tr>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant w-28">Kode</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Akun Kewajiban &amp; Ekuitas</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right w-40">Saldo</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-outline-variant/60 text-on-surface">
            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                2100 • Liabilitas Jangka Pendek
              </td>
            </tr>
            {#if data.liabilities.short_term.accounts.length === 0}
              <tr>
                <td colspan="3" class="py-3 px-6 text-on-surface-variant italic">Tidak ada liabilitas jangka pendek.</td>
              </tr>
            {:else}
              {#each data.liabilities.short_term.accounts as acc}
                <tr class="hover:bg-surface-container-low/60">
                  <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                  <td class="py-2 px-4">{acc.name}</td>
                  <td class="py-2 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(acc.amount)}</td>
                </tr>
              {/each}
            {/if}
            <tr class="bg-surface-container-low font-bold">
              <td colspan="2" class="py-2.5 px-4">Subtotal Liabilitas Jangka Pendek</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">
                {formatAccountingIDR(data.liabilities.short_term.total)}
              </td>
            </tr>

            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                2200 • Liabilitas Jangka Panjang
              </td>
            </tr>
            {#if data.liabilities.long_term.accounts.length === 0}
              <tr>
                <td colspan="3" class="py-3 px-6 text-on-surface-variant italic">Tidak ada liabilitas jangka panjang.</td>
              </tr>
            {:else}
              {#each data.liabilities.long_term.accounts as acc}
                <tr class="hover:bg-surface-container-low/60">
                  <td class="py-2 px-4 font-mono text-on-surface-variant">{acc.code}</td>
                  <td class="py-2 px-4">{acc.name}</td>
                  <td class="py-2 px-4 text-right font-mono tabular-nums">{formatAccountingIDR(acc.amount)}</td>
                </tr>
              {/each}
            {/if}
            <tr class="bg-surface-container font-bold">
              <td colspan="2" class="py-2.5 px-4">TOTAL LIABILITAS</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">
                {formatAccountingIDR(data.liabilities.total_liabilities)}
              </td>
            </tr>

            <tr class="bg-[#f0f4f9]/70 dark:bg-[#28292a]/70">
              <td colspan="3" class="py-2 px-4 font-bold uppercase tracking-wider text-[#0b57d0] dark:text-[#a8c7fa]">
                3000 • Ekuitas
              </td>
            </tr>
            {#each data.equity.accounts as acc}
              {@const isSys = acc.code === 'SYS_CURRENT_EARNINGS'}
              <tr class="{isSys ? 'bg-indigo-50/50 dark:bg-indigo-950/30 font-semibold' : 'hover:bg-surface-container-low/60'}">
                <td class="py-2 px-4 font-mono {isSys ? 'text-[#0b57d0] dark:text-[#a8c7fa]' : 'text-on-surface-variant'}">
                  {isSys ? 'SYS' : acc.code}
                </td>
                <td class="py-2 px-4 flex flex-wrap items-center gap-2">
                  <span>{acc.name}</span>
                  {#if isSys}
                    <span class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-[#d3e3fd] text-[#041e49] dark:bg-[#0842a0] dark:text-[#d3e3fd]">
                      INJEKSI SISTEM
                    </span>
                  {:else if acc.is_contra}
                    <span class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                      KONTRA
                    </span>
                  {/if}
                </td>
                <td class="py-2 px-4 text-right font-mono tabular-nums {acc.amount < 0 ? 'text-rose-600 dark:text-rose-400' : ''}">
                  {formatAccountingIDR(acc.amount)}
                </td>
              </tr>
            {/each}
            <tr class="bg-surface-container font-bold">
              <td colspan="2" class="py-2.5 px-4">TOTAL EKUITAS</td>
              <td class="py-2.5 px-4 text-right font-mono tabular-nums">
                {formatAccountingIDR(data.equity.total_equity)}
              </td>
            </tr>

            <tr class="bg-[#e8f0fe]/80 dark:bg-[#0842a0]/40 font-extrabold text-[#041e49] dark:text-[#d3e3fd]">
              <td colspan="2" class="py-3 px-4 uppercase tracking-wide text-sm">TOTAL LIABILITAS &amp; EKUITAS</td>
              <td class="py-3 px-4 text-right font-mono tabular-nums text-sm">
                {formatAccountingIDR(data.total_liabilities_and_equity)}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>

  <!-- Comparison Table -->
  {#if data.comparison}
    {@const comp = data.comparison}
    <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xs overflow-hidden">
      <div class="px-5 py-3 border-b border-outline-variant bg-surface-container-low">
        <h3 id="bs-comp-title" class="text-xs font-bold uppercase tracking-wider text-on-surface">
          Perbandingan Posisi Neraca (Per {formatDateID(data.as_of_date)} vs {comp.period_key})
        </h3>
      </div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div tabindex="0" role="region" aria-labelledby="bs-comp-title" class="overflow-x-auto">
        <table class="w-full text-xs text-left border-separate border-spacing-0">
          <thead class="bg-surface-container text-on-surface-variant">
            <tr>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant">Kelompok Neraca</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Berjalan</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">{comp.period_key} ({formatDateID(comp.as_of_date)})</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Selisih (Rp)</th>
              <th scope="col" class="py-2.5 px-4 font-semibold border-b border-outline-variant text-right">Perubahan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-outline-variant/60">
            {#each [
              { label: 'Total Aset', m: comp.total_assets },
              { label: 'Total Liabilitas', m: comp.total_liabilities },
              { label: 'Total Ekuitas', m: comp.total_equity },
            ] as row}
              <tr class="hover:bg-surface-container-low/50">
                <td class="py-2.5 px-4 font-medium text-on-surface">{row.label}</td>
                <td class="py-2.5 px-4 text-right font-mono tabular-nums text-on-surface">{formatAccountingIDR(row.m.current)}</td>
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
