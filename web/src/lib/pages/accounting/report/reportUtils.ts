import type {
  BalanceSheetResponse,
  CashFlowResponse,
  EquityChangesResponse,
  IncomeStatementResponse,
} from '$lib/types/accounting/report';

const MONTHS_ID_SHORT = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'Mei',
  'Jun',
  'Jul',
  'Agu',
  'Sep',
  'Okt',
  'Nov',
  'Des',
];

export function formatIDR(val: number | undefined | null): string {
  if (val === undefined || val === null || Number.isNaN(val)) return 'Rp 0';
  const normalized = Math.abs(val) < 0.005 ? 0 : val;
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  }).format(normalized);
}

export function formatAccountingIDR(val: number | undefined | null): string {
  if (val === undefined || val === null || Number.isNaN(val)) return 'Rp 0';
  if (Math.abs(val) < 0.005) return 'Rp 0';
  if (val < 0) {
    return `(${formatIDR(Math.abs(val))})`;
  }
  return formatIDR(val);
}

export function formatPercent(val: number): string {
  if (!Number.isFinite(val)) return '0,0%';
  return `${new Intl.NumberFormat('id-ID', {
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  }).format(val)}%`;
}

export function formatVariancePct(pct: number): string {
  if (!Number.isFinite(pct) || Math.abs(pct) < 0.05) return '0,0%';
  const prefix = pct > 0 ? '+' : '-';
  return `${prefix}${formatPercent(Math.abs(pct))}`;
}

export function formatDateID(dateStr?: string | null): string {
  if (!dateStr) return '-';
  const parts = dateStr.split('-');
  if (parts.length !== 3) return dateStr;
  const year = parseInt(parts[0], 10);
  const monthIdx = parseInt(parts[1], 10) - 1;
  const day = parseInt(parts[2], 10);
  if (Number.isNaN(year) || Number.isNaN(monthIdx) || Number.isNaN(day)) return dateStr;
  return `${day} ${MONTHS_ID_SHORT[monthIdx] || parts[1]} ${year}`;
}

