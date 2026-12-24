<script lang="ts">
  import { Printer } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { formatIDR } from './utils';
  import type { GRNRecord } from '$lib/types/procurement';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    grn: GRNRecord | null;
    supplierName?: string;
    storageName?: string;
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
  }

  let {
    isOpen = false,
    grn = null,
    supplierName = '',
    storageName = '',
    catalogItems = [],
    onClose,
  }: Props = $props();

  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));

  const typeLabel: Record<string, string> = {
    PO_RECEIPT: 'Penerimaan Barang (PO)',
    DIRECT_CASH: 'Pembelian Tunai Langsung',
    DONATION: 'Penerimaan Donasi / Hibah',
    RETURN_REPLACEMENT: 'Penerimaan Barang Pengganti',
  };

  const watermarkText = $derived.by(() => {
    if (!grn) return '';
    if (grn.status === 'CANCELLED') return 'DIBATALKAN';
    if (grn.status === 'DRAFT') return 'DRAFT — BELUM POSTED';
    return '';
  });

  function triggerPrint() {
    window.print();
  }
</script>

<M3Modal
  {isOpen}
  title="Cetak Bukti Penerimaan Barang / BAST"
  subtitle={grn ? `${grn.grn_number} • ${typeLabel[grn.receipt_type] || grn.receipt_type}` : ''}
  size="4xl"
  icon={Printer}
  zIndexClass="z-[70]"
  {onClose}
