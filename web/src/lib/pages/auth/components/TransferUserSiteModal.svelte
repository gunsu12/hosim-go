<script lang="ts">
  import { untrack } from "svelte";
  import {
    ArrowRightLeft,
    AlertTriangle,
    AlertCircle,
    Loader2,
    Building2,
  } from "@lucide/svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import M3Select, { type SelectOption } from "$lib/components/m3/M3Select.svelte";
  import { transferUserSite } from "$lib/api/auth/users";
  import type { UserRecord } from "$lib/types/auth";
  import type { SiteRecord } from "$lib/types/master/site";

  interface Props {
    isOpen: boolean;
    user?: UserRecord | null;
    sites: SiteRecord[];
    onClose: () => void;
    onSuccess: (updated: UserRecord) => void;
  }

  let {
    isOpen = false,
    user = null,
    sites = [],
    onClose = () => {},
    onSuccess = () => {},
  }: Props = $props();

  let targetSiteId = $state("");
  let reason = $state("");
  let isSubmitting = $state(false);
  let errorMessage = $state<string | null>(null);
  let wasOpen = false;

  const targetOptions = $derived<SelectOption[]>(
    sites
      .filter((s) => s.is_active && s.id !== user?.site_id)
      .map((s) => ({
        value: s.id,
        label: `[${s.code}] ${s.name}`,
        description: [s.site_type, s.city].filter(Boolean).join(" • ") || undefined,
      })),
  );

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMessage = null;
        reason = "";
        targetSiteId = targetOptions.length > 0 ? targetOptions[0].value : "";
      });
    }
    wasOpen = open;
  });

  async function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    if (!user) return;
    errorMessage = null;

    if (!targetSiteId) {
      errorMessage = "Pilih rumah sakit / site tujuan.";
      return;
    }
    if (reason.trim().length < 3) {
      errorMessage = "Alasan perpindahan site wajib diisi minimal 3 karakter.";
      return;
    }

    isSubmitting = true;
    try {
      const updated = await transferUserSite(user.id, {
        target_site_id: targetSiteId,
        reason: reason.trim(),
      });
      onSuccess(updated);
      onClose();
    } catch (err: any) {
      errorMessage =
        err?.message || "Gagal memindahkan pengguna ke site tujuan.";
    } finally {
      isSubmitting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Transfer Site Pengguna"
  subtitle={user ? `${user.name} (@${user.username})` : ""}
  icon={ArrowRightLeft}
  size="lg"
  onsubmit={handleSubmit}
  {onClose}
>
  {#if errorMessage}
    <div
      class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2.5 text-xs"
    >
      <AlertCircle class="w-4 h-4 shrink-0 mt-0.5" />
      <span>{errorMessage}</span>
    </div>
  {/if}

  <div
    class="p-3.5 rounded-2xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-amber-800 dark:text-amber-200 flex items-start gap-2.5 text-xs"
  >
    <AlertTriangle class="w-4 h-4 shrink-0 mt-0.5" />
    <div class="space-y-1">
      <p class="font-bold">Dampak Perpindahan Site Atomik:</p>
      <ul class="list-disc pl-4 space-y-0.5">
        <li>Seluruh sesi &amp; refresh token aktif pengguna akan <strong>dicabut seketika</strong>.</li>
        <li>Tautan <strong>tenaga medis (practitioner)</strong> lama akan dilepas karena data praktisi &amp; SIP terisolasi per RS.</li>
        <li>Riwayat audit di site asal tetap tersimpan utuh dan mutasi ini dicatat sebagai <code>USER_SITE_TRANSFERRED</code>.</li>
      </ul>
    </div>
  </div>

  <div
    class="flex items-center justify-between p-3 rounded-xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] text-xs"
  >
    <span class="text-[#747775] dark:text-[#8e918f] font-medium">Site Saat Ini</span>
    <span class="inline-flex items-center gap-1.5 font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">
      <Building2 class="w-3.5 h-3.5 text-[#0b57d0] dark:text-[#a8c7fa]" />
      {#if user?.site_code}
        <span class="font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa]">{user.site_code}</span>
        <span>{user.site_name || ""}</span>
      {:else}
        <span class="italic text-[#747775] dark:text-[#8e918f]">Belum ditugaskan</span>
      {/if}
    </span>
  </div>

  <div>
    <M3Select
      id="transfer-target-site"
      label="Site / Rumah Sakit Tujuan"
      required
      bind:value={targetSiteId}
      options={targetOptions}
      placeholder={targetOptions.length === 0
        ? "Tidak ada site aktif tujuan lain"
        : "Pilih site tujuan..."}
    />
  </div>

  <div>
    <label
      for="transfer-reason"
      class="block font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] text-xs mb-1"
    >
      Alasan Perpindahan / Mutasi <span class="text-rose-500">*</span>
    </label>
    <textarea
      id="transfer-reason"
      rows="3"
      bind:value={reason}
      required
      placeholder="Contoh: Mutasi SK Direksi No. 123/2026 ke RSIA cabang..."
      class="w-full px-3.5 py-2.5 rounded-xl bg-[#f0f4f9] dark:bg-[#28292a] border border-transparent focus:border-[#0b57d0] dark:focus:border-[#a8c7fa] focus:bg-white dark:focus:bg-[#1e1f20] text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] focus:outline-hidden transition-all"
    ></textarea>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSubmitting}>
      <span>Batal</span>
    </M3Button>
    <M3Button
      variant="filled"
      type="submit"
      disabled={isSubmitting || targetOptions.length === 0}
    >
      {#if isSubmitting}
        <Loader2 class="w-4 h-4 mr-1.5 animate-spin" />
        <span>Memindahkan...</span>
      {:else}
        <ArrowRightLeft class="w-4 h-4 mr-1.5" />
        <span>Transfer Site</span>
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
