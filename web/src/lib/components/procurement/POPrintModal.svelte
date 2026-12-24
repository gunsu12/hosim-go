<script lang="ts">
  import { Printer } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import {
    PO_CATEGORY_LABEL,
    PURCHASE_TYPE_LABEL,
    DELIVERY_TERM_LABEL,
    formatIDR,
    formatPaymentTermDue,
  } from './poHelpers';
  import type { PORecord, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  type PrintVariantKey =
    | 'DRAFT_WITH_PRICE'
    | 'DRAFT_NO_PRICE'
    | 'DRAFT_NON_ROUTINE_WITH_PRICE'
    | 'DRAFT_NON_ROUTINE_NO_PRICE'
    | 'OFFICIAL_WITH_PRICE'
    | 'OFFICIAL_NO_PRICE'
    | 'OFFICIAL_NON_ROUTINE_WITH_PRICE'
    | 'OFFICIAL_NON_ROUTINE_NO_PRICE';

  interface PrintOption {
    key: PrintVariantKey;
    label: string;
    isDraft: boolean;
    showPrice: boolean;
    isNonRoutine: boolean;
  }

  const PRINT_OPTIONS: PrintOption[] = [
    { key: 'DRAFT_WITH_PRICE', label: 'Bukti Pemesanan Barang Dengan Harga DRAFT', isDraft: true, showPrice: true, isNonRoutine: false },
    { key: 'DRAFT_NO_PRICE', label: 'Bukti Pemesanan Barang Tanpa Harga DRAFT', isDraft: true, showPrice: false, isNonRoutine: false },
    { key: 'DRAFT_NON_ROUTINE_WITH_PRICE', label: 'Bukti Pemesanan Barang Dengan Harga DRAFT (NON RUTIN)', isDraft: true, showPrice: true, isNonRoutine: true },
    { key: 'DRAFT_NON_ROUTINE_NO_PRICE', label: 'Bukti Pemesanan Barang Tanpa Harga DRAFT (NON RUTIN)', isDraft: true, showPrice: false, isNonRoutine: true },
    { key: 'OFFICIAL_WITH_PRICE', label: 'Bukti Pemesanan Barang Dengan Harga', isDraft: false, showPrice: true, isNonRoutine: false },
    { key: 'OFFICIAL_NO_PRICE', label: 'Bukti Pemesanan Barang Tanpa Harga', isDraft: false, showPrice: false, isNonRoutine: false },
    { key: 'OFFICIAL_NON_ROUTINE_WITH_PRICE', label: 'Bukti Pemesanan Barang Dengan Harga (NON RUTIN)', isDraft: false, showPrice: true, isNonRoutine: true },
    { key: 'OFFICIAL_NON_ROUTINE_NO_PRICE', label: 'Bukti Pemesanan Barang Tanpa Harga (NON RUTIN)', isDraft: false, showPrice: false, isNonRoutine: true },
  ];

  interface Props {
    isOpen: boolean;
    po: PORecord | null;
    supplier?: SupplierRecord | null;
    storage?: StorageRecord | null;
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
  }

  let {
    isOpen = false,
    po = null,
    supplier = null,
    storage = null,
    catalogItems = [],
    onClose,
  }: Props = $props();

  let selectedVariant = $state<PrintVariantKey>('OFFICIAL_WITH_PRICE');

  $effect(() => {
    if (isOpen && po) {
      const isDraftStatus = po.status === 'DRAFT' || po.status === 'SUBMITTED';
      const isNonRoutine = po.purchase_type === 'NON_ROUTINE';
      if (isDraftStatus) {
        selectedVariant = isNonRoutine ? 'DRAFT_NON_ROUTINE_WITH_PRICE' : 'DRAFT_WITH_PRICE';
      } else {
        selectedVariant = isNonRoutine ? 'OFFICIAL_NON_ROUTINE_WITH_PRICE' : 'OFFICIAL_WITH_PRICE';
      }
    }
  });

  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const activeOption = $derived(
    PRINT_OPTIONS.find((o) => o.key === selectedVariant) || PRINT_OPTIONS[4],
  );
  const isSpecialSP = $derived(
    po != null &&
      ['NARCOTIC', 'PSYCHOTROPIC', 'PRECURSOR', 'OOT'].includes(po.order_category),
  );

  function triggerPrint() {
    window.print();
  }
</script>

<M3Modal
  {isOpen}
  title="Cetak Bukti Pemesanan Barang / Surat Pesanan"
  subtitle={po ? `${po.po_number} • ${PO_CATEGORY_LABEL[po.order_category]}` : ''}
  size="4xl"
  icon={Printer}
  zIndexClass="z-[70]"
  {onClose}
>
  {#if po}
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <!-- Panel Kiri: Pilihan Format Cetak -->
      <div class="lg:col-span-4 space-y-2 border-r border-slate-200 dark:border-slate-700 pr-4 print:hidden">
        <p class="text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
          Pilih Format Cetakan
        </p>
        {#each PRINT_OPTIONS as opt (opt.key)}
          <label
            class={`flex items-start gap-2.5 p-2 rounded-lg cursor-pointer text-sm transition-colors ${
              selectedVariant === opt.key
                ? 'bg-primary/10 text-primary font-medium'
                : 'hover:bg-slate-50 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-200'
            }`}
          >
            <input
              type="radio"
              name="po_print_variant"
              class="radio radio-xs radio-primary mt-0.5"
              value={opt.key}
              bind:group={selectedVariant}
            />
            <span class="leading-snug">{opt.label}</span>
          </label>
        {/each}

        {#if isSpecialSP}
          <div class="mt-3 p-3 rounded-lg bg-amber-50 border border-amber-200 text-xs text-amber-900">
            <strong>Surat Pesanan Khusus BPOM:</strong> Blok tanda tangan Apoteker Penanggung Jawab & Nomor SIPA ditampilkan otomatis pada dokumen ini.
          </div>
        {/if}
      </div>

      <!-- Panel Kanan: Live Print Preview -->
      <div class="lg:col-span-8">
        <div
          id="po-print-area"
          class="relative bg-white text-slate-900 border border-slate-300 rounded-lg p-6 shadow-sm text-xs space-y-4 overflow-hidden"
        >
          {#if activeOption.isDraft}
            <div class="pointer-events-none select-none absolute inset-0 flex items-center justify-center opacity-10">
              <span class="text-7xl font-black tracking-widest -rotate-12 text-slate-800">
                DRAFT
              </span>
            </div>
          {/if}

          <div class="flex items-start justify-between border-b-2 border-slate-800 pb-3">
            <div>
              <h2 class="text-base font-bold tracking-tight uppercase">
                {#if isSpecialSP}
                  SURAT PESANAN {po.order_category}
                {:else}
                  BUKTI PEMESANAN BARANG {activeOption.isNonRoutine ? '(NON RUTIN)' : ''}
                {/if}
              </h2>
              <p class="text-[11px] text-slate-600 mt-0.5">
                {activeOption.label}
              </p>
            </div>
            <div class="text-right">
              <div class="font-mono font-bold text-sm">{po.po_number}</div>
              <div class="text-[11px] text-slate-600">Tanggal: {po.order_date}</div>
              {#if po.is_cito}
                <span class="inline-block mt-1 px-2 py-0.5 bg-red-600 text-white font-bold rounded text-[10px]">
                  CITO
                </span>
              {/if}
            </div>
          </div>

          <div class="grid grid-cols-2 gap-4 bg-slate-50 p-3 rounded border border-slate-200">
            <div class="space-y-1">
              <div><span class="text-slate-500">Kepada Yth. PBF/Supplier:</span></div>
              <div class="font-semibold text-sm">{supplier?.name || po.supplier_id}</div>
              {#if supplier?.address}
                <div class="text-[11px] text-slate-600">{supplier.address}</div>
              {/if}
              {#if supplier?.pbf_license_number}
                <div class="text-[11px] text-slate-600">Izin PBF: {supplier.pbf_license_number}</div>
              {/if}
            </div>
            <div class="space-y-1">
              <div><span class="text-slate-500">Gudang Tujuan:</span> <strong>{storage?.name || po.target_storage_id || '-'}</strong></div>
              <div><span class="text-slate-500">Jenis / Franco:</span> {PURCHASE_TYPE_LABEL[po.purchase_type || 'ROUTINE']} • {DELIVERY_TERM_LABEL[po.delivery_term || 'BUYER_WAREHOUSE']}</div>
              <div><span class="text-slate-500">Termin:</span> {po.payment_term_days} Hari {#if po.payment_terms_note}({po.payment_terms_note}){/if}</div>
              {#if po.expired_date}
                <div><span class="text-slate-500">Berlaku s/d:</span> {po.expired_date}</div>
              {/if}
            </div>
          </div>

          <table class="w-full border-collapse border border-slate-300 text-[11px]">
            <thead>
              <tr class="bg-slate-100">
                <th class="border border-slate-300 px-2 py-1.5 text-left w-8">No</th>
                <th class="border border-slate-300 px-2 py-1.5 text-left">Item</th>
                <th class="border border-slate-300 px-2 py-1.5 text-right w-16">Qty</th>
                <th class="border border-slate-300 px-2 py-1.5 text-left w-20">Satuan</th>
                {#if activeOption.showPrice}
                  <th class="border border-slate-300 px-2 py-1.5 text-right w-24">Harga</th>
                  <th class="border border-slate-300 px-2 py-1.5 text-right w-16">Disc 1/2</th>
                  <th class="border border-slate-300 px-2 py-1.5 text-right w-28">Sub Total</th>
                {/if}
              </tr>
            </thead>
            <tbody>
              {#each po.items || [] as it, idx (it.id)}
                {@const cat = itemMap.get(it.item_id)}
                <tr>
                  <td class="border border-slate-300 px-2 py-1.5 text-center">{idx + 1}</td>
                  <td class="border border-slate-300 px-2 py-1.5">
                    <div class="font-medium">
                      {cat ? `${cat.code} — ${cat.name}` : it.item_id}
                      {#if it.is_bonus}
                        <span class="ml-1 px-1 py-0.5 bg-emerald-100 text-emerald-800 rounded text-[9px] font-bold">BONUS</span>
                      {/if}
                    </div>
                    {#if it.specifications}
                      <div class="text-[10px] text-slate-500">Spek: {it.specifications}</div>
                    {/if}
                  </td>
                  <td class="border border-slate-300 px-2 py-1.5 text-right font-mono">{it.ordered_qty}</td>
                  <td class="border border-slate-300 px-2 py-1.5">{it.unit_name} (x{it.conversion_factor})</td>
                  {#if activeOption.showPrice}
                    <td class="border border-slate-300 px-2 py-1.5 text-right font-mono">
                      {it.is_bonus ? 'Rp 0 (BONUS)' : formatIDR(it.unit_price)}
                    </td>
                    <td class="border border-slate-300 px-2 py-1.5 text-right font-mono">
                      {it.is_bonus ? '-' : `${it.discount_percent}% / ${it.discount_2_percent || 0}%`}
                    </td>
                    <td class="border border-slate-300 px-2 py-1.5 text-right font-mono font-semibold">
                      {it.is_bonus ? 'Rp 0' : formatIDR(it.line_total)}
                    </td>
                  {/if}
                </tr>
              {/each}
            </tbody>
          </table>

          {#if activeOption.showPrice}
            <div class="flex justify-end">
              <div class="w-64 space-y-1 text-[11px] bg-slate-50 p-3 rounded border border-slate-200">
                <div class="flex justify-between">
                  <span class="text-slate-600">Subtotal Bruto</span>
                  <span class="font-mono">{formatIDR(po.subtotal)}</span>
                </div>
                <div class="flex justify-between">
                  <span class="text-slate-600">Total Diskon</span>
                  <span class="font-mono">- {formatIDR(po.discount_amount)}</span>
                </div>
                <div class="flex justify-between">
                  <span class="text-slate-600">PPN</span>
                  <span class="font-mono">{formatIDR(po.tax_amount)}</span>
                </div>
                {#if Number(po.additional_cost_amount || 0) > 0}
                  <div class="flex justify-between">
                    <span class="text-slate-600">Biaya Tambahan</span>
                    <span class="font-mono">{formatIDR(po.additional_cost_amount)}</span>
                  </div>
                {/if}
                <div class="flex justify-between font-bold text-sm border-t border-slate-300 pt-1.5 mt-1">
                  <span>Grand Total</span>
                  <span class="font-mono">{formatIDR(po.total_amount)}</span>
                </div>
              </div>
            </div>
          {/if}

          {#if po.use_installment_terms && (po.payment_terms?.length ?? 0) > 0}
            <div class="space-y-1">
              <div class="font-semibold text-[11px] text-slate-700">Jadwal Termin Pembayaran ({po.payment_terms?.length} Tahap):</div>
              <table class="w-full border-collapse border border-slate-300 text-[10px]">
                <thead>
                  <tr class="bg-slate-100">
                    <th class="border border-slate-300 px-2 py-1 text-center w-8">#</th>
                    <th class="border border-slate-300 px-2 py-1 text-left">Termin</th>
                    <th class="border border-slate-300 px-2 py-1 text-right w-16">%</th>
                    {#if activeOption.showPrice}
                      <th class="border border-slate-300 px-2 py-1 text-right w-28">Nominal</th>
                    {/if}
                    <th class="border border-slate-300 px-2 py-1 text-left">Pemicu / Jatuh Tempo</th>
                    <th class="border border-slate-300 px-2 py-1 text-left">Catatan</th>
                  </tr>
                </thead>
                <tbody>
                  {#each po.payment_terms || [] as pt (pt.id)}
                    <tr>
                      <td class="border border-slate-300 px-2 py-1 text-center font-mono">{pt.term_sequence}</td>
                      <td class="border border-slate-300 px-2 py-1 font-medium">{pt.term_name}</td>
                      <td class="border border-slate-300 px-2 py-1 text-right font-mono">{Number(pt.percentage).toFixed(2)}%</td>
                      {#if activeOption.showPrice}
                        <td class="border border-slate-300 px-2 py-1 text-right font-mono font-semibold">{formatIDR(pt.amount)}</td>
                      {/if}
                      <td class="border border-slate-300 px-2 py-1">{formatPaymentTermDue(pt)}</td>
                      <td class="border border-slate-300 px-2 py-1 text-slate-600">{pt.notes || '-'}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}

          <div class="grid grid-cols-2 gap-8 pt-6 text-center text-[11px]">
            <div>
              <div class="text-slate-600">Dibuat Oleh,</div>
              <div class="h-14"></div>
              <div class="font-semibold border-t border-slate-400 inline-block px-6 pt-1">
                {po.created_by}
              </div>
            </div>
            <div>
              <div class="text-slate-600">
                {#if isSpecialSP}
                  Apoteker Penanggung Jawab Instalasi Farmasi,
                {:else}
                  Disetujui Oleh,
                {/if}
              </div>
              <div class="h-14"></div>
              <div class="font-semibold border-t border-slate-400 inline-block px-6 pt-1">
                {po.pharmacist_name || po.approved_by || '________________________'}
              </div>
              {#if isSpecialSP && po.pharmacist_sipa}
                <div class="text-[10px] text-slate-600 mt-0.5">SIPA: {po.pharmacist_sipa}</div>
              {/if}
            </div>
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
