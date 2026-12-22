<script lang="ts">
  import { Ban, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { voidAPPayment, generateIdempotencyKey } from '$lib/api/finance/treasury';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';
  import { formatCurrency, todayISO } from '../formatters';

  interface Props {
    isOpen: boolean;
    payment: APPaymentRecord | null;
    onClose: () => void;
    onSuccess: (updated: APPaymentRecord) => void;
  }

  let { isOpen, payment, onClose, onSuccess }: Props = $props();

  let reason = $state('');
  let reversalDate = $state(todayISO());
  let idempotencyKey = $state('');
  let isSubmitting = $state(false);
  let errorMessage = $state('');

  $effect(() => {
    if (isOpen && payment) {
      reason = '';
      reversalDate = todayISO();
      idempotencyKey = generateIdempotencyKey('pv-void');
      errorMessage = '';
    }
  });

  async function handleVoid(e: SubmitEvent) {
    e.preventDefault();
    if (!payment) return;
    if (!reason.trim()) {
      errorMessage = 'Alasan pembatalan (void) wajib diisi.';
      return;
    }
    if (reversalDate < payment.payment_date || reversalDate > todayISO()) {
      errorMessage = 'Tanggal reversal harus berada di antara tanggal pembayaran dan hari ini.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    try {
      const updated = await voidAPPayment(payment.id, {
        reason: reason.trim(),
        idempotency_key: idempotencyKey,
        reversal_date: reversalDate,
      });
      onSuccess(updated);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal melakukan void payment voucher.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Void Pembayaran AP (Reversal)"
  subtitle={payment?.payment_number || ''}
  size="md"
  icon={Ban}
  iconClass="bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400"
  onsubmit={handleVoid}
  {onClose}
>
  <div class="flex flex-col gap-3 text-xs">
    {#if errorMessage}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300">
        <span class="font-bold">Gagal:</span> {errorMessage}
      </div>
    {/if}

    {#if payment}
      <div class="p-3.5 rounded-2xl bg-rose-50/70 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900 text-rose-800 dark:text-rose-200">
        Tindakan ini akan membalik jurnal <span class="font-mono font-bold">SYSTEM_TREASURY</span> dan mengembalikan sisa hutang sebesar <strong class="font-mono">{formatCurrency(payment.total_allocated_amount)}</strong> pada faktur terkait secara atomik.
      </div>

      <div>
        <label for="void-date" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
          Tanggal Efektif Reversal <span class="text-rose-500">*</span>
        </label>
        <input
          id="void-date"
          type="date"
          min={payment.payment_date}
          max={todayISO()}
          bind:value={reversalDate}
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
        <p class="text-[11px] text-[#747775] dark:text-[#9aa0a6] mt-1">
          Rentang diizinkan: {payment.payment_date} s/d {todayISO()} (periode fiskal harus OPEN).
        </p>
      </div>

      <div>
        <label for="void-reason" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
          Alasan Void <span class="text-rose-500">*</span>
        </label>
        <textarea
          id="void-reason"
          rows="3"
          maxlength={2000}
          bind:value={reason}
          placeholder="Contoh: Salah rekening tujuan / transfer ditolak bank..."
          class="w-full p-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        ></textarea>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting} class="bg-rose-600! hover:bg-rose-700! text-white!">
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 animate-spin" />
        Membalik Transaksi...
      {:else}
        <Ban class="w-4 h-4" />
        Void Pembayaran
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
