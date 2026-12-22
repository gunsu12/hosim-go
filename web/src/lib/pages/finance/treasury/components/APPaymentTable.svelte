<script lang="ts">
  import {
    Eye,
    MoreVertical,
    Edit3,
    Send,
    CheckCircle2,
    XCircle,
    RotateCcw,
    Ban,
    Trash2,
  } from '@lucide/svelte';
  import { auth } from '$lib/stores/auth.svelte';
  import type { APPaymentRecord } from '$lib/types/finance/treasury';
  import APPaymentStatusBadge from './APPaymentStatusBadge.svelte';
  import { formatCurrency, formatDate, PAYMENT_METHOD_LABEL } from '../formatters';

  interface Props {
    items: APPaymentRecord[];
    isLoading: boolean;
    onView: (p: APPaymentRecord) => void;
    onEdit: (p: APPaymentRecord) => void;
    onSubmit: (p: APPaymentRecord) => void;
    onApprove: (p: APPaymentRecord) => void;
    onReject: (p: APPaymentRecord) => void;
    onReturn: (p: APPaymentRecord) => void;
    onPost: (p: APPaymentRecord) => void;
    onVoid: (p: APPaymentRecord) => void;
    onCancel: (p: APPaymentRecord) => void;
  }

  let {
    items,
    isLoading,
    onView,
    onEdit,
    onSubmit,
    onApprove,
    onReject,
    onReturn,
    onPost,
    onVoid,
    onCancel,
  }: Props = $props();

  let openMenuId = $state<string | null>(null);
  let menuStyle = $state('');
  let activeMenuPayment = $state<APPaymentRecord | null>(null);

  function closeMenu() {
    openMenuId = null;
    activeMenuPayment = null;
  }

  function runMenuAction(action: (payment: APPaymentRecord) => void) {
    const target = activeMenuPayment;
    closeMenu();
    if (target) {
      action(target);
    }
  }

  function toggleMenu(e: MouseEvent, p: APPaymentRecord) {
    e.stopPropagation();
    if (openMenuId === p.id) {
      closeMenu();
      return;
    }
    const btn = e.currentTarget as HTMLElement;
    const rect = btn.getBoundingClientRect();
    const spaceBelow = window.innerHeight - rect.bottom;
    const width = 210;
    let left = rect.right - width;
    if (left < 12) left = 12;

    if (spaceBelow < 220 && rect.top > spaceBelow) {
      menuStyle = `position: fixed; left: ${left}px; bottom: ${window.innerHeight - rect.top + 6}px; width: ${width}px; z-index: 9999;`;
    } else {
      menuStyle = `position: fixed; left: ${left}px; top: ${rect.bottom + 6}px; width: ${width}px; z-index: 9999;`;
    }
    openMenuId = p.id;
    activeMenuPayment = p;
  }

  function hasAnyMenuAction(p: APPaymentRecord): boolean {
    if (p.status === 'DRAFT') {
      return auth.hasPermission('finance:payment:update') || auth.hasPermission('finance:payment:submit') || auth.hasPermission('finance:payment:cancel');
    }
    if (p.status === 'SUBMITTED') {
      return auth.hasPermission('finance:payment:approve');
    }
    if (p.status === 'APPROVED') {
      return auth.hasPermission('finance:payment:post') || auth.hasPermission('finance:payment:cancel');
    }
    if (p.status === 'POSTED') {
      return auth.hasPermission('finance:payment:void');
    }
    return false;
  }
</script>

<svelte:window onclick={closeMenu} onkeydown={(e) => { if (e.key === 'Escape') closeMenu(); }} onscroll={closeMenu} />