>
  {#if grn}
    <div class="grn-print-sheet relative bg-white text-slate-900 border border-slate-300 rounded-lg p-6 text-xs space-y-4 overflow-hidden">
      {#if watermarkText}
        <div class="pointer-events-none select-none absolute inset-0 flex items-center justify-center opacity-15 z-0">
          <span class="text-5xl font-black tracking-widest uppercase border-4 border-current px-6 py-3 -rotate-12 {grn.status === 'CANCELLED' ? 'text-red-700' : 'text-slate-700'}">
            {watermarkText}
          </span>
        </div>
      {/if}

      <div class="relative z-10 space-y-4">
        <div class="flex items-start justify-between border-b-2 border-slate-800 pb-3">
          <div>
            <h2 class="text-base font-bold uppercase tracking-tight">BUKTI PENERIMAAN BARANG (GRN / BAST)</h2>
            <p class="text-[11px] text-slate-600">Rumah Sakit HOSIM — Instalasi Farmasi & Logistik Gudang</p>
            <p class="text-[11px] font-semibold mt-0.5">{typeLabel[grn.receipt_type] || grn.receipt_type}</p>
          </div>
          <div class="text-right">
            <div class="font-mono font-bold text-sm">{grn.grn_number}</div>
            <div>Tgl Terima: <span class="font-mono">{grn.received_date}</span></div>
            <div>Status: <span class="font-semibold">{grn.status}</span></div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="space-y-0.5">
            <div><span class="text-slate-500">Pemasok / Pemberi:</span> <strong>{supplierName || grn.donor_name || '-'}</strong></div>
            <div><span class="text-slate-500">No. Surat Jalan / Nota:</span> <span class="font-mono font-semibold">{grn.delivery_note_number}</span></div>
            {#if grn.journal_entry_id}
              <div><span class="text-slate-500">Ref. Jurnal:</span> <span class="font-mono">{grn.journal_entry_id}</span></div>
            {/if}
          </div>
          <div class="space-y-0.5">
            <div><span class="text-slate-500">Gudang Penerima:</span> <strong>{storageName || '-'}</strong></div>
            <div><span class="text-slate-500">Akun Kliring / Kas:</span> <span class="font-mono">{grn.receipt_type === 'DIRECT_CASH' ? (grn.cash_coa_code || '1112') : grn.receipt_type === 'DONATION' ? (grn.donation_coa_code || '4301') : grn.gr_ir_coa_code}</span></div>
            <div><span class="text-slate-500">PPN Kapitalisasi:</span> {grn.is_tax_capitalized ? 'Ya (Masuk HPP)' : 'Tidak (PPN Masukan Terpisah)'}</div>
          </div>
        </div>

        <table class="w-full border-collapse border border-slate-400 text-[11px]">
          <thead>
            <tr class="bg-slate-100">
              <th class="border border-slate-400 px-2 py-1.5 text-center w-8">No</th>
              <th class="border border-slate-400 px-2 py-1.5 text-left">Nama Barang</th>
              <th class="border border-slate-400 px-2 py-1.5 text-left">Batch / Serial</th>
              <th class="border border-slate-400 px-2 py-1.5 text-center">ED</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">Qty (Base)</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">Harga</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">HPP/Base</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">Total</th>
            </tr>
          </thead>
          <tbody>
            {#each grn.items || [] as it, idx (it.id)}
              <tr>
                <td class="border border-slate-400 px-2 py-1.5 text-center">{idx + 1}</td>
                <td class="border border-slate-400 px-2 py-1.5">
                  <div class="font-medium">{itemMap.get(it.item_id)?.name || it.item_id}</div>
                  {#if it.is_bonus}
                    <span class="text-[10px] font-semibold text-emerald-700">[BONUS / HPP 0]</span>
                  {/if}
                </td>
                <td class="border border-slate-400 px-2 py-1.5 font-mono">{it.batch_number || it.serial_number || '-'}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-center font-mono">{it.expired_date || '-'}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{Number(it.received_qty)} {it.unit_name} ({Number(it.base_qty)})</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{formatIDR(it.unit_price)}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{formatIDR(it.base_hpp)}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono font-semibold">{formatIDR(it.line_total)}</td>
              </tr>
            {/each}
          </tbody>
        </table>

        <div class="flex justify-end">
          <div class="w-72 border border-slate-400 p-2.5 space-y-1 text-[11px]">
            <div class="flex justify-between"><span>Subtotal</span><span class="font-mono">{formatIDR(grn.subtotal)}</span></div>
            {#if Number(grn.discount_amount) > 0}
              <div class="flex justify-between"><span>Diskon</span><span class="font-mono">-{formatIDR(grn.discount_amount)}</span></div>
            {/if}
            {#if Number(grn.tax_amount) > 0}
              <div class="flex justify-between"><span>PPN</span><span class="font-mono">{formatIDR(grn.tax_amount)}</span></div>
            {/if}
            {#if Number(grn.additional_cost_amount) > 0}
              <div class="flex justify-between"><span>Biaya Tambahan</span><span class="font-mono">{formatIDR(grn.additional_cost_amount)}</span></div>
            {/if}
            <div class="flex justify-between font-bold text-xs border-t border-slate-800 pt-1">
              <span>Total Penerimaan</span>
              <span class="font-mono">{formatIDR(grn.total_amount)}</span>
            </div>
          </div>
        </div>

        {#if grn.notes}
          <div class="border border-slate-300 p-2 text-[11px]">
            <span class="font-semibold">Catatan:</span> {grn.notes}
          </div>
        {/if}

        <div class="grid grid-cols-3 gap-6 pt-6 text-center text-[11px]">
          <div>
            <div class="text-slate-600">Diserahkan Oleh (Pengirim),</div>
            <div class="h-14"></div>
            <div class="border-t border-slate-500 inline-block px-6 pt-1">( ...................... )</div>
          </div>
          <div>
            <div class="text-slate-600">Diterima Oleh (Gudang),</div>
            <div class="h-14"></div>
            <div class="border-t border-slate-500 inline-block px-6 pt-1">{grn.posted_by || grn.created_by}</div>
          </div>
          <div>
            <div class="text-slate-600">Mengetahui (Ka. Logistik/Farmasi),</div>
            <div class="h-14"></div>
            <div class="border-t border-slate-500 inline-block px-6 pt-1">( ...................... )</div>
          </div>
        </div>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    <div class="flex items-center justify-end gap-2 print:hidden">
      <M3Button variant="outlined" onclick={onClose}>Tutup</M3Button>
      <M3Button variant="filled" onclick={triggerPrint}>
        <Printer class="w-4 h-4 mr-1.5" />
        Cetak Sekarang
      </M3Button>
    </div>
  {/snippet}
</M3Modal>

<style>
  @media print {
    :global(body *) {
      visibility: hidden;
    }
    .grn-print-sheet,
    .grn-print-sheet * {
      visibility: visible;
    }
    .grn-print-sheet {
      position: fixed;
      inset: 0;
      width: 100%;
      background: white;
      border: none;
      z-index: 999999;
    }
  }
</style>
