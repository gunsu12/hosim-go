<script lang="ts">
  import {
    ShoppingCart,
    Send,
    CheckCircle2,
    FileCheck,
    AlertTriangle,
    Loader2,
    Printer,
    RefreshCw,
  } from '@lucide/svelte';
  import {
    getPurchaseOrderById,
    submitPurchaseOrder,
    approvePurchaseOrder,
    issuePurchaseOrder,
    getSupplierById,
  } from '$lib/api/procurement';
  import { getItemById, getItemProductLines } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import POPrintModal from './POPrintModal.svelte';
  import CloseAndNewPOModal from './CloseAndNewPOModal.svelte';
  import POActionConfirmModal from './POActionConfirmModal.svelte';
  import {
    PO_STATUS_BADGE,
    PO_CATEGORY_LABEL,
    PURCHASE_TYPE_LABEL,
    DELIVERY_TERM_LABEL,
    formatIDR,
    formatPaymentTermDue,
    getBaseUnitName,
    extractPOPRNumbers,
  } from './poHelpers';
  import type { CloseAndNewPOResponse, PORecord, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type {
    ItemProductLineRecord,
    ItemSummaryRecord,
    ItemUnitRecord,
  } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    poId: string | null;
    suppliers: SupplierRecord[];
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onChanged: (message: string) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    poId = null,
    suppliers = [],
    storages = [],
    catalogItems = [],
    onChanged,
    onClose,
  }: Props = $props();

  let selectedPO = $state<PORecord | null>(null);
  let detailSupplier = $state<SupplierRecord | null>(null);
  let productLines = $state<ItemProductLineRecord[]>([]);
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});
  let isLoadingDetail = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let printModalOpen = $state(false);
  let closeAndNewOpen = $state(false);
  let actionMode = $state<'close' | 'cancel' | null>(null);

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const productLineMap = $derived(
    new Map(productLines.map((pl) => [pl.id, pl])),
  );

  async function ensureItemUnits(itemId: string): Promise<ItemUnitRecord[]> {
    if (!itemId) return [];
    if (unitsByItem[itemId]) return unitsByItem[itemId];
    try {
      const detail = await getItemById(itemId);
      const units = detail.units || [];
      unitsByItem[itemId] = units;
      return units;
    } catch {
      return [];
    }
  }

  async function ensureUnitsForItems(itemIds: string[]): Promise<void> {
    const uniqueIds = [...new Set(itemIds.filter(Boolean))];
    await Promise.all(uniqueIds.map((id) => ensureItemUnits(id)));
  }

  $effect(() => {
    const open = isOpen;
    const targetId = poId;
    if (!open || !targetId) {
      if (!open) {
        selectedPO = null;
        detailSupplier = null;
        actionMode = null;
        errorMsg = '';
      }
      return;
    }

    let cancelled = false;
    errorMsg = '';
    actionMode = null;
    isLoadingDetail = true;

    (async () => {
      try {
        const full = await getPurchaseOrderById(targetId);
        if (cancelled) return;
        selectedPO = full;

        let sup = supplierMap.get(full.supplier_id) ?? null;
        if (!sup && full.supplier_id) {
          try {
            sup = await getSupplierById(full.supplier_id);
          } catch {
            sup = null;
          }
        }
        if (cancelled) return;
        detailSupplier = sup;

        const missingUnitItemIds = (full.items || [])
          .filter((it) => {
            const cat = itemMap.get(it.item_id);
            return !cat?.base_unit?.unit_name && !cat?.base_unit_name;
          })
          .map((it) => it.item_id);

        const [plRes] = await Promise.all([
          full.product_line_id && productLines.length === 0
            ? getItemProductLines({ limit: 100, is_active: true }).catch(() => null)
            : Promise.resolve(null),
          ensureUnitsForItems(missingUnitItemIds),
        ]);
        if (cancelled) return;
        if (plRes?.data) {
          productLines = plRes.data;
        }
      } catch (err) {
        if (!cancelled) {
          errorMsg = err instanceof Error ? err.message : 'Gagal memuat detail PO';
        }
      } finally {
        if (!cancelled) {
          isLoadingDetail = false;
        }
      }
    })();

    return () => {
      cancelled = true;
    };
  });

  async function runWorkflow(action: 'submit' | 'approve' | 'issue') {
    if (!selectedPO || isProcessing) return;
    errorMsg = '';
    if (action === 'approve') {
      const ok = await confirmDialog({
        title: 'Setujui PO',
        message: `Setujui Purchase Order ${selectedPO.po_number}?`,
        confirmText: 'Setujui',
      });
      if (!ok) return;
    }
    isProcessing = true;
    try {
      if (action === 'submit') {
        selectedPO = await submitPurchaseOrder(selectedPO.id);
        onChanged('PO berhasil diajukan.');
      } else if (action === 'approve') {
        selectedPO = await approvePurchaseOrder(selectedPO.id);
        onChanged('PO berhasil disetujui.');
      } else if (action === 'issue') {
        selectedPO = await issuePurchaseOrder(selectedPO.id);
        onChanged(
          'PO / Surat Pesanan resmi diterbitkan ke pemasok dan siap diterima di gudang.',
        );
      }
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menjalankan aksi PO';
    } finally {
      isProcessing = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={selectedPO ? `Detail PO ${selectedPO.po_number}` : 'Detail PO'}
  subtitle={selectedPO
    ? `${detailSupplier?.name || supplierMap.get(selectedPO.supplier_id)?.name || selectedPO.supplier_id} • ${selectedPO.order_category} • ${selectedPO.status}${selectedPO.is_cito ? ' • CITO' : ''}`
    : ''}
  size="4xl"
  icon={ShoppingCart}
  closeOnEscape={!actionMode && !printModalOpen && !closeAndNewOpen}
  {onClose}
>
  {#if isLoadingDetail}
    <div class="py-12 flex items-center justify-center gap-2 text-xs text-[#747775]">
      <Loader2 class="w-4 h-4 animate-spin" />
      <span>Memuat detail Purchase Order...</span>
    </div>
  {:else if selectedPO}
    {@const detSup = detailSupplier || supplierMap.get(selectedPO.supplier_id)}
    {@const detStore = selectedPO.target_storage_id
      ? storageMap.get(selectedPO.target_storage_id)
      : undefined}
    {@const selectedPL = selectedPO.product_line_id
      ? productLineMap.get(selectedPO.product_line_id)
      : undefined}
    {@const detPRNumbers = extractPOPRNumbers(selectedPO)}
    {@const detPRCount = (selectedPO.items || []).filter((it) =>
      Boolean(it.pr_item_id),
    ).length}
    {@const showPharmacistPanel =
      Boolean(selectedPO.pharmacist_name) ||
      Boolean(selectedPO.pharmacist_sipa) ||
      selectedPO.order_category === 'NARCOTIC' ||
      selectedPO.order_category === 'PSYCHOTROPIC' ||
      selectedPO.order_category === 'PRECURSOR'}

    <div class="flex flex-col gap-4 text-xs">
      {#if errorMsg}
        <div
          class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
        >
          <AlertTriangle class="w-4 h-4 shrink-0" />
          <span>{errorMsg}</span>
        </div>
      {/if}

      <div
        class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3 p-3.5 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      >
        <div>
          <span class="text-[#747775]">Pemasok / PBF:</span>
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            {#if detSup}
              <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{detSup.code}</span> — {detSup.name}
            {:else}
              {selectedPO.supplier_id}
            {/if}
          </div>
          {#if detSup}
            <div class="text-[11px] text-[#747775] truncate">
              {detSup.supplier_type}{detSup.pbf_license_number ? ` • Izin: ${detSup.pbf_license_number}` : ''}
            </div>
          {/if}
        </div>
        <div>
          <span class="text-[#747775]">Gudang / Lokasi:</span>
          <div class="font-semibold">
            {detStore ? detStore.name : selectedPO.target_storage_id || '-'}
          </div>
          {#if detStore}
            <div class="text-[11px] text-[#747775] truncate">
              {detStore.storage_type}{detStore.location ? ` • ${detStore.location}` : ''}
            </div>
          {/if}
        </div>
        <div>
          <span class="text-[#747775]">Product Line:</span>
          <div class="font-semibold">
            {selectedPL
              ? `${selectedPL.code} — ${selectedPL.name}`
              : selectedPO.product_line_id || '-'}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Kategori SP:</span>
          <div class="font-semibold">
            {PO_CATEGORY_LABEL[selectedPO.order_category] || selectedPO.order_category}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Tanggal Order:</span>
          <div class="font-mono font-semibold">{selectedPO.order_date}</div>
        </div>
        <div>
          <span class="text-[#747775]">Estimasi Tgl Kirim:</span>
          <div class="font-mono font-semibold">
            {selectedPO.expected_delivery_date || '-'}
          </div>
          {#if selectedPO.expired_date}
            <div class="text-[11px] text-[#747775] font-mono">
              Berlaku s/d: {selectedPO.expired_date}
            </div>
          {/if}
        </div>
        <div>
          <span class="text-[#747775]">Termin &amp; Franco:</span>
          <div class="font-semibold">
            <span class="font-mono">{selectedPO.payment_term_days} hari</span>
            {#if selectedPO.payment_term_days === 0}
              <span class="text-[11px] font-normal text-[#747775]">(Tunai / COD)</span>
            {/if}
          </div>
          <div class="text-[11px] text-[#747775] truncate">
            {DELIVERY_TERM_LABEL[selectedPO.delivery_term || 'BUYER_WAREHOUSE']}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Jenis &amp; Status:</span>
          <div class="flex items-center gap-1.5 flex-wrap mt-0.5">
            <span class="font-semibold">
              {PURCHASE_TYPE_LABEL[selectedPO.purchase_type || 'ROUTINE']}
            </span>
            {#if selectedPO.is_cito}
              <span
                class="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300"
              >
                CITO
              </span>
            {/if}
            <span
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold {PO_STATUS_BADGE[
                selectedPO.status
              ]}"
            >
              {selectedPO.status}
            </span>
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Referensi PR:</span>
          <div class="flex items-center gap-1.5 flex-wrap font-semibold">
            {#if detPRNumbers.length > 0}
              <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">
                {detPRNumbers.join(', ')}
              </span>
              <span
                class="px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300"
              >
                Dari PR
              </span>
            {:else if detPRCount > 0}
              <span class="text-emerald-700 dark:text-emerald-300">
                {detPRCount} baris PR
              </span>
            {:else}
              <span class="font-normal text-[#747775]">Manual</span>
            {/if}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Kapitalisasi PPN:</span>
          <div class="font-semibold">
            {selectedPO.is_tax_capitalized
              ? 'Ya — ke HPP'
              : 'Tidak — terpisah'}
          </div>
        </div>
        {#if selectedPO.reference_number || selectedPO.secondary_reference_number}
          <div>
            <span class="text-[#747775]">No. Referensi:</span>
            <div class="font-mono font-semibold truncate">
              {selectedPO.reference_number || '-'}
              {#if selectedPO.secondary_reference_number}
                / {selectedPO.secondary_reference_number}
              {/if}
            </div>
          </div>
        {/if}
        {#if selectedPO.replaces_po_id || selectedPO.replaced_by_po_id}
          <div>
            <span class="text-[#747775]">Riwayat Pengganti:</span>
            {#if selectedPO.replaces_po_id}
              <div class="font-mono text-[11px] text-indigo-700 dark:text-indigo-300 truncate">
                Menggantikan: {selectedPO.replaces_po_id}
              </div>
            {/if}
            {#if selectedPO.replaced_by_po_id}
              <div class="font-mono text-[11px] text-amber-700 dark:text-amber-300 truncate">
                Digantikan oleh: {selectedPO.replaced_by_po_id}
              </div>
            {/if}
          </div>
        {/if}
      </div>

      {#if showPharmacistPanel}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 grid grid-cols-1 sm:grid-cols-2 gap-3"
        >
          <div>
            <div
              class="block text-[11px] font-semibold text-amber-900 dark:text-amber-200 mb-0.5"
            >
              Nama Apoteker Penanggung Jawab
            </div>
            <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              {selectedPO.pharmacist_name || '-'}
            </div>
          </div>
          <div>
            <div
              class="block text-[11px] font-semibold text-amber-900 dark:text-amber-200 mb-0.5"
            >
              Nomor SIPA Apoteker
            </div>
            <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              {selectedPO.pharmacist_sipa || '-'}
            </div>
          </div>
        </div>
      {/if}

      {#if selectedPO.notes}
        <div
          class="p-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
        >
          <div class="text-[11px] text-[#747775] font-semibold mb-1">
            Catatan PO
          </div>
          <div class="text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-pre-wrap">
            {selectedPO.notes}
          </div>
        </div>
      {/if}

      {#if selectedPO.close_reason}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 text-amber-900 dark:text-amber-200"
        >
          <span class="font-semibold">Alasan Penutupan PO:</span>
          {selectedPO.close_reason}
        </div>
      {/if}

      {#if selectedPO.cancel_reason}
        <div
          class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300"
        >
          <span class="font-semibold">Alasan Pembatalan PO:</span>
          {selectedPO.cancel_reason}
        </div>
      {/if}

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div
        tabindex="0"
        role="region"
        aria-label="Daftar Item Detail PO"
        class="overflow-auto max-h-80 rounded-xl border border-[#e1e5ea] dark:border-[#353738] bg-white dark:bg-[#1e1f20]"
      >
        <table class="w-full text-xs text-left border-collapse">
          <thead
            class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]"
          >
            <tr>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Item
              </th>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Satuan Order
              </th>
              <th scope="col" class="px-3 py-2 font-semibold text-right whitespace-nowrap">
                Order
              </th>
              <th scope="col" class="px-3 py-2 font-semibold text-right whitespace-nowrap">
                Diterima
              </th>
              <th scope="col" class="px-3 py-2 font-semibold text-right whitespace-nowrap">
                Sisa
              </th>
              <th scope="col" class="px-3 py-2 font-semibold text-right whitespace-nowrap">
                HNA / Harga Beli
              </th>
              <th scope="col" class="px-3 py-2 font-semibold text-right whitespace-nowrap">
                Disc &amp; PPN
              </th>
              <th scope="col" class="px-3 py-2 font-semibold text-right whitespace-nowrap">
                Total Baris
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each selectedPO.items || [] as it (it.id)}
              {@const cat = itemMap.get(it.item_id)}
              {@const baseUnit = getBaseUnitName(it.item_id, itemMap, unitsByItem)}
              {@const conv = Number(it.conversion_factor || 1)}
              {@const ordQty = Number(it.ordered_qty || 0)}
              {@const recQty = Number(it.received_qty || 0)}
              {@const remQty = Number(it.remaining_qty || 0)}
              {@const retQty = Number(it.returned_qty || 0)}
              {@const hnaNum = Number(it.unit_hna || 0)}
              {@const disc1 = Number(it.discount_percent || 0)}
              {@const disc2 = Number(it.discount_2_percent || 0)}
              {@const totalDiscAmt = Number(it.discount_amount || 0) + Number(it.discount_2_amount || 0)}
              {@const taxPct = Number(it.tax_percent || 0)}
              {@const taxAmt = Number(it.tax_amount || 0)}
              <tr>
                <td class="px-3 py-2 font-medium min-w-[190px]">
                  <div class="flex items-center gap-1.5 flex-wrap">
                    {#if cat?.code}
                      <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">
                        {cat.code}
                      </span>
                    {/if}
                    <span>{cat?.name || it.item_id}</span>
                    {#if cat?.item_type}
                      <span
                        class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                      >
                        {cat.item_type}
                      </span>
                    {/if}
                    {#if it.pr_item_id}
                      <span
                        class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300"
                      >
                        {it.pr_number ? `PR: ${it.pr_number}` : 'Dari PR'}
                      </span>
                    {/if}
                    {#if it.is_bonus}
                      <span
                        class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300"
                      >
                        BONUS
                      </span>
                    {/if}
                  </div>
                  {#if it.supplier_item_code}
                    <div class="text-[11px] text-[#747775]">
                      SKU PBF: <span class="font-mono">{it.supplier_item_code}</span>
                    </div>
                  {/if}
                  {#if it.specifications}
                    <div class="text-[11px] text-[#747775]">
                      Spek: {it.specifications}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <div class="font-medium">{it.unit_name}</div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      1 {it.unit_name} = {conv.toLocaleString('id-ID')} {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {ordQty.toLocaleString('id-ID')}
                    <span class="font-sans text-[#747775]">{it.unit_name}</span>
                  </div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      = {(ordQty * conv).toLocaleString('id-ID')} {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {recQty.toLocaleString('id-ID')}
                    <span class="font-sans text-[#747775]">{it.unit_name}</span>
                  </div>
                  {#if conv > 1 && recQty > 0}
                    <div class="text-[11px] text-[#747775]">
                      = {(recQty * conv).toLocaleString('id-ID')} {baseUnit}
                    </div>
                  {/if}
                  {#if retQty > 0}
                    <div class="text-[10px] text-rose-600 dark:text-rose-400">
                      Retur: {retQty.toLocaleString('id-ID')} {it.unit_name}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div class="font-bold text-[#0b57d0] dark:text-[#a8c7fa]">
                    {remQty.toLocaleString('id-ID')}
                    <span class="font-sans font-semibold">{it.unit_name}</span>
                  </div>
                  {#if conv > 1 && remQty > 0}
                    <div class="text-[11px] text-[#747775]">
                      = {(remQty * conv).toLocaleString('id-ID')} {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {it.is_bonus ? 'BONUS (Rp 0)' : formatIDR(it.unit_price)}
                  </div>
                  {#if !it.is_bonus && hnaNum > 0 && hnaNum !== Number(it.unit_price || 0)}
                    <div class="text-[11px] text-[#747775]">
                      HNA: {formatIDR(hnaNum)}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  {#if disc1 > 0 || disc2 > 0 || totalDiscAmt > 0}
                    <div class="text-rose-600 dark:text-rose-400">
                      Disc {disc1}%{disc2 > 0 ? `+${disc2}%` : ''}
                      {#if totalDiscAmt > 0}
                        <span class="block text-[11px]">-{formatIDR(totalDiscAmt)}</span>
                      {/if}
                    </div>
                  {/if}
                  {#if taxPct > 0 || taxAmt > 0}
                    <div class="text-[11px] text-[#747775]">
                      PPN {taxPct}%{taxAmt > 0 ? ` (+${formatIDR(taxAmt)})` : ''}
                    </div>
                  {/if}
                  {#if disc1 === 0 && disc2 === 0 && totalDiscAmt === 0 && taxPct === 0 && taxAmt === 0}
                    <span class="text-[#747775]">-</span>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono font-semibold whitespace-nowrap">
                  {formatIDR(it.line_total)}
                </td>
              </tr>
            {/each}
          </tbody>
          <tfoot
            class="bg-[#f8fafd] dark:bg-[#28292a] border-t border-[#e1e5ea] dark:border-[#353738]"
          >
            <tr>
              <td
                colspan="7"
                class="px-3 py-2 text-right text-[#444746] dark:text-[#c4c7c5]"
              >
                Subtotal
              </td>
              <td class="px-3 py-2 text-right font-mono font-semibold whitespace-nowrap">
                {formatIDR(selectedPO.subtotal)}
              </td>
            </tr>
            {#if Number(selectedPO.discount_amount || 0) > 0}
              <tr>
                <td
                  colspan="7"
                  class="px-3 py-1.5 text-right text-[#444746] dark:text-[#c4c7c5]"
                >
                  Diskon
                </td>
                <td class="px-3 py-1.5 text-right font-mono font-semibold text-rose-600 dark:text-rose-400 whitespace-nowrap">
                  -{formatIDR(selectedPO.discount_amount)}
                </td>
              </tr>
            {/if}
            {#if Number(selectedPO.tax_amount || 0) > 0}
              <tr>
                <td
                  colspan="7"
                  class="px-3 py-1.5 text-right text-[#444746] dark:text-[#c4c7c5]"
                >
                  PPN
                </td>
                <td class="px-3 py-1.5 text-right font-mono font-semibold whitespace-nowrap">
                  {formatIDR(selectedPO.tax_amount)}
                </td>
              </tr>
            {/if}
            {#if Number(selectedPO.additional_cost_amount || 0) > 0}
              <tr>
                <td
                  colspan="7"
                  class="px-3 py-1.5 text-right text-[#444746] dark:text-[#c4c7c5]"
                >
                  Biaya Tambahan
                </td>
                <td class="px-3 py-1.5 text-right font-mono font-semibold whitespace-nowrap">
                  {formatIDR(selectedPO.additional_cost_amount || 0)}
                </td>
              </tr>
            {/if}
            <tr class="border-t border-[#e1e5ea] dark:border-[#353738]">
              <td
                colspan="7"
                class="px-3 py-2.5 text-right font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
              >
                Total PO
              </td>
              <td
                class="px-3 py-2.5 text-right font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap"
              >
                {formatIDR(selectedPO.total_amount)}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>

      {#if selectedPO.use_installment_terms && (selectedPO.payment_terms?.length ?? 0) > 0}
        <div class="rounded-xl border border-[#e1e5ea] dark:border-[#353738] bg-white dark:bg-[#1e1f20] overflow-hidden">
          <div class="px-3.5 py-2 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between">
            <span class="font-semibold text-xs text-[#1f1f1f] dark:text-[#e3e3e3]">
              Jadwal Termin Pembayaran ({selectedPO.payment_terms?.length} Tahap)
            </span>
          </div>
          <div class="overflow-x-auto">
            <table class="w-full text-xs text-left border-collapse">
              <thead class="bg-[#f8fafd]/60 dark:bg-[#28292a]/60 border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
                <tr>
                  <th scope="col" class="px-3 py-1.5 w-10 text-center">#</th>
                  <th scope="col" class="px-3 py-1.5">Nama Termin</th>
                  <th scope="col" class="px-3 py-1.5 text-right">Porsi</th>
                  <th scope="col" class="px-3 py-1.5 text-right">Nominal</th>
                  <th scope="col" class="px-3 py-1.5">Pemicu / Jatuh Tempo</th>
                  <th scope="col" class="px-3 py-1.5">Catatan</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
                {#each selectedPO.payment_terms || [] as pt (pt.id)}
                  <tr>
                    <td class="px-3 py-2 text-center font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{pt.term_sequence}</td>
                    <td class="px-3 py-2 font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{pt.term_name}</td>
                    <td class="px-3 py-2 text-right font-mono">{Number(pt.percentage).toFixed(2)}%</td>
                    <td class="px-3 py-2 text-right font-mono font-semibold whitespace-nowrap">{formatIDR(pt.amount)}</td>
                    <td class="px-3 py-2 whitespace-nowrap">{formatPaymentTermDue(pt)}</td>
                    <td class="px-3 py-2 text-[#747775] dark:text-[#9aa0a6]">{pt.notes || '-'}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {/if}

      <!-- Informasi Audit -->
      <div
        class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-1 text-[11px]"
      >
        <div class="flex justify-between">
          <span>Dibuat Oleh</span><span class="font-medium">
            {selectedPO.created_by} ({new Date(selectedPO.created_at).toLocaleString('id-ID')})
          </span>
        </div>
        {#if selectedPO.submitted_by}
          <div class="flex justify-between">
            <span>Diajukan Oleh</span><span class="font-medium">
              {selectedPO.submitted_by} ({selectedPO.submitted_at
                ? new Date(selectedPO.submitted_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if selectedPO.approved_by}
          <div class="flex justify-between">
            <span>Disetujui Oleh</span><span class="font-medium">
              {selectedPO.approved_by} ({selectedPO.approved_at
                ? new Date(selectedPO.approved_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if selectedPO.issued_by}
          <div class="flex justify-between">
            <span>Diterbitkan Oleh</span><span class="font-medium">
              {selectedPO.issued_by} ({selectedPO.issued_at
                ? new Date(selectedPO.issued_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if selectedPO.closed_by}
          <div class="flex justify-between text-amber-700 dark:text-amber-300">
            <span>Ditutup Oleh</span><span class="font-medium">
              {selectedPO.closed_by} ({selectedPO.closed_at
                ? new Date(selectedPO.closed_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if selectedPO.cancelled_by}
          <div class="flex justify-between text-rose-700 dark:text-rose-300">
            <span>Dibatalkan Oleh</span><span class="font-medium">
              {selectedPO.cancelled_by} ({selectedPO.cancelled_at
                ? new Date(selectedPO.cancelled_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        <div class="flex justify-between">
          <span>Terakhir Diubah</span><span class="font-medium">
            {selectedPO.updated_by || selectedPO.created_by} ({new Date(
              selectedPO.updated_at,
            ).toLocaleString('id-ID')})
          </span>
        </div>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedPO}
      <M3Button variant="outlined" size="sm" onclick={() => (printModalOpen = true)}>
        <Printer class="w-4 h-4" /><span>Cetak PO / SP</span>
      </M3Button>
      {#if (selectedPO.status === 'ISSUED' || selectedPO.status === 'PARTIALLY_RECEIVED') && auth.hasPermission('procurement:po:close')}
        <M3Button
          variant="tonal"
          size="sm"
          disabled={isProcessing}
          onclick={() => (closeAndNewOpen = true)}
        >
          <RefreshCw class="w-4 h-4" /><span>Close &amp; New PO</span>
        </M3Button>
      {/if}
      {#if selectedPO.status === 'DRAFT' && auth.hasPermission('procurement:po:submit')}
        <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflow('submit')}>
          <Send class="w-4 h-4" /><span>Ajukan PO</span>
        </M3Button>
      {/if}
      {#if selectedPO.status === 'SUBMITTED' && auth.hasPermission('procurement:po:approve')}
        <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflow('approve')}>
          <CheckCircle2 class="w-4 h-4" /><span>Setujui PO</span>
        </M3Button>
      {/if}
      {#if selectedPO.status === 'APPROVED' && auth.hasPermission('procurement:po:issue')}
        <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflow('issue')}>
          <FileCheck class="w-4 h-4" /><span>Terbitkan ke Pemasok</span>
        </M3Button>
      {/if}
      {#if (selectedPO.status === 'PARTIALLY_RECEIVED' || selectedPO.status === 'RECEIVED') && auth.hasPermission('procurement:po:close')}
        <M3Button
          variant="outlined"
          size="sm"
          disabled={isProcessing}
          onclick={() => (actionMode = 'close')}
        >
          Tutup PO
        </M3Button>
      {/if}
      {#if (selectedPO.status === 'DRAFT' || selectedPO.status === 'APPROVED' || selectedPO.status === 'ISSUED') && auth.hasPermission('procurement:po:cancel')}
        <M3Button
          variant="outlined"
          size="sm"
          disabled={isProcessing}
          onclick={() => (actionMode = 'cancel')}
        >
          Batalkan PO
        </M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>

<POPrintModal
  isOpen={printModalOpen}
  po={selectedPO}
  supplier={detailSupplier}
  storage={selectedPO?.target_storage_id ? (storages.find((s) => s.id === selectedPO?.target_storage_id) ?? null) : null}
  {catalogItems}
  onClose={() => (printModalOpen = false)}
/>

<CloseAndNewPOModal
  isOpen={closeAndNewOpen}
  po={selectedPO}
  {suppliers}
  onCompleted={(res: CloseAndNewPOResponse) => {
    onChanged(`PO ${res.closed_po.po_number} ditutup dan Draft pengganti ${res.new_po.po_number} berhasil dibuat.`);
  }}
  onClose={() => (closeAndNewOpen = false)}
/>

<POActionConfirmModal
  isOpen={actionMode !== null}
  mode={actionMode}
  po={selectedPO}
  onCompleted={(updated, message) => {
    selectedPO = updated;
    onChanged(message);
  }}
  onClose={() => (actionMode = null)}
/>
