<script lang="ts">
  import { onMount } from 'svelte';
  import {
    CheckSquare,
    RefreshCw,
    AlertTriangle,
    CheckCircle,
    ThumbsUp,
    Ban,
    ListChecks,
  } from '@lucide/svelte';
  import {
    listRequisitions,
    getRequisitionById,
    approveRequisition,
    rejectRequisition,
  } from '$lib/api/procurement';
  import { listStorages } from '$lib/api/inventory';
  import { getItems } from '$lib/api/catalog';
  import { getDepartments } from '$lib/api/organization';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import { PO_CATEGORY_LABEL } from '$lib/components/procurement/poHelpers';
  import { formatIDR } from '$lib/components/procurement/utils';
  import type {
    PRRecord,
    PRItemRecord,
    PRItemDecisionDTO,
  } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { ItemSummaryRecord } from '$lib/types/master/item';
  import type { DepartementRecord } from '$lib/types/master/departement';

  type ReviewLine = PRItemRecord & {
    approved: boolean;
    decision_reason: string;
  };

  let prs = $state<PRRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let catalogItems = $state<ItemSummaryRecord[]>([]);
  let departments = $state<DepartementRecord[]>([]);

  let isLoading = $state(false);
  let isProcessing = $state(false);
  let errorMsg = $state('');
  let modalErrorMsg = $state('');
  let successMsg = $state('');

  let reviewOpen = $state(false);
  let activePR = $state<PRRecord | null>(null);
  let reviewLines = $state<ReviewLine[]>([]);

  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const itemMap = $derived(new Map(catalogItems.map((i) => [i.id, i])));
  const deptMap = $derived(new Map(departments.map((d) => [d.id, d.name])));

  const approvedCount = $derived(reviewLines.filter((l) => l.approved).length);
  const rejectedCount = $derived(reviewLines.filter((l) => !l.approved).length);

  function calcPRTotal(pr: PRRecord): number {
    return (pr.items || []).reduce((acc, it) => {
      const gross = Number(it.requested_qty || 0) * Number(it.estimated_unit_price || 0);
      const d1 = gross * (Number(it.discount_1_percent || 0) / 100);
      const d2 = (gross - d1) * (Number(it.discount_2_percent || 0) / 100);
      return acc + Math.max(0, gross - d1 - d2);
    }, 0);
  }

  function countByStatus(pr: PRRecord, status: string): number {
    return (pr.items || []).filter((it) => it.item_status === status).length;
  }

  async function loadLookups() {
    try {
      const [stList, itRes, depRes] = await Promise.all([
        listStorages({ exclude_virtual: true }),
        getItems({ limit: 500 }),
        getDepartments({ limit: 200 }),
      ]);
      storages = stList;
      catalogItems = itRes.data || [];
      departments = depRes.data || [];
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat referensi approval PR';
    }
  }

  async function fetchQueue() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listRequisitions({ status: 'SUBMITTED', limit: 100 });
      prs = res.data;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat antrean approval PR';
    } finally {
      isLoading = false;
    }
  }

  async function openReview(pr: PRRecord) {
    modalErrorMsg = '';
    try {
      const full = await getRequisitionById(pr.id);
      activePR = full;
      reviewLines = (full.items || []).map((it) => ({
        ...it,
        approved: true,
        decision_reason: '',
      }));
      reviewOpen = true;
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat detail PR';
    }
  }

  function setAllDecision(approved: boolean) {
    reviewLines = reviewLines.map((l) => ({
      ...l,
      approved,
      decision_reason: approved ? '' : (l.decision_reason || 'Tidak disetujui saat approval PR'),
    }));
  }

  async function submitLineDecisions() {
    if (!activePR) return;
    if (reviewLines.some((l) => !l.approved && !l.decision_reason.trim())) {
      modalErrorMsg = 'Isi alasan penolakan untuk setiap item yang ditolak.';
      return;
    }
    isProcessing = true;
    modalErrorMsg = '';
    try {
      const decisions: PRItemDecisionDTO[] = reviewLines.map((l) => ({
        pr_item_id: l.id,
        approved: l.approved,
        rejection_reason: !l.approved ? l.decision_reason.trim() : undefined,
      }));
      const updated = await approveRequisition(activePR.id, { items: decisions });
      reviewOpen = false;
      successMsg = `Keputusan PR ${updated.pr_number} tersimpan (${approvedCount} disetujui, ${rejectedCount} ditolak).`;
      await fetchQueue();
    } catch (err) {
      modalErrorMsg = err instanceof Error ? err.message : 'Gagal memproses approval per-item PR';
    } finally {
      isProcessing = false;
    }
  }

  async function handleQuickRejectPR(pr: PRRecord) {
    const ok = await confirmDialog({
      title: 'Tolak Seluruh Permintaan Pembelian',
      message: `Tolak seluruh PR ${pr.pr_number} (${pr.items?.length || 0} item)?`,
      confirmText: 'Tolak PR',
      variant: 'danger',
    });
    if (!ok) return;
    isProcessing = true;
    errorMsg = '';
    try {
      await rejectRequisition(pr.id, 'Ditolak dari antrean approval PR');
      successMsg = `PR ${pr.pr_number} telah ditolak.`;
      await fetchQueue();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menolak PR';
    } finally {
      isProcessing = false;
    }
  }

  onMount(async () => {
    await loadLookups();
    await fetchQueue();
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] flex items-center justify-center shrink-0">
        <CheckSquare class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-xl font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Approval Permintaan Pembelian</h1>
        <p class="text-xs text-[#747775] dark:text-[#9aa0a6]">Review dan putuskan persetujuan atau penolakan per-item pada PR berstatus SUBMITTED.</p>
      </div>
    </div>
    <M3Button variant="outlined" size="sm" onclick={fetchQueue} disabled={isLoading}>
      <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
      <span>Refresh Antrean</span>
    </M3Button>
  </div>

  {#if errorMsg}
    <div class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}
  {#if successMsg}
    <div class="p-3 rounded-xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  <div class="overflow-x-auto bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
    <table class="w-full text-xs text-left border-collapse">
      <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]">
        <tr>
          <th class="px-4 py-3 font-semibold">No. Permintaan</th>
          <th class="px-4 py-3 font-semibold">Lokasi / Unit</th>
          <th class="px-4 py-3 font-semibold">Jenis Pemesanan</th>
          <th class="px-4 py-3 font-semibold">Keterangan</th>
          <th class="px-4 py-3 font-semibold text-right">Nilai Permintaan</th>
          <th class="px-4 py-3 font-semibold text-center">Jumlah Item</th>
          <th class="px-4 py-3 font-semibold text-right">Aksi Approval</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="7" class="px-4 py-8 text-center text-[#747775]">Memuat PR yang menunggu approval...</td></tr>
        {:else if prs.length === 0}
          <tr><td colspan="7" class="px-4 py-10 text-center text-[#747775]">Tidak ada PR berstatus SUBMITTED yang menunggu persetujuan.</td></tr>
        {:else}
          {#each prs as pr (pr.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3">
                <div class="font-mono font-bold text-[#0b57d0]">{pr.pr_number}</div>
                <div class="flex items-center gap-1 mt-0.5">
                  <span class="text-[10px] font-mono text-[#747775]">{pr.request_date}</span>
                  {#if pr.is_cito || pr.priority === 'CITO'}
                    <span class="px-1.5 py-0.5 rounded-full text-[10px] font-bold bg-rose-100 text-rose-800">CITO</span>
                  {/if}
                </div>
              </td>
              <td class="px-4 py-3">
                <div class="font-semibold">{pr.target_storage_id ? (storageMap.get(pr.target_storage_id) || pr.target_storage_id) : '-'}</div>
                <div class="text-[11px] text-[#747775]">{deptMap.get(pr.department_id) || pr.department_id}</div>
              </td>
              <td class="px-4 py-3">{pr.order_category ? (PO_CATEGORY_LABEL[pr.order_category] || pr.order_category) : 'Reguler'}</td>
              <td class="px-4 py-3 max-w-xs truncate">{pr.notes || '-'}</td>
              <td class="px-4 py-3 text-right font-mono font-bold">{formatIDR(calcPRTotal(pr))}</td>
              <td class="px-4 py-3 text-center font-mono">
                {pr.items?.length || 0} item (OK: {countByStatus(pr, 'APPROVED')}, Tolak: {countByStatus(pr, 'REJECTED')})
              </td>
              <td class="px-4 py-3 text-right">
                {#if auth.hasPermission('procurement:requisition:approve')}
                  <div class="inline-flex items-center gap-1.5">
                    <button
                      type="button"
                      onclick={() => openReview(pr)}
                      class="px-2.5 py-1.5 rounded-lg bg-[#e8f0fe] text-[#0b57d0] font-semibold cursor-pointer inline-flex items-center gap-1 hover:bg-[#d2e3fc]"
                    >
                      <ListChecks class="w-3.5 h-3.5" /><span>Review Item</span>
                    </button>
                    <button
                      type="button"
                      disabled={isProcessing}
                      onclick={() => handleQuickRejectPR(pr)}
                      class="px-2.5 py-1.5 rounded-lg bg-rose-50 text-rose-700 font-semibold cursor-pointer inline-flex items-center gap-1 hover:bg-rose-100 disabled:opacity-50"
                    >
                      <Ban class="w-3.5 h-3.5" /><span>Tolak PR</span>
                    </button>
                  </div>
                {/if}
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
</div>

<!-- Review Per-Item Approval Modal -->
<M3Modal
  isOpen={reviewOpen}
  title={activePR ? `Review Item Approval — ${activePR.pr_number}` : 'Review Item Approval'}
  subtitle={activePR ? `Lokasi: ${activePR.target_storage_id ? (storageMap.get(activePR.target_storage_id) || activePR.target_storage_id) : '-'} • Tanggal: ${activePR.request_date}` : ''}
  size="4xl"
  icon={CheckSquare}
  onClose={() => (reviewOpen = false)}
>
  {#if modalErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{modalErrorMsg}</span>
    </div>
  {/if}

  {#if activePR}
    <div class="flex flex-col gap-3 text-xs">
      <div class="flex flex-wrap items-center justify-between gap-2 p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <div>
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">Keputusan:</span>
          <span class="ml-2 text-emerald-700 font-bold">{approvedCount} Disetujui</span>
          <span class="mx-1 text-[#747775]">•</span>
          <span class="text-rose-700 font-bold">{rejectedCount} Ditolak</span>
        </div>
        <div class="flex items-center gap-2">
          <M3Button variant="outlined" size="sm" onclick={() => setAllDecision(true)}>Setujui Semua</M3Button>
          <M3Button variant="outlined" size="sm" onclick={() => setAllDecision(false)}>Tolak Semua</M3Button>
        </div>
      </div>

      <div class="overflow-x-auto rounded-xl border border-[#e1e5ea] dark:border-[#353738]">
        <table class="w-full text-xs text-left border-collapse">
          <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
            <tr>
              <th class="px-3 py-2 font-semibold">Item</th>
              <th class="px-3 py-2 font-semibold text-right">Qty Diminta</th>
              <th class="px-3 py-2 font-semibold text-right">Est. Harga &amp; Disc</th>
              <th class="px-3 py-2 font-semibold text-center">Keputusan</th>
              <th class="px-3 py-2 font-semibold">Alasan (Wajib jika Tolak)</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
            {#each reviewLines as line, idx (line.id)}
              {@const cat = itemMap.get(line.item_id)}
              <tr>
                <td class="px-3 py-2">
                  <div class="font-semibold">{cat?.name || line.item_id}</div>
                  <div class="text-[10px] font-mono text-[#747775]">{cat?.code || ''} • {line.specifications || '-'}</div>
                </td>
                <td class="px-3 py-2 text-right font-mono">
                  {Number(line.requested_qty)} {line.unit_name} (x{Number(line.conversion_factor || 1)})
                </td>
                <td class="px-3 py-2 text-right font-mono">
                  <div>{formatIDR(line.estimated_unit_price)}</div>
                  <div class="text-[10px] text-[#747775]">D1 {Number(line.discount_1_percent || 0)}% / D2 {Number(line.discount_2_percent || 0)}%</div>
                </td>
                <td class="px-3 py-2 text-center">
                  <div class="inline-flex items-center gap-3">
                    <label for="apr-ok-{idx}" class="inline-flex items-center gap-1 cursor-pointer text-emerald-700 font-semibold">
                      <input id="apr-ok-{idx}" type="radio" name="dec-{idx}" checked={line.approved} onchange={() => { line.approved = true; line.decision_reason = ''; }} />
                      <span>Setujui</span>
                    </label>
                    <label for="apr-no-{idx}" class="inline-flex items-center gap-1 cursor-pointer text-rose-700 font-semibold">
                      <input id="apr-no-{idx}" type="radio" name="dec-{idx}" checked={!line.approved} onchange={() => { line.approved = false; }} />
                      <span>Tolak</span>
                    </label>
                  </div>
                </td>
                <td class="px-3 py-2">
                  <label for="apr-rsn-{idx}" class="sr-only">Alasan penolakan</label>
                  <input
                    id="apr-rsn-{idx}"
                    type="text"
                    disabled={line.approved}
                    bind:value={line.decision_reason}
                    placeholder={line.approved ? '-' : 'Wajib isi alasan penolakan...'}
                    class="w-full h-8 px-2.5 rounded-lg bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] disabled:bg-slate-100 dark:disabled:bg-[#1e1f20]"
                  />
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (reviewOpen = false)}>Tutup</M3Button>
    <M3Button onclick={submitLineDecisions} disabled={isProcessing || reviewLines.length === 0}>
      <ThumbsUp class="w-4 h-4" />
      <span>{isProcessing ? 'Memproses...' : 'Simpan Keputusan Approval'}</span>
    </M3Button>
  {/snippet}
</M3Modal>
