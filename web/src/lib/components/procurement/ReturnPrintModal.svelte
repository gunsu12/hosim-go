<script lang="ts">
  import { Printer } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { formatIDR } from './utils';
  import type { ReturnRecord } from '$lib/types/procurement';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    returnDoc: ReturnRecord | null;
    supplierName?: string;
    storageName?: string;
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
  }

  let {
    isOpen = false,
    returnDoc = null,
    supplierName = '',
    storageName = '',
    catalogItems = [],
    onClose,
  }: Props = $props();

  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));

  const resolutionLabel: Record<string, string> = {
    CREDIT_NOTE: 'Nota Kredit / Potong Faktur (2118)',
    REPLACEMENT: 'Tukar Guling / Barang Pengganti (1139)',
    GRIR_REDUCTION: 'Potong GR-IR Pra-Faktur (2119)',
    CASH_REFUND: 'Pengembalian Dana Tunai / Transfer (1129)',
  };

  const watermarkText = $derived.by(() => {
    if (!returnDoc) return '';
    if (returnDoc.status === 'CANCELLED') return 'DIBATALKAN';
    if (returnDoc.status === 'DRAFT') return 'DRAFT — BELUM POSTED';
    return '';
  });

  function triggerPrint() {
    window.print();
  }
</script>

<M3Modal
  {isOpen}
  title="Cetak Berita Acara / Nota Retur Pembelian"
  subtitle={returnDoc ? `${returnDoc.return_number} • ${resolutionLabel[returnDoc.resolution_type] || returnDoc.resolution_type}` : ''}
  size="4xl"
  icon={Printer}
  zIndexClass="z-[70]"
  {onClose}
>
  {#if returnDoc}
    <div class="ret-print-sheet relative bg-white text-slate-900 border border-slate-300 rounded-lg p-6 text-xs space-y-4 overflow-hidden">
      {#if watermarkText}
        <div class="pointer-events-none select-none absolute inset-0 flex items-center justify-center opacity-15 z-0">
          <span class="text-5xl font-black tracking-widest uppercase border-4 border-current px-6 py-3 -rotate-12 {returnDoc.status === 'CANCELLED' ? 'text-red-700' : 'text-slate-700'}">
            {watermarkText}
          </span>
        </div>
      {/if}

      <div class="relative z-10 space-y-4">
        <div class="flex items-start justify-between border-b-2 border-slate-800 pb-3">
          <div>
            <h2 class="text-base font-bold uppercase tracking-tight">BERITA ACARA / NOTA RETUR PEMBELIAN</h2>
            <p class="text-[11px] text-slate-600">Rumah Sakit HOSIM — Instalasi Farmasi & Logistik Gudang</p>
            <p class="text-[11px] font-semibold mt-0.5">{resolutionLabel[returnDoc.resolution_type] || returnDoc.resolution_type}</p>
          </div>
          <div class="text-right">
            <div class="font-mono font-bold text-sm">{returnDoc.return_number}</div>
            <div>Tgl Retur: <span class="font-mono">{returnDoc.return_date}</span></div>
            <div>Status: <span class="font-semibold">{returnDoc.status} ({returnDoc.settlement_status})</span></div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="space-y-0.5">
            <div><span class="text-slate-500">Pemasok / PBF:</span> <strong>{supplierName || returnDoc.supplier_id}</strong></div>
            <div><span class="text-slate-500">Gudang Asal:</span> <strong>{storageName || returnDoc.storage_id}</strong></div>
            <div><span class="text-slate-500">Alasan Retur:</span> {returnDoc.reason}</div>
          </div>
          <div class="space-y-0.5">
            <div><span class="text-slate-500">Akun Kliring Retur:</span> <span class="font-mono font-semibold">{returnDoc.credit_coa_code}</span></div>
            {#if returnDoc.vendor_credit_note_number}
              <div><span class="text-slate-500">No. Nota Kredit PBF:</span> <span class="font-mono">{returnDoc.vendor_credit_note_number}</span></div>
            {/if}
            {#if returnDoc.tax_return_note_number}
              <div><span class="text-slate-500">No. Nota Retur PPN:</span> <span class="font-mono">{returnDoc.tax_return_note_number}</span></div>
            {/if}
          </div>
        </div>

        <table class="w-full border-collapse border border-slate-400 text-[11px]">
          <thead>
            <tr class="bg-slate-100">
              <th class="border border-slate-400 px-2 py-1.5 text-center w-8">No</th>
              <th class="border border-slate-400 px-2 py-1.5 text-left">Nama Barang</th>
              <th class="border border-slate-400 px-2 py-1.5 text-left">Batch</th>
              <th class="border border-slate-400 px-2 py-1.5 text-center">ED</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">Qty (Base)</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">HPP/Base</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">PPN</th>
              <th class="border border-slate-400 px-2 py-1.5 text-right">Total</th>
            </tr>
          </thead>
          <tbody>
            {#each returnDoc.items || [] as it, idx (it.id)}
              <tr>
                <td class="border border-slate-400 px-2 py-1.5 text-center">{idx + 1}</td>
                <td class="border border-slate-400 px-2 py-1.5">{itemMap.get(it.item_id)?.name || it.item_id}</td>
                <td class="border border-slate-400 px-2 py-1.5 font-mono">{it.batch_number}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-center font-mono">{it.expired_date}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{Number(it.return_qty)} {it.unit_name} ({Number(it.base_qty)})</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{formatIDR(it.unit_hpp_snapshot)}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono">{formatIDR(it.tax_amount ?? 0)}</td>
                <td class="border border-slate-400 px-2 py-1.5 text-right font-mono font-semibold">{formatIDR(it.line_total)}</td>
              </tr>
            {/each}
          </tbody>
        </table>

        <div class="flex justify-end">
          <div class="w-72 border border-slate-400 p-2.5 space-y-1 text-[11px]">
            <div class="flex justify-between"><span>DPP (Subtotal)</span><span class="font-mono">{formatIDR(returnDoc.subtotal ?? returnDoc.total_amount)}</span></div>
            {#if Number(returnDoc.tax_amount || 0) > 0}
              <div class="flex justify-between"><span>PPN Retur</span><span class="font-mono">{formatIDR(returnDoc.tax_amount ?? 0)}</span></div>
            {/if}
            <div class="flex justify-between font-bold text-xs border-t border-slate-800 pt-1">
              <span>Total Retur</span>
              <span class="font-mono">{formatIDR(returnDoc.total_amount)}</span>
            </div>
          </div>
        </div>

        <div class="grid grid-cols-3 gap-6 pt-6 text-center text-[11px]">
          <div>
            <div class="text-slate-600">Dibuat Oleh (Gudang),</div>
            <div class="h-14"></div>
            <div class="border-t border-slate-500 inline-block px-6 pt-1">{returnDoc.posted_by || returnDoc.created_by}</div>
          </div>
          <div>
            <div class="text-slate-600">Disetujui Oleh (Keuangan),</div>
            <div class="h-14"></div>
            <div class="border-t border-slate-500 inline-block px-6 pt-1">( ...................... )</div>
          </div>
          <div>
            <div class="text-slate-600">Diterima Oleh (PBF / Sales),</div>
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
    .ret-print-sheet,
    .ret-print-sheet * {
      visibility: visible;
    }
    .ret-print-sheet {
      position: fixed;
      inset: 0;
      width: 100%;
      background: white;
      border: none;
      z-index: 999999;
    }
  }
</style>
