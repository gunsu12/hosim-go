<script lang="ts">
  import { onMount } from "svelte";
  import {
    Warehouse,
    Search,
    Plus,
    RefreshCw,
    Edit2,
    Trash2,
    ShieldAlert,
    AlertCircle,
    Check,
    X,
    Loader2,
    MapPin,
    GitBranch,
    Lock,
  } from "@lucide/svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3Select, {
    type SelectOption,
  } from "$lib/components/m3/M3Select.svelte";
  import { auth } from "$lib/stores/auth.svelte";
  import { getStorages, getDepartments } from "$lib/api/organization";
  import type {
    MasterStorageRecord,
    StorageType,
  } from "$lib/types/master/storage";
  import type { DepartementRecord } from "$lib/types/master/departement";
  import StorageFormModal from "./components/StorageFormModal.svelte";
  import StorageDeleteModal from "./components/StorageDeleteModal.svelte";

  const TYPE_META: Record<StorageType, { label: string; badge: string }> = {
    central: {
      label: "Gudang Utama",
      badge:
        "bg-blue-50 text-blue-700 border-blue-200 dark:bg-blue-950/50 dark:text-blue-300 dark:border-blue-800",
    },
    depo: {
      label: "Depo",
      badge:
        "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/50 dark:text-emerald-300 dark:border-emerald-800",
    },
    cabinet: {
      label: "Lemari / Troli",
      badge:
        "bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/50 dark:text-amber-300 dark:border-amber-800",
    },
    virtual: {
      label: "Virtual Transit",
      badge:
        "bg-purple-50 text-purple-700 border-purple-200 dark:bg-purple-950/50 dark:text-purple-300 dark:border-purple-800",
    },
  };

  let allStorages = $state<MasterStorageRecord[]>([]);
  let departments = $state<DepartementRecord[]>([]);
  let isLoading = $state(false);
  let errorMessage = $state<string | null>(null);
  let toastMessage = $state<string | null>(null);
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  let searchQuery = $state("");
  let selectedType = $state<StorageType | "">("");
  let selectedDeptId = $state("");

  let showFormModal = $state(false);
  let formMode = $state<"create" | "edit">("create");
  let selectedStorage = $state<MasterStorageRecord | null>(null);

  let showDeleteModal = $state(false);
  let storageToDelete = $state<MasterStorageRecord | null>(null);

  const canCreate = $derived(auth.hasPermission("storage:create"));
  const canUpdate = $derived(auth.hasPermission("storage:update"));
  const canDelete = $derived(auth.hasPermission("storage:delete"));

  const typeCounts = $derived.by(() => {
    const counts: Record<"all" | StorageType, number> = {
      all: allStorages.length,
      central: 0,
      depo: 0,
      cabinet: 0,
      virtual: 0,
    };
    for (const s of allStorages) {
      counts[s.storage_type] = (counts[s.storage_type] ?? 0) + 1;
    }
    return counts;
  });

  const filterPills = $derived<
    { key: StorageType | ""; label: string; count: number }[]
  >([
    { key: "", label: "Semua", count: typeCounts.all },
    { key: "central", label: "Gudang Utama", count: typeCounts.central },
    { key: "depo", label: "Depo", count: typeCounts.depo },
    { key: "cabinet", label: "Lemari / Troli", count: typeCounts.cabinet },
    { key: "virtual", label: "Virtual Transit", count: typeCounts.virtual },
  ]);

  const departmentFilterOptions = $derived<SelectOption[]>([
    { value: "", label: "Semua Departemen" },
    ...departments.map((d) => ({
      value: d.id,
      label: d.name,
      description: d.code ? `Kode: ${d.code}` : undefined,
    })),
  ]);

  const filteredStorages = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    return allStorages.filter((s) => {
      if (selectedType && s.storage_type !== selectedType) return false;
      if (selectedDeptId && (s.departement_id ?? "") !== selectedDeptId)
        return false;
      if (q) {
        const haystack = [
          s.name,
          s.location,
          s.storage_parent_name ?? "",
          s.departement_name ?? "",
        ]
          .join(" ")
          .toLowerCase();
        if (!haystack.includes(q)) return false;
      }
      return true;
    });
  });

  const isVirtualStorage = (row: MasterStorageRecord): boolean =>
    Boolean(row.is_virtual_storage || row.storage_type === "virtual");

  function showToast(msg: string) {
    toastMessage = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      if (toastMessage === msg) toastMessage = null;
      toastTimer = null;
    }, 4000);
  }

  async function loadAll() {
    isLoading = true;
    errorMessage = null;
    try {
      const [storageRes, deptRes] = await Promise.all([
        getStorages({ limit: 500 }),
        getDepartments({ limit: 200 }).catch(() => ({
          data: [] as DepartementRecord[],
          count: 0,
        })),
      ]);
      allStorages = storageRes.data;
      departments = deptRes.data ?? [];
    } catch (err: any) {
      errorMessage = err?.message || "Gagal memuat daftar lokasi gudang/depo.";
    } finally {
      isLoading = false;
    }
  }

  async function reloadStorages() {
    isLoading = true;
    errorMessage = null;
    try {
      const res = await getStorages({ limit: 500 });
      allStorages = res.data;
    } catch (err: any) {
      errorMessage =
        err?.message || "Gagal memuat ulang data lokasi gudang/depo.";
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    formMode = "create";
    selectedStorage = null;
    showFormModal = true;
  }

  function openEdit(row: MasterStorageRecord) {
    formMode = "edit";
    selectedStorage = row;
    showFormModal = true;
  }

  function openDelete(row: MasterStorageRecord) {
    storageToDelete = row;
    showDeleteModal = true;
  }

  onMount(() => {
    loadAll();
    return () => {
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

<div class="flex flex-col gap-4">
  <!-- Header -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <div class="flex flex-wrap items-center gap-2">
        <h2
          class="text-lg font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] tracking-tight"
        >
          Master Gudang &amp; Depo (Storage)
        </h2>
      </div>
      <p class="text-xs text-[#444746] dark:text-[#c4c7c5] mt-0.5">
        Hierarki gudang utama, depo pelayanan, lemari/troli khusus, dan lokasi
        virtual transit distribusi stok.
      </p>
    </div>

    <div class="flex items-center gap-2">
      <M3Button variant="tonal" onclick={reloadStorages} disabled={isLoading}>
        <RefreshCw class="w-3.5 h-3.5 mr-1 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>

      {#if canCreate}
        <M3Button variant="filled" onclick={openCreate}>
          <Plus class="w-4 h-4 mr-1" />
          <span>Tambah Gudang / Depo</span>
        </M3Button>
      {:else}
        <div
          class="flex items-center gap-1.5 px-3 py-2 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] text-[#747775] dark:text-[#8e918f] text-xs font-medium border border-[#e1e5ea] dark:border-[#353738]"
        >
          <ShieldAlert
            class="w-3.5 h-3.5 text-amber-600 dark:text-amber-400 shrink-0"
          />
          <span>Read-Only</span>
        </div>
      {/if}
    </div>
  </div>

  <!-- Type Filter Pills -->
  <div class="flex flex-wrap items-center gap-2">
    {#each filterPills as pill (pill.key || "all")}
      <button
        type="button"
        onclick={() => (selectedType = pill.key)}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full text-xs font-medium border transition-colors cursor-pointer {selectedType ===
        pill.key
          ? 'bg-[#0b57d0] text-white border-[#0b57d0] dark:bg-[#a8c7fa] dark:text-[#062e6f] dark:border-[#a8c7fa]'
          : 'bg-white dark:bg-[#1e1f20] text-[#444746] dark:text-[#c4c7c5] border-[#e1e5ea] dark:border-[#353738] hover:bg-[#f0f4f9] dark:hover:bg-[#28292a]'}"
      >
        <span>{pill.label}</span>
        <span
          class="px-1.5 py-0.2 rounded-full text-[10px] font-semibold {selectedType ===
          pill.key
            ? 'bg-white/20 text-white dark:bg-[#062e6f]/15 dark:text-[#062e6f]'
            : 'bg-[#f0f4f9] dark:bg-[#28292a] text-[#444746] dark:text-[#c4c7c5]'}"
        >
          {pill.count}
        </span>
      </button>
    {/each}
  </div>

  <!-- Single-row Search + Department Filter -->
  <div
    class="grid grid-cols-1 sm:grid-cols-12 gap-3 items-center bg-[#f8fafd] dark:bg-[#1e1f20] p-3 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]"
  >
    <div class="relative sm:col-span-7">
      <Search
        class="w-4 h-4 text-[#747775] dark:text-[#8e918f] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
      />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder="Cari nama gudang/depo, lokasi fisik, induk, atau departemen..."
        class="w-full pl-9 pr-8 py-2 rounded-xl bg-white dark:bg-[#131314] border border-[#c4c7c5] dark:border-[#444746] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] focus:outline-none focus:ring-2 focus:ring-[#0b57d0]/30 focus:border-[#0b57d0]"
      />
      {#if searchQuery}
        <button
          type="button"
          onclick={() => (searchQuery = "")}
          class="absolute right-2.5 top-1/2 -translate-y-1/2 text-[#747775] hover:text-[#1f1f1f] dark:hover:text-[#e3e3e3] cursor-pointer"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      {/if}
    </div>

    <div class="sm:col-span-5">
      <M3Select
        size="sm"
        searchable
        bind:value={selectedDeptId}
        options={departmentFilterOptions}
        placeholder="Semua Departemen"
      />
    </div>
  </div>

  <!-- Table -->
  <div
    class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] bg-white dark:bg-[#131314] overflow-hidden shadow-2xs"
  >
    <div class="overflow-x-auto">
      <table class="w-full text-left border-collapse text-xs">
        <thead>
          <tr
            class="bg-[#f0f4f9] dark:bg-[#1e1f20] border-b border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5]"
          >
            <th class="px-4 py-3 font-semibold">Nama &amp; Tipe Storage</th>
            <th class="px-4 py-3 font-semibold">Induk Storage</th>
            <th class="px-4 py-3 font-semibold">Departemen</th>
            <th class="px-4 py-3 font-semibold">Lokasi Fisik</th>
            <th class="px-4 py-3 font-semibold text-right">Kapasitas</th>
            {#if canUpdate || canDelete}
              <th class="px-4 py-3 font-semibold text-right w-28">Aksi</th>
            {/if}
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea] dark:divide-[#28292a]">
          {#if isLoading && allStorages.length === 0}
            <tr>
              <td
                colspan={canUpdate || canDelete ? 6 : 5}
                class="px-4 py-12 text-center text-[#747775] dark:text-[#8e918f]"
              >
                <div class="flex flex-col items-center gap-2">
                  <Loader2
                    class="w-5 h-5 animate-spin text-[#0b57d0] dark:text-[#a8c7fa]"
                  />
                  <span>Memuat daftar gudang &amp; depo...</span>
                </div>
              </td>
            </tr>
          {:else if filteredStorages.length === 0}
            <tr>
              <td
                colspan={canUpdate || canDelete ? 6 : 5}
                class="px-4 py-12 text-center text-[#747775] dark:text-[#8e918f]"
              >
                <div class="flex flex-col items-center gap-2">
                  <Warehouse class="w-7 h-7 opacity-40" />
                  <p class="font-medium text-[#444746] dark:text-[#c4c7c5]">
                    {allStorages.length === 0
                      ? "Belum ada lokasi gudang/depo terdaftar."
                      : "Tidak ada storage yang sesuai dengan filter."}
                  </p>
                </div>
              </td>
            </tr>
          {:else}
            {#each filteredStorages as row (row.id)}
              {@const meta = TYPE_META[row.storage_type] ?? {
                label: row.storage_type,
                badge:
                  "bg-slate-100 text-slate-700 border-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:border-slate-700",
              }}
              {@const protectedVirtual = isVirtualStorage(row)}
              <tr
                class="hover:bg-[#f8fafd] dark:hover:bg-[#1e1f20]/70 transition-colors"
              >
                <td class="px-4 py-3">
                  <div class="flex flex-col gap-1">
                    <span
                      class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]"
                    >
                      {row.name}
                    </span>
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span
                        class="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold border {meta.badge}"
                      >
                        {meta.label}
                      </span>
                      {#if protectedVirtual}
                        <span
                          class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-medium bg-amber-50 text-amber-800 border border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800"
                          title="is_virtual_storage = true (dilindungi dari penghapusan)"
                        >
                          <Lock class="w-2.5 h-2.5" />
                          <span>Dilindungi</span>
                        </span>
                      {/if}
                    </div>
                  </div>
                </td>
                <td class="px-4 py-3 text-[#444746] dark:text-[#c4c7c5]">
                  {#if row.storage_parent_name}
                    <div class="inline-flex items-center gap-1.5">
                      <GitBranch
                        class="w-3.5 h-3.5 text-[#747775] dark:text-[#8e918f] shrink-0"
                      />
                      <span>{row.storage_parent_name}</span>
                    </div>
                  {:else}
                    <span class="text-[#747775] dark:text-[#8e918f] italic">
                      Root / Utama
                    </span>
                  {/if}
                </td>
                <td class="px-4 py-3 text-[#444746] dark:text-[#c4c7c5]">
                  {#if row.departement_name}
                    <span>{row.departement_name}</span>
                  {:else}
                    <span class="text-[#747775] dark:text-[#8e918f]">—</span>
                  {/if}
                </td>
                <td class="px-4 py-3 text-[#444746] dark:text-[#c4c7c5]">
                  <div class="inline-flex items-center gap-1.5">
                    <MapPin
                      class="w-3.5 h-3.5 text-[#747775] dark:text-[#8e918f] shrink-0"
                    />
                    <span>{row.location}</span>
                  </div>
                </td>
                <td
                  class="px-4 py-3 text-right font-mono text-[#1f1f1f] dark:text-[#e3e3e3]"
                >
                  {Number(row.capacity ?? 0).toLocaleString("id-ID")}
                </td>
                {#if canUpdate || canDelete}
                  <td class="px-4 py-3">
                    <div class="flex items-center justify-end gap-1">
                      {#if canUpdate}
                        <button
                          type="button"
                          onclick={() => openEdit(row)}
                          title="Edit storage"
                          class="p-1.5 rounded-lg text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e8f0fe] hover:text-[#0b57d0] dark:hover:bg-[#1e2738] dark:hover:text-[#a8c7fa] transition-colors cursor-pointer"
                        >
                          <Edit2 class="w-3.5 h-3.5" />
                        </button>
                      {/if}
                      {#if canDelete}
                        <button
                          type="button"
                          onclick={() => openDelete(row)}
                          disabled={protectedVirtual}
                          title={protectedVirtual
                            ? "Lokasi virtual (is_virtual_storage = true) tidak dapat dihapus"
                            : "Hapus storage"}
                          class="p-1.5 rounded-lg text-[#444746] dark:text-[#c4c7c5] hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/50 dark:hover:text-rose-400 transition-colors cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed disabled:hover:bg-transparent disabled:hover:text-[#444746] dark:disabled:hover:bg-transparent dark:disabled:hover:text-[#c4c7c5]"
                        >
                          <Trash2 class="w-3.5 h-3.5" />
                        </button>
                      {/if}
                    </div>
                  </td>
                {/if}
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
    <div
      class="px-4 py-2.5 bg-[#f8fafd] dark:bg-[#1e1f20] border-t border-[#e1e5ea] dark:border-[#353738] flex items-center justify-between text-[11px] text-[#747775] dark:text-[#8e918f]"
    >
      <span>
        Menampilkan <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">
          {filteredStorages.length}
        </strong>
        dari
        <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">
          {allStorages.length}
        </strong> lokasi storage
      </span>
    </div>
  </div>
</div>

<!-- Floating Toast -->
{#if errorMessage}
  <div
    class="fixed bottom-6 right-6 z-50 flex items-center gap-2.5 px-4 py-3 rounded-2xl bg-rose-50 dark:bg-rose-950 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-200 text-xs font-medium shadow-lg"
  >
    <AlertCircle class="w-4 h-4 shrink-0 text-rose-600 dark:text-rose-400" />
    <span>{errorMessage}</span>
    <button
      type="button"
      onclick={() => (errorMessage = null)}
      class="ml-1 opacity-70 hover:opacity-100 cursor-pointer"
    >
      <X class="w-3.5 h-3.5" />
    </button>
  </div>
{:else if toastMessage}
  <div
    class="fixed bottom-6 right-6 z-50 flex items-center gap-2.5 px-4 py-3 rounded-2xl bg-[#e6f4ea] dark:bg-emerald-950 border border-[#ceead6] dark:border-emerald-800 text-[#137333] dark:text-emerald-200 text-xs font-medium shadow-lg"
  >
    <Check class="w-4 h-4 shrink-0" />
    <span>{toastMessage}</span>
    <button
      type="button"
      onclick={() => (toastMessage = null)}
      class="ml-1 opacity-70 hover:opacity-100 cursor-pointer"
    >
      <X class="w-3.5 h-3.5" />
    </button>
  </div>
{/if}

<StorageFormModal
  isOpen={showFormModal}
  mode={formMode}
  storage={selectedStorage}
  {allStorages}
  {departments}
  onClose={() => (showFormModal = false)}
  onSuccess={() => {
    showToast(
      formMode === "edit"
        ? "Lokasi gudang/depo berhasil diperbarui."
        : "Lokasi gudang/depo berhasil ditambahkan.",
    );
    reloadStorages();
  }}
/>

<StorageDeleteModal
  isOpen={showDeleteModal}
  storage={storageToDelete}
  isVirtualProtected={storageToDelete
    ? isVirtualStorage(storageToDelete)
    : false}
  onClose={() => (showDeleteModal = false)}
  onSuccess={() => {
    showToast("Lokasi gudang/depo berhasil dihapus.");
    reloadStorages();
  }}
/>
