<script lang="ts">
  import { onMount } from "svelte";
  import {
    Building2,
    Search,
    Plus,
    RefreshCw,
    Edit2,
    Trash2,
    Copy,
    ShieldAlert,
    AlertCircle,
    Check,
    X,
    Loader2,
    Star,
    MapPin,
  } from "@lucide/svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import { auth } from "$lib/stores/auth.svelte";
  import { siteStore } from "$lib/stores/site.svelte";
  import { getSites } from "$lib/api/organization/sites";
  import type { SiteRecord, SiteType, CloneSetupResult } from "$lib/types/master/site";
  import SiteFormModal from "./components/SiteFormModal.svelte";
  import SiteDeleteModal from "./components/SiteDeleteModal.svelte";
  import SiteCloneSetupModal from "./components/SiteCloneSetupModal.svelte";

  const TYPE_BADGE: Record<SiteType, string> = {
    RSU: "bg-blue-50 text-blue-700 border-blue-200 dark:bg-blue-950/50 dark:text-blue-300 dark:border-blue-800",
    RSIA: "bg-pink-50 text-pink-700 border-pink-200 dark:bg-pink-950/50 dark:text-pink-300 dark:border-pink-800",
    RSK: "bg-purple-50 text-purple-700 border-purple-200 dark:bg-purple-950/50 dark:text-purple-300 dark:border-purple-800",
    KLINIK:
      "bg-teal-50 text-teal-700 border-teal-200 dark:bg-teal-950/50 dark:text-teal-300 dark:border-teal-800",
  };

  let allSites = $state<SiteRecord[]>([]);
  let isLoading = $state(false);
  let errorMessage = $state<string | null>(null);
  let toastMessage = $state<string | null>(null);
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  let searchQuery = $state("");
  let selectedType = $state<SiteType | "">("");

  let showFormModal = $state(false);
  let formMode = $state<"create" | "edit">("create");
  let selectedSite = $state<SiteRecord | null>(null);

  let showDeleteModal = $state(false);
  let siteToDelete = $state<SiteRecord | null>(null);

  let showCloneModal = $state(false);
  let siteToClone = $state<SiteRecord | null>(null);

  const isAdmin = $derived(auth.hasRole("ADMIN"));
  const canClone = $derived(isAdmin && auth.hasPermission("site:clone"));

  const typeCounts = $derived.by(() => {
    const counts: Record<"all" | SiteType, number> = {
      all: allSites.length,
      RSU: 0,
      RSIA: 0,
      RSK: 0,
      KLINIK: 0,
    };
    for (const s of allSites) {
      counts[s.site_type] = (counts[s.site_type] ?? 0) + 1;
    }
    return counts;
  });

  const filterPills = $derived<{ key: SiteType | ""; label: string; count: number }[]>([
    { key: "", label: "Semua", count: typeCounts.all },
    { key: "RSU", label: "RSU", count: typeCounts.RSU },
    { key: "RSIA", label: "RSIA", count: typeCounts.RSIA },
    { key: "RSK", label: "RSK", count: typeCounts.RSK },
    { key: "KLINIK", label: "Klinik", count: typeCounts.KLINIK },
  ]);

  const filteredSites = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    return allSites.filter((s) => {
      if (selectedType && s.site_type !== selectedType) return false;
      if (q) {
        const hay = [s.code, s.name, s.city ?? "", s.province ?? "", s.kemenkes_code ?? ""]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  function showToast(msg: string) {
    toastMessage = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      if (toastMessage === msg) toastMessage = null;
      toastTimer = null;
    }, 4000);
  }

  async function loadSites() {
    if (!isAdmin) return;
    isLoading = true;
    errorMessage = null;
    try {
      const res = await getSites({ limit: 200 });
      allSites = res.data;
    } catch (err: any) {
      errorMessage = err?.message || "Gagal memuat daftar rumah sakit / site.";
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    formMode = "create";
    selectedSite = null;
    showFormModal = true;
  }

  function openEdit(site: SiteRecord) {
    formMode = "edit";
    selectedSite = site;
    showFormModal = true;
  }

  function openDelete(site: SiteRecord) {
    siteToDelete = site;
    showDeleteModal = true;
  }

  function openClone(site: SiteRecord) {
    siteToClone = site;
    showCloneModal = true;
  }

  function formatCloneSummary(res: CloneSetupResult): string {
    const parts: string[] = [];
    if (res.coa.copied || res.coa.skipped) {
      parts.push(`COA ${res.coa.copied} (+${res.coa.skipped} skip)`);
    }
    if (res.item_categories.copied || res.item_categories.skipped) {
      parts.push(`Kategori ${res.item_categories.copied} (+${res.item_categories.skipped} skip)`);
    }
    if (res.product_lines.copied || res.product_lines.skipped) {
      parts.push(`Lini Produk ${res.product_lines.copied} (+${res.product_lines.skipped} skip)`);
    }
    if (res.tariff_components.copied || res.tariff_components.skipped) {
      parts.push(`Komp. Tarif ${res.tariff_components.copied} (+${res.tariff_components.skipped} skip)`);
    }
    if (res.items.copied || res.items.skipped) {
      parts.push(`Item ${res.items.copied} (+${res.items.skipped} skip)`);
    }
    return parts.length > 0
      ? `Clone setup selesai: ${parts.join(", ")}.`
      : "Clone setup selesai (tidak ada data baru untuk disalin).";
  }

  onMount(() => {
    loadSites();
    return () => {
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

{#if !isAdmin}
  <div
    class="p-6 rounded-2xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-amber-800 dark:text-amber-200 flex items-start gap-3 text-xs"
  >
    <ShieldAlert class="w-5 h-5 shrink-0 mt-0.5" />
    <div>
      <p class="font-bold text-sm">Akses Terbatas (Khusus ADMIN Holding)</p>
      <p class="mt-1">
        Pengelolaan daftar rumah sakit / site hanya dapat diakses oleh role <strong>ADMIN</strong>.
      </p>
    </div>
  </div>
{:else}
  <div class="flex flex-col gap-4">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2
          class="text-lg font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] tracking-tight"
        >
          Master Rumah Sakit / Site (Multi-Site)
        </h2>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5] mt-0.5">
          Kelola unit usaha rumah sakit dalam 1 perusahaan. Pembuatan site baru otomatis membentuk Virtual Transit Storage, penjamin default immutable, dan sequence No. RM.
        </p>
      </div>

      <div class="flex items-center gap-2">
        <M3Button variant="tonal" onclick={loadSites} disabled={isLoading}>
          <RefreshCw class="w-3.5 h-3.5 mr-1 {isLoading ? 'animate-spin' : ''}" />
          <span>Muat Ulang</span>
        </M3Button>

        <M3Button variant="filled" onclick={openCreate}>
          <Plus class="w-4 h-4 mr-1" />
          <span>Tambah Site</span>
        </M3Button>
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

    <!-- Single-row Search Bar -->
    <div
      class="flex items-center gap-3 bg-[#f8fafd] dark:bg-[#1e1f20] p-3 rounded-2xl border border-[#e1e5ea] dark:border-[#353738]"
    >
      <div class="relative flex-1">
        <Search
          class="w-4 h-4 text-[#747775] dark:text-[#8e918f] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none"
        />
        <input
          type="text"
          bind:value={searchQuery}
          placeholder="Cari kode 4-karakter, nama RS, kota, atau kode Kemenkes..."
          class="w-full h-10 pl-9 pr-8 rounded-xl bg-white dark:bg-[#131314] border border-[#c4c7c5] dark:border-[#444746] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] focus:outline-none focus:ring-2 focus:ring-[#0b57d0]/30 focus:border-[#0b57d0]"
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
              <th class="px-4 py-3 font-semibold">Kode &amp; Nama Rumah Sakit</th>
              <th class="px-4 py-3 font-semibold">Tipe &amp; Kelas</th>
              <th class="px-4 py-3 font-semibold">Lokasi / Zona Waktu</th>
              <th class="px-4 py-3 font-semibold">Regulasi</th>
              <th class="px-4 py-3 font-semibold">Status</th>
              <th class="px-4 py-3 font-semibold text-right w-36">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[#e1e5ea] dark:divide-[#28292a]">
            {#if isLoading && allSites.length === 0}
              <tr>
                <td
                  colspan="6"
                  class="px-4 py-12 text-center text-[#747775] dark:text-[#8e918f]"
                >
                  <div class="flex flex-col items-center gap-2">
                    <Loader2 class="w-5 h-5 animate-spin text-[#0b57d0] dark:text-[#a8c7fa]" />
                    <span>Memuat daftar rumah sakit / site...</span>
                  </div>
                </td>
              </tr>
            {:else if filteredSites.length === 0}
              <tr>
                <td
                  colspan="6"
                  class="px-4 py-12 text-center text-[#747775] dark:text-[#8e918f]"
                >
                  <div class="flex flex-col items-center gap-2">
                    <Building2 class="w-7 h-7 opacity-40" />
                    <p class="font-medium text-[#444746] dark:text-[#c4c7c5]">
                      Belum ada data site yang sesuai filter.
                    </p>
                  </div>
                </td>
              </tr>
            {:else}
              {#each filteredSites as row (row.id)}
                <tr
                  class="hover:bg-[#f8fafd] dark:hover:bg-[#1e1f20]/70 transition-colors"
                >
                  <td class="px-4 py-3">
                    <div class="flex items-center gap-2.5">
                      <span
                        class="px-2 py-1 rounded-lg bg-[#e8f0fe] dark:bg-[#0b57d0]/20 text-[#0b57d0] dark:text-[#a8c7fa] font-mono font-bold text-xs border border-[#d3e3fd] dark:border-[#0b57d0]/40"
                      >
                        {row.code}
                      </span>
                      <div class="flex flex-col">
                        <div class="flex items-center gap-1.5">
                          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                            {row.name}
                          </span>
                          {#if row.is_default}
                            <span
                              class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-amber-50 text-amber-800 border border-amber-200 dark:bg-amber-950/50 dark:text-amber-300 dark:border-amber-800"
                            >
                              <Star class="w-2.5 h-2.5" />
                              <span>Default</span>
                            </span>
                          {/if}
                        </div>
                        {#if row.email || row.phone}
                          <span class="text-[11px] text-[#747775] dark:text-[#8e918f]">
                            {[row.phone, row.email].filter(Boolean).join(" • ")}
                          </span>
                        {/if}
                      </div>
                    </div>
                  </td>
                  <td class="px-4 py-3">
                    <div class="flex items-center gap-1.5">
                      <span
                        class="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold border {TYPE_BADGE[row.site_type]}"
                      >
                        {row.site_type}
                      </span>
                      <span class="text-[11px] font-semibold text-[#444746] dark:text-[#c4c7c5]">
                        {row.hospital_class === "NON_KELAS" ? "Non-Kelas" : `Kelas ${row.hospital_class}`}
                      </span>
                    </div>
                  </td>
                  <td class="px-4 py-3 text-[#444746] dark:text-[#c4c7c5]">
                    <div class="flex flex-col gap-0.5">
                      <div class="inline-flex items-center gap-1">
                        <MapPin class="w-3 h-3 text-[#747775] dark:text-[#8e918f]" />
                        <span>{[row.city, row.province].filter(Boolean).join(", ") || "—"}</span>
                      </div>
                      <span class="text-[10px] font-mono text-[#747775] dark:text-[#8e918f]">
                        {row.timezone}
                      </span>
                    </div>
                  </td>
                  <td class="px-4 py-3 text-[11px] font-mono text-[#444746] dark:text-[#c4c7c5]">
                    <div>Kem: {row.kemenkes_code || "—"}</div>
                    <div>BPJS: {row.bpjs_ppk_code || "—"}</div>
                  </td>
                  <td class="px-4 py-3">
                    {#if row.is_active}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#e6f4ea] dark:bg-emerald-950/60 text-[#137333] dark:text-emerald-300"
                      >
                        <span class="w-1.5 h-1.5 rounded-full bg-[#137333] dark:bg-emerald-400"></span>
                        Aktif
                      </span>
                    {:else}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#fce8e6] dark:bg-rose-950/60 text-[#c5221f] dark:text-rose-300"
                      >
                        <span class="w-1.5 h-1.5 rounded-full bg-[#c5221f] dark:bg-rose-400"></span>
                        Nonaktif
                      </span>
                    {/if}
                  </td>
                  <td class="px-4 py-3">
                    <div class="flex items-center justify-end gap-1">
                      {#if canClone}
                        <button
                          type="button"
                          onclick={() => openClone(row)}
                          disabled={!row.is_active || allSites.length < 2}
                          title={!row.is_active
                            ? "Site nonaktif tidak dapat menerima clone setup"
                            : allSites.length < 2
                              ? "Perlu minimal 2 site untuk clone setup"
                              : "Clone setup dari site lain ke site ini"}
                          class="p-1.5 rounded-lg text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e8f0fe] hover:text-[#0b57d0] dark:hover:bg-[#1e2738] dark:hover:text-[#a8c7fa] transition-colors cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
                        >
                          <Copy class="w-3.5 h-3.5" />
                        </button>
                      {/if}
                      <button
                        type="button"
                        onclick={() => openEdit(row)}
                        title="Edit profil site"
                        class="p-1.5 rounded-lg text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e8f0fe] hover:text-[#0b57d0] dark:hover:bg-[#1e2738] dark:hover:text-[#a8c7fa] transition-colors cursor-pointer"
                      >
                        <Edit2 class="w-3.5 h-3.5" />
                      </button>
                      <button
                        type="button"
                        onclick={() => openDelete(row)}
                        disabled={row.is_default}
                        title={row.is_default
                          ? "Site default tidak dapat dihapus"
                          : "Hapus site"}
                        class="p-1.5 rounded-lg text-[#444746] dark:text-[#c4c7c5] hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/50 dark:hover:text-rose-400 transition-colors cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed"
                      >
                        <Trash2 class="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </td>
                </tr>
              {/each}
            {/if}
          </tbody>
        </table>
      </div>
      <div
        class="px-4 py-2.5 bg-[#f8fafd] dark:bg-[#1e1f20] border-t border-[#e1e5ea] dark:border-[#353738] text-[11px] text-[#747775] dark:text-[#8e918f]"
      >
        Menampilkan <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{filteredSites.length}</strong>
        dari <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{allSites.length}</strong> rumah sakit / site
      </div>
    </div>
  </div>
{/if}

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

<SiteFormModal
  isOpen={showFormModal}
  mode={formMode}
  site={selectedSite}
  onClose={() => (showFormModal = false)}
  onSuccess={() => {
    showToast(
      formMode === "edit"
        ? "Profil rumah sakit / site berhasil diperbarui."
        : "Site baru berhasil dibuat lengkap dengan Virtual Transit, penjamin default, dan sequence No. RM.",
    );
    loadSites();
    siteStore.loadSites(true);
  }}
/>

<SiteDeleteModal
  isOpen={showDeleteModal}
  site={siteToDelete}
  onClose={() => (showDeleteModal = false)}
  onSuccess={() => {
    showToast("Rumah sakit / site berhasil dihapus.");
    loadSites();
    siteStore.loadSites(true);
  }}
/>

<SiteCloneSetupModal
  isOpen={showCloneModal}
  targetSite={siteToClone}
  {allSites}
  onClose={() => (showCloneModal = false)}
  onSuccess={(result) => {
    showToast(formatCloneSummary(result));
    loadSites();
  }}
/>
