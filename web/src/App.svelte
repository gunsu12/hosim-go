<script lang="ts">
  import { CheckCircle } from '@lucide/svelte';
  import TopBar from '$lib/components/TopBar.svelte';
  import PatientBanner from '$lib/components/PatientBanner.svelte';
  import LoginPage from '$lib/components/LoginPage.svelte';
  import NavigationRail from '$lib/components/NavigationRail.svelte';
  import M3ConfirmDialog from '$lib/components/m3/M3ConfirmDialog.svelte';
  import DesktopLauncher from '$lib/pages/launcher/DesktopLauncher.svelte';
  import ModulePlaceholder from '$lib/pages/launcher/ModulePlaceholder.svelte';
  import { auth } from '$lib/stores/auth.svelte';
  import { siteStore } from '$lib/stores/site.svelte';
  import type { BodyFinding, ClinicalNotes } from '$lib/types';
  import { getNavFromCurrentHash, setHashFromNav, getModuleFromNav } from '$lib/router';

  // Domain Clinical Pages
  import {
    PhysicalExamPage,
    SoapPage
  } from '$lib/pages/clinical';

  // Domain Master Pages (Organized in domain folders matching internal/master/)
  import {
    SitePage,
    PatientPage,
    PractitionerPage,
    DepartementPage,
    ServiceUnitPage,
    StoragePage,
    RoomPage,
    CustomerPage,
    ReferalPage,
    TariffClassPage,
    ItemPage
  } from '$lib/pages/master';

  // Domain Accounting Pages
  import {
    ChartOfAccountsPage,
    FiscalPeriodsPage,
    FiscalYearsPage,
    JournalsPage,
    LedgerPage,
    ReportsPage
  } from '$lib/pages/accounting';

  // Domain Finance & Tariff Pages
  import {
    FinancePricePlanPage,
    FinancePriceSchemaPage,
    FinanceTariffMatrixPage,
    FinanceTariffLookupPage,
    FinanceTariffClassPage,
    FinanceTariffComponentPage,
    FinanceCustomerPage,
    FinanceCustomerContractPage,
    FinanceAPPayablesPage,
    FinanceAPPaymentsPage
  } from '$lib/pages/finance';

  // Domain Auth & User Management Pages
  import { AuthManagementPage } from '$lib/pages/auth';

  // Domain Inventory & Procurement Pages
  import {
    InventoryBalancesPage,
    InventoryDistributionRequestsPage,
    InventoryDistributionProcessPage,
    InventoryDistributionReceivingPage,
    InventoryTransfersPage,
    InventoryOpnamesPage,
    InventoryExpiringPage
  } from '$lib/pages/inventory';
  import {
    SuppliersPage,
    SupplierItemsPage,
    RequisitionsPage,
    ReorderSuggestionsPage,
    PRApprovalQueuePage,
    PRToPOWorkbenchPage,
    PurchaseOrdersPage,
    GoodsReceiptsPage,
    DirectCashPurchasePage,
    DonationReceiptsPage,
    PurchaseReturnsPage,
    PurchaseInvoicesPage,
    ProcurementReportsPage
  } from '$lib/pages/procurement';

  // Inisialisasi langsung dari window.location.hash browser agar persisten saat di-refresh (F5)
  let activeNav = $state<string>(getNavFromCurrentHash());
  let isSidebarExpanded = $state<boolean>(false);
  let saveSuccessAlert = $state<boolean>(false);

  // Modul aktif berdasarkan navId (null jika sedang berada di Desktop Launcher)
  let activeModule = $derived(getModuleFromNav(activeNav));

  // Sinkronkan URL browser setiap kali activeNav berganti
  $effect(() => {
    setHashFromNav(activeNav);
  });

  // Data temuan klinis anatomi tubuh pasien
  let findings = $state<BodyFinding[]>([
    {
      id: 1,
      x: 43.5,
      y: 35.8,
      view: 'front',
      category: 'pain',
      severity: 6,
      note: 'Nyeri tekan kuadran kanan bawah (McBurney point suspect apendisitis)',
      createdAt: '10:14'
    },
    {
      id: 2,
      x: 28.2,
      y: 42.1,
      view: 'front',
      category: 'injury',
      severity: 0,
      note: 'Vulnus laceratum ±3 cm pada antebrachii dextra, perdarahan terkontrol',
      createdAt: '10:18'
    }
  ]);

  // Form klinis anamnesis SOAP
  let clinicalNotes = $state<ClinicalNotes>({
    chiefComplaint: 'Nyeri perut kanan bawah sejak 2 hari yang lalu, mual (+), muntah 1x.',
    anamnesis: 'Pasien datang dengan keluhan nyeri perut kanan bawah mendadak bertambah berat saat berjalan. Ada riwayat terjatuh kemarin yang menyebabkan luka lecet di lengan kanan.',
    diagnosis: 'K35.80 - Acute appendicitis, other and unspecified',
    disposition: 'Rawat Inap / Persiapan Laparotomi Cito'
  });

  let lastActiveModule = $state<string | null>(null);
  let launcherScrollTop = $state<number>(0);
  let mainContainerRef = $state<HTMLElement | null>(null);

  // Rekam modul terakhir yang dibuka agar saat kembali ke Desktop Launcher posisinya di-scroll tepat ke modul tersebut
  $effect(() => {
    if (activeModule) {
      lastActiveModule = activeModule;
    }
  });

  function handleSaveExamination(): void {
    saveSuccessAlert = true;
    setTimeout(() => {
      saveSuccessAlert = false;
    }, 4000);
  }

  function resolveDefaultNav(moduleId: string, defaultNavId: string): string {
    if (moduleId === 'inventory' && !auth.hasPermission('inventory:read')) {
      if (auth.hasAnyPermission('inventory:distribution:request', 'inventory:manage')) {
        return 'inventory-distribution-requests';
      }
      if (auth.hasAnyPermission('inventory:distribution:manage', 'inventory:manage')) {
        return 'inventory-distributions';
      }
      if (auth.hasAnyPermission('inventory:distribution:confirm', 'inventory:manage')) {
        return 'inventory-distribution-receiving';
      }
    }
    return defaultNavId;
  }

  function handleSelectModule(moduleId: string, defaultNavId: string): void {
    if (mainContainerRef) {
      launcherScrollTop = mainContainerRef.scrollTop;
    }
    lastActiveModule = moduleId;
    activeNav = resolveDefaultNav(moduleId, defaultNavId);
  }

  function handleNavigateToDesktop(): void {
    if (activeModule) {
      lastActiveModule = activeModule;
    }
    activeNav = 'desktop';
  }
