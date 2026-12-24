<script lang="ts">
  import { untrack } from 'svelte';
  import { CalendarClock, AlertTriangle } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import POPaymentTermsEditor from './POPaymentTermsEditor.svelte';
  import {
    createPaymentTermUID,
    formatIDR,
    type POPaymentTermDraft,
  } from './poHelpers';

  interface Props {
    isOpen: boolean;
    terms: POPaymentTermDraft[];
    grandTotal: number;
    defaultTermDays?: number;
    onApply: (terms: POPaymentTermDraft[]) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    terms = [],
    grandTotal = 0,
    defaultTermDays = 30,
    onApply,
    onClose,
  }: Props = $props();

  let draftTerms = $state<POPaymentTermDraft[]>([]);
  let errorMsg = $state('');
  let wasOpen = false;

  function buildDefaultTerms(days: number): POPaymentTermDraft[] {
    return [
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
        due_days: String(Math.max(0, Number(days || 30))),
        due_date: '',
        notes: '',
      },
    ];
  }

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMsg = '';
        if (terms.length > 0) {
          draftTerms = terms.map((t) => ({ ...t }));
        } else {
          draftTerms = buildDefaultTerms(defaultTermDays);
        }
      });
    }
    wasOpen = open;
  });

  function handleApply() {
    errorMsg = '';
    if (draftTerms.length < 2) {
      errorMsg = 'Jadwal termin pembayaran minimal harus terdiri dari 2 tahap.';
      return;
    }
    const pctSum =
      Math.round(
        draftTerms.reduce((s, t) => s + (Number(t.percentage) || 0), 0) * 100,
      ) / 100;
    if (Math.abs(pctSum - 100) >= 0.001) {
      errorMsg = `Total persentase jadwal termin harus tepat 100% (saat ini ${pctSum.toFixed(2)}%).`;
      return;
    }
    for (let i = 0; i < draftTerms.length; i++) {
      const pt = draftTerms[i];
      if (!pt.term_name.trim()) {
        errorMsg = `Nama termin #${i + 1} wajib diisi.`;
        return;
      }
      if ((Number(pt.percentage) || 0) <= 0) {
        errorMsg = `Persentase termin #${i + 1} harus lebih besar dari 0%.`;
        return;
      }
      if (pt.due_trigger === 'FIXED_DATE' && !pt.due_date) {
        errorMsg = `Tanggal jatuh tempo wajib diisi untuk termin #${i + 1} bertipe Tanggal Tertentu.`;
        return;
      }
    }
    onApply(draftTerms.map((t) => ({ ...t })));
    onClose();
  }
</script>

<M3Modal
  {isOpen}
  title="Atur Jadwal Termin Pembayaran"
  subtitle={`Estimasi Total PO: ${formatIDR(grandTotal)}`}
  size="4xl"
  icon={CalendarClock}
  zIndexClass="z-[60]"
  closeOnBackdrop={true}
  {onClose}
>
  <div class="space-y-3">
    {#if errorMsg}
      <div
        class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2 text-xs"
      >
        <AlertTriangle class="w-4 h-4 shrink-0 mt-0.5" />
        <span><strong class="font-bold">Gagal:</strong> {errorMsg}</span>
      </div>
    {/if}

    <POPaymentTermsEditor bind:terms={draftTerms} {grandTotal} />
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose}>Batal</M3Button>
    <M3Button variant="filled" onclick={handleApply}>Terapkan Jadwal</M3Button>
  {/snippet}
</M3Modal>
