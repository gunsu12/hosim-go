<script lang="ts">
  import { untrack } from "svelte";
  import { Building2, CheckCircle2, AlertCircle, Loader2 } from "@lucide/svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3Select, { type SelectOption } from "$lib/components/m3/M3Select.svelte";
  import M3ToggleCard from "$lib/components/m3/M3ToggleCard.svelte";
  import { createSite, updateSite } from "$lib/api/organization/sites";
  import type {
    SiteRecord,
    SiteType,
    HospitalClass,
    CreateSiteDTO,
    UpdateSiteDTO,
  } from "$lib/types/master/site";

  interface Props {
    isOpen: boolean;
    mode: "create" | "edit";
    site?: SiteRecord | null;
    onClose: () => void;
    onSuccess: (saved: SiteRecord) => void;
  }

  let {
    isOpen = false,
    mode = "create",
    site = null,
    onClose = () => {},
    onSuccess = () => {},
  }: Props = $props();

  const siteTypeOptions: SelectOption[] = [
    { value: "RSU", label: "Rumah Sakit Umum (RSU)" },
    { value: "RSIA", label: "Rumah Sakit Ibu & Anak (RSIA)" },
    { value: "RSK", label: "Rumah Sakit Khusus (RSK)" },
    { value: "KLINIK", label: "Klinik / Pratama / Utama" },
  ];

  const hospitalClassOptions: SelectOption[] = [
    { value: "A", label: "Kelas A" },
    { value: "B", label: "Kelas B" },
    { value: "C", label: "Kelas C" },
    { value: "D", label: "Kelas D" },
    { value: "NON_KELAS", label: "Non-Kelas" },
  ];

  const timezoneOptions: SelectOption[] = [
    { value: "Asia/Jakarta", label: "WIB — Asia/Jakarta (UTC+7)" },
    { value: "Asia/Makassar", label: "WITA — Asia/Makassar (UTC+8)" },
    { value: "Asia/Jayapura", label: "WIT — Asia/Jayapura (UTC+9)" },
  ];

  let code = $state("");
  let name = $state("");
  let siteType = $state<SiteType>("RSU");
  let hospitalClass = $state<HospitalClass>("C");
  let timezone = $state("Asia/Jakarta");
  let kemenkesCode = $state("");
  let bpjsPpkCode = $state("");
  let ihsOrganizationId = $state("");
  let npwp = $state("");
  let city = $state("");
  let province = $state("");
  let phone = $state("");
  let email = $state("");
  let address = $state("");
  let isDefault = $state(false);
  let isActive = $state(true);

  let isSubmitting = $state(false);
  let errorMessage = $state<string | null>(null);
  let wasOpen = false;

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMessage = null;
        if (mode === "edit" && site) {
          code = site.code;
          name = site.name;
          siteType = site.site_type;
          hospitalClass = site.hospital_class;
          timezone = site.timezone || "Asia/Jakarta";
          kemenkesCode = site.kemenkes_code || "";
          bpjsPpkCode = site.bpjs_ppk_code || "";
          ihsOrganizationId = site.ihs_organization_id || "";
          npwp = site.npwp || "";
          city = site.city || "";
          province = site.province || "";
          phone = site.phone || "";
          email = site.email || "";
          address = site.address || "";
          isDefault = Boolean(site.is_default);
          isActive = Boolean(site.is_active);
        } else {
          code = "";
          name = "";
          siteType = "RSU";
          hospitalClass = "C";
          timezone = "Asia/Jakarta";
          kemenkesCode = "";
          bpjsPpkCode = "";
          ihsOrganizationId = "";
          npwp = "";
          city = "";
          province = "";
          phone = "";
          email = "";
          address = "";
          isDefault = false;
          isActive = true;
        }
      });
    }
    wasOpen = open;
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    errorMessage = null;

    const cleanCode = code.trim().toUpperCase();
    if (!/^[A-Z0-9]{4}$/.test(cleanCode)) {
      errorMessage =
        "Kode site harus tepat 4 karakter huruf kapital atau angka (contoh: RS01, RSIA).";
      return;
    }
    if (!name.trim()) {
      errorMessage = "Nama rumah sakit / site wajib diisi.";
      return;
    }

    const payload: CreateSiteDTO | UpdateSiteDTO = {
      code: cleanCode,
      name: name.trim(),
      site_type: siteType,
      hospital_class: hospitalClass,
      timezone,
      kemenkes_code: kemenkesCode.trim() || undefined,
      bpjs_ppk_code: bpjsPpkCode.trim() || undefined,
      ihs_organization_id: ihsOrganizationId.trim() || undefined,
      npwp: npwp.trim() || undefined,
      city: city.trim() || undefined,
      province: province.trim() || undefined,
      phone: phone.trim() || undefined,
      email: email.trim() || undefined,
      address: address.trim() || undefined,
      is_default: isDefault,
      is_active: isActive,
    };

    isSubmitting = true;
    try {
      const saved =
        mode === "edit" && site
          ? await updateSite(site.id, payload)
          : await createSite(payload);
      onSuccess(saved);
      onClose();
    } catch (err: any) {
      errorMessage = err?.message || "Gagal menyimpan data site / rumah sakit.";
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title={mode === "create"
    ? "Tambah Rumah Sakit / Site Baru"
    : "Ubah Profil Rumah Sakit / Site"}
  subtitle={mode === "create"
    ? "Auto-provisioning atomik: Virtual Transit Storage, penjamin default immutable, dan sequence No. RM."
    : `${site?.code || "-"} — ${site?.name || ""}`}
  icon={Building2}
  size="3xl"
  onsubmit={handleSubmit}
  {onClose}
>
  {#if errorMessage}
    <div
      class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2.5 text-xs"
    >
      <AlertCircle
        class="w-4 h-4 shrink-0 text-rose-600 dark:text-rose-400 mt-0.5"
      />
      <div>
        <span class="font-bold">Gagal: </span>
        <span>{errorMessage}</span>
      </div>
    </div>
  {/if}

  <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
    <div>
      <label
        for="site-form-code"
        class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
      >
        Kode Site (4 Karakter) <span class="text-rose-500">*</span>
      </label>
      <input
        id="site-form-code"
        type="text"
        maxlength="4"
        value={code}
        oninput={(e) => (code = e.currentTarget.value.toUpperCase().replace(/[^A-Z0-9]/g, ""))}
        placeholder="RS02"
        required
        class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono uppercase font-bold tracking-wider text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
      />
      <p class="text-[11px] text-[#747775] dark:text-[#8e918f] mt-1">
        Tepat 4 karakter [A-Z0-9]. Terkunci setelah site memiliki transaksi.
      </p>
    </div>

    <div>
      <label
        for="site-form-name"
        class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
      >
        Nama Rumah Sakit / Site <span class="text-rose-500">*</span>
      </label>
      <input
        id="site-form-name"
        type="text"
        maxlength="150"
        bind:value={name}
        placeholder="RSIA Harapan Bunda"
        required
        class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
      />
    </div>

    <div>
      <M3Select
        id="site-form-type"
        label="Tipe Fasilitas"
        required
        bind:value={siteType}
        options={siteTypeOptions}
      />
    </div>

    <div>
      <M3Select
        id="site-form-class"
        label="Kelas Rumah Sakit"
        required
        bind:value={hospitalClass}
        options={hospitalClassOptions}
      />
    </div>

    <div class="sm:col-span-2">
      <M3Select
        id="site-form-tz"
        label="Zona Waktu Bisnis"
        required
        bind:value={timezone}
        options={timezoneOptions}
      />
    </div>
  </div>

  <!-- Identitas Publik Kemenkes / BPJS / SATUSEHAT -->
  <div class="pt-2 border-t border-[#e1e5ea] dark:border-[#353738] space-y-3">
    <h4
      class="text-[11px] font-bold text-[#444746] dark:text-[#c4c7c5] uppercase tracking-wider"
    >
      Identifier Publik Regulasi (Opsional — Bukan Secret API)
    </h4>
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <div>
        <label
          for="site-form-kemenkes"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Kode RS Kemenkes
        </label>
        <input
          id="site-form-kemenkes"
          type="text"
          bind:value={kemenkesCode}
          placeholder="3171001"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label
          for="site-form-bpjs"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Kode PPK BPJS
        </label>
        <input
          id="site-form-bpjs"
          type="text"
          bind:value={bpjsPpkCode}
          placeholder="0112R001"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label
          for="site-form-ihs"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          SATUSEHAT Organization ID
        </label>
        <input
          id="site-form-ihs"
          type="text"
          bind:value={ihsOrganizationId}
          placeholder="UUID Organization SATUSEHAT"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label
          for="site-form-npwp"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          NPWP Cabang
        </label>
        <input
          id="site-form-npwp"
          type="text"
          bind:value={npwp}
          placeholder="00.000.000.0-000.000"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-mono font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>
    </div>
  </div>

  <!-- Alamat & Kontak -->
  <div class="pt-2 border-t border-[#e1e5ea] dark:border-[#353738] space-y-3">
    <h4
      class="text-[11px] font-bold text-[#444746] dark:text-[#c4c7c5] uppercase tracking-wider"
    >
      Alamat &amp; Kontak Operasional
    </h4>
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <div>
        <label
          for="site-form-city"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Kota / Kabupaten
        </label>
        <input
          id="site-form-city"
          type="text"
          bind:value={city}
          placeholder="Jakarta Selatan"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label
          for="site-form-province"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Provinsi
        </label>
        <input
          id="site-form-province"
          type="text"
          bind:value={province}
          placeholder="DKI Jakarta"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label
          for="site-form-phone"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Nomor Telepon
        </label>
        <input
          id="site-form-phone"
          type="text"
          bind:value={phone}
          placeholder="021-5551234"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div>
        <label
          for="site-form-email"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Email Operasional
        </label>
        <input
          id="site-form-email"
          type="email"
          bind:value={email}
          placeholder="info@rsia.hosim.local"
          class="w-full h-10 px-3.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        />
      </div>

      <div class="sm:col-span-2">
        <label
          for="site-form-address"
          class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
        >
          Alamat Lengkap
        </label>
        <textarea
          id="site-form-address"
          rows="2"
          bind:value={address}
          placeholder="Jl. Kesehatan No. 12..."
          class="w-full px-3.5 py-2.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
        ></textarea>
      </div>
    </div>
  </div>

  <!-- Status -->
  <div class="pt-2 border-t border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 sm:grid-cols-2 gap-3">
    <M3ToggleCard
      title="Status Site Aktif"
      description="Nonaktifkan untuk memblokir login dan transaksi baru staf non-ADMIN di site ini."
      bind:checked={isActive}
      colorVariant="emerald"
    />
    <M3ToggleCard
      title="Jadikan Site Default"
      description="Maksimal 1 site aktif yang menjadi default fallback untuk ADMIN."
      bind:checked={isDefault}
      colorVariant="primary"
    />
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>
      <span>Batal</span>
    </M3Button>
    <M3Button variant="filled" type="submit" disabled={isSubmitting}>
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 mr-1.5 animate-spin" />
        <span>Menyimpan...</span>
      {:else}
        <CheckCircle2 class="w-4 h-4 mr-1.5" />
        <span>{mode === "create" ? "Tambah Site" : "Simpan Perubahan"}</span>
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
