<script lang="ts">
  import { untrack } from 'svelte';
  import { PackageCheck, XCircle, AlertTriangle } from '@lucide/svelte';
  import { confirmDistribution, rejectDistribution } from '$lib/api/inventory';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import { createIdempotencyKey } from '$lib/components/procurement/utils';
  import type { DistributionRecord, StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    distribution: DistributionRecord | null;
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    onClose: () => void;
    onResolved: (doc: DistributionRecord, mode: 'confirm' | 'reject') => void;
  }

  let {
    isOpen = false,
    distribution = null,
    storages = [],
    catalogItems = [],
    onClose,
    onResolved,
  }: Props = $props();

  let receivedRows = $state<Array<{ id: string; item_id: string; batch_number: string; expired_date: string; dispatched_qty: number; received_qty: string; notes: string }>>([]);
  let confirmNotes = $state('');
  let rejectMode = $state(false);
  let rejectReason = $state('');
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let pendingConfirmKey = '';
  let pendingRejectKey = '';
  let wasOpen = false;

  const storageName = (id: string) => storages.find((s) => s.id === id)?.name || id;
  const itemName = (id: string) => {
    const it = catalogItems.find((i) => i.id === id);
    return it ? `${it.code} — ${it.name}` : id;
  };
  const fmtQty = (v: string | number | undefined) =>
    Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });

  const hasDiscrepancy = $derived(
    receivedRows.some((r) => Number(r.received_qty || 0) < r.dispatched_qty),
  );

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        if (!distribution) return;
        errorMsg = '';
        rejectMode = false;
        rejectReason = '';
        confirmNotes = '';
        pendingConfirmKey = '';
        pendingRejectKey = '';
        receivedRows = (distribution.items || []).map((it) => ({
          id: it.id,
          item_id: it.item_id,
          batch_number: it.batch_number,
          expired_date: it.expired_date,
          dispatched_qty: Number(it.dispatched_qty),
          received_qty: String(Number(it.dispatched_qty)),
          notes: '',
        }));
      });
    }
    wasOpen = open;
  });

  async function handleConfirmSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!distribution || isProcessing) return;
    errorMsg = '';

    if (rejectMode) {
      if (!rejectReason.trim()) {
        errorMsg = 'Alasan penolakan wajib diisi.';
        return;
      }
      const ok = await confirmDialog({
        title: 'Tolak Seluruh Distribusi',
        message: `Tolak seluruh barang pada ${distribution.distribution_number}? Seluruh kuantitas di lokasi virtual transit akan otomatis dikembalikan ke ${storageName(distribution.from_storage_id)}.`,
        confirmText: 'Tolak & Kembalikan',
      });
      if (!ok) return;
      if (!pendingRejectKey) pendingRejectKey = createIdempotencyKey(`dst-rej-${distribution.id}`);
      isProcessing = true;
      try {
        const res = await rejectDistribution(distribution.id, {
          idempotency_key: pendingRejectKey,
          reason: rejectReason.trim(),
        });
        pendingRejectKey = '';
        onResolved(res, 'reject');
        onClose();
      } catch (err) {
        errorMsg = err instanceof Error ? err.message : 'Gagal menolak distribusi';
      } finally {
        isProcessing = false;
      }
      return;
    }

    let totalReceived = 0;
    for (const r of receivedRows) {
      const n = Number(r.received_qty);
      if (!Number.isFinite(n) || n < 0 || n > r.dispatched_qty) {
        errorMsg = `Kuantitas diterima pada batch ${r.batch_number} harus antara 0 dan ${r.dispatched_qty}.`;
        return;
      }
      if (n < r.dispatched_qty && !confirmNotes.trim() && !r.notes.trim()) {
        errorMsg = `Catatan/alasan selisih wajib diisi untuk batch ${r.batch_number}.`;
        return;
      }
      totalReceived += n;
    }
    if (totalReceived <= 0) {
      errorMsg = 'Total diterima harus > 0. Gunakan mode Tolak Semua bila seluruh barang ditolak.';
      return;
    }

    if (!pendingConfirmKey) pendingConfirmKey = createIdempotencyKey(`dst-cfm-${distribution.id}`);
    isProcessing = true;
    try {
      const res = await confirmDistribution(distribution.id, {
        idempotency_key: pendingConfirmKey,
        notes: confirmNotes.trim() || undefined,
        items: receivedRows.map((r) => ({
          id: r.id,
          received_qty: r.received_qty || '0',
          notes: r.notes.trim() || undefined,
        })),
      });
      pendingConfirmKey = '';
      onResolved(res, 'confirm');
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal mengonfirmasi penerimaan distribusi';
    } finally {
      isProcessing = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={distribution ? `Konfirmasi Penerimaan — ${distribution.distribution_number}` : 'Konfirmasi Penerimaan'}
  subtitle={distribution ? `Dari ${storageName(distribution.virtual_storage_id)} ke ${storageName(distribution.to_storage_id)}` : ''}
  size="4xl"
  icon={rejectMode ? XCircle : PackageCheck}
  {onClose}
  onsubmit={handleConfirmSubmit}
>
  {#if errorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  {#if distribution}
    <div class="space-y-4 text-xs">
      <div class="flex items-center gap-2">
        <button
          type="button"
          class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {!rejectMode ? 'bg-emerald-600 text-white' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
          onclick={() => { rejectMode = false; errorMsg = ''; }}
        >
          Terima Barang (Penuh / Parsial)
        </button>
        <button
          type="button"
          class="px-3 h-8 rounded-full text-xs font-semibold cursor-pointer {rejectMode ? 'bg-rose-600 text-white' : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
          onclick={() => { rejectMode = true; errorMsg = ''; }}
        >
          Tolak Semua & Kembalikan
        </button>
      </div>

      {#if rejectMode}
        <div class="p-4 rounded-xl bg-rose-50/70 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 space-y-2">
          <div class="font-semibold text-rose-800 dark:text-rose-300">
            Seluruh barang pada dokumen ini akan dikembalikan otomatis dari lokasi virtual transit ke <strong>{storageName(distribution.from_storage_id)}</strong>.
          </div>
          <label for="dst-rej-reason" class="block font-semibold text-rose-800 dark:text-rose-300">
            Alasan Penolakan <span class="text-rose-600">*</span>
          </label>
          <textarea
            id="dst-rej-reason"
            rows="3"
            bind:value={rejectReason}
            required
            placeholder="Misal: Jenis barang tidak sesuai permintaan / kemasan rusak berat"
            class="w-full px-3 py-2 rounded-xl bg-white dark:bg-[#1e1f20] border border-rose-300 dark:border-rose-700 text-xs"
          ></textarea>
        </div>
      {:else}
        {#if hasDiscrepancy}
          <div class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/40 border border-amber-300 dark:border-amber-700 text-amber-800 dark:text-amber-300 flex items-center gap-2">
            <AlertTriangle class="w-4 h-4 shrink-0" />
            <span>Terdapat selisih penerimaan. Sisa kuantitas akan otomatis dikembalikan dari transit virtual ke <strong>{storageName(distribution.from_storage_id)}</strong>. Alasan selisih wajib diisi.</span>
          </div>
        {/if}

        <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
          <table class="w-full text-xs text-left border-collapse">
            <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
              <tr>
                <th class="px-3 py-2 font-semibold">Item</th>
                <th class="px-3 py-2 font-semibold">Batch / ED</th>
                <th class="px-3 py-2 font-semibold text-right">Qty Kirim</th>
                <th class="px-3 py-2 font-semibold text-right">Qty Diterima</th>
                <th class="px-3 py-2 font-semibold text-right">Auto Kembali</th>
                <th class="px-3 py-2 font-semibold">Catatan Baris</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
              {#each receivedRows as r, i (r.id)}
                {@const retQty = Math.max(0, r.dispatched_qty - Number(r.received_qty || 0))}
                <tr>
                  <td class="px-3 py-2 font-medium">{itemName(r.item_id)}</td>
                  <td class="px-3 py-2 font-mono">{r.batch_number}<div class="text-[10px] text-[#747775]">ED: {r.expired_date}</div></td>
                  <td class="px-3 py-2 text-right font-mono">{fmtQty(r.dispatched_qty)}</td>
                  <td class="px-3 py-2 text-right">
                    <label for={`cfm-qty-${i}`} class="sr-only">Qty diterima batch {r.batch_number}</label>
                    <input
                      id={`cfm-qty-${i}`}
                      type="number"
                      step="0.0001"
                      min="0"
                      max={r.dispatched_qty}
                      bind:value={r.received_qty}
                      class="w-24 h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] font-mono text-right text-xs"
                    />
                  </td>
                  <td class="px-3 py-2 text-right font-mono {retQty > 0 ? 'text-rose-600 font-bold' : 'text-[#747775]'}">{fmtQty(retQty)}</td>
                  <td class="px-3 py-2">
                    <label for={`cfm-note-${i}`} class="sr-only">Catatan baris batch {r.batch_number}</label>
                    <input
                      id={`cfm-note-${i}`}
                      type="text"
                      bind:value={r.notes}
                      placeholder={retQty > 0 ? 'Alasan selisih...' : 'Opsional'}
                      class="w-full h-8 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
                    />
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>

        <div>
          <label for="dst-cfm-notes" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
            Catatan Konfirmasi {#if hasDiscrepancy}<span class="text-rose-600">*</span>{/if}
          </label>
          <input
            id="dst-cfm-notes"
            type="text"
            bind:value={confirmNotes}
            placeholder={hasDiscrepancy ? 'Jelaskan alasan selisih penerimaan...' : 'Opsional: barang diterima lengkap & sesuai'}
            class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs"
          />
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" type="button" onclick={onClose}>Batal</M3Button>
    <M3Button
      variant={rejectMode ? 'outlined' : 'filled'}
      type="submit"
      disabled={isProcessing}
    >
      {#if rejectMode}
        <XCircle class="w-4 h-4 text-rose-600" />
        <span>{isProcessing ? 'Memproses...' : 'Tolak & Kembalikan Semua'}</span>
      {:else}
        <PackageCheck class="w-4 h-4" />
        <span>{isProcessing ? 'Memproses...' : 'Konfirmasi Penerimaan'}</span>
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
