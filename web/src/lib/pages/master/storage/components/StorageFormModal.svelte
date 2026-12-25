<script lang="ts">
  import { untrack } from 'svelte';
  import { Warehouse, AlertCircle, Check, Loader2 } from '@lucide/svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Select, { type SelectOption } from '$lib/components/m3/M3Select.svelte';
  import { createStorage, updateStorage } from '$lib/api/organization';
  import type { MasterStorageRecord, StorageType } from '$lib/types/master/storage';
  import type { DepartementRecord } from '$lib/types/master/departement';

  interface Props {
    isOpen: boolean;
    mode: 'create' | 'edit';
    storage?: MasterStorageRecord | null;
    allStorages?: MasterStorageRecord[];
    departments?: DepartementRecord[];
    onClose: () => void;
    onSuccess: (saved: MasterStorageRecord) => void;
  }

  let {
    isOpen = false,
    mode = 'create',
    storage = null,
    allStorages = [],
    departments = [],
    onClose = () => {},
    onSuccess = () => {},
  }: Props = $props();

  const STORAGE_TYPE_OPTIONS: SelectOption[] = [
    { value: 'central', label: 'Gudang Utama (Central)', description: 'Penerimaan awal dari PBF / supplier' },
    { value: 'depo', label: 'Depo Pelayanan (Depo)', description: 'Satelit farmasi atau logistik unit' },
    { value: 'cabinet', label: 'Lemari / Troli (Cabinet)', description: 'Penyimpanan ruangan, narkotika, atau troli emergensi' },
    { value: 'virtual', label: 'Lokasi Virtual (Transit)', description: 'Menampung stok dalam perjalanan distribusi' },
  ];

  const availableTypeOptions = $derived(
    mode === 'edit' && isEditingVirtual
      ? STORAGE_TYPE_OPTIONS
      : STORAGE_TYPE_OPTIONS.filter((opt) => opt.value !== 'virtual')
  );

  const TYPE_LABEL: Record<StorageType, string> = {
    central: 'Central',
    depo: 'Depo',
    cabinet: 'Cabinet',
    virtual: 'Virtual',
  };

  let formName = $state('');
  let formType = $state<StorageType>('depo');
  let formDeptId = $state('');
  let formParentId = $state('');
  let formCapacity = $state<string>('0');
  let formLocation = $state('');
  let formError = $state<string | null>(null);
  let isSaving = $state(false);

  // Guard non-$state sesuai web/AGENTS.md §5.1 agar $effect tidak memicu infinite_loop_guard
  let wasOpen = false;

  const isEditingVirtual = $derived(
    mode === 'edit' && Boolean(storage?.is_virtual_storage || storage?.storage_type === 'virtual')
  );

  const storageTypeHelperText = $derived(
    isEditingVirtual
      ? 'Status lokasi virtual (is_virtual_storage = true) bersifat permanen dan tidak dapat diubah.'
      : formType === 'virtual'
        ? 'Lokasi virtual akan ditandai is_virtual_storage = true dan dilindungi dari penghapusan.'
        : ''
  );

  $effect(() => {
    const open = isOpen;
    if (open && !wasOpen) {
      untrack(() => {
        formError = null;
        isSaving = false;
        if (mode === 'edit' && storage) {
          formName = storage.name;
          formType = storage.storage_type;
          formDeptId = storage.departement_id ?? '';
          formParentId = storage.storage_parent_id ?? '';
          formCapacity = String(storage.capacity ?? 0);
          formLocation = storage.location;
        } else {
          formName = '';
          formType = 'depo';
          formDeptId = '';
          formParentId = '';
          formCapacity = '0';
          formLocation = '';
        }
      });
    }
    wasOpen = open;
  });

  function collectExcludedIds(rootId: string, rows: MasterStorageRecord[]): Set<string> {
    const excluded = new Set<string>([rootId]);
    let added = true;
    while (added) {
      added = false;
      for (const row of rows) {
        if (row.storage_parent_id && excluded.has(row.storage_parent_id) && !excluded.has(row.id)) {
          excluded.add(row.id);
          added = true;
        }
      }
    }
    return excluded;
  }

  let departmentOptions = $derived<SelectOption[]>([
    { value: '', label: '— Tanpa Departemen (Independen) —' },
    ...departments.map((d) => ({
      value: d.id,
      label: d.name,
      description: d.code ? `Kode: ${d.code}` : undefined,
    })),
  ]);

  let parentOptions = $derived.by<SelectOption[]>(() => {
    const excluded = mode === 'edit' && storage ? collectExcludedIds(storage.id, allStorages) : new Set<string>();
    return [
      { value: '', label: '— Tanpa Induk (Root / Tingkat Atas) —' },
      ...allStorages
        .filter((s) => !excluded.has(s.id))
        .map((s) => ({
          value: s.id,
          label: s.name,
          badge: TYPE_LABEL[s.storage_type] ?? s.storage_type,
          description: s.location,
        })),
    ];
  });

  async function submitForm() {
    if (isSaving) return;
    formError = null;

    const name = formName.trim();
    const location = formLocation.trim();
    const capacity = Number(formCapacity === '' ? '0' : formCapacity);

    if (!name) {
      formError = 'Nama lokasi gudang/depo wajib diisi.';
      return;
    }
    if (!location) {
      formError = 'Lokasi fisik wajib diisi.';
      return;
    }
    if (!Number.isFinite(capacity) || capacity < 0) {
      formError = 'Kapasitas harus berupa angka 0 atau lebih.';
      return;
    }

    const payload = {
      name,
      storage_type: formType,
      is_virtual_storage: formType === 'virtual',
      departement_id: formDeptId.trim() || null,
      storage_parent_id: formParentId.trim() || null,
      capacity,
      location,
    };

    isSaving = true;
    try {
      const saved =
        mode === 'edit' && storage
          ? await updateStorage(storage.id, payload)
          : await createStorage(payload);
      onSuccess(saved);
      onClose();
    } catch (err: any) {
      formError = err?.message || 'Gagal menyimpan data lokasi gudang/depo.';
    } finally {
      isSaving = false;
    }
  }
  function handleSubmit(e: SubmitEvent) {
    e.preventDefault();
    void submitForm();
  }
