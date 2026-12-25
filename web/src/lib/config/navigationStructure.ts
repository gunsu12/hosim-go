import {
  Stethoscope,
  Database,
  History,
  ShieldCheck,
  BookOpen,
  CalendarClock,
  Receipt,
  Building2,
  Sliders,
  Layers,
  Boxes,
  ClipboardList,
  ShoppingCart,
  PackageCheck,
  FileSpreadsheet,
  Wallet,
  Truck,
} from "@lucide/svelte";

export interface SubMenuItem {
  id: string;
  label: string;
  badge?: string | null;
  permission?: string;
  anyPermissions?: string[];
}

export interface MenuItem {
  id: string;
  label: string;
  shortLabel: string;
  icon: any;
  children: SubMenuItem[];
}

export const navigationStructure: MenuItem[] = [
  {
    id: "clinical",
    label: "Pelayanan Medis",
    shortLabel: "Klinis",
    icon: Stethoscope,
    children: [
      {
        id: "physical",
        label: "Status Lokalis & Anatomi",
        badge: "Body",
        permission: "patient:read",
      },
      {
        id: "anamnesis",
        label: "Anamnesis & SOAP",
        badge: null,
        permission: "patient:read",
      },
    ],
  },
  {
    id: "master",
    label: "Master Data RS",
    shortLabel: "Master",
    icon: Database,
    children: [
      {
        id: "master-site",
        label: "Rumah Sakit / Site",
        badge: "Admin",
        permission: "site:read",
      },
      {
        id: "master-patient",
        label: "Pasien (Patient)",
        badge: null,
        permission: "patient:read",
      },
      {
        id: "master-practitioner",
        label: "Tenaga Medis (Practitioner)",
        badge: null,
        permission: "practitioner:read",
      },
      {
        id: "master-departement",
        label: "Departemen & Instalasi",
        badge: null,
        permission: "department:read",
      },
      {
        id: "master-service-unit",
        label: "Unit Layanan & Poli",
        badge: null,
        permission: "service_unit:read",
      },
      {
        id: "master-room",
        label: "Ruangan & Bed (Room)",
        badge: null,
        permission: "room:read",
      },
      {
        id: "master-storage",
        label: "Gudang & Depo (Storage)",
        badge: null,
        permission: "storage:read",
      },
      {
        id: "master-customer",
        label: "Debitur & Penjamin (Customer)",
        badge: null,
        permission: "customer:read",
      },
      {
        id: "master-referal",
        label: "Faskes Rujukan (Referal)",
        badge: null,
        permission: "referal:read",
      },
      {
        id: "master-tariff-class",
        label: "Kelas Tarif (Tariff Class)",
        badge: null,
        permission: "tariff_class:read",
      },
      {
        id: "master-item",
        label: "Katalog Item & Tarif",
        badge: "Universal",
        permission: "item:read",
      },
    ],
  },
  {
    id: "accounting-structure",
    label: "Bagan Akun (COA)",
    shortLabel: "Akun & COA",
    icon: BookOpen,
    children: [
      {
        id: "accounting-coa",
        label: "Bagan Akun (COA)",
        badge: "Aktif",
        permission: "accounting:read",
      },
      {
        id: "accounting-journals",
        label: "Jurnal Umum Transaksi",
        badge: "Aktif",
        permission: "accounting:read",
      },
      {
        id: "accounting-ledger",
        label: "Buku Besar & Kas/Bank",
        badge: "Tahap 3",
        permission: "accounting:read",
      },
      {
        id: "accounting-reports",
        label: "Laporan Keuangan & Neraca",
        badge: "Aktif",
        permission: "accounting:read",
      },
    ],
  },
  {
    id: "accounting-period",
    label: "Periode & Tutup Buku",
    shortLabel: "Periode Fiskal",
    icon: CalendarClock,
    children: [
      {
        id: "accounting-fiscal-periods",
        label: "Periode Bulanan (Periods)",
        badge: "Aktif",
        permission: "accounting:period:read",
      },
      {
        id: "accounting-fiscal-years",
        label: "Tahun Buku (Years)",
        badge: "Aktif",
        permission: "accounting:period:read",
      },
    ],
  },
  {
    id: "tariff-plan",
    label: "Buku & Skema Tarif",
    shortLabel: "Buku Tarif",
    icon: Receipt,
    children: [
      {
        id: "finance-price-plan",
        label: "Buku Tarif (Price Plan)",
        badge: "Core",
        permission: "tariff_price_plan:read",
      },
      {
        id: "finance-price-schema",
        label: "Skema Tarif PKS (Schema)",
        badge: "PKS",
        permission: "price_schema:read",
      },
    ],
  },
  {
    id: "tariff-tools",
    label: "Matriks & Simulasi Tarif",
    shortLabel: "Matriks",
    icon: Sliders,
    children: [
      {
        id: "finance-tariff-matrix",
        label: "Editor Matriks Multi-Kelas",
        badge: "Batch",
        permission: "tariff_price_plan:update",
      },
      {
        id: "finance-tariff-lookup",
        label: "Simulator & Lookup Tarif",
        badge: "Engine",
        permission: "tariff_price_plan:read",
      },
    ],
  },
  {
    id: "tariff-master",
    label: "Master Referensi Tarif",
    shortLabel: "Kelas & Komponen",
    icon: Layers,
    children: [
      {
        id: "finance-tariff-class",
        label: "Kelas Perawatan (Class)",
        badge: null,
        permission: "tariff_class:read",
      },
      {
        id: "finance-tariff-component",
        label: "Komponen Biaya (Component)",
        badge: null,
        permission: "tariff_component:read",
      },
    ],
  },
  {
    id: "customer",
    label: "Debitur & Penjamin (Customer)",
    shortLabel: "Penjamin",
    icon: Building2,
    children: [
      {
        id: "finance-customer",
        label: "Master Debitur & Penjamin",
        badge: "Customer",
        permission: "customer:read",
      },
      {
        id: "finance-customer-contract",
        label: "Kontrak Kerjasama (PKS)",
        badge: "PKS",
        permission: "customer:read",
      },
    ],
  },
  {
    id: "finance-treasury",
    label: "Kas & Pembayaran AP",
    shortLabel: "Treasury",
    icon: Wallet,
    children: [
      {
        id: "finance-ap-payables",
        label: "Hutang Usaha & AP Aging",
        badge: "AP",
        permission: "finance:payable:read",
      },
      {
        id: "finance-ap-payments",
        label: "Payment Voucher (AP)",
        badge: "PV",
        permission: "finance:payment:read",
      },
    ],
  },
  {
    id: "auth",
    label: "Pengguna & Akses",
    shortLabel: "Akses",
    icon: ShieldCheck,
    children: [
      {
        id: "auth-users",
        label: "Kelola Pengguna",
        badge: null,
        permission: "user:read",
      },
      {
        id: "auth-roles",
        label: "Peran & Hak Akses",
        badge: null,
        permission: "role:read",
      },
      {
        id: "auth-permissions",
        label: "Katalog Izin",
        badge: null,
        permission: "role:read",
      },
    ],
  },
  {
    id: "activity",
    label: "Aktivitas Pasien",
    shortLabel: "Aktivitas",
    icon: History,
    children: [
      {
        id: "history",
        label: "Riwayat Kunjungan RME",
        badge: null,
        permission: "patient:read",
      },
      {
        id: "schedule",
        label: "Jadwal Kontrol Poliklinik",
        badge: null,
        permission: "appointment:view",
      },
    ],
  },
  {
    id: "inventory-stock",
    label: "Logistik & Stok",
    shortLabel: "Inventori",
    icon: Boxes,
    children: [
      {
        id: "inventory-balances",
        label: "Saldo Stok & Batch FEFO",
        badge: "Aktif",
        permission: "inventory:read",
      },
      {
        id: "inventory-transfers",
        label: "Mutasi Antar-Depo",
        badge: "Transfer",
        permission: "inventory:manage",
      },
      {
        id: "inventory-opnames",
        label: "Stock Opname & Penyesuaian",
        badge: "Opname",
        permission: "inventory:read",
      },
      {
        id: "inventory-expiring",
        label: "Monitoring Near-Expiry",
        badge: "ED",
        permission: "inventory:read",
      },
    ],
  },
  {
    id: "inventory-distribution",
    label: "Distribusi Stok",
    shortLabel: "Distribusi",
    icon: Truck,
    children: [
      {
        id: "inventory-distribution-requests",
        label: "Permintaan Distribusi",
        badge: "DRQ",
        anyPermissions: ["inventory:distribution:request", "inventory:manage"],
      },
      {
        id: "inventory-distributions",
        label: "Proses Distribusi",
        badge: "Gudang",
        anyPermissions: ["inventory:distribution:manage", "inventory:manage"],
      },
      {
        id: "inventory-distribution-receiving",
        label: "Konfirmasi Penerimaan",
        badge: "Transit",
        anyPermissions: ["inventory:distribution:confirm", "inventory:manage"],
      },
    ],
  },
  {
    id: "procurement-master",
    label: "Master Data & Katalog",
    shortLabel: "Master",
    icon: Database,
    children: [
      {
        id: "procurement-suppliers",
        label: "Master Pemasok / PBF",
        badge: null,
        permission: "procurement:supplier:read",
      },
      {
        id: "procurement-supplier-items",
        label: "Katalog Harga PBF",
        badge: null,
        permission: "procurement:supplier:read",
      },
    ],
  },
  {
    id: "procurement-requisition",
    label: "Permintaan Pembelian",
    shortLabel: "Permintaan",
    icon: ClipboardList,
    children: [
      {
        id: "procurement-reorder",
        label: "Re-order Pembelian (PR)",
        badge: null,
        permission: "procurement:requisition:read",
      },
      {
        id: "procurement-requisitions",
        label: "Usulan Pengadaan (PR)",
        badge: "PR",
        permission: "procurement:requisition:read",
      },
      {
        id: "procurement-pr-approval",
        label: "Approval PR",
        badge: null,
        permission: "procurement:requisition:approve",
      },
      {
        id: "procurement-pr-to-po",
        label: "Daftar PR to PO",
        badge: null,
        permission: "procurement:po:create",
      },
    ],
  },
  {
    id: "procurement-order",
    label: "Pemesanan Barang",
    shortLabel: "Pemesanan",
    icon: ShoppingCart,
    children: [
      {
        id: "procurement-purchase-orders",
        label: "Purchase Order / SP",
        badge: "PO",
        permission: "procurement:po:read",
      },
      {
        id: "procurement-direct-cash",
        label: "Pembelian Tunai (Cash)",
        badge: null,
        permission: "procurement:receipt:read",
      },
    ],
  },
  {
    id: "procurement-receiving",
    label: "Penerimaan & Retur",
    shortLabel: "Penerimaan",
    icon: PackageCheck,
    children: [
      {
        id: "procurement-goods-receipts",
        label: "Penerimaan Barang (GRN)",
        badge: "GRN",
        permission: "procurement:receipt:read",
      },
      {
        id: "procurement-donations",
        label: "Penerimaan Donasi / Hibah",
        badge: null,
        permission: "procurement:receipt:read",
      },
      {
        id: "procurement-returns",
        label: "Retur Pembelian ke PBF",
        badge: null,
        permission: "procurement:return:read",
      },
    ],
  },
  {
    id: "procurement-billing",
    label: "Faktur & Hutang PBF",
    shortLabel: "Faktur AP",
    icon: FileSpreadsheet,
    children: [
      {
        id: "procurement-invoices",
        label: "Faktur & 3-Way Match",
        badge: "AP",
        permission: "procurement:invoice:read",
      },
      {
        id: "procurement-reports",
        label: "Laporan Ringkasan P2P",
        badge: "Laporan",
        permission: "procurement:po:read",
      },
    ],
  },
];
