<script lang="ts">
  import { CheckCircle2, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { approveAPPayment } from '$lib/api/finance/treasury';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';
  import { formatCurrency, formatDate } from '../formatters';

  interface Props {
    isOpen: boolean;
    payment: APPaymentRecord | null;
    onClose: () => void;
    onSuccess: (updated: APPaymentRecord) => void;
  }

  let { isOpen, payment, onClose, onSuccess }: Props = $props();

  let isSubmitting = $state(false);
  let errorMessage = $state('');

  $effect(() => {
    if (isOpen) {
      errorMessage = '';
    }
  });

  async function handleApprove(e: SubmitEvent) {
    e.preventDefault();
    if (!payment) return;
    isSubmitting = true;
    errorMessage = '';
    try {
      const updated = await approveAPPayment(payment.id);
      onSuccess(updated);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal menyetujui payment voucher.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Setujui Pencairan Payment Voucher"
  subtitle={payment?.payment_number || ''}
  size="md"
  icon={CheckCircle2}
  iconClass="bg-blue-50 text-blue-600 dark:bg-blue-950/60 dark:text-blue-400"
  onsubmit={handleApprove}
  {onClose}
>
  <div class="flex flex-col gap-3 text-xs">
    {#if errorMessage}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300">
        <span class="font-bold">Gagal:</span> {errorMessage}
      </div>
    {/if}

    {#if payment}
      <div class="p-3.5 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a] flex flex-col gap-1.5">
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Pemasok</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{payment.supplier_name || payment.supplier_id}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Tanggal Bayar</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatDate(payment.payment_date)}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Total Transfer Vendor</span>
          <span class="font-mono font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(payment.vendor_transfer_amount)}</span>
        </div>
        <div class="flex justify-between border-t border-[#e1e5ea] dark:border-[#3c4043] pt-1.5">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Total Kas/Bank Keluar</span>
          <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{formatCurrency(payment.net_cash_amount)}</span>
        </div>
      </div>

      <p class="text-[#444746] dark:text-[#c4c7c5]">
        Dengan menyetujui voucher ini, status akan berubah menjadi <strong>APPROVED</strong> dan dana hutang faktur terkait tetap direservasi hingga proses posting selesai.
      </p>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting}>
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 animate-spin" />
        Menyetujui...
      {:else}
        <CheckCircle2 class="w-4 h-4" />
        Setujui Pencairan
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
