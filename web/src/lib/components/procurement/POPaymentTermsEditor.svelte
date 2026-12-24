<script lang="ts">
  import { Plus, Trash2, CalendarClock } from '@lucide/svelte';
  import M3Select from '$lib/components/m3/M3Select.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import {
    PAYMENT_TERM_TRIGGER_OPTIONS,
    computePaymentTermAmounts,
    createPaymentTermUID,
    formatIDR,
    type POPaymentTermDraft,
  } from './poHelpers';

  interface Props {
    terms: POPaymentTermDraft[];
    grandTotal: number;
  }

  let { terms = $bindable([]), grandTotal = 0 }: Props = $props();

  const totalPct = $derived(
    Math.round(terms.reduce((sum, t) => sum + (Number(t.percentage) || 0), 0) * 100) / 100,
  );
  const isPctValid = $derived(Math.abs(totalPct - 100) < 0.001 && terms.length >= 2);
  const previewAmounts = $derived(computePaymentTermAmounts(terms, grandTotal));

  function applyPreset2x() {
    terms = [
      {
        uid: createPaymentTermUID(),
        term_name: 'Termin 1 (DP)',
        percentage: '50',
        due_trigger: 'ON_PO_ISSUE',
        due_days: '0',
        due_date: '',
        notes: '',
      },
      {
        uid: createPaymentTermUID(),
        term_name: 'Termin 2 (Pelunasan)',
        percentage: '50',
        due_trigger: 'AFTER_INVOICE',
        due_days: '30',
        due_date: '',
        notes: '',
      },
    ];
  }

  function applyPreset3x() {
    terms = [
      {
        uid: createPaymentTermUID(),
        term_name: 'Termin 1 (DP)',
        percentage: '30',
        due_trigger: 'ON_PO_ISSUE',
        due_days: '0',
        due_date: '',
        notes: '',
      },
      {
        uid: createPaymentTermUID(),
        term_name: 'Termin 2 (BAST/GRN)',
        percentage: '40',
        due_trigger: 'ON_DELIVERY',
        due_days: '0',
        due_date: '',
        notes: '',
      },
      {
        uid: createPaymentTermUID(),
        term_name: 'Termin 3 (Pelunasan)',
        percentage: '30',
        due_trigger: 'AFTER_INVOICE',
        due_days: '30',
        due_date: '',
        notes: '',
      },
    ];
  }

  function splitEvenly() {
    if (terms.length === 0) return;
    const base = Math.floor((10000 / terms.length)) / 100;
    let allocated = 0;
    terms = terms.map((t, idx) => {
      if (idx === terms.length - 1) {
        const last = Math.round((100 - allocated) * 100) / 100;
        return { ...t, percentage: String(last) };
      }
      allocated += base;
      return { ...t, percentage: String(base) };
    });
  }

  function addTerm() {
    if (terms.length >= 24) return;
    const remaining = Math.max(0, Math.round((100 - totalPct) * 100) / 100);
    terms = [
      ...terms,
      {
        uid: createPaymentTermUID(),
        term_name: `Termin ${terms.length + 1}`,
        percentage: remaining > 0 ? String(remaining) : '0',
        due_trigger: 'AFTER_INVOICE',
        due_days: '30',
        due_date: '',
        notes: '',
      },
    ];
  }

  function removeTerm(uid: string) {
    if (terms.length <= 2) return;
    terms = terms.filter((t) => t.uid !== uid);
  }
</script>

