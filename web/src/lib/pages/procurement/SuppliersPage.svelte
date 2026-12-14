<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Building2,
    Plus,
    Search,
    Pencil,
    Trash2,
    RefreshCw,
    AlertTriangle,
    CheckCircle,
    ChevronLeft,
    ChevronRight,
  } from '@lucide/svelte';
  import {
    listSuppliers,
    createSupplier,
    updateSupplier,
    deleteSupplier,
  } from '$lib/api/procurement';
  import { auth } from '$lib/stores/auth.svelte';
  import { confirmDialog } from '$lib/stores/confirm.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import CoaLookupInput from '$lib/components/CoaLookupInput.svelte';
  import { DEFAULT_PAYABLE_COA } from '$lib/components/procurement/utils';
  import type {
    SupplierRecord,
    SupplierType,
    CreateSupplierDTO,
  } from '$lib/types/procurement';

  let suppliers = $state<SupplierRecord[]>([]);
  let totalItems = $state(0);
  let totalPages = $state(1);
  let page = $state(1);
  const limit = 20;

  let search = $state('');
  let filterType = $state<SupplierType | ''>('');
  let filterActive = $state<'' | 'true' | 'false'>('');

  let isLoading = $state(false);
  let isSaving = $state(false);
  let deletingId = $state<string | null>(null);
  let errorMsg = $state('');
  let modalErrorMsg = $state('');
  let successMsg = $state('');
  let successTimer: ReturnType<typeof setTimeout> | null = null;

  let modalOpen = $state(false);
  let editingId = $state<string | null>(null);

  let formCode = $state('');
  let formName = $state('');
  let formType = $state<SupplierType>('PBF_FARMASI');
  let formNPWP = $state('');
  let formPBFLicense = $state('');
  let formPBFExpiry = $state('');
  let formIsPKP = $state(true);
  let formTermDays = $state(30);
  let formPayableCOA = $state(DEFAULT_PAYABLE_COA);
  let formPhone = $state('');
  let formEmail = $state('');
  let formAddress = $state('');
  let formBankName = $state('');
  let formBankAccountNo = $state('');
  let formBankHolder = $state('');
  let formIsActive = $state(true);

  const typeLabels: Record<SupplierType, string> = {
    PBF_FARMASI: 'PBF Farmasi',
    ALKES: 'Distributor Alkes',
    UMUM: 'Vendor Umum',
    JASA: 'Penyedia Jasa',
  };

  function showSuccess(msg: string) {
    successMsg = msg;
    if (successTimer) clearTimeout(successTimer);
    successTimer = setTimeout(() => {
      successMsg = '';
      successTimer = null;
    }, 3500);
  }

  async function fetchSuppliers() {
    isLoading = true;
    errorMsg = '';
    try {
      const res = await listSuppliers({
        search: search.trim() || undefined,
        supplier_type: filterType || undefined,
        is_active: filterActive === '' ? undefined : filterActive === 'true',
        page,
        limit,
      });
      suppliers = res.data;
      totalItems = res.meta.total_items;
      totalPages = Math.max(1, res.meta.total_pages || 1);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : 'Gagal memuat daftar pemasok';
    } finally {
      isLoading = false;
    }
  }

  function openCreate() {
    modalErrorMsg = '';
    editingId = null;
    formCode = '';
    formName = '';
    formType = 'PBF_FARMASI';
    formNPWP = '';
    formPBFLicense = '';
    formPBFExpiry = '';
    formIsPKP = true;
    formTermDays = 30;
    formPayableCOA = DEFAULT_PAYABLE_COA;
    formPhone = '';
    formEmail = '';
    formAddress = '';
    formBankName = '';
    formBankAccountNo = '';
    formBankHolder = '';
    formIsActive = true;
    modalOpen = true;
  }

  function openEdit(s: SupplierRecord) {
    modalErrorMsg = '';
    editingId = s.id;
    formCode = s.code;
    formName = s.name;
    formType = s.supplier_type;
    formNPWP = s.npwp || '';
    formPBFLicense = s.pbf_license_number || '';
    formPBFExpiry = s.pbf_license_expiry || '';
    formIsPKP = s.is_pkp;
    formTermDays = s.payment_term_days;
    formPayableCOA = s.payable_coa_code || DEFAULT_PAYABLE_COA;
    formPhone = s.phone || '';
    formEmail = s.email || '';
    formAddress = s.address || '';
    formBankName = s.bank_name || '';
    formBankAccountNo = s.bank_account_number || '';
    formBankHolder = s.bank_account_holder || '';
    formIsActive = s.is_active;
    modalOpen = true;
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    isSaving = true;
    modalErrorMsg = '';
    const payload: CreateSupplierDTO = {
      code: formCode.trim(),
      name: formName.trim(),
      supplier_type: formType,
      npwp: formNPWP.trim() || undefined,
      pbf_license_number: formPBFLicense.trim() || undefined,
      pbf_license_expiry: formPBFExpiry.trim() || undefined,
      is_pkp: formIsPKP,
      payment_term_days: Number(formTermDays),
      payable_coa_code: formPayableCOA.trim() || DEFAULT_PAYABLE_COA,
      phone: formPhone.trim() || undefined,
      email: formEmail.trim() || undefined,
      address: formAddress.trim() || undefined,
      bank_name: formBankName.trim() || undefined,
      bank_account_number: formBankAccountNo.trim() || undefined,
      bank_account_holder: formBankHolder.trim() || undefined,
      is_active: formIsActive,
    };

    try {
      if (editingId) {
        await updateSupplier(editingId, payload);
        showSuccess('Data pemasok berhasil diperbarui.');
      } else {
        await createSupplier(payload);
        showSuccess('Pemasok / PBF baru berhasil ditambahkan.');
      }
      modalOpen = false;
      await fetchSuppliers();
    } catch (err) {
      modalErrorMsg = err instanceof Error ? err.message : 'Gagal menyimpan data pemasok';
    } finally {
      isSaving = false;
    }
  }

  async function handleDelete(s: SupplierRecord) {
    if (deletingId) return;
    const ok = await confirmDialog({
      title: 'Hapus Pemasok / PBF',
      message: `Yakin ingin menghapus pemasok "${s.code} — ${s.name}"? Penghapusan ditolak jika masih memiliki PO aktif.`,
      variant: 'danger',
      confirmText: 'Hapus',
    });
    if (!ok) return;

    deletingId = s.id;
    errorMsg = '';
    try {
      await deleteSupplier(s.id);
      showSuccess('Pemasok berhasil dihapus.');
      await fetchSuppliers();
    } catch (err) {
      errorMsg = err instanceof Error ? err.message : 'Gagal menghapus pemasok';
    } finally {
      deletingId = null;
    }
  }

  onMount(() => {
    void fetchSuppliers();
    return () => {
      if (successTimer) clearTimeout(successTimer);
    };
  });