</script>

<M3Modal
  {isOpen}
  title={mode === 'edit' ? 'Edit Gudang / Depo' : 'Tambah Gudang / Depo'}
  subtitle="Kelola titik penyimpanan obat, alkes, dan logistik rumah sakit"
  icon={Warehouse}
  iconClass="bg-[#e8f0fe] text-[#0b57d0] dark:bg-[#1e2738] dark:text-[#a8c7fa]"
  size="2xl"
  {onClose}
  onsubmit={handleSubmit}
>
  <div class="space-y-4 text-xs">
    {#if formError}
      <div class="p-3.5 rounded-2xl bg-rose-50 dark:bg-rose-950/60 border border-rose-300 dark:border-rose-800 text-rose-800 dark:text-rose-200 flex items-start gap-2.5">
        <AlertCircle class="w-4 h-4 text-rose-600 dark:text-rose-400 shrink-0 mt-0.5" />
        <span class="font-medium leading-relaxed">{formError}</span>
      </div>
    {/if}

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
      <div class="space-y-1.5 sm:col-span-2">
        <label for="storage-name" class="block text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
          Nama Gudang / Depo <span class="text-rose-500">*</span>
        </label>
        <input
          id="storage-name"
          type="text"
          bind:value={formName}
          placeholder="Contoh: Depo Farmasi IGD"
          maxlength={150}
          required
          class="w-full px-3.5 py-2.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#c4c7c5] dark:border-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] focus:outline-none focus:ring-2 focus:ring-[#0b57d0]/40 focus:border-[#0b57d0] transition-colors"
        />
      </div>

      <div class="space-y-1.5">
        <M3Select
          id="storage-type"
          label="Tipe Storage"
          required
          disabled={isEditingVirtual}
          helperText={storageTypeHelperText}
          bind:value={formType}
          options={availableTypeOptions}
          placeholder="Pilih tipe storage..."
        />
      </div>

      <div class="space-y-1.5">
        <label for="storage-capacity" class="block text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
          Kapasitas Muat
        </label>
        <input
          id="storage-capacity"
          type="number"
          min="0"
          step="any"
          bind:value={formCapacity}
          placeholder="0"
          class="w-full px-3.5 py-2.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#c4c7c5] dark:border-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] focus:outline-none focus:ring-2 focus:ring-[#0b57d0]/40 focus:border-[#0b57d0] transition-colors"
        />
        <p class="text-[11px] text-[#747775] dark:text-[#8e918f]">Nilai numerik non-negatif (&ge; 0).</p>
      </div>

      <div class="space-y-1.5">
        <M3Select
          id="storage-department"
          label="Departemen Penanggung Jawab"
          searchable
          bind:value={formDeptId}
          options={departmentOptions}
          placeholder="Pilih departemen..."
        />
      </div>

      <div class="space-y-1.5">
        <M3Select
          id="storage-parent"
          label="Induk Storage (Hierarki)"
          searchable
          bind:value={formParentId}
          options={parentOptions}
          placeholder="Pilih storage induk..."
          helperText="Otomatis menyaring diri sendiri dan turunan agar bebas siklus."
        />
      </div>

      <div class="space-y-1.5 sm:col-span-2">
        <label for="storage-location" class="block text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3]">
          Lokasi Fisik / Denah <span class="text-rose-500">*</span>
        </label>
        <input
          id="storage-location"
          type="text"
          bind:value={formLocation}
          placeholder="Contoh: Gedung A Lt. 1 Sayap Timur"
          maxlength={150}
          required
          class="w-full px-3.5 py-2.5 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#c4c7c5] dark:border-[#444746] text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] focus:outline-none focus:ring-2 focus:ring-[#0b57d0]/40 focus:border-[#0b57d0] transition-colors"
        />
      </div>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose} disabled={isSaving}>
      Batal
    </M3Button>
    <M3Button variant="filled" type="submit" disabled={isSaving}>
      {#if isSaving}
        <Loader2 class="w-3.5 h-3.5 animate-spin mr-1.5" />
        <span>Menyimpan...</span>
      {:else}
        <Check class="w-3.5 h-3.5 mr-1.5" />
        <span>{mode === 'edit' ? 'Simpan Perubahan' : 'Tambah Storage'}</span>
      {/if}
    </M3Button>
  {/snippet}
</M3Modal>
