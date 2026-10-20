<script lang="ts">
  import { FileText, FileEdit, CheckCircle2, RotateCcw } from '@lucide/svelte';

  interface Props {
    total: number;
    draftCount: number;
    postedCount: number;
    reversedCount: number;
    selectedStatus: string;
    onSelectStatus: (status: string) => void;
  }

  let {
    total = 0,
    draftCount = 0,
    postedCount = 0,
    reversedCount = 0,
    selectedStatus = 'ALL',
    onSelectStatus
  }: Props = $props();
</script>

<div class="grid grid-cols-2 md:grid-cols-4 gap-3 sm:gap-4">
  <!-- Card 1: Semua Jurnal -->
  <button
    type="button"
    onclick={() => onSelectStatus('ALL')}
    class="flex items-center gap-3.5 p-3.5 sm:p-4 rounded-2xl text-left transition-all border {selectedStatus === 'ALL'
      ? 'bg-surface-container-high border-primary/40 shadow-xs ring-2 ring-primary/20'
      : 'bg-surface-container-low hover:bg-surface-container border-outline-variant/60'}"
  >
    <div class="w-10 h-10 rounded-xl bg-primary/10 text-primary flex items-center justify-center shrink-0">
      <FileText class="w-5 h-5" />
    </div>
    <div class="min-w-0">
      <div class="text-xs text-on-surface-variant font-medium truncate">Total Voucher</div>
      <div class="text-lg sm:text-xl font-bold text-on-surface tracking-tight mt-0.5">{total}</div>
    </div>
  </button>

  <!-- Card 2: Draf Menunggu Posting -->
  <button
    type="button"
    onclick={() => onSelectStatus('DRAFT')}
    class="flex items-center gap-3.5 p-3.5 sm:p-4 rounded-2xl text-left transition-all border {selectedStatus === 'DRAFT'
      ? 'bg-amber-500/10 border-amber-500/50 shadow-xs ring-2 ring-amber-500/20'
      : 'bg-surface-container-low hover:bg-surface-container border-outline-variant/60'}"
  >
    <div class="w-10 h-10 rounded-xl bg-amber-500/15 text-amber-600 dark:text-amber-400 flex items-center justify-center shrink-0">
      <FileEdit class="w-5 h-5" />
    </div>
    <div class="min-w-0">
      <div class="text-xs text-on-surface-variant font-medium truncate">Draf Antrean</div>
      <div class="text-lg sm:text-xl font-bold text-amber-600 dark:text-amber-400 tracking-tight mt-0.5">{draftCount}</div>
    </div>
  </button>

  <!-- Card 3: Posted / Sah -->
  <button
    type="button"
    onclick={() => onSelectStatus('POSTED')}
    class="flex items-center gap-3.5 p-3.5 sm:p-4 rounded-2xl text-left transition-all border {selectedStatus === 'POSTED'
      ? 'bg-emerald-500/10 border-emerald-500/50 shadow-xs ring-2 ring-emerald-500/20'
      : 'bg-surface-container-low hover:bg-surface-container border-outline-variant/60'}"
  >
    <div class="w-10 h-10 rounded-xl bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 flex items-center justify-center shrink-0">
      <CheckCircle2 class="w-5 h-5" />
    </div>
    <div class="min-w-0">
      <div class="text-xs text-on-surface-variant font-medium truncate">Buku Besar (Posted)</div>
      <div class="text-lg sm:text-xl font-bold text-emerald-600 dark:text-emerald-400 tracking-tight mt-0.5">{postedCount}</div>
    </div>
  </button>

  <!-- Card 4: Reversed / Dibatalkan -->
  <button
    type="button"
    onclick={() => onSelectStatus('REVERSED')}
    class="flex items-center gap-3.5 p-3.5 sm:p-4 rounded-2xl text-left transition-all border {selectedStatus === 'REVERSED'
      ? 'bg-rose-500/10 border-rose-500/50 shadow-xs ring-2 ring-rose-500/20'
      : 'bg-surface-container-low hover:bg-surface-container border-outline-variant/60'}"
  >
    <div class="w-10 h-10 rounded-xl bg-rose-500/15 text-rose-600 dark:text-rose-400 flex items-center justify-center shrink-0">
      <RotateCcw class="w-5 h-5" />
    </div>
    <div class="min-w-0">
      <div class="text-xs text-on-surface-variant font-medium truncate">Dibatalkan (Reversed)</div>
      <div class="text-lg sm:text-xl font-bold text-rose-600 dark:text-rose-400 tracking-tight mt-0.5">{reversedCount}</div>
    </div>
  </button>
</div>
