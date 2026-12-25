<script lang="ts">
  import { untrack } from "svelte";
  import {
    Copy,
    BookOpen,
    Tags,
    Layers,
    Package,
    ReceiptText,
    Info,
    AlertCircle,
    Loader2,
  } from "@lucide/svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import M3Select from "$lib/components/m3/M3Select.svelte";
  import M3ToggleCard from "$lib/components/m3/M3ToggleCard.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import { cloneSiteSetup } from "$lib/api/organization/sites";
  import type { SiteRecord, CloneSetupResult } from "$lib/types/master/site";

  interface Props {
    isOpen: boolean;
    targetSite?: SiteRecord | null;
    allSites?: SiteRecord[];
    onClose: () => void;
    onSuccess: (result: CloneSetupResult) => void;
  }

  let {
    isOpen = false,
    targetSite = null,
    allSites = [],
    onClose = () => {},
    onSuccess = () => {},
  }: Props = $props();

  let sourceSiteId = $state("");
  let cloneCOA = $state(true);
  let cloneItemCategories = $state(true);
  let cloneProductLines = $state(true);
  let cloneTariffComponents = $state(true);
  let cloneItems = $state(false);
  let isSubmitting = $state(false);
  let errorMessage = $state<string | null>(null);
  let wasOpen = false;

  const sourceOptions = $derived(
    allSites
      .filter((s) => !targetSite || s.id !== targetSite.id)
      .map((s) => ({
        value: s.id,
        label: `${s.code} — ${s.name}`,
        description: s.is_default ? "Site Default" : `${s.site_type} • Kelas ${s.hospital_class}`,
        badge: s.is_active ? "Aktif" : "Nonaktif",
      }))
  );

  const hasAnySelection = $derived(
    cloneCOA || cloneItemCategories || cloneProductLines || cloneTariffComponents || cloneItems
  );

  const canSubmit = $derived(
    Boolean(targetSite && targetSite.is_active && sourceSiteId && hasAnySelection && !isSubmitting)
  );

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        const candidates = allSites.filter((s) => !targetSite || s.id !== targetSite.id);
        const preferred = candidates.find((s) => s.is_default) ?? candidates[0];
        sourceSiteId = preferred?.id ?? "";
        cloneCOA = true;
        cloneItemCategories = true;
        cloneProductLines = true;
        cloneTariffComponents = true;
        cloneItems = false;
        errorMessage = null;
      });
    }
    wasOpen = open;
  });

  async function handleSubmit() {
    if (!targetSite || !canSubmit) return;
    isSubmitting = true;
    errorMessage = null;
    try {
      const result = await cloneSiteSetup(targetSite.id, {
        source_site_id: sourceSiteId,
        clone_coa: cloneCOA,
        clone_item_categories: cloneItemCategories,
        clone_product_lines: cloneProductLines,
        clone_items: cloneItems,
        clone_tariff_components: cloneTariffComponents,
      });
      onSuccess(result);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal menyalin master setup antar-site.";
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Clone Setup Antar-Site"
  subtitle={targetSite ? `Tujuan: ${targetSite.code} — ${targetSite.name}` : ""}
  icon={Copy}
  iconClass="bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#0b57d0]/25 dark:text-[#a8c7fa]"
  size="lg"
  {onClose}
>
  <div class="flex flex-col gap-4">
    <M3Select
      label="Site Sumber (Acuan)"
      bind:value={sourceSiteId}
      options={sourceOptions}
      placeholder="Pilih rumah sakit sumber..."
      searchable={sourceOptions.length > 5}
      required
      helperText="Data yang kodenya sudah ada di site tujuan akan dilewati (idempoten, tanpa overwrite)."
    />

    <div class="flex flex-col gap-2.5">
      <p class="text-[11px] font-semibold uppercase tracking-wider text-[#444746] dark:text-[#c4c7c5]">
        Pilih Master Setup yang Disalin
      </p>

      <M3ToggleCard
        title="Bagan Akun (Chart of Accounts)"
        description="Menyalin struktur hierarki COA Level 1 sampai daun dengan remap parent_id. Saldo dan jurnal tidak disalin."
        icon={BookOpen}
        bind:checked={cloneCOA}
      />

      <M3ToggleCard
        title="Kategori Item"
        description="Menyalin kategori item beserta validasi referensi COA pendapatan/diskon/pajak di site tujuan."
        icon={Tags}
        bind:checked={cloneItemCategories}
      />

      <M3ToggleCard
        title="Lini Produk Persediaan"
        description="Menyalin lini produk beserta validasi seluruh kode COA persediaan, HPP, dan aset tetap (harus postable)."
        icon={Layers}
        bind:checked={cloneProductLines}
      />

      <M3ToggleCard
        title="Komponen Tarif"
        description="Menyalin master komponen tarif dan memvalidasi mapping COA default terhadap COA site tujuan."
        icon={ReceiptText}
        bind:checked={cloneTariffComponents}
      />

      <M3ToggleCard
        title="Katalog Item (Opsional)"
        description="Menyalin master item beserta detail obat/BMHP/aset/tarif dan multi-satuan dengan remap kategori & lini produk."
        icon={Package}
        colorVariant="amber"
        bind:checked={cloneItems}
      />
    </div>

    {#if cloneItems && (!cloneItemCategories || !cloneProductLines)}
      <div
        class="p-3 rounded-xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-amber-800 dark:text-amber-200 flex items-start gap-2 text-[11px]"
      >
        <Info class="w-4 h-4 shrink-0 mt-0.5" />
        <span>
          Pastikan seluruh <strong>Kategori Item</strong> dan <strong>Lini Produk</strong> yang direferensikan item sumber sudah tersedia di site tujuan, atau aktifkan toggle-nya di atas agar proses tidak gagal.
        </span>
      </div>
    {/if}

    <div
      class="p-3 rounded-xl bg-[#f0f4f9] dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-[#444746] dark:text-[#c4c7c5] flex items-start gap-2 text-[11px]"
    >
      <Info class="w-4 h-4 shrink-0 mt-0.5 text-[#0b57d0] dark:text-[#a8c7fa]" />
      <span>
        Seluruh proses berjalan atomik dalam 1 transaksi database (aman dari klik ganda dengan advisory lock). Jika terjadi kesalahan validasi COA atau referensi, seluruh perubahan akan dibatalkan otomatis.
      </span>
    </div>

    {#if errorMessage}
      <div
        class="p-3 rounded-xl bg-rose-50 dark:bg-rose-950/50 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-200 flex items-start gap-2 text-xs"
      >
        <AlertCircle class="w-4 h-4 shrink-0 mt-0.5 text-rose-600 dark:text-rose-400" />
        <span>{errorMessage}</span>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <div class="flex items-center justify-end gap-2">
      <M3Button variant="outlined" onclick={onClose} disabled={isSubmitting}>
        Batal
      </M3Button>
      <M3Button variant="filled" onclick={handleSubmit} disabled={!canSubmit}>
        {#if isSubmitting}
          <Loader2 class="w-4 h-4 mr-1.5 animate-spin" />
          <span>Menyalin Setup...</span>
        {:else}
          <Copy class="w-4 h-4 mr-1.5" />
          <span>Jalankan Clone Setup</span>
        {/if}
      </M3Button>
    </div>
  {/snippet}
</M3Modal>
