<script lang="ts">
  import {
    FileText,
    Calendar,
    Hash,
    User,
    CheckCircle2,
    RotateCcw,
    FileEdit,
    Trash2,
    Send,
    Printer,
    AlertTriangle,
    Info,
    Clock
  } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { JournalRecord } from '$lib/types/accounting/journal';
  import JournalStatusBadge from './JournalStatusBadge.svelte';
  import JournalTypeBadge from './JournalTypeBadge.svelte';

  interface Props {
    isOpen: boolean;
    journal: JournalRecord | null;
    canUpdate?: boolean;
    canPost?: boolean;
    canReverse?: boolean;
    canDelete?: boolean;
    onClose: () => void;
    onEdit?: (journal: JournalRecord) => void;
    onPost?: (journal: JournalRecord) => void;
    onReverse?: (journal: JournalRecord) => void;
    onDelete?: (journal: JournalRecord) => void;
  }

  let {
    isOpen = false,
    journal = null,
    canUpdate = false,
    canPost = false,
    canReverse = false,
    canDelete = false,
    onClose,
    onEdit,
    onPost,
    onReverse,
    onDelete
  }: Props = $props();

  function formatCurrency(val: number): string {
    return new Intl.NumberFormat('id-ID', {
      style: 'currency',
      currency: 'IDR',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2
    }).format(val);
  }

  function formatDateTime(dt?: string | null): string {
    if (!dt) return '-';
    try {
      const d = new Date(dt);
      return d.toLocaleDateString('id-ID', {
        day: '2-digit',
        month: 'short',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit'
      });
    } catch {
      return dt;
    }
  }

  function formatDate(dStr?: string): string {
    if (!dStr) return '-';
    try {
      const d = new Date(dStr);
      return d.toLocaleDateString('id-ID', {
        day: '2-digit',
        month: 'long',
        year: 'numeric'
      });
    } catch {
      return dStr;
    }
  }

  function handlePrint() {
    window.print();
  }
</script>

<M3Modal
  {isOpen}
  title={journal ? `Voucher Jurnal ${journal.entry_number}` : 'Detail Jurnal'}
  subtitle="Rincian baris debit/kredit dan status pengesahan Buku Besar"
  size="4xl"
  icon={FileText}
  {onClose}
