<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Plus,
    Trash2,
    CheckCircle2,
    AlertCircle,
    FileText,
    Calculator,
    ArrowDownUp,
    Search
  } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { getPostableAccounts } from '$lib/api/accounting';
  import type { AccountRecord } from '$lib/types/accounting/account';
  import type {
    JournalRecord,
    JournalType,
    EntryPosition,
    CreateJournalDTO,
    UpdateJournalDTO,
    JournalLineInput
  } from '$lib/types/accounting/journal';

  interface Props {
    isOpen: boolean;
    mode: 'create' | 'edit';
    journal?: JournalRecord | null;
    isSubmitting?: boolean;
    onClose: () => void;
    onSubmit: (payload: CreateJournalDTO | UpdateJournalDTO) => Promise<void>;
  }

  let {
    isOpen = false,
    mode = 'create',
    journal = null,
    isSubmitting = false,
    onClose,
    onSubmit
  }: Props = $props();

  interface FormLine {
    id: string; // local client key
    account_id: string;
    entry_position: EntryPosition;
    amount: number | string;
    memo: string;
    department_id?: string;
  }

  // Form Fields
  let entryDate = $state(new Date().toISOString().split('T')[0]);
  let entryType = $state<JournalType>('GENERAL');
  let referenceNumber = $state('');
  let description = $state('');
  let lines = $state<FormLine[]>([]);

  // Accounts List
  let postableAccounts = $state<AccountRecord[]>([]);
  let isLoadingAccounts = $state(false);
  let formError = $state<string | null>(null);

  // Load postable accounts on mount or open
  $effect(() => {
    if (isOpen) {
      loadAccounts();
      initForm();
    }
  });

  async function loadAccounts() {
    if (postableAccounts.length > 0) return;
    isLoadingAccounts = true;
    try {
      postableAccounts = await getPostableAccounts();
    } catch (e: any) {
      console.error('Failed to load postable accounts:', e);
    } finally {
      isLoadingAccounts = false;
    }
  }

  function initForm() {
    formError = null;
    if (mode === 'edit' && journal) {
      entryDate = journal.entry_date || new Date().toISOString().split('T')[0];
      entryType = journal.entry_type || 'GENERAL';
      referenceNumber = journal.reference_number || '';
      description = journal.description || '';
      if (journal.lines && journal.lines.length > 0) {
        lines = journal.lines.map((l, idx) => ({
          id: `line-${idx}-${Date.now()}`,
          account_id: l.account_id,
          entry_position: l.entry_position,
          amount: l.amount,
          memo: l.memo || '',
          department_id: l.department_id || undefined
        }));
      } else {
        resetDefaultLines();
      }
    } else {
      entryDate = new Date().toISOString().split('T')[0];
      entryType = 'GENERAL';
      referenceNumber = '';
      description = '';
      resetDefaultLines();
    }
  }

  function resetDefaultLines() {
    lines = [
      {
        id: `line-1-${Date.now()}`,
        account_id: '',
        entry_position: 'DEBIT',
        amount: '',
        memo: ''
      },
      {
        id: `line-2-${Date.now() + 1}`,
        account_id: '',
        entry_position: 'CREDIT',
        amount: '',
        memo: ''
      }
    ];
  }

  function addLine(pos: EntryPosition = 'DEBIT') {
    lines = [
      ...lines,
      {
        id: `line-${Date.now()}-${Math.random()}`,
        account_id: '',
        entry_position: pos,
        amount: '',
        memo: ''
      }
    ];
  }

  function removeLine(idx: number) {
    if (lines.length <= 2) {
      formError = 'Minimal harus memiliki 2 baris transaksi jurnal';
      return;
    }
    formError = null;
    lines = lines.filter((_, i) => i !== idx);
  }

  // Calculations
  const totalDebit = $derived.by(() => {
    return lines.reduce((acc, l) => {
      const val = typeof l.amount === 'number' ? l.amount : parseFloat(String(l.amount)) || 0;
      return l.entry_position === 'DEBIT' ? acc + val : acc;
    }, 0);
  });

  const totalCredit = $derived.by(() => {
    return lines.reduce((acc, l) => {
      const val = typeof l.amount === 'number' ? l.amount : parseFloat(String(l.amount)) || 0;
      return l.entry_position === 'CREDIT' ? acc + val : acc;
    }, 0);
  });

  const difference = $derived(Math.abs(totalDebit - totalCredit));
  const todayDateStr = $derived(new Date().toISOString().split('T')[0]);
  const isBackdate = $derived(entryDate < todayDateStr);

  const isBalanced = $derived(
    lines.length >= 2 &&
    totalDebit > 0 &&
    difference < 0.001
  );

  function formatIDR(val: number): string {
    return new Intl.NumberFormat('id-ID', {
      style: 'currency',
      currency: 'IDR',
      minimumFractionDigits: 2
    }).format(val);
  }

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    formError = null;

    if (!entryDate) {
      formError = 'Tanggal transaksi wajib diisi';
      return;
    }
    if (isBackdate && !referenceNumber.trim()) {
      formError = 'Nomor referensi / bukti dokumen fisik wajib diisi untuk transaksi tanggal lampau (backdate)';
      return;
    }
    if (!description.trim()) {
      formError = 'Uraian / Keterangan transaksi wajib diisi';
      return;
    }
    if (lines.length < 2) {
      formError = 'Minimal harus ada 2 baris transaksi';
      return;
    }

    const payloadLines: JournalLineInput[] = [];
    let hasDebit = false;
    let hasCredit = false;

    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      if (!line.account_id) {
        formError = `Baris ke-${i + 1}: Rekening akun wajib dipilih`;
        return;
      }
      const numAmount = typeof line.amount === 'number' ? line.amount : parseFloat(String(line.amount)) || 0;
      if (numAmount <= 0) {
        formError = `Baris ke-${i + 1}: Nilai nominal harus lebih besar dari 0`;
        return;
      }

      if (line.entry_position === 'DEBIT') hasDebit = true;
      if (line.entry_position === 'CREDIT') hasCredit = true;

      payloadLines.push({
        account_id: line.account_id,
        entry_position: line.entry_position,
        amount: numAmount,
        memo: line.memo?.trim() || null,
        department_id: line.department_id || null
      });
    }

    if (!hasDebit || !hasCredit) {
      formError = 'Jurnal harus memiliki setidaknya satu baris DEBIT dan satu baris KREDIT';
      return;
    }

    if (difference >= 0.001) {
      formError = `Jurnal belum berimbang! Total Debit (${formatIDR(totalDebit)}) tidak sama dengan Total Kredit (${formatIDR(totalCredit)}). Selisih: ${formatIDR(difference)}`;
      return;
    }

    try {
      if (mode === 'create') {
        const payload: CreateJournalDTO = {
          entry_date: entryDate,
          entry_type: entryType,
          description: description.trim(),
          reference_number: referenceNumber.trim() || null,
          lines: payloadLines
        };
        await onSubmit(payload);
      } else {
        const payload: UpdateJournalDTO = {
          entry_date: entryDate,
          description: description.trim(),
          reference_number: referenceNumber.trim() || null,
          lines: payloadLines
        };
        await onSubmit(payload);
      }
    } catch (err: any) {
      formError = err?.message || 'Gagal menyimpan draf jurnal';
    }
  }
