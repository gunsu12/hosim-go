<script lang="ts">
  import {
    ShoppingCart,
    Send,
    CheckCircle2,
    FileCheck,
    AlertTriangle,
    Loader2,
  } from '@lucide/svelte';
  import {
    getPurchaseOrderById,
    submitPurchaseOrder,
    approvePurchaseOrder,
    issuePurchaseOrder,
    closePurchaseOrder,
    cancelPurchaseOrder,
    getSupplierById,
  } from '$lib/api/procurement';
  import { getItemById } from '$lib/api/catalog';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import {
    PO_STATUS_BADGE,
    PO_CATEGORY_LABEL,
    formatIDR,
    getBaseUnitName,
    extractPOPRNumbers,
  } from './poHelpers';
  import type { PORecord, SupplierRecord } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord, ItemUnitRecord } from '$lib/types/master/item';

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
  let unitsByItem = $state<Record<string, ItemUnitRecord[]>>({});
  let isLoadingDetail = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let actionMode = $state<'close' | 'cancel' | null>(null);
  let actionReason = $state('');

  const supplierMap = $derived(new Map(suppliers.map((s) => [s.id, s])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));

  async function ensureItemUnits(itemId: string): Promise<ItemUnitRecord[]> {
    if (!itemId) return [];
    if (unitsByItem[itemId]) return unitsByItem[itemId];
    try {
      const detail = await getItemById(itemId);
      unitsByItem = { ...unitsByItem, [itemId]: detail.units || [] };
      return detail.units || [];
    } catch {
      return [];
    }
  }

  $effect(() => {
    const open = isOpen;
    const targetId = poId;
    if (!open || !targetId) {
      if (!open) {
        selectedPO = null;
        detailSupplier = null;
        actionMode = null;
        actionReason = '';
        errorMsg = '';
      }
      return;
    }

    let cancelled = false;
    errorMsg = '';
    actionMode = null;
    actionReason = '';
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

        for (const it of full.items || []) {
          if (cancelled) return;
          const cat = itemMap.get(it.item_id);
          if (!cat?.base_unit?.unit_name && !cat?.base_unit_name) {
            await ensureItemUnits(it.item_id);
          }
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

  async function runWorkflow(
    action: 'submit' | 'approve' | 'issue' | 'close' | 'cancel',
  ) {
    if (!selectedPO || isProcessing) return;
    errorMsg = '';
    if (action === 'close' && !actionReason.trim()) {
      errorMsg = 'Alasan penutupan wajib diisi.';
      return;
    }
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
      } else if (action === 'close') {
        selectedPO = await closePurchaseOrder(selectedPO.id, actionReason.trim());
        actionMode = null;
        onChanged('PO berhasil ditutup.');
      } else if (action === 'cancel') {
        selectedPO = await cancelPurchaseOrder(selectedPO.id, actionReason.trim());
        actionMode = null;
        onChanged('PO berhasil dibatalkan.');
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
    ? `${detailSupplier?.name || supplierMap.get(selectedPO.supplier_id)?.name || selectedPO.supplier_id} • ${selectedPO.order_category} • ${selectedPO.status}`
    : ''}
  size="4xl"
  icon={ShoppingCart}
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

      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        <!-- 1. Kode PO -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Kode PO
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between gap-2"
          >
            <span
              class="font-mono font-bold truncate text-[#0b57d0] dark:text-[#a8c7fa]"
            >
              {selectedPO.po_number}
            </span>
            <span
              class="px-2 py-0.5 rounded-full text-[10px] font-bold shrink-0 {PO_STATUS_BADGE[
                selectedPO.status
              ]}"
            >
              {selectedPO.status}
            </span>
          </div>
        </div>

        <!-- 2. Kode PR (Referensi) -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Kode PR (Referensi)
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between gap-2"
          >
            {#if detPRNumbers.length > 0}
              <span
                class="font-mono font-bold truncate text-[#0b57d0] dark:text-[#a8c7fa]"
              >
                {detPRNumbers.join(', ')}
              </span>
              <span
                class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 shrink-0"
              >
                Dari PR
              </span>
            {:else if detPRCount > 0}
              <span class="font-semibold text-emerald-700 dark:text-emerald-300">
                {detPRCount} baris terhubung PR
              </span>
              <span
                class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 shrink-0"
              >
                Dari PR
              </span>
            {:else}
              <span class="text-[#747775]">Tanpa referensi PR (Manual)</span>
            {/if}
          </div>
        </div>

        <!-- 3. Pemasok / PBF -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Pemasok / PBF
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center"
          >
            <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
              {#if detSup}
                <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]"
                  >{detSup.code}</span
                > — {detSup.name}
              {:else}
                {selectedPO.supplier_id}
              {/if}
            </span>
          </div>
          {#if detSup}
            <p class="text-[11px] text-[#747775] mt-1 truncate">
              Tipe: {detSup.supplier_type}{detSup.pbf_license_number
                ? ` • Izin: ${detSup.pbf_license_number}`
                : ''}
            </p>
          {/if}
        </div>

        <!-- 4. Gudang / Lokasi -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Gudang / Lokasi
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center"
          >
            <span
              class="truncate {detStore || selectedPO.target_storage_id
                ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]'
                : 'text-[#747775]'}"
            >
              {detStore
                ? detStore.name
                : selectedPO.target_storage_id || '- (Tanpa gudang)'}
            </span>
          </div>
          {#if detStore}
            <p class="text-[11px] text-[#747775] mt-1 truncate">
              Tipe: {detStore.storage_type}{detStore.location
                ? ` • ${detStore.location}`
                : ''}
            </p>
          {/if}
        </div>

        <!-- 5. Tanggal Order -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Tanggal Order
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
          >
            {selectedPO.order_date}
          </div>
        </div>

        <!-- 6. Termin (Hari) -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Termin (Hari)
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between gap-2"
          >
            <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              {selectedPO.payment_term_days} hari
            </span>
            {#if selectedPO.payment_term_days === 0}
              <span class="text-[11px] text-[#747775]">Tunai / COD</span>
            {/if}
          </div>
        </div>

        <!-- 7. Kategori Surat Pesanan -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Kategori Surat Pesanan
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center font-medium text-[#1f1f1f] dark:text-[#e3e3e3]"
          >
            {PO_CATEGORY_LABEL[selectedPO.order_category] || selectedPO.order_category}
          </div>
        </div>

        <!-- 8. Estimasi Tgl Kirim -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Estimasi Tgl Kirim
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center font-mono {selectedPO.expected_delivery_date
              ? 'font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]'
              : 'text-[#747775]'}"
          >
            {selectedPO.expected_delivery_date || '-'}
          </div>
        </div>

        <!-- 9. Kapitalisasi PPN ke HPP -->
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Kapitalisasi PPN ke HPP
          </div>
          <div
            class="min-h-9 px-3 py-2 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] flex items-center font-medium text-[#1f1f1f] dark:text-[#e3e3e3]"
          >
            {selectedPO.is_tax_capitalized
              ? 'Ya — Dikapitalisasi ke HPP'
              : 'Tidak — Dicatat terpisah'}
          </div>
        </div>
      </div>

      {#if showPharmacistPanel}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800/60 grid grid-cols-1 sm:grid-cols-2 gap-3"
        >
          <div>
            <div
              class="block text-[11px] font-semibold text-amber-900 dark:text-amber-200 mb-1"
            >
              Nama Apoteker Penanggung Jawab
            </div>
            <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              {selectedPO.pharmacist_name || '-'}
            </div>
          </div>
          <div>
            <div
              class="block text-[11px] font-semibold text-amber-900 dark:text-amber-200 mb-1"
            >
              Nomor SIPA Apoteker
            </div>
            <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
              {selectedPO.pharmacist_sipa || '-'}
            </div>
          </div>
        </div>
      {/if}

      <div>
        <div class="mb-3">
          <div class="font-bold text-sm text-[#1f1f1f] dark:text-[#e3e3e3]">
            Baris Item Pesanan ({(selectedPO.items || []).length} baris)
          </div>
          <p class="text-[11px] text-[#747775] mt-0.5">
            Rincian item, satuan order, kuantitas, harga beli, HNA, diskon, PPN, serta progres penerimaan.
          </p>
        </div>

        <div class="space-y-3">
          {#each selectedPO.items || [] as it, idx (it.id)}
            {@const cat = itemMap.get(it.item_id)}
            {@const baseUnit = getBaseUnitName(it.item_id, itemMap, unitsByItem)}
            {@const conv = Number(it.conversion_factor || 1)}
            {@const ordQty = Number(it.ordered_qty || 0)}
            {@const recQty = Number(it.received_qty || 0)}
            {@const remQty = Number(it.remaining_qty || 0)}
            {@const retQty = Number(it.returned_qty || 0)}
            {@const discAmt = Number(it.discount_amount || 0)}
            {@const taxAmt = Number(it.tax_amount || 0)}

            <div
              class="rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] p-3.5 space-y-3"
            >
              <div
                class="flex flex-wrap items-center justify-between gap-2 pb-2.5 border-b border-[#e1e5ea] dark:border-[#353738]"
              >
                <div class="flex items-center gap-2">
                  <span
                    class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-bold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/20 dark:text-[#a8c7fa]"
                  >
                    Item #{idx + 1}
                  </span>
                  {#if it.pr_item_id}
                    <span
                      class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-300"
                    >
                      {it.pr_number ? `PR: ${it.pr_number}` : 'Dari PR'}
                    </span>
                  {/if}
                  {#if cat?.item_type}
                    <span
                      class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-slate-200/80 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                    >
                      {cat.item_type}
                    </span>
                  {/if}
                </div>

                <div class="text-right">
                  <span class="text-[11px] text-[#747775]">
                    Total Baris: <strong
                      class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]"
                    >
                      {formatIDR(it.line_total)}
                    </strong>
                  </span>
                  {#if discAmt > 0 || taxAmt > 0}
                    <div class="text-[10px] text-[#747775] font-mono">
                      {discAmt > 0 ? `Disc -${formatIDR(discAmt)}` : ''}{discAmt > 0 && taxAmt > 0 ? ' • ' : ''}{taxAmt > 0 ? `PPN +${formatIDR(taxAmt)}` : ''}
                    </div>
                  {/if}
                </div>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
                <div class="sm:col-span-7">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Item Katalog
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-medium"
                  >
                    {#if cat}
                      <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]"
                        >{cat.code}</span
                      > — {cat.name}
                    {:else}
                      {it.item_id}
                    {/if}
                  </div>
                </div>
                <div class="sm:col-span-5">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Satuan Order
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
                  >
                    <span class="font-medium">{it.unit_name}</span>
                    {#if conv > 1}
                      <span class="text-[11px] text-[#747775]">
                        (1 {it.unit_name} = {conv.toLocaleString('id-ID')} {baseUnit})
                      </span>
                    {/if}
                  </div>
                </div>
              </div>

              <div class="grid grid-cols-2 sm:grid-cols-12 gap-3">
                <div class="sm:col-span-2">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Qty Order
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono font-semibold"
                  >
                    {ordQty.toLocaleString('id-ID')}
                    <span class="font-sans font-normal text-[#747775]">
                      {it.unit_name}
                    </span>
                  </div>
                  {#if conv > 1}
                    <p class="text-[11px] text-[#747775] mt-1 font-mono">
                      = {(ordQty * conv).toLocaleString('id-ID')} {baseUnit}
                    </p>
                  {/if}
                </div>
                <div class="sm:col-span-3">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Harga Beli Satuan (Rp)
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  >
                    {formatIDR(it.unit_price)}
                  </div>
                </div>
                <div class="sm:col-span-3">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    HNA Satuan (Rp)
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  >
                    {formatIDR(it.unit_hna)}
                  </div>
                </div>
                <div class="sm:col-span-2">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    Diskon (%)
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  >
                    {Number(it.discount_percent || 0)}%
                  </div>
                  {#if discAmt > 0}
                    <p class="text-[11px] text-rose-600 dark:text-rose-400 mt-1 font-mono">
                      -{formatIDR(discAmt)}
                    </p>
                  {/if}
                </div>
                <div class="sm:col-span-2">
                  <div
                    class="block text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1"
                  >
                    PPN (%)
                  </div>
                  <div
                    class="min-h-9 px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono"
                  >
                    {Number(it.tax_percent || 0)}%
                  </div>
                  {#if taxAmt > 0}
                    <p class="text-[11px] text-[#747775] mt-1 font-mono">
                      +{formatIDR(taxAmt)}
                    </p>
                  {/if}
                </div>
              </div>

              <div
                class="pt-2 border-t border-[#e1e5ea]/70 dark:border-[#353738] flex flex-wrap items-center justify-between gap-3 text-[11px]"
              >
                <div class="flex flex-wrap items-center gap-4">
                  <span class="text-[#747775]">
                    Diterima:
                    <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">
                      {recQty.toLocaleString('id-ID')} {it.unit_name}
                    </strong>
                    {#if conv > 1 && recQty > 0}
                      <span class="font-mono">
                        (= {(recQty * conv).toLocaleString('id-ID')} {baseUnit})
                      </span>
                    {/if}
                  </span>
                  <span class="text-[#747775]">
                    Sisa Belum Diterima:
                    <strong class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">
                      {remQty.toLocaleString('id-ID')} {it.unit_name}
                    </strong>
                    {#if conv > 1 && remQty > 0}
                      <span class="font-mono">
                        (= {(remQty * conv).toLocaleString('id-ID')} {baseUnit})
                      </span>
                    {/if}
                  </span>
                  {#if retQty > 0}
                    <span class="text-rose-600 dark:text-rose-400">
                      Diretur:
                      <strong class="font-mono">
                        {retQty.toLocaleString('id-ID')} {it.unit_name}
                      </strong>
                    </span>
                  {/if}
                </div>
              </div>
            </div>
          {/each}
        </div>

        <div
          class="flex flex-wrap items-center justify-end gap-4 mt-3 pt-3 border-t border-[#e1e5ea] dark:border-[#353738] text-right"
        >
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 w-full sm:w-auto">
            <div>
              <div class="text-[11px] text-[#747775]">Subtotal</div>
              <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                {formatIDR(selectedPO.subtotal)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">Diskon</div>
              <div class="font-mono font-semibold text-rose-600 dark:text-rose-400">
                -{formatIDR(selectedPO.discount_amount)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">PPN</div>
              <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                {formatIDR(selectedPO.tax_amount)}
              </div>
            </div>
            <div>
              <div class="text-[11px] text-[#747775]">Total PO</div>
              <div
                class="text-sm font-bold font-mono text-[#0b57d0] dark:text-[#a8c7fa]"
              >
                {formatIDR(selectedPO.total_amount)}
              </div>
            </div>
          </div>
        </div>
      </div>

      {#if selectedPO.notes}
        <div>
          <div class="block font-semibold mb-1 text-[#444746] dark:text-[#c4c7c5]">
            Catatan PO
          </div>
          <div
            class="p-2.5 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-pre-wrap"
          >
            {selectedPO.notes}
          </div>
        </div>
      {/if}

      {#if selectedPO.close_reason || selectedPO.cancel_reason}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 text-xs"
        >
          <div class="font-semibold text-amber-900 dark:text-amber-200 mb-1">
            {selectedPO.close_reason ? 'Alasan Penutupan PO' : 'Alasan Pembatalan PO'}
          </div>
          <div class="text-[#1f1f1f] dark:text-[#e3e3e3]">
            {selectedPO.close_reason || selectedPO.cancel_reason}
          </div>
        </div>
      {/if}

      {#if actionMode}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 flex flex-col gap-2"
        >
          <label
            for="po-reason"
            class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
          >
            {actionMode === 'close'
              ? 'Alasan Penutupan PO (Close Short)'
              : 'Alasan Pembatalan PO'}
          </label>
          <input
            id="po-reason"
            type="text"
            bind:value={actionReason}
            class="h-9 px-3 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#1f1f1f] dark:text-[#e3e3e3]"
          />
          <div class="flex justify-end gap-2">
            <M3Button
              variant="text"
              size="sm"
              disabled={isProcessing}
              onclick={() => (actionMode = null)}
            >
              Batal
            </M3Button>
            <M3Button size="sm" disabled={isProcessing} onclick={() => runWorkflow(actionMode!)}>
              {isProcessing ? 'Memproses...' : 'Konfirmasi'}
            </M3Button>
          </div>
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if selectedPO}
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
