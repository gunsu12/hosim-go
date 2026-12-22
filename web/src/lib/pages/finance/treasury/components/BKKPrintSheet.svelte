<script lang="ts">
  import type { APPaymentRecord } from '$lib/types/finance/treasury';
  import { formatCurrency, formatDate, PAYMENT_METHOD_LABEL, toNum } from '../formatters';

  interface Props {
    payment: APPaymentRecord;
    journalEntryNumber?: string | null;
  }

  let { payment, journalEntryNumber = null }: Props = $props();

  const watermarkText = $derived.by(() => {
    if (payment.status === 'VOIDED') return 'VOID — DIBATALKAN';
    if (payment.status !== 'POSTED') return 'DRAFT — BELUM SAH';
    return '';
  });
</script>

<div class="bkk-print-sheet hidden print:block relative bg-white text-black p-8 font-sans">
  {#if watermarkText}
    <div class="pointer-events-none fixed inset-0 flex items-center justify-center z-0 opacity-15 select-none">
      <span class="text-6xl font-black tracking-widest uppercase border-8 border-current px-8 py-4 -rotate-30 {payment.status === 'VOIDED' ? 'text-red-700' : 'text-slate-700'}">
        {watermarkText}
      </span>
    </div>
  {/if}

  <div class="relative z-10 flex flex-col gap-5">
    <!-- Kop RS -->
    <div class="flex items-start justify-between border-b-2 border-black pb-3">
      <div>
        <h1 class="text-lg font-extrabold tracking-tight">BUKTI KAS / BANK KELUAR (BKK)</h1>
        <p class="text-xs text-slate-600">Rumah Sakit HOSIM — Bagian Keuangan & Treasury</p>
      </div>
      <div class="text-right text-xs">
        <div class="font-mono font-bold text-sm">{payment.payment_number}</div>
        <div>Tanggal: {formatDate(payment.payment_date)}</div>
        {#if journalEntryNumber}
          <div class="font-mono text-[11px]">Jurnal: {journalEntryNumber}</div>
        {/if}
      </div>
    </div>

    <!-- Header Info -->
    <div class="grid grid-cols-2 gap-4 text-xs">
      <div class="flex flex-col gap-1">
        <div><span class="font-semibold">Dibayarkan Kepada:</span> {payment.supplier_name || payment.supplier_id}</div>
        <div><span class="font-semibold">Kode Pemasok:</span> <span class="font-mono">{payment.supplier_code || '-'}</span></div>
        <div><span class="font-semibold">Status Dokumen:</span> {payment.status}</div>
      </div>
      <div class="flex flex-col gap-1">
        <div><span class="font-semibold">Akun Kas / Bank:</span> <span class="font-mono">{payment.treasury_coa_code}</span> {payment.treasury_coa_name || ''}</div>
        <div><span class="font-semibold">Metode Pembayaran:</span> {PAYMENT_METHOD_LABEL[payment.payment_method] || payment.payment_method}</div>
        <div><span class="font-semibold">No. Referensi / Bukti:</span> <span class="font-mono">{payment.reference_number || '-'}</span></div>
      </div>
    </div>

    <!-- Allocations Table -->
    <table class="w-full text-xs border-collapse border border-slate-400">
      <thead>
        <tr class="bg-slate-100">
          <th class="border border-slate-400 px-2 py-1.5 text-left w-10">No</th>
          <th class="border border-slate-400 px-2 py-1.5 text-left">No. Faktur Pembelian</th>
          <th class="border border-slate-400 px-2 py-1.5 text-left">Akun Hutang</th>
          <th class="border border-slate-400 px-2 py-1.5 text-left">Catatan</th>
          <th class="border border-slate-400 px-2 py-1.5 text-right">Nominal Alokasi</th>
        </tr>
      </thead>
      <tbody>
        {#each payment.allocations as al, idx (al.id)}
          <tr>
            <td class="border border-slate-400 px-2 py-1.5">{idx + 1}</td>
            <td class="border border-slate-400 px-2 py-1.5 font-mono">{al.invoice_number}</td>
            <td class="border border-slate-400 px-2 py-1.5 font-mono">{al.payable_coa_code}</td>
            <td class="border border-slate-400 px-2 py-1.5">{al.notes || '-'}</td>
            <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{formatCurrency(al.allocated_amount)}</td>
          </tr>
        {/each}
      </tbody>
    </table>

    <!-- Summary -->
    <div class="flex justify-end">
      <div class="w-80 text-xs flex flex-col gap-1 border border-slate-400 p-3">
        <div class="flex justify-between">
          <span>Total Alokasi Faktur</span>
          <span class="font-mono font-semibold">{formatCurrency(payment.total_allocated_amount)}</span>
        </div>
        {#if toNum(payment.early_discount_amount) > 0}
          <div class="flex justify-between">
            <span>Diskon Pelunasan ({payment.early_discount_coa_code})</span>
            <span class="font-mono">-{formatCurrency(payment.early_discount_amount)}</span>
          </div>
        {/if}
        {#if toNum(payment.withholding_tax_amount) > 0}
          <div class="flex justify-between">
            <span>Potongan PPh {payment.withholding_tax_type || ''} ({payment.withholding_tax_coa_code})</span>
            <span class="font-mono">-{formatCurrency(payment.withholding_tax_amount)}</span>
          </div>
        {/if}
        <div class="flex justify-between border-t border-slate-300 pt-1">
          <span class="font-semibold">Transfer ke Vendor</span>
          <span class="font-mono font-semibold">{formatCurrency(payment.vendor_transfer_amount)}</span>
        </div>
        {#if toNum(payment.bank_fee_amount) > 0}
          <div class="flex justify-between">
            <span>Biaya Admin Bank ({payment.bank_fee_coa_code})</span>
            <span class="font-mono">{formatCurrency(payment.bank_fee_amount)}</span>
          </div>
        {/if}
        <div class="flex justify-between border-t-2 border-black pt-1.5 text-sm font-bold">
          <span>Total Kas / Bank Keluar</span>
          <span class="font-mono">{formatCurrency(payment.net_cash_amount)}</span>
        </div>
      </div>
    </div>

    {#if payment.notes}
      <div class="text-xs border border-slate-300 p-2">
        <span class="font-semibold">Catatan:</span> {payment.notes}
      </div>
    {/if}

    <!-- Signature Blocks -->
    <div class="grid grid-cols-4 gap-4 text-xs text-center pt-6">
      <div class="flex flex-col gap-12">
        <span class="font-semibold">Dibuat Oleh</span>
        <span class="border-t border-black pt-1">{payment.created_by || '(................)'}</span>
      </div>
      <div class="flex flex-col gap-12">
        <span class="font-semibold">Disetujui Oleh</span>
        <span class="border-t border-black pt-1">{payment.approved_by || '(................)'}</span>
      </div>
      <div class="flex flex-col gap-12">
        <span class="font-semibold">Dibayar Oleh</span>
        <span class="border-t border-black pt-1">{payment.posted_by || '(................)'}</span>
      </div>
      <div class="flex flex-col gap-12">
        <span class="font-semibold">Diterima Oleh</span>
        <span class="border-t border-black pt-1">(................)</span>
      </div>
    </div>
  </div>
</div>

<style>
  @media print {
    :global(body *) {
      visibility: hidden;
    }
    .bkk-print-sheet,
    .bkk-print-sheet * {
      visibility: visible;
    }
    .bkk-print-sheet {
      position: fixed;
      inset: 0;
      width: 100%;
      background: white;
      z-index: 999999;
    }
  }
</style>
