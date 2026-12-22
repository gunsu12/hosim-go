<script lang="ts">
  import { FileText, Printer, ExternalLink, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import JournalDetailModal from '$lib/pages/accounting/journal/components/JournalDetailModal.svelte';
  import { getJournalById } from '$lib/api/accounting/journal';
  import type { JournalRecord } from '$lib/types/accounting/journal';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';
  import APPaymentStatusBadge from './APPaymentStatusBadge.svelte';
  import BKKPrintSheet from './BKKPrintSheet.svelte';
  import { formatCurrency, formatDate, formatDateTime, PAYMENT_METHOD_LABEL, toNum } from '../formatters';

  interface Props {
    isOpen: boolean;
    payment: APPaymentRecord | null;
    onClose: () => void;
  }

  let { isOpen, payment, onClose }: Props = $props();

  let linkedJournal = $state<JournalRecord | null>(null);
  let isJournalModalOpen = $state(false);
  let isLoadingJournal = $state(false);
  let journalEntryNumber = $state<string | null>(null);
  let journalError = $state('');

  $effect(() => {
    if (isOpen && payment?.journal_entry_id) {
      journalError = '';
      journalEntryNumber = null;
      getJournalById(payment.journal_entry_id)
        .then((j) => {
          journalEntryNumber = j.entry_number;
        })
        .catch(() => {
          // Abaikan jika user tidak punya izin accounting:journal:read
        });
    } else if (!isOpen) {
      linkedJournal = null;
      isJournalModalOpen = false;
      journalEntryNumber = null;
      journalError = '';
    }
  });

  async function openJournal(journalId: string) {
    isLoadingJournal = true;
    journalError = '';
    try {
      linkedJournal = await getJournalById(journalId);
      isJournalModalOpen = true;
    } catch (err: any) {
      journalError = err?.message || 'Tidak dapat memuat detail jurnal (periksa izin accounting:journal:read).';
    } finally {
      isLoadingJournal = false;
    }
  }

  function handlePrint() {
    window.print();
  }
</script>

<M3Modal
  {isOpen}
  title="Detail Payment Voucher"
  subtitle={payment?.payment_number || ''}
  size="3xl"
  icon={FileText}
  {onClose}
>
  {#if payment}
    <div class="flex flex-col gap-4 text-xs">
      <!-- Header Summary -->
      <div class="flex flex-wrap items-center justify-between gap-2 pb-3 border-b border-[#e1e5ea] dark:border-[#3c4043]">
        <div class="flex items-center gap-2">
          <span class="font-mono font-bold text-sm text-[#0b57d0] dark:text-[#a8c7fa]">{payment.payment_number}</span>
          <APPaymentStatusBadge status={payment.status} />
        </div>
        <span class="text-[#747775] dark:text-[#9aa0a6]">Tanggal Bayar: <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{formatDate(payment.payment_date)}</strong></span>
      </div>

      {#if journalError}
        <div class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-amber-800 dark:text-amber-300">
          {journalError}
        </div>
      {/if}

      <!-- Grid Info -->
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 p-3.5 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a]">
        <div class="flex flex-col gap-1">
          <span class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">Pemasok / PBF</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            {payment.supplier_code ? `${payment.supplier_code} — ` : ''}{payment.supplier_name || payment.supplier_id}
          </span>
        </div>
        <div class="flex flex-col gap-1">
          <span class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">Akun Kas / Bank</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{payment.treasury_coa_code}</span> {payment.treasury_coa_name || ''}
          </span>
        </div>
        <div class="flex flex-col gap-1">
          <span class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">Metode & Referensi</span>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            {PAYMENT_METHOD_LABEL[payment.payment_method]} · <span class="font-mono">{payment.reference_number || '-'}</span>
          </span>
        </div>
        <div class="flex flex-col gap-1">
          <span class="text-[11px] text-[#747775] dark:text-[#9aa0a6]">Jurnal Akuntansi</span>
          <div class="flex flex-wrap items-center gap-2">
            {#if payment.journal_entry_id}
              <button
                type="button"
                onclick={() => openJournal(payment.journal_entry_id!)}
                disabled={isLoadingJournal}
                class="inline-flex items-center gap-1 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] hover:underline cursor-pointer"
              >
                {#if isLoadingJournal}<Loader2 class="w-3 h-3 animate-spin" />{/if}
                {journalEntryNumber || 'Lihat Jurnal TRS'}
                <ExternalLink class="w-3 h-3" />
              </button>
            {:else}
              <span class="text-[#747775] dark:text-[#9aa0a6]">Belum diposting</span>
            {/if}
            {#if payment.reversal_journal_entry_id}
              <button
                type="button"
                onclick={() => openJournal(payment.reversal_journal_entry_id!)}
                disabled={isLoadingJournal}
                class="inline-flex items-center gap-1 font-mono font-bold text-rose-600 dark:text-rose-400 hover:underline cursor-pointer"
              >
                Jurnal Pembalik
                <ExternalLink class="w-3 h-3" />
              </button>
            {/if}
          </div>
        </div>
      </div>

      <!-- Allocations -->
      <div class="rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] overflow-hidden">
        <table class="w-full text-xs">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]">
            <tr>
              <th class="px-3 py-2 text-left font-semibold">No. Faktur</th>
              <th class="px-3 py-2 text-left font-semibold">Akun Hutang</th>
              <th class="px-3 py-2 text-left font-semibold">Catatan</th>
              <th class="px-3 py-2 text-right font-semibold">Alokasi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
            {#each payment.allocations as al (al.id)}
              <tr>
                <td class="px-3 py-2 font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{al.invoice_number}</td>
                <td class="px-3 py-2 font-mono text-[#747775] dark:text-[#9aa0a6]">{al.payable_coa_code}</td>
                <td class="px-3 py-2 text-[#444746] dark:text-[#c4c7c5]">{al.notes || '-'}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(al.allocated_amount)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      <!-- Amounts Summary -->
      <div class="flex justify-end">
        <div class="w-full sm:w-80 rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] p-3.5 flex flex-col gap-1.5">
          <div class="flex justify-between">
            <span class="text-[#747775] dark:text-[#9aa0a6]">Total Alokasi Faktur</span>
            <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(payment.total_allocated_amount)}</span>
          </div>
          {#if toNum(payment.early_discount_amount) > 0}
            <div class="flex justify-between">
              <span class="text-[#747775] dark:text-[#9aa0a6]">Diskon ({payment.early_discount_coa_code})</span>
              <span class="font-mono text-emerald-700 dark:text-emerald-300">-{formatCurrency(payment.early_discount_amount)}</span>
            </div>
          {/if}
          {#if toNum(payment.withholding_tax_amount) > 0}
            <div class="flex justify-between">
              <span class="text-[#747775] dark:text-[#9aa0a6]">
                PPh {payment.withholding_tax_type || ''} ({payment.withholding_tax_coa_code})
              </span>
              <span class="font-mono text-amber-700 dark:text-amber-300">-{formatCurrency(payment.withholding_tax_amount)}</span>
            </div>
            {#if payment.withholding_tax_ref}
              <div class="text-[11px] text-[#747775] dark:text-[#9aa0a6] text-right font-mono">
                Bukti Potong: {payment.withholding_tax_ref}
              </div>
            {/if}
          {/if}
          <div class="flex justify-between border-t border-[#e1e5ea] dark:border-[#3c4043] pt-1.5">
            <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">Transfer ke Vendor</span>
            <span class="font-mono font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(payment.vendor_transfer_amount)}</span>
          </div>
          {#if toNum(payment.bank_fee_amount) > 0}
            <div class="flex justify-between">
              <span class="text-[#747775] dark:text-[#9aa0a6]">Biaya Bank ({payment.bank_fee_coa_code})</span>
              <span class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(payment.bank_fee_amount)}</span>
            </div>
          {/if}
          <div class="flex justify-between border-t border-[#e1e5ea] dark:border-[#3c4043] pt-1.5 text-sm font-bold">
            <span class="text-[#1f1f1f] dark:text-[#e3e3e3]">Total Kas/Bank Keluar</span>
            <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{formatCurrency(payment.net_cash_amount)}</span>
          </div>
        </div>
      </div>

      <!-- Maker-Checker Audit Trail -->
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11px] p-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a]/70 border border-[#e1e5ea] dark:border-[#3c4043]">
        <div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">Dibuat</div>
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{payment.created_by}</div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">{formatDateTime(payment.created_at)}</div>
        </div>
        <div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">Diajukan</div>
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{payment.submitted_by || '-'}</div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">{formatDateTime(payment.submitted_at)}</div>
        </div>
        <div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">Disetujui</div>
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{payment.approved_by || '-'}</div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">{formatDateTime(payment.approved_at)}</div>
        </div>
        <div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">Diposting</div>
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{payment.posted_by || '-'}</div>
          <div class="text-[#747775] dark:text-[#9aa0a6]">{formatDateTime(payment.posted_at)}</div>
        </div>
      </div>

      {#if payment.void_reason}
        <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-200">
          <strong>Alasan Void ({payment.voided_by}, Rev. Date: {formatDate(payment.reversal_date)}):</strong> {payment.void_reason}
        </div>
      {/if}
      {#if payment.rejection_reason}
        <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-200">
          <strong>Alasan Penolakan ({payment.rejected_by}):</strong> {payment.rejection_reason}
        </div>
      {/if}
      {#if payment.cancel_reason}
        <div class="p-3 rounded-2xl bg-zinc-100 dark:bg-zinc-800 border border-zinc-200 dark:border-zinc-700 text-zinc-800 dark:text-zinc-200">
          <strong>Alasan Pembatalan ({payment.cancelled_by}):</strong> {payment.cancel_reason}
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose}>Tutup</M3Button>
    {#if payment}
      <M3Button variant="tonal" onclick={handlePrint}>
        <Printer class="w-4 h-4" />
        Cetak BKK
      </M3Button>
    {/if}
  {/snippet}
</M3Modal>

{#if isOpen && payment}
  <BKKPrintSheet {payment} {journalEntryNumber} />
{/if}

<JournalDetailModal
  isOpen={isJournalModalOpen}
  journal={linkedJournal}
  onClose={() => {
    isJournalModalOpen = false;
    linkedJournal = null;
  }}
/>
