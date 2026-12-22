<script lang="ts">
  import {
    Layers,
    Plus,
    Trash2,
    Edit3,
    Search,
    X,
    CheckCircle2,
    XCircle,
    AlertTriangle,
  } from "@lucide/svelte";
  import M3Button from "../../../../components/m3/M3Button.svelte";
  import M3Select from "../../../../components/m3/M3Select.svelte";
  import ProductLineModal from "./ProductLineModal.svelte";
  import { confirmDialog } from "../../../../stores/confirm.svelte";
  import {
    createProductLine,
    updateProductLine,
    deleteProductLine,
  } from "../../../../api/catalog";
  import type { ItemProductLineRecord } from "../../../../types/master/item";

  interface Props {
    productLines: ItemProductLineRecord[];
    onRefresh: () => void;
    showToast: (msg: string, isError?: boolean) => void;
  }

  let { productLines, onRefresh, showToast }: Props = $props();

  // Filter State
  let searchQuery = $state("");
  let filterScope = $state<"ALL" | "INVENTORY" | "ASSET" | "MISSING_TAX">("ALL");
  let filterStatus = $state<"ALL" | "ACTIVE" | "INACTIVE">("ALL");

  const scopeFilterOptions = [
    { value: "ALL", label: "Semua Lini" },
    { value: "INVENTORY", label: "Persediaan & HPP" },
    { value: "ASSET", label: "Aset Tetap" },
    { value: "MISSING_TAX", label: "PPN Belum Diatur" },
  ];

  const statusFilterOptions = [
    { value: "ALL", label: "Semua Status" },
    { value: "ACTIVE", label: "Aktif" },
    { value: "INACTIVE", label: "Nonaktif" },
  ];

  // Derived Count
  const totalCount = $derived(productLines.length);

  const hasActiveFilter = $derived(
    Boolean(searchQuery.trim()) ||
      filterScope !== "ALL" ||
      filterStatus !== "ALL",
  );

  const filteredProductLines = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    return productLines.filter((pl) => {
      if (filterStatus === "ACTIVE" && !pl.is_active) return false;
      if (filterStatus === "INACTIVE" && pl.is_active) return false;
      if (filterScope === "ASSET" && !pl.asset_coa_code?.trim()) return false;
      if (filterScope === "INVENTORY" && Boolean(pl.asset_coa_code?.trim())) return false;
      if (filterScope === "MISSING_TAX" && Boolean(pl.purchase_tax_coa_code?.trim())) return false;
      if (!q) return true;
      return (
        pl.code.toLowerCase().includes(q) ||
        pl.name.toLowerCase().includes(q) ||
        (pl.inventory_coa_code?.toLowerCase().includes(q) ?? false) ||
        (pl.cogs_coa_code?.toLowerCase().includes(q) ?? false) ||
        (pl.purchase_tax_coa_code?.toLowerCase().includes(q) ?? false) ||
        (pl.purchase_discount_coa_code?.toLowerCase().includes(q) ?? false) ||
        (pl.asset_coa_code?.toLowerCase().includes(q) ?? false) ||
        (pl.asset_accumulation_coa_code?.toLowerCase().includes(q) ?? false) ||
        (pl.asset_depreciation_expense_coa_code?.toLowerCase().includes(q) ?? false)
      );
    });
  });

  function resetFilters() {
    searchQuery = "";
    filterScope = "ALL";
    filterStatus = "ALL";
  }

  // Product Line Modal State
  let isActionLoading = $state(false);
  let showProductLineModal = $state(false);
  let plModalMode = $state<"CREATE" | "EDIT">("CREATE");
  let editingPlId = $state<string | null>(null);
  let plFormCode = $state("");
  let plFormName = $state("");
  let plFormInventoryCoa = $state("");
  let plFormCogsCoa = $state("");
  let plFormPurchaseTaxCoa = $state("");
  let plFormPurchaseDiscountCoa = $state("");
  let plFormAssetCoa = $state("");
  let plFormAssetAccumulationCoa = $state("");
  let plFormAssetDepreciationExpenseCoa = $state("");
  let plFormIsActive = $state(true);
  let plModalError = $state("");

  function openCreateProductLine() {
    plModalMode = "CREATE";
    editingPlId = null;
    plFormCode = "";
    plFormName = "";
    plFormInventoryCoa = "";
    plFormCogsCoa = "";
    plFormPurchaseTaxCoa = "";
    plFormPurchaseDiscountCoa = "";
    plFormAssetCoa = "";
    plFormAssetAccumulationCoa = "";
    plFormAssetDepreciationExpenseCoa = "";
    plFormIsActive = true;
    plModalError = "";
    showProductLineModal = true;
  }

  function openEditProductLine(pl: ItemProductLineRecord) {
    plModalMode = "EDIT";
    editingPlId = pl.id;
    plFormCode = pl.code;
    plFormName = pl.name;
    plFormInventoryCoa = pl.inventory_coa_code || "";
    plFormCogsCoa = pl.cogs_coa_code || "";
    plFormPurchaseTaxCoa = pl.purchase_tax_coa_code || "";
    plFormPurchaseDiscountCoa = pl.purchase_discount_coa_code || "";
    plFormAssetCoa = pl.asset_coa_code || "";
    plFormAssetAccumulationCoa = pl.asset_accumulation_coa_code || "";
    plFormAssetDepreciationExpenseCoa =
      pl.asset_depreciation_expense_coa_code || "";
    plFormIsActive = pl.is_active;
    plModalError = "";
    showProductLineModal = true;
  }

  async function handleSaveProductLine() {
    plModalError = "";
    if (!plFormCode.trim() || !plFormName.trim()) {
      plModalError = "Kode dan nama lini produk wajib diisi";
      return;
    }

    isActionLoading = true;
    try {
      const coaPayload = {
        inventory_coa_code: plFormInventoryCoa.trim() || undefined,
        cogs_coa_code: plFormCogsCoa.trim() || undefined,
        purchase_tax_coa_code: plFormPurchaseTaxCoa.trim() || undefined,
        purchase_discount_coa_code: plFormPurchaseDiscountCoa.trim() || undefined,
        asset_coa_code: plFormAssetCoa.trim() || undefined,
        asset_accumulation_coa_code: plFormAssetAccumulationCoa.trim() || undefined,
        asset_depreciation_expense_coa_code:
          plFormAssetDepreciationExpenseCoa.trim() || undefined,
      };

      if (plModalMode === "CREATE") {
        await createProductLine({
          code: plFormCode.trim(),
          name: plFormName.trim(),
          ...coaPayload,
          is_active: true,
        });
        showToast(`Lini produk ${plFormName} berhasil ditambahkan`);
      } else if (editingPlId) {
        await updateProductLine(editingPlId, {
          code: plFormCode.trim(),
          name: plFormName.trim(),
          ...coaPayload,
          is_active: plFormIsActive,
        });
        showToast(`Lini produk ${plFormName} berhasil diperbarui`);
      }

      showProductLineModal = false;
      onRefresh();
    } catch (err: any) {
      plModalError = err?.message || "Gagal menyimpan lini produk";
    } finally {
      isActionLoading = false;
    }
  }

  async function handleDeleteProductLine(id: string, name: string) {
    const ok = await confirmDialog({
      title: "Hapus Lini Produk",
      message: `Apakah Anda yakin ingin menghapus lini produk "${name}"? Data yang sudah dihapus tidak dapat dikembalikan.`,
      variant: "danger",
      confirmText: "Hapus",
      cancelText: "Batal",
    });
    if (!ok) return;

    try {
      await deleteProductLine(id);
      showToast(`Lini produk ${name} berhasil dihapus`);
      onRefresh();
    } catch (err: any) {
      showToast(err?.message || "Gagal menghapus lini produk", true);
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
        class="w-10 h-10 rounded-2xl bg-teal-50 dark:bg-teal-950/40 text-teal-700 dark:text-teal-400 border border-teal-200/70 dark:border-teal-800/60 flex items-center justify-center shrink-0"
      >
        <Layers class="w-5 h-5" />
      </div>
      <div>
        <h3 class="text-sm font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Master Lini Produk Persediaan
        </h3>
        <p class="text-xs text-[#747775] dark:text-[#c4c7c5] mt-0.5 max-w-2xl">
          Memetakan kelompok barang fisik dan aset ke COA Persediaan, HPP, PPN
          Masukan, Diskon Pembelian, dan Penyusutan Aset.
        </p>
      </div>
    </div>

    <M3Button variant="filled" onclick={openCreateProductLine}>
      <Plus class="w-4 h-4" />
      <span>Tambah Lini Produk</span>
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
        placeholder="Cari kode, nama lini produk, atau kode COA..."
        aria-label="Cari lini produk"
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
          bind:value={filterScope}
          options={scopeFilterOptions}
          placeholder="Semua Lini"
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

  <!-- Full-Width Product Lines Table -->
  <div
    class="bg-white dark:bg-[#1e1f20] rounded-2xl border border-[#e1e5ea] dark:border-[#444746] shadow-xs overflow-hidden"
  >
    {#if productLines.length === 0}
      <div class="p-12 flex flex-col items-center justify-center gap-3 text-center">
        <div
          class="w-12 h-12 rounded-full bg-teal-50 dark:bg-teal-950/40 text-teal-600 dark:text-teal-400 flex items-center justify-center"
        >
          <Layers class="w-6 h-6" />
        </div>
        <div>
          <h4 class="text-sm font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            Belum Ada Lini Produk
          </h4>
          <p class="text-xs text-[#747775] dark:text-[#c4c7c5] mt-1 max-w-sm">
            Tambahkan lini produk untuk memetakan akun persediaan, HPP, pajak
            pembelian, dan penyusutan aset.
          </p>
        </div>
        <M3Button variant="tonal" onclick={openCreateProductLine}>
          <Plus class="w-4 h-4" />
          <span>Tambah Lini Produk</span>
        </M3Button>
      </div>
    {:else if filteredProductLines.length === 0}
      <div class="p-12 flex flex-col items-center justify-center gap-3 text-center">
        <div
          class="w-12 h-12 rounded-full bg-[#f0f4f9] dark:bg-[#282a2c] text-[#747775] dark:text-[#c4c7c5] flex items-center justify-center"
        >
          <Search class="w-6 h-6" />
        </div>
        <div>
          <h4 class="text-sm font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
            Lini Produk Tidak Ditemukan
          </h4>
          <p class="text-xs text-[#747775] dark:text-[#c4c7c5] mt-1 max-w-sm">
            Tidak ada lini produk yang cocok dengan filter atau kata kunci saat ini.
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
              <th scope="col" class="py-3 px-4">Kode & Lini Produk</th>
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Persediaan & HPP</th>
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Pembelian (PPN & Diskon)</th>
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Aset Tetap & Penyusutan</th>
              <th scope="col" class="py-3 px-4 whitespace-nowrap">Status</th>
              <th scope="col" class="py-3 px-4 text-right whitespace-nowrap">Aksi</th>
            </tr>
          </thead>
          <tbody
            class="divide-y divide-[#e1e5ea] dark:divide-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3]"
          >
            {#each filteredProductLines as pl (pl.id)}
              {@const hasAssetCoa = Boolean(
                pl.asset_coa_code ||
                  pl.asset_accumulation_coa_code ||
                  pl.asset_depreciation_expense_coa_code,
              )}
              <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#2b2b2b] transition-colors align-top">
                <!-- Kode & Nama -->
                <td class="py-3 px-4">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-mono font-bold text-teal-700 dark:text-teal-400">
                      {pl.code}
                    </span>
                    {#if hasAssetCoa}
                      <span
                        class="px-1.5 py-0.5 rounded-full text-[10px] font-semibold bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-400 border border-indigo-200 dark:border-indigo-800"
                      >
                        Aset Tetap
                      </span>
                    {/if}
                  </div>
                  <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] mt-0.5">
                    {pl.name}
                  </div>
                </td>

                <!-- Persediaan & HPP -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <div class="flex flex-col gap-1 text-[11px]">
                    <div class="flex items-center justify-between gap-3">
                      <span class="text-[#747775] dark:text-[#c4c7c5]">Persediaan:</span>
                      {#if pl.inventory_coa_code}
                        <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {pl.inventory_coa_code}
                        </span>
                      {:else}
                        <span class="text-[#747775] dark:text-[#8e918f] italic">Belum diatur</span>
                      {/if}
                    </div>
                    <div class="flex items-center justify-between gap-3">
                      <span class="text-[#747775] dark:text-[#c4c7c5]">HPP:</span>
                      {#if pl.cogs_coa_code}
                        <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {pl.cogs_coa_code}
                        </span>
                      {:else}
                        <span class="text-[#747775] dark:text-[#8e918f] italic">Belum diatur</span>
                      {/if}
                    </div>
                  </div>
                </td>

                <!-- Pembelian (PPN & Diskon) -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <div class="flex flex-col gap-1 text-[11px] items-start">
                    {#if pl.purchase_tax_coa_code}
                      <div class="flex items-center gap-2">
                        <span class="text-[#747775] dark:text-[#c4c7c5]">PPN Masukan:</span>
                        <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {pl.purchase_tax_coa_code}
                        </span>
                      </div>
                    {:else}
                      <span
                        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-50 dark:bg-amber-950/40 text-amber-800 dark:text-amber-300 border border-amber-200 dark:border-amber-800 font-medium"
                      >
                        <AlertTriangle class="w-3 h-3 shrink-0" />
                        <span>PPN Masukan: Belum diatur</span>
                      </span>
                    {/if}

                    {#if pl.purchase_discount_coa_code}
                      <div class="flex items-center gap-2">
                        <span class="text-[#747775] dark:text-[#c4c7c5]">Diskon Beli:</span>
                        <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                          {pl.purchase_discount_coa_code}
                        </span>
                      </div>
                    {/if}
                  </div>
                </td>

                <!-- Aset Tetap & Penyusutan -->
                <td class="py-3 px-4 whitespace-nowrap">
                  {#if hasAssetCoa}
                    <div class="flex flex-col gap-1 text-[11px]">
                      {#if pl.asset_coa_code}
                        <div class="flex items-center justify-between gap-3">
                          <span class="text-[#747775] dark:text-[#c4c7c5]">Aset:</span>
                          <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                            {pl.asset_coa_code}
                          </span>
                        </div>
                      {/if}
                      {#if pl.asset_accumulation_coa_code}
                        <div class="flex items-center justify-between gap-3">
                          <span class="text-[#747775] dark:text-[#c4c7c5]">Akumulasi:</span>
                          <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                            {pl.asset_accumulation_coa_code}
                          </span>
                        </div>
                      {/if}
                      {#if pl.asset_depreciation_expense_coa_code}
                        <div class="flex items-center justify-between gap-3">
                          <span class="text-[#747775] dark:text-[#c4c7c5]">Beban Susut:</span>
                          <span class="font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
                            {pl.asset_depreciation_expense_coa_code}
                          </span>
                        </div>
                      {/if}
                    </div>
                  {:else}
                    <span class="text-[#747775] dark:text-[#8e918f]">—</span>
                  {/if}
                </td>

                <!-- Status -->
                <td class="py-3 px-4 whitespace-nowrap">
                  {#if pl.is_active}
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

                <!-- Aksi -->
                <td class="py-3 px-4 text-right whitespace-nowrap">
                  <div class="inline-flex items-center gap-1">
                    <button
                      type="button"
                      onclick={() => openEditProductLine(pl)}
                      aria-label={`Edit lini produk ${pl.name}`}
                      title="Edit Lini Produk"
                      class="p-1.5 text-[#444746] dark:text-[#c4c7c5] hover:bg-[#f0f4f9] dark:hover:bg-[#353738] rounded-lg transition-colors cursor-pointer"
                    >
                      <Edit3 class="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      onclick={() => handleDeleteProductLine(pl.id, pl.name)}
                      aria-label={`Hapus lini produk ${pl.name}`}
                      title="Hapus Lini Produk"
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
        Menampilkan <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{filteredProductLines.length}</strong> dari <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{totalCount}</strong> lini produk persediaan.
      </div>
    {/if}
  </div>
</div>

<!-- Modal Tambah / Edit Lini Produk -->
<ProductLineModal
  isOpen={showProductLineModal}
  mode={plModalMode}
  bind:code={plFormCode}
  bind:name={plFormName}
  bind:inventoryCoa={plFormInventoryCoa}
  bind:cogsCoa={plFormCogsCoa}
  bind:purchaseTaxCoa={plFormPurchaseTaxCoa}
  bind:purchaseDiscountCoa={plFormPurchaseDiscountCoa}
  bind:assetCoa={plFormAssetCoa}
  bind:assetAccumulationCoa={plFormAssetAccumulationCoa}
  bind:assetDepreciationExpenseCoa={plFormAssetDepreciationExpenseCoa}
  bind:isActive={plFormIsActive}
  isLoading={isActionLoading}
  errorMsg={plModalError}
  onClose={() => (showProductLineModal = false)}
  onSubmit={handleSaveProductLine}
/>