</script>

<M3Modal
  {isOpen}
  title={mode === 'create' ? 'Buat Draf Voucher Jurnal' : `Ubah Draf Jurnal ${journal?.entry_number || ''}`}
  subtitle="Pencatatan transaksi berimbang (double-entry accounting)"
  size="4xl"
  icon={FileText}
  {onClose}
>
  <form id="journal-form" onsubmit={handleSubmit} class="space-y-5">
    {#if formError}
      <div class="p-3.5 rounded-2xl bg-rose-500/10 border border-rose-500/30 text-rose-800 dark:text-rose-200 text-xs flex items-center gap-2.5">
        <AlertCircle class="w-4 h-4 text-rose-600 dark:text-rose-400 shrink-0" />
        <span class="font-medium">{formError}</span>
      </div>
    {/if}

    <!-- Header Form Fields -->
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-3.5 p-4 rounded-2xl bg-surface-container-low border border-outline-variant/60">
      <!-- Tanggal Transaksi -->
      <div>
        <label for="entry-date" class="block text-xs font-semibold text-on-surface mb-1">
          Tanggal Transaksi <span class="text-rose-500">*</span>
        </label>
        <input
          id="entry-date"
          type="date"
          bind:value={entryDate}
          required
          class="w-full text-xs px-3 py-2 rounded-xl bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface"
        />
      </div>

      <!-- Tipe Jurnal -->
      <div>
        <label for="entry-type" class="block text-xs font-semibold text-on-surface mb-1">
          Tipe Jurnal <span class="text-rose-500">*</span>
        </label>
        <select
          id="entry-type"
          bind:value={entryType}
          disabled={mode === 'edit'}
          class="w-full text-xs px-3 py-2 rounded-xl bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface disabled:opacity-60"
        >
          <option value="GENERAL">Umum (GENERAL)</option>
          <option value="ADJUSTMENT">Penyesuaian (ADJUSTMENT)</option>
          <option value="CLOSING">Penutup (CLOSING)</option>
        </select>
      </div>

      <!-- Nomor Referensi Dokumen -->
      <div>
        <label for="ref-number" class="block text-xs font-semibold text-on-surface mb-1">
          No. Referensi / Bukti Asli
          {#if isBackdate}
            <span class="text-rose-500 font-bold">* (Wajib untuk backdate)</span>
          {/if}
        </label>
        <input
          id="ref-number"
          type="text"
          bind:value={referenceNumber}
          placeholder={isBackdate ? "Wajib diisi untuk transaksi lampau..." : "Contoh: KWT-2026/10/012"}
          class="w-full text-xs px-3 py-2 rounded-xl bg-surface border {isBackdate && !referenceNumber.trim() ? 'border-rose-400 focus:border-rose-500' : 'border-outline-variant focus:border-primary'} focus:ring-1 outline-none text-on-surface placeholder:text-on-surface-variant/40"
        />
        {#if isBackdate && !referenceNumber.trim()}
          <span class="text-[10px] text-rose-500 font-medium block mt-1">Audit Trail: Transaksi lampau memerlukan nomor bukti fisik</span>
        {/if}
      </div>

      <!-- Uraian Transaksi -->
      <div class="sm:col-span-3">
        <label for="description" class="block text-xs font-semibold text-on-surface mb-1">
          Uraian / Keterangan Transaksi <span class="text-rose-500">*</span>
        </label>
        <input
          id="description"
          type="text"
          bind:value={description}
          required
          placeholder="Contoh: Pembayaran tagihan listrik PLN Gedung Utama RS bulan Oktober 2026"
          class="w-full text-xs px-3 py-2 rounded-xl bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface placeholder:text-on-surface-variant/40"
        />
      </div>
    </div>

    <!-- Lines Table Section -->
    <div class="space-y-3">
      <div class="flex items-center justify-between">
        <h4 class="text-xs font-bold uppercase tracking-wider text-on-surface-variant flex items-center gap-1.5">
          <Calculator class="w-3.5 h-3.5 text-primary" />
          Rincian Akun Double-Entry ({lines.length} Baris)
        </h4>

        <div class="flex items-center gap-1.5">
          <button
            type="button"
            onclick={() => addLine('DEBIT')}
            class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium bg-blue-500/10 text-blue-600 dark:text-blue-400 hover:bg-blue-500/20 border border-blue-500/30 transition-colors"
          >
            <Plus class="w-3.5 h-3.5" />
            + Debit
          </button>
          <button
            type="button"
            onclick={() => addLine('CREDIT')}
            class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 hover:bg-emerald-500/20 border border-emerald-500/30 transition-colors"
          >
            <Plus class="w-3.5 h-3.5" />
            + Kredit
          </button>
        </div>
      </div>

      <!-- Dynamic Lines Container -->
      <div class="space-y-2 max-h-[360px] overflow-y-auto p-1 pr-1.5 rounded-2xl border border-outline-variant/60 bg-surface-container-lowest">
        {#each lines as line, idx (line.id)}
          <div class="flex flex-col sm:flex-row items-stretch sm:items-center gap-2 p-2.5 rounded-xl border transition-all {line.entry_position === 'DEBIT' ? 'bg-surface border-blue-500/20' : 'bg-surface-container-low border-emerald-500/20'}">
            <!-- Row Index & Position Selector -->
            <div class="flex items-center gap-2 shrink-0">
              <span class="w-5 text-center text-xs font-mono text-on-surface-variant font-bold">{idx + 1}</span>
              <select
                bind:value={line.entry_position}
                class="text-xs font-bold px-2 py-1.5 rounded-lg border outline-none {line.entry_position === 'DEBIT' ? 'bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-300 border-blue-300' : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300 border-emerald-300'}"
              >
                <option value="DEBIT">DEBIT</option>
                <option value="CREDIT">KREDIT</option>
              </select>
            </div>

            <!-- Account Selector -->
            <div class="flex-1 min-w-[200px]">
              <select
                bind:value={line.account_id}
                required
                class="w-full text-xs px-2.5 py-1.5 rounded-lg bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface"
              >
                <option value="" disabled>-- Pilih Rekening Akun (Postable) --</option>
                {#each postableAccounts as acc (acc.id)}
                  <option value={acc.id}>
                    {acc.code} - {acc.name} ({acc.type})
                  </option>
                {/each}
              </select>
            </div>

            <!-- Nominal Amount -->
            <div class="w-full sm:w-36 shrink-0">
              <div class="relative">
                <span class="absolute left-2.5 top-1/2 -translate-y-1/2 text-[11px] font-mono text-on-surface-variant">Rp</span>
                <input
                  type="number"
                  step="any"
                  min="0"
                  bind:value={line.amount}
                  placeholder="0.00"
                  required
                  class="w-full text-xs pl-8 pr-2.5 py-1.5 font-mono text-right rounded-lg bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface"
                />
              </div>
            </div>

            <!-- Memo / Catatan Baris -->
            <div class="w-full sm:w-44 shrink-0">
              <input
                type="text"
                bind:value={line.memo}
                placeholder="Memo / uraian baris (opsional)"
                class="w-full text-xs px-2.5 py-1.5 rounded-lg bg-surface border border-outline-variant focus:border-primary focus:ring-1 focus:ring-primary outline-none text-on-surface placeholder:text-on-surface-variant/40"
              />
            </div>

            <!-- Delete Button -->
            <button
              type="button"
              onclick={() => removeLine(idx)}
              title="Hapus baris"
              class="self-center p-1.5 text-on-surface-variant/60 hover:text-rose-600 rounded-lg hover:bg-rose-500/10 transition-colors"
            >
              <Trash2 class="w-4 h-4" />
            </button>
          </div>
        {/each}
      </div>

      <!-- Balancing Status Box -->
      <div class="p-3.5 rounded-2xl border transition-all {isBalanced ? 'bg-emerald-500/10 border-emerald-500/40 text-emerald-800 dark:text-emerald-200' : 'bg-amber-500/10 border-amber-500/40 text-amber-800 dark:text-amber-200'}">
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-xs">
          <div class="flex items-center gap-2">
            {#if isBalanced}
              <CheckCircle2 class="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
              <span class="font-bold">Status: Jurnal Berimbang (Balanced)</span>
            {:else}
              <AlertCircle class="w-4 h-4 text-amber-600 dark:text-amber-400 shrink-0" />
              <div>
                <span class="font-bold">Status: Belum Berimbang!</span>
                {#if totalDebit > 0 || totalCredit > 0}
                  <span class="ml-1 text-[11px]">Selisih: <strong>{formatIDR(difference)}</strong></span>
                {/if}
              </div>
            {/if}
          </div>

          <div class="flex items-center gap-4 text-right font-mono font-bold">
            <div>
              <span class="text-[10px] text-on-surface-variant font-sans font-normal uppercase block">Total Debit</span>
              <span class="text-xs text-blue-600 dark:text-blue-400">{formatIDR(totalDebit)}</span>
            </div>
            <div class="text-on-surface-variant/40">|</div>
            <div>
              <span class="text-[10px] text-on-surface-variant font-sans font-normal uppercase block">Total Kredit</span>
              <span class="text-xs text-emerald-600 dark:text-emerald-400">{formatIDR(totalCredit)}</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </form>

  {#snippet footer()}
    <div class="flex items-center justify-end gap-2 w-full">
      <M3Button variant="text" size="sm" onclick={onClose} disabled={isSubmitting}>
        Batal
      </M3Button>
      <M3Button
        variant="filled"
        size="sm"
        disabled={isSubmitting || !isBalanced}
        onclick={() => {
          const form = document.getElementById('journal-form') as HTMLFormElement;
          form?.requestSubmit();
        }}
      >
        {#if isSubmitting}
          Menyimpan...
        {:else if mode === 'create'}
          Simpan Draf Jurnal
        {:else}
          Perbarui Draf Jurnal
        {/if}
      </M3Button>
    </div>
  {/snippet}
</M3Modal>
