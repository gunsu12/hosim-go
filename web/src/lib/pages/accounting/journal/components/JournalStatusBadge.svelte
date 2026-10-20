<script lang="ts">
  import { FileEdit, CheckCircle2, RotateCcw } from '@lucide/svelte';
  import type { JournalStatus } from '$lib/types/accounting/journal';

  interface Props {
    status: JournalStatus;
    showIcon?: boolean;
    class?: string;
  }

  let { status, showIcon = true, class: className = '' }: Props = $props();
</script>

{#if status === 'DRAFT'}
  <span
    class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-amber-50 text-amber-700 dark:bg-amber-950/40 dark:text-amber-300 border border-amber-200 dark:border-amber-800/60 {className}"
  >
    {#if showIcon}
      <FileEdit class="w-3 h-3 text-amber-600 dark:text-amber-400" />
    {/if}
    <span>DRAF</span>
  </span>
{:else if status === 'POSTED'}
  <span
    class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800/60 {className}"
  >
    {#if showIcon}
      <CheckCircle2 class="w-3 h-3 text-emerald-600 dark:text-emerald-400" />
    {/if}
    <span>POSTED</span>
  </span>
{:else if status === 'REVERSED'}
  <span
    class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-rose-50 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300 border border-rose-200 dark:border-rose-800/60 {className}"
  >
    {#if showIcon}
      <RotateCcw class="w-3 h-3 text-rose-600 dark:text-rose-400" />
    {/if}
    <span>REVERSED</span>
  </span>
{/if}