function escapeCSVCell(cell: string | number): string {
  const s = String(cell ?? '');
  if (/[",\n\r]/.test(s)) {
    return `"${s.replace(/"/g, '""')}"`;
  }
  return s;
}

export function exportToCSV(
  filename: string,
  headers: string[],
  rows: (string | number)[][]
): void {
  const lines = [
    headers.map(escapeCSVCell).join(','),
    ...rows.map((r) => r.map(escapeCSVCell).join(',')),
  ];
  const csvContent = '\uFEFF' + lines.join('\r\n');
  const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.setAttribute('download', filename);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

export function exportIncomeStatementCSV(data: IncomeStatementResponse): void {
  const rows: (string | number)[][] = [];
  rows.push(['PENDAPATAN OPERASIONAL', '', '', '']);
  for (const sec of data.revenues.sections) {
    rows.push(['', sec.code, sec.name, sec.total]);
    for (const acc of sec.accounts) {
      if (acc.code !== sec.code || sec.accounts.length > 1) {
        rows.push(['  Detail', acc.code, acc.name, acc.amount]);
      }
    }
  }
  rows.push(['TOTAL PENDAPATAN OPERASIONAL', '', '', data.revenues.total_revenue]);
  rows.push(['HARGA POKOK PENJUALAN (HPP)', '', '', '']);
  for (const acc of data.cogs.accounts) {
    rows.push(['  Detail', acc.code, acc.name, acc.amount]);
  }
  rows.push(['TOTAL HPP', '', '', data.cogs.total_cogs]);
  rows.push(['LABA KOTOR (GROSS PROFIT)', '', '', data.gross_profit]);
  rows.push(['BEBAN OPERASIONAL', '', '', '']);
  for (const sec of data.operating_expenses.sections) {
    rows.push(['', sec.code, sec.name, sec.total]);
    for (const acc of sec.accounts) {
      if (acc.code !== sec.code || sec.accounts.length > 1) {
        rows.push(['  Detail', acc.code, acc.name, acc.amount]);
      }
    }
  }
  rows.push(['TOTAL BEBAN OPERASIONAL', '', '', data.operating_expenses.total_expenses]);
  rows.push(['LABA OPERASIONAL (EBIT)', '', '', data.operating_income]);
  rows.push(['PENDAPATAN & BEBAN NON-OPERASIONAL', '', '', data.non_operating.net]);
  rows.push(['LABA / (RUGI) BERSIH', '', '', data.net_income]);

  const suffix = data.period_key || data.end_date || 'all';
  exportToCSV(`laporan-laba-rugi-${suffix}.csv`, ['Kelompok', 'Kode', 'Nama Akun', 'Jumlah (IDR)'], rows);
}

export function exportBalanceSheetCSV(data: BalanceSheetResponse): void {
  const rows: (string | number)[][] = [];
  rows.push(['ASET LANCAR', '', '', '']);
  for (const acc of data.assets.current_assets.accounts) {
    rows.push(['Aset Lancar', acc.code, acc.name, acc.amount]);
  }
  rows.push(['Subtotal Aset Lancar', '', '', data.assets.current_assets.total]);
  rows.push(['ASET TETAP', '', '', '']);
  for (const acc of data.assets.fixed_assets.accounts) {
    rows.push(['Aset Tetap', acc.code, acc.name, acc.amount]);
  }
  rows.push(['Subtotal Aset Tetap', '', '', data.assets.fixed_assets.total]);
  rows.push(['TOTAL ASET', '', '', data.assets.total_assets]);

  rows.push(['LIABILITAS JANGKA PENDEK', '', '', '']);
  for (const acc of data.liabilities.short_term.accounts) {
    rows.push(['Liabilitas Jangka Pendek', acc.code, acc.name, acc.amount]);
  }
  rows.push(['Subtotal Liabilitas Jangka Pendek', '', '', data.liabilities.short_term.total]);
  rows.push(['LIABILITAS JANGKA PANJANG', '', '', '']);
  for (const acc of data.liabilities.long_term.accounts) {
    rows.push(['Liabilitas Jangka Panjang', acc.code, acc.name, acc.amount]);
  }
  rows.push(['Subtotal Liabilitas Jangka Panjang', '', '', data.liabilities.long_term.total]);
  rows.push(['TOTAL LIABILITAS', '', '', data.liabilities.total_liabilities]);

  rows.push(['EKUITAS', '', '', '']);
  for (const acc of data.equity.accounts) {
    rows.push(['Ekuitas', acc.code, acc.name, acc.amount]);
  }
  rows.push(['TOTAL EKUITAS', '', '', data.equity.total_equity]);
  rows.push(['TOTAL LIABILITAS & EKUITAS', '', '', data.total_liabilities_and_equity]);

  const suffix = data.period_key || data.as_of_date;
  exportToCSV(`laporan-neraca-${suffix}.csv`, ['Kategori', 'Kode', 'Nama Akun', 'Saldo (IDR)'], rows);
}

export function exportCashFlowCSV(data: CashFlowResponse): void {
  const rows: (string | number)[][] = [];
  for (const item of data.operating.items) {
    rows.push(['Aktivitas Operasi', item.code, item.name, item.amount]);
  }
  rows.push(['Arus Kas Neto Aktivitas Operasi', '', '', data.operating.net]);
  for (const item of data.investing.items) {
    rows.push(['Aktivitas Investasi', item.code, item.name, item.amount]);
  }
  rows.push(['Arus Kas Neto Aktivitas Investasi', '', '', data.investing.net]);
  for (const item of data.financing.items) {
    rows.push(['Aktivitas Pendanaan', item.code, item.name, item.amount]);
  }
  rows.push(['Arus Kas Neto Aktivitas Pendanaan', '', '', data.financing.net]);
  rows.push(['Kenaikan / (Penurunan) Kas Bersih', '', '', data.net_cash_change]);
  rows.push(['Saldo Kas Awal Periode', '', '', data.opening_cash_balance]);
  rows.push(['Saldo Kas Akhir Periode', '', '', data.ending_cash_balance]);

  const suffix = data.period_key || data.end_date || 'all';
  exportToCSV(`laporan-arus-kas-${suffix}.csv`, ['Aktivitas', 'Kode', 'Keterangan', 'Arus Kas (IDR)'], rows);
}

export function exportEquityChangesCSV(data: EquityChangesResponse): void {
  const rows: (string | number)[][] = data.items.map((item) => [
    item.code,
    item.name,
    item.opening_balance,
    item.additions,
    item.deductions,
    item.ending_balance,
  ]);
  rows.push([
    'TOTAL',
    'Total Ekuitas',
    data.opening_equity,
    data.capital_additions + Math.max(0, data.net_income),
    data.drawings_or_dividends + Math.max(0, -data.net_income),
    data.ending_equity,
  ]);

  const suffix = data.period_key || data.end_date || 'all';
  exportToCSV(
    `laporan-perubahan-ekuitas-${suffix}.csv`,
    ['Kode', 'Komponen Ekuitas', 'Saldo Awal', 'Penambahan', 'Pengurangan', 'Saldo Akhir'],
    rows
  );
}
