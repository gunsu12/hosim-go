<script lang="ts">
  import { Receipt, Loader2, CheckCircle2, AlertCircle } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import SupplierLookupInput from '$lib/components/SupplierLookupInput.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import {
    createAPPayment,
    updateAPPayment,
    listOpenPayables,
  } from '$lib/api/finance/treasury';
  import type {
    APPaymentRecord,
    OpenPayableRecord,
    PaymentMethod,
    WithholdingTaxType,
    PrefillPaymentPayload,
  } from '$lib/types/finance/treasury';
  import {
    formatCurrency,
    formatDate,
    PAYMENT_METHOD_OPTIONS,
    WHT_TYPE_OPTIONS,
    todayISO,
    toNum,
  } from '../formatters';

  interface Props {
    isOpen: boolean;
    mode: 'CREATE' | 'EDIT';
    payment?: APPaymentRecord | null;
    prefill?: PrefillPaymentPayload | null;
    onClose: () => void;
    onSuccess: (saved: APPaymentRecord, mode: 'CREATE' | 'EDIT') => void;
  }

  let { isOpen, mode, payment = null, prefill = null, onClose, onSuccess }: Props = $props();

  interface AllocRowState {
    invoiceId: string;
    invoiceNumber: string;
    payableCoaCode: string;
    invoiceDate: string;
    dueDate: string;
    remaining: number;
    pendingOther: number;
    available: number;
    selected: boolean;
    amount: string;
    notes: string;
  }

  let supplierId = $state('');
  let paymentDate = $state(todayISO());
  let paymentMethod = $state<PaymentMethod>('BANK_TRANSFER');
  let treasuryCoaCode = $state('');
  let referenceNumber = $state('');
  let notes = $state('');

  let bankFeeAmount = $state('0');
  let bankFeeCoaCode = $state('');
  let earlyDiscountAmount = $state('0');
  let earlyDiscountCoaCode = $state('');
  let whtAmount = $state('0');
  let whtCoaCode = $state('');
  let whtType = $state<string>('');
  let whtRef = $state('');

  let rows = $state<AllocRowState[]>([]);
  let isLoadingInvoices = $state(false);
  let isSubmitting = $state(false);
  let errorMessage = $state('');

  const selectedRows = $derived(rows.filter((r) => r.selected && toNum(r.amount) > 0));
  const totalAllocated = $derived(
    selectedRows.reduce((acc, r) => acc + Math.round(toNum(r.amount) * 100) / 100, 0)
  );
  const feeNum = $derived(Math.max(0, Math.round(toNum(bankFeeAmount) * 100) / 100));
  const discNum = $derived(Math.max(0, Math.round(toNum(earlyDiscountAmount) * 100) / 100));
  const whtNum = $derived(Math.max(0, Math.round(toNum(whtAmount) * 100) / 100));
  const vendorTransfer = $derived(Math.round((totalAllocated - discNum - whtNum) * 100) / 100);
  const netCash = $derived(Math.round((vendorTransfer + feeNum) * 100) / 100);

  // Live Debit/Kredit Journal Preview (aggregated by payable_coa_code)
  const journalPreview = $derived.by(() => {
    const lines: { position: 'DEBIT' | 'CREDIT'; coa: string; label: string; amount: number }[] = [];
    const apMap = new Map<string, number>();
    for (const r of selectedRows) {
      apMap.set(r.payableCoaCode, (apMap.get(r.payableCoaCode) || 0) + toNum(r.amount));
    }
    for (const [coa, amt] of Array.from(apMap.entries()).sort((a, b) => a[0].localeCompare(b[0]))) {
      lines.push({ position: 'DEBIT', coa, label: 'Hutang Usaha', amount: amt });
    }
    if (feeNum > 0) {
      lines.push({ position: 'DEBIT', coa: bankFeeCoaCode || '—', label: 'Biaya Admin Bank', amount: feeNum });
    }
    if (netCash > 0) {
      lines.push({ position: 'CREDIT', coa: treasuryCoaCode || '—', label: 'Kas / Bank Keluar', amount: netCash });
    }
    if (discNum > 0) {
      lines.push({ position: 'CREDIT', coa: earlyDiscountCoaCode || '—', label: 'Diskon Pelunasan', amount: discNum });
    }
    if (whtNum > 0) {
      lines.push({ position: 'CREDIT', coa: whtCoaCode || '—', label: `Potongan PPh ${whtType || ''}`.trim(), amount: whtNum });
    }
    const debitSum = lines.filter((l) => l.position === 'DEBIT').reduce((s, l) => s + l.amount, 0);
    const creditSum = lines.filter((l) => l.position === 'CREDIT').reduce((s, l) => s + l.amount, 0);
    return {
      lines,
      debitSum: Math.round(debitSum * 100) / 100,
      creditSum: Math.round(creditSum * 100) / 100,
      balanced: debitSum > 0 && Math.abs(debitSum - creditSum) < 0.005,
    };
  });

  $effect(() => {
    if (isOpen) {
      errorMessage = '';
      if (mode === 'EDIT' && payment) {
        supplierId = payment.supplier_id;
        paymentDate = payment.payment_date;
        paymentMethod = payment.payment_method;
        treasuryCoaCode = payment.treasury_coa_code;
        referenceNumber = payment.reference_number || '';
        notes = payment.notes || '';
        bankFeeAmount = String(toNum(payment.bank_fee_amount));
        bankFeeCoaCode = payment.bank_fee_coa_code || '';
        earlyDiscountAmount = String(toNum(payment.early_discount_amount));
        earlyDiscountCoaCode = payment.early_discount_coa_code || '';
        whtAmount = String(toNum(payment.withholding_tax_amount));
        whtCoaCode = payment.withholding_tax_coa_code || '';
        whtType = payment.withholding_tax_type || '';
        whtRef = payment.withholding_tax_ref || '';
        loadInvoicesForSupplier(payment.supplier_id, payment.allocations);
      } else {
        paymentDate = todayISO();
        paymentMethod = 'BANK_TRANSFER';
        treasuryCoaCode = '';
        referenceNumber = '';
        notes = '';
        bankFeeAmount = '0';
        bankFeeCoaCode = '';
        earlyDiscountAmount = '0';
        earlyDiscountCoaCode = '';
        whtAmount = '0';
        whtCoaCode = '';
        whtType = '';
        whtRef = '';
        if (prefill?.supplierId) {
          supplierId = prefill.supplierId;
          loadInvoicesForSupplier(
            prefill.supplierId,
            undefined,
            new Set(prefill.invoices.map((i) => i.invoice_id))
          );
        } else {
          supplierId = '';
          rows = [];
        }
      }
    }
  });

  async function loadInvoicesForSupplier(
    supId: string,
    existingAllocs?: APPaymentRecord['allocations'],
    preselectIds?: Set<string>
  ) {
    if (!supId) {
      rows = [];
      return;
    }
    isLoadingInvoices = true;
    try {
      const res = await listOpenPayables({ supplier_id: supId, page: 1, limit: 100 });
      const existingMap = new Map((existingAllocs || []).map((a) => [a.purchase_invoice_id, a]));
      const loadedIds = new Set<string>();
      const mapped: AllocRowState[] = res.data.map((inv: OpenPayableRecord) => {
        loadedIds.add(inv.invoice_id);
        const ex = existingMap.get(inv.invoice_id);
        const avail = toNum(inv.available_to_allocate);
        const preSel = preselectIds?.has(inv.invoice_id) ?? false;
        return {
          invoiceId: inv.invoice_id,
          invoiceNumber: inv.invoice_number,
          payableCoaCode: inv.payable_coa_code,
          invoiceDate: inv.invoice_date,
          dueDate: inv.due_date,
          remaining: toNum(inv.remaining_amount),
          pendingOther: toNum(inv.pending_allocated_amount),
          available: avail,
          selected: Boolean(ex) || preSel,
          amount: ex ? String(toNum(ex.allocated_amount)) : preSel ? String(avail) : '',
          notes: ex?.notes || '',
        };
      });
      // Pertahankan alokasi lama yang berada di luar halaman pertama agar tidak terhapus diam-diam saat EDIT.
      for (const ex of existingAllocs || []) {
        if (!loadedIds.has(ex.purchase_invoice_id)) {
          const exAmt = toNum(ex.allocated_amount);
          mapped.push({
            invoiceId: ex.purchase_invoice_id,
            invoiceNumber: ex.invoice_number,
            payableCoaCode: ex.payable_coa_code,
            invoiceDate: '',
            dueDate: '',
            remaining: exAmt,
            pendingOther: 0,
            available: exAmt,
            selected: true,
            amount: String(exAmt),
            notes: ex.notes || '',
          });
        }
      }
      rows = mapped;
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal memuat daftar faktur terbuka pemasok.';
      rows = [];
    } finally {
      isLoadingInvoices = false;
    }
  }

  function handleSupplierChange(id: string) {
    supplierId = id;
    loadInvoicesForSupplier(id);
  }

  function payFull(row: AllocRowState) {
    row.selected = true;
    row.amount = String(row.available);
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    errorMessage = '';
    if (!supplierId) {
      errorMessage = 'Pilih pemasok terlebih dahulu.';
      return;
    }
    if (!treasuryCoaCode) {
      errorMessage = 'Pilih akun kas/bank sumber dana.';
      return;
    }
    if (selectedRows.length === 0) {
      errorMessage = 'Pilih minimal 1 faktur dengan nominal alokasi > 0.';
      return;
    }
    if (vendorTransfer <= 0) {
      errorMessage = 'Total diskon dan potongan PPh tidak boleh sama dengan atau melebihi total alokasi faktur.';
      return;
    }
    if (feeNum > 0 && !bankFeeCoaCode) {
      errorMessage = 'Akun beban administrasi bank wajib dipilih jika biaya bank > 0.';
      return;
    }
    if (discNum > 0 && !earlyDiscountCoaCode) {
      errorMessage = 'Akun diskon pelunasan wajib dipilih jika diskon > 0.';
      return;
    }
    if (whtNum > 0 && !whtCoaCode) {
      errorMessage = 'Akun hutang pajak/PPh wajib dipilih jika potongan PPh > 0.';
      return;
    }

    const basePayload = {
      payment_date: paymentDate,
      payment_method: paymentMethod,
      treasury_coa_code: treasuryCoaCode,
      reference_number: referenceNumber.trim() || null,
      bank_fee_amount: feeNum,
      bank_fee_coa_code: feeNum > 0 ? bankFeeCoaCode : null,
      early_discount_amount: discNum,
      early_discount_coa_code: discNum > 0 ? earlyDiscountCoaCode : null,
      withholding_tax_amount: whtNum,
      withholding_tax_coa_code: whtNum > 0 ? whtCoaCode : null,
      withholding_tax_type: whtNum > 0 && whtType ? (whtType as WithholdingTaxType) : null,
      withholding_tax_ref: whtNum > 0 && whtRef.trim() ? whtRef.trim() : null,
      notes: notes.trim() || null,
      allocations: selectedRows.map((r) => ({
        purchase_invoice_id: r.invoiceId,
        allocated_amount: toNum(r.amount),
        notes: r.notes.trim() || null,
      })),
    };

    isSubmitting = true;
    try {
      const saved = mode === 'EDIT' && payment
        ? await updateAPPayment(payment.id, basePayload)
        : await createAPPayment({ supplier_id: supplierId, ...basePayload });
      onSuccess(saved, mode);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || 'Gagal menyimpan draf payment voucher.';
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={mode === 'EDIT' ? `Ubah Draf ${payment?.payment_number || ''}` : 'Buat Draf Payment Voucher'}
  subtitle="Alokasi pembayaran multi-faktur dengan preview jurnal otomatis SYSTEM_TREASURY"
  size="4xl"
  icon={Receipt}
  onsubmit={handleSubmit}
  {onClose}
>
  <div class="flex flex-col gap-4 text-xs">
    {#if errorMessage}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2">
        <AlertCircle class="w-4 h-4 shrink-0 mt-0.5" />
        <span><strong>Gagal:</strong> {errorMessage}</span>
      </div>
    {/if}

    <!-- Header Fields -->
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <SupplierLookupInput
        label="Pemasok / PBF"
        required
        disabled={mode === 'EDIT'}
        bind:value={supplierId}
        onChange={handleSupplierChange}
      />

      <CoaLookupInput
        label="Akun Kas / Bank Sumber Dana"
        required
        onlyTreasury={true}
        allowManual={false}
        placeholder="Pilih rekening kas/bank..."
        bind:value={treasuryCoaCode}
      />

      <div>
        <label for="pv-date" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
          Tanggal Pembayaran <span class="text-rose-500">*</span>
        </label>
        <input
          id="pv-date"
          type="date"
          max={todayISO()}
          bind:value={paymentDate}
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <M3Select
        label="Metode Pembayaran"
        required
        options={PAYMENT_METHOD_OPTIONS}
        bind:value={paymentMethod}
      />

      <div>
        <label for="pv-ref" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
          Nomor Referensi / Bukti Transfer
        </label>
        <input
          id="pv-ref"
          type="text"
          maxlength={100}
          bind:value={referenceNumber}
          placeholder="Boleh diisi sekarang atau saat Posting (wajib non-tunai)"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono uppercase font-bold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label for="pv-notes" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">
          Catatan Internal
        </label>
        <input
          id="pv-notes"
          type="text"
          maxlength={2000}
          bind:value={notes}
          placeholder="Catatan pembayaran..."
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>
    </div>

    <!-- Invoice Allocation Table -->
    <div class="rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] overflow-hidden">
      <div class="px-3.5 py-2.5 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#3c4043] flex items-center justify-between">
        <span class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Alokasi Faktur Terbuka ({selectedRows.length} dipilih)</span>
        <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">Total: {formatCurrency(totalAllocated)}</span>
      </div>

      {#if isLoadingInvoices}
        <div class="p-6 flex items-center justify-center gap-2 text-[#747775] dark:text-[#9aa0a6]">
          <Loader2 class="w-4 h-4 animate-spin text-[#0b57d0]" />
          <span>Memuat faktur belum lunas...</span>
        </div>
      {:else if !supplierId}
        <div class="p-6 text-center text-[#747775] dark:text-[#9aa0a6]">Pilih pemasok untuk menampilkan faktur terbuka.</div>
      {:else if rows.length === 0}
        <div class="p-6 text-center text-[#747775] dark:text-[#9aa0a6]">Tidak ada faktur POSTED yang belum lunas untuk pemasok ini.</div>
      {:else}
        <div class="overflow-x-auto max-h-56">
          <table class="w-full text-xs">
            <thead class="bg-[#f0f4f9]/60 dark:bg-[#1e1f20] text-[#444746] dark:text-[#c4c7c5] sticky top-0">
              <tr>
                <th class="px-3 py-2 text-left w-10">Pilih</th>
                <th class="px-3 py-2 text-left">No. Faktur</th>
                <th class="px-3 py-2 text-left">Tgl / JT</th>
                <th class="px-3 py-2 text-right">Sisa Tersedia</th>
                <th class="px-3 py-2 text-right w-44">Nominal Alokasi</th>
                <th class="px-3 py-2 text-right w-28">Aksi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-[#f0f4f9] dark:divide-[#2d2f31]">
              {#each rows as row (row.invoiceId)}
                <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/50">
                  <td class="px-3 py-2">
                    <button
                      type="button"
                      onclick={() => {
                        row.selected = !row.selected;
                        if (row.selected && !row.amount) row.amount = String(row.available);
                      }}
                      class="w-5 h-5 rounded-md border flex items-center justify-center cursor-pointer transition-colors {row.selected ? 'bg-[#0b57d0] border-[#0b57d0] text-white' : 'border-[#b0b8c4] dark:border-[#5f6368] bg-white dark:bg-[#1e1f20]'}"
                      aria-label="Pilih faktur {row.invoiceNumber}"
                    >
                      {#if row.selected}<span class="text-[11px] font-bold">✓</span>{/if}
                    </button>
                  </td>
                  <td class="px-3 py-2">
                    <div class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{row.invoiceNumber}</div>
                    <div class="text-[10px] font-mono text-[#747775] dark:text-[#9aa0a6]">COA {row.payableCoaCode}</div>
                  </td>
                  <td class="px-3 py-2 text-[#444746] dark:text-[#c4c7c5]">
                    <div>{formatDate(row.invoiceDate)}</div>
                    <div class="text-[10px] text-[#747775] dark:text-[#9aa0a6]">JT: {formatDate(row.dueDate)}</div>
                  </td>
                  <td class="px-3 py-2 text-right font-mono">
                    <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(row.available)}</div>
                    {#if row.pendingOther > 0}
                      <div class="text-[10px] text-amber-600 dark:text-amber-400">Reserved: {formatCurrency(row.pendingOther)}</div>
                    {/if}
                  </td>
                  <td class="px-3 py-2 text-right">
                    <input
                      type="number"
                      step="0.01"
                      min="0"
                      max={row.available}
                      disabled={!row.selected}
                      bind:value={row.amount}
                      placeholder="0.00"
                      class="w-full h-8 px-2.5 text-right font-mono rounded-lg bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden disabled:opacity-40"
                    />
                  </td>
                  <td class="px-3 py-2 text-right">
                    <button
                      type="button"
                      onclick={() => payFull(row)}
                      class="px-2 py-1 rounded-lg bg-[#e8f0fe] dark:bg-[#0842a0]/40 text-[#0b57d0] dark:text-[#a8c7fa] text-[11px] font-semibold hover:bg-[#d3e3fd] cursor-pointer"
                    >
                      Bayar Penuh
                    </button>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>

    <!-- Optional Adjustments -->
    <div class="p-3.5 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a]/60 border border-[#e1e5ea] dark:border-[#3c4043] flex flex-col gap-3">
      <div class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Penyesuaian Pembayaran (Opsional)</div>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <div>
          <label for="pv-fee" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">Biaya Admin Bank (Rp)</label>
          <input id="pv-fee" type="number" step="0.01" min="0" bind:value={bankFeeAmount} class="w-full h-10 px-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#3c4043] text-xs font-mono text-right text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] focus:outline-hidden" />
        </div>
        <CoaLookupInput label="COA Biaya Bank (EXPENSE)" preferredType="EXPENSE" allowManual={false} bind:value={bankFeeCoaCode} disabled={feeNum <= 0} />

        <div>
          <label for="pv-disc" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">Diskon Pelunasan Cepat (Rp)</label>
          <input id="pv-disc" type="number" step="0.01" min="0" bind:value={earlyDiscountAmount} class="w-full h-10 px-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#3c4043] text-xs font-mono text-right text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] focus:outline-hidden" />
        </div>
        <CoaLookupInput label="COA Diskon (EXPENSE / REVENUE)" allowManual={false} bind:value={earlyDiscountCoaCode} disabled={discNum <= 0} />

        <div>
          <label for="pv-wht" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">Potongan PPh (Rp)</label>
          <input id="pv-wht" type="number" step="0.01" min="0" bind:value={whtAmount} class="w-full h-10 px-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#3c4043] text-xs font-mono text-right text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] focus:outline-hidden" />
        </div>
        <CoaLookupInput label="COA Hutang PPh (LIABILITY)" preferredType="LIABILITY" allowManual={false} bind:value={whtCoaCode} disabled={whtNum <= 0} />

        {#if whtNum > 0}
          <M3Select label="Jenis PPh" options={WHT_TYPE_OPTIONS} placeholder="Pilih jenis PPh..." bind:value={whtType} />
          <div>
            <label for="pv-wht-ref" class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1">Nomor Bukti Potong PPh</label>
            <input id="pv-wht-ref" type="text" maxlength={100} bind:value={whtRef} placeholder="No. e-Bupot / Bukti potong" class="w-full h-10 px-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#3c4043] text-xs font-mono uppercase text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] focus:outline-hidden" />
          </div>
        {/if}
      </div>
    </div>

    <!-- Live Journal Preview & Totals -->
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-3">
      <div class="p-3.5 rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] flex flex-col gap-1.5">
        <div class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3] mb-1">Ringkasan Arus Kas Keluar</div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Total Alokasi Faktur</span>
          <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(totalAllocated)}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">Transfer ke Vendor</span>
          <span class="font-mono font-bold {vendorTransfer <= 0 && totalAllocated > 0 ? 'text-rose-600' : 'text-[#1f1f1f] dark:text-[#e3e3e3]'}">
            {formatCurrency(vendorTransfer)}
          </span>
        </div>
        <div class="flex justify-between">
          <span class="text-[#747775] dark:text-[#9aa0a6]">+ Biaya Admin Bank</span>
          <span class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(feeNum)}</span>
        </div>
        <div class="flex justify-between border-t border-[#e1e5ea] dark:border-[#3c4043] pt-1.5 text-sm font-bold">
          <span class="text-[#1f1f1f] dark:text-[#e3e3e3]">Kas / Bank Keluar Bersih</span>
          <span class="font-mono text-[#0b57d0] dark:text-[#a8c7fa]">{formatCurrency(netCash)}</span>
        </div>
      </div>

      <div class="p-3.5 rounded-2xl border border-[#e1e5ea] dark:border-[#3c4043] flex flex-col gap-1.5">
        <div class="flex items-center justify-between mb-1">
          <span class="font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Preview Jurnal SYSTEM_TREASURY</span>
          {#if journalPreview.balanced}
            <span class="inline-flex items-center gap-1 text-[11px] font-semibold text-emerald-700 dark:text-emerald-300">
              <CheckCircle2 class="w-3.5 h-3.5" /> Seimbang
            </span>
          {/if}
        </div>
        {#if journalPreview.lines.length === 0}
          <span class="text-[#747775] dark:text-[#9aa0a6]">Pilih faktur untuk melihat preview jurnal.</span>
        {:else}
          {#each journalPreview.lines as line, idx (idx)}
            <div class="flex items-center justify-between text-[11px]">
              <div class="flex items-center gap-1.5 min-w-0">
                <span class="px-1.5 py-0.2 rounded font-bold {line.position === 'DEBIT' ? 'bg-blue-50 text-blue-700 dark:bg-blue-950/60 dark:text-blue-300' : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'}">
                  {line.position === 'DEBIT' ? 'D' : 'K'}
                </span>
                <span class="font-mono font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">{line.coa}</span>
                <span class="text-[#747775] dark:text-[#9aa0a6] truncate">{line.label}</span>
              </div>
              <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{formatCurrency(line.amount)}</span>
            </div>
          {/each}
        {/if}
      </div>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>Batal</M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting}>
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 animate-spin" />
        Menyimpan...
      {:else}
        {mode === 'EDIT' ? 'Simpan Perubahan Draf' : 'Simpan Draf Voucher'}
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