<div class="p-3.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] space-y-3">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-2">
      <CalendarClock class="w-4 h-4 text-[#0b57d0] dark:text-[#a8c7fa]" />
      <span class="font-semibold text-xs text-[#1f1f1f] dark:text-[#e3e3e3]">
        Jadwal Termin Pembayaran ({terms.length} Tahap)
      </span>
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <button
        type="button"
        onclick={applyPreset2x}
        class="h-7 px-2.5 rounded-lg border border-[#e1e5ea] dark:border-[#353738] bg-[#f8fafd] dark:bg-[#28292a] hover:bg-[#e8f0fe] dark:hover:bg-[#0842a0]/40 text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] cursor-pointer transition-colors"
      >
        2x (50/50)
      </button>
      <button
        type="button"
        onclick={applyPreset3x}
        class="h-7 px-2.5 rounded-lg border border-[#e1e5ea] dark:border-[#353738] bg-[#f8fafd] dark:bg-[#28292a] hover:bg-[#e8f0fe] dark:hover:bg-[#0842a0]/40 text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] cursor-pointer transition-colors"
      >
        3x (30/40/30)
      </button>
      <button
        type="button"
        onclick={splitEvenly}
        class="h-7 px-2.5 rounded-lg border border-[#e1e5ea] dark:border-[#353738] bg-[#f8fafd] dark:bg-[#28292a] hover:bg-[#e8f0fe] dark:hover:bg-[#0842a0]/40 text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5] cursor-pointer transition-colors"
      >
        Bagi Rata
      </button>
      <M3Button
        variant="tonal"
        size="sm"
        type="button"
        disabled={terms.length >= 24}
        onclick={addTerm}
      >
        <Plus class="w-3.5 h-3.5" />
        <span>Tambah Termin</span>
      </M3Button>
    </div>
  </div>

  <div class="space-y-2.5">
    {#each terms as pt, idx (pt.uid)}
      <div class="p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea]/80 dark:border-[#353738] space-y-2">
        <div class="grid grid-cols-1 sm:grid-cols-12 gap-2 items-center">
          <div class="sm:col-span-4 flex items-center gap-2">
            <span class="w-6 h-6 rounded-full bg-[#e8f0fe] dark:bg-[#0842a0]/50 text-[#0b57d0] dark:text-[#a8c7fa] font-mono font-bold text-[11px] flex items-center justify-center shrink-0">
              {idx + 1}
            </span>
            <input
              type="text"
              maxlength="100"
              bind:value={pt.term_name}
              placeholder="Nama termin (misal: DP / Pelunasan)"
              aria-label="Nama termin #{idx + 1}"
              class="w-full h-9 px-2.5 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:outline-hidden"
            />
          </div>

          <div class="sm:col-span-2 relative">
            <input
              type="number"
              step="0.01"
              min="0.01"
              max="100"
              bind:value={pt.percentage}
              aria-label="Persentase termin #{idx + 1}"
              class="w-full h-9 pl-2.5 pr-6 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs font-mono font-bold text-right text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:outline-hidden"
            />
            <span class="absolute right-2 top-1/2 -translate-y-1/2 text-[11px] font-semibold text-[#747775]">%</span>
          </div>

          <div class="sm:col-span-3">
            <M3Select
              id={`po-pt-trig-${pt.uid}`}
              options={PAYMENT_TERM_TRIGGER_OPTIONS}
              bind:value={pt.due_trigger}
            />
          </div>

          <div class="sm:col-span-2">
            {#if pt.due_trigger === 'FIXED_DATE'}
              <input
                type="date"
                bind:value={pt.due_date}
                aria-label="Tanggal jatuh tempo termin #{idx + 1}"
                class="w-full h-9 px-2 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs font-mono text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:outline-hidden"
              />
            {:else}
              <div class="relative">
                <input
                  type="number"
                  min="0"
                  step="1"
                  bind:value={pt.due_days}
                  aria-label="Hari jatuh tempo termin #{idx + 1}"
                  class="w-full h-9 pl-2.5 pr-9 rounded-lg bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs font-mono text-right text-[#1f1f1f] dark:text-[#e3e3e3] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:outline-hidden"
                />
                <span class="absolute right-2 top-1/2 -translate-y-1/2 text-[10px] text-[#747775]">hr</span>
              </div>
            {/if}
          </div>

          <div class="sm:col-span-1 flex justify-end">
            <button
              type="button"
              disabled={terms.length <= 2}
              onclick={() => removeTerm(pt.uid)}
              title={terms.length <= 2 ? 'Minimal 2 termin diperlukan' : 'Hapus termin'}
              class="p-1.5 rounded-lg text-rose-600 hover:bg-rose-50 dark:hover:bg-rose-950/50 disabled:opacity-30 disabled:cursor-not-allowed cursor-pointer transition-colors"
            >
              <Trash2 class="w-4 h-4" />
            </button>
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2 pl-8">
          <input
            type="text"
            maxlength="500"
            bind:value={pt.notes}
            placeholder="Catatan syarat tahap ini (opsional, misal: transfer setelah invoice & faktur pajak diterima)"
            aria-label="Catatan termin #{idx + 1}"
            class="flex-1 min-w-[200px] h-7 px-2.5 rounded-lg bg-white/80 dark:bg-[#1e1f20]/80 border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] text-[11px] text-[#444746] dark:text-[#c4c7c5] focus:outline-hidden"
          />
          <span class="text-[11px] font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] shrink-0">
            ≈ {formatIDR(previewAmounts[idx] ?? 0)}
          </span>
        </div>
      </div>
    {/each}
  </div>

  <div class="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[#e1e5ea] dark:border-[#353738] text-xs">
    <span class="text-[#747775] dark:text-[#9aa0a6]">
      Nominal otomatis dihitung dari Grand Total PO ({formatIDR(grandTotal)}) &amp; selisih pembulatan dibebankan ke termin terakhir.
    </span>
    <span
      class="px-2.5 py-1 rounded-full font-mono font-bold text-[11px] {isPctValid
        ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300'
        : 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300'}"
    >
      Total: {totalPct.toFixed(2)}% {isPctValid ? '✓' : '(Harus 100.00%)'}
    </span>
  </div>
</div>