</script>

<div class="flex flex-col gap-5">
  <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="w-11 h-11 rounded-2xl bg-orange-100 dark:bg-orange-950/50 text-orange-700 dark:text-orange-300 flex items-center justify-center shrink-0">
        <Building2 class="w-5 h-5" />
      </div>
      <div>
        <h1 class="text-lg font-bold text-[#1f1f1f] dark:text-[#e3e3e3]">Master Pemasok & PBF</h1>
        <p class="text-xs text-[#444746] dark:text-[#c4c7c5]">
          Registrasi Pedagang Besar Farmasi (CDOB), distributor alkes, termin kredit, NPWP/PKP, dan akun hutang COA.
        </p>
      </div>
    </div>

    <div class="flex items-center gap-2">
      <M3Button variant="outlined" size="sm" onclick={fetchSuppliers} disabled={isLoading}>
        <RefreshCw class="w-4 h-4 {isLoading ? 'animate-spin' : ''}" />
        <span>Muat Ulang</span>
      </M3Button>
      {#if auth.hasPermission('procurement:supplier:create')}
        <M3Button size="sm" onclick={openCreate}>
          <Plus class="w-4 h-4" />
          <span>Tambah Pemasok</span>
        </M3Button>
      {/if}
    </div>
  </div>

  {#if successMsg}
    <div class="p-3 rounded-2xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-300 text-xs flex items-center gap-2">
      <CheckCircle class="w-4 h-4 shrink-0" />
      <span>{successMsg}</span>
    </div>
  {/if}

  {#if errorMsg}
    <div class="p-3 rounded-2xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <!-- Filter Bar -->
  <div class="p-4 rounded-2xl bg-[#f8fafd] dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] grid grid-cols-1 md:grid-cols-3 gap-3">
    <div class="relative flex items-center">
      <Search class="w-3.5 h-3.5 text-[#747775] absolute left-3 pointer-events-none" />
      <input
        type="text"
        bind:value={search}
        onkeydown={(e) => { if (e.key === 'Enter') { page = 1; fetchSuppliers(); } }}
        placeholder="Cari kode atau nama pemasok (Enter)..."
        class="w-full h-9 pl-8 pr-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
      />
    </div>
    <select
      bind:value={filterType}
      onchange={() => { page = 1; fetchSuppliers(); }}
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    >
      <option value="">Semua Kategori Pemasok</option>
      <option value="PBF_FARMASI">PBF Farmasi</option>
      <option value="ALKES">Distributor Alkes</option>
      <option value="UMUM">Vendor Umum</option>
      <option value="JASA">Penyedia Jasa</option>
    </select>
    <select
      bind:value={filterActive}
      onchange={() => { page = 1; fetchSuppliers(); }}
      class="h-9 px-3 rounded-xl bg-white dark:bg-[#1e1f20] border border-[#e1e5ea] dark:border-[#353738] text-xs"
    >
      <option value="">Semua Status</option>
      <option value="true">Aktif</option>
      <option value="false">Non-Aktif</option>
    </select>
  </div>

  <!-- Table -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    tabindex="0"
    role="region"
    aria-label="Daftar master pemasok"
    class="rounded-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-auto max-h-[60vh] bg-white dark:bg-[#1e1f20]"
  >
    <table class="w-full text-xs text-left border-collapse">
      <thead class="sticky top-0 z-10 bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea] dark:border-[#353738]">
        <tr>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Kode</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Nama Pemasok / PBF</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Kategori</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Izin PBF / NPWP</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Termin & PKP</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">COA Hutang</th>
          <th class="px-4 py-3 font-semibold whitespace-nowrap">Status</th>
          <th class="px-4 py-3 font-semibold text-right whitespace-nowrap">Aksi</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-[#e1e5ea]/70 dark:divide-[#353738]">
        {#if isLoading}
          <tr><td colspan="8" class="px-4 py-8 text-center text-[#747775]">Memuat data pemasok...</td></tr>
        {:else if suppliers.length === 0}
          <tr><td colspan="8" class="px-4 py-10 text-center text-[#747775]">Belum ada pemasok terdaftar.</td></tr>
        {:else}
          {#each suppliers as sup (sup.id)}
            <tr class="hover:bg-[#f8fafd] dark:hover:bg-[#28292a]/70">
              <td class="px-4 py-3 font-mono font-bold text-[#0b57d0] dark:text-[#a8c7fa] whitespace-nowrap">{sup.code}</td>
              <td class="px-4 py-3">
                <div class="font-semibold text-[#1f1f1f] dark:text-[#e3e3e3]">{sup.name}</div>
                {#if sup.phone || sup.email}
                  <div class="text-[11px] text-[#747775]">{[sup.phone, sup.email].filter(Boolean).join(' • ')}</div>
                {/if}
              </td>
              <td class="px-4 py-3 whitespace-nowrap">{typeLabels[sup.supplier_type] || sup.supplier_type}</td>
              <td class="px-4 py-3 text-[11px]">
                {#if sup.pbf_license_number}
                  <div>PBF: <span class="font-mono">{sup.pbf_license_number}</span></div>
                {/if}
                {#if sup.npwp}
                  <div class="text-[#747775]">NPWP: {sup.npwp}</div>
                {/if}
                {#if !sup.pbf_license_number && !sup.npwp}-{/if}
              </td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span>{sup.payment_term_days === 0 ? 'COD' : `Net ${sup.payment_term_days} hr`}</span>
                {#if sup.is_pkp}
                  <span class="ml-1.5 px-1.5 py-0.5 rounded bg-blue-100 text-blue-800 text-[10px] font-semibold">PKP</span>
                {/if}
              </td>
              <td class="px-4 py-3 font-mono font-semibold whitespace-nowrap">{sup.payable_coa_code}</td>
              <td class="px-4 py-3 whitespace-nowrap">
                <span class="px-2 py-0.5 rounded-full text-[11px] font-semibold {sup.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-200 text-slate-700'}">
                  {sup.is_active ? 'Aktif' : 'Non-Aktif'}
                </span>
              </td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <div class="inline-flex items-center gap-1">
                  {#if auth.hasPermission('procurement:supplier:update')}
                    <button
                      type="button"
                      onclick={() => openEdit(sup)}
                      title="Ubah Pemasok"
                      class="p-1.5 rounded-lg hover:bg-[#e8f0fe] text-[#0b57d0] cursor-pointer"
                    >
                      <Pencil class="w-4 h-4" />
                    </button>
                  {/if}
                  {#if auth.hasPermission('procurement:supplier:delete')}
                    <button
                      type="button"
                      onclick={() => handleDelete(sup)}
                      disabled={deletingId === sup.id}
                      title="Hapus Pemasok"
                      class="p-1.5 rounded-lg hover:bg-rose-50 text-rose-600 cursor-pointer disabled:opacity-50"
                    >
                      <Trash2 class="w-4 h-4" />
                    </button>
                  {/if}
                </div>
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>

  <!-- Pagination -->
  <div class="flex items-center justify-between text-xs text-[#444746] dark:text-[#c4c7c5]">
    <span>Halaman {page} dari {totalPages} (Total {totalItems} pemasok)</span>
    <div class="flex items-center gap-1.5">
      <M3Button variant="outlined" size="sm" disabled={page <= 1} onclick={() => { page = Math.max(1, page - 1); fetchSuppliers(); }}>
        <ChevronLeft class="w-4 h-4" />
        <span>Sebelumnya</span>
      </M3Button>
      <M3Button variant="outlined" size="sm" disabled={page >= totalPages} onclick={() => { page = Math.min(totalPages, page + 1); fetchSuppliers(); }}>
        <span>Berikutnya</span>
        <ChevronRight class="w-4 h-4" />
      </M3Button>
    </div>
  </div>
</div>

<!-- Modal Create / Edit Supplier -->
<M3Modal
  isOpen={modalOpen}
  title={editingId ? 'Ubah Data Pemasok / PBF' : 'Tambah Pemasok / PBF Baru'}
  size="3xl"
  icon={Building2}
  onsubmit={handleSave}
  onClose={() => (modalOpen = false)}
>
  {#if modalErrorMsg}
    <div class="mb-3 p-3 rounded-xl bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-300 text-xs flex items-center gap-2">
      <AlertTriangle class="w-4 h-4 shrink-0" />
      <span>{modalErrorMsg}</span>
    </div>
  {/if}
  <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
    <div>
      <label for="sup-code" class="block font-semibold mb-1">Kode Pemasok <span class="text-rose-600">*</span></label>
      <input id="sup-code" type="text" bind:value={formCode} required placeholder="Misal: PBF-001" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738] font-mono uppercase" />
    </div>
    <div>
      <label for="sup-type" class="block font-semibold mb-1">Kategori <span class="text-rose-600">*</span></label>
      <select id="sup-type" bind:value={formType} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]">
        <option value="PBF_FARMASI">PBF Farmasi</option>
        <option value="ALKES">Distributor Alkes</option>
        <option value="UMUM">Vendor Umum</option>
        <option value="JASA">Penyedia Jasa</option>
      </select>
    </div>
    <div class="sm:col-span-2">
      <label for="sup-name" class="block font-semibold mb-1">Nama Badan Usaha <span class="text-rose-600">*</span></label>
      <input id="sup-name" type="text" bind:value={formName} required placeholder="PT Kimia Farma Trading & Distribution" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>

    <div>
      <label for="sup-pbf" class="block font-semibold mb-1">
        No. Izin PBF / CDOB {#if formType === 'PBF_FARMASI'}<span class="text-rose-600">*</span>{/if}
      </label>
      <input id="sup-pbf" type="text" bind:value={formPBFLicense} required={formType === 'PBF_FARMASI'} placeholder="Wajib untuk PBF Farmasi" class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
    <div>
      <label for="sup-pbf-exp" class="block font-semibold mb-1">Masa Berlaku Izin PBF</label>
      <input id="sup-pbf-exp" type="date" bind:value={formPBFExpiry} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>

    <div>
      <label for="sup-npwp" class="block font-semibold mb-1">NPWP</label>
      <input id="sup-npwp" type="text" bind:value={formNPWP} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
    <div>
      <label for="sup-term" class="block font-semibold mb-1">Termin Pembayaran (Hari)</label>
      <input id="sup-term" type="number" min="0" bind:value={formTermDays} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>

    <div class="sm:col-span-2">
      <CoaLookupInput
        id="sup-coa"
        label="Akun COA Hutang Usaha (AP)"
        bind:value={formPayableCOA}
        preferredType="LIABILITY"
        required
        helperText="Default standar RS: 2110 (Hutang Usaha / Pembelian Obat PBF)."
      />
    </div>

    <div>
      <label for="sup-phone" class="block font-semibold mb-1">Telepon</label>
      <input id="sup-phone" type="text" bind:value={formPhone} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
    <div>
      <label for="sup-email" class="block font-semibold mb-1">Email</label>
      <input id="sup-email" type="email" bind:value={formEmail} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>

    <div>
      <label for="sup-bank" class="block font-semibold mb-1">Nama Bank</label>
      <input id="sup-bank" type="text" bind:value={formBankName} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
    <div>
      <label for="sup-rek" class="block font-semibold mb-1">No. Rekening</label>
      <input id="sup-rek" type="text" bind:value={formBankAccountNo} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
    <div class="sm:col-span-2">
      <label for="sup-holder" class="block font-semibold mb-1">Nama Pemilik Rekening</label>
      <input id="sup-holder" type="text" bind:value={formBankHolder} class="w-full h-9 px-3 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]" />
    </div>
    <div class="sm:col-span-2">
      <label for="sup-addr" class="block font-semibold mb-1">Alamat Lengkap</label>
      <textarea id="sup-addr" rows="2" bind:value={formAddress} class="w-full p-2.5 rounded-xl bg-white dark:bg-[#28292a] border border-[#e1e5ea] dark:border-[#353738]"></textarea>
    </div>

    <div class="flex items-center gap-6 sm:col-span-2 pt-1">
      <label class="inline-flex items-center gap-2 cursor-pointer">
        <input type="checkbox" bind:checked={formIsPKP} />
        <span class="font-medium">Pengusaha Kena Pajak (PKP)</span>
      </label>
      <label class="inline-flex items-center gap-2 cursor-pointer">
        <input type="checkbox" bind:checked={formIsActive} />
        <span class="font-medium">Status Aktif</span>
      </label>
    </div>
  </div>

  {#snippet footer()}
    <M3Button variant="text" onclick={() => (modalOpen = false)}>Batal</M3Button>
    <M3Button type="submit" disabled={isSaving}>
      {isSaving ? 'Menyimpan...' : editingId ? 'Simpan Perubahan' : 'Buat Pemasok'}
    </M3Button>
  {/snippet}
</M3Modal>
