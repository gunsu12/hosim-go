<script lang="ts">
  import { untrack } from 'svelte';
  import { Trash2, AlertCircle, ShieldAlert, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import { deleteStorage } from '$lib/api/organization';
  import type { MasterStorageRecord, StorageType } from '$lib/types/master/storage';

  interface Props {
    isOpen: boolean;
    storage?: MasterStorageRecord | null;
    isVirtualProtected?: boolean;
    onClose: () => void;
    onSuccess: () => void;
  }

  let {
    isOpen = false,
    storage = null,
    isVirtualProtected = false,
    onClose = () => {},
    onSuccess = () => {},
  }: Props = $props();

  const isProtected = $derived(
    Boolean(isVirtualProtected || storage?.is_virtual_storage || storage?.storage_type === 'virtual')
  );

  const TYPE_LABELS: Record<StorageType, string> = {
    central: 'Gudang Utama',
    depo: 'Depo Pelayanan',
    cabinet: 'Lemari / Troli',
    virtual: 'Virtual Transit',
  };

  let isDeleting = $state(false);
  let errorMessage = $state<string | null>(null);

  // Guard non-$state sesuai web/AGENTS.md §5.1
  let wasOpen = false;

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        errorMessage = null;
        isDeleting = false;
      });
    }
    wasOpen = open;
  });

  async function handleDelete() {
    if (!storage || isProtected) return;

    isDeleting = true;
    errorMessage = null;

    try {
      await deleteStorage(storage.id);
      onSuccess();
      onClose();
    } catch (err: any) {
      errorMessage =
        err?.message ||
        'Gagal menghapus lokasi gudang/depo. Pastikan tidak memiliki sub-storage, unit layanan tertaut, atau saldo stok aktif.';
    } finally {
      isDeleting = false;
    }
  }
</script>

<M3Modal
  {isOpen}
  title="Hapus Gudang / Depo?"
  subtitle="Konfirmasi penghapusan data master lokasi penyimpanan"
  icon={Trash2}
  iconClass="bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400"
  size="md"
  {onClose}
>
  {#if storage}
    <div class="space-y-4 text-xs">
      {#if errorMessage}
        <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/60 border border-rose-300 dark:border-rose-800 text-rose-800 dark:text-rose-200 flex items-start gap-2.5">
          <AlertCircle class="w-4 h-4 text-rose-600 dark:text-rose-400 shrink-0 mt-0.5" />
          <span class="font-medium leading-relaxed">{errorMessage}</span>
        </div>
      {/if}

      {#if isProtected}
        <div class="p-3.5 rounded-2xl bg-amber-50 dark:bg-amber-950/50 border border-amber-300 dark:border-amber-800 text-amber-900 dark:text-amber-200 flex items-start gap-2.5">
          <ShieldAlert class="w-4 h-4 text-amber-600 dark:text-amber-400 shrink-0 mt-0.5" />
          <span class="font-medium leading-relaxed">
            Lokasi ini memiliki flag <strong>is_virtual_storage = true</strong> (Lokasi Virtual) sehingga dilindungi sistem dan tidak dapat dihapus.
          </span>
        </div>
      {/if}

      <p class="text-[#444746] dark:text-[#c4c7c5] leading-relaxed">
        Apakah Anda yakin ingin menghapus lokasi gudang/depo berikut?
      </p>

      <div class="p-3.5 rounded-2xl bg-[#f0f4f9] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] space-y-1.5">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{storage.name}</span>
          <span class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[#e8f0fe] dark:bg-[#1e2738] text-[#0b57d0] dark:text-[#a8c7fa]">
            {TYPE_LABELS[storage.storage_type] ?? storage.storage_type}
          </span>
        </div>
        <p class="text-[11px] text-[#444746] dark:text-[#c4c7c5]">
          Lokasi: <strong>{storage.location}</strong>
        </p>
        {#if storage.storage_parent_name}
          <p class="text-[11px] text-[#444746] dark:text-[#c4c7c5]">
            Induk: <strong>{storage.storage_parent_name}</strong>
          </p>
        {/if}
        {#if storage.departement_name}
          <p class="text-[11px] text-[#444746] dark:text-[#c4c7c5]">
            Departemen: <strong>{storage.departement_name}</strong>
          </p>
        {/if}
      </div>

      {#if !isProtected}
        <div class="p-3 rounded-xl bg-rose-50/80 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-900/60">
          <p class="text-xs text-rose-700 dark:text-rose-300 leading-relaxed">
            <strong>Peringatan:</strong> Penghapusan ditolak server jika lokasi ini masih memiliki sub-depo/lemari aktif, tertaut ke unit layanan aktif, atau masih memiliki saldo stok aktif.
          </p>
        </div>
      {/if}
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isDeleting}>
      Batal
    </M3Button>
    <button
      type="button"
      onclick={handleDelete}
      disabled={isDeleting || isProtected}
      class="flex items-center gap-1.5 px-4 py-2 text-xs font-semibold text-white bg-rose-600 hover:bg-rose-700 dark:bg-rose-600 dark:hover:bg-rose-500 rounded-xl transition-all cursor-pointer shadow-xs disabled:opacity-50 disabled:cursor-not-allowed"
    >
      {#if isDeleting}
        <Loader2 class="w-3.5 h-3.5 animate-spin" />
        <span>Menghapus...</span>
      {:else}
        <Trash2 class="w-3.5 h-3.5" />
        <span>Hapus Storage</span>
      {/if}
    </button>
  {/snippet}
</M3Modal>
