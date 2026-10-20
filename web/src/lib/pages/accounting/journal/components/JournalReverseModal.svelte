<script lang="ts">
  import { RotateCcw, AlertTriangle } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { JournalRecord } from '$lib/types/accounting/journal';

  interface Props {
    isOpen: boolean;
    journal: JournalRecord | null;
    isSubmitting?: boolean;
    onClose: () => void;
    onConfirm: (reason: string) => Promise<void>;
  }

  let {
    isOpen = false,
    journal = null,
    isSubmitting = false,
    onClose,
    onConfirm
  }: Props = $props();

  let reason = $state('');
  let validationError = $state<string | null>(null);

  $effect(() => {
    if (isOpen) {
      reason = '';
      validationError = null;
    }
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!reason.trim()) {
      validationError = 'Alasan pembatalan (reversal) wajib diisi';
      return;
    }
    try {
      await onConfirm(reason.trim());
    } catch (err: any) {
      validationError = err?.message || 'Gagal membatalkan jurnal';
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Batalkan Jurnal (Reversal)"
  subtitle="Penerbitan jurnal pembalik otomatis untuk voucher yang telah disahkan"
  size="lg"
  icon={RotateCcw}
  iconClass="bg-rose-500/15 text-rose-600 dark:text-rose-400"
  {onClose}
>
  {#if journal}
    <form id="reverse-journal-form" onsubmit={handleSubmit} class="space-y-4">
      <div class="p-3.5 rounded-2xl bg-surface-container border border-outline-variant/60 text-xs space-y-1">
        <div class="flex justify-between">
          <span class="text-on-surface-variant">Nomor Voucher:</span>
          <span class="font-mono font-bold text-primary">{journal.entry_number}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-on-surface-variant">Tanggal Transaksi:</span>
          <span class="font-medium text-on-surface">{journal.entry_date}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-on-surface-variant">Total Nilai:</span>
          <span class="font-mono font-semibold text-on-surface">
            {new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR' }).format(journal.total_debit)}
          </span>
        </div>
        <div class="pt-1 text-on-surface-variant">
          <span class="block text-on-surface font-medium truncate">Keterangan: {journal.description}</span>
        </div>
      </div>

      <div class="p-3.5 rounded-2xl bg-amber-500/10 border border-amber-500/30 text-amber-800 dark:text-amber-200 text-xs flex items-start gap-2.5">
        <AlertTriangle class="w-4 h-4 text-amber-600 dark:text-amber-400 shrink-0 mt-0.5" />
        <div class="leading-relaxed">
          <strong>Perhatian:</strong> Pembatalan jurnal berstatus <strong>POSTED</strong> tidak menghapus voucher asli. Sistem akan menerbitkan <strong>Jurnal Pembalik (Reversal Entry)</strong> secara otomatis di Buku Besar dengan posisi debit/kredit yang berkebalikan untuk menjaga jejak audit akuntansi.
        </div>
      </div>

      <div class="space-y-1.5">
        <label for="reversal-reason" class="block text-xs font-semibold text-on-surface">
          Alasan Pembatalan / Reversal <span class="text-rose-500">*</span>
        </label>
        <textarea
          id="reversal-reason"
          bind:value={reason}
          rows="3"
          placeholder="Contoh: Salah input alokasi rekening bank atau salah nomor referensi kuitansi..."
          class="w-full text-xs p-3 rounded-xl bg-surface border border-outline-variant focus:border-rose-500 focus:ring-1 focus:ring-rose-500 outline-none text-on-surface placeholder:text-on-surface-variant/50 transition-colors"
        ></textarea>
        {#if validationError}
          <p class="text-[11px] text-rose-500 font-medium">{validationError}</p>
        {/if}
      </div>
    </form>
  {/if}

  {#snippet footer()}
    <div class="flex items-center justify-end gap-2 w-full">
      <M3Button variant="text" size="sm" onclick={onClose} disabled={isSubmitting}>
        Batal
      </M3Button>
      <M3Button
        variant="filled"
        size="sm"
        class="bg-rose-600 hover:bg-rose-700 text-white"
        disabled={isSubmitting}
        onclick={() => {
          const form = document.getElementById('reverse-journal-form') as HTMLFormElement;
          form?.requestSubmit();
        }}
      >
        {#if isSubmitting}
          Memproses...
        {:else}
          Konfirmasi Batalkan Jurnal
        {/if}
      </M3Button>
    </div>
  {/snippet}
</M3Modal>
