<script lang="ts">
  import { untrack } from 'svelte';
  import {
    Warehouse,
    ArrowRight,
    Truck,
    CheckCircle2,
    XCircle,
    Pencil,
    PackageCheck,
    AlertTriangle,
  } from '@lucide/svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3ToggleCard from '$lib/components/m3/M3ToggleCard.svelte';
  import { auth } from '$lib/stores/auth.svelte';
  import type { DistributionRecord, DistributionStatus, StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    distribution: DistributionRecord | null;
    storages: StorageRecord[];
    catalogItems: ItemSummaryRecord[];
    isProcessing?: boolean;
    errorMsg?: string;
    onClose: () => void;
    onEdit: (dist: DistributionRecord) => void;
    onApprove: (dist: DistributionRecord) => void;
    onDeliver: (dist: DistributionRecord, closeRequest: boolean) => void;
    onOpenConfirm: (dist: DistributionRecord) => void;
    onCancel: (dist: DistributionRecord) => void;
  }

  let {
    isOpen = false,
    distribution = null,
    storages = [],
    catalogItems = [],
    isProcessing = false,
    errorMsg = '',
    onClose,
    onEdit,
    onApprove,
    onDeliver,
    onOpenConfirm,
    onCancel,
  }: Props = $props();

  let closeLinkedRequest = $state(false);
  let wasOpen = false;

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        closeLinkedRequest = false;
      });
    }
    wasOpen = open;
  });

  const storageName = (id: string) => storages.find((s) => s.id === id)?.name || id;
  const itemName = (id: string) => {
    const it = catalogItems.find((i) => i.id === id);
    return it ? `${it.code} — ${it.name}` : id;
  };
  const fmtQty = (v: string | number | undefined) =>
    Number(v || 0).toLocaleString('id-ID', { maximumFractionDigits: 4 });

  const statusBadge: Record<DistributionStatus, string> = {
    OPEN: 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300',
    APPROVED: 'bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300',
    DELIVERED: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    CONFIRMED: 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    REJECTED: 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300',
    CANCELLED: 'bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300',
  };

  const canManage = $derived(
    auth.hasPermission('inventory:distribution:manage') || auth.hasPermission('inventory:manage'),
  );
  const canConfirm = $derived(
    auth.hasPermission('inventory:distribution:confirm') || auth.hasPermission('inventory:manage'),
  );

  // Determine where stock currently resides for the 3-node route strip.
  const activeStage = $derived.by(() => {
    if (!distribution) return 'source';
    if (distribution.status === 'DELIVERED') return 'virtual';
    if (distribution.status === 'CONFIRMED') return 'dest';
    return 'source';
  });
</script>

<M3Modal
  {isOpen}
  title={distribution ? `Distribusi ${distribution.distribution_number}` : 'Detail Distribusi'}
  subtitle={distribution ? `Tanggal: ${distribution.distribution_date}` : ''}
  size="4xl"
  icon={Truck}
  {onClose}
