<script lang="ts">
  import { tick, untrack } from 'svelte';
  import {
    ClipboardList,
    Search,
    RefreshCw,
    Check,
    ChevronLeft,
    ChevronRight,
    Loader2,
  } from '@lucide/svelte';
  import { listRequisitions } from '$lib/api/procurement';
  import { getDepartments } from '$lib/api/organization';
  import { listStorages } from '$lib/api/inventory';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import type { PRRecord, PRPriority } from '$lib/types/procurement';
  import type { StorageRecord } from '$lib/types/inventory';
  import type { DepartementRecord } from '$lib/types/master/departement';

  interface Props {
    isOpen: boolean;
    selectedIds?: string[];
    onSelect: (pr: PRRecord) => void;
    onClose: () => void;
  }

  let {
    isOpen = false,
    selectedIds = [],
    onSelect,
    onClose,
  }: Props = $props();

  const LIMIT = 10;

  let search = $state('');
  let priority = $state<PRPriority | ''>('');
  let page = $state(1);
  let rows = $state<PRRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(0);
  let isLoading = $state(false);
  let errorMsg = $state('');

  let departments = $state<DepartementRecord[]>([]);
  let storages = $state<StorageRecord[]>([]);
  let lookupsLoaded = false;
  let wasOpen = false;
  let searchInputEl = $state<HTMLInputElement | null>(null);
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let fetchSeq = 0;

  const deptMap = $derived(new Map(departments.map((d) => [d.id, d.name])));
  const storageMap = $derived(new Map(storages.map((s) => [s.id, s.name])));
  const selectedIdSet = $derived(new Set(selectedIds));

  const priorityBadge: Record<PRPriority, string> = {
    NORMAL: 'bg-slate-100 text-slate-700 dark:bg-[#353738] dark:text-[#c4c7c5]',
    URGENT: 'bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    CITO: 'bg-rose-100 text-rose-800 dark:bg-rose-950/60 dark:text-rose-300',
  };

  async function ensureLookups() {
    if (lookupsLoaded) return;
    try {
      const [deptRes, stList] = await Promise.all([
        getDepartments({ limit: 200 }),
        listStorages({ exclude_virtual: true }),
      ]);
      departments = deptRes.data || [];
      storages = stList || [];
      lookupsLoaded = true;
    } catch {
      // Abaikan kegagalan lookup tambahan; tabel tetap bisa menampilkan ID fallback.
    }
  }

  async function fetchData(targetPage = page, q = search, prio = priority) {
    const seq = ++fetchSeq;
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listRequisitions({
        status: 'APPROVED',
        search: q.trim() || undefined,
        priority: prio || undefined,
        page: targetPage,
        limit: LIMIT,
      });
      if (seq !== fetchSeq) return;
      rows = res.data || [];
      totalItems = res.meta?.total_items ?? rows.length;
      totalPages = res.meta?.total_pages ?? (rows.length > 0 ? 1 : 0);
      page = res.meta?.current_page ?? targetPage;
    } catch (e) {
      if (seq !== fetchSeq) return;
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar PR disetujui';
      rows = [];
    } finally {
      if (seq === fetchSeq) {
        isLoading = false;
      }
    }
  }

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        search = '';
        priority = '';
        page = 1;
        void ensureLookups();
        void fetchData(1, '', '');
        tick().then(() => searchInputEl?.focus());
      });
    } else if (!open && wasOpen) {
      if (searchTimer) {
        clearTimeout(searchTimer);
        searchTimer = null;
      }
      fetchSeq++;
    }
    wasOpen = open;
    return () => {
      if (searchTimer) {
        clearTimeout(searchTimer);
        searchTimer = null;
      }
    };
  });

  function handleSearchInput(val: string) {
    search = val;
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      page = 1;
      void fetchData(1, search, priority);
    }, 300);
  }

  function handlePriorityChange(nextPrio: PRPriority | '') {
    priority = nextPrio;
    page = 1;
    void fetchData(1, search, nextPrio);
  }

  function goToPage(nextPage: number) {
    if (nextPage < 1 || (totalPages > 0 && nextPage > totalPages)) return;
    page = nextPage;
    void fetchData(nextPage, search, priority);
  }
</script>

<M3Modal
  {isOpen}
  title="Cari Referensi Purchase Requisition (PR Disetujui)"
  subtitle="Pilih PR berstatus APPROVED untuk memuat baris item ke draf PO."
  size="3xl"
  icon={ClipboardList}
  zIndexClass="z-[60]"
  closeOnBackdrop={true}
  {onClose}
