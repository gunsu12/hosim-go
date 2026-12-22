<script lang="ts">
  import { Trash2, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { cancelAPPayment } from '$lib/api/finance/treasury';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';

  interface Props {
    isOpen: boolean;
    payment: APPaymentRecord | null;
    onClose: () => void;
    onSuccess: (id: string, wasDraft: boolean) => void;
  }

  let { isOpen, payment, onClose, onSuccess }: Props = $props();

  let reason = $state('');
  let isSubmitting = $state(false);
  let errorMessage = $state('');

  const isDraft = $derived(payment?.status === 'DRAFT');

  $effect(() => {
    if (isOpen) {
      reason = '';
      errorMessage = '';
    }
  });

  async function handleCancel(e: SubmitEvent) {
    e.preventDefault();
    if (!payment) return;
    if (!isDraft && !reason.trim()) {
      errorMessage = 'Alasan pembatalan wajib diisi untuk voucher berstatus APPROVED.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    try {
      await cancelAPPayment(payment.id, reason.trim());
      onSuccess(payment.id, isDraft);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal membatalkan payment voucher.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={isDraft ? 'Hapus Draf Payment Voucher' : 'Batalkan Payment Voucher Disetujui'}
  subtitle={payment?.payment_number || ''}
  size="md"
  icon={Trash2}
  iconClass="bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400"
  onsubmit={handleCancel}
  {onClose}
>
  <div class="flex flex-col gap-3 text-xs">
    {#if errorMessage}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300">
        <span class="font-bold">Gagal:</span> {errorMessage}
      </div>
    {/if}

    <p class="text-[#444746] dark:text-[#c4c7c5]">
      {#if isDraft}
        Draf <strong>{payment?.payment_number}</strong> akan dihapus (soft delete) beserta rincian alokasi drafnya.
      {:else}
        Voucher <strong>{payment?.payment_number}</strong> yang berstatus <strong>APPROVED</strong> akan diubah menjadi <strong>CANCELLED</strong> dan reservasi alokasi faktur akan dilepaskan.
      {/if}
    </p>

    <div>
      <label for="cancel-reason" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
        Alasan Pembatalan {#if !isDraft}<span class="text-rose-500">*</span>{/if}
      </label>
      <textarea
        id="cancel-reason"
        rows="3"
        maxlength={2000}
        bind:value={reason}
        placeholder={isDraft ? 'Opsional...' : 'Wajib diisi...'}
        class="w-full p-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
      ></textarea>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting} class="bg-rose-600! hover:bg-rose-700! text-white!">
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 animate-spin" />
        Membatalkan...
      {:else}
        <Trash2 class="w-4 h-4" />
        {isDraft ? 'Hapus Draf' : 'Batalkan Voucher'}
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