>
  {#if journal}
    <div class="space-y-6">
      <!-- Status & Type Header Bar -->
      <div class="flex flex-wrap items-center justify-between gap-3 p-4 rounded-2xl bg-surface-container border border-outline-variant/60">
        <div class="flex items-center gap-3">
          <JournalStatusBadge status={journal.status} />
          <JournalTypeBadge type={journal.entry_type} />
          <span class="text-xs text-on-surface-variant font-mono">Periode: {journal.fiscal_period}</span>
        </div>
        <div class="text-xs text-on-surface-variant flex items-center gap-1.5">
          <Calendar class="w-3.5 h-3.5 text-primary" />
          <span>Tanggal Buku: <strong>{formatDate(journal.entry_date)}</strong></span>
        </div>
      </div>

      <!-- Warning if REVERSED -->
      {#if journal.status === 'REVERSED'}
        <div class="p-4 rounded-2xl bg-rose-500/10 border border-rose-500/30 text-rose-800 dark:text-rose-200 flex items-start gap-3">
          <RotateCcw class="w-5 h-5 text-rose-600 dark:text-rose-400 shrink-0 mt-0.5" />
          <div class="text-xs space-y-1">
            <div class="font-semibold text-sm">Jurnal Telah Dibatalkan (Reversed)</div>
            <div>
              Dibatalkan oleh <strong>{journal.reversed_by || 'Sistem'}</strong> pada {formatDateTime(journal.reversed_at)}.
            </div>
            {#if journal.reversal_reason}
              <div class="mt-1 bg-surface/60 p-2 rounded-lg border border-rose-300 dark:border-rose-900/60 italic text-on-surface">
                "{journal.reversal_reason}"
              </div>
            {/if}
            {#if journal.reversed_entry_id}
              <div class="text-[11px] font-mono text-on-surface-variant mt-1">
                Ref ID Pembalik: {journal.reversed_entry_id}
              </div>
            {/if}
          </div>
        </div>
      {/if}

      <!-- Voucher Meta Grid -->
      <div class="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 gap-3 p-4 rounded-2xl bg-surface-container-low border border-outline-variant/50 text-xs">
        <div>
          <span class="text-on-surface-variant block mb-0.5">Nomor Voucher:</span>
          <span class="font-mono font-bold text-sm text-primary">{journal.entry_number}</span>
        </div>
        <div>
          <span class="text-on-surface-variant block mb-0.5">Nomor Referensi / Bukti:</span>
          <span class="font-medium text-on-surface">{journal.reference_number || '-'}</span>
        </div>
        <div>
          <span class="text-on-surface-variant block mb-0.5">Jumlah Baris:</span>
          <span class="font-medium text-on-surface">{journal.lines?.length || journal.lines_count || 0} Akun</span>
        </div>
        <div class="sm:col-span-2 md:col-span-3 pt-1 border-t border-outline-variant/40">
          <span class="text-on-surface-variant block mb-0.5">Uraian / Keterangan Transaksi:</span>
          <span class="text-on-surface font-medium leading-relaxed">{journal.description}</span>
        </div>
      </div>

      <!-- Journal Lines Table -->
      <div>
        <div class="flex items-center justify-between mb-2">
          <h4 class="text-xs font-bold uppercase tracking-wider text-on-surface-variant">Rincian Baris Transaksi (Debit & Kredit)</h4>
          <span class="text-xs text-emerald-600 dark:text-emerald-400 font-semibold flex items-center gap-1">
            <CheckCircle2 class="w-3.5 h-3.5" />
            Double-Entry Berimbang
          </span>
        </div>

        <div class="overflow-x-auto rounded-2xl border border-outline-variant/70 shadow-xs">
          <table class="w-full text-left text-xs border-collapse">
            <thead class="bg-surface-container font-semibold text-on-surface-variant border-b border-outline-variant/70">
              <tr>
                <th class="py-2.5 px-3 w-10 text-center">#</th>
                <th class="py-2.5 px-3 w-28">Kode Akun</th>
                <th class="py-2.5 px-3">Nama Rekening & Memo</th>
                <th class="py-2.5 px-3 text-right w-36">Debit (Rp)</th>
                <th class="py-2.5 px-3 text-right w-36">Kredit (Rp)</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-outline-variant/40 bg-surface">
              {#if journal.lines && journal.lines.length > 0}
                {#each journal.lines as line (line.id || line.line_number)}
                  <tr class="hover:bg-surface-container-low transition-colors {line.entry_position === 'CREDIT' ? 'bg-surface-container-lowest/50' : ''}">
                    <td class="py-2.5 px-3 text-center text-on-surface-variant font-mono">{line.line_number}</td>
                    <td class="py-2.5 px-3 font-mono font-bold text-on-surface">{line.account_code}</td>
                    <td class="py-2.5 px-3">
                      <div class="{line.entry_position === 'CREDIT' ? 'pl-6 font-medium' : 'font-semibold'} text-on-surface">
                        {line.account_name}
                      </div>
                      {#if line.memo}
                        <div class="text-[11px] text-on-surface-variant italic mt-0.5 {line.entry_position === 'CREDIT' ? 'pl-6' : ''}">
                          {line.memo}
                        </div>
                      {/if}
                    </td>
                    <td class="py-2.5 px-3 text-right font-mono font-medium text-on-surface">
                      {#if line.entry_position === 'DEBIT'}
                        {formatCurrency(line.amount)}
                      {:else}
                        <span class="text-on-surface-variant/40">-</span>
                      {/if}
                    </td>
                    <td class="py-2.5 px-3 text-right font-mono font-medium text-on-surface">
                      {#if line.entry_position === 'CREDIT'}
                        {formatCurrency(line.amount)}
                      {:else}
                        <span class="text-on-surface-variant/40">-</span>
                      {/if}
                    </td>
                  </tr>
                {/each}
              {:else}
                <tr>
                  <td colspan="5" class="py-6 text-center text-on-surface-variant italic">
                    Tidak ada rincian baris jurnal.
                  </td>
                </tr>
              {/if}
            </tbody>
            <tfoot class="bg-surface-container-high font-bold border-t-2 border-outline-variant">
              <tr>
                <td colspan="3" class="py-3 px-4 text-right uppercase tracking-wider text-xs text-on-surface">Total:</td>
                <td class="py-3 px-3 text-right font-mono text-xs text-on-surface">{formatCurrency(journal.total_debit)}</td>
                <td class="py-3 px-3 text-right font-mono text-xs text-on-surface">{formatCurrency(journal.total_credit)}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>

      <!-- Audit Trail Footer -->
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 p-3.5 rounded-xl bg-surface-container-lowest border border-outline-variant/40 text-[11px] text-on-surface-variant">
        <div>
          <span class="font-medium text-on-surface">Dibuat:</span> {journal.created_by || 'Sistem'} ({formatDateTime(journal.created_at)})
        </div>
        <div>
          <span class="font-medium text-on-surface">Terakhir Diubah:</span> {journal.updated_by || '-'} ({formatDateTime(journal.updated_at)})
        </div>
        <div>
          <span class="font-medium text-on-surface">Disahkan (Posted):</span>
          {#if journal.posted_at}
            {journal.posted_by || 'Sistem'} ({formatDateTime(journal.posted_at)})
          {:else}
            <span class="italic text-amber-600 dark:text-amber-400">Belum diposting</span>
          {/if}
        </div>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    <div class="flex items-center justify-between w-full">
      <div class="flex items-center gap-2">
        <M3Button variant="text" size="sm" onclick={handlePrint}>
          <Printer class="w-4 h-4 mr-1.5" />
          Cetak Voucher
        </M3Button>
      </div>

      <div class="flex items-center gap-2">
        {#if journal?.status === 'DRAFT'}
          {#if canDelete}
            <M3Button
              variant="text"
              class="text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
              size="sm"
              onclick={() => {
                if (journal) onDelete?.(journal);
              }}
            >
              <Trash2 class="w-4 h-4 mr-1.5" />
              Hapus Draf
            </M3Button>
          {/if}

          {#if canUpdate}
            <M3Button
              variant="outlined"
              size="sm"
              onclick={() => {
                if (journal) onEdit?.(journal);
              }}
            >
              <FileEdit class="w-4 h-4 mr-1.5" />
              Edit Draf
            </M3Button>
          {/if}

          {#if canPost}
            <M3Button
              variant="filled"
              size="sm"
              class="bg-emerald-600 hover:bg-emerald-700 text-white"
              onclick={() => {
                if (journal) onPost?.(journal);
              }}
            >
              <Send class="w-4 h-4 mr-1.5" />
              Sahkan (Posting ke GL)
            </M3Button>
          {/if}
        {:else if journal?.status === 'POSTED'}
          {#if canReverse}
            <M3Button
              variant="outlined"
              size="sm"
              class="border-rose-400 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
              onclick={() => {
                if (journal) onReverse?.(journal);
              }}
            >
              <RotateCcw class="w-4 h-4 mr-1.5" />
              Batalkan Jurnal (Reverse)
            </M3Button>
          {/if}
        {/if}

        <M3Button variant="tonal" size="sm" onclick={onClose}>
          Tutup
        </M3Button>
      </div>
    </div>
  {/snippet}
</M3Modal>
