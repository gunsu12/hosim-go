<script lang="ts">
  import { RotateCcw, XCircle, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { rejectAPPayment, returnAPPayment } from '$lib/api/finance/treasury';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';

  interface Props {
    isOpen: boolean;
    mode: 'REJECT' | 'RETURN';
    payment: APPaymentRecord | null;
    onClose: () => void;
    onSuccess: (updated: APPaymentRecord, mode: 'REJECT' | 'RETURN') => void;
  }

  let { isOpen, mode, payment, onClose, onSuccess }: Props = $props();

  let reason = $state('');
  let isSubmitting = $state(false);
  let errorMessage = $state('');

  $effect(() => {
    if (isOpen) {
      reason = '';
      errorMessage = '';
    }
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!payment) return;
    const trimmed = reason.trim();
    if (!trimmed) {
      errorMessage = 'Alasan wajib diisi.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    try {
      const updated = mode === 'REJECT'
        ? await rejectAPPayment(payment.id, trimmed)
        : await returnAPPayment(payment.id, trimmed);
      onSuccess(updated, mode);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal memproses tindakan.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={mode === 'REJECT' ? 'Tolak Payment Voucher' : 'Kembalikan untuk Revisi'}
  subtitle={payment?.payment_number || ''}
  size="md"
  icon={mode === 'REJECT' ? XCircle : RotateCcw}
  iconClass={mode === 'REJECT'
    ? 'bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400'
    : 'bg-amber-50 text-amber-600 dark:bg-amber-950/60 dark:text-amber-400'}
  onsubmit={handleSubmit}
  {onClose}
>
  <div class="flex flex-col gap-3 text-xs">
    {#if errorMessage}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300">
        <span class="font-bold">Gagal:</span> {errorMessage}
      </div>
    {/if}

    <p class="text-[#444746] dark:text-[#c4c7c5]">
      {#if mode === 'REJECT'}
        Voucher yang ditolak akan berstatus <strong>REJECTED</strong> secara permanen dan reservasi alokasi faktur dilepaskan.
      {:else}
        Voucher akan dikembalikan ke status <strong>DRAFT</strong> agar pembuat dapat memperbaiki data. Reservasi alokasi faktur sementara dilepaskan.
      {/if}
    </p>

    <div>
      <label for="pv-reason" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
        {mode === 'REJECT' ? 'Alasan Penolakan' : 'Catatan Revisi'} <span class="text-rose-500">*</span>
      </label>
      <textarea
        id="pv-reason"
        rows="3"
        maxlength={2000}
        bind:value={reason}
        placeholder="Tuliskan alasan secara jelas..."
        class="w-full p-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
      ></textarea>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting}>
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 animate-spin" />
        Memproses...
      {:else}
        {mode === 'REJECT' ? 'Tolak Voucher' : 'Kembalikan ke Draft'}
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
