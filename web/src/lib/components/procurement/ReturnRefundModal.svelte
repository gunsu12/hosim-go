<script lang="ts">
  import { Banknote, Ban, AlertTriangle, CheckCircle2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import { recordReturnRefund, voidReturnRefund } from '$lib/api/procurement';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import { createIdempotencyKey, formatIDR } from './utils';
  import type { ReturnRecord, ReturnRefundRecord } from '$lib/types/procurement';

  interface Props {
    isOpen: boolean;
    returnDoc: ReturnRecord | null;
    onClose: () => void;
    onSuccess: (msg: string) => void;
  }

  let { isOpen = false, returnDoc = null, onClose, onSuccess }: Props = $props();

  const paymentOptions = [
    { value: 'BANK_TRANSFER', label: 'Transfer Bank' },
    { value: 'CASH', label: 'Tunai / Kas' },
    { value: 'GIRO_CHEQUE', label: 'Giro / Cek' },
    { value: 'VIRTUAL_ACCOUNT', label: 'Virtual Account' },
  ];

  let refundDate = $state(new Date().toISOString().slice(0, 10));
  let paymentMethod = $state<'BANK_TRANSFER' | 'CASH' | 'GIRO_CHEQUE' | 'VIRTUAL_ACCOUNT'>('BANK_TRANSFER');
  let treasuryCOA = $state('1113');
  let referenceNumber = $state('');
  let amount = $state('');
  let notes = $state('');
  let isSaving = $state(false);
  let errorMsg = $state('');
  let submitKey = '';

  const remaining = $derived(
    returnDoc ? Math.max(0, Number(returnDoc.remaining_refund_amount ?? (Number(returnDoc.total_amount) - Number(returnDoc.refunded_amount || 0)))) : 0,
  );
  const canSubmitNew = $derived(
    !!returnDoc &&
      returnDoc.status === 'POSTED' &&
      returnDoc.resolution_type === 'CASH_REFUND' &&
      remaining > 0,
  );

  $effect(() => {
    if (isOpen && returnDoc) {
      errorMsg = '';
      refundDate = new Date().toISOString().slice(0, 10);
      paymentMethod = 'BANK_TRANSFER';
      treasuryCOA = '1113';
      referenceNumber = '';
      const rem = Math.max(0, Number(returnDoc.remaining_refund_amount ?? (Number(returnDoc.total_amount) - Number(returnDoc.refunded_amount || 0))));
      amount = rem > 0 ? rem.toFixed(2) : '';
      notes = '';
      submitKey = createIdempotencyKey(`rrf-${returnDoc.id}`);
    }
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!returnDoc || !canSubmitNew || isSaving) return;
    errorMsg = '';
    const numAmt = Number(amount);
    if (!Number.isFinite(numAmt) || numAmt <= 0) {
      errorMsg = 'Nominal refund harus lebih besar dari nol.';
      return;
    }
    if (numAmt > remaining + 0.001) {
      errorMsg = `Nominal melebihi sisa piutang refund (${formatIDR(remaining)}).`;
      return;
    }
    if (paymentMethod !== 'CASH' && !referenceNumber.trim()) {
      errorMsg = 'Nomor referensi bukti transfer/giro/VA wajib diisi untuk metode non-tunai.';
      return;
    }
    if (!treasuryCOA.trim()) {
      errorMsg = 'Akun Kas/Bank penerima wajib dipilih.';
      return;
    }

    isSaving = true;
    try {
      const rf = await recordReturnRefund(returnDoc.id, {
        refund_date: refundDate,
        payment_method: paymentMethod,
        treasury_coa_code: treasuryCOA.trim(),
        reference_number: referenceNumber.trim() || undefined,
        amount: numAmt.toFixed(2),
        notes: notes.trim() || undefined,
        idempotency_key: submitKey || createIdempotencyKey(`rrf-${returnDoc.id}`),
      });
      onSuccess(`Penerimaan refund ${rf.refund_number} sebesar ${formatIDR(rf.amount)} berhasil dicatat.`);
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal mencatat penerimaan refund.';
    } finally {
      isSaving = false;
    }
  }

  async function handleVoid(rf: ReturnRefundRecord) {
    if (!returnDoc || isSaving) return;
    const ok = await confirmDialog({
      title: 'Batalkan Penerimaan Refund',
      message: `Batalkan refund ${rf.refund_number} (${formatIDR(rf.amount)})? Jurnal penerimaan akan dibalik dan saldo piutang refund (1129) akan dikembalikan.`,
      variant: 'danger',
      confirmText: 'Ya, Void Refund',
    });
    if (!ok) return;
    errorMsg = '';
    isSaving = true;
    try {
      await voidReturnRefund(returnDoc.id, rf.id, {
        reason: `Pembatalan manual refund ${rf.refund_number}`,
        idempotency_key: createIdempotencyKey(`rrf-void-${rf.id}`),
      });
      onSuccess(`Refund ${rf.refund_number} berhasil dibatalkan (VOID).`);
      onClose();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal membatalkan refund.';
    } finally {
      isSaving = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Penerimaan Dana Refund Pemasok (1129)"
  subtitle={returnDoc ? `${returnDoc.return_number} • Sisa Piutang: ${formatIDR(remaining)}` : ''}
  size="2xl"
  icon={Banknote}
  zIndexClass="z-[70]"
  {onClose}
  onsubmit={handleSubmit}
>
  {#if errorMsg}
    <div class="mb-4 p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs flex items-start gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0 mt-0.5" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  {#if returnDoc}
    <div class="space-y-4 text-xs">
      <div class="grid grid-cols-3 gap-3 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div>
          <span class="text-[#747775]">Total Retur</span>
          <div class="font-mono font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatIDR(returnDoc.total_amount)}</div>
        </div>
        <div>
          <span class="text-[#747775]">Sudah Diterima</span>
          <div class="font-mono font-bold text-emerald-700 dark:text-emerald-400">{formatIDR(returnDoc.refunded_amount ?? 0)}</div>
        </div>
        <div>
          <span class="text-[#747775]">Sisa Piutang (1129)</span>
          <div class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{formatIDR(remaining)}</div>
        </div>
      </div>

      {#if canSubmitNew}
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <div>
            <label for="rf-date" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">Tanggal Terima <span class="text-rose-500">*</span></label>
            <input id="rf-date" type="date" required bind:value={refundDate} class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs font-mono" />
          </div>
          <div>
            <label for="rf-method" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">Metode Pembayaran <span class="text-rose-500">*</span></label>
            <M3Select id="rf-method" options={paymentOptions} bind:value={paymentMethod} />
          </div>
          <div class="sm:col-span-2">
            <CoaLookupInput
              label="Akun Kas / Bank Penerima"
              onlyTreasury={true}
              required={true}
              bind:value={treasuryCOA}
              placeholder="Pilih akun Kas/Bank (contoh: 1113 Bank Mandiri)"
            />
          </div>
          <div>
            <label for="rf-amount" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">Nominal Diterima <span class="text-rose-500">*</span></label>
            <input id="rf-amount" type="number" step="0.01" min="0.01" max={remaining} required bind:value={amount} class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs font-mono font-bold" />
          </div>
          <div>
            <label for="rf-ref" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">No. Referensi / Bukti {#if paymentMethod !== 'CASH'}<span class="text-rose-500">*</span>{/if}</label>
            <input id="rf-ref" type="text" maxlength="100" bind:value={referenceNumber} placeholder="No. transfer / slip bank" class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs font-mono uppercase" />
          </div>
          <div class="sm:col-span-2">
            <label for="rf-notes" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">Catatan</label>
            <input id="rf-notes" type="text" maxlength="500" bind:value={notes} placeholder="Keterangan penerimaan dana refund (opsional)" class="w-full h-10 px-3 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-xs" />
          </div>
        </div>
      {/if}

      {#if (returnDoc.refunds || []).length > 0}
        <div class="pt-2">
          <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mb-2">Riwayat Penerimaan Refund</div>
          <div class="overflow-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
            <table class="w-full text-xs text-left border-collapse">
              <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
                <tr>
                  <th class="px-3 py-2">No. Refund</th>
                  <th class="px-3 py-2">Tgl</th>
                  <th class="px-3 py-2">Kas/Bank</th>
                  <th class="px-3 py-2 text-right">Nominal</th>
                  <th class="px-3 py-2">Status</th>
                  <th class="px-3 py-2 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
                {#each returnDoc.refunds || [] as rf (rf.id)}
                  <tr>
                    <td class="px-3 py-2 font-mono">{rf.refund_number}</td>
                    <td class="px-3 py-2 font-mono">{rf.refund_date}</td>
                    <td class="px-3 py-2 font-mono">{rf.treasury_coa_code} ({rf.payment_method})</td>
                    <td class="px-3 py-2 text-right font-mono font-semibold">{formatIDR(rf.amount)}</td>
                    <td class="px-3 py-2">
                      <span class="px-2 py-0.5 rounded-full text-[10px] font-bold {rf.status === 'POSTED' ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300' : 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300'}">
                        {rf.status}
                      </span>
                    </td>
                    <td class="px-3 py-2 text-right">
                      {#if rf.status === 'POSTED'}
                        <M3Button variant="text" size="sm" disabled={isSaving} onclick={() => handleVoid(rf)}>
                          <Ban class="w-3.5 h-3.5 text-rose-600" />
                          <span class="text-rose-600">Void</span>
                        </M3Button>
                      {:else}
                        <span class="text-[#747775]">-</span>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSaving}>Tutup</M3Button>
    {#if canSubmitNew}
      <M3Button variant="filled" type="submit" disabled={isSaving}>
        <CheckCircle2 class="w-4 h-4 mr-1" />
        <span>{isSaving ? 'Menyimpan...' : 'Catat Refund'}</span>
      </M3Button>
    {/if}
  {/snippet}
</M3Modal>
