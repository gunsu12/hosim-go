<script lang="ts">
  import { AlertTriangle, XCircle } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';

  interface Props {
    mode: 'reject' | 'cancel' | null;
    prNumber: string;
    isProcessing?: boolean;
    errorMsg?: string;
    onConfirm: (reason: string) => void | Promise<void>;
    onClose: () => void;
  }

  let {
    mode,
    prNumber,
    isProcessing = false,
    errorMsg = '',
    onConfirm,
    onClose
  }: Props = $props();

  let reason = $state('');

  $effect(() => {
    if (mode !== null) {
      reason = '';
    }
  });

  function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!mode || isProcessing) return;
    void onConfirm(reason.trim());
  }
</script>

<M3Modal
  isOpen={mode !== null}
  title={mode === 'reject'
    ? 'Tolak Purchase Requisition'
    : 'Batalkan Purchase Requisition'}
  subtitle={prNumber}
  size="md"
  zIndexClass="z-[60]"
  icon={mode === 'reject' ? XCircle : AlertTriangle}
  iconClass={mode === 'reject'
    ? 'bg-rose-500/10 text-rose-600 dark:bg-rose-500/15 dark:text-rose-400'
    : 'bg-amber-500/10 text-amber-600 dark:bg-amber-500/15 dark:text-amber-400'}
  closeOnEscape={!isProcessing}
  onsubmit={handleSubmit}
  {onClose}
>
  {#if errorMsg}
    <div
      class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
    >
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div
    class="p-3.5 rounded-xl border text-xs flex items-start gap-2.5 {mode ===
    'reject'
      ? 'bg-rose-50/70 dark:bg-rose-950/25 border-rose-200 dark:border-rose-800/70 text-rose-900 dark:text-rose-200'
      : 'bg-amber-50/80 dark:bg-amber-950/30 border-amber-200 dark:border-amber-800/70 text-amber-900 dark:text-amber-200'}"
  >
    <AlertTriangle class="w-4 h-4 shrink-0 mt-0.5" />
    <div>
      {#if mode === 'reject'}
        Anda akan menolak usulan PR
        <span class="font-semibold">{prNumber}</span>.
        Silakan masukkan alasan penolakan sebelum melanjutkan.
      {:else}
        Anda akan membatalkan PR
        <span class="font-semibold">{prNumber}</span>.
        PR yang sudah dibatalkan tidak dapat diproses lebih lanjut.
      {/if}
    </div>
  </div>

  <div class="flex flex-col gap-1.5">
    <label
      for="pr-reason"
      class="text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
    >
      {mode === 'reject'
        ? 'Alasan Penolakan PR (Wajib)'
        : 'Alasan Pembatalan PR (Opsional)'}
    </label>
    <!-- svelte-ignore a11y_autofocus -->
    <textarea
      id="pr-reason"
      rows={3}
      autofocus
      disabled={isProcessing}
      bind:value={reason}
      placeholder={mode === 'reject'
        ? 'Tuliskan alasan penolakan PR...'
        : 'Tuliskan alasan pembatalan PR (opsional)...'}
      class="w-full px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-none focus:ring-2 focus:ring-[#0b57d0]/30 focus:border-[#0b57d0] resize-none"
    ></textarea>
  </div>

  {#snippet footer()}
    <M3Button
      variant="text"
      size="sm"
      disabled={isProcessing}
      onclick={onClose}
    >
      Batal
    </M3Button>
    <M3Button
      type="submit"
      size="sm"
      disabled={isProcessing}
      class={mode === 'reject'
        ? 'bg-rose-600! hover:bg-rose-700! active:bg-rose-800!'
        : 'bg-amber-600! hover:bg-amber-700! active:bg-amber-800!'}
    >
      {isProcessing
        ? 'Memproses...'
        : mode === 'reject'
          ? 'Ya, Tolak PR'
          : 'Ya, Batalkan PR'}
    </M3Button>
  {/snippet}
</M3Modal>
