<script lang="ts">
  import type { PaymentStatus } from '$lib/types/finance/treasury';

  interface Props {
    status: PaymentStatus;
    class?: string;
  }

  let { status, class: className = '' }: Props = $props();

  const statusConfig: Record<PaymentStatus, { label: string; classes: string }> = {
    DRAFT: {
      label: 'Draft',
      classes: 'bg-slate-100 text-slate-700 border-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:border-slate-700',
    },
    SUBMITTED: {
      label: 'Diajukan',
      classes: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800/60',
    },
    APPROVED: {
      label: 'Disetujui',
      classes: 'bg-blue-50 text-blue-700 border-blue-200 dark:bg-blue-950/40 dark:text-blue-300 dark:border-blue-800/60',
    },
    REJECTED: {
      label: 'Ditolak',
      classes: 'bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950/40 dark:text-rose-300 dark:border-rose-800/60',
    },
    POSTED: {
      label: 'Posted',
      classes: 'bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800/60',
    },
    VOIDED: {
      label: 'Voided',
      classes: 'bg-rose-100 text-rose-800 border-rose-300 dark:bg-rose-950/60 dark:text-rose-200 dark:border-rose-800',
    },
    CANCELLED: {
      label: 'Dibatalkan',
      classes: 'bg-zinc-100 text-zinc-600 border-zinc-200 dark:bg-zinc-800 dark:text-zinc-400 dark:border-zinc-700',
    },
  };

  const cfg = $derived(statusConfig[status] || { label: status, classes: 'bg-gray-100 text-gray-700 border-gray-200' });
</script>

<span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold border {cfg.classes} {className}">
  {cfg.label}
</span>
