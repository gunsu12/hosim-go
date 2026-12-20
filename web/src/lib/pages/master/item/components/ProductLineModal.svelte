<script lang="ts">
  import { untrack } from "svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3ToggleCard from "$lib/components/m3/M3ToggleCard.svelte";
  import CoaLookupInput from "$lib/components/CoaLookupInput.svelte";

  interface Props {
    isOpen: boolean;
    mode: "CREATE" | "EDIT";
    code: string;
    name: string;
    inventoryCoa: string;
    cogsCoa: string;
    purchaseTaxCoa: string;
    purchaseDiscountCoa: string;
    assetCoa: string;
    assetAccumulationCoa: string;
    assetDepreciationExpenseCoa: string;
    isActive: boolean;
    isLoading: boolean;
    errorMsg?: string;
    onClose: () => void;
    onSubmit: () => void;
  }

  let {
    isOpen,
    mode,
    code = $bindable(""),
    name = $bindable(""),
    inventoryCoa = $bindable(""),
    cogsCoa = $bindable(""),
    purchaseTaxCoa = $bindable(""),
    purchaseDiscountCoa = $bindable(""),
    assetCoa = $bindable(""),
    assetAccumulationCoa = $bindable(""),
    assetDepreciationExpenseCoa = $bindable(""),
    isActive = $bindable(true),
    isLoading,
    errorMsg = "",
    onClose,
    onSubmit,
  }: Props = $props();

  let showAssetCoa = $state(false);
  let wasOpen = false;

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        showAssetCoa = Boolean(
          assetCoa || assetAccumulationCoa || assetDepreciationExpenseCoa,
        );
      });
    }
    wasOpen = open;
  });
</script>

<M3Modal
  {isOpen}
  title={mode === "CREATE"
    ? "Tambah Lini Produk Persediaan Baru"
    : "Edit Lini Produk Persediaan"}
  size="2xl"
  onsubmit={(e) => {
    e.preventDefault();
    onSubmit();
  }}
  {onClose}
>
  <div class="flex flex-col gap-4 text-xs pb-4">
    {#if errorMsg}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2.5 text-xs">
        <span class="font-bold">Gagal:</span>
        <span>{errorMsg}</span>
      </div>
    {/if}

    <!-- Identitas Lini Produk -->
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
      <div>
        <label for="pl-code" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Kode Lini Produk *
        </label>
        <input
          id="pl-code"
          type="text"
          bind:value={code}
          placeholder="Contoh: PL-OBAT-FARMASI"
          required
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3] font-mono text-xs focus:border-[#0b57d0] focus:outline-none"
        />
      </div>

      <div>
        <label for="pl-name" class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1">
          Nama Lini Produk *
        </label>
        <input
          id="pl-name"
          type="text"
          bind:value={name}
          placeholder="Contoh: Persediaan Obat Paten Farmasi"
          required
          class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3] text-xs focus:border-[#0b57d0] focus:outline-none"
        />
      </div>
    </div>

    <!-- Pemetaan COA Persediaan & Pembelian -->
    <div class="space-y-3 pt-1 border-t border-[#e1e5ea] dark:border-[#444746]">
      <div>
        <h4 class="text-xs font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">
          Pemetaan COA Persediaan & Pembelian
        </h4>
        <p class="text-[11px] text-[#747775] dark:text-[#c4c7c5]">
          Digunakan untuk jurnal otomatis penerimaan barang (GRN), faktur pembelian, dan pengeluaran stok.
        </p>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
        <CoaLookupInput
          id="pl-inventory-coa"
          label="COA Akun Persediaan (Aset)"
          bind:value={inventoryCoa}
          placeholder="Cari akun persediaan (113x/114x)..."
          preferredType="ASSET"
          allowManual={false}
          helperText="Akun neraca aset untuk mutasi dan saldo stok fisik gudang/depo."
        />

        <CoaLookupInput
          id="pl-cogs-coa"
          label="COA Akun Beban Pokok (HPP)"
          bind:value={cogsCoa}
          placeholder="Cari akun beban pokok / HPP (5xx)..."
          preferredType="EXPENSE"
          allowManual={false}
          helperText="Akun laba/rugi yang didebit saat stok dikeluarkan/terjual."
        />

        <CoaLookupInput
          id="pl-purchase-tax-coa"
          label="COA PPN Masukan (Pembelian)"
          bind:value={purchaseTaxCoa}
          placeholder="Cari akun PPN Masukan (115x)..."
          preferredType="ASSET"
          allowManual={false}
          helperText="Wajib diisi bila PPN tidak dikapitalisasi ke HPP (RS PKP)."
        />

        <CoaLookupInput
          id="pl-purchase-discount-coa"
          label="COA Diskon Pembelian"
          bind:value={purchaseDiscountCoa}
          placeholder="Cari akun diskon pembelian..."
          preferredType="EXPENSE"
          allowManual={false}
          helperText="Akun potongan/diskon pembelian bila ada diskon faktur."
        />
      </div>
    </div>

    <!-- Pemetaan COA Aset Tetap (Opsional) -->
    <details
      bind:open={showAssetCoa}
      class="rounded-xl border border-[#e1e5ea] dark:border-[#444746] bg-[#f8fafd]/60 dark:bg-[#282a2c]/40 px-3.5 py-2.5"
    >
      <summary class="cursor-pointer font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] select-none">
        Pemetaan COA Aset Tetap (Opsional — untuk Barang Modal/Alkes)
      </summary>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5 pt-3">
        <CoaLookupInput
          id="pl-asset-coa"
          label="COA Aset Tetap"
          bind:value={assetCoa}
          placeholder="Cari akun aset tetap (12xx)..."
          preferredType="ASSET"
          allowManual={false}
          helperText="Akun perolehan aset tetap/peralatan medis & non-medis."
        />

        <CoaLookupInput
          id="pl-asset-accum-coa"
          label="COA Akumulasi Penyusutan"
          bind:value={assetAccumulationCoa}
          placeholder="Cari akun akumulasi penyusutan..."
          preferredType="ASSET"
          allowManual={false}
          helperText="Akun kontra-aset untuk akumulasi penyusutan aset tetap."
        />

        <div class="sm:col-span-2">
          <CoaLookupInput
            id="pl-asset-depr-coa"
            label="COA Beban Penyusutan"
            bind:value={assetDepreciationExpenseCoa}
            placeholder="Cari akun beban penyusutan..."
            preferredType="EXPENSE"
            allowManual={false}
            helperText="Akun beban penyusutan periodik aset tetap."
          />
        </div>
      </div>
    </details>

    {#if mode === "EDIT"}
      <div class="pt-1">
        <M3ToggleCard
          title="Status Lini Produk Aktif"
          description="Lini produk aktif dapat dipilih untuk item persediaan baru"
          bind:checked={isActive}
        />
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <M3Button variant="text" type="button" onclick={onClose} disabled={isLoading}>
      Batal
    </M3Button>
    <M3Button variant="filled" type="submit" disabled={isLoading}>
      <span>{mode === "CREATE" ? "Simpan Lini Produk" : "Perbarui Lini Produk"}</span>
    </M3Button>
  {/snippet}
</M3Modal>
