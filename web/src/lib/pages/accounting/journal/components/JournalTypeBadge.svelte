<script lang="ts">
  import type { JournalType } from '$lib/types/accounting/journal';

  interface Props {
    type: JournalType;
    class?: string;
  }

  let { type, class: className = '' }: Props = $props();

  const typeConfig: Record<JournalType, { label: string; bg: string; text: string; border: string }> = {
    OPENING: {
      label: 'Saldo Awal',
      bg: 'bg-sky-50 dark:bg-sky-950/40',
      text: 'text-sky-700 dark:text-sky-300',
      border: 'border-sky-200 dark:border-sky-800/60'
    },
    GENERAL: {
      label: 'Umum',
      bg: 'bg-blue-50 dark:bg-blue-950/40',
      text: 'text-blue-700 dark:text-blue-300',
      border: 'border-blue-200 dark:border-blue-800/60'
    },
    ADJUSTMENT: {
      label: 'Penyesuaian',
      bg: 'bg-purple-50 dark:bg-purple-950/40',
      text: 'text-purple-700 dark:text-purple-300',
      border: 'border-purple-200 dark:border-purple-800/60'
    },
    CLOSING: {
      label: 'Penutup',
      bg: 'bg-slate-100 dark:bg-slate-800',
      text: 'text-slate-700 dark:text-slate-300',
      border: 'border-slate-200 dark:border-slate-700'
    },
    REVERSAL: {
      label: 'Pembalik',
      bg: 'bg-orange-50 dark:bg-orange-950/40',
      text: 'text-orange-700 dark:text-orange-300',
      border: 'border-orange-200 dark:border-orange-800/60'
    },
    SYSTEM_BILLING: {
      label: 'Sys Billing',
      bg: 'bg-cyan-50 dark:bg-cyan-950/40',
      text: 'text-cyan-700 dark:text-cyan-300',
      border: 'border-cyan-200 dark:border-cyan-800/60'
    },
    SYSTEM_CASHIER: {
      label: 'Sys Kasir',
      bg: 'bg-teal-50 dark:bg-teal-950/40',
      text: 'text-teal-700 dark:text-teal-300',
      border: 'border-teal-200 dark:border-teal-800/60'
    },
    SYSTEM_INVENTORY: {
      label: 'Sys Logistik',
      bg: 'bg-indigo-50 dark:bg-indigo-950/40',
      text: 'text-indigo-700 dark:text-indigo-300',
      border: 'border-indigo-200 dark:border-indigo-800/60'
    },
    SYSTEM_PROCUREMENT: {
      label: 'Sys Pengadaan',
      bg: 'bg-amber-50 dark:bg-amber-950/40',
      text: 'text-amber-700 dark:text-amber-300',
      border: 'border-amber-200 dark:border-amber-800/60'
    },
    SYSTEM_TREASURY: {
      label: 'Sys Treasury',
      bg: 'bg-emerald-50 dark:bg-emerald-950/40',
      text: 'text-emerald-700 dark:text-emerald-300',
      border: 'border-emerald-200 dark:border-emerald-800/60'
    }
  };

  const current = $derived(
    typeConfig[type] || {
      label: type,
      bg: 'bg-gray-100 dark:bg-gray-800',
      text: 'text-gray-700 dark:text-gray-300',
      border: 'border-gray-200 dark:border-gray-700'
    }
  );
</script>

<span
  class="inline-flex items-center px-2 py-0.5 rounded text-[11px] font-medium {current.bg} {current.text} border {current.border} {className}"
>
  {current.label}
</span>
