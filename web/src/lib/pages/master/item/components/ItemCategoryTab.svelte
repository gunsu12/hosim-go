<script lang="ts">
  import {
    Tag,
    Plus,
    Trash2,
    Edit3,
    Search,
    X,
    Pill,
    Package,
    Stethoscope,
    Receipt,
    CheckCircle2,
    XCircle,
    AlertTriangle,
  } from "@lucide/svelte";
  import M3Button from "../../../../components/m3/M3Button.svelte";
  import M3Select from "../../../../components/m3/M3Select.svelte";
  import ItemCategoryModal from "./ItemCategoryModal.svelte";
  import { confirmDialog } from "../../../../stores/confirm.svelte";
  import {
    createCategory,
    updateCategory,
    deleteCategory,
  } from "../../../../api/catalog";
  import type {
    ItemCategoryRecord,
    ItemType,
  } from "../../../../types/master/item";

  interface Props {
    categories: ItemCategoryRecord[];
    onRefresh: () => void;
    showToast: (msg: string, isError?: boolean) => void;
  }

  let { categories, onRefresh, showToast }: Props = $props();

  // Filter State
  let searchQuery = $state("");
  let filterType = $state<ItemType | "ALL">("ALL");
  let filterStatus = $state<"ALL" | "ACTIVE" | "INACTIVE">("ALL");

  const typeFilterOptions = [
    { value: "ALL", label: "Semua Subtipe" },
    { value: "MEDICATION", label: "Obat-Obatan" },
    { value: "GENERAL", label: "BMHP & Umum" },
    { value: "ASSET", label: "Aset & Alkes" },
    { value: "TARIFF", label: "Tarif Layanan" },
  ];

  const statusFilterOptions = [
    { value: "ALL", label: "Semua Status" },
    { value: "ACTIVE", label: "Aktif" },
    { value: "INACTIVE", label: "Nonaktif" },
  ];

  // Derived Count
  const totalCount = $derived(categories.length);

  const hasActiveFilter = $derived(
    Boolean(searchQuery.trim()) ||
      filterType !== "ALL" ||
      filterStatus !== "ALL",
  );

  const filteredCategories = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    return categories.filter((cat) => {
      if (filterType !== "ALL" && cat.item_type !== filterType) return false;
      if (filterStatus === "ACTIVE" && !cat.is_active) return false;
      if (filterStatus === "INACTIVE" && cat.is_active) return false;
      if (!q) return true;
      return (
        cat.code.toLowerCase().includes(q) ||
        cat.name.toLowerCase().includes(q) ||
        (cat.income_coa_code?.toLowerCase().includes(q) ?? false) ||
        (cat.discount_coa_code?.toLowerCase().includes(q) ?? false) ||
        (cat.sales_tax_coa_code?.toLowerCase().includes(q) ?? false)
      );
    });
  });

  function resetFilters() {
    searchQuery = "";
    filterType = "ALL";
    filterStatus = "ALL";
  }

  function getTypeBadge(type: ItemType) {
    switch (type) {
      case "MEDICATION":
        return {
          label: "Obat",
          bg: "bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-400 border-emerald-200 dark:border-emerald-800",
          icon: Pill,
        };
      case "GENERAL":
        return {
          label: "BMHP / Umum",
          bg: "bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-400 border-amber-200 dark:border-amber-800",
          icon: Package,
        };
      case "ASSET":
        return {
          label: "Aset / Alkes",
          bg: "bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-400 border-indigo-200 dark:border-indigo-800",
          icon: Stethoscope,
        };
      case "TARIFF":
        return {
          label: "Tarif Jasa",
          bg: "bg-blue-50 dark:bg-blue-950/40 text-blue-700 dark:text-blue-400 border-blue-200 dark:border-blue-800",
          icon: Receipt,
        };
    }
  }

  // Category Modal State
  let isActionLoading = $state(false);
  let showCategoryModal = $state(false);
  let catModalMode = $state<"CREATE" | "EDIT">("CREATE");
  let editingCatId = $state<string | null>(null);
  let catFormCode = $state("");
  let catFormName = $state("");
  let catFormType = $state<ItemType>("MEDICATION");
  let catFormIncomeCoa = $state("");
  let catFormIsActive = $state(true);

  function openCreateCategory() {
    catModalMode = "CREATE";
    editingCatId = null;
    catFormCode = "";
    catFormName = "";
    catFormType = filterType !== "ALL" ? filterType : "MEDICATION";
    catFormIncomeCoa = "";
    catFormIsActive = true;
    showCategoryModal = true;
  }

  function openEditCategory(cat: ItemCategoryRecord) {
    catModalMode = "EDIT";
    editingCatId = cat.id;
    catFormCode = cat.code;
    catFormName = cat.name;
    catFormType = cat.item_type;
    catFormIncomeCoa = cat.income_coa_code || "";
    catFormIsActive = cat.is_active;
    showCategoryModal = true;
  }

  async function handleSaveCategory() {
    if (!catFormCode.trim() || !catFormName.trim()) {
      showToast("Kode dan nama kategori wajib diisi", true);
      return;
    }

    isActionLoading = true;
    try {
      if (catModalMode === "CREATE") {
        await createCategory({
          code: catFormCode.trim(),
          name: catFormName.trim(),
          item_type: catFormType,
          income_coa_code: catFormIncomeCoa.trim() || undefined,
          is_active: true,
        });
        showToast(`Kategori ${catFormName} berhasil ditambahkan`);
      } else if (editingCatId) {
        await updateCategory(editingCatId, {
          code: catFormCode.trim(),
          name: catFormName.trim(),
          item_type: catFormType,
          income_coa_code: catFormIncomeCoa.trim() || undefined,
          is_active: catFormIsActive,
        });
        showToast(`Kategori ${catFormName} berhasil diperbarui`);
      }

      showCategoryModal = false;
      onRefresh();
    } catch (err: any) {
      showToast(err?.message || "Gagal menyimpan kategori", true);
    } finally {
      isActionLoading = false;
    }
  }

  async function handleDeleteCategory(id: string, name: string) {
    const ok = await confirmDialog({
      title: "Hapus Kategori Item",
      message: `Apakah Anda yakin ingin menghapus kategori "${name}"? Data yang sudah dihapus tidak dapat dikembalikan.`,
      variant: "danger",
      confirmText: "Hapus",
      cancelText: "Batal",
    });
    if (!ok) return;

    try {
      await deleteCategory(id);
      showToast(`Kategori ${name} berhasil dihapus`);
      onRefresh();
    } catch (err: any) {
      showToast(err?.message || "Gagal menghapus kategori", true);
    }
  }
