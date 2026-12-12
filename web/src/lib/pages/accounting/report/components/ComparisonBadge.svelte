<script lang="ts">
  import { TrendingUp, TrendingDown, Minus } from '@lucide/svelte';
  import type { ComparisonMetric } from '$lib/types/accounting/report';
  import { formatAccountingIDR, formatVariancePct } from '../reportUtils';

  interface Props {
    metric: ComparisonMetric;
    invertTrend?: boolean;
    comparePeriod?: string;
  }

  let { metric, invertTrend = false, comparePeriod }: Props = $props();

  let direction = $derived.by(() => {
    if (Math.abs(metric.variance) < 0.01) return 'flat' as const;
    return metric.variance > 0 ? ('up' as const) : ('down' as const);
  });

  let isPositiveOutcome = $derived.by(() => {
    if (direction === 'flat') return 'neutral' as const;
    const good = invertTrend ? direction === 'down' : direction === 'up';
    return good ? ('good' as const) : ('bad' as const);
  });

  let badgeClass = $derived.by(() => {
    switch (isPositiveOutcome) {
      case 'good':
        return 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/50 dark:text-emerald-300 dark:border-emerald-800/60';
      case 'bad':
        return 'bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950/50 dark:text-rose-300 dark:border-rose-800/60';
      default:
        return 'bg-[#f0f4f9] text-[#444746] border-[#e1e5ea] dark:bg-[#28292a] dark:text-[#c4c7c5] dark:border-[#353738]';
    }
  });

  let tooltipText = $derived(
    `Periode ${comparePeriod || 'pembanding'}: ${formatAccountingIDR(metric.previous)} (Selisih: ${formatAccountingIDR(metric.variance)})`
  );
</script>

<span
  title={tooltipText}
  class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full border text-[11px] font-semibold font-mono tabular-nums {badgeClass}"
>
  {#if direction === 'up'}
    <TrendingUp class="w-3 h-3 shrink-0" />
  {:else if direction === 'down'}
    <TrendingDown class="w-3 h-3 shrink-0" />
  {:else}
    <Minus class="w-3 h-3 shrink-0" />
  {/if}
  <span>{formatVariancePct(metric.variance_pct)}</span>
</span>