>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center gap-2">
      <div class="relative flex-1 min-w-[220px]">
        <Search class="w-4 h-4 text-[#747775] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
        <input
          bind:this={searchInputEl}
          type="text"
          value={search}
          oninput={(e) => handleSearchInput((e.currentTarget as HTMLInputElement).value)}
          placeholder="Cari nomor PR (contoh: PR-2026...)..."
          class="w-full h-9 pl-9 pr-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs text-[#1f1f1f] dark:text-[#e3e3e3]"
        />
      </div>

      <button
        type="button"
        onclick={() => fetchData(page, search, priority)}
        class="h-9 px-3 rounded-xl border border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] inline-flex items-center gap-1.5 text-xs font-medium cursor-pointer"
      >
        <RefreshCw class="w-3.5 h-3.5 {isLoading ? 'animate-spin' : ''}" />
        <span>Segarkan</span>
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <span class="text-[11px] font-semibold text-[#747775] mr-1">Prioritas:</span>
      {#each [
        { val: '', label: 'Semua' },
        { val: 'NORMAL', label: 'NORMAL' },
        { val: 'URGENT', label: 'URGENT' },
        { val: 'CITO', label: 'CITO' },
      ] as opt (opt.label)}
        <button
          type="button"
          onclick={() => handlePriorityChange(opt.val as PRPriority | '')}
          class="px-2.5 py-1 rounded-full text-[11px] font-semibold border transition-colors cursor-pointer {priority === opt.val
            ? 'bg-[#0b57d0] text-white border-[#0b57d0]'
            : 'bg-white dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5] border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#353738]'}"
        >
          {opt.label}
        </button>
      {/each}
    </div>

    {#if errorMsg}
      <div class="p-2.5 rounded-xl bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 text-xs">
        {errorMsg}
      </div>
    {/if}

    <div class="overflow-auto max-h-80 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]">
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738] sticky top-0">
          <tr>
            <th class="px-3 py-2.5 font-semibold">Kode PR</th>
            <th class="px-3 py-2.5 font-semibold">Tgl Usulan</th>
            <th class="px-3 py-2.5 font-semibold">Prioritas</th>
            <th class="px-3 py-2.5 font-semibold">Departemen &amp; Target Gudang</th>
            <th class="px-3 py-2.5 font-semibold text-right">Aksi</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60 dark:divide-[#353738]">
          {#if isLoading}
            <tr>
              <td colspan="5" class="px-4 py-8 text-center text-[#747775]">
                <span class="inline-flex items-center gap-2">
                  <Loader2 class="w-4 h-4 animate-spin" />
                  <span>Memuat daftar PR disetujui...</span>
                </span>
              </td>
            </tr>
          {:else if rows.length === 0}
            <tr>
              <td colspan="5" class="px-4 py-8 text-center text-[#747775]">
                Tidak ada PR berstatus APPROVED yang cocok dengan pencarian.
              </td>
            </tr>
          {:else}
            {#each rows as pr (pr.id)}
              {@const alreadyLoaded = selectedIdSet.has(pr.id)}
              <tr class="hover:bg-[#f0f4f9]/70 dark:hover:bg-[#28292a]/70">
                <td class="px-3 py-2.5">
                  <div class="flex items-center gap-2">
                    <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{pr.pr_number}</span>
                    {#if alreadyLoaded}
                      <span class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                        <Check class="w-3 h-3" />
                        <span>Sudah dimuat</span>
                      </span>
                    {/if}
                  </div>
                  {#if pr.notes}
                    <div class="text-[11px] text-[#747775] truncate max-w-[200px]">{pr.notes}</div>
                  {/if}
                </td>
                <td class="px-3 py-2.5 font-mono whitespace-nowrap">{pr.request_date}</td>
                <td class="px-3 py-2.5">
                  <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {priorityBadge[pr.priority]}">
                    {pr.priority}
                  </span>
                </td>
                <td class="px-3 py-2.5">
                  <div class="font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
                    {deptMap.get(pr.department_id) || pr.department_id}
                  </div>
                  <div class="text-[11px] text-[#747775]">
                    Gudang: {pr.target_storage_id ? (storageMap.get(pr.target_storage_id) || pr.target_storage_id) : 'Belum ditentukan'}
                  </div>
                </td>
                <td class="px-3 py-2.5 text-right">
                  <M3Button
                    size="sm"
                    variant={alreadyLoaded ? 'tonal' : 'filled'}
                    onclick={() => onSelect(pr)}
                  >
                    <span>{alreadyLoaded ? 'Muat Ulang' : 'Pilih'}</span>
                  </M3Button>
                </td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
  </div>

  {#snippet footer()}
    <div class="w-full flex flex-wrap items-center justify-between gap-2">
      <div class="text-[11px] text-[#747775]">
        Halaman {totalPages > 0 ? page : 0} dari {totalPages} • Total {totalItems} PR disetujui
      </div>
      <div class="flex items-center gap-2">
        <M3Button variant="outlined" size="sm" disabled={page <= 1 || isLoading} onclick={() => goToPage(page - 1)}>
          <ChevronLeft class="w-3.5 h-3.5" />
          <span>Sebelumnya</span>
        </M3Button>
        <M3Button variant="outlined" size="sm" disabled={page >= totalPages || isLoading} onclick={() => goToPage(page + 1)}>
          <span>Berikutnya</span>
          <ChevronRight class="w-3.5 h-3.5" />
        </M3Button>
        <M3Button variant="text" size="sm" onclick={onClose}>Tutup</M3Button>
      </div>
    </div>
  {/snippet}
</M3Modal>
