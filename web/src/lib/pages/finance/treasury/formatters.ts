import type { PaymentMethod, WithholdingTaxType } from '$lib/types/finance/treasury';

export function toNum(val: string | number | null | undefined): number {
  if (val === null || val === undefined || val === '') return 0;
  const n = typeof val === 'number' ? val : Number(val);
  return Number.isFinite(n) ? n : 0;
}

export function formatCurrency(val: string | number | null | undefined): string {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(toNum(val));
}

export function formatDate(dateStr?: string | null): string {
  if (!dateStr) return '-';
  try {
    const d = new Date(dateStr.length === 10 ? `${dateStr}T00:00:00` : dateStr);
    return d.toLocaleDateString('id-ID', {
      day: '2-digit',
      month: 'short',
      year: 'numeric',
    });
  } catch {
    return dateStr;
  }
}

export function formatDateTime(dtStr?: string | null): string {
  if (!dtStr) return '-';
  try {
    return new Date(dtStr).toLocaleDateString('id-ID', {
      day: '2-digit',
      month: 'short',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  } catch {
    return dtStr;
  }
}

export function todayISO(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export const PAYMENT_METHOD_OPTIONS: { value: PaymentMethod; label: string; description: string }[] = [
  { value: 'BANK_TRANSFER', label: 'Transfer Bank', description: 'Wajib nomor bukti transfer sebelum/saat posting' },
  { value: 'VIRTUAL_ACCOUNT', label: 'Virtual Account', description: 'Wajib nomor referensi VA sebelum/saat posting' },
  { value: 'GIRO_CHEQUE', label: 'Bilyet Giro / Cek', description: 'Posting hanya pada tanggal kliring aktual di bank' },
  { value: 'CASH', label: 'Kas Tunai', description: 'Pembayaran tunai dari kas kecil / kasir utama' },
];

export const PAYMENT_METHOD_LABEL: Record<PaymentMethod, string> = {
  BANK_TRANSFER: 'Transfer Bank',
  CASH: 'Kas Tunai',
  GIRO_CHEQUE: 'Giro / Cek',
  VIRTUAL_ACCOUNT: 'Virtual Account',
};

export const WHT_TYPE_OPTIONS: { value: WithholdingTaxType; label: string }[] = [
  { value: 'PPH_23', label: 'PPh Pasal 23' },
  { value: 'PPH_4_2', label: 'PPh Pasal 4(2)' },
  { value: 'PPH_21', label: 'PPh Pasal 21' },
  { value: 'OTHER', label: 'Lainnya' },
];
