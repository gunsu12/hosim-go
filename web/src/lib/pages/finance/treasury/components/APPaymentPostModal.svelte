<script lang="ts">
  import { Send, AlertTriangle, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { postAPPayment, generateIdempotencyKey } from '$lib/api/finance/treasury';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';
  import { formatCurrency, formatDate, PAYMENT_METHOD_LABEL } from '../formatters';

  interface Props {
    isOpen: boolean;
    payment: APPaymentRecord | null;
    onClose: () => void;
    onSuccess: (updated: APPaymentRecord) => void;
  }

  let { isOpen, payment, onClose, onSuccess }: Props = $props();

  let referenceNumber = $state('');
  let idempotencyKey = $state('');
  let isSubmitting = $state(false);
  let errorMessage = $state('');

  const requiresRef = $derived(payment ? payment.payment_method !== 'CASH' : false);

  $effect(() => {
    if (isOpen && payment) {
      referenceNumber = payment.reference_number || '';
      idempotencyKey = generateIdempotencyKey('pv-post');
      errorMessage = '';
    }
  });

  async function handlePost(e: SubmitEvent) {
    e.preventDefault();
    if (!payment) return;
    if (requiresRef && !referenceNumber.trim()) {
      errorMessage = 'Nomor referensi bukti transfer/giro/VA wajib diisi sebelum posting.';
      return;
    }
    isSubmitting = true;
    errorMessage = '';
    try {
      const updated = await postAPPayment(payment.id, {
        idempotency_key: idempotencyKey,
        reference_number: referenceNumber.trim() || null,
      });
      onSuccess(updated);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal memposting pembayaran AP.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Posting Pembayaran & Terbitkan Jurnal"
  subtitle={payment?.payment_number || ''}
  size="md"
  icon={Send}
  iconClass="bg-emerald-50 text-emerald-600 dark:bg-emerald-950/60 dark:text-emerald-400"
  onsubmit={handlePost}
  {onClose}
>
  <div class="flex flex-col gap-3 text-xs">
    {#if errorMessage}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300">
        <span class="font-bold">Gagal:</span> {errorMessage}
      </div>
    {/if}

    {#if payment}
      {#if payment.payment_method === 'GIRO_CHEQUE'}
        <div class="p-3.5 rounded-2xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-amber-800 dark:text-amber-300 flex items-start gap-2.5">
          <AlertTriangle class="w-4 h-4 shrink-0 mt-0.5" />
          <span>
            <strong>Peringatan Giro/Cek:</strong> Pada Fase 1, posting hanya boleh dilakukan pada <strong>tanggal kliring / pencairan aktual di bank</strong> ({formatDate(payment.payment_date)}), bukan saat serah terima bilyet giro mundur.
          </span>
        </div>
      {/if}

      <div class="p-3.5 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a] flex flex-col gap-1.5">
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Metode / Akun</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            {PAYMENT_METHOD_LABEL[payment.payment_method]} · <span class="font-mono">{payment.treasury_coa_code}</span>
          </span>
        </div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Tanggal Pembayaran</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatDate(payment.payment_date)}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Jumlah Faktur Dilunasi</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{payment.allocations.length} faktur</span>
        </div>
        <div class="flex justify-between border-t border-[#e1e5ea] dark:border-[#3c4043] pt-1.5">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Total Kas/Bank Keluar</span>
          <span class="font-mono font-bold text-emerald-700 dark:text-emerald-300">{formatCurrency(payment.net_cash_amount)}</span>
        </div>
      </div>

      <div>
        <label for="post-ref" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
          Nomor Referensi / Bukti Transfer {#if requiresRef}<span class="text-rose-500">*</span>{/if}
        </label>
        <input
          id="post-ref"
          type="text"
          maxlength={100}
          bind:value={referenceNumber}
          placeholder={requiresRef ? 'Wajib isi no. bukti transfer / giro / VA' : 'Opsional untuk pembayaran tunai'}
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono uppercase font-bold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <p class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">
        Operasi ini secara atomik mencatat pelunasan faktur dan menerbitkan jurnal otomatis <span class="font-mono">SYSTEM_TREASURY (TRS/...)</span>. Kunci idempotensi: <span class="font-mono">{idempotencyKey}</span>
      </p>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting}>
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 animate-spin" />
        Memposting...
      {:else}
        <Send class="w-4 h-4" />
        Posting Pembayaran
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
