<script lang="ts">
  import { AlertTriangle, Loader2, X, XCircle } from '@lucide/svelte';
  import { closePurchaseOrder, cancelPurchaseOrder } from '$lib/api/procurement';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { PORecord } from '$lib/types/procurement';

  interface Props {
    isOpen: boolean;
    mode: 'close' | 'cancel' | null;
    po: PORecord | null;
    onCompleted: (updated: PORecord, message: string) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    mode = null,
    po = null,
    onCompleted,
    onClose,
  }: Props = $props();

  const uid = $props.id();
  const titleId = `${uid}-title`;
  const descId = `${uid}-desc`;
  const reasonId = `${uid}-reason`;

  let dialogEl = $state<HTMLDialogElement | null>(null);
  let reason = $state('');
  let isSubmitting = $state(false);
  let errorMsg = $state('');

  const isClose = $derived(mode === 'close');
  const isDraft = $derived(po?.status === 'DRAFT');
  const isReasonRequired = $derived(isClose || !isDraft);

  $effect(() => {
    const el = dialogEl;
    if (!el) return;

    if (isOpen && po && mode) {
      reason = '';
      errorMsg = '';
      if (!el.open) {
        el.showModal();
      }
    } else if (el.open) {
      el.close();
    }
  });

  function handleCancel(e: Event) {
    if (isSubmitting) {
      e.preventDefault();
    }
  }

  function handleNativeClose() {
    if (dialogEl) {
      dialogEl.returnValue = '';
    }
    if (isOpen) {
      onClose();
    }
  }

  function requestClose() {
    if (isSubmitting) return;
    onClose();
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!po || !mode || isSubmitting) return;

    const trimmed = reason.trim();
    if (mode === 'close' && !trimmed) {
      errorMsg = 'Alasan penutupan PO wajib diisi.';
      return;
    }
    if (mode === 'cancel' && !isDraft && !trimmed) {
      errorMsg = `Alasan pembatalan PO wajib diisi untuk PO berstatus ${po.status}.`;
      return;
    }

    isSubmitting = true;
    errorMsg = '';
    try {
      if (mode === 'close') {
        const updated = await closePurchaseOrder(po.id, trimmed);
        onCompleted(updated, 'PO berhasil ditutup.');
      } else {
        const updated = await cancelPurchaseOrder(po.id, trimmed);
        onCompleted(updated, 'PO berhasil dibatalkan.');
      }
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menjalankan aksi PO';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<dialog
  bind:this={dialogEl}
  aria-labelledby={titleId}
  aria-describedby={descId}
  oncancel={handleCancel}
  onclose={handleNativeClose}
  class="po-action-dialog m-auto w-[calc(100%-2rem)] max-w-md max-h-[92vh] p-0 flex-col overflow-hidden rounded-3xl border border-[#e1e5ea] dark:border-[#353738] bg-white dark:bg-[#1e1f20] text-[#1f1f1f] dark:text-[#e3e3e3] shadow-2xl"
>
  <!-- Header -->
  <div
    class="px-6 py-4 border-b border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between bg-[#f8fafd] dark:bg-[#28292a] shrink-0"
  >
    <div class="flex items-center gap-3 min-w-0">
      <div
        class="w-10 h-10 rounded-2xl flex items-center justify-center shrink-0 {isClose
          ? 'bg-amber-50 text-amber-600 dark:bg-amber-950/60 dark:text-amber-400'
          : 'bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400'}"
      >
        {#if isClose}
          <AlertTriangle class="w-5 h-5" />
        {:else}
          <XCircle class="w-5 h-5" />
        {/if}
      </div>
      <div class="min-w-0">
        <h1 id={titleId} class="text-base font-bold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
          {isClose ? 'Tutup PO (Close Short)' : 'Batalkan Purchase Order'}
        </h1>
        {#if po}
          <p class="text-xs text-[#444746] dark:text-[#c4c7c5] truncate">
            {po.po_number} • {po.status}
          </p>
        {/if}
      </div>
    </div>

    <button
      type="button"
      onclick={requestClose}
      disabled={isSubmitting}
      aria-label="Tutup dialog"
      class="text-[#747775] hover:text-[#1f1f1f] dark:hover:text-white p-1.5 rounded-full hover:bg-[#e1e5ea] dark:hover:bg-[#353738] transition-colors disabled:opacity-40 disabled:pointer-events-none cursor-pointer"
    >
      <X class="w-5 h-5" />
    </button>
  </div>

  <!-- Body & Footer -->
  <form onsubmit={handleSubmit} class="flex-1 flex flex-col overflow-hidden min-h-0">
    <div class="flex-1 overflow-y-auto p-6 space-y-4 text-xs text-[#1f1f1f] dark:text-[#e3e3e3]">
      {#if errorMsg}
        <div
          role="alert"
          class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2"
        >
          <AlertTriangle class="w-4 h-4 shrink-0 mt-0.5" />
          <span>{errorMsg}</span>
        </div>
      {/if}

      <p id={descId} class="text-[#444746] dark:text-[#c4c7c5] leading-relaxed">
        {#if isClose}
          Purchase Order <strong>{po?.po_number ?? ''}</strong> akan ditutup permanen
          (<strong>CLOSED</strong> / close short). Sisa item yang belum diterima tidak lagi
          dapat diproses pada PO ini.
        {:else}
          Purchase Order <strong>{po?.po_number ?? ''}</strong> akan dibatalkan permanen
          (<strong>CANCELLED</strong>) dan alokasi item dari PR terkait (jika ada) akan
          dilepaskan.
        {/if}
      </p>

      <div>
        <label
          for={reasonId}
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1.5"
        >
          {isClose ? 'Alasan Penutupan PO (Close Short)' : 'Alasan Pembatalan PO'}
          {#if isReasonRequired}
            <span class="text-rose-500">*</span>
          {:else}
            <span class="font-normal text-[#747775] dark:text-[#8e918f]">(Opsional)</span>
          {/if}
        </label>
        <!-- svelte-ignore a11y_autofocus -->
        <textarea
          id={reasonId}
          rows="3"
          autofocus
          bind:value={reason}
          placeholder={isClose
            ? 'Contoh: Sisa barang tidak dikirim pemasok / stok sudah mencukupi...'
            : isDraft
              ? 'Opsional: tuliskan alasan pembatalan draf PO...'
              : 'Tuliskan alasan pembatalan PO secara jelas...'}
          class="w-full p-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        ></textarea>
      </div>
    </div>

    <div
      class="px-6 py-4 border-t border-[#e1e5ea] dark:border-[#353738] bg-[#f8fafd] dark:bg-[#28292a] flex items-center justify-end gap-2.5 shrink-0"
    >
      <M3Button variant="text" size="sm" type="button" disabled={isSubmitting} onclick={requestClose}>
        Batal
      </M3Button>
      <M3Button
        variant="filled"
        size="sm"
        type="submit"
        disabled={isSubmitting}
        class={isClose
          ? 'bg-amber-600! hover:bg-amber-700! text-white!'
          : 'bg-rose-600! hover:bg-rose-700! text-white!'}
      >
        {#if isSubmitting}
          <Loader2 class="w-4 h-4 animate-spin" />
          <span>Memproses...</span>
        {:else if isClose}
          <span>Konfirmasi Tutup PO</span>
        {:else}
          <span>Konfirmasi Batalkan PO</span>
        {/if}
      </M3Button>
    </div>
  </form>
</dialog>

<style>
  dialog.po-action-dialog[open] {
    display: flex;
  }

  dialog.po-action-dialog:modal {
    overscroll-behavior: contain;
  }

  dialog.po-action-dialog::backdrop {
    background-color: rgb(0 0 0 / 0.5);
    backdrop-filter: blur(4px);
    overflow: hidden;
    overscroll-behavior: contain;
  }
</style>