<div class="rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] overflow-hidden bg-white dark:bg-[#1e1f20]">
  <div class="overflow-x-auto" onscroll={closeMenu}>
    <table class="w-full text-xs">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] border-b border-[#e1e5ea] dark:border-[#3c4043]">
        <tr>
          <th class="px-4 py-3 text-left font-semibold">No. PV</th>
          <th class="px-4 py-3 text-left font-semibold">Tgl Bayar</th>
          <th class="px-4 py-3 text-left font-semibold">Pemasok</th>
          <th class="px-4 py-3 text-left font-semibold">Akun Kas / Bank</th>
          <th class="px-4 py-3 text-left font-semibold">Metode</th>
          <th class="px-4 py-3 text-right font-semibold">Transfer Vendor</th>
          <th class="px-4 py-3 text-right font-semibold">Biaya Bank</th>
          <th class="px-4 py-3 text-right font-semibold">Kas Keluar Bersih</th>
          <th class="px-4 py-3 text-center font-semibold">Status</th>
          <th class="px-4 py-3 text-right font-semibold w-28">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
        {#if isLoading}
          <tr>
            <td colspan="10" class="px-4 py-10 text-center text-[#747775] dark:text-[#9aa0a6]">Memuat daftar payment voucher...</td>
          </tr>
        {:else if items.length === 0}
          <tr>
            <td colspan="10" class="px-4 py-10 text-center text-[#747775] dark:text-[#9aa0a6]">Belum ada payment voucher sesuai filter.</td>
          </tr>
        {:else}
          {#each items as p (p.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/50 transition-colors">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">{p.payment_number}</td>
              <td class="px-4 py-3 text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">{formatDate(p.payment_date)}</td>
              <td class="px-4 py-3">
                <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{p.supplier_name || p.supplier_id}</div>
                <div class="text-[11px] font-mono text-[#747775] dark:text-[#9aa0a6]">{p.allocations.length} faktur</div>
              </td>
              <td class="px-4 py-3">
                <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{p.treasury_coa_code}</div>
                <div class="text-[11px] text-[#747775] dark:text-[#9aa0a6] truncate max-w-40">{p.treasury_coa_name || ''}</div>
              </td>
              <td class="px-4 py-3 text-[#444746] dark:text-[#c4c7c5] whitespace-nowrap">
                <div>{PAYMENT_METHOD_LABEL[p.payment_method] || p.payment_method}</div>
                {#if p.reference_number}
                  <div class="text-[10px] font-mono text-[#747775] dark:text-[#9aa0a6]">{p.reference_number}</div>
                {/if}
              </td>
              <td class="px-4 py-3 text-right font-mono text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">{formatCurrency(p.vendor_transfer_amount)}</td>
              <td class="px-4 py-3 text-right font-mono text-[#747775] dark:text-[#9aa0a6] whitespace-nowrap">{formatCurrency(p.bank_fee_amount)}</td>
              <td class="px-4 py-3 text-right font-mono font-bold text-[#1f1f1f] dark:text-[#e3e3e3] whitespace-nowrap">{formatCurrency(p.net_cash_amount)}</td>
              <td class="px-4 py-3 text-center whitespace-nowrap">
                <APPaymentStatusBadge status={p.status} />
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1">
                  <button
                    type="button"
                    onclick={() => onView(p)}
                    title="Lihat Detail"
                    class="p-1.5 rounded-lg text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#e8f0fe] dark:hover:bg-[#0842a0]/40 cursor-pointer transition-colors"
                  >
                    <Eye class="w-4 h-4" />
                  </button>
                  {#if hasAnyMenuAction(p)}
                    <button
                      type="button"
                      onclick={(e) => toggleMenu(e, p)}
                      title="Aksi Lainnya"
                      class="p-1.5 rounded-lg text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#3c4043] cursor-pointer transition-colors"
                    >
                      <MoreVertical class="w-4 h-4" />
                    </button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>

{#if openMenuId && activeMenuPayment}
  {@const p = activeMenuPayment}
  <div
    style={menuStyle}
    class="bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#3c4043] rounded-2xl shadow-xl py-1.5 text-xs flex flex-col"
  >
    {#if p.status === 'DRAFT'}
      {#if auth.hasPermission('finance:payment:update')}
        <button type="button" onclick={() => runMenuAction(onEdit)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-[#f0f4f9] dark:hover:bg-[#3c4043] text-[#1f1f1f] dark:text-[#e3e3e3] cursor-pointer">
          <Edit3 class="w-3.5 h-3.5" /> Ubah Draf
        </button>
      {/if}
      {#if auth.hasPermission('finance:payment:submit')}
        <button type="button" onclick={() => runMenuAction(onSubmit)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-[#f0f4f9] dark:hover:bg-[#3c4043] text-amber-700 dark:text-amber-300 cursor-pointer">
          <Send class="w-3.5 h-3.5" /> Ajukan Persetujuan
        </button>
      {/if}
      {#if auth.hasPermission('finance:payment:cancel')}
        <button type="button" onclick={() => runMenuAction(onCancel)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 cursor-pointer">
          <Trash2 class="w-3.5 h-3.5" /> Hapus Draf
        </button>
      {/if}
    {:else if p.status === 'SUBMITTED' && auth.hasPermission('finance:payment:approve')}
      <button type="button" onclick={() => runMenuAction(onApprove)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-[#f0f4f9] dark:hover:bg-[#3c4043] text-blue-700 dark:text-blue-300 cursor-pointer">
        <CheckCircle2 class="w-3.5 h-3.5" /> Setujui Pencairan
      </button>
      <button type="button" onclick={() => runMenuAction(onReturn)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-[#f0f4f9] dark:hover:bg-[#3c4043] text-amber-700 dark:text-amber-300 cursor-pointer">
        <RotateCcw class="w-3.5 h-3.5" /> Kembalikan Revisi
      </button>
      <button type="button" onclick={() => runMenuAction(onReject)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 cursor-pointer">
        <XCircle class="w-3.5 h-3.5" /> Tolak Voucher
      </button>
    {:else if p.status === 'APPROVED'}
      {#if auth.hasPermission('finance:payment:post')}
        <button type="button" onclick={() => runMenuAction(onPost)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-emerald-50 dark:hover:bg-emerald-950/40 text-emerald-700 dark:text-emerald-300 cursor-pointer">
          <Send class="w-3.5 h-3.5" /> Posting Pembayaran
        </button>
      {/if}
      {#if auth.hasPermission('finance:payment:cancel')}
        <button type="button" onclick={() => runMenuAction(onCancel)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 cursor-pointer">
          <Trash2 class="w-3.5 h-3.5" /> Batalkan Voucher
        </button>
      {/if}
    {:else if p.status === 'POSTED' && auth.hasPermission('finance:payment:void')}
      <button type="button" onclick={() => runMenuAction(onVoid)} class="px-3.5 py-2 text-left flex items-center gap-2 hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 cursor-pointer">
        <Ban class="w-3.5 h-3.5" /> Void Pembayaran
      </button>
    {/if}
  </div>
{/if}
