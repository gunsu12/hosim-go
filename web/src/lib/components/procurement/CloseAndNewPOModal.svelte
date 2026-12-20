<script lang="ts">
  import { RefreshCw, AlertTriangle } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3DatePicker from '$lib/components/m3/M3DatePicker.svelte';
  import { closeAndNewPurchaseOrder } from '$lib/api/procurement';
  import { PO_CLOSE_REASON_OPTIONS } from './poHelpers';
  import { localTodayISO } from './utils';
  import type {
    CloseAndNewPOResponse,
    POCloseReasonCode,
    PORecord,
    SupplierRecord,
  } from '$lib/types/procurement';

  interface Props {
    isOpen: boolean;
    po: PORecord | null;
    suppliers: SupplierRecord[];
    onCompleted: (res: CloseAndNewPOResponse) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    po = null,
    suppliers = [],
    onCompleted,
    onClose,
  }: Props = $props();

  let closeReasonCode = $state<POCloseReasonCode>('SUPPLIER_DELAY');
  let closeReason = $state('');
  let newSupplierId = $state('');
  let useLatestPrice = $state(true);
  let orderDate = $state(localTodayISO());
  let notes = $state('');
  let isProcessing = $state(false);
  let errorMsg = $state('');

  $effect(() => {
    if (isOpen && po) {
      closeReasonCode = 'SUPPLIER_DELAY';
      closeReason = PO_CLOSE_REASON_OPTIONS[0].label;
      newSupplierId = po.supplier_id;
      useLatestPrice = true;
      orderDate = localTodayISO();
      notes = '';
      errorMsg = '';
    }
  });

  function handleReasonCodeChange() {
    const found = PO_CLOSE_REASON_OPTIONS.find((o) => o.value === closeReasonCode);
    if (found) {
      closeReason = found.label;
    }
  }

  async function handleSubmit() {
    if (!po || isProcessing) return;
    if (!closeReason.trim()) {
      errorMsg = 'Alasan penutupan PO wajib diisi.';
      return;
    }
    isProcessing = true;
    errorMsg = '';
    try {
      const res = await closeAndNewPurchaseOrder(po.id, {
        close_reason_code: closeReasonCode,
        close_reason: closeReason.trim(),
        new_supplier_id: newSupplierId || undefined,
        use_latest_price: useLatestPrice,
        order_date: orderDate || undefined,
        notes: notes.trim() || undefined,
      });
      onCompleted(res);
      onClose();
    } catch (e: unknown) {
      errorMsg = e instanceof Error ? e.message : 'Gagal menjalankan Close & New PO';
    } finally {
      isProcessing = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Close & New Purchase Order"
  subtitle="Menutup PO lama secara permanen dan membuat Draft PO pengganti atas sisa item belum diterima"
  size="lg"
  icon={RefreshCw}
  zIndexClass="z-[70]"
  {onClose}
>
  {#if po}
    <div class="space-y-4">
      {#if errorMsg}
        <div class="alert alert-error text-sm">
          <AlertTriangle class="w-4 h-4 shrink-0" />
          <span>{errorMsg}</span>
        </div>
      {/if}

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4 items-center">
        <div>
          <label for="cn-old-po" class="label text-xs font-medium text-slate-600">No Pemesanan Lama</label>
          <input
            id="cn-old-po"
            type="text"
            readonly
            value={po.po_number}
            class="input input-bordered input-sm w-full bg-slate-100 font-mono"
          />
        </div>

        <label class="flex items-center gap-2.5 pt-5 cursor-pointer select-none">
          <input
            type="checkbox"
            class="checkbox checkbox-sm checkbox-primary"
            bind:checked={useLatestPrice}
          />
          <span class="text-sm font-medium">Menggunakan Harga Baru dari Katalog PBF?</span>
        </label>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <label for="cn-supplier" class="label text-xs font-medium text-slate-600">
            Supplier / Penyedia Baru <span class="text-error">*</span>
          </label>
          <select
            id="cn-supplier"
            bind:value={newSupplierId}
            class="select select-bordered select-sm w-full"
          >
            {#each suppliers.filter((s) => s.is_active) as sup (sup.id)}
              <option value={sup.id}>{sup.code} — {sup.name}</option>
            {/each}
          </select>
        </div>

        <div>
          <label for="cn-order-date" class="label text-xs font-medium text-slate-600">Tanggal PO Baru</label>
          <M3DatePicker
            id="cn-order-date"
            bind:value={orderDate}
            placeholder="Pilih tanggal PO baru"
          />
        </div>
      </div>

      <div>
        <label for="cn-reason-code" class="label text-xs font-medium text-slate-600">
          Alasan Tutup (Closed) PO <span class="text-error">*</span>
        </label>
        <select
          id="cn-reason-code"
          bind:value={closeReasonCode}
          onchange={handleReasonCodeChange}
          class="select select-bordered select-sm w-full"
        >
          {#each PO_CLOSE_REASON_OPTIONS as opt (opt.value)}
            <option value={opt.value}>{opt.label}</option>
          {/each}
        </select>
      </div>

      <div>
        <label for="cn-reason-text" class="label text-xs font-medium text-slate-600">
          Keterangan Penutupan <span class="text-error">*</span>
        </label>
        <textarea
          id="cn-reason-text"
          rows="2"
          bind:value={closeReason}
          class="textarea textarea-bordered textarea-sm w-full"
          placeholder="Catatan detail alasan Close & New PO..."
        ></textarea>
      </div>

      <div>
        <label for="cn-notes" class="label text-xs font-medium text-slate-600">Catatan PO Baru (Opsional)</label>
        <input
          id="cn-notes"
          type="text"
          bind:value={notes}
          class="input input-bordered input-sm w-full"
          placeholder="Kosongkan untuk mengisi otomatis referensi PO lama"
        />
      </div>
    </div>
  {/if}

  {#snippet footer()}
    <div class="flex items-center justify-end gap-2">
      <M3Button variant="outlined" disabled={isProcessing} onclick={onClose}>Batal</M3Button>
      <M3Button variant="filled" disabled={isProcessing} onclick={handleSubmit}>
        {#if isProcessing}Memproses...{:else}Close &amp; New PO{/if}
      </M3Button>
    </div>
  {/snippet}
</M3Modal>