</script>

<!-- Deklaratif Window Event Listener ala Svelte 5 -->
<svelte:window onhashchange={() => {
  const navFromHash = getNavFromCurrentHash();
  if (navFromHash !== activeNav) activeNav = navFromHash;
}} />

{#if !auth.isAuthenticated}
  <!-- Halaman Login Resmi Google Material You -->
  <LoginPage />
{:else}
  <div class="min-h-screen bg-surface text-on-surface flex flex-col font-sans">
    <!-- Top Bar (Header dengan Logo, Modul Switcher, & Profil Pengguna) -->
    <TopBar
      onToggleSidebar={() => isSidebarExpanded = !isSidebarExpanded}
      user={auth.user}
      onLogout={() => {
        siteStore.reset();
        auth.logout();
      }}
      {activeModule}
      onNavigateToDesktop={handleNavigateToDesktop}
    />

    <!-- Main Layout: Jika di dalam modul tampilkan NavigationRail; jika di Desktop Launcher tampilkan canvas penuh -->
    <div class="flex-1 flex overflow-hidden">
      {#if activeModule}
        <NavigationRail
          bind:activeNav
          {activeModule}
          bind:isExpanded={isSidebarExpanded}
          onNewEncounter={handleSaveExamination}
          onNavigateHome={handleNavigateToDesktop}
        />
      {/if}

      <!-- Main Content Canvas (Google Drive Spacious Content Island) -->
      <main
        bind:this={mainContainerRef}
        class="flex-1 min-w-0 bg-surface-container-lowest md:rounded-3xl border border-outline-variant shadow-xs {!activeModule ? 'md:ml-3' : ''} md:mr-3 md:mb-3 overflow-y-auto overflow-x-hidden p-4 sm:p-6 flex flex-col gap-5"
      >
        <!-- Patient Summary Banner (Hanya ditampilkan pada konteks pelayanan klinis pasien aktif) -->
        {#if activeModule === 'clinical' && activeNav !== 'desktop'}
          <PatientBanner />
        {/if}

        <!-- Notification Toast -->
        {#if saveSuccessAlert}
          <div class="p-3.5 rounded-2xl bg-[#e6f4ea] border border-[#ceead6] text-[#137333] flex items-center justify-between shadow-xs animate-in fade-in duration-200">
            <div class="flex items-center gap-2 text-xs font-semibold">
              <CheckCircle class="w-4 h-4 text-[#137333]" />
              <span>Pemeriksaan fisik dan pemetaan diagram tubuh berhasil disimpan ke rekam medis!</span>
            </div>
            <span class="text-[11px] text-[#137333] font-mono">Status: Tersinkronisasi dengan Go Gin Backend</span>
          </div>
        {/if}

        <!-- 1. DESKTOP LAUNCHER (BERANDA MODUL UTAMA) -->
        {#if activeNav === 'desktop'}
          <DesktopLauncher
            onSelectModule={handleSelectModule}
            highlightModuleId={lastActiveModule}
            savedScrollTop={launcherScrollTop}
          />

        <!-- 1.5 MASTER SITE (GLOBAL - KHUSUS ADMIN) -->
        {:else if activeNav === 'master-site'}
          <SitePage />

        {:else}
          {#key siteStore.activeSiteId || auth.user?.site_id || 'default'}
            <!-- 2. CLINICAL MODULES -->
            {#if activeNav === 'physical'}
          <PhysicalExamPage
            bind:findings
            onSave={handleSaveExamination}
          />

        {:else if activeNav === 'anamnesis'}
          <SoapPage
            bind:clinicalNotes
            onSave={handleSaveExamination}
          />

        <!-- 3. MASTER DATA RS DOMAIN MODULES -->
        {:else if activeNav === 'master-patient'}
          <PatientPage />
        {:else if activeNav === 'master-practitioner'}
          <PractitionerPage />
        {:else if activeNav === 'master-departement'}
          <DepartementPage />
        {:else if activeNav === 'master-service-unit'}
          <ServiceUnitPage />
        {:else if activeNav === 'master-room'}
          <RoomPage />
        {:else if activeNav === 'master-storage'}
          <StoragePage />
        {:else if activeNav === 'finance-customer' || activeNav === 'master-customer' || activeNav === 'master-payer'}
          <FinanceCustomerPage />
        {:else if activeNav === 'finance-customer-contract'}
          <FinanceCustomerContractPage />
        {:else if activeNav === 'master-referal'}
          <ReferalPage />
        {:else if activeNav === 'master-tariff-class'}
          <TariffClassPage />
        {:else if activeNav === 'finance-tariff' || activeNav === 'finance-price-plan'}
          <FinancePricePlanPage />
        {:else if activeNav === 'finance-price-schema'}
          <FinancePriceSchemaPage />
        {:else if activeNav === 'finance-tariff-matrix'}
          <FinanceTariffMatrixPage />
        {:else if activeNav === 'finance-tariff-lookup'}
          <FinanceTariffLookupPage />
        {:else if activeNav === 'finance-tariff-class'}
          <FinanceTariffClassPage />
        {:else if activeNav === 'finance-tariff-component'}
          <FinanceTariffComponentPage />
        {:else if activeNav === 'finance-ap-payables'}
          <FinanceAPPayablesPage />
        {:else if activeNav === 'finance-ap-payments'}
          <FinanceAPPaymentsPage />
        {:else if activeNav === 'master-item'}
          <ItemPage />
        {:else if activeNav === 'master-coa' || activeNav === 'accounting-coa'}
          <ChartOfAccountsPage />
        {:else if activeNav === 'accounting-fiscal-periods'}
          <FiscalPeriodsPage />
        {:else if activeNav === 'accounting-fiscal-years'}
          <FiscalYearsPage />

        <!-- 3.6 AKUNTANSI & KEUANGAN RS DOMAIN MODULES -->
        {:else if activeNav === 'accounting-journals'}
          <JournalsPage />

        {:else if activeNav === 'accounting-ledger'}
          <LedgerPage onBackToLauncher={handleNavigateToDesktop} />

        {:else if activeNav === 'accounting-reports'}
          <ReportsPage onBackToLauncher={handleNavigateToDesktop} />

        <!-- 3.5 AUTH & USER MANAGEMENT DOMAIN MODULE -->
        {:else if activeNav === 'auth-users'}
          <AuthManagementPage initialTab="users" />
        {:else if activeNav === 'auth-roles'}
          <AuthManagementPage initialTab="roles" />
        {:else if activeNav === 'auth-permissions'}
          <AuthManagementPage initialTab="permissions" />

        <!-- 4. WORKSPACES PREVIEW (ROADMAP & INTEGRASI BACKEND) -->
        {:else if activeNav === 'outpatient-workspace'}
          <ModulePlaceholder
            title="Pelayanan Rawat Jalan (Outpatient)"
            description="Modul alur registrasi antrean poliklinik, penjadwalan janji temu dokter spesialis, dan konsultasi pemeriksaan pasien."
            domainPackage="outpatient"
            backendStatus="Use case alur pendaftaran dan integrasi encounter rawat jalan dalam perancangan"
            plannedEndpoints={[
              "POST /api/v1/outpatient/registrations (Daftar Kunjungan Poli)",
              "GET /api/v1/outpatient/queues (Antrean Realtime Pasien)",
              "POST /api/v1/outpatient/encounters/:id/consult (Mulai Konsultasi Dokter)"
            ]}
            onBackToLauncher={handleNavigateToDesktop}
          />

        {:else if activeNav === 'emergency-workspace'}
          <ModulePlaceholder
            title="Instalasi Gawat Darurat (IGD)"
            description="Modul triase pasien darurat (Emergency Severity Index / ATS), penanganan cito 24 jam, tindakan resusitasi, dan disposisi rawat/rujuk."
            domainPackage="emergency"
            backendStatus="Domain triage, emergency disposition, dan sinkronisasi encounter IGD siap diintegrasikan"
            plannedEndpoints={[
              "POST /api/v1/emergency/triage (Klasifikasi Derajat Kedaruratan)",
              "GET /api/v1/emergency/active-cases (Daftar Kasus Kritis IGD)",
              "POST /api/v1/emergency/disposition (Disposisi Rawat Inap / Operasi Cito)"
            ]}
            onBackToLauncher={handleNavigateToDesktop}
          />

        {:else if activeNav === 'inpatient-workspace'}
          <ModulePlaceholder
            title="Pelayanan Rawat Inap (Inpatient)"
            description="Modul admisi rawat inap, alokasi bed bangsal, transfer antar-ruangan (ICU/Bangsal/VK), dan resume pulang pasien."
            domainPackage="inpatient"
            backendStatus="Tabel master room, bed, dan service unit terhubung dengan GORM PostgreSQL"
            plannedEndpoints={[
              "POST /api/v1/inpatient/admissions (Admisi Rawat Inap & Alokasi Bed)",
              "POST /api/v1/inpatient/transfers (Transfer Ruangan / Bed)",
              "POST /api/v1/inpatient/discharges (Pemulangan & Resume Medis Akhir)"
            ]}
            onBackToLauncher={handleNavigateToDesktop}
          />

        {:else if activeNav === 'pharmacy-workspace'}
          <ModulePlaceholder
            title="Farmasi & E-Resep (Pharmacy)"
            description="Modul pengelolaan resep elektronik dari dokter, telaah resep (clinical review), peracikan obat, dan dispensing ke pasien."
            domainPackage="pharmacy"
            backendStatus="Package internal/pharmacy/prescription dan dispensing disiapkan"
            plannedEndpoints={[
              "GET /api/v1/pharmacy/prescriptions/pending (Antrean Resep Masuk)",
              "POST /api/v1/pharmacy/prescriptions/:id/review (Telaah 7 Benar Obat)",
              "POST /api/v1/pharmacy/dispensing (Dispensing & Pengurangan Stok Depo)"
            ]}
            onBackToLauncher={handleNavigateToDesktop}
          />

        {:else if activeNav === 'inventory-balances' || activeNav === 'inventory-workspace'}
          <InventoryBalancesPage onNavigate={(navId) => { activeNav = navId; }} />
        {:else if activeNav === 'inventory-distribution-requests'}
          <InventoryDistributionRequestsPage />
        {:else if activeNav === 'inventory-distributions'}
          <InventoryDistributionProcessPage />
        {:else if activeNav === 'inventory-distribution-receiving'}
          <InventoryDistributionReceivingPage />
        {:else if activeNav === 'inventory-transfers'}
          <InventoryTransfersPage />
        {:else if activeNav === 'inventory-opnames'}
          <InventoryOpnamesPage />
        {:else if activeNav === 'inventory-expiring'}
          <InventoryExpiringPage onNavigate={(navId) => { activeNav = navId; }} />

        <!-- 4.5 PROCUREMENT (P2P) DOMAIN MODULES -->
        {:else if activeNav === 'procurement-suppliers'}
          <SuppliersPage />
        {:else if activeNav === 'procurement-supplier-items'}
          <SupplierItemsPage />
        {:else if activeNav === 'procurement-reorder'}
          <ReorderSuggestionsPage />
        {:else if activeNav === 'procurement-requisitions'}
          <RequisitionsPage />
        {:else if activeNav === 'procurement-pr-approval'}
          <PRApprovalQueuePage />
        {:else if activeNav === 'procurement-pr-to-po'}
          <PRToPOWorkbenchPage />
        {:else if activeNav === 'procurement-purchase-orders'}
          <PurchaseOrdersPage />
        {:else if activeNav === 'procurement-goods-receipts'}
          <GoodsReceiptsPage />
        {:else if activeNav === 'procurement-direct-cash'}
          <DirectCashPurchasePage />
        {:else if activeNav === 'procurement-donations'}
          <DonationReceiptsPage />
        {:else if activeNav === 'procurement-returns'}
          <PurchaseReturnsPage />
        {:else if activeNav === 'procurement-invoices'}
          <PurchaseInvoicesPage />
        {:else if activeNav === 'procurement-reports'}
          <ProcurementReportsPage />

        {:else if activeNav === 'billing-workspace'}
          <ModulePlaceholder
            title="Kasir & Billing Pasien (Billing)"
            description="Modul kalkulasi tagihan pelayanan, verifikasi klaim BPJS / asuransi swasta, kasir penerimaan pembayaran, dan cetak kuitansi."
            domainPackage="billing"
            backendStatus="Struktur tarif kelas dan komponen tarif internal/finance terhubung dengan database"
            plannedEndpoints={[
              "GET /api/v1/billing/encounters/:id/charges (Rincian Biaya Pelayanan)",
              "POST /api/v1/billing/invoices (Penerbitan Invoice Tagihan Pasien)",
              "POST /api/v1/billing/payments (Penerimaan Kasir & Bukti Pembayaran)"
            ]}
            onBackToLauncher={handleNavigateToDesktop}
          />

        {:else if activeNav === 'audit-workspace'}
          <ModulePlaceholder
            title="Audit Trail & Keamanan Sistem (Audit)"
            description="Audit append-only untuk pencatatan rekam jejak akses data medis, perubahan sensitif, mutasi tarif, dan kepatuhan regulasi."
            domainPackage="audit"
            backendStatus="Audit trail port dan logging terproteksi di PostgreSQL"
            plannedEndpoints={[
              "GET /api/v1/audit/logs (Log Mutasi Rekam Medis & Master Data)",
              "GET /api/v1/audit/security-events (Peringatan Akses Sensitif)"
            ]}
            onBackToLauncher={handleNavigateToDesktop}
          />

        {:else}
          <!-- Tab Aktivitas & Riwayat Pasien -->
          <div class="p-6 bg-[#f8fafd] rounded-2xl border border-[#e1e5ea]">
            <h3 class="text-base font-semibold text-[#1f1f1f] mb-2">Aktivitas & Riwayat Pasien</h3>
            <p class="text-xs text-[#444746] mb-4">Kronologi kunjungan poli dan jadwal kontrol berkala.</p>
            <div class="p-4 rounded-xl bg-white border border-[#e1e5ea] text-xs text-[#444746]">
              <p>1. <strong>22 Sep 2026, 10:15</strong> — Pemeriksaan Fisik & Pemetaan Body Diagram oleh dr. Hendra Wijaya, Sp.B</p>
              <p class="mt-2">2. <strong>14 Ags 2026, 09:30</strong> — Rawat Jalan Kontrol Rutin Hipertensi di Poliklinik Penyakit Dalam</p>
            </div>
          </div>
        {/if}
          {/key}
        {/if}
      </main>
    </div>
  </div>
{/if}

<M3ConfirmDialog />