</script>

<div class="flex flex-col gap-4">
  <!-- Context Header Bar -->
  <div
    class="flex flex-wrap items-center justify-between gap-4 bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#444746] p-4 shadow-xs"
  >
    <div class="flex items-start gap-3">
      <div
        class="w-10 h-10 rounded-2xl bg-purple-50 dark:bg-purple-950/40 text-purple-700 dark:text-purple-400 border border-purple-200/70 dark:border-purple-800/60 flex items-center justify-center shrink-0"
      >
        <Tag class="w-5 h-5" />
      </div>
      <div>
        <h3 class="text-sm font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Master Kategori Item
        </h3>
        <p class="text-xs text-[#747775] dark:text-[#c4c7c5] mt-0.5 max-w-2xl">
          Mengelompokkan item berdasarkan subtipe dan memetakan Akun Pendapatan
          (COA Revenue) untuk penagihan kasir.
        </p>
      </div>
    </div>

    <M3Button variant="filled" onclick={openCreateCategory}>
      <Plus class="w-4 h-4" />
      <span>Tambah Kategori</span>
    </M3Button>
  </div>

  <!-- Search & Filter Toolbar -->
  <div
    class="flex flex-wrap items-center justify-between gap-3 bg-[#f8fafd] dark:bg-[#1e1f20] p-3 rounded-2xl border border-[#e1e5ea] dark:border-[#444746]"
  >
    <div class="flex-1 min-w-[240px] relative">
      <Search
        class="w-4 h-4 text-[#747775] dark:text-[#c4c7c5] absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none"
      />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder="Cari kode, nama kategori, atau kode COA..."
        aria-label="Cari kategori item"
        class="w-full h-10 pl-10 pr-9 rounded-xl bg-white dark:bg-[#2b2b2b] border border-[#e1e5ea] dark:border-[#444746] focus:border-[#0b57d0] text-xs text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-none transition-all shadow-2xs"
      />
      {#if searchQuery}
        <button
          type="button"
          onclick={() => (searchQuery = "")}
          aria-label="Hapus pencarian"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 rounded-full text-[#747775] hover:text-[#1f1f1f] dark:hover:text-white hover:bg-[#f0f4f9] dark:hover:bg-[#353738] cursor-pointer"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      {/if}
    </div>

    <div class="flex items-center gap-2 flex-wrap">
      <div class="w-44">
        <M3Select
          bind:value={filterType}
          options={typeFilterOptions}
          placeholder="Semua Subtipe"
        />
      </div>

      <div class="w-36">
        <M3Select
          bind:value={filterStatus}
          options={statusFilterOptions}
          placeholder="Semua Status"
        />
      </div>

      {#if hasActiveFilter}
        <M3Button variant="text" size="sm" onclick={resetFilters}>
          Reset
        </M3Button>
      {/if}
    </div>
  </div>

  <!-- Full-Width Categories Table -->
  <div
    class="bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#444746] shadow-xs overflow-hidden"
  >
    {#if categories.length === 0}
      <div class="p-12 flex flex-col items-center justify-center gap-3 text-center">
        <div
          class="w-12 h-12 rounded-full bg-purple-50 dark:bg-purple-950/40 text-purple-600 dark:text-purple-400 flex items-center justify-center"
        >
          <Tag class="w-6 h-6" />
        </div>
        <div>
          <h4 class="text-sm font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            Belum Ada Kategori Item
          </h4>
          <p class="text-xs text-[#747775] dark:text-[#c4c7c5] mt-1 max-w-sm">
            Tambahkan kategori untuk mengelompokkan obat, BMHP, aset, atau tarif
            sekaligus memetakan akun pendapatan.
          </p>
        </div>
        <M3Button variant="tonal" onclick={openCreateCategory}>
          <Plus class="w-4 h-4" />
          <span>Tambah Kategori</span>
        </M3Button>
      </div>
    {:else if filteredCategories.length === 0}
      <div class="p-12 flex flex-col items-center justify-center gap-3 text-center">
        <div
          class="w-12 h-12 rounded-full bg-[#f0f4f9] dark:bg-[#282a2c] text-[#747775] dark:text-[#c4c7c5] flex items-center justify-center"
        >
          <Search class="w-6 h-6" />
        </div>
        <div>
          <h4 class="text-sm font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            Kategori Tidak Ditemukan
          </h4>
          <p class="text-xs text-[#747775] dark:text-[#c4c7c5] mt-1 max-w-sm">
            Tidak ada kategori yang cocok dengan filter atau kata kunci saat ini.
          </p>
        </div>
        <M3Button variant="outlined" size="sm" onclick={resetFilters}>
          Reset Filter
        </M3Button>
      </div>
    {:else}
      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse text-xs">
          <thead>
            <tr
              class="bg-[#f0f4f9] dark:bg-[#282a2c] border-b border-[#e1e5ea] dark:border-[#444746] text-[#444746] dark:text-[#c4c7c5] font-semibold"
            >
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Kode Kategori</th>
              <th scope="col" class="py-3 px-4">Nama Kategori</th>
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Subtipe Item</th>
              <th scope="col" class="py-3 px-4">Pemetaan COA Penjualan</th>
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Status</th>
              <th scope="col" class="py-3 px-4 text-right whitespace-nowrap">Aksi</th>
            </tr>
          </thead>
          <tbody
            class="divide-y divide-[#e1e5ea] dark:divide-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3]"
          >
            {#each filteredCategories as cat (cat.id)}
              {@const badge = getTypeBadge(cat.item_type)}
              {@const BadgeIcon = badge.icon}
              <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#2b2b2b] transition-colors">
                <td class="py-3 px-4 font-mono font-bold text-[#0b57d0] dark:text-blue-400 whitespace-nowrap">
                  {cat.code}
                </td>
                <td class="py-3 px-4">
                  <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                    {cat.name}
                  </div>
                </td>
                <td class="py-3 px-4 whitespace-nowrap">
                  <span
                    class="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full font-semibold border text-[11px] {badge.bg}"
                  >
                    <BadgeIcon class="w-3 h-3" />
                    <span>{badge.label}</span>
                  </span>
                </td>
                <td class="py-3 px-4">
                  <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
                    {#if cat.income_coa_code}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-[#f0f4f9] dark:bg-[#282a2c] border border-[#e1e5ea] dark:border-[#444746] text-[#444746] dark:text-[#c4c7c5]"
                      >
                        <span>Pendapatan:</span>
                        <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {cat.income_coa_code}
                        </strong>
                      </span>
                    {:else}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-50 dark:bg-amber-950/40 text-amber-800 dark:text-amber-300 border border-amber-200 dark:border-amber-800 font-medium"
                      >
                        <AlertTriangle class="w-3 h-3 shrink-0" />
                        <span>Pendapatan: Belum diatur</span>
                      </span>
                    {/if}

                    {#if cat.discount_coa_code}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-[#f0f4f9] dark:bg-[#282a2c] border border-[#e1e5ea] dark:border-[#444746] text-[#444746] dark:text-[#c4c7c5]"
                      >
                        <span>Diskon:</span>
                        <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {cat.discount_coa_code}
                        </strong>
                      </span>
                    {/if}

                    {#if cat.sales_tax_coa_code}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-[#f0f4f9] dark:bg-[#282a2c] border border-[#e1e5ea] dark:border-[#444746] text-[#444746] dark:text-[#c4c7c5]"
                      >
                        <span>Pajak:</span>
                        <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {cat.sales_tax_coa_code}
                        </strong>
                      </span>
                    {/if}
                  </div>
                </td>
                <td class="py-3 px-4 whitespace-nowrap">
                  {#if cat.is_active}
                    <span
                      class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800"
                    >
                      <CheckCircle2 class="w-3 h-3" />
                      <span>Aktif</span>
                    </span>
                  {:else}
                    <span
                      class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-400 border border-rose-200 dark:border-rose-800"
                    >
                      <XCircle class="w-3 h-3" />
                      <span>Nonaktif</span>
                    </span>
                  {/if}
                </td>
                <td class="py-3 px-4 text-right whitespace-nowrap">
                  <div class="inline-flex items-center gap-1">
                    <button
                      type="button"
                      onclick={() => openEditCategory(cat)}
                      aria-label={`Edit kategori ${cat.name}`}
                      title="Edit Kategori"
                      class="p-1.5 text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] rounded-lg transition-colors cursor-pointer"
                    >
                      <Edit3 class="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      onclick={() => handleDeleteCategory(cat.id, cat.name)}
                      aria-label={`Hapus kategori ${cat.name}`}
                      title="Hapus Kategori"
                      class="p-1.5 text-[#c5221f] dark:text-rose-400 hover:bg-[#c5221f]/10 rounded-lg transition-colors cursor-pointer"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div
        class="px-4 py-2.5 bg-[#f8fafd] dark:bg-[#282a2c] border-t border-[#e1e5ea] dark:border-[#444746] text-[11px] text-[#747775] dark:text-[#c4c7c5]"
      >
        Menampilkan <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{filteredCategories.length}</strong> dari <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{totalCount}</strong> kategori item.
      </div>
    {/if}
  </div>
</div>

<!-- Modal Tambah / Edit Kategori -->
<ItemCategoryModal
  isOpen={showCategoryModal}
  mode={catModalMode}
  bind:code={catFormCode}
  bind:name={catFormName}
  bind:type={catFormType}
  bind:incomeCoa={catFormIncomeCoa}
  bind:isActive={catFormIsActive}
  isLoading={isActionLoading}
  onClose={() => (showCategoryModal = false)}
  onSubmit={handleSaveCategory}
/>
