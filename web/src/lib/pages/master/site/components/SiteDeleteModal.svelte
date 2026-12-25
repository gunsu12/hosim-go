<script lang="ts">
  import { untrack } from "svelte";
  import { Trash2, ShieldAlert, AlertCircle, Loader2 } from "@lucide/svelte";
  import M3Modal from "$lib/components/m3/M3Modal.svelte";
  import M3Button from "$lib/components/m3/M3Button.svelte";
  import { deleteSite } from "$lib/api/organization/sites";
  import type { SiteRecord } from "$lib/types/master/site";

  interface Props {
    isOpen: boolean;
    site?: SiteRecord | null;
    onClose: () => void;
    onSuccess: () => void;
  }

  let {
    isOpen = false,
    site = null,
    onClose = () => {},
    onSuccess = () => {},
  }: Props = $props();

  let isDeleting = $state(false);
  let errorMessage = $state<string | null>(null);
  let wasOpen = false;

  const isProtected = $derived(Boolean(site?.is_default));

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMessage = null;
      });
    }
    wasOpen = open;
  });

  async function handleDelete() {
    if (!site || isProtected) return;
    isDeleting = true;
    errorMessage = null;
    try {
      await deleteSite(site.id);
      onSuccess();
      onClose();
    } catch (err: any) {
      errorMessage =
        err?.message || "Gagal menghapus rumah sakit / site.";
    } finally {
      isDeleting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Hapus Rumah Sakit / Site"
  subtitle={site ? `${site.code} — ${site.name}` : ""}
  icon={Trash2}
  iconClass="bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400"
  size="md"
  {onClose}
>
  {#if isProtected}
    <div
      class="p-3.5 rounded-2xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-amber-800 dark:text-amber-300 flex items-start gap-2.5 text-xs"
    >
      <ShieldAlert class="w-4 h-4 shrink-0 mt-0.5" />
      <div>
        <p class="font-bold">Site Default Dilindungi</p>
        <p class="mt-0.5">
          Site dengan status <strong>default</strong> tidak dapat dihapus. Pindahkan status default ke site aktif lain terlebih dahulu jika memang diperlukan.
        </p>
      </div>
    </div>
  {:else}
    <p class="text-xs text-[#444746] dark:text-[#c4c7c5] leading-relaxed">
      Apakah Anda yakin ingin menghapus (soft-delete) site
      <strong class="font-mono text-[#1f1f1f] dark:text-[#e3e3e3]">{site?.code}</strong>
      — <strong class="text-[#1f1f1f] dark:text-[#e3e3e3]">{site?.name}</strong>?
      Penghapusan akan ditolak jika site masih memiliki departemen, unit layanan, storage non-virtual, pasien, tenaga medis, atau akun pengguna aktif.
    </p>
  {/if}

  {#if errorMessage}
    <div
      class="mt-3 p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-700 dark:text-rose-300 flex items-start gap-2 text-xs"
    >
      <AlertCircle class="w-4 h-4 shrink-0 mt-0.5" />
      <span>{errorMessage}</span>
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isDeleting}>
      <span>Batal</span>
    </M3Button>
    <M3Button
      variant="filled"
      onclick={handleDelete}
      disabled={isDeleting || isProtected}
      class="!bg-rose-600 hover:!bg-rose-700 !text-white"
    >
      {#if isDeleting}
        <Loader2 class="w-4 h-4 mr-1.5 animate-spin" />
        <span>Menghapus...</span>
      {:else}
        <Trash2 class="w-4 h-4 mr-1.5" />
        <span>Hapus Site</span>
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
