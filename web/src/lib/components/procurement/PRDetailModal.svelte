<script lang="ts">
  import {
    AlertTriangle,
    CheckCircle2,
    ClipboardList,
    Send,
    XCircle
  } from '@lucide/svelte';
  import {
    approveRequisition,
    cancelRequisition,
    rejectRequisition,
    submitRequisition
  } from '$lib/api/procurement';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import PRActionConfirmModal from '$lib/components/procurement/PRActionConfirmModal.svelte';
  import { PO_CATEGORY_LABEL } from '$lib/components/procurement/poHelpers';
  import { PR_STATUS_BADGE } from '$lib/components/procurement/prHelpers';
  import { formatIDR } from '$lib/components/procurement/utils';
  import type { PRRecord, SupplierRecord } from '$lib/types/procurement';
  import type {
    ItemProductLineRecord,
    ItemSummaryRecord
  } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    pr: PRRecord | null;
    deptMap: Map<string, string>;
    storageMap: Map<string, string>;
    productLineMap: Map<string, ItemProductLineRecord>;
    itemMap: Map<string, ItemSummaryRecord>;
    supplierMap: Map<string, SupplierRecord>;
    getBaseUnitName: (itemId: string) => string;
    onUpdated: (updated: PRRecord, message: string) => void | Promise<void>;
    onClose: () => void;
  }

  let {
    isOpen,
    pr,
    deptMap,
    storageMap,
    productLineMap,
    itemMap,
    supplierMap,
    getBaseUnitName,
    onUpdated,
    onClose
  }: Props = $props();

  let isProcessing = $state(false);
  let detailErrorMsg = $state('');
  let actionMode = $state<'reject' | 'cancel' | null>(null);
  let actionErrorMsg = $state('');

  $effect(() => {
    if (isOpen) {
      detailErrorMsg = '';
      actionMode = null;
      actionErrorMsg = '';
    }
  });

  const estimatedTotal = $derived.by(() => {
    if (!pr?.items) return 0;
    let total = 0;
    for (const it of pr.items) {
      total +=
        Number(it.requested_qty || 0) * Number(it.estimated_unit_price || 0);
    }
    return total;
  });

  function openActionModal(mode: 'reject' | 'cancel') {
    actionMode = mode;
    actionErrorMsg = '';
  }

  function closeActionModal() {
    if (isProcessing) return;
    actionMode = null;
    actionErrorMsg = '';
  }

  async function runWorkflowAction(
    action: 'submit' | 'approve' | 'reject' | 'cancel',
    reason = ''
  ) {
    if (!pr || isProcessing) return;
    detailErrorMsg = '';
    actionErrorMsg = '';

    if (action === 'reject' && !reason.trim()) {
      actionErrorMsg = 'Alasan penolakan wajib diisi.';
      return;
    }

    if (action === 'approve') {
      const ok = await confirmDialog({
        title: 'Setujui PR',
        message: `Setujui usulan ${pr.pr_number}?`,
        confirmText: 'Setujui'
      });
      if (!ok) return;
    }

    isProcessing = true;
    try {
      let updated: PRRecord;
      let successMsg: string;
      if (action === 'submit') {
        updated = await submitRequisition(pr.id);
        successMsg = 'PR berhasil diajukan untuk persetujuan.';
      } else if (action === 'approve') {
        updated = await approveRequisition(pr.id);
        successMsg = 'PR berhasil disetujui.';
      } else if (action === 'reject') {
        updated = await rejectRequisition(pr.id, reason.trim());
        actionMode = null;
        successMsg = 'PR berhasil ditolak.';
      } else {
        updated = await cancelRequisition(pr.id, reason.trim());
        actionMode = null;
        successMsg = 'PR berhasil dibatalkan.';
      }
      await onUpdated(updated, successMsg);
    } catch (err) {
      const msg =
        err instanceof Error ? err.message : 'Gagal memproses aksi PR';
      if (action === 'reject' || action === 'cancel') {
        actionErrorMsg = msg;
      } else {
        detailErrorMsg = msg;
      }
    } finally {
      isProcessing = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={pr ? `Detail PR ${pr.pr_number}` : 'Detail PR'}
  subtitle={pr
    ? `Status: ${pr.status} • Prioritas: ${pr.priority}${pr.is_cito ? ' • CITO' : ''}`
    : ''}
  size="4xl"
  icon={ClipboardList}
  closeOnEscape={!actionMode}
  {onClose}
>
  {#if detailErrorMsg}
    <div
      class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2"
    >
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{detailErrorMsg}</span>
    </div>
  {/if}

  {#if pr}
    {@const selectedPL = pr.product_line_id
      ? productLineMap.get(pr.product_line_id)
      : undefined}
    <div class="flex flex-col gap-4 text-xs">
      <div
        class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3 p-3.5 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"
      >
        <div>
          <span class="text-[#747775]">Departemen:</span>
          <div class="font-semibold">
            {deptMap.get(pr.department_id) || pr.department_id}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Target Gudang:</span>
          <div class="font-semibold">
            {pr.target_storage_id
              ? storageMap.get(pr.target_storage_id) || pr.target_storage_id
              : '-'}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Product Line:</span>
          <div class="font-semibold">
            {selectedPL
              ? `${selectedPL.code} — ${selectedPL.name}`
              : pr.product_line_id || '-'}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Jenis Pemesanan:</span>
          <div class="font-semibold">
            {pr.order_category
              ? PO_CATEGORY_LABEL[pr.order_category] || pr.order_category
              : 'Otomatis per Item'}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Tanggal Usulan:</span>
          <div class="font-mono font-semibold">{pr.request_date}</div>
        </div>
        <div>
          <span class="text-[#747775]">Tanggal Dibutuhkan:</span>
          <div class="font-mono font-semibold">
            {pr.needed_by_date || '-'}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Prioritas:</span>
          <div class="flex items-center gap-1.5 font-semibold">
            <span>{pr.priority}</span>
            {#if pr.is_cito}
              <span
                class="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300"
              >
                CITO
              </span>
            {/if}
          </div>
        </div>
        <div>
          <span class="text-[#747775]">Status:</span>
          <div class="mt-0.5">
            <span
              class="px-2 py-0.5 rounded-full text-[11px] font-semibold {PR_STATUS_BADGE[
                pr.status
              ]}"
            >
              {pr.status}
            </span>
          </div>
        </div>
      </div>

      {#if pr.notes}
        <div
          class="p-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738]"
        >
          <div class="text-[11px] text-[#747775] font-semibold mb-1">
            Catatan PR
          </div>
          <div class="text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-pre-wrap">
            {pr.notes}
          </div>
        </div>
      {/if}

      {#if pr.rejection_reason}
        <div
          class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300"
        >
          <span class="font-semibold">Alasan Penolakan:</span>
          {pr.rejection_reason}
        </div>
      {/if}

      {#if pr.cancel_reason}
        <div
          class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 text-amber-900 dark:text-amber-200"
        >
          <span class="font-semibold">Alasan Pembatalan:</span>
          {pr.cancel_reason}
        </div>
      {/if}

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div
        tabindex="0"
        role="region"
        aria-label="Daftar Item Detail PR"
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
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Diminta
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Sudah Jadi PO
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Sisa
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Est. Harga &amp; Disc
              </th>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Supplier Preferensi
              </th>
              <th
                scope="col"
                class="px-3 py-2 font-semibold text-right whitespace-nowrap"
              >
                Subtotal
              </th>
              <th scope="col" class="px-3 py-2 font-semibold whitespace-nowrap">
                Status Item
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each pr.items || [] as it (it.id)}
              {@const conv = Number(it.conversion_factor || 1)}
              {@const reqQty = Number(it.requested_qty || 0)}
              {@const ordQty = Number(it.ordered_qty || 0)}
              {@const remQty = Number(it.remaining_qty || 0)}
              {@const priceNum = Number(it.estimated_unit_price || 0)}
              {@const disc1 = Number(it.discount_1_percent || 0)}
              {@const disc2 = Number(it.discount_2_percent || 0)}
              {@const lineSubtotal = reqQty * priceNum}
              {@const catItem = itemMap.get(it.item_id)}
              {@const prefSupplier = it.preferred_supplier_id
                ? supplierMap.get(it.preferred_supplier_id)
                : undefined}
              {@const baseUnit = getBaseUnitName(it.item_id)}
              <tr>
                <td class="px-3 py-2 font-medium min-w-[180px]">
                  <div class="flex items-center gap-1.5 flex-wrap">
                    {#if catItem?.code}
                      <span
                        class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]"
                      >
                        {catItem.code}
                      </span>
                    {/if}
                    <span>{catItem?.name || it.item_id}</span>
                    {#if catItem?.item_type}
                      <span
                        class="inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]"
                      >
                        {catItem.item_type}
                      </span>
                    {/if}
                  </div>
                  {#if it.specifications}
                    <div class="text-[11px] text-[#747775]">
                      Spek: {it.specifications}
                    </div>
                  {/if}
                  {#if it.notes}
                    <div class="text-[11px] text-[#747775]">
                      Catatan: {it.notes}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <div class="font-medium">{it.unit_name}</div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      1 {it.unit_name} = {conv.toLocaleString('id-ID')}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {reqQty.toLocaleString('id-ID')}
                    <span class="font-sans text-[#747775]">{it.unit_name}</span>
                  </div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      = {(reqQty * conv).toLocaleString('id-ID')}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div>
                    {ordQty.toLocaleString('id-ID')}
                    <span class="font-sans text-[#747775]">{it.unit_name}</span>
                  </div>
                  {#if conv > 1 && ordQty > 0}
                    <div class="text-[11px] text-[#747775]">
                      = {(ordQty * conv).toLocaleString('id-ID')}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right font-mono whitespace-nowrap">
                  <div class="font-bold text-[#0b57d0] dark:text-[#a8c7fa]">
                    {remQty.toLocaleString('id-ID')}
                    <span class="font-sans font-semibold">{it.unit_name}</span>
                  </div>
                  {#if conv > 1}
                    <div class="text-[11px] text-[#747775]">
                      = {(remQty * conv).toLocaleString('id-ID')}
                      {baseUnit}
                    </div>
                  {/if}
                </td>
                <td class="px-3 py-2 text-right whitespace-nowrap">
                  <div class="font-mono">{formatIDR(priceNum)}</div>
                  {#if disc1 > 0 || disc2 > 0}
                    <div
                      class="text-[11px] text-amber-700 dark:text-amber-300 font-mono"
                    >
                      Disc {disc1}%{disc2 > 0 ? ` + ${disc2}%` : ''}
                    </div>
                  {/if}
                </td>
                <td
                  class="px-3 py-2 max-w-[160px] truncate"
                  title={prefSupplier
                    ? `${prefSupplier.code} — ${prefSupplier.name}`
                    : it.preferred_supplier_id || ''}
                >
                  {#if prefSupplier}
                    <span class="font-mono text-[11px] text-[#747775]">
                      {prefSupplier.code}
                    </span>
                    <span class="ml-1">{prefSupplier.name}</span>
                  {:else if it.preferred_supplier_id}
                    <span class="font-mono text-[11px]">
                      {it.preferred_supplier_id}
                    </span>
                  {:else}
                    <span class="text-[#747775]">-</span>
                  {/if}
                </td>
                <td
                  class="px-3 py-2 text-right font-mono font-semibold whitespace-nowrap"
                >
                  {formatIDR(lineSubtotal)}
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <span
                    class="badge badge-xs {it.item_status === 'REJECTED'
                      ? 'badge-error'
                      : it.item_status === 'APPROVED'
                        ? 'badge-info'
                        : it.item_status === 'CONVERTED' ||
                            it.item_status === 'CLOSED'
                          ? 'badge-success'
                          : 'badge-ghost'}"
                  >
                    {it.item_status}
                  </span>
                  {#if it.rejection_reason}
                    <div class="text-[10px] text-rose-600 mt-0.5">
                      {it.rejection_reason}
                    </div>
                  {/if}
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
                class="px-3 py-2.5 text-right font-semibold text-[#444746] dark:text-[#c4c7c5]"
              >
                Total Estimasi Usulan PR
              </td>
              <td
                class="px-3 py-2.5 text-right font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap"
              >
                {formatIDR(estimatedTotal)}
              </td>
              <td></td>
            </tr>
          </tfoot>
        </table>
      </div>

      <!-- Informasi Audit -->
      <div
        class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-1 text-[11px]"
      >
        <div class="flex justify-between">
          <span>Dibuat Oleh</span>
          <span class="font-medium">
            {pr.created_by} ({new Date(pr.created_at).toLocaleString('id-ID')})
          </span>
        </div>
        {#if pr.submitted_by}
          <div class="flex justify-between">
            <span>Diajukan Oleh</span>
            <span class="font-medium">
              {pr.submitted_by} ({pr.submitted_at
                ? new Date(pr.submitted_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if pr.approved_by}
          <div class="flex justify-between">
            <span>Disetujui Oleh</span>
            <span class="font-medium">
              {pr.approved_by} ({pr.approved_at
                ? new Date(pr.approved_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if pr.rejected_by}
          <div class="flex justify-between text-rose-700 dark:text-rose-300">
            <span>Ditolak Oleh</span>
            <span class="font-medium">
              {pr.rejected_by} ({pr.rejected_at
                ? new Date(pr.rejected_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        {#if pr.cancelled_by}
          <div class="flex justify-between text-amber-700 dark:text-amber-300">
            <span>Dibatalkan Oleh</span>
            <span class="font-medium">
              {pr.cancelled_by} ({pr.cancelled_at
                ? new Date(pr.cancelled_at).toLocaleString('id-ID')
                : '-'})
            </span>
          </div>
        {/if}
        <div class="flex justify-between">
          <span>Terakhir Diubah</span>
          <span class="font-medium">
            {pr.updated_by || pr.created_by} ({new Date(
              pr.updated_at
            ).toLocaleString('id-ID')})
          </span>
        </div>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    {#if pr}
      {#if pr.status === 'DRAFT' && auth.hasPermission('procurement:requisition:submit')}
        <M3Button
          size="sm"
          disabled={isProcessing}
          onclick={() => runWorkflowAction('submit')}
        >
          <Send class="w-4 h-4" />
          <span>Ajukan (Submit)</span>
        </M3Button>
      {/if}
      {#if pr.status === 'SUBMITTED' && auth.hasPermission('procurement:requisition:approve')}
        <M3Button
          variant="outlined"
          size="sm"
          disabled={isProcessing}
          onclick={() => openActionModal('reject')}
        >
          <XCircle class="w-4 h-4 text-rose-600" />
          <span>Tolak</span>
        </M3Button>
        <M3Button
          size="sm"
          disabled={isProcessing}
          onclick={() => runWorkflowAction('approve')}
        >
          <CheckCircle2 class="w-4 h-4" />
          <span>Setujui</span>
        </M3Button>
      {/if}
      {#if (pr.status === 'DRAFT' || pr.status === 'APPROVED') && auth.hasPermission('procurement:requisition:cancel')}
        <M3Button
          variant="outlined"
          size="sm"
          disabled={isProcessing}
          onclick={() => openActionModal('cancel')}
        >
          Batalkan PR
        </M3Button>
      {/if}
    {/if}
  {/snippet}
</M3Modal>

<PRActionConfirmModal
  mode={actionMode}
  prNumber={pr?.pr_number || ''}
  {isProcessing}
  errorMsg={actionErrorMsg}
  onConfirm={(reason) => {
    if (actionMode) void runWorkflowAction(actionMode, reason);
  }}
  onClose={closeActionModal}
/>