>
  {#if errorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  {#if distribution}
    <div class="space-y-4 text-xs">
      <!-- Status & Meta Strip -->
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <span class="px-2.5 py-1 rounded-full text-[11px] font-bold {statusBadge[distribution.status]}">
            {distribution.status}
          </span>
          {#if distribution.has_discrepancy}
            <span class="px-2.5 py-1 rounded-full text-[11px] font-bold bg-orange-100 text-orange-800 dark:bg-orange-950/60 dark:text-orange-300">
              Ada Selisih / Pengembalian
            </span>
          {/if}
          {#if distribution.distribution_request_id}
            <span class="px-2.5 py-1 rounded-full text-[11px] font-semibold bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/25 dark:text-[#a8c7fa]">
              Dari Permintaan Unit
            </span>
          {:else}
            <span class="px-2.5 py-1 rounded-full text-[11px] font-semibold bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300">
              Distribusi Langsung
            </span>
          {/if}
        </div>
        <div class="text-[11px] text-[#747775]">
          Dibuat oleh <strong>{distribution.created_by}</strong>
          {#if distribution.delivered_by} • Dikirim: <strong>{distribution.delivered_by}</strong>{/if}
          {#if distribution.confirmed_by} • Dikonfirmasi: <strong>{distribution.confirmed_by}</strong>{/if}
        </div>
      </div>

      <!-- 3-Node Visual Route Strip -->
      <div class="grid grid-cols-1 md:grid-cols-11 gap-2 items-center p-3 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div class="md:col-span-3 p-2.5 rounded-xl border {activeStage === 'source' ? 'bg-sky-50 border-sky-300 dark:bg-sky-950/40 dark:border-sky-700' : 'bg-white border-[#e1e5ea] dark:bg-[#1e1f20] dark:border-[#353738]'}">
          <div class="flex items-center gap-1.5 text-[10px] font-bold uppercase tracking-wide text-[#747775]">
            <Warehouse class="w-3.5 h-3.5" />
            <span>Gudang Asal</span>
          </div>
          <div class="font-semibold mt-1 text-[#1f1f1f] dark:text-[#e3e3e3]">{storageName(distribution.from_storage_id)}</div>
        </div>

        <div class="hidden md:flex md:col-span-1 justify-center text-[#747775]">
          <ArrowRight class="w-4 h-4" />
        </div>

        <div class="md:col-span-3 p-2.5 rounded-xl border {activeStage === 'virtual' ? 'bg-amber-50 border-amber-400 dark:bg-amber-950/40 dark:border-amber-600 ring-1 ring-amber-300' : 'bg-white border-[#e1e5ea] dark:bg-[#1e1f20] dark:border-[#353738]'}">
          <div class="flex items-center gap-1.5 text-[10px] font-bold uppercase tracking-wide {activeStage === 'virtual' ? 'text-amber-700 dark:text-amber-300' : 'text-[#747775]'}">
            <Truck class="w-3.5 h-3.5" />
            <span>Lokasi Virtual Transit</span>
          </div>
          <div class="font-semibold mt-1 text-[#1f1f1f] dark:text-[#e3e3e3]">{storageName(distribution.virtual_storage_id)}</div>
          {#if activeStage === 'virtual'}
            <div class="text-[10px] text-amber-700 dark:text-amber-300 mt-0.5 font-semibold">Stok sedang berada di transit</div>
          {/if}
        </div>

        <div class="hidden md:flex md:col-span-1 justify-center text-[#747775]">
          <ArrowRight class="w-4 h-4" />
        </div>

        <div class="md:col-span-3 p-2.5 rounded-xl border {activeStage === 'dest' ? 'bg-emerald-50 border-emerald-400 dark:bg-emerald-950/40 dark:border-emerald-700' : 'bg-white border-[#e1e5ea] dark:bg-[#1e1f20] dark:border-[#353738]'}">
          <div class="flex items-center gap-1.5 text-[10px] font-bold uppercase tracking-wide {activeStage === 'dest' ? 'text-emerald-700 dark:text-emerald-300' : 'text-[#747775]'}">
            <PackageCheck class="w-3.5 h-3.5" />
            <span>Unit / Depo Tujuan</span>
          </div>
          <div class="font-semibold mt-1 text-[#1f1f1f] dark:text-[#e3e3e3]">{storageName(distribution.to_storage_id)}</div>
        </div>
      </div>

      {#if distribution.notes}
        <div class="text-[#444746] dark:text-[#c4c7c5]">
          <span class="font-semibold">Catatan:</span> {distribution.notes}
        </div>
      {/if}
      {#if distribution.confirmation_notes}
        <div class="p-2.5 rounded-xl bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300">
          <span class="font-semibold">Catatan Konfirmasi:</span> {distribution.confirmation_notes}
        </div>
      {/if}
      {#if distribution.rejection_reason}
        <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300">
          <span class="font-semibold">Alasan Penolakan Unit:</span> {distribution.rejection_reason}
        </div>
      {/if}

      <!-- Items & Batches Table -->
      <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3 py-2 font-semibold">Item</th>
              <th class="px-3 py-2 font-semibold">No. Batch</th>
              <th class="px-3 py-2 font-semibold">ED</th>
              <th class="px-3 py-2 font-semibold text-right">Qty Kirim</th>
              <th class="px-3 py-2 font-semibold text-right">Qty Diterima</th>
              <th class="px-3 py-2 font-semibold text-right">Qty Kembali</th>
              <th class="px-3 py-2 font-semibold">Catatan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each distribution.items || [] as it (it.id)}
              <tr>
                <td class="px-3 py-2 font-medium">{itemName(it.item_id)}</td>
                <td class="px-3 py-2 font-mono">{it.batch_number}</td>
                <td class="px-3 py-2 font-mono">{it.expired_date}</td>
                <td class="px-3 py-2 text-right font-mono font-semibold">{fmtQty(it.dispatched_qty)}</td>
                <td class="px-3 py-2 text-right font-mono text-emerald-700 dark:text-emerald-300 font-semibold">{fmtQty(it.received_qty)}</td>
                <td class="px-3 py-2 text-right font-mono {Number(it.returned_qty) > 0 ? 'text-rose-600 font-bold' : 'text-[#747775]'}">{fmtQty(it.returned_qty)}</td>
                <td class="px-3 py-2 text-[11px] text-[#747775]">{it.receipt_notes || it.notes || '-'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      {#if distribution.status === 'APPROVED' && distribution.distribution_request_id && canManage}
        <M3ToggleCard
          title="Tutup permintaan distribusi terkait (CLOSED)"
          description="Aktifkan bila sisa kuantitas permintaan tidak akan dikirim lagi walaupun pengiriman ini parsial."
          colorVariant="primary"
          bind:checked={closeLinkedRequest}
        />
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    {#if distribution?.status === 'OPEN' && canManage}
      <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => onCancel(distribution)}>
        <XCircle class="w-4 h-4 text-rose-600" />
        <span>Batalkan</span>
      </M3Button>
      <M3Button variant="tonal" size="sm" disabled={isProcessing} onclick={() => onEdit(distribution)}>
        <Pencil class="w-4 h-4" />
        <span>Edit Batch / Picking</span>
      </M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={() => onApprove(distribution)}>
        <CheckCircle2 class="w-4 h-4" />
        <span>Setujui Distribusi</span>
      </M3Button>
    {:else if distribution?.status === 'APPROVED' && canManage}
      <M3Button variant="outlined" size="sm" disabled={isProcessing} onclick={() => onCancel(distribution)}>
        <XCircle class="w-4 h-4 text-rose-600" />
        <span>Batalkan</span>
      </M3Button>
      <M3Button size="sm" disabled={isProcessing} onclick={() => onDeliver(distribution, closeLinkedRequest)}>
        <Truck class="w-4 h-4" />
        <span>Kirim ke Virtual Transit</span>
      </M3Button>
    {:else if distribution?.status === 'DELIVERED' && canConfirm}
      <M3Button size="sm" disabled={isProcessing} onclick={() => onOpenConfirm(distribution)}>
        <PackageCheck class="w-4 h-4" />
        <span>Konfirmasi / Tolak Penerimaan</span>
      </M3Button>
    {:else}
      <M3Button variant="text" onclick={onClose}>Tutup</M3Button>
    {/if}
  {/snippet}
</M3Modal>
